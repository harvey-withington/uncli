import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AWAY_MS, watchLooking } from './looking'

describe('whether the user is looking at the window', () => {
  let focused = true
  let told: boolean[] = []
  let stop = () => {}
  const move = (x: number) => dispatchEvent(new MouseEvent('pointermove', { screenX: x, screenY: 1 }))

  beforeEach(() => {
    vi.useFakeTimers()
    vi.spyOn(document, 'hasFocus').mockImplementation(() => focused)
    focused = true
    told = []
  })
  afterEach(() => {
    stop()
    vi.restoreAllMocks()
    vi.useRealTimers()
  })
  const watch = () => (stop = watchLooking(on => told.push(on)))

  it('starts with whether the window has focus, and follows it', () => {
    focused = false
    watch()
    expect(told).toEqual([false])
    dispatchEvent(new Event('focus'))
    dispatchEvent(new Event('blur'))
    expect(told).toEqual([false, true, false])
  })

  it('stops looking once the window is left unused, and looks again at the first use', () => {
    watch()
    vi.advanceTimersByTime(AWAY_MS - 1000)
    dispatchEvent(new KeyboardEvent('keydown', { key: 'a' }))
    vi.advanceTimersByTime(AWAY_MS - 1000)
    expect(told).toEqual([true])
    vi.advanceTimersByTime(1000)
    expect(told).toEqual([true, false])
    dispatchEvent(new KeyboardEvent('keydown', { key: 'a' }))
    expect(told).toEqual([true, false, true])
  })

  it('takes only a real move of the pointer for use, not the page moving under it', () => {
    watch()
    move(5)
    vi.advanceTimersByTime(AWAY_MS / 2)
    move(5)
    vi.advanceTimersByTime(AWAY_MS / 2)
    expect(told).toEqual([true, false])
    move(6)
    expect(told).toEqual([true, false, true])
  })

  it('isn’t looking when the pointer crosses a window that’s behind', () => {
    watch()
    dispatchEvent(new Event('blur'))
    focused = false
    move(1)
    move(2)
    expect(told).toEqual([true, false])
  })
})
