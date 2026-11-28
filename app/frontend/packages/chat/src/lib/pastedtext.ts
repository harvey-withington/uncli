// Large pastes (a log, a stack trace, a data file) and how they show.
//
// Ctrl+V: the paste goes in the message as it always did, wrapped in
// <pasted-text lines="N">…</pasted-text> so it can be told apart. The box
// shows a token for it ("[Pasted text #1 · 240 lines]"), and every place a
// question is shown (the page, the queued message, pins, search) shows a
// "Pasted text" placeholder that opens to the text. The CLI gets the text
// in the tags, which read as a clear boundary.
// Ctrl+Shift+V: the text goes in the box as text, as before.
// Ctrl+Alt+V: the text attaches as a text document instead (a chip, like a
// file), sent as Claude Desktop sends one.

export const LARGE_PASTE_LINES = 20
export const LARGE_PASTE_CHARS = 2000
// The backend's limit for text attachments (attach.MaxText).
export const MAX_PASTED_TEXT = 512 << 10

// lineCount counts lines as an editor shows them: a final newline doesn't
// start another.
export function lineCount(text: string): number {
  if (!text) return 0
  return text.replace(/\r?\n$/, '').split(/\r?\n/).length
}

// isLargePaste: long enough, in lines or characters, to show as a
// placeholder.
export function isLargePaste(text: string): boolean {
  return text.length >= LARGE_PASTE_CHARS || lineCount(text) >= LARGE_PASTE_LINES
}

// wrapPaste is a paste as the message carries it.
export function wrapPaste(paste: string): string {
  const body = paste.replace(/\r\n/g, '\n').replace(/\n+$/, '')
  return `<pasted-text lines="${lineCount(body)}">\n${body}\n</pasted-text>`
}

const BLOCK = /<pasted-text lines="(\d+)">\n([\s\S]*?)\n<\/pasted-text>/g

// A question in parts: what was typed, and each paste with its line count.
export type QuestionPart = { text: string } | { paste: string; lines: number }

export function questionParts(question: string): QuestionPart[] {
  const parts: QuestionPart[] = []
  let at = 0
  for (const m of question.matchAll(BLOCK)) {
    if (m.index > at) parts.push({ text: question.slice(at, m.index) })
    parts.push({ paste: m[2] ?? '', lines: Number(m[1]) })
    at = m.index + m[0].length
  }
  if (at < question.length) parts.push({ text: question.slice(at) })
  return parts
}

// hasPaste: a question with a pasted block in it.
export function hasPaste(question: string): boolean {
  return questionParts(question).some(p => 'paste' in p)
}

// pastePlaceholder is how a paste shows on one line.
export function pastePlaceholder(lines: number): string {
  return lines === 1 ? '[Pasted text · 1 line]' : `[Pasted text · ${lines} lines]`
}

// questionLine is a question on one line, each paste as its placeholder
// (pins, search, the queued message).
export function questionLine(question: string): string {
  return questionParts(question)
    .map(p => ('paste' in p ? pastePlaceholder(p.lines) : p.text))
    .join('')
    .replace(/\s+/g, ' ')
    .trim()
}

// unwrapPastes is a question with the pastes as plain text, as the user
// pasted them (Copy).
export function unwrapPastes(question: string): string {
  return questionParts(question).map(p => ('paste' in p ? p.paste : p.text)).join('')
}

// The message box's token for paste n, and how tokens are found again.
export function pasteToken(n: number, lines: number): string {
  return `[Pasted text #${n} · ${lines === 1 ? '1 line' : `${lines} lines`}]`
}
const TOKEN = /\[Pasted text #(\d+) · \d+ lines?\]/g

// expandTokens is the message to send from the box: each token still there
// becomes its paste, wrapped; a token without a paste stays as typed.
export function expandTokens(text: string, pastes: readonly string[]): string {
  return text.replace(TOKEN, (token, n: string) => {
    const p = pastes[Number(n) - 1]
    return p === undefined ? token : wrapPaste(p)
  })
}

// collapsePastes is the box's view of a message: each pasted block back as
// a token, numbered from 1 (a draft loaded, a queued message taken back).
export function collapsePastes(message: string): { text: string; pastes: string[] } {
  const pastes: string[] = []
  const text = questionParts(message)
    .map(p => {
      if (!('paste' in p)) return p.text
      pastes.push(p.paste)
      return pasteToken(pastes.length, p.lines)
    })
    .join('')
  return { text, pastes }
}

// textBytes is text as UTF-8, as it's sent and counted against the limit.
export function textBytes(text: string): Uint8Array {
  return new TextEncoder().encode(text)
}

// base64 of bytes, a chunk at a time (spreading half a megabyte into one
// call overflows the stack).
export function toBase64(bytes: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(bin)
}
