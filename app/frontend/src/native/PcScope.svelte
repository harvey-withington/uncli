<script lang="ts">
  import { untrack } from 'svelte'
  import ImportDialog from '../components/ImportDialog.svelte'
  import NewSessionDialog from '../components/NewSessionDialog.svelte'
  import PairRequestDialog from '../components/PairRequestDialog.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { provideApp } from '../lib/context'
  import MobileSettings from '../mobile/MobileSettings.svelte'
  import PushSection from '../mobile/PushSection.svelte'
  import type { PushSwitch } from '../mobile/push'
  import type { PcLink } from './pclink.svelte'

  // What one PC shows over everything, whatever else is on screen: its New
  // session, import and Settings dialogs, and a device asking to pair with
  // it. It also passes on the session its store selects (tapped in the
  // list, or just made).

  interface Props {
    link: PcLink
    deviceName: string
    push: PushSwitch
    onpick: (id: string) => void
    onrename: (name: string) => void
    onforget: () => void
  }

  let { link, deviceName, push, onpick, onrename, onforget }: Props = $props()
  const app = untrack(() => link.app)
  provideApp(app)

  let picked = ''
  $effect(() => {
    const id = app.currentId ?? ''
    if (id && id !== picked) untrack(() => onpick(id))
    picked = id
  })
  // Each reconnect may follow a restart on another version, and brings back
  // a list that couldn't be fetched.
  $effect(() => {
    if (app.connection?.state !== 'online') return
    untrack(() => {
      void link.retry()
      void link.readVersion()
    })
  })
</script>

{#if app.newSessionOpen}{#key app.newSessionSeq}<NewSessionDialog />{/key}{/if}
{#if app.importOpen}<ImportDialog />{/if}
{#if app.settingsOpen}
  <MobileSettings title={t('pcs.settings', { name: link.name })} server={link.pc.key} nickname={link.name} {onrename} {deviceName}
    version={link.version?.app ?? ''} {onforget} onclose={() => (app.settingsOpen = false)}>
    {#snippet notifications()}<PushSection native={push} />{/snippet}
  </MobileSettings>
{/if}
<PairRequestDialog />
