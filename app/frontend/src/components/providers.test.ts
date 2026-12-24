import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'

async function newSession() {
  await fireEvent.click(await screen.findByRole('button', { name: /New session/ }))
  return within(await screen.findByRole('dialog', { name: 'New session' }))
}

describe('A second AI provider', () => {
  afterEach(() => history.replaceState(null, '', '/'))

  it('starts a session on it, with its own models, and says which containers it has no build for', async () => {
    history.replaceState(null, '', '/?containers=built')
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    const dialog = await newSession()
    const provider = dialog.getByRole('combobox', { name: 'AI provider' })
    expect(within(provider).getAllByRole('option').map(o => o.textContent)).toEqual(['Claude Code', 'Antigravity CLI'])
    expect(dialog.getByRole('combobox', { name: 'Run in' })).toBeInTheDocument()

    await fireEvent.change(provider, { target: { value: 'antigravity' } })
    const model = dialog.getByRole('combobox', { name: 'Model' })
    expect(within(model).getAllByRole('option').map(o => o.textContent)).toEqual(['Gemini 4 Neon (High)', 'Gemini 4 Hydrogen (Low)', 'Gemini 4 Carbon (High)'])
    // Its CLI has no Alpine build: shown, not offered, saying so.
    expect(dialog.getByRole('option', { name: 'Sandbox (not for Antigravity CLI)' })).toBeDisabled()
    expect(dialog.getByRole('combobox', { name: 'Run in' })).toBeDisabled()
    expect(dialog.getByText("Antigravity CLI has no build for Alpine Linux, so it can't run in Sandbox. It runs in containers on Ubuntu.")).toBeInTheDocument()
    await fireEvent.change(model, { target: { value: 'gemini-4-hydrogen-low' } })
    await fireEvent.click(dialog.getByRole('button', { name: /Start/ }))
    await waitFor(() => expect(create).toHaveBeenCalledWith('chat', '', 'gemini-4-hydrogen-low', '', 'antigravity', ['tools'])) // a Chat shares the user's MCP servers, as on Claude Code

    // Its session's model picker offers its models, and its text names it.
    const picker = await screen.findByRole('combobox', { name: /Model/ })
    expect(within(picker).getAllByRole('option').map(o => o.textContent)).toContain('Gemini 4 Carbon (High)')
    expect(within(picker).queryByRole('option', { name: 'Sonnet' })).not.toBeInTheDocument()
  })

  it('runs in a container, signed in once for all of them', async () => {
    history.replaceState(null, '', '/?containers=both&agy=signedout')
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    let dialog = await newSession()
    const choose = async () => {
      await fireEvent.change(dialog.getByRole('combobox', { name: 'AI provider' }), { target: { value: 'antigravity' } })
      const runIn = dialog.getByRole('combobox', { name: 'Run in' })
      expect(within(runIn).getAllByRole('option').map(o => o.textContent)).toEqual(['This computer', 'Sandbox', 'Sandbox (Alpine) (not for Antigravity CLI)'])
      await fireEvent.change(runIn, { target: { value: 'sandbox-ubuntu' } })
    }
    await choose()
    expect(dialog.getByText(/^Antigravity CLI isn't signed in for containers yet/)).toBeInTheDocument()
    await fireEvent.click(dialog.getByRole('button', { name: 'Sign in for containers' }))

    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    const section = within(await settings.findByRole('region', { name: 'Antigravity CLI' }))
    await fireEvent.click(await section.findByRole('button', { name: 'Sign in for containers' }))
    await fireEvent.input(await section.findByRole('textbox', { name: /code/i }), { target: { value: 'good-code' } })
    await fireEvent.click(section.getByRole('button', { name: 'Finish sign-in' }))
    expect(await section.findByText(/^Signed in for every container/)).toBeInTheDocument()
    // The PC's own CLI is still signed out: they're two sign-ins.
    expect(section.queryByText(/Signed in with your Google account/)).not.toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Close' }))

    dialog = await newSession()
    await choose()
    expect(dialog.queryByText(/isn't signed in for containers yet/)).not.toBeInTheDocument()
    await fireEvent.click(dialog.getByRole('button', { name: /Start/ }))
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0]?.slice(3, 5)).toEqual(['sandbox-ubuntu', 'antigravity'])
  })

  it('signs out of containers, and says when a CLI has no build for them', async () => {
    history.replaceState(null, '', '/?containers=both&plugins')
    const backend = mockBackend()
    await backend.submitLoginCode('antigravity@containers', 'good-code')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const agy = within(settings.getByRole('region', { name: 'Antigravity CLI' }))
    await fireEvent.click(await agy.findByRole('button', { name: 'Sign out' }))
    expect(await agy.findByRole('button', { name: 'Sign in for containers' })).toBeEnabled()
    expect(within(settings.getByRole('region', { name: /Grok Build/ })).getByText(/^Grok Build can't run in a container/)).toBeInTheDocument()
    await fireEvent.click(settings.getByRole('tab', { name: 'Containers' }))
    expect(settings.getAllByText("Can't run Antigravity CLI or Grok Build")).toHaveLength(2) // the Alpine ones
    expect(settings.getByText("Can't run Grok Build")).toBeInTheDocument()
    expect(settings.getByText("Antigravity CLI isn't signed in for containers yet.")).toBeInTheDocument()
  })

  it("can't start on a provider that isn't set up, and says where to set it up", async () => {
    history.replaceState(null, '', '/?agy=none')
    render(App, { props: { backend: mockBackend() } })
    const dialog = await newSession()
    const provider = dialog.getByRole('combobox', { name: 'AI provider' })
    expect(within(provider).getByRole('option', { name: 'Antigravity CLI (not set up)' })).toBeInTheDocument()
    await fireEvent.change(provider, { target: { value: 'antigravity' } })
    expect(dialog.getByText(/Antigravity CLI isn't installed yet/)).toBeInTheDocument()
    expect(dialog.getByRole('button', { name: /Start/ })).toBeDisabled()

    await fireEvent.click(dialog.getByRole('button', { name: 'Set up under AI Providers' }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await waitFor(() => expect(settings.getByRole('tab', { name: 'AI Providers' })).toHaveAttribute('aria-selected', 'true'))
    const section = within(settings.getByRole('region', { name: 'Antigravity CLI' }))
    await fireEvent.click(section.getByRole('button', { name: 'Install Antigravity CLI 1.5.23' }))
    expect(await section.findByText(/Signed in with your Google account/, {}, { timeout: 3000 })).toBeInTheDocument()
  })

  it('shows what a plugin would run, offers it only once enabled, and lists a broken one with its error', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = mockBackend()
    const enable = vi.spyOn(backend, 'enablePlugin')
    render(App, { props: { backend } })

    // Not offered for a session while disabled, nor the broken one.
    let dialog = await newSession()
    const names = () => within(dialog.getByRole('combobox', { name: 'AI provider' })).getAllByRole('option').map(o => o.textContent)
    expect(names()).toEqual(['Claude Code', 'Antigravity CLI', 'Grok Build (not set up)'])
    await fireEvent.click(dialog.getByRole('button', { name: 'Cancel' }))

    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(settings.getByRole('region', { name: /Example CLI/ }))
    expect(section.getByText('Plugin')).toBeInTheDocument()
    expect(section.getByText(/It does nothing until you enable it/)).toBeInTheDocument()
    expect(section.getByText('downloads.example.com')).toBeInTheDocument()
    expect(section.getByText('example --state={state} --json --yes-to-all')).toBeInTheDocument()
    expect(section.getByText(/switches off Example CLI's own permission checks/)).toBeInTheDocument()
    expect(section.queryByRole('button', { name: /Install/ })).not.toBeInTheDocument()

    const broken = within(settings.getByRole('region', { name: /half-done/ }))
    expect(broken.getByRole('alert')).toHaveTextContent("This plugin can't be used: provider.yaml: launch.args is empty")

    await fireEvent.click(section.getByRole('button', { name: 'Enable Example CLI' }))
    const confirm = within(await screen.findByRole('dialog', { name: 'Enable Example CLI?' }))
    await fireEvent.click(confirm.getByRole('button', { name: 'Enable Example CLI' }))
    await waitFor(() => expect(enable).toHaveBeenCalledWith('example-cli', 'abc123'))
    await fireEvent.click(await section.findByRole('button', { name: 'Install Example CLI 0.4.2' }))
    expect(await section.findByRole('button', { name: 'Disable Example CLI' })).toBeInTheDocument()

    await fireEvent.click(settings.getByRole('button', { name: 'Close' }))
    dialog = await newSession()
    expect(names()).toEqual(['Claude Code', 'Antigravity CLI', 'Example CLI', 'Grok Build (not set up)'])
  })

  it('signs a CLI in with a device code, and notices when it has', async () => {
    history.replaceState(null, '', '/?plugins')
    const backend = mockBackend()
    const start = vi.spyOn(backend, 'signIn')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(settings.getByRole('region', { name: /Grok Build/ }))
    expect(section.getByText(/Grok Build signs in on a web page/)).toBeInTheDocument()
    await fireEvent.click(section.getByRole('button', { name: 'Sign in' }))
    expect(start).toHaveBeenCalledWith('grok')
    expect(await section.findByText('ABCD-1234')).toBeInTheDocument()
    expect(section.getByRole('button', { name: 'Open it again' })).toBeInTheDocument()
    // Approved elsewhere: it says so by itself, and the code goes.
    expect(await section.findByText(/Signed in with your Grok account/, {}, { timeout: 3000 })).toBeInTheDocument()
    await waitFor(() => expect(section.queryByText('ABCD-1234')).not.toBeInTheDocument(), { timeout: 4000 })
  })

  it('signs any CLI in by link and code, not only the first', async () => {
    history.replaceState(null, '', '/?agy=signedout')
    const backend = mockBackend()
    const finish = vi.spyOn(backend, 'submitLoginCode')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(settings.getByRole('region', { name: 'Antigravity CLI' }))
    expect(section.getByText('Not signed in to Google.')).toBeInTheDocument()
    await fireEvent.click(section.getByRole('button', { name: 'Sign in' }))
    await fireEvent.input(await section.findByRole('textbox', { name: 'Code from the sign-in page' }), { target: { value: 'good-code' } })
    await fireEvent.click(section.getByRole('button', { name: 'Finish sign-in' }))
    expect(await section.findByText('Signed in with your Google account.')).toBeInTheDocument()
    expect(finish).toHaveBeenCalledWith('antigravity', 'good-code')
  })

  it('opens its CLI in a terminal to sign in, and notices when it has', async () => {
    history.replaceState(null, '', '/?plugins&example=signedout')
    const backend = mockBackend()
    const status = vi.spyOn(backend, 'providerStatus')
    const terminal = vi.spyOn(backend, 'signInTerminal')
    const reveal = vi.spyOn(backend, 'revealCLI')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await fireEvent.click(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(settings.getByRole('region', { name: /Example CLI/ }))
    expect(section.getByText(/Not signed in. Example CLI signs in in its own window/)).toBeInTheDocument()
    // Its containers have a sign-in of their own, which it can do without.
    expect(await section.findByText(/^Example CLI works in a container without signing in/)).toBeInTheDocument()
    expect(section.getByRole('button', { name: 'Sign in for containers in a terminal' })).toBeDisabled()
    await fireEvent.click(section.getByRole('button', { name: 'Check again' }))
    await waitFor(() => expect(status).toHaveBeenCalledWith('example-cli', true))
    await fireEvent.click(section.getByRole('button', { name: 'Show Example CLI in its folder' }))
    expect(reveal).toHaveBeenCalledWith('example-cli')

    await fireEvent.click(section.getByRole('button', { name: 'Sign in in a terminal' }))
    expect(terminal).toHaveBeenCalledWith('example-cli')
    expect(await section.findByText(/is open in a terminal window/)).toBeInTheDocument()
    // Signed in there: it says so by itself.
    expect(await section.findByText('Signed in with your Example account.', {}, { timeout: 3000 })).toBeInTheDocument()
    expect(section.queryByRole('button', { name: /Sign in in a terminal|Open it again/ })).not.toBeInTheDocument()
    // And can be signed in again, for one that's refused all the same.
    await fireEvent.click(section.getByRole('button', { name: 'Sign in again' }))
    expect(terminal).toHaveBeenCalledTimes(2)
    expect(await screen.findByText(/Sign in there, then send your message again/)).toBeInTheDocument()
  })
})
