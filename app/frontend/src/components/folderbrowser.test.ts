import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'

// The mock's C:\Users\you\code holds a folder template, _template_{projectName}.
describe('Browsing for a session folder', () => {
  const code = 'C:\\Users\\you\\code'

  async function browseCode(backend = mockBackend({ empty: true })) {
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = within((await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement)
    await fireEvent.click(dialog.getByRole('button', { name: /Choose/ }))
    const browser = within(await screen.findByRole('dialog', { name: /Choose the repository/ }))
    await fireEvent.click(await browser.findByRole('button', { name: /C:\\Users\\you/ }))
    await fireEvent.click(await browser.findByRole('button', { name: /^code/ }))
    await waitFor(() => expect(browser.getByText(code)).toBeInTheDocument())
    return { dialog, browser }
  }

  it('is UNCLI’s own on this PC too, and makes a new folder there', async () => {
    const backend = mockBackend({ empty: true })
    const pick = vi.spyOn(backend, 'pickFolder')
    const make = vi.spyOn(backend, 'makeFolder')
    const { dialog, browser } = await browseCode(backend)
    expect(pick).not.toHaveBeenCalled()

    await fireEvent.click(browser.getByRole('button', { name: 'New folder' }))
    const name = browser.getByRole('textbox', { name: "New folder's name" })
    await waitFor(() => expect(name).toHaveFocus()) // from the dialog's close button
    await fireEvent.input(name, { target: { value: 'scratchpad' } })
    await fireEvent.keyDown(name, { key: 'Enter' })
    await waitFor(() => expect(make).toHaveBeenCalledWith(code, 'scratchpad'))
    // It opens the new folder, ready to use.
    await waitFor(() => expect(browser.getByText(`${code}\\scratchpad`)).toBeInTheDocument())
    await fireEvent.click(browser.getByRole('button', { name: 'Use this folder' }))
    await waitFor(() => expect(dialog.getByText(`${code}\\scratchpad`)).toBeInTheDocument())
  })

  it('applies a folder template from its row and opens what it made', async () => {
    const backend = mockBackend({ empty: true })
    const apply = vi.spyOn(backend, 'applyFolderTemplate')
    const { browser } = await browseCode(backend)
    // Only the template's row offers it.
    expect(browser.getAllByRole('button', { name: 'Apply template' })).toHaveLength(1)
    await fireEvent.click(browser.getByRole('button', { name: 'Apply template' }))

    const form = within(await screen.findByRole('dialog', { name: 'Apply the Project template' }))
    expect(form.getByText(code)).toBeInTheDocument()
    expect(form.getByRole('textbox', { name: 'Version' })).toHaveValue('1.0')
    await waitFor(() => expect(form.getByRole('textbox', { name: 'Project name' })).toHaveFocus())
    await fireEvent.input(form.getByRole('textbox', { name: 'Project name' }), { target: { value: 'foo' } })
    await fireEvent.click(form.getByRole('button', { name: 'Make the folder' }))
    await waitFor(() => expect(apply).toHaveBeenCalledWith(`${code}\\_template_{projectName}`, { projectName: 'foo', projectVersion: '1.0' }))
    await waitFor(() => expect(browser.getByText(`${code}\\foo`)).toBeInTheDocument())
    expect(browser.getByRole('button', { name: /foo-1\.0/ })).toBeInTheDocument()

    // The same again is refused, said in the form.
    await fireEvent.click(browser.getByRole('button', { name: 'Up a folder' }))
    await fireEvent.click(await browser.findByRole('button', { name: 'Apply template' }))
    const again = within(await screen.findByRole('dialog', { name: 'Apply the Project template' }))
    await fireEvent.input(await again.findByRole('textbox', { name: 'Project name' }), { target: { value: 'foo' } })
    await fireEvent.click(again.getByRole('button', { name: 'Make the folder' }))
    expect(await again.findByRole('alert')).toHaveTextContent('foo is already there')
  })
})
