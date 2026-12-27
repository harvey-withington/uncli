<script lang="ts">
  import type { Approval, SessionView } from '../lib/api'
  import { planOf } from '../lib/asks'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import AnswerBlocks from './AnswerBlocks.svelte'
  import Icon from './Icon.svelte'
  import RequestCard from './RequestCard.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // A plan the model wants approved before it acts (Approval.ask "plan"):
  // the plan as formatted text, then Approve to let it go ahead, or Keep
  // planning with a note on what to change, which it plans again from.
  interface Props {
    session: SessionView
    approval: Approval
  }

  let { session, approval }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  const plan = $derived(planOf(approval.input))
  let note = $state('')
  let busy = $state(false)

  async function reply(allow: boolean) {
    if (busy) return
    busy = true
    try {
      await chat.backend.answerAsk(session.id, approval.requestId, allow, null, allow ? '' : note)
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      busy = false
    }
  }
</script>

<RequestCard icon="list-checks" title={t('plan.title', names)} hint={t('approval.waiting', names)} tone="accent">
  {#if plan}
    <div class="plan"><AnswerBlocks markdown={plan} /></div>
  {:else}
    <p class="none">{t('plan.none', names)}</p>
  {/if}
  <textarea class="input note" rows="2" placeholder={t('plan.notePlaceholder')} aria-label={t('plan.note')} bind:value={note} disabled={busy}></textarea>
  <div class="actions">
    <button class="btn primary small" onclick={() => reply(true)} disabled={busy}>
      {#if busy}<Icon name="loader" spin size={13} />{/if}{t('plan.approve')}
    </button>
    <button class="btn small" onclick={() => reply(false)} disabled={busy}>{t('plan.keep')}</button>
  </div>
</RequestCard>

<style>
  .plan {
    max-height: 320px;
    overflow: auto;
    margin: var(--space-2) 0;
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    font-size: var(--text-sm);
  }
  /* A plan's headings are its sections, not the page's: smaller here. */
  .plan :global(h1) {
    font-size: var(--text-lg);
  }
  .plan :global(h2),
  .plan :global(h3) {
    font-size: var(--text-md);
  }
  .none {
    margin: var(--space-2) 0;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .note {
    width: 100%;
    height: auto;
    min-height: 44px;
    resize: vertical;
    padding: var(--space-1) var(--space-2);
  }
  .actions {
    display: flex;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
</style>
