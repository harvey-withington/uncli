// Fountain (fountain.io), the plain-text screenplay format, read into the
// elements a screenplay is laid out from: the title page, scene headings,
// action, characters with their dialogue and parentheticals, transitions,
// centred text, lyrics, page breaks, and the writer's sections, synopses
// and notes. The text is untrusted: it becomes plain values that the
// Screenplay component lays out, never HTML.

// A run of text with its emphasis; a note ([[ ]]) is the writer's, not the
// script's.
export interface Run {
  text: string
  bold?: boolean
  italic?: boolean
  underline?: boolean
  note?: boolean
}
export type Line = Run[]

export interface Speech {
  character: Line
  dual: boolean
  parts: { kind: 'dialogue' | 'paren' | 'lyric'; text: Line }[]
}

export type Element =
  | { kind: 'scene'; text: Line; number: string }
  | { kind: 'action'; lines: Line[] }
  | { kind: 'centered'; text: Line }
  | { kind: 'transition'; text: Line }
  | { kind: 'lyric'; text: Line }
  | { kind: 'speech'; speech: Speech }
  | { kind: 'dual'; left: Speech; right: Speech }
  | { kind: 'section'; depth: number; text: string }
  | { kind: 'synopsis'; text: string }
  | { kind: 'pagebreak' }

export interface TitleField {
  key: string // lower case: title, credit, author, source, draft date, contact…
  lines: Line[]
}

export interface Screenplay {
  title: TitleField[]
  elements: Element[]
}

const SCENE = /^(int|ext|est|int\.?\/ext|i\/e)[. ]/i
const SCENE_NUMBER = /\s+#([\w.-]+)#\s*$/
const TITLE_KEY = /^([A-Za-z][A-Za-z ]*):(.*)$/

const blank = (s: string | undefined) => s === undefined || s.trim() === ''
const upper = (s: string) => /\p{Lu}/u.test(s) && s === s.toUpperCase()

// isFountain: a file shown as a screenplay.
export function isFountain(path: string): boolean {
  return /\.(fountain|spmd)$/i.test(path)
}

export function parseFountain(source: string): Screenplay {
  const text = source.replace(/\r\n?/g, '\n').replace(/\/\*[\s\S]*?\*\//g, '')
  const lines = text.split('\n')
  const { title, next } = titlePage(lines)
  const elements: Element[] = []
  let action: Line[] | null = null
  const endAction = () => {
    if (action) elements.push({ kind: 'action', lines: trimBlankLines(action) })
    action = null
  }
  for (let i = next; i < lines.length; i++) {
    const raw = lines[i] ?? ''
    const line = raw.trim()
    const before = i === next || blank(lines[i - 1])
    const after = blank(lines[i + 1])
    if (!line) {
      // Two spaces keep a blank line inside action.
      if (action && raw === '  ') action.push([])
      else endAction()
      continue
    }
    if (/^={3,}$/.test(line)) {
      endAction()
      elements.push({ kind: 'pagebreak' })
      continue
    }
    if (line.startsWith('#')) {
      endAction()
      const depth = /^#+/.exec(line)?.[0].length ?? 1
      elements.push({ kind: 'section', depth, text: line.slice(depth).trim() })
      continue
    }
    if (line.startsWith('=')) {
      endAction()
      elements.push({ kind: 'synopsis', text: line.slice(1).trim() })
      continue
    }
    if (line.startsWith('>') && line.endsWith('<') && line.length > 1) {
      endAction()
      elements.push({ kind: 'centered', text: inline(line.slice(1, -1).trim()) })
      continue
    }
    if (line.startsWith('>')) {
      endAction()
      elements.push({ kind: 'transition', text: inline(line.slice(1).trim()) })
      continue
    }
    if (line.startsWith('~')) {
      endAction()
      elements.push({ kind: 'lyric', text: inline(line.slice(1).trim()) })
      continue
    }
    if (line.startsWith('!')) {
      action ??= []
      action.push(inline(raw.replace(/^\s*!/, '')))
      continue
    }
    if (before && ((line.startsWith('.') && !line.startsWith('..')) || (after && SCENE.test(line)))) {
      endAction()
      const body = line.startsWith('.') ? line.slice(1) : line
      const number = SCENE_NUMBER.exec(body)?.[1] ?? ''
      elements.push({ kind: 'scene', text: inline(body.replace(SCENE_NUMBER, '').trim()), number })
      continue
    }
    if (before && after && upper(line) && line.endsWith('TO:')) {
      endAction()
      elements.push({ kind: 'transition', text: inline(line) })
      continue
    }
    if (before && !after && isCharacter(line)) {
      endAction()
      const { speech, end } = readSpeech(lines, i)
      i = end
      const last = elements[elements.length - 1]
      if (speech.dual && last?.kind === 'speech') elements[elements.length - 1] = { kind: 'dual', left: last.speech, right: speech }
      else elements.push({ kind: 'speech', speech })
      continue
    }
    action ??= []
    action.push(inline(raw.replace(/\t/g, '    ')))
  }
  endAction()
  return { title, elements }
}

function isCharacter(line: string): boolean {
  if (line.startsWith('@')) return line.length > 1
  const name = line.replace(/\^$/, '').replace(/\s*\([^)]*\)\s*$/, '').trim()
  return upper(name) && !/^[^\p{L}]*$/u.test(name)
}

