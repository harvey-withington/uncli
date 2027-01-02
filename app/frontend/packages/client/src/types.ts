// Types mirroring the Go JSON the bridge sends. The UI only ever sees
// UNCLI's own events and pages, never a provider's raw output.

export type ActivityState =
  | 'idle'
  | 'starting'
  | 'thinking'
  | 'writing'
  | 'running_tools'
  | 'needs_approval'
  | 'unread'
  | 'error'
  | 'exited'

// A folder a session sees beside its own: read-only unless it's given to
// write to.
export interface SessionFolder {
  path: string
  access: 'ro' | 'rw'
}

// The repository a session's folder is a git worktree of, and its branch.
export interface Worktree {
  repo: string
  branch: string
}

// What a folder is to git (Backend.gitRepo).
export interface GitRepo {
  git: boolean // git is installed
  repo: boolean // the folder is in a repository
  root?: string
  branch?: string // what it has checked out; absent when detached
}

// What else goes with a deleted session.
export interface DeleteOptions {
  removeWorktree?: boolean // its git worktree too; kept (and the session) when it has uncommitted changes
}

export interface SessionView {
  id: string
  title: string
  adapter: string
  runtime: string
  runtimeRef?: string // the container profile a wsl session runs in
  ownCopy?: boolean // in a copy of that container made for it alone, kept until it's archived
  folders?: SessionFolder[] // more folders it sees beside its own, in a container
  worktree?: Worktree // its folder is a git worktree UNCLI made for it
  profileId: string
  workdir: string
  providerSid: string
  meta?: string // what the app UNCLI is embedded in says it's for, as it was made
  cliVersion: string
  model: string
  modifiers: string[]
  sortOrder: number
  archived: boolean
  createdAt: number
  updatedAt: number
  lastMessageAt?: number // when its newest page started (Unix ms): the last message; none yet when left out
  state: ActivityState
  signInFailed?: boolean // the error is the CLI's sign-in: offer signing in
  running: boolean
  busy: boolean
  error?: string
  approvals?: Approval[] // tool uses waiting for the user, oldest first
  elicitations?: Elicitation[] // MCP servers' requests for the user's input, oldest first (decision 0043)
  unattended?: boolean // requests that would wait for the user are declined
  mode?: SessionMode | '' // when Claude stops to prompt; empty = when unsafe
  background?: BackgroundTask[] // what runs in the background now (sub-agents, shells)
  shares?: Share[] // what it has of the user's own: their MCP servers and connectors, their skills
  shareable?: Share[] // what it could have (an isolated type, on this machine, a CLI that can)
  mcp?: MCPServer[] // its CLI's MCP servers as last reported (decision 0020); empty until it reports
  queued?: QueuedMessage // a message waiting for the answer to end (session/queue.go)
  git?: GitHead // the git branch its folder is on, when it's in a repository
}

// An MCP server of a session's CLI (session.MCPServerView).
export type MCPStatus = 'connected' | 'needs-auth' | 'pending' | 'failed' | 'disabled'
// A message waiting in a session's queue: it goes when the answer ends,
// or, held (the last turn didn't finish: Stop, an error), when the user
// sends it.
export interface QueuedMessage {
  text: string
  files?: string[] // its attachments' names
  held?: boolean
}

// A queued message taken back to edit: its text and attachments as given.
export interface Unqueued {
  text: string
  attachments: AttachmentRef[]
}

export interface MCPServer {
  name: string
  status: MCPStatus
  tools: number
  signing?: boolean // a sign-in is waiting for the browser
  site?: boolean // a sign-in on the provider's own site is awaited; reconnected meanwhile
  pasteBack?: boolean // started on another device, whose browser can't come back to UNCLI: the address has to be pasted (decision 0064)
  error?: string // the last sign-in, reconnect or sign-out failed
  off?: boolean // the user turned it off, in every chat (saved by UNCLI; the CLI follows)
  replaced?: boolean // the user's own, left out of this session: the embedding app's server replaces it
  reason?: string // why it was left out, in the app's words ('' for UNCLI's)
  host?: boolean // the embedding app's own: only the app manages it
  reconnect?: boolean // a host server the app lets the user reconnect
  uncounted?: boolean // connected, but how many tools it has isn't known yet (decision 0048)
  noSignIn?: boolean // reached without a sign-in (a command, or a fixed key in the CLI's config): nothing to sign out of
  connector?: boolean // a connector of the provider's own account, signed out on its site, not by the CLI
}

// A sign-in under way (session.MCPSignIn): the link to open; a connector
// of the provider's own is signed in on its site, then reconnected.
export interface MCPSignInStart {
  url: string
  connector: boolean
  done: boolean // signed in already
}

// What an isolated session can have of the user's own (decision 0016).
export type Share = 'tools' | 'skills'

// A task running in the background. When it finishes, the CLI may carry on
// by itself in a turn of its own (a page with origin 'cli').
export interface BackgroundTask {
  id: string
  kind?: string // the provider's: local_agent, local_bash…
  description: string
}

// When Claude stops to prompt the user: always (anything but reading),
// unsafe (only what could do harm; the default) or never.
export type SessionMode = 'always' | 'unsafe' | 'never'

// What UNCLI takes a tool use to do, and on whose word.
export interface ToolClassView {
  write: boolean
  destructive?: boolean
  openWorld?: boolean
  source: 'you' | 'built-in' | 'server' | 'unknown'
}

export interface TraceItem {
  id: string
  name: string
  summary: string
  done: boolean
  ok: boolean
  denied?: boolean
  output?: string
  approved?: Approver // who let it run, when the CLI asked first
  device?: string // the paired device the user answered on (decision 0022); none for the server's window
  why?: TraceReason[] // when UNCLI answered without the user: the reason for each part of the command
  view?: ToolView // an MCP tool's view of its result (MCP Apps, decision 0044)
}

// The view of one MCP tool call (MCP Apps): its server, the ui:// resource
// that shows it, the call's arguments, and its whole result once done
// (MCP's CallToolResult).
export interface ToolView {
  server: string
  uri: string
  input?: Record<string, unknown>
  result?: CallToolResult
}

// MCP's CallToolResult, as a view gets it.
export interface CallToolResult {
  content: McpContent[]
  structuredContent?: Record<string, unknown>
  isError?: boolean
  _meta?: Record<string, unknown>
}

// One MCP content block (text, image, a resource or a link to one).
export interface McpContent {
  type: string
  text?: string
  data?: string
  mimeType?: string
  [key: string]: unknown
}

// MCP's ReadResourceResult: a view's HTML is its first content's text (or
// base64 blob), with the resource's _meta.ui (csp, prefersBorder).
export interface ReadResourceResult {
  contents: {
    uri: string
    mimeType?: string
    text?: string
    blob?: string
    _meta?: { ui?: ViewResourceMeta; [key: string]: unknown }
  }[]
}

export interface ViewResourceMeta {
  csp?: { connectDomains?: string[]; resourceDomains?: string[]; frameDomains?: string[]; baseUriDomains?: string[] }
  prefersBorder?: boolean
  [key: string]: unknown
}

// Who let a tool use run: you (on its card), your safe list, the session
// type's list, UNCLI judging it safe (or reading), the setting for what it
// can't place, Run without prompting, or a mix. (Older traces also hold
// rule, session, profile, routine, full.)
export type Approver = 'you' | 'listed' | 'builtin' | 'safe' | 'looks' | 'inside' | 'never' | 'host' | 'mixed'
  | 'rule' | 'session' | 'profile' | 'routine' | 'full'

