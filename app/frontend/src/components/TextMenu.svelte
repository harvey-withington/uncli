<script lang="ts">
  import { tick } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { clickOutside } from '@goodegg/uncli-chat/lib/actions'
  import { clipboardText } from '@goodegg/uncli-chat/lib/clipboard'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { useApp } from '../lib/context'
  import { copy, cut, paste, textTarget, type TextTarget } from '../lib/textmenu'

  // The right-click menu for text: Cut, Copy and Paste, on selected text and
  // in text boxes. The window's web view has none of its own (a browser
  // does, so the phone and embedded chats don't need it).
  const app = useApp()
  let target = $state.raw<TextTarget | null>(null)
  let at = $state({ x: 0, y: 0 })
  let menu = $state<HTMLElement>()
  let before: Element | null = null // what had the focus

  const items = $derived(
    target && [
      { id: 'cut', icon: 'scissors', label: t('textMenu.cut'), keys: 'Ctrl+X', on: !!target.text && target.editable },
      { id: 'copy', icon: 'copy', label: t('copy.copy'), keys: 'Ctrl+C', on: !!target.text },
      { id: 'paste', icon: 'clipboard-paste', label: t('textMenu.paste'), keys: 'Ctrl+V', on: target.editable },
    ],
  )

  const buttons = () => Array.from(menu?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [])

  async function oncontextmenu(e: MouseEvent) {
    if (menu && e.composedPath().includes(menu)) return e.preventDefault()
    const found = textTarget(e.target)
    target = found
    if (!found) return
    e.preventDefault()
    before = document.activeElement
    at = { x: e.clientX, y: e.clientY }
    await tick()
    if (!menu) return
    // Kept in the window: above or left of the pointer near an edge.
    const { width, height } = menu.getBoundingClientRect()
    at = {
      x: Math.max(0, e.clientX + width > innerWidth ? e.clientX - width : e.clientX),
      y: Math.max(0, e.clientY + height > innerHeight ? e.clientY - height : e.clientY),
    }
    buttons()[0]?.focus({ preventScroll: true })
  }

  function close(refocus = true) {
    target = null
    if (refocus && before instanceof HTMLElement) before.focus({ preventScroll: true })
  }

  async function choose(id: string) {
    const on = target
    if (!on) return
    close()
    try {
      if (id === 'copy') await copy(on, app.backend.copyText)
      else if (id === 'cut') await cut(on, app.backend.copyText)
      else if (on.field && !(await paste(on.field, await clipboardText(), app.backend.clipboardFiles))) app.shell.toast(t('textMenu.nothing'), 'info')
    } catch (err) {
      app.shell.toast(t(id === 'paste' ? 'textMenu.pasteFailed' : 'copy.failed', { error: String(err) }), 'error')
    }
  }

  function onkeydown(e: KeyboardEvent) {
    e.stopPropagation() // the app's own keys, and a dialog's Escape
    const all = buttons()
    const i = all.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      all[(i + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length]?.focus()
    } else if (e.key === 'Escape' || e.key === 'Tab') {
      e.preventDefault()
      close()
    }
  }
</script>

<svelte:window {oncontextmenu} onblur={() => close(false)} onresize={() => close(false)} onwheel={() => close(false)} />

{#if items}
  <div class="menu" role="menu" aria-label={t('textMenu.label')} tabindex="-1" bind:this={menu} style:left="{at.x}px" style:top="{at.y}px" use:clickOutside={() => close(false)} {onkeydown}>
    {#each items as item (item.id)}
      <button role="menuitem" tabindex="-1" disabled={!item.on} onclick={() => choose(item.id)}>
        <Icon name={item.icon} size={14} /><span class="label">{item.label}</span><kbd aria-hidden="true">{item.keys}</kbd>
      </button>
    {/each}
  </div>
{/if}

<style>
  .menu {
    position: fixed;
    z-index: 100; /* over dialogs: they have text too */
    min-width: 170px;
    padding: var(--space-1);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: var(--shadow-md);
    outline: none;
  }
  button {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    padding: var(--space-1) var(--space-2);
    border: 0;
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text);
    font: inherit;
    font-size: var(--text-sm);
    text-align: left;
    cursor: pointer;
  }
  button:hover:enabled,
  button:focus-visible {
    background: var(--surface-2);
    outline: none;
  }
  button:disabled {
    color: var(--text-faint);
    cursor: default;
  }
  .label {
    flex: 1;
  }
  kbd {
    color: var(--text-faint);
    font: inherit;
    font-size: var(--text-xs);
  }
</style>
