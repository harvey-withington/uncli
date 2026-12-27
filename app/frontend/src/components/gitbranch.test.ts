import { fireEvent, render, screen, within } from '@testing-library/svelte'
import { describe, expect, it } from 'vitest'
import App from '../App.svelte'
import ChangedFiles from '@goodegg/uncli-chat/components/ChangedFiles.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'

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

  it('lists the changed files when the count is pointed at, or clicked to keep it open', async () => {
    render(App, { props: { backend: mockBackend() } })
    const count = await screen.findByRole('button', { name: CHANGED })
    const list = () => screen.queryByRole('group', { name: CHANGED })
    await fireEvent.pointerEnter(count.parentElement!)
    expect(within(list()!).getAllByRole('listitem').map(l => l.title)).toEqual(['src/parser/tokens.go', 'src/parser/old_tokens.go', 'src/parser/tokens_test.go'])
    expect(within(list()!).getAllByRole('img').map(i => i.getAttribute('aria-label'))).toEqual(['Edited', 'Deleted', 'New'])
    await fireEvent.pointerLeave(count.parentElement!)
    expect(list()).toBeNull()
    await fireEvent.click(count)
    expect(list()).toBeInTheDocument()
    await fireEvent.keyDown(count, { key: 'Escape' })
    expect(list()).toBeNull()
  })

  it('says how many more there are than it lists', async () => {
    render(ChangedFiles, { props: { count: 45, files: [{ path: 'a.txt', how: 'edit' }] } })
    await fireEvent.click(screen.getByRole('button'))
    expect(screen.getByText('and 44 more')).toBeInTheDocument()
  })
})
