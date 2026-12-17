// MCP elicitation forms (decision 0043): what the card's inputs hold, when
// the form can be sent, and what's sent. The server's checks are the
// backend's (internal/elicit); these keep Send off until it would pass.
import type { ElicitField, ElicitValue } from './api'

// What the inputs hold: text for text and numbers, a flag, picked values.
export type Draft = Record<string, string | boolean | string[]>

export function draftOf(fields: ElicitField[]): Draft {
  const d: Draft = {}
  for (const f of fields) {
    const v = f.default
    switch (f.kind) {
      case 'boolean':
        d[f.name] = v === true
        break
      case 'choices':
        d[f.name] = Array.isArray(v) ? [...v] : []
        break
      default:
        d[f.name] = v === undefined || Array.isArray(v) || typeof v === 'boolean' ? '' : String(v)
    }
  }
  return d
}

// inputType is the input a text or number field takes.
export function inputType(f: ElicitField): string {
  if (f.kind === 'number' || f.kind === 'integer') return 'number'
  switch (f.format) {
    case 'email':
      return 'email'
    case 'uri':
      return 'url'
    case 'date':
      return 'date'
    case 'date-time':
      return 'datetime-local'
  }
  return 'text'
}

function empty(v: Draft[string] | undefined): boolean {
  return v === undefined || (typeof v === 'string' && v.trim() === '') || (Array.isArray(v) && v.length === 0)
}

// problem is the first thing in the way of sending the form: a required
// field that's empty, or one out of its bounds (the field's name).
export function problem(fields: ElicitField[], d: Draft): string | null {
  for (const f of fields) {
    const v = d[f.name]
    if (empty(v)) {
      if (f.required) return f.name
      continue
    }
    const out = (n: number) => (f.min !== undefined && n < f.min) || (f.max !== undefined && n > f.max)
    if (f.kind === 'number' || f.kind === 'integer') {
      const n = Number(v)
      if (!Number.isFinite(n) || (f.kind === 'integer' && !Number.isInteger(n)) || out(n)) return f.name
    } else if (f.kind === 'text' && typeof v === 'string' && out([...v].length)) {
      return f.name
    } else if (f.kind === 'choices' && Array.isArray(v) && out(v.length)) {
      return f.name
    }
  }
  return null
}

// contentOf is the answer to send: each field's value of its kind, empty
// optional fields left out.
export function contentOf(fields: ElicitField[], d: Draft): Record<string, ElicitValue> {
  const out: Record<string, ElicitValue> = {}
  for (const f of fields) {
    const v = d[f.name]
    if (f.kind === 'boolean') {
      out[f.name] = v === true
      continue
    }
    if (empty(v)) continue
    if (f.kind === 'number' || f.kind === 'integer') out[f.name] = Number(v)
    else if (f.kind === 'choices') out[f.name] = Array.isArray(v) ? [...v] : []
    else if (f.format === 'date-time' && typeof v === 'string') {
      const at = new Date(v)
      out[f.name] = Number.isNaN(at.getTime()) ? v : at.toISOString()
    } else out[f.name] = String(v)
  }
  return out
}

// toggle picks or unpicks one of a choices field's values.
export function toggle(picked: string[], value: string): string[] {
  return picked.includes(value) ? picked.filter(x => x !== value) : [...picked, value]
}

// hostOf is the site a link goes to, to show plainly beside it.
export function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}
