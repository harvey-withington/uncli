// What a remote client can't do (decision 0021): things that happen on
// the server's own screen or machine. The UI shows them disabled, with
// the reason, rather than hiding them; files open their own way
// (lib/awayfiles.ts). The desktop is a remote client of
// its paired servers' sessions (decision 0031), so it asks per session.
import { LOCAL, parseRef, type Backend } from './api'
import { t } from './i18n.svelte'

// atServer: the backend is the window on the server itself (or the mock),
// so the server's screen, folders and editors are here; and the session,
// if one is given, runs on this PC rather than a paired server.
export function atServer(backend: Pick<Backend, 'kind'>, sessionId?: string | null): boolean {
  return backend.kind !== 'http' && (!sessionId || parseRef(sessionId).server === LOCAL)
}

// canSetUp: the CLIs can be installed and signed in to through the
// backend: the window's, the mock's, a paired phone's (decision 0054), or a
// host's own UNCLI (decision 0027), whose page is its user's way in.
export function canSetUp(backend: Pick<Backend, 'kind' | 'canSetUp'>): boolean {
  return atServer(backend) || !!backend.canSetUp
}

// onlyAtServer is the reason shown on what a remote client can't use.
export function onlyAtServer(): string {
  return t('remote.onlyAtServer')
}
