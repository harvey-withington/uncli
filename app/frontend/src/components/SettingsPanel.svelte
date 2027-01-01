<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { useApp } from '../lib/context'
  import type { SettingsTab } from '../lib/settings'
  import { setSettingsFold, type SettingsFold } from '../lib/settingsfold.svelte'
  import AppearanceSection from './AppearanceSection.svelte'
  import CacheSection from './CacheSection.svelte'
  import ContainersSection from './ContainersSection.svelte'
  import DecisionSection from './DecisionSection.svelte'
  import EditorSection from './EditorSection.svelte'
  import FoldToolbar from './FoldToolbar.svelte'
  import NotifySection from './NotifySection.svelte'
  import PeersSection from './PeersSection.svelte'
  import PluginHub from './PluginHub.svelte'
  import ProviderSection from './ProviderSection.svelte'
  import QuickSection from './QuickSection.svelte'
  import RemoteSection from './RemoteSection.svelte'
  import SafeSection from './SafeSection.svelte'
  import SmartBookmarkSection from './SmartBookmarkSection.svelte'
  import StartupSection from './StartupSection.svelte'
  import UpdateSection from './UpdateSection.svelte'
  import ViewsSection from './ViewsSection.svelte'

  // A Settings tab's sections, the same in the window and on the phone,
  // each folded to a summary, under the controls that fold them. The phone
  // adds sections of its own: its notifications, and what it's paired with.
  interface Props {
    tab: SettingsTab
    fold: SettingsFold
    notifications?: Snippet
    device?: Snippet
  }

  let { tab, fold, notifications, device }: Props = $props()
  // svelte-ignore state_referenced_locally
  setSettingsFold(fold)
  const app = useApp()
  const prefs = $derived(app.boot?.preferences)
  const savePrefs = app.savePrefs
  // What the tab's dot is about: folded, the section that says it is hidden.
  const attention = $derived(fold.folds ? (app.attention[tab] ?? []) : [])
</script>

<div class="sections">
  {#if fold.folds}<FoldToolbar {fold} />{/if}
  {#each attention as key (key)}
    <p class="attention"><Icon name="triangle-alert" size={14} />{t(key)}</p>
  {/each}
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
  {:else if tab === 'remote'}
    {@render device?.()}
    <RemoteSection {savePrefs} />
    <PeersSection />
  {:else if tab === 'containers'}
    <ContainersSection />
  {/if}
</div>

<style>
  .sections {
    container: settings / inline-size;
  }
  .attention {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0 0 var(--space-2);
    font-size: var(--text-sm);
    color: var(--warning);
  }
</style>
