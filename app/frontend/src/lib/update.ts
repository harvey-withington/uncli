import type { UpdateStatus } from '@goodegg/uncli-chat/lib/api'
import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'

/** An update the PC undid by itself (decision 0053), in words; '' when the last one worked. */
export function wentBackText(u: UpdateStatus | null | undefined): string {
  const b = u?.wentBack
  if (!u || !b) return ''
  const why = t(`update.wentBack.${b.why}`)
  return b.version
    ? t('update.wentBack', { version: b.version, why, current: u.current })
    : t('update.wentBackUnnamed', { why, current: u.current })
}
