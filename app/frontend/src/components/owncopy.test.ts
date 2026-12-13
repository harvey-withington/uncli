import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openAt, useFolder } from './browse.testutil'

describe('A session with a copy of its container to itself', () => {
  it('is offered once a container is chosen, and the session says so', async () => {
    history.replaceState(null, '', '/?containers=built')
    const backend = mockBackend({ empty: true })
    openAt(backend, 'C:\\Users\\you\\projects\\demo')
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = within((await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement)
    await fireEvent.click(dialog.getByRole('button', { name: /Choose/ }))
    await useFolder()
    // On this computer there's nothing to copy: shown, disabled, saying why.
    const tick = await dialog.findByRole('checkbox', { name: 'Give it a fresh copy of the container' })
    expect(tick).toBeDisabled()
    expect(dialog.getByText(/^Choose a container to run in first/)).toBeInTheDocument()

    await fireEvent.change(dialog.getByRole('combobox', { name: 'Run in' }), { target: { value: 'sandbox' } })
    await waitFor(() => expect(tick).toBeEnabled())
    expect(dialog.getByText(/^The session gets a copy of Sandbox to itself/)).toBeInTheDocument()
    await fireEvent.click(tick)
    await fireEvent.click(dialog.getByRole('button', { name: 'Start session' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith('code', expect.any(String), 'opus', 'sandbox', '', null, { ownCopy: true }))
    expect(await screen.findByText(/in its own copy of the Sandbox container/)).toBeInTheDocument()
  })
})
