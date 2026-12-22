import { describe, expect, it } from 'vitest'
import { stamp } from './format'

// A Wednesday afternoon, local time.
const now = new Date(2026, 11, 23, 15, 30).getTime()
const time = (d: Date) => d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })

describe('stamp', () => {
  it('is the time today, the weekday and time this week, the day this year, then the full date', () => {
    const today = new Date(2026, 11, 23, 9, 5)
    expect(stamp(today.getTime(), now)).toBe(time(today))

    const monday = new Date(2026, 11, 21, 18, 40)
    expect(stamp(monday.getTime(), now)).toBe(monday.toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit' }))

    const march = new Date(2026, 2, 4, 10, 0)
    expect(stamp(march.getTime(), now)).toBe(march.toLocaleDateString(undefined, { day: 'numeric', month: 'short' }))

    const lastYear = new Date(2025, 2, 4, 10, 0)
    expect(stamp(lastYear.getTime(), now)).toContain('2025')
  })

  it('takes a week ago as a date, not a weekday', () => {
    const week = new Date(2026, 11, 16, 15, 0)
    expect(stamp(week.getTime(), now)).toBe(week.toLocaleDateString(undefined, { day: 'numeric', month: 'short' }))
  })
})
