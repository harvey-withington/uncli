<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { useSettingsFold } from '../lib/settingsfold.svelte'

  // One section of Settings: its heading, which folds it to a line saying
  // what's set, and its settings. Folded, they're hidden rather than gone,
  // so what's being typed or signed in to carries on.
  interface Props {
    id: string // #settings-<id>, what app.openSettings opens
    title: string
    summary?: string // what's set, while it's folded
    warn?: boolean // the summary is something to see to
    badge?: string // a word beside the title
    children: Snippet
  }

  let { id, title, summary = '', warn = false, badge, children }: Props = $props()
  const fold = useSettingsFold()
  onMount(() => fold?.add(untrack(() => id)))
  const folds = $derived(!!fold?.folds)
  const open = $derived(fold?.isOpen(id) ?? true)
</script>

<section id="settings-{id}" data-section={id} aria-labelledby="settings-{id}-title" class:folds class:open>
  <div class="head">
    <h3 id="settings-{id}-title">
      {#if folds}
        <button class="toggle" aria-expanded={open} aria-controls="settings-{id}-body" aria-describedby={!open && summary ? `settings-${id}-summary` : undefined} onclick={() => fold?.toggle(id)}>
          <span class="chevron"><Icon name="chevron-right" size={15} /></span>{title}
        </button>
      {:else}{title}{/if}
      {#if badge}<span class="badge">{badge}</span>{/if}
    </h3>
    {#if !open && summary}
      <p class="summary" class:warn id="settings-{id}-summary" title={summary}>{summary}</p>
    {/if}
  </div>
  <div class="body" id="settings-{id}-body" hidden={!open}>{@render children()}</div>
</section>

<style>
  section {
    border-top: 1px solid var(--border);
    scroll-margin-top: var(--space-2);
  }
  section:first-of-type {
    border-top: 0;
  }
  /* The whole heading row is the button's (its ::after covers it). */
  .head {
    position: relative;
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: 44px;
    border-radius: var(--radius-sm);
  }
  .folds .head:hover {
    background: var(--surface-2);
  }
  h3 {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--space-2);
    max-width: 100%;
    margin: 0;
    font-size: var(--text-md);
  }
  .toggle {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .toggle::after {
    content: '';
    position: absolute;
    inset: 0;
    border-radius: inherit;
  }
  .toggle:focus-visible {
    outline: none;
  }
  .toggle:focus-visible::after {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .chevron {
    display: inline-flex;
    color: var(--text-muted);
    transition: transform var(--fast) var(--ease);
  }
  .open .chevron {
    transform: rotate(90deg);
  }
  .badge {
    padding: 1px var(--space-2);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-muted);
    font-size: var(--text-xs);
    font-weight: 500;
  }
  .summary {
    flex: 1;
    min-width: 0;
    margin: 0;
    padding-right: var(--space-2);
    overflow: hidden;
    text-align: right;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .summary.warn {
    color: var(--warning);
  }
  .body {
    padding-bottom: var(--space-4);
  }
  .folds .body {
    padding-left: calc(15px + var(--space-2)); /* under the title, past the chevron */
  }
  /* Narrow (a phone): the summary goes under the title, and the settings
     keep the full width. */
  @container settings (max-width: 460px) {
    .head {
      flex-direction: column;
      align-items: flex-start;
      justify-content: center;
      gap: 0;
      padding-block: var(--space-2);
    }
    .summary {
      flex: none;
      width: 100%;
      padding-left: calc(15px + var(--space-2));
      text-align: left;
    }
    .folds .body {
      padding-left: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
