import { fireEvent, render, screen, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import GitBranch from '@goodegg/uncli-chat/components/GitBranch.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { APP_CONTEXT } from '../lib/context'
import { AppStore } from '../stores/app.svelte'

const CHANGED = "Files with changes that aren't committed: 3"

describe('The session header', () => {
  it('shows the branch the session’s folder is on, and nothing outside a repository', async () => {
    render(App, { props: { backend: mockBackend() } })
    const branch = await screen.findByTitle('Git branch: fix/flaky-parser')
    expect(branch).toHaveTextContent('fix/flaky-parser')
    expect(screen.getByRole('button', { name: CHANGED })).toHaveTextContent('3 changed')
    await fireEvent.click(await screen.findByText('Plan a weekend in Lisbon'))
    await screen.findByRole('heading', { name: /Plan a weekend in Lisbon/ })
    expect(screen.queryByTitle(/^Git branch:/)).toBeNull()
    expect(screen.queryByRole('button', { name: /aren't committed/ })).toBeNull()
  })

  it('drops down the changed files, each with what a page’s files offer, until a click elsewhere', async () => {
    const backend = mockBackend()
    const open = vi.spyOn(backend, 'openFile')
    const reveal = vi.spyOn(backend, 'revealFile')
    render(App, { props: { backend } })
    const count = await screen.findByRole('button', { name: CHANGED })
    const list = () => screen.queryByRole('group', { name: CHANGED })
    await fireEvent.pointerEnter(count)
    expect(list()).toBeNull() // pointing at it isn't enough
    await fireEvent.click(count)
    const rows = within(list()!).getAllByRole('listitem')
    expect(rows.map(r => r.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['src/parser/tokens.go Edited', 'src/parser/old_tokens.go Deleted', 'src/parser/tokens_test.go New'])
    const actions = (r: HTMLElement) => within(r).queryAllByRole('button', { name: /: / }).map(b => b.getAttribute('aria-label'))
    expect(actions(rows[0]!)).toEqual(['Watch it on the File tab: tokens.go', 'Open in VS Code: tokens.go', 'Show in folder: tokens.go'])
    expect(actions(rows[1]!)).toEqual([]) // deleted: nothing to open
    const path = 'C:\\Users\\you\\code\\src\\parser\\tokens.go'
    await fireEvent.click(within(rows[0]!).getByRole('button', { name: 'Open in VS Code: tokens.go' }))
    expect(open).toHaveBeenCalledWith('s-code', path, 0)
    await fireEvent.click(within(rows[0]!).getByRole('button', { name: 'Show in folder: tokens.go' }))
    expect(reveal).toHaveBeenCalledWith(path)
    await fireEvent.pointerDown(rows[0]!)
    expect(list()).toBeInTheDocument()
    await fireEvent.pointerDown(document.body)
    expect(list()).toBeNull()
    await fireEvent.click(count)
    await fireEvent.keyDown(within(list()!).getAllByRole('button')[0]!, { key: 'Escape' })
    expect(list()).toBeNull()
    expect(count).toHaveFocus()
  })

  it('says how many more there are than it lists, and shows paths from the repository’s top folder', async () => {
    const s = new AppStore(mockBackend())
    await s.init()
    const session = { ...s.sessions.find(x => x.id === 's-code')!, git: { commit: '', branch: 'main', root: 'C:\\Users\\you', changed: 45, files: [{ path: 'other/a.txt', how: 'edit' as const }] } }
    render(GitBranch, { props: { session }, context: new Map([[APP_CONTEXT, s]]) })
    await fireEvent.click(screen.getByRole('button'))
    expect(screen.getByText('and 44 more')).toBeInTheDocument()
    expect(screen.getByRole('listitem')).toHaveTextContent('other/a.txt')
    // Outside the session's folder, the File tab can't show it.
    expect(screen.getByRole('button', { name: 'Watch it on the File tab: a.txt' })).toBeDisabled()
  })
})
