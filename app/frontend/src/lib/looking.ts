// Whether the user is looking at the window: it has focus, and it has been
// used in the last while. Focus alone isn't enough: a PC left with UNCLI in
// front keeps it, through the screen locking too, and the session showing
// would count as read while its notifications went nowhere.

export const AWAY_MS = 2 * 60_000

const USED = ['pointerdown', 'keydown', 'wheel'] as const

// watchLooking tells whether the user is looking, at once and whenever it
// changes, until the returned stop is called.
export function watchLooking(tell: (looking: boolean) => void, away = AWAY_MS): () => void {
  let looking = document.hasFocus()
  let used = Date.now()
  let at = '' // where the pointer was
  let timer: ReturnType<typeof setTimeout> | undefined

  const check = () => {
    const left = used + away - Date.now()
    if (left > 0) timer = setTimeout(check, left)
    else set(false)
  }
  const set = (next: boolean) => {
    clearTimeout(timer)
    if (next) timer = setTimeout(check, away)
    if (next === looking) return
    looking = next
    tell(next)
  }
  const onfocus = () => {
    used = Date.now()
    set(true)
  }
  const onblur = () => set(false)
  const onused = () => {
    used = Date.now()
    if (!looking && document.hasFocus()) set(true)
  }
  // The browser says the pointer moved when the page moves under it, as an
  // answer streaming in does: only a real move counts.
  const onmove = (e: PointerEvent) => {
    const now = `${e.screenX},${e.screenY}`
    const moved = at !== '' && now !== at
    at = now
    if (moved) onused()
  }

  const opts = { capture: true, passive: true }
  addEventListener('focus', onfocus)
  addEventListener('blur', onblur)
  addEventListener('pointermove', onmove, opts)
  for (const e of USED) addEventListener(e, onused, opts)
  tell(looking)
  if (looking) timer = setTimeout(check, away)
  return () => {
    clearTimeout(timer)
    removeEventListener('focus', onfocus)
    removeEventListener('blur', onblur)
    removeEventListener('pointermove', onmove, opts)
    for (const e of USED) removeEventListener(e, onused, opts)
  }
}
