<script lang="ts">
  import type { GitRepo } from '@uncli/chat/lib/api'
  import { t } from '@uncli/chat/lib/i18n.svelte'

  // The new-session dialog's worktree option, for a session in a folder: a
  // tick to work in a new git worktree of the folder's repository, and the
  // branch to make it on (decision 0036). Shown disabled, saying why, until
  // a folder in a repository is chosen.
  interface Props {
    folder: string // the folder chosen; '' for none yet
    repo: GitRepo | null // what the folder is to git; null while it's looked up
    on: boolean
    branch: string
  }

  let { folder, repo, on = $bindable(), branch = $bindable() }: Props = $props()
  const can = $derived(!!folder && !!repo?.repo)
  const why = $derived(
    !folder ? 'newSession.worktreeNoFolder'
    : !repo ? 'newSession.worktreeChecking'
    : !repo.git ? 'newSession.worktreeNoGit'
    : !repo.repo ? 'newSession.worktreeNoRepo'
    : '',
  )
  let input: HTMLInputElement | undefined = $state()

  function toggle(checked: boolean) {
    on = checked
    if (checked) requestAnimationFrame(() => input?.focus())
  }
</script>

<div class="field">
  <label class="tick" class:off={!can}>
    <input type="checkbox" checked={on && can} onchange={e => toggle(e.currentTarget.checked)} disabled={!can} />
    {t('newSession.worktree')}
  </label>
  {#if on && can}
    <input
      class="input mono"
      bind:this={input}
      bind:value={branch}
      placeholder={t('newSession.worktreeBranchPlaceholder')}
      aria-label={t('newSession.worktreeBranch')}
      spellcheck="false"
      autocapitalize="off"
    />
  {/if}
  <span class="hint">
    {why ? t(why) : t('newSession.worktreeNote', { root: repo?.root ?? folder, on: repo?.branch ? t('newSession.worktreeOn', { branch: repo.branch }) : '' })}
  </span>
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: var(--space-4);
  }
  .tick {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .tick.off {
    color: var(--text-muted);
  }
  .mono {
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .hint {
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
</style>
