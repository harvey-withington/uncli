// A terminal drawn in the page (xterm.js), for a CLI's own sign-in on a
// device that isn't at the PC (decision 0056). Loaded when first needed:
// most people never open one.
import type { Terminal } from '@xterm/xterm'
import { linksIn, type Row } from './terminallinks'

export interface TerminalScreen {
  write(data: Uint8Array): void
  reset(): void
  size(): { cols: number; rows: number }
  links(): string[] // the web links on it, the last first
  dispose(): void
}

export interface TerminalScreenOptions {
  label: string // what a screen reader calls it
  onkeys: (text: string) => void
  onsize: (cols: number, rows: number) => void
  onchange: () => void // something was drawn
}

const token = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim()

export async function openTerminalScreen(host: HTMLElement, o: TerminalScreenOptions): Promise<TerminalScreen> {
  const [{ Terminal }, { FitAddon }] = await Promise.all([import('@xterm/xterm'), import('@xterm/addon-fit'), import('@xterm/xterm/css/xterm.css')])
  const term = new Terminal({
    fontFamily: token('--mono') || 'monospace',
    fontSize: 12,
    cursorBlink: true,
    scrollback: 2000,
    minimumContrastRatio: 4.5, // a CLI picks its colours for a dark screen
    theme: { background: token('--surface-2'), foreground: token('--text'), cursor: token('--accent'), selectionBackground: token('--accent-soft') },
  })
  const fit = new FitAddon()
  term.loadAddon(fit)
  term.open(host)
  term.textarea?.setAttribute('aria-label', o.label)
  fit.fit()
  term.onData(o.onkeys)
  term.onResize(s => o.onsize(s.cols, s.rows))
  const watch = new ResizeObserver(() => fit.fit())
  watch.observe(host)
  return {
    write: data => term.write(data, o.onchange),
    reset: () => term.reset(),
    size: () => ({ cols: term.cols, rows: term.rows }),
    links: () => linksIn(rowsOf(term), term.cols),
    dispose() {
      watch.disconnect()
      term.dispose()
    },
  }
}

function rowsOf(term: Terminal): Row[] {
  const b = term.buffer.active
  return Array.from({ length: b.length }, (_, i) => {
    const line = b.getLine(i)
    return { text: line?.translateToString(true) ?? '', wrapped: !!line?.isWrapped }
  })
}
