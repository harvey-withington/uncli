<script lang="ts">
  import type { Preferences, PromptCache } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → AI Providers → Conversation cache: how long a session's
  // conversation stays cached after its last message. Takes effect at each
  // session's next message.
  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const app = useApp()
  // Only the first provider's CLI takes a cache lifetime today.
  const names = $derived(app.namesFor())
  const choices: PromptCache[] = ['auto', '5m', '1h']
  const current = $derived(prefs.promptCache ?? 'auto')
  // Folded, what it says.
  const summary = $derived(t(`settings.cache.${current}`))
</script>

<SettingsSection id="cache" title={t('settings.cacheTitle')} {summary}>
  <p class="muted">{t('settings.cacheBody')}</p>
  <select
    class="select"
    aria-label={t('settings.cacheTitle')}
    value={current}
    onchange={e => savePrefs({ ...prefs, promptCache: e.currentTarget.value as PromptCache })}
  >
    {#each choices as c (c)}
      <option value={c}>{t(`settings.cache.${c}`)}</option>
    {/each}
  </select>
  <p class="hint">{t(`settings.cacheHint.${current}`, names)}</p>
  <p class="hint">{t('settings.cacheScope', names)}</p>
</SettingsSection>

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .select {
    width: 100%;
  }
  .hint {
    margin: var(--space-2) 0 0;
    color: var(--text-muted);
    font-size: var(--text-xs);
  }
</style>
