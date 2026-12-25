import { describe, expect, it } from 'vitest'
import { linksIn } from './terminallinks'

const rows = (...text: string[]) => text.map(t => ({ text: t, wrapped: false }))

describe('links on a terminal', () => {
  it('puts a link back together, wrapped by the terminal or by the CLI', () => {
    expect(linksIn([{ text: 'Go to https://a.example/', wrapped: false }, { text: 'long?x=1 now', wrapped: true }], 24)).toEqual(['https://a.example/long?x=1'])
    expect(linksIn(rows('https://a.example/aaaa', 'bbb&c=1', 'Then paste the code'), 22)).toEqual(['https://a.example/aaaabbb&c=1'])
  })
  it('puts back together one in a box', () => {
    expect(linksIn(rows('│ https://a.example/aaaa │', '│ bbb&c=1                │', '│ Waiting                │'), 40)).toEqual(['https://a.example/aaaabbb&c=1'])
  })
  it('leaves what comes after a whole link alone', () => {
    expect(linksIn(rows('Open https://a.example/x.', 'Waiting'), 80)).toEqual(['https://a.example/x'])
    expect(linksIn(rows('│ https://a.example/x │'), 80)).toEqual(['https://a.example/x'])
    expect(linksIn(rows('no link here'), 80)).toEqual([])
  })
  it('gives the last first, each once', () => {
    expect(linksIn(rows('https://a.example', 'https://b.example', 'https://a.example'), 80)).toEqual(['https://a.example', 'https://b.example'])
  })
})
