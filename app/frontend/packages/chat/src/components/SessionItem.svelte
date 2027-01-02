<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { hold } from '../lib/backguard'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { tintStyle } from '../lib/tint'
  import ActivityBadge from './ActivityBadge.svelte'
  import BackgroundBadge from './BackgroundBadge.svelte'
  import Icon from './Icon.svelte'
  import MessageStamp from './MessageStamp.svelte'
  import { useShell } from '../lib/shell.svelte'
  import { confirmDelete } from '../lib/deletesession'
  import { clickOutside, rootOf } from '../lib/actions'
  import { onServer } from '../lib/servers'

  const shell = useShell()

  interface Props {
    session: SessionView
    active: boolean
    // onpick: what picking it does; showing it here otherwise (an embedded
    // list tells its host instead).
    onpick?: (id: string) => void
    among?: (s: SessionView) => boolean // the list shows only these; all when left out
  }

  let { session, active, onpick, among = () => true }: Props = $props()
  const app = useChat()
  const profile = $derived(app.boot?.profiles.find(p => p.id === session.profileId))
  let editing = $state(false)
  let draft = $state('')
  let open = $state(false) // the actions, folded behind "More" on a touch screen
  // While the box or the actions are open, Back closes them (lib/backguard.ts).
  $effect(() => {
    if (editing) return hold(() => (editing = false))
    if (open) return hold(() => (open = false))
  })

  function startRename() {
    open = false
    draft = session.title
    editing = true
  }

  async function commitRename() {
    if (!editing) return
    editing = false
    const title = draft.trim()
    if (title === session.title) return
    try {
      app.upsertSession(await app.backend.rename(session.id, title))
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }

  // Alt+Up / Alt+Down move the session: the keyboard twin of dragging it.
  function moveWithKeys(e: KeyboardEvent) {
    if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return
    e.preventDefault()
    const { root } = rootOf(e.currentTarget as Node)
    const from = onServer(app.activeSessions.filter(among), session.id).findIndex(s => s.id === session.id)
    app.moveSession(session.id, e.key === 'ArrowUp' ? from - 1 : from + 2, among).then(() => {
      root.querySelector<HTMLElement>(`[data-id="${session.id}"] .main`)?.focus()
    })
  }

  async function archive(e: MouseEvent, on: boolean) {
    e.stopPropagation()
    open = false
    try {
      await app.archive(session.id, on)
      shell.toast(t(on ? 'archive.done' : 'archive.restored', { title: session.title || t('session.untitled') }), 'success')
    } catch (err) {
      shell.toast(String(err), 'error')
    }
  }

  async function remove(e: MouseEvent) {
    e.stopPropagation()
    open = false
    const opts = await confirmDelete(shell, session)
    if (!opts) return
    try {
      await app.remove(session.id, opts)
    } catch (err) {
      shell.toast(String(err), 'error')
    }
  }
</script>

<li class="item" class:active class:open part="item{active ? ' item-current' : ''}" data-id={session.id} style={tintStyle(profile?.hue)}>
  {#if editing}
    <div class="row">
      <span class="mode"><Icon name={profile?.icon ?? 'message-circle'} /></span>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        class="input rename"
        bind:value={draft}
        autofocus
        aria-label={t('session.rename')}
        onblur={commitRename}
        onkeydown={e => {
          if (e.key === 'Enter') commitRename()
          if (e.key === 'Escape') { e.stopPropagation(); editing = false }
        }}
      />
    </div>
  {:else}
    <button
      class="row main"
      onclick={() => (onpick ? onpick(session.id) : app.select(session.id))}
      ondblclick={startRename}
      onkeydown={moveWithKeys}
      aria-current={active ? 'true' : undefined}
      aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
      title={t('session.moveHint')}
    >
      <span class="mode" title={profile?.label}><Icon name={profile?.icon ?? 'message-circle'} label={profile?.label} /></span>
      <span class="text">
        <span class="title" class:untitled={!session.title}>{session.title || t('session.untitled')}</span>
        <span class="meta">
          <ActivityBadge state={session.state} />
          <BackgroundBadge {session} />
          {#if session.state === 'idle'}<span class="model">{session.model}</span>{/if}
          <span class="end"><MessageStamp at={session.lastMessageAt} /></span>
        </span>
      </span>
    </button>
    <span class="actions" data-no-drag use:clickOutside={() => (open = false)}>
      <button class="btn ghost small icon more" onclick={() => (open = true)} aria-expanded={open} aria-label={t('session.more')} title={t('session.more')}><Icon name="ellipsis" size={16} /></button>
      <button class="btn ghost small icon" onclick={startRename} aria-label={t('session.rename')} title={t('session.rename')}><Icon name="pencil" size={13} /></button>
      {#if session.archived}
        <button class="btn ghost small icon" onclick={e => archive(e, false)} aria-label={t('archive.restore')} title={t('archive.restore')}><Icon name="archive-restore" size={13} /></button>
      {:else}
        <button class="btn ghost small icon" onclick={e => archive(e, true)} aria-label={t('archive.archive')} title={t('archive.archive')}><Icon name="archive" size={13} /></button>
      {/if}
      <button class="btn ghost small icon" onclick={remove} aria-label={t('session.delete')} title={t('session.delete')}><Icon name="trash" size={13} /></button>
    </span>
  {/if}
</li>

<style>
  .item {
    position: relative;
    list-style: none;
    border-radius: var(--radius);
    transition: background var(--fast) var(--ease);
  }
  .item:hover {
    background: var(--surface-2);
  }
  .item.active {
    background: var(--surface);
    box-shadow: var(--shadow-sm), inset 0 0 0 1px var(--border), inset 3px 0 0 var(--tint, var(--accent));
  }
  .row {
    display: flex;
    align-items: flex-start;
    gap: var(--space-3);
    width: 100%;
    padding: 9px var(--space-3);
    border: 0;
    background: none;
    text-align: left;
    border-radius: var(--radius);
  }
  .mode {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    margin-top: 1px;
    border-radius: 8px;
    background: var(--tint-soft, var(--surface-2));
    color: var(--tint, var(--text-muted));
    flex: none;
  }
  .text {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
    gap: 1px;
  }
  .title {
    font-size: var(--text-sm);
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .untitled {
    color: var(--text-muted);
    font-style: italic;
  }
  .meta {
    display: flex;
    gap: var(--space-2);
    min-height: 18px;
    align-items: center;
  }
  /* The last message's time, at the row's right. */
  .end {
    flex: none;
    margin-left: auto;
  }
  .model {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .actions {
    position: absolute;
    top: 6px;
    right: 6px;
    display: flex;
    padding-left: var(--space-3);
    border-radius: var(--radius-sm);
    background: linear-gradient(to right, transparent, var(--surface-2) 12px);
    opacity: 0;
    transition: opacity var(--fast) var(--ease);
  }
  .item.active .actions {
    background: linear-gradient(to right, transparent, var(--surface) 12px);
  }
  .item:hover .actions,
  .item:focus-within .actions {
    opacity: 1;
  }
  .actions .more {
    display: none;
  }
  /* Touch screens can't hover: "More" is always there, beside the text
     rather than over it, and opens the actions in its place. */
  @media (hover: none) {
    .item {
      display: flex;
      align-items: center;
    }
    .main {
      flex: 1;
      width: auto;
      min-width: 0;
    }
    .item .actions,
    .item.active .actions {
      position: static;
      flex: none;
      padding-left: 0;
      background: none;
      opacity: 1;
    }
    .item:not(.open) .actions .btn:not(.more) {
      display: none;
    }
    .item:not(.open) .actions .more {
      display: inline-flex;
    }
  }
  .rename {
    flex: 1;
    height: 28px;
  }
</style>
