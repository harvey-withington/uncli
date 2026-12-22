<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // Lines under the session's folder: what runs in the background, and a
  // CLI that stopped. The prompt level and Unattended aren't repeated here:
  // their toolbar buttons say what they do, and SessionHeader marks the
  // risky ones where the toolbar is folded away.
  interface Props {
    session: SessionView
  }

  let { session }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  // Sub-agents or shells still running after the turn that started them;
  // when one finishes, the CLI carries on by itself on a page of its own.
  // More than one are listed, each by what it's doing.
  const background = $derived(session.background ?? [])
  const backgroundLine = $derived(
    background.length === 1
      ? t('background.one', { ...names, what: background[0]?.description || t('background.task') })
      : t('background.many', { ...names, n: background.length }),
  )
  const lines = $derived(
    [
      background.length > 0 && { icon: 'loader', text: backgroundLine, tone: 'info', spin: true },
      // The CLI stopped (it exited, or its container was rebuilt): nothing is
      // lost, and the next message starts it again.
      session.state === 'exited' && !session.archived && { icon: 'play', text: t('session.stoppedHint', names), tone: 'muted' },
    ].filter(l => !!l),
  )
</script>

{#each lines as l (l.icon)}
  <p class="status {l.tone}" role="status"><Icon name={l.icon} size={14} spin={'spin' in l && !!l.spin} />{l.text}</p>
  {#if l.icon === 'loader' && background.length > 1}
    <ul class="tasks">
      {#each background as task (task.id)}<li>{task.description || t('background.task')}</li>{/each}
    </ul>
  {/if}
{/each}

<style>
  .status {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    font-size: var(--text-xs);
  }
  /* Several tasks: each by what it's doing, under the line. */
  .tasks {
    margin: 0;
    padding-left: calc(14px + var(--space-2) + var(--space-3));
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .muted {
    color: var(--text-muted);
  }
  .info {
    color: var(--accent);
  }
  .warn {
    color: var(--warning);
  }
</style>
