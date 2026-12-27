<script lang="ts">
  import { clickOutside, keepInside } from '../lib/actions'
  import type { ChangedFile } from '../lib/api'
  import { HOW_ICON, splitPath } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // How many of the repository's files have changes that aren't committed,
  // and, pointed at, focused or tapped, which: the first of them by name.
  interface Props {
    count: number
    files: ChangedFile[]
    short?: boolean // an icon and the number, for the phone's header
  }

  let { count, files, short = false }: Props = $props()
  const id = $props.id()
  let hovered = $state(false)
  let pinned = $state(false) // clicked or tapped: stays until clicked away
  const open = $derived(hovered || pinned)
  const title = $derived(t('git.changedTitle', { n: count }))

  // Only a mouse hovers: a tap's own click opens it.
  const hover = (on: boolean) => (e: PointerEvent) => { if (e.pointerType !== 'touch') hovered = on }
  function close() {
    hovered = pinned = false
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !open) return
    e.stopPropagation()
    close()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="wrap" onpointerenter={hover(true)} onpointerleave={hover(false)} {onkeydown} use:clickOutside={close}>
  <button class="changed" aria-label={title} aria-expanded={open} aria-controls={id} onclick={() => (pinned = !pinned)}>
    {#if short}<Icon name="file-pen" size={12} />{count}{:else}{t('git.changed', { n: count })}{/if}
  </button>
  {#if open}
    <div class="pop" {id} role="group" aria-label={title} use:keepInside>
      <p>{title}</p>
      {#if files.length}
        <ul>
          {#each files as f (f.path)}
            {@const path = splitPath(f.path)}
            <li class={f.how} title={f.path}>
              <span role="img" aria-label={t(`git.how.${f.how}`)} title={t(`git.how.${f.how}`)}><Icon name={HOW_ICON[f.how]} size={13} /></span>
              <span class="name">{path.name}</span>
              {#if path.dir}<span class="dir">{path.dir}</span>{/if}
            </li>
          {/each}
        </ul>
        {#if count > files.length}<p class="more">{t('git.changedMore', { n: count - files.length })}</p>{/if}
      {/if}
    </div>
  {/if}
</span>

<style>
  .wrap {
    position: relative;
    display: inline-flex;
    flex: none;
  }
  .changed {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--text-xs);
    color: var(--warning);
    white-space: nowrap;
    cursor: pointer;
  }
  .changed:hover {
    text-decoration: underline;
  }
  /* Its padding reaches the count, so the pointer can cross to the list. */
  .pop {
    position: absolute;
    top: 100%;
    left: 0;
    z-index: 20;
    width: max-content;
    max-width: 480px;
    margin-top: 4px;
    padding: var(--space-3);
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: var(--shadow-md);
    font-size: var(--text-xs);
    color: var(--text);
  }
  .pop::before {
    content: '';
    position: absolute;
    inset: -6px 0 auto;
    height: 6px;
  }
  p {
    margin: 0;
    color: var(--text-muted);
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: var(--space-2) 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    white-space: nowrap;
  }
  li > :first-child {
    display: inline-flex;
    flex: none;
    color: var(--text-muted);
  }
  .write > :first-child {
    color: var(--success);
  }
  .deleted > :first-child {
    color: var(--danger);
  }
  .deleted .name {
    text-decoration: line-through;
  }
  .name {
    flex: none;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .dir {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text-faint);
  }
  .more {
    margin-top: var(--space-2);
  }
</style>