// Why one part of a command (or a whole tool use) ran, prompted or was blocked.
export interface TraceReason {
  part?: string // the part of the command; absent for a whole tool use
  by:
    | 'looks' | 'safe' | 'listed' | 'builtin' | 'inside' | 'never' // it ran
    | 'always' | 'unsafe' | 'unknown' | 'judging' | 'user' // it prompted (judging: the model first)
    | 'unnamed' // it prompted: UNCLI can't tell which MCP server's tool it is
    | 'blocked' // the user's safe list blocks it
    | 'limit' // the app UNCLI is embedded in has turned that kind of tool off
    | 'host' // the app UNCLI is embedded in decided, for a tool of its own (note: its reason)
    | 'rule' | 'session' | 'profile' | 'routine' | 'full' | 'deny' | 'readonly' | 'outside' | 'ask' | 'risky' | 'none' | 'complex' // older traces
  entry?: SafeEntry // the safe-list entry that decided it
  allow?: string // the session type's entry that matched, as written
  class?: SafeClass // what "This is safe" or "This should prompt" would remember
  fixed?: 'inline' | 'complex' | 'context' | 'unnamed' // why nothing can be remembered for it
  rule?: ToolRule // older traces: the rule that matched
  risk?: Risk // how an unsafe part could do harm
  judged?: string // the quick-task model that judged a part UNCLI didn't recognise
  note?: string // its one-line reason
  declared?: boolean // counts as reading on its MCP server's word (readOnlyHint)
}

// The safe list: the user's corrections to what UNCLI counts as safe.
export type Verdict = 'safe' | 'unsafe' | 'blocked'
export interface SafeClass {
  kind: 'command' | 'tool'
  words: string // "npm run test", a git class "git:local", or a tool's name
  flags?: string // risk flags that set the class apart, e.g. "--force"
}
export interface SafeEntry extends SafeClass {
  verdict: Verdict
  folder?: string // the project it belongs to; absent for all projects
  label?: string // the user's own name for it ("Deploys the site")
}
// Where an entry applies: this session's project, or all projects.
export type Scope = 'project' | 'all'

// What an example command would be remembered as, part by part.
export interface ClassPreview {
  part: string
  class?: SafeClass
  fixed?: 'inline' | 'complex' | 'context'
}

// How something risky could do harm.
export type Risk = 'deletes' | 'discards' | 'outside' | 'publishes' | 'installs' | 'system' | 'stops' | 'remote' | 'secrets' | 'runs-code' | 'cloud'
  | 'unsure' // the decision model wasn't sure enough that it's safe

// What "Prompt when unsafe" does with a command UNCLI can't place.
export type UnknownCommands = 'model' | 'inside' | 'ask'

// What a session would do with a command now, and why.
export interface Explanation {
  action: 'allow' | 'ask' | 'deny' // runs, prompts, or blocked (or declined while away)
  why: TraceReason[]
}

// A table of contents written by the quick-task model, anchored to the
// answer's top-level markdown blocks.
export interface PageOutline {
  provider: string
  model: string
  sections: { block: number; title: string; kind?: string }[]
  costUsd: number
  at: number
}

export type PageStatus = 'open' | 'done' | 'error' | 'interrupted'

export interface Page {
  id: string
  sessionId: string
  seq: number
  question: string
  directives?: string
  model: string
  modifiers: string[]
  answerMd: string
  trace: TraceItem[]
  // On a page event from a remote server: trace is only the items from
  // this index on, the ones before unchanged since the page's last event.
  traceFrom?: number
  touchedFiles: TouchedFile[]
  artifacts?: ArtifactVersion[] // artifacts the turn added, changed or deleted
  status: PageStatus
  error?: string
  bookmarked: boolean
  bookmarkReason?: string // Smart Bookmark's detectors, comma-separated, when it bookmarked the page
  pinned: boolean
  inputTokens: number
  outputTokens: number
  cacheRead: number
  cacheWrite: number
  costUsd: number
  durationMs: number
  startedAt: number
  finishedAt: number
  outline?: PageOutline
  explanation?: PageExplanation // a model's explanation of its changes, for the walkthrough (decision 0029)
  attachments?: PageAttachment[] // files sent with the question
  origin?: 'cli' // the CLI started this turn by itself (a background task finished): no question
  headMove?: HeadMove // the repo's HEAD moved during the turn (a checkout, pull, merge, rebase or reset)
}

// Where a repo's HEAD was at the start and end of a turn.
export interface HeadMove {
  from: GitHead
  to: GitHead
}

// Where a repo's HEAD points: a turn's start and end (HeadMove), or a
// session folder's now (SessionView.git, internal/gitinfo, where commit is
// "" on a branch).
export interface GitHead {
  branch?: string // absent when detached
  commit: string
  root?: string // SessionView.git: the repository's top folder
  changed?: number // SessionView.git: files with changes not committed; absent for none
  files?: ChangedFile[] // the first of them (20 at most)
}

// A file with changes that aren't committed.
export interface ChangedFile {
  path: string // from the repository's top folder (GitHead.root)
  how: 'write' | 'edit' | 'deleted' // new to git, edited or deleted
}

// A conversation the CLI saved, as the import picker lists it.
export interface TranscriptEntry {
  id: string // the provider's session id
  workdir: string
  started: number
  updated: number
  firstQuestion: string
  turns: number
  cliVersion?: string
  sessionId?: string // already in UNCLI as this session
  folderGone: boolean // its folder no longer exists
  fromChat: boolean // it ran in a UNCLI chat folder: a deleted UNCLI chat
  profile: string // the session type it would be imported as
}

// What an import made.
export interface ImportedSession {
  session: SessionView
  folderGone: boolean // imported archived: its folder no longer exists
  pagesLoaded: number
}

// A pinned page as the sidebar lists it, across sessions.
export interface PinnedPage {
  pageId: string
  sessionId: string
  seq: number
  question: string
  sessionTitle: string
  profileId: string
  archived: boolean
  startedAt: number
}

// A file the page's turn changed: written (created or replaced) or edited
// by a tool, changed or deleted by a command.
export interface TouchedFile {
  path: string // absolute
  line?: number // the latest edit's first changed line
  how: 'write' | 'edit' | 'command' | 'deleted'
  added?: number // lines added and removed by the turn's tools; absent when no tool said (a command's change)
  removed?: number
  hunks?: number // how many changed places were recorded for the walkthrough (Backend.pageChanges, decision 0029)
}

// What one tool call changed in one file (decision 0029).
export interface FileChange {
  path: string
  hunks: Hunk[]
}

// A model's explanation of a page's changes: a summary of the turn and a
// note per changed place, by its id (c<change>h<hunk>, in pageChanges's
// order).
export interface PageExplanation {
  model: string
  context: ExplainContext
  pages?: number
  detail: ExplainDetail
  summary: string
  notes: { place: string; text: string }[]
  costUsd: number
  at: number
}

export type ExplainContext = 'page' | 'pages' | 'session'
export type ExplainDetail = 'brief' | 'thorough'

// What Explain sends, and with what (decision 0029).
export interface ExplainOptions {
  model: string // of the first provider; '' for the session's
  context: ExplainContext // besides the changes: this page's question and answer, the last N pages too, or the whole session
  pages: number // for 'pages'
  detail: ExplainDetail
}

