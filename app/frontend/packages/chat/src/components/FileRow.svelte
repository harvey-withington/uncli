<script lang="ts">
  import type { TouchedFile } from '../lib/api'
  import { artifactPathOf } from '../lib/artifacts'
  import { openFile, saveFile, showFile } from '../lib/awayfiles'
  import { useChat } from '../lib/chatcontext'
  import { canOpenDefault, editorLabel, HOW_ICON, mediaKind, relPath, splitPath } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import { atServer } from '../lib/remoteonly'
  import { useShell } from '../lib/shell.svelte'
  import { watchPathOf } from '../lib/watched'
  import Icon from './Icon.svelte'

  // A changed file as a list's row: how it changed (created, edited at a
  // line, changed or deleted by a command), its path and, at the right, what
  // can be done with it. A session that links to an IDE opens a file in the
  // user's editor at its line; others open documents with the default app.
  // Every file that still exists can be shown in its folder, and one in the
  // session folder watched on the side panel's File tab (outside it, Watch
  // is off and says why).
  interface Props {
    file: TouchedFile
    sessionId: string
    base?: string // the folder its path is shown from: the session's
    said?: string // how it changed, in words
    shown?: boolean // the buttons always show, not only when pointed at
  }

  let { file: f, sessionId, base, said = t(`files.how.${f.how}`), shown = false }: Props = $props()
  const chat = useChat()
  const shell = useShell()
  // Opening a file or its folder happens on the server's screen; away from
  // it, a file shows here or in the browser, and is downloaded.
  const here = $derived(atServer(chat.backend, sessionId))
  const session = $derived(chat.sessions.find(s => s.id === sessionId))
  const workdir = $derived(session?.workdir ?? '')
  const ideLinks = $derived(!!chat.boot?.profiles.find(p => p.id === session?.profileId)?.ideLinks)
  const editor = $derived(editorLabel(chat.boot?.preferences, chat.boot?.editors ?? []))
  const gone = $derived(f.how === 'deleted')
  const name = $derived(splitPath(relPath(base ?? workdir, f.path)))
  const label = $derived(gone ? '' : openLabel())
  const artifact = $derived(!gone && chat.hasArtifacts(sessionId) && chat.hasTab(sessionId, 'artifacts') ? artifactPathOf(workdir, f.path) : null)
  const watchable = $derived(gone ? null : watchPathOf(workdir, f.path))
  const canWatch = $derived(chat.hasTab(sessionId, 'file'))

  function openLabel(): string {
    if (!here) return t('files.open')
    if (ideLinks && editor) return t('files.openIn', { editor })
    return canOpenDefault(f.path) ? t('files.open') : ''
  }

  async function run(p: Promise<void>) {
    try {
      await p
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<li class={f.how} class:shown>
  <span class="how" title={said}><Icon name={HOW_ICON[f.how]} size={13} /></span>
  {#snippet path()}
    {#if name.dir}<span class="dir">{name.dir}</span>{/if}<span class="name">{name.name}</span>{#if f.line}<span class="line">:{f.line}</span>{/if}
  {/snippet}
  <!-- The name opens the file the way its first action does: an
       artifact in the Artifacts tab, a picture, sound or video on the
       File tab, else in the editor or app. -->
  {#if artifact}
    <button class="path open" title={`${t('files.view')}: ${f.path}`} onclick={() => chat.openArtifact(sessionId, artifact)}>{@render path()}</button>
  {:else if watchable && canWatch && mediaKind(f.path)}
    <button class="path open" title={`${t('files.watch')}: ${f.path}`} onclick={() => chat.watchFile(sessionId, watchable)}>{@render path()}</button>
  {:else if label}
    <button class="path open" title={`${label}: ${f.path}`} onclick={() => run(here ? chat.backend.openFile(sessionId, f.path, f.line ?? 0) : showFile(chat, sessionId, workdir, f.path))}>{@render path()}</button>
  {:else}
    <span class="path" title={f.path}>{@render path()}</span>
  {/if}
  {#if f.added || f.removed}
    <span class="counts" title={t('files.lines', { added: f.added ?? 0, removed: f.removed ?? 0 })}>
      {#if f.added}<span class="added">+{f.added}</span>{/if}{#if f.removed}<span class="removed">−{f.removed}</span>{/if}
    </span>
  {/if}
  <span class="visually-hidden">{said}{#if f.added || f.removed}, {t('files.lines', { added: f.added ?? 0, removed: f.removed ?? 0 })}{/if}</span>
  {#if !gone}
    <span class="actions">
      {#if artifact}
        <button class="btn ghost small icon" onclick={() => chat.openArtifact(sessionId, artifact)} aria-label={`${t('files.view')}: ${name.name}`} title={t('files.view')}>
          <Icon name="layers" size={13} />
        </button>
      {/if}
      <!-- Off, saying why, for a file outside the session folder:
           the File tab reads only that folder. -->
      <!-- Only where there's a File tab (an embedding host may leave it out). -->
      {#if canWatch}
        <button class="btn ghost small icon" onclick={() => watchable && chat.watchFile(sessionId, watchable)} disabled={!watchable}
          aria-label={`${t('files.watch')}: ${name.name}`} title={watchable ? t('files.watch') : t('files.watchOutside')}>
          <Icon name="eye" size={13} />
        </button>
      {/if}
      {#if label}
        <button class="btn ghost small icon" onclick={() => run(here ? chat.backend.openFile(sessionId, f.path, f.line ?? 0) : openFile(chat, sessionId, f.path))} aria-label={`${label}: ${name.name}`} title={label}>
          <Icon name="external-link" size={13} />
        </button>
      {/if}
      {#if here}
        <button class="btn ghost small icon" onclick={() => run(chat.backend.revealFile(f.path))} aria-label={`${t('files.reveal')}: ${name.name}`} title={t('files.reveal')}>
          <Icon name="folder-search" size={13} />
        </button>
      {:else}
        <button class="btn ghost small icon" onclick={() => run(saveFile(chat, sessionId, f.path))} aria-label={`${t('files.download')}: ${name.name}`} title={t('files.download')}>
          <Icon name="download" size={13} />
        </button>
      {/if}
    </span>
  {/if}
</li>

<style>
  li {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 28px;
    padding: 0 var(--space-1);
    border-radius: var(--radius-sm);
    font-family: var(--mono);
    font-size: 12px;
  }
  li:hover {
    background: var(--surface-2);
  }
  .how {
    display: inline-flex;
    flex: none;
    color: var(--accent);
  }
  .write .how {
    color: var(--success);
  }
  .command .how {
    color: var(--text-muted);
  }
  .deleted .how {
    color: var(--danger);
  }
  .path {
    flex: 0 1 auto; /* the counts follow the name; the actions go right */
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    direction: rtl; /* when cut, keep the file name and cut the folders */
    text-align: left;
  }
  .path > span {
    direction: ltr;
    unicode-bidi: embed;
  }
  button.path {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    cursor: pointer;
  }
  button.path:hover .name,
  button.path:focus-visible .name {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .dir,
  .line {
    color: var(--text-faint);
  }
  .name {
    color: var(--text);
  }
  .deleted .name {
    color: var(--text-muted);
    text-decoration: line-through;
  }
  .counts {
    display: inline-flex;
    flex: none;
    gap: 6px;
    font-size: 11.5px;
  }
  .added {
    color: var(--success);
  }
  .removed {
    color: var(--danger);
  }
  .actions {
    display: inline-flex;
    flex: none;
    margin-left: auto;
    gap: 2px;
    opacity: 0;
    transition: opacity var(--fast) var(--ease);
  }
  .shown .actions,
  li:hover .actions,
  .actions:focus-within {
    opacity: 1;
  }
  @media (hover: none) {
    .actions {
      opacity: 1;
    }
  }
</style>
