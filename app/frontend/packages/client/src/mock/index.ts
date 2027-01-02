// A backend for running the UI in a plain browser (vite dev, screenshots,
// component tests). It behaves like the real one closely enough to
// exercise streaming, states, bookmarks and errors, with canned content.
import type {
  ActivityState, Approval, AttachmentRef, ElicitValue, Backend, Bootstrap, CLIStatus, Editor, Handlers, MCPServer, NewSessionChoices, Page, Preferences, Provider, SearchHit, SearchQuery, SearchResult, SafeEntry, Scope, SessionMode, SessionView, Share, UEvent,
} from '../types.js'
import { MOCK_ALLOWLISTS, MOCK_ASKS, mockExplain, mockJudge, mockPreview, type MockAsk, type Outcome } from './access.js'
import { SECTION_KINDS } from '../sections.js'
import { MOCK_CHAT_ARTIFACTS, mockArtifactFiles, mockReadArtifact } from './artifacts.js'
import { mockUsageReport } from './usage.js'
import { mockTheme } from './theme.js'
import { mockContainers } from './containers.js'
import { mockFiles } from './files.js'
import { mockRemote } from './remote.js'
import { mockPeers } from './peers.js'
import { mockUpdate } from './update.js'
import { mockTranscriptPages, mockTranscripts } from './import.js'
import { mockWatch } from './watch.js'
import { MOCK_CHANGES } from './changes.js'
import { MOCK_ELICITS } from './elicit.js'
import { mockCallViewTool, mockReadView, mockWeather } from './apps.js'
import { mockTerminal } from './terminal.js'
import { mockHub } from './hub.js'

const profiles: Bootstrap['profiles'] = [
  { id: 'chat', label: 'Chat', icon: 'message-circle', hue: 205, folder: 'scratch', model: 'sonnet', tools: ['WebSearch', 'WebFetch', 'Write'], modifiersOn: [], ideLinks: false, artifacts: true, isolated: true, shares: ['tools', 'skills'] },
  { id: 'cowork', label: 'Co-work', icon: 'briefcase', hue: 38, folder: 'pick', model: 'sonnet', tools: null, modifiersOn: null, ideLinks: false, artifacts: true },
  { id: 'code', label: 'Code', icon: 'code', hue: 280, folder: 'repo', model: 'opus', tools: [], modifiersOn: null, ideLinks: true },
]

const modifiers: Bootstrap['modifiers'] = [
  { id: 'use-agents', label: 'Use Agents', icon: 'users', scope: 'turn', requiresTools: ['Task'] },
  { id: 'efficiency', label: 'Efficient', icon: 'gauge', scope: 'turn', group: 'verbosity', tone: 'success' },
  { id: 'thorough', label: 'Thorough', icon: 'microscope', scope: 'turn', group: 'verbosity', tone: 'warning', settings: { effort: 'high' } },
]

const toolbar: Bootstrap['toolbar'] = [
  { kind: 'model_picker' },
  { kind: 'modifiers' },
  { kind: 'separator' },
  { kind: 'slash', label: 'Compact', icon: 'shrink', command: '/compact' },
  { kind: 'slash', label: 'Context', icon: 'gauge', command: '/context' },
  { kind: 'native', label: 'Usage', icon: 'bar-chart', action: 'usage' },
  { kind: 'native', label: 'Open folder', icon: 'folder-open', action: 'open_workdir' },
]

const models: Bootstrap['models'] = [
  { value: 'opus', resolved: 'claude-opus-5-5', displayName: 'Opus 5.5', description: 'For complex work and everyday tasks', effortLevels: ['low', 'medium', 'high', 'xhigh', 'max'] },
  { value: 'sonnet', resolved: 'claude-sonnet-5-5', displayName: 'Sonnet 5.5', description: 'Most efficient for simpler tasks', effortLevels: ['low', 'medium', 'high', 'xhigh', 'max'] },
  { value: 'haiku', resolved: 'claude-haiku-4-5-20251001', displayName: 'Haiku 4.5', description: 'Fastest for quick answers', effortLevels: null },
]

const LISBON = `Here's a relaxed two-day plan that keeps walking to a sensible amount.

## Saturday

1. **Alfama** in the morning, before the tour groups. Start at the *Miradouro de Santa Luzia*.
2. Lunch at a *tasca* — grilled sardines if they're in season.
3. Tram 28 is crowded; walk down to **Baixa** instead.

## Sunday

| Time | Where | Why |
| --- | --- | --- |
| 10:00 | Belém | Pastéis de nata at the source |
| 13:00 | LX Factory | Lunch and bookshops |
| 17:00 | Cais do Sodré | Sunset by the river |

> Book the Jerónimos Monastery ahead; the queue is long after 11.

A rough budget per person:

\`\`\`text
Food        €70
Transport   €15
Entry fees  €25
\`\`\`
`

const PARSER = `The test was flaky because the parser reset its error state on every \`system/status\` line, and that line repeats for **each API call** inside a turn.

\`\`\`go
case "status":
	switch {
	case l.Status != nil && *l.Status == "requesting": // repeats per API call within a turn
		return []core.Event{ev(core.EvTurnStarted, nil)}, nil
	}
\`\`\`

Now only the \`result\` line resets turn state. I re-ran the suite three times:

- \`go test -count=3 ./internal/...\` passes
- no data races in the session tests

Turn state lives in [\`state.go\`](file:///C:/Users/you/code/internal/session/state.go#L50), and the session tests in [the session package](internal/session/).`

const STREAM = `Sure. In short: **stream-json** keeps one CLI process alive and sends one JSON line per turn.

- Each answer streams as text deltas.
- A \`result\` line closes the turn with usage and cost.

\`\`\`ts
const turn = { type: 'user', message: { role: 'user', content: text } }
stdin.write(JSON.stringify(turn) + '\\n')
\`\`\`

That's all the adapter needs to get started.`

// VS Code installed, the others not.
const MOCK_EDITORS: Editor[] = [
  { id: 'vscode', label: 'VS Code', command: 'code {folder} -g {file}:{line}', found: true },
  { id: 'cursor', label: 'Cursor', command: 'cursor {folder} -g {file}:{line}', found: false },
  { id: 'antigravity', label: 'Antigravity', command: 'antigravity {folder} -g {file}:{line}', found: false },
]

let idn = 100
const newId = () => `mock-${++idn}`

// A small stand-in for the store's full-text search: every word must
// appear (the last one as a prefix while typing, "quoted" as a phrase),
// ignoring case and accents; the snippet marks the first match.
function mockSearch(q: SearchQuery, sessions: SessionView[], pages: Record<string, Page[]>): SearchResult {
  const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
  const terms: { t: string; prefix: boolean }[] = []
  let rest = q.text.replace(/"([^"]*)"/g, (_, p: string) => {
    if (p.trim()) terms.push({ t: fold(p.trim()), prefix: false })
    return ' '
  })
  rest = rest.replace(/"/g, ' ')
  const words = rest.split(/[^\p{L}\p{N}*]+/u).filter(Boolean)
  words.forEach((w, i) => terms.push({ t: fold(w.replace(/\*+$/, '')), prefix: w.endsWith('*') || (i === words.length - 1 && !/\s$/.test(q.text)) }))
  const live = terms.filter(x => x.t)
  if (live.length === 0) return { hits: [], terms: [] }
  const has = (text: string, x: { t: string; prefix: boolean }) => {
    const f = fold(text)
    if (x.t.includes(' ')) return f.includes(x.t)
    // Terms are letters and digits only, so they need no escaping.
    const re = new RegExp(`(^|[^\\p{L}\\p{N}])${x.t}${x.prefix ? '' : '(?![\\p{L}\\p{N}])'}`, 'u')
    return re.test(f)
  }
  const hits: SearchHit[] = []
  for (const s of sessions) {
    if (q.sessionId && s.id !== q.sessionId) continue
    if (q.profiles?.length && !q.profiles.includes(s.profileId)) continue
    for (const p of pages[s.id] ?? []) {
      if (q.bookmarked && !p.bookmarked) continue
      if (q.since && p.startedAt < q.since) continue
      if (q.until && p.startedAt >= q.until) continue
      const extra = (p.attachments ?? []).map(a => a.name).join(' ') + ' ' + (p.outline?.sections ?? []).map(x => x.title).join(' ')
      const all = [s.title, p.question, p.answerMd, extra].join('\n')
      if (!live.every(x => has(all, x))) continue
      const fields: [SearchHit['field'], string][] = [['answer', p.answerMd], ['question', p.question], ['extra', extra], ['title', s.title]]
      const [field, text] = fields.find(([, t]) => live.some(x => has(t, x))) ?? ['answer', p.answerMd]
      const f = fold(text)
      const at = Math.max(0, Math.min(...live.map(x => f.indexOf(x.t)).filter(i => i >= 0)))
      const from = Math.max(0, at - 40)
      let snip = text.slice(from, at + 80)
      for (const x of live) {
        const i = fold(snip).indexOf(x.t)
        if (i >= 0) {
          const end = x.prefix ? i + x.t.length + (fold(snip.slice(i + x.t.length)).match(/^[\p{L}\p{N}]*/u)?.[0].length ?? 0) : i + x.t.length
          snip = snip.slice(0, i) + '\x01' + snip.slice(i, end) + '\x02' + snip.slice(end)
        }
      }
      hits.push({ pageId: p.id, sessionId: s.id, sessionTitle: s.title, profileId: s.profileId, seq: p.seq, question: p.question, field, snippet: (from > 0 ? '…' : '') + snip + '…', bookmarked: p.bookmarked, startedAt: p.startedAt })
    }
  }
  hits.sort((a, b) => b.startedAt - a.startedAt)
  return { hits: hits.slice(0, q.limit || 60), terms: live.map(x => x.t) }
}