// One changed place in a file, as a unified diff's: its first line in the
// old and new file, and its lines, each starting with "+", "-" or " "
// (unchanged, around the change).
export interface Hunk {
  oldStart: number
  newStart: number
  lines: string[]
}

// An artifact as a page's turn left it: its content by hash, or deleted.
export interface ArtifactVersion {
  path: string // relative to the artifacts folder
  hash?: string
  size: number
  deleted?: boolean
}

// An artifact in a session's artifacts folder now.
export interface ArtifactFile {
  path: string // relative, with slashes
  size: number
}

// An artifact to read: a stored version by hash, or the file in the folder by path.
export interface ArtifactRef {
  hash?: string
  path?: string
}

// An artifact's content, base64.
export interface ArtifactContent {
  data: string
  size: number
}

// A file sent with a page's question (its content is in the CLI's transcript).
export interface PageAttachment {
  name: string
  path?: string // empty for pasted data
  mediaType: string
  size: number
}

// Older traces name the rule that let a tool use run.
export type RuleAction = 'allow' | 'ask' | 'deny'
export interface ToolRule {
  tool: string
  prefix?: string
  action: RuleAction
}

// A tool use waiting for the user's answer.
export interface Approval {
  requestId: string
  tool: string
  input?: unknown
  description?: string
  toolUseId?: string
  learn: SafeClass[] // what "This is safe" would remember; empty when it can only be allowed once
  class?: ToolClassView // what UNCLI takes it to do
  why?: TraceReason[] // what each part does, and why it needs the user
  judging?: boolean // the quick-task model is judging it: no card yet
  marked?: boolean // "This is safe" is on: its classes are on the safe list, and it waits for Allow once or Deny
  markedScope?: Scope
  heldAt?: SessionMode // asked at this level, and left waiting by the switch to Never since
  askedAt: number
  // question: the model asks the user something (QuestionCard); plan: it
  // wants a plan approved (PlanCard). Absent for an ordinary tool use.
  ask?: 'question' | 'plan'
  // An embedding host's words for the card (its HostToolPolicy asked, decision
  // 0027): shown in place of the tool's name and arguments.
  host?: HostPrompt
}

// What a host's approval card says: what the call does, and what it changes
// (plain text, line breaks kept).
export interface HostPrompt {
  title: string
  detail?: string
}

// An MCP server asking the user for something while its tool runs (MCP
// elicitation, decision 0043): a form to fill in, or a link to open.
export interface Elicitation {
  requestId: string
  server: string // the MCP server, by the name its CLI reports
  message: string
  mode: 'form' | 'url'
  fields: ElicitField[] // a form's, in order
  url?: string // a link's (http or https)
  unreadable?: string // why it can't be shown: it can only be declined
  askedAt: number
  waiting?: boolean // an accepted link, the user finishing on its site: nothing is asked
}

// One thing a form asks for. min and max bound a number's value, a text's
// length, or how many choices are picked.
export interface ElicitField {
  name: string
  title: string
  description?: string
  kind: 'text' | 'number' | 'integer' | 'boolean' | 'choice' | 'choices'
  format?: 'email' | 'uri' | 'date' | 'date-time'
  required: boolean
  default?: ElicitValue
  min?: number
  max?: number
  options?: { value: string; title: string }[]
}

export type ElicitValue = string | number | boolean | string[]

// accept: with the form's values (nothing for a link); decline; cancel: dismissed, nothing chosen.
export type ElicitAnswer = 'accept' | 'decline' | 'cancel'

// allow: this once; safe: and remember it as safe (with a scope); deny.
export type ApprovalDecision = 'allow' | 'safe' | 'deny'

// Search across sessions (the store's full-text index).
export interface SearchQuery {
  text: string
  profiles?: string[] // session types; empty = all
  sessionId?: string // only this session
  bookmarked?: boolean
  since?: number // ms
  until?: number // ms
  limit?: number
}

// One matching page; the snippet marks matches with \x01 … \x02.
export interface SearchHit {
  pageId: string
  sessionId: string
  sessionTitle: string
  profileId: string
  seq: number
  question: string
  field: 'title' | 'question' | 'answer' | 'extra'
  snippet: string
  bookmarked: boolean
  startedAt: number
}

export interface SearchResult {
  hits: SearchHit[]
  terms: string[] // the words searched for
}

// What a dropped or pasted path would attach as, or why it can't be.
export type AttachmentKind = 'image' | 'pdf' | 'text' | 'audio' | 'video' | 'folder' | 'unsupported'
export interface AttachmentInfo {
  path: string
  name: string
  size: number
  kind: AttachmentKind
  mediaType?: string
  reason?: string
  upload?: string // the copy taken as it was attached, sent in its place
}

// What can come with a turn beyond its text and files. context is an
// embedding host's word on what the user has in front of them now
// (decision 0026), told to the model with the turn and hidden in the chat.
export interface SendOptions {
  context?: string
}

// A file to send with a turn: a path the app reads, or pasted image data.
export interface AttachmentRef {
  path?: string
  upload?: string // an upload's id (a remote client's file, sent to the server first)
  name?: string
  mediaType?: string
  data?: string // base64
}

export interface Profile {
  id: string
  label: string
  icon: string
  hue: number // type colour; 0 = the app accent
  folder: 'scratch' | 'pick' | 'repo'
  model: string
  tools: string[] | null
  modifiersOn: string[] | null
  ideLinks: boolean
  artifacts?: boolean // ./artifacts/ is versioned per page and shown in the artifact pane
  isolated?: boolean // reads none of the user's settings; can still share some of their own
  shares?: Share[] // what a new session of this type shares by default
}

export interface Modifier {
  id: string
  label: string
  icon: string
  scope: 'turn' | 'system'
  group?: string
  tone?: '' | 'success' | 'warning' | 'accent' // its colour in its group's toggle, by what it costs
  requiresTools?: string[]
  settings?: Record<string, string>
}

export interface ToolbarItem {
  kind: 'model_picker' | 'modifiers' | 'separator' | 'slash' | 'native'
  label?: string
  icon?: string
  command?: string
  action?: string
}

export interface ModelInfo {
  value: string
  resolved: string
  displayName: string
  description: string
  effortLevels: string[] | null
}

// A slash command the session's CLI takes (core.CommandInfo): its name
// without the slash, what it does, and what it takes after it.
export interface CommandInfo {
  name: string
  description?: string
  hint?: string
}

// A text file in a session's folder (watch.Entry), by its path relative to
// the folder, with slashes; modified is Unix milliseconds.
export interface WatchEntry {
  path: string
  size: number
  modified: number
}

// A watched file as read (watch.File): its text, or why there is none.
export interface WatchFile {
  path: string
  text: string
  size: number
  modified: number
  missing?: boolean // not there (deleted, or not yet written)
  media?: boolean // a picture, sound or video: shown from fileLink
  binary?: boolean
  tooBig?: boolean // over 1 MB
}

