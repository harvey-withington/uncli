<script lang="ts">
  import type { Preferences, SmartBookmark, SmartKind } from '@uncli/chat/lib/api'
  import { t } from '@uncli/chat/lib/i18n.svelte'
  import { SMART_DEFAULT, SMART_KINDS, kindList, toggled } from '@uncli/chat/lib/smartmark'
  import MultiSelect from './MultiSelect.svelte'

  // Settings → General → Smart Bookmark: finished pages of the kinds ticked
  // bookmark themselves (internal/smartmark), with why on the bookmark's
  // tooltip. A switch, and the kinds in one dropdown of checkboxes.
  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const smart = $derived(prefs.smartBookmark ?? SMART_DEFAULT)
  const options = $derived(SMART_KINDS.map(k => ({ value: k, label: t(`smart.kind.${k}`), hint: t(`smart.hint.${k}`) })))

  function save(next: SmartBookmark) {
    void savePrefs({ ...prefs, smartBookmark: next })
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
    grid-template-columns: auto 1fr;
    gap: var(--space-2) var(--space-3);
    align-items: center;
    margin-top: var(--space-3);
    font-size: var(--text-sm);
  }
</style>
