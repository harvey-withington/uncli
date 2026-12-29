// What the right-click menu for text (TextMenu.svelte) can do where the
// pointer is, and doing it as the keys would, so undo, large pastes and a
// terminal work the same.
import { ATTACH_EVENT } from './drops'

type Field = HTMLInputElement | HTMLTextAreaElement

export interface TextTarget {
  field: Field | null
  text: string // what's selected; a password's never is
  editable: boolean
}

const NOT_TEXT = new Set(['button', 'checkbox', 'color', 'file', 'image', 'radio', 'range', 'reset', 'submit'])

// textTarget is null where there's nothing to copy and nowhere to paste.
export function textTarget(at: EventTarget | null): TextTarget | null {
  const el = at instanceof Element ? at : null
  const near = el?.closest<Field>('input, textarea') ?? null
  const field = near && !NOT_TEXT.has(near.type) ? near : null
  const text = field ? selectedIn(field) : (getSelection()?.toString() ?? '')
  const editable = !!field && !field.readOnly && !field.disabled
  return text || editable ? { field, text, editable } : null
}

function selectedIn(f: Field): string {
  if (f.type === 'password') return ''
  // A number or email field doesn't say what's selected in it (null).
  if (f.selectionStart === null) return document.activeElement === f ? (getSelection()?.toString() ?? '') : ''
  return f.value.slice(f.selectionStart, f.selectionEnd ?? f.selectionStart)
}

// run does what a key would to the text selected; false where it can't.
function run(command: 'copy' | 'cut' | 'insertText', value?: string): boolean {
  return typeof document.execCommand === 'function' && document.execCommand(command, false, value)
}

// copy as Ctrl+C does, formatting and all; else its text alone.
export async function copy(target: TextTarget, copyText: (text: string) => Promise<void>) {
  target.field?.focus()
  if (!run('copy')) await copyText(target.text)
}

export async function cut(target: TextTarget, copyText: (text: string) => Promise<void>) {
  target.field?.focus()
  if (run('cut')) return
  await copyText(target.text)
  if (target.field) insert(target.field, '')
}

// paste puts text, or files copied in the file manager, in the field;
// false when the clipboard has neither. The field hears a paste first: the
// message box makes a large one a token, and a terminal takes it itself.
export async function paste(field: Field, text: string, files: () => Promise<string[]>): Promise<boolean> {
  field.focus()
  if (!text) {
    const paths = field.closest('.composer') ? await files() : []
    if (paths.length) field.dispatchEvent(new CustomEvent(ATTACH_EVENT, { detail: paths }))
    return paths.length > 0
  }
  const data = new DataTransfer()
  data.setData('text/plain', text)
  const usual = field.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  if (usual && !field.closest('.xterm')) insert(field, text)
  return true
}

function insert(f: Field, text: string) {
  if (text && run('insertText', text)) return
  f.setRangeText(text, f.selectionStart ?? 0, f.selectionEnd ?? 0, 'end')
  f.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: text }))
}
