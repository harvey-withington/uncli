import type { CallToolResult, ReadResourceResult, TraceItem } from '../types.js'

// MCP Apps (decision 0044): 'weather in <city>' calls a tool with a view,
// the one the fixture server (testdata/streams/claude/mcp-apps.mjs) has,
// so the card can be seen without a CLI. Its view calls refresh and asks
// a follow-up, as the real one does.
export const MOCK_VIEW_URI = 'ui://apps/weather'
const temps: Record<string, number> = { Porto: 18, Lisbon: 21, Oslo: 4 }

export function mockForecast(city: string, refreshed = false): CallToolResult {
  const temp = temps[city] ?? 15
  return {
    content: [{ type: 'text', text: `${city}: ${temp}°C${refreshed ? ' (refreshed)' : ''}` }],
    structuredContent: { city, temp, refreshed },
  }
}

// mockWeather is the tool call a 'weather in <city>' turn makes, or null.
export function mockWeather(text: string, n: number): TraceItem | null {
  const word = /\bweather in (\w+)/i.exec(text)?.[1]
  if (!word) return null
  const city = word.charAt(0).toUpperCase() + word.slice(1).toLowerCase()
  return {
    id: `toolu_view_${n}`, name: 'mcp__apps__weather', summary: 'mcp__apps__weather', done: true, ok: true,
    output: `${city}: ${temps[city] ?? 15}°C`, approved: 'looks',
    view: { server: 'apps', uri: MOCK_VIEW_URI, input: { city }, result: mockForecast(city) },
  }
}

export function mockReadView(server: string, uri: string): ReadResourceResult {
  if (server !== 'apps' || uri !== MOCK_VIEW_URI) throw new Error(`${server} has no resource ${uri}`)
  return { contents: [{ uri, mimeType: 'text/html;profile=mcp-app', text: VIEW_HTML, _meta: { ui: { prefersBorder: true, csp: {} } } }] }
}

export function mockCallViewTool(server: string, tool: string, args: Record<string, unknown>): CallToolResult {
  if (server !== 'apps' || tool !== 'refresh') throw new Error(`${server} has no tool ${tool} that its views may call`)
  return mockForecast(String(args.city ?? 'Porto'), true)
}

const VIEW_HTML = "<!doctype html>\n<html><head><style>\n  body { margin: 0; font: 14px var(--font-sans, system-ui); color: var(--color-text-primary, #222); background: transparent; }\n  .card { padding: 14px 16px; display: flex; gap: 14px; align-items: center; }\n  .temp { font-size: 30px; font-weight: 600; }\n  .city { color: var(--color-text-secondary, #666); }\n  button { font: inherit; padding: 4px 10px; border-radius: var(--border-radius-sm, 6px); border: 1px solid var(--color-border-primary, #ccc); background: var(--color-background-secondary, #f4f4f4); color: inherit; cursor: pointer; }\n  .actions { margin-left: auto; display: flex; gap: 6px; }\n</style></head><body>\n<div class=\"card\"><div><div class=\"temp\" id=\"temp\">…</div><div class=\"city\" id=\"city\">Waiting for the forecast</div></div>\n<div class=\"actions\"><button id=\"refresh\">Refresh</button><button id=\"ask\">Ask about it</button></div></div>\n<script>\n  let next = 1, city = ''\n  const waiting = {}\n  const post = m => window.parent.postMessage(Object.assign({ jsonrpc: '2.0' }, m), '*')\n  const request = (method, params) => new Promise((resolve, reject) => { const id = next++; waiting[id] = { resolve, reject }; post({ id, method, params }) })\n  // As MCP Apps' SDK does: the host's theme and style variables on :root.\n  const style = c => {\n    if (!c) return\n    if (c.theme) document.documentElement.style.colorScheme = c.theme\n    for (const [k, v] of Object.entries((c.styles && c.styles.variables) || {})) document.documentElement.style.setProperty(k, v)\n  }\n  const show = r => {\n    const s = r && r.structuredContent\n    if (!s) return\n    city = s.city\n    document.getElementById('temp').textContent = s.temp + '°C'\n    document.getElementById('city').textContent = s.city + (s.refreshed ? ' (refreshed)' : '')\n  }\n  window.addEventListener('message', e => {\n    const m = e.data\n    if (!m || m.jsonrpc !== '2.0') return\n    if (m.id !== undefined && waiting[m.id]) { const w = waiting[m.id]; delete waiting[m.id]; m.error ? w.reject(m.error) : w.resolve(m.result); return }\n    if (m.method === 'ui/notifications/tool-input') city = (m.params.arguments || {}).city || city\n    if (m.method === 'ui/notifications/tool-result') show(m.params)\n    if (m.method === 'ui/notifications/host-context-changed') style(m.params)\n    if (m.method === 'ui/resource-teardown') post({ id: m.id, result: {} })\n  })\n  document.getElementById('refresh').onclick = () => request('tools/call', { name: 'refresh', arguments: { city } }).then(show, e => { document.getElementById('city').textContent = 'Refresh failed: ' + (e.message || e) })\n  document.getElementById('ask').onclick = () => request('ui/message', { role: 'user', content: { type: 'text', text: 'What should I wear in ' + city + ' today?' } })\n  request('ui/initialize', { protocolVersion: '2026-01-26', appInfo: { name: 'weather', version: '1.0.0' }, appCapabilities: {} }).then(r => {\n    style(r && r.hostContext)\n    post({ method: 'ui/notifications/initialized', params: {} })\n    post({ method: 'ui/notifications/size-changed', params: { width: document.body.scrollWidth, height: document.body.scrollHeight } })\n  })\n</script></body></html>"
