import type { CallToolResult, McpContent, ReadResourceResult, ViewResourceMeta } from './api'
import { sandboxDoc } from './artifacts'

// MCP Apps (decision 0044): an MCP tool's view is HTML from its server (a
// ui:// resource) that shows the tool's result. It runs in an iframe with
// an opaque origin (sandbox="allow-scripts", no allow-same-origin), so it
// can't reach UNCLI's page, storage or bridge, under a policy built from
// the domains its server declared, and speaks to UNCLI only through
// postMessage, in MCP Apps' JSON-RPC (ViewBridge). What it asks for goes
// to its own server through the session's CLI.

export const VIEW_MIME = 'text/html;profile=mcp-app'
export const APPS_PROTOCOL = '2026-01-26' // the MCP Apps spec UNCLI follows

export interface ViewDoc {
  html: string
  meta: ViewResourceMeta
}

// viewDoc is the view's HTML and its _meta.ui from the server's answer:
// the first content that is HTML, as text or base64.
export function viewDoc(r: ReadResourceResult): ViewDoc {
  const c = r.contents?.find(x => x.mimeType === VIEW_MIME || (x.mimeType ?? '').startsWith('text/html')) ?? r.contents?.[0]
  if (!c) throw new Error('the server sent no view')
  let html = c.text
  if (html === undefined && c.blob !== undefined) {
    const bin = atob(c.blob)
    html = new TextDecoder().decode(Uint8Array.from(bin, ch => ch.charCodeAt(0)))
  }
  if (!html) throw new Error('the server sent an empty view')
  return { html, meta: c._meta?.ui ?? {} }
}

// A source a server may declare: an https or wss origin, maybe with a
// wildcard subdomain (https://*.example.com). Anything else is dropped, so
// a declared value can't add keywords or directives to the policy.
const SOURCE = /^(https|wss):\/\/(\*\.)?[a-z0-9.-]+(:\d+)?$/i

function sources(list: string[] | undefined): string[] {
  return (list ?? []).map(s => s.trim().replace(/\/+$/, '')).filter(s => SOURCE.test(s))
}

// viewCSP is the policy a view runs under: MCP Apps' restrictive default
// (inline scripts and styles, data: media, no network) widened only by the
// domains its server declared, each to what it was declared for.
export function viewCSP(csp: ViewResourceMeta['csp']): string {
  const res = sources(csp?.resourceDomains)
  const plus = (base: string, extra: string[]) => [base, ...extra].join(' ')
  const connect = sources(csp?.connectDomains)
  const frames = sources(csp?.frameDomains)
  const base = sources(csp?.baseUriDomains)
  return [
    "default-src 'none'",
    plus("script-src 'unsafe-inline'", res),
    plus("style-src 'unsafe-inline'", res),
    plus('img-src data: blob:', res),
    plus('font-src data:', res),
    plus('media-src data: blob:', res),
    connect.length ? `connect-src ${connect.join(' ')}` : "connect-src 'none'",
    frames.length ? `frame-src ${frames.join(' ')}` : "frame-src 'none'",
    base.length ? `base-uri ${base.join(' ')}` : "base-uri 'none'",
    "form-action 'none'",
    "object-src 'none'",
  ].join('; ')
}

// viewSrcdoc is the view's document for its iframe, under its policy. The
// app's scheme and style variables come first, so a view that doesn't
// apply the host's styles itself still matches light or dark; its own
// rules, later, win.
export function viewSrcdoc(doc: ViewDoc, theme: 'light' | 'dark', variables: Record<string, string> = {}): string {
  const safe = Object.entries(variables).filter(([k, v]) => /^--[a-z0-9-]+$/.test(k) && !/[<>{};]/.test(v))
  const root = [`color-scheme: ${theme}`, ...safe.map(([k, v]) => `${k}: ${v}`)].join('; ')
  return sandboxDoc(doc.html, true, viewCSP(doc.meta.csp), `:root { ${root} }`)
}

// contentText is the text of MCP content blocks (one block or several).
export function contentText(content: McpContent | McpContent[] | undefined): string {
  const list = Array.isArray(content) ? content : content ? [content] : []
  return list
    .filter(c => c.type === 'text' && typeof c.text === 'string')
    .map(c => c.text)
    .join('\n')
    .trim()
}

