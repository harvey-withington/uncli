import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'

async function ask(text: string) {
  const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
  await fireEvent.input(box, { target: { value: text } })
  await fireEvent.click(await screen.findByRole('button', { name: 'Send' }, { timeout: 4000 }))
}

// An MCP server asking for something mid-turn (decision 0043): its card
// waits, the CLI's tool with it, until it's answered.
describe('MCP servers asking the user', () => {
  it('fills in a form: Send waits for what it needs, then sends each value as its kind', async () => {
    const backend = mockBackend()
    const answer = vi.spyOn(backend, 'answerElicitation')
    render(App, { props: { backend } })
    await ask('book a room for me')
    const card = within(await screen.findByRole('alertdialog', { name: 'elicit asks' }, { timeout: 4000 }))
    expect(card.getByText('Which room should I book?')).toBeInTheDocument()
    expect(card.getByText('Where to stay')).toBeInTheDocument()
    const send = card.getByRole('button', { name: 'Send' })
    expect(send).toBeDisabled() // City and Room are required
    expect(card.getByRole('spinbutton', { name: 'Nights' })).toHaveValue(2) // the server's default

    await fireEvent.input(card.getByRole('textbox', { name: /City/ }), { target: { value: 'Porto' } })
    expect(send).toBeDisabled()
    await fireEvent.click(card.getByRole('radio', { name: 'Double' }))
    await fireEvent.click(card.getByRole('checkbox', { name: 'Breakfast' }))
    await fireEvent.input(card.getByRole('spinbutton', { name: 'Nights' }), { target: { value: '3' } })
    expect(send).toBeEnabled()
    await fireEvent.click(send)
    expect(answer).toHaveBeenCalledWith('s-code', expect.any(String), 'accept', { city: 'Porto', nights: 3, breakfast: true, room: 'double' })
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    expect(await screen.findByText(/Booked a double room in Porto for 3 nights, with breakfast/, {}, { timeout: 5000 })).toBeInTheDocument()
  }, 20000)

  it('shows a link with its site, opens it on Open link and waits, declines, and dismisses', async () => {
    const backend = mockBackend()
    const answer = vi.spyOn(backend, 'answerElicitation')
    const open = vi.spyOn(backend, 'openURL').mockResolvedValue()
    render(App, { props: { backend } })
    await ask('confirm on the portal please')
    let card = within(await screen.findByRole('alertdialog', { name: 'elicit asks' }, { timeout: 4000 }))
    expect(card.getByText('example.com')).toBeInTheDocument()
    expect(card.getByText('https://example.com/portal/confirm?booking=42')).toBeInTheDocument()
    await fireEvent.click(card.getByRole('button', { name: 'Open link' }))
    expect(open).toHaveBeenCalledWith('https://example.com/portal/confirm?booking=42')
    expect(answer).toHaveBeenCalledWith('s-code', expect.any(String), 'accept', null)
    // Opened: it waits for the user to finish there, asking nothing.
    const waiting = within(await screen.findByRole('status', { name: 'elicit asks' }))
    expect(waiting.getByText('Waiting for you to finish on example.com')).toBeInTheDocument()
    expect(waiting.queryByRole('button', { name: 'Decline' })).toBeNull()
    await fireEvent.click(waiting.getByRole('button', { name: 'Open link again' }))
    expect(open).toHaveBeenCalledTimes(2)
    expect(answer).toHaveBeenCalledTimes(1)
    expect(await screen.findByText(/The booking is confirmed on the portal/, {}, { timeout: 5000 })).toBeInTheDocument()
    expect(screen.queryByRole('status', { name: 'elicit asks' })).toBeNull()

    await ask('confirm on the portal again')
    card = within(await screen.findByRole('alertdialog', { name: 'elicit asks' }, { timeout: 6000 }))
    await fireEvent.click(card.getByRole('button', { name: 'Decline' }))
    expect(answer).toHaveBeenLastCalledWith('s-code', expect.any(String), 'decline', null)
    expect(await screen.findByText(/declined, so the booking is still unconfirmed/, {}, { timeout: 5000 })).toBeInTheDocument()

    // Dismissed: cancel, not decline.
    await ask('confirm on the portal once more')
    card = within(await screen.findByRole('alertdialog', { name: 'elicit asks' }, { timeout: 6000 }))
    await fireEvent.click(card.getByRole('button', { name: 'Dismiss' }))
    expect(answer).toHaveBeenLastCalledWith('s-code', expect.any(String), 'cancel', null)
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
  }, 30000)
})
