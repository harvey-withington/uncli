import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openTab } from './settings.testutil'

// When to prompt and teaching the safe list, through the whole app on the
// mock backend.
async function ask(text: string) {
  const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
  await fireEvent.input(box, { target: { value: text } })
  await fireEvent.click(await screen.findByRole('button', { name: 'Send' }, { timeout: 4000 }))
}
const card = () => screen.queryByRole('alertdialog')
const level = (name: string) => screen.getByRole('button', { name: `Prompt me: ${name}` })

describe('Prompt me', () => {
  it('with the setting on, Never lets a waiting push run, and the next one runs without a card', async () => {
    const backend = mockBackend({ prefs: { neverAllowsWaiting: true } })
    const setMode = vi.spyOn(backend, 'setMode')
    render(App, { props: { backend } })
    await ask('push')
    await screen.findByRole('alertdialog', { name: 'Run a command' }, { timeout: 2000 })
    expect(level('When unsafe')).toBeInTheDocument()
    expect(level('When unsafe').title).toContain('Claude prompts you before anything unsafe')

    await fireEvent.click(level('When unsafe')) // one click on: Never
    expect(setMode).toHaveBeenCalledWith('s-code', 'never')
    await waitFor(() => expect(card()).toBeNull())
    expect(level('Never').title).toContain('Everything runs without prompting you')
    expect(await screen.findByText(/Pushed/, {}, { timeout: 3000 })).toBeInTheDocument()
    await ask('push again')
    expect(await screen.findByText('Page 3', { selector: '.seq' }, { timeout: 3000 })).toBeInTheDocument()
    expect(card()).toBeNull()
  }, 15000)

  it('clicking past Never leaves a waiting push to the user', async () => {
    render(App, { props: { backend: mockBackend() } })
    await ask('push')
    await screen.findByRole('alertdialog', { name: 'Run a command' }, { timeout: 2000 })
    await fireEvent.click(level('When unsafe'))
    await waitFor(() => expect(level('Never')).toBeInTheDocument())
    expect(card()).toHaveTextContent('This was already waiting')
    expect(screen.queryByRole('button', { name: /^Allow all/ })).toBeNull() // only one: Allow once does it
    await fireEvent.click(level('Never'))
    await waitFor(() => expect(level('Always')).toBeInTheDocument())
    expect(card()).not.toHaveTextContent('This was already waiting')
    await fireEvent.click(level('Always'), { shiftKey: true })
    await waitFor(() => expect(card()).toHaveTextContent('This was already waiting'))
    await fireEvent.click(screen.getByRole('button', { name: 'Allow once' }))
    await waitFor(() => expect(card()).toBeNull())
    await ask('push again')
    expect(await screen.findByText('Page 3', { selector: '.seq' }, { timeout: 4000 })).toBeInTheDocument()
    expect(card()).toBeNull()
  }, 15000)

  it('the arrow lists the levels, and goes straight to one', async () => {
    const backend = mockBackend()
    const setMode = vi.spyOn(backend, 'setMode')
    render(App, { props: { backend } })
    const arrow = await screen.findByRole('button', { name: 'Choose when to be prompted' })
    await fireEvent.click(arrow)
    const menu = screen.getByRole('menu', { name: 'Prompt me' })
    expect(within(menu).getAllByRole('menuitemradio')).toHaveLength(3)
    const now = within(menu).getByRole('menuitemradio', { name: /When unsafe/ })
    expect(now).toBeChecked()
    await waitFor(() => expect(now).toHaveFocus())
    await fireEvent.click(within(menu).getByRole('menuitemradio', { name: /^Always/ }))
    await waitFor(() => expect(level('Always')).toBeInTheDocument())
    expect(setMode.mock.calls).toEqual([['s-code', 'always']])
    expect(screen.queryByRole('menu')).toBeNull()
    expect(arrow).toHaveFocus()
  })

  it('one button cycles through the levels, coloured by risk; Shift+click goes back', async () => {
    const backend = mockBackend()
    const setMode = vi.spyOn(backend, 'setMode')
    render(App, { props: { backend } })
    await screen.findByRole('button', { name: 'Prompt me: When unsafe' })
    expect(level('When unsafe').title).toContain('Click for Never; Shift+click for Always.')
    await fireEvent.click(level('When unsafe'))
    await waitFor(() => expect(level('Never')).toHaveClass('warning'))
    expect(setMode).toHaveBeenLastCalledWith('s-code', 'never')
    await fireEvent.click(level('Never')) // wraps round
    await waitFor(() => expect(level('Always')).toHaveClass('success'))
    await fireEvent.click(level('Always'), { shiftKey: true }) // back
    await waitFor(() => expect(level('Never')).toBeInTheDocument())
    expect(setMode).toHaveBeenLastCalledWith('s-code', 'never')
  })

  it('under Always a card says why, and offers no "This is safe"', async () => {
    render(App, { props: { backend: mockBackend({ mode: 'always' }) } })
    expect((await screen.findByRole('button', { name: 'Prompt me: Always' })).title).toContain('Prompt before anything except reading')
    await ask('push')
    const c = await screen.findByRole('alertdialog', {}, { timeout: 2000 })
    expect(within(c).getByLabelText('Why Claude is asking')).toHaveTextContent('You asked to be prompted before anything except reading.')
    expect(within(c).queryByRole('button', { name: 'This is safe' })).toBeNull()
    expect(within(c).getByRole('button', { name: 'Allow once' })).toBeInTheDocument()
  })

  it('the shield opens Settings at Safe and unsafe', async () => {
    render(App, { props: { backend: mockBackend() } })
    await fireEvent.click(await screen.findByRole('button', { name: 'Safe and unsafe' }))
    const dlg = await screen.findByRole('dialog', { name: 'Settings' })
    expect(within(dlg).getByRole('heading', { name: 'Safe and unsafe' })).toBeInTheDocument()
  })
})

