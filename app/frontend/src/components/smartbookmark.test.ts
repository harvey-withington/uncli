import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@uncli/client/mock'
import type { Page } from '@uncli/chat/lib/api'
import PageView from '@uncli/chat/components/PageView.svelte'
import { APP_CONTEXT } from '../lib/context'
import { AppStore } from '../stores/app.svelte'

async function openGeneral() {
  await fireEvent.click(await screen.findByRole('button', { name: /Claude Code 2./ }))
  const dialog = await screen.findByRole('dialog', { name: 'Settings' })
  await fireEvent.click(within(dialog).getByRole('tab', { name: 'General' }))
  return within(dialog)
}

describe('Smart Bookmark', () => {
  it('is off to start with, its kinds in one dropdown, and saves what is ticked', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    const dialog = await openGeneral()
    expect(dialog.getByRole('heading', { name: 'Smart Bookmark' })).toBeInTheDocument()
    const on = dialog.getByRole('checkbox', { name: 'Bookmark useful answers automatically' })
    expect(on).not.toBeChecked()
    const kinds = dialog.getByRole('button', { name: /^Answers to bookmark:/ })
    expect(kinds).toBeDisabled()
    expect(kinds).toHaveTextContent('Numbered steps, Commands to run and 2 more')

    await fireEvent.click(on)
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ smartBookmark: { on: true, kinds: ['steps', 'commands', 'tables', 'explainer'] } })))
    await waitFor(() => expect(kinds).toBeEnabled())

    await fireEvent.click(kinds)
    expect(kinds).toHaveAttribute('aria-expanded', 'true')
    const list = within(screen.getByRole('group', { name: /^Answers to bookmark:/ }))
    expect(list.getAllByRole('checkbox').map(b => b.closest('label')?.querySelector('.name')?.textContent)).toEqual([
      'Numbered steps', 'Commands to run', 'Code snippets', 'Tables', 'Long explanations', 'Links and sources', 'Plans', 'How-to questions',
    ])
    expect(list.getByRole('checkbox', { name: /Tables/ })).toBeChecked()
    expect(list.getByRole('checkbox', { name: /Plans/ })).not.toBeChecked()
    await fireEvent.click(list.getByRole('checkbox', { name: /Plans/ }))
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ smartBookmark: { on: true, kinds: ['steps', 'commands', 'tables', 'explainer', 'plan'] } })))

    // Escape closes the list, not Settings.
    await fireEvent.keyDown(list.getByRole('checkbox', { name: /Plans/ }), { key: 'Escape' })
    expect(kinds).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByRole('dialog', { name: 'Settings' })).toBeInTheDocument()
  })

  it("marks a page it bookmarked, saying why; the user's own bookmark stays plain", async () => {
    const s = new AppStore(mockBackend())
    await s.init()
    const page = { ...(s.currentPage as Page), bookmarked: true, bookmarkReason: 'steps,tables' }
    const { unmount } = render(PageView, { props: { page }, context: new Map([[APP_CONTEXT, s]]) })
    expect(screen.getByText('Smart Bookmark').closest('span')).toHaveAttribute('title', 'Bookmarked by Smart Bookmark: Numbered steps, Tables')
    unmount()
    render(PageView, { props: { page: { ...page, bookmarkReason: undefined } }, context: new Map([[APP_CONTEXT, s]]) })
    expect(screen.getByText('Bookmarked').closest('span')).not.toHaveAttribute('title')
  })
})
