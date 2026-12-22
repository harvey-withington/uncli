<script lang="ts">
  import { onDestroy } from 'svelte'
  import type { CallToolResult, TraceItem } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { viewDoc, viewSrcdoc, viewStyles, ViewBridge, type HostContext } from '../lib/mcpapps'
  import { useShell } from '../lib/shell.svelte'
  import Icon from './Icon.svelte'

  // An MCP tool call's view (MCP Apps, decision 0044): its server's HTML,
  // read through the session's CLI, in a frame with an opaque origin and a
  // policy of its own (lib/mcpapps), sized to what it reports. It gets the
  // call's arguments and result; what it asks for goes to its own server's
  // tools (decided as the model's calls are), the browser (web links only),
  // the session (a message from the user, sent or queued) or the model's
  // next turn. A view that can't be read says why, with Try again.
  interface Props {
    sessionId: string
    item: TraceItem
    stopped?: boolean // the turn ended without the call finishing
  }

  let { sessionId, item, stopped = false }: Props = $props()
  const chat = useChat()
  const shell = useShell()
  const view = $derived(item.view!)
  // The tool's name on its server: the CLI's is mcp__<server>__<tool>.
  const tool = $derived(item.name.replace(`mcp__${view.server.replace(/[^A-Za-z0-9_-]/g, '_')}__`, ''))
  const MAX_HEIGHT = 640

  let frame = $state<HTMLIFrameElement | null>(null)
  let srcdoc = $state('')
  let src = $state('') // the sandbox proxy, where the page can't build the frame itself
  let prepared = '' // the view's document, for the proxy once it's ready
  let error = $state('')
  let loading = $state(true)
  let height = $state(140)
  let border = $state(true)
  let bridge: ViewBridge | null = null

  function scheme(): 'light' | 'dark' {
    const s = document.documentElement.getAttribute('data-uncli-scheme')
    if (s === 'light' || s === 'dark') return s
    return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  }

  function styles() {
    const css = getComputedStyle(frame ?? document.documentElement)
    return { variables: viewStyles(n => css.getPropertyValue(n)) }
  }

  function context(): HostContext {
    return {
      theme: scheme(),
      displayMode: 'inline',
      availableDisplayModes: ['inline'],
      locale: navigator.language || 'en',
      timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      platform: window.matchMedia?.('(pointer: coarse)').matches ? 'mobile' : 'desktop',
      containerDimensions: { maxHeight: MAX_HEIGHT },
      styles: styles(),
      toolInfo: { id: item.id, tool: { name: tool } },
    }
  }

  async function say(text: string) {
    const busy = chat.sessions.find(s => s.id === sessionId)?.busy
    if (busy) await chat.queue(text)
    else await chat.send(text)
  }

  function makeBridge() {
    return new ViewBridge(
      {
        post: m => frame?.contentWindow?.postMessage(m, '*'),
        context,
        callTool: (name, args) => chat.backend.callViewTool(sessionId, view.server, name, args),
        readResource: uri => chat.backend.readView(sessionId, view.server, uri),
        openLink: url => {
          if (!chat.openLink?.(url)) void chat.backend.openURL(url)
        },
        message: say,
        updateContext: text => chat.backend.setViewContext(sessionId, item.id, view.server, text),
        resize: h => (height = Math.min(Math.ceil(h), MAX_HEIGHT)),
        proxyReady: () => frame?.contentWindow?.postMessage({ jsonrpc: '2.0', method: 'ui/notifications/sandbox-resource-ready', params: { html: prepared } }, '*'),
      },
      { name: 'UNCLI', version: '1' },
    )
  }

  async function load() {
    loading = true
    error = ''
    srcdoc = ''
    src = ''
    try {
      const doc = viewDoc(await chat.backend.readView(sessionId, view.server, view.uri))
      border = doc.meta.prefersBorder !== false
      bridge = makeBridge()
      bridge.setInput(view.input)
      bridge.setResult(view.result)
      prepared = viewSrcdoc(doc, scheme(), styles().variables)
      const proxy = await chat.backend.viewFrame(sessionId, doc.meta.csp)
      if (proxy) src = proxy
      else srcdoc = prepared
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    } finally {
      loading = false
    }
  }

  // Loaded once per view; a result that comes later is passed on.
  // svelte-ignore state_referenced_locally
  void load()
  $effect(() => bridge?.setResult(view.result as CallToolResult | undefined))
  $effect(() => {
    if (stopped && !item.done) bridge?.cancelled(t('view.stopped'))
  })

  function onMessage(e: MessageEvent) {
    if (frame && e.source === frame.contentWindow) bridge?.receive(e.data)
  }

  // The app's light or dark scheme can change while the view shows.
  const watch = new MutationObserver(() => bridge?.contextChanged({ theme: scheme(), styles: styles() }))
  watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-uncli-scheme'] })
  onDestroy(() => {
    watch.disconnect()
    void bridge?.teardown('closed')
  })

  function retry() {
    void load().catch(err => shell.toast(String(err), 'error'))
  }
</script>

<svelte:window onmessage={onMessage} />

<figure class="view" class:border aria-label={t('view.label', { server: view.server, tool })}>
  <figcaption>
    <Icon name="plug" size={12} />
    <span class="who">{t('view.from', { server: view.server })}</span>
    <span class="tool">{tool}</span>
    <button class="btn ghost small icon reload" onclick={retry} aria-label={t('view.reload')} title={t('view.reload')} disabled={loading}>
      <Icon name="rotate-ccw" size={12} />
    </button>
  </figcaption>
  {#if error}
    <p class="state err" role="alert"><Icon name="triangle-alert" size={14} />{t('view.failed', { error })}</p>
  {:else if loading}
    <p class="state" role="status"><Icon name="loader" size={14} spin />{t('view.loading')}</p>
  {/if}
  {#if src}
    <iframe bind:this={frame} title={t('view.label', { server: view.server, tool })} sandbox="allow-scripts" {src} style:height="{height}px"></iframe>
  {:else if srcdoc}
    <iframe bind:this={frame} title={t('view.label', { server: view.server, tool })} sandbox="allow-scripts" {srcdoc} style:height="{height}px"></iframe>
  {/if}
</figure>

<style>
  .view {
    margin: var(--space-4) 0;
    border-radius: var(--radius-lg);
    overflow: hidden;
  }
  .view.border {
    border: 1px solid var(--border);
    background: var(--surface);
  }
  figcaption {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-1) var(--space-2) var(--space-1) var(--space-3);
    font-size: var(--text-xs);
    color: var(--text-muted);
    border-bottom: 1px solid var(--border);
  }
  .view:not(.border) figcaption {
    border-bottom: 0;
    padding-left: 0;
  }
  .who {
    font-weight: 600;
  }
  .tool {
    color: var(--text-faint);
    font-family: var(--mono);
  }
  .reload {
    margin-left: auto;
  }
  iframe {
    display: block;
    width: 100%;
    border: 0;
    background: transparent;
    color-scheme: normal;
  }
  .state {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    padding: var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .state.err {
    color: var(--danger);
  }
</style>
