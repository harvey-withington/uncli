import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
import type { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
import type { AppStore } from '../stores/app.svelte'

// uninstallPlugin asks, then uninstalls a provider plugin and says so: from
// the plugin hub's list and from the plugin's own section.
export async function uninstallPlugin(app: AppStore, shell: ReturnType<typeof useShell>, id: string, cli: string) {
  const ok = await shell.confirm({ title: t('plugin.uninstallTitle', { cli }), message: t('plugin.uninstallMessage', { cli }), confirmLabel: t('plugin.uninstall'), danger: true })
  if (!ok) return
  try {
    await app.uninstallPlugin(id)
    shell.toast(t('plugin.uninstalled', { cli }), 'success')
  } catch (e) {
    shell.toast(String(e), 'error')
  }
}
