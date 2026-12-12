<script lang="ts">
  import { t } from '../lib/i18n.svelte'
  import CodeBlock from './CodeBlock.svelte'
  import Icon from './Icon.svelte'
  import Screenplay from './Screenplay.svelte'

  // A fountain code block in an answer or a Markdown document, laid out as
  // a screenplay; Fountain shows its source instead.
  interface Props {
    code: string
    streaming?: boolean
  }
  let { code, streaming = false }: Props = $props()
  let source = $state(false)
</script>

<div class="block">
  {#if source}
    <CodeBlock {code} lang="fountain" {streaming} />
  {:else}
    <div class="page"><Screenplay text={code} /></div>
  {/if}
  <button class="btn ghost small toggle" onclick={() => (source = !source)} aria-pressed={source}>
    <Icon name={source ? 'clapperboard' : 'code'} size={13} />{source ? t('screenplay.title') : t('screenplay.source')}
  </button>
</div>

<style>
  .block {
    margin: 0 0 var(--space-4);
  }
  .page {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .toggle {
    margin-top: var(--space-1);
    color: var(--text-muted);
  }
</style>
