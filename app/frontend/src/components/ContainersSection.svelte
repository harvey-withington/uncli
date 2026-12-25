<script lang="ts">
  import type { ContainerInfo, ContainerSource } from '@goodegg/uncli-chat/lib/api'
  import { bytes } from '@goodegg/uncli-chat/lib/format'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { blank, cantRunOn, copyOf, idFor, listText, profileOf, signedInForContainers, usable } from '../lib/containers'
  import ContainerEditor from './ContainerEditor.svelte'
  import ImportFromProject from './ImportFromProject.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { confirmRebuild } from '../lib/rebuild'

  const shell = useShell()

  // Settings → Containers (decision 0011): sessions can run in a WSL
  // distro UNCLI builds and locks down. This tab turns WSL on and builds or
  // removes each container profile, and edits them (ContainerEditor). Each AI provider signs in for
  // containers on its own (AI Providers); this says which have. The same on
  // a paired phone (decision 0055), except turning WSL on: Windows asks for
  // administrator rights on the PC's own screen.
  const app = useApp()
  const info = $derived(app.containers)
  const here = $derived(atServer(app.backend))
  let installing = $state(false)
  // The container being edited, 'new', or 'copy:<id>' for a new one like
  // it; one at a time.
  let editing = $state('')
  const ids = $derived(info?.containers.map(c => c.id) ?? [])
  // Containers whose Build was just clicked: they show "Starting…" at once,
  // until the first progress arrives, so a second click can't happen.
  let starting = $state<Record<string, boolean>>({})
  const busy = (c: ContainerInfo) => !!c.step || !!starting[c.id]

  async function build(c: ContainerInfo) {
    if (busy(c)) return
    if (c.built && !(await confirmRebuild(shell, c.label))) return
    starting[c.id] = true
    try {
      await app.backend.buildContainer(c.id)
      // The build has started: show it even before its first update.
      const cur = app.containers?.containers.find(x => x.id === c.id)
      if (cur && !cur.step) cur.step = 'download'
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      starting[c.id] = false
    }
  }
  const providers = $derived(usable(app.boot?.providers ?? []))

  $effect(() => {
    void app.loadContainers()
  })

  async function run(f: () => Promise<unknown>) {
    try {
      await f()
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }

  let restarting = $state(false)

  async function stopAll() {
    const ok = await shell.confirm({
      title: t('containers.stopTitle'),
      message: t('containers.stopMessage'),
      confirmLabel: t('containers.stop'),
      danger: true,
    })
    if (!ok) return
    restarting = true
    await run(async () => {
      await app.backend.stopContainers()
      await app.loadContainers()
    })
    restarting = false
  }

  async function installWSL() {
    installing = true
    await run(async () => {
      await app.backend.installWSL()
      shell.toast(t('containers.restart'))
    })
    installing = false
  }

  async function remove(c: ContainerInfo) {
    const ok = await shell.confirm({
      title: t('containers.removeTitle', { label: c.label }),
      message: t('containers.removeMessage'),
      confirmLabel: t('containers.remove'),
      danger: true,
    })
    if (ok) await run(() => app.backend.removeContainer(c.id))
  }

  // What a container shares of the user (containers.yaml brain and mcp).
  function shares(c: ContainerInfo): string {
    const what = [
      c.brain === 'shared' && t('containers.share.brain'),
      c.mcp === 'shared' && t('containers.share.mcp'),
      c.connectors === 'shared' && t('containers.share.connectors'),
      c.secrets === 'shared' && t('containers.share.secrets'),
      (c.folders?.length ?? 0) > 0 && t(c.folders?.length === 1 ? 'containers.share.folders.one' : 'containers.share.folders.other', { n: c.folders?.length ?? 0 }),
    ].filter((x): x is string => !!x)
    if (!what.length) return ''
    return t('containers.shares', { what: listText(what) })
  }

  // Where an imported container came from, when, and from which paired
  // device if it wasn't this PC (decisions 0028, 0033).
  function fromLine(f: ContainerSource): string {
    const project = f.repo.replace(/[\\/]+$/, '').split(/[\\/]/).pop() ?? f.repo
    const day = new Date(f.imported).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
    return t(f.device ? 'containers.fromDevice' : 'containers.from', { project, day, device: f.device ?? '' })
  }

  // Wants the user's connectors, but there's no full account sign-in yet:
  // it runs with the models-only token meanwhile.
  const waitsForAccount = (c: ContainerInfo) => c.connectors === 'shared' && !info?.accountSignedIn

  // Built, but from other packages, base, CLI or setup than now: a rebuild
  // brings it up to date.
  const changed = (c: ContainerInfo) => c.built && !busy(c) && (c.changes?.length ?? 0) > 0

  function changedLine(c: ContainerInfo): string {
    const ch = c.changes ?? []
    if (ch.includes('unknown')) return t('containers.changedUnknown')
    return t('containers.changedSince', { what: ch.map(k => t(`containers.changed.${k}`)).join(', ') })
  }

  function status(c: ContainerInfo): string {
    if (c.step === 'download' && c.percent) return t('containers.step.downloadPercent', { n: c.percent })
    if (c.step) return t(`containers.step.${c.step}`)
    if (starting[c.id]) return t('containers.starting')
    if (changed(c)) return t('containers.changed')
    return c.built ? t('containers.built') : t('containers.notBuilt')
  }
</script>

<section id="settings-containers">
  <h3>{t('containers.title')}</h3>
  <p class="muted">{t('containers.body')}</p>
  {#if !info}
    <p class="muted"><Icon name="loader" spin size={14} />{t('containers.checking')}</p>
  {:else if info.error}
    <p class="warn" role="alert"><Icon name="triangle-alert" size={14} />{info.error}</p>
  {:else if info.wsl.unresponsive}
    <p class="warn" role="alert"><Icon name="triangle-alert" size={14} />{t('containers.unresponsive')}</p>
    <button class="btn" onclick={stopAll} disabled={restarting}>
      {#if restarting}<Icon name="loader" spin size={14} />{/if}{t('containers.stop')}
    </button>
  {:else if !info.wsl.installed}
    <p class="note">{t('containers.noWSL')}</p>
    <button class="btn primary" onclick={installWSL} disabled={installing || !here}>
      {#if installing}<Icon name="loader" spin size={14} />{:else}<Icon name="download" size={14} />{/if}{t('containers.installWSL')}
    </button>
    {#if !here}<p class="muted small wsl">{t('containers.wslAtPC')}</p>{/if}
  {:else}
    <p class="muted small">{t('containers.wslVersion', { version: info.wsl.version ?? '' })}</p>
    <ul class="list">
      {#each info.containers as c (c.id)}
        <li>
          <Icon name="layers" size={16} />
          <div class="what">
            <span class="name">{c.label}</span>
            <span class="detail" title={c.packages.join(' ')}>{[c.baseLabel, ...c.packages].join(' · ')}</span>
            {#if shares(c)}<span class="shares">{shares(c)}</span>{/if}
            {#if c.network === 'internet'}<span class="shares">{t('containers.internetOnly')}</span>{/if}
            {#if cantRunOn(providers, c.system).length}<span class="shares">{t('containers.notFor', { clis: listText(cantRunOn(providers, c.system), 'disjunction') })}</span>{/if}
            {#if c.from}<span class="shares">{fromLine(c.from)}</span>{/if}
            {#if c.missing?.length}<span class="missing" role="note"><Icon name="triangle-alert" size={13} />{t('containers.missing', { list: c.missing.join(', ') })}</span>{/if}
            {#if c.copies}<span class="shares">{t(c.copies === 1 ? 'containers.copy' : 'containers.copies', { n: c.copies, size: bytes(c.copyBytes ?? 0) })}</span>{/if}
            {#if waitsForAccount(c)}<span class="changed">{t('containers.needsAccount')}</span>{/if}
            {#if changed(c)}<span class="changed">{changedLine(c)}</span>{/if}
            {#if c.error}<span class="error" role="alert">{c.error}</span>{/if}
          </div>
          <div class="act">
          <span class="status" class:ok={c.built && !busy(c) && !changed(c)} class:warn={changed(c)} aria-live="polite">
            {#if busy(c)}<Icon name="loader" spin size={14} />{/if}{status(c)}
          </span>
          <button class="btn small" class:primary={changed(c)} onclick={() => build(c)} disabled={busy(c)} aria-busy={busy(c)}>
            {c.built ? t('containers.rebuild') : t('containers.build')}
          </button>
          <button class="btn small ghost icon" onclick={() => (editing = editing === c.id ? '' : c.id)} aria-label={t('containerEdit.title', { label: c.label })} aria-expanded={editing === c.id} title={t('containerEdit.edit')}>
            <Icon name="pencil" size={14} />
          </button>
          <button class="btn small ghost icon" onclick={() => (editing = editing === `copy:${c.id}` ? '' : `copy:${c.id}`)} aria-label={t('containerEdit.copyTitle', { label: c.label })} aria-expanded={editing === `copy:${c.id}`} title={t('containerEdit.copy')}>
            <Icon name="copy" size={14} />
          </button>
          {#if c.built && !busy(c)}
            <button class="btn small ghost icon" onclick={() => remove(c)} aria-label={t('containers.removeTitle', { label: c.label })} title={t('containers.remove')}>
              <Icon name="trash" size={14} />
            </button>
          {/if}
          </div>
        </li>
        {#if editing === c.id}
          <li class="editing">
            <ContainerEditor start={profileOf(c)} container={c} bases={info.bases ?? []} taken={ids.filter(x => x !== c.id)} onclose={() => (editing = '')} />
          </li>
        {:else if editing === `copy:${c.id}`}
          <li class="editing">
            <ContainerEditor start={copyOf(c, t('containerEdit.copyOf', { label: c.label }), ids)} bases={info.bases ?? []} taken={ids} onclose={() => (editing = '')} />
          </li>
        {/if}
      {/each}
      {#if editing === 'new'}
        <li class="editing">
          <ContainerEditor start={blank(idFor('', ids), info.bases?.[0]?.id ?? '')} bases={info.bases ?? []} taken={ids} onclose={() => (editing = '')} />
        </li>
      {/if}
    </ul>
    <div class="add">
      {#if editing !== 'new'}
        <button class="btn small" onclick={() => (editing = 'new')}><Icon name="plus" size={13} />{t('containerEdit.new')}</button>
      {/if}
      <ImportFromProject />
    </div>
    <div class="signin">
      {#each providers.filter(p => p.containers) as p (p.id)}
        {@const ok = signedInForContainers(p, info)}
        <p class="muted">
          {#if ok}<Icon name="check" size={14} />{:else}<Icon name="circle-alert" size={14} />{/if}
          {t(!ok ? 'containers.providerNotSignedIn' : p.containers?.signIn === 'optional' && !info.signIns?.[p.id] ? 'containers.providerOptional' : 'containers.providerSignedIn', { cli: p.name })}
          {#if !ok}<button class="btn small" onclick={() => app.openSettings(`provider-containers-${p.id}`)} aria-label={t('containers.signInThereFor', { cli: p.name })}>{t('containers.signInThere')}</button>{/if}
        </p>
      {/each}
    </div>
  {/if}
</section>

<style>
  section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-1);
    font-size: var(--text-md);
  }
  .muted {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .small {
    font-size: var(--text-xs);
  }
  .note,
  .warn {
    display: flex;
    gap: var(--space-2);
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
  }
  .warn {
    color: var(--warning);
  }
  .list {
    list-style: none;
    margin: 0 0 var(--space-4);
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .list li {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
    color: var(--text-muted);
  }
  .list li + li {
    border-top: 1px solid var(--border);
  }
  .list li.editing {
    display: block;
    padding: 0;
    border-top: 0;
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: calc(-1 * var(--space-2)) 0 var(--space-4);
  }
  .what {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .act {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }
  /* A phone: a container's status and buttons go under what it is. */
  @media (max-width: 600px) {
    .list li {
      flex-wrap: wrap;
      align-items: flex-start;
    }
    .act {
      flex-basis: 100%;
      gap: var(--space-2);
    }
    .act .status {
      flex: 1;
      white-space: normal;
    }
    .list .detail {
      white-space: normal;
    }
    .signin .muted {
      flex-wrap: wrap;
    }
  }
  .wsl {
    margin-top: var(--space-2);
  }
  .name {
    color: var(--text);
    font-weight: 500;
  }
  .detail {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .missing {
    display: flex;
    align-items: flex-start;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--warning);
  }
  .shares {
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .error {
    font-size: var(--text-xs);
    color: var(--danger);
  }
  .status {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .status.ok {
    color: var(--success);
  }
  .status.warn,
  .changed {
    color: var(--warning);
  }
  .changed {
    font-size: var(--text-xs);
  }
</style>
