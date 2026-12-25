// A sign-in's terminal in the browser mock (decision 0056): a menu, then a
// link to approve; Enter goes on, and signs in.
import type { TerminalOutput } from '../types.js'

const MENU = '\x1b[1mWelcome to the Example CLI\x1b[0m\r\n\r\nHow do you want to sign in?\r\n\r\n\x1b[36m❯ With your account\x1b[0m\r\n  With an API key\r\n\r\n\x1b[2mUse the arrows, then Enter\x1b[0m\r\n'
const LINK = '\r\nOpen this page and approve it:\r\n\r\n\x1b[34mhttps://example.com/oauth/authorize?client_id=mock&code_challenge=2f8a0c1d9e&state=mock\x1b[0m\r\n\r\nThen press Enter: '

const base64 = (s: string) => btoa(String.fromCharCode(...new TextEncoder().encode(s)))

export function mockTerminal(signedIn: (id: string) => void) {
  let provider = '', chunks: string[] = [], step = 0, ended = false
  let wake = () => {}
  const draw = (s: string) => { chunks.push(s); wake() }
  return {
    async startSignInTerminal(id: string, _cols: number, _rows: number) {
      provider = id
      chunks = [MENU]
      step = 0
      ended = false
      return 'terminal-1'
    },
    async readSignInTerminal(_key: string, from: number): Promise<TerminalOutput> {
      if (from >= chunks.length && !ended) await new Promise<void>(r => (wake = r))
      return { data: base64(chunks.slice(from).join('')), next: chunks.length, reset: false, ended }
    },
    async writeSignInTerminal(_key: string, text: string) {
      if (!text.includes('\r')) return draw(text.startsWith('\x1b') ? '' : text)
      if (step++ === 0) return draw(LINK)
      ended = true
      draw('\r\n\x1b[32mSigned in.\x1b[0m\r\n')
      signedIn(provider)
    },
    async resizeSignInTerminal() {},
    async closeSignInTerminal() { ended = true; wake() },
  }
}
