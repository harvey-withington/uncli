import type { DeleteOptions, SessionView } from './api'
import { t } from './i18n.svelte'
import type { Shell } from './shell.svelte'

// confirmDelete asks before a session is deleted, wherever that's offered
// (the session list, a host's header). A session in a git worktree UNCLI
// made also offers to remove the worktree, off to start with. null: the
// user backed out.
export async function confirmDelete(shell: Shell, session: SessionView): Promise<DeleteOptions | null> {
  const ok = await shell.confirm({
    title: t('session.deleteTitle'),
    message: t('session.deleteMessage', { title: session.title || t('session.untitled') }),
    confirmLabel: t('session.delete'),
    danger: true,
    option: session.worktree ? t('session.deleteWorktree', { branch: session.worktree.branch }) : undefined,
  })
  if (!ok) return null
  return session.worktree && shell.optionOn ? { removeWorktree: true } : {}
}
