<script lang="ts">
  import { onMount } from 'svelte'
  import type { Backend, FolderListing } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { takeFocus } from '@goodegg/uncli-chat/lib/actions'
  import ApplyTemplateDialog from './ApplyTemplateDialog.svelte'

  const shell = useShell()

  // Picks a folder by browsing it (Backend.listFolder): New session's
  // folder, on this PC or a server (decision 0021). Folders only; the top
  // lists the home folder and the drives. A folder can be made here, empty
  // or from a folder template (a folder marked as one, applied from its row).

  interface Props {
    backend?: Backend // the server's (a paired server's from the desktop); the app's by default
    title: string
    start?: string // a folder to open at; '' for the top
    onpick: (path: string) => void
    onclose: () => void
  }

  let { backend: given, title, start = '', onpick, onclose }: Props = $props()
  const app = useApp()
  const backend = $derived(given ?? app.backend)
  let listing = $state<FolderListing | null>(null)
  let loading = $state(false)
  // The new folder's name while it's being typed (null: not making one).
  let newName = $state<string | null>(null)
  let making = $state(false)
  let applying = $state<string | null>(null) // the template being applied

  async function open(path: string) {
    loading = true
    newName = null
    try {
      listing = await backend.listFolder(path)
    } catch (e) {
      // A folder that's gone (or can't be read) falls back to the top.
      if (path !== '') return open('')
      shell.toast(String(e), 'error')
    } finally {
      loading = false
    }
  }

  async function makeFolder() {
    const name = newName?.trim()
    if (!listing?.path || !name || making) return
    making = true
    try {
      await open(await backend.makeFolder(listing.path, name))
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      making = false
    }
  }

  function onNameKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault()
      e.stopPropagation() // not New session's Enter
      void makeFolder()
    } else if (e.key === 'Escape') {
      e.stopPropagation() // not the dialog's
      newName = null
    }
  }

  async function made(path: string) {
    applying = null
    shell.toast(t('folders.made', { path }), 'success')
    await open(path)
  }

  onMount(() => void open(start))
</script>

<Modal {title} width={480} {onclose}>
  <div class="where">
    <button class="btn ghost small icon" onclick={() => open(listing?.parent ?? '')} disabled={!listing?.path || loading} aria-label={t('folders.up')} title={t('folders.up')}>
      <Icon name="arrow-up" size={16} />
    </button>
    <span class="path" title={listing?.path}>{listing?.path || t('folders.top')}</span>
    {#if loading}<Icon name="loader" spin size={14} label={t('app.loading')} />{/if}
    <button class="btn ghost small icon" onclick={() => (newName = '')} disabled={!listing?.path || loading || newName !== null} aria-label={t('folders.new')} title={listing?.path ? t('folders.new') : t('folders.newAtTop')}>
      <Icon name="folder-plus" size={16} />
    </button>
  </div>
  {#if newName !== null}
    <div class="new">
      <Icon name="folder" size={16} />
      <input class="input" bind:value={newName} onkeydown={onNameKey} placeholder={t('folders.newName')} aria-label={t('folders.newName')} use:takeFocus spellcheck="false" autocomplete="off" />
      <button class="btn small primary" onclick={makeFolder} disabled={!newName.trim() || making}>{t('folders.make')}</button>
      <button class="btn ghost small icon" onclick={() => (newName = null)} aria-label={t('common.cancel')} title={t('common.cancel')}><Icon name="x" size={14} /></button>
    </div>
  {/if}
  {#if listing}
    {#if listing.folders.length === 0}
      <p class="empty">{t('folders.none')}</p>
    {:else}
      <ul aria-label={t('folders.list')}>
        {#each listing.folders as f (f.path)}
          <li>
            <button class="row" onclick={() => open(f.path)}>
              <Icon name={f.template ? 'layout-template' : 'folder'} size={16} /><span>{f.name}</span>
              {#if !f.template}<Icon name="chevron-right" size={14} />{/if}
            </button>
            {#if f.template}
              <button class="btn small apply" onclick={() => (applying = f.path)} title={t('folders.applyHint')}>{t('folders.apply')}</button>
              <button class="btn ghost small icon into" onclick={() => open(f.path)} aria-label={t('folders.openTemplate', { name: f.name })} title={t('folders.openTemplate', { name: f.name })}>
                <Icon name="chevron-right" size={14} />
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#snippet footer()}
    <button class="btn" onclick={onclose}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={() => listing?.path && onpick(listing.path)} disabled={!listing?.path}>{t('folders.choose')}</button>
  {/snippet}
</Modal>

{#if applying}
  <ApplyTemplateDialog {backend} path={applying} onmade={made} onclose={() => (applying = null)} />
{/if}

<style>
  .where {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-2);
  }
  .where .btn {
    min-width: 44px;
    min-height: 44px;
  }
  .path {
    flex: 1;
    min-width: 0;
    font-family: var(--mono);
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }
  .new {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-2);
    padding-left: var(--space-3);
  }
  .new .input {
    flex: 1;
    min-width: 0;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    max-height: min(50vh, 420px);
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--space-1);
  }
  li:hover {
    background: var(--surface-2);
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .row {
    display: flex;
    flex: 1;
    min-width: 0;
    align-items: center;
    gap: var(--space-3);
    min-height: 44px;
    padding: 0 var(--space-3);
    border: none;
    background: none;
    color: var(--text);
    font-size: var(--text-sm);
    text-align: left;
  }
  .row span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .apply {
    flex-shrink: 0;
  }
  .into {
    flex-shrink: 0;
    min-width: 44px;
    min-height: 44px;
    margin-right: var(--space-1);
  }
  .empty {
    margin: 0;
    color: var(--text-muted);
    font-size: var(--text-sm);
  }
</style>