function readSpeech(lines: string[], start: number): { speech: Speech; end: number } {
  let head = (lines[start] ?? '').trim()
  const dual = head.endsWith('^')
  if (dual) head = head.slice(0, -1).trim()
  if (head.startsWith('@')) head = head.slice(1)
  const speech: Speech = { character: inline(head), dual, parts: [] }
  let i = start + 1
  for (; i < lines.length; i++) {
    const raw = lines[i] ?? ''
    const line = raw.trim()
    if (!line) {
      if (raw === '  ') {
        speech.parts.push({ kind: 'dialogue', text: [] })
        continue
      }
      break
    }
    if (line.startsWith('(') && line.endsWith(')')) speech.parts.push({ kind: 'paren', text: inline(line) })
    else if (line.startsWith('~')) speech.parts.push({ kind: 'lyric', text: inline(line.slice(1).trim()) })
    else speech.parts.push({ kind: 'dialogue', text: inline(line) })
  }
  return { speech, end: i - 1 }
}

// The title page: key: value lines at the very start, a value going on in
// indented lines, up to the first blank line. It must open with a key
// title pages use, so a script opening on FADE IN: isn't taken for one.
const TITLE_KEYS = new Set(['title', 'credit', 'author', 'authors', 'source', 'draft date', 'date', 'contact', 'copyright', 'notes', 'revision'])

function titlePage(lines: string[]): { title: TitleField[]; next: number } {
  const title: TitleField[] = []
  const first = TITLE_KEY.exec(lines[0] ?? '')
  if (!first || !TITLE_KEYS.has((first[1] ?? '').trim().toLowerCase())) return { title, next: 0 }
  let i = 0
  for (; i < lines.length; i++) {
    const raw = lines[i] ?? ''
    if (blank(raw)) break
    const m = /^\s/.test(raw) ? null : TITLE_KEY.exec(raw)
    if (m) {
      const value = (m[2] ?? '').trim()
      title.push({ key: (m[1] ?? '').trim().toLowerCase(), lines: value ? [inline(value)] : [] })
    } else title[title.length - 1]?.lines.push(inline(raw.trim()))
  }
  return { title, next: i + 1 }
}

function trimBlankLines(lines: Line[]): Line[] {
  let end = lines.length
  while (end > 0 && !lines[end - 1]?.length) end--
  return lines.slice(0, end)
}

type Style = Omit<Run, 'text'>
const MARKS: { re: RegExp; style: Style }[] = [
  { re: /\[\[([\s\S]+?)\]\]/, style: { note: true } },
  { re: /\*\*\*(.+?)\*\*\*/, style: { bold: true, italic: true } },
  { re: /\*\*(.+?)\*\*/, style: { bold: true } },
  { re: /\*(.+?)\*/, style: { italic: true } },
  { re: /_(.+?)_/, style: { underline: true } },
]
const ESCAPES: [string, string][] = [['\\*', '\u0001'], ['\\_', '\u0002'], ['\\[', '\u0003']]

// inline reads a line's emphasis: ***bold italic***, **bold**, *italic*,
// _underline_ and [[notes]]; a backslash keeps a mark as itself.
export function inline(text: string): Line {
  let s = text
  for (const [from, to] of ESCAPES) s = s.split(from).join(to)
  return runs(s, {}).filter(r => r.text)
}

function runs(s: string, style: Style): Run[] {
  let best: { index: number; length: number; inner: string; style: Style } | null = null
  for (const m of MARKS) {
    const hit = m.re.exec(s)
    if (hit && (!best || hit.index < best.index)) best = { index: hit.index, length: hit[0].length, inner: hit[1] ?? '', style: m.style }
  }
  if (!best) return [{ ...style, text: unescape(s) }]
  return [
    { ...style, text: unescape(s.slice(0, best.index)) },
    ...runs(best.inner, { ...style, ...best.style }),
    ...runs(s.slice(best.index + best.length), style),
  ]
}

function unescape(s: string): string {
  let out = s
  for (const [from, to] of ESCAPES) out = out.split(to).join(from.slice(1))
  return out
}

// plain: a line's text without its emphasis.
export function plain(line: Line): string {
  return line.map(r => r.text).join('')
}
