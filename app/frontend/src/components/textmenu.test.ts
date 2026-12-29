import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'

const w = globalThis as { runtime?: unknown }

// jsdom has neither of these, which a web view does.
class Data {
  kept: Record<string, string> = {}
  files = []
  get types() { return Object.keys(this.kept) }
  setData(type: string, text: string) { this.kept[type] = text }
  getData(type: string) { return this.kept[type] ?? '' }
}
class Paste extends Event {
  clipboardData: unknown
  constructor(type: string, init: { clipboardData: unknown } & EventInit) {
    super(type, init)
    this.clipboardData = init.clipboardData
  }
}

async function open(clipboard = '') {
  w.runtime = { ClipboardGetText: async () => clipboard }
  vi.stubGlobal('DataTransfer', Data)
  vi.stubGlobal('ClipboardEvent', Paste)
  const backend = mockBackend()
  const copied = vi.spyOn(backend, 'copyText').mockResolvedValue()
  render(App, { props: { backend } })
  const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
  return { backend, copied, box }
}
const item = (name: string) => within(screen.getByRole('menu', { name: 'Text' })).getByRole('menuitem', { name })

afterEach(() => {
  delete w.runtime
  vi.unstubAllGlobals()
  getSelection()?.removeAllRanges()
})

describe('The right-click menu for text', { timeout: 60000 }, () => {
  it('copies the text selected on a page, and has nothing to show without any', async () => {
    const { copied } = await open()
    const heading = await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.contextMenu(heading)
    expect(screen.queryByRole('menu', { name: 'Text' })).not.toBeInTheDocument()

    getSelection()?.selectAllChildren(heading)
    await fireEvent.contextMenu(heading)
    expect(item('Cut')).toBeDisabled()
    expect(item('Paste')).toBeDisabled()
    await waitFor(() => expect(item('Copy')).toHaveFocus())
    await fireEvent.click(item('Copy'))
    await waitFor(() => expect(copied).toHaveBeenCalledWith(expect.stringContaining('Fix the flaky parser test')))
    expect(screen.queryByRole('menu', { name: 'Text' })).not.toBeInTheDocument()
  })

  it('pastes over what is selected in the message box, and cuts it', async () => {
    const { box, copied } = await open('new')
    await fireEvent.input(box, { target: { value: 'an old word' } })
    box.focus()
    box.setSelectionRange(3, 6)
    await fireEvent.contextMenu(box)
    await fireEvent.click(item('Paste'))
    await waitFor(() => expect(box).toHaveValue('an new word'))
    expect(box).toHaveFocus()

    box.setSelectionRange(0, 3)
    await fireEvent.contextMenu(box)
    await fireEvent.click(item('Cut'))
    await waitFor(() => expect(box).toHaveValue('new word'))
    expect(copied).toHaveBeenCalledWith('an ')
  })

  it('pastes a large text as a token and copied files as attachments, as Ctrl+V does', async () => {
    const { box, backend } = await open(Array.from({ length: 30 }, (_, i) => `line ${i}`).join('\n'))
    await fireEvent.contextMenu(box)
    await fireEvent.click(item('Paste'))
    await waitFor(() => expect(box).toHaveValue('[Pasted text #1 · 30 lines]'))

    w.runtime = { ClipboardGetText: async () => '' }
    vi.spyOn(backend, 'clipboardFiles').mockResolvedValue(['C:/shots/a.png'])
    await fireEvent.contextMenu(box)
    await fireEvent.click(item('Paste'))
    expect(await screen.findByText('a.png')).toBeInTheDocument()

    vi.spyOn(backend, 'clipboardFiles').mockResolvedValue([])
    await fireEvent.contextMenu(box)
    await fireEvent.click(item('Paste'))
    expect(await screen.findByText(/no text to paste/)).toBeInTheDocument()
  })

  it('closes with Escape, and never copies a password', async () => {
    const { box } = await open()
    await fireEvent.contextMenu(box)
    await fireEvent.keyDown(screen.getByRole('menu', { name: 'Text' }), { key: 'Escape' })
    expect(screen.queryByRole('menu', { name: 'Text' })).not.toBeInTheDocument()

    const secret = Object.assign(document.createElement('input'), { type: 'password', value: 'hunter2' })
    document.body.append(secret)
    secret.select()
    await fireEvent.contextMenu(secret)
    expect(item('Copy')).toBeDisabled()
    expect(item('Cut')).toBeDisabled()
    expect(item('Paste')).toBeEnabled()
    secret.remove()
  })
})
