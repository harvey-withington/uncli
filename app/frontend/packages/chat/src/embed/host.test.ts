import { fireEvent, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { chatClient, httpBackend, mountedBackend } from '@goodegg/uncli-client'
import { canSetUp } from '../lib/remoteonly'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { setHostText } from '../lib/i18n.svelte'
import { allowLinkSchemes } from '../lib/render/markdown'
import { defineUncliChat, type UncliChat } from './element.svelte'
import { defineUncliSessionList, type UncliSessionList } from './list.svelte'

defineUncliChat()

const inside = (el: Element) => within(el.shadowRoot as unknown as HTMLElement)
const QUESTION = 'Why does TestMultiTurnPartial fail about one run in five?'

afterEach(() => {
  document.body.innerHTML = ''
  setHostText(null)
  allowLinkSchemes([])
})

function chat(backend = mockBackend(), attrs: Record<string, string> = {}): UncliChat {
  const el = document.createElement('uncli-chat') as UncliChat
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v)
  el.session = 's-code'
  el.backend = backend
  document.body.append(el)
  return el
}

describe('src', () => {
  it('reaches the host’s own UNCLI at the path its server forwards, one client for the chat and the list', () => {
    defineUncliSessionList()
    const el = document.createElement('uncli-chat') as UncliChat
    const list = document.createElement('uncli-session-list') as UncliSessionList
    el.setAttribute('src', '/uncli')
    list.setAttribute('src', '/uncli/')
    expect(el.backend).toBe(mountedBackend('/uncli'))
    expect(list.backend).toBe(el.backend)
    el.removeAttribute('src')
    expect(el.backend).toBeNull()
  })
})

describe('the chat’s own life in a host', () => {
  it('connects a moment after it gets its backend, so a host set in the same go is in place first', async () => {
    const backend = mockBackend()
    const boot = vi.spyOn(backend, 'bootstrap')
    const el = document.createElement('uncli-chat') as UncliChat
    el.session = 's-code'
    el.backend = backend
    document.body.append(el)
    expect(boot).not.toHaveBeenCalled()
    el.host = { turnContext: () => 'set after the backend' }
    await waitFor(() => expect(boot).toHaveBeenCalled())
  })

  it('says when the session it was given isn’t there', async () => {
    const missing = vi.fn()
    document.addEventListener('uncli-missing', missing)
    try {
      const el = document.createElement('uncli-chat') as UncliChat
      el.session = 'gone'
      el.backend = mockBackend()
      document.body.append(el)
      await waitFor(() => expect(missing).toHaveBeenCalledOnce())
      expect((missing.mock.calls[0]![0] as CustomEvent).detail).toEqual({ session: 'gone' })
    } finally {
      document.removeEventListener('uncli-missing', missing)
    }
  })

  it('deletes its chat from the header, confirmed, and tells the host', async () => {
    const backend = mockBackend()
    const remove = vi.spyOn(backend, 'remove')
    const deleted = vi.fn()
    document.addEventListener('uncli-deleted', deleted)
    try {
      const el = chat(backend)
      await inside(el).findByText(QUESTION)
      await fireEvent.click(inside(el).getByRole('button', { name: 'Delete this chat' }))
      const dialog = await inside(el).findByRole('dialog')
      await fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
      await waitFor(() => expect(deleted).toHaveBeenCalledOnce())
      expect(remove).toHaveBeenCalledWith('s-code')
      expect((deleted.mock.calls[0]![0] as CustomEvent).detail).toEqual({ session: 's-code' })
    } finally {
      document.removeEventListener('uncli-deleted', deleted)
    }
  })

  it('starts a new chat from the header unless the host takes it', async () => {
    const created = vi.fn()
    document.addEventListener('uncli-new-session', created)
    try {
      const el = chat()
      await inside(el).findByText(QUESTION)
      // A host that takes it: nothing made here.
      const take = (e: Event) => e.preventDefault()
      document.addEventListener('uncli-new-chat', take)
      await fireEvent.click(inside(el).getByRole('button', { name: 'New chat' }))
      document.removeEventListener('uncli-new-chat', take)
      expect(created).not.toHaveBeenCalled()
      expect(el.session).toBe('s-code')
      // Otherwise: a new session of the same type, shown, and the host told.
      await fireEvent.click(inside(el).getByRole('button', { name: 'New chat' }))
      await waitFor(() => expect(created).toHaveBeenCalledOnce())
      const detail = (created.mock.calls[0]![0] as CustomEvent).detail
      expect(detail.previous).toBe('s-code')
      expect(el.session).toBe(detail.session)
    } finally {
      document.removeEventListener('uncli-new-session', created)
    }
  })
})

