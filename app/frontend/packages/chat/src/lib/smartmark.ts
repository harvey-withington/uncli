// Smart Bookmark (internal/smartmark): the kinds of answer it can look for,
// in the order Settings lists them, and how a page's reason reads.
import type { SmartBookmark, SmartKind } from './api'
import { t } from './i18n.svelte'

export const SMART_KINDS: SmartKind[] = ['steps', 'commands', 'code', 'tables', 'explainer', 'links', 'plan', 'howto']

export const SMART_DEFAULT: SmartBookmark = { on: false, kinds: ['steps', 'commands', 'tables', 'explainer'] }

// smartKinds is a page's bookmarkReason as the kinds it names, known ones only.
export function smartKinds(reason: string | undefined): SmartKind[] {
  const named = (reason ?? '').split(',')
  return SMART_KINDS.filter(k => named.includes(k))
}

// toggled is kinds with one ticked or unticked, kept in SMART_KINDS' order.
export function toggled(kinds: SmartKind[], kind: SmartKind, on: boolean): SmartKind[] {
  return SMART_KINDS.filter(k => (k === kind ? on : kinds.includes(k)))
}

// kindList names kinds in a short line: all of them up to three, else the
// first two and how many more.
export function kindList(kinds: SmartKind[]): string {
  const names = kinds.map(k => t(`smart.kind.${k}`))
  if (names.length === 0) return t('smart.none')
  if (names.length <= 3) return names.join(', ')
  return t('smart.andMore', { list: names.slice(0, 2).join(', '), n: names.length - 2 })
}

// bookmarkTitle is the bookmark's tooltip: why Smart Bookmark made it, if it did.
export function bookmarkTitle(reason: string | undefined): string | undefined {
  const kinds = smartKinds(reason)
  if (kinds.length === 0) return undefined
  return t('smart.why', { kinds: kinds.map(k => t(`smart.kind.${k}`)).join(', ') })
}
