<script lang="ts">
  import type { Snippet } from 'svelte'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // The frame of what waits for the user over the end of the page (an
  // approval, a question, a plan, an MCP server's or a host's request): a
  // head with an icon, a title and who's waiting, then the card's own body.
  // Clicking the head folds the card to that one line, with what it asks in
  // short, so the page behind it can be read; clicked again it's back, with
  // whatever had been filled in. The head stays in view when a long card
  // scrolls.
  interface Props {
    icon: string
    title: string
    hint?: string // at the head's right: who's waiting
    summary?: string // what it asks, in short: shown while folded
    tone?: 'warning' | 'accent' | 'plain'
    compact?: boolean // small text and tighter padding
    busy?: boolean // the hint has a spinner
    describedby?: string
    actions?: Snippet // buttons after the head's toggle
    children: Snippet
  }

  let { icon, title, hint = '', summary = '', tone = 'warning', compact = false, busy = false, describedby, actions, children }: Props = $props()
  const id = $props.id()
  let folded = $state(false)
</script>

<div class="card {tone}" class:compact class:folded role={tone === 'plain' ? 'status' : 'alertdialog'} aria-label={title} aria-describedby={describedby}>
  <div class="head">
    <button type="button" class="toggle" aria-expanded={!folded} aria-controls={id} title={t(folded ? 'request.show' : 'request.fold')} onclick={() => (folded = !folded)}>
      <span class="icon"><Icon name={icon} size={compact ? 14 : 16} /></span>
      <span class="title">{title}</span>
      {#if folded && summary}<span class="summary">{summary}</span>{/if}
      {#if hint}<span class="hint">{#if busy}<Icon name="loader" spin size={12} />{/if}{hint}</span>{/if}
      <!-- The cards sit at the bottom, so they fold down. -->
      <span class="chev"><Icon name={folded ? 'chevron-up' : 'chevron-down'} size={14} /></span>
    </button>
    {@render actions?.()}
  </div>
  <!-- Hidden, not gone: what was picked or typed stays. -->
  <div {id} hidden={folded}>{@render children()}</div>
</div>

<style>
  .card {
    --tone: var(--warning);
    --tint: color-mix(in srgb, var(--warning-soft) 60%, var(--surface));
    --pad: var(--space-3);
    max-width: calc(var(--reading-width) + 2 * var(--space-6));
    margin: 0 auto var(--space-3);
    padding: 0 var(--space-4) var(--pad);
    border: 1px solid color-mix(in srgb, var(--tone) 45%, var(--border));
    border-radius: var(--radius-lg);
    background: linear-gradient(var(--tint), var(--tint)), var(--surface); /* the tint may be see-through */
    box-shadow: var(--shadow-md);
  }
  .accent {
    --tone: var(--accent);
    --tint: color-mix(in srgb, var(--accent-soft) 60%, var(--surface));
  }
  /* Nothing asked here now. */
  .plain {
    --tone: var(--accent);
    --tint: var(--surface);
    border-color: var(--border);
    box-shadow: none;
  }
  .compact {
    --pad: var(--space-2);
    padding-left: var(--space-3);
    padding-right: var(--space-3);
    font-size: var(--text-sm);
    line-height: 1.35;
  }
  .folded {
    padding-bottom: 0;
  }
  .head {
    position: sticky;
    top: calc(-1 * var(--space-2)); /* the scroller's own padding */
    z-index: 1;
    display: flex;
    align-items: center;
    gap: var(--space-2);
    border-radius: var(--radius-lg);
    background: linear-gradient(var(--tint), var(--tint)), var(--surface); /* solid: the body scrolls under it */
  }
  .toggle {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex: 1;
    min-width: 0;
    padding: var(--pad) 0 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .folded .toggle {
    padding-bottom: var(--pad);
  }
  .icon {
    display: inline-flex;
    flex: none;
    color: var(--tone);
  }
  .title {
    font-weight: 620;
  }
  .folded .title {
    flex: none;
    max-width: 60%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .summary {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .hint {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    margin-left: auto;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .folded .hint {
    flex: none;
  }
  .chev {
    display: inline-flex;
    flex: none;
    margin-left: auto;
    color: var(--text-muted);
  }
  .hint + .chev {
    margin-left: 0;
  }
  .toggle:hover .chev {
    color: var(--text);
  }
  @media (max-width: 600px) {
    .folded .summary + .hint {
      display: none; /* what it asks matters more */
    }
    .folded .summary + .hint + .chev {
      margin-left: auto;
    }
  }
</style>
