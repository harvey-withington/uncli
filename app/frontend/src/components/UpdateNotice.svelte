<script lang="ts">
  import { useApp } from '../lib/context'
  import { wentBackText } from '../lib/update'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'

  // A newer UNCLI release (decision 0025), above the sidebar's footer on
  // the PC and atop the session list on the phone: Update now, and what's
  // new on its release page. Then how far it's got: downloading, handed to
  // the installer (UNCLI restarts in a moment), or why it failed. Where
  // Update now can't work on this PC (blocked: README, "Updates"), why, with
  // Download (the release page) instead. An update the PC undid by itself
  // (decision 0053) says so, until dismissed or another is tried. Nothing
  // while there's neither.
  const DISMISSED = 'uncli-update-went-back-seen'
  const app = useApp()
  const u = $derived(app.update)
  const version = $derived(u?.latest?.version ?? '')
  let dismissed = $state(localStorage.getItem(DISMISSED) ?? '')
  const wentBack = $derived(u?.state === 'idle' && u.wentBack?.at !== dismissed ? wentBackText(u) : '')
  const shown = $derived(!!u && (u.available || !!wentBack || u.state === 'downloading' || u.state === 'installing'))

  function dismiss() {
    dismissed = u?.wentBack?.at ?? ''
    localStorage.setItem(DISMISSED, dismissed)
  }
</script>

{#if u && shown}
  <div class="update" class:failed={u.state === 'error' || !!u.blocked || !!wentBack} role="status">
    {#if u.state === 'downloading'}
      <p><Icon name="loader" spin size={14} />{t('update.downloading', { version, percent: u.percent ?? 0 })}</p>
    {:else if u.state === 'installing'}
      <p><Icon name="loader" spin size={14} />{t('update.installing', { version })}</p>
    {:else if wentBack}
      <p><Icon name="triangle-alert" size={14} /><span>{wentBack}</span></p>
      <div class="acts">
        {#if u.available && !u.blocked}
          <button class="btn primary small" onclick={() => app.installUpdate()}>{t(version === u.wentBack?.version ? 'update.retry' : 'update.now')}</button>
        {/if}
        <button class="btn ghost small" onclick={dismiss}>{t('common.dismiss')}</button>
      </div>
    {:else if u.blocked}
      <p><Icon name="triangle-alert" size={14} /><span>{t('update.blocked', { version, why: u.blocked })}</span></p>
      {#if u.latest?.url}
        <div class="acts">
          <button class="btn primary small" onclick={() => app.backend.openURL(u.latest?.url ?? '')}>{t('update.download')}</button>
        </div>
      {/if}
    {:else}
      <p><Icon name={u.state === 'error' ? 'triangle-alert' : 'circle-arrow-up'} size={14} /><span>{u.state === 'error' ? t('update.failed', { error: u.error ?? '' }) : t('update.available', { version })}</span></p>
      <div class="acts">
        <button class="btn primary small" onclick={() => app.installUpdate()}>{t(u.state === 'error' ? 'update.retry' : 'update.now')}</button>
        {#if u.latest?.url}
          <button class="btn ghost small" onclick={() => app.backend.openURL(u.latest?.url ?? '')}>{t('update.whatsNew')}</button>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .update {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--accent-soft);
    font-size: var(--text-sm);
    margin-bottom: var(--space-3);
  }
  .update.failed {
    border-color: var(--danger);
    background: var(--surface-2);
  }
  p {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    margin: 0;
  }
  /* An error can carry a path or a long unbroken run: it wraps inside the
     notice rather than overflowing it, and a long one scrolls rather than
     taking over the sidebar. */
  p span {
    min-width: 0;
    overflow-wrap: anywhere;
    max-height: 10lh;
    overflow-y: auto;
  }
  p :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }
</style>
