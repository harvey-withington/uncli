import { describe, expect, it } from 'vitest'
import type { MCPServer } from './api'
import { needOf, statusKey } from './mcp'

describe('mcp', () => {
  const drive: MCPServer = { name: 'Drive', status: 'needs-auth', tools: 0 }

  it('says what a server needs from the user', () => {
    expect(needOf(drive)).toBe('sign-in')
    expect(needOf({ ...drive, status: 'failed' })).toBe('failed')
    expect(needOf({ ...drive, signing: true })).toBe('signing')
    expect(needOf({ ...drive, status: 'connected', tools: 4 })).toBeNull()
  })

  it('treats a server the user turned off as off, whatever its CLI still says', () => {
    const off = { ...drive, off: true }
    expect(needOf(off)).toBeNull()
    expect(statusKey(off)).toBe('mcp.status.disabled')
    expect(statusKey({ ...off, signing: true })).toBe('mcp.status.disabled')
  })

  it('says a server the app replaces is left out, and needs nothing', () => {
    const replaced = { ...drive, replaced: true, off: true }
    expect(needOf(replaced)).toBeNull()
    expect(statusKey(replaced)).toBe('mcp.status.replaced')
  })

  it('calls a connected server whose tools are not counted yet just connected', () => {
    expect(statusKey({ ...drive, status: 'connected', uncounted: true })).toBe('mcp.status.connectedUncounted')
    expect(statusKey({ ...drive, status: 'connected' })).toBe('mcp.status.connected')
  })

  it("leaves the app's own servers to the app, but a reconnect it allows", () => {
    const host = { ...drive, host: true }
    expect(needOf(host)).toBeNull()
    expect(needOf({ ...host, status: 'failed' })).toBeNull()
    expect(needOf({ ...host, status: 'failed', reconnect: true })).toBe('failed')
  })
})