// What the mock's CLIs take (Capabilities.attachments).
const FILES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'application/pdf', 'text/plain']
const RECORDINGS = ['audio/mpeg', 'audio/wav', 'audio/mp4', 'audio/ogg', 'audio/flac', 'video/mp4', 'video/quicktime', 'video/webm']

// The media type a file would attach as, judged by its extension (mock only).
function mockMedia(name: string): string {
  const ext = name.toLowerCase().replace(/^.*\./, '')
  if (['png', 'jpg', 'jpeg', 'gif', 'webp'].includes(ext)) return ext === 'jpg' ? 'image/jpeg' : `image/${ext}`
  if (ext === 'pdf') return 'application/pdf'
  if (ext === 'mp3') return 'audio/mpeg'
  if (ext === 'mp4') return 'video/mp4'
  if (['txt', 'md', 'go', 'ts', 'js', 'json', 'yaml', 'yml', 'csv', 'py', 'svelte', 'html', 'css'].includes(ext)) return 'text/plain'
  return ''
}

function page(sessionId: string, seq: number, question: string, answerMd: string, extra: Partial<Page> = {}): Page {
  return {
    id: `${sessionId}-p${seq}`, sessionId, seq, question, model: 'sonnet', modifiers: [], answerMd,
    trace: [], touchedFiles: [], status: 'done', bookmarked: false, pinned: false,
    inputTokens: 12, outputTokens: 640, cacheRead: 21500, cacheWrite: 1200, costUsd: 0.0182,
    durationMs: 8400, startedAt: Date.now() - 600000, finishedAt: Date.now() - 590000, ...extra,
  }
}

// The mock's MCP servers (s-code): one to sign in to, one connected, a
// connector, an embedding app's own, and the user's copy of it, left out.
function mockMCP(): MCPServer[] {
  return [
    { name: 'BRUV', status: 'needs-auth', tools: 0 },
    { name: 'notes', status: 'connected', tools: 3 },
    { name: 'files', status: 'connected', tools: 6, noSignIn: true },
    { name: 'Google Drive', status: 'needs-auth', tools: 0, connector: true },
    { name: 'bruv', status: 'connected', tools: 42, host: true },
    { name: 'bruv-home', status: 'disabled', tools: 0, replaced: true, reason: 'Left out: BRUV gives this chat its own board tools' },
  ]
}

function session(id: string, profileId: string, title: string, state: ActivityState, extra: Partial<SessionView> = {}): SessionView {
  return {
    id, title, adapter: 'claude', runtime: 'local', profileId, workdir: `C:\\Users\\you\\${profileId}`,
    providerSid: '', cliVersion: '2.1.358', model: profiles.find(p => p.id === profileId)?.model ?? 'sonnet',
    modifiers: [], sortOrder: 0, archived: false, createdAt: Date.now(), updatedAt: Date.now(),
    state, running: state !== 'idle', busy: false, ...shareFields(profileId, extra), ...extra,
  }
}

// What each provider can share with an isolated session, as its
// capabilities say (sharedTools, sharedSkills): Claude Code its tools and
// skills, the Antigravity CLI its tools.
const SHAREABLE: Record<string, Share[]> = { claude: ['tools', 'skills'], antigravity: ['tools'] }

// Isolated types on this machine share what their provider can (decision
// 0016); other sessions have nothing to share.
function shareFields(profileId: string, extra: Partial<SessionView>): Pick<SessionView, 'shares' | 'shareable'> {
  const p = profiles.find(x => x.id === profileId)
  const shareable = SHAREABLE[extra.adapter ?? 'claude'] ?? []
  if (!p?.isolated || extra.runtime === 'wsl' || !shareable.length) return { shares: [], shareable: [] }
  return { shares: (p.shares ?? []).filter(x => shareable.includes(x)), shareable: [...shareable] }
}

// Slash commands as the mock's Claude reports them (a few of the real ones).
const MOCK_COMMANDS = [
  { name: 'compact', description: 'Clear conversation history but keep a summary in context', hint: '<optional custom summarization instructions>' },
  { name: 'context', description: 'Visualize current context usage as a colored grid' },
  { name: 'clear', description: 'Clear conversation history and free up context' },
  { name: 'code-review', description: 'Review the current diff for correctness bugs', hint: '[low|medium|high]' },
  { name: 'cost', description: 'Show the total cost and duration of the current session' },
  { name: 'design', description: 'Grant or revoke Claude agent access to your Design projects', hint: 'consent | revoke' },
  { name: 'my:bruv-card-writer', description: 'Create cards in BRUV’s import format for any project' },
  { name: 'simplify', description: 'Review the changed code for reuse and simplification, then apply the fixes' },
]

// The AI providers the mock offers (config/defaults/providers.yaml).
const MOCK_PROVIDERS: Provider[] = [
  {
    id: 'claude', label: 'Claude Code', name: 'Claude Code', agent: 'Claude', account: 'Claude', signIn: 'link', containers: { systems: ['ubuntu', 'alpine'], signIn: 'own' },
    capabilities: {
      partialStreaming: true, resume: true, liveModelSwitch: true, interrupt: true, approvals: true,
      attachments: FILES, usageReporting: true, thinkingEvents: true, slashPassthrough: true, import: true, sharedTools: true, sharedSkills: true, mcpSignIn: true, elicitation: true, hostTools: true,
    },
  },
  {
    id: 'antigravity', label: 'Antigravity CLI', name: 'Antigravity CLI', agent: 'Antigravity', account: 'Google', signIn: 'link', containers: { systems: ['ubuntu'], signIn: 'once' },
    capabilities: {
      partialStreaming: true, resume: true, liveModelSwitch: false, interrupt: false, approvals: true, hookApprovals: true,
      attachments: [...FILES, ...RECORDINGS], usageReporting: true, thinkingEvents: false, slashPassthrough: false, hostTools: true, sharedTools: true, mcpSignIn: true, mcpOwnAuth: true,
    },
  },
]

// Provider plugins the mock offers with ?plugins (decision 0013).
const MOCK_PLUGINS: Provider[] = [
  {
    id: 'example-cli', label: 'Example CLI', name: 'Example CLI', agent: 'Example', account: 'Example', signIn: 'elsewhere', containers: { systems: ['ubuntu'], signIn: 'optional' },
    capabilities: {
      partialStreaming: true, resume: true, liveModelSwitch: false, interrupt: false, approvals: true, hookApprovals: true,
      attachments: [], usageReporting: true, thinkingEvents: false, slashPassthrough: false,
    },
    plugin: {
      folder: 'C:/Users/you/AppData/Roaming/uncli/providers/example-cli', hash: 'abc123', enabled: false, bypasses: true, hooked: true,
      command: ['example', '--state={state}', '--json', '--yes-to-all'], sources: ['downloads.example.com'],
    },
  },
  {
    id: 'grok', label: 'Grok Build', name: 'Grok Build', agent: 'Grok', account: 'Grok', signIn: 'device',
    capabilities: {
      partialStreaming: true, resume: true, liveModelSwitch: true, interrupt: true, approvals: true, hookApprovals: false,
      attachments: FILES, usageReporting: true, thinkingEvents: true, slashPassthrough: true, hostTools: true,
    },
    plugin: { folder: 'C:/Users/you/AppData/Roaming/uncli/providers/grok', hash: 'g1', enabled: true, bypasses: false, hooked: false, command: ['grok', 'agent', '--no-leader', 'stdio'], sources: ['x.ai'] },
  },
  {
    id: 'half-done', label: 'half-done', name: 'half-done', agent: 'half-done', account: 'half-done', signIn: 'elsewhere',
    plugin: { folder: 'C:/Users/you/AppData/Roaming/uncli/providers/half-done', enabled: false, bypasses: false, hooked: false, error: 'provider.yaml: launch.args is empty' },
  },
]

