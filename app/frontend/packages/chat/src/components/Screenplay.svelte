<script lang="ts">
  import type { Line, Speech } from '../lib/fountain'
  import { parseFountain } from '../lib/fountain'
  import { t } from '../lib/i18n.svelte'

  // A Fountain screenplay laid out as one: Courier-style type, a 60-column
  // page, characters, parentheticals and dialogue at their indents,
  // transitions to the right, dual dialogue side by side. Sections,
  // synopses and notes are the writer's, so they show faintly. Indents are
  // in columns (ch), held to a share of a narrow panel so dialogue still
  // reads.

  interface Props {
    text: string
  }
  let { text }: Props = $props()
  const play = $derived(parseFountain(text))
  const CENTRED = new Set(['title', 'credit', 'author', 'authors', 'source'])
  const front = $derived(play.title.filter(f => CENTRED.has(f.key)))
  const corner = $derived(play.title.filter(f => !CENTRED.has(f.key)))
</script>

{#snippet runs(line: Line)}
  {#each line as r, i (i)}<span class:b={r.bold} class:i={r.italic} class:u={r.underline} class:note={r.note}>{r.text}</span>{/each}
{/snippet}

{#snippet speech(s: Speech)}
  <div class="speech">
    <p class="character">{@render runs(s.character)}</p>
    {#each s.parts as p, i (i)}
      <p class={p.kind}>{#if p.text.length}{@render runs(p.text)}{:else}&nbsp;{/if}</p>
    {/each}
  </div>
{/snippet}

<article class="screenplay" aria-label={t('screenplay.title')}>
  {#if play.title.length}
    <header class="titlepage">
      {#each front as f, i (i)}
        <div class="field {f.key}">
          {#each f.lines as l, j (j)}<p>{@render runs(l)}</p>{/each}
        </div>
      {/each}
      {#if corner.length}
        <div class="corner">
          {#each corner as f, i (i)}
            <div class="field">
              {#each f.lines as l, j (j)}<p>{@render runs(l)}</p>{/each}
            </div>
          {/each}
        </div>
      {/if}
    </header>
  {/if}
  {#each play.elements as e, i (i)}
    {#if e.kind === 'scene'}
      <h3 class="scene">
        {#if e.number}<span class="num" aria-hidden="true">{e.number}</span>{/if}
        {@render runs(e.text)}
        {#if e.number}<span class="num end">{e.number}</span>{/if}
      </h3>
    {:else if e.kind === 'action'}
      <p class="action">{#each e.lines as l, j (j)}{#if j}<br />{/if}{@render runs(l)}{/each}</p>
    {:else if e.kind === 'centered'}
      <p class="centered">{@render runs(e.text)}</p>
    {:else if e.kind === 'transition'}
      <p class="transition">{@render runs(e.text)}</p>
    {:else if e.kind === 'lyric'}
      <p class="lyric">{@render runs(e.text)}</p>
    {:else if e.kind === 'speech'}
      {@render speech(e.speech)}
    {:else if e.kind === 'dual'}
      <div class="dual">{@render speech(e.left)}{@render speech(e.right)}</div>
    {:else if e.kind === 'section'}
      <p class="section" style:--depth={e.depth}>{e.text}</p>
    {:else if e.kind === 'synopsis'}
      <p class="synopsis">{e.text}</p>
    {:else}
      <hr class="pagebreak" aria-label={t('screenplay.pageBreak')} />
    {/if}
  {/each}
</article>

<style>
  .screenplay {
    max-width: 69ch;
    margin: 0 auto;
    padding: var(--space-2) 4ch; /* the scene numbers sit in the side padding */
    font-family: var(--screenplay);
    font-size: var(--text-md);
    line-height: 1.25;
    color: var(--text);
    overflow-wrap: break-word;
  }
  p,
  h3 {
    margin: 0;
  }
  .b { font-weight: 700; }
  .i { font-style: italic; }
  .u { text-decoration: underline; }
  .note {
    padding: 0 2px;
    border-radius: 3px;
    background: var(--surface-3);
    color: var(--text-muted);
  }
  .titlepage {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 1lh;
    padding-bottom: 2lh;
    margin-bottom: 2lh;
    border-bottom: 1px dashed var(--border);
    text-align: center;
  }
  .title {
    margin-top: 2lh;
    font-weight: 700;
    text-transform: uppercase;
  }
  .corner {
    align-self: stretch;
    margin-top: 2lh;
    display: flex;
    flex-direction: column;
    gap: 1lh;
    text-align: left;
  }
  .scene {
    position: relative;
    margin-top: 2lh;
    font-size: inherit;
    font-weight: 700;
    text-transform: uppercase;
  }
  .num {
    position: absolute;
    right: calc(100% + 2ch);
    font-weight: 400;
    color: var(--text-muted);
  }
  .num.end {
    right: auto;
    left: calc(100% + 2ch);
  }
  .action,
  .centered,
  .transition,
  .lyric,
  .speech,
  .dual {
    margin-top: 1lh;
  }
  .action {
    white-space: pre-wrap;
  }
  .centered {
    text-align: center;
  }
  .transition {
    text-align: right;
    text-transform: uppercase;
  }
  .lyric {
    font-style: italic;
  }
  .speech .character {
    margin-left: min(22ch, 36%);
    text-transform: uppercase;
  }
  .speech .dialogue,
  .speech .lyric {
    margin: 0 min(15ch, 12%) 0 min(10ch, 16%);
  }
  .speech .paren {
    margin: 0 min(19ch, 16%) 0 min(15ch, 25%);
  }
  .dual {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 2ch;
  }
  .dual .speech {
    margin-top: 0;
  }
  .dual .character {
    margin-left: min(8ch, 30%);
  }
  .dual .dialogue,
  .dual .lyric {
    margin: 0;
  }
  .dual .paren {
    margin: 0 0 0 min(3ch, 10%);
  }
  .section,
  .synopsis {
    margin-top: 1lh;
    font-family: var(--font);
    font-size: var(--text-sm);
    color: var(--text-faint);
  }
  .section {
    font-weight: 600;
    padding-left: calc((var(--depth) - 1) * var(--space-3));
  }
  .synopsis {
    font-style: italic;
  }
  .pagebreak {
    margin: 2lh 0 0;
    border: 0;
    border-top: 1px dashed var(--border);
  }
</style>
