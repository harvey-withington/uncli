import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import { RPCError } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Backend } from '@goodegg/uncli-chat/lib/api'
import type { TerminalScreenOptions } from '../lib/terminalscreen'
import { linksIn } from '../lib/terminallinks'
import MobileApp from './MobileApp.svelte'
import { openTab } from '../components/settings.testutil'

// xterm.js needs a real browser: this one keeps the text it's given.
const drawn = vi.hoisted(() => ({ text: '', o: null as TerminalScreenOptions | null, disposed: false }))
vi.mock('../lib/terminalscreen', () => ({
  async openTerminalScreen(_host: HTMLElement, o: TerminalScreenOptions) {
    Object.assign(drawn, { text: '', o, disposed: false })
    return {
      write(d: Uint8Array) { drawn.text += new TextDecoder().decode(d); o.onchange() },
      reset() { drawn.text = '' },
      size: () => ({ cols: 44, rows: 18 }),
      links: () => linksIn(drawn.text.replace(/\x1b\[\d*m/g, '').split('\r\n').map(text => ({ text, wrapped: false })), 200),
      dispose() { drawn.disposed = true },
    }
  },
}))

// The CLI in the mock that signs in only in a terminal, from a paired phone
// (decision 0056).
describe('a sign-in\u2019s terminal on the phone', () => {
  let backend: Backend
  beforeEach(() => {
    history.replaceState(null, '', '/?plugins&example=signedout&containers=both')
    backend = { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http', canSetUp: true }
  })
  afterEach(() => {
    history.replaceState(null, '', '/')
    localStorage.clear()
  })

  async function openIt(button: string) {
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'AI Providers' }))
    const example = within(await screen.findByRole('region', { name: /^Example CLI/ }))
    await fireEvent.click(await example.findByRole('button', { name: button }))
    return { example, dialog: within(await screen.findByRole('dialog', { name: 'Sign in to Example CLI' })) }
  }

  it('draws it, types in it, opens its link, and sees it signed in', async () => {
    const start = vi.spyOn(backend, 'startSignInTerminal')
    const write = vi.spyOn(backend, 'writeSignInTerminal')
    const close = vi.spyOn(backend, 'closeSignInTerminal')
    const open = vi.spyOn(backend, 'openURL').mockResolvedValue()
    const { example, dialog } = await openIt('Sign in in a terminal')
    expect(example.getByText(/in a terminal on the PC\. Sign in in a terminal shows it here/)).toBeInTheDocument()
    await waitFor(() => expect(drawn.text).toContain('How do you want to sign in?'))
    expect(start).toHaveBeenCalledWith('example-cli', 44, 18)
    await fireEvent.click(dialog.getByRole('button', { name: 'Down' }))
    await fireEvent.click(dialog.getByRole('button', { name: 'Enter' }))
    await fireEvent.click(await dialog.findByRole('button', { name: /Open example.com/ }))
    expect(open).toHaveBeenCalledWith('https://example.com/oauth/authorize?client_id=mock&code_challenge=2f8a0c1d9e&state=mock')
    await fireEvent.input(dialog.getByRole('textbox', { name: 'Type or paste here' }), { target: { value: 'my-code' } })
    await fireEvent.click(dialog.getByRole('button', { name: 'Send' }))
    drawn.o!.onkeys('\r') // the phone's own keyboard, in the terminal
    expect(await dialog.findByText('Example CLI has finished. You can close this.')).toBeInTheDocument()
    expect(write.mock.calls.map(c => c[1])).toEqual(['\x1b[B', '\r', 'my-code', '\r'])
    await fireEvent.click(dialog.getAllByRole('button', { name: 'Close' }).at(-1)!)
    await waitFor(() => expect(close).toHaveBeenCalled())
    expect(drawn.disposed).toBe(true)
    expect(await example.findByRole('button', { name: 'Sign in again' })).toBeInTheDocument()
  })

  it('signs in for containers the same way', async () => {
    const start = vi.spyOn(backend, 'startSignInTerminal')
    await openIt('Sign in for containers in a terminal')
    await waitFor(() => expect(start).toHaveBeenCalledWith('example-cli@containers', 44, 18))
  })

  it('reads on after the PC was out of reach, and says why it is over', async () => {
    const read = backend.readSignInTerminal.bind(backend)
    const reads: number[] = []
    let n = 0
    backend.readSignInTerminal = async (key, from) => {
      reads.push(from)
      n++
      if (n === 2) throw new TypeError('Failed to fetch')
      if (n === 3) throw new RPCError('this sign-in has ended: start it again', -32000)
      return read(key, from)
    }
    const { dialog } = await openIt('Sign in in a terminal')
    expect(await dialog.findByText(/Can't reach the PC/)).toBeInTheDocument()
    expect(await dialog.findByRole('alert', {}, { timeout: 4000 })).toHaveTextContent('this sign-in has ended')
    expect(reads).toEqual([0, 1, 1])
  })
})
