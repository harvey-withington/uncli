<script lang="ts">
  import { questionParts } from '../lib/pastedtext'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // A question as typed, each pasted block (lib/pastedtext) as a "Pasted
  // text" placeholder that opens to show it, so a log doesn't fill the page.
  interface Props {
    text: string
  }

  let { text }: Props = $props()
  const parts = $derived(questionParts(text))
  let open = $state<Record<number, boolean>>({})
</script>

{#each parts as p, i (i)}
  {#if 'paste' in p}
    <span class="paste">
      <button class="chip" aria-expanded={!!open[i]} onclick={() => (open[i] = !open[i])} title={open[i] ? t('paste.hide') : t('paste.show')}>
        <Icon name="file-text" size={13} />{p.lines === 1 ? t('paste.placeholderOne') : t('paste.placeholder', { n: p.lines })}
        <Icon name={open[i] ? 'chevron-up' : 'chevron-down'} size={12} />
      </button>
      {#if open[i]}<pre class="body">{p.paste}</pre>{/if}
    </span>
  {:else}{p.text}{/if}
{/each}

<style>
  .paste {
    display: inline;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0 2px;
    padding: 1px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-muted);
    font: inherit;
    font-size: var(--text-sm);
    font-weight: 500;
    letter-spacing: normal;
    vertical-align: baseline;
    cursor: pointer;
  }
  .chip:hover {
    border-color: var(--border-strong);
    color: var(--text);
  }
  .body {
    display: block;
    max-height: 40vh;
    overflow: auto;
    margin: var(--space-1) 0;
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    font-family: var(--mono);
    font-size: var(--text-xs);
    font-weight: 400;
    line-height: 1.45;
    letter-spacing: normal;
    white-space: pre;
  }
</style>