describe('the side panel over the conversation (compact)', () => {
  afterEach(() => localStorage.clear())
  const toggle = (el: Element) => inside(el).getAllByRole('button', { name: 'Show or hide the side panel' })[0]!
  const panel = (el: Element) => inside(el).queryByRole('tablist', { name: /side panel/i })
  const box = (el: Element) => inside(el).getByRole('textbox', { name: 'Your message' })
  // The panel was left open, as the storage key remembers.
  const leftOpen = () => localStorage.setItem('uncli-layout:host', JSON.stringify({ outline: { open: true, width: 360 } }))

  it('opens on the conversation though the panel was left open; beside it, the panel opens as left', async () => {
    leftOpen()
    const narrow = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    await inside(narrow).findByText(QUESTION)
    expect(panel(narrow)).toBeNull()
    expect(toggle(narrow)).toHaveAttribute('aria-pressed', 'false')
    narrow.remove()
    leftOpen()
    const wide = chat(mockBackend(), { compact: 'false', 'storage-key': 'host' })
    await inside(wide).findByText(QUESTION)
    expect(panel(wide)).not.toBeNull()
  })

  it('closes when the user picks a place on the page, or the session changes, and the tab is kept', async () => {
    const el = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    await inside(el).findByText(QUESTION)
    await fireEvent.click(toggle(el))
    expect(panel(el)).not.toBeNull()
    // jsdom can't scroll; the page would.
    Element.prototype.scrollTo ??= function () {}
    // On this page: the question, at the top.
    await fireEvent.click(within(inside(el).getByRole('tabpanel')).getAllByRole('button').find(b => /Question/.test(b.textContent ?? ''))!)
    await waitFor(() => expect(panel(el)).toBeNull())
    // Opening it isn't remembered as open, so a remount opens on the conversation.
    await fireEvent.click(toggle(el))
    expect(JSON.parse(localStorage.getItem('uncli-layout:host') ?? '{}').outline?.open ?? false).toBe(false)
    await el.newSession()
    await waitFor(() => expect(panel(el)).toBeNull())
  })

  it('doesn’t focus the message box while the panel covers it', async () => {
    const el = chat(mockBackend(), { compact: '' })
    await inside(el).findByText(QUESTION)
    await fireEvent.input(box(el), { target: { value: 'Explain the parser' } })
    await fireEvent.click(inside(el).getByRole('button', { name: 'Send' }))
    await fireEvent.input(box(el), { target: { value: 'Now the tests' } })
    await fireEvent.click(await inside(el).findByRole('button', { name: 'Queue' }))
    await fireEvent.click(toggle(el))
    ;(el.shadowRoot!.activeElement as HTMLElement | null)?.blur()
    // Taking the queued message back, which focuses the box when it's seen.
    await fireEvent.click(await inside(el).findByRole('button', { name: /Edit/ }))
    await waitFor(() => expect((box(el) as HTMLTextAreaElement).value).toBe('Now the tests'))
    await new Promise(r => setTimeout(r, 20))
    expect(el.shadowRoot!.activeElement).not.toBe(box(el))
  })

  it('doesn’t focus the message box as a chat opens on a touch screen', async () => {
    const real = window.matchMedia
    window.matchMedia = ((q: string) => ({ matches: q === '(pointer: coarse)', media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
    try {
      const el = chat(mockBackend(), { compact: '' })
      await inside(el).findByText(QUESTION)
      await new Promise(r => setTimeout(r, 20))
      expect(el.shadowRoot!.activeElement).not.toBe(box(el))
    } finally {
      window.matchMedia = real
    }
  })

  it('focuses it as a chat opens with a mouse and keyboard, as before', async () => {
    const el = chat(mockBackend(), { compact: '' })
    await inside(el).findByText(QUESTION)
    await waitFor(() => expect(el.shadowRoot!.activeElement).toBe(box(el)))
  })
})

describe('the side panel’s tabs in a host', () => {
  const toggle = (el: Element) => inside(el).getAllByRole('button', { name: 'Show or hide the side panel' })[0]!

  it('shows On this page by default, without File or its eye buttons', async () => {
    const el = chat(mockBackend(), { compact: 'false' })
    await inside(el).findByText(QUESTION)
    await fireEvent.click(toggle(el))
    const tabs = within(await inside(el).findByRole('tablist', { name: /side panel/i }))
    expect(tabs.getAllByRole('tab').map(t => t.textContent?.trim().replace(/\d+$/, '').trim())).toEqual(['On this page'])
    expect(inside(el).queryByRole('button', { name: /^Watch/ })).toBeNull()
  })

  it('adds the host’s own tab, with its content in its slot, and says when it shows', async () => {
    const shown = vi.fn()
    document.addEventListener('uncli-side-tab', shown)
    try {
      const el = document.createElement('uncli-chat') as UncliChat
      el.setAttribute('compact', 'false')
      el.session = 's-code'
      el.host = { sideTabs: [{ id: 'card', label: 'Card', icon: 'list-checks' }, 'outline'] }
      const content = document.createElement('div')
      content.slot = 'side-tab-card'
      content.textContent = 'Trip to Lisbon: 3 items left'
      el.append(content)
      el.backend = mockBackend()
      document.body.append(el)
      await inside(el).findByText(QUESTION)
      await fireEvent.click(toggle(el))
      const tabs = within(await inside(el).findByRole('tablist', { name: /side panel/i }))
      expect(tabs.getAllByRole('tab').map(t => t.textContent?.trim().replace(/\d+$/, '').trim())).toEqual(['Card', 'On this page'])
      // Shown: its slot, and word to the host.
      await fireEvent.click(tabs.getByRole('tab', { name: /Card/ }))
      const slot = el.shadowRoot!.querySelector('slot[name="side-tab-card"]') as HTMLSlotElement
      expect(slot).not.toBeNull()
      expect(slot.assignedElements()).toContain(content)
      await waitFor(() => expect(shown).toHaveBeenCalledWith(expect.objectContaining({ detail: { session: 's-code', tab: 'card' } })))
      // UNCLI's tab still works beside it.
      await fireEvent.click(tabs.getByRole('tab', { name: /On this page/ }))
      expect(el.shadowRoot!.querySelector('slot[name="side-tab-card"]')).toBeNull()
    } finally {
      document.removeEventListener('uncli-side-tab', shown)
    }
  })

  it('has no side panel, nor its button, with no tabs', async () => {
    const el = chat(mockBackend(), { compact: 'false' })
    el.host = { sideTabs: [] }
    await inside(el).findByText(QUESTION)
    expect(inside(el).queryByRole('button', { name: 'Show or hide the side panel' })).toBeNull()
  })
})

describe('the CLI a host’s session runs on', () => {
  it('starts a session on the provider the host names, and says what it runs on', async () => {
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    const runsOn = vi.fn()
    document.addEventListener('uncli-runs-on', runsOn)
    try {
      const el = chat(backend)
      await inside(el).findByText(QUESTION)
      await waitFor(() => expect(el.runsOn).toEqual({ provider: 'claude', model: expect.any(String) }))
      const id = await el.newSession('chat', '', 'sonnet', { provider: 'claude', meta: 'card:7' })
      expect(create).toHaveBeenLastCalledWith('chat', '', 'sonnet', '', 'claude', null, { meta: 'card:7' })
      await waitFor(() => expect(runsOn).toHaveBeenLastCalledWith(expect.objectContaining({ detail: { session: id, provider: 'claude', model: 'sonnet' } })))
      expect(el.runsOn).toEqual({ provider: 'claude', model: 'sonnet' })
    } finally {
      document.removeEventListener('uncli-runs-on', runsOn)
    }
  })

  it('names a session from the start, or leaves it to its first question', async () => {
    const backend = mockBackend()
    const create = vi.spyOn(backend, 'createSession')
    const el = chat(backend)
    await inside(el).findByText(QUESTION)
    await el.newSession('chat', '', '', { meta: 'card:7', title: '  Trip to Lisbon ' })
    expect(create).toHaveBeenLastCalledWith('chat', '', '', '', '', null, { meta: 'card:7', title: 'Trip to Lisbon' })
    expect(await inside(el).findByRole('heading', { name: 'Trip to Lisbon' })).toBeInTheDocument()
    // Blank: as before, with no title passed at all.
    await el.newSession('chat', '', '', { title: '   ' })
    expect(create).toHaveBeenLastCalledWith('chat', '', '', '', '', null)
  })

  it('rejects with the server’s reason when the provider can’t run, and shows nothing new', async () => {
    const backend = mockBackend()
    vi.spyOn(backend, 'createSession').mockRejectedValue(new Error("can't start a session on Claude Code: Claude Code isn't signed in"))
    const el = chat(backend)
    await inside(el).findByText(QUESTION)
    await expect(el.newSession('chat', '', '', { provider: 'claude' })).rejects.toThrow("Claude Code isn't signed in")
    expect(el.session).toBe('s-code')
  })
})

describe('a host’s own approval prompts', () => {
  // HostToolPolicy asked, with its words for the card (decision 0027).
  const hostCard = {
    requestId: 'h1',
    tool: 'mcp__board__update_checklist',
    input: { checklist: 'Preparation to Leave', add: ['Passport'] },
    learn: [{ kind: 'tool', words: 'mcp__board__update_checklist' }],
    why: [{ by: 'host', note: 'Suggest mode' }],
    askedAt: Date.now(),
    host: { title: "Update checklist 'Preparation to Leave'", detail: 'Adds: Passport\nTicks: Book taxi' },
  }

  for (const compact of ['false', '']) {
    it(`shows the host’s words on the card in the ${compact === '' ? 'compact' : 'desktop'} layout, and answers it like any card`, async () => {
      const backend = mockBackend()
      const answer = vi.spyOn(backend, 'answerApproval')
      const needs = vi.fn()
      document.addEventListener('uncli-needs-approval', needs)
      try {
        const el = chat(backend, { compact })
        await inside(el).findByText(QUESTION)
        const client = chatClient(backend)
        const view = client.session('s-code').snapshot().view!
        client.upsertSession({ ...view, approvals: [hostCard] as unknown as typeof view.approvals })
        const card = await inside(el).findByRole('alertdialog', { name: "Update checklist 'Preparation to Leave'" })
        expect(card.textContent).toContain('Adds: Passport')
        expect(card.textContent).toContain('Ticks: Book taxi')
        // What it does is in the host's words, not the tool's raw name and
        // arguments; "This is safe" still says what it would remember, in
        // UNCLI's scoping.
        const what = card.querySelector('.what')!.textContent ?? ''
        expect(what).not.toContain('update_checklist')
        expect(what).not.toContain('{')
        expect(card.textContent).toContain('Will remember as safe: update_checklist (board)')
        await waitFor(() => expect(needs).toHaveBeenCalled())
        if (compact === '') {
          // The folded header counts it.
          expect(inside(el).getByRole('button', { name: /^Options \(\d+ needs? attention\)$/ })).toBeInTheDocument()
        }
        await fireEvent.click(within(card).getByRole('button', { name: /Allow once/ }))
        expect(answer).toHaveBeenCalledWith('s-code', 'h1', 'allow')
      } finally {
        document.removeEventListener('uncli-needs-approval', needs)
      }
    })
  }
})

describe('a host’s review of its own changes', () => {
  const request = {
    title: 'Apply 3 suggested changes to Trip Planning?',
    detail: 'From this turn.',
    items: [
      { id: 'c1', label: 'Rename “Flights” to “Flights booked”' },
      { id: 'c2', label: 'Add “Passport” to Preparation to Leave', detail: 'Checklist item' },
      { id: 'c3', label: 'Move “Hotel” to Done' },
    ],
  }

  for (const compact of ['false', '']) {
    it(`asks about them all on one card in the ${compact === '' ? 'compact' : 'desktop'} layout, and answers with what stayed ticked`, async () => {
      const needs = vi.fn()
      document.addEventListener('uncli-needs-approval', needs)
      try {
        const el = chat(mockBackend(), { compact })
        await inside(el).findByText(QUESTION)
        const answer = el.review(request)
        const card = await inside(el).findByRole('alertdialog', { name: request.title })
        expect(needs).toHaveBeenCalledOnce()
        expect(card.textContent).toContain('From this turn.')
        expect(card.textContent).toContain('3 of 3 chosen')
        expect(card.textContent).toContain('Checklist item')
        if (compact === '') expect(inside(el).getByRole('button', { name: /^Options \(\d+ needs? attention\)$/ })).toBeInTheDocument()
        // Nothing ticked: Apply waits; Discard doesn't.
        await fireEvent.click(within(card).getByRole('button', { name: 'None' }))
        expect(within(card).getByRole('button', { name: 'Apply' })).toBeDisabled()
        await fireEvent.click(within(card).getByRole('button', { name: 'All' }))
        await fireEvent.click(within(card).getByRole('checkbox', { name: /Add “Passport”/ }))
        expect(card.textContent).toContain('2 of 3 chosen')
        await fireEvent.click(within(card).getByRole('button', { name: 'Apply' }))
        expect(await answer).toEqual({ action: 'apply', items: ['c1', 'c3'] })
        await waitFor(() => expect(inside(el).queryByRole('alertdialog', { name: request.title })).toBeNull())
      } finally {
        document.removeEventListener('uncli-needs-approval', needs)
      }
    })
  }

  it('takes the host’s own buttons, and goes when the host withdraws it', async () => {
    const el = chat()
    await inside(el).findByText(QUESTION)
    const asked = el.review({ title: 'Keep these edits?', actions: [{ id: 'keep', label: 'Keep', tone: 'primary' }, { id: 'undo', label: 'Undo all', tone: 'danger' }] })
    let card = await inside(el).findByRole('alertdialog', { name: 'Keep these edits?' })
    expect(within(card).queryByRole('checkbox')).toBeNull()
    await fireEvent.click(within(card).getByRole('button', { name: 'Undo all' }))
    expect(await asked).toEqual({ action: 'undo', items: [] })

    const stop = new AbortController()
    const withdrawn = el.review(request, { signal: stop.signal })
    card = await inside(el).findByRole('alertdialog', { name: request.title })
    stop.abort()
    expect(await withdrawn).toEqual({ action: 'dismissed', items: [] })
    await waitFor(() => expect(inside(el).queryByRole('alertdialog', { name: request.title })).toBeNull())
  })

  it('stays on its own session', async () => {
    const el = chat()
    await inside(el).findByText(QUESTION)
    void el.review({ title: 'For another chat' }, { session: 's-other' })
    void el.review({ title: 'For this chat' })
    await inside(el).findByRole('alertdialog', { name: 'For this chat' })
    expect(inside(el).queryByRole('alertdialog', { name: 'For another chat' })).toBeNull()
  })
})

describe('a host’s controls in the message box', () => {
  const modes = [
    { id: 'chat', label: 'Chat', icon: 'message-circle', tone: 'success' as const, hint: "Can't change the board" },
    { id: 'suggest', label: 'Suggest', icon: 'list-checks', tone: 'warning' as const },
    { id: 'edit', label: 'Edit', icon: 'pencil-line', tone: 'danger' as const },
  ]

  it('draws a drop-down for several options, and tells the host the pick', async () => {
    const el = chat()
    const onChange = vi.fn()
    el.host = { composerControls: [{ id: 'mode', label: 'Mode', value: 'chat', options: modes, onChange }] }
    await inside(el).findByText(QUESTION)
    const button = inside(el).getByRole('button', { name: 'Mode: Chat' })
    expect(button).toHaveAttribute('aria-haspopup', 'menu')
    await fireEvent.click(button)
    await fireEvent.click(inside(el).getByRole('menuitemradio', { name: /Edit/ }))
    expect(onChange).toHaveBeenCalledWith('edit')
    // The host owns the value: it shows once the host sets it.
    el.host = { composerControls: [{ id: 'mode', label: 'Mode', value: 'edit', options: modes, onChange }] }
    expect(await inside(el).findByRole('button', { name: 'Mode: Edit' })).toBeInTheDocument()
  })

  it('moves a toggle to its next state on each click', async () => {
    const el = chat()
    const onChange = vi.fn()
    el.host = { composerControls: [{ kind: 'toggle', id: 'mode', label: 'Mode', value: 'suggest', states: modes, onChange }] }
    await inside(el).findByText(QUESTION)
    await fireEvent.click(inside(el).getByRole('button', { name: 'Mode: Suggest' }))
    expect(onChange).toHaveBeenCalledWith('edit')
  })

  it('draws a single option, or a plain action, as a button with no drop-down', async () => {
    const el = chat()
    const onChange = vi.fn()
    const onClick = vi.fn()
    el.host = {
      composerControls: [
        { id: 'mode', options: modes.slice(0, 1), onChange },
        { id: 'review', label: 'Review edits', icon: 'list-checks', onClick },
      ],
    }
    await inside(el).findByText(QUESTION)
    const only = inside(el).getByRole('button', { name: 'Chat' })
    expect(only).not.toHaveAttribute('aria-haspopup')
    await fireEvent.click(only)
    expect(onChange).toHaveBeenCalledWith('chat')
    await fireEvent.click(inside(el).getByRole('button', { name: 'Review edits' }))
    expect(onClick).toHaveBeenCalled()
  })

  it('makes room for anything the host puts in the composer-controls slot', async () => {
    const el = chat()
    await inside(el).findByText(QUESTION)
    expect(el.shadowRoot!.querySelector('slot[name="composer-controls"]')).toBeNull()
    const mine = document.createElement('button')
    mine.slot = 'composer-controls'
    mine.textContent = 'My own'
    el.append(mine)
    await waitFor(() => expect(el.shadowRoot!.querySelector('slot[name="composer-controls"]')).not.toBeNull())
  })
})

describe('what the chat remembers', () => {
  afterEach(() => localStorage.clear())
  const optionsOf = (el: Element) => inside(el).getByRole('button', { name: /^Options/ })

  it('keeps the Options open through a switch of layout and a remount', async () => {
    const el = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    await inside(el).findByText(QUESTION)
    await fireEvent.click(optionsOf(el))
    expect(optionsOf(el)).toHaveAttribute('aria-expanded', 'true')
    // Wider, then narrow again: the header is drawn afresh each time.
    el.setAttribute('compact', 'false')
    await waitFor(() => expect(inside(el).queryByRole('button', { name: /^Options/ })).toBeNull())
    el.setAttribute('compact', '')
    await waitFor(() => expect(optionsOf(el)).toHaveAttribute('aria-expanded', 'true'))
    // The host mounts the chat again (another card's, say).
    el.remove()
    const again = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    await inside(again).findByText(QUESTION)
    expect(optionsOf(again)).toHaveAttribute('aria-expanded', 'true')
  })

  it('shares one memory between the chats on the page with the same key, and only those', async () => {
    const one = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    const two = chat(mockBackend(), { compact: '', 'storage-key': 'host' })
    const other = chat(mockBackend(), { compact: '', 'storage-key': 'elsewhere' })
    for (const el of [one, two, other]) await inside(el).findByText(QUESTION)
    await fireEvent.click(optionsOf(one))
    await waitFor(() => expect(optionsOf(two)).toHaveAttribute('aria-expanded', 'true'))
    expect(optionsOf(other)).toHaveAttribute('aria-expanded', 'false')
    expect(JSON.parse(localStorage.getItem('uncli-layout:host')!)).toMatchObject({ optionsOpen: true, scope: 'project' })
  })

  it('remembers nothing in the page’s storage without a key', async () => {
    const el = chat(mockBackend(), { compact: '' })
    await inside(el).findByText(QUESTION)
    await fireEvent.click(optionsOf(el))
    expect(Object.keys(localStorage).filter(k => k.startsWith('uncli'))).toEqual([])
  })
})

describe('the folded header', () => {
  it('marks Options when something inside wants the user, and says so', async () => {
    const el = chat(mockBackend({ unattended: true }), { compact: '' })
    await inside(el).findByText(QUESTION)
    // Unattended, and the mock's MCP servers that need signing in; Unattended
    // is marked on the button too, and named.
    const options = inside(el).getByRole('button', { name: /^Options \(\d+ needs? attention\) You're away/ })
    expect(options.querySelector('.dot')).not.toBeNull()
    expect(options.querySelector('.marks')).not.toBeNull()
    await fireEvent.click(options)
    // Open, the option shows for itself: the dot goes from Options, and the
    // MCP servers' own button (with its dot) is there, which the compact
    // header otherwise has no room for.
    expect(inside(el).getByRole('button', { name: 'Options' }).querySelector('.dot')).toBeNull()
    expect(inside(el).getByRole('button', { name: /MCP servers/ })).toBeInTheDocument()
  })

  it('turns off an MCP server the user won’t sign in to, so it stops asking', async () => {
    const backend = mockBackend()
    const toggle = vi.spyOn(backend, 'mcpToggle')
    const el = chat(backend, { compact: '' })
    await inside(el).findByText(QUESTION)
    await fireEvent.click(inside(el).getByRole('button', { name: /^Options/ }))
    await fireEvent.click(inside(el).getByRole('button', { name: /MCP servers/ }))
    const offs = await inside(el).findAllByRole('button', { name: 'Turn off' })
    await fireEvent.click(offs[0]!)
    expect(toggle).toHaveBeenCalledWith('s-code', expect.any(String), false)
    expect(await inside(el).findByRole('button', { name: 'Turn on' })).toBeInTheDocument()
  })

  it('opens the side panel under the header, closed from the header, with no close button of its own', async () => {
    const el = chat(mockBackend(), { compact: '' })
    await inside(el).findByText(QUESTION)
    const toggle = inside(el).getAllByRole('button', { name: /side panel|outline/i })[0]!
    await fireEvent.click(toggle)
    await inside(el).findByText('On this page')
    // The host's corner (its own close button, say) stays free of a second one.
    expect(inside(el).queryByRole('button', { name: 'Close' })).toBeNull()
    await fireEvent.click(toggle)
    await waitFor(() => expect(inside(el).queryByText('On this page')).toBeNull())
  })
})

describe('setting up the CLI', () => {
  it('shows the setup steps instead of the chat until the CLI is installed and signed in', async () => {
    const backend = mockBackend({ cli: { installed: false, loggedIn: false } })
    const el = chat(backend)
    const button = (name: string) => [...el.shadowRoot!.querySelectorAll('button')].find(b => b.textContent?.includes(name))
    await waitFor(() => expect(el.shadowRoot!.textContent).toContain("Let's get you set up"))
    await fireEvent.click(button('Download')!)
    await waitFor(() => expect(button('Sign in')).toBeTruthy(), { timeout: 3000 })
    expect(el.shadowRoot!.textContent).not.toContain(QUESTION)
  })

  it('says the CLI is being updated while its new version downloads, with nothing to click', async () => {
    const el = chat(mockBackend({ cli: { installed: false, loggedIn: false, updating: true, version: '3.0.0' } }))
    await waitFor(() => expect(el.shadowRoot!.textContent).toContain('Updating Claude Code'))
    expect(el.shadowRoot!.textContent).toContain('Version 3.0.0 is downloading')
    expect(inside(el).getByRole('progressbar')).toBeTruthy()
    expect([...el.shadowRoot!.querySelectorAll('button')].some(b => b.textContent?.includes('Download'))).toBe(false)
  })

  it('on a host’s UNCLI, opens the sign-in page on a click, through the host’s openLink first', async () => {
    const mock = mockBackend({ cli: { loggedIn: false } })
    const backend = { ...mock, kind: 'http' as const, canSetUp: true }
    const opened = vi.spyOn(backend, 'openURL')
    const el = chat(backend)
    const openLink = vi.fn(() => true)
    el.host = { openLink }
    const button = (name: string) => [...el.shadowRoot!.querySelectorAll('button')].find(b => b.textContent?.includes(name))
    await waitFor(() => expect(button('Sign in')).toBeTruthy())
    await fireEvent.click(button('Sign in')!)
    await waitFor(() => expect(button('Open the sign-in page')).toBeTruthy())
    await fireEvent.click(button('Open the sign-in page')!)
    expect(openLink).toHaveBeenCalledWith(expect.stringMatching(/^https:\/\//))
    expect(opened).not.toHaveBeenCalled()
  })

  it('is offered by a host’s own UNCLI and the paired phone’s app, not by a bare connection', () => {
    expect(canSetUp(mountedBackend('/uncli'))).toBe(true)
    expect(canSetUp(httpBackend({ base: 'https://pc.example:9871', token: () => 'tok' }))).toBe(false)
    expect(canSetUp(mockBackend())).toBe(true)
  })
})

describe('the host adapter', () => {
  it('hands the host its own links from answers, kept by link-schemes, and opens nothing itself', async () => {
    const backend = mockBackend()
    const openLink = vi.fn((href: string) => href.startsWith('bruv:'))
    const opened = vi.spyOn(backend, 'openURL')
    const el = chat(backend, { 'link-schemes': 'bruv javascript' })
    el.host = { openLink }
    await inside(el).findByText(QUESTION)
    const client = chatClient(backend)
    const page = client.session('s-code').snapshot().pages![0]!
    client.upsertPage({ ...page, answerMd: 'See [the card](bruv:card:42) and [a script](javascript:alert(1)).' })
    const links = () => [...el.shadowRoot!.querySelectorAll<HTMLAnchorElement>('.answer a')]
    await waitFor(() => expect(links().map(a => a.textContent)).toContain('the card'))
    const link = links().find(a => a.textContent === 'the card')!
    expect(link).toHaveAttribute('href', 'bruv:card:42')
    // javascript: is never a host's scheme: that link loses its target.
    expect(links().find(a => a.textContent === 'a script')?.getAttribute('href') ?? '').not.toMatch(/javascript/)
    await fireEvent.click(link)
    expect(openLink).toHaveBeenCalledWith('bruv:card:42')
    expect(opened).not.toHaveBeenCalled()
  })

  it('shows the host’s strings for UNCLI’s', async () => {
    const el = document.createElement('uncli-chat') as UncliChat
    el.host = { t: key => (key === 'composer.placeholder' ? 'Frag etwas' : undefined) }
    el.session = 's-code'
    el.backend = mockBackend()
    document.body.append(el)
    await inside(el).findByText(QUESTION)
    expect(el.shadowRoot!.querySelector('textarea')).toHaveAttribute('placeholder', 'Frag etwas')
  })

  it('sends what the host says is in front of the user with each turn, hidden from the chat', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    const el = chat(backend)
    el.host = { turnContext: () => 'Card 42: Offline cards (in progress)' }
    await inside(el).findByText(QUESTION)
    const box = el.shadowRoot!.querySelector('textarea')!
    await fireEvent.input(box, { target: { value: 'What’s left on it?' } })
    await fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(send).toHaveBeenCalledWith('s-code', 'What’s left on it?', [], { context: 'Card 42: Offline cards (in progress)' }))
    const page = chatClient(backend).session('s-code').snapshot().pages!.at(-1)!
    expect(page.question).toBe('What’s left on it?')
    expect(page.directives).toContain('Card 42: Offline cards (in progress)')
  })

  it('offers the host’s @mentions as the user types, and puts the chosen one in the message', async () => {
    const el = chat()
    const complete = vi.fn((q: string) => (q.toLowerCase().startsWith('off') ? [{ label: 'Offline cards', detail: 'card', insert: '[Offline cards](bruv:card:42)' }] : []))
    el.host = { complete }
    await inside(el).findByText(QUESTION)
    const box = el.shadowRoot!.querySelector('textarea')!
    box.focus()
    await fireEvent.input(box, { target: { value: 'Look at @Off' } })
    expect(await inside(el).findByRole('option', { name: /Offline cards/ })).toBeInTheDocument()
    expect(complete).toHaveBeenCalledWith('Off')
    // Enter picks the mention; it doesn't send.
    await fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(box.value).toBe('Look at [Offline cards](bruv:card:42) '))
    expect(inside(el).queryByRole('option', { name: /Offline cards/ })).toBeNull()
  })

  it('lets the host say Enter starts a new line, with Ctrl+Enter to send', async () => {
    const backend = mockBackend()
    const send = vi.spyOn(backend, 'send')
    const el = chat(backend)
    el.host = { enter: 'newline' }
    await inside(el).findByText(QUESTION)
    const box = el.shadowRoot!.querySelector('textarea')!
    expect(box).toHaveAttribute('placeholder', 'Ask anything. Ctrl+Enter to send')
    await fireEvent.input(box, { target: { value: 'Two lines' } })
    await fireEvent.keyDown(box, { key: 'Enter' })
    expect(send).not.toHaveBeenCalled()
    await fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true })
    await waitFor(() => expect(send).toHaveBeenCalledWith('s-code', 'Two lines', []))
  })

  it('asks the host first about Escape and Ctrl+Enter; a host that cancels keeps the key', async () => {
    const el = chat()
    await inside(el).findByText(QUESTION)
    const escapes = vi.fn((e: Event) => e.preventDefault())
    const submits = vi.fn()
    document.addEventListener('uncli-escape', escapes)
    document.addEventListener('uncli-submit', submits)
    const box = inside(el).getByRole('textbox')
    const esc = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, composed: true, cancelable: true })
    box.dispatchEvent(esc)
    expect(escapes).toHaveBeenCalledOnce()
    expect(esc.defaultPrevented).toBe(true)
    box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true, composed: true, cancelable: true }))
    await waitFor(() => expect(submits).toHaveBeenCalledOnce())
    document.removeEventListener('uncli-escape', escapes)
    document.removeEventListener('uncli-submit', submits)
  })
})