export function mockBackend(opts: { cli?: Partial<CLIStatus>; signInFailed?: boolean; inContainer?: boolean; commandsLate?: boolean; empty?: boolean; unattended?: boolean; mode?: SessionMode; mcpSlow?: boolean; mcpPasteBack?: boolean; lastNew?: Partial<NewSessionChoices>; prefs?: Partial<Preferences>; server?: string } = {}): Backend {
  // A paired server (peers.ts) has sessions of its own.
  const sessions: SessionView[] = opts.server ? [
    session('r-build', 'code', 'Nightly build keeps timing out', 'idle', { workdir: 'D:\\builds\\uncli', sortOrder: 2 }),
    session('r-notes', 'chat', 'Draft the 0.4 release notes', 'unread', { sortOrder: 1 }),
  ] : opts.empty ? [] : [
    session('s-code', 'code', 'Fix the flaky parser test', 'idle', { model: 'opus', modifiers: ['thorough'], sortOrder: 3, unattended: opts.unattended, mode: opts.mode, mcp: mockMCP(), git: { branch: 'fix/flaky-parser', commit: '', root: 'C:\\Users\\you\\code', changed: 3, files: [{ path: 'src/parser/tokens.go', how: 'edit' }, { path: 'src/parser/old_tokens.go', how: 'deleted' }, { path: 'src/parser/tokens_test.go', how: 'write' }] } }),
    // opts.inContainer: it runs in the Sandbox container.
    session('s-chat', 'chat', 'Plan a weekend in Lisbon', 'unread', { sortOrder: 2, ...(opts.inContainer ? { runtime: 'wsl', runtimeRef: 'sandbox' } : {}) }),
    session('s-cowork', 'cowork', 'Summarise the Q3 planning notes', 'idle', { modifiers: ['efficiency'], sortOrder: 1 }),
    // ?signin=start: a CLI that isn't signed in, before any message.
    ...(new URLSearchParams(location.search).get('signin') === 'start'
      ? [session('s-new', 'code', 'New code session', 'error', { adapter: 'antigravity', sortOrder: 4, signInFailed: true, error: "Antigravity CLI isn't signed in: sign in under Settings → AI Providers. (Authentication required)" })]
      : []),
    session('s-old', 'chat', 'Compare three standing desks', 'idle', { sortOrder: 0, archived: true }),
  ]
  const pages: Record<string, Page[]> = opts.server ? {
    'r-build': [page('r-build', 1, 'Why does the nightly build time out on this machine?', 'The **WSL import** step waits on a lock left by the previous run. Clearing it at the start of the job fixes it.')],
    'r-notes': [
      page('r-notes', 1, 'Draft the 0.4 release notes from the merged changes.', '**UNCLI 0.4**\n\n- Remote servers: see a home server’s sessions beside your own.\n- Phone notifications.'),
      // ?signin=peer: the server's CLI sign-in expired (decision 0034).
      ...(new URLSearchParams(location.search).get('signin') === 'peer'
        ? [page('r-notes', 2, 'Add the container import to the notes.', '', {
          status: 'error', error: 'authentication_failed: Failed to authenticate. API Error: 401 OAuth token has expired.', outputTokens: 0, costUsd: 0,
        })]
        : []),
    ],
  } : opts.empty ? {} : {
    's-code': [
      page('s-code', 1, 'Why does TestMultiTurnPartial fail about one run in five?', PARSER, {
        model: 'opus', modifiers: ['thorough'], bookmarked: true,
        touchedFiles: [
          { path: 'C:\\Users\\you\\code\\internal\\adapter\\claude\\parser.go', how: 'edit', line: 148, added: 6, removed: 3, hunks: 2 },
          { path: 'C:\\Users\\you\\code\\internal\\adapter\\claude\\parser_test.go', how: 'write', added: 13, hunks: 1 },
          { path: 'C:\\Users\\you\\code\\coverage.out', how: 'command' },
          { path: 'C:\\Users\\you\\code\\testdata\\old.jsonl', how: 'deleted' },
        ],
        trace: [
          { id: 't1', name: 'Read', summary: 'Read parser.go', done: true, ok: true },
          {
            id: 't2', name: 'PowerShell', summary: 'PowerShell git status --short; go vet ./internal/adapter/...; docgen --check', done: true, ok: true, approved: 'safe',
            why: [
              { part: 'git status --short', by: 'looks' },
              { part: 'go vet ./internal/adapter/...', by: 'safe', class: { kind: 'command', words: 'go vet' } },
              { part: 'docgen --check', by: 'safe', judged: 'haiku', note: "Checks the project's documentation is up to date.", class: { kind: 'command', words: 'docgen' } },
            ],
          },
          { id: 't3', name: 'Edit', summary: 'Edit parser.go', done: true, ok: true },
          {
            id: 't4', name: 'Bash', summary: 'Bash rm -rf testdata/fixtures', done: true, ok: false, denied: true, output: 'Permission for this tool use was denied.',
            why: [{ part: 'rm -rf testdata/fixtures', by: 'unsafe', risk: 'deletes', class: { kind: 'command', words: 'rm testdata/fixtures', flags: '-f -r' } }],
          },
          {
            id: 't5', name: 'PowerShell', summary: 'PowerShell npm test 2>&1 | Select-Object -Last 40', done: true, ok: false, approved: 'you',
            output: "Exit code 1\n> grid@0.1.0 test\r\n> vitest run\r\n\r\nnode.exe : 'vitest' is not recognized as an internal or external command,\r\noperable program or batch file.",
          },
        ],
      }),
    ],
    's-chat': [
      page('s-chat', 1, 'Sketch our Lisbon route as a diagram and draft an itinerary page.', 'Done: **route.mmd** sketches the route and **itinerary.html** has a first draft.', MOCK_CHAT_ARTIFACTS.page1),
      page('s-chat', 2, 'Plan a relaxed weekend in Lisbon for two, mostly on foot.', LISBON, MOCK_CHAT_ARTIFACTS.page2),
      // ?signin=expired (or opts.signInFailed): the latest turn failed on the sign-in.
      ...(opts.signInFailed || new URLSearchParams(location.search).get('signin') === 'expired'
        ? [page('s-chat', 3, 'Which of those cafés open before 8?', '', {
          status: 'error', error: 'authentication_failed: Failed to authenticate. API Error: 401 OAuth token has expired.', outputTokens: 0, costUsd: 0,
        })]
        : []),
    ],
    's-old': [
      page('s-old', 1, 'Compare these three standing desks for a small flat.', 'The **Flexi Pro** is the best fit: it is the narrowest and the quietest of the three.', { pinned: true, startedAt: Date.now() - 9 * 86400000 }),
    ],
    's-cowork': [
      page('s-cowork', 1, 'What are the three decisions in these notes?', 'The notes record three decisions:\n\n1. Ship the **desktop app first**; mobile waits.\n2. Keep pricing flat for the first year.\n3. Hire a designer before the public beta.', { bookmarked: true, bookmarkReason: 'steps', pinned: true }),
      page('s-cowork', 2, 'Who owns each one?', '- Desktop first: **Priya**\n- Pricing: **Tom**\n- Designer hire: still open', { modifiers: ['efficiency'] }),
      page('s-cowork', 3, 'Draft a two-line update for the team.', 'We\'re shipping desktop first, keeping pricing flat for a year, and hiring a designer before the beta. Owners are in the planning doc.', { modifiers: ['efficiency'] }),
    ],
  }
  // A session's last message is its newest page's start.
  for (const s of sessions) {
    const last = pages[s.id]?.at(-1)
    if (last) s.lastMessageAt = last.startedAt
  }
  let cli: CLIStatus = { installed: true, version: '2.1.358', pinned: '2.1.358', custom: false, loggedIn: true, email: 'you@example.com', subscription: 'max', ...opts.cli }
  // The second provider: ?agy=none (not installed), ?agy=signedout;
  // otherwise installed and signed in.
  const agyMode = new URLSearchParams(location.search).get('agy')
  const agyModels = [
    { value: 'gemini-4-neon-high', resolved: 'gemini-4-neon-high', displayName: 'Gemini 4 Neon (High)', description: '', effortLevels: [] },
    { value: 'gemini-4-hydrogen-low', resolved: 'gemini-4-hydrogen-low', displayName: 'Gemini 4 Hydrogen (Low)', description: '', effortLevels: [] },
    { value: 'gemini-4-carbon-high', resolved: 'gemini-4-carbon-high', displayName: 'Gemini 4 Carbon (High)', description: '', effortLevels: [] },
  ]
  let agy: CLIStatus = {
    provider: 'antigravity', installed: agyMode !== 'none', version: '1.5.23', pinned: '1.5.23', custom: false,
    loggedIn: !agyMode, models: agyMode ? undefined : agyModels,
  }
  // ?plugins: a provider plugin (disabled) and a broken one.
  const providers: Provider[] = structuredClone(MOCK_PROVIDERS)
  if (new URLSearchParams(location.search).has('plugins')) providers.push(...structuredClone(MOCK_PLUGINS))
  const plugin = (id: string) => providers.find(p => p.id === id)?.plugin
  // ?example=signedout: the plugin whose CLI signs in in a terminal, enabled and installed.
  const exampleOut = new URLSearchParams(location.search).get('example') === 'signedout'
  if (exampleOut && plugin('example-cli')) plugin('example-cli')!.enabled = true
  let example: CLIStatus = { provider: 'example-cli', installed: exampleOut, version: '0.4.2', pinned: '0.4.2', custom: false, loggedIn: false }
  let grok: CLIStatus = { provider: 'grok', installed: true, version: '1.0.50', pinned: '1.0.50', custom: false, loggedIn: false }
  const statusOf = (id: string): CLIStatus => {
    if (id === 'antigravity') return agy
    if (id === 'grok') return plugin(id)?.enabled ? grok : { ...grok, error: "the Grok Build plugin isn't enabled" }
    if (id === 'example-cli') return plugin(id)?.enabled ? example : { ...example, error: "the Example CLI plugin isn't enabled: enable it in Settings → AI Providers" }
    return { ...cli, provider: 'claude' }
  }
  let h: Handlers | null = null
  let approving = false // a sign-in waiting for its page to be approved
  const signedIn = (id: string): CLIStatus => {
    const [cliId, where] = id.split('@')
    if (where) { // for containers: a sign-in of its own
      containers.guestSignedIn(cliId!)
      return { ...statusOf(cliId!), provider: id, loggedIn: true }
    }
    const model = (value: string, displayName: string) => [{ value, resolved: value, displayName, description: '', effortLevels: [] }]
    if (id === 'antigravity') agy = { ...agy, loggedIn: true, models: agyModels }
    else if (id === 'grok') grok = { ...grok, loggedIn: true, models: model('grok-4.7', 'grok-4.7') }
    else if (id === 'example-cli') example = { ...example, loggedIn: true, models: model('example-large', 'Example Large') }
    else {
      cli = { ...cli, loggedIn: true }
      h?.cliStatus(cli)
    }
    h?.providerStatus?.(statusOf(id))
    return statusOf(id)
  }
  const containers = mockContainers(c => h?.containersChanged?.(c))
  const remote = mockRemote({
    status: s => h?.remoteStatus?.(s),
    pair: r => h?.pairRequest?.(r),
    devices: d => h?.devicesChanged?.(d),
  })
  const updates = mockUpdate(s => h?.updateStatus?.(s))
  const peers = mockPeers(l => h?.peersChanged?.(l), () => mockBackend({ server: 'peer' }))
  const lastNew: NewSessionChoices = { models: {}, folders: {}, ...opts.lastNew }
  let decisionKey = ''
  let prefs: Preferences = { quickTaskModel: { provider: 'claude', model: 'haiku' }, autoSummary: 'off', mcpApps: true, ...opts.prefs }
  const timers = new Map<string, number[]>()
  // Approvals: a question that mentions "push" asks to run git push first,
  // one that mentions a "note" to save it with an MCP tool (mock-access.ts).
  const safe: SafeEntry[] = [] // the safe list, every project's
  const judged = new Set<string>() // tools the quick-task model has looked at
  const priors = new Map<string, { at: SafeEntry; old?: SafeEntry }[]>() // what "This is safe" replaced, by request
  const approvalWaits = new Map<string, (o: Outcome) => void>()
  // Elicitations waiting on their card: accepted (a form's values, null for a link) or declined (undefined).
  const elicitWaits = new Map<string, (a: Record<string, ElicitValue> | null | undefined) => void>()
  let requestSeq = 0

  const listFor = (s: SessionView) => safe.filter(e => !e.folder || e.folder === s.workdir)
  const judgeAsk = (s: SessionView, ask: MockAsk) => mockJudge(s, ask, listFor(s), prefs.unknownCommands ?? 'model', judged.has(ask.tool))
  const sameClass = (a: SafeEntry, b: SafeEntry) => a.kind === b.kind && a.words === b.words && (a.flags ?? '') === (b.flags ?? '')
  // put adds or replaces an entry at a scope; all projects absorbs the
  // project entries for the same class.
  const put = (s: SessionView, e: SafeEntry, scope: Scope) => {
    const folder = scope === 'all' ? undefined : s.workdir
    let kept = ''
    for (let i = safe.length - 1; i >= 0; i--) {
      const x = safe[i] as SafeEntry
      if (sameClass(x, e) && (x.folder === folder || scope === 'all')) {
        kept ||= x.label ?? ''
        safe.splice(i, 1)
      }
    }
    const label = e.label?.trim() || kept
    safe.push({ kind: e.kind, words: e.words, flags: e.flags || undefined, verdict: e.verdict, folder, label: label || undefined })
  }
  const drop = (e: SafeEntry) => {
    const i = safe.findIndex(x => sameClass(x, e) && x.folder === e.folder)
    if (i >= 0) safe.splice(i, 1)
  }
  // Look again at waiting cards after the mode or the safe list changed.
  const rejudge = (s: SessionView) => {
    const waiting = s.approvals ?? []
    const still = waiting.filter(a => {
      if (a.marked) return true // waits for Allow once or Deny
      const ask = MOCK_ASKS.find(x => x.tool === a.tool)
      if (!ask) return true
      const v = judgeAsk(a.heldAt ? { ...s, mode: a.heldAt } : s, ask)
      if (v.action === 'ask' || v.action === 'judge') {
        a.why = v.why
        return true
      }
      approvalWaits.get(a.requestId)?.(v.action === 'allow' ? 'allow' : 'deny')
      return false
    })
    s.approvals = still
    if (still.length === 0 && waiting.length > 0) setState(s, 'running_tools')
    else changed(s)
  }
  const rejudgeAll = () => sessions.forEach(rejudge)

  // Sessions leave the mock as a backend sends them: fresh copies, never
  // objects the mock goes on changing.
  const wire = (s: SessionView): SessionView => structuredClone(s)
  const changed = (s: SessionView) => h?.sessionChanged(wire(s))
  const setState = (s: SessionView, state: ActivityState) => {
    s.state = state
    changed(s)
  }
  const reported = new Set<string>() // sessions whose CLI has reported its commands (opts.commandsLate)
  const emit = (sessionId: string, kind: UEvent['kind'], turnSeq: number, data?: unknown) =>
    h?.sessionEvent({ sessionId, event: { kind, turnSeq, at: new Date().toISOString(), data } })
  // A background task finished: like the CLI, the mock carries on by
  // itself in a turn of its own, on a page with no question.
  const carryOn = (s: SessionView) => {
    s.background = []
    const list = (pages[s.id] ??= [])
    // Opened first (so the app shows it, as for a turn the user sent), then done.
    const p = page(s.id, list.length + 1, '', '', { origin: 'cli', model: s.model, status: 'open' })
    list.push(p)
    s.lastMessageAt = Date.now()
    s.busy = true
    h?.pageChanged(structuredClone(p))
    setState(s, 'thinking')
    window.setTimeout(() => {
      p.answerMd = 'The background agent finished: the other three test files pass, so only the parser test was flaky.'
      p.status = 'done'
      p.finishedAt = Date.now()
      h?.pageChanged(structuredClone(p))
      emit(s.id, 'turn_result', p.seq, {})
      s.busy = false
      setState(s, 'idle')
    }, 300)
  }
  const find = (id: string) => {
    const s = sessions.find(x => x.id === id)
    if (!s) throw new Error(`no session ${id}`)
    return s
  }

  // Queued messages (session/queue.go): sent when an answer finishes, held
  // after one that didn't.
  const queue = new Map<string, { text: string; attachments: AttachmentRef[]; context?: string }>()
  const showQueue = (s: SessionView, held = false) => {
    const q = queue.get(s.id)
    s.queued = q ? { text: q.text, files: q.attachments.map(a => a.name || (a.path ?? '').replace(/^.*[\\/]/, '') || 'file'), held: held || undefined } : undefined
    changed(s)
  }
  const afterTurn = (s: SessionView, finished: boolean) => {
    const q = queue.get(s.id)
    if (!q) return
    if (!finished || s.queued?.held) return showQueue(s, true)
    queue.delete(s.id)
    showQueue(s)
    window.setTimeout(() => void backend.send(s.id, q.text, q.attachments, q.context ? { context: q.context } : undefined), 0)
  }

  const backend: Backend = {
    kind: 'mock',
    subscribe(handlers) {
      h = handlers
      return () => { h = null }
    },
    async bootstrap() {
      return {
        profiles, modifiers, toolbar, models, platform: 'windows', lastNewSession: structuredClone(lastNew),
        preferences: structuredClone(prefs), providers: structuredClone(providers), editors: structuredClone(MOCK_EDITORS),
        sessions: sessions.map(wire),
        // ?admin: UNCLI running as administrator (AdminNotice).
        elevated: new URLSearchParams(globalThis.location?.search ?? '').has('admin'),
        capabilities: {
          partialStreaming: true, resume: true, liveModelSwitch: true, interrupt: true, approvals: true,
          attachments: FILES, usageReporting: true, thinkingEvents: true, slashPassthrough: true, import: true, sharedTools: true, sharedSkills: true, mcpSignIn: true, elicitation: true, hostTools: true,
        },
      }
    },
    async cliStatus() { return cli },
    async installCLI() {
      const total = 243751072
      for (let done = 0; done <= total; done += total / 20) {
        h?.cliProgress({ done, total })
        await new Promise(r => setTimeout(r, 60))
      }
      cli = { ...cli, installed: true }
      h?.cliStatus(cli)
      return cli
    },
    // Grok's is approved on its page, by itself; the others take a code back.
    async signIn(id) {
      const status = statusOf(id)
      if (id === 'grok') {
        approving = true
        setTimeout(() => {
          if (!approving) return
          approving = false
          signedIn(id)
        }, 800)
        return { url: 'https://accounts.x.ai/oauth2/device?user_code=ABCD-1234', code: 'ABCD-1234', approve: true, signedIn: false, status }
      }
      const url = id.startsWith('antigravity') ? 'https://accounts.google.com/o/oauth2/auth?client_id=mock' : 'https://claude.com/cai/oauth/authorize?code=true&client_id=mock'
      return { url, signedIn: false, status }
    },
    async submitLoginCode(id, code) {
      await new Promise(r => setTimeout(r, 300))
      if (code.trim() !== 'good-code') throw new Error('Invalid code. Please make sure the full code was copied.')
      return signedIn(id)
    },
    async signInProgress(id) { return { waiting: approving, status: statusOf(id) } },
    async cancelSignIn() { approving = false },
    async setCLIVersion(v) { cli = { ...cli, version: v || cli.pinned }; return cli },
    async cliChannels() { return { stable: '2.1.358', latest: '2.1.359' } },
    async providerStatus(id) { return statusOf(id) },
    async installProvider(id) {
      if (id === 'example-cli') {
        if (!plugin(id)?.enabled) throw new Error("the Example CLI plugin isn't enabled")
        example = { ...example, installed: true, loggedIn: true, models: [{ value: 'example-large', resolved: 'example-large', displayName: 'Example Large', description: '', effortLevels: [] }] }
        h?.providerStatus?.(example)
        return example
      }
      if (id !== 'antigravity') return this.installCLI()
      const total = 190286488
      for (let done = 0; done <= total; done += total / 10) {
        h?.cliProgress({ provider: id, done, total })
        await new Promise(r => setTimeout(r, 40))
      }
      agy = { ...agy, installed: true, loggedIn: agyMode !== 'signedout', models: agyMode === 'signedout' ? undefined : agyModels }
      h?.providerStatus?.(agy)
      return agy
    },
    async setProviderVersion(id, v) {
      if (id !== 'antigravity') return this.setCLIVersion(v)
      agy = { ...agy, version: v || agy.pinned }
      return agy
    },
    async signInTerminal(id) {
      if (id.startsWith('example-cli')) setTimeout(() => signedIn(id), 600)
    },
    ...mockTerminal(id => signedIn(id)),
    async revealCLI() {},
    async enablePlugin(id, hash) {
      const p = plugin(id)
      if (!p || p.error) throw new Error(`no plugin ${id}`)
      if (hash !== p.hash) throw new Error("the plugin's manifest has changed: look at it again")
      p.enabled = true
      p.changed = false
    },
    async disablePlugin(id) {
      const p = plugin(id)
      if (p) p.enabled = false
    },
    ...mockHub(providers),
    async providerChannels(id) { return id === 'antigravity' ? { stable: '1.5.23', latest: '1.5.23' } : this.cliChannels() },
    async pickFolder() { return 'C:\\Users\\you\\projects\\demo' },
    async createSession(profileId, workdir, model, container, provider, shares, opts) {
      const p = profiles.find(x => x.id === profileId)
      const other = !!provider && provider !== 'claude'
      const box = containers.state.containers.find(c => c.id === container)
      const on = providers.find(x => x.id === (provider || 'claude'))
      if (box && !on?.containers?.systems.includes(box.system)) throw new Error(`${on?.name} has no build for ${box.baseLabel}`)
      const folders = opts?.folders ?? []
      if (folders.length && !container) throw new Error('more folders are for a session in a container; on this computer it can reach them already')
      // A worktree is a folder of UNCLI's own on the branch asked for.
      const branch = opts?.worktree?.trim() ?? ''
      if (branch && !(await this.gitRepo(workdir)).repo) throw new Error(`${workdir} isn't in a git repository, so a worktree can't be made`)
      const tree = branch ? { workdir: `C:\\Users\\you\\AppData\\Roaming\\uncli\\worktrees\\${workdir.split(/[\\/]/).pop()}-1a2b3c4d\\${branch.replaceAll('/', '-')}`, worktree: { repo: workdir, branch }, git: { branch, commit: '' } } : {}
      const s = session(newId(), profileId, opts?.title?.trim() ?? '', 'idle', {
        adapter: provider || 'claude',
        model: model || (other ? '' : p?.model || 'sonnet'), workdir: workdir || `C:\\scratch\\${idn}`, sortOrder: sessions.length + 10,
        ...(opts?.meta ? { meta: opts.meta } : {}),
        ...(container ? { runtime: 'wsl', runtimeRef: container, ...(opts?.ownCopy ? { ownCopy: true } : {}) } : {}),
        folders: folders.map(f => ({ ...f })),
        ...tree,
      })
      if (shares) {
        if (shares.some(x => !s.shareable?.includes(x))) throw new Error(`this session can't share ${shares.join(', ')}`)
        s.shares = [...shares]
      }
      sessions.unshift(s)
      pages[s.id] = []
      changed(s)
      lastNew.profileId = profileId
      lastNew.models[profileId] = s.model
      if (p?.folder !== 'scratch') lastNew.folders[profileId] = s.worktree?.repo ?? s.workdir
      ;(lastNew.containers ??= {})[profileId] = container
      ;(lastNew.providers ??= {})[profileId] = s.adapter
      if (s.shareable?.length) (lastNew.shares ??= {})[profileId] = [...(s.shares ?? [])]
      return { session: { ...s }, lastNewSession: structuredClone(lastNew) }
    },
    async pages(id) { return (pages[id] ?? []).map(p => structuredClone(p)) },
    async send(id, text, attachments = [], opts) {
      const s = find(id)
      if (s.archived) throw new Error('this session is archived; restore it to continue')
      if (s.busy) throw new Error('this session is still answering; wait or stop it first')
      const list = (pages[id] ??= [])
      const attached = attachments.map(a => {
        const name = a.name || (a.path ?? '').replace(/^.*[\\/]/, '')
        return { name, path: a.path, mediaType: a.mediaType || mockMedia(name), size: a.data ? Math.round((a.data.length * 3) / 4) : 2048 }
      })
      const p = page(id, list.length + 1, text, '', {
        model: s.model, modifiers: [...s.modifiers], status: 'open', outputTokens: 0, costUsd: 0, durationMs: 0, attachments: attached,
        // As the server tells the model a host's context: among the hidden directives.
        ...(opts?.context ? { directives: `- The app this chat is part of says what the user has in front of them now:\n  ${opts.context}` } : {}),
      })
      list.push(p)
      if (!s.title) s.title = (text || attached[0]?.name || '').slice(0, 60)
      s.lastMessageAt = Date.now()
      s.busy = true
      s.running = true
      h?.pageChanged(structuredClone(p))
      setState(s, 'thinking')
      // Like the real backend, send returns once the turn has started; the
      // rest (an approval, then the streamed answer) runs on its own.
      const run = async () => {
        let answer = text.startsWith('/') ? `Ran \`${text}\`.` : STREAM
        const background = /background/i.test(text)
        if (background) answer = "I've started a background agent to check the other three test files. I'll report back when it finishes."
        const ask = MOCK_ASKS.find(a => a.match.test(text))
        if (ask) {
          let v = judgeAsk(s, ask)
          let outcome: Outcome | undefined
          const requestId = `req_${++requestSeq}`
          const approval: Approval = {
            requestId, tool: ask.tool, input: ask.input, toolUseId: `toolu_${requestSeq}`,
            learn: ask.ask ? [] : [ask.learn], class: ask.class, why: v.why, askedAt: Date.now(), ...(ask.ask ? { ask: ask.ask } : {}),
          }
          if (v.action === 'judge') {
            // The quick-task model checks a tool UNCLI can't place: the
            // request waits without a card meanwhile.
            s.approvals = [...(s.approvals ?? []), { ...approval, judging: true }]
            changed(s)
            await new Promise(r => setTimeout(r, 600))
            judged.add(ask.tool)
            const heldAt = s.approvals?.find(a => a.requestId === requestId)?.heldAt
            s.approvals = (s.approvals ?? []).filter(a => a.requestId !== requestId)
            v = judgeAsk(heldAt ? { ...s, mode: heldAt } : s, ask)
            approval.why = v.why
            approval.heldAt = heldAt
          }
          if (v.action === 'allow') outcome = 'allow'
          else if (v.action === 'deny') outcome = 'deny'
          else if (s.unattended) outcome = 'away' // declined at once, as the real backend does
          else {
            s.approvals = [...(s.approvals ?? []), approval]
            setState(s, 'needs_approval')
            outcome = await new Promise<Outcome>(resolve => approvalWaits.set(requestId, resolve))
          }
          answer = ask.answers[outcome ?? 'deny']
        }
        const weather = mockWeather(text, p.seq)
        if (weather) {
          setState(s, 'running_tools')
          await new Promise(r => setTimeout(r, 300))
          p.trace = [...p.trace, weather]
          h?.pageChanged(structuredClone(p))
          answer = `It's ${weather.view?.result?.structuredContent?.temp}°C in ${weather.view?.input?.city} right now; the card below has the details.`
        }
        const elicit = ask ? undefined : MOCK_ELICITS.find(e => e.match.test(text))
        if (elicit) {
          const requestId = `req_${++requestSeq}`
          setState(s, 'running_tools')
          await new Promise(r => setTimeout(r, 400))
          let got: Record<string, ElicitValue> | null | undefined
          if (!s.unattended) {
            s.elicitations = [...(s.elicitations ?? []), { ...structuredClone(elicit.request), requestId, askedAt: Date.now() }]
            setState(s, 'needs_approval')
            got = await new Promise(resolve => elicitWaits.set(requestId, resolve))
          }
          answer = elicit.answer(got)
        }
        const words = answer.split(/(?<=\s)/)
        const ts: number[] = []
        let at = 700
        words.forEach((wd, i) => {
          ts.push(window.setTimeout(() => {
            if (i === 0) setState(s, 'writing')
            emit(id, 'text_delta', p.seq, { index: 1, text: wd })
          }, at))
          at += 35
        })
        ts.push(window.setTimeout(() => {
          p.answerMd = answer
          p.status = 'done'
          p.outputTokens = 180
          p.costUsd = 0.0061
          p.durationMs = at
          p.finishedAt = Date.now()
          h?.pageChanged(structuredClone(p))
          emit(id, 'text_block', p.seq, { text: answer })
          emit(id, 'turn_result', p.seq, {})
          s.busy = false
          if (background) s.background = [{ id: 'task-1', kind: 'local_agent', description: 'Check the other test files' }]
          setState(s, 'idle')
          afterTurn(s, true)
          if (background) ts.push(window.setTimeout(() => carryOn(s), 1500))
        }, at + 50))
        timers.set(id, ts)
      }
      void run()
    },
    async interrupt(id) {
      const s = find(id)
      timers.get(id)?.forEach(t => clearTimeout(t))
      const p = pages[id]?.at(-1)
      if (p && p.status === 'open') {
        p.status = 'interrupted'
        p.answerMd = p.answerMd || 'Sure. In short: **stream-json** keeps one CLI'
        h?.pageChanged(structuredClone(p))
      }
      s.elicitations?.forEach(e => elicitWaits.delete(e.requestId)) // cancelled
      s.elicitations = []
      s.busy = false
      setState(s, 'idle')
      afterTurn(s, false)
    },
    async restart(id) {
      const s = find(id)
      if (s.archived) throw new Error('this session is archived; restore it first')
      timers.get(id)?.forEach(t => clearTimeout(t))
      const p = pages[id]?.at(-1)
      if (p && p.status === 'open') {
        p.status = 'interrupted'
        h?.pageChanged(structuredClone(p))
      }
      s.busy = false
      setState(s, 'idle')
      s.running = true
      s.error = ''
      changed(s)
      return wire(s)
    },
    async setModel(id, m) { const s = find(id); s.model = m; changed(s) },
    async toggleModifier(id, mod, on) {
      const s = find(id)
      const def = modifiers.find(x => x.id === mod)
      let next = s.modifiers.filter(x => x !== mod)
      if (on) {
        if (def?.group) next = next.filter(x => modifiers.find(y => y.id === x)?.group !== def.group)
        next.push(mod)
      }
      s.modifiers = modifiers.map(x => x.id).filter(x => next.includes(x))
      changed(s)
      return wire(s)
    },
    async setSortOrder(id, o) { const s = find(id); s.sortOrder = o; changed(s); return wire(s) },
    async answerApproval(sid, rid, decision, scope) {
      const s = find(sid)
      const a = (s.approvals ?? []).find(x => x.requestId === rid)
      if (!a) throw new Error('that request is no longer waiting for an answer')
      if (decision === 'safe') a.learn.forEach(c => put(s, { ...c, verdict: 'safe' }, scope ?? 'project'))
      s.approvals = (s.approvals ?? []).filter(x => x.requestId !== rid)
      if (s.approvals.length === 0) setState(s, 'running_tools')
      else changed(s)
      approvalWaits.get(rid)?.(decision === 'deny' ? 'deny' : 'allow')
      if (decision === 'safe') rejudgeAll()
    },
    // MCP sign-in (decision 0020): BRUV signs in through the browser and
    // connects a moment later; Google Drive is a connector, signed in on the
    // provider's site, then reconnected.
    async mcpSignIn(sid, server) {
      const s = find(sid)
      const sv = (s.mcp ?? []).find(x => x.name === server)
      if (!sv) throw new Error(`Server not found: ${server}`)
      if (server === 'Google Drive') {
        // A connector: signed in on the provider's site, reconnected meanwhile.
        Object.assign(sv, { site: true, error: undefined })
        changed(s)
        setTimeout(() => {
          if (!sv.site) return
          Object.assign(sv, { site: false, status: 'connected', tools: 5 })
          changed(s)
        }, opts.mcpSlow ? 60_000 : 1500)
        return { url: 'https://example.com/settings/connectors', connector: true, done: false }
      }
      Object.assign(sv, { signing: true, pasteBack: opts.mcpPasteBack, error: undefined })
      changed(s)
      setTimeout(() => {
        if (!sv.signing) return
        Object.assign(sv, { signing: false, pasteBack: undefined, status: 'connected', tools: 12 })
        changed(s)
      }, opts.mcpSlow || opts.mcpPasteBack ? 60_000 : 1500)
      return { url: 'https://auth.example.com/authorize?client_id=uncli', connector: false, done: false }
    },
    async mcpCallback(sid, server) {
      const sv = (find(sid).mcp ?? []).find(x => x.name === server)
      if (sv) Object.assign(sv, { signing: false, pasteBack: undefined, status: 'connected', tools: 12 })
      changed(find(sid))
    },
    async mcpReconnect(sid, server) {
      const s = find(sid)
      const sv = (s.mcp ?? []).find(x => x.name === server)
      if (!sv) throw new Error(`Server not found: ${server}`)
      Object.assign(sv, { status: 'pending', error: undefined })
      changed(s)
      setTimeout(() => {
        Object.assign(sv, { status: 'connected', tools: server === 'Google Drive' ? 5 : sv.tools || 3 })
        changed(s)
      }, 600)
    },
    async queue(id, text, attachments = [], opts) {
      const s = find(id)
      if (s.archived) throw new Error('this session is archived; restore it to continue')
      const q = queue.get(id)
      const next = q
        ? { text: [q.text, text.trim()].filter(Boolean).join('\n\n'), attachments: [...q.attachments, ...attachments], context: opts?.context || q.context }
        : { text: text.trim(), attachments, context: opts?.context }
      if (!next.text && next.attachments.length === 0) throw new Error('nothing to send')
      queue.set(id, next)
      if (s.busy) return showQueue(s, !!s.queued?.held)
      queue.delete(id)
      showQueue(s)
      await backend.send(id, next.text, next.attachments, next.context ? { context: next.context } : undefined)
    },
    async unqueue(id) {
      const s = find(id)
      const q = queue.get(id)
      queue.delete(id)
      showQueue(s)
      return { text: q?.text ?? '', attachments: q?.attachments ?? [] }
    },
    async sendQueued(id) {
      const s = find(id)
      const q = queue.get(id)
      if (!q) return
      if (s.busy) throw new Error("this session is still answering; the message goes when it's done")
      queue.delete(id)
      showQueue(s)
      await backend.send(id, q.text, q.attachments, q.context ? { context: q.context } : undefined)
    },
    async mcpToggle(sid, server, on) {
      const s = find(sid)
      const sv = (s.mcp ?? []).find(x => x.name === server)
      if (!sv) throw new Error(`Server not found: ${server}`)
      // Saved for every session, as UNCLI does (session/mcpoff.go).
      for (const other of sessions) {
        const o = (other.mcp ?? []).find(x => x.name === server)
        if (!o) continue
        Object.assign(o, on ? { status: 'connected', tools: o.tools || 3, error: undefined, off: undefined } : { status: 'disabled', signing: false, site: undefined, error: undefined, off: true })
        changed(other)
      }
    },
    async mcpSignOut(sid, server) {
      const s = find(sid)
      const sv = (s.mcp ?? []).find(x => x.name === server)
      if (sv) Object.assign(sv, { status: 'needs-auth', tools: 0 })
      changed(s)
    },
    async mcpCancel(sid, server) {
      const s = find(sid)
      const sv = (s.mcp ?? []).find(x => x.name === server)
      if (sv) Object.assign(sv, { signing: false, site: false })
      changed(s)
    },
    async commands(sid) {
      const s = find(sid)
      if (s.adapter !== 'claude') return []
      // opts.commandsLate: no CLI has reported its commands yet; asking
      // starts one, which reports them a moment later (as the backend does).
      if (opts.commandsLate && !reported.has(sid)) {
        setTimeout(() => {
          reported.add(sid)
          emit(sid, 'commands', 0, { list: MOCK_COMMANDS })
        }, 300)
        return []
      }
      return structuredClone(MOCK_COMMANDS)
    },
    async answerAsk(sid, rid, allow, answers) {
      const s = find(sid)
      const a = (s.approvals ?? []).find(x => x.requestId === rid)
      if (!a?.ask) throw new Error('that request is no longer waiting for an answer')
      if (allow && a.ask === 'question' && !answers) throw new Error('answer the question first')
      s.approvals = (s.approvals ?? []).filter(x => x.requestId !== rid)
      if (s.approvals.length === 0) setState(s, 'running_tools')
      else changed(s)
      approvalWaits.get(rid)?.(allow ? 'allow' : 'deny')
    },
    async readView(_sid, server, uri) { return mockReadView(server, uri) },
    async callViewTool(_sid, server, tool, args) {
      await new Promise(r => setTimeout(r, 300))
      return mockCallViewTool(server, tool, args)
    },
    async setViewContext() {},
    async viewFrame() { return '' },
    async answerElicitation(sid, rid, answer, content) {
      const s = find(sid)
      const e = (s.elicitations ?? []).find(x => x.requestId === rid && !x.waiting)
      if (!e) throw new Error('that request is no longer waiting for an answer')
      if (answer === 'accept' && e.mode === 'form') {
        const missing = e.fields.find(f => f.required && (content?.[f.name] === undefined || content[f.name] === ''))
        if (missing) throw new Error(`${missing.title} is required`)
      }
      const done = () => {
        s.elicitations = (s.elicitations ?? []).filter(x => x.requestId !== rid)
        elicitWaits.get(rid)?.(answer === 'accept' ? (e.mode === 'form' ? { ...content } : null) : undefined)
        elicitWaits.delete(rid)
      }
      if (answer === 'accept' && e.mode === 'url') {
        // The user finishes on the site; its server says so a moment later.
        e.waiting = true
        setTimeout(() => { done(); changed(s) }, 1500)
      } else done()
      if (!(s.elicitations ?? []).some(x => !x.waiting) && !(s.approvals ?? []).length) setState(s, 'running_tools')
      else changed(s)
    },
    async setUnattended(sid, on) {
      const s = find(sid)
      s.unattended = on
      if (on) {
        // Whatever is waiting is declined, as the real backend does.
        const waiting = s.approvals ?? []
        s.approvals = []
        if (waiting.length) setState(s, 'running_tools')
        waiting.forEach(a => approvalWaits.get(a.requestId)?.('away'))
        const asked = s.elicitations ?? []
        s.elicitations = []
        asked.forEach(e => elicitWaits.get(e.requestId)?.(undefined))
      }
      changed(s)
      return wire(s)
    },
    async setShares(sid, shares) {
      const s = find(sid)
      if (shares.some(x => !s.shareable?.includes(x))) throw new Error(`this session can't share ${shares.join(', ')}`)
      s.shares = [...shares]
      changed(s)
      return wire(s)
    },
    async setMode(sid, mode) {
      const s = find(sid)
      const was = s.mode || 'unsafe'
      const hold = mode === 'never' && !prefs.neverAllowsWaiting
      // Never leaves what's waiting to the user, as the real backend does.
      if (!hold || was !== 'never') for (const a of s.approvals ?? []) a.heldAt = hold && !a.ask ? was : undefined
      s.mode = mode
      rejudge(s)
      return wire(s)
    },
    async safeList(sid) { return listFor(find(sid)).map(e => ({ ...e })) },
    async setSafeEntry(sid, entry, scope) {
      const s = find(sid)
      put(s, entry, scope)
      rejudgeAll()
      return listFor(s).map(e => ({ ...e }))
    },
    async deleteSafeEntry(sid, entry) {
      drop(entry)
      rejudgeAll()
      return listFor(find(sid)).map(e => ({ ...e }))
    },
    async moveSafeEntry(sid, entry, scope) {
      const s = find(sid)
      drop(entry)
      put(s, entry, scope)
      rejudgeAll()
      return listFor(s).map(e => ({ ...e }))
    },
    async markSafe(sid, rid, on, scope) {
      const s = find(sid)
      const a = (s.approvals ?? []).find(x => x.requestId === rid)
      if (!a) throw new Error('that request is no longer waiting for an answer')
      if (on && !a.marked) {
        const folder = scope === 'all' ? undefined : s.workdir
        priors.set(rid, a.learn.map(c => {
          const old = safe.find(x => sameClass(x, { ...c, verdict: 'safe' }) && x.folder === folder)
          return { at: { ...c, verdict: 'safe' as const, folder }, old: old ? { ...old } : undefined }
        }))
        a.learn.forEach(c => put(s, { ...c, verdict: 'safe' }, scope))
        a.marked = true
        a.markedScope = scope
      } else if (!on && a.marked) {
        for (const p of priors.get(rid) ?? []) {
          drop(p.at)
          if (p.old) safe.push(p.old)
        }
        priors.delete(rid)
        a.marked = false
        a.markedScope = undefined
      }
      rejudgeAll()
    },
    async setSafeLabel(sid, entry, label) {
      const x = safe.find(y => sameClass(y, entry) && y.folder === entry.folder)
      if (!x) throw new Error("that entry isn't on the safe list any more")
      x.label = label.trim() || undefined
      return listFor(find(sid)).map(e => ({ ...e }))
    },
    async teach(sid, classes, verdict, scope) {
      const s = find(sid)
      classes.forEach(c => put(s, { ...c, verdict }, scope))
      rejudgeAll()
    },
    async previewClasses(_sid, command) { return mockPreview(command) },
    async knownTools() {
      return ['Bash', 'Edit', 'PowerShell', 'Read', 'WebFetch', 'WebSearch', 'Write', 'mcp__notes__read_note', 'mcp__notes__touch_note']
    },
    async explainCommand(sid, command) {
      const s = find(sid)
      return mockExplain(s, command, listFor(s), MOCK_ALLOWLISTS[s.profileId] ?? [], prefs.unknownCommands ?? 'model')
    },
    async sessionAllowlist(sid) { return [...(MOCK_ALLOWLISTS[find(sid).profileId] ?? [])] },
    async search(q) {
      return mockSearch(q, sessions, pages)
    },
    async describeAttachments(paths) {
      // By extension: images, PDFs and common text files attach; a path
      // without an extension reads as a folder; anything else can't.
      return paths.map(p => {
        const name = p.replace(/[\\/]+$/, '').replace(/^.*[\\/]/, '')
        const media = mockMedia(name)
        if (/[\\/]$/.test(p) || !/\.[^\\/]+$/.test(p)) return { path: p, name, size: 0, kind: 'folder' as const, reason: "folders can't be attached" }
        if (!media) return { path: p, name, size: 4096, kind: 'unsupported' as const, reason: 'only images, PDFs, text, audio and video files can be attached' }
        const kind = media.startsWith('image/') ? 'image' as const : media.startsWith('audio/') ? 'audio' as const : media.startsWith('video/') ? 'video' as const : media === 'application/pdf' ? 'pdf' as const : 'text' as const
        return { path: p, name, size: 2048, kind, mediaType: media }
      })
    },
    async describePaths(paths) {
      // A path ending in a separator or without a dot reads as a folder.
      return paths.map(p => {
        const isDir = /[\\/]$/.test(p) || !/\.[^\\/]+$/.test(p)
        return { path: p, isDir, dir: isDir ? p : p.replace(/[\\/][^\\/]*$/, '') }
      })
    },
    async rename(id, t) { const s = find(id); s.title = t; changed(s); return wire(s) },
    async remove(id) {
      const i = sessions.findIndex(x => x.id === id)
      if (i >= 0) sessions.splice(i, 1)
      h?.sessionDeleted?.(id)
    },
    async setBookmark(sid, pid, on) {
      const p = pages[sid]?.find(x => x.id === pid)
      if (!p) throw new Error('page not found')
      p.bookmarked = on
      h?.pageChanged(structuredClone(p))
      return structuredClone(p)
    },
    async setPinned(sid, pid, on) {
      const p = pages[sid]?.find(x => x.id === pid)
      if (!p) throw new Error('page not found')
      p.pinned = on
      h?.pageChanged(structuredClone(p))
      return structuredClone(p)
    },
    async pinned() {
      return sessions.flatMap(s => (pages[s.id] ?? []).filter(p => p.pinned).map(p => ({
        pageId: p.id, sessionId: s.id, seq: p.seq, question: p.question, sessionTitle: s.title, profileId: s.profileId,
        archived: s.archived, startedAt: p.startedAt,
      }))).sort((a, b) => b.startedAt - a.startedAt)
    },
    async archive(id, on) {
      const s = find(id)
      if (on && s.busy) throw new Error('this session is still answering; wait or stop it first')
      s.archived = on
      s.running = false
      changed(s)
      return wire(s)
    },
    async focus(id) {
      const s = sessions.find(x => x.id === id)
      if (s && s.state === 'unread') setState(s, 'idle')
    },
    async setSmartBookmark(s) {
      prefs = { ...prefs, smartBookmark: structuredClone(s) }
      return structuredClone(prefs)
    },
    async setPreferences(p) {
      const d = p.decisionModel
      if (d?.provider === 'systemone' && !/^https?:\/\/./.test(d.endpoint ?? '')) {
        throw new Error("enter the decision model's address, such as http://localhost:8009")
      }
      if (d?.provider === 'systemone' && !d.model?.trim()) throw new Error("enter the decision model's name, such as kev-latest or jev-1.13")
      prefs = structuredClone(p)
      if (prefs.quickTaskModel.provider === 'claude') prefs.quickTaskModel.model ||= 'haiku'
      h?.preferencesChanged?.(structuredClone(prefs))
      return structuredClone(prefs)
    },
    async setDecisionKey(k) { decisionKey = k.trim() },
    async hasDecisionKey() { return decisionKey !== '' },
    async testNotification() {},
    async testDecisionModel() {
      await new Promise(r => setTimeout(r, 150))
      const d = prefs.decisionModel
      if (d?.provider === 'systemone') {
        return { decider: `systemone/${d.model}@${d.version ?? ''}`, calibrated: true, command: 'npm test', level: 'routine', confidence: 0.95, verdict: (d.threshold ?? 0.9) <= 0.95 ? 'routine' : 'risky', millis: 95 }
      }
      return { decider: `quick-task/${prefs.quickTaskModel.model}@`, calibrated: false, command: 'npm test', level: 'routine', confidence: 1, verdict: 'routine', reason: "Runs the project's tests.", millis: 2400 }
    },
    async pageChanges(sid, pid) {
      const p = pages[sid]?.find(x => x.id === pid)
      if (!p) throw new Error('page not found')
      const recorded = new Set(p.touchedFiles.filter(f => f.hunks).map(f => f.path))
      return structuredClone(MOCK_CHANGES.filter(c => recorded.has(c.path)))
    },
    // A canned explanation of the mock's changes, a note per changed place.
    async explainPage(sid, pid, o) {
      const p = pages[sid]?.find(x => x.id === pid)
      if (!p) throw new Error('page not found')
      await new Promise(r => setTimeout(r, 600))
      p.explanation = {
        model: o.model || p.model, context: o.context, ...(o.context === 'pages' ? { pages: o.pages } : {}), detail: o.detail, costUsd: 0.004, at: Date.now(),
        summary: 'The parser sent a partial line on its own when it arrived before its message, so a turn sometimes ended with half an answer. It now keeps the partial line until the message that ends it, and a new test runs the case fifty times.',
        notes: [
          { place: 'c0h0', text: 'A partial line is only flushed by the message it belongs to (matched by ID), instead of by whichever message comes next.' },
          { place: 'c0h1', text: 'Trailing newlines are trimmed when the partial line is sent, so the answer doesn\'t end with a blank line.' },
          { place: 'c1h0', text: 'A new test replays the recorded stream fifty times, which caught the one-in-five failure before the fix.' },
        ],
      }
      h?.pageChanged(structuredClone(p))
      return structuredClone(p)
    },
    async explainSize(_sid, _pid, o) {
      return o.context === 'session' ? 23000 : o.context === 'pages' ? 2600 + 1800 * o.pages : 2600
    },
    async summarisePage(sid, pid, blocks) {
      const p = pages[sid]?.find(x => x.id === pid)
      if (!p) throw new Error('page not found')
      await new Promise(r => setTimeout(r, 400))
      // A canned summary: one section per block, with varied kinds so every colour shows.
      const sections = blocks.map((b, i) => ({
        block: i,
        title: b.replace(/[#*`>|-]/g, '').trim().split(/\s+/).slice(0, 4).join(' ') || `Part ${i + 1}`,
        kind: SECTION_KINDS[(i * 3) % SECTION_KINDS.length],
      }))
      p.outline = { provider: prefs.quickTaskModel.provider, model: prefs.quickTaskModel.model, sections, costUsd: 0.0042, at: Date.now() }
      h?.pageChanged(structuredClone(p))
      return structuredClone(p)
    },
    async usage() {
      const now = Math.floor(Date.now() / 1000)
      return { status: 'allowed', windows: { five_hour: { utilization: 0.18, resetsAt: now + 7200 }, seven_day: { utilization: 0.31, resetsAt: now + 260000 }, seven_day_overage_included: { utilization: 0.67, resetsAt: now + 260000 } } }
    },
    async openFolder() {},
    async openFile() {},
    async openPath() {},
    async revealFile() {},
    ...mockWatch(),
    ...remote,
    ...peers,
    ...updates,
    ...mockFiles(),
    async usageReport(q) { return mockUsageReport(q) },
    async theme() { return mockTheme() },
    ...containers.backend,
    async transcripts() {
      return mockTranscripts().map(e => ({ ...e, sessionId: sessions.find(s => s.providerSid === e.id)?.id ?? e.sessionId }))
    },
    async importTranscript(id, profileId) {
      const e = mockTranscripts().find(x => x.id === id)
      if (!e) throw new Error('that conversation is no longer saved by the CLI')
      if (sessions.some(s => s.providerSid === id) || e.sessionId) throw new Error('that conversation is already in UNCLI')
      const s = session(newId(), profileId || e.profile, e.firstQuestion.slice(0, 60), 'idle', { providerSid: id, workdir: e.workdir, archived: e.folderGone, sortOrder: Date.now() })
      sessions.unshift(s)
      pages[s.id] = mockTranscriptPages(e, s.id)
      changed(s)
      return { session: { ...s }, folderGone: e.folderGone, pagesLoaded: e.turns }
    },
    async editors() { return structuredClone(MOCK_EDITORS) },
    async artifactFiles(id) { return mockArtifactFiles(id) },
    async readArtifact(_id, ref) { return mockReadArtifact(ref) },
    async artifactPath(_id, p) { return 'C:\\Users\\you\\chat\\artifacts\\' + p.replace(/\//g, '\\') },
    async openURL(url) { window.open(url, '_blank', 'noopener') },
    async copyText(text) { await navigator.clipboard?.writeText(text) },
    async clipboardFiles() { return [] },
  }
  return backend
}
