<script lang="ts">
  import type { Approval, SessionView } from '../lib/api'
  import { answerOf, answersFor, pick, questionsOf } from '../lib/asks'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // A question the model asks (Approval.ask "question"): each question with
  // its options as buttons (one, or several where it allows), and Other
  // beside them to type an answer of one's own; a check marks each question
  // answered. Answer sends them all back; Skip declines.
  interface Props {
    session: SessionView
    approval: Approval
  }

  let { session, approval }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  const questions = $derived(questionsOf(approval.input))
  let picked = $state<Record<string, string[]>>({})
  let other = $state<Record<string, string>>({})
  let busy = $state(false)
  const answers = $derived(answersFor(questions, picked, other))

  async function reply(allow: boolean) {
    if (busy || (allow && !answers)) return
    busy = true
    try {
      await chat.backend.answerAsk(session.id, approval.requestId, allow, allow ? answers : null, '')
    } catch (e) {
      shell.toast(String(e), 'error')
    } finally {
      busy = false
    }
  }
</script>

<div class="card" role="alertdialog" aria-label={t('ask.title', names)}>
  <div class="head">
    <span class="icon"><Icon name="message-circle-question" size={14} /></span>
    <span class="title">{t('ask.title', names)}</span>
    <span class="hint">{t('approval.waiting', names)}</span>
  </div>
  <div class="questions">
    {#each questions as q, qi (q.question)}
      {@const done = !!answerOf(picked[q.question] ?? [], other[q.question] ?? '')}
      <fieldset class="q">
        <legend>
          {#if q.header}<span class="chip">{q.header}</span>{/if}
          <span class="text">{q.question}</span>
          {#if q.multiSelect}<span class="many">{t('ask.many')}</span>{/if}
          {#if done}<span class="done" aria-hidden="true"><Icon name="check" size={13} /></span>{/if}
        </legend>
        <div class="options" role="group">
          {#each q.options as o (o.label)}
            {@const on = (picked[q.question] ?? []).includes(o.label)}
            <button
              class="opt"
              class:on
              role={q.multiSelect ? 'checkbox' : 'radio'}
              aria-checked={on}
              disabled={busy}
              onclick={() => (picked[q.question] = pick(q, picked[q.question] ?? [], o.label))}
            >
              <span class="label">{o.label}</span>
              {#if o.description}<span class="desc">{o.description}</span>{/if}
            </button>
          {/each}
          <input
            class="input other"
            placeholder={t('ask.other')}
            aria-label={t('ask.otherFor', { n: qi + 1 })}
            bind:value={other[q.question]}
            disabled={busy}
            onkeydown={e => e.key === 'Enter' && answers && void reply(true)}
          />
        </div>
      </fieldset>
    {/each}
  </div>
  <div class="actions">
    <button class="btn primary small" onclick={() => reply(true)} disabled={busy || !answers}>
      {#if busy}<Icon name="loader" spin size={13} />{/if}{t('ask.answer')}
    </button>
    <button class="btn small skip" onclick={() => reply(false)} disabled={busy}>{t('ask.skip')}</button>
  </div>
</div>

<style>
  /* Compact: the small text size throughout, and options as tight boxes
     with Other beside them. Many questions scroll with the approval cards,
     which SessionPane caps. */
  .card {
    max-width: calc(var(--reading-width) + 2 * var(--space-6));
    margin: 0 auto var(--space-3);
    padding: var(--space-2) var(--space-3);
    border: 1px solid color-mix(in srgb, var(--accent) 40%, var(--border));
    border-radius: var(--radius-lg);
    background: color-mix(in srgb, var(--accent-soft) 60%, var(--surface));
    box-shadow: var(--shadow-md);
    font-size: var(--text-sm);
    line-height: 1.35;
  }
  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }
  .icon {
    display: inline-flex;
    color: var(--accent);
  }
  .title {
    font-weight: 620;
  }
  .hint {
    margin-left: auto;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .q {
    margin: var(--space-2) 0 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .q + .q {
    padding-top: var(--space-2);
    border-top: 1px solid color-mix(in srgb, var(--border) 70%, transparent);
  }
  legend {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: var(--space-1) var(--space-2);
    padding: 0;
    margin-bottom: var(--space-1);
  }
  .chip {
    padding: 0 5px;
    border-radius: var(--radius-sm);
    background: var(--surface-3);
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .text {
    font-weight: 580;
  }
  .many {
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .done {
    display: inline-flex;
    align-self: center;
    color: var(--success, var(--accent));
  }
  .options {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: var(--space-1);
  }
  .opt {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 1px;
    max-width: 300px;
    padding: 3px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .opt:hover {
    border-color: var(--border-strong);
  }
  .opt.on {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .opt .label {
    font-weight: 560;
  }
  .opt .desc {
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .other {
    flex: 1 1 160px;
    min-width: 140px;
    height: 28px;
    align-self: center;
    padding: 0 var(--space-2);
    font-size: var(--text-xs);
  }
  .actions {
    display: flex;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  .skip {
    margin-left: auto;
  }
</style>
