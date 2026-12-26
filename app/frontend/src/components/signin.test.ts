import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { combinedBackend } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openTab } from './settings.testutil'

describe('A session whose CLI isn\'t signed in, before any message', () => {
  it('says so, with a button to its sign-in in Settings', async () => {
    history.replaceState(null, '', '/?signin=start')
    render(App, { props: { backend: mockBackend() } })
    history.replaceState(null, '', '/')
    await fireEvent.click((await screen.findAllByText('New code session'))[0]!)
    expect(await screen.findByText(/Antigravity CLI isn't signed in/)).toBeInTheDocument()
    await fireEvent.click(screen.getByRole('button', { name: 'Sign in in Settings' }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    const section = within(await settings.findByRole('region', { name: 'Antigravity CLI' }))
    expect(section.getByRole('button', { name: 'Sign in again' })).toBeInTheDocument()
  })
})

describe('A turn whose sign-in failed', () => {
  it('signs in again right there, then sends the question again', async () => {
    const backend = mockBackend({ signInFailed: true })
    const send = vi.spyOn(backend, 'send')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.click(screen.getByText('Plan a weekend in Lisbon'))
    await screen.findByRole('heading', { name: 'Plan a weekend in Lisbon' })
    // The latest page is the failed one.
    await fireEvent.keyDown(window, { key: 'End' })
    const box = (await screen.findByText(/Claude couldn't use your Claude sign-in/)).closest('.signin-failed') as HTMLElement
    expect(within(box).getByText(/401 OAuth token has expired/)).toBeInTheDocument()
    // Said once, in the card with what to do; not again in the header.
    expect(screen.getAllByText(/401 OAuth token has expired/)).toHaveLength(1)

    await fireEvent.click(within(box).getByRole('button', { name: 'Sign in again' }))
    const code = await within(box).findByRole('textbox', { name: 'Code from the sign-in page' })
    await fireEvent.input(code, { target: { value: 'wrong' } })
    await fireEvent.click(within(box).getByRole('button', { name: 'Finish sign-in' }))
    expect(await within(box).findByText(/Invalid code/)).toBeInTheDocument()

    await fireEvent.click(within(box).getByRole('button', { name: 'Sign in again' }))
    await fireEvent.input(await within(box).findByRole('textbox', { name: 'Code from the sign-in page' }), { target: { value: 'good-code' } })
    await fireEvent.click(within(box).getByRole('button', { name: 'Finish sign-in' }))
    expect(await within(box).findByText(/Signed in again/)).toBeInTheDocument()

    await fireEvent.click(within(box).getByRole('button', { name: 'Send again' }))
    await waitFor(() => expect(send).toHaveBeenCalledWith('s-chat', 'Which of those cafés open before 8?', []))
  }, 15000)

  it('can also be signed in again from Settings, where the sign-in may still look fine', async () => {
    render(App, { props: { backend: mockBackend() } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await openTab(settings.getByRole('tab', { name: 'AI Providers' }))
    const section = within(settings.getByRole('region', { name: 'Claude Code' }))
    expect(section.getByText(/If Claude says your sign-in failed or expired, sign in again here/)).toBeInTheDocument()
    await fireEvent.click(section.getByRole('button', { name: 'Sign in again' }))
    expect(await section.findByRole('textbox', { name: 'Code from the sign-in page' })).toBeInTheDocument()
  })
})

describe('A turn whose sign-in failed on a paired UNCLI', () => {
  it('signs that PC’s CLI in again, not this one’s (decision 0034)', async () => {
    history.replaceState(null, '', '/?peers=on&signin=peer')
    try {
      // The window as the app runs it: this PC's backend, with its paired servers'.
      const base = mockBackend()
      const here = vi.spyOn(base, 'signIn')
      const workshop = base.peer('workshop.tail2ebd58.ts.net:9871')
      const there = vi.spyOn(workshop, 'signIn')
      render(App, { props: { backend: combinedBackend(base) } })
      await fireEvent.click(await screen.findByText('Draft the 0.4 release notes', {}, { timeout: 6000 }))
      await screen.findByRole('heading', { name: 'Draft the 0.4 release notes' })
      await fireEvent.keyDown(window, { key: 'End' })
      const box = (await screen.findByText(/Claude couldn't use your Claude sign-in/)).closest('.signin-failed') as HTMLElement
      await fireEvent.click(within(box).getByRole('button', { name: 'Sign in again' }))
      await waitFor(() => expect(there).toHaveBeenCalled())
      expect(here).not.toHaveBeenCalled()
      // That PC's link isn't opened here by itself: it's offered.
      expect(await within(box).findByRole('button', { name: 'Open the sign-in page' })).toBeInTheDocument()
    } finally {
      history.replaceState(null, '', '/')
    }
  }, 15000)
})

describe('A turn whose sign-in failed in a container', () => {
  it('sends the user to the container’s own sign-in, not this PC’s', async () => {
    const backend = mockBackend({ signInFailed: true, inContainer: true })
    const signIn = vi.spyOn(backend, 'signIn')
    render(App, { props: { backend } })
    await screen.findByRole('heading', { name: 'Fix the flaky parser test' })
    await fireEvent.click(screen.getByText('Plan a weekend in Lisbon'))
    await screen.findByRole('heading', { name: 'Plan a weekend in Lisbon' })
    await fireEvent.keyDown(window, { key: 'End' })
    const box = (await screen.findByText(/Claude couldn't use your Claude sign-in/)).closest('.signin-failed') as HTMLElement
    expect(within(box).getByText(/runs in the Sandbox container, which has a sign-in of its own/)).toBeInTheDocument()
    // Not this PC's sign-in, which isn't the one that failed.
    expect(within(box).queryByRole('button', { name: 'Sign in again' })).toBeNull()
    await fireEvent.click(within(box).getByRole('button', { name: 'Sign in for containers' }))
    const settings = within(await screen.findByRole('dialog', { name: 'Settings' }))
    expect(settings.getByRole('tab', { name: 'AI Providers', selected: true })).toBeInTheDocument()
    expect(settings.getAllByText(/Sign in for containers|Sign in with your whole/).length).toBeGreaterThan(0)
    expect(signIn).not.toHaveBeenCalled()
    // Send again is still there for afterwards.
    expect(within(box).getByRole('button', { name: 'Send again' })).toBeInTheDocument()
  }, 15000)
})
