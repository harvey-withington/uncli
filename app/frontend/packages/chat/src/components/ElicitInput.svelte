<script lang="ts">
  import type { ElicitField } from '../lib/api'
  import { inputType, toggle, type Draft } from '../lib/elicit'
  import { t } from '../lib/i18n.svelte'

  // One field of an MCP server's form (ElicitationCard): its title (marked
  // when required) and description, and the input for its kind: text or a
  // number, a checkbox, or its choices as buttons (one, or any).
  interface Props {
    field: ElicitField
    value: Draft[string] | undefined
    disabled?: boolean
  }

  let { field: f, value = $bindable(), disabled = false }: Props = $props()
  const id = $props.id()
  const picked = $derived(Array.isArray(value) ? value : [])
  const many = $derived(f.kind === 'choices')
</script>

<div class="field">
  {#if f.kind === 'choice' || f.kind === 'choices'}
    <span class="name" id="{id}-label">{f.title}{#if f.required}<span class="req" aria-hidden="true">*</span>{/if}{#if many}<span class="many">{t('ask.many')}</span>{/if}</span>
    <div class="options" role={many ? 'group' : 'radiogroup'} aria-labelledby="{id}-label">
      {#each f.options ?? [] as o (o.value)}
        {@const on = many ? picked.includes(o.value) : value === o.value}
        <button type="button" class="opt" class:on role={many ? 'checkbox' : 'radio'} aria-checked={on} {disabled}
          onclick={() => (value = many ? toggle(picked, o.value) : o.value)}>{o.title}</button>
      {/each}
    </div>
  {:else if f.kind === 'boolean'}
    <label class="check">
      <input type="checkbox" checked={value === true} onchange={ev => (value = ev.currentTarget.checked)} {disabled} />
      <span class="name">{f.title}</span>
    </label>
  {:else}
    <label class="name" for={id}>{f.title}{#if f.required}<span class="req" aria-hidden="true">*</span>{/if}</label>
    <input
      {id}
      class="input"
      type={inputType(f)}
      required={f.required}
      min={f.kind === 'text' ? undefined : f.min}
      max={f.kind === 'text' ? undefined : f.max}
      minlength={f.kind === 'text' ? f.min : undefined}
      maxlength={f.kind === 'text' ? f.max : undefined}
      step={f.kind === 'integer' ? 1 : f.kind === 'number' ? 'any' : undefined}
      value={typeof value === 'string' ? value : ''}
      oninput={ev => (value = ev.currentTarget.value)}
      {disabled}
    />
  {/if}
  {#if f.description}<span class="desc">{f.description}</span>{/if}
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }
  .name {
    font-weight: 580;
  }
  .req {
    margin-left: 2px;
    color: var(--danger);
  }
  .many {
    margin-left: var(--space-2);
    font-size: var(--text-xs);
    font-weight: 400;
    color: var(--text-muted);
  }
  .desc {
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .input {
    height: 28px;
    max-width: 360px;
    padding: 0 var(--space-2);
    font-size: var(--text-sm);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    cursor: pointer;
  }
  .options {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }
  .opt {
    padding: 3px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-weight: 560;
    cursor: pointer;
  }
  .opt:hover {
    border-color: var(--border-strong);
  }
  .opt.on {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
</style>
