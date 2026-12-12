import { describe, expect, it } from 'vitest'
import type { Element } from './fountain'
import { inline, isFountain, parseFountain, plain } from './fountain'

// Each element as a short line, so a whole script reads at a glance.
function summary(e: Element): string {
  switch (e.kind) {
    case 'scene': return `scene ${plain(e.text)}${e.number ? ` #${e.number}` : ''}`
    case 'action': return `action ${e.lines.map(plain).join(' / ')}`
    case 'centered': case 'transition': case 'lyric': return `${e.kind} ${plain(e.text)}`
    case 'speech': return `speech ${plain(e.speech.character)}: ${e.speech.parts.map(p => `${p.kind}=${plain(p.text)}`).join(', ')}`
    case 'dual': return `dual ${plain(e.left.character)} | ${plain(e.right.character)}`
    case 'section': return `section ${e.depth} ${e.text}`
    case 'synopsis': return `synopsis ${e.text}`
    case 'pagebreak': return 'pagebreak'
  }
}

describe('parseFountain', () => {
  it('reads a title page and a scene', () => {
    const play = parseFountain(`Title: **BRICK & STEEL**
Credit: Written by
Author: Stu Maschwitz
Draft date: 1/20/2012
Contact:
    Next Level Productions
    1588 Mission Dr.

# Act One

= Brick meets Steel.

EXT. BRICK'S PATIO - DAY #1#

A gorgeous day.  The sun is shining.
${'  '}
But BRICK BRADDOCK is not.

STEEL (O.S.)
(quietly)
Beer's ready!

BRICK ^
Is it cold?

CUT TO:

> THE END <

===

.FLASHBACK

!SHE SCREAMS.
~Willy Wonka! Willy Wonka!
`)
    expect(play.title.map(f => [f.key, f.lines.map(plain)])).toEqual([
      ['title', ['BRICK & STEEL']],
      ['credit', ['Written by']],
      ['author', ['Stu Maschwitz']],
      ['draft date', ['1/20/2012']],
      ['contact', ['Next Level Productions', '1588 Mission Dr.']],
    ])
    expect(play.title[0]?.lines[0]?.[0]).toMatchObject({ bold: true })
    expect(play.elements.map(summary)).toEqual([
      'section 1 Act One',
      'synopsis Brick meets Steel.',
      "scene EXT. BRICK'S PATIO - DAY #1",
      'action A gorgeous day.  The sun is shining. /  / But BRICK BRADDOCK is not.',
      'dual STEEL (O.S.) | BRICK',
      'transition CUT TO:',
      'centered THE END',
      'pagebreak',
      'scene FLASHBACK',
      'action SHE SCREAMS.',
      'lyric Willy Wonka! Willy Wonka!',
    ])
    const dual = play.elements[4]
    expect(dual?.kind === 'dual' && dual.left.parts.map(p => p.kind)).toEqual(['paren', 'dialogue'])
  })

  it('tells characters from action and headings from lines that only look like them', () => {
    const play = parseFountain(`INT. HOUSE - NIGHT

BRICK
Hello.

@McCLANE
Yippee ki-yay.

THE DOOR OPENS.

internal memo reads fine.
`)
    expect(play.elements.map(summary)).toEqual([
      'scene INT. HOUSE - NIGHT',
      'speech BRICK: dialogue=Hello.',
      'speech McCLANE: dialogue=Yippee ki-yay.',
      'action THE DOOR OPENS.',
      'action internal memo reads fine.',
    ])
  })

  it('has no title page unless the script starts with one, and leaves out the boneyard', () => {
    const play = parseFountain('FADE IN:\r\n\r\n/* cut\r\nthis */Rain.\r\n')
    expect(play.title).toEqual([])
    expect(play.elements.map(summary)).toEqual(['action FADE IN:', 'action Rain.'])
  })
})

describe('inline', () => {
  it('reads emphasis, notes and escapes', () => {
    expect(inline('a ***b*** **c** *d* _e_ [[f]] \\*g\\*')).toEqual([
      { text: 'a ' },
      { text: 'b', bold: true, italic: true },
      { text: ' ' },
      { text: 'c', bold: true },
      { text: ' ' },
      { text: 'd', italic: true },
      { text: ' ' },
      { text: 'e', underline: true },
      { text: ' ' },
      { text: 'f', note: true },
      { text: ' *g*' },
    ])
    expect(inline('_**both**_')).toEqual([{ text: 'both', underline: true, bold: true }])
  })
})

describe('isFountain', () => {
  it('knows the file types', () => {
    expect(isFountain('scripts/Pilot.FOUNTAIN')).toBe(true)
    expect(isFountain('a.spmd')).toBe(true)
    expect(isFountain('fountain.md')).toBe(false)
  })
})
