import { describe, expect, it, vi } from 'vitest'
import type { CallToolResult } from './api'
import { contentText, viewCSP, viewDoc, viewStyles, ViewBridge, type HostContext, type ViewHost } from './mcpapps'

const context: HostContext = {
  theme: 'dark', displayMode: 'inline', availableDisplayModes: ['inline'], locale: 'en', timeZone: 'UTC',
  platform: 'desktop', containerDimensions: { maxHeight: 640 },
}

function harness(over: Partial<ViewHost> = {}) {
  const posted: Record<string, unknown>[] = []
  const host: ViewHost = {
    post: m => posted.push(m as Record<string, unknown>),
    context: () => context,
    callTool: async (name, args) => ({ content: [{ type: 'text', text: `${name} ${JSON.stringify(args)}` }] }),
    readResource: async uri => ({ contents: [{ uri, text: '<p>x</p>' }] }),
    openLink: vi.fn(),
    message: vi.fn(async () => {}),
    updateContext: vi.fn(async () => {}),
    resize: vi.fn(),
    ...over,
  }
  const bridge = new ViewBridge(host, { name: 'UNCLI', version: 'test' })
  const answer = async (id: number) => {
    await vi.waitFor(() => expect(posted.some(m => m.id === id)).toBe(true))
    return posted.find(m => m.id === id) as { result?: Record<string, unknown>; error?: { code: number; message: string } }
  }
  return { posted, host, bridge, answer, methods: () => posted.filter(m => m.method).map(m => m.method) }
}

const result: CallToolResult = { content: [{ type: 'text', text: 'Porto: 18°C' }], structuredContent: { city: 'Porto', temp: 18 } }

describe('viewDoc', () => {
  it('takes the HTML content, as text or base64, with its _meta.ui', () => {
    const d = viewDoc({ contents: [{ uri: 'ui://a/b', mimeType: 'text/html;profile=mcp-app', text: '<h1>Hi</h1>', _meta: { ui: { prefersBorder: true } } }] })
    expect(d).toEqual({ html: '<h1>Hi</h1>', meta: { prefersBorder: true } })
    expect(viewDoc({ contents: [{ uri: 'ui://a/b', mimeType: 'text/html;profile=mcp-app', blob: btoa('<p>°</p>'.replace('°', '\u00c2\u00b0')) }] }).html).toBe('<p>°</p>')
  })
  it('refuses an answer with no view', () => {
    expect(() => viewDoc({ contents: [] })).toThrow()
    expect(() => viewDoc({ contents: [{ uri: 'ui://a/b', text: '' }] })).toThrow()
  })
})

describe('viewCSP', () => {
  it('allows no network unless the server declared it', () => {
    const p = viewCSP(undefined)
    expect(p).toContain("default-src 'none'")
    expect(p).toContain("connect-src 'none'")
    expect(p).toContain("script-src 'unsafe-inline'")
    expect(p).not.toContain('https:')
  })
  it('widens each directive by its declared domains, and drops anything else', () => {
    const p = viewCSP({
      connectDomains: ['https://api.example.com', "'unsafe-eval'", 'https://x.com; script-src *'],
      resourceDomains: ['https://*.cdn.example.com/'],
      frameDomains: ['http://insecure.example.com'],
    })
    expect(p).toContain('connect-src https://api.example.com;')
    expect(p).toContain("script-src 'unsafe-inline' https://*.cdn.example.com;")
    expect(p).toContain('img-src data: blob: https://*.cdn.example.com;')
    expect(p).toContain("frame-src 'none'")
    expect(p).not.toContain('unsafe-eval')
    expect(p.split(';').filter(d => d.trim().startsWith('script-src'))).toHaveLength(1)
  })
})

describe('contentText and viewStyles', () => {
  it('joins text blocks, one block or several', () => {
    expect(contentText({ type: 'text', text: 'hi' })).toBe('hi')
    expect(contentText([{ type: 'text', text: 'a' }, { type: 'image', data: 'x' }, { type: 'text', text: 'b' }])).toBe('a\nb')
    expect(contentText(undefined)).toBe('')
  })
  it("maps UNCLI's tokens to MCP Apps' variables, leaving out unset ones", () => {
    const s = viewStyles(n => ({ '--text': '#eee', '--font': 'Inter' })[n] ?? '')
    expect(s).toEqual({ '--color-text-primary': '#eee', '--font-sans': 'Inter' })
  })
})

