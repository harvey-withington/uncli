<script lang="ts">
  import { onMount } from 'svelte'
  import type { UnlockAsk, Unlocking } from '@goodegg/uncli-chat/lib/api'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { answerUnlock, unlockEnv, type UnlockEnv } from './unlock'

  // "Unlock to go on" (decision 0057): the PC takes a change to who can
  // reach it, or to which plugins run, only from an unlocked phone. The
  // button brings up the phone's own fingerprint, face or PIN screen; a
  // browser shows that only straight after a tap, so the PC's challenge is
  // fetched before it. The first time, it also sets that up.

  interface Props {
    unlocking: Unlocking
    onunlocked: () => void
    oncancel: () => void
    env?: UnlockEnv | null // the browser's abilities (tests pass their own)
  }

  let { unlocking, onunlocked, oncancel, env = unlockEnv() }: Props = $props()
  let ask = $state<UnlockAsk | null>(null)
  let able = $state(true)
  let busy = $state(true)
  let problem = $state('')

  async function prepare() {
    busy = true
    try {
      able = !!env && (await env.available())
      if (able) ask = await unlocking.start()
    } catch (e) {
      ask = null
      problem = e instanceof Error ? e.message : String(e)
    } finally {
      busy = false
    }
  }
  onMount(prepare)

  async function unlock() {
    if (!env || busy) return
    if (!ask) {
      problem = ''
      return prepare()
    }
    busy = true
    problem = ''
    try {
      await unlocking.finish(await answerUnlock(ask, env))
      onunlocked()
    } catch (e) {
      problem = e instanceof DOMException ? t('unlock.refused') : e instanceof Error ? e.message : String(e)
      await prepare() // a challenge works once
    }
  }
</script>

<Modal title={t('unlock.title')} width={400} onclose={oncancel}>
  {#if !able}
    <p class="problem" role="alert"><Icon name="triangle-alert" size={16} /><span>{t('unlock.unable')}</span></p>
  {:else}
    <p>{t('unlock.body')}</p>
    {#if ask && !ask.credential}<p class="note">{t('unlock.first')}</p>{/if}
    {#if problem}<p class="problem" role="alert"><Icon name="triangle-alert" size={16} /><span>{problem}</span></p>{/if}
  {/if}
  {#snippet footer()}
    <button class="btn" onclick={oncancel}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={unlock} disabled={busy || !able} data-autofocus>
      <Icon name={busy ? 'loader' : 'shield-check'} spin={busy} size={16} />{t('unlock.go')}
    </button>
  {/snippet}
</Modal>

<style>
  p {
    margin: 0;
    color: var(--text-muted);
  }
  p + p {
    margin-top: var(--space-3);
  }
  .note {
    font-size: var(--text-sm);
  }
  .problem {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    color: var(--danger);
    font-size: var(--text-sm);
  }
  .btn {
    min-height: 44px;
  }
</style>
