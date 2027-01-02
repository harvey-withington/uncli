<script lang="ts">
  import SettingsPanel from '../components/SettingsPanel.svelte'
  import SettingsSection from '../components/SettingsSection.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { onMount, untrack, type Snippet } from 'svelte'
  import { hold } from '@goodegg/uncli-chat/lib/backguard'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { useApp } from '../lib/context'
  import { SettingsFold } from '../lib/settingsfold.svelte'
  import { loadSettingsTab, nextTab, saveSettingsTab, showSection, tabsFor, type SettingsTab } from '../lib/settings'

  const shell = useShell()
  const app = useApp()

  // The phone's Settings: the desktop's tabs (lib/settings.ts), along the
  // top, with the desktop's own sections, which change the PC's settings
  // (decisions 0054, 0055, 0057, 0058). What's the phone's own is its look
  // (Appearance), its notifications (Application, from the slot, above the
  // PC's) and, first on Remote access, this device and the server it's
  // paired with: its nickname, shown instead of its address everywhere but
  // here, and Forget this device, which drops its token here and takes it
  // off the server's list.

  interface Props {
    title?: string // names the PC, where there are several
    server: string
    nickname: string
    onrename: (nickname: string) => void
    deviceName: string
    version: string
    onforget: () => void
    onclose: () => void
    notifications?: Snippet
  }

  let { title = t('mobile.settings'), server, nickname, onrename, deviceName, version, onforget, onclose, notifications }: Props = $props()

  const tabs = $derived(tabsFor(app.boot?.platform))
  const fold = new SettingsFold()
  let tab = $state<SettingsTab>(untrack(() => loadSettingsTab(tabs)))
  let panel: HTMLElement | undefined = $state()

  // The tabs can be wider than the phone: the chosen one is scrolled to.
  function showTab() {
    document.getElementById(`settings-tab-${tab}`)?.scrollIntoView?.({ inline: 'center', block: 'nearest' })
  }
  onMount(showTab)
  // Back closes Settings, not the session under it (lib/backguard.ts).
  onMount(() => hold(() => onclose()))

  function choose(next: SettingsTab) {
    tab = next
    saveSettingsTab(next)
    panel?.scrollTo?.({ top: 0 })
    showTab()
  }

  // Opened at a section, from New session or a chat that couldn't sign in.
  $effect(() => {
    const at = app.settingsAt
    if (!at) return
    app.settingsAt = ''
    showSection(at, untrack(() => tabs), choose, fold)
  })

  // ← / → / Home / End move between the tabs (one tab stop).
  function onkeydown(e: KeyboardEvent) {
    const next = nextTab(tabs, tab, e.key, true)
    if (!next) return
    e.preventDefault()
    choose(next)
    ;(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`[data-tab="${next}"]`)?.focus()
  }

  async function forget() {
    const ok = await shell.confirm({ title: t('mobile.forgetTitle', { server: nickname || server }), message: t('mobile.forgetBody', { server: nickname || server }), confirmLabel: t('mobile.forget'), danger: true })
    if (ok) onforget()
  }
</script>

<Modal {title} width={480} {onclose}>
  <div class="tabs" role="tablist" aria-label={t('settings.tabs')} tabindex="-1" {onkeydown}>
    {#each tabs as k (k)}
      <button
        role="tab"
        data-tab={k}
        id="settings-tab-{k}"
        aria-selected={tab === k}
        aria-controls="settings-panel"
        tabindex={tab === k ? 0 : -1}
        class:on={tab === k}
        onclick={() => choose(k)}
      >{t(`settings.tab.${k}`)}</button>
    {/each}
  </div>
  <div class="panel" id="settings-panel" role="tabpanel" aria-labelledby="settings-tab-{tab}" tabindex="-1" bind:this={panel}>
    <SettingsPanel {tab} {fold} {notifications}>
      {#snippet device()}
        <SettingsSection id="device" title={t('mobile.thisDevice')} summary={deviceName}>
          <dl>
            <dt>{t('mobile.deviceName')}</dt>
            <dd>{deviceName || '–'}</dd>
            <dt>{t('mobile.server')}</dt>
            <dd>{server}</dd>
            <dt>{t('mobile.serverVersion')}</dt>
            <dd>{version || '–'}</dd>
          </dl>
        </SettingsSection>
        <SettingsSection id="pairing" title={t('mobile.pairing')} summary={nickname || server}>
          <label class="field">
            <span>{t('mobile.nickname')}</span>
            <input class="input" value={nickname} onchange={e => onrename(e.currentTarget.value)} maxlength="40" autocomplete="off" placeholder={t('mobile.nicknamePlaceholder')} aria-describedby="nickname-hint" />
          </label>
          <p class="muted" id="nickname-hint">{t('mobile.nicknameHint')}</p>
          <p class="muted">{t('mobile.forgetHint')}</p>
          <button class="btn danger-outline" onclick={forget}>{t('mobile.forget')}</button>
        </SettingsSection>
      {/snippet}
    </SettingsPanel>
  </div>
</Modal>

<style>
  /* The tabs along the top, sharing the width; sideways scrolling only
     if a translation can't fit. */
  .tabs {
    display: flex;
    gap: 0;
    margin: 0 0 var(--space-3);
    overflow-x: auto;
    scrollbar-width: none;
    border-bottom: 1px solid var(--border);
  }
  .tabs button {
    flex: 1 0 auto;
    min-height: 44px;
    padding: 0 6px;
    border: none;
    border-bottom: 2px solid transparent;
    background: none;
    color: var(--text-muted);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .tabs button.on {
    color: var(--accent);
    border-bottom-color: var(--accent);
    font-weight: 500;
  }
  .panel {
    /* One height for every tab, so switching doesn't make the sheet jump;
       a tab longer than that scrolls. */
    height: min(560px, calc(100dvh - 230px));
    overflow-x: hidden;
    overflow-y: auto;
    scroll-padding-top: 48px; /* clear of FoldToolbar, pinned there */
    outline: none;
  }
  /* The desktop's sections, with buttons a thumb can hit, one line each. */
  .panel :global(.btn) {
    min-height: 40px;
    white-space: nowrap;
  }
  .panel :global(.btn.icon) {
    min-width: 40px;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: var(--space-1) var(--space-3);
    margin: 0;
    font-size: var(--text-sm);
  }
  dt {
    color: var(--text-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin-bottom: var(--space-1);
    font-size: var(--text-sm);
  }
  .field .input {
    min-height: 44px;
    font-size: 16px; /* no zoom on focus */
  }
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .danger-outline {
    min-height: 44px;
    color: var(--danger);
    border-color: var(--danger);
  }
</style>
