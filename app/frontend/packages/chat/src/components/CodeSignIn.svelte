<script lang="ts">
  import type { Backend } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { atServer } from '../lib/remoteonly'
  import Icon from './Icon.svelte'

  // Signing a provider's CLI in where it's needed: a turn its sign-in
  // failed, Settings, first run. The page at the link either shows a code to
  // paste back, or is approved, with a code to compare if it has one. Signed
  // in, the backend says so (the provider's status) and restarts the
  // provider's idle sessions at their next message (Manager.Reconnect).
  // Away from the PC (the phone, or a paired server's CLI from the desktop;
  // decisions 0034, 0051) it signs in that PC's CLI, and offers the link to
  // open here rather than saying it was opened.
  interface Props {
    provider: string // its id, or its sign-in for containers' (lib/containers inContainers)
    label: string
    primary?: boolean
    blocked?: boolean // it can't start yet; what's around it says why
    onsignedin?: () => void
    active?: boolean // bindable: the user is signing in
    backend?: Backend // the CLI's PC: the window's by default, a paired server's for its sessions
  }

  const chat = useChat()
  let { provider, label, primary = false, blocked = false, onsignedin, active = $bindable(false), backend = chat.backend }: Props = $props()
  // The window opens the link itself; anywhere else, it's offered to open.
  const opened = $derived(atServer(chat.backend) && backend === chat.backend)
  function openPage() {
    if (!chat.openLink?.(url)) void chat.backend.openURL(url)
  }
  let step = $state<'idle' | 'starting' | 'code' | 'verifying' | 'approve'>('idle')
  const signing = $derived(step !== 'idle' && step !== 'starting')
  $effect(() => {
    active = signing
  })
  let url = $state('')
  let code = $state('') // pasted back
  let compare = $state('') // shown on the page to approve
  let error = $state('')
  const clean = (e: unknown) => String(e).replace(/^Error:\s*/, '')

  function end(problem = '') {
    error = problem
    step = 'idle'
    code = ''
    if (!problem) onsignedin?.()
  }

  async function start() {
    step = 'starting'
    error = ''
    try {
      const s = await backend.signIn(provider)
      if (s.signedIn) return end()
      url = s.url ?? ''
      compare = s.code ?? ''
      step = s.approve ? 'approve' : 'code'
    } catch (e) {
      end(clean(e))
    }
  }

  // Waiting for the page to be approved, which may be on another device.
  const APPROVE_POLL_MS = 2000
  $effect(() => {
    if (step !== 'approve') return
    const timer = setInterval(async () => {
      const s = await backend.signInProgress(provider).catch(() => null) // unreachable for now: ask again
      if (!s || s.waiting || step !== 'approve') return
      end(s.status.loggedIn && !s.error ? '' : s.error || t('setup.signin.notApproved'))
    }, APPROVE_POLL_MS)
    return () => clearInterval(timer)
  })

  async function finish() {
    step = 'verifying'
    error = ''
    try {
      await backend.submitLoginCode(provider, code)
      end()
    } catch (e) {
      end(clean(e)) // the CLI ends the attempt after one code: a new one needs a new link
    }
  }

  async function cancel() {
    step = 'idle'
    code = ''
    await backend.cancelSignIn(provider).catch(() => {})
  }
</script>

<!-- Signing in, it takes the row, so the code fits. -->
<div class="code-signin" class:wide={signing}>
  {#if signing}
    {#if opened}
      <p class="opened">
        {t('setup.signin.opened')}
        <button class="link" onclick={openPage}>{t('setup.signin.openAgain')}</button>
        ·
        <button class="link" onclick={() => chat.backend.copyText(url)}>{t('setup.signin.copyLink')}</button>
      </p>
    {:else}
      <p class="opened">
        <button class="btn small" onclick={openPage}><Icon name="external-link" size={13} />{t('setup.signin.openPage')}</button>
        <button class="link" onclick={() => chat.backend.copyText(url)}>{t('setup.signin.copyLink')}</button>
      </p>
      {#if step !== 'approve'}<p class="hint">{t('setup.signin.pasteHint')}</p>{/if}
    {/if}
    {#if step === 'approve'}
      <div class="approve" role="status">
        <span class="hint">{t(compare ? 'setup.signin.approveCode' : 'setup.signin.approve')}</span>
        {#if compare}<code class="compare">{compare}</code>{/if}
        <span class="hint"><Icon name="loader" spin size={13} />{t('setup.signin.waiting')}</span>
      </div>
      <button class="btn small ghost" type="button" onclick={cancel}>{t('common.cancel')}</button>
    {:else}
      <form class="row" onsubmit={e => { e.preventDefault(); void finish() }}>
        <!-- svelte-ignore a11y_autofocus -->
        <input
          class="input"
          bind:value={code}
          placeholder={t('setup.signin.codePlaceholder')}
          aria-label={t('setup.signin.codeLabel')}
          autofocus
          disabled={step === 'verifying'}
          spellcheck="false"
          autocomplete="off"
        />
        <button class="btn small primary" type="submit" disabled={!code.trim() || step === 'verifying'}>
          {#if step === 'verifying'}<Icon name="loader" spin size={13} />{/if}{t('setup.signin.finish')}
        </button>
        <button class="btn small ghost" type="button" onclick={cancel} disabled={step === 'verifying'}>{t('common.cancel')}</button>
      </form>
    {/if}
  {:else}
    <button class="btn small" class:primary onclick={start} disabled={blocked || step === 'starting'}>
      {#if step === 'starting'}<Icon name="loader" spin size={13} />{:else}<Icon name="log-in" size={13} />{/if}{label}
    </button>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</div>

<style>
  .code-signin {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
  }
  .code-signin.wide {
    flex: 1 1 100%;
    min-width: 0;
  }
  .opened {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .hint {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .approve {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
    padding: var(--space-3);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }
  .approve .hint {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
  }
  .compare {
    font-family: var(--mono);
    font-size: var(--text-lg);
    letter-spacing: 0.08em;
    user-select: all;
  }
  .row {
    display: flex;
    gap: var(--space-2);
    width: 100%;
    max-width: 520px;
  }
  .row .input {
    flex: 1;
    min-width: 0;
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  .error {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--danger);
  }
</style>
