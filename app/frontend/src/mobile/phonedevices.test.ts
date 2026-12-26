import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { httpBackend, letInBy, serverKey, withServer } from '@goodegg/uncli-chat/lib/api'
import type { Backend, Handlers, PairedDevice, UnlockAnswer, Unlocking } from '@goodegg/uncli-chat/lib/api'
import { mockBackend } from '@goodegg/uncli-client/mock'
import MobileApp from './MobileApp.svelte'
import UnlockDialog from './UnlockDialog.svelte'
import { fromBase64url, toBase64url, type UnlockEnv } from './unlock'
import { openTab } from '../components/settings.testutil'

// Who can reach the PC, managed from a paired phone (decision 0057).
function phoneBackend(): Backend {
  return { ...withServer(mockBackend(), serverKey(location.origin)), kind: 'http', canSetUp: true }
}

async function openRemote(backend: Backend) {
  history.replaceState(null, '', '/?remote=on&phone')
  render(MobileApp, { props: { backend } })
  await screen.findByRole('list', { name: 'Sessions' })
  await fireEvent.click(screen.getByRole('button', { name: 'Settings' }))
  await openTab(screen.getByRole('tab', { name: 'Remote access' }))
  return screen.findByRole('list', { name: 'Paired devices' })
}

afterEach(() => {
  history.replaceState(null, '', '/')
  localStorage.clear()
})

describe('devices on the phone', () => {
  it('lists them, its own without Revoke, and revokes one with those it let in', async () => {
    history.replaceState(null, '', '/?remote=on&phone')
    const backend = phoneBackend()
    const revoke = vi.spyOn(backend, 'revokeDevice')
    const list = await openRemote(backend)
    const row = (name: string) => within(within(list).getByText(name).closest('li') as HTMLElement)
    expect(row('Pixel 9').getByText('This device')).toBeInTheDocument()
    expect(row('Pixel 9').queryByRole('button')).toBeNull()
    expect(row('Laptop').getByText('Let in by Old tablet')).toBeInTheDocument()

    await fireEvent.click(row('Old tablet').getByRole('button', { name: 'Revoke' }))
    const sure = within(await screen.findByRole('dialog', { name: 'Revoke Old tablet?' }))
    await fireEvent.click(sure.getByRole('checkbox', { name: 'Also revoke what it let in: Laptop' }))
    await fireEvent.click(sure.getByRole('button', { name: 'Revoke' }))
    await waitFor(() => expect(revoke).toHaveBeenCalledWith('d2', true))
    await waitFor(() => expect(within(list).queryByText('Laptop')).toBeNull())
    // The list from the event doesn't say which is this one: it's remembered.
    expect(row('Pixel 9').getByText('This device')).toBeInTheDocument()
  })

  it('turns Remote access off only once warned, and leaves the port to the PC', async () => {
    history.replaceState(null, '', '/?remote=on&phone')
    const backend = phoneBackend()
    const set = vi.spyOn(backend, 'setRemoteAccess')
    await openRemote(backend)
    const box = screen.getByRole('checkbox', { name: 'Serve sessions to paired devices' })
    await waitFor(() => expect(box).toBeChecked())
    expect(screen.getByRole('textbox', { name: 'Port' })).toBeDisabled()
    await fireEvent.click(box)
    let sure = within(await screen.findByRole('dialog', { name: 'Turn Remote access off?' }))
    await fireEvent.click(sure.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(box).toBeChecked())
    expect(set).not.toHaveBeenCalled()
    await fireEvent.click(box)
    sure = within(await screen.findByRole('dialog', { name: 'Turn Remote access off?' }))
    await fireEvent.click(sure.getByRole('button', { name: 'Turn off' }))
    await waitFor(() => expect(set).toHaveBeenCalledWith(false, 9871))
  })

  it('shows a code and allows the device that uses it; answered at the PC, the question goes', async () => {
    history.replaceState(null, '', '/?remote=on&phone')
    const backend = phoneBackend()
    let handlers: Handlers | null = null
    const subscribe = backend.subscribe.bind(backend)
    backend.subscribe = h => { handlers = h; return subscribe(h) }
    const answer = vi.spyOn(backend, 'answerPairing').mockResolvedValue()
    await openRemote(backend)
    await fireEvent.click(await screen.findByRole('button', { name: 'Pair a device' }))
    expect(await screen.findByRole('img', { name: 'QR code of the pairing link' })).toBeInTheDocument()
    const expires = new Date(Date.now() + 5 * 60_000).toISOString()
    handlers!.pairRequest?.({ id: 'r1', name: 'New phone', by: 'Pixel 9', expires })
    const ask = within(await screen.findByRole('dialog', { name: 'Allow New phone?' }))
    expect(ask.getByText('It used the pairing code shown on Pixel 9.')).toBeInTheDocument()
    await fireEvent.click(ask.getByRole('button', { name: 'Allow' }))
    await waitFor(() => expect(answer).toHaveBeenCalledWith('r1', true))

    handlers!.pairRequest?.({ id: 'r2', name: 'Another', by: 'Pixel 9', expires })
    await screen.findByRole('dialog', { name: 'Allow Another?' })
    handlers!.pairAnswered?.('r1')
    expect(screen.getByRole('dialog', { name: 'Allow Another?' })).toBeInTheDocument()
    handlers!.pairAnswered?.('r2')
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Allow Another?' })).toBeNull())
  })
})

it('finds every device one let in, and those they let in', () => {
  const d = (id: string, approvedBy?: string): PairedDevice => ({ id, name: id, paired: '', lastSeen: '', approvedBy })
  const all = [d('c', 'b'), d('b', 'a'), d('a'), d('x', 'y'), d('y')]
  expect(letInBy(all, 'a').map(x => x.id)).toEqual(['c', 'b'])
  expect(letInBy(all, 'x')).toEqual([])
})

