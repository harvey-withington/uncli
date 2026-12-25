// The mock's pictures and sound: made here, as links a page can show. Its
// video has none, so a file that won't play can be seen too.

export const isMockMedia = (path: string) => /\.(png|wav|mp4)$/.test(path)

const COVER = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1b2a4a"/><stop offset="1" stop-color="#e8835a"/></linearGradient></defs>
<rect width="1200" height="800" fill="url(#sky)"/><circle cx="820" cy="470" r="110" fill="#ffd9a0"/>
<path d="M0 620 L260 420 L470 590 L700 390 L960 600 L1200 470 L1200 800 L0 800 Z" fill="#16213a"/></svg>`

// tone is two seconds of a soft A, as a WAV file.
function tone(): string {
  const rate = 8000
  const n = rate * 2
  const b = new DataView(new ArrayBuffer(44 + n))
  const text = (at: number, s: string) => [...s].forEach((c, i) => b.setUint8(at + i, c.charCodeAt(0)))
  text(0, 'RIFF'); b.setUint32(4, 36 + n, true); text(8, 'WAVEfmt '); b.setUint32(16, 16, true)
  b.setUint16(20, 1, true); b.setUint16(22, 1, true); b.setUint32(24, rate, true); b.setUint32(28, rate, true)
  b.setUint16(32, 1, true); b.setUint16(34, 8, true); text(36, 'data'); b.setUint32(40, n, true)
  for (let i = 0; i < n; i++) b.setUint8(44 + i, 128 + Math.round(40 * Math.sin((2 * Math.PI * 440 * i) / rate)))
  let bin = ''
  for (let i = 0; i < b.byteLength; i++) bin += String.fromCharCode(b.getUint8(i))
  return btoa(bin)
}

export function mockMediaLink(path: string): string {
  if (path.endsWith('.png')) return 'data:image/svg+xml,' + encodeURIComponent(COVER)
  if (path.endsWith('.wav')) return 'data:audio/wav;base64,' + tone()
  return 'about:blank'
}
