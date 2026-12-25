// Looking closer at a picture: how big it's drawn and where, as a view over
// the size that fits its box. Zooming keeps the point under the fingers or
// the pointer where it is, and the picture can't be moved out of its box.

export interface ZoomView {
  scale: number // 1: fitted to the box
  x: number // px its middle is from the box's
  y: number
}

export interface ZoomSize {
  boxW: number
  boxH: number
  w: number // the picture as fitted
  h: number
  natural: number // its own width, in its own pixels
}

export const FITTED: ZoomView = { scale: 1, x: 0, y: 0 }

// maxScale is enough to see each pixel of a big picture four times its size,
// and at least 8 for a small one.
export const maxScale = (s: ZoomSize) => Math.max(8, s.w ? (4 * s.natural) / s.w : 0)

const within = (v: number, most: number) => Math.max(-most, Math.min(most, v)) || 0

// keepIn holds a view to the sizes allowed, and the picture to its box: an
// edge comes no further in than the box's, and a side that fits is centred.
export function keepIn(v: ZoomView, s: ZoomSize): ZoomView {
  const scale = Math.max(1, Math.min(maxScale(s), v.scale))
  return { scale, x: within(v.x, Math.max(0, (s.w * scale - s.boxW) / 2)), y: within(v.y, Math.max(0, (s.h * scale - s.boxH) / 2)) }
}

// zoomTo draws the picture at a scale, with the point (px, py), measured
// from the box's middle, staying where it is.
export function zoomTo(v: ZoomView, scale: number, px: number, py: number, s: ZoomSize): ZoomView {
  const to = Math.max(1, Math.min(maxScale(s), scale))
  const k = to / v.scale
  return keepIn({ scale: to, x: px - (px - v.x) * k, y: py - (py - v.y) * k }, s)
}

// closer is what a double tap zooms to: the picture's own pixels, but
// clearly bigger than fitted and never so close that it's lost.
export const closer = (s: ZoomSize) => Math.max(2, Math.min(4, s.w ? s.natural / s.w : 2))
