import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Backend } from '@goodegg/uncli-chat/lib/api'
import MobileApp from './MobileApp.svelte'
import { openTab as unfoldTab } from '../components/settings.testutil'

// Containers from a paired phone (decision 0055): the desktop's own tab.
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

describe('containers on the phone', () => {
  it('builds, edits with a folder chosen on the PC, and removes one', async () => {
    history.replaceState(null, '', '/?containers=both')
    const backend = phoneBackend()
    const build = vi.spyOn(backend, 'buildContainer')
    const save = vi.spyOn(backend, 'saveContainer')
    const remove = vi.spyOn(backend, 'removeContainer')
    await openTab(backend, 'Containers')

    const node = (await screen.findByText('Node')).closest('li') as HTMLElement
    await fireEvent.click(within(node).getByRole('button', { name: 'Build' }))
    expect(build).toHaveBeenCalledWith('node-dev')

    await fireEvent.click(screen.getByRole('button', { name: 'Edit Sandbox' }))
    const editor = within(await screen.findByRole('form', { name: 'Edit Sandbox' }))
    await fireEvent.click(editor.getByRole('button', { name: 'Add a folder' }))
    await fireEvent.click(editor.getByRole('button', { name: 'Choose folder 1' }))
    const browser = within(await screen.findByRole('dialog', { name: 'Choose a folder' }))
    await fireEvent.click(await browser.findByRole('button', { name: /C:\\Users\\you/ }))
    await fireEvent.click(await browser.findByRole('button', { name: /code/ }))
    await waitFor(() => expect(browser.getByText('C:\\Users\\you\\code')).toBeInTheDocument())
    expect(save).not.toHaveBeenCalled() // the browser's buttons aren't the editor's
    await fireEvent.click(browser.getByRole('button', { name: 'Use this folder' }))
    expect(editor.getByRole('textbox', { name: /Folder 1: name/ })).toHaveValue('code')
    await fireEvent.click(editor.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenCalledWith(expect.objectContaining({ folders: [{ source: 'C:\\Users\\you\\code', name: 'code', access: 'ro' }] })))

    await fireEvent.click(await screen.findByRole('button', { name: 'Remove Sandbox?' }))
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Remove Sandbox?' })).getByRole('button', { name: /Remove/ }))
    await waitFor(() => expect(remove).toHaveBeenCalledWith('sandbox-ubuntu'))
  })

  it('imports a project\u2019s container, browsing the PC for the project', async () => {
    const backend = phoneBackend()
    const list = vi.spyOn(backend, 'listFolder')
    await openTab(backend, 'Containers')
    await fireEvent.click(await screen.findByRole('button', { name: /Import from a project/ }))
    await waitFor(() => expect(list).toHaveBeenCalled())
  })

  it('says WSL is turned on at the PC', async () => {
    history.replaceState(null, '', '/?containers=nowsl')
    await openTab(phoneBackend(), 'Containers')
    expect(await screen.findByRole('button', { name: 'Turn on WSL' })).toBeDisabled()
    expect(screen.getByText(/asks for administrator rights on the PC's own screen/)).toBeInTheDocument()
  })

  it('signs CLIs in for containers: Claude Code\u2019s own way, and another\u2019s', async () => {
    history.replaceState(null, '', '/?containers=both')
    const backend = phoneBackend()
    await backend.signOutContainers()
    const finish = vi.spyOn(backend, 'finishContainerSignIn')
    const signIn = vi.spyOn(backend, 'signIn')
    const open = vi.spyOn(backend, 'openURL')
    await openTab(backend, 'AI Providers')

    const claude = within(await screen.findByRole('region', { name: 'Claude Code' }))
    await fireEvent.click(await claude.findByRole('button', { name: 'Sign in for containers' }))
    await fireEvent.click(await claude.findByRole('button', { name: /Open the/ }))
    expect(open).toHaveBeenCalled()
    await fireEvent.input(claude.getByRole('textbox', { name: /code/i }), { target: { value: 'a#b' } })
    await fireEvent.click(claude.getByRole('button', { name: /Finish/ }))
    await waitFor(() => expect(finish).toHaveBeenCalledWith('a#b'))

    const agy = within(screen.getByRole('region', { name: /^Antigravity CLI/ }))
    await fireEvent.click(await agy.findByRole('button', { name: 'Sign in for containers' }))
    expect(signIn).toHaveBeenCalledWith('antigravity@containers')
  })

  it('has New session\u2019s way to set containers up', async () => {
    render(MobileApp, { props: { backend: phoneBackend() } })
    await fireEvent.click(await screen.findByRole('button', { name: 'New session' }))
    const dialog = within(await screen.findByRole('dialog', { name: 'New session' }))
    await fireEvent.click(await dialog.findByRole('button', { name: 'Containers' }))
    expect(await screen.findByRole('tab', { name: 'Containers' })).toHaveAttribute('aria-selected', 'true')
  })
})