describe('What ran, and why', () => {
  it('a trace row opens the reason for each part, and "This should prompt" marks it unsafe', async () => {
    const backend = mockBackend()
    const teach = vi.spyOn(backend, 'teach')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /5 tool calls/ }))
    const label = screen.getByRole('button', { name: 'ran: safe' })
    expect(label).toHaveAttribute('aria-expanded', 'false')
    await fireEvent.click(label)
    const parts = screen.getByRole('list', { name: 'Why each part ran' })
    expect(within(parts).getByText('git status --short')).toBeInTheDocument()
    expect(within(parts).getByText('only reads, so it runs')).toBeInTheDocument()
    expect(within(parts).getByText('safe: routine work in this folder')).toBeInTheDocument()
    // Each part UNCLI judged safe has its own button; reading has none.
    const lines = within(parts).getAllByRole('listitem')
    expect(within(lines[0] as HTMLElement).queryByRole('button', { name: 'This should prompt' })).toBeNull()
    // The part the decision model judged is highlighted, with its reason.
    const judged = lines[2] as HTMLElement
    expect(judged).toHaveClass('tone-judged')
    expect(judged).toHaveTextContent("Checks the project's documentation is up to date. (judged by haiku)")
    expect(lines[1]).toHaveClass('tone-ran')
    await fireEvent.click(within(lines[1] as HTMLElement).getByRole('button', { name: 'This should prompt' }))
    await waitFor(() => expect(teach).toHaveBeenCalledWith('s-code', [{ kind: 'command', words: 'go vet' }], 'unsafe', 'project'))
    expect(await within(parts).findByText('Claude will prompt before go vet from now on.')).toBeInTheDocument()
    expect(within(judged).getByRole('button', { name: 'This should prompt' })).toBeInTheDocument() // only go vet was taught
  })

  it('Settings shows the session type list and checks a command part by part', async () => {
    const backend = mockBackend()
    const explain = vi.spyOn(backend, 'explainCommand')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: 'Safe and unsafe' }))
    const dlg = await screen.findByRole('dialog', { name: 'Settings' })
    const builtin = await within(dlg).findByRole('list', { name: 'Safe in Code sessions (built in)' })
    expect(within(builtin).getByText('git status …')).toBeInTheDocument()

    await fireEvent.input(within(dlg).getByRole('textbox', { name: 'A command to check' }), { target: { value: 'git status --short; npm test; npm publish' } })
    await fireEvent.click(within(dlg).getByRole('button', { name: 'Check' }))
    expect(explain).toHaveBeenCalledWith('s-code', 'git status --short; npm test; npm publish')
    const result = await within(dlg).findByRole('status', { name: 'What would happen to git status --short; npm test; npm publish' })
    expect(within(result).getByText('Claude prompts you first')).toBeInTheDocument()
    expect(within(result).getByText('safe: routine work in this folder')).toBeInTheDocument()
    expect(within(result).getByText('unsafe: it sends or publishes something beyond this computer')).toBeInTheDocument()
  })
})

describe('Prompting only when unsafe', () => {
  it('a card says in plain words why Claude is asking, before the command', async () => {
    render(App, { props: { backend: mockBackend() } })
    await ask('push')
    const c = await screen.findByRole('alertdialog', { name: 'Run a command' }, { timeout: 2000 })
    const why = within(c).getByLabelText('Why Claude is asking')
    expect(why).toHaveTextContent('Sends or publishes something beyond this computer.')
    // The reason comes before the command.
    const command = c.querySelector('.target') as HTMLElement
    expect(command).toHaveTextContent('git push origin main')
    expect(why.compareDocumentPosition(command) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('a tool UNCLI can not place is checked by the quick-task model first, without a card', async () => {
    render(App, { props: { backend: mockBackend() } })
    await ask('save a note')
    expect(await screen.findByText('Checking whether a command is safe to run…', {}, { timeout: 2000 })).toBeInTheDocument()
    expect(card()).toBeNull()
    const c = await screen.findByRole('alertdialog', {}, { timeout: 3000 })
    expect(within(c).getByLabelText('Why Claude is asking')).toHaveTextContent('Saves a note to your notes service, outside this computer.')
    expect(screen.queryByText('Checking whether a command is safe to run…')).toBeNull()
  })

  it('the setting can treat what UNCLI can not place as safe inside the folder', async () => {
    render(App, { props: { backend: mockBackend({ prefs: { unknownCommands: 'inside' } }) } })
    await ask('save a note')
    expect(await screen.findByText(/Saved the note/, {}, { timeout: 3000 })).toBeInTheDocument()
    expect(card()).toBeNull()
  })

  it('Settings chooses what happens when UNCLI can not tell', async () => {
    const backend = mockBackend()
    const save = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    await openTab(await screen.findByRole('tab', { name: 'Approvals' }))
    const select = await screen.findByRole('combobox', { name: "When UNCLI can't tell" })
    expect(select).toHaveValue('model')
    const never = screen.getByRole('checkbox', { name: "Switching to Never also allows what's waiting" })
    expect(never).not.toBeChecked()
    await fireEvent.click(never)
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ neverAllowsWaiting: true })))
    await fireEvent.change(select, { target: { value: 'ask' } })
    await waitFor(() => expect(save).toHaveBeenLastCalledWith(expect.objectContaining({ unknownCommands: 'ask' })))
  })
})
