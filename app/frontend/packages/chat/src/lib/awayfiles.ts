// Files of a session on another machine (a phone, or a paired server's
// session on this PC): what would open on that machine's screen opens here
// instead (decision 0058). Text and media show on the File tab; the rest in the
// browser, through a signed link; and any of them can be downloaded.
import type { Backend } from './api'
import { showsOnFileTab } from './files'
import { watchPathOf } from './watched'

interface Chat {
  backend: Pick<Backend, 'kind' | 'fileLink' | 'openURL'>
  hasTab(sessionId: string, tab: 'file'): boolean
  watchFile(sessionId: string, path: string): void
}

// showFile shows a file by its full path: on the File tab when it's text or
// media in the session's folder, else in the browser.
export async function showFile(chat: Chat, sessionId: string, workdir: string, path: string): Promise<void> {
  const watch = watchPathOf(workdir, path)
  if (watch && showsOnFileTab(path) && chat.hasTab(sessionId, 'file')) chat.watchFile(sessionId, watch)
  else await openFile(chat, sessionId, path)
}

export async function openFile({ backend }: Pick<Chat, 'backend'>, sessionId: string, path: string): Promise<void> {
  await backend.openURL(await backend.fileLink(sessionId, path))
}

export async function saveFile({ backend }: Pick<Chat, 'backend'>, sessionId: string, path: string): Promise<void> {
  await download(backend, await backend.fileLink(sessionId, path))
}

// download saves what a signed link opens: from the page itself when it's
// the server's own (a phone's browser would block a new tab), else in this
// PC's browser.
export async function download(backend: Pick<Backend, 'kind' | 'openURL'>, link: string): Promise<void> {
  const url = new URL(link, globalThis.location?.href)
  if (url.protocol.startsWith('http')) url.searchParams.set('dl', '1')
  if (backend.kind !== 'http' || url.origin !== globalThis.location?.origin) return backend.openURL(url.href)
  const a = document.createElement('a')
  a.href = url.href
  a.download = ''
  a.click()
}
