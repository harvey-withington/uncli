<script lang="ts">
  import type { SessionFolder } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'

  // The new-session dialog's More folders: folders a session in a container
  // sees beside its own, each read-only unless set to read
  // and write. Without a container it's shown disabled, saying why.
  interface Props {
    folders: SessionFolder[]
    disabled: boolean // no container is chosen
    onadd: () => void // choose another folder
  }

  let { folders = $bindable(), disabled, onadd }: Props = $props()

  function setAccess(path: string, access: string) {
    folders = folders.map(f => (f.path === path ? { ...f, access: access === 'rw' ? 'rw' : 'ro' } : f))
  }
</script>

<div class="field" role="group" aria-label={t('newSession.moreFolders')}>
  <span class="flabel">{t('newSession.moreFolders')}</span>
  {#each folders as f (f.path)}
    <div class="row">
      <span class="path" title={f.path}>{f.path}</span>
      <select class="select access" value={f.access} onchange={e => setAccess(f.path, e.currentTarget.value)} aria-label={t('newSession.folderAccess', { path: f.path })} {disabled}>
        <option value="ro">{t('folders.readOnly')}</option>
        <option value="rw">{t('folders.readWrite')}</option>
      </select>
      <button type="button" class="btn small ghost icon" aria-label={t('newSession.removeFolder', { path: f.path })} title={t('newSession.removeFolder', { path: f.path })} onclick={() => (folders = folders.filter(x => x.path !== f.path))}>
        <Icon name="trash" size={14} />
      </button>
    </div>
  {/each}
  <button type="button" class="btn small add" onclick={onadd} {disabled}>
    <Icon name="plus" size={13} />{t('newSession.addFolder')}
  </button>
  <span class="hint">{t(disabled ? 'newSession.moreFoldersNeedContainer' : 'newSession.moreFoldersNote')}</span>
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: var(--space-4);
  }
  .flabel {
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .row {
    display: flex;
    gap: var(--space-2);
    align-items: center;
  }
  .path {
    flex: 1;
    min-width: 0;
    height: 32px;
    line-height: 30px;
    padding: 0 var(--space-3);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    font-family: var(--mono);
    font-size: var(--text-xs);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .access {
    flex: none;
    width: auto;
  }
  .add {
    align-self: flex-start;
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
</style>
