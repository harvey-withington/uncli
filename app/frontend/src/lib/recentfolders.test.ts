import { describe, expect, it } from 'vitest'
import type { SessionView } from '@goodegg/uncli-chat/lib/api'
import { recentFolders, sameFolder } from './recentfolders'

const s = (workdir: string, updatedAt: number, profileId = 'code') => ({ id: `s${updatedAt}`, workdir, updatedAt, profileId }) as SessionView

describe('recent folders', () => {
  it('lists the folders sessions used last, newest first, once each, without Chat’s own folders', () => {
    const got = recentFolders([
      s('C:\\code\\uncli', 10),
      s('C:\\Users\\me\\AppData\\Roaming\\uncli\\scratch\\abc', 50, 'chat'),
      s('C:\\code\\bruv\\', 40, 'cowork'),
      s('c:\\Code\\UNCLI', 30), // the same folder as the first, used later
      s('', 60),
    ], new Set(['chat']))
    expect(got).toEqual([{ path: 'C:\\code\\bruv', name: 'bruv' }, { path: 'c:\\Code\\UNCLI', name: 'UNCLI' }])
  })

  it('names two folders of the same name by their parents too, and keeps to the limit', () => {
    const got = recentFolders([s('C:\\work\\app', 3), s('D:\\home\\app', 2), s('/home/me/site', 1), s('C:\\x\\y', 0)], new Set(), 3)
    expect(got.map(f => f.name)).toEqual(['work\\app', 'home\\app', 'site'])
  })

  it('compares folders as Windows does', () => {
    expect(sameFolder('C:\\Code\\UNCLI\\', 'c:/code/uncli')).toBe(true)
    expect(sameFolder('/home/me/a', '/home/me/A')).toBe(false)
    expect(sameFolder('', '')).toBe(false)
  })
})
