<script lang="ts">
  import Icon from './Icon.svelte'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'

  // In place of the page while the session shown hasn't its pages yet: that
  // they're loading (a long session's take a while, on a phone more so, and
  // the empty state would look like the session was gone), or why they
  // couldn't be fetched, with Try again. Nothing once they're there.

  interface Props {
    sessionId: string
  }

  let { sessionId }: Props = $props()
  const chat = useChat()
  const error = $derived(chat.loadError?.sessionId === sessionId ? chat.loadError.message : '')
</script>

{#if error}
  <div class="status" role="alert">
    <p>{t('session.pagesFailed', { error })}</p>
    <button class="btn small" onclick={() => chat.loadPages(sessionId)}>{t('session.pagesRetry')}</button>
  </div>
{:else if !chat.currentLoaded}
  <p class="status loading" role="status" aria-busy="true"><Icon name="loader" spin size={18} />{t('session.pagesLoading')}</p>
{/if}

<style>
  .status {
    max-width: 420px;
    margin: 18vh auto 0;
    padding: 0 var(--space-5);
    text-align: center;
    color: var(--text-muted);
  }
  .loading {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
  }
  .btn {
    margin-top: var(--space-3);
  }
</style>
