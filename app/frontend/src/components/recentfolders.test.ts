import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import App from '../App.svelte'
import { combinedBackend } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'

// The new session dialog's recent folders (lib/recentfolders): the
// folders its place's sessions used last, by name, the path as tooltip.
afterEach(() => history.replaceState(null, '', '/'))

async function openOnCode() {
  await fireEvent.click(await screen.findByRole('button', { name: /New session/ }))
  const dialog = within(await screen.findByRole('dialog', { name: 'New session' }))
  await fireEvent.click(await dialog.findByRole('radio', { name: /^Code/ }))
  return dialog
}

describe('recent folders in New session', () => {
  it('offers this PC’s recent folders by name, and one click chooses one', async () => {
    render(App, { props: { backend: mockBackend() } })
    const dialog = await openOnCode()
    const recent = within(await dialog.findByRole('group', { name: 'Recent folders' }))
    const cowork = recent.getByRole('button', { name: 'cowork' })
    expect(cowork).toHaveAttribute('title', 'C:\\Users\\you\\cowork')
    expect(cowork).toHaveAttribute('aria-pressed', 'false')
    await fireEvent.click(cowork)
    expect(await dialog.findByText('C:\\Users\\you\\cowork')).toBeInTheDocument()
    expect(cowork).toHaveAttribute('aria-pressed', 'true')
    // Chat's own folders aren't projects.
    expect(recent.queryByRole('button', { name: /scratch|chat/ })).toBeNull()
  })

  it('offers a paired PC’s own recent folders when the session starts there', async () => {
    history.replaceState(null, '', '/?peers=on')
    render(App, { props: { backend: combinedBackend(mockBackend()) } }) // with the paired PCs, as the app runs it
    // Its sessions come once it's connected, as on the sidebar.
    expect(await screen.findByText('Nightly build keeps timing out', {}, { timeout: 5000 })).toBeInTheDocument()
    const dialog = await openOnCode()
    await fireEvent.change(dialog.getByRole('combobox', { name: 'Where' }), { target: { value: 'workshop.tail2ebd58.ts.net:9871' } })
    await fireEvent.click(await dialog.findByRole('radio', { name: /^Code/ }))
    await waitFor(() => expect(within(dialog.getByRole('group', { name: 'Recent folders' })).getByRole('button', { name: 'uncli' })).toHaveAttribute('title', 'D:\\builds\\uncli'))
    expect(within(dialog.getByRole('group', { name: 'Recent folders' })).queryByRole('button', { name: 'cowork' })).toBeNull()
  })
})
