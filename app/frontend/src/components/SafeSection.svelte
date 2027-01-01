<script lang="ts">
  import type { Preferences, Scope, UnknownCommands } from '@goodegg/uncli-chat/lib/api'
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import CommandCheck from './CommandCheck.svelte'
  import SafeList from './SafeList.svelte'
  import SessionTypeAllowlist from './SessionTypeAllowlist.svelte'
  import SettingsSection from './SettingsSection.svelte'

  // Settings → "Safe and unsafe": the safe list for the current session's
  // project, filtered by scope or showing the session type's built-in list,
  // "Check a command", and what "Prompt when unsafe" does with what UNCLI
  // can't place. The header's shield opens Settings here. With no session
  // open (the phone's Settings, from its list), one is chosen here, starting
  // with the latest.
  interface Props {
    savePrefs: (next: Preferences) => void
  }

  let { savePrefs }: Props = $props()
  const app = useApp()
  let picked = $state('')
  const choices = $derived(app.activeSessions)
  const session = $derived(app.current ?? choices.find(s => s.id === picked) ?? choices[0])
  // Plain values, so a session update (its state, say) doesn't reload the list.
  const sessionId = $derived(session?.id ?? '')
  const workdir = $derived(session?.workdir ?? '')
  const profileId = $derived(session?.profileId ?? '')
  const prefs = $derived(app.boot?.preferences)
  const typeLabel = $derived(app.boot?.profiles.find(p => p.id === profileId)?.label ?? '')
  const unknownModes: UnknownCommands[] = ['model', 'inside', 'ask']
  type Filter = 'any' | Scope | 'builtin'
  const FILTERS: Filter[] = ['any', 'project', 'all', 'builtin']
  let filter = $state<Filter>('any')
  // Folded, what it says.
  const summary = $derived(t(`safe.unknown.${prefs?.unknownCommands ?? 'model'}`))
</script>

<SettingsSection id="safe" title={t('safe.title')} {summary}>
  {#if !app.current && choices.length}
    <label class="pick">
      <span>{t('safe.session')}</span>
      <select class="select wide" value={sessionId} onchange={e => (picked = e.currentTarget.value)}>
        {#each choices as s (s.id)}
          <option value={s.id}>{s.title}</option>
        {/each}
      </select>
    </label>
  {/if}
  {#if sessionId}
    <p class="muted">{t('safe.body', { folder: workdir })}</p>
    <div class="filters" role="radiogroup" aria-label={t('safe.filter')}>
      {#each FILTERS as f (f)}
        <button class="chip" class:on={filter === f} role="radio" aria-checked={filter === f} onclick={() => (filter = f)}>{t(`safe.filter.${f}`)}</button>
      {/each}
    </div>
    {#if filter !== 'builtin'}
      <SafeList {sessionId} {filter} />
    {/if}
    {#if filter === 'builtin' || filter === 'any'}
      <SessionTypeAllowlist {sessionId} {typeLabel} />
    {/if}
    <CommandCheck {sessionId} />
  {:else}
    <p class="muted">{t('safe.noSession')}</p>
  {/if}
  {#if prefs}
    <h4>{t('settings.unknown')}</h4>
    <p class="muted">{t('settings.unknown.hint')}</p>
    <select id="unknown-commands" class="select wide" aria-label={t('settings.unknown')} value={prefs.unknownCommands ?? 'model'} onchange={e => savePrefs({ ...prefs, unknownCommands: e.currentTarget.value as UnknownCommands })}>
      {#each unknownModes as m (m)}
        <option value={m}>{t(`settings.unknown.${m}`)}</option>
      {/each}
    </select>
    <label class="check">
      <input
        type="checkbox"
        checked={!!prefs.neverAllowsWaiting}
        aria-describedby="settings-never-hint"
        onchange={e => savePrefs({ ...prefs, neverAllowsWaiting: e.currentTarget.checked })}
      />{t('settings.neverAllowsWaiting')}
    </label>
    <p class="muted" id="settings-never-hint">{t('settings.neverAllowsWaitingHint')}</p>
  {/if}
</SettingsSection>

<style>
  h4 {
    margin: var(--space-4) 0 var(--space-1);
    font-size: var(--text-sm);
  }
  .muted {
    margin: 0 0 var(--space-3);
    font-size: var(--text-sm);
    color: var(--text-muted);
    overflow-wrap: anywhere;
  }
  .pick {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin-bottom: var(--space-3);
    font-size: var(--text-sm);
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-bottom: var(--space-2);
  }
  .chip {
    height: 24px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--text-muted);
    font: inherit;
    font-size: var(--text-xs);
    cursor: pointer;
  }
  .chip:hover {
    color: var(--text);
  }
  .chip.on {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
  }
  .check {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-4) 0 var(--space-1);
    font-size: var(--text-sm);
  }
  .wide {
    width: 100%;
  }
</style>
