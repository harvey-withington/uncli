<script lang="ts">
  import type { Page } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { LOCAL, parseRef, providerOf } from '../lib/api'
  import { inContainers } from '../lib/containers'
  import { errorDetail, resend } from '../lib/signin'
  import CodeSignIn from './CodeSignIn.svelte'
  import Icon from './Icon.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // A turn the provider refused because the CLI's sign-in failed or expired
  // (often when the connection changes while it's renewed). The session has
  // stopped its CLI, so signing in again here and sending again starts one
  // with the new sign-in, on the same conversation: no restart of the app.
  // A session in a container has a sign-in of the container's own (Settings
  // → AI Providers → Containers), not this PC's CLI's: that's the one to
  // renew, here if the CLI signs in for containers the way it does on the
  // PC, else in Settings.
  interface Props {
    page: Page
  }

  let { page }: Props = $props()
  const chat = useChat()
  const session = $derived(chat.sessions.find(s => s.id === page.sessionId))
  const names = $derived(chat.namesFor(session?.adapter))
  const provider = $derived(providerOf(chat.boot, session?.adapter))
  // The container the session runs in, by its name; '' on this machine.
  const container = $derived(session?.runtimeRef ? chat.containers?.containers.find(c => c.id === session.runtimeRef)?.label ?? session.runtimeRef : '')
  // Signed in from here, on the PC the session runs on, which may be a
  // paired server's, or the phone's PC (decisions 0034, 0051). Not a CLI
  // that signs in only in a terminal: that's opened at its own PC.
  const byLink = $derived(provider?.signIn === 'link' || provider?.signIn === 'device')
  const ownForContainers = $derived(!provider?.containers || provider.containers.signIn === 'own')
  const here = $derived(byLink && !(container && ownForContainers))
  const server = $derived(parseRef(page.sessionId).server)
  const itsPC = $derived(server === LOCAL ? chat.backend : chat.backend.peer(server))
  // This UNCLI's Settings are for its own PC, not a paired server's.
  const openSettings = $derived(server === LOCAL ? chat.openSettings : undefined)
  const atPC = $derived(!container && !here && !openSettings)
  const latest = $derived(chat.pages[page.sessionId]?.at(-1)?.id === page.id)
  let signedIn = $state(false)
  let signingIn = $state(false) // the code is being asked for: Send again waits
  let sending = $state(false)

  async function sendAgain() {
    const { text, refs } = resend(page)
    sending = true
    try {
      await chat.backend.send(page.sessionId, text, refs)
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      sending = false
    }
  }
</script>

<div class="signin-failed" role="alert">
  <p class="what"><Icon name="key-round" size={14} />{t('signinFailed.what', names)}</p>
  {#if errorDetail(page.error)}<p class="detail">{errorDetail(page.error)}</p>{/if}
  {#if container}<p class="detail">{t(here || openSettings ? 'signinFailed.container' : 'signinFailed.containerAtPC', { ...names, container })}</p>{/if}
  {#if atPC}<p class="detail">{t('signinFailed.atPC', names)}</p>{/if}
  <div class="actions">
    {#if signedIn}
      <span class="ok"><Icon name="check" size={14} />{t('signinFailed.signedIn', names)}</span>
    {:else if container && !here && openSettings}
      {@const open = openSettings}
      <button class="btn small primary" onclick={() => open(`provider-containers-${provider?.id ?? ''}`)}>
        <Icon name="log-in" size={13} />{t('signinFailed.signInContainers')}
      </button>
    {:else if container && !here}
      <!-- At that PC: the line above says where. -->
    {:else if here && provider}
      <CodeSignIn provider={container ? inContainers(provider.id) : provider.id} label={t(container ? 'signinFailed.signInContainers' : 'signinFailed.signIn')} primary backend={itsPC} onsignedin={() => { signedIn = true; signingIn = false }} bind:active={signingIn} />
    {:else if provider && openSettings}
      {@const open = openSettings}
      <button class="btn small primary" onclick={() => open(`provider-${provider.id}`)}>
        <Icon name="log-in" size={13} />{t('signinFailed.signInSettings')}
      </button>
    {/if}
    {#if latest && !signingIn}
      <button class="btn small" class:primary={signedIn} onclick={sendAgain} disabled={sending || session?.busy}>
        {#if sending}<Icon name="loader" spin size={13} />{:else}<Icon name="rotate-ccw" size={13} />{/if}{t('signinFailed.sendAgain')}
      </button>
    {/if}
  </div>
</div>

<style>
  .signin-failed {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: var(--space-5) 0 0;
    padding: var(--space-3);
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    font-size: var(--text-sm);
  }
  .what {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    color: var(--danger);
    font-weight: 560;
  }
  .detail {
    margin: 0;
    color: var(--text-muted);
    font-size: var(--text-xs);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .ok {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    color: var(--success, var(--text));
  }
</style>
