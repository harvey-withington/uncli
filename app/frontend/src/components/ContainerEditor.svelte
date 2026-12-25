<script lang="ts">
  import type { Backend, ContainerBase, ContainerInfo, ContainerProfile, StepRisks } from '@goodegg/uncli-chat/lib/api'
  import { untrack, type Snippet } from 'svelte'
  import { flaggedIn, whyKey } from '../lib/suggestions'
  import { addPackages, cantRunOn, idFor, listText, MAX_LABEL, MAX_STEP, packagesOn, problems, same, tidy, validPackage } from '../lib/containers'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import ContainerFolders from './ContainerFolders.svelte'
  import FolderBrowser from './FolderBrowser.svelte'
  import ContainerLocal from './ContainerLocal.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { confirmRebuild } from '../lib/rebuild'

  const shell = useShell()

  // Edits one container in the user's containers.yaml (Settings →
  // Containers): its name, base, packages, setup steps, what it shares and
  // the paths in a project it keeps its own copies of.
  // A new one gets its id from its name. A built-in one saved here is the
  // user's version until Reset; one of the user's own can be deleted, with
  // its container. Importing a project's container (decision 0028) saves
  // through onsave instead, can Save and build, flags the steps UNCLI's
  // risk rules caught, and puts its summary above the form.
  interface Props {
    start: ContainerProfile
    container?: ContainerInfo // absent for a new one
    bases: ContainerBase[]
    taken: string[] // other containers' ids
    onclose: () => void
    onsave?: (p: ContainerProfile) => Promise<void>
    flagged?: StepRisks[]
    top?: Snippet<[ContainerProfile]>
    // Where it's saved and built: this PC unless given (a paired server's,
    // importing there; decision 0033), and how its containers are read
    // again after.
    backend?: Backend
    reload?: () => Promise<unknown>
  }
  const app = useApp()
  let { start, container, bases, taken, onclose, onsave, flagged = [], top, backend = app.backend, reload = () => app.loadContainers() }: Props = $props()
  // The editor opens afresh for each container, so what it started from stays put.
  const isNew = untrack(() => !container)
  const importing = untrack(() => !!onsave)
  let draft = $state<ContainerProfile>(untrack(() => structuredClone($state.snapshot(start))))
  let typed = $state('')
  let saving = $state(false)
  let browsing = $state<{ start: string; pick: (path: string) => void } | null>(null) // a folder to mount
  const uid = untrack(() => `ce-${isNew ? 'new' : start.id}`)

  $effect(() => {
    if (isNew) draft.id = idFor(draft.label, taken)
  })

  const base = $derived(bases.find(b => b.id === draft.base))
  const notFor = $derived(cantRunOn(app.boot?.providers ?? [], base?.system))
  // Set when the Linux was changed for another kind, which may name the
  // packages differently: the ones UNCLI knows are renamed.
  let renames = $state<string>()
  function setBase(id: string) {
    const system = bases.find(b => b.id === id)?.system
    if (system && system !== base?.system) {
      const to = packagesOn(draft.packages, system)
      draft.packages = to.packages
      renames = to.renamed.map(([a, b]) => `${a} → ${b}`).join(', ')
    }
    draft.base = id
  }

  const wrong = $derived(problems(draft))
  const unsaved = $derived(isNew || importing || !same(draft, start))
  const typedBad = $derived(typed.trim() !== '' && addPackages([], typed).some(p => !validPackage(p)))
  const flags = $derived(flaggedIn(draft.setup, flagged))
  const flagOf = (step: string) => flags.find(f => f.step.trim() === step.trim())

  function addTyped() {
    if (!typed.trim() || typedBad) return
    draft.packages = addPackages(draft.packages, typed)
    typed = ''
  }

  function onPackageKey(e: KeyboardEvent) {
    if (e.key === 'Enter' || e.key === ',' || e.key === ' ') {
      e.preventDefault()
      addTyped()
    } else if (e.key === 'Backspace' && !typed && draft.packages.length) {
      draft.packages = draft.packages.slice(0, -1)
    }
  }

  const toggle = (k: 'brain' | 'mcp' | 'connectors' | 'secrets', on: boolean) => {
    if (k === 'brain') draft.brain = on ? 'shared' : 'sandboxed'
    else draft[k] = on ? 'shared' : 'none'
  }

  async function save(build = false) {
    addTyped()
    if (wrong.length || saving) return
    if (build && container?.built && !(await confirmRebuild(shell, draft.label.trim() || container.label))) return
    saving = true
    try {
      const p = tidy($state.snapshot(draft) as ContainerProfile)
      await (onsave ?? backend.saveContainer)(p)
      if (build) await backend.buildContainer(p.id)
      await reload()
      if (!build) shell.toast(t(container?.built ? 'containerEdit.savedBuilt' : 'containerEdit.saved', { label: draft.label.trim() }))
      else shell.toast(t('containerEdit.building', { label: draft.label.trim() }))
      onclose()
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      saving = false
    }
  }

  async function removeConfig() {
    if (!container) return
    const builtin = container.builtin
    const ok = await shell.confirm({
      title: t(builtin ? 'containerEdit.resetTitle' : 'containerEdit.deleteTitle', { label: container.label }),
      message: t(builtin ? 'containerEdit.resetMessage' : 'containerEdit.deleteMessage'),
      confirmLabel: t(builtin ? 'containerEdit.reset' : 'containerEdit.delete'),
      danger: !builtin,
    })
    if (!ok) return
    try {
      await app.backend.removeContainerConfig(container.id)
      await app.loadContainers()
      onclose()
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<form class="editor" aria-label={isNew ? t('containerEdit.newTitle') : t('containerEdit.title', { label: start.label })} onsubmit={e => { e.preventDefault(); void save(importing) }}>
  {@render top?.(draft)}
  <div class="grid">
    <label for="{uid}-name">{t('containerEdit.name')}</label>
    <div>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="{uid}-name" class="input" bind:value={draft.label} autofocus={isNew} data-autofocus={importing ? '' : undefined} maxlength={MAX_LABEL} />
      {#if isNew && draft.label.trim()}<span class="hint">{t('containerEdit.id', { id: draft.id })}</span>{/if}
    </div>

    <label for="{uid}-desc">{t('containerEdit.description')}</label>
    <input id="{uid}-desc" class="input" bind:value={draft.description} placeholder={t('containerEdit.descriptionHint')} />

    <label for="{uid}-base">{t('containerEdit.base')}</label>
    <select id="{uid}-base" class="select" value={draft.base} onchange={e => setBase(e.currentTarget.value)}>
      {#each bases as b (b.id)}<option value={b.id}>{b.label}</option>{/each}
    </select>
    {#if notFor.length}<span class="hint warn" role="status">{t('containers.notFor', { clis: listText(notFor, 'disjunction') })}</span>{/if}

    <label for="{uid}-pkg">{t('containerEdit.packages')}</label>
    <div>
      <div class="chips" class:bad={typedBad}>
        {#each draft.packages as p (p)}
          <span class="chip" class:bad={!validPackage(p)}>{p}<button type="button" class="x" aria-label={t('containerEdit.removePackage', { name: p })} onclick={() => (draft.packages = draft.packages.filter(x => x !== p))}><Icon name="x" size={12} /></button></span>
        {/each}
        <input id="{uid}-pkg" bind:value={typed} onkeydown={onPackageKey} onblur={addTyped} placeholder={draft.packages.length ? '' : t('containerEdit.packagesHint')} aria-invalid={typedBad} aria-describedby="{uid}-pkg-hint" />
      </div>
      <span class="hint" id="{uid}-pkg-hint" class:err={typedBad}>{typedBad ? t('containerEdit.badPackage') : t('containerEdit.packagesNote', { linux: base?.label ?? '' })}</span>
      {#if renames !== undefined && draft.packages.length}
        <span class="hint warn" role="status">{renames ? t('containerEdit.renamed', { linux: base?.label ?? '', list: renames }) : ''} {t('containerEdit.otherNames', { linux: base?.label ?? '' })}</span>
      {/if}
    </div>

    <span class="label">{t('containerEdit.setup')}</span>
    <div class="steps">
      <span class="hint">{t('containerEdit.setupNote')}</span>
      {#each draft.setup as _, i (i)}
        <div class="step">
          <textarea class="input mono" rows="2" maxlength={MAX_STEP} bind:value={draft.setup[i]} aria-label={t('containerEdit.step', { n: i + 1 })} placeholder="pip install httpie" spellcheck="false"></textarea>
          <button type="button" class="btn small ghost icon" aria-label={t('containerEdit.removeStep', { n: i + 1 })} title={t('containerEdit.removeStep', { n: i + 1 })} onclick={() => (draft.setup = draft.setup.filter((_, j) => j !== i))}><Icon name="trash" size={14} /></button>
        </div>
        {@const flag = flagOf(draft.setup[i] ?? '')}
        {#if flag}<span class="hint warn flag"><Icon name="triangle-alert" size={12} />{flag.why.map(w => t(whyKey(w))).join(' ')}</span>{/if}
      {/each}
      <button type="button" class="btn small" onclick={() => (draft.setup = [...draft.setup, ''])}><Icon name="plus" size={13} />{t('containerEdit.addStep')}</button>
    </div>

    <span class="label">{t('containerEdit.shares')}</span>
    <div class="shares">
      <label class="check"><input type="checkbox" checked={draft.brain === 'shared'} onchange={e => toggle('brain', e.currentTarget.checked)} />{t('containerEdit.shareBrain')}</label>
      {#if draft.brain === 'shared'}<span class="hint">{t('containerEdit.brainNote')}</span>{/if}
      <label class="check"><input type="checkbox" checked={draft.mcp === 'shared'} onchange={e => toggle('mcp', e.currentTarget.checked)} />{t('containerEdit.shareMCP')}</label>
      <label class="check"><input type="checkbox" checked={draft.connectors === 'shared'} onchange={e => toggle('connectors', e.currentTarget.checked)} />{t('containerEdit.shareConnectors')}</label>
      {#if draft.connectors === 'shared'}<span class="hint warn">{t('containerEdit.connectorsNote')}</span>{/if}
      <label class="check"><input type="checkbox" checked={draft.secrets === 'shared'} onchange={e => toggle('secrets', e.currentTarget.checked)} />{t('containerEdit.shareSecrets')}</label>
      {#if draft.secrets === 'shared'}<span class="hint">{t('containerEdit.secretsNote')}</span>{/if}
      <span class="hint">{t('containerEdit.whenApplied')}</span>
    </div>

    <span class="label">{t('containerEdit.network')}</span>
    <div class="shares">
      <label class="check"><input type="checkbox" checked={draft.network === 'internet'} onchange={e => (draft.network = e.currentTarget.checked ? 'internet' : 'full')} />{t('containerEdit.internetOnly')}</label>
      <span class="hint">{t('containerEdit.internetOnlyNote')}</span>
    </div>

    <span class="label">{t('containerEdit.folders')}</span>
    <ContainerFolders bind:folders={() => draft.folders ?? [], v => (draft.folders = v)} {uid} onbrowse={(start, pick) => (browsing = { start, pick })} />

    <span class="label">{t('containerEdit.local')}</span>
    <ContainerLocal bind:paths={() => draft.local ?? [], v => (draft.local = v)} {uid} />
  </div>

  {#if wrong.length && !isNew}<p class="err" role="alert">{wrong.map(k => t(k)).join(' ')}</p>{/if}
  <div class="actions">
    {#if container && !importing && (container.edited || !container.builtin)}
      <button type="button" class="btn small" class:danger={!container.builtin} onclick={removeConfig}>
        {t(container.builtin ? 'containerEdit.reset' : 'containerEdit.delete')}
      </button>
    {/if}
    <span class="grow"></span>
    <button type="button" class="btn small" onclick={onclose}>{t('containerEdit.cancel')}</button>
    {#if importing}
      <button type="button" class="btn small" disabled={!!wrong.length || saving} onclick={() => save()}>{t('containerEdit.save')}</button>
    {/if}
    <button type="submit" class="btn small primary" disabled={!!wrong.length || !unsaved || saving}>
      {#if saving}<Icon name="loader" spin size={13} />{/if}{t(importing ? (container?.built ? 'containerEdit.saveRebuild' : 'containerEdit.saveBuild') : 'containerEdit.save')}
    </button>
  </div>
</form>
{#if browsing}
  {@const { start: at, pick } = browsing}
  <FolderBrowser {backend} title={t('containerEdit.pickFolder')} start={at} onpick={path => { pick(path); browsing = null }} onclose={() => (browsing = null)} />
{/if}

<style>
  .editor {
    padding: var(--space-3);
    background: var(--surface-2);
    border-top: 1px solid var(--border);
  }
  .grid {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: var(--space-2) var(--space-3);
    align-items: start;
  }
  /* A phone: each label above its field. */
  @media (max-width: 600px) {
    .grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .grid > label,
  .label {
    padding-top: 6px;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .grid .input,
  .grid .select {
    width: 100%;
  }
  .hint {
    display: block;
    margin-top: 2px;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .hint.warn {
    color: var(--warning);
  }
  .hint.flag {
    display: flex;
    align-items: center;
    gap: var(--space-1);
  }
  .hint.err,
  .err {
    color: var(--danger);
  }
  .err {
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    min-height: 32px;
    padding: 3px var(--space-1);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
  }
  .chips:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }
  .chips.bad {
    border-color: var(--danger);
  }
  .chips input {
    flex: 1;
    min-width: 120px;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--text-sm);
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 0 2px 0 var(--space-2);
    border-radius: var(--radius-sm);
    background: var(--surface-3);
    font-family: var(--mono);
    font-size: var(--text-xs);
    line-height: 22px;
    color: var(--text);
  }
  .chip.bad {
    color: var(--danger);
  }
  .x {
    display: inline-flex;
    padding: 2px;
    border: 0;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text-muted);
  }
  .x:hover {
    color: var(--text);
  }
  .steps,
  .shares {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-2);
    padding-top: 6px;
  }
  .steps .hint {
    margin-top: 0;
  }
  .step {
    display: flex;
    gap: var(--space-1);
    align-self: stretch;
  }
  .step textarea {
    flex: 1;
    height: auto;
    min-height: 52px;
    padding: var(--space-1) var(--space-2);
    resize: vertical;
  }
  .mono {
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
    color: var(--text);
  }
  .actions {
    display: flex;
    gap: var(--space-2);
    margin-top: var(--space-3);
  }
  .grow {
    flex: 1;
  }
</style>
