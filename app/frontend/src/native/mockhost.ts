// The Android app on the browser mock: two PCs and one that's off, for
// tests and screenshots (?mock).
import { mockBackend } from '@goodegg/uncli-client/mock'
import type { Backend } from '@goodegg/uncli-chat/lib/api'
import type { NativeHost, PhonePC } from './host'

const pc = (name: string): PhonePC => ({
  key: `${name.toLowerCase()}.example.ts.net:9871`, name, base: `https://${name.toLowerCase()}.example.ts.net:9871`, device: 'Pixel',
})

export function mockHost(names = ['DESKTOP', 'LAPTOP', 'SERVER'], off = ['SERVER']): NativeHost & { open(id: string): void } {
  let list = names.map(pc)
  const opens = new Set<(id: string) => void>()
  return {
    open: id => opens.forEach(fn => fn(id)),
    pcs: async () => list,
    deviceName: async () => 'Pixel',
    scan: async () => 'https://newpc.example.ts.net:9871/m/#pair=K7QWM3XRP2',
    async pair() {
      const added = pc('NEWPC')
      list = [...list, added]
      return added
    },
    cancelPair: async () => {},
    rename: async () => {},
    remove: async key => void (list = list.filter(p => p.key !== key)),
    pushOn: async () => true,
    pushOff: async () => {},
    reload: async () => {},
    asked: async () => '',
    onOpen(fn) {
      opens.add(fn)
      return () => opens.delete(fn)
    },
    version: async () => ({ app: '0.32.0-alpha', protocol: 1, capabilities: [] }),
    appVersion: async () => '0.34.0-alpha',
    // ?mock&appupdate: a newer version of the app is out.
    releases: async () => (new URLSearchParams(location.search).has('appupdate')
      ? [{ tag: 'v0.35.0-alpha', files: [{ name: 'uncli-android-0.35.0-alpha.apk', url: 'https://github.com/harvey-withington/uncli/releases/download/v0.35.0-alpha/uncli-android-0.35.0-alpha.apk' }] }]
      : []),
    openURL: async () => {},
    backend(p) {
      const b: Backend = { ...mockBackend(), kind: 'http' }
      if (off.includes(p.name)) b.bootstrap = () => Promise.reject(new Error('no answer'))
      return b
    },
  }
}
