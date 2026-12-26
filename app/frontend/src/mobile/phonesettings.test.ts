import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import type { Backend, Handlers } from '@goodegg/uncli-chat/lib/api'
import { mockBackend } from '@goodegg/uncli-client/mock'
import MobileApp from './MobileApp.svelte'
import { openTab as unfoldTab } from '../components/settings.testutil'

// The PC's settings from a paired phone (decision 0058).
function phoneBackend(): Backend {
  return { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http', canSetUp: true }
}

async function openTab(backend: Backend, name: string) {
  render(MobileApp, { props: { backend } })
  await screen.findByRole('list', { name: 'Sessions' })
  await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
  await unfoldTab(screen.getByRole('tab', { name }))
}

afterEach(() => {
  history.replaceState(null, '', '/')
  localStorage.clear()
})

describe('the PC’s settings on the phone', () => {
  it('shows the safe list of a session chosen there, and sets what happens with the unknown', async () => {
    const backend = phoneBackend()
    const list = vi.spyOn(backend, 'safeList')
    const save = vi.spyOn(backend, 'setPreferences')
    await openTab(backend, 'Approvals')
    const pick = screen.getByRole('combobox', { name: 'Session' }) as HTMLSelectElement
    await waitFor(() => expect(list).toHaveBeenCalledWith(pick.value))
    const other = [...pick.options].find(o => o.value !== pick.value)!
    await fireEvent.change(pick, { target: { value: other.value } })
    await waitFor(() => expect(list).toHaveBeenLastCalledWith(other.value))
    const unknown = document.getElementById('unknown-commands') as HTMLSelectElement
    await fireEvent.change(unknown, { target: { value: 'ask' } })
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ unknownCommands: 'ask' })))
    expect(screen.getByRole('heading', { name: 'Decision model' })).toBeInTheDocument()
  })

  it('takes what the PC changed meanwhile, so saving doesn’t put the old back', async () => {
    const backend = phoneBackend()
    let handlers: Handlers | null = null
    const subscribe = backend.subscribe.bind(backend)
    backend.subscribe = h => { handlers = h; return subscribe(h) }
    const save = vi.spyOn(backend, 'setPreferences')
    const { preferences } = await backend.bootstrap()
    await openTab(backend, 'General')
    handlers!.preferencesChanged?.({ ...preferences, promptCache: '1h' })
    await fireEvent.change(screen.getByRole('combobox', { name: 'Editor' }), { target: { value: 'vscode' } })
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ editor: 'vscode', promptCache: '1h' })))
  })

  it('pairs the PC with another server, and removes one', async () => {
    history.replaceState(null, '', '/?peers=on')
    const backend = phoneBackend()
    const add = vi.spyOn(backend, 'addRemoteServer').mockResolvedValue({ key: 'x:9871', url: 'https://x:9871', name: 'x', device: 'd', state: 'online' })
    const remove = vi.spyOn(backend, 'removeRemoteServer')
    await openTab(backend, 'Remote access')
    const list = await screen.findByRole('list', { name: 'Paired servers' })
    expect(screen.getByRole('textbox', { name: 'The PC’s name there' })).toHaveValue('DEVIANT')
    await fireEvent.input(screen.getByRole('textbox', { name: 'Pairing link' }), { target: { value: 'https://x.tail0000.ts.net:9871/m/#pair=K7QWM3XRP2' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Pair' }))
    await waitFor(() => expect(add).toHaveBeenCalledWith('https://x.tail0000.ts.net:9871/m/#pair=K7QWM3XRP2', 'DEVIANT'))
    expect(await screen.findByText('Paired with x. Its sessions show in the PC’s window.')).toBeInTheDocument()
    await fireEvent.click(within(within(list).getByText('studio').closest('li') as HTMLElement).getByRole('button', { name: 'Remove' }))
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Remove studio?' })).getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith('studio.tail2ebd58.ts.net:9871'))
    await waitFor(() => expect(within(list).queryByText('studio')).toBeNull())
  })
})
