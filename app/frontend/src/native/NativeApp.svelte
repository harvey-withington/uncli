<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte'
  import ConfirmDialog from '@goodegg/uncli-chat/components/ConfirmDialog.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import Toasts from '@goodegg/uncli-chat/components/Toasts.svelte'
  import { namesOf, parseRef, providerOf } from '@goodegg/uncli-chat/lib/api'
  import { hold } from '@goodegg/uncli-chat/lib/backguard'
  import { setNames, t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { provideShell, Shell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { wide } from '@goodegg/uncli-chat/mobile/wide.svelte'
  import { loadDeviceName } from '../mobile/pairing'
  import { phoneNav } from '../mobile/phonenav'
  import type { PushSwitch } from '../mobile/push'
  import AddPc from './AddPc.svelte'
  import { isPutOff, newerApp, putOff, type AppUpdate } from './appupdate'
  import AppUpdateNotice from './AppUpdateNotice.svelte'
  import type { NativeHost, PhonePC } from './host'
  import PcList from './PcList.svelte'
  import PcGroup from './PcGroup.svelte'
  import { PcLink } from './pclink.svelte'
  import PcScope from './PcScope.svelte'
  import PcSession from './PcSession.svelte'

  // The Android app (decision 0063): every paired PC's sessions in one
  // list, a group each, and the open session over it, or beside it on a
  // tablet. Each PC has its own store and connection (PcLink), so a PC's
  // settings, CLIs and new sessions are that PC's, and one that's off holds
  // up no other.

  interface Props {
    host: NativeHost
  }

  let { host }: Props = $props()
  const shell = new Shell()
  provideShell(shell)
  let links = $state.raw<PcLink[]>([])
  let loaded = $state(false)
  let adding = $state(false)
  let openKey = $state('') // the PC whose session shows; '' for the list
  const open = $derived(links.find(l => l.pc.key === openKey))

  const failure = (e: unknown) => shell.toast(e instanceof Error ? e.message : String(e), 'error')

  function add(pc: PhonePC): PcLink {
    const link = new PcLink(pc, host, shell)
    links = [...links.filter(l => l.pc.key !== pc.key || (l.destroy(), false)), link]
    void link.start()
    return link
  }

  const linkOf = (id: string) => links.find(l => l.pc.key === parseRef(id).server)

  // show opens a session (<pc>~<id>). One its PC's list doesn't have yet (a
  // tapped notification opens the app before the lists are in, or the phone
  // slept as it was made) opens as soon as the list has it. Only once the
  // PC has had time to answer is it said to be gone.
  const GONE_MS = 3_000 // a connected PC's list is without it
  const UNREACHED_MS = 20_000 // a phone waking can take a while to connect
  let wanted = $state('')
  let giveUp: ReturnType<typeof setTimeout> | undefined

  async function show(id: string) {
    clearTimeout(giveUp)
    wanted = ''
    const link = linkOf(id)
    if (!link) return
    if (link.has(id)) return reveal(link, id)
    wanted = id
    await link.refresh()
    if (wanted !== id) return
    giveUp = setTimeout(() => {
      wanted = ''
      shell.toast(t('pcs.noSession'), 'error')
    }, link.state === 'online' ? GONE_MS : UNREACHED_MS)
  }
  $effect(() => {
    const id = wanted
    if (id && linkOf(id)?.has(id)) untrack(() => void show(id))
  })

  function reveal(link: PcLink, id: string) {
    if (link.app.currentId !== id) void link.app.select(id)
    if (!openKey) nav.opened(id)
    else if (open && open !== link) leave(open)
    openKey = link.pc.key
    // Text that names a CLI without a session to go by speaks of this PC's.
    setNames(namesOf(providerOf(link.app.boot)))
    void link.showing(id)
  }

  function picked(id: string) {
    if (openKey) nav.switched(id)
    void show(id)
  }

  function leave(link: PcLink) {
    link.app.currentId = null
    void link.showing('')
  }

  function close() {
    if (open) leave(open)
    openKey = ''
    nav.closed()
  }

  const nav = phoneNav({ show: id => void show(id), close })

  // The PC is told again which session shows once the app is back in front
  // or reconnects: it forgets when the connection drops.
  function tell() {
    if (open) void open.showing(document.visibilityState === 'visible' ? (open.app.currentId ?? '') : '')
  }
  $effect(() => {
    if (open?.app.connection?.state === 'online') untrack(tell)
  })

  async function added(pc: PhonePC) {
    adding = false
    add(pc)
    shell.toast(t('pcs.added', { name: pc.name }), 'success')
    try {
      if (!(await host.pushOn(pc.key))) shell.toast(t('push.refusedApp'))
    } catch (e) {
      shell.toast(t('pcs.pushFailed', { name: pc.name, error: e instanceof Error ? e.message : String(e) }), 'error')
      return // read first; its pictures and media show from the next start
    }
    await host.reload()
  }

  async function rename(link: PcLink, name: string) {
    const n = name.trim() || link.pc.key
    try {
      await host.rename(link.pc.key, n)
      link.name = n
    } catch (e) {
      failure(e)
    }
  }

  async function forget(link: PcLink) {
    try {
      await host.remove(link.pc.key)
    } catch (e) {
      return failure(e)
    }
    if (open === link) close()
    links = links.filter(l => l !== link)
    link.destroy()
  }

  async function unpair(link: PcLink) {
    const ok = link.state === 'unpaired' ||
      (await shell.confirm({ title: t('mobile.forgetTitle', { server: link.name }), message: t('mobile.forgetBody', { server: link.name }), confirmLabel: t('mobile.forget'), danger: true }))
    if (ok) await forget(link)
  }

  const pushFor = (link: PcLink): PushSwitch => ({
    on: async () => ((await host.pushOn(link.pc.key)) ? 'on' : 'refused'),
    off: () => host.pushOff(link.pc.key),
  })

  // A newer version of this app, looked for as it opens and, left open, as
  // it's come back to hours later. It's only an offer, so a check that
  // fails (offline) says nothing.
  const CHECK_MS = 6 * 3_600_000
  let appVersion = $state('')
  let update = $state.raw<AppUpdate | null>(null)
  let checked = 0
  async function checkApp() {
    if (document.visibilityState !== 'visible' || Date.now() - checked < CHECK_MS) return
    checked = Date.now()
    try {
      appVersion ||= await host.appVersion()
      const found = newerApp(appVersion, await host.releases())
      update = found && !isPutOff(found.version) ? found : null
    } catch {
      checked = 0
    }
  }
  function later() {
    if (update) putOff(update.version)
    update = null
  }
  function download() {
    if (update) host.openURL(update.url).catch(failure)
  }

  // Back closes Your PCs.
  $effect(() => {
    if (adding) return hold(() => (adding = false))
  })

  const offOpen = untrack(() => host).onOpen(id => void show(id))
  onMount(async () => {
    document.addEventListener('visibilitychange', tell)
    document.addEventListener('visibilitychange', checkApp)
    void checkApp()
    try {
      for (const pc of await host.pcs()) add(pc)
      const id = (await host.asked()) || nav.linked()
      if (id) void show(id)
    } catch (e) {
      failure(e)
    } finally {
      loaded = true
    }
  })
  onDestroy(() => {
    clearTimeout(giveUp)
    document.removeEventListener('visibilitychange', tell)
    document.removeEventListener('visibilitychange', checkApp)
    offOpen()
    nav.destroy()
    links.forEach(l => l.destroy())
  })
</script>

<div class="shell">
  <div class="split" class:panel-open={wide.on && open?.app.outline.open}>
    {#if wide.on || !open}
      <div class="home" class:list={wide.on}>
        <header class="bar">
          <img src="./icon-192.png" alt="" width="28" height="28" />
          <strong>UNCLI</strong>
          {#if links.length}
            <button class="btn ghost pcs" onclick={() => (adding = true)} title={t('pcs.yours')}><Icon name="monitor" size={16} />{t('pcs.label')}</button>
          {/if}
        </header>
        <main aria-label={t('pcs.label')}>
          {#if update}<AppUpdateNotice {update} ondownload={download} onlater={later} />{/if}
          {#each links as link (link)}
            <PcGroup {link} onforget={() => unpair(link)} />
          {/each}
          {#if loaded && !links.length}
            <h1>{t('pcs.addFirst')}</h1>
            <p class="muted">{t('pcs.welcome')}</p>
            <AddPc {host} onadded={added} />
          {/if}
        </main>
      </div>
    {/if}
    {#if open}
      <div class="pane">{#key open}<PcSession link={open} onback={nav.back} />{/key}</div>
    {:else if wide.on}
      <div class="pane"><p class="pick">{t('mobile.pickSession')}</p></div>
    {/if}
  </div>
</div>
{#each links as link (link)}
  <PcScope {link} deviceName={link.pc.device || loadDeviceName()} push={pushFor(link)} onpick={picked} onrename={n => rename(link, n)} onforget={() => forget(link)} />
{/each}
{#if adding}
  <Modal title={t('pcs.yours')} width={440} onclose={() => (adding = false)}>
    <PcList {links} onunpair={unpair} />
    <h3>{t('pcs.add')}</h3>
    <AddPc {host} onadded={added} />
    {#if appVersion}<p class="muted version">{t('pcs.appVersion', { version: appVersion })}</p>{/if}
  </Modal>
{/if}
<ConfirmDialog />
<Toasts />

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  .split {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .home {
    flex: 1;
    min-width: 0;
    min-height: 0;
    overflow-y: auto;
  }
  .list {
    flex: none;
    width: 340px;
    border-right: 1px solid var(--border);
  }
  .bar {
    position: sticky;
    top: 0;
    z-index: 5;
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: 56px;
    padding: var(--space-2) var(--space-2) var(--space-2) var(--space-4);
    background: var(--surface);
    border-bottom: 1px solid var(--border);
  }
  .bar strong {
    flex: 1;
  }
  .bar .btn {
    min-width: 44px;
    min-height: 44px;
  }
  h3 {
    margin: var(--space-4) 0 var(--space-2);
    font-size: var(--text-md);
  }
  main {
    padding: var(--space-3) var(--space-3) var(--space-6);
  }
  h1 {
    margin: var(--space-3) 0 var(--space-1);
    font-size: var(--text-xl);
  }
  .muted {
    margin: 0 0 var(--space-4);
    color: var(--text-muted);
  }
  .version {
    margin: var(--space-4) 0 0;
    font-size: var(--text-sm);
  }
  .pane {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .pane > :global(.session) {
    flex: 1;
    min-height: 0;
  }
  @media (max-width: 1199px) {
    .split.panel-open .list {
      display: none;
    }
  }
  .pick {
    margin: auto;
    color: var(--text-muted);
    font-size: var(--text-sm);
  }
  /* Touch: a PC's heading, its buttons and its sessions are big enough to
     tap, and holding a session lifts it to reorder, selecting no text. */
  .home :global(.fold) {
    min-height: 40px;
  }
  .home :global(.show) {
    min-width: 40px;
    min-height: 40px;
  }
  .home :global(.item .row.main) {
    min-height: 52px;
  }
  .home :global(.item .actions .btn.icon) {
    width: 40px;
    height: 40px;
  }
  .home :global(li) {
    -webkit-touch-callout: none;
    user-select: none;
  }
</style>
