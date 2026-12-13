import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openAt, useFolder } from './browse.testutil'

// The mock's folders are repositories on main, but those under Documents.
describe('A session in a git worktree', () => {
  const lastDialog = async () => within((await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement)
  const demo = 'C:\\Users\\you\\projects\\demo'

  it('is offered once the folder is in a repository, needs a branch, and can go with the session', async () => {
    const backend = mockBackend({ empty: true })
    openAt(backend, demo)
    const create = vi.spyOn(backend, 'createSession')
    const remove = vi.spyOn(backend, 'remove')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = await lastDialog()
    // No folder yet: shown, disabled, saying why.
    const tick = dialog.getByRole('checkbox', { name: 'Work in a new git worktree' })
    expect(tick).toBeDisabled()
    expect(dialog.getByText(/^Choose a folder first/)).toBeInTheDocument()

    await fireEvent.click(dialog.getByRole('button', { name: /Choose/ }))
    await useFolder()
    await waitFor(() => expect(tick).toBeEnabled())
    expect(dialog.getByText(new RegExp(`so ${demo.replaceAll('\\', '\\\\')} stays as it is \\(on main\\)`))).toBeInTheDocument()
    const start = dialog.getByRole('button', { name: 'Start session' })
    expect(start).toBeEnabled()
    await fireEvent.click(tick)
    expect(start).toBeDisabled() // until the branch has a name
    await fireEvent.input(dialog.getByRole('textbox', { name: 'Branch for the worktree' }), { target: { value: ' rebuild ' } })
    await fireEvent.click(start)
    await waitFor(() => expect(create).toHaveBeenCalledWith('code', demo, 'opus', '', '', null, { worktree: 'rebuild' }))
    expect(await screen.findByText(new RegExp(`worktree of ${demo.replaceAll('\\', '\\\\')}`))).toBeInTheDocument()

    // Deleting it offers to remove the worktree, off to start with.
    await fireEvent.click(screen.getAllByRole('button', { name: 'Delete' })[0]!)
    const ask = within(await screen.findByRole('dialog', { name: 'Delete this session?' }))
    const also = ask.getByRole('checkbox', { name: 'Also remove its git worktree (the branch rebuild is kept)' })
    expect(also).not.toBeChecked()
    await fireEvent.click(also)
    await fireEvent.click(ask.getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(expect.any(String), { removeWorktree: true }))
  })

  it('says why not for a folder that is no repository, and deletes other sessions as before', async () => {
    const backend = mockBackend()
    openAt(backend, 'C:\\Users\\you\\Documents')
    const remove = vi.spyOn(backend, 'remove')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /New session/ }))
    const dialog = await lastDialog()
    await fireEvent.click(dialog.getByRole('radio', { name: /Co-work/ }))
    await fireEvent.click(dialog.getByRole('button', { name: /Choose/ }))
    await useFolder()
    expect(await dialog.findByText(/^This folder isn't in a git repository/)).toBeInTheDocument()
    expect(dialog.getByRole('checkbox', { name: 'Work in a new git worktree' })).toBeDisabled()
    await fireEvent.click(dialog.getByRole('button', { name: 'Cancel' }))

    await fireEvent.click(screen.getAllByRole('button', { name: 'Delete' })[0]!)
    const ask = within(await screen.findByRole('dialog', { name: 'Delete this session?' }))
    expect(ask.queryByRole('checkbox')).not.toBeInTheDocument()
    await fireEvent.click(ask.getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith(expect.any(String)))
  })
})
