import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import { tick } from 'svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { commands } from '../lib/commands'
import { APP_CONTEXT } from '../lib/context'
import { loadWatched } from '@goodegg/uncli-chat/lib/watched'
import { AppStore } from '../stores/app.svelte'
import FilesStrip from '@goodegg/uncli-chat/components/FilesStrip.svelte'
import SessionPane from '@goodegg/uncli-chat/components/SessionPane.svelte'

type Writer = { writeWatched(sid: string, path: string, text: string | null): void }

async function code() {
  localStorage.clear()
  const backend = mockBackend()
  const s = new AppStore(backend)
  await s.init()
  await s.select('s-code')
  return { s, files: backend as unknown as Writer }
}

const ctx = (s: AppStore) => new Map([[APP_CONTEXT, s]])
const options = () => within(screen.getByRole('listbox', { name: 'File name or path' })).getAllByRole('option').map(o => o.querySelector('.name')?.textContent)

describe('File tab', () => {
  it('finds a file by name, newest first, and shows it live', async () => {
    const { s, files } = await code()
    render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    await fireEvent.click(screen.getByRole('tab', { name: /File/ }))
    // No file yet: the switcher is the tab, the folder newest first.
    await waitFor(() => expect(options()).toEqual(['TODO.md', 'parser.ts', 'PLAN.md', 'report.html', 'notes.md', 'ProcessError_20261023095109_95632424_Cube.GeneralLedger.Demo.LoadFromFile.log', 'build.log', 'TODO-later.md', 'pilot.fountain', 'logo.bin', 'cover.png', 'theme.wav', 'teaser.mp4']))

    // Typing TODO puts the latest TODO file at the top.
    await fireEvent.input(screen.getByRole('combobox', { name: 'File name or path' }), { target: { value: 'todo' } })
    await waitFor(() => expect(options()).toEqual(['TODO.md', 'TODO-later.md']))
    await fireEvent.keyDown(screen.getByRole('combobox', { name: 'File name or path' }), { key: 'Enter' })

    // Markdown is rendered, and the tab is named for the file.
    const side = screen.getByRole('complementary')
    await waitFor(() => expect(within(side).getByRole('heading', { name: 'TODO' })).toBeInTheDocument())
    expect(screen.getByRole('tab', { name: /TODO\.md/ })).toHaveAttribute('aria-selected', 'true')
    expect(loadWatched('s-code')).toMatchObject({ current: 'TODO.md', recent: ['TODO.md'] })

    // It follows the file as it changes, and says when it goes.
    files.writeWatched('s-code', 'TODO.md', '# Done\n\nAll of it.\n')
    await waitFor(() => expect(within(side).getByRole('heading', { name: 'Done' })).toBeInTheDocument(), { timeout: 3000 })
    // Gone for a moment (rewritten): the last text stays.
    files.writeWatched('s-code', 'TODO.md', null)
    await new Promise(r => setTimeout(r, 1300))
    expect(within(side).getByRole('heading', { name: 'Done' })).toBeInTheDocument()
    expect(within(side).queryByText(/isn’t in the session folder/)).not.toBeInTheDocument()
    files.writeWatched('s-code', 'TODO.md', '# Rewritten\n')
    await waitFor(() => expect(within(side).getByRole('heading', { name: 'Rewritten' })).toBeInTheDocument(), { timeout: 3000 })
    // Gone for good.
    files.writeWatched('s-code', 'TODO.md', null)
    await waitFor(() => expect(within(side).getByText(/isn’t in the session folder/)).toBeInTheDocument(), { timeout: 6000 })
    files.writeWatched('s-code', 'TODO.md', '# Back\n')
    await waitFor(() => expect(within(side).getByRole('heading', { name: 'Back' })).toBeInTheDocument(), { timeout: 3000 })
  }, 20000)

  it('finds what was built by a search, and offers a file it can’t show', async () => {
    const { s } = await code()
    render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    await fireEvent.click(screen.getByRole('tab', { name: /File/ }))
    await fireEvent.input(screen.getByRole('combobox', { name: 'File name or path' }), { target: { value: 'apk' } })
    await waitFor(() => expect(options()).toEqual(['app-debug.apk']))
    await fireEvent.keyDown(screen.getByRole('combobox', { name: 'File name or path' }), { key: 'Enter' })
    const side = screen.getByRole('complementary')
    const note = (await within(side).findByText(/can’t show here/)).parentElement!
    const reveal = vi.spyOn(s.backend, 'revealFile').mockResolvedValue()
    await fireEvent.click(within(note).getByRole('button', { name: 'Show in folder' }))
    expect(reveal).toHaveBeenCalledWith(expect.stringMatching(/app-debug\.apk$/))
  })

  it('away from the PC, downloads a file it can’t show', async () => {
    localStorage.clear()
    const backend = { ...mockBackend(), kind: 'http' as const }
    const link = vi.spyOn(backend, 'fileLink').mockResolvedValue('https://pc.example/l/file?p=x')
    const openURL = vi.spyOn(backend, 'openURL').mockResolvedValue()
    const s = new AppStore(backend)
    await s.init()
    await s.select('s-code')
    s.watchFile('s-code', 'app/build/outputs/app-debug.apk')
    render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    const note = (await screen.findByText(/can’t show here/)).parentElement!
    await fireEvent.click(within(note).getByRole('button', { name: 'Download' }))
    await waitFor(() => expect(openURL).toHaveBeenCalledWith('https://pc.example/l/file?p=x&dl=1'))
    expect(link).toHaveBeenCalledWith('s-code', 'app/build/outputs/app-debug.apk')
  })

  it('stars a file, lists it first, and shows code as code', async () => {
    const { s } = await code()
    s.watchFile('s-code', 'src/parser.ts')
    const { rerender } = render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    const side = screen.getByRole('complementary')
    await waitFor(() => expect(side.querySelector('.code')).toHaveTextContent('export function scan'))

    // A turn running (the session replaced on each state change) doesn't
    // reload or redraw an unchanged file.
    const block = side.querySelector('.code')
    const reads = vi.spyOn(s.backend, 'watchRead')
    for (const state of ['thinking', 'running_tools', 'idle'] as const) {
      s.upsertSession({ ...s.current!, state })
      await rerender({ session: s.current! })
      await tick()
    }
    expect(reads.mock.calls.filter(c => c[2] === 0)).toHaveLength(0)
    expect(side.querySelector('.code')).toBe(block)
    expect(within(side).queryByText('Loading…')).not.toBeInTheDocument()
    await fireEvent.click(within(side).getByRole('button', { name: 'Star this file' }))
    expect(loadWatched('s-code').starred).toEqual(['src/parser.ts'])
    expect(within(side).getByRole('button', { name: 'Unstar this file' })).toHaveAttribute('aria-pressed', 'true')

    // The switcher, from the file's name: the starred one first.
    await fireEvent.click(within(side).getByRole('button', { name: /^Switch file/ }))
    await waitFor(() => expect(options()[0]).toBe('parser.ts'))
    expect(within(screen.getByRole('listbox', { name: 'File name or path' })).getAllByRole('option')[0]).toContainElement(within(side).getByLabelText('Starred'))
    await fireEvent.keyDown(screen.getByRole('combobox', { name: 'File name or path' }), { key: 'Escape' })
    expect(screen.queryByRole('combobox', { name: 'File name or path' })).not.toBeInTheDocument()

    // Close: no file, back on On this page; starred and recent stay.
    await fireEvent.click(within(side).getByRole('button', { name: 'Close the file' }))
    expect(screen.getByRole('tab', { name: /On this page/ })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: /^File$/ })).toBeInTheDocument()
    expect(loadWatched('s-code')).toEqual({ current: '', recent: ['src/parser.ts'], starred: ['src/parser.ts'] })
  })

  it('opens from the palette on its switcher, and from a page’s changed files', async () => {
    const { s } = await code()
    render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    commands(s).find(c => c.id === 'watch')!.run()
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'File name or path' })).toHaveFocus())
    expect(commands(s).find(c => c.id === 'file')?.keys?.[0]?.key).toBe('f')

    // A changed file in the session folder has a Watch button.
    s.goTo(s.currentPages.findIndex(p => p.touchedFiles?.length))
    await waitFor(async () => {
      await fireEvent.click(screen.getByRole('button', { name: 'Watch it on the File tab: parser.go' }))
      expect(loadWatched('s-code').current).toBe('internal/adapter/claude/parser.go')
    })
  })

  it('folds a branch switch’s files into one line, keeping the agent’s own edits listed', async () => {
    const { s } = await code()
    const dir = s.current!.workdir
    const files = [
      { path: `${dir}\\parser.go`, how: 'edit' as const, line: 4, added: 2 },
      ...Array.from({ length: 40 }, (_, i) => ({ path: `${dir}\\pkg\\f${i}.go`, how: 'command' as const })),
    ]
    const move = { from: { branch: 'main', commit: 'a'.repeat(40) }, to: { branch: 'server-mode', commit: 'b'.repeat(40) } }
    render(FilesStrip, { props: { files, sessionId: 's-code', pageId: 'p1', question: 'q', move }, context: ctx(s) })
    // Two rows, so the list starts open, with the switch folded.
    expect(screen.getByText('parser.go')).toBeInTheDocument()
    const fold = screen.getByRole('button', { name: 'Switched from main to server-mode: 40 files differ' })
    expect(fold).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByText('f0.go')).toBeNull()
    await fireEvent.click(fold)
    expect(screen.getByText('f0.go')).toBeInTheDocument()
  })

  it('shows Watch off, saying why, for a changed file outside the session folder', async () => {
    const { s } = await code()
    const outside = 'C:\\Users\\you\\.claude\\notes.md'
    render(FilesStrip, { props: { files: [{ path: outside, how: 'write' }], sessionId: 's-code', pageId: 'p1', question: 'q' }, context: ctx(s) })
    const watch = screen.getByRole('button', { name: 'Watch it on the File tab: notes.md' })
    expect(watch).toBeDisabled()
    expect(watch).toHaveAttribute('title', "Only files in the session's folder can be watched")
  })

  it('shows an HTML file as a sandboxed page, or its source', async () => {
    const { s } = await code()
    s.watchFile('s-code', 'docs/report.html')
    render(SessionPane, { props: { session: s.current! }, context: ctx(s) })
    const side = screen.getByRole('complementary')
    const frame = await waitFor(() => {
      const f = side.querySelector('iframe')
      if (!f) throw new Error('no page yet')
      return f
    })
    // As artifacts are: scripts only inside the frame (no same origin), no network.
    expect(frame).toHaveAttribute('sandbox', 'allow-scripts')
    expect(frame.getAttribute('srcdoc')).toContain("default-src 'none'")
    expect(frame.getAttribute('srcdoc')).toContain('<h1>Test report</h1>')
    expect(frame).toHaveAttribute('title', 'report.html')
    await fireEvent.click(within(side).getByRole('button', { name: 'Show the source' }))
    expect(side.querySelector('iframe')).toBeNull()
    expect(side.querySelector('.code')).toHaveTextContent('<h1>Test report</h1>')
    await fireEvent.click(within(side).getByRole('button', { name: /^Show the page/ }))
    expect(side.querySelector('iframe')).not.toBeNull()
  })
})
