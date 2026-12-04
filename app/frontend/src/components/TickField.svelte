<script lang="ts">
  import type { Snippet } from 'svelte'

  // An option of the new-session dialog that's a tick: its label, what
  // goes with it once it's on (children), and a muted line under it that
  // says what it does, or why it can't be ticked yet. A disabled tick shows
  // as off whatever it was left at.
  interface Props {
    label: string
    hint: string
    checked: boolean
    disabled?: boolean
    onchange?: (checked: boolean) => void
    children?: Snippet
  }

  let { label, hint, checked = $bindable(), disabled = false, onchange, children }: Props = $props()

  function toggle(on: boolean) {
    checked = on
    onchange?.(on)
  }
</script>

<div class="field">
  <label class="tick" class:off={disabled}>
    <input type="checkbox" checked={checked && !disabled} onchange={e => toggle(e.currentTarget.checked)} {disabled} />
    {label}
  </label>
  {#if checked && !disabled}{@render children?.()}{/if}
  <span class="hint">{hint}</span>
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: var(--space-4);
  }
  .tick {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .tick.off {
    color: var(--text-muted);
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
</style>
