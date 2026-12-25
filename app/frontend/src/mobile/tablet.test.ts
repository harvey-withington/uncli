import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { tick } from 'svelte'
import { afterEach, describe, expect, it } from 'vitest'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import { mockBackend } from '@goodegg/uncli-client/mock'
import MobileApp from './MobileApp.svelte'
import { wide } from '@goodegg/uncli-chat/mobile/wide.svelte'

// On a tablet (900 px or wider) the phone app shows the session list beside
// the open session, and the side panel beside the answer, not over it. The
// tests have no screen, so it's switched on by hand (wide.svelte.ts).
afterEach(() => {
  wide.on = false
  history.replaceState(null, '', '/')
  localStorage.clear()
})

describe('the phone app on a tablet', () => {
  it('keeps the list beside the open session, and the side panel beside the answer', async () => {
    wide.on = true
    const backend = { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http' as const }
    render(MobileApp, { props: { backend } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    expect(screen.getByText('Choose a session from the list, or start a new one.')).toBeInTheDocument()
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    expect(await screen.findByRole('heading', { name: 'Fix the flaky parser test' })).toBeInTheDocument()
    // The list is still there, beside the session.
    expect(screen.getByRole('list', { name: 'Sessions' })).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: /side panel/i }))
    await waitFor(() => expect(screen.getByRole('tab', { name: /On this page/ })).toBeInTheDocument())
    // Beside, not over: no dialog, no Close button of its own.
    expect(screen.queryByRole('dialog', { name: /side panel/i })).toBeNull()
    expect(document.querySelector('.panel .close')).toBeNull()
  })

  // A phone held sideways can be a tablet's width: what's open isn't built
  // again (a video on the whole screen would close), and stays open.
  it('keeps the open session and its file when a phone is turned', async () => {
    const backend = { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http' as const }
    render(MobileApp, { props: { backend } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    await fireEvent.click(await screen.findByRole('button', { name: /side panel/i }))
    await fireEvent.click(await screen.findByRole('tab', { name: /File/ }))
    await fireEvent.click(await screen.findByText('theme.wav'))
    const playing = await screen.findByLabelText('theme.wav', { selector: 'audio' })
    expect(playing.tagName).toBe('AUDIO')

    for (const sideways of [true, false, true, false]) {
      wide.on = sideways
      await tick()
      await new Promise(r => setTimeout(r, 20))
      expect(screen.getByLabelText('theme.wav', { selector: 'audio' })).toBe(playing)
      expect(screen.queryAllByRole('list', { name: 'Sessions' })).toHaveLength(sideways ? 1 : 0)
    }
    // Closed by hand, it stays closed when turned again.
    await fireEvent.click(document.querySelector('.panel .close')!)
    wide.on = true
    await waitFor(() => expect(screen.getByRole('list', { name: 'Sessions' })).toBeInTheDocument())
    expect(screen.queryByLabelText('theme.wav', { selector: 'audio' })).toBeNull()
  })
})
