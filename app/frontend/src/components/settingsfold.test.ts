import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import MobileApp from '../mobile/MobileApp.svelte'

const forget = () => { localStorage.clear(); history.replaceState(null, '', '/') }
beforeEach(forget)
afterEach(forget)

async function settings(tab: string) {
  render(App, { props: { backend: mockBackend() } })
  await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }))
  await fireEvent.click(dialog.getByRole('tab', { name: tab }))
  return dialog
}

type Dialog = Awaited<ReturnType<typeof settings>>
const heads = (d: Dialog): HTMLElement[] => d.getAllByRole('button').filter((b: HTMLElement) => b.closest('h3'))
const open = (d: Dialog) => heads(d).filter(b => b.getAttribute('aria-expanded') === 'true').map(b => b.textContent?.trim())

describe("Settings' sections", () => {
  it('start folded, each saying what is set, and open one at a time', async () => {
    const d = await settings('General')
    expect(heads(d).map(b => b.textContent?.trim())).toEqual(['Appearance', 'Editor', 'Quick tasks', 'Smart Bookmark'])
    expect(open(d)).toEqual([])
    expect(d.getByRole('button', { name: 'Appearance' })).toHaveAccessibleDescription('Follow the system')
    expect(d.queryByRole('combobox', { name: 'Theme' })).toBeNull()

    await fireEvent.click(d.getByRole('button', { name: 'Appearance' }))
    await fireEvent.change(d.getByRole('combobox', { name: 'Theme' }), { target: { value: 'dark' } })
    await fireEvent.click(d.getByRole('button', { name: 'Editor' }))
    expect(open(d)).toEqual(['Editor'])
    expect(d.getByRole('button', { name: 'Appearance' })).toHaveAccessibleDescription('Dark')
    await fireEvent.click(d.getByRole('button', { name: 'Editor' }))
    expect(open(d)).toEqual([])
  })

  it('open many at once when told to, which is remembered', async () => {
    const d = await settings('General')
    const mode = d.getByRole('button', { name: 'One section at a time' })
    expect(mode).toHaveAttribute('aria-pressed', 'true')
    await fireEvent.click(mode)
    expect(mode).toHaveAttribute('aria-pressed', 'false')
    expect(localStorage.getItem('uncli-settings-fold')).toBe('multi')
    await fireEvent.click(d.getByRole('button', { name: 'Quick tasks' }))
    await fireEvent.click(d.getByRole('button', { name: 'Editor' }))
    expect(open(d)).toEqual(['Editor', 'Quick tasks'])
    // Back to one: the topmost stays.
    await fireEvent.click(mode)
    expect(open(d)).toEqual(['Editor'])
  })

  it('all open and all fold, whatever the mode', async () => {
    const d = await settings('Application')
    await fireEvent.click(d.getByRole('button', { name: 'Expand all' }))
    expect(open(d)).toHaveLength(3)
    await fireEvent.click(d.getByRole('button', { name: 'Collapse all' }))
    expect(open(d)).toEqual([])
  })

  it('stay as they were on another tab, and keep what is being typed', async () => {
    const d = await settings('Remote access')
    await fireEvent.click(d.getByRole('button', { name: 'Remote servers' }))
    const link = d.getByRole('textbox', { name: 'Pairing link' })
    await fireEvent.input(link, { target: { value: 'half a li' } })
    await fireEvent.click(d.getByRole('button', { name: 'Remote access' }))
    expect(open(d)).toEqual(['Remote access'])
    await fireEvent.click(d.getByRole('button', { name: 'Remote servers' }))
    expect(d.getByRole('textbox', { name: 'Pairing link' })).toHaveValue('half a li')
    await fireEvent.click(d.getByRole('tab', { name: 'General' }))
    expect(open(d)).toEqual([])
    await fireEvent.click(d.getByRole('tab', { name: 'Remote access' }))
    expect(open(d)).toEqual(['Remote servers'])
  })

  it('don’t fold when a tab has only one', async () => {
    const d = await settings('Plugins')
    expect(d.getByRole('heading', { name: 'Plugin hub' })).toBeInTheDocument()
    expect(heads(d)).toEqual([])
    expect(d.queryByRole('toolbar', { name: 'Fold the sections' })).toBeNull()
    expect(await d.findByRole('button', { name: 'Check the hub' })).toBeInTheDocument()
  })

  it('fold on the phone too, with its own', async () => {
    const backend = { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http' as const, canSetUp: true }
    render(MobileApp, { props: { backend } })
    await screen.findByRole('list', { name: 'Sessions' })
    await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
    const d = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(d.getByRole('tab', { name: 'Remote access' }))
    await waitFor(() => expect(heads(d).map(b => b.textContent?.trim())).toEqual(['This device', 'Pairing', 'Remote access', 'Remote servers']))
    await fireEvent.click(d.getByRole('button', { name: 'Pairing' }))
    expect(d.getByRole('textbox', { name: 'Nickname for the PC' })).toBeInTheDocument()
  })
})
