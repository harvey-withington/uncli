import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Backend, Handlers } from '@goodegg/uncli-chat/lib/api'
import { tick } from 'svelte'
import MobileApp from './MobileApp.svelte'
import { openTab } from '../components/settings.testutil'

const SERVER = serverKey(location.origin) // the app is this page's server's

// The phone app on the mock, as the server's sessions (keys qualified as
// that server's) and, for what only remote clients get, as an HTTP client.
function phoneBackend(): Backend {
  return { ...withServer(mockBackend(), SERVER), kind: 'http', canSetUp: true }
}

afterEach(() => {
  history.replaceState(null, '', '/')
  localStorage.clear()
})

describe('the phone app', () => {
  it('explains how to pair when it has no token and no code', () => {
    render(MobileApp)
    expect(screen.getByRole('heading', { name: 'Pair with UNCLI' })).toBeInTheDocument()
    expect(screen.getByText(/Click Pair a device, and scan the QR code/)).toBeInTheDocument()
  })

  it('takes a code typed in when the link lost it', async () => {
    render(MobileApp)
    await fireEvent.input(screen.getByRole('textbox', { name: /type the code/ }), { target: { value: 'bc3yj-64ac7' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Use this code' }))
    expect(await screen.findByRole('button', { name: 'Pair this device' })).toBeEnabled()
  })

  it('takes the code from a pairing link opened in a tab already showing the app', async () => {
    render(MobileApp)
    history.replaceState(null, '', '/m/#pair=K7QWM3XRP2')
    dispatchEvent(new HashChangeEvent('hashchange'))
    expect(await screen.findByRole('button', { name: 'Pair this device' })).toBeEnabled()
  })

  it('carries on waiting for Allow after a reload', async () => {
    localStorage.setItem('uncli-pair-pending', JSON.stringify({ id: 'r1', claim: 'c1', at: Date.now() }))
    const f = vi.spyOn(globalThis, 'fetch').mockImplementation(() => new Promise<Response>(() => {})) // the server is still waiting
    render(MobileApp)
    expect(await screen.findByText(/Waiting for you to allow it/)).toBeInTheDocument()
    await waitFor(() => expect(f).toHaveBeenCalledWith('/pair/claim', expect.anything()))
    f.mockRestore()
  })

  it('asks for a name when opened from a pairing link', () => {
    history.replaceState(null, '', '/m/#pair=K7QWM3XRP2')
    render(MobileApp)
    expect(screen.getByRole('textbox', { name: 'This phone’s name' })).toHaveValue('Phone')
    expect(screen.getByRole('button', { name: 'Pair this device' })).toBeEnabled()
  })

  it('closes the list of changed files when the side panel covers the page to show one', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    await fireEvent.click(await screen.findByRole('button', { name: /Fix the flaky parser test/ }))
    const count = await screen.findByRole('button', { name: "Files with changes that aren't committed: 3" })
    await fireEvent.click(count)
    await fireEvent.click(screen.getByRole('button', { name: 'Watch it on the File tab: tokens.go' }))
    await waitFor(() => expect(count).toHaveAttribute('aria-expanded', 'false'))
    // Opened again from there, it stays.
    await fireEvent.click(count)
    expect(count).toHaveAttribute('aria-expanded', 'true')
  })

  it('lists the sessions, opens one, and goes back', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    const first = within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!
    await fireEvent.click(first)
    expect(await screen.findByRole('heading', { name: 'Fix the flaky parser test' })).toBeInTheDocument()
    expect(screen.getByTitle('Git branch: fix/flaky-parser')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: "Files with changes that aren't committed: 3" })).toHaveTextContent('3')
    expect(location.hash).toContain(encodeURIComponent(`${SERVER}~`))
    // Away from the server, a photo or file is sent to it first.
    expect(screen.getByRole('button', { name: 'Attach a photo or file' })).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    await waitFor(() => expect(screen.getByRole('list', { name: 'Sessions' })).toBeInTheDocument())
  })

  it('says a session’s pages are loading, not that it’s empty, and why they failed, with Try again', async () => {
    const backend = phoneBackend()
    const real = backend.pages.bind(backend)
    let release: () => void = () => {}
    const pages = vi.spyOn(backend, 'pages').mockImplementationOnce(() => new Promise((_, fail) => { release = () => fail(new Error('The server took too long to answer.')) }))
    render(MobileApp, { props: { backend } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    expect(await screen.findByText("Loading this session's pages…")).toBeInTheDocument()
    release()
    expect(await screen.findByText(/Couldn't load this session's pages: The server took too long to answer\./)).toBeInTheDocument()
    pages.mockImplementation(real)
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
    expect(screen.queryByText(/Loading this session/)).not.toBeInTheDocument()
  })

  describe('reordering the sessions with a finger', () => {
    // jsdom has no layout: give each row a 60px-tall box.
    async function rows() {
      const list = await screen.findByRole('list', { name: 'Sessions' })
      const items = [...list.querySelectorAll<HTMLElement>('li[data-id]')]
      items.forEach((li, i) => {
        li.getBoundingClientRect = () => ({ top: i * 60, height: 60, bottom: i * 60 + 60, left: 0, right: 360, width: 360, x: 0, y: i * 60, toJSON: () => ({}) })
      })
      return { list, items, titles: () => [...list.querySelectorAll('li[data-id] .title')].map(e => e.textContent?.trim()) }
    }
    // jsdom's pointer events carry no pointerType: a finger's, by hand.
    const finger = async (el: EventTarget, type: string, clientY = 0) => {
      const e = new MouseEvent(type, { bubbles: true, cancelable: true, button: 0, clientY })
      Object.defineProperty(e, 'pointerType', { value: 'touch' })
      el.dispatchEvent(e)
      await tick()
    }

    it('lifts a session held still, and drops it where the finger lets go', async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      try {
        const backend = phoneBackend()
        const move = vi.spyOn(backend, 'setSortOrder')
        render(MobileApp, { props: { backend } })
        const { items, titles } = await rows()
        const id = items[0]!.dataset.id
        const before = titles()
        const row = items[0]!.querySelector('.main') as HTMLElement
        await finger(row, 'pointerdown', 10)
        expect(document.querySelector('.drag-ghost')).toBeNull() // not yet: it could be a tap or a scroll
        await vi.advanceTimersByTimeAsync(400)
        expect(items[0]).toHaveClass('dragging')
        // While it's held, the page doesn't scroll.
        const scroll = new Event('touchmove', { cancelable: true })
        document.dispatchEvent(scroll)
        expect(scroll.defaultPrevented).toBe(true)
        await finger(document, 'pointermove', 70)
        await finger(document, 'pointermove', 150) // past the middle of the third row
        await finger(document, 'pointerup')
        await waitFor(() => expect(move).toHaveBeenCalledWith(id, expect.any(Number)))
        await waitFor(() => expect(titles()).toEqual([before[1], before[2], before[0], ...before.slice(3)]))
        await waitFor(() => expect(document.querySelector('.drag-ghost')).toBeNull())
        // The session wasn't opened by letting go.
        expect(screen.getByRole('list', { name: 'Sessions' })).toBeInTheDocument()
      } finally {
        vi.useRealTimers()
      }
    })

    it('scrolls instead when the finger moves before the session lifts, and a tap still opens it', async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      try {
        const backend = phoneBackend()
        const move = vi.spyOn(backend, 'setSortOrder')
        render(MobileApp, { props: { backend } })
        const { items } = await rows()
        const row = items[0]!.querySelector('.main') as HTMLElement
        await finger(row, 'pointerdown', 10)
        await finger(document, 'pointermove', 40)
        const scroll = new Event('touchmove', { cancelable: true })
        document.dispatchEvent(scroll)
        expect(scroll.defaultPrevented).toBe(false)
        await vi.advanceTimersByTimeAsync(400)
        expect(document.querySelector('.drag-ghost')).toBeNull()
        await finger(document, 'pointerup')
        expect(move).not.toHaveBeenCalled()
        // A tap: down and up at once.
        await finger(row, 'pointerdown', 10)
        await finger(document, 'pointerup')
        await fireEvent.click(row)
        expect(await screen.findByRole('heading', { name: 'Fix the flaky parser test' })).toBeInTheDocument()
      } finally {
        vi.useRealTimers()
      }
    })
  })

  it('cancels a rename on Back, the button or the gesture, and stays in the session', async () => {
    const backend = phoneBackend()
    const rename = vi.spyOn(backend, 'rename')
    render(MobileApp, { props: { backend } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    const heading = await screen.findByRole('heading', { name: 'Fix the flaky parser test' })

    for (const goBack of [() => fireEvent.click(screen.getByRole('button', { name: 'Back' })), () => history.back()]) {
      await fireEvent.click(within(heading).getByRole('button'))
      await fireEvent.input(within(heading).getByRole('textbox', { name: 'Rename' }), { target: { value: 'Not this' } })
      await goBack()
      await waitFor(() => expect(within(heading).queryByRole('textbox')).toBeNull())
      expect(heading).toHaveAccessibleName('Fix the flaky parser test')
      expect(screen.queryByRole('list', { name: 'Sessions' })).toBeNull()
      // The edit's history entry is gone again, Back on the button too.
      await waitFor(() => expect(history.state?.edit).toBeUndefined())
    }
    expect(rename).not.toHaveBeenCalled()

    // With nothing being edited, Back goes back to the list.
    await fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    await waitFor(() => expect(screen.getByRole('list', { name: 'Sessions' })).toBeInTheDocument())
  })

  it('opens Settings from inside a session, and Back closes Settings, not the session', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    for (const leave of [() => history.back(), (d: HTMLElement) => fireEvent.click(within(d).getByRole('button', { name: 'Close' }))]) {
      await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
      const dialog = await screen.findByRole('dialog', { name: 'Settings' })
      await waitFor(() => expect(history.state?.edit).toBe(true))
      await leave(dialog)
      await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Settings' })).toBeNull())
      expect(screen.getByRole('heading', { name: 'Fix the flaky parser test' })).toBeInTheDocument()
      await waitFor(() => expect(history.state?.edit).toBeUndefined())
    }
  })

  it('opens and closes the side panel with the one button in the header', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    const toggle = await screen.findByRole('button', { name: /side panel/i })
    await fireEvent.click(toggle)
    const panel = await screen.findByRole('dialog', { name: /side panel/i })
    expect(within(panel).queryByRole('button', { name: 'Close' })).toBeNull()
    expect(panel).not.toContainElement(toggle)
    expect(toggle).toHaveAttribute('aria-pressed', 'true')
    await fireEvent.click(toggle)
    await waitFor(() => expect(screen.queryByRole('dialog', { name: /side panel/i })).toBeNull())
  })

  it('tells the server which session it shows, and none once it leaves or goes to the background', async () => {
    const backend = phoneBackend()
    const focus = vi.spyOn(backend, 'focus')
    render(MobileApp, { props: { backend } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    const id = `${SERVER}~s-code`
    await waitFor(() => expect(focus).toHaveBeenLastCalledWith(id))
    const hidden = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    await waitFor(() => expect(focus).toHaveBeenLastCalledWith(''))
    hidden.mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    await waitFor(() => expect(focus).toHaveBeenLastCalledWith(id))
    hidden.mockRestore()
    await fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    await waitFor(() => expect(focus).toHaveBeenLastCalledWith(''))
  })

  it('says what the prompt level does in Options, not under the header, and marks Options while it is Never', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    const list = await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(within(list).getAllByRole('button', { name: /Fix the flaky parser test/ })[0]!)
    await screen.findByRole('button', { name: /^Options/ })
    expect(screen.queryByText(/prompts you before anything unsafe/)).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: /^Options/ }))
    expect(await screen.findByText(/Reading and safe work just run; Claude prompts you before anything unsafe/)).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Prompt me: When unsafe' })) // on to Never
    expect(await screen.findByText(/Everything runs without prompting you/)).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Options' }))
    const options = await screen.findByRole('button', { name: /^Options.*runs everything without prompting you/ })
    expect(options.querySelector('.marks')).not.toBeNull()
  })

  it('opens the session a notification links to', async () => {
    const b = phoneBackend()
    const id = (await b.bootstrap()).sessions[1]!.id
    history.replaceState(null, '', `/m/#s=${encodeURIComponent(id.split('~')[1]!)}`)
    render(MobileApp, { props: { backend: b } })
    expect(await screen.findByRole('button', { name: 'Back' })).toBeInTheDocument()
  })

  it('opens a session a notification links to that the phone hasn\u2019t heard of yet', async () => {
    const b = phoneBackend()
    const boot = await b.bootstrap()
    const late = boot.sessions[1]!
    // The phone's list was fetched before the session was made.
    vi.spyOn(b, 'bootstrap').mockResolvedValueOnce({ ...boot, sessions: boot.sessions.filter(s => s.id !== late.id) })
    render(MobileApp, { props: { backend: b } })
    await screen.findByRole('list', { name: 'Sessions' })
    history.pushState(null, '', `/m/#s=${encodeURIComponent(late.id.split('~')[1]!)}`)
    dispatchEvent(new PopStateEvent('popstate'))
    expect(await screen.findByRole('heading', { name: late.title })).toBeInTheDocument()
  })

  it('signs the PC\u2019s CLI in again from Settings, with the link to open here (decision 0034)', async () => {
    const backend = phoneBackend()
    const signIn = vi.spyOn(backend, 'signIn')
    const finish = vi.spyOn(backend, 'submitLoginCode')
    const open = vi.spyOn(backend, 'openURL')
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'AI Providers' }))
    const section = within(document.getElementById('settings-provider-claude') as HTMLElement)
    expect(section.getByRole('heading', { name: 'Claude Code' })).toBeInTheDocument()
    expect(section.getByText(/Signed in as you@example\.com/)).toBeInTheDocument()

    await fireEvent.click(section.getByRole('button', { name: 'Sign in again' }))
    expect(signIn).toHaveBeenCalledWith('claude')
    // Nothing was opened for the phone: it offers the page, then takes the code.
    expect(section.queryByText('Sign-in opened in your browser.')).toBeNull()
    await fireEvent.click(await section.findByRole('button', { name: 'Open the sign-in page' }))
    expect(open).toHaveBeenCalled()
    await fireEvent.input(section.getByRole('textbox', { name: 'Code from the sign-in page' }), { target: { value: 'good-code' } })
    await fireEvent.click(section.getByRole('button', { name: 'Finish sign-in' }))
    await waitFor(() => expect(finish).toHaveBeenCalledWith('claude', 'good-code'))
  })

  it('signs in every CLI the PC has, with a terminal for one that needs it (decisions 0051, 0056)', async () => {
    history.replaceState(null, '', '/?plugins&example=signedout')
    const backend = phoneBackend()
    const signIn = vi.spyOn(backend, 'signIn')
    const open = vi.spyOn(backend, 'openURL')
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'AI Providers' }))
    expect(within(await screen.findByRole('region', { name: /^Antigravity CLI/ })).getByRole('button', { name: 'Sign in again' })).toBeInTheDocument()

    const grok = within(await screen.findByRole('region', { name: /^Grok Build/ }))
    await fireEvent.click(grok.getByRole('button', { name: 'Sign in' }))
    expect(signIn).toHaveBeenCalledWith('grok')
    expect(await grok.findByText('ABCD-1234')).toBeInTheDocument()
    await fireEvent.click(grok.getByRole('button', { name: 'Open the sign-in page' }))
    expect(open).toHaveBeenCalled()
    // Approved there: it says so by itself.
    expect(await grok.findByText(/Signed in with your Grok account\./, {}, { timeout: 3000 })).toBeInTheDocument()
    await waitFor(() => expect(grok.queryByText('ABCD-1234')).toBeNull(), { timeout: 4000 })

    const example = within(screen.getByRole('region', { name: /^Example CLI/ }))
    // One that needs a terminal has it drawn here (terminalsignin.test.ts).
    expect(example.getByRole('button', { name: 'Sign in in a terminal' })).toBeEnabled()
    history.replaceState(null, '', '/')
  })

  it('installs, enables and uninstalls a plugin, and changes a CLI\u2019s version (decision 0054)', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = phoneBackend()
    const enable = vi.spyOn(backend, 'enablePlugin')
    const version = vi.spyOn(backend, 'setProviderVersion')
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'Plugins' }))
    const row = (await screen.findByText('Codex')).closest('li') as HTMLElement
    await fireEvent.click(within(row).getByRole('button', { name: 'Install' }))
    await waitFor(() => expect(within(row).getByText('Installed')).toBeInTheDocument())

    await openTab(screen.getByRole('tab', { name: 'AI Providers' }))
    const codex = within(await screen.findByRole('region', { name: /^Codex/ }))
    await fireEvent.click(codex.getByRole('button', { name: 'Enable Codex' }))
    await fireEvent.click(within(await screen.findByRole('dialog', { name: /Enable Codex/ })).getByRole('button', { name: 'Enable Codex' }))
    await waitFor(() => expect(enable).toHaveBeenCalledWith('codex', 'codex-2'))
    await fireEvent.click(codex.getByRole('button', { name: 'Uninstall' }))
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Uninstall Codex?' })).getByRole('button', { name: 'Uninstall' }))
    await waitFor(() => expect(screen.queryByRole('region', { name: /^Codex/ })).toBeNull())

    const agy = within(screen.getByRole('region', { name: /^Antigravity CLI/ }))
    await fireEvent.input(agy.getByRole('textbox', { name: /version/i }), { target: { value: '1.5.0' } })
    await fireEvent.click(agy.getByRole('button', { name: 'Use this version' }))
    await waitFor(() => expect(version).toHaveBeenCalledWith('antigravity', '1.5.0'))
    // Its folder would open on the PC's screen, so it isn't offered here.
    expect(agy.queryByRole('button', { name: /in its folder/ })).toBeNull()
    history.replaceState(null, '', '/')
  })

  it('takes up a plugin changed on another device', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = phoneBackend()
    let h: Handlers | null = null
    const subscribe = backend.subscribe.bind(backend)
    backend.subscribe = x => { h = x; return subscribe(x) }
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'AI Providers' }))
    expect(await screen.findByRole('region', { name: /^Grok Build/ })).toBeInTheDocument()
    const { providers } = await backend.bootstrap()
    h!.providersChanged?.(providers.filter(p => p.id !== 'grok'))
    await waitFor(() => expect(screen.queryByRole('region', { name: /^Grok Build/ })).toBeNull())
    history.replaceState(null, '', '/')
  })

  it('shows the PC\u2019s nickname instead of its address once one is set', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    await screen.findByRole('list', { name: 'Sessions' })
    expect(document.querySelector('.server')?.textContent).toBe(SERVER)
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'Remote access' }))
    const box = screen.getByRole('textbox', { name: 'Nickname for the PC' })
    await fireEvent.change(box, { target: { value: 'Home PC' } })
    expect(document.querySelector('.server')?.textContent).toBe('Home PC')
    expect(localStorage.getItem('uncli-server-nickname')).toBe('Home PC')
    await fireEvent.change(box, { target: { value: '' } })
    expect(document.querySelector('.server')?.textContent).toBe(SERVER)
  })

  it('changes the PC\u2019s preferences: carrying on cut-off answers, automatic updates, its notifications', async () => {
    const backend = phoneBackend()
    const set = vi.spyOn(backend, 'setPreferences')
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'Application' }))
    const box = screen.getByRole('checkbox', { name: 'Carry on answers cut off by a restart' })
    expect(box).not.toBeChecked()
    expect(box).toHaveAccessibleDescription(/Answers you stopped yourself stay stopped/)
    await fireEvent.click(box)
    expect(set).toHaveBeenCalledWith(expect.objectContaining({ resumeCutOff: true }))
    await waitFor(() => expect(box).toBeChecked())
    // Its notifications and updates are the PC's, and say so.
    await fireEvent.change(screen.getByRole('combobox', { name: 'Notifications on the PC' }), { target: { value: 'off' } })
    await waitFor(() => expect(set).toHaveBeenLastCalledWith(expect.objectContaining({ resumeCutOff: true, notifications: 'off' })))
    expect(screen.getByText(/^The PC runs UNCLI/)).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'Check for updates automatically' })).toBeInTheDocument()
  })

  it('has the desktop\u2019s Settings tabs, and remembers the last', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    const tabs = screen.getAllByRole('tab')
    expect(tabs.map(x => x.textContent)).toEqual(['General', 'Application', 'Approvals', 'AI Providers', 'Plugins', 'Remote access', 'Containers'])
    expect(screen.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('heading', { name: 'Appearance' })).toBeInTheDocument()
    await fireEvent.keyDown(screen.getByRole('tab', { name: 'General' }), { key: 'ArrowRight' })
    expect(screen.getByRole('tab', { name: 'Application' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('heading', { name: 'Updates' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Appearance' })).toBeNull()
    expect(localStorage.getItem('uncli-settings-tab')).toBe('application')
  })

  it('sets summaries and Smart Bookmark from the phone, in the PC\u2019s preferences', async () => {
    const backend = phoneBackend()
    const smart = vi.spyOn(backend, 'setSmartBookmark')
    const prefs = vi.spyOn(backend, 'setPreferences')
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    await openTab(screen.getByRole('tab', { name: 'General' }))
    await fireEvent.change(screen.getByRole('combobox', { name: 'Summaries' }), { target: { value: 'long' } })
    await waitFor(() => expect(prefs).toHaveBeenCalledWith(expect.objectContaining({ autoSummary: 'long' })))
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Bookmark useful answers automatically' }))
    await waitFor(() => expect(smart).toHaveBeenCalledWith({ on: true, kinds: ['steps', 'commands', 'tables', 'explainer'] }))
    const kinds = screen.getByRole('button', { name: /^Answers to bookmark:/ })
    await waitFor(() => expect(kinds).toBeEnabled())
    await fireEvent.click(kinds)
    await fireEvent.click(within(screen.getByRole('group', { name: /^Answers to bookmark:/ })).getByRole('checkbox', { name: /Links and sources/ }))
    await waitFor(() => expect(smart).toHaveBeenLastCalledWith({ on: true, kinds: ['steps', 'commands', 'tables', 'explainer', 'links'] }))
  })

  it('says when the server can\u2019t be reached', async () => {
    const b = phoneBackend()
    let h: Handlers | null = null
    const sub = b.subscribe.bind(b)
    b.subscribe = x => { h = x; return sub(x) }
    render(MobileApp, { props: { backend: b } })
    await screen.findByRole('list', { name: 'Sessions' })
    h!.connection?.({ state: 'offline', lastOnline: Date.now() - 5 * 60_000, error: 'Failed to fetch' })
    await waitFor(() => expect(document.querySelector('.banner')?.textContent).toMatch(/Can’t reach .*\(Failed to fetch\).*Last connected 5 min ago\..*Trying again/s))
  })

  it('fetches the list again when it couldn’t at first: with Try again, or once the server is back', async () => {
    const b = phoneBackend()
    let h: Handlers | null = null
    const sub = b.subscribe.bind(b)
    b.subscribe = x => { h = x; return sub(x) }
    const boot = b.bootstrap.bind(b)
    let down = true
    b.bootstrap = () => (down ? Promise.reject(new Error('Couldn’t reach the server. Check the connection and try again.')) : boot())
    render(MobileApp, { props: { backend: b } })
    expect(await screen.findByRole('alert')).toHaveTextContent('Couldn’t reach the server')
    // Still down: Try again says so again.
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument()
    // Back: the events reconnecting fetch it without a tap.
    down = false
    h!.connection?.({ state: 'offline', lastOnline: null, error: 'Failed to fetch' })
    h!.connection?.({ state: 'online', lastOnline: Date.now() })
    expect(await screen.findByRole('list', { name: 'Sessions' })).toBeInTheDocument()
  })

  it('imports a saved conversation from New session and opens it', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    await fireEvent.click(await screen.findByRole('button', { name: 'New session' }))
    await fireEvent.click(await screen.findByRole('button', { name: /Continue a conversation from the terminal/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Import a conversation' })
    const row = (await within(dialog).findByText(/invoices round to the wrong cent/)).closest('li') as HTMLElement
    await fireEvent.click(within(row).getByRole('button', { name: /Import/ }))
    expect(await screen.findByRole('heading', { name: /invoices round to the wrong cent/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Back' })).toBeInTheDocument()
  })

  it('picks a session folder by browsing the server', async () => {
    const b = phoneBackend()
    const list = vi.spyOn(b, 'listFolder')
    render(MobileApp, { props: { backend: b } })
    await fireEvent.click(await screen.findByRole('button', { name: 'New session' }))
    const dialog = await screen.findByRole('dialog', { name: 'New session' })
    await fireEvent.click(within(dialog).getByRole('radio', { name: /Code/ }))
    await fireEvent.click(within(dialog).getByRole('button', { name: /Choose/ }))
    const browser = await screen.findByRole('dialog', { name: /Choose the repository/ })
    await waitFor(() => expect(list).toHaveBeenCalled())
    await fireEvent.click(await within(browser).findByRole('button', { name: /C:\\Users\\you/ }))
    await fireEvent.click(await within(browser).findByRole('button', { name: /code/ }))
    await waitFor(() => expect(within(browser).getByText('C:\\Users\\you\\code')).toBeInTheDocument())
    await fireEvent.click(within(browser).getByRole('button', { name: 'Use this folder' }))
    await waitFor(() => expect(within(dialog).getByText('C:\\Users\\you\\code')).toBeInTheDocument())
  })
})
