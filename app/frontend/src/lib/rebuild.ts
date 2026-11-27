// Rebuilding a container stops its sessions and removes it before building
// it again, so it's asked first, from Settings → Containers' Rebuild and the
// editor's Save and rebuild alike. A first build asks nothing.
import type { Shell } from '@uncli/chat/lib/shell.svelte'
import { t } from '@uncli/chat/lib/i18n.svelte'

export function confirmRebuild(shell: Shell, label: string): Promise<boolean> {
  return shell.confirm({
    title: t('containers.rebuildTitle', { label }),
    message: t('containers.rebuildMessage', { label }),
    confirmLabel: t('containers.rebuild'),
    danger: true,
  })
}
