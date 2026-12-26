import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import App from '../App.svelte'
import { combinedBackend, type Backend } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openTab } from './settings.testutil'

// The window as the app runs it: this PC's mock, paired (?peers=on) with
// workshop (online, sessions of its own) and studio (offline).
function withPeers(spy?: (b: Backend) => void) {
  const base = mockBackend()
  spy?.(base)
  return combinedBackend(base)
}

describe('Remote servers (decision 0031)', () => {
  beforeEach(() => history.replaceState(null, '', '/?peers=on'))
  afterEach(() => history.replaceState(null, '', '/'))

  it('groups the sidebar by server, and says why one is offline', async () => {
    render(App, { props: { backend: withPeers() } })
    const workshop = await screen.findByRole('region', { name: 'Sessions on workshop' })
    expect(await within(workshop).findByText('Nightly build keeps timing out')).toBeInTheDocument()
    expect(screen.getByText('This PC')).toBeInTheDocument()
    const studio = screen.getByRole('region', { name: 'Sessions on studio' })
    expect(within(studio).getByText("Can't reach studio: connection timed out", { selector: 'p' })).toBeInTheDocument()
  })

  it('shows the folder of a session on another PC on the File tab', async () => {
    render(App, { props: { backend: withPeers() } })
    await fireEvent.click(await screen.findByText('Nightly build keeps timing out'))
    const open = await screen.findByRole('button', { name: /Open folder/ })
    expect(open).not.toHaveAttribute('aria-disabled')
    // The folder is on the other PC: its files show on the File tab.
    await fireEvent.click(open)
    expect(await screen.findByRole('tab', { name: /File/, selected: true })).toBeInTheDocument()
  })

  it('lists paired servers in Settings, and removes one after asking', async () => {
    let remove: MockInstance<Backend['removeRemoteServer']> | undefined
    render(App, { props: { backend: withPeers(b => (remove = vi.spyOn(b, 'removeRemoteServer'))) } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'Remote access' }))
    const list = await within(dialog).findByRole('list', { name: 'Paired servers' })
    expect(within(list).getByText('Connected')).toBeInTheDocument()
    await fireEvent.click(within(list).getAllByRole('button', { name: 'Remove' })[1]!)
    const ask = await screen.findByRole('dialog', { name: 'Remove studio?' })
    await fireEvent.click(within(ask).getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith('studio.tail2ebd58.ts.net:9871'))
  })

  it('folds each group, keeps each group’s archived sessions under it, and hides them when asked', async () => {
    localStorage.removeItem('uncli-sidebar-groups')
    render(App, { props: { backend: withPeers() } })
    const here = await screen.findByRole('region', { name: 'Sessions on This PC' })
    const workshop = await screen.findByRole('region', { name: 'Sessions on workshop' })
    await within(workshop).findByText('Nightly build keeps timing out')
    // This PC's archived session is under This PC, not the server.
    await fireEvent.click(within(here).getByRole('button', { name: 'Archived (1)' }))
    expect(within(here).getByRole('list', { name: 'Archived sessions on This PC' })).toHaveTextContent('Compare three standing desks')
    expect(within(workshop).getByRole('button', { name: 'No archived sessions' })).toBeDisabled()
    // The toggle is pressed while they show; hidden, they're gone and it isn't.
    const show = within(here).getByRole('button', { name: 'Show archived sessions (1)' })
    expect(show).toHaveAttribute('aria-pressed', 'true')
    expect(show).toHaveAttribute('title', 'Hide archived sessions')
    await fireEvent.click(show)
    expect(within(here).queryByRole('button', { name: 'Archived (1)' })).toBeNull()
    expect(show).toHaveAttribute('aria-pressed', 'false')
    expect(show).toHaveAttribute('title', 'Show archived sessions (1)')
    // Folded, the server's sessions are out of the way, and it's remembered.
    const head = within(workshop).getByRole('button', { name: /workshop/i, expanded: true })
    await fireEvent.click(head)
    expect(within(workshop).queryByText('Nightly build keeps timing out')).toBeNull()
    expect(JSON.parse(localStorage.getItem('uncli-sidebar-groups') ?? '{}')['workshop.tail2ebd58.ts.net:9871']).toMatchObject({ collapsed: true })
    localStorage.removeItem('uncli-sidebar-groups')
  })
})
