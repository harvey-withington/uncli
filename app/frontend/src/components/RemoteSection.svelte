<script lang="ts">
  import { onMount } from 'svelte'
  import type { IconColour, Preferences } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { remoteLine, validPort } from '@goodegg/uncli-chat/lib/remote'
  import CopyButton from '@goodegg/uncli-chat/components/CopyButton.svelte'
  import DeviceList from './DeviceList.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import PairDialog from './PairDialog.svelte'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import SettingsSection from './SettingsSection.svelte'

  const shell = useShell()

  // Settings → Remote access (decision 0021): serve this PC's sessions to
  // paired devices over Tailscale. The switch, the port, and the state: the
  // address to open, or why there isn't one. A paired phone has it too
  // (0057): it can turn it off, after being told that cuts it off as well;
  // the port stays at the PC, since the phone would lose the address.
  interface Props {
    savePrefs: (next: Preferences) => void
  }

  let { savePrefs }: Props = $props()
  const app = useApp()
  const prefs = $derived(app.boot?.preferences)
  const COLOURS: Exclude<IconColour, ''>[] = ['blue', 'red', 'green', 'purple', 'orange', 'teal', 'pink', 'slate']
  const here = $derived(atServer(app.backend))
  const status = $derived(app.remote)
  const line = $derived(status ? remoteLine(status) : null)
  let port = $state('')
  let busy = $state(false)
  let pairing = $state(false)
  const canPair = $derived(status?.state === 'on')
  const portNumber = $derived(validPort(port))

  onMount(async () => {
    try {
      app.remote = await app.backend.remoteStatus()
      port = String(app.remote.port)
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  })

  // apply turns serving on or off. Turning on needs a valid port; turning
  // off never waits on one, keeping the port it had.
  async function apply(on: boolean, box?: HTMLInputElement) {
    const p = on ? portNumber : (portNumber ?? status?.port)
    if (!p) return
    if (!here && !(await shell.confirm({ title: t('remote.offTitle'), message: t('remote.offBody'), confirmLabel: t('remote.off'), danger: true }))) {
      if (box) box.checked = !!status?.enabled
      return
    }
    busy = true
    try {
      app.remote = await app.backend.setRemoteAccess(on, p)
    } catch (e) {
      shell.toast(String(e), 'error')
      if (box) box.checked = !!status?.enabled
    } finally {
      busy = false
    }
  }
  // Folded, what it says.
  const summary = $derived(!status || !line ? '' : status.state === 'on' ? t('settings.on') : status.state === 'off' ? t('settings.off') : t(line.key, line.params))
</script>

<SettingsSection id="remote" title={t('remote.title')} {summary} warn={line?.tone === 'warn' || line?.tone === 'danger'}>
  <p class="muted">{t('remote.body')}</p>
  <div class="row">
    <label class="check">
      <input type="checkbox" checked={!!status?.enabled} disabled={!status || busy || (!portNumber && !status.enabled)} onchange={e => apply(e.currentTarget.checked, e.currentTarget)} />
      {t('remote.enable')}
    </label>
    <label class="port">
      {t('remote.port')}
      <input class="input" inputmode="numeric" bind:value={port} aria-invalid={!portNumber} disabled={busy || !here} title={here ? undefined : t('remote.portAtPC')} />
    </label>
    {#if status?.enabled && portNumber && portNumber !== status.port}
      <button class="btn small" onclick={() => apply(true)} disabled={busy}>{t('remote.applyPort')}</button>
    {/if}
  </div>
  {#if !here}<p class="note">{t('remote.portAtPC')}</p>{/if}
  {#if !portNumber}<p class="note danger">{t('remote.badPort')}</p>{/if}
  {#if status && line}
    <p class="state {line.tone}" role="status">
      {#if busy}<Icon name="loader" spin size={14} />{:else}<span class="dot" aria-hidden="true"></span>{/if}
      <span>{t(line.key, line.params)}</span>
    </p>
    {#if status.url}
      <div class="address">
        <code>{status.url}</code>
        <CopyButton text={status.url} label={t('remote.copyAddress')} />
      </div>
    {/if}
    {#if status.loopback && here}<p class="note">{t('remote.loopback', { loopback: status.loopback })}</p>{/if}
  {/if}
  <div class="pair">
    <button class="btn" onclick={() => (pairing = true)} disabled={!canPair}><Icon name="qr-code" size={14} />{t('pair.start')}</button>
    {#if !canPair}<span class="note">{t('pair.needsOn')}</span>{/if}
  </div>
  {#if prefs}
    <label class="colour">
      <span>{t('remote.iconColour')}</span>
      <select class="select" value={prefs.iconColour ?? ''} aria-describedby="remote-icon-hint" onchange={e => savePrefs({ ...prefs, iconColour: e.currentTarget.value as IconColour })}>
        <option value="">{t('remote.iconColour.auto')}</option>
        {#each COLOURS as c (c)}
          <option value={c}>{t(`remote.iconColour.${c}`)}</option>
        {/each}
      </select>
    </label>
    <p class="note" id="remote-icon-hint">{t('remote.iconColourHint')}</p>
  {/if}
  <DeviceList />
</SettingsSection>
{#if pairing}<PairDialog onclose={() => (pairing = false)} />{/if}

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-3);
  }
  .check,
  .port {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
  }
  .port .input {
    width: 10ch; /* five digits and the field's padding */
  }
  .state {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    margin: var(--space-3) 0 0;
    font-size: var(--text-sm);
  }
  .dot {
    flex: none;
    width: 8px;
    height: 8px;
    margin-top: 0.45em;
    border-radius: 50%;
    background: var(--text-faint);
  }
  .state.ok .dot {
    background: var(--success);
  }
  .state.warn .dot {
    background: var(--warning);
  }
  .state.danger .dot {
    background: var(--danger);
  }
  .address {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-top: var(--space-2);
  }
  .address code {
    font-size: var(--text-sm);
    user-select: all;
  }
  .note {
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .pair {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-3);
    margin-top: var(--space-4);
  }
  .colour {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-3);
    margin-top: var(--space-4);
    font-size: var(--text-sm);
  }
  .pair .note {
    margin: 0;
  }
  .note.danger {
    color: var(--danger);
  }
</style>
