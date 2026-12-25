import { describe, expect, it } from 'vitest'
import { closer, FITTED, keepIn, maxScale, zoomTo } from './zoom'

// A 2000x1000 picture fitted to a 400x600 panel.
const size = { boxW: 400, boxH: 600, w: 400, h: 200, natural: 2000 }

describe('zoom', () => {
  it('keeps the point under the fingers where it is', () => {
    const v = zoomTo(FITTED, 4, 100, 50, size)
    expect(v).toEqual({ scale: 4, x: -300, y: -100 }) // y: held to the panel's edge
    // The picture's own point at (100, _) is still drawn there.
    expect(v.x + 100 * v.scale).toBe(100)
  })
  it('never leaves the panel, and centres a side that fits', () => {
    expect(keepIn({ scale: 2, x: 999, y: 999 }, size)).toEqual({ scale: 2, x: 200, y: 0 })
    expect(zoomTo({ scale: 3, x: 400, y: 0 }, 0.2, 0, 0, size)).toEqual(FITTED)
  })
  it('goes as close as each pixel, four times its size', () => {
    expect(maxScale(size)).toBe(20)
    expect(maxScale({ ...size, w: 32, natural: 32 })).toBe(8)
    expect(closer(size)).toBe(4)
    expect(closer({ ...size, natural: 500 })).toBe(2)
  })
})
