<script lang="ts">
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { atServer, onlyAtServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import { setTheme, theme, type Theme } from '../lib/theme.svelte'
  import { enterSetting, setEnterSetting, type EnterSetting } from '@goodegg/uncli-chat/lib/enterkey.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'

  // Settings → General → Appearance: the theme (the sidebar's toggle cycles
  // the same setting), what Enter does in the message box (for this
  // viewer), and the theme file, which restyles UNCLI (decision 0010), with
  // where UNCLI looks for it and a reload.
  const app = useApp()
  // The theme file is the server's; a remote client keeps its own look.
  const here = $derived(atServer(app.backend))
  const themes: Theme[] = ['system', 'light', 'dark']
  // What Enter does in the message box, for this viewer.
  const enterChoices: EnterSetting[] = ['device', 'send', 'newline']
  let file = $state<{ path: string; found: boolean } | null>(null)
  let reloading = $state(false)

  async function check() {
    try {
      const f = await app.backend.theme()
      file = { path: f.path, found: f.found }
    } catch {
      file = null
    }
  }

  $effect(() => {
    void check()
  })

  async function reload() {
    reloading = true
    await app.loadThemeFile(true)
    await check()
    reloading = false
  }
</script>

<section id="settings-appearance">
  <h3>{t('settings.appearanceTitle')}</h3>
  <div class="grid">
    <label for="theme">{t('settings.theme')}</label>
    <select id="theme" class="select" value={theme.value} onchange={e => setTheme(e.currentTarget.value as Theme)}>
      {#each themes as v (v)}
        <option value={v}>{t(`settings.theme.${v}`)}</option>
      {/each}
    </select>
    <label for="enter-key">{t('settings.enterKey')}</label>
    <select id="enter-key" class="select" value={enterSetting.value} onchange={e => setEnterSetting(e.currentTarget.value as EnterSetting)}>
      {#each enterChoices as v (v)}
        <option value={v}>{t(`settings.enterKey.${v}`)}</option>
      {/each}
    </select>
    <span>{t('settings.themeFile')}</span>
    <div class="file">
      <span class="path" title={file?.path}>
        {#if !here}{onlyAtServer()}{:else if file?.found}{t('settings.themeFileFound', { path: file.path })}{:else if file}{t('settings.themeFileNone', { path: file.path })}{/if}
      </span>
      <button class="btn small" onclick={reload} disabled={reloading || !here}>
        {#if reloading}<Icon name="loader" spin size={13} />{/if}{t('settings.themeFileReload')}
      </button>
    </div>
  </div>
</section>

<style>
  section {
    margin-top: var(--space-5);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-3);
    font-size: var(--text-md);
  }
  .grid {
    display: grid;
    grid-template-columns: fit-content(40%) minmax(0, 1fr);
    gap: var(--space-2) var(--space-3);
    align-items: center;
    font-size: var(--text-sm);
  }
  /* A select as wide as its column, not its longest option (the phone). */
  .grid select {
    width: 100%;
    min-width: 0;
  }
  .file {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .path {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-muted);
    font-size: var(--text-xs);
  }
</style>
