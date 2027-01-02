<script lang="ts">
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import type { AppUpdate } from './appupdate'

  // A newer version of the Android app, above the PCs: Download hands it to
  // the phone's browser, and opening it installs it over this one.

  interface Props {
    update: AppUpdate
    ondownload: () => void
    onlater: () => void
  }

  let { update, ondownload, onlater }: Props = $props()
</script>

<div class="notice" role="status">
  <p><strong>{t('pcs.update', { version: update.version })}</strong> {t('pcs.updateHow')}</p>
  <div class="row">
    <button class="btn primary" onclick={ondownload}>{t('pcs.updateGet')}</button>
    <button class="btn ghost" onclick={onlater}>{t('pcs.updateLater')}</button>
  </div>
</div>

<style>
  .notice {
    margin-bottom: var(--space-3);
    padding: var(--space-3);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    font-size: var(--text-sm);
  }
  p {
    margin: 0 0 var(--space-2);
  }
  .row {
    display: flex;
    gap: var(--space-2);
  }
  .btn {
    min-height: 40px;
  }
</style>
