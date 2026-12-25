<script lang="ts">
  import { onMount } from 'svelte'
  import { letInBy, type PairedDevice } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { relativeTime } from '@goodegg/uncli-chat/lib/format'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'

  const shell = useShell()

  // Settings → Remote access → Paired devices (decisions 0022, 0057): each
  // device with when it paired, which device let it in and when it was last
  // seen, and Revoke, which shuts it out at once, and the devices it let in
  // if asked. A phone's own row says so instead: it's forgotten above.
  // Empty, it says how to pair one.
  const app = useApp()
  let own = $state('') // this device, on a phone: only the first list says

  onMount(async () => {
    try {
      app.devices = await app.backend.pairedDevices()
      own = app.devices.find(d => d.this)?.id ?? ''
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  })

  async function revoke(d: PairedDevice) {
    const others = letInBy(app.devices, d.id).filter(x => x.id !== own)
    const option = others.length ? t('devices.revokeToo', { names: others.map(x => x.name).join(', ') }) : undefined
    const ok = await shell.confirm({ title: t('devices.revokeTitle', { name: d.name }), message: t('devices.revokeBody'), confirmLabel: t('devices.revoke'), danger: true, option })
    if (!ok) return
    const too = !!option && shell.optionOn
    try {
      await app.backend.revokeDevice(d.id, too)
      const gone = [d, ...(too ? others : [])].map(x => x.id)
      app.devices = app.devices.filter(x => !gone.includes(x.id))
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<h4>{t('devices.title')}</h4>
{#if app.devices.length === 0}
  <p class="empty">{t('devices.none')}</p>
{:else}
  <ul aria-label={t('devices.title')}>
    {#each app.devices as d (d.id)}
      <li>
        <Icon name="smartphone" size={16} />
        <div class="who">
          <strong>{d.name}</strong>
          <span>{t('devices.seen', { paired: new Date(d.paired).toLocaleDateString(), seen: relativeTime(Date.parse(d.lastSeen)) })}</span>
          {#if d.approvedName}<span>{t('devices.letInBy', { name: d.approvedName })}</span>{/if}
        </div>
        {#if d.id === own}
          <span class="own">{t('mobile.thisDevice')}</span>
        {:else}
          <button class="btn small" onclick={() => revoke(d)}>{t('devices.revoke')}</button>
        {/if}
      </li>
    {/each}
  </ul>
{/if}

<style>
  h4 {
    margin: var(--space-4) 0 var(--space-2);
    font-size: var(--text-sm);
  }
  .empty {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
    color: var(--text-muted);
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .who {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    font-size: var(--text-sm);
  }
  .who strong {
    color: var(--text);
    font-weight: 500;
  }
  .own {
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .who span {
    font-size: var(--text-xs);
  }
</style>
