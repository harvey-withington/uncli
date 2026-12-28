<script lang="ts">
  import { namesOf, providerOf } from '@goodegg/uncli-client'
  import { useChat } from '../lib/chatcontext'
  import { bytes } from '../lib/format'
  import { t } from '../lib/i18n.svelte'
  import CodeSignIn from './CodeSignIn.svelte'
  import Icon from './Icon.svelte'

  // First run: download UNCLI's own copy of a provider's CLI, then sign in.
  // No terminal at any point, for a CLI that can do without. The app shows
  // it for the first provider until its CLI is ready; an embedded chat on a
  // host's own UNCLI (decision 0027), for the one its session runs on, and
  // the user opens the sign-in link in their own browser.
  interface Props {
    provider?: string // whose CLI; the first's when left out
    mark?: string // UNCLI's mark beside the wordmark (the app's); none in a host's page
  }

  let { provider: id, mark }: Props = $props()
  const app = useChat()
  const provider = $derived(providerOf(app.boot, id))
  const status = $derived(app.statusOf(provider?.id))
  const names = $derived(namesOf(provider))
  const elsewhere = $derived(provider?.signIn === 'elsewhere')
  let installing = $state(false)
  let signingIn = $state(false)
  let error = $state('')

  const installed = $derived(!!status?.installed)
  // A plugin the user hasn't enabled runs nothing: its status says so.
  const off = $derived(!!provider?.plugin && !provider.plugin.enabled)
  // The version an update pinned is being downloaded, by itself.
  const updating = $derived(!installed && !!status?.updating)
  const progress = $derived(app.progress && (!app.progress.provider || app.progress.provider === provider?.id) ? app.progress : null)
  const pct = $derived(progress && progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0)
  const clean = (e: unknown) => String(e).replace(/^Error:\s*/, '')

  async function install() {
    if (!provider) return
    installing = true
    error = ''
    try {
      app.setProviderStatus(provider.id, await app.backend.installProvider(provider.id))
    } catch (e) {
      error = clean(e)
    } finally {
      installing = false
    }
  }

  async function recheck() {
    if (!provider) return
    error = ''
    try {
      app.setProviderStatus(provider.id, await app.backend.providerStatus(provider.id, true))
    } catch (e) {
      error = clean(e)
    }
  }
</script>

{#snippet download(label: string)}
  <div class="progress" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={pct} aria-label={label}>
    <span style:width="{pct}%"></span>
  </div>
  <p class="small">
    {#if progress}{t('setup.download.progress', { done: bytes(progress.done), total: bytes(progress.total) })}{:else}{t('setup.download.starting')}{/if}
  </p>
{/snippet}

<main class="setup">
  <div class="card">
    <span class="brand">{#if mark}<img src={mark} alt="" width="26" height="26" />{/if}<span class="wordmark">UNCLI</span></span>
    {#if updating}
      <h1>{t('setup.updating.title', names)}</h1>
      <p class="lead">{t('setup.updating.body', { version: status?.version ?? '' })}</p>
      {@render download(t('setup.updating.title', names))}
    {:else}
      <h1>{t('setup.title')}</h1>
      <p class="lead">{t(elsewhere ? 'setup.leadTerminal' : 'setup.lead', names)}{#if app.boot?.computerName}{' '}{t('setup.computer', { computer: app.boot.computerName })}{/if}</p>

      <ol class="steps">
        <li class:done={installed} class:current={!installed}>
          <span class="num">{#if installed}<Icon name="check" size={14} />{:else}1{/if}</span>
          <div class="step">
            <h2>{t('setup.download.title', names)}</h2>
            <p>{t('setup.download.body', { version: status?.version ?? '' })}</p>
            {#if !installed}
              {#if installing}
                {@render download(t('setup.download.title', names))}
              {:else}
                <button class="btn primary" onclick={install} disabled={off}><Icon name="download" size={14} />{t('setup.download.button')}</button>
              {/if}
            {/if}
          </div>
        </li>
        <li class:current={installed && !status?.loggedIn} class:pending={!installed}>
          <span class="num">2</span>
          <div class="step">
            <h2>{t('setup.signin.title', names)}</h2>
            <p>{t(elsewhere ? 'setup.signin.elsewhere' : provider?.signIn === 'device' ? 'setup.signin.approveBody' : 'setup.signin.body', names)}</p>
            {#if installed}
              <div class="row">
                {#if !elsewhere}<CodeSignIn provider={provider?.id ?? ''} label={t('setup.signin.button')} primary bind:active={signingIn} />{/if}
                {#if !signingIn}<button class="btn small ghost" onclick={recheck}>{t('setup.signin.recheck')}</button>{/if}
              </div>
            {/if}
          </div>
        </li>
      </ol>
    {/if}

    {#if error || status?.error}
      <p class="error" role="alert"><Icon name="triangle-alert" size={14} />{error || status?.error}</p>
    {/if}
  </div>
</main>

<style>
  .setup {
    display: grid;
    grid-template-columns: minmax(0, 540px);
    align-content: safe center;
    justify-content: center;
    height: 100%;
    overflow-y: auto;
    padding: var(--space-6) var(--space-4);
    background: var(--bg);
  }
  .card {
    min-width: 0;
    padding: var(--space-6) var(--space-6) var(--space-5);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-md);
  }
  .brand {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
  }
  .wordmark {
    font-weight: 750;
    letter-spacing: 0.06em;
    font-size: 13px;
    color: var(--accent);
  }
  h1 {
    margin: var(--space-2) 0 var(--space-2);
    font-size: 24px;
    letter-spacing: -0.02em;
  }
  .lead {
    margin: 0 0 var(--space-5);
    color: var(--text-muted);
  }
  .steps {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  li {
    display: flex;
    gap: var(--space-3);
  }
  li.pending {
    opacity: 0.5;
  }
  .num {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    flex: none;
    border: 1px solid var(--border-strong);
    font-size: var(--text-sm);
    font-weight: 600;
    color: var(--text-muted);
  }
  .current .num {
    border-color: var(--accent);
    color: var(--accent);
  }
  .done .num {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-text);
  }
  .step {
    flex: 1;
    min-width: 0;
  }
  h2 {
    margin: 2px 0 2px;
    font-size: var(--text-md);
  }
  .step p {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .step p.small {
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .progress {
    height: 6px;
    margin-bottom: var(--space-2);
    border-radius: 999px;
    background: var(--surface-3);
    overflow: hidden;
  }
  .progress span {
    display: block;
    height: 100%;
    background: var(--accent);
    transition: width var(--normal) var(--ease);
  }
  .error {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    margin: var(--space-5) 0 0;
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: var(--text-sm);
  }
</style>