describe('ViewBridge', () => {
  it('answers initialize, then sends the arguments before the result, only once initialized', async () => {
    const { bridge, posted, answer, methods } = harness()
    bridge.setResult(result)
    bridge.setInput({ city: 'Porto' })
    bridge.receive({ jsonrpc: '2.0', id: 1, method: 'ui/initialize', params: { protocolVersion: '2026-01-26', appCapabilities: {} } })
    const init = await answer(1)
    expect(init.result).toMatchObject({ protocolVersion: '2026-01-26', hostInfo: { name: 'UNCLI' }, hostContext: { theme: 'dark', displayMode: 'inline' } })
    expect(methods()).toEqual([]) // nothing before initialized
    bridge.receive({ jsonrpc: '2.0', method: 'ui/notifications/initialized', params: {} })
    expect(methods()).toEqual(['ui/notifications/tool-input', 'ui/notifications/tool-result'])
    expect(posted.find(m => m.method === 'ui/notifications/tool-input')?.params).toEqual({ arguments: { city: 'Porto' } })
    bridge.setResult(result) // once only
    bridge.cancelled('stopped') // too late: it finished
    expect(methods()).toHaveLength(2)
  })

  it("passes the view's calls and reads to its host, and their errors back as errors", async () => {
    const { bridge, answer } = harness({ callTool: async () => Promise.reject(new Error('refresh was denied')) })
    bridge.receive({ jsonrpc: '2.0', id: 'a', method: 'tools/call', params: { name: 'refresh', arguments: { city: 'Porto' } } })
    bridge.receive({ jsonrpc: '2.0', id: 2, method: 'resources/read', params: { uri: 'ui://apps/other' } })
    bridge.receive({ jsonrpc: '2.0', id: 3, method: 'tools/call', params: {} })
    bridge.receive({ jsonrpc: '2.0', id: 4, method: 'sampling/createMessage', params: {} })
    await vi.waitFor(async () => expect((await answer(2)).result).toMatchObject({ contents: [{ uri: 'ui://apps/other' }] }))
    expect((await answer(3)).error?.code).toBe(-32602)
    expect((await answer(4)).error?.code).toBe(-32601)
  })

  it('opens only web links, sends messages and context, and sizes the frame', async () => {
    const { bridge, host, answer } = harness()
    bridge.receive({ jsonrpc: '2.0', id: 1, method: 'ui/open-link', params: { url: 'https://example.com/a' } })
    bridge.receive({ jsonrpc: '2.0', id: 2, method: 'ui/open-link', params: { url: 'javascript:alert(1)' } })
    bridge.receive({ jsonrpc: '2.0', id: 3, method: 'ui/message', params: { role: 'user', content: { type: 'text', text: 'What should I wear?' } } })
    bridge.receive({ jsonrpc: '2.0', id: 4, method: 'ui/update-model-context', params: { structuredContent: { city: 'Oslo' } } })
    bridge.receive({ jsonrpc: '2.0', id: 5, method: 'ui/request-display-mode', params: { mode: 'fullscreen' } })
    bridge.receive({ jsonrpc: '2.0', method: 'ui/notifications/size-changed', params: { width: 300, height: 120 } })
    expect((await answer(1)).result).toEqual({})
    expect((await answer(2)).error?.message).toBe('Invalid URL')
    expect(host.openLink).toHaveBeenCalledExactlyOnceWith('https://example.com/a')
    await answer(3)
    expect(host.message).toHaveBeenCalledWith('What should I wear?')
    await answer(4)
    expect(host.updateContext).toHaveBeenCalledWith('{"city":"Oslo"}')
    expect((await answer(5)).result).toEqual({ mode: 'inline' })
    expect(host.resize).toHaveBeenCalledWith(120)
  })

  it('ignores what is not JSON-RPC', () => {
    const { bridge, posted } = harness()
    bridge.receive('hello')
    bridge.receive({ id: 1, method: 'ui/initialize' })
    expect(posted).toEqual([])
  })
})
