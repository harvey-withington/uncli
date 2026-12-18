// When to prompt and the safe list, for the mock backend: the real
// backend's decision (internal/session/modes.go), cut down to a few
// commands and tools.
import type { ClassPreview, Explanation, SafeClass, SafeEntry, SessionView, ToolClassView, TraceReason, UnknownCommands } from '../types.js'

// A tool use the mock's Claude asks about when the question mentions it.
export interface MockAsk {
  match: RegExp
  tool: string
  input: Record<string, unknown>
  class: ToolClassView
  why: TraceReason // why it's unsafe (or that UNCLI can't place it)
  more?: TraceReason[] // the other parts of a chained command
  learn: SafeClass // what "This is safe" remembers
  answers: Record<Outcome, string>
  ask?: 'question' | 'plan' // always goes to the user, on its own card
}

// How a tool use ended: run, denied on its card (or blocked), declined
// because the user is away.
export type Outcome = 'allow' | 'deny' | 'away'

const PUSH: SafeClass = { kind: 'command', words: 'git push' }
const NOTE: SafeClass = { kind: 'tool', words: 'mcp__notes__touch_note' }

export const MOCK_ASKS: MockAsk[] = [
  {
    match: /\bpush\b/i, tool: 'PowerShell',
    input: { command: 'git push origin main', description: 'Push the branch to origin' },
    class: { write: true, openWorld: true, source: 'built-in' },
    why: { part: 'git push origin main', by: 'unsafe', risk: 'publishes', class: PUSH },
    learn: PUSH,
    answers: {
      allow: 'Pushed **main** to origin.',
      deny: "I didn't push: the push was denied. The commit is still local.",
      away: "I didn't push: you're away, so the push was declined. The commit is still local.",
    },
  },
  {
    match: /\bnote\b/i, tool: 'mcp__notes__touch_note',
    input: { name: 'groceries', text: 'oat milk, lemons' },
    class: { write: true, destructive: true, openWorld: true, source: 'unknown' },
    why: { by: 'unknown', class: NOTE },
    learn: NOTE,
    answers: {
      allow: 'Saved the note **groceries**.',
      deny: "I didn't save the note: saving it was denied.",
      away: "I didn't save the note: you're away, so it was declined.",
    },
  },
]

const COMMIT_MSG = 'fix cell selection count, Escape/deselectAll range clearing, and sort/filter field lookup\n\n' +
  '- add SelectionModel.getSelectedCellCount using display order (correct after sort, filter, column moves; excludes row-header columns)\n' +
  '- deselectAll now clears cell ranges too; drop redundant splice in Escape handler\n' +
  '- ClientRowModel sorts/filters by def.field instead of the column key'
const COMMIT_PART = `git commit -q -m "${COMMIT_MSG}"`
const GIT_ENTRY: SafeEntry = { kind: 'command', words: 'git', verdict: 'unsafe' }

// A chained commit with a long message, both working parts marked unsafe
// by the user: the card names them briefly and shortens the message.
MOCK_ASKS.push({
  match: /\bcommit\b/i, tool: 'Bash',
  input: { command: `cd "C:/Users/you/code" && git add packages/core/src && ${COMMIT_PART} && git log --oneline -2 && git status --short`, description: 'Stage and commit changes' },
  class: { write: true, source: 'built-in' },
  why: { part: 'git add packages/core/src', by: 'unsafe', entry: GIT_ENTRY, class: { kind: 'command', words: 'git add' } },
  more: [
    { part: COMMIT_PART, by: 'unsafe', entry: GIT_ENTRY, class: { kind: 'command', words: 'git commit' } },
    { part: 'cd "C:/Users/you/code"', by: 'looks', class: { kind: 'command', words: 'cd' } },
    { part: 'git log --oneline -2', by: 'looks', class: { kind: 'command', words: 'git log' } },
    { part: 'git status --short', by: 'looks', class: { kind: 'command', words: 'git status' } },
  ],
  learn: { kind: 'command', words: 'git commit' },
  answers: {
    allow: 'Committed the changes.',
    deny: "I didn't commit: the commit was denied. The changes are still staged.",
    away: "I didn't commit: you're away, so it was declined.",
  },
})