export interface Capabilities {
  partialStreaming: boolean
  resume: boolean
  liveModelSwitch: boolean
  interrupt: boolean
  approvals: boolean
  hookApprovals?: boolean // approvals come through UNCLI's hook (decision 0012)
  attachments?: string[] // media types of the files a turn can carry, exactly; text files always go (0.27.0-alpha and before don't say)
  usageReporting: boolean
  thinkingEvents: boolean
  slashPassthrough: boolean
  import?: boolean // saved CLI conversations can be imported
  sharedTools?: boolean // an isolated session can be given the user's MCP servers and connectors
  sharedSkills?: boolean // and their skills
  mcpSignIn?: boolean // its MCP servers can be signed in to, reconnected and signed out from UNCLI
  mcpOwnAuth?: boolean // UNCLI does the signing in itself and keeps the sign-ins, for a CLI that can't (decision 0048)
  elicitation?: boolean // its MCP servers can ask the user for input (decision 0043)
  hostTools?: boolean // its sessions get the MCP servers UNCLI gives them: a profile's, an embedding host's own (MCPServers)
  costLimit?: boolean // a turn can be given a limit on what it spends
  mcpApps?: boolean // its MCP servers' tools can show their results in views (MCP Apps, decision 0044)
}

// One model, chosen by the user, for every quick task (summaries now,
// things like commit messages later).
export interface ModelRef {
  provider: string
  model: string
}

// Smart Bookmark: finished pages of the kinds ticked bookmark themselves
// (internal/smartmark).
export type SmartKind = 'steps' | 'commands' | 'code' | 'tables' | 'explainer' | 'links' | 'plan' | 'howto'

export interface SmartBookmark {
  on: boolean
  kinds: SmartKind[]
}

// Which answers summarise themselves as they finish.
export type AutoSummary = 'off' | 'long' | 'always'

// The phone app's icon for this PC: one of the server's colours, or '' for
// one picked from its name.
export type IconColour = '' | 'blue' | 'red' | 'green' | 'purple' | 'orange' | 'teal' | 'pink' | 'slate'

export interface Preferences {
  quickTaskModel: ModelRef // in a host's UNCLI, no provider: the session's own CLI; no model: its light one
  autoSummary: AutoSummary // which answers summarise themselves as they finish
  unknownCommands?: UnknownCommands // Ask mode and commands UNCLI doesn't recognise (default model)
  neverAllowsWaiting?: boolean // switching to Never also allows what's already waiting (default off)
  decisionModel?: DecisionModel // answers "is this safe?"; the quick-task model unless set
  notifications?: NotifySetting // desktop notifications (default all)
  editor?: string // opens files in sessions that link to an IDE: a preset id, auto or custom
  editorCommand?: string // custom: a template with {file}, {line}, {folder}
  promptCache?: PromptCache // how long a session's conversation stays cached (default auto)
  mcpApps?: boolean // show MCP servers' views of their results (MCP Apps; default on)
  startWithWindows?: boolean // start at sign-in, minimised to the tray (Windows only)
  resumeCutOff?: boolean // carry on, at start, the turns UNCLI's last quit or crash cut off
  updateCheck?: 'auto' | 'off' // look for newer releases by itself (default auto)
  iconColour?: IconColour // the phone app's icon for this PC (default '')
  smartBookmark?: SmartBookmark // bookmark finished pages of these kinds (off by default)
}

// UNCLI's own updates (decision 0025): the newest release found on GitHub,
// and how far an update has got.
export interface UpdateRelease {
  version: string // 0.4.0-alpha
  url: string // its page on GitHub
  published: string
  setup: string
}

export type UpdateState = 'idle' | 'checking' | 'downloading' | 'installing' | 'error'

// An update that didn't work here: the PC put the version before back by
// itself. version is the one that didn't work, if known.
export interface UpdateWentBack {
  version?: string
  why: 'exited' | 'silent' | 'unreachable'
  at: string // ISO time
}

export interface UpdateStatus {
  current: string // this build's version, or "dev"
  dev: boolean // a development build: it never checks
  state: UpdateState
  latest?: UpdateRelease
  available: boolean // latest is newer than this build
  percent?: number // while downloading
  error?: string
  checkedAt?: number // ms
  blocked?: string // why Update now can't work on this PC: the release page is offered instead
  wentBack?: UpdateWentBack // the last update was undone (decision 0053)
}

// How long a session's conversation stays cached after its last message:
// the CLI's choice (an hour on a plan, five minutes on an API key), or fixed.
export type PromptCache = 'auto' | '5m' | '1h'

// An editor UNCLI knows, and whether it is installed.
export interface Editor {
  id: string
  label: string
  command: string // template: {file}, {line}, {folder}
  found: boolean
}

// Which desktop notifications to show: a background session finishing or
// needing approval (all), only approvals, or none.
export type NotifySetting = 'all' | 'approvals' | 'off'

// The app-level decision model (decision record 0006): the quick-task
// model, or a System One server (Kev, Jev) with its address, model and
// pinned version; the threshold says how sure "safe" must be.
export interface DecisionModel {
  provider: 'quick-task' | 'systemone'
  endpoint?: string
  model?: string
  version?: string
  localOnly?: boolean
  threshold?: number // 0.5 to 1; default 0.9
}

// An AI provider: a CLI sessions run on, with the names the interface uses
// for it (providers.yaml), since UNCLI's own text names no CLI.
export interface Provider {
  id: string
  label: string
  name: string // the CLI: in setup and settings
  agent: string // who acts in a session
  account: string // the account it signs in with
  // How its CLI signs in: link (its page gives a code to paste back),
  // device (its page is approved, on any device) or elsewhere (the
  // provider's own app or terminal, whose sign-in the CLI shares).
  signIn?: 'link' | 'elsewhere' | 'device'
  capabilities?: Capabilities
  containers?: ProviderContainers // its CLI can run in containers (decision 0052)
  plugin?: PluginInfo // a provider plugin (decision 0013)
}

// Which containers a provider's CLI runs in, and how it signs in there: with
// a sign-in made for containers (own), by signing in once for all of them
// (once), or that but it also works signed out (optional).
export interface ProviderContainers {
  systems: ContainerSystem[]
  signIn: 'own' | 'once' | 'optional'
}

// A provider plugin: a CLI described by a provider.yaml in UNCLI's config
// folder. It starts disabled; enabling approves this exact manifest (hash).
export interface PluginInfo {
  folder: string
  hash?: string
  enabled: boolean
  changed?: boolean // enabled before, but its manifest changed since
  bypasses: boolean // runs its CLI with the CLI's own permission checks off, UNCLI's hook deciding instead
  hooked: boolean // UNCLI's hook decides its tool calls
  command?: string[] // what it runs for a session, before per-session flags
  sources?: string[] // where its CLI is downloaded from
  error?: string // why it can't be used
}

// The plugin hub (decision 0039): the community repository of provider
// plugins, as UNCLI last read it.
export interface HubListing {
  repo: string // its GitHub page
  plugins: HubPlugin[]
  fetched?: string // when it was last read from the hub (RFC 3339); absent: UNCLI's own copy
  error?: string // why the last refresh failed
}

export type HubStatus = 'tested' | 'untested' | 'broken'

// A plugin in the hub, and how it stands here: '' not installed, 'same' as
// the hub has it, 'update' the hub has a newer one, 'edited' changed here
// since, 'local' a plugin of the same id that didn't come from the hub.
export interface HubPlugin {
  id: string
  name: string
  description: string
  homepage?: string
  maintainers?: string[]
  status: HubStatus
  works: number // reports that it worked, as its manifest is now
  broken: number // and that it didn't
  cliVersion: string
  protocol: string
  install: 'download' | 'archive' | 'npm'
  fits: boolean // it has a build for this computer
  installed: '' | 'same' | 'update' | 'edited' | 'local'
}

