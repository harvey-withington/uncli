import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { chatClient } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Page } from '@goodegg/uncli-chat/lib/api'
import { APP_CONTEXT } from '../lib/context'
import { AppStore } from '../stores/app.svelte'
import NavBar from '@goodegg/uncli-chat/components/NavBar.svelte'
import OutlinePanel from '@goodegg/uncli-chat/components/OutlinePanel.svelte'
import PageView from '@goodegg/uncli-chat/components/PageView.svelte'
import Sidebar from './Sidebar.svelte'
import { openAt, useFolder } from './browse.testutil'
import { openTab } from './settings.testutil'

async function store() {
  const s = new AppStore(mockBackend())
  await s.init()
  return s
}

const ctx = (s: AppStore) => new Map([[APP_CONTEXT, s]])

describe('PageView', () => {
  it('shows the question, answer, chips, copy buttons and trace', async () => {
    const s = await store()
    const page = s.currentPage as Page
    render(PageView, { props: { page }, context: ctx(s) })
    expect(screen.getByText('Why does TestMultiTurnPartial fail about one run in five?')).toBeInTheDocument()
    expect(screen.getByText(/each API call/)).toBeInTheDocument()
    expect(screen.getByText('Opus 5.5')).toBeInTheDocument()
    expect(screen.getByText('Thorough')).toBeInTheDocument()
    expect(screen.getByText('23k in · 640 out')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Copy question' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Copy code' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Copy markdown' }).length).toBeGreaterThanOrEqual(2)
    expect(screen.getByText('5 tool calls')).toBeInTheDocument()
    expect(screen.getByText('1 denied')).toBeInTheDocument()
    // A failed call says who allowed it and why it failed; its output opens on request.
    await fireEvent.click(screen.getByRole('button', { name: /5 tool calls/ }))
    expect(screen.getByText('allowed by you')).toBeInTheDocument()
    expect(screen.getByText(/Exit code 1 · node.exe : 'vitest' is not recognized/)).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'output' }))
    expect(screen.getByText(/operable program or batch file/)).toBeInTheDocument()
  })

  it('collapses the question to one line with its page number, and remembers it', async () => {
    localStorage.clear()
    const s = await store()
    const page = s.currentPage as Page
    const { unmount } = render(PageView, { props: { page }, context: ctx(s) })
    const collapse = screen.getByRole('button', { name: 'Compact question: one line' })
    expect(collapse).toHaveAttribute('aria-expanded', 'true')
    await fireEvent.click(collapse)
    const header = document.querySelector('header.question') as HTMLElement
    expect(header).toHaveClass('compact')
    expect(within(header).getByTitle(page.question)).toHaveTextContent(page.question)
    expect(within(header).getByText(`Page ${page.seq}`)).toBeInTheDocument()
    expect(within(header).getByRole('button', { name: 'Copy question' })).toBeInTheDocument()
    expect(within(header).queryByText('Opus 5.5')).not.toBeInTheDocument() // chips hidden
    unmount()
    // A fresh start keeps it compact.
    const again = await store()
    render(PageView, { props: { page: again.currentPage as Page }, context: ctx(again) })
    await fireEvent.click(screen.getByRole('button', { name: 'Show the whole question' }))
    expect(screen.getByText('Opus 5.5')).toBeInTheDocument()
    expect(again.questionCompact).toBe(false)
  })

  it('copies the source markdown of a block, not its rendered text', async () => {
    const s = await store()
    const copy = vi.spyOn(s.backend, 'copyText')
    render(PageView, { props: { page: s.currentPage as Page }, context: ctx(s) })
    const buttons = screen.getAllByRole('button', { name: 'Copy markdown' })
    await fireEvent.click(buttons[0] as HTMLElement)
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('`system/status`'))
    await fireEvent.click(screen.getByRole('button', { name: 'Copy code' }))
    expect(copy).toHaveBeenLastCalledWith(expect.stringMatching(/^case "status":/))
    await fireEvent.click(screen.getByRole('button', { name: 'Copy question' }))
    expect(copy).toHaveBeenLastCalledWith('Why does TestMultiTurnPartial fail about one run in five?')
  })

  it('renders a page whose lists arrive as null', async () => {
    const s = await store()
    const base = s.currentPage as Page
    const page = { ...base, status: 'open', answerMd: '', trace: null, modifiers: null } as unknown as Page
    render(PageView, { props: { page }, context: ctx(s) })
    expect(screen.getByRole('status')).toHaveTextContent('Thinking')
  })

  // The agent writes to the user between tool calls (an approval link) and
  // then waits on a long tool: the text shows, its link clickable, while
  // the tool runs and the model thinks again, not "Thinking…".
  it('shows text written between tool calls while a later tool runs', async () => {
    const s = await store()
    const base = s.currentPage as Page
    const page: Page = {
      ...base, status: 'open', answerMd: 'Please approve at https://example.com/approve/42 before I continue.',
      trace: [
        { id: 't1', name: 'mcp__arc__cube_write', summary: 'cube_write', done: true, ok: true },
        { id: 't2', name: 'mcp__arc__wait_for_approval', summary: 'wait_for_approval', done: false, ok: false },
      ],
    }
    chatClient(s.backend).setData(page.sessionId, { live: { seq: page.seq, text: '', thinkingTokens: 236 } })
    render(PageView, { props: { page }, context: ctx(s) })
    expect(screen.getByRole('link', { name: 'https://example.com/approve/42' })).toBeInTheDocument()
    expect(screen.getByText(/Please approve at/)).toBeInTheDocument()
    expect(screen.queryByText(/Thinking/)).not.toBeInTheDocument()
    expect(screen.getByText('2 tool calls')).toBeInTheDocument()
  })

  it('shows interrupted and failed turns', async () => {
    const s = await store()
    const base = s.currentPage as Page
    const { unmount } = render(PageView, { props: { page: { ...base, status: 'interrupted' } }, context: ctx(s) })
    expect(screen.getByText('Stopped before the answer finished.')).toBeInTheDocument()
    unmount()
    render(PageView, { props: { page: { ...base, status: 'error', error: 'authentication_failed: Not logged in' } }, context: ctx(s) })
    expect(screen.getByRole('alert')).toHaveTextContent('Not logged in')
  })
})

describe('Sidebar', () => {
  it('lists sessions with their activity', async () => {
    const s = await store()
    render(Sidebar, { context: ctx(s) })
    const list = screen.getByRole('navigation', { name: 'Sessions' })
    expect(within(list).getByText('Fix the flaky parser test')).toBeInTheDocument()
    expect(within(list).getByText('Plan a weekend in Lisbon')).toBeInTheDocument()
    expect(within(list).getByText('Unread')).toBeInTheDocument()
    // UNCLI's own version, not a CLI's: UNCLI runs more than one.
    expect(await screen.findByText('UNCLI 0.3.0-alpha')).toBeInTheDocument()
    expect(screen.queryByText(/Claude Code/)).toBeNull()
  })
})