// A question with a single and a multiple choice ("ask me"), and a plan
// to approve ("plan"), as the CLI asks them (fixtures ask-user-question,
// exit-plan-mode). "ask me everything" asks as much as the CLI does at
// most: four questions, four options each, with longer descriptions.
MOCK_ASKS.push({
  match: /\bask me everything\b/i, tool: 'AskUserQuestion', ask: 'question',
  input: { questions: [
    { question: 'Where should the cache live?', header: 'Cache', multiSelect: false, options: [
      { label: 'In memory', description: 'Fastest, but lost when the process restarts' },
      { label: 'On disk', description: 'Survives restarts; a little slower on first read' },
      { label: 'Redis', description: 'Shared between instances; needs a Redis server' },
      { label: 'No cache', description: 'Simplest; every request goes to the source' }] },
    { question: 'How long should entries be kept?', header: 'Expiry', multiSelect: false, options: [
      { label: '5 minutes', description: 'Fresh data, more requests' }, { label: '1 hour', description: 'A balance for most pages' },
      { label: '1 day', description: 'Few requests; stale data for longer' }, { label: 'Until changed', description: 'Cleared when the source says it changed' }] },
    { question: 'Which responses should be cached?', header: 'Scope', multiSelect: true, options: [
      { label: 'Search results' }, { label: 'Profiles' }, { label: 'Images', description: 'The largest, and the slowest to fetch' }, { label: 'Settings' }] },
    { question: 'Should I add tests for it?', header: 'Tests', multiSelect: false, options: [
      { label: 'Yes, unit tests', description: 'For the cache on its own' }, { label: 'Yes, and an integration test', description: 'Against a real store too' },
      { label: 'Not now' }] },
  ] },
  class: { write: false, source: 'built-in' }, why: { by: 'looks' }, learn: { kind: 'tool', words: 'AskUserQuestion' },
  answers: {
    allow: "Thanks. I'll build the cache the way you picked.",
    deny: "No problem, I'll keep it simple: an in-memory cache for an hour.",
    away: "You're away, so I'll keep it simple for now.",
  },
})
MOCK_ASKS.push({
  match: /\bask me\b/i, tool: 'AskUserQuestion', ask: 'question',
  input: { questions: [
    { question: 'Which city do you prefer?', header: 'City', multiSelect: false, options: [
      { label: 'Lisbon', description: 'The capital, hilly and busy' }, { label: 'Porto', description: 'The river, the wine' }, { label: 'Faro', description: 'The Algarve coast' }] },
    { question: 'Which meals should I plan?', header: 'Meals', multiSelect: true, options: [{ label: 'Breakfast' }, { label: 'Lunch' }, { label: 'Dinner' }] },
  ] },
  class: { write: false, source: 'built-in' }, why: { by: 'looks' }, learn: { kind: 'tool', words: 'AskUserQuestion' },
  answers: {
    allow: 'Thanks. Here are some places that fit what you picked.',
    deny: "No problem, I'll suggest a bit of everything instead.",
    away: "You're away, so I'll suggest a bit of everything for now.",
  },
})
MOCK_ASKS.push({
  match: /\bplan\b/i, tool: 'ExitPlanMode', ask: 'plan',
  input: { plan: '# Plan: tidy the parser tests\n\n## Context\nThe flaky test shares a fixture with two others.\n\n## Steps\n1. Read `parser_test.go` and the three fixtures\n2. Give each test its own fixture copy\n3. Run the tests twenty times to check the flake is gone' },
  class: { write: false, source: 'built-in' }, why: { by: 'looks' }, learn: { kind: 'tool', words: 'ExitPlanMode' },
  answers: {
    allow: 'Going ahead with the plan.',
    deny: "I'll rework the plan with that in mind.",
    away: "You're away, so I've kept the plan and haven't started.",
  },
})

