<script lang="ts">
  import { untrack } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import AdminNotice from '../components/AdminNotice.svelte'
  import SessionGroup from '../components/SessionGroup.svelte'
  import UpdateNotice from '../components/UpdateNotice.svelte'
  import { provideApp } from '../lib/context'
  import type { PcLink } from './pclink.svelte'

  // One PC in the Android app's list: its sessions under its name, with
  // New session and its Settings. One that can't be reached stays, with the
  // sessions it had and why; the others carry on.

  interface Props {
    link: PcLink
    onforget: () => void
  }

  let { link, onforget }: Props = $props()
  const app = untrack(() => link.app)
  provideApp(app)
  const status = $derived(link.state === 'unpaired' ? t('peers.unpairedShort') : t(`peers.${link.state}`))
  const canStart = $derived(app.ready && app.cliReady && link.state === 'online')
</script>

<SessionGroup key={link.pc.key} icon="monitor" label={link.name} sessions={app.activeSessions} archived={app.archivedSessions} dot={link.state} {status}>
  {#snippet actions()}
    <button class="btn ghost icon" onclick={() => app.openNewSession()} disabled={!canStart}
      aria-label={t('pcs.new', { name: link.name })} title={canStart ? t('pcs.new', { name: link.name }) : app.ready && !app.cliReady ? t('pcs.cliNotReady', { name: link.name }) : status}>
      <Icon name="plus" size={16} />
    </button>
    <button class="btn ghost icon" onclick={() => app.openSettings()} disabled={!app.ready} aria-label={t('pcs.settings', { name: link.name })} title={t('pcs.settings', { name: link.name })}>
      <Icon name="settings" size={16} />
    </button>
  {/snippet}
  {#snippet empty()}
    {#if link.state === 'unpaired'}
      <p class="note">{t('pcs.unpaired')}</p>
      <button class="btn small" onclick={onforget}>{t('mobile.forget')}</button>
    {:else if app.ready}
      <p class="note">{t('peers.noSessions')}</p>
    {:else if link.failed}
      <p class="note" role="status">{`${status} (${link.failed})`}</p>
      <div class="row">
        <button class="btn small" onclick={() => link.retry()}><Icon name="rotate-ccw" size={14} />{t('mobile.tryAgain')}</button>
        <button class="btn small" onclick={onforget} aria-label={t('pcs.unpair', { name: link.name })}>{t('mobile.forget')}</button>
      </div>
    {:else}
      <p class="note" role="status"><Icon name="loader" spin size={13} /> {t('peers.connecting')}</p>
    {/if}
  {/snippet}
</SessionGroup>
{#if app.ready && link.state === 'online'}
  {#if !app.cliReady}<p class="note" role="status">{t('pcs.cliNotReady', { name: link.name })}</p>{/if}
  <AdminNotice remote />
  <UpdateNotice />
{/if}

<style>
  .btn {
    min-height: 40px;
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
  .btn.icon {
    flex: none;
    min-width: 40px;
  }
  .note {
    margin: 0;
    padding: var(--space-1) var(--space-2) var(--space-2) var(--space-3);
    color: var(--text-muted);
    font-size: var(--text-sm);
  }
</style>
