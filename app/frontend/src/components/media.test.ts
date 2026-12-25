import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockBackend } from '@goodegg/uncli-client/mock'
import ArtifactViewer from '@goodegg/uncli-chat/components/ArtifactViewer.svelte'
import FilePane from '@goodegg/uncli-chat/components/FilePane.svelte'
import FilesStrip from '@goodegg/uncli-chat/components/FilesStrip.svelte'
import MediaView from '@goodegg/uncli-chat/components/MediaView.svelte'
import { APP_CONTEXT } from '../lib/context'
import { AppStore } from '../stores/app.svelte'

async function store() {
  localStorage.clear()
  const backend = mockBackend()
  const s = new AppStore(backend)
  await s.init()
  await s.select('s-code')
  return { s, backend, context: new Map([[APP_CONTEXT, s]]) }
}

afterEach(() => vi.restoreAllMocks())

describe('pictures, sound and video', () => {
  it('show on the File tab, and again when the file changes', async () => {
    const { s, backend, context } = await store()
    const link = vi.spyOn(backend, 'fileLink').mockImplementation(async (_id, p) => `/l/file?p=${p}`)
    render(FilePane, { props: { sessionId: 's-code' }, context })

    s.watchFile('s-code', 'assets/cover.png')
    const img = await screen.findByRole('img', { name: 'cover.png' })
    const first = img.getAttribute('src')
    expect(first).toMatch(/^\/l\/file\?p=assets\/cover\.png&v=\d+$/)
    expect(screen.queryByRole('button', { name: 'Copy the file’s text' })).not.toBeInTheDocument()
    ;(backend as unknown as { writeWatched(s: string, p: string, t: string): void }).writeWatched('s-code', 'assets/cover.png', '')
    await waitFor(() => expect(screen.getByRole('img', { name: 'cover.png' }).getAttribute('src')).not.toBe(first), { timeout: 3000 })

    s.watchFile('s-code', 'assets/theme.wav')
    await waitFor(() => expect(screen.getByLabelText('theme.wav').tagName).toBe('AUDIO'))
    s.watchFile('s-code', 'assets/teaser.mp4')
    await waitFor(() => expect(screen.getByLabelText('teaser.mp4').tagName).toBe('VIDEO'))
    expect(screen.getByLabelText('teaser.mp4')).toHaveAttribute('controls')
    expect(link).toHaveBeenLastCalledWith('s-code', 'assets/teaser.mp4')
  })

  it('one that won’t play says so, and can be tried again', async () => {
    const link = vi.fn(async () => '/l/file?p=x')
    render(MediaView, { props: { kind: 'video', name: 'x.mov', version: 1, link } })
    await fireEvent.error(await screen.findByLabelText('x.mov'))
    expect(screen.getByRole('alert')).toHaveTextContent('x.mov can’t be shown here')
    expect(link).toHaveBeenCalledTimes(1)
    await fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByLabelText('x.mov')).toBeInTheDocument()

    link.mockRejectedValueOnce(new Error('gone'))
    render(MediaView, { props: { kind: 'image', name: 'y.png', version: 1, link } })
    expect(await screen.findByText(/y\.png can’t be shown here/)).toBeInTheDocument()
  })

  it('carries on from its place when a link runs out', async () => {
    let n = 0
    const now = vi.spyOn(Date, 'now')
    const start = Date.now()
    render(MediaView, { props: { kind: 'audio', name: 'song.mp3', version: 1, link: async () => `/l/file?n=${++n}` } })
    const el = await screen.findByLabelText<HTMLAudioElement>('song.mp3')
    el.currentTime = 42
    vi.spyOn(el, 'paused', 'get').mockReturnValue(false)
    const play = vi.spyOn(el, 'play').mockResolvedValue()
    now.mockReturnValue(start + 16 * 60_000)
    await fireEvent.error(el)
    await waitFor(() => expect(el.getAttribute('src')).toBe('/l/file?n=2&v=1'))
    el.currentTime = 0
    await fireEvent(el, new Event('loadedmetadata'))
    expect(el.currentTime).toBe(42)
    expect(play).toHaveBeenCalledOnce()
  })

  it('show on the Artifacts tab, as the page left them', async () => {
    const { backend, context } = await store()
    const link = vi.spyOn(backend, 'artifactLink').mockResolvedValue('/l/artifact?x=1')
    const read = vi.spyOn(backend, 'readArtifact')
    render(ArtifactViewer, { props: { sessionId: 's-code', entry: { path: 'out/theme.mp3', hash: 'h1', size: 9, live: false, changed: true, seq: 2 } }, context })
    expect((await screen.findByLabelText('theme.mp3')).tagName).toBe('AUDIO')
    expect(link).toHaveBeenCalledWith('s-code', { hash: 'h1', path: 'out/theme.mp3' })
    expect(read).not.toHaveBeenCalled()
  })

  it('open on the File tab from a page’s files, not in the editor', async () => {
    const { s, backend, context } = await store()
    const open = vi.spyOn(backend, 'openFile')
    const dir = s.current!.workdir
    render(FilesStrip, { props: { files: [{ path: `${dir}\\assets\\theme.wav`, how: 'command' }], sessionId: 's-code', pageId: 'p', question: 'q' }, context })
    await fireEvent.click(within(screen.getByRole('listitem')).getByText('theme.wav'))
    expect(s.watchedFor('s-code').current).toBe('assets/theme.wav')
    expect(open).not.toHaveBeenCalled()
  })
})
