import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'

async function settingsTab(name: string) {
  await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
  const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
  await fireEvent.click(settings.getByRole('tab', { name }))
  return settings
}

describe('The plugin hub', () => {
  afterEach(() => history.replaceState(null, '', '/'))

  it('lists the community plugins with how they were reported, and installs, reports on and removes one', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = mockBackend()
    const refresh = vi.spyOn(backend, 'pluginHub')
    const openURL = vi.spyOn(backend, 'openURL')
    render(App, { props: { backend } })
    const settings = await settingsTab('Plugins')
    const hub = within(settings.getByRole('region', { name: 'Plugin hub' }))
    expect(settings.queryByRole('region', { name: /Grok Build/ })).not.toBeInTheDocument() // the providers are on their own tab

    // UNCLI's own copy first, then the hub's.
    const row = (name: string) => within(hub.getByText(name).closest('li') as HTMLElement)
    await hub.findByText('Codex')
    const codex = row('Codex')
    expect(codex.getByText('Tested')).toBeInTheDocument()
    expect(codex.getByText(/3 worked, 0 didn't/)).toBeInTheDocument()
    await waitFor(() => expect(refresh).toHaveBeenCalledWith(true))
    expect(await hub.findByText(/Read from the hub just now/)).toBeInTheDocument()
    expect(row('OpenCode').getByText('Untested')).toBeInTheDocument()
    expect(row('Gemini CLI').getByText('Broken')).toBeInTheDocument()
    expect(row('goose').getByText('Not for this computer')).toBeInTheDocument()
    expect(row('Grok Build').getByRole('button', { name: 'Update' })).toBeInTheDocument()

    // Installed: listed under AI Providers at once, disabled until enabled.
    await fireEvent.click(codex.getByRole('button', { name: 'Install' }))
    expect(await screen.findByText(/Codex installed. Enable it under AI Providers/)).toBeInTheDocument()
    await waitFor(() => expect(row('Codex').getByText('Installed')).toBeInTheDocument())
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(await settings.findByRole('region', { name: /^Codex/ }))
    expect(section.getByRole('button', { name: 'Enable Codex' })).toBeInTheDocument()

    // Reporting opens the hub's form, filled in.
    await fireEvent.click(section.getByRole('button', { name: "It doesn't work" }))
    await waitFor(() => expect(openURL).toHaveBeenCalledWith(expect.stringContaining('template=report.yml&plugin=codex&works=No')))
    await fireEvent.click(section.getByRole('button', { name: 'Share to the hub' }))
    await waitFor(() => expect(openURL).toHaveBeenCalledWith(expect.stringContaining('template=plugin.yml')))

    // Removed, after asking.
    await fireEvent.click(section.getByRole('button', { name: 'Remove' }))
    const confirm = within(await screen.findByRole('dialog', { name: 'Remove Codex?' }))
    await fireEvent.click(confirm.getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(settings.queryByRole('region', { name: /^Codex/ })).not.toBeInTheDocument())
    await fireEvent.click(settings.getByRole('tab', { name: 'Plugins' }))
    const again = within(settings.getByRole('region', { name: 'Plugin hub' }))
    await waitFor(() => expect(within(again.getByText('Codex').closest('li') as HTMLElement).getByRole('button', { name: 'Install' })).toBeInTheDocument())
  })

  it('offers a plugin its update in its own section', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = mockBackend()
    const install = vi.spyOn(backend, 'installHubPlugin')
    render(App, { props: { backend } })
    const settings = await settingsTab('AI Providers')
    const grok = within(settings.getByRole('region', { name: /Grok Build/ }))
    expect(await grok.findByText('The plugin hub has a newer version of the Grok Build plugin.')).toBeInTheDocument()
    await fireEvent.click(grok.getByRole('button', { name: 'Update the plugin' }))
    expect(install).toHaveBeenCalledWith('grok')
    expect(await screen.findByText(/Grok Build plugin updated/)).toBeInTheDocument()
    expect(await grok.findByRole('button', { name: 'Enable Grok Build' })).toBeInTheDocument()
  })

  it('offers only removing a plugin that can\'t be used', async () => {
    history.replaceState(null, '', '/?plugins')
    render(App, { props: { backend: mockBackend() } })
    const settings = await settingsTab('AI Providers')
    const broken = within(settings.getByRole('region', { name: /half-done/ }))
    expect(broken.getByRole('button', { name: 'Remove' })).toBeInTheDocument()
    expect(broken.queryByRole('button', { name: 'It works' })).not.toBeInTheDocument()
  })
})