// What the user picked last time in the new-session dialog: the type, and
// per type the model and folder.
export interface NewSessionChoices {
  profileId?: string
  models: Record<string, string>
  folders: Record<string, string>
  containers?: Record<string, string> // where each profile last ran: a container id, or "" for this machine
  providers?: Record<string, string> // the AI provider each profile last ran on
  shares?: Record<string, Share[]> // what each isolated profile's last session shared
}

// A new session's extras: an embedding host's word on what it's for (a
// card, say), which the host's own UNCLI gives back to it (decision 0027).
export interface CreateOptions {
  meta?: string
  title?: string // its name from the start; the first question doesn't rename it
  folders?: SessionFolder[] // more folders for a session in a container
  worktree?: string // a branch: work in a git worktree of the folder's repository on it
  ownCopy?: boolean // in a container: a copy of it made for this session alone
}

export interface CreatedSession {
  session: SessionView
  lastNewSession: NewSessionChoices
}

export interface Bootstrap {
  profiles: Profile[]
  modifiers: Modifier[]
  toolbar: ToolbarItem[]
  sessions: SessionView[]
  models: ModelInfo[] | null
  capabilities: Capabilities
  platform: string
  lastNewSession: NewSessionChoices
  preferences: Preferences
  providers: Provider[]
  editors?: Editor[]
  elevated?: boolean // UNCLI runs with administrator rights, which it never needs
  computerName?: string // what an embedding host calls the computer its CLIs are on
}

export interface CLIStatus {
  provider?: string // whose CLI this is
  installed: boolean
  updating?: boolean // not installed because the version an update pinned is being downloaded
  version: string
  pinned: string
  custom: boolean
  loggedIn: boolean
  email?: string
  subscription?: string
  error?: string
  models?: ModelInfo[] // for CLIs whose sign-in check lists the account's models
}

// Starting a sign-in gives a link (already opened in the app's own window),
// or says the CLI signed in by itself. approve: the page is approved, with
// nothing to paste back; code is what it shows to compare, if anything.
export interface SignInStart {
  url?: string
  code?: string
  approve?: boolean
  signedIn: boolean
  status: CLIStatus
}

// How a sign-in is getting on: waiting for the user, or ended, with what
// went wrong if it did.
export interface SignInState {
  waiting: boolean
  error?: string
  status: CLIStatus
}

// What a sign-in's terminal drew since it was last read (decision 0056).
export interface TerminalOutput {
  data: string // base64: text and escape codes, as drawn
  next: number // where the next read starts
  reset: boolean // some was dropped: draw afresh from data
  ended: boolean
}

// A file or folder dropped onto the window.
export interface DroppedPath {
  path: string
  isDir: boolean
  dir: string // the folder itself, or the file's folder
}

export interface Progress {
  provider?: string // whose CLI is downloading
  done: number
  total: number
}

export interface UsageWindow {
  utilization: number
  resetsAt: number
}

// The usage dashboard: what pages recorded, summed over a period.
export interface UsageQuery {
  since?: number // ms; absent = from the start
  until?: number
}
export interface UsageTotals {
  turns: number
  input: number
  output: number
  cacheRead: number
  cacheWrite: number
  costUsd: number
  durationMs: number
}
// One group: a day ("2026-10-06", local), a model, a session type or a session (label: its title).
export interface UsageRow extends UsageTotals {
  key: string
  label?: string
}
export interface UsageReport {
  totals: UsageTotals
  byDay: UsageRow[] // oldest first; days without turns left out
  byModel: UsageRow[]
  byProfile: UsageRow[]
  bySession: UsageRow[] // costliest first, at most 10
  sessions: number
  quickTasks: number
  quickTaskCostUsd: number
  first?: number
}

export interface UsageLimit {
  status: string
  windows: Record<string, UsageWindow>
}

export type EventKind =
  | 'session_ready'
  | 'commands' // the slash commands the CLI takes changed (Backend.commands)
  | 'account'
  | 'turn_started'
  | 'thinking'
  | 'text_delta'
  | 'text_block'
  | 'tool_started'
  | 'tool_finished'
  | 'file_touched'
  | 'approval_asked'
  | 'background_tasks'
  | 'notice'
  | 'usage_limit'
  | 'turn_result'
  | 'error'
  | 'exited'
  | 'unknown'

export interface UEvent {
  kind: EventKind
  turnSeq: number
  at: string
  data?: unknown
}

export interface SessionEventMsg {
  sessionId: string
  event: UEvent
}

export interface TextDelta {
  index: number
  text: string
}

export interface ThinkingData {
  estimatedTokens?: number
}

// A server this PC is paired with (decision 0031), and its connection.
// key (host and port) is how its sessions' ids name it.
export interface PeerState {
  key: string
  url: string
  name: string
  device: string // this PC's device id there
  state: 'connecting' | 'online' | 'offline' | 'unpaired'
  error?: string
  lastOnline?: string
  app?: string // its UNCLI version
  protocol?: number
}

export interface Handlers {
  sessionEvent(msg: SessionEventMsg): void
  sessionChanged(v: SessionView): void
  sessionDeleted?(id: string): void // here or on another device
  pageChanged(p: Page): void
  cliProgress(p: Progress): void
  cliStatus(s: CLIStatus): void
  providerStatus?(s: CLIStatus): void // any provider's, its provider field says which
  providersChanged?(p: Provider[]): void // a plugin added, removed, enabled or disabled, here or on another device
  containersChanged?(c: ContainersInfo): void
  preferencesChanged?(p: Preferences): void // saved, here or on another device
  notifyOpen?(sessionId: string): void // the user clicked a notification ("" for the tray icon)
  remoteStatus?(s: RemoteStatus): void // Remote access changed state (the server's window only)
  // A remote client's connection to its server (decision 0021): resync
  // means events were missed that the server no longer holds, so state
  // must be fetched afresh; connection says whether it's connected.
  resync?(): void
  connection?(c: Connection): void
  pairRequest?(r: PairRequest): void // a device waits for "Allow <name>?" (the server's window, or the phone that showed the code)
  pairAnswered?(id: string): void // that request was answered, here or there
  devicesChanged?(d: PairedDevice[]): void // paired devices changed
  updateStatus?(s: UpdateStatus): void // an update check or install moved on
  peersChanged?(p: PeerState[]): void // the servers this PC is paired with, or their connections, changed
}

// Pairing a device (decision 0022): a one-use code that lasts a few
// minutes, as a link and a QR code; the device asks, the window allows.
export interface Pairing {
  code: string
  url: string // https://<machine>.<tailnet>.ts.net:<port>/m/#pair=<code>
  qr: string // the link as a PNG data URL
  expires: string
}
// PairRequest: name is what the device calls itself; where it calls from
// is what Tailscale says (machine, user), this PC (local), or unknown.
export interface PairRequest {
  id: string
  name: string
  machine?: string
  user?: string
  local?: boolean
  expires: string
  by?: string // the paired device that showed the code; absent: the PC did
}
export interface PairedDevice {
  id: string
  name: string
  paired: string
  lastSeen: string
  approvedBy?: string // the paired device that let it in, and its name; absent: the PC did
  approvedName?: string
  this?: boolean // it's the device asking (only in pairedDevices' answer)
}

// Unlocking a paired device with its screen lock, before a change to who
// can reach the PC (decision 0057): the server's challenge, and what the
// browser's WebAuthn made of it (each part base64url).
export interface UnlockAsk {
  challenge: string
  host: string
  credential: string // '' the first time: a new one is set up
  device: string
  name: string
}
export interface UnlockAnswer {
  credential: string
  clientData: string
  authData: string
  signature?: string
  key?: string
}
export interface Unlocking {
  start(): Promise<UnlockAsk>
  finish(a: UnlockAnswer): Promise<void>
}

