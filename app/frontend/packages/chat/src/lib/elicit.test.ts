import { describe, expect, it } from 'vitest'
import type { ElicitField } from './api'
import { contentOf, draftOf, hostOf, inputType, problem, toggle } from './elicit'

// The form fixture mcp-elicit-form recorded, as the backend gives it.
const city: ElicitField = { name: 'city', title: 'City', kind: 'text', required: true, min: 2 }
const nights: ElicitField = { name: 'nights', title: 'Nights', kind: 'integer', required: false, default: 2, min: 1, max: 14 }
const fields: ElicitField[] = [
  city,
  nights,
  { name: 'breakfast', title: 'Breakfast', kind: 'boolean', required: false, default: false },
  { name: 'room', title: 'Room', kind: 'choice', required: true, options: [{ value: 'single', title: 'Single' }, { value: 'double', title: 'Double' }] },
]

describe('elicitation forms', () => {
  it('starts from the defaults and keeps Send off until the form would pass', () => {
    const d = draftOf(fields)
    expect(d).toEqual({ city: '', nights: '2', breakfast: false, room: '' })
    expect(problem(fields, d)).toBe('city')
    d.city = 'P'
    expect(problem(fields, d)).toBe('city') // too short
    d.city = 'Porto'
    expect(problem(fields, d)).toBe('room')
    d.room = 'double'
    expect(problem(fields, d)).toBeNull()
    d.nights = '2.5'
    expect(problem(fields, d)).toBe('nights')
    d.nights = '15'
    expect(problem(fields, d)).toBe('nights')
    d.nights = ''
    expect(problem(fields, d)).toBeNull() // optional
  })

  it('sends each value as its kind, leaving out empty optional ones', () => {
    expect(contentOf(fields, { city: 'Porto', nights: '3', breakfast: true, room: 'double' })).toEqual({ city: 'Porto', nights: 3, breakfast: true, room: 'double' })
    expect(contentOf(fields, { city: 'Porto', nights: '', breakfast: false, room: 'single' })).toEqual({ city: 'Porto', breakfast: false, room: 'single' })
    const at: ElicitField = { name: 'at', title: 'At', kind: 'text', format: 'date-time', required: true }
    expect(contentOf([at], { at: '2026-12-17T10:30' }).at).toMatch(/^2026-12-1\dT\d\d:30:00\.000Z$/)
  })

  it('picks choices, shows the right input and names a link\'s site', () => {
    expect(toggle(['a'], 'b')).toEqual(['a', 'b'])
    expect(toggle(['a', 'b'], 'a')).toEqual(['b'])
    const many: ElicitField = { name: 'tags', title: 'Tags', kind: 'choices', required: true, min: 1, max: 1, options: [] }
    expect(problem([many], { tags: ['x', 'y'] })).toBe('tags')
    expect(inputType({ ...city, format: 'email' })).toBe('email')
    expect(inputType(nights)).toBe('number')
    expect(hostOf('https://example.com/portal/confirm?booking=42')).toBe('example.com')
  })
})
