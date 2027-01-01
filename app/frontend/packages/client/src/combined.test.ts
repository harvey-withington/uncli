import { describe, expect, it, vi } from 'vitest'
import { combinedBackend } from './combined.js'
import { withServer } from './identity.js'
import { mockBackend } from './mock/index.js'
import type { Backend, Handlers, PeerState, SessionView } from './types.js'

const WORKSHOP = 'workshop.tail0.ts.net:9871'
const STUDIO = 'studio.tail0.ts.net:9871'

const peerState = (key: string, state: PeerState['state']): PeerState =>
  ({ key, url: `https://${key}`, name: key.split('.')[0]!, device: 'd1', state })

// rig: this PC (the mock) paired with workshop (online, its own sessions)
// and studio (offline); each server's raw handlers are kept to play its
// events. slow delays a server's session list by that many ms.
function rig(servers = [peerState(WORKSHOP, 'online'), peerState(STUDIO, 'offline')], slow: Record<string, number> = {}) {
  const local = mockBackend()
  const raw: Record<string, Handlers> = {}
  let localH: Handlers | null = null
  const inner: Record<string, Backend> = {}
  const peers: Record<string, Backend> = {}
  const peerOf = (key: string) => {
    const b = (inner[key] ??= mockBackend({ server: key }))
    b.subscribe = h => { raw[key] = h; return () => { delete raw[key] } }
    const ms = slow[key]
    if (ms) {
      const boot = b.bootstrap
      b.bootstrap = () => new Promise(resolve => setTimeout(() => resolve(boot()), ms))
    }
    return (peers[key] ??= withServer({ ...b, kind: 'http' }, key))
  }
  const base: Backend = {
    ...local,
    remoteServers: async () => servers,
    peer: peerOf,
    subscribe: h => { localH = h; return () => {} },
    cliStatus: vi.fn(local.cliStatus),
  }
  return { b: combinedBackend(base), base, raw, local: () => localH!, inner }
}

const handlers = (over: Partial<Handlers> = {}): Handlers => ({
  sessionEvent: () => {}, sessionChanged: () => {}, pageChanged: () => {}, cliProgress: () => {}, cliStatus: () => {}, ...over,
})

