<script lang="ts">
  import type { AutoSummary } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { AUTO_SUMMARY_MIN_WORDS } from '@goodegg/uncli-chat/lib/outline'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { useApp } from '../lib/context'

  // The phone's Settings → General → Summaries: which answers summarise
  // themselves as they finish, saved through its own call (setAutoSummary).
  // On the desktop it's part of Quick tasks, beside the model that writes
  // them, which stays the PC's to choose.
  const app = useApp()
  const shell = useShell()
  const modes: AutoSummary[] = ['off', 'long', 'always']
  const mode = $derived(app.boot?.preferences.autoSummary ?? 'off')

  async function save(next: AutoSummary) {
    try {
      app.patchBoot({ preferences: await app.backend.setAutoSummary(next) })
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<section id="settings-summaries">
  <h3>{t('settings.autoSummary')}</h3>
  <select class="select" aria-label={t('settings.autoSummary')} aria-describedby="summaries-hint" value={mode} onchange={e => save(e.currentTarget.value as AutoSummary)}>
    {#each modes as m (m)}
      <option value={m}>{t(`settings.autoSummary.${m}`)}</option>
    {/each}
  </select>
  <p class="hint" id="summaries-hint">{t(`settings.autoSummaryHint.${mode}`, { n: AUTO_SUMMARY_MIN_WORDS })}</p>
</section>

<style>
  section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-2);
    font-size: var(--text-md);
  }
  .select {
    width: 100%;
    min-height: 44px;
  }
  .hint {
    margin: var(--space-2) 0 0;
    color: var(--text-muted);
    font-size: var(--text-sm);
  }
</style>
