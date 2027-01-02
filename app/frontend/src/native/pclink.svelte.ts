// One paired PC in the Android app: its own store over its own connection,
// open for as long as the app is, so its sessions stay current in the list
// whichever PC's session shows.
import { withServer } from '@goodegg/uncli-chat/lib/api'
import type { Shell } from '@goodegg/uncli-chat/lib/shell.svelte'
import { AppStore } from '../stores/app.svelte'
import type { ServerVersion } from '../mobile/version'
import type { NativeHost, PhonePC } from './host'

export type LinkState = 'connecting' | 'online' | 'offline' | 'unpaired'

export class PcLink {
  readonly app: AppStore
  name = $state('')
  failed = $state('') // why its sessions couldn't be fetched
  version = $state<ServerVersion | null>(null)
  private unpaired = $state(false)
  private loading: Promise<void> | null = null

  constructor(readonly pc: PhonePC, private host: NativeHost, shell: Shell) {
    this.name = pc.name
    this.app = new AppStore(withServer(host.backend(pc, () => (this.unpaired = true)), pc.key), { openLast: false, shell })
    this.app.outline.open = false // it covers the page on a phone
  }

  get state(): LinkState {
    if (this.unpaired) return 'unpaired'
    const c = this.app.connection
    if (c) return c.state === 'connecting' && this.failed ? 'offline' : c.state
    return this.failed ? 'offline' : this.app.ready ? 'online' : 'connecting'
  }

  start() {
    return this.fetchList(() => this.app.init())
  }

  // retry fetches the list again after it couldn't be: Try again, or the
  // connection coming back by itself.
  async retry() {
    if (this.failed) await this.fetchList(() => this.app.load())
  }

  async readVersion() {
    this.version = (await this.host.version(this.pc)) ?? this.version
  }

  has(id: string): boolean {
    return this.app.sessions.some(s => s.id === id)
  }

  // refresh looks for sessions the list doesn't have: it waits for the
  // first load where that's still running, and else fetches the list again.
  async refresh() {
    if (this.loading) return this.loading
    if (!this.app.ready) return this.failed ? this.retry() : this.start()
    await this.app.resync()
  }

  // One fetch at a time: a second caller waits for the one under way.
  private fetchList(get: () => Promise<void>): Promise<void> {
    this.loading ??= this.fetchOnce(get).finally(() => (this.loading = null))
    return this.loading
  }

  private async fetchOnce(get: () => Promise<void>) {
    this.failed = ''
    try {
      await get()
    } catch (e) {
      this.failed = e instanceof Error ? e.message : String(e)
    }
  }

  // showing tells the PC which of its sessions the phone shows, if any: a
  // turn ending there is read, not Unread.
  async showing(id: string) {
    try {
      await this.app.backend.focus(id)
    } catch {
      // Offline: said again once it reconnects.
    }
  }

  destroy() {
    this.app.destroy()
  }
}