describe('combinedBackend', () => {
  it('lists this PC’s sessions and every online server’s', async () => {
    const { b } = rig()
    const boot = await b.bootstrap()
    const ids = boot.sessions.map(s => s.id)
    expect(ids).toContain('s-code')
    expect(ids).toContain(`${WORKSHOP}~r-build`)
    expect(ids.some(id => id.startsWith(STUDIO))).toBe(false)
  })

  it('tells a server when its session is no longer looked at', async () => {
    const { b, inner } = rig()
    const focus = vi.fn(async (_id: string) => {})
    inner[WORKSHOP] = { ...mockBackend({ server: WORKSHOP }), focus }
    await b.focus(`${WORKSHOP}~r-build`)
    expect(focus.mock.calls).toEqual([['r-build']])
    await b.focus('') // the window lost focus
    expect(focus).toHaveBeenLastCalledWith('')
    await b.focus(`${WORKSHOP}~r-build`)
    await b.focus('s-code') // a session of this PC's instead
    expect(focus).toHaveBeenLastCalledWith('')
    expect(focus).toHaveBeenCalledTimes(4)
  })

  it('sends a session’s calls to its server', async () => {
    const { b } = rig()
    await b.bootstrap()
    const pages = await b.pages(`${WORKSHOP}~r-build`)
    expect(pages[0]?.sessionId).toBe(`${WORKSHOP}~r-build`)
    expect(pages[0]?.question).toMatch(/nightly build/)
    const renamed = await b.rename(`${WORKSHOP}~r-notes`, 'Release notes')
    expect(renamed.id).toBe(`${WORKSHOP}~r-notes`)
    expect((await b.pages('s-code'))[0]?.sessionId).toBe('s-code')
  })

  it('keeps the machine’s state this PC’s', async () => {
    const { b, base } = rig()
    await b.cliStatus(false)
    expect(base.cliStatus).toHaveBeenCalled()
  })

  it('searches and pins across servers', async () => {
    const { b } = rig()
    await b.bootstrap()
    const found = await b.search({ text: 'build' })
    expect(found.hits.some(h => h.sessionId === `${WORKSHOP}~r-build`)).toBe(true)
    const pins = await b.pinned()
    expect(pins.map(p => p.sessionId)).toContain('s-cowork')
  })

  it('passes on a server’s session events, qualified, and none of its machine’s', async () => {
    const { b, raw, inner } = rig()
    const seen: SessionView[] = []
    const cli = vi.fn()
    b.subscribe(handlers({ sessionChanged: v => seen.push(v), cliStatus: cli }))
    await vi.waitFor(() => expect(raw[WORKSHOP]).toBeDefined())
    const v = (await inner[WORKSHOP]!.bootstrap()).sessions[0]!
    raw[WORKSHOP]!.sessionChanged(v)
    raw[WORKSHOP]!.cliStatus({ installed: false, version: '', pinned: '', custom: false, loggedIn: false })
    expect(seen.map(s => s.id)).toEqual([`${WORKSHOP}~${v.id}`])
    expect(cli).not.toHaveBeenCalled()
  })

  it('follows servers added and removed', async () => {
    const { b, raw, local } = rig([peerState(WORKSHOP, 'online')])
    const resync = vi.fn()
    const changed = vi.fn()
    b.subscribe(handlers({ resync, peersChanged: changed }))
    await vi.waitFor(() => expect(raw[WORKSHOP]).toBeDefined())
    local().peersChanged?.([peerState(WORKSHOP, 'online'), peerState(STUDIO, 'connecting')])
    expect(raw[STUDIO]).toBeDefined()
    expect(resync).not.toHaveBeenCalled()
    local().peersChanged?.([peerState(STUDIO, 'online')])
    expect(raw[WORKSHOP]).toBeUndefined()
    expect(resync).toHaveBeenCalledTimes(1) // workshop's sessions leave the list
    expect(changed).toHaveBeenCalledTimes(2)
  })

  it('fetches the list again for a server that came online while it was being fetched', async () => {
    const list = [peerState(WORKSHOP, 'connecting')]
    const { b, base, local } = rig(list)
    const resync = vi.fn()
    b.subscribe(handlers({ resync }))
    let release: (() => void) | null = null
    const own = base.bootstrap
    base.bootstrap = () => new Promise(resolve => { release = () => resolve(own()) })
    const boot = b.bootstrap()
    await vi.waitFor(() => expect(release).not.toBeNull())
    // Its hello came before the window was ready to hear it.
    list[0] = peerState(WORKSHOP, 'online')
    local().peersChanged?.(list)
    base.bootstrap = own
    release!()
    expect((await boot).sessions.some(s => s.id.startsWith(WORKSHOP))).toBe(false)
    expect(resync).toHaveBeenCalledTimes(1)
    // The list fetched again has it, and asks no more.
    expect((await b.bootstrap()).sessions.some(s => s.id.startsWith(WORKSHOP))).toBe(true)
    expect(resync).toHaveBeenCalledTimes(1)
  })

  it('fetches the list again when a slow server answers, once while it stays online', async () => {
    vi.useFakeTimers()
    try {
      const { b, local } = rig([peerState(WORKSHOP, 'online')], { [WORKSHOP]: 6000 })
      const resync = vi.fn()
      b.subscribe(handlers({ resync }))
      const boot = b.bootstrap()
      await vi.advanceTimersByTimeAsync(5000)
      expect((await boot).sessions.some(s => s.id.startsWith(WORKSHOP))).toBe(false)
      await vi.advanceTimersByTimeAsync(1000)
      expect(resync).toHaveBeenCalledTimes(1)
      // Still too slow: left out, and not fetched again and again.
      const again = b.bootstrap()
      await vi.advanceTimersByTimeAsync(6000)
      await again
      expect(resync).toHaveBeenCalledTimes(1)
      // Back online after a drop, it's tried once more.
      local().peersChanged?.([peerState(WORKSHOP, 'offline')])
      local().peersChanged?.([peerState(WORKSHOP, 'online')])
      const third = b.bootstrap()
      await vi.advanceTimersByTimeAsync(6000)
      await third
      expect(resync).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })
})
