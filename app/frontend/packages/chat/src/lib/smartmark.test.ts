import { describe, expect, it } from 'vitest'
import { bookmarkTitle, kindList, smartKinds, toggled } from './smartmark'

describe('Smart Bookmark', () => {
  it('reads a reason as the kinds it names', () => {
    expect(smartKinds('tables,steps,nope')).toEqual(['steps', 'tables'])
    expect(smartKinds(undefined)).toEqual([])
  })

  it('keeps kinds in order as they are ticked and unticked', () => {
    expect(toggled(['tables'], 'steps', true)).toEqual(['steps', 'tables'])
    expect(toggled(['steps', 'tables'], 'steps', false)).toEqual(['tables'])
  })

  it('names the kinds in a short line', () => {
    expect(kindList([])).toBe('Nothing ticked')
    expect(kindList(['steps', 'tables'])).toBe('Numbered steps, Tables')
    expect(kindList(['steps', 'commands', 'tables', 'plan'])).toBe('Numbered steps, Commands to run and 2 more')
  })

  it("says why on the bookmark only when Smart Bookmark made it", () => {
    expect(bookmarkTitle('steps,plan')).toBe('Bookmarked by Smart Bookmark: Numbered steps, Plans')
    expect(bookmarkTitle('')).toBeUndefined()
  })
})