describe('NavBar', () => {
  it('pages and bookmarks', async () => {
    const s = await store()
    await s.select('s-cowork')
    render(NavBar, { context: ctx(s) })
    expect(screen.getByText('Page 3 of 3')).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Previous bookmark, or the first page' }))
    expect(screen.getByText('Page 1 of 3')).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: /Next page/ }))
    expect(screen.getByText('Page 2 of 3')).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Bookmark this page (B)' }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Bookmark this page (B)' })).toHaveAttribute('aria-pressed', 'true'))
    await fireEvent.click(screen.getByRole('button', { name: 'Next bookmark, or the last page' }))
    expect(screen.getByText('Page 3 of 3')).toBeInTheDocument()
  })
})

describe('App', () => {
  it('sends a turn, streams the answer and lands on the new page', async () => {
    render(App, { props: { backend: mockBackend() } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    const box = screen.getByRole('textbox', { name: 'Your message' })
    await fireEvent.input(box, { target: { value: 'How does stream-json work?' } })
    await fireEvent.keyDown(box, { key: 'Enter' })
    await screen.findByText('Page 2 of 2')
    expect(screen.getByText('How does stream-json work?')).toBeInTheDocument()
    expect(await screen.findByRole('button', { name: /Stop/ })).toBeInTheDocument()
    await screen.findByText("That's all the adapter needs to get started.", {}, { timeout: 8000 })
    await waitFor(() => expect(screen.queryByRole('button', { name: /Stop/ })).not.toBeInTheDocument())
  }, 60000)

  it('switches pages with the arrow keys and bookmarks with B', async () => {
    render(App, { props: { backend: mockBackend() } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    // The session's row, not its pinned page, which has the same title.
    await fireEvent.click(document.querySelector<HTMLElement>('[data-id="s-cowork"] .main')!)
    await screen.findByText('Page 3 of 3')
    await fireEvent.keyDown(window, { key: 'ArrowLeft' })
    expect(screen.getByText('Page 2 of 3')).toBeInTheDocument()
    await fireEvent.keyDown(window, { key: 'b' })
    await waitFor(() => expect(screen.getByRole('button', { name: 'Bookmark this page (B)' })).toHaveAttribute('aria-pressed', 'true'))
  })

  it('shows the setup screen until the CLI is installed and signed in', async () => {
    render(App, { props: { backend: mockBackend({ cli: { installed: false, loggedIn: false } }) } })
    expect(await screen.findByRole('heading', { name: "Let's get you set up" })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Download' })).toBeInTheDocument()
  })

  it('shows a modifier group as one button that cycles cheapest first, through Normal', async () => {
    const backend = mockBackend()
    const toggle = vi.spyOn(backend, 'toggleModifier')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    const toolbar = screen.getByRole('toolbar', { name: 'Session tools' })
    const group = (now: string) => within(toolbar).getByRole('button', { name: `Efficient / Normal / Thorough: ${now}` })
    // Thorough is on (warning); a click wraps round to the cheapest.
    expect(group('Thorough')).toHaveClass('warning')
    expect(group('Thorough').title).toContain('Asks Claude to use fewer tokens in its answers (Efficient) or more, to check its work (Thorough).')
    await fireEvent.click(group('Thorough'))
    await waitFor(() => expect(group('Efficient')).toHaveClass('success'))
    expect(toggle).toHaveBeenLastCalledWith('s-code', 'efficiency', true)
    // Normal: whichever was on goes off.
    await fireEvent.click(group('Efficient'))
    await waitFor(() => expect(group('Normal')).not.toHaveClass('success'))
    expect(toggle).toHaveBeenLastCalledWith('s-code', 'efficiency', false)
    await fireEvent.click(group('Normal'))
    await waitFor(() => expect(group('Thorough')).toBeInTheDocument())
    // Use Agents, in no group, is still a toggle.
    expect(within(toolbar).getByRole('button', { name: /Use Agents/ })).toHaveAttribute('aria-pressed')
  })
})

describe('Sign-in', () => {
  it('opens the sign-in link, takes the code and reports a wrong one', async () => {
    const backend = mockBackend({ cli: { loggedIn: false } })
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: 'Sign in' }))
    const box = await screen.findByRole('textbox', { name: 'Code from the sign-in page' })
    expect(screen.getByText(/Sign-in opened in your browser/)).toBeInTheDocument()
    await fireEvent.input(box, { target: { value: 'wrong' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Finish sign-in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid code')
    await fireEvent.click(screen.getByRole('button', { name: 'Sign in' }))
    await fireEvent.input(await screen.findByRole('textbox', { name: 'Code from the sign-in page' }), { target: { value: 'good-code' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Finish sign-in' }))
    expect(await screen.findByRole('heading', { name: 'Fix the flaky parser test' })).toBeInTheDocument()
  })
})

describe('Welcome cards', () => {
  it('open the new-session dialog on the card that was clicked', async () => {
    render(App, { props: { backend: mockBackend({ empty: true }) } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = await screen.findByRole('dialog', { name: 'New session' })
    await waitFor(() => expect(within(dialog).getByRole('radio', { name: /Code/ })).toBeChecked())
    expect(within(dialog).getByText('Repository')).toBeInTheDocument()
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await fireEvent.click(screen.getByRole('button', { name: /New session/ }))
    // The closed dialog may still be fading out; the new one is last.
    const again = (await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement
    await waitFor(() => expect(within(again).getByRole('radio', { name: /Chat/ })).toBeChecked())
  })
})

describe('New session dialog', () => {
  const lastDialog = async () => (await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement

  it('starts from the last choices: type, and that type’s model and folder', async () => {
    const backend = mockBackend({ empty: true })
    openAt(backend, 'C:\\Users\\you\\projects\\demo')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    let dialog = await lastDialog()
    await fireEvent.change(within(dialog).getByRole('combobox', { name: 'Model' }), { target: { value: 'haiku' } })
    await fireEvent.click(within(dialog).getByRole('button', { name: /Choose/ }))
    await useFolder()
    await within(dialog).findByText(/projects.demo$/)
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Start session' }))
    await screen.findByRole('heading', { name: 'New session' }) // the new session's pane

    await fireEvent.keyDown(window, { key: 'n', ctrlKey: true })
    dialog = await lastDialog()
    await waitFor(() => expect(within(dialog).getByRole('radio', { name: /Code/ })).toBeChecked())
    expect(within(dialog).getByRole('combobox', { name: 'Model' })).toHaveValue('haiku')
    expect(within(dialog).getByText(/projects.demo$/)).toBeInTheDocument()

    // Another type starts from its own defaults.
    await fireEvent.click(within(dialog).getByRole('radio', { name: /Chat/ }))
    await waitFor(() => expect(within(dialog).getByRole('combobox', { name: 'Model' })).toHaveValue('sonnet'))
  })

  it('lets a clicked welcome card win over the remembered type', async () => {
    render(App, { props: { backend: mockBackend({ empty: true, lastNew: { profileId: 'code' } }) } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Co-work/ }))
    const dialog = await lastDialog()
    await waitFor(() => expect(within(dialog).getByRole('radio', { name: /Co-work/ })).toBeChecked())
  })
})

describe('Outline panel', () => {
  it('lists the answer headings, jumps to them, and hides with O', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByText('Plan a weekend in Lisbon'))
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    const saturday = within(panel).getByRole('button', { name: /Saturday$/ })
    expect(within(panel).getByRole('button', { name: /Sunday$/ })).toBeInTheDocument()
    const scroller = document.querySelector('.scroll') as HTMLElement
    scroller.scrollTo = vi.fn()
    await fireEvent.click(saturday)
    expect(scroller.scrollTo).toHaveBeenCalled()
    await fireEvent.keyDown(window, { key: 'o' })
    expect(screen.queryByRole('complementary', { name: 'On this page' })).not.toBeInTheDocument()
    expect(JSON.parse(localStorage.getItem('uncli-outline') ?? '{}').open).toBe(false)
  })

  it('shows in a new session with no page yet, with its File tab', async () => {
    localStorage.clear()
    const backend = mockBackend({ empty: true })
    openAt(backend, 'C:\\Users\\you\\projects\\demo')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = (await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement
    await fireEvent.click(within(dialog).getByRole('button', { name: /Choose/ }))
    await useFolder()
    await within(dialog).findByText(/projects.demo$/)
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Start session' }))
    await screen.findByRole('heading', { name: 'New session' })
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    expect(within(panel).getByText('Nothing here until the session has a page.')).toBeInTheDocument()
    expect(within(panel).getByRole('tab', { name: /File|Watch/ })).toBeInTheDocument()
  })

  it('resizes with the arrow keys on its edge', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByText('Plan a weekend in Lisbon'))
    const handle = await screen.findByRole('separator', { name: 'Resize the side panel' })
    await fireEvent.keyDown(handle, { key: 'ArrowLeft' })
    expect(handle).toHaveAttribute('aria-valuenow', '376')
    // Both tabs share the width.
    await fireEvent.click(screen.getByRole('tab', { name: /^Artifacts/ }))
    expect(screen.getByRole('separator', { name: 'Resize the side panel' })).toHaveAttribute('aria-valuenow', '376')
  })
})

describe('Page summaries', () => {
  it('summarise a page without headings with the quick-task model', async () => {
    localStorage.clear()
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'summarisePage')
    render(App, { props: { backend } })
    // The session in the list (its pinned page shows the same title).
    const list = await screen.findByRole('navigation', { name: 'Sessions' })
    await fireEvent.click(await within(list).findByText('Summarise the Q3 planning notes', { selector: '.title' }))
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    expect(within(panel).getByText(/This answer has no headings/)).toBeInTheDocument()
    await fireEvent.click(within(panel).getByRole('button', { name: 'Summarise this page with Haiku 4.5' }))
    expect(await within(panel).findByText(/Summary by Haiku 4.5/)).toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith('s-cowork', 's-cowork-p3', expect.arrayContaining([expect.stringContaining('shipping desktop first')]))
    expect(within(panel).getAllByRole('button').length).toBeGreaterThan(2)
  })

  it('name no model when a host leaves it to the session’s own CLI', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend({ prefs: { quickTaskModel: { provider: '', model: '' } } }) } })
    const list = await screen.findByRole('navigation', { name: 'Sessions' })
    await fireEvent.click(await within(list).findByText('Summarise the Q3 planning notes', { selector: '.title' }))
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    expect(within(panel).getByRole('button', { name: 'Summarise this page' })).toBeInTheDocument()
  })

  it('summarise a long answer as soon as it finishes, with the outline closed, when opted in', async () => {
    localStorage.clear()
    const s = new AppStore(mockBackend({ prefs: { autoSummary: 'long' } }))
    await s.init()
    s.outline.open = false
    const answerMd = '## Heading\n\n' + Array.from({ length: 40 }, (_, i) => `Paragraph ${i} has four words.`).join('\n\n')
    const open: Page = { ...(s.currentPage as Page), id: 'p-new', seq: 99, status: 'open', answerMd, outline: undefined }
    const done: Page = { ...open, status: 'done' }
    const spy = vi.spyOn(s.backend, 'summarisePage').mockResolvedValue(done)
    s.upsertPage(open)
    expect(spy).not.toHaveBeenCalled()
    s.upsertPage(done)
    expect(spy).toHaveBeenCalledTimes(1)
    expect(spy).toHaveBeenCalledWith(open.sessionId, 'p-new', expect.arrayContaining(['Paragraph 0 has four words.']))
    s.upsertPage({ ...done }) // already tried: not again
    await waitFor(() => expect(s.summarising['p-new']).toBeUndefined())
    expect(spy).toHaveBeenCalledTimes(1)
  })

  it('say when an answer was too short to summarise automatically', async () => {
    for (const [mode, shown] of [['long', true], ['off', false]] as const) {
      const s = new AppStore(mockBackend({ prefs: { autoSummary: mode } }))
      await s.init()
      const spy = vi.spyOn(s.backend, 'summarisePage')
      const page: Page = { ...(s.currentPage as Page), status: 'done', answerMd: '## A\n\nShort.\n\n## B\n\nAlso short.', outline: undefined }
      const { unmount } = render(OutlinePanel, { props: { page, scroller: undefined }, context: ctx(s) })
      if (shown) expect(screen.getByText('Short answer, not summarised.')).toBeInTheDocument()
      else expect(screen.queryByText('Short answer, not summarised.')).not.toBeInTheDocument()
      expect(spy).not.toHaveBeenCalled()
      unmount()
    }
  })

  it('mark the outline entries in the answer margin, following the Summary/Headings switch', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByText('Plan a weekend in Lisbon'))
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    const markers = () => [...document.querySelectorAll('.answer .marker')].map(m => m.getAttribute('title'))
    expect(markers()).toEqual(['Steps: Saturday', expect.stringMatching(/: Sunday$/)])
    await fireEvent.click(within(panel).getByRole('button', { name: /Summarise this page/ }))
    await within(panel).findByText(/Summary by/)
    const summarised = markers()
    expect(summarised.length).toBeGreaterThan(2)
    await fireEvent.click(within(panel).getByRole('button', { name: 'Headings' }))
    expect(markers()).toHaveLength(2)
  })

  it('switch between summary and headings when a page has both', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByText('Plan a weekend in Lisbon'))
    const panel = await screen.findByRole('complementary', { name: 'On this page' })
    await fireEvent.click(within(panel).getByRole('button', { name: /Summarise this page/ }))
    const headings = await within(panel).findByRole('button', { name: 'Headings' })
    await fireEvent.click(headings)
    expect(within(panel).getByRole('button', { name: /Saturday$/ })).toBeInTheDocument()
    expect(within(panel).queryByText(/Summary by/)).not.toBeInTheDocument()
  })
})