// The session types' lists, as in config/defaults/profiles.yaml.
export const MOCK_ALLOWLISTS: Record<string, string[]> = {
  chat: ['WebSearch', 'WebFetch', 'Write(./artifacts/**)'],
  cowork: ['Read', 'Write', 'Edit', 'Glob', 'Grep', 'WebSearch', 'WebFetch'],
  code: ['Bash(git status:*)', 'Bash(git diff:*)', 'Bash(git log:*)', 'Bash(git show:*)'],
}

// The safe-list entry that applies to a class in a session's project:
// the most specific (its words a prefix of the class's), this project's
// first.
export function entryFor(list: SafeEntry[], c: SafeClass, workdir: string): SafeEntry | undefined {
  const words = c.words.split(' ')
  let best: SafeEntry | undefined
  let bestScore = 0
  for (const e of list) {
    if (e.kind !== c.kind || (e.folder && e.folder !== workdir)) continue
    const ew = e.words.split(' ')
    const flagsOk = (c.flags ?? '').split(' ').filter(Boolean).every(f => (e.flags ?? '').split(' ').includes(f))
    if (ew.length > words.length || !ew.every((w, i) => w === words[i]) || !flagsOk) continue
    const score = ew.length * 2 + (e.folder ? 1 : 0)
    if (score > bestScore) [best, bestScore] = [e, score]
  }
  return best
}

export interface MockVerdict {
  action: 'allow' | 'deny' | 'ask' | 'judge'
  why: TraceReason[]
  by?: string
}

const JUDGED: TraceReason = { by: 'unsafe', risk: 'publishes', judged: 'haiku', note: 'Saves a note to your notes service, outside this computer.', class: NOTE }

// mockJudge: what a session does with one of the mock's tool uses.
export function mockJudge(s: SessionView, ask: MockAsk, list: SafeEntry[], setting: UnknownCommands, judged: boolean): MockVerdict {
  if (ask.ask) return { action: 'ask', why: [] } // questions and plans are always the user's
  const mode = s.mode || 'unsafe'
  const base = ask.why
  const entry = entryFor(list, ask.learn, s.workdir)
  if (entry?.verdict === 'blocked') return { action: 'deny', why: [{ ...base, by: 'blocked', entry }] }
  if (mode === 'never') return { action: 'allow', why: [{ ...base, by: 'never' }], by: 'never' }
  if (mode === 'always') return { action: 'ask', why: [{ ...base, by: 'always' }] }
  if (entry?.verdict === 'safe') return { action: 'allow', why: [{ ...base, by: 'listed', entry }], by: 'listed' }
  if (entry?.verdict === 'unsafe') return { action: 'ask', why: [{ ...base, by: 'unsafe', entry }] }
  if (base.by === 'unknown') {
    if (setting === 'inside') return { action: 'allow', why: [{ ...base, by: 'inside' }], by: 'inside' }
    if (setting === 'model') return judged ? { action: 'ask', why: [JUDGED] } : { action: 'judge', why: [{ ...base, by: 'judging' }] }
  }
  // In command order, as the real backend gives them.
  const cmd = String(ask.input.command ?? '')
  const at = (r: TraceReason) => (r.part ? cmd.indexOf(r.part) : -1)
  return { action: 'ask', why: [base, ...(ask.more ?? [])].sort((a, b) => at(a) - at(b)) }
}

