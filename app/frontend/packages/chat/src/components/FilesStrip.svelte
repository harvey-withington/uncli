<script lang="ts">
  import { slide } from 'svelte/transition'
  import type { HeadMove, PageExplanation, TouchedFile } from '../lib/api'
  import { moveLabel, splitByMove } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import FileRow from './FileRow.svelte'
  import Icon from './Icon.svelte'
  import Walkthrough from './Walkthrough.svelte'

  // The files a page's turn changed, one row per file (FileRow). When the
  // repo's HEAD moved (a checkout, pull…), what commands changed is folded
  // into one line saying so, expandable; the tools' own writes and edits
  // stay listed.
  // Beside the summary, Walk through plays the recorded changes.

  interface Props {
    files: TouchedFile[] | null | undefined
    sessionId: string
    pageId: string
    question: string
    explanation?: PageExplanation
    move?: HeadMove
  }

  let { files: raw, sessionId, pageId, question, explanation, move }: Props = $props()
  const files = $derived(raw ?? [])
  let open = $state<boolean | null>(null) // null: open while the list is short
  const parts = $derived(splitByMove(files, move))
  // Open while the rows are few (a HEAD move's files count as one).
  const shown = $derived(open ?? parts.own.length + (parts.moved.length ? 1 : 0) <= 6)
  let movedOpen = $state(false)
</script>

{#if files.length > 0}
  <section class="files">
    <div class="head">
      <button class="summary" onclick={() => (open = !shown)} aria-expanded={shown}>
        <Icon name="file-pen" size={14} />
        <span>{files.length === 1 ? t('files.changedOne') : t('files.changed', { n: files.length })}</span>
        <span class="chev" class:open={shown}><Icon name="chevron-right" size={14} /></span>
      </button>
      <Walkthrough {sessionId} {pageId} {question} {files} {explanation} />
    </div>
    {#if shown}
      <ul transition:slide={{ duration: 160 }}>
        {#each parts.own as f (f.path)}<FileRow file={f} {sessionId} />{/each}
        {#if move && parts.moved.length}
          <li class="move">
            <button class="fold" onclick={() => (movedOpen = !movedOpen)} aria-expanded={movedOpen} title={t('files.move.hint')}>
              <span class="how"><Icon name="git-branch" size={13} /></span>
              <span class="label">{moveLabel(move, parts.moved.length)}</span>
              <span class="chev" class:open={movedOpen}><Icon name="chevron-right" size={13} /></span>
            </button>
          </li>
          {#if movedOpen}
            {#each parts.moved as f (f.path)}<FileRow file={f} {sessionId} />{/each}
          {/if}
        {/if}
      </ul>
    {/if}
  </section>
{/if}

<style>
  .files {
    margin-top: var(--space-5);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding-right: var(--space-2);
  }
  .summary {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    flex: 1;
    min-width: 0;
    padding: var(--space-2) var(--space-3);
    border: 0;
    border-radius: var(--radius);
    background: none;
    color: var(--text-muted);
    font-size: var(--text-sm);
    text-align: left;
  }
  .summary:hover {
    color: var(--text);
  }
  .chev {
    margin-left: auto;
    display: inline-flex;
    transition: transform var(--normal) var(--ease);
  }
  .chev.open {
    transform: rotate(90deg);
  }
  ul {
    margin: 0;
    padding: var(--space-1) var(--space-2) var(--space-2);
    list-style: none;
    border-top: 1px solid var(--border);
  }
  .move {
    display: flex;
    align-items: center;
    min-height: 28px;
    padding: 0 var(--space-1);
    border-radius: var(--radius-sm);
  }
  .move:hover {
    background: var(--surface-2);
  }
  /* The line a HEAD move's files fold into. */
  .fold {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text-muted);
    font-family: var(--font); /* a sentence, not a path */
    font-size: var(--text-xs);
    text-align: left;
  }
  .fold:hover {
    color: var(--text);
  }
  .fold .label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .how {
    display: inline-flex;
    flex: none;
  }
</style>
