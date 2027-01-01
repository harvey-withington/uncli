<script lang="ts">
  import { untrack } from 'svelte'
  import type { WatchFile } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { canOpenDefault, editorLabel, MEDIA_ICON, mediaKind, splitPath } from '../lib/files'
  import { bytes, relativeTime } from '../lib/format'
  import { t } from '../lib/i18n.svelte'
  import { openFile, saveFile } from '../lib/awayfiles'
  import { atServer } from '../lib/remoteonly'
  import { keepScroll } from '../lib/scrollmemory'
  import { sandboxDoc, svgDoc } from '../lib/artifacts'
  import { isFountain } from '../lib/fountain'
  import { forget, isMarkdown, langOf, pageKind, pick, toggleStar } from '../lib/watched'
  import AnswerBlocks from './AnswerBlocks.svelte'
  import CodeBlock from './CodeBlock.svelte'
  import CopyButton from './CopyButton.svelte'
  import FileSwitcher from './FileSwitcher.svelte'
  import MediaView from './MediaView.svelte'
  import Screenplay from './Screenplay.svelte'
  import Icon from './Icon.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // The File tab: one text or media file from the session folder, read again about
  // once a second while it shows, so it follows the agent's edits (a TODO
  // list, a plan, a log). Markdown is rendered, a Fountain screenplay is
  // laid out as one; other text shows as code. Pictures, sound and video
  // are streamed from a link, however big (MediaView). One it can't show
  // is downloaded, or shown in its folder on its own PC.
  // Where the viewer is in each file holds through updates and restarts,
  // and a view at the end stays at the end (a growing log; see
  // lib/scrollmemory.ts). A file that goes missing or empty for a moment
  // (an editor or agent rewriting it) keeps its last text until that has
  // lasted GRACE_MS. Which file, the recent ones and the starred ones are
  // kept per session (lib/watched.ts).

  interface Props {
    sessionId: string
  }

  let { sessionId: given }: Props = $props()
  // The prop is read through the parent's session object, which is replaced
  // on every state change; as a derived it only changes with the id, so the
  // file isn't reloaded (and the tab doesn't flicker) as a turn runs.
  const sessionId = $derived(given)
  const chat = useChat()
  const POLL_MS = 1000
  const GRACE_MS = 2500
  const watched = $derived(chat.watchedFor(sessionId))
  const current = $derived(watched.current)
  const parts = $derived(splitPath(current))
  const starred = $derived(watched.starred.includes(current))
  const session = $derived(chat.sessions.find(s => s.id === sessionId))
  const ideLinks = $derived(!!chat.boot?.profiles.find(p => p.id === session?.profileId)?.ideLinks)
  const editor = $derived(editorLabel(chat.boot?.preferences, chat.boot?.editors ?? []))
  const here = $derived(atServer(chat.backend, sessionId))
  // Away from the PC it opens in the browser and is downloaded, in place of
  // its editor and its folder.
  const openLabel = $derived(!here ? t('files.open') : ideLinks && editor ? t('files.openIn', { editor }) : canOpenDefault(current) ? t('files.open') : '')
  let file = $state<WatchFile | null>(null)
  let error = $state('')
  let switching = $state(false)
  // An HTML or SVG file shows as a page (sandboxed as artifacts are: no
  // scripts reaching UNCLI, no network), or as its source when asked.
  const kind = $derived(pageKind(current))
  const screenplay = $derived(isFountain(current))
  const media = $derived(mediaKind(current))
  const showRendered = $derived(screenplay ? 'watch.showScreenplay' : 'watch.showPage')
  let source = $state(false)
  $effect(() => {
    void current
    source = false
  })
  const asPage = $derived(!!kind && !source && !!file && !file.missing && !file.binary && !file.tooBig)
  const pageDoc = $derived(!asPage || !file ? '' : kind === 'svg' ? svgDoc(file.text, '#ffffff') : sandboxDoc(file.text))
  let now = $state(Date.now())

  // The palette's "Watch a file…" asks for the switcher: over the file, or
  // with no file chosen (when it's the tab's content, and only takes the
  // focus when asked for) in its place.
  let picks = $state(0)
  $effect(() => {
    if (!chat.fileSwitcher) return
    chat.fileSwitcher = false
    if (untrack(() => current)) switching = true
    else picks++
  })

  // Read the file, then again each second; only a change comes back.
  $effect(() => {
    const sid = sessionId
    const path = current
    file = null
    error = ''
    if (!path) return
    let stopped = false
    let busy = false
    let last: WatchFile | null = null
    let gone = 0 // when the file went missing or empty, while its last text still shows
    const read = async () => {
      if (busy || (typeof document !== 'undefined' && document.hidden)) return
      busy = true
      try {
        const since = !last ? 0 : last.missing ? -1 : last.modified
        const next = await chat.backend.watchRead(sid, path, since)
        if (stopped) return
        now = Date.now()
        error = ''
        if (!next) {
          gone = 0
          return
        }
        // Missing or emptied while it had text: likely mid-rewrite; give it a moment.
        if (last?.text && (next.missing || (!next.text && !next.media && !next.binary && !next.tooBig))) {
          gone ||= Date.now()
          if (Date.now() - gone < GRACE_MS) return
        }
        gone = 0
        last = file = next
      } catch (e) {
        if (!stopped) error = String(e)
      } finally {
        busy = false
      }
    }
    void read()
    const timer = setInterval(read, POLL_MS)
    return () => {
      stopped = true
      clearInterval(timer)
    }
  })

  function choose(path: string) {
    switching = false
    chat.setWatched(sessionId, pick(watched, path))
  }

  // abs is the file's full path, in the folder's own separators.
  function abs(): string {
    const dir = session?.workdir ?? ''
    const sep = dir.includes('\\') ? '\\' : '/'
    return dir.replace(/[\\/]+$/, '') + sep + current.split('/').join(sep)
  }

  const reveal = () => run(chat.backend.revealFile(abs()))
  const save = () => run(saveFile(chat, sessionId, current))

  async function run(p: Promise<void>) {
    try {
      await p
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

{#snippet notShown(why: 'watch.binary' | 'watch.tooBig', size: number)}
  <div class="note">
    <p>{t(why, { path: current, size: bytes(size) })}</p>
    {#if here}
      <button class="btn small" onclick={reveal}><Icon name="folder-search" size={14} />{t('files.reveal')}</button>
    {:else}
      <button class="btn small primary" onclick={save}><Icon name="download" size={14} />{t('files.download')}</button>
    {/if}
  </div>
{/snippet}

<div class="pane">
  {#if current}
    <div class="bar">
      <button class="pick" onclick={() => (switching = !switching)} aria-expanded={switching} aria-label={`${t('watch.switch')}: ${current}`} title={`${t('watch.switch')}: ${current}`}>
        <Icon name={media ? MEDIA_ICON[media] : screenplay ? 'clapperboard' : isMarkdown(current) ? 'file-text' : 'file-code'} size={14} />
        <span class="name">{parts.name}</span>
        {#if parts.dir}<span class="dir">{parts.dir.slice(0, -1)}</span>{/if}
        <Icon name="chevron-down" size={13} />
      </button>
      <span class="gap"></span>
      <button class="btn ghost small icon" class:on={starred} aria-pressed={starred}
        onclick={() => chat.setWatched(sessionId, toggleStar(watched, current))}
        aria-label={t(starred ? 'watch.unstar' : 'watch.star')} title={t(starred ? 'watch.unstar' : 'watch.star')}>
        <Icon name="star" size={14} fill={starred} />
      </button>
      {#if (kind || screenplay) && file?.text}
        <button class="btn ghost small icon" onclick={() => (source = !source)} aria-pressed={source}
          aria-label={t(source ? showRendered : 'watch.showSource')} title={t(source ? showRendered : 'watch.showSource')}>
          <Icon name={!source ? 'code' : screenplay ? 'clapperboard' : 'eye'} size={14} />
        </button>
      {/if}
      {#if file?.text}<CopyButton text={file.text} label={t('watch.copy')} />{/if}
      {#if openLabel && !file?.missing}
        <button class="btn ghost small icon" onclick={() => run(here ? chat.backend.openFile(sessionId, abs(), 0) : openFile(chat, sessionId, current))} aria-label={openLabel} title={openLabel}><Icon name="external-link" size={14} /></button>
      {/if}
      {#if !file?.missing}
        {#if here}
          <button class="btn ghost small icon" onclick={reveal} aria-label={t('files.reveal')} title={t('files.reveal')}><Icon name="folder-search" size={14} /></button>
        {:else}
          <button class="btn ghost small icon" onclick={save} aria-label={t('files.download')} title={t('files.download')}><Icon name="download" size={14} /></button>
        {/if}
      {/if}
      <span class="sep" aria-hidden="true"></span>
      <button class="btn ghost small icon" onclick={() => chat.closeFile(sessionId)} aria-label={t('watch.close')} title={t('watch.close')}><Icon name="x" size={14} /></button>
    </div>
    {#if file && !file.missing}
      <p class="when">{t('watch.updated', { when: relativeTime(file.modified, now) })}</p>
    {/if}
    {#if switching}
      <div class="float">
        <FileSwitcher {sessionId} overlay onpick={choose} onclose={() => (switching = false)} />
      </div>
    {/if}
  {/if}
  <div class="body" class:framed={asPage} use:keepScroll={{ key: current ? `file:${sessionId}:${current}` : '' }}>
    {#if !current}
      <p class="intro">{t('watch.intro')}</p>
      <FileSwitcher {sessionId} focus={picks} onpick={choose} />
    {:else if error}
      <p class="note err" role="alert"><Icon name="triangle-alert" size={14} />{error}</p>
    {:else if !file}
      <p class="note" role="status"><Icon name="loader" spin size={14} />{t('artifacts.loading')}</p>
    {:else if file.missing}
      <p class="note">
        <Icon name="file-x" size={14} /><span>{t('watch.missing', { path: current })}</span>
        <button class="btn ghost small" onclick={() => chat.setWatched(sessionId, forget(watched, current))}>{t('watch.forget')}</button>
      </p>
    {:else if file.media && media}
      <MediaView kind={media} name={parts.name} version={file.modified} link={() => chat.backend.fileLink(sessionId, current)} />
    {:else if file.binary}
      {@render notShown('watch.binary', file.size)}
    {:else if file.tooBig}
      {@render notShown('watch.tooBig', file.size)}
    {:else if asPage}
      <!-- svg gets no scripts at all; html's run inside the frame only. -->
      <iframe class="page" title={parts.name} sandbox={kind === 'svg' ? '' : 'allow-scripts'} srcdoc={pageDoc}></iframe>
    {:else if screenplay && !source}
      <Screenplay text={file.text} />
    {:else if isMarkdown(current)}
      <div class="doc"><AnswerBlocks markdown={file.text} diagrams /></div>
    {:else}
      <div class="doc"><CodeBlock code={file.text} lang={langOf(current)} /></div>
    {/if}
  </div>
</div>

<style>
  .pane {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    padding: var(--space-2) var(--space-2) 0 var(--space-3);
    min-height: 36px;
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    max-width: 100%;
    padding: 3px var(--space-2);
    margin-left: calc(-1 * var(--space-2));
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text-muted);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .pick:hover,
  .pick[aria-expanded='true'] {
    border-color: var(--border);
    background: var(--surface-2);
    color: var(--text);
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text);
    font-weight: 600;
  }
  .dir {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text-faint);
    font-size: var(--text-xs);
  }
  .gap {
    flex: 1;
  }
  .sep {
    width: 1px;
    height: 16px;
    margin: 0 2px;
    background: var(--border);
  }
  .on {
    color: var(--warning);
  }
  /* The switcher over the file: anchored to the panel's right edge, the
     panel's width or 560 px if that's wider (it then reaches left, over
     the answer, never right, out of the window), and never wider than
     the window. */
  .float {
    position: absolute;
    top: 38px;
    right: var(--space-2);
    z-index: 5;
    display: flex;
    width: max(calc(100% - 2 * var(--space-2)), 560px);
    max-width: calc(100vw - 2 * var(--space-4));
    max-height: min(420px, 70%);
  }
  .when {
    margin: 0;
    padding: 0 var(--space-3) var(--space-2);
    border-bottom: 1px solid var(--border);
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .body {
    position: relative; /* clips absolutely positioned descendants, and holds the switcher */
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: auto;
  }
  .doc {
    padding: var(--space-3) var(--space-4);
  }
  .body.framed {
    overflow: hidden;
    background: #ffffff; /* pages are made for a page, as artifacts are */
  }
  .page {
    flex: 1;
    width: 100%;
    min-height: 0;
    border: 0;
  }
  .doc :global(.code) {
    margin: 0;
  }
  .intro {
    margin: var(--space-3) var(--space-3) var(--space-2);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .note {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: var(--space-4);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .note p {
    flex: 1 0 100%;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .err {
    color: var(--danger);
  }
</style>