const LOOKS = /^(ls|dir|pwd|cat|echo|get-childitem|gci|get-content|test-path|git (status|diff|log|show)\b)/i
const FILTERS = /^(head|tail|grep|sort|select-object|select-string|format-\w+|measure-object)\b/i
const ROUTINE = /^(npm|pnpm|yarn|go|cargo|make|npx|git (add|commit|switch|fetch|pull|stash)|new-item|set-content|mkdir)\b/i
const RISKY: [RegExp, TraceReason['risk']][] = [
  [/^git push\b/i, 'publishes'], [/^(npm|pnpm|yarn) publish\b/i, 'publishes'], [/\s(-g|--global)\b/, 'installs'],
  [/^(rm|del|remove-item)\b.*\s(-r|-rf|-recurse)\b/i, 'deletes'], [/^git (reset --hard|clean)\b/i, 'deletes'],
  [/^(winget|choco|pip install)\b/i, 'installs'], [/^(stop-process|taskkill|kill)\b/i, 'stops'],
]

// The class a part would be remembered as: the program and, for programs
// with subcommands, the subcommand (npm run keeps the script).
export function mockClassOf(part: string): SafeClass {
  const w = part.trim().split(/\s+/).filter(x => !x.startsWith('-'))
  const prog = (w[0] ?? '').toLowerCase()
  let words = [prog]
  if (['npm', 'pnpm', 'yarn'].includes(prog) && w[1] === 'run') words = [prog, 'run', w[2] ?? '']
  else if (['git', 'npm', 'pnpm', 'yarn', 'go', 'cargo', 'docker', 'gh'].includes(prog) && w[1]) words = [prog, w[1]]
  const flags = /\s(-g|--global)\b/.test(part) ? '--global' : /\s--force\b/.test(part) ? '--force' : undefined
  return { kind: 'command', words: words.filter(Boolean).join(' '), flags }
}

export function mockPreview(command: string): ClassPreview[] {
  return command.split(/\|\||&&|[|;]/).map(p => p.trim()).filter(p => p && !FILTERS.test(p)).map(part =>
    /\.\.\/|[A-Za-z]:[\\/]/.test(part) ? { part, fixed: 'context' as const }
      : /\s-e\s|\s-c\s/.test(part) ? { part, fixed: 'inline' as const }
        : { part, class: mockClassOf(part) })
}

// mockExplain: the real backend's explanation, cut down to a few programs,
// the session type's list, the safe list and the setting for what it
// can't place.
export function mockExplain(s: SessionView, command: string, list: SafeEntry[], allowlist: string[], setting: UnknownCommands): Explanation {
  const mode = s.mode || 'unsafe'
  const parts = command.split(/\|\||&&|[|;]/).map(p => p.trim()).filter(p => p && !FILTERS.test(p))
  const why: TraceReason[] = parts.map(part => {
    const cls = mockClassOf(part)
    const entry = entryFor(list, cls, s.workdir)
    if (entry?.verdict === 'blocked') return { part, by: 'blocked', entry, class: cls }
    if (LOOKS.test(part)) return { part, by: 'looks' }
    if (mode === 'never') return { part, by: 'never', class: cls }
    if (mode === 'always') return { part, by: 'always', class: cls }
    if (entry) return { part, by: entry.verdict === 'safe' ? 'listed' : 'unsafe', entry, class: cls }
    const risky = RISKY.find(([re]) => re.test(part))
    if (risky) return { part, by: 'unsafe', risk: risky[1], class: cls }
    const allow = allowlist.find(a => {
      const m = /^Bash\((.+?)(:\*)?\)$/.exec(a)
      return !!m && (m[2] ? part.startsWith(m[1] as string) : part === m[1])
    })
    if (allow) return { part, by: 'builtin', allow, class: cls }
    if (ROUTINE.test(part)) return { part, by: 'safe', class: cls }
    if (setting === 'inside') return { part, by: 'inside', class: cls }
    if (setting === 'model') return { part, by: 'safe', judged: 'haiku', note: 'Runs one of the project’s own tools.', class: cls }
    return { part, by: 'unknown', class: cls }
  })
  const by = new Set(why.map(w => w.by))
  const action = by.has('blocked') ? 'deny' : ['always', 'unsafe', 'unknown'].some(b => by.has(b as TraceReason['by'])) ? 'ask' : 'allow'
  return { action, why }
}
