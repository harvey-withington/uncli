import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Handlers } from '@goodegg/uncli-chat/lib/api'
import { AppStore } from '../stores/app.svelte'
import { openTab } from './settings.testutil'

describe('Notifications', () => {
  it('Settings saves which notifications to show and shows a test', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    const test = vi.spyOn(backend, 'testNotification')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'Application' }))
    const select = within(dialog).getByRole('combobox', { name: 'Notifications' })
    expect(select).toHaveValue('all')
    expect(within(select).getAllByRole('option').map(o => o.textContent)).toEqual([
      'When a session finishes or needs approval', 'Only when a session needs approval', 'Off',
    ])
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Show a test' }))
    expect(test).toHaveBeenCalled()
    await fireEvent.change(select, { target: { value: 'off' } })
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ notifications: 'off' })))
    expect(within(dialog).getByRole('button', { name: 'Show a test' })).toBeDisabled()
  })

  it('Settings saves starting with Windows', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'Application' }))
    expect(within(dialog).getByText(/keeps UNCLI running in the tray/)).toBeInTheDocument()
    const box = within(dialog).getByRole('checkbox', { name: 'Start with Windows, minimised to the tray' })
    expect(box).not.toBeChecked()
    await fireEvent.click(box)
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ startWithWindows: true })))
  })

  it('Settings saves carrying on answers a restart cut off, off to start with', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'Application' }))
    const box = within(dialog).getByRole('checkbox', { name: 'Carry on answers cut off by a restart' })
    expect(box).not.toBeChecked()
    expect(box).toHaveAccessibleDescription(/Answers you stopped yourself stay stopped/)
    await fireEvent.click(box)
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ resumeCutOff: true })))
  })

  it('a clicked notification opens its session on the latest page', async () => {
    const backend = mockBackend()
    let handlers: Handlers | null = null
    const subscribe = backend.subscribe.bind(backend)
    backend.subscribe = h => { handlers = h; return subscribe(h) }
    const s = new AppStore(backend)
    await s.init()
    const other = s.sessions.find(x => x.id !== s.currentId)
    expect(other).toBeTruthy()
    handlers!.notifyOpen?.(other!.id)
    await waitFor(() => expect(s.currentId).toBe(other!.id))
    expect(s.currentIndex).toBe(Math.max(0, s.currentPages.length - 1))
    handlers!.notifyOpen?.('') // the tray icon: stays where it is
    expect(s.currentId).toBe(other!.id)
  })
})
