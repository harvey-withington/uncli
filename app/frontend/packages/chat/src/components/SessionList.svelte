<script lang="ts">
  import { onMount } from 'svelte'
  import { dragSort } from '../lib/actions'
  import { provideChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import type { SessionView } from '../lib/api'
  import type { ChatStore } from '../stores/chat.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import Icon from './Icon.svelte'
  import SessionItem from './SessionItem.svelte'
  import Toasts from './Toasts.svelte'

  // A server's sessions as a list of their own (decision 0026): what the
  // <uncli-session-list> element shows. The window's sidebar list, without
  // the app around it: drag (or Alt+arrows) to reorder, rename, archive,
  // delete, and the archived ones apart. Picking one tells the host
  // (onpick), which shows it, in an <uncli-chat> say.

  interface Props {
    store: ChatStore
    selected: string // the session the host shows, marked as current
    meta?: string // only the sessions made for this (the host's word); all when left out
    onpick: (id: string) => void
  }

  let { store, selected, meta = '', onpick }: Props = $props()
  // svelte-ignore state_referenced_locally
  provideChat(store)
  let failed = $state('')
  let showArchived = $state(false)
  const shown = (s: SessionView) => !meta || s.meta === meta
  const active = $derived(store.activeSessions.filter(shown))
  const archived = $derived(store.archivedSessions.filter(shown))

  onMount(() => {
    store.init().catch(e => (failed = e instanceof Error ? e.message : String(e)))
  })
</script>

<nav class="list" part="list" aria-label={t('session.list')}>
  {#if failed}
    <p class="note" role="alert"><Icon name="triangle-alert" />{failed}</p>
  {:else if !store.ready}
    <p class="note" aria-busy="true"><Icon name="loader" spin size={18} label={t('app.loading')} /></p>
  {:else}
    {#if active.length === 0}
      <p class="note">{t('session.none')}</p>
    {:else}
      <ul use:dragSort={{ item: 'li[data-id]', onmove: (id, to) => store.moveSession(id, to, shown) }}>
        {#each active as session (session.id)}
          <SessionItem {session} active={session.id === selected} {onpick} among={shown} />
        {/each}
      </ul>
    {/if}
    {#if archived.length > 0}
      <button class="archived-toggle" onclick={() => (showArchived = !showArchived)} aria-expanded={showArchived}>
        <Icon name="archive" size={13} />
        <span>{t('archive.list', { n: archived.length })}</span>
        <span class="chev" class:open={showArchived}><Icon name="chevron-right" size={12} /></span>
      </button>
      {#if showArchived}
        <ul class="archived" aria-label={t('archive.title')}>
          {#each archived as session (session.id)}
            <SessionItem {session} active={session.id === selected} {onpick} among={shown} />
          {/each}
        </ul>
      {/if}
    {/if}
  {/if}
  <Toasts />
  <ConfirmDialog />
</nav>

<style>
  .list {
    position: relative;
    height: 100%;
    overflow-y: auto;
    padding: var(--space-2);
  }
  ul {
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .note {
    display: flex;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    color: var(--text-faint);
    font-size: var(--text-sm);
  }
  .archived-toggle {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    margin-top: var(--space-3);
    padding: var(--space-1) var(--space-2);
    border: 0;
    background: none;
    color: var(--text-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    text-align: left;
  }
  .archived-toggle:hover {
    color: var(--text);
  }
  .archived-toggle .chev {
    margin-left: auto;
    display: inline-flex;
    transition: transform var(--normal) var(--ease);
  }
  .archived-toggle .chev.open {
    transform: rotate(90deg);
  }
  .archived {
    opacity: 0.75;
  }
</style>
