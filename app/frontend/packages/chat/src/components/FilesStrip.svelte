<script lang="ts">
  import { slide } from 'svelte/transition'
  import type { HeadMove, PageExplanation, TouchedFile } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { artifactPathOf } from '../lib/artifacts'
  import { watchPathOf } from '../lib/watched'
  import { canOpenDefault, editorLabel, HOW_ICON, mediaKind, moveLabel, relPath, splitByMove, splitPath } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import { openFile, saveFile, showFile } from '../lib/awayfiles'
  import { atServer } from '../lib/remoteonly'
  import Icon from './Icon.svelte'
  import Walkthrough from './Walkthrough.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // The files a page's turn changed: one row per file, relative to the
  // session folder, with how it changed (created, edited at a line, changed
  // or deleted by a command). A session that links to an IDE opens a file
  // in the user's editor at its line; others open documents with the
  // default app. Every file that still exists can be shown in its folder,
  // and one in the session folder watched on the side panel's File tab
  // (outside it, Watch is off and says why). When the repo's HEAD moved
  // (a checkout, pull…), what commands changed is folded into one line
  // saying so, expandable; the tools' own writes and edits stay listed.
  // Beside the summary, Walk through plays the recorded changes.

  interface Props {
    files: TouchedFile[] | null | undefined
    sessionId: string
    pageId: string
    question: string
    explanation?: PageExplanation
    move?: HeadMove
  }

  let { files: raw, sessionId, pageId, question, explanation, move }: Props = $props()
  const chat = useChat()
  // Opening a file or its folder happens on the server's screen; away from
  // it, a file shows here or in the browser, and is downloaded.
  const here = $derived(atServer(chat.backend, sessionId))
  const files = $derived(raw ?? [])
  const session = $derived(chat.sessions.find(s => s.id === sessionId))
  const ideLinks = $derived(!!chat.boot?.profiles.find(p => p.id === session?.profileId)?.ideLinks)
  const artifacts = $derived(chat.hasArtifacts(sessionId))
  const editor = $derived(editorLabel(chat.boot?.preferences, chat.boot?.editors ?? []))
  let open = $state<boolean | null>(null) // null: open while the list is short
  const parts = $derived(splitByMove(files, move))
  // Open while the rows are few (a HEAD move's files count as one).
  const shown = $derived(open ?? parts.own.length + (parts.moved.length ? 1 : 0) <= 6)
  let movedOpen = $state(false)

  function openLabel(f: TouchedFile): string {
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

{#snippet row(f: TouchedFile)}
  {@const rel = relPath(session?.workdir ?? '', f.path)}
  {@const name = splitPath(rel)}
  {@const label = f.how === 'deleted' ? '' : openLabel(f)}
  {@const artifact = artifacts && f.how !== 'deleted' && chat.hasTab(sessionId, 'artifacts') ? artifactPathOf(session?.workdir ?? '', f.path) : null}
  {@const watchable = f.how !== 'deleted' ? watchPathOf(session?.workdir ?? '', f.path) : null}
  {@const canWatch = chat.hasTab(sessionId, 'file')}
  <li class={f.how}>
    <span class="how" title={t(`files.how.${f.how}`)}><Icon name={HOW_ICON[f.how]} size={13} /></span>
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
      <button class="path open" title={`${label}: ${f.path}`} onclick={() => run(here ? chat.backend.openFile(sessionId, f.path, f.line ?? 0) : showFile(chat, sessionId, session?.workdir ?? '', f.path))}>{@render path()}</button>
    {:else}
      <span class="path" title={f.path}>{@render path()}</span>
    {/if}
    {#if f.added || f.removed}
      <span class="counts" title={t('files.lines', { added: f.added ?? 0, removed: f.removed ?? 0 })}>
        {#if f.added}<span class="added">+{f.added}</span>{/if}{#if f.removed}<span class="removed">−{f.removed}</span>{/if}
      </span>
    {/if}
    <span class="visually-hidden">{t(`files.how.${f.how}`)}{#if f.added || f.removed}, {t('files.lines', { added: f.added ?? 0, removed: f.removed ?? 0 })}{/if}</span>
    {#if f.how !== 'deleted'}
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
{/snippet}

{#if files.length > 0}
  <section class="files">
    <div class="head">
      <button class="summary" onclick={() => (open = !shown)} aria-expanded={shown}>
        <Icon name="file-pen" size={14} />
        <span>{files.length === 1 ? t('files.changedOne') : t('files.changed', { n: files.length })}</span>
        <span class="chev" class:open={shown}><Icon name="chevron-right" size={14} /></span>
      </button>
      <Walkthrough {sessionId} {pageId} {question} {files} {explanation} />
    </div>
    {#if shown}
      <ul transition:slide={{ duration: 160 }}>
        {#each parts.own as f (f.path)}{@render row(f)}{/each}
        {#if move && parts.moved.length}
          <li class="move">
            <button class="fold" onclick={() => (movedOpen = !movedOpen)} aria-expanded={movedOpen} title={t('files.move.hint')}>
              <span class="how"><Icon name="git-branch" size={13} /></span>
              <span class="label">{moveLabel(move, parts.moved.length)}</span>
              <span class="chev" class:open={movedOpen}><Icon name="chevron-right" size={13} /></span>
            </button>
          </li>
          {#if movedOpen}
            {#each parts.moved as f (f.path)}{@render row(f)}{/each}
          {/if}
        {/if}
      </ul>
    {/if}
  </section>
{/if}

<style>
  .files {
    margin-top: var(--space-5);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding-right: var(--space-2);
  }
  .summary {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex: 1;
    min-width: 0;
    padding: var(--space-2) var(--space-3);
    border: 0;
    border-radius: var(--radius);
    background: none;
    color: var(--text-muted);
    font-size: var(--text-sm);
    text-align: left;
  }
  .summary:hover {
    color: var(--text);
  }
  .chev {
    margin-left: auto;
    display: inline-flex;
    transition: transform var(--normal) var(--ease);
  }
  .chev.open {
    transform: rotate(90deg);
  }
  ul {
    margin: 0;
    padding: var(--space-1) var(--space-2) var(--space-2);
    list-style: none;
    border-top: 1px solid var(--border);
  }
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
  /* The line a HEAD move's files fold into. */
  .fold {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text-muted);
    font-family: var(--font); /* a sentence, not a path */
    font-size: var(--text-xs);
    text-align: left;
  }
  .fold:hover {
    color: var(--text);
  }
  .fold .label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .move .how {
    color: var(--text-muted);
  }
  .actions {
    display: inline-flex;
    flex: none;
    margin-left: auto;
    gap: 2px;
    opacity: 0;
    transition: opacity var(--fast) var(--ease);
  }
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