describe('Settings', () => {
  it('saves the quick-task model and the auto-summary option', async () => {
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'General' }))
    const model = within(dialog).getByRole('combobox', { name: 'Model' })
    expect(model).toHaveValue('haiku')
    await fireEvent.change(model, { target: { value: 'sonnet' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ quickTaskModel: { provider: 'claude', model: 'sonnet' }, autoSummary: 'off', mcpApps: true }))
    const summaries = within(dialog).getByRole('combobox', { name: 'Summaries' })
    expect(within(summaries).getAllByRole('option').map(o => o.textContent)).toEqual(["Don't summarise", 'Summarise long answers', 'Always summarise'])
    await fireEvent.change(summaries, { target: { value: 'always' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith({ quickTaskModel: { provider: 'claude', model: 'sonnet' }, autoSummary: 'always', mcpApps: true }))
    expect(await within(dialog).findByText(/Every answer of more than one paragraph/)).toBeInTheDocument()
  })

  it("offers each provider's own models for quick tasks", async () => {
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'General' }))
    const model = within(dialog).getByRole('combobox', { name: 'Model' })
    const offered = () => within(model).getAllByRole('option').map(o => o.textContent ?? '')
    const provider = within(dialog).getByRole('combobox', { name: 'Provider' })
    await fireEvent.change(provider, { target: { value: 'antigravity' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ quickTaskModel: { provider: 'antigravity', model: '' } })))
    await waitFor(() => expect(offered()[0]).toMatch(/default$/))
    expect(offered().length).toBeGreaterThan(1)
    expect(offered().join()).not.toMatch(/Haiku/)
    await fireEvent.change(provider, { target: { value: 'claude' } })
    await waitFor(() => expect(model).toHaveValue('haiku'))
  })

  it('saves the conversation cache and explains each choice', async () => {
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dialog).getByRole('tab', { name: 'AI Providers' }))
    const cache = within(dialog).getByRole('combobox', { name: 'Conversation cache' })
    expect(cache).toHaveValue('auto')
    expect(within(dialog).getByText(/an hour while your Claude subscription is within its plan/)).toBeInTheDocument()
    await fireEvent.change(cache, { target: { value: '1h' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ promptCache: '1h' })))
    expect(await within(dialog).findByText(/costs 2× the normal input price/)).toBeInTheDocument()
  })
})