// Push on a remote client (decision 0021): its browser's subscription, as
// PushSubscription.toJSON() gives it, and what this device is told.
export interface PushSubscriptionInfo {
  endpoint: string
  keys: { p256dh: string; auth: string }
}
export interface PushState {
  subscribed: boolean
  setting: NotifySetting
  lastFail?: string
}

// A remote client's link to its server: connecting, online, or offline
// since a time, with when it was last online and why it isn't.
export interface Connection {
  state: 'connecting' | 'online' | 'offline'
  lastOnline: number | null // ms
  error?: string
}

// A file sent to the server to attach (a remote client's photo): its id
// and what it would attach as.
export interface Upload extends AttachmentInfo {
  id: string
}

// A folder on the server and its subfolders, for picking a session's
// folder from a remote client. Path '' is the top (home and drives).
export interface FolderListing {
  path: string
  parent: string
  folders: { name: string; path: string; template?: boolean }[] // template: a folder template (Backend.folderTemplate)
}

// A folder template (Folder Templates 2.0): what applying it asks for, and
// the folder it makes its copy in.
export interface FolderTemplate {
  name: string
  description: string
  target: string
  params: TemplateParam[]
}
export interface TemplateParam {
  name: string
  prompt: string
  placeholder: string
  default: string
}

// Remote access (decision 0021): off, on at the machine's tailnet address,
// on this PC only (reason says why not the tailnet), or not listening.
export type RemoteState = 'off' | 'on' | 'loopback' | 'error'
export type RemoteReason = 'no-tailscale' | 'stopped' | 'https-off' | 'cert-failed' | 'listen'
export interface RemoteStatus {
  enabled: boolean
  port: number
  state: RemoteState
  url?: string // https://<machine>.<tailnet>.ts.net:<port>
  loopback?: string // http://127.0.0.1:<port>
  reason?: RemoteReason
  detail?: string
  certExpires?: string
}

