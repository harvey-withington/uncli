<script lang="ts">
  import { onMount } from 'svelte'
  import type { Provider } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { namesOf } from '@goodegg/uncli-chat/lib/api'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'

  // A plugin's place in the hub (decision 0039), under its section in
  // Settings → AI Providers: update it when the hub has a newer one, share
  // it, say how it went (each opens the hub's form on GitHub, filled in),
  // or remove it. A plugin that can't be used can only be updated or removed.
  interface Props {
    provider: Provider
  }

  let { provider }: Props = $props()
  const app = useApp()
  const shell = useShell()
  const names = $derived(namesOf(provider))
  const usable = $derived(!provider.plugin?.error)
  const update = $derived(app.hub?.plugins.some(p => p.id === provider.id && p.installed === 'update') ?? false)
  let updating = $state(false)

  // Offline, the hub's own screen says why it couldn't be read.
  onMount(() => {
    if (!app.hub && atServer(app.backend)) void app.loadHub(true).catch(() => {})
  })

  async function install() {
    updating = true
    try {
      await app.installHubPlugin(provider.id)
      shell.toast(t('plugin.updated', names), 'success')
    } catch (e) {
      shell.toast(String(e), 'error')
    }
    updating = false
  }

  async function open(url: Promise<string>) {
    try {
      await app.backend.openURL(await url)
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }

  async function remove() {
    const ok = await shell.confirm({ title: t('plugin.removeTitle', names), message: t('plugin.removeMessage', names), confirmLabel: t('plugin.remove'), danger: true })
    if (!ok) return
    try {
      await app.setProviders(await app.backend.removePlugin(provider.id))
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<div class="part">
  {#if update}
    <p class="muted" role="status">{t('plugin.updateReady', names)}</p>
    <div class="buttons update">
      <button class="btn small primary" onclick={install} disabled={updating}><Icon name={updating ? 'loader' : 'download'} spin={updating} size={13} />{t('plugin.update', names)}</button>
    </div>
  {/if}
  {#if usable}<p class="muted">{t('plugin.reportHint')}</p>{/if}
  <div class="buttons">
    {#if usable}
      <button class="btn small" onclick={() => open(app.backend.pluginReportURL(provider.id, true))}><Icon name="thumbs-up" size={13} />{t('plugin.works')}</button>
      <button class="btn small" onclick={() => open(app.backend.pluginReportURL(provider.id, false))}><Icon name="thumbs-down" size={13} />{t('plugin.doesntWork')}</button>
      <button class="btn small" onclick={() => open(app.backend.pluginShareURL(provider.id))} title={t('plugin.shareHint')}><Icon name="share-2" size={13} />{t('plugin.share')}</button>
    {/if}
    <button class="btn small ghost danger" onclick={remove}><Icon name="trash" size={13} />{t('plugin.remove')}</button>
  </div>
</div>

<style>
  .part {
    margin-top: var(--space-4);
  }
  .muted {
    margin: 0 0 var(--space-2);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .update {
    margin-bottom: var(--space-4);
  }
</style>
