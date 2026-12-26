<script lang="ts">
  import type { AutoSummary, ModelRef, Preferences } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { modelOptions } from '@goodegg/uncli-chat/lib/models'
  import { AUTO_SUMMARY_MIN_WORDS } from '@goodegg/uncli-chat/lib/outline'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → General → Quick tasks: one provider and model for small jobs
  // outside sessions (titles, page summaries), and when pages are
  // summarised on their own.
  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const app = useApp()
  const providers = $derived(app.boot?.providers ?? [])
  const provider = $derived(prefs.quickTaskModel.provider)
  // One chosen here, then uninstalled.
  const gone = $derived(!providers.some(p => p.id === provider))
  const quickModels = $derived(modelOptions(app.modelsFor(provider), prefs.quickTaskModel.model, t('model.cliDefault', app.namesFor(provider))))
  const summaryModes: AutoSummary[] = ['off', 'long', 'always']

  const save = (quickTaskModel: ModelRef) => savePrefs({ ...prefs, quickTaskModel })
  // Each provider has models of its own: a new one starts on its default.
  const setProvider = (id: string) => save({ provider: id, model: '' })
  const setModel = (model: string) => save({ provider, model })
  // Folded, what it says.
  const summary = $derived([
    gone ? t('settings.quickGone', { provider }) : providers.find(p => p.id === provider)?.label,
    quickModels.find(m => m.value === prefs.quickTaskModel.model)?.label ?? prefs.quickTaskModel.model,
    t(`settings.autoSummary.${prefs.autoSummary}`),
  ].join(' · '))
</script>

<SettingsSection id="quick" title={t('settings.quickTitle')} {summary} warn={gone}>
  <p class="muted">{t('settings.quickBody')}</p>
  <div class="grid">
    <label for="quick-provider">{t('settings.quickProvider')}</label>
    <select id="quick-provider" class="select" value={provider} onchange={e => setProvider(e.currentTarget.value)}>
      {#if gone}<option value={provider} disabled>{t('settings.quickGone', { provider })}</option>{/if}
      {#each providers as p (p.id)}
        <option value={p.id}>{p.label}</option>
      {/each}
    </select>
    <label for="quick-model">{t('settings.quickModel')}</label>
    <select id="quick-model" class="select" value={prefs.quickTaskModel.model} onchange={e => setModel(e.currentTarget.value)}>
      {#each quickModels as m (m.value)}
        <option value={m.value}>{m.label}</option>
      {/each}
    </select>
    <label for="auto-summary">{t('settings.autoSummary')}</label>
    <select id="auto-summary" class="select" value={prefs.autoSummary} onchange={e => savePrefs({ ...prefs, autoSummary: e.currentTarget.value as AutoSummary })}>
      {#each summaryModes as m (m)}
        <option value={m}>{t(`settings.autoSummary.${m}`)}</option>
      {/each}
    </select>
    <span></span>
    <span class="hint">{t(`settings.autoSummaryHint.${prefs.autoSummary}`, { n: AUTO_SUMMARY_MIN_WORDS })}</span>
  </div>
</SettingsSection>

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .grid {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: var(--space-2) var(--space-3);
    align-items: center;
    font-size: var(--text-sm);
  }
  .hint {
    margin-top: -2px;
    color: var(--text-muted);
    font-size: var(--text-xs);
  }
</style>
