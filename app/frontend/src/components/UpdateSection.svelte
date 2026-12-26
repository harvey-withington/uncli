<script lang="ts">
  import type { Preferences } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { wentBackText } from '../lib/update'
  import { relativeTime } from '@goodegg/uncli-chat/lib/format'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → Updates (decision 0025): the version this is, whether it
  // looks for newer releases by itself, Check now, and Update now when
  // there's one. A development build says it's updated another way. On the
  // phone it's the PC's version.

  interface Props {
    prefs: Preferences
    savePrefs: (next: Preferences) => Promise<boolean>
  }

  let { prefs, savePrefs }: Props = $props()
  const app = useApp()
  const u = $derived(app.update)
  const busy = $derived(u?.state === 'checking' || u?.state === 'downloading' || u?.state === 'installing')
  const wentBack = $derived(busy ? '' : wentBackText(u))
  const line = $derived.by(() => {
    if (!u) return ''
    if (u.dev) return t('update.devBuild')
    switch (u.state) {
      case 'checking': return t('update.checking')
      case 'downloading': return t('update.downloading', { version: u.latest?.version ?? '', percent: u.percent ?? 0 })
      case 'installing': return t('update.installing', { version: u.latest?.version ?? '' })
      case 'error': if (!u.blocked) return t('update.failed', { error: u.error ?? '' })
    }
    if (u.available && u.blocked) return t('update.blocked', { version: u.latest?.version ?? '', why: u.blocked })
    if (u.available) return t('update.available', { version: u.latest?.version ?? '' })
    if (u.checkedAt) return t('update.upToDate', { when: relativeTime(u.checkedAt) })
    return t('update.notChecked')
  })
  // Folded, what it says.
  const summary = $derived(wentBack || line)
</script>

<SettingsSection id="updates" title={t('update.title')} {summary} warn={!!wentBack || !!u?.available || u?.state === 'error'}>
  <p class="muted">{u && !u.dev ? t(atServer(app.backend) ? 'update.version' : 'update.versionRemote', { version: u.current }) : t('update.body')}</p>
  <label class="check">
    <input
      type="checkbox"
      checked={(prefs.updateCheck ?? 'auto') === 'auto'}
      disabled={!u || u.dev}
      onchange={e => savePrefs({ ...prefs, updateCheck: e.currentTarget.checked ? 'auto' : 'off' })}
    />{t('update.auto')}
  </label>
  {#if wentBack}
    <p class="line err" role="status"><Icon name="triangle-alert" size={13} /><span>{wentBack}</span></p>
  {/if}
  {#if line}
    <p class="line" class:err={u?.state === 'error' || (u?.available && !!u.blocked)} role="status">
      {#if busy}<Icon name="loader" spin size={13} />{/if}<span>{line}</span>
    </p>
  {/if}
  <div class="acts">
    <button class="btn small" onclick={() => app.checkForUpdates()} disabled={!u || u.dev || busy}>{t('update.checkNow')}</button>
    {#if u?.available && !busy && u.blocked}
      {#if u.latest?.url}
        <button class="btn primary small" onclick={() => app.backend.openURL(u.latest?.url ?? '')}>{t('update.download')}</button>
      {/if}
    {:else if u?.available && !busy}
      <button class="btn primary small" onclick={() => app.installUpdate()}>{t('update.now')}</button>
      {#if u.latest?.url}
        <button class="btn ghost small" onclick={() => app.backend.openURL(u.latest?.url ?? '')}>{t('update.whatsNew')}</button>
      {/if}
    {/if}
  </div>
</SettingsSection>

<style>
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
  }
  .line {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-3) 0 0;
    font-size: var(--text-sm);
  }
  .line span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .line.err {
    color: var(--danger);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: var(--space-3);
  }
</style>
