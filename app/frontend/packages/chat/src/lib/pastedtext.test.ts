import { describe, expect, it } from 'vitest'
import { collapsePastes, expandTokens, hasPaste, keepTokensWhole, tokenSpans, isLargePaste, lineCount, pasteToken, questionLine, questionParts, textBytes, toBase64, unwrapPastes, wrapPaste } from './pastedtext'

const log = Array.from({ length: 30 }, (_, i) => `line ${i + 1}`).join('\n')

describe('pasted text', () => {
  it('counts lines as an editor shows them', () => {
    expect(lineCount('')).toBe(0)
    expect(lineCount('one')).toBe(1)
    expect(lineCount('one\r\ntwo\n')).toBe(2)
  })

  it('takes a paste long in lines or characters as large, not a sentence or a short snippet', () => {
    expect(isLargePaste('Fix the parser test.')).toBe(false)
    expect(isLargePaste('a\n'.repeat(4))).toBe(false)
    expect(isLargePaste('a\n'.repeat(5))).toBe(true)
    expect(isLargePaste('x'.repeat(499))).toBe(false)
    expect(isLargePaste('x'.repeat(500))).toBe(true)
  })

  it('sends a paste in the message, wrapped, where its token was; a token without a paste stays', () => {
    const msg = expandTokens(`Why does this fail?\n${pasteToken(1, 30)}\nand [Pasted text #2 · 3 lines]`, [log + '\r\n'])
    expect(msg).toBe(`Why does this fail?\n<pasted-text lines="30">\n${log}\n</pasted-text>\nand [Pasted text #2 · 3 lines]`)
  })

  it('shows a question with its pastes as placeholders, and copies them as pasted', () => {
    const q = `Compare ${wrapPaste('a\nb')} with ${wrapPaste(log)}.`
    expect(hasPaste(q)).toBe(true)
    expect(hasPaste('Plain question')).toBe(false)
    expect(questionParts(q)).toEqual([{ text: 'Compare ' }, { paste: 'a\nb', lines: 2 }, { text: ' with ' }, { paste: log, lines: 30 }, { text: '.' }])
    expect(questionLine(q)).toBe('Compare [Pasted text · 2 lines] with [Pasted text · 30 lines].')
    expect(unwrapPastes(q)).toBe(`Compare a\nb with ${log}.`)
  })

  it('turns a message back into the box’s tokens, and back again unchanged', () => {
    const msg = `Look:\n${wrapPaste(log)}\nthanks`
    const { text, pastes } = collapsePastes(msg)
    expect(text).toBe(`Look:\n${pasteToken(1, 30)}\nthanks`)
    expect(pastes).toEqual([log])
    expect(expandTokens(text, pastes)).toBe(msg)
    expect(collapsePastes('no pastes')).toEqual({ text: 'no pastes', pastes: [] })
  })

  it('encodes text as UTF-8 base64, even when it is large', () => {
    expect(toBase64(textBytes('héllo ✓'))).toBe(btoa(String.fromCharCode(...new TextEncoder().encode('héllo ✓'))))
    const big = 'log line\n'.repeat(60000) // over 500 KB
    expect(atob(toBase64(textBytes(big))).length).toBe(textBytes(big).length)
  })
})

describe('a token in the box is one block', () => {
  const tok = '[Pasted text #1 · 30 lines]'
  const box = `Why? ${tok} thanks`
  const at = box.indexOf(tok)
  const end = at + tok.length

  it('deletes the whole token when a deletion reaches into it', () => {
    // Backspace just after it (its last character).
    expect(keepTokensWhole(box, box.slice(0, end - 1) + box.slice(end))).toEqual({ text: `Why? thanks`, caret: at })
    // Delete just before it (its first character).
    expect(keepTokensWhole(box, box.slice(0, at) + box.slice(at + 1))).toEqual({ text: `Why? thanks`, caret: at })
    // A selection across part of it and the text before.
    expect(keepTokensWhole(box, 'Wh' + box.slice(at + 5))).toEqual({ text: `Wh thanks`, caret: 2 })
    // A selection replaced by typing.
    expect(keepTokensWhole(box, box.slice(0, at + 3) + 'X' + box.slice(at + 9))).toEqual({ text: `Why? X thanks`, caret: at + 1 })
  })

  it('puts text typed inside a token after it', () => {
    expect(keepTokensWhole(box, box.slice(0, at + 4) + 'z' + box.slice(at + 4))).toEqual({ text: `Why? ${tok}z thanks`, caret: end + 1 })
  })

  it('leaves edits beside a token, and boxes without tokens, alone', () => {
    expect(keepTokensWhole(box, box + '!')).toBeNull()
    expect(keepTokensWhole(box, 'W' + box)).toBeNull()
    expect(keepTokensWhole(box, box.replace(' thanks', ' thank'))).toBeNull()
    expect(keepTokensWhole('plain', 'plai')).toBeNull()
    // Typing right at its edges is beside it, not inside.
    expect(keepTokensWhole(box, box.slice(0, at) + 'a' + box.slice(at))).toBeNull()
    expect(keepTokensWhole(box, box.slice(0, end) + 'a' + box.slice(end))).toBeNull()
  })

  it('finds every token', () => {
    expect(tokenSpans(`${tok} and [Pasted text #2 · 1 line]`)).toEqual([[0, tok.length], [tok.length + 5, tok.length + 5 + '[Pasted text #2 · 1 line]'.length]])
  })
})
