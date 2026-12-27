<script lang="ts">
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import type { SettingsFold } from '../lib/settingsfold.svelte'

  // Expand all, collapse all, and one section open at a time or many.
  let { fold }: { fold: SettingsFold } = $props()
  const single = $derived(fold.mode === 'single')
  const hint = $derived(t(single ? 'fold.singleHint' : 'fold.multiHint'))
</script>

<div class="fold" role="toolbar" aria-label={t('fold.label')}>
  <button class="btn ghost small icon" title={t('fold.expandAll')} aria-label={t('fold.expandAll')} onclick={() => fold.expandAll()}><Icon name="chevrons-up-down" size={14} /></button>
  <button class="btn ghost small icon" title={t('fold.collapseAll')} aria-label={t('fold.collapseAll')} onclick={() => fold.collapseAll()}><Icon name="chevrons-down-up" size={14} /></button>
  <button class="btn ghost small icon" title={hint} aria-label={t('fold.single')} aria-pressed={single} onclick={() => fold.toggleMode()}><Icon name={single ? 'list-collapse' : 'list-tree'} size={14} /></button>
</div>

<style>
  /* Pinned to the top as the sections scroll under it. */
  .fold {
    position: sticky;
    top: 0;
    z-index: 1;
    display: flex;
    justify-content: flex-end;
    gap: 2px;
    padding-bottom: 2px;
    background: var(--surface);
  }
</style>
