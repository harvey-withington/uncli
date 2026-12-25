import { afterEach, describe, expect, it, vi } from 'vitest'
import { download, openFile, saveFile, showFile } from './awayfiles'
import { mediaKind, showsOnFileTab } from './files'

function chat(kind: 'http' | 'wails', link = '/l/file?p=x', tab = true) {
  return {
    backend: { kind, fileLink: vi.fn(async () => new URL(link, location.origin).href), openURL: vi.fn(async () => {}) },
    hasTab: () => tab,
    watchFile: vi.fn(),
  }
}

afterEach(() => vi.restoreAllMocks())

describe('files away from the PC', () => {
  it('shows text and media in the session’s folder on the File tab, the rest in the browser', async () => {
    const c = chat('http')
    await showFile(c, 's1', 'C:\\code', 'C:\\code\\src\\a.go')
    expect(c.watchFile).toHaveBeenCalledWith('s1', 'src/a.go')
    expect(c.backend.openURL).not.toHaveBeenCalled()
    for (const path of ['C:\\code\\deck.pdf', 'C:\\other\\a.go']) {
      await showFile(c, 's1', 'C:\\code', path)
      expect(c.backend.fileLink).toHaveBeenLastCalledWith('s1', path)
    }
    expect(c.backend.openURL).toHaveBeenCalledTimes(2)
    expect(c.watchFile).toHaveBeenCalledTimes(1)
    const noTab = chat('http', undefined, false)
    await showFile(noTab, 's1', 'C:\\code', 'C:\\code\\src\\a.go')
    expect(noTab.backend.openURL).toHaveBeenCalled()
  })

  it('downloads from its own page, or in this PC’s browser', async () => {
    let clicked = ''
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { clicked = this.href })
    const phone = chat('http')
    await saveFile(phone, 's1', 'a.go')
    expect(clicked).toBe(`${location.origin}/l/file?p=x&dl=1`)
    expect(phone.backend.openURL).not.toHaveBeenCalled()
    const pc = chat('wails', 'https://workshop:9871/l/file?p=x')
    await saveFile(pc, 's1', 'a.go')
    expect(pc.backend.openURL).toHaveBeenCalledWith('https://workshop:9871/l/file?p=x&dl=1')
    const host = chat('http')
    await download(host.backend, 'https://elsewhere/l/artifact?h=1')
    expect(host.backend.openURL).toHaveBeenCalledWith('https://elsewhere/l/artifact?h=1&dl=1')
  })

  it('passes on a refusal', async () => {
    const c = chat('http')
    c.backend.fileLink.mockRejectedValue(new Error('no'))
    await expect(openFile(c, 's1', 'x')).rejects.toThrow('no')
  })

  it('knows what the File tab can’t show', () => {
    expect(['a.md', 'Makefile', 'a.svg', '.env', 'x/y.png', 'a.MP4'].every(showsOnFileTab)).toBe(true)
    expect(['a.PDF', 'x/y.zip', 'a.docx'].some(showsOnFileTab)).toBe(false)
  })

  it('knows pictures, sound and video', () => {
    expect(['a.PNG', 'b/c.avif', 'song.mp3', 'x.opus', 'film.mov', 'mp3', '.png', 'a.svg', 'a.md'].map(mediaKind))
      .toEqual(['image', 'image', 'audio', 'audio', 'video', null, null, null, null])
  })
})
