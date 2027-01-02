<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { loadDeviceName, pairCodeFromHash, saveDeviceName } from '../mobile/pairing'
  import type { NativeHost, PhonePC } from './host'

  // Pairing with a PC in the Android app: scan its QR code, or paste the
  // link, then wait for Allow there.

  interface Props {
    host: NativeHost
    onadded: (pc: PhonePC) => void
  }

  let { host, onadded }: Props = $props()
  let link = $state('')
  let device = $state(loadDeviceName())
  let waiting = $state('') // the PC asked, by the first part of its address
  let problem = $state('')
  const target = $derived(parse(link))

  function parse(text: string): URL | null {
    try {
      const u = new URL(text.trim())
      return u.protocol === 'https:' && pairCodeFromHash(u.hash) ? u : null
    } catch {
      return null
    }
  }

  onMount(async () => {
    if (!device) device = await host.deviceName()
  })
  onDestroy(() => {
    if (waiting) void host.cancelPair()
  })

  async function pair() {
    if (!target || !device.trim() || waiting) return
    problem = ''
    waiting = target.hostname.split('.')[0]!.toUpperCase()
    saveDeviceName(device.trim())
    try {
      const pc = await host.pair(link.trim(), device.trim())
      waiting = ''
      onadded(pc)
    } catch (e) {
      waiting = ''
      problem = e instanceof Error ? e.message : String(e)
    }
  }

  async function scan() {
    problem = ''
    try {
      const text = await host.scan()
      if (!text) return
      link = text
      if (target) await pair()
      else problem = t('peers.badLink')
    } catch (e) {
      problem = e instanceof Error ? e.message : String(e)
    }
  }
</script>

<div class="add">
  <ol>
    <li>{t('pcs.step1')}</li>
    <li>{t('pcs.step2')}</li>
    <li>{t('pcs.step3')}</li>
  </ol>
  <label class="field">
    <span>{t('pcs.device')}</span>
    <input class="input" bind:value={device} maxlength="40" autocomplete="off" disabled={!!waiting} />
  </label>
  {#if waiting}
    <p class="line" role="status"><Icon name="loader" spin size={18} />{t('pcs.waiting', { name: waiting })}</p>
  {:else}
    <button class="btn primary big" onclick={scan} disabled={!device.trim()}>{t('pcs.scan')}</button>
    <form onsubmit={e => { e.preventDefault(); void pair() }}>
      <label class="field">
        <span>{t('pcs.link')}</span>
        <input class="input" bind:value={link} autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="https://…/m/#pair=…" aria-invalid={!!link.trim() && !target} />
      </label>
      <button class="btn big" type="submit" disabled={!target || !device.trim()}>{t('pcs.pair')}</button>
    </form>
  {/if}
  {#if problem}<p class="line bad" role="alert"><Icon name="triangle-alert" size={16} />{problem}</p>{/if}
</div>

<style>
  .add,
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  ol {
    margin: 0;
    padding-left: var(--space-5);
    color: var(--text-muted);
  }
  li + li {
    margin-top: var(--space-2);
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: var(--text-sm);
  }
  .field .input {
    min-height: 44px;
    font-size: 16px; /* no zoom on focus */
  }
  .big {
    min-height: 44px;
    justify-content: center;
  }
  .line {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    margin: 0;
  }
  .bad {
    color: var(--danger);
  }
</style>
