<script lang="ts">
  import type { ContainersInfo, Provider } from '@goodegg/uncli-chat/lib/api'
  import { namesOf } from '@goodegg/uncli-chat/lib/api'
  import CodeSignIn from '@goodegg/uncli-chat/components/CodeSignIn.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { inContainers } from '@goodegg/uncli-chat/lib/containers'
  import { canRunIn, systemsText } from '../lib/containers'
  import { opensWindow } from '../lib/signinwindow'
  import { useApp } from '../lib/context'
  import LinkSignIn from './LinkSignIn.svelte'
  import TerminalSignIn from './TerminalSignIn.svelte'

  // Settings → AI Providers: a provider's sign-in for containers (decisions
  // 0011, 0052), or why its CLI can't run in one. Most CLIs sign in once,
  // by the CLI's own way in, for every container; one with a sign-in made
  // for containers (Provider.containers.signIn "own") offers its two: a
  // token that only runs models, and the whole account. The same on a paired
  // phone (decision 0055).
  interface Props {
    provider: Provider
    info: ContainersInfo
  }
  let { provider, info }: Props = $props()
  const app = useApp()
  const shell = useShell()
  const names = $derived(namesOf(provider))
  const can = $derived(provider.containers)
  const signedIn = $derived(!!info.signIns?.[provider.id])
  const byLink = $derived(provider.signIn === 'link' || provider.signIn === 'device')
  let opened = $state(false) // the CLI's sign-in is open in a terminal window

  // A sign-in runs inside a built container the CLI can run in, and not one
  // being built. Until one is ready the buttons are disabled, saying what
  // they wait for.
  const blocked = $derived.by(() => {
    const fit = info.containers.filter(c => canRunIn(provider, c, info))
    if (fit.some(c => c.built && !c.step)) return ''
    const building = fit.find(c => c.step)
    return building ? t('containers.signInWaitsForBuild', { label: building.label }) : t('containers.signInNeedsBuild', { system: systemsText(can?.systems ?? []) })
  })

  async function run(f: () => Promise<unknown>) {
    try {
      await f()
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
  let inPage = $state(false) // its terminal is drawn here, not in a window
  const terminal = () => run(async () => {
    if (!opensWindow(app.backend, app.boot)) return void (inPage = true)
    await app.backend.signInTerminal(inContainers(provider.id))
    opened = true
  })
  const signOut = () => run(async () => {
    opened = false
    await app.backend.signOutGuests(provider.id)
  })
</script>

<div id="settings-provider-containers-{provider.id}" class="part">
  <h4>{t('settings.containerSignIn')}</h4>
  {#if !can}
    <p class="muted">{t('containers.cliCant', names)}</p>
  {:else if can.signIn === 'own'}
    <LinkSignIn
      title={t('containers.tokenTitle')}
      note={t('containers.signInNote')}
      signedInNote={t('containers.signedInNote')}
      buttonLabel={t('containers.signIn')}
      signedIn={info.signedIn}
      {blocked}
      start={() => app.backend.startContainerSignIn()}
      finish={code => app.backend.finishContainerSignIn(code)}
      cancel={() => app.backend.cancelContainerSignIn()}
      signOut={() => app.backend.signOutContainers()}
    />
    <LinkSignIn
      title={t('containers.accountTitle', names)}
      note={t('containers.accountNote', names)}
      signedInNote={t('containers.accountSignedInNote', names)}
      buttonLabel={t('containers.accountSignIn', names)}
      warning={t('containers.accountWarning', names)}
      signedIn={!!info.accountSignedIn}
      {blocked}
      start={() => app.backend.startContainerAccountSignIn()}
      finish={code => app.backend.finishContainerAccountSignIn(code)}
      cancel={() => app.backend.cancelContainerAccountSignIn()}
      signOut={() => app.backend.signOutContainerAccount()}
    />
  {:else}
    <p class="muted">
      {#if signedIn}<Icon name="check" size={14} />{/if}
      {t(signedIn ? 'containers.onceSignedIn' : can.signIn === 'optional' ? 'containers.optionalNote' : 'containers.onceNote', names)}
    </p>
    {#if !signedIn}
      <p class="warn" role="note"><Icon name="triangle-alert" size={14} />{t('containers.onceWarning', names)}</p>
      {#if blocked}<p class="muted small">{blocked}</p>{/if}
      {#if opened}<p class="muted" role="status"><Icon name="loader" spin size={14} />{t('settings.signInOpened', names)}</p>{/if}
    {/if}
    <div class="buttons">
      {#if byLink}
        <CodeSignIn provider={inContainers(provider.id)} label={t(signedIn ? 'settings.signInAgain.link' : 'containers.signIn')} blocked={!!blocked} />
      {:else}
        <button class="btn small" onclick={terminal} disabled={!!blocked}>
          <Icon name="terminal" size={13} />{t(signedIn ? 'settings.signInAgain.link' : opened ? 'settings.signInAgain' : 'containers.signInTerminal')}
        </button>
      {/if}
      {#if signedIn}<button class="btn small ghost" onclick={signOut}>{t('containers.signOut')}</button>{/if}
    </div>
  {/if}
</div>
{#if inPage}<TerminalSignIn provider={inContainers(provider.id)} cli={provider.name} onclose={() => (inPage = false)} />{/if}

<style>
  .part {
    margin-top: var(--space-4);
  }
  h4 {
    margin: 0 0 var(--space-1);
    font-size: var(--text-md);
  }
  .muted {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0 0 var(--space-2);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .small {
    font-size: var(--text-xs);
  }
  .warn {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    margin: 0 0 var(--space-2);
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-sm);
    background: var(--warning-soft);
    color: var(--warning);
    font-size: var(--text-sm);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
</style>
