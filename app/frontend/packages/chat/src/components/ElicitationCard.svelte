<script lang="ts">
  import type { Elicitation, ElicitAnswer, ElicitValue, SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { contentOf, draftOf, hostOf, problem } from '../lib/elicit'
  import { t } from '../lib/i18n.svelte'
  import ElicitInput from './ElicitInput.svelte'
  import Icon from './Icon.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // An MCP server asking the user for something while its tool runs
  // (decision 0043). A form: its fields (text, number, yes/no, choices) and
  // Send, off until the form would pass, and Decline. A link: its site
  // plainly, the whole address under it, and Open link (which is the
  // user's yes) or Decline; once opened, it waits for the user to finish
  // there (elicitation.waiting), asking nothing, with Open link again. What
  // UNCLI can't show says why, with Decline only. The × dismisses it
  // (cancel). The CLI's tool waits until it's answered.
  interface Props {
    session: SessionView
    elicitation: Elicitation
  }

  let { session, elicitation: e }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  // svelte-ignore state_referenced_locally
  let draft = $state(draftOf(e.fields))
  const blocked = $derived(problem(e.fields, draft))
  let busy = $state(false)

  async function reply(answer: ElicitAnswer, content: Record<string, ElicitValue> | null) {
    if (busy) return
    busy = true
    try {
      await chat.backend.answerElicitation(session.id, e.requestId, answer, content)
    } catch (err) {
      shell.toast(String(err), 'error')
    } finally {
      busy = false
    }
  }
  function send(ev: SubmitEvent) {
    ev.preventDefault()
    if (!blocked) void reply('accept', contentOf(e.fields, draft))
  }
  function visit() {
    const url = e.url ?? ''
    if (!chat.openLink?.(url)) void chat.backend.openURL(url)
  }
  function open() {
    visit()
    void reply('accept', null)
  }
</script>

<div class="card" class:waiting={e.waiting} role={e.waiting ? 'status' : 'alertdialog'} aria-label={t('elicit.title', { server: e.server })}>
  <form onsubmit={send}>
    <div class="head">
      <span class="icon"><Icon name={e.mode === 'url' ? 'external-link' : 'plug'} size={14} /></span>
      <span class="title">{t('elicit.title', { server: e.server })}</span>
      {#if e.waiting}
        <span class="hint"><Icon name="loader" spin size={12} />{t('elicit.finishing', { site: hostOf(e.url ?? '') })}</span>
      {:else}
        <span class="hint">{t('approval.waiting', names)}</span>
        <button type="button" class="dismiss" aria-label={t('elicit.dismiss')} title={t('elicit.dismiss')} onclick={() => reply('cancel', null)} disabled={busy}><Icon name="x" size={14} /></button>
      {/if}
    </div>
    {#if e.message}<p class="message">{e.message}</p>{/if}
    {#if e.unreadable}
      <p class="unreadable"><Icon name="triangle-alert" size={13} /><span>{t('elicit.unreadable', { why: e.unreadable })}</span></p>
    {:else if e.mode === 'url' && e.url}
      <div class="link">
        <span class="site">{hostOf(e.url)}</span>
        <code class="url">{e.url}</code>
      </div>
    {:else}
      <div class="fields">
        {#each e.fields as f (f.name)}
          <ElicitInput field={f} bind:value={draft[f.name]} disabled={busy} />
        {/each}
      </div>
    {/if}
    <div class="actions">
      {#if e.waiting}
        <button type="button" class="btn small" onclick={visit}><Icon name="external-link" size={13} />{t('elicit.openAgain')}</button>
      {:else if !e.unreadable && e.mode === 'url'}
        <button type="button" class="btn primary small" onclick={open} disabled={busy}><Icon name="external-link" size={13} />{t('elicit.open')}</button>
      {:else if !e.unreadable}
        <button type="submit" class="btn primary small" disabled={busy || !!blocked}>
          {#if busy}<Icon name="loader" spin size={13} />{/if}{t('elicit.send')}
        </button>
      {/if}
      {#if !e.waiting}
        <button type="button" class="btn small decline" onclick={() => reply('decline', null)} disabled={busy}>{t('elicit.decline')}</button>
      {/if}
    </div>
  </form>
</div>

<style>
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
    display: inline-flex;
    align-items: center;
    gap: 5px;
    margin-left: auto;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .dismiss {
    display: inline-grid;
    place-items: center;
    width: 22px;
    height: 22px;
    padding: 0;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-muted);
    cursor: pointer;
  }
  .dismiss:hover {
    background: var(--surface-3);
    color: var(--text);
  }
  /* Opened: the user is on the site, nothing asked here. */
  .card.waiting {
    border-color: var(--border);
    background: var(--surface);
    box-shadow: none;
  }
  .message {
    margin: var(--space-2) 0 0;
    white-space: pre-line;
  }
  .unreadable {
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    margin: var(--space-2) 0 0;
    color: var(--text-muted);
  }
  .unreadable :global(svg) {
    flex: none;
    position: relative;
    top: 2px;
    color: var(--warning);
  }
  .link {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: var(--space-2);
    min-width: 0;
  }
  .site {
    font-weight: 620;
  }
  .url {
    font-family: var(--mono);
    font-size: var(--text-xs);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .fields {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  .actions {
    display: flex;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  .decline {
    margin-left: auto;
  }
</style>
