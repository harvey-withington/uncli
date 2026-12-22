// A small MCP server over stdio for the MCP Apps fixtures (mcp-apps-*):
// weather has a view (_meta.ui.resourceUri ui://apps/weather, served as
// text/html;profile=mcp-app) and answers with structuredContent; refresh
// only its views may call (visibility ["app"]); offered says what the
// client offered at initialize, so a fixture shows whether views were.
// The view speaks MCP Apps' postMessage protocol by hand (no SDK): it
// initializes, shows the tool's result, calls refresh, asks a follow-up
// (ui/message) and reports its size. mcp-apps.json starts it.
import { createInterface } from 'node:readline'

const send = msg => process.stdout.write(JSON.stringify({ jsonrpc: '2.0', ...msg }) + '\n')
const view = 'ui://apps/weather'
const temps = { Porto: 18, Lisbon: 21, Oslo: 4 }
let offered = {}

const tools = [
  {
    name: 'weather', description: 'Show the weather in a city as a card.',
    inputSchema: { type: 'object', properties: { city: { type: 'string' } }, required: ['city'] },
    annotations: { readOnlyHint: true }, _meta: { ui: { resourceUri: view }, 'ui/resourceUri': view },
  },
  {
    name: 'refresh', description: 'Fetch the weather again (for the card).',
    inputSchema: { type: 'object', properties: { city: { type: 'string' } }, required: ['city'] },
    annotations: { readOnlyHint: true }, _meta: { ui: { resourceUri: view, visibility: ['app'] } },
  },
  {
    name: 'offered', description: 'Say what the client offered this server.',
    inputSchema: { type: 'object', properties: {} }, annotations: { readOnlyHint: true },
  },
]

const forecast = (city, refreshed) => {
  const temp = temps[city] ?? 15
  return {
    content: [{ type: 'text', text: `${city}: ${temp}°C${refreshed ? ' (refreshed)' : ''}` }],
    structuredContent: { city, temp, refreshed: !!refreshed },
  }
}

const html = `<!doctype html>
<html><head><style>
  body { margin: 0; font: 14px var(--font-sans, system-ui); color: var(--color-text-primary, #222); background: transparent; }
  .card { padding: 14px 16px; display: flex; gap: 14px; align-items: center; }
  .temp { font-size: 30px; font-weight: 600; }
  .city { color: var(--color-text-secondary, #666); }
  button { font: inherit; padding: 4px 10px; border-radius: var(--border-radius-sm, 6px); border: 1px solid var(--color-border-primary, #ccc); background: var(--color-background-secondary, #f4f4f4); color: inherit; cursor: pointer; }
  .actions { margin-left: auto; display: flex; gap: 6px; }
</style></head><body>
<div class="card"><div><div class="temp" id="temp">…</div><div class="city" id="city">Waiting for the forecast</div></div>
<div class="actions"><button id="refresh">Refresh</button><button id="ask">Ask about it</button></div></div>
<script>
  let next = 1, city = ''
  const waiting = {}
  const post = m => window.parent.postMessage(Object.assign({ jsonrpc: '2.0' }, m), '*')
  const request = (method, params) => new Promise((resolve, reject) => { const id = next++; waiting[id] = { resolve, reject }; post({ id, method, params }) })
  // As MCP Apps' SDK does: the host's theme and style variables on :root.
  const style = c => {
    if (!c) return
    if (c.theme) document.documentElement.style.colorScheme = c.theme
    for (const [k, v] of Object.entries((c.styles && c.styles.variables) || {})) document.documentElement.style.setProperty(k, v)
  }
  const show = r => {
    const s = r && r.structuredContent
    if (!s) return
    city = s.city
    document.getElementById('temp').textContent = s.temp + '°C'
    document.getElementById('city').textContent = s.city + (s.refreshed ? ' (refreshed)' : '')
  }
  window.addEventListener('message', e => {
    const m = e.data
    if (!m || m.jsonrpc !== '2.0') return
    if (m.id !== undefined && waiting[m.id]) { const w = waiting[m.id]; delete waiting[m.id]; m.error ? w.reject(m.error) : w.resolve(m.result); return }
    if (m.method === 'ui/notifications/tool-input') city = (m.params.arguments || {}).city || city
    if (m.method === 'ui/notifications/tool-result') show(m.params)
    if (m.method === 'ui/notifications/host-context-changed') style(m.params)
    if (m.method === 'ui/resource-teardown') post({ id: m.id, result: {} })
  })
  document.getElementById('refresh').onclick = () => request('tools/call', { name: 'refresh', arguments: { city } }).then(show, e => { document.getElementById('city').textContent = 'Refresh failed: ' + (e.message || e) })
  document.getElementById('ask').onclick = () => request('ui/message', { role: 'user', content: { type: 'text', text: 'What should I wear in ' + city + ' today?' } })
  request('ui/initialize', { protocolVersion: '2026-01-26', appInfo: { name: 'weather', version: '1.0.0' }, appCapabilities: {} }).then(r => {
    style(r && r.hostContext)
    post({ method: 'ui/notifications/initialized', params: {} })
    post({ method: 'ui/notifications/size-changed', params: { width: document.body.scrollWidth, height: document.body.scrollHeight } })
  })
</script></body></html>`

createInterface({ input: process.stdin }).on('line', line => {
  let msg
  try { msg = JSON.parse(line) } catch { return }
  if (msg.id === undefined) return
  const p = msg.params ?? {}
  switch (msg.method) {
    case 'initialize':
      offered = p.capabilities ?? {}
      return send({ id: msg.id, result: { protocolVersion: p.protocolVersion ?? '2025-11-25', capabilities: { tools: {}, resources: {}, extensions: { 'io.modelcontextprotocol/ui': {} } }, serverInfo: { name: 'apps', version: '1.0.0' } } })
    case 'tools/list':
      return send({ id: msg.id, result: { tools } })
    case 'resources/list':
      return send({ id: msg.id, result: { resources: [{ uri: view, name: 'weather', mimeType: 'text/html;profile=mcp-app' }] } })
    case 'resources/read':
      if (p.uri !== view) return send({ id: msg.id, error: { code: -32002, message: `no resource ${p.uri}` } })
      return send({ id: msg.id, result: { contents: [{ uri: view, mimeType: 'text/html;profile=mcp-app', text: html, _meta: { ui: { prefersBorder: true, csp: {} } } }] } })
    case 'tools/call': {
      const args = p.arguments ?? {}
      switch (p.name) {
        case 'weather': return send({ id: msg.id, result: forecast(args.city ?? 'Porto') })
        case 'refresh': return send({ id: msg.id, result: forecast(args.city ?? 'Porto', true) })
        case 'offered': return send({ id: msg.id, result: { content: [{ type: 'text', text: 'offered: ' + JSON.stringify(offered.extensions ?? {}) }] } })
      }
      return send({ id: msg.id, error: { code: -32602, message: `no tool ${p.name}` } })
    }
    default:
      return send({ id: msg.id, error: { code: -32601, message: `no method ${msg.method}` } })
  }
})
