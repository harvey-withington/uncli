<script lang="ts">
  import { minuteNow } from '../lib/clock.svelte'
  import { fullStamp, stamp } from '../lib/format'
  import { t } from '../lib/i18n.svelte'

  // When a session's last message was sent: short ("14:32", "Tue 14:32",
  // "12 Dec"), in full on hover. Nothing for a session with no message yet.
  // It moves on as the day does (lib/clock).
  interface Props {
    at?: number
  }

  let { at }: Props = $props()
  const short = $derived(at ? stamp(at, minuteNow()) : '')
</script>

{#if at}
  <time class="stamp" datetime={new Date(at).toISOString()} title={t('session.lastMessage', { when: fullStamp(at) })}>{short}</time>
{/if}

<style>
  .stamp {
    flex: none;
    font-size: var(--text-xs);
    color: var(--text-faint);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
</style>
