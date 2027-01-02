import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { androidHost, toBase64, type PhonePC, type Port } from './host'
import { mockHost } from './mockhost'
import NativeApp from './NativeApp.svelte'

const DESKTOP = 'desktop.example.ts.net:9871'
const LAPTOP = 'laptop.example.ts.net:9871'
const group = (name: string) => screen.findByRole('region', { name: `Sessions on ${name}` })

beforeEach(() => {
  localStorage.clear()
  history.replaceState(null, '', '/app/www/index.html')
})

describe('the Android app', () => {
  it('lists every PC’s sessions, and one that’s off without holding up the others', async () => {
    render(NativeApp, { props: { host: mockHost() } })
    for (const name of ['DESKTOP', 'LAPTOP']) {
      await waitFor(async () => expect(within(await group(name)).getByText('Fix the flaky parser test')).toBeInTheDocument())
    }
    const off = within(await group('SERVER'))
    expect(await off.findByText(/Can’t reach it/, { selector: 'p' })).toBeInTheDocument()
    expect(off.getByRole('button', { name: 'Try again' })).toBeEnabled()
    expect(off.getByRole('button', { name: 'New session on SERVER' })).toBeDisabled()
    expect(within(await group('LAPTOP')).getByRole('button', { name: 'New session on LAPTOP' })).toBeEnabled()
    expect(screen.queryByText('This PC')).toBeNull()
  })

  it('opens a session on its own PC, tells only that PC, and Back returns to the list', async () => {
    const host = mockHost(['DESKTOP', 'LAPTOP'], [])
    const focus = new Map([DESKTOP, LAPTOP].map(k => [k, vi.fn(async (_id: string) => {})]))
    const make = host.backend
    host.backend = (pc, unauthorized) => ({ ...make(pc, unauthorized), focus: focus.get(pc.key)! })
    render(NativeApp, { props: { host } })
    await fireEvent.click(await within(await group('LAPTOP')).findByText('Fix the flaky parser test'))
    await waitFor(() => expect(location.hash).toBe(`#s=${encodeURIComponent(`${LAPTOP}~s-code`)}`))
    await waitFor(() => expect(focus.get(LAPTOP)).toHaveBeenCalledWith('s-code'))
    expect(focus.get(DESKTOP)).not.toHaveBeenCalledWith('s-code')
    await fireEvent.click(await screen.findByRole('button', { name: 'Back' }))
    await group('DESKTOP')
    await waitFor(() => expect(focus.get(LAPTOP)).toHaveBeenLastCalledWith(''))
    expect(location.hash).toBe('')
  })

  it('opens a session’s actions from its ⋯, and Back or a tap elsewhere closes them', async () => {
    render(NativeApp, { props: { host: mockHost(['LAPTOP'], []) } })
    const row = (await within(await group('LAPTOP')).findByText('Fix the flaky parser test')).closest('li')!
    const more = within(row).getByRole('button', { name: 'Rename, archive or delete' })
    await fireEvent.click(more)
    expect(more).toHaveAttribute('aria-expanded', 'true')
    expect(row).toHaveClass('open')
    history.back()
    await waitFor(() => expect(row).not.toHaveClass('open'))
    await fireEvent.click(more)
    await fireEvent.pointerDown(document.body)
    expect(row).not.toHaveClass('open')
    await fireEvent.click(more)
    await fireEvent.click(within(row).getByRole('button', { name: 'Rename' }))
    expect(row).not.toHaveClass('open')
    expect(within(row).getByRole('textbox', { name: 'Rename' })).toBeInTheDocument()
  })

  it('opens the session of a tapped notification, on the PC it came from', async () => {
    const host = mockHost(['DESKTOP', 'LAPTOP'], [])
    render(NativeApp, { props: { host } })
    await within(await group('LAPTOP')).findByText('Fix the flaky parser test')
    host.open(`${LAPTOP}~s-code`)
    expect(await screen.findByRole('button', { name: 'Back' })).toBeInTheDocument()
    expect(location.hash).toContain('laptop')
    // And one on the other PC, in its place.
    host.open(`${DESKTOP}~s-code`)
    await waitFor(() => expect(location.hash).toContain('desktop'))
  })

  // slow holds a PC's list back until it's let go.
  function slow(host: ReturnType<typeof mockHost>, name: string) {
    let go = () => {}
    const gate = new Promise<void>(done => (go = done))
    const make = host.backend
    host.backend = (pc, unauthorized) => {
      const b = make(pc, unauthorized)
      return pc.name === name ? { ...b, bootstrap: () => gate.then(() => b.bootstrap()) } : b
    }
    return go
  }

  it('waits for the PC’s list when a tapped notification opened the app', async () => {
    const host = mockHost(['DESKTOP', 'LAPTOP'], [])
    const go = slow(host, 'LAPTOP')
    host.asked = async () => `${LAPTOP}~s-code`
    render(NativeApp, { props: { host } })
    await within(await group('DESKTOP')).findByText('Fix the flaky parser test')
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Back' })).toBeNull()
    go()
    expect(await screen.findByRole('button', { name: 'Back' })).toBeInTheDocument()
    expect(location.hash).toContain('laptop')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('opens the session once its PC answers, after a first try that failed', async () => {
    const host = mockHost(['LAPTOP'], [])
    const make = host.backend
    let up = false
    host.backend = (pc, unauthorized) => {
      const b = make(pc, unauthorized)
      return { ...b, bootstrap: () => (up ? b.bootstrap() : Promise.reject(new Error('no network yet'))) }
    }
    host.asked = async () => `${LAPTOP}~s-code`
    render(NativeApp, { props: { host } })
    const again = await within(await group('LAPTOP')).findByRole('button', { name: 'Try again' })
    expect(screen.queryByRole('alert')).toBeNull()
    up = true
    await fireEvent.click(again)
    expect(await screen.findByRole('button', { name: 'Back' })).toBeInTheDocument()
  })

  it('says so when the session is gone', async () => {
    const host = mockHost(['LAPTOP'], [])
    host.asked = async () => `${LAPTOP}~deleted`
    render(NativeApp, { props: { host } })
    expect(await screen.findByRole('alert', {}, { timeout: 6_000 })).toHaveTextContent('no longer there')
    expect(screen.queryByRole('button', { name: 'Back' })).toBeNull()
  })

  it('pairs with a first PC by its code, and turns its notifications on', async () => {
    const host = mockHost([], [])
    const pair = vi.spyOn(host, 'pair')
    const pushOn = vi.spyOn(host, 'pushOn')
    const reload = vi.spyOn(host, 'reload')
    render(NativeApp, { props: { host } })
    await screen.findByRole('heading', { name: 'Add your first PC' })
    await waitFor(() => expect(screen.getByRole('button', { name: 'Scan the code' })).toBeEnabled())
    await fireEvent.click(screen.getByRole('button', { name: 'Scan the code' }))
    await group('NEWPC')
    expect(pair).toHaveBeenCalledWith('https://newpc.example.ts.net:9871/m/#pair=K7QWM3XRP2', 'Pixel')
    await waitFor(() => expect(pushOn).toHaveBeenCalledWith('newpc.example.ts.net:9871'))
    await waitFor(() => expect(reload).toHaveBeenCalled())
  })

  it('opens one PC’s own Settings, and forgets it', async () => {
    const host = mockHost(['DESKTOP', 'LAPTOP'], [])
    render(NativeApp, { props: { host } })
    await within(await group('LAPTOP')).findByText('Fix the flaky parser test')
    await fireEvent.click(screen.getByRole('button', { name: 'LAPTOP: Settings' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'LAPTOP: Settings' }))
    await fireEvent.click(dialog.getByRole('tab', { name: 'Remote access' }))
    const fold = await dialog.findByRole('button', { name: /^Pairing/ })
    if (fold.getAttribute('aria-expanded') === 'false') await fireEvent.click(fold)
    await fireEvent.click(await dialog.findByRole('button', { name: 'Unpair' }))
    const ask = within(await screen.findByRole('dialog', { name: 'Unpair LAPTOP?' }))
    await fireEvent.click(ask.getByRole('button', { name: 'Unpair' }))
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Sessions on LAPTOP' })).toBeNull())
    await group('DESKTOP')
  })
})

describe('a newer version of the app', () => {
  it('is offered once, and downloaded in the browser', async () => {
    const host = mockHost(['LAPTOP'], [])
    const url = 'https://github.com/harvey-withington/uncli/releases/download/v0.35.0-alpha/uncli-android-0.35.0-alpha.apk'
    host.releases = async () => [{ tag: 'v0.35.0-alpha', files: [{ name: 'uncli-android-0.35.0-alpha.apk', url }] }]
    const openURL = vi.spyOn(host, 'openURL')
    const first = render(NativeApp, { props: { host } })
    await screen.findByText('Version 0.35.0-alpha of this app is out.')
    await fireEvent.click(screen.getByRole('button', { name: 'Download' }))
    expect(openURL).toHaveBeenCalledWith(url)
    await fireEvent.click(screen.getByRole('button', { name: 'Later' }))
    expect(screen.queryByText(/of this app is out/)).toBeNull()
    first.unmount()
    render(NativeApp, { props: { host } })
    await within(await group('LAPTOP')).findByText('Fix the flaky parser test')
    expect(screen.queryByText(/of this app is out/)).toBeNull()
  })
})

describe('unpairing a PC', () => {
  it('works from Your PCs, for one that’s off too, and asks first', async () => {
    const host = mockHost()
    const remove = vi.spyOn(host, 'remove')
    render(NativeApp, { props: { host } })
    await within(await group('SERVER')).findByRole('button', { name: 'Unpair SERVER' })
    await fireEvent.click(screen.getByRole('button', { name: 'PCs' }))
    const list = within(await screen.findByRole('dialog', { name: 'Your PCs' }))
    await fireEvent.click(list.getByRole('button', { name: 'Unpair SERVER' }))
    const ask = within(await screen.findByRole('dialog', { name: 'Unpair SERVER?' }))
    expect(remove).not.toHaveBeenCalled()
    await fireEvent.click(ask.getByRole('button', { name: 'Unpair' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith('server.example.ts.net:9871'))
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Sessions on SERVER' })).toBeNull())
    await group('LAPTOP')
  })
})

describe('the link to Android', () => {
  const pc: PhonePC = { key: DESKTOP, name: 'DESKTOP', base: `https://${DESKTOP}`, device: 'Pixel' }
  let port: Port
  let sent: Record<string, unknown>[]
  const say = (r: object) => port.onmessage!({ data: JSON.stringify(r) })
  const bytes = (s: string) => toBase64(new TextEncoder().encode(s))

  beforeEach(() => {
    sent = []
    port = { onmessage: null, postMessage: m => void sent.push(JSON.parse(m) as Record<string, unknown>) }
  })
  afterEach(() => vi.useRealTimers())

  it('asks for a path on a PC, never an address, and reads the answer in parts', async () => {
    const host = androidHost(port)
    const answer = host.backend(pc, () => {}).pushKey()
    await waitFor(() => expect(sent).toHaveLength(1))
    const ask = sent[0]!
    expect(ask).toMatchObject({ op: 'fetch', pc: DESKTOP, method: 'POST', path: '/rpc' })
    expect(JSON.stringify(ask)).not.toContain('https://')
    say({ id: ask.id, head: { status: 200, headers: { 'content-type': 'application/json' } } })
    say({ id: ask.id, chunk: bytes('{"jsonrpc":"2.0","id":1,') })
    say({ id: ask.id, chunk: bytes('"result":"kéy"}') })
    say({ id: ask.id, end: true })
    expect(await answer).toBe('kéy')
  })

  it('says a PC can’t be reached, and when it no longer knows the phone', async () => {
    const host = androidHost(port)
    const unpaired = vi.fn()
    const b = host.backend(pc, unpaired)
    const first = b.pushKey()
    await waitFor(() => expect(sent).toHaveLength(1))
    say({ id: sent[0]!.id, error: 'timeout' })
    await expect(first).rejects.toThrow(/reach/i)
    const second = b.pushKey()
    await waitFor(() => expect(sent).toHaveLength(2))
    say({ id: sent[1]!.id, head: { status: 401, headers: {} } })
    await expect(second).rejects.toThrow()
    expect(unpaired).toHaveBeenCalled()
  })

  it('unlocks with the phone’s own lock, then makes the change', async () => {
    const host = androidHost(port)
    const off = host.backend(pc, () => {}).revokeDevice('d2')
    // reply answers the nth message, a call to the PC, and says which it was.
    const reply = async (n: number, result: object) => {
      await waitFor(() => expect(sent).toHaveLength(n))
      const ask = sent[n - 1]!
      say({ id: ask.id, head: { status: 200, headers: { 'content-type': 'application/json' } } })
      say({ id: ask.id, chunk: bytes(JSON.stringify({ jsonrpc: '2.0', id: 1, ...result })), end: true })
      return (JSON.parse(atob(String(ask.body))) as { method: string; params: unknown[] })
    }
    expect((await reply(1, { error: { code: -32001, message: 'locked' } })).method).toBe('RevokeDevice')
    expect((await reply(2, { result: { challenge: 'Y2g', host: 'desktop.example.ts.net', credential: '', device: 'd1', name: 'Pixel' } })).method).toBe('UnlockStart')
    await waitFor(() => expect(sent).toHaveLength(3))
    expect(sent[2]).toMatchObject({ op: 'unlock', pc: DESKTOP, challenge: 'Y2g', host: 'desktop.example.ts.net', credential: '' })
    const answer = { credential: 'a', clientData: 'b', authData: 'c', key: 'd' }
    say({ id: sent[2]!.id, ok: answer })
    expect(await reply(4, { result: null })).toMatchObject({ method: 'UnlockFinish', params: [answer] })
    expect((await reply(5, { result: null })).method).toBe('RevokeDevice')
    await off
  })

  it('makes no change when the phone isn’t unlocked', async () => {
    const host = androidHost(port)
    const off = host.backend(pc, () => {}).revokeDevice('d2')
    off.catch(() => {})
    for (const [n, result] of [[1, { error: { code: -32001, message: 'locked' } }], [2, { result: { challenge: 'Y2g', host: 'h', credential: 'a', device: 'd1', name: 'Pixel' } }]] as const) {
      await waitFor(() => expect(sent).toHaveLength(n))
      say({ id: sent[n - 1]!.id, head: { status: 200, headers: { 'content-type': 'application/json' } } })
      say({ id: sent[n - 1]!.id, chunk: bytes(JSON.stringify({ jsonrpc: '2.0', id: 1, ...result })), end: true })
    }
    await waitFor(() => expect(sent).toHaveLength(3))
    say({ id: sent[2]!.id, error: 'Not unlocked, so nothing was changed.' })
    await expect(off).rejects.toThrow('Not unlocked')
    expect(sent).toHaveLength(3)
  })

  it('follows a PC’s events, and stops the request with the subscription', async () => {
    const host = androidHost(port)
    const changed = vi.fn()
    const off = host.backend(pc, () => {}).subscribe({ sessionEvent: () => {}, sessionChanged: () => {}, pageChanged: () => {}, cliProgress: () => {}, cliStatus: () => {}, sessionDeleted: changed })
    await waitFor(() => expect(sent).toHaveLength(1))
    const id = sent[0]!.id
    expect(sent[0]).toMatchObject({ path: '/events?trace=tail', method: 'GET' })
    say({ id, head: { status: 200, headers: { 'content-type': 'text/event-stream' } } })
    say({ id, chunk: bytes('id: 1\nevent: session:deleted\ndata: "s1"\n\n') })
    await waitFor(() => expect(changed).toHaveBeenCalledWith('s1'))
    off()
    await waitFor(() => expect(sent.at(-1)).toMatchObject({ op: 'abort', request: id }))
  })
})