// Backend is everything the UI can ask of UNCLI. The Wails bridge
// implements it in the app; a mock implements it in a plain browser.
export interface Backend {
  readonly kind: 'wails' | 'mock' | 'http'
  // canSetUp: an HTTP backend that may install the CLIs and sign in to
  // them (a paired phone's, decision 0054; a host's own UNCLI's, 0027).
  readonly canSetUp?: boolean
  subscribe(h: Handlers): () => void
  bootstrap(): Promise<Bootstrap>
  cliStatus(fresh: boolean): Promise<CLIStatus>
  installCLI(): Promise<CLIStatus>
  // Signing any provider's CLI in, by its id (its signIn is link or device).
  signIn(id: string): Promise<SignInStart>
  submitLoginCode(id: string, code: string): Promise<CLIStatus>
  signInProgress(id: string): Promise<SignInState>
  cancelSignIn(id: string): Promise<void>
  setCLIVersion(version: string): Promise<CLIStatus>
  cliChannels(): Promise<Record<string, string>>
  // Any provider's CLI, by its id: status (with the account's models, for
  // CLIs that list them), install, version and release channels.
  providerStatus(id: string, fresh: boolean): Promise<CLIStatus>
  installProvider(id: string): Promise<CLIStatus>
  setProviderVersion(id: string, version: string): Promise<CLIStatus>
  providerChannels(id: string): Promise<Record<string, string>>
  enablePlugin(id: string, hash: string): Promise<void> // as its manifest is now
  signInTerminal(id: string): Promise<void> // opens a CLI that signs in elsewhere in a terminal window; its status follows by itself
  // The same sign-in in a terminal drawn in the page (decision 0056), by the
  // key the first returns; reading waits a while for something new.
  startSignInTerminal(id: string, cols: number, rows: number): Promise<string>
  readSignInTerminal(key: string, from: number): Promise<TerminalOutput>
  writeSignInTerminal(key: string, text: string): Promise<void>
  resizeSignInTerminal(key: string, cols: number, rows: number): Promise<void>
  closeSignInTerminal(key: string): Promise<void>
  revealCLI(id: string): Promise<void> // shows a provider's CLI binary in its folder
  disablePlugin(id: string): Promise<void>
  // Plugins: read the plugins folder again (one added by hand), the hub's
  // list (refresh: read it from the hub afresh), install or update one from
  // it (disabled until enabled), remove one, and the hub's forms filled in
  // for sharing a plugin and reporting how it went.
  reloadPlugins(): Promise<Provider[]>
  pluginHub(refresh: boolean): Promise<HubListing>
  installHubPlugin(id: string): Promise<Provider[]>
  removePlugin(id: string): Promise<Provider[]>
  pluginShareURL(id: string): Promise<string>
  pluginReportURL(id: string, works: boolean): Promise<string>
  pickFolder(title: string): Promise<string>
  // container: a container profile id, "" for this machine; provider: an AI provider's id, "" for the first
  // shares: what it has of the user's own; null for its type's defaults.
  // opts: a host's meta, a title, more folders (CreateSessionWith); left
  // out for a plain create.
  createSession(profileId: string, workdir: string, model: string, container: string, provider: string, shares: Share[] | null, opts?: CreateOptions): Promise<CreatedSession>
  setShares(sessionId: string, shares: Share[]): Promise<SessionView> // from the next turn
  pages(sessionId: string): Promise<Page[]>
  // opts: what comes with the turn beyond its text and files.
  send(sessionId: string, text: string, attachments?: AttachmentRef[], opts?: SendOptions): Promise<void>
  // queue sends a message when the session's answer ends (now if it isn't
  // answering); queued again, the messages go as one. unqueue takes it back
  // to edit; sendQueued sends one held after a turn that didn't finish.
  queue(sessionId: string, text: string, attachments?: AttachmentRef[], opts?: SendOptions): Promise<void>
  unqueue(sessionId: string): Promise<Unqueued>
  sendQueued(sessionId: string): Promise<void>
  interrupt(sessionId: string): Promise<void>
  restart(sessionId: string): Promise<SessionView> // stops its CLI and starts it again on the conversation
  setModel(sessionId: string, model: string): Promise<void>
  toggleModifier(sessionId: string, modifierId: string, on: boolean): Promise<SessionView>
  rename(sessionId: string, title: string): Promise<SessionView>
  setSortOrder(sessionId: string, order: number): Promise<SessionView>
  describePaths(paths: string[]): Promise<DroppedPath[]>
  describeAttachments(paths: string[]): Promise<AttachmentInfo[]>
  search(q: SearchQuery): Promise<SearchResult>
  answerApproval(sessionId: string, requestId: string, decision: ApprovalDecision, scope?: Scope): Promise<void>
  // A question (allow, with answers by question) or a plan (allow; or deny with a note on what to change).
  answerAsk(sessionId: string, requestId: string, allow: boolean, answers: Record<string, string> | null, note: string): Promise<void>
  // An MCP server's request: accept (a form's values by field; null for a link), decline or cancel.
  answerElicitation(sessionId: string, requestId: string, answer: ElicitAnswer, content: Record<string, ElicitValue> | null): Promise<void>
  // MCP Apps (decision 0044): read a view's ui:// resource, call a tool of
  // the view's own server for it (by its name there; decided as the
  // model's call would be), and keep what it wants the model to know with
  // the next turn (key: the tool call's id; empty text forgets it).
  readView(sessionId: string, server: string, uri: string): Promise<ReadResourceResult>
  callViewTool(sessionId: string, server: string, tool: string, args: Record<string, unknown>): Promise<CallToolResult>
  setViewContext(sessionId: string, key: string, server: string, text: string): Promise<void>
  // viewFrame is the page a view runs in when the app's own page can't run
  // its scripts in a frame it builds (a paired device's, under its policy):
  // MCP Apps' sandbox proxy, under the policy the server's domains allow.
  // Empty: the frame is built in the page (srcdoc).
  viewFrame(sessionId: string, csp: ViewResourceMeta['csp']): Promise<string>
  commands(sessionId: string): Promise<CommandInfo[]> // the slash commands its CLI takes (none for a CLI that takes none)
  mcpSignIn(sessionId: string, server: string): Promise<MCPSignInStart> // starts its CLI if need be; open the link
  mcpCallback(sessionId: string, server: string, url: string): Promise<void> // the address the browser ended up on, pasted
  mcpReconnect(sessionId: string, server: string): Promise<void>
  // mcpToggle turns one of a session's MCP servers off (its status becomes
  // disabled, which needs nothing from the user) or on again.
  mcpToggle(sessionId: string, server: string, enabled: boolean): Promise<void>
  mcpSignOut(sessionId: string, server: string): Promise<void>
  mcpCancel(sessionId: string, server: string): Promise<void> // stop waiting for a sign-in
  setUnattended(sessionId: string, on: boolean): Promise<SessionView>
  setMode(sessionId: string, mode: SessionMode): Promise<SessionView>
  safeList(sessionId: string): Promise<SafeEntry[]>
  setSafeEntry(sessionId: string, entry: SafeEntry, scope: Scope): Promise<SafeEntry[]>
  deleteSafeEntry(sessionId: string, entry: SafeEntry): Promise<SafeEntry[]>
  moveSafeEntry(sessionId: string, entry: SafeEntry, scope: Scope): Promise<SafeEntry[]>
  setSafeLabel(sessionId: string, entry: SafeEntry, label: string): Promise<SafeEntry[]> // empty clears it
  markSafe(sessionId: string, requestId: string, on: boolean, scope: Scope): Promise<void> // the "This is safe" toggle on a card
  teach(sessionId: string, classes: SafeClass[], verdict: Verdict, scope: Scope): Promise<void>
  previewClasses(sessionId: string, command: string): Promise<ClassPreview[]>
  knownTools(sessionId: string): Promise<string[]>
  explainCommand(sessionId: string, command: string): Promise<Explanation>
  sessionAllowlist(sessionId: string): Promise<string[]>
  remove(sessionId: string, opts?: DeleteOptions): Promise<void>
  setBookmark(sessionId: string, pageId: string, on: boolean): Promise<Page>
  setPinned(sessionId: string, pageId: string, on: boolean): Promise<Page>
  pinned(): Promise<PinnedPage[]> // pinned pages of every session, newest first
  archive(sessionId: string, on: boolean): Promise<SessionView> // archive (stops its CLI) or restore
  focus(sessionId: string): Promise<void>
  setPreferences(p: Preferences): Promise<Preferences>
  setSmartBookmark(s: SmartBookmark): Promise<Preferences>
  setDecisionKey(key: string): Promise<void> // the decision model's API key; never read back
  hasDecisionKey(): Promise<boolean>
  testDecisionModel(): Promise<DecisionTest> // a sample question to the decision model
  testNotification(): Promise<void> // shows a sample desktop notification
  // Remote access: only the server's own window can see or change it.
  remoteStatus(): Promise<RemoteStatus>
  setRemoteAccess(on: boolean, port: number): Promise<RemoteStatus>
  startPairing(): Promise<Pairing>
  cancelPairing(): Promise<void>
  answerPairing(id: string, allow: boolean): Promise<void>
  pairedDevices(): Promise<PairedDevice[]>
  // approved: the devices it let in too.
  revokeDevice(id: string, approved?: boolean): Promise<void>
  unpair?(): Promise<void> // a remote client leaves the server's list; it's shut out at once
  // Remote servers (decision 0031): other UNCLIs the PC is paired with,
  // whose sessions its window shows. Pairing waits for Allow on the server.
  remoteServers(): Promise<PeerState[]>
  addRemoteServer(link: string, name: string): Promise<PeerState>
  cancelAddRemoteServer(): Promise<void>
  removeRemoteServer(key: string): Promise<void>
  thisPCName(): Promise<string>
  // peer is a paired server's own backend, its session ids qualified with
  // its key (identity.ts): New session there, its providers and folders.
  peer(key: string): Backend
  // For remote clients: the server's folders (any backend), files sent to
  // the server to attach (http only), and links that open an artifact, an
  // upload (http only) or a session's file, in the browser or in the page
  // (the desktop window's own open only in the window).
  listFolder(path: string): Promise<FolderListing>
  makeFolder(parent: string, name: string): Promise<string> // the new folder's path
  folderTemplate(path: string): Promise<FolderTemplate>
  applyFolderTemplate(path: string, values: Record<string, string>): Promise<string> // the folder it made
  gitRepo(folder: string): Promise<GitRepo> // for New session's worktree option
  upload(file: Blob, name: string): Promise<Upload>
  artifactLink(sessionId: string, ref: ArtifactRef): Promise<string>
  uploadLink(id: string): Promise<string>
  // A file in a session's folders, or one its pages list (a full path, or
  // relative to its folder).
  fileLink(sessionId: string, path: string): Promise<string>
  // This device's push notifications (http only).
  pushKey(): Promise<string>
  pushState(): Promise<PushState>
  pushSubscribe(sub: PushSubscriptionInfo): Promise<void>
  pushUnsubscribe(): Promise<void>
  setPushNotifications(setting: NotifySetting): Promise<void>
  testPush(): Promise<void>
  summarisePage(sessionId: string, pageId: string, blocks: string[]): Promise<Page>
  pageChanges(sessionId: string, pageId: string): Promise<FileChange[]> // what its turn changed, per tool call, for the walkthrough
  explainPage(sessionId: string, pageId: string, o: ExplainOptions): Promise<Page> // a model explains its changes, in a call of its own; stored on the page
  explainSize(sessionId: string, pageId: string, o: ExplainOptions): Promise<number> // roughly how many tokens that would send
  usage(): Promise<UsageLimit | null>
  // UNCLI's own updates (decision 0025). installUpdate resolves once the
  // installer has it; UNCLI quits a few seconds later and comes back.
  updateStatus(): Promise<UpdateStatus>
  checkForUpdates(): Promise<UpdateStatus>
  installUpdate(): Promise<UpdateStatus>
  usageReport(q: UsageQuery): Promise<UsageReport>
  containers(): Promise<ContainersInfo> // WSL, the sign-in and each container profile (decision 0011)
  installWSL(): Promise<void> // one administrator prompt; Windows restarts before WSL works
  stopContainers(): Promise<void> // stops UNCLI's own containers only (never wsl --shutdown: WSL is shared)
  buildContainer(id: string): Promise<void> // progress arrives as containersChanged
  removeContainer(id: string): Promise<void>
  saveContainer(p: ContainerProfile): Promise<void> // into the user's containers.yaml; a built-in's id replaces it
  suggestedContainers(folder: string): Promise<Suggestions> // what the folder's repository suggests in .uncli (desktop only)
  importContainer(p: ContainerProfile, repo: string, suggestion: string): Promise<void> // imported or synced, as the user left it
  removeContainerConfig(id: string): Promise<void> // a built-in: back to UNCLI's; the user's own: deleted with its container
  startContainerSignIn(): Promise<string> // the link to approve
  finishContainerSignIn(code: string): Promise<void>
  cancelContainerSignIn(): Promise<void>
  signOutContainers(): Promise<void>
  signOutGuests(id: string): Promise<void> // a provider that signs in once for all containers
  startContainerAccountSignIn(): Promise<string> // the full account sign-in: the link to approve
  finishContainerAccountSignIn(code: string): Promise<void>
  cancelContainerAccountSignIn(): Promise<void>
  signOutContainerAccount(): Promise<void>
  theme(): Promise<ThemeFileInfo> // the user's theme.yaml, if there is one (decision 0010)
  openFolder(path: string): Promise<void>
  openFile(sessionId: string, path: string, line: number): Promise<void> // editor at line (IDE-linked sessions) or default app (documents)
  openPath(sessionId: string, path: string, line: number): Promise<void> // a link in an answer: a file as openFile, a folder shown
  revealFile(path: string): Promise<void> // shows it in its folder
  watchFiles(sessionId: string, query: string): Promise<WatchEntry[]> // its folder's files matching query (build output only for a search), newest first (50 at most)
  watchRead(sessionId: string, path: string, since: number): Promise<WatchFile | null> // null: unchanged since modified (-1: it was missing)
  editors(): Promise<Editor[]>
  transcripts(): Promise<TranscriptEntry[]> // conversations the CLI saved, newest first
  importTranscript(id: string, profileId: string): Promise<ImportedSession> // empty profile: guessed
  artifactFiles(sessionId: string): Promise<ArtifactFile[]> // what is in the artifacts folder now
  readArtifact(sessionId: string, ref: ArtifactRef): Promise<ArtifactContent>
  artifactPath(sessionId: string, path: string): Promise<string> // where it is on disk now
  openURL(url: string): Promise<void>
  copyText(text: string): Promise<void>
  clipboardFiles(): Promise<string[]> // full paths of files copied in the file manager; [] if none
}

