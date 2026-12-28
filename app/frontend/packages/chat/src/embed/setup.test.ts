import { fireEvent, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Backend } from '@goodegg/uncli-client'
import { defineUncliChat, type UncliChat } from './element.svelte'

defineUncliChat()

const inside = (el: Element) => within(el.shadowRoot as unknown as HTMLElement)
const QUESTION = 'Why does TestMultiTurnPartial fail about one run in five?'
const SECOND = 'antigravity' // the mock's second provider, ?agy=… its state
const events: { type: string; detail: unknown }[] = []
const record = (e: Event) => events.push({ type: e.type, detail: (e as CustomEvent).detail })
const heard = ['uncli-set-up', 'uncli-deleted']

function chat(backend: Backend, attrs: Record<string, string> = {}): UncliChat {
  const el = document.createElement('uncli-chat') as UncliChat
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v)
  el.backend = backend
  document.body.append(el)
  return el
}

// second is the mock with its second provider's CLI in a state.
function second(state: 'none' | 'signedout', opts?: Parameters<typeof mockBackend>[0]) {
  history.replaceState(null, '', `/?agy=${state}`)
  const b = mockBackend(opts)
  history.replaceState(null, '', '/')
  return b
}

beforeEach(() => {
  events.length = 0
  for (const e of heard) document.addEventListener(e, record)
})
afterEach(() => {
  for (const e of heard) document.removeEventListener(e, record)
  document.body.innerHTML = ''
  localStorage.clear()
})

describe('the setup steps in <uncli-chat>', () => {
  it('are for the provider the session runs on', async () => {
    const backend = second('none')
    const { session } = await backend.createSession('chat', '', '', '', SECOND, null)
    const el = chat(backend, { session: session.id })
    expect(await inside(el).findByRole('heading', { name: 'Download Antigravity CLI' })).toBeInTheDocument()
    expect(inside(el).getByRole('heading', { name: 'Sign in to Google' })).toBeInTheDocument()
    // Another session, on a CLI that's ready, isn't held up by it.
    el.session = 's-code'
    expect(await inside(el).findByText(QUESTION)).toBeInTheDocument()
    expect(events).toEqual([])
  })

  it('leave a session alone when only another provider isn’t ready', async () => {
    const backend = mockBackend({ cli: { installed: false, loggedIn: false } })
    const { session } = await backend.createSession('chat', '', '', '', SECOND, null, { title: 'On the second' })
    const el = chat(backend, { session: session.id })
    expect(await inside(el).findByRole('heading', { name: 'On the second' })).toBeInTheDocument()
    expect(inside(el).queryByText('Let\'s get you set up')).toBeNull()
  })

  it('with no session are for the provider asked for, and the host hears when it’s ready', async () => {
    const backend = second('signedout')
    const el = chat(backend, { provider: SECOND })
    await fireEvent.click(await inside(el).findByRole('button', { name: 'Sign in' }))
    await fireEvent.input(await inside(el).findByRole('textbox', { name: 'Code from the sign-in page' }), { target: { value: 'good-code' } })
    await fireEvent.click(inside(el).getByRole('button', { name: 'Finish sign-in' }))
    await waitFor(() => expect(events).toEqual([{ type: 'uncli-set-up', detail: { session: '', provider: SECOND } }]))
    // A chat started here runs on it, unless the host says otherwise.
    const create = vi.spyOn(backend, 'createSession')
    await el.newSession()
    expect(create.mock.lastCall?.[4]).toBe(SECOND)
    await el.newSession('chat', '', '', { provider: 'claude' })
    expect(create.mock.lastCall?.[4]).toBe('claude')
  })

  it('download that provider’s CLI', async () => {
    const backend = second('none')
    const install = vi.spyOn(backend, 'installProvider')
    const el = chat(backend, { provider: SECOND })
    await fireEvent.click(await inside(el).findByRole('button', { name: 'Download' }))
    expect(install).toHaveBeenCalledWith(SECOND)
    await waitFor(() => expect(events.map(e => e.type)).toEqual(['uncli-set-up']), { timeout: 5000 })
  })

  it('name the computer when the host does, and are the first provider’s by default', async () => {
    const backend = mockBackend({ cli: { installed: false, loggedIn: false } })
    const boot = backend.bootstrap.bind(backend)
    backend.bootstrap = async () => ({ ...(await boot()), computerName: 'Home server' })
    const el = chat(backend)
    expect(await inside(el).findByText(/This sets it up on Home server/)).toBeInTheDocument()
    expect(inside(el).getByRole('heading', { name: 'Download Claude Code' })).toBeInTheDocument()
  })
})

describe('a session deleted elsewhere', () => {
  it('goes from the chat, and the host is told once', async () => {
    const backend = mockBackend()
    const el = chat(backend, { session: 's-code' })
    await inside(el).findByText(QUESTION)
    await backend.remove('s-chat') // not the one shown
    await backend.remove('s-code')
    await waitFor(() => expect(events).toEqual([{ type: 'uncli-deleted', detail: { session: 's-code' } }]))
    expect(inside(el).queryByText(QUESTION)).toBeNull()
  })
})
