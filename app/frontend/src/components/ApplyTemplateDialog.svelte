<script lang="ts">
  import { onMount } from 'svelte'
  import type { Backend, FolderTemplate } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import { takeFocus } from '@goodegg/uncli-chat/lib/actions'

  // Applies a folder template (Folder Templates 2.0) from FolderBrowser:
  // asks for the values the template names, then makes its copy in the
  // template's target folder and hands back the folder it made.

  interface Props {
    backend: Backend
    path: string // the template's folder
    onmade: (path: string) => void
    onclose: () => void
  }

  let { backend, path, onmade, onclose }: Props = $props()
  const uid = 'apply-template' // one open at a time
  let tpl = $state<FolderTemplate | null>(null)
  let values = $state<Record<string, string>>({})
  let error = $state('')
  let applying = $state(false)

  onMount(async () => {
    try {
      tpl = await backend.folderTemplate(path)
      values = Object.fromEntries(tpl.params.map(p => [p.name, p.default]))
    } catch (e) {
      error = String(e)
    }
  })

  async function apply() {
    if (!tpl || applying) return
    applying = true
    error = ''
    try {
      onmade(await backend.applyFolderTemplate(path, $state.snapshot(values)))
    } catch (e) {
      error = String(e)
    } finally {
      applying = false
    }
  }
</script>

<Modal title={tpl ? t('folders.applyTitle', { name: tpl.name }) : t('folders.apply')} width={480} {onclose}>
  {#if tpl}
    <form id="{uid}-form" onsubmit={e => { e.preventDefault(); void apply() }}>
      {#if tpl.description}<p class="description">{tpl.description}</p>{/if}
      <p class="target">{t('folders.applyIn')} <span class="path">{tpl.target}</span></p>
      {#each tpl.params as p, i (p.name)}
        <label for="{uid}-{p.name}">{p.prompt}</label>
        <input id="{uid}-{p.name}" class="input" bind:value={values[p.name]} placeholder={p.placeholder} use:takeFocus={i === 0} spellcheck="false" autocomplete="off" />
      {/each}
    </form>
  {:else if !error}
    <p class="loading"><Icon name="loader" spin size={14} />{t('app.loading')}</p>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <button class="btn" onclick={onclose}>{t('common.cancel')}</button>
    <button class="btn primary" type="submit" form="{uid}-form" disabled={!tpl || applying}>
      {#if applying}<Icon name="loader" spin size={14} />{/if}{t('folders.applyGo')}
    </button>
  {/snippet}
</Modal>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  label {
    margin-top: var(--space-2);
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .description,
  .target,
  .loading {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .target {
    margin-top: var(--space-1);
  }
  .path {
    font-family: var(--mono);
    overflow-wrap: anywhere;
    color: var(--text);
  }
  .loading {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .error {
    margin: var(--space-3) 0 0;
    font-size: var(--text-sm);
    color: var(--danger);
  }
</style>