// MCP Apps' standard style variables, from UNCLI's tokens, so a view can
// match the app (light or dark, its fonts and corners).
const STYLE_TOKENS: Record<string, string> = {
  '--color-background-primary': '--surface',
  '--color-background-secondary': '--surface-2',
  '--color-background-tertiary': '--surface-3',
  '--color-text-primary': '--text',
  '--color-text-secondary': '--text-muted',
  '--color-text-tertiary': '--text-faint',
  '--color-text-danger': '--danger',
  '--color-text-success': '--success',
  '--color-text-warning': '--warning',
  '--color-border-primary': '--border',
  '--color-border-secondary': '--border-strong',
  '--color-ring-primary': '--accent',
  '--font-sans': '--font',
  '--font-mono': '--mono',
  '--border-radius-sm': '--radius-sm',
  '--border-radius-md': '--radius',
  '--border-radius-lg': '--radius-lg',
  '--shadow-sm': '--shadow-sm',
  '--shadow-md': '--shadow-md',
  '--shadow-lg': '--shadow-lg',
}

// viewStyles reads UNCLI's tokens (token: its value where the view is
// shown) into MCP Apps' variables, leaving out any that aren't set.
export function viewStyles(token: (name: string) => string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [name, ours] of Object.entries(STYLE_TOKENS)) {
    const v = token(ours).trim()
    if (v) out[name] = v
  }
  return out
}

// What UNCLI tells a view about where it is shown (MCP Apps' hostContext).
export interface HostContext {
  theme: 'light' | 'dark'
  displayMode: 'inline'
  availableDisplayModes: ['inline']
  locale: string
  timeZone: string
  platform: 'desktop' | 'mobile' | 'web'
  containerDimensions: { maxHeight: number }
  styles?: { variables: Record<string, string> }
  toolInfo?: { id: string; tool: { name: string } }
}

// What a view's requests are carried out with (the card supplies these).
export interface ViewHost {
  post(message: object): void // to the view's window
  context(): HostContext
  callTool(name: string, args: Record<string, unknown>): Promise<CallToolResult>
  readResource(uri: string): Promise<ReadResourceResult>
  openLink(url: string): void
  message(text: string): Promise<void> // a message from the user, sent to the session
  updateContext(text: string): Promise<void> // what the model should know with the next turn
  resize(height: number): void
  proxyReady?(): void // the sandbox proxy (Backend.viewFrame) waits for the view's HTML
}

interface RpcMessage {
  jsonrpc: '2.0'
  id?: number | string
  method?: string
  params?: Record<string, unknown>
  result?: unknown
  error?: { code: number; message: string }
}

const METHOD_NOT_FOUND = -32601
const INVALID_PARAMS = -32602
const REFUSED = -32000

class RpcError extends Error {
  constructor(
    readonly code: number,
    message: string,
  ) {
    super(message)
  }
}

// ViewBridge speaks MCP Apps' protocol with one view: it answers the
// view's requests through the host, and sends it the tool call's
// arguments and result once it has initialized (never before, as the spec
// requires), arguments first.
export class ViewBridge {
  private ready = false
  private input: Record<string, unknown> | undefined
  private result: CallToolResult | undefined
  private sentInput = false
  private sentResult = false
  private next = 1
  private waiting = new Map<number, (v: unknown) => void>()

  constructor(
    private host: ViewHost,
    private hostInfo: { name: string; version: string },
  ) {}

  // setInput and setResult give the view the tool call's arguments and
  // result, now or once it has initialized.
  setInput(args: Record<string, unknown> | undefined) {
    if (args === undefined || this.sentInput) return
    this.input = args
    this.flush()
  }

  setResult(result: CallToolResult | undefined) {
    if (result === undefined || this.sentResult) return
    this.result = result
    this.flush()
  }

  // cancelled tells the view the call won't finish (it was stopped, or
  // denied).
  cancelled(reason: string) {
    if (this.ready && !this.sentResult) {
      this.sentResult = true
      this.notify('ui/notifications/tool-cancelled', { reason })
    }
  }

  contextChanged(partial: Partial<HostContext>) {
    if (this.ready) this.notify('ui/notifications/host-context-changed', partial)
  }

