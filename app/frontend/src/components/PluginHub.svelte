<script lang="ts">
  import { onMount } from 'svelte'
  import type { HubPlugin } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { relativeTime } from '@goodegg/uncli-chat/lib/format'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { uninstallPlugin } from '../lib/uninstall'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'

  // Settings → AI Providers → Plugin hub (decision 0039): the community's
  // provider plugins, with how each has been reported to work as it is now.
  // Installing one adds it to AI Providers, disabled until the user enables
  // it; an installed one can be uninstalled here too.
  // On a paired phone too (decision 0054).
  const app = useApp()
  const shell = useShell()
  const listing = $derived(app.hub)
  let refreshing = $state(false)
  let reloading = $state(false)
  let installing = $state('') // the plugin being installed

  async function load(refresh: boolean) {
    if (refresh) refreshing = true
    try {
      await app.loadHub(refresh)
    } catch (e) {
      shell.toast(String(e), 'error')
    }
    refreshing = false
  }

  // The copy UNCLI has at once, then the hub's own; and again whenever a
  // plugin is installed, removed or found, for what's installed here.
  onMount(() => void load(true))
  $effect(() => {
    void app.boot?.providers
    void load(false)
  })

  async function install(p: HubPlugin) {
    if (p.installed === 'edited' || p.installed === 'local') {
      const ok = await shell.confirm({ title: t('hub.replaceTitle', { name: p.name }), message: t('hub.replaceMessage', { name: p.name }), confirmLabel: t('hub.replace'), danger: true })
      if (!ok) return
    }
    installing = p.id
    try {
      await app.installHubPlugin(p.id)
      shell.toast(t('hub.installedToast', { name: p.name }), 'success')
    } catch (e) {
      shell.toast(String(e), 'error')
    }
    installing = ''
  }

  async function reload() {
    reloading = true
    try {
      await app.setProviders(await app.backend.reloadPlugins())
      shell.toast(t('hub.reloaded'), 'success')
    } catch (e) {
      shell.toast(String(e), 'error')
    }
    reloading = false
  }

  const when = $derived(listing?.fetched ? t('hub.fetched', { when: relativeTime(Date.parse(listing.fetched)) }) : t('hub.shipped'))
</script>

<section id="settings-plugin-hub" aria-labelledby="hub-title">
  <h3 id="hub-title">{t('hub.title')}</h3>
  <p class="muted">{t('hub.intro')}</p>
  <div class="bar">
    <button class="btn small" onclick={() => load(true)} disabled={refreshing}>
      <Icon name={refreshing ? 'loader' : 'rotate-ccw'} spin={refreshing} size={13} />{t('hub.refresh')}
    </button>
    <button class="btn small" onclick={reload} disabled={reloading} title={t('hub.reloadHint')}>
      <Icon name={reloading ? 'loader' : 'folder-search'} spin={reloading} size={13} />{t('hub.reload')}
    </button>
    {#if listing}
      <button class="btn small ghost" onclick={() => listing && app.backend.openURL(listing.repo)}><Icon name="external-link" size={13} />{t('hub.openRepo')}</button>
    {/if}
  </div>
  {#if listing}
    <p class="muted small" role="status">{when}</p>
    {#if listing.error}<p class="note" role="alert">{t('hub.failed', { error: listing.error })}</p>{/if}
    {#if !listing.plugins.length}
      <p class="muted">{t('hub.empty')}</p>
    {:else}
      <ul class="list">
        {#each listing.plugins as p (p.id)}
          <li>
            <div class="main">
              <div class="name">
                <strong>{p.name}</strong>
                <span class="status {p.status}" title={t(`hub.statusHint.${p.status}`)}>{t(`hub.status.${p.status}`)}</span>
              </div>
              <p class="desc">{p.description}</p>
              <p class="meta">
                {t('hub.meta', { protocol: p.protocol.toUpperCase(), version: p.cliVersion })}
                {#if p.works || p.broken}· {t('hub.reports', { works: p.works, broken: p.broken })}{/if}
                {#if p.homepage}· <button class="link" onclick={() => p.homepage && app.backend.openURL(p.homepage)}>{t('hub.homepage')}</button>{/if}
              </p>
            </div>
            <div class="act">
              {#if !p.fits}
                <span class="muted small" title={t('hub.notHereHint')}>{t('hub.notHere')}</span>
              {:else if p.installed === 'same'}
                <span class="done"><Icon name="check" size={13} />{t('hub.installed')}</span>
              {:else}
                {#if p.installed === 'edited' || p.installed === 'local'}
                  <span class="muted small" title={t(p.installed === 'edited' ? 'hub.editedHint' : 'hub.localHint')}>{t(p.installed === 'edited' ? 'hub.edited' : 'hub.local')}</span>
                {/if}
                <button class="btn small" class:primary={p.installed !== 'local'} onclick={() => install(p)} disabled={!!installing}>
                  {#if installing === p.id}<Icon name="loader" spin size={13} />{:else}<Icon name="download" size={13} />{/if}{t(p.installed ? 'hub.update' : 'hub.install')}
                </button>
              {/if}
              {#if p.installed}
                <button class="btn small danger" onclick={() => uninstallPlugin(app, shell, p.id, p.name)} disabled={!!installing}><Icon name="trash" size={13} />{t('plugin.uninstall')}</button>
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</section>

<style>
  section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-2);
    font-size: var(--text-lg);
  }
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .small {
    font-size: var(--text-xs);
  }
  .note {
    font-size: var(--text-sm);
    color: var(--warning);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-bottom: var(--space-2);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  /* Narrow (a phone), what can be done goes under the plugin. */
  li {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
    align-items: center;
    padding: var(--space-3);
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .main {
    flex: 1 1 260px;
    min-width: 0;
  }
  .name {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .desc {
    margin: var(--space-1) 0 0;
    font-size: var(--text-sm);
  }
  .meta {
    margin: var(--space-1) 0 0;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font-size: inherit;
    cursor: pointer;
  }
  .link:hover {
    text-decoration: underline;
  }
  .status {
    padding: 1px var(--space-2);
    border-radius: var(--radius-sm);
    font-size: var(--text-xs);
    font-weight: 500;
  }
  .status.tested {
    background: var(--success-soft);
    color: var(--success);
  }
  .status.untested {
    background: var(--surface-2);
    color: var(--text-muted);
  }
  .status.broken {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .act {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    max-width: 100%;
    margin-left: auto;
    align-items: center;
    gap: var(--space-2);
  }
  .act .muted {
    margin: 0;
  }
  .done {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    font-size: var(--text-sm);
    color: var(--success);
  }
</style>
