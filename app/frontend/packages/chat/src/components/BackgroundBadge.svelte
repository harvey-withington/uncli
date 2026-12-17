<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // "In the background", spinning, beside a session's activity badge when
  // the CLI has nothing running in the foreground but a task it started
  // (a sub-agent, a shell) is still at work: it carries on when that ends.
  // Shown where the longer status line isn't (the session list, a
  // collapsed header).
  interface Props {
    session: SessionView
  }

  let { session }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
</script>

{#if !session.busy && (session.background?.length ?? 0) > 0}
  <span class="bg" title={t('background.hint', names)}><Icon name="loader" spin size={11} />{t('background.short')}</span>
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