  // teardown asks the view to finish before it goes, waiting a moment at most.
  async teardown(reason: string): Promise<void> {
    if (!this.ready) return
    const id = this.next++
    const done = new Promise<unknown>(resolve => this.waiting.set(id, resolve))
    this.host.post({ jsonrpc: '2.0', id, method: 'ui/resource-teardown', params: { reason } })
    await Promise.race([done, new Promise(r => setTimeout(r, 500))])
    this.waiting.delete(id)
  }

  // receive handles a message from the view's window.
  receive(data: unknown) {
    if (!data || typeof data !== 'object') return
    const m = data as RpcMessage
    if (m.jsonrpc !== '2.0') return
    if (m.method === undefined) {
      // A response to one of UNCLI's requests.
      if (typeof m.id === 'number') this.waiting.get(m.id)?.(m.result)
      return
    }
    if (m.id === undefined) {
      this.notification(m.method, m.params ?? {})
      return
    }
    const id = m.id
    this.request(m.method, m.params ?? {}).then(
      result => this.host.post({ jsonrpc: '2.0', id, result }),
      (e: unknown) => {
        const code = e instanceof RpcError ? e.code : REFUSED
        this.host.post({ jsonrpc: '2.0', id, error: { code, message: e instanceof Error ? e.message : String(e) } })
      },
    )
  }

  private notification(method: string, params: Record<string, unknown>) {
    switch (method) {
      case 'ui/notifications/initialized':
        this.ready = true
        this.flush()
        return
      case 'ui/notifications/sandbox-proxy-ready':
        this.host.proxyReady?.()
        return
      case 'ui/notifications/size-changed':
        if (typeof params.height === 'number' && params.height > 0) this.host.resize(params.height)
        return
    }
    // Others (notifications/message, a view's own logging) need nothing.
  }

  private async request(method: string, p: Record<string, unknown>): Promise<unknown> {
    switch (method) {
      case 'ui/initialize':
        return {
          protocolVersion: APPS_PROTOCOL,
          hostInfo: this.hostInfo,
          hostCapabilities: { openLinks: {}, serverTools: {}, serverResources: {}, logging: {}, updateModelContext: {}, message: {} },
          hostContext: this.host.context(),
        }
      case 'ping':
        return {}
      case 'tools/call': {
        if (typeof p.name !== 'string' || !p.name) throw new RpcError(INVALID_PARAMS, 'tools/call needs a tool name')
        const args = p.arguments && typeof p.arguments === 'object' ? (p.arguments as Record<string, unknown>) : {}
        return this.host.callTool(p.name, args)
      }
      case 'resources/read':
        if (typeof p.uri !== 'string') throw new RpcError(INVALID_PARAMS, 'resources/read needs a uri')
        return this.host.readResource(p.uri)
      case 'ui/open-link': {
        const url = typeof p.url === 'string' ? p.url : ''
        if (!/^https?:\/\//i.test(url)) throw new RpcError(REFUSED, 'Invalid URL')
        this.host.openLink(url)
        return {}
      }
      case 'ui/message': {
        const text = contentText(p.content as McpContent | McpContent[] | undefined)
        if (!text) throw new RpcError(REFUSED, 'Invalid message format')
        await this.host.message(text)
        return {}
      }
      case 'ui/update-model-context': {
        let text = contentText(p.content as McpContent[] | undefined)
        if (!text && p.structuredContent !== undefined) text = JSON.stringify(p.structuredContent)
        await this.host.updateContext(text)
        return {}
      }
      case 'ui/request-display-mode':
        return { mode: 'inline' } // the only one UNCLI shows views in
    }
    throw new RpcError(METHOD_NOT_FOUND, `Method not found: ${method}`)
  }

  private flush() {
    if (!this.ready) return
    if (!this.sentInput && this.input !== undefined) {
      this.sentInput = true
      this.notify('ui/notifications/tool-input', { arguments: this.input })
    }
    if (!this.sentResult && this.result !== undefined) {
      if (!this.sentInput) {
        this.sentInput = true
        this.notify('ui/notifications/tool-input', { arguments: {} })
      }
      this.sentResult = true
      this.notify('ui/notifications/tool-result', this.result)
    }
  }

  private notify(method: string, params: unknown) {
    this.host.post({ jsonrpc: '2.0', method, params })
  }
}
