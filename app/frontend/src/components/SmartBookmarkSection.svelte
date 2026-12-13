<script lang="ts">
  import type { SmartBookmark, SmartKind } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { SMART_DEFAULT, SMART_KINDS, kindList, toggled } from '@goodegg/uncli-chat/lib/smartmark'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { useApp } from '../lib/context'
  import MultiSelect from './MultiSelect.svelte'

  // Settings → General → Smart Bookmark: finished pages of the kinds ticked
  // bookmark themselves (internal/smartmark), with why on the bookmark's
  // tooltip. A switch, and the kinds in one dropdown of checkboxes. Saved
  // through its own call, so the phone's Settings has it too.
  const app = useApp()
  const shell = useShell()
  const smart = $derived(app.boot?.preferences.smartBookmark ?? SMART_DEFAULT)
  const options = $derived(SMART_KINDS.map(k => ({ value: k, label: t(`smart.kind.${k}`), hint: t(`smart.hint.${k}`) })))

  async function save(next: SmartBookmark) {
    try {
      app.patchBoot({ preferences: await app.backend.setSmartBookmark($state.snapshot(next)) }) // plain data, not reactive proxies
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<section id="settings-smartbookmark">
  <h3>{t('smart.title')}</h3>
  <p class="muted">{t('smart.body')}</p>
  <label class="check">
    <input type="checkbox" checked={smart.on} onchange={e => save({ ...smart, on: e.currentTarget.checked })} />{t('smart.on')}
  </label>
  <div class="grid">
    <label for="smart-kinds">{t('smart.lookFor')}</label>
    <MultiSelect
      id="smart-kinds"
      label={t('smart.lookForLabel', { list: kindList(smart.kinds) })}
      summary={kindList(smart.kinds)}
      {options}
      selected={smart.kinds}
      disabled={!smart.on}
      onchange={(k: SmartKind, on: boolean) => save({ ...smart, kinds: toggled(smart.kinds, k, on) })}
    />
  </div>
</section>

<style>
  section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-1);
    font-size: var(--text-md);
  }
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
  .grid {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--space-2) var(--space-3);
    align-items: center;
    margin-top: var(--space-3);
    font-size: var(--text-sm);
  }
</style>
