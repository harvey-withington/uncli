<script lang="ts">
  import AppearanceSection from '../components/AppearanceSection.svelte'
  import CacheSection from '../components/CacheSection.svelte'
  import ContainersSection from '../components/ContainersSection.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import DecisionSection from '../components/DecisionSection.svelte'
  import EditorSection from '../components/EditorSection.svelte'
  import NotifySection from '../components/NotifySection.svelte'
  import PeersSection from '../components/PeersSection.svelte'
  import PluginHub from '../components/PluginHub.svelte'
  import ProviderSection from '../components/ProviderSection.svelte'
  import QuickSection from '../components/QuickSection.svelte'
  import RemoteSection from '../components/RemoteSection.svelte'
  import SafeSection from '../components/SafeSection.svelte'
  import SmartBookmarkSection from '../components/SmartBookmarkSection.svelte'
  import StartupSection from '../components/StartupSection.svelte'
  import UpdateSection from '../components/UpdateSection.svelte'
  import ViewsSection from '../components/ViewsSection.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { onMount, untrack, type Snippet } from 'svelte'
  import { hold } from '@goodegg/uncli-chat/lib/backguard'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { useApp } from '../lib/context'
  import { loadSettingsTab, nextTab, saveSettingsTab, showSection, tabsFor, type SettingsTab } from '../lib/settings'

  const shell = useShell()
  const app = useApp()

  // The phone's Settings: the desktop's tabs (lib/settings.ts), along the
  // top, with the desktop's own sections, which change the PC's settings
  // (decisions 0054, 0055, 0057, 0058). What's the phone's own is its look
  // (Appearance), its notifications (Application, from the slot, above the
  // PC's) and, first on Remote access, this device and the server it's
  // paired with: its nickname, shown instead of its address everywhere but
  // here, and Forget this device, which drops its token here; the server
  // keeps it listed until it's revoked there.

  interface Props {
    server: string
    nickname: string
    onrename: (nickname: string) => void
    deviceName: string
    version: string
    onforget: () => void
    onclose: () => void
    notifications?: Snippet
  }

  let { server, nickname, onrename, deviceName, version, onforget, onclose, notifications }: Props = $props()

  const tabs = $derived(tabsFor(app.boot?.platform))
  const prefs = $derived(app.boot?.preferences)
  const savePrefs = app.savePrefs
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
    showSection(at, untrack(() => tabs), choose)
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
    const ok = await shell.confirm({ title: t('mobile.forgetTitle'), message: t('mobile.forgetBody', { server: nickname || server }), confirmLabel: t('mobile.forget'), danger: true })
    if (ok) onforget()
  }
</script>

<Modal title={t('mobile.settings')} width={480} {onclose}>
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
    {#if tab === 'general'}
      <AppearanceSection />
      {#if prefs}
        <EditorSection {prefs} {savePrefs} />
        <QuickSection {prefs} {savePrefs} />
        <SmartBookmarkSection />
      {/if}
    {:else if tab === 'application'}
      {@render notifications?.()}
      {#if prefs}
        <NotifySection {prefs} {savePrefs} />
        <StartupSection {prefs} {savePrefs} />
        <UpdateSection {prefs} {savePrefs} />
      {/if}
    {:else if tab === 'approvals'}
      <SafeSection {savePrefs} />
      {#if prefs}<DecisionSection {prefs} {savePrefs} />{/if}
    {:else if tab === 'providers'}
      {#each app.boot?.providers ?? [] as p (p.id)}
        <ProviderSection provider={p} />
      {/each}
      {#if prefs}
        <CacheSection {prefs} {savePrefs} />
        <ViewsSection {prefs} {savePrefs} />
      {/if}
    {:else if tab === 'plugins'}
      <PluginHub />
    {:else if tab === 'containers'}
      <ContainersSection />
    {:else}
      <section>
        <h3>{t('mobile.thisDevice')}</h3>
        <dl>
          <dt>{t('mobile.deviceName')}</dt>
          <dd>{deviceName || '–'}</dd>
          <dt>{t('mobile.server')}</dt>
          <dd>{server}</dd>
          <dt>{t('mobile.serverVersion')}</dt>
          <dd>{version || '–'}</dd>
        </dl>
      </section>
      <section>
        <h3>{t('mobile.pairing')}</h3>
        <label class="field">
          <span>{t('mobile.nickname')}</span>
          <input class="input" value={nickname} onchange={e => onrename(e.currentTarget.value)} maxlength="40" autocomplete="off" placeholder={t('mobile.nicknamePlaceholder')} aria-describedby="nickname-hint" />
        </label>
        <p class="muted" id="nickname-hint">{t('mobile.nicknameHint')}</p>
        <p class="muted">{t('mobile.forgetHint')}</p>
        <button class="btn danger-outline" onclick={forget}>{t('mobile.forget')}</button>
      </section>
      <RemoteSection />
      <PeersSection />
    {/if}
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
    outline: none;
  }
  /* The desktop's sections, with buttons a thumb can hit, one line each. */
  .panel :global(.btn) {
    min-height: 40px;
    white-space: nowrap;
  }
  section + section,
  :global(section) + section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  section + :global(#settings-remote) {
    margin-top: var(--space-4);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  /* The first section of a tab needs no divider above it. */
  .panel > :global(section:first-child) {
    margin-top: 0;
    padding-top: 0;
    border-top: 0;
  }
  h3 {
    margin: 0 0 var(--space-2);
    font-size: var(--text-md);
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
