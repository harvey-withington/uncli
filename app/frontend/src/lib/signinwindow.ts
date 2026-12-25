import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
import type { Backend, Bootstrap } from '@goodegg/uncli-chat/lib/api'

// opensWindow: a CLI that signs in only in a terminal opens in a window of
// its own, which UNCLI can do on a Windows PC's own screen. Anywhere else
// its terminal is drawn in UNCLI (TerminalSignIn, decision 0056).
export function opensWindow(backend: Pick<Backend, 'kind'>, boot: Pick<Bootstrap, 'platform'> | null): boolean {
  return atServer(backend) && boot?.platform === 'windows'
}
