import type { WatchEntry, WatchFile } from '../types.js'
import { isMockMedia } from './media.js'

// The mock's session folders for the File tab: a few text files a session
// might watch, newest first by when they changed. writeWatched changes one
// (tests use it to see the tab update live).

const MIN = 60_000

function seed(now: number): Record<string, { text: string; modified: number }> {
  return {
    'TODO.md': {
      text: '# TODO\n\n- [x] Find the flaky parser test\n- [ ] Fix the off-by-one in `scan()`\n- [ ] Add a test for empty input\n\n<details><summary>How to run it</summary>\n\nPress <kbd>Ctrl</kbd>+<kbd>C</kbd> to stop a run, then `go test -count=5 ./internal/...`.\n\n</details>\n',
      modified: now - 2 * MIN,
    },
    'docs/PLAN.md': {
      text: '# Plan\n\n' + Array.from({ length: 30 }, (_, i) => `## Step ${i + 1}\n\nWhat step ${i + 1} does, and why it comes here.\n`).join('\n'),
      modified: now - 20 * MIN,
    },
    'docs/TODO-later.md': { text: '# Later\n\n- Split the parser into a lexer and a parser\n', modified: now - 3 * 24 * 60 * MIN },
    'docs/notes.md': {
      text: '# Notes\n\nThe parser reads one token ahead.\n\n```mermaid\nflowchart LR\n  input[Input] --> scan[scan] --> tokens[Tokens] --> parse[parse] --> tree[Tree]\n  scan -. one token ahead .-> parse\n```\n',
      modified: now - 40 * MIN,
    },
    'src/parser.ts': { text: 'export function scan(input: string): string[] {\n  return input.split(/\\s+/).filter(Boolean)\n}\n', modified: now - 10 * MIN },
    'tests/setup/server/instance-01/log/ProcessError_20261023095109_95632424_Cube.GeneralLedger.Demo.LoadFromFile.log': { text: 'Error: no such cube\n', modified: now - 60 * MIN },
    'docs/report.html': { text: '<!doctype html><html><head><style>body{font:15px system-ui;margin:24px;color:#222}h1{color:#c2410c}td{padding:4px 12px;border-bottom:1px solid #ddd}</style></head><body><h1>Test report</h1><p>All <b>42</b> tests passed.</p><table><tr><td>parser</td><td>18</td></tr><tr><td>session</td><td>24</td></tr></table><script>document.body.insertAdjacentHTML("beforeend", "<p id=js>Scripts run inside the page.</p>")</script></body></html>\n', modified: now - 30 * MIN },
    'build.log': { text: 'building…\nok\n', modified: now - 90 * MIN },
    'scripts/pilot.fountain': {
      text: [
        'Title: **THE NIGHT SHIFT**', 'Credit: Written by', 'Author: Sam Rivera', 'Draft date: 12 December 2026', '',
        '# Act One', '', '= Marge closes up; a stranger doesn\'t leave.', '',
        'INT. ROADSIDE DINER - NIGHT #1#', '', 'Rain streaks the glass. A neon sign buzzes: OPEN, the N dead.', '',
        'MARGE (60s, apron, tired eyes) wipes the counter for the third time.', '',
        'MARGE', '(to herself)', 'Coffee\'s *cold* again. Course it is.', '',
        'The door chimes. A STRANGER, soaked, takes the last stool.', '',
        'STRANGER', 'One coffee. However cold.', '',
        'MARGE', 'We close at two.', '', 'STRANGER ^', 'I know.', '',
        'He checks his watch: 1:58. [[Hold on the watch?]]', '',
        'CUT TO:', '', 'EXT. PARKING LOT - CONTINUOUS #2#', '', 'A truck idles, headlights off.', '', '> THE END <', '',
      ].join('\n'),
      modified: now - 4 * 24 * 60 * MIN,
    },
    'assets/cover.png': { text: '', modified: now - 6 * 24 * 60 * MIN },
    'assets/theme.wav': { text: '', modified: now - 7 * 24 * 60 * MIN },
    'assets/teaser.mp4': { text: '', modified: now - 8 * 24 * 60 * MIN },
    'app/build/outputs/app-debug.apk': { text: 'PK\0', modified: now - 5 * MIN },
    'logo.bin': { text: '\0', modified: now - 5 * 24 * 60 * MIN },
  }
}

export function mockWatch() {
  const folders = new Map<string, ReturnType<typeof seed>>()
  const folder = (sid: string) => {
    let f = folders.get(sid)
    if (!f) folders.set(sid, (f = seed(Date.now())))
    return f
  }
  return {
    async watchFiles(sid: string, query: string): Promise<WatchEntry[]> {
      const q = query.trim().toLowerCase()
      return Object.entries(folder(sid))
        .filter(([p]) => (q || !p.includes('/build/')) && p.toLowerCase().includes(q))
        .map(([path, f]) => ({ path, size: f.text.length, modified: f.modified }))
        .sort((a, b) => b.modified - a.modified || a.path.localeCompare(b.path))
        .slice(0, 50)
    },
    async watchRead(sid: string, path: string, since: number): Promise<WatchFile | null> {
      const f = folder(sid)[path]
      if (!f) return since === -1 ? null : { path, text: '', size: 0, modified: 0, missing: true }
      if (f.modified === since) return null
      if (isMockMedia(path)) return { path, text: '', size: 2 << 20, modified: f.modified, media: true }
      const binary = f.text.includes('\0')
      return { path, text: binary ? '' : f.text, size: f.text.length, modified: f.modified, binary: binary || undefined }
    },
    // Not part of Backend: changes (or deletes, with null) a mock file.
    writeWatched(sid: string, path: string, text: string | null) {
      const f = folder(sid)
      if (text === null) delete f[path]
      else f[path] = { text, modified: Math.max(Date.now(), (f[path]?.modified ?? 0) + 1) }
    },
  }
}
