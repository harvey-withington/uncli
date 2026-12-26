<script lang="ts">
  import type { Preferences } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → Tray and startup: closing the window keeps UNCLI running in
  // the tray (Open and Quit on its icon), and it can start with Windows,
  // minimised. Elsewhere the switch shows, disabled, with why. Answers a
  // quit or restart cut off can carry on as UNCLI starts again (app/resume.go).

  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const app = useApp()
  const supported = $derived(app.boot?.platform === 'windows')
  // Folded, what it says.
  const summary = $derived([
    prefs.startWithWindows && t('settings.startWithWindows'),
    prefs.resumeCutOff && t('settings.resumeCutOff'),
  ].filter(Boolean).join(' · ') || t('settings.startupManual'))
</script>

<SettingsSection id="startup" title={t('settings.startupTitle')} {summary}>
  <p class="muted">{t('settings.startupBody')}</p>
  <label class="check">
    <input
      type="checkbox"
      checked={!!prefs.startWithWindows}
      disabled={!supported}
      onchange={e => savePrefs({ ...prefs, startWithWindows: e.currentTarget.checked })}
    />{t('settings.startWithWindows')}
  </label>
  {#if !supported}<p class="muted note">{t('settings.startupWindowsOnly')}</p>{/if}
  <label class="check resume">
    <input
      type="checkbox"
      checked={!!prefs.resumeCutOff}
      aria-describedby="settings-resume-hint"
      onchange={e => savePrefs({ ...prefs, resumeCutOff: e.currentTarget.checked })}
    />{t('settings.resumeCutOff')}
  </label>
  <p class="muted note" id="settings-resume-hint">{t('settings.resumeCutOffHint')}</p>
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
  .note {
    margin: var(--space-2) 0 0;
  }
  .resume {
    margin-top: var(--space-3);
  }
</style>
