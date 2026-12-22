<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // "In the background", spinning, beside a session's activity badge when
  // the CLI has nothing running in the foreground but a task it started
  // (a sub-agent, a shell) is still at work: it carries on when that ends.
  // Shown where the longer status line isn't (the session list, a
  // collapsed header). Several say how many; the hint lists them.
  interface Props {
    session: SessionView
  }

  let { session }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  const tasks = $derived(session.background ?? [])
  // The hint names what each task is doing, a line apiece.
  const hint = $derived([tasks.length > 1 ? t('background.many', { ...names, n: tasks.length }) : t('background.hint', names), ...tasks.map(x => `• ${x.description || t('background.task')}`)].join('\n'))
</script>

{#if !session.busy && tasks.length > 0}
  <span class="bg" title={hint}><Icon name="loader" spin size={11} />{tasks.length > 1 ? t('background.shortMany', { n: tasks.length }) : t('background.short')}</span>
{/if}

<style>
  .bg {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--accent);
    white-space: nowrap;
  }
</style>