describe('Sidebar resizing', () => {
  it('resizes with the arrow keys on its edge and remembers the width', async () => {
    localStorage.clear()
    render(App, { props: { backend: mockBackend() } })
    const handle = await screen.findByRole('separator', { name: 'Resize the session list' })
    expect(handle).toHaveAttribute('aria-valuenow', '272')
    await fireEvent.keyDown(handle, { key: 'ArrowRight' })
    expect(handle).toHaveAttribute('aria-valuenow', '288')
    await fireEvent.keyDown(handle, { key: 'ArrowLeft', shiftKey: true })
    expect(handle).toHaveAttribute('aria-valuenow', '240')
    expect(JSON.parse(localStorage.getItem('uncli-sidebar') ?? '{}').width).toBe(240)
    expect(document.querySelector('.sidebar')).toHaveStyle({ width: '240px' })
  })
})

describe('New session from the keyboard', () => {
  const lastDialog = async () => (await screen.findAllByRole('dialog', { name: 'New session' })).at(-1) as HTMLElement

  it('Chat: Ctrl+N, Enter starts the session', async () => {
    const backend = mockBackend({ empty: true })
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Welcome to UNCLI' })
    await fireEvent.keyDown(window, { key: 'n', ctrlKey: true })
    const dialog = await lastDialog()
    const chat = within(dialog).getByRole('radio', { name: /Chat/ })
    await waitFor(() => expect(chat).toBeChecked())
    await fireEvent.keyDown(chat, { key: 'Enter' })
    await waitFor(() => expect(create).toHaveBeenCalledWith('chat', '', 'sonnet', '', '', ['tools', 'skills']))
  })

  it('Code without a folder: Enter picks one, the next Enter starts', async () => {
    const backend = mockBackend({ empty: true })
    openAt(backend, 'C:\\Users\\you\\projects\\demo')
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /^Code/ }))
    const dialog = await lastDialog()
    const code = within(dialog).getByRole('radio', { name: /Code/ })
    await waitFor(() => expect(code).toBeChecked())
    await fireEvent.keyDown(code, { key: 'Enter' })
    await useFolder()
    const start = within(dialog).getByRole('button', { name: 'Start session' })
    await waitFor(() => expect(start).toHaveFocus())
    expect(create).not.toHaveBeenCalled()
    await fireEvent.keyDown(code, { key: 'Enter' }) // Enter from anywhere in the body also starts now
    await waitFor(() => expect(create).toHaveBeenCalledWith('code', expect.stringMatching(/projects.demo$/), 'opus', '', '', null))
  })

  it('a remembered folder means Ctrl+N, Enter', async () => {
    const backend = mockBackend({ empty: true, lastNew: { profileId: 'code', folders: { code: 'D:/work/repo' }, models: { code: 'haiku' } } })
    const create = vi.spyOn(backend, 'createSession')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Welcome to UNCLI' })
    await fireEvent.keyDown(window, { key: 'n', ctrlKey: true })
    const code = within(await lastDialog()).getByRole('radio', { name: /Code/ })
    await waitFor(() => expect(code).toBeChecked())
    await fireEvent.keyDown(code, { key: 'Enter' })
    await waitFor(() => expect(create).toHaveBeenCalledWith('code', expect.stringMatching(/repo$/), 'haiku', '', '', null))
    expect(screen.queryByRole('button', { name: 'Use this folder' })).not.toBeInTheDocument()
  })
})