const json = (v: unknown) => new Response(JSON.stringify(v), { headers: { 'Content-Type': 'application/json' } })

describe('a call the PC takes only from an unlocked phone', () => {
  function server() {
    const calls: string[] = []
    let open = false
    const fetcher = (async (_url: string, init: RequestInit) => {
      const { method } = JSON.parse(String(init.body)) as { method: string }
      calls.push(method)
      if (method === 'UnlockFinish') open = true
      if (method === 'EnablePlugin' && !open) return json({ error: { code: -32001, message: 'unlock this device to do that' } })
      return json({ result: null })
    }) as unknown as typeof fetch
    return { calls, fetcher }
  }

  it('asks for the unlock once, then goes on', async () => {
    const { calls, fetcher } = server()
    const unlock = vi.fn(async (u: Unlocking) => {
      await u.start()
      await u.finish({ credential: '', clientData: '', authData: '' })
    })
    const b = httpBackend({ base: '', token: () => 'tok', fetch: fetcher, unlock })
    await Promise.all([b.enablePlugin('codex', 'h'), b.enablePlugin('grok', 'h')])
    expect(unlock).toHaveBeenCalledTimes(1)
    expect(calls.filter(c => c === 'EnablePlugin')).toHaveLength(4)
  })

  it('fails when it isn\u2019t unlocked, and without a way to', async () => {
    const { calls, fetcher } = server()
    const b = httpBackend({ base: '', token: () => 'tok', fetch: fetcher, unlock: () => Promise.reject(new Error('no')) })
    await expect(b.enablePlugin('codex', 'h')).rejects.toThrow('no')
    await expect(httpBackend({ base: '', token: () => 'tok', fetch: fetcher }).enablePlugin('codex', 'h')).rejects.toThrow('unlock this device')
    expect(calls).toEqual(['EnablePlugin', 'EnablePlugin'])
  })
})

describe('the unlock dialog', () => {
  const bytes = (...b: number[]) => new Uint8Array(b).buffer
  const env = (over: Partial<UnlockEnv['credentials']> = {}, available = true): UnlockEnv => ({
    available: async () => available,
    credentials: {
      create: vi.fn(async () => ({ rawId: bytes(1, 2), response: { clientDataJSON: bytes(3), getAuthenticatorData: () => bytes(4), getPublicKey: () => bytes(5) } }) as never),
      get: vi.fn(async () => ({ rawId: bytes(1, 2), response: { clientDataJSON: bytes(3), authenticatorData: bytes(4), signature: bytes(255, 254) } }) as never),
      ...over,
    },
  })
  const unlocking = (credential: string) => ({
    start: vi.fn(async () => ({ challenge: 'AAEC', host: 'pc.ts.net', credential, device: 'd1', name: 'Pixel' })),
    finish: vi.fn(async (_: UnlockAnswer) => {}),
  })
  const show = (u: Unlocking, e: UnlockEnv | null) => {
    const onunlocked = vi.fn(), oncancel = vi.fn()
    render(UnlockDialog, { props: { unlocking: u, onunlocked, oncancel, env: e } })
    return { onunlocked, oncancel, button: screen.getByRole('button', { name: 'Unlock' }) }
  }

  it('makes a key the first time, and signs with it after', async () => {
    const first = unlocking(''), e = env()
    const a = show(first, e)
    expect(await screen.findByText(/save a passkey for UNCLI/)).toBeInTheDocument()
    await fireEvent.click(a.button)
    await waitFor(() => expect(a.onunlocked).toHaveBeenCalled())
    expect(first.finish).toHaveBeenCalledWith({ credential: 'AQI', clientData: 'Aw', authData: 'BA', key: 'BQ' })
    const made = vi.mocked(e.credentials.create).mock.calls[0]![0]!.publicKey!
    expect(made.authenticatorSelection).toMatchObject({ authenticatorAttachment: 'platform', userVerification: 'required' })
    document.body.innerHTML = ''

    const later = unlocking('AQI'), e2 = env()
    const b = show(later, e2)
    await waitFor(() => expect(b.button).toBeEnabled())
    await fireEvent.click(b.button)
    await waitFor(() => expect(b.onunlocked).toHaveBeenCalled())
    expect(later.finish).toHaveBeenCalledWith({ credential: 'AQI', clientData: 'Aw', authData: 'BA', signature: '__4' })
    expect(vi.mocked(e2.credentials.get).mock.calls[0]![0]!.publicKey).toMatchObject({ rpId: 'pc.ts.net', userVerification: 'required' })
  })

  it('says when the phone wasn\u2019t unlocked, and tries again with a fresh challenge', async () => {
    const u = unlocking('AQI')
    const { button, onunlocked } = show(u, env({ get: () => Promise.reject(new DOMException('no', 'NotAllowedError')) }))
    await waitFor(() => expect(button).toBeEnabled())
    await fireEvent.click(button)
    expect(await screen.findByText('The phone wasn\u2019t unlocked. Try again.')).toBeInTheDocument()
    await waitFor(() => expect(u.start).toHaveBeenCalledTimes(2))
    expect(onunlocked).not.toHaveBeenCalled()
  })

  it('says what to do on a phone without a screen lock', async () => {
    const { button } = show(unlocking(''), env({}, false))
    expect(await screen.findByText(/Set a PIN or fingerprint/)).toBeInTheDocument()
    expect(button).toBeDisabled()
  })
})

it('writes bytes as the PC reads them', () => {
  const b = new Uint8Array([251, 255, 0, 1])
  expect(toBase64url(b.buffer)).toBe('-_8AAQ')
  expect([...fromBase64url('-_8AAQ')]).toEqual([251, 255, 0, 1])
})
