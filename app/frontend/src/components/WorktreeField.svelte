<script lang="ts">
  import type { GitRepo } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import TickField from './TickField.svelte'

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
  const hint = $derived(why ? t(why) : t('newSession.worktreeNote', { root: repo?.root ?? folder, on: repo?.branch ? t('newSession.worktreeOn', { branch: repo.branch }) : '' }))
  let input: HTMLInputElement | undefined = $state()
</script>

<TickField label={t('newSession.worktree')} {hint} bind:checked={on} disabled={!can} onchange={checked => checked && requestAnimationFrame(() => input?.focus())}>
  <input
    class="input mono"
    bind:this={input}
    bind:value={branch}
    placeholder={t('newSession.worktreeBranchPlaceholder')}
    aria-label={t('newSession.worktreeBranch')}
    spellcheck="false"
    autocapitalize="off"
  />
</TickField>

<style>
  .mono {
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
</style>
