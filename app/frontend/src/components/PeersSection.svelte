<script lang="ts">
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { onMount } from 'svelte'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { parsePairLink } from '@goodegg/uncli-chat/lib/api'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import PeerList from './PeerList.svelte'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → Remote servers (decision 0031): pair this PC with another
  // UNCLI, as a phone pairs, to see its sessions in the sidebar. The link
  // comes from that PC's Settings → Remote access → Pair a device; Allow
  // is clicked there. On the phone, the servers its PC pairs with, whose
  // sessions the PC's window shows.
  const app = useApp()
  const shell = useShell()
  const here = $derived(atServer(app.backend))
  let link = $state('')
  let name = $state('')
  let waiting = $state<string | null>(null) // the server waiting for Allow
  let error = $state('')
  const parsed = $derived(parsePairLink(link))

  onMount(async () => {
    if (!here) void app.loadServers() // the window has them already
    try {
      name = await app.backend.thisPCName()
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  })

  async function pair() {
    if (!parsed) return
    error = ''
    waiting = new URL(parsed.base).hostname.split('.')[0] ?? parsed.base
    try {
      const p = await app.backend.addRemoteServer(link.trim(), name.trim())
      link = ''
      shell.toast(t(here ? 'peers.paired' : 'peers.pairedPC', { name: p.name }), 'success')
      await app.loadServers()
    } catch (e) {
      if (waiting) error = e instanceof Error ? e.message : String(e)
    } finally {
      waiting = null
    }
  }

  async function cancel() {
    waiting = null
    try {
      await app.backend.cancelAddRemoteServer()
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
  // Folded, what it says.
  const summary = $derived(app.servers.map(s => s.name).join(', ') || t('peers.summaryNone'))
</script>

<SettingsSection id="peers" title={t('peers.title')} {summary}>
  <p class="muted">{t(here ? 'peers.body' : 'peers.bodyPC')}</p>
  <div class="form">
    <label>
      {t('peers.link')}
      <input class="input" bind:value={link} placeholder="https://…ts.net:9871/m/#pair=…" aria-invalid={!!link.trim() && !parsed} disabled={!!waiting} />
    </label>
    <label>
      {t(here ? 'peers.name' : 'peers.namePC')}
      <input class="input" bind:value={name} disabled={!!waiting} />
    </label>
  </div>
  {#if link.trim() && !parsed}<p class="note danger">{t('peers.badLink')}</p>{/if}
  <div class="actions">
    {#if waiting}
      <p class="note wait" role="status"><Icon name="loader" spin size={14} />{t('peers.waiting', { name: waiting })}</p>
      <button class="btn small" onclick={cancel}>{t('common.cancel')}</button>
    {:else}
      <button class="btn" onclick={pair} disabled={!parsed || !name.trim()}><Icon name="server" size={14} />{t('peers.pair')}</button>
    {/if}
  </div>
  {#if error}<p class="note danger" role="alert">{error}</p>{/if}
  <PeerList />
</SettingsSection>

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .form {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: var(--space-3);
  }
  label {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: var(--text-sm);
  }
  .actions {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    margin-top: var(--space-3);
  }
  .note {
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .note.wait {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    font-size: var(--text-sm);
  }
  .note.danger {
    color: var(--danger);
  }
</style>