// What the decision model said about a sample command.
export interface DecisionTest {
  decider: string // which one answered, with its model and version
  calibrated: boolean // its probabilities can be trusted
  command: string
  level: 'looks' | 'routine' | 'risky'
  risk?: Risk
  confidence: number // of the level
  verdict: 'looks' | 'routine' | 'risky' // what UNCLI makes of it (risky when not sure enough)
  reason?: string
  millis: number
}

// The user's theme.yaml: values for the public --uncli-* tokens by scheme.
export interface ThemeFileInfo {
  path: string
  found: boolean
  light?: Record<string, string> | null
  dark?: Record<string, string> | null
}

// Containers: WSL distros UNCLI builds from container profiles (decision 0011).
export interface WSLStatus {
  installed: boolean
  version?: string
  kernel?: string
  distros: string[] // UNCLI's own (uncli-*)
  unresponsive?: boolean // wsl.exe didn't answer in time: WSL's service is stuck
}

export type ContainerStep = 'download' | 'remove' | 'import' | 'packages' | 'setup' | 'lockdown' | 'snapshot'

// A container as containers.yaml defines it; the editor saves one.
export interface ContainerProfile {
  id: string
  label: string
  description?: string
  base: string
  packages: string[]
  setup: string[] // shell steps run as root, in order, after the packages
  brain?: 'shared' | 'sandboxed' | '' // shared: the user's memories, skills, agents, commands, CLAUDE.md, git name
  mcp?: 'shared' | 'none' | '' // shared: the user's MCP servers that can run on Linux
  connectors?: 'shared' | 'none' | '' // shared: the user's claude.ai connectors, with the full account sign-in
  secrets?: 'shared' | 'none' | '' // shared: %USERPROFILE%\.secrets, read-only at ~/.secrets
  network?: 'internet' | 'full' | '' // internet: this PC and the local network are refused (decision 0042)
  folders?: ContainerFolder[] // more Windows folders it mounts, at /home/uncli/<name>
  // Paths in a session's folder (node_modules) it keeps on its own disk,
  // which Windows never sees (decision 0032); they stay inside it.
  local?: string[]
  from?: ContainerSource // the project container it was imported from (decision 0028); only importing sets it
}

export interface ContainerSource {
  repo: string // the repository's root folder
  id: string // the container's id there
  imported: string // when it was last imported or synced (RFC 3339)
  sum: string // fingerprints the suggestion as it was then
  device?: string // the paired device it was imported or last synced from (decision 0033)
}

// The containers a session folder's repository suggests in .uncli
// (decision 0028), each against the user's own.
export interface Suggestions {
  repo?: string // the repository's root; absent when the folder has no .uncli
  name?: string // its folder's name
  problem?: 'both' | 'unreadable' | 'version' // the file as a whole
  detail?: string // unreadable: the parser's words; version: the one it gave
  containers: SuggestedContainer[]
}

export interface SuggestedContainer {
  profile: ContainerProfile
  // new: none of the user's came from it; imported: the user's is the same;
  // differs; unusable: problem says why.
  status: 'new' | 'imported' | 'differs' | 'unusable'
  yours?: string // the user's container that came from it
  by?: 'project' | 'you' // differs: who changed it
  changed?: string // differs: when the project's file last changed (RFC 3339)
  problem?: 'base' | 'invalid'
  detail?: string
  reaches: Array<'brain' | 'mcp' | 'connectors' | 'secrets' | 'folders'> // what of the user's it shares
  steps: StepRisks[] // its setup steps UNCLI's risk rules flag
}

export interface StepRisks {
  step: string
  why: string[] // publishes, remote, secrets, runs-code, cloud, mounts, unreadable…
}

// A Windows folder a container mounts (decision 0017). source may start
// with %USERPROFILE%, %APPDATA% or %LOCALAPPDATA%.
export interface ContainerFolder {
  source: string
  name: string
  access?: 'ro' | 'rw' | '' // read-only unless rw
}

// The kind of Linux a base is: which package names it takes.
export type ContainerSystem = 'ubuntu' | 'alpine'

export interface ContainerBase {
  id: string
  label: string
  system: ContainerSystem
}

export interface ContainerInfo extends ContainerProfile {
  baseLabel: string
  system: ContainerSystem
  builtin: boolean // ships with UNCLI
  edited: boolean // the user's containers.yaml has their own version
  built: boolean
  step?: ContainerStep // being built
  percent?: number // download: how much is done
  error?: string // the last build failed
  // What differs from how a built container was built; a rebuild updates it.
  changes?: Array<'packages' | 'base' | 'steps' | 'setup' | 'unknown'>
  missing?: string[] // folders it would mount that aren't there; its sessions start without them
  copies?: number // sessions with a copy of it to themselves
  copyBytes?: number // the disk those copies take
}

export interface ContainersInfo {
  wsl: WSLStatus
  signedIn: boolean
  accountSignedIn?: boolean // the full account sign-in, for containers that share connectors
  signIns?: Record<string, boolean> // the other providers signed in for containers, by id; absent from an older server
  containers: ContainerInfo[]
  bases: ContainerBase[] // what a container can be built on
  error?: string // containers.yaml couldn't be read
}
