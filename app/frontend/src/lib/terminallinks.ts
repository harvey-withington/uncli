// The web links on a terminal's rows. On a phone a sign-in's link is longer
// than a row, so it's put back together: a row the terminal wrapped, or one
// the CLI broke itself, which runs to the edge and carries on with no space.
export interface Row {
  text: string
  wrapped: boolean // carries on from the row above
}

const LINK = /https?:\/\/[^\s"'<>`│┃║|]+/g
const EDGE = 1 // a CLI that wraps by itself can stop a column short
const PADDING = 2 // between a box's border and what's in it
const BOXED = /^\s*[│┃║|](.*)[│┃║|]\s*$/

// inside is a row without the box a CLI drew round it, and whether it fills
// the width it has.
function inside(text: string, cols: number): { text: string; full: boolean } {
  const boxed = BOXED.exec(text)?.[1]
  if (boxed === undefined) return { text, full: text.length >= cols - EDGE }
  return { text: boxed.trim(), full: boxed.length - boxed.trimEnd().length <= PADDING }
}

export function linksIn(rows: Row[], cols: number): string[] {
  let text = ''
  let full = false
  for (const row of rows) {
    const r = inside(row.text, cols)
    const link = full && /https?:\/\/\S*$/.test(text) && /^[\w%&=?/.~+#:-]/.test(r.text)
    text += (row.wrapped || link ? '' : '\n') + r.text
    full = r.full
  }
  const found = [...text.matchAll(LINK)].map(m => m[0].replace(/[.,;:)\]]+$/, ''))
  return [...new Set(found.reverse())]
}
