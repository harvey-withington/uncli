// What the Android app's own code does for its pages (decision 0063): it
// keeps the paired PCs and each one's token, makes every request to them,
// scans pairing codes and gets notifications. The pages never see a token
// and can't name an address: a request says which PC, and a path.
import { httpBackend, type Backend, type UnlockAnswer } from '@goodegg/uncli-chat/lib/api'
import type { AppRelease } from './appupdate'
import { fetchVersion, type ServerVersion } from '../mobile/version'

// PhonePC is a PC this phone is paired with. key names it in session ids
// (its host and port, as serverKey has it).
export interface PhonePC {
  key: string
  name: string
  base: string // https://host:port
  device: string // this phone's name there
}

export interface NativeHost {
  pcs(): Promise<PhonePC[]>
  deviceName(): Promise<string> // the phone's model, to start from
  scan(): Promise<string> // a QR code's text; '' when put away
  pair(link: string, device: string): Promise<PhonePC> // resolves once allowed
  cancelPair(): Promise<void>
  rename(key: string, name: string): Promise<void>
  remove(key: string): Promise<void>
  // pushOn registers for the PC's notifications and tells it; false when
  // the user doesn't allow them.
  pushOn(key: string): Promise<boolean>
  pushOff(key: string): Promise<void>
  // reload opens the pages afresh: what they may load is set as they open
  // (the paired PCs, and nothing else), so a new PC needs it.
  reload(): Promise<void>
  // asked is the session a tapped notification opened the app for, taken
  // once; onOpen, one tapped while it's open.
  asked(): Promise<string>
  onOpen(fn: (session: string) => void): () => void
  version(pc: PhonePC): Promise<ServerVersion | null>
  appVersion(): Promise<string> // this app's own
  releases(): Promise<AppRelease[]> // UNCLI's on GitHub, to find a newer app
  openURL(url: string): Promise<void> // in the phone's browser
  backend(pc: PhonePC, unauthorized: () => void): Backend
}

// The object Android's WebMessageListener puts on the page.
export interface Port {
  postMessage(message: string): void
  onmessage: ((e: { data: string }) => void) | null
}

interface Reply {
  id?: number
  ok?: unknown
  error?: string
  head?: { status: number; headers: Record<string, string> }
  chunk?: string // base64
  end?: boolean
  event?: string
  data?: unknown
}

export function toBase64(b: Uint8Array): string {
  let s = ''
  for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000))
  return btoa(s)
}

export function fromBase64(s: string): Uint8Array<ArrayBuffer> {
  const raw = atob(s)
  const out = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

async function bodyOf(body: BodyInit | null | undefined): Promise<string | undefined> {
  if (body === null || body === undefined) return undefined
  return toBase64(new Uint8Array(await new Response(body).arrayBuffer()))
}

export function androidHost(port: Port): NativeHost {
  let seq = 0
  const waiting = new Map<number, (r: Reply) => void>()
  const opens = new Set<(session: string) => void>()
  port.onmessage = e => {
    const r = JSON.parse(e.data) as Reply
    if (r.id !== undefined) waiting.get(r.id)?.(r)
    else if (r.event === 'open') opens.forEach(fn => fn(String(r.data ?? '')))
  }
  const post = (id: number, op: string, args: object) => port.postMessage(JSON.stringify({ ...args, id, op }))

  function ask<T>(op: string, args: object = {}): Promise<T> {
    const id = ++seq
    return new Promise((resolve, reject) => {
      waiting.set(id, r => {
        waiting.delete(id)
        if (r.error !== undefined) reject(new Error(r.error))
        else resolve(r.ok as T)
      })
      post(id, op, args)
    })
  }

  // fetchFrom is fetch for one PC: what httpBackend asks goes to Android's
  // side as a path, and the answer comes back a part at a time (its event
  // stream never ends).
  const fetchFrom = (pc: PhonePC): typeof fetch => async (input, init = {}) => {
    const url = String(input)
    if (!url.startsWith(`${pc.base}/`)) throw new TypeError('not an address of this PC')
    const aborted = () => new DOMException('Aborted', 'AbortError')
    const body = await bodyOf(init.body)
    if (init.signal?.aborted) throw aborted()
    const id = ++seq
    return new Promise<Response>((resolve, reject) => {
      let parts: ReadableStreamDefaultController<Uint8Array> | null = null
      const finish = (e?: Error) => {
        waiting.delete(id)
        init.signal?.removeEventListener('abort', onabort)
        if (!e) parts?.close()
        else if (parts) parts.error(e)
        else reject(e)
      }
      const cancel = () => post(++seq, 'abort', { request: id })
      const onabort = () => {
        cancel()
        finish(aborted())
      }
      init.signal?.addEventListener('abort', onabort)
      waiting.set(id, r => {
        if (r.error !== undefined) return finish(new TypeError(r.error))
        if (r.head) {
          const stream = new ReadableStream<Uint8Array>({
            start: c => void (parts = c),
            cancel: () => {
              parts = null
              cancel()
              finish()
            },
          })
          const empty = r.head.status === 204 || r.head.status === 304
          resolve(new Response(empty ? null : stream, r.head))
        }
        if (r.chunk) parts?.enqueue(fromBase64(r.chunk))
        if (r.end) finish()
      })
      post(id, 'fetch', {
        pc: pc.key, method: init.method ?? 'GET', path: url.slice(pc.base.length),
        headers: Object.fromEntries(new Headers(init.headers)), body,
      })
    })
  }

  return {
    pcs: () => ask('pcs'),
    deviceName: () => ask('deviceName'),
    scan: () => ask('scan'),
    pair: (link, device) => ask('pair', { link, device }),
    cancelPair: () => ask('cancelPair'),
    rename: (pc, name) => ask('rename', { pc, name }),
    remove: pc => ask('remove', { pc }),
    pushOn: pc => ask('pushOn', { pc }),
    pushOff: pc => ask('pushOff', { pc }),
    reload: () => ask('reload'),
    asked: () => ask('asked'),
    onOpen(fn) {
      opens.add(fn)
      return () => opens.delete(fn)
    },
    version: pc => fetchVersion(fetchFrom(pc), pc.base),
    appVersion: () => ask('appVersion'),
    releases: () => ask('releases'),
    openURL: url => ask('openURL', { url }),
    backend: (pc, unauthorized) => ({
      ...httpBackend({
        base: pc.base, token: () => null, unauthorized, setup: true, fetch: fetchFrom(pc),
        // Android asks for the fingerprint, face or PIN, and signs for it
        // (decision 0063).
        unlock: async u => {
          const { challenge, host, credential } = await u.start()
          await u.finish(await ask<UnlockAnswer>('unlock', { pc: pc.key, challenge, host, credential }))
        },
      }),
      openURL: url => ask('openURL', { url }),
    }),
  }
}
