<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { atServer } from '../lib/remoteonly'
  import { useShell } from '../lib/shell.svelte'
  import { canOpenWorkdir, openWorkdir } from '../lib/workdir'
  import CopyButton from './CopyButton.svelte'

  // The session's folder in its header: clicked, it opens, and the button
  // after it copies the path.
  interface Props {
    session: SessionView
    before: string // the session type
    after: string // the worktree, container and other folders
    title: string // every folder, in full
    inline?: boolean // on the collapsed header's title line
  }

  let { session, before, after, title, inline = false }: Props = $props()
  const chat = useChat()
  const shell = useShell()
  const hint = $derived(t(atServer(chat.backend, session.id) ? 'folder.open' : 'folder.files'))

  async function open() {
    try {
      await openWorkdir(chat, session)
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<span class={inline ? 'path' : 'workdir'}>
  <span class="type" {title}>{`${before} · `}</span>
  {#if canOpenWorkdir(chat, session)}
    <button class="cut open" onclick={open} title={`${hint}\n${title}`}>{session.workdir}</button>
  {:else}
    <span class="cut" {title}>{session.workdir}</span>
  {/if}
  {#if after}<span class="cut" {title}>{after}</span>{/if}
  <CopyButton text={session.workdir} label={t('folder.copy')} bare />
</span>

<style>
  .workdir,
  .path {
    display: flex;
    align-items: center;
    min-width: 0;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  /* Collapsed: the folder takes the room between the title and the
     controls, cut short (from the end) before anything else gives way. */
  .path {
    flex: 0 1 auto;
  }
  .type {
    flex: none;
    white-space: pre;
  }
  .cut {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: pre;
  }
  .open {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .open:hover {
    color: var(--text);
    text-decoration: underline;
  }
  .open:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
</style>
