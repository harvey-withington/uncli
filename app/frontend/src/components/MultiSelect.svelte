<script lang="ts" generics="V extends string">
  import { tick } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { clickOutside } from '@goodegg/uncli-chat/lib/actions'

  // Several of a list, chosen in a dropdown: a button that looks like a
  // select and says what's chosen, opening a list of checkboxes over what's
  // below (fixed, so a scrolling Settings panel doesn't clip it). Each
  // change is reported at once. Escape or a click outside closes it.
  interface Option {
    value: V
    label: string
    hint?: string
  }
  interface Props {
    id: string
    label: string // the button's accessible name; says what's chosen
    summary: string // shown on the button
    options: Option[]
    selected: V[]
    disabled?: boolean
    onchange: (value: V, on: boolean) => void
  }

  let { id, label, summary, options, selected, disabled = false, onchange }: Props = $props()
  let open = $state(false)
  let button: HTMLButtonElement | undefined = $state()
  let list: HTMLElement | undefined = $state()
  let place = $state({ left: 0, top: 0, width: 0, up: false, narrow: false })

  // Below the button, or above it when there's no room below.
  function measure() {
    if (!button) return
    const r = button.getBoundingClientRect()
    const below = innerHeight - r.bottom
    const want = Math.min(420, 44 * options.length + 12)
    const up = below < want + 12 && r.top > below
    place = { left: r.left, top: up ? r.top - 4 : r.bottom + 4, width: r.width, up, narrow: innerWidth < 600 }
  }

  async function show() {
    measure()
    open = true
    await tick()
    // Kept on screen: a list wider than the room right of the button moves left.
    if (list) place.left = Math.max(8, Math.min(place.left, innerWidth - 8 - list.offsetWidth))
    list?.querySelector<HTMLInputElement>('input')?.focus()
  }

  function close(refocus = false) {
    open = false
    if (refocus) button?.focus()
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && open) {
      e.stopPropagation() // the list, not the dialog under it
      close(true)
    }
  }

  function onbuttonkey(e: KeyboardEvent) {
    if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && !open) {
      e.preventDefault()
      void show()
    }
  }

  // Scrolling or resizing moves the button out from under the list.
  $effect(() => {
    if (!open) return
    const off = () => close()
    addEventListener('resize', off)
    addEventListener('scroll', off, true)
    return () => {
      removeEventListener('resize', off)
      removeEventListener('scroll', off, true)
    }
  })
</script>

<div class="multi" {onkeydown} role="presentation" use:clickOutside={() => open && close()}>
  <button
    {id}
    bind:this={button}
    type="button"
    class="select trigger"
    aria-label={label}
    aria-haspopup="true"
    aria-expanded={open}
    aria-controls="{id}-list"
    {disabled}
    onclick={() => (open ? close() : show())}
    onkeydown={onbuttonkey}
  >
    <span class="summary">{summary}</span>
    <Icon name="chevron-down" size={14} />
  </button>
  {#if open}
    <div
      bind:this={list}
      id="{id}-list"
      class="list"
      class:up={place.up}
      role="group"
      aria-label={label}
      style:left="{place.left}px"
      style:top="{place.top}px"
      style:min-width="{place.width}px"
      style:width={place.narrow ? `${place.width}px` : undefined}
    >
      {#each options as o (o.value)}
        <label class="opt">
          <input type="checkbox" checked={selected.includes(o.value)} onchange={e => onchange(o.value, e.currentTarget.checked)} />
          <span class="text">
            <span class="name">{o.label}</span>
            {#if o.hint}<span class="hint">{o.hint}</span>{/if}
          </span>
        </label>
      {/each}
    </div>
  {/if}
</div>

<style>
  .multi {
    min-width: 0;
  }
  .trigger {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    text-align: left;
    cursor: pointer;
  }
  .trigger:disabled {
    opacity: 0.55;
    cursor: default;
  }
  .summary {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .list {
    position: fixed;
    z-index: 60;
    max-height: 420px;
    max-width: calc(100vw - 16px);
    overflow: auto;
    padding: var(--space-1);
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--surface);
    box-shadow: var(--shadow-md);
  }
  .list.up {
    transform: translateY(-100%);
  }
  .opt {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    padding: 5px var(--space-2);
    border-radius: var(--radius-sm);
    font-size: var(--text-sm);
    cursor: pointer;
  }
  .opt:hover {
    background: var(--surface-2);
  }
  .opt input {
    margin-top: 2px;
  }
  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .hint {
    color: var(--text-muted);
    font-size: var(--text-xs);
    line-height: 1.3;
  }
  /* Fingers: rows and the button tall enough to tap. */
  @media (pointer: coarse) {
    .trigger,
    .opt {
      min-height: 44px;
    }
    .opt {
      align-items: center;
    }
    .opt input {
      margin-top: 0;
    }
  }
</style>
