<script lang="ts">
  import { untrack } from 'svelte'
  import type { ArtifactEntry } from '../lib/artifacts'
  import { artifactKind, artifactLang, decodeText, sandboxDoc, svgDoc } from '../lib/artifacts'
  import { useChat } from '../lib/chatcontext'
  import { canOpenDefault, mediaKind } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import { download } from '../lib/awayfiles'
  import { atServer } from '../lib/remoteonly'
  import { keepScroll } from '../lib/scrollmemory'
  import { renderMermaid } from '../lib/mermaid'
  import AnswerBlocks from './AnswerBlocks.svelte'
  import CodeBlock from './CodeBlock.svelte'
  import CopyButton from './CopyButton.svelte'
  import MediaView from './MediaView.svelte'
  import Screenplay from './Screenplay.svelte'
  import Icon from './Icon.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // One artifact, shown by kind. HTML runs in an iframe with an opaque
  // origin (sandbox without allow-same-origin) and a policy that allows no
  // network, so it can't reach UNCLI, the bridge or the web; SVG and
  // Mermaid diagrams show the same way with no scripts at all. Markdown
  // goes through the app's renderer (raw HTML cleaned), a Fountain
  // screenplay is laid out as one, text goes through Shiki. Pictures, sound
  // and video are streamed from a link, however big (MediaView).

  interface Props {
    sessionId: string
    entry: ArtifactEntry
  }

  let { sessionId, entry }: Props = $props()
  const chat = useChat()
  const kind = $derived(artifactKind(entry.path))
  const name = $derived(entry.path.slice(entry.path.lastIndexOf('/') + 1))
  const media = $derived(mediaKind(entry.path))
  let text = $state('')
  let diagram = $state('') // a rendered Mermaid diagram (SVG)
  let error = $state('')
  let loading = $state(false)
  let seq = 0

  // The entry is rebuilt on every page update; it's loaded again only when
  // it names another file or version (or the live file's size changed).
  const version = $derived([entry.path, entry.hash ?? '', entry.size].join('\n'))

  $effect(() => {
    void version
    const e = untrack(() => entry)
    const k = kind
    const mine = ++seq
    text = diagram = error = ''
    if (mediaKind(e.path) || k === 'pdf' || k === 'other') return
    loading = true
    chat.backend
      .readArtifact(sessionId, e.hash ? { hash: e.hash } : { path: e.path })
      .then(async c => {
        if (mine !== seq) return
        text = decodeText(c.data)
        if (k !== 'mermaid') return
        const svg = await renderMermaid(text)
        if (mine === seq) diagram = svg
      })
      .catch(err => {
        if (mine === seq) error = String(err)
      })
      .finally(() => {
        if (mine === seq) loading = false
      })
  })

  async function onDisk(): Promise<string | null> {
    try {
      return await chat.backend.artifactPath(sessionId, entry.path)
    } catch (e) {
      shell.toast(String(e), 'error')
      return null
    }
  }
  // At the server it opens with the default app; on a remote client, in
  // the device's browser through a signed link.
  async function open() {
    if (!atServer(chat.backend, sessionId)) {
      try {
        await chat.backend.openURL(await link())
      } catch (e) {
        shell.toast(String(e), 'error')
      }
      return
    }
    const p = await onDisk()
    if (p) chat.backend.openFile(sessionId, p, 0).catch(e => shell.toast(String(e), 'error'))
  }
  const link = () => chat.backend.artifactLink(sessionId, { hash: entry.hash, path: entry.path })
  // Away, the folder is out of reach: the file is downloaded instead.
  async function save() {
    try {
      await download(chat.backend, await link())
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
  async function reveal() {
    const p = await onDisk()
    if (p) chat.backend.revealFile(p).catch(e => shell.toast(String(e), 'error'))
  }
</script>

<div class="viewer">
  <div class="bar">
    <span class="name" title={entry.path}>{name}</span>
    <span class="from">{entry.live ? t('artifacts.fromFolder') : t('artifacts.fromPage', { n: entry.seq })}</span>
    <span class="gap"></span>
    {#if text}<CopyButton {text} label={t('artifacts.copy')} />{/if}
    {#if canOpenDefault(entry.path)}
      <button class="btn ghost small icon" onclick={open} aria-label={t('artifacts.open')} title={t('artifacts.open')}><Icon name="external-link" size={14} /></button>
    {/if}
    {#if atServer(chat.backend, sessionId)}
      <button class="btn ghost small icon" onclick={reveal} aria-label={t('files.reveal')} title={t('files.reveal')}><Icon name="folder-search" size={14} /></button>
    {:else}
      <button class="btn ghost small icon" onclick={save} aria-label={t('files.download')} title={t('files.download')}><Icon name="download" size={14} /></button>
    {/if}
  </div>
  <div class="body" class:framed={kind === 'html' || kind === 'svg' || kind === 'mermaid'} use:keepScroll={{ key: `artifact:${sessionId}:${entry.path}` }}>
    {#if media}
      <MediaView kind={media} {name} {version} {link} />
    {:else if error}
      <p class="note err" role="alert"><Icon name="triangle-alert" size={14} />{error}</p>
    {:else if loading}
      <p class="note" role="status"><Icon name="loader" spin size={14} />{t('artifacts.loading')}</p>
    {:else if kind === 'html' && text}
      <iframe title={name} sandbox="allow-scripts" srcdoc={sandboxDoc(text)}></iframe>
    {:else if kind === 'svg' && text}
      <iframe title={name} sandbox="" srcdoc={svgDoc(text, '#ffffff')}></iframe>
    {:else if kind === 'mermaid' && diagram}
      <iframe title={name} sandbox="" srcdoc={svgDoc(diagram, '#ffffff')}></iframe>
    {:else if kind === 'markdown'}
      <div class="doc"><AnswerBlocks markdown={text} diagrams /></div>
    {:else if kind === 'screenplay'}
      <Screenplay {text} />
    {:else if kind === 'text'}
      <div class="doc"><CodeBlock code={text} lang={artifactLang(entry.path)} /></div>
    {:else}
      <p class="note">{t('artifacts.noPreview')}</p>
    {/if}
  </div>
</div>

<style>
  .viewer {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    border-bottom: 1px solid var(--border);
    min-height: 40px;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    font-size: var(--text-sm);
  }
  .from {
    flex: none;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .gap {
    flex: 1;
  }
  .body {
    position: relative; /* clips absolutely positioned descendants (as .scroll in SessionPane) */
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .body.framed {
    overflow: hidden;
    background: #ffffff; /* artifacts are made for a page, so they get one */
  }
  iframe {
    display: block;
    width: 100%;
    height: 100%;
    border: 0;
  }
  .doc {
    padding: var(--space-3) var(--space-4);
  }
  .note {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-4);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .err {
    color: var(--danger);
  }
</style>
