import { describe, expect, it } from 'vitest'
import { collapsePastes, expandTokens, hasPaste, isLargePaste, lineCount, pasteToken, questionLine, questionParts, textBytes, toBase64, unwrapPastes, wrapPaste } from './pastedtext'

const log = Array.from({ length: 30 }, (_, i) => `line ${i + 1}`).join('\n')

describe('pasted text', () => {
  it('counts lines as an editor shows them', () => {
    expect(lineCount('')).toBe(0)
    expect(lineCount('one')).toBe(1)
    expect(lineCount('one\r\ntwo\n')).toBe(2)
  })

  it('takes a paste long in lines or characters as large, not a sentence or a short snippet', () => {
    expect(isLargePaste('Fix the parser test.')).toBe(false)
    expect(isLargePaste('a\n'.repeat(19))).toBe(false)
    expect(isLargePaste('a\n'.repeat(20))).toBe(true)
    expect(isLargePaste('x'.repeat(2000))).toBe(true)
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