describe('Reordering sessions', () => {
  const titles = () => Array.from(document.querySelectorAll('.sidebar li .title')).map(el => el.textContent)

  it('moves a session with Alt+Arrow', async () => {
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'setSortOrder')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    expect(titles()[0]).toBe('Fix the flaky parser test')
    const first = document.querySelector('.sidebar li .main') as HTMLElement
    await fireEvent.keyDown(first, { key: 'ArrowDown', altKey: true })
    await waitFor(() => expect(titles()).toEqual(['Plan a weekend in Lisbon', 'Fix the flaky parser test', 'Summarise the Q3 planning notes']))
    expect(spy).toHaveBeenCalledTimes(1)
  })

  it('moves a session by dragging it', async () => {
    render(App, { props: { backend: mockBackend() } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    // jsdom has no layout: give each item a 50px-tall box.
    document.querySelectorAll<HTMLElement>('.sidebar li[data-id]').forEach((li, i) => {
      li.getBoundingClientRect = () => ({ top: i * 50, height: 50, bottom: i * 50 + 50, left: 0, right: 200, width: 200, x: 0, y: i * 50, toJSON: () => ({}) })
    })
    const first = document.querySelector('.sidebar li .main') as HTMLElement
    await fireEvent.pointerDown(first, { button: 0, clientY: 10 })
    await fireEvent.pointerMove(document, { clientY: 60 })
    await fireEvent.pointerMove(document, { clientY: 140 }) // past the middle of the last item
    const items = [...document.querySelectorAll<HTMLElement>('.sidebar li[data-id]')]
    expect(items[0]).toHaveClass('dragging') // its slot, moved to the end
    expect(items[0]?.style.transform).toBe(`translateY(${(items.length - 1) * 50}px)`)
    expect(items[1]?.style.transform).toBe('translateY(-50px)') // the others make room
    expect(document.querySelector('body > .drag-ghost')).not.toBeNull()
    await fireEvent.pointerUp(document)
    await waitFor(() => expect(titles().at(-1)).toBe('Fix the flaky parser test'))
    await waitFor(() => expect(document.querySelector('.drag-ghost')).toBeNull())
    expect(document.querySelector('.sidebar li.dragging')).toBeNull()
    expect([...document.querySelectorAll<HTMLElement>('.sidebar li[data-id]')].every(li => !li.style.transform)).toBe(true)
  })

  it('cancels a drag with Escape, leaving the order as it was', async () => {
    render(App, { props: { backend: mockBackend() } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    document.querySelectorAll<HTMLElement>('.sidebar li[data-id]').forEach((li, i) => {
      li.getBoundingClientRect = () => ({ top: i * 50, height: 50, bottom: i * 50 + 50, left: 0, right: 200, width: 200, x: 0, y: i * 50, toJSON: () => ({}) })
    })
    const before = titles()
    await fireEvent.pointerDown(document.querySelector('.sidebar li .main') as HTMLElement, { button: 0, clientY: 10 })
    await fireEvent.pointerMove(document, { clientY: 140 })
    await fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => expect(document.querySelector('.drag-ghost')).toBeNull())
    await fireEvent.pointerUp(document)
    expect(titles()).toEqual(before)
  })
})

describe('Queueing a message while an answer runs', () => {
  async function type(text: string) {
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    await fireEvent.input(box, { target: { value: text } })
    return box
  }
  const row = () => document.querySelector('.queued')

  it('queues with the Queue button or Enter, combines a second, and sends them when the answer ends', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    await type('Explain the parser')
    await fireEvent.click(await screen.findByRole('button', { name: 'Send' }))
    // Answering: Send gives way to Stop and Queue.
    const queue = await screen.findByRole('button', { name: 'Queue' })
    expect(screen.getByRole('button', { name: /Stop/ })).toBeInTheDocument()
    await type('Now the tests')
    await fireEvent.click(queue)
    const box = await type('And the docs')
    await fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(row()).toHaveTextContent('Queued: goes when this answer ends'))
    expect(row()).toHaveTextContent('Now the tests And the docs')
    expect(box.value).toBe('')
    expect(send).toHaveBeenCalledTimes(1)
    // The answer ends: the queue goes, as one message.
    await waitFor(() => expect(send).toHaveBeenLastCalledWith(expect.any(String), 'Now the tests\n\nAnd the docs', [], undefined), { timeout: 8000 })
    await waitFor(() => expect(document.querySelector('.queued')).toBeNull())
  })

  it('holds it after Stop, then sends it on Send now, or takes it back to edit', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    await type('Explain the parser')
    await fireEvent.click(await screen.findByRole('button', { name: 'Send' }))
    await type('Now the tests')
    await fireEvent.click(await screen.findByRole('button', { name: 'Queue' }))
    await fireEvent.click(await screen.findByRole('button', { name: /Stop/ }))
    await waitFor(() => expect(row()).toHaveTextContent("Held: the last answer didn't finish"))
    expect(send).toHaveBeenCalledTimes(1)
    // Taken back: in the box, off the queue.
    await fireEvent.click(screen.getByRole('button', { name: /Edit/ }))
    await waitFor(() => expect(document.querySelector('.queued')).toBeNull())
    expect(((await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement).value).toBe('Now the tests')
    // Queued again and stopped again: Send now sends it.
    await fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(send).toHaveBeenCalledTimes(2))
    await type('One more thing')
    await fireEvent.click(await screen.findByRole('button', { name: 'Queue' }))
    await fireEvent.click(await screen.findByRole('button', { name: /Stop/ }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Send now' }))
    await waitFor(() => expect(send).toHaveBeenLastCalledWith(expect.any(String), 'One more thing', [], undefined))
  })
})

describe('Approvals', () => {
  async function ask(text: string) {
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    await fireEvent.input(box, { target: { value: text } })
    await fireEvent.click(await screen.findByRole('button', { name: 'Send' }, { timeout: 4000 }))
  }
  const card = () => screen.queryByRole('alertdialog')

  it('shows what Claude wants to run, and Allow once lets it go ahead', async () => {
    const backend = mockBackend()
    const answer = vi.spyOn(backend, 'answerApproval')
    render(App, { props: { backend } })
    await ask('commit and push')
    const c = await screen.findByRole('alertdialog', { name: 'Run a command' }, { timeout: 2000 })
    expect(c.querySelector('.target')).toHaveTextContent('git push origin main')
    expect(await screen.findByText('Needs approval', { selector: '.sidebar *' })).toBeInTheDocument()
    await fireEvent.click(within(c).getByRole('button', { name: 'Allow once' }))
    expect(answer).toHaveBeenCalledWith(expect.any(String), 'req_1', 'allow')
    await waitFor(() => expect(card()).toBeNull())
    expect(await screen.findByText(/Pushed/, {}, { timeout: 3000 })).toBeInTheDocument()
  })

  it('Unattended declines a waiting card and the next request without prompting', async () => {
    const backend = mockBackend()
    const answer = vi.spyOn(backend, 'answerApproval')
    render(App, { props: { backend } })
    await ask('push')
    await screen.findByRole('alertdialog', {}, { timeout: 2000 })
    const away = screen.getByRole('button', { name: 'Unattended' })
    expect(away).toHaveAttribute('aria-pressed', 'false')
    await fireEvent.click(away)
    await waitFor(() => expect(card()).toBeNull())
    expect(away).toHaveAttribute('aria-pressed', 'true')
    // The button says it's on; no line under the header repeats it.
    expect(screen.queryByText(/You're away: anything that would prompt you is declined/)).toBeNull()
    expect(await screen.findByText(/you're away, so the push was declined/, {}, { timeout: 3000 })).toBeInTheDocument()
    await ask('push again')
    expect(await screen.findByText('Page 3', { selector: '.seq' }, { timeout: 3000 })).toBeInTheDocument()
    expect(await screen.findByText(/you're away, so the push was declined/, {}, { timeout: 3000 })).toBeInTheDocument()
    expect(card()).toBeNull()
    expect(answer).not.toHaveBeenCalled()
  })

  it('Deny tells Claude no', async () => {
    render(App, { props: { backend: mockBackend() } })
    await ask('push it')
    const c = await screen.findByRole('alertdialog', {}, { timeout: 2000 })
    await fireEvent.click(within(c).getByRole('button', { name: 'Deny' }))
    expect(await screen.findByText(/the push was denied/, {}, { timeout: 3000 })).toBeInTheDocument()
  })

  it('This is safe is a toggle: on marks the class safe and the card waits; off puts the list back', async () => {
    localStorage.clear()
    const backend = mockBackend()
    const answer = vi.spyOn(backend, 'answerApproval')
    const mark = vi.spyOn(backend, 'markSafe')
    render(App, { props: { backend } })
    await ask('push')
    const c = await screen.findByRole('alertdialog', {}, { timeout: 2000 })
    expect(within(c).getByRole('combobox', { name: 'Where it applies' })).toHaveValue('project')
    expect(within(c).getByText('Will remember as safe:', { exact: false })).toHaveTextContent('Will remember as safe: git push (any files and options)')
    const safe = within(c).getByRole('button', { name: 'This is safe' })
    expect(safe).toHaveAttribute('aria-pressed', 'false')

    // On: marked, the card stays, the scope is fixed while it's on.
    await fireEvent.click(safe)
    expect(mark).toHaveBeenLastCalledWith(expect.any(String), 'req_1', true, 'project')
    await waitFor(() => expect(within(c).getByRole('button', { name: 'This is safe' })).toHaveAttribute('aria-pressed', 'true'))
    expect(within(c).getByText('Marked as safe:', { exact: false })).toHaveTextContent('Click This is safe again to undo.')
    expect(within(c).getByRole('combobox', { name: 'Where it applies' })).toBeDisabled()
    expect(card()).not.toBeNull()

    // Off: back as it was; on again, then Allow once runs it.
    await fireEvent.click(within(c).getByRole('button', { name: 'This is safe' }))
    expect(mark).toHaveBeenLastCalledWith(expect.any(String), 'req_1', false, 'project')
    await waitFor(() => expect(within(c).getByRole('button', { name: 'This is safe' })).toHaveAttribute('aria-pressed', 'false'))
    expect(await backend.safeList('s-code')).toEqual([])
    await fireEvent.click(within(c).getByRole('button', { name: 'This is safe' }))
    await waitFor(() => expect(within(c).getByRole('button', { name: 'This is safe' })).toHaveAttribute('aria-pressed', 'true'))
    await fireEvent.click(within(c).getByRole('button', { name: 'Allow once' }))
    await screen.findByText(/Pushed/, {}, { timeout: 3000 })
    await ask('push again')
    expect(await screen.findByText('Page 3', { selector: '.seq' }, { timeout: 3000 })).toBeInTheDocument()
    expect(await screen.findByText(/Pushed/, {}, { timeout: 3000 })).toBeInTheDocument()
    expect(card()).toBeNull()
    expect(answer).toHaveBeenCalledTimes(1)
  })

  it('the next card starts at the scope used last', async () => {
    localStorage.clear()
    const backend = mockBackend()
    render(App, { props: { backend } })
    await ask('push')
    let c = await screen.findByRole('alertdialog', {}, { timeout: 2000 })
    await fireEvent.change(within(c).getByRole('combobox', { name: 'Where it applies' }), { target: { value: 'all' } })
    await fireEvent.click(within(c).getByRole('button', { name: 'This is safe' }))
    await waitFor(() => expect(within(c).getByRole('button', { name: 'This is safe' })).toHaveAttribute('aria-pressed', 'true'))
    await fireEvent.click(within(c).getByRole('button', { name: 'Allow once' }))
    await screen.findByText(/Pushed/, {}, { timeout: 3000 })
    await ask('save a note')
    c = await screen.findByRole('alertdialog', { name: 'Use touch_note (notes)' }, { timeout: 4000 })
    expect(within(c).getByRole('combobox', { name: 'Where it applies' })).toHaveValue('all')
  })

  it('the safe list in Settings changes a verdict, moves an entry to all projects and removes it', async () => {
    const backend = mockBackend()
    const set = vi.spyOn(backend, 'setSafeEntry')
    const move = vi.spyOn(backend, 'moveSafeEntry')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: 'Safe and unsafe' }))
    const dlg = await screen.findByRole('dialog', { name: 'Settings' })
    expect(await within(dlg).findByText(/Nothing here yet/)).toBeInTheDocument()
    // Add from an example: the class it becomes shows first.
    await fireEvent.input(within(dlg).getByRole('combobox', { name: 'An example command, or a tool name' }), { target: { value: 'npm run lint -- --fix src/a.ts' } })
    const preview = await within(dlg).findByRole('list', { name: 'What will be added' })
    expect(preview).toHaveTextContent('Adds npm run lint (any files and options)')
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Add' }))
    const list = await within(dlg).findByRole('list', { name: 'Your safe list' })
    expect(within(list).getByText('npm run lint')).toBeInTheDocument()
    await fireEvent.change(within(list).getByRole('combobox', { name: 'Verdict for npm run lint' }), { target: { value: 'blocked' } })
    await waitFor(() => expect(set).toHaveBeenLastCalledWith(expect.any(String), expect.objectContaining({ words: 'npm run lint', verdict: 'blocked' }), 'project'))
    await waitFor(() => expect(within(list).getByRole('combobox', { name: 'Verdict for npm run lint' })).toHaveValue('blocked'))
    await fireEvent.change(within(list).getByRole('combobox', { name: 'Where npm run lint applies' }), { target: { value: 'all' } })
    await waitFor(() => expect(move).toHaveBeenLastCalledWith(expect.any(String), expect.objectContaining({ words: 'npm run lint' }), 'all'))
    await waitFor(() => expect(within(list).getByRole('combobox', { name: 'Where npm run lint applies' })).toHaveValue('all'))
    // A label: the user's own name for it, shown first, with the command beside it.
    await fireEvent.click(within(list).getByRole('button', { name: 'Add a label to npm run lint' }))
    const input = within(list).getByRole('textbox', { name: 'Label for npm run lint' })
    await fireEvent.input(input, { target: { value: 'Checks code style' } })
    await fireEvent.keyDown(input, { key: 'Enter' })
    expect(await within(list).findByText('Checks code style')).toBeInTheDocument()
    expect(within(list).getByRole('button', { name: 'Change the label of npm run lint' })).toBeInTheDocument()
    await fireEvent.click(within(list).getByRole('button', { name: 'Remove npm run lint' }))
    expect(await within(dlg).findByText(/Nothing here yet/)).toBeInTheDocument()
  })
})

describe('Search', () => {
  const box = () => screen.getByRole('searchbox', { name: 'Search all sessions' }) as HTMLInputElement
  const results = () => document.getElementById('search-results')

  it('focuses with Ctrl+K, finds across sessions (accents folded), and opens the page on Enter', async () => {
    localStorage.clear()
    const backend = mockBackend()
    const search = vi.spyOn(backend, 'search')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.keyDown(window, { key: 'k', ctrlKey: true })
    expect(document.activeElement).toBe(box())
    await fireEvent.input(box(), { target: { value: 'jeronimos' } })
    // The session list gives way to grouped results.
    await waitFor(() => expect(results()).not.toBeNull())
    const region = within(results() as HTMLElement)
    expect(await region.findByText('1 page')).toBeInTheDocument()
    expect(region.getByText('Plan a weekend in Lisbon')).toBeInTheDocument()
    expect(region.getByText('Jerónimos', { selector: 'mark' })).toBeInTheDocument()
    expect(search).toHaveBeenLastCalledWith(expect.objectContaining({ text: 'jeronimos' }))
    await fireEvent.keyDown(box(), { key: 'Enter' })
    await waitFor(() => expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Plan a weekend in Lisbon'))
    // Escape clears the box and brings the session list back.
    await fireEvent.keyDown(box(), { key: 'Escape' })
    expect(box()).toHaveValue('')
    await waitFor(() => expect(results()).toBeNull())
    expect(screen.getByText('Fix the flaky parser test', { selector: '.title' })).toBeInTheDocument()
  })

  it('debounces typing and keeps only the latest answer', async () => {
    const backend = mockBackend()
    const search = vi.spyOn(backend, 'search')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    for (const v of ['p', 'pa', 'par', 'pars']) await fireEvent.input(box(), { target: { value: v } })
    await waitFor(() => expect(search).toHaveBeenCalled())
    expect(search).toHaveBeenCalledTimes(1)
    expect(search).toHaveBeenLastCalledWith(expect.objectContaining({ text: 'pars' }))
  })

  it('filters by session type and bookmarks, and says when nothing matches', async () => {
    const backend = mockBackend()
    const search = vi.spyOn(backend, 'search')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.input(box(), { target: { value: 'the' } })
    await waitFor(() => expect(results()).not.toBeNull())
    await fireEvent.click(screen.getByRole('button', { name: 'Only Code' }))
    await waitFor(() => expect(search).toHaveBeenLastCalledWith(expect.objectContaining({ profiles: ['code'] })))
    await fireEvent.click(screen.getByRole('button', { name: 'Bookmarked' }))
    await waitFor(() => expect(search).toHaveBeenLastCalledWith(expect.objectContaining({ profiles: ['code'], bookmarked: true })))
    await fireEvent.input(box(), { target: { value: 'zzzqqq' } })
    expect(await within(results() as HTMLElement).findByText('No pages match.')).toBeInTheDocument()
  })
})

describe('Dropping files and folders', () => {
  it('the composer inserts dropped paths at the cursor', async () => {
    render(App, { props: { backend: mockBackend() } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    await fireEvent.input(box, { target: { value: 'Look at' } })
    box.setSelectionRange(7, 7)
    box.dispatchEvent(new CustomEvent('uncli-insert', { detail: 'C:/repo/a.go "C:/My Docs/b.md"' }))
    await waitFor(() => expect(box).toHaveValue('Look at C:/repo/a.go "C:/My Docs/b.md"'))
  })

  // A drag or clipboard event carrying files, as WebView2 delivers them.
  function withFiles<T extends Event>(ev: T, files: File[], extra: Record<string, unknown> = {}): T {
    const data = { types: ['Files'], files, dropEffect: 'none', getData: () => '' }
    Object.defineProperty(ev, 'dataTransfer', { value: data })
    Object.defineProperty(ev, 'clipboardData', { value: data })
    for (const [k, v] of Object.entries(extra)) Object.defineProperty(ev, k, { value: v })
    return ev
  }

  it('takes dropped files itself when Wails drop handling is off, so the message box never gets their names', async () => {
    const { listenForDrops } = await import('../lib/drops')
    const w = window as unknown as { runtime?: unknown; wails?: unknown }
    const resolve = vi.fn()
    w.runtime = { OnFileDrop: vi.fn(), ResolveFilePaths: resolve }
    const s = new AppStore(mockBackend())
    const off = listenForDrops(s)
    try {
      const file = new File(['x'], 'notes.md')
      const over = withFiles(new Event('dragover', { cancelable: true }), [file])
      window.dispatchEvent(over)
      expect(over.defaultPrevented).toBe(true)
      const drop = withFiles(new Event('drop', { cancelable: true }), [file], { clientX: 40, clientY: 60 })
      window.dispatchEvent(drop)
      expect(drop.defaultPrevented).toBe(true)
      expect(resolve).toHaveBeenCalledWith(40, 60, [file])
      // With Wails handling drops, it sends them; we don't send twice.
      w.wails = { flags: { enableWailsDragAndDrop: true } }
      window.dispatchEvent(withFiles(new Event('drop', { cancelable: true }), [file], { clientX: 1, clientY: 1 }))
      expect(resolve).toHaveBeenCalledTimes(1)
      // A plain text drag is left alone.
      const text = new Event('dragover', { cancelable: true })
      Object.defineProperty(text, 'dataTransfer', { value: { types: ['text/plain'] } })
      window.dispatchEvent(text)
      expect(text.defaultPrevented).toBe(false)
    } finally {
      off()
      delete w.runtime
      delete w.wails
    }
  })

  // Pastes as WebView2 delivers them.
  function paste(types: string[], files: File[], text = ''): Event {
    const e = new Event('paste', { cancelable: true, bubbles: true })
    Object.defineProperty(e, 'clipboardData', { value: { types, files, getData: () => text } })
    return e
  }
  const chips = () => [...document.querySelectorAll('.composer .chip .cname')].map(c => c.textContent)

  it('attaches files copied in Explorer (paths from the OS clipboard), and leaves text pastes alone', async () => {
    const backend = mockBackend()
    const list = vi.spyOn(backend, 'clipboardFiles').mockResolvedValue(['C:/repo/a.go', 'C:/My Docs/b.md'])
    render(App, { props: { backend } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    // What WebView2 hands the page: the files, and their names as text.
    const e = paste(['text/plain', 'Files'], [new File(['x'], 'a.go')], 'a.go b.md')
    box.dispatchEvent(e)
    expect(e.defaultPrevented).toBe(true)
    await waitFor(() => expect(chips()).toEqual(['a.go', 'b.md']))
    expect(box).toHaveValue('') // no names typed in
    const t = paste(['text/plain'], [], 'hello')
    box.dispatchEvent(t)
    expect(t.defaultPrevented).toBe(false)
    expect(list).toHaveBeenCalledTimes(1)
  })

  it('attaches a pasted screenshot as an image with a thumbnail', async () => {
    const backend = mockBackend()
    vi.spyOn(backend, 'clipboardFiles').mockResolvedValue([])
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    box.dispatchEvent(paste(['Files'], [new File([new Uint8Array([137, 80, 78, 71])], 'image.png', { type: 'image/png' })]))
    await waitFor(() => expect(chips()).toEqual(['Pasted image']))
    expect(document.querySelector('.composer .chip img.thumb')).not.toBeNull()
    // Files only: the turn can go without text.
    await fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith(expect.any(String), '', [{ name: 'Pasted image', mediaType: 'image/png', data: 'iVBORw==' }]))
    await waitFor(() => expect(chips()).toEqual([]))
  })

  const log = Array.from({ length: 30 }, (_, i) => `2026-11-28 01:00:${String(i).padStart(2, '0')} ERROR step ${i} failed`).join('\n')

  it('shows a large paste as a token in the box and sends it in the message, wrapped; a short paste and Ctrl+Shift+V paste as usual', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement

    const short = paste(['text/plain'], [], 'a short line')
    box.dispatchEvent(short)
    expect(short.defaultPrevented).toBe(false)
    await fireEvent.keyDown(box, { key: 'V', ctrlKey: true, shiftKey: true })
    const plain = paste(['text/plain'], [], log)
    box.dispatchEvent(plain)
    expect(plain.defaultPrevented).toBe(false) // Ctrl+Shift+V: into the box

    await fireEvent.input(box, { target: { value: 'Why does step 3 fail?' } })
    box.setSelectionRange(box.value.length, box.value.length)
    const big = paste(['text/plain'], [], log)
    box.dispatchEvent(big)
    expect(big.defaultPrevented).toBe(true)
    await waitFor(() => expect(box).toHaveValue('Why does step 3 fail? [Pasted text #1 · 30 lines]'))
    expect(chips()).toEqual([]) // not an attachment
    await fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith(expect.any(String), `Why does step 3 fail? <pasted-text lines="30">\n${log}\n</pasted-text>`, []))
    // The page shows it as a placeholder that opens to the text.
    const chip = await screen.findByRole('button', { name: /Pasted text · 30 lines/ })
    expect(screen.queryByText(/ERROR step 3 failed/)).toBeNull()
    await fireEvent.click(chip)
    expect(await screen.findByText(/ERROR step 3 failed/)).toBeInTheDocument()
  })

  it('treats a paste’s token as one block: deleting into it deletes the paste', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    await fireEvent.input(box, { target: { value: 'Why?' } })
    box.setSelectionRange(4, 4)
    box.dispatchEvent(paste(['text/plain'], [], log))
    await waitFor(() => expect(box).toHaveValue('Why? [Pasted text #1 · 30 lines]'))
    // Backspace from the end, as a phone keyboard sends it: beforeinput, then input.
    await fireEvent(box, new InputEvent('beforeinput', { inputType: 'deleteContentBackward', bubbles: true, cancelable: true }))
    box.value = box.value.slice(0, -1)
    await fireEvent.input(box)
    expect(box).toHaveValue('Why? ')
    await fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith(expect.any(String), 'Why?', []))
  })

  it('attaches the clipboard’s text with Ctrl+Alt+V', async () => {
    const w = globalThis as { runtime?: unknown }
    w.runtime = { ClipboardGetText: async () => log }
    try {
      render(App, { props: { backend: mockBackend() } })
      const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
      await fireEvent.keyDown(box, { key: 'v', ctrlKey: true, altKey: true })
      await waitFor(() => expect(chips()).toEqual(['Pasted text (30 lines)']))
      expect(box).toHaveValue('')
    } finally {
      delete w.runtime
    }
  })

  it('attaches files dropped on the message box, puts folders and others in as paths, and sends the rest', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    const { ATTACH_EVENT } = await import('../lib/drops')
    box.dispatchEvent(new CustomEvent(ATTACH_EVENT, { detail: ['C:/shots/a.png', 'C:/docs/brief.pdf', 'C:/repo/notes.md', 'C:/repo', 'C:/bin/tool.exe'] }))
    await waitFor(() => expect(chips()).toEqual(['a.png', 'brief.pdf', 'notes.md']))
    await waitFor(() => expect(box).toHaveValue('C:/repo C:/bin/tool.exe'))
    expect(await screen.findByText(/2 items weren't attached/)).toBeInTheDocument()
    // The same file twice attaches once; a chip can be removed.
    box.dispatchEvent(new CustomEvent(ATTACH_EVENT, { detail: ['C:/shots/a.png'] }))
    await fireEvent.click(screen.getByRole('button', { name: 'Remove notes.md' }))
    expect(chips()).toEqual(['a.png', 'brief.pdf'])
    await fireEvent.input(box, { target: { value: 'Compare these' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith(expect.any(String), 'Compare these', [expect.objectContaining({ path: 'C:/shots/a.png', name: 'a.png' }), expect.objectContaining({ path: 'C:/docs/brief.pdf', name: 'brief.pdf' })]))
    // The page shows what went with the question.
    const files = await screen.findByRole('list', { name: 'Files sent with this question' })
    expect(within(files).getByText('a.png')).toBeInTheDocument()
    expect(within(files).getByText('brief.pdf')).toBeInTheDocument()
  })

  it('keeps attachments with the session they were added in', async () => {
    render(App, { props: { backend: mockBackend() } })
    const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
    const { ATTACH_EVENT } = await import('../lib/drops')
    box.dispatchEvent(new CustomEvent(ATTACH_EVENT, { detail: ['C:/docs/brief.pdf'] }))
    await waitFor(() => expect(chips()).toEqual(['brief.pdf']))
    await fireEvent.click(screen.getByText('Plan a weekend in Lisbon'))
    await waitFor(() => expect(chips()).toEqual([]))
    await fireEvent.click(screen.getByText('Fix the flaky parser test'))
    await waitFor(() => expect(chips()).toEqual(['brief.pdf']))
  })

  it('ignores files whose paths could not be resolved', async () => {
    const { handleDrop } = await import('../lib/drops')
    const s = new AppStore(mockBackend())
    await s.init()
    await handleDrop(s, document.body, ['', ''])
    expect(s.newSessionOpen).toBe(false)
  })

  it('opens a new session on a dropped folder, in a folder type', async () => {
    const { handleDrop } = await import('../lib/drops')
    const s = new AppStore(mockBackend())
    await s.init()
    await handleDrop(s, document.body, ['D:/work/project'])
    expect(s.newSessionOpen).toBe(true)
    expect(s.newSessionProfile).toBe('code')
    expect(s.newSessionFolder).toBe('D:/work/project')
  })

  it('routes a drop on the composer to it', async () => {
    const { handleDrop, ATTACH_EVENT } = await import('../lib/drops')
    const s = new AppStore(mockBackend())
    await s.init()
    const composer = document.createElement('div')
    composer.className = 'composer'
    const ta = document.createElement('textarea')
    composer.append(ta)
    document.body.append(composer)
    const got = vi.fn()
    ta.addEventListener(ATTACH_EVENT, e => got((e as CustomEvent).detail))
    await handleDrop(s, ta, ['C:/My Docs/b.md'])
    expect(got).toHaveBeenCalledWith(['C:/My Docs/b.md'])
    expect(s.newSessionOpen).toBe(false)
    composer.remove()
  })
})

describe('Decision model', () => {
  it('switches to a System One server, saves its key apart, and tests it', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    const setKey = vi.spyOn(backend, 'setDecisionKey')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dlg = await screen.findByRole('dialog', { name: 'Settings' })
    await openTab(within(dlg).getByRole('tab', { name: 'Approvals' }))
    const use = within(dlg).getByRole('combobox', { name: 'Decision model' })
    expect(use).toHaveValue('quick-task')

    // The quick-task model answers the test, uncalibrated, with a reason.
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Test' }))
    expect(await within(dlg).findByRole('status', { name: 'What the decision model said' })).toHaveTextContent("Runs the project's tests.")

    await fireEvent.change(use, { target: { value: 'systemone' } })
    await fireEvent.input(within(dlg).getByRole('textbox', { name: 'Address' }), { target: { value: 'http://localhost:8009' } })
    await fireEvent.input(within(dlg).getByRole('textbox', { name: 'Model' }), { target: { value: 'kev-0.8b' } })
    await fireEvent.click(within(dlg).getByRole('checkbox', { name: 'Only on the PC or my network' }))
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({
      decisionModel: expect.objectContaining({ provider: 'systemone', endpoint: 'http://localhost:8009', model: 'kev-0.8b', localOnly: true }),
    })))

    await fireEvent.input(within(dlg).getByLabelText('API key'), { target: { value: 'sk-test' } })
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(setKey).toHaveBeenCalledWith('sk-test'))
    expect(save).not.toHaveBeenCalledWith(expect.objectContaining({ decisionModel: expect.objectContaining({ apiKey: expect.anything() }) }))
    expect(await within(dlg).findByPlaceholderText(/A key is saved/)).toHaveValue('')

    await fireEvent.click(within(dlg).getByRole('button', { name: 'Test' }))
    expect(await within(dlg).findByRole('status', { name: 'What the decision model said' })).toHaveTextContent('safe (95% sure)')
  })
})
