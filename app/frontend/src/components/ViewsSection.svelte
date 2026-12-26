<script lang="ts">
  import type { Preferences } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → AI Providers → MCP Apps: whether MCP servers' views of their
  // results are shown (decision 0044). On to start with; off, CLIs aren't
  // told UNCLI shows them. Takes effect at each session's next message.
  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const app = useApp()
  // Only the first provider's CLI shows views today.
  const names = $derived(app.namesFor())
  // Folded, what it says.
  const summary = $derived(t(prefs.mcpApps !== false ? 'settings.on' : 'settings.off'))
</script>

<SettingsSection id="views" title={t('settings.viewsTitle')} {summary}>
  <p class="muted">{t('settings.viewsBody')}</p>
  <label class="check">
    <input
      type="checkbox"
      checked={prefs.mcpApps !== false}
      onchange={e => savePrefs({ ...prefs, mcpApps: e.currentTarget.checked })}
    />{t('settings.views')}
  </label>
  <p class="hint">{t('settings.viewsScope', names)}</p>
</SettingsSection>

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
  }
  .hint {
    margin: var(--space-2) 0 0;
    color: var(--text-muted);
    font-size: var(--text-xs);
  }
</style>
