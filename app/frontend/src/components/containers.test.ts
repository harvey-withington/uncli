import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openAt, useFolder } from './browse.testutil'
import { openTab } from './settings.testutil'

async function openSettings(tab: string) {
  await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
  const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }))
  await openTab(dialog.getByRole('tab', { name: tab }))
  return dialog
}

// Answers Rebuild's question: rebuild.
async function confirmRebuild() {
  const ask = within(await screen.findByRole('dialog', { name: /^Rebuild .+\?$/ }))
  await fireEvent.click(ask.getByRole('button', { name: 'Rebuild' }))
}

describe('Containers', () => {
  afterEach(() => history.replaceState(null, '', '/'))

  // A sign-in runs inside a container: while the only one is being built
  // its buttons are disabled and say what they wait for.
  it('keeps the sign-ins for containers disabled while the container is being built', async () => {
    render(App, { props: { backend: mockBackend() } })
    const settings = await openSettings('Containers')
    await fireEvent.click((await settings.findAllByRole('button', { name: 'Build' }))[0]!)
    expect(await settings.findByText('Downloading…')).toBeInTheDocument()
    await openTab(settings.getByRole('tab', { name: 'AI Providers' }))
    const token = await within(settings.getByRole('region', { name: 'Claude Code' })).findByRole('button', { name: 'Sign in for containers' })
    const account = settings.getByRole('button', { name: 'Sign in to your Claude account' })
    expect(token).toBeDisabled()
    expect(account).toBeDisabled()
    expect(settings.getAllByText("Sandbox is being built. Sign-in runs inside a container: sign in once it's built.")).toHaveLength(2)
    await waitFor(() => expect(token).toBeEnabled(), { timeout: 6000 })
    expect(account).toBeEnabled()
    expect(settings.queryByText(/is being built\. Sign-in runs/)).not.toBeInTheDocument()
  }, 10000)

  it('builds a container, signs its provider in, and offers it for a new session', async () => {
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    expect(await settings.findByText('Sandbox')).toBeInTheDocument()
    expect(settings.getByText(/^Alpine Linux 3\.24 · coreutils · .* · py3-pip$/)).toBeInTheDocument()
    expect(settings.getByText('Shares your memories, MCP servers, and connectors')).toBeInTheDocument()
    expect(settings.getByText(/Your connectors need the whole-account sign-in/)).toBeInTheDocument()
    expect(settings.getByText('Alpine Linux 3.24 · nodejs · npm')).toBeInTheDocument()
    expect(settings.getByText("Claude Code isn't signed in for containers yet.")).toBeInTheDocument()

    await fireEvent.click(settings.getAllByRole('button', { name: 'Build' })[0]!)
    expect(await settings.findByText('Downloading…')).toBeInTheDocument()
    await waitFor(() => expect(settings.getByText('Built')).toBeInTheDocument(), { timeout: 5000 })

    // Sign-in belongs to the provider: the link goes to its tab.
    await fireEvent.click(settings.getByRole('button', { name: 'Sign Claude Code in for containers under AI Providers' }))
    await waitFor(() => expect(settings.getByRole('tab', { name: 'AI Providers' })).toHaveAttribute('aria-selected', 'true'))
    expect(settings.getByRole('heading', { name: 'Claude Code' })).toBeInTheDocument()
    await fireEvent.click(within(settings.getByRole('region', { name: 'Claude Code' })).getByRole('button', { name: 'Sign in for containers' }))
    const code = await settings.findByRole('textbox', { name: 'Code from the sign-in page' })
    expect(settings.getByRole('button', { name: 'Open the link' })).toBeInTheDocument()
    await fireEvent.input(code, { target: { value: 'abc#state' } })
    await fireEvent.click(settings.getByRole('button', { name: 'Finish' }))
    expect(await settings.findByText(/Signed in\. The token is kept in Windows Credential Manager/)).toBeInTheDocument()
    // The whole-account sign-in, for containers that share connectors.
    expect(settings.getByText(/can use this sign-in to reach your account and connectors/)).toBeInTheDocument()
    await fireEvent.click(settings.getByRole('button', { name: 'Sign in to your Claude account' }))
    const code2 = await settings.findByRole('textbox', { name: 'Code from the sign-in page' })
    await fireEvent.input(code2, { target: { value: 'def#state' } })
    await fireEvent.click(settings.getByRole('button', { name: 'Finish' }))
    expect(await settings.findByText(/Signed in to your whole account/)).toBeInTheDocument()
    await openTab(settings.getByRole('tab', { name: 'Containers' }))
    expect(settings.getByText('Claude Code is signed in for containers.')).toBeInTheDocument()
    expect(settings.queryByText(/Your connectors need the whole-account sign-in/)).not.toBeInTheDocument()

    await fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    await fireEvent.click(screen.getByRole('button', { name: /New session/ }))
    const dialog = within(await screen.findByRole('dialog', { name: 'New session' }))
    const runIn = dialog.getByRole('combobox', { name: 'Run in' })
    expect(within(runIn).getAllByRole('option').map(o => o.textContent)).toEqual(['This computer', 'Sandbox'])
    // More folders are for a container, which sees only what it's given.
    const add = dialog.getByRole('button', { name: 'Add a folder…' })
    expect(add).toBeDisabled()
    expect(dialog.getByText(/^For a session in a container.*choose one under Run in/)).toBeInTheDocument()
    await fireEvent.change(runIn, { target: { value: 'sandbox' } })
    expect(add).toBeEnabled()
    await fireEvent.click(dialog.getByRole('button', { name: /Start/ }))
    await waitFor(() => expect(create).toHaveBeenCalledWith('chat', '', expect.any(String), 'sandbox', '', null))
    expect(await screen.findByText(/in the Sandbox container/)).toBeInTheDocument()
  }, 15000)

  it('gives a session in a container more folders, read-only unless set to write', async () => {
    history.replaceState(null, '', '/?containers=built')
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    const demo = 'C:\\Users\\you\\projects\\demo'
    const old = 'D:\\old\\app'
    openAt(backend, demo, demo, old)
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /New session/ }))
    const dialog = within(await screen.findByRole('dialog', { name: 'New session' }))
    await fireEvent.change(await dialog.findByRole('combobox', { name: 'Run in' }), { target: { value: 'sandbox' } })
    const add = dialog.getByRole('button', { name: 'Add a folder…' })
    await fireEvent.click(add)
    await useFolder()
    expect(await dialog.findByText(demo)).toBeInTheDocument()
    expect(dialog.getByText(/^Folders the session can use beside its own/)).toBeInTheDocument()
    // The same folder twice is said, not added.
    await fireEvent.click(add)
    await useFolder()
    expect(await screen.findByText("That folder is already one of the session's.")).toBeInTheDocument()
    await fireEvent.click(add)
    await useFolder()
    await fireEvent.change(await dialog.findByRole('combobox', { name: `Access to ${old}` }), { target: { value: 'rw' } })
    await fireEvent.click(dialog.getByRole('button', { name: `Remove ${demo}` }))
    expect(dialog.queryByText(demo)).not.toBeInTheDocument()
    await fireEvent.click(dialog.getByRole('button', { name: /Start/ }))
    await waitFor(() => expect(create).toHaveBeenCalledWith('chat', '', expect.any(String), 'sandbox', '', null, { folders: [{ path: old, access: 'rw' }] }))
    expect(await screen.findByText(/in the Sandbox container · \+1 folder$/)).toBeInTheDocument()
  })

  it('shows a build at once, so Build can\'t be clicked twice', async () => {
    const backend = mockBackend()
    let release: () => void = () => {}
    const build = vi.spyOn(backend, 'buildContainer').mockImplementation(() => new Promise<void>(r => (release = r)))
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await settings.findByText('Sandbox')
    const button = settings.getAllByRole('button', { name: 'Build' })[0]!
    await fireEvent.click(button)
    expect(button).toBeDisabled()
    expect(settings.getByText('Starting…')).toBeInTheDocument()
    await fireEvent.click(button)
    expect(build).toHaveBeenCalledTimes(1)
    // Started, before any progress arrives: it says so, still disabled.
    release()
    expect(await settings.findByText('Downloading…')).toBeInTheDocument()
    expect(button).toBeDisabled()
  })

  it('when WSL stops responding, says so and stops only its own containers after asking', async () => {
    history.replaceState(null, '', '/?containers=hung')
    const backend = mockBackend()
    const restart = vi.spyOn(backend, 'stopContainers')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    expect(await settings.findByRole('alert')).toHaveTextContent(/WSL isn't responding. Its service/)
    await fireEvent.click(settings.getByRole('button', { name: "Stop UNCLI's containers" }))
    const confirm = within(await screen.findByRole('dialog', { name: "Stop UNCLI's containers?" }))
    expect(confirm.getByText(/Other apps' WSL distros and containers are left alone/)).toBeInTheDocument()
    await fireEvent.click(confirm.getByRole('button', { name: "Stop UNCLI's containers" }))
    await waitFor(() => expect(restart).toHaveBeenCalled())
    expect(await settings.findByText('WSL 3.0.1.0')).toBeInTheDocument()
  })

  it('says when a built container no longer matches its config, until rebuilt', async () => {
    history.replaceState(null, '', '/?containers=built')
    render(App, { props: { backend: mockBackend() } })
    const settings = await openSettings('Containers')
    expect(await settings.findByText('Changed')).toBeInTheDocument()
    expect(settings.getByText('Changed since it was built: its packages. Rebuild to update it.')).toBeInTheDocument()
    // A rebuild removes the container first, so it asks; Cancel builds nothing.
    await fireEvent.click(settings.getByRole('button', { name: 'Rebuild' }))
    const ask = within(await screen.findByRole('dialog', { name: 'Rebuild Sandbox?' }))
    expect(ask.getByText(/stops Sandbox's sessions and removes it, then builds it again/)).toBeInTheDocument()
    await fireEvent.click(ask.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Rebuild Sandbox?' })).not.toBeInTheDocument())
    expect(settings.getByText('Changed')).toBeInTheDocument()
    await fireEvent.click(settings.getByRole('button', { name: 'Rebuild' }))
    await confirmRebuild()
    await waitFor(() => expect(settings.getByText('Built')).toBeInTheDocument(), { timeout: 6000 })
    expect(settings.queryByText(/Changed since it was built/)).not.toBeInTheDocument()
  }, 10000)

  it('puts a dot on Settings when a container needs the user, and opens it there', async () => {
    history.replaceState(null, '', '/?containers=built') // the Sandbox's packages changed
    render(App, { props: { backend: mockBackend() } })
    const button = await screen.findByRole('button', { name: /Something in Settings needs you/ })
    expect(button).toHaveAttribute('title', expect.stringContaining('A container needs a rebuild'))
    await fireEvent.click(button)
    const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }))
    const tab = dialog.getByRole('tab', { name: 'Containers' })
    expect(tab).toHaveAttribute('aria-selected', 'true')
    expect(tab).toHaveAccessibleDescription(/Something in Settings needs you. A container needs a rebuild/)
    await fireEvent.click(dialog.getByRole('button', { name: 'Rebuild' }))
    await confirmRebuild()
    await waitFor(() => expect(screen.queryByRole('button', { name: /Something in Settings needs you/ })).not.toBeInTheDocument(), { timeout: 6000 })
  }, 10000)

  it('edits a built container: packages and setup steps, then says to rebuild, and resets to built-in', async () => {
    history.replaceState(null, '', '/?containers=built')
    render(App, { props: { backend: mockBackend() } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'Rebuild' }))
    await confirmRebuild()
    await waitFor(() => expect(settings.getByText('Built')).toBeInTheDocument(), { timeout: 6000 })

    await fireEvent.click(settings.getByRole('button', { name: 'Edit Sandbox' }))
    const form = within(settings.getByRole('form', { name: 'Edit Sandbox' }))
    expect(form.getByRole('button', { name: 'Save' })).toBeDisabled()
    expect(form.queryByRole('button', { name: 'Reset to built-in' })).not.toBeInTheDocument()
    const pkg = form.getByRole('textbox', { name: 'Packages' })
    await fireEvent.input(pkg, { target: { value: 'go;rm' } })
    expect(form.getByText(/A package name is lower-case/)).toBeInTheDocument()
    await fireEvent.input(pkg, { target: { value: 'go' } })
    await fireEvent.keyDown(pkg, { key: 'Enter' })
    expect(form.getByRole('button', { name: 'Remove go' })).toBeInTheDocument()
    await fireEvent.click(form.getByRole('button', { name: 'Add a step' }))
    await fireEvent.input(form.getByRole('textbox', { name: 'Setup step 1' }), { target: { value: 'pip install httpie' } })
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))

    expect(await settings.findByText('Changed since it was built: its packages, its setup steps. Rebuild to update it.')).toBeInTheDocument()
    expect(settings.getByText(/· py3-pip · go$/)).toBeInTheDocument()

    await fireEvent.click(settings.getByRole('button', { name: 'Edit Sandbox' }))
    await fireEvent.click(settings.getByRole('button', { name: 'Reset to built-in' }))
    const confirm = within(await screen.findByRole('dialog', { name: 'Reset Sandbox?' }))
    await fireEvent.click(confirm.getByRole('button', { name: 'Reset to built-in' }))
    await waitFor(() => expect(settings.queryByText(/Changed since it was built/)).not.toBeInTheDocument())
    expect(settings.getByText(/· py3-pip$/)).toBeInTheDocument()
  }, 15000)

  it('adds a container of the user\'s own, named, and deletes it', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'saveContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'New container' }))
    const form = within(settings.getByRole('form', { name: 'New container' }))
    expect(form.getByRole('button', { name: 'Save' })).toBeDisabled() // no name yet
    await fireEvent.input(form.getByRole('textbox', { name: 'Name' }), { target: { value: 'Go tools' } })
    expect(form.getByText('Its distro: uncli-go-tools')).toBeInTheDocument()
    await fireEvent.input(form.getByRole('textbox', { name: 'Packages' }), { target: { value: 'go, make' } })
    await fireEvent.click(form.getByRole('checkbox', { name: 'Your connectors' }))
    expect(form.getByText(/Connectors need the whole-account sign-in/)).toBeInTheDocument()
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ id: 'go-tools', label: 'Go tools', packages: ['go', 'make'], setup: [], connectors: 'shared', brain: 'sandboxed' })))
    expect(await settings.findByText('Go tools')).toBeInTheDocument()

    await fireEvent.click(settings.getByRole('button', { name: 'Edit Go tools' }))
    await fireEvent.click(settings.getByRole('button', { name: 'Delete' }))
    const confirm = within(await screen.findByRole('dialog', { name: 'Delete Go tools?' }))
    await fireEvent.click(confirm.getByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(settings.queryByText('Go tools')).not.toBeInTheDocument())
  })

  it('copies a container, and renames its packages for another Linux', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'saveContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'Copy Sandbox' }))
    const form = within(settings.getByRole('form', { name: 'New container' }))
    expect(form.getByRole('textbox', { name: 'Name' })).toHaveValue('Copy of Sandbox')
    expect(form.getByText('Its distro: uncli-copy-of-sandbox')).toBeInTheDocument()
    expect(form.getByText(/^Package names as Alpine Linux 3\.24 has them/)).toBeInTheDocument()
    expect(form.getByRole('status')).toHaveTextContent("Can't run Antigravity CLI") // no Alpine build

    await fireEvent.change(form.getByRole('combobox', { name: 'Linux' }), { target: { value: 'ubuntu-26.04' } })
    expect(form.getByText('python3-pip')).toBeInTheDocument()
    expect(form.getByRole('status')).toHaveTextContent('Renamed for Ubuntu 26.04: py3-pip → python3-pip. Check the other packages')
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({
      id: 'copy-of-sandbox', label: 'Copy of Sandbox', base: 'ubuntu-26.04', brain: 'shared', connectors: 'shared',
      packages: expect.arrayContaining(['coreutils', 'python3-pip']),
    })))
    expect(await settings.findByText('Copy of Sandbox')).toBeInTheDocument()
    expect(settings.getByText('Sandbox')).toBeInTheDocument() // the one copied stays as it was
  })

  it('shares the secrets folder and more folders, says what is missing, and refuses a whole drive', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'saveContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    expect(await settings.findByText('Shares your secrets folder and one more folder')).toBeInTheDocument()
    expect(settings.getByText(/Not there, so its sessions start without them: C:\\Users\\you\\\.secrets/)).toBeInTheDocument()

    await fireEvent.click(settings.getByRole('button', { name: 'Edit Node' }))
    const form = within(settings.getByRole('form', { name: 'Edit Node' }))
    expect(form.getByRole('checkbox', { name: /Your secrets folder/ })).toBeChecked()
    // Sharing memories and the rest says the instructions are a read-only copy.
    const brain = form.getByRole('checkbox', { name: /Your memories, skills/ })
    if (!(brain as HTMLInputElement).checked) await fireEvent.click(brain)
    expect(form.getByText(/Your instructions \(CLAUDE\.md\) are a read-only copy/)).toBeInTheDocument()
    expect(form.getByRole('textbox', { name: 'Folder 1: Windows folder' })).toHaveValue('%USERPROFILE%\\notes')
    expect(form.getByText('Mounted at /home/uncli/notes')).toBeInTheDocument()

    await fireEvent.click(form.getByRole('button', { name: 'Add a folder' }))
    await fireEvent.input(form.getByRole('textbox', { name: 'Folder 2: Windows folder' }), { target: { value: 'C:\\' } })
    expect(form.getByText(/A whole drive, your user profile or a system folder/)).toBeInTheDocument()
    expect(form.getByRole('button', { name: 'Save' })).toBeDisabled()

    await fireEvent.input(form.getByRole('textbox', { name: 'Folder 2: Windows folder' }), { target: { value: 'S:\\Source\\arc' } })
    expect(form.getByRole('textbox', { name: 'Folder 2: name' })).toHaveValue('arc')
    await fireEvent.change(form.getByRole('combobox', { name: 'Folder 2: access' }), { target: { value: 'rw' } })
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({
      id: 'node-dev', secrets: 'shared',
      folders: [{ source: '%USERPROFILE%\\notes', name: 'notes', access: 'ro' }, { source: 'S:\\Source\\arc', name: 'arc', access: 'rw' }],
    })))
  })

  it('restricts a container\'s network to the internet only, and lifts it', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'saveContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    expect(await settings.findByText('Network restricted to internet only')).toBeInTheDocument()

    await fireEvent.click(settings.getByRole('button', { name: 'Edit Node' }))
    const form = within(settings.getByRole('form', { name: 'Edit Node' }))
    const box = form.getByRole('checkbox', { name: 'Restrict network to internet only' })
    expect(box).toBeChecked()
    expect(form.getByText(/Blocks this PC and your local network/)).toBeInTheDocument()
    await fireEvent.click(box)
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ id: 'node-dev', network: 'full' })))
    await waitFor(() => expect(settings.queryByText('Network restricted to internet only')).not.toBeInTheDocument())
  })

  it('keeps its own copies of paths in the project, and refuses one outside it', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'saveContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'Edit Node' }))
    const form = within(settings.getByRole('form', { name: 'Edit Node' }))
    expect(form.getByText(/Paths in the project the container keeps its own copy of, e\.g\. node_modules/)).toBeInTheDocument()

    await fireEvent.click(form.getByRole('button', { name: 'Add a path' }))
    await fireEvent.input(form.getByRole('textbox', { name: 'Own copy 1: path in the project' }), { target: { value: '../node_modules' } })
    expect(form.getByText(/can't go up out of the project/)).toBeInTheDocument()
    expect(form.getByRole('button', { name: 'Save' })).toBeDisabled()

    await fireEvent.input(form.getByRole('textbox', { name: 'Own copy 1: path in the project' }), { target: { value: 'apps\\web\\node_modules' } })
    expect(form.getByText('The container keeps its own apps/web/node_modules; Windows keeps its own too.')).toBeInTheDocument()
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ id: 'node-dev', local: ['apps/web/node_modules'] })))
  })

  it('imports a container from a project chosen in Settings, as the new session dialog does', async () => {
    const backend = mockBackend()
    const imp = vi.spyOn(backend, 'importContainer')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'Import from a project…' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Import a container from a project' }))
    expect(dialog.getByText('C:\\Users\\you\\projects\\demo')).toBeInTheDocument()
    expect(await dialog.findByText('This project suggests a container: Team dev')).toBeInTheDocument()
    expect(dialog.getByText('This project suggests a container: Docs')).toBeInTheDocument()

    await fireEvent.click(dialog.getAllByRole('button', { name: 'Import…' })[1]!)
    const form = within(await screen.findByRole('dialog', { name: 'Import Docs' }))
    expect(form.getByText(/It stays inside its container/)).toBeInTheDocument()
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(imp).toHaveBeenCalledWith(expect.objectContaining({ id: 'docs' }), 'C:\\Users\\you\\projects\\demo', 'docs'))
    // Back on the project's list, it's imported and up to date.
    expect(await dialog.findByText('Imported and up to date: Docs')).toBeInTheDocument()
    expect(dialog.getByText('This project suggests a container: Team dev')).toBeInTheDocument()
  })

  it('imports a container from a project on a paired UNCLI, there', async () => {
    history.replaceState(null, '', '/?peers=on')
    const backend = mockBackend()
    const here = vi.spyOn(backend, 'importContainer')
    const workshop = backend.peer('workshop.tail2ebd58.ts.net:9871')
    const there = vi.spyOn(workshop, 'importContainer')
    const listed = vi.spyOn(workshop, 'listFolder')
    render(App, { props: { backend } })
    const settings = await openSettings('Containers')
    await fireEvent.click(await settings.findByRole('button', { name: 'Import from a project…' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Import a container from a project' }))
    expect(dialog.getByText('No project chosen yet')).toBeInTheDocument()

    // Where first; then that PC's folders, browsed.
    await fireEvent.change(dialog.getByRole('combobox', { name: 'Where' }), { target: { value: 'workshop.tail2ebd58.ts.net:9871' } })
    await waitFor(() => expect(dialog.getByRole('button', { name: 'Choose…' })).toBeEnabled())
    await fireEvent.click(dialog.getByRole('button', { name: 'Choose…' }))
    const browser = within(await screen.findByRole('dialog', { name: 'Choose the project to import a container from' }))
    for (const name of ['C:\\Users\\you', 'projects', 'demo']) await fireEvent.click(await browser.findByRole('button', { name }))
    await waitFor(() => expect(browser.getByText('C:\\Users\\you\\projects\\demo')).toBeInTheDocument())
    await fireEvent.click(browser.getByRole('button', { name: 'Use this folder' }))
    expect(listed).toHaveBeenCalled()

    // Its suggestions, imported on that PC, not this one.
    expect(await dialog.findByText('This project suggests a container: Docs')).toBeInTheDocument()
    await fireEvent.click(dialog.getAllByRole('button', { name: 'Import…' })[1]!)
    const form = within(await screen.findByRole('dialog', { name: 'Import Docs' }))
    await fireEvent.click(form.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(there).toHaveBeenCalledWith(expect.objectContaining({ id: 'docs' }), 'C:\\Users\\you\\projects\\demo', 'docs'))
    expect(here).not.toHaveBeenCalled()
    expect(await dialog.findByText('Imported and up to date: Docs')).toBeInTheDocument()
  })

  it('without WSL, offers to turn it on', async () => {
    history.replaceState(null, '', '/?containers=nowsl')
    render(App, { props: { backend: mockBackend() } })
    const settings = await openSettings('Containers')
    expect(await settings.findByText(/Containers need WSL/)).toBeInTheDocument()
    await fireEvent.click(settings.getByRole('button', { name: 'Turn on WSL' }))
    expect(await screen.findByText(/Restart Windows|restart before WSL works/)).toBeInTheDocument()
  })
})

describe('Settings tabs', () => {
  it('opens on a section\'s tab and moves with the arrow keys', async () => {
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }))
    const tabs = dialog.getAllByRole('tab').map(t => t.textContent)
    expect(tabs).toEqual(['General', 'Application', 'Approvals', 'AI Providers', 'Plugins', 'Remote access', 'Containers'])
    const general = dialog.getByRole('tab', { name: 'General' })
    await fireEvent.click(general)
    await fireEvent.click(dialog.getByRole('button', { name: 'Appearance' }))
    expect(dialog.getByRole('combobox', { name: 'Theme' })).toBeInTheDocument()
    await fireEvent.keyDown(general, { key: 'ArrowDown' })
    expect(dialog.getByRole('tab', { name: 'Application' })).toHaveAttribute('aria-selected', 'true')
    expect(dialog.getByRole('heading', { name: 'Updates' })).toBeInTheDocument()
    expect(dialog.queryByRole('combobox', { name: 'Theme' })).toBeNull()
    await fireEvent.keyDown(dialog.getByRole('tab', { name: 'Application' }), { key: 'ArrowDown' })
    expect(dialog.getByRole('tab', { name: 'Approvals' })).toHaveAttribute('aria-selected', 'true')
    expect(dialog.getByRole('heading', { name: 'Decision model' })).toBeInTheDocument()
    await fireEvent.keyDown(dialog.getByRole('tab', { name: 'Approvals' }), { key: 'End' })
    expect(dialog.getByRole('tab', { name: 'Containers' })).toHaveAttribute('aria-selected', 'true')
  })
})
