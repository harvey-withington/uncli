// Package store keeps UNCLI's app state in SQLite: sessions, pages,
// bookmarks, usage and the raw event log. The CLI's own transcript remains
// the source of truth for conversation content.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS sessions (
  id            TEXT PRIMARY KEY,
  title         TEXT,
  adapter       TEXT NOT NULL,
  runtime       TEXT NOT NULL,
  runtime_ref   TEXT,
  profile_id    TEXT NOT NULL,
  workdir       TEXT NOT NULL,
  provider_sid  TEXT,
  cli_version   TEXT,
  model         TEXT NOT NULL,
  modifiers     TEXT NOT NULL DEFAULT '[]',
  sort_order    REAL,
  archived      INTEGER DEFAULT 0,
  mode          TEXT,              -- when to prompt: always | unsafe | never (NULL = unsafe)
  shares        TEXT,              -- JSON list of what it shares of the user's own (NULL = its type's)
  folders       TEXT,              -- JSON list of more folders it sees beside its own (NULL = none)
  worktree      TEXT,              -- JSON: the repository and branch its folder is a git worktree of (NULL = not one)
  own_copy      INTEGER DEFAULT 0, -- it runs in a copy of its container made for it alone
  meta          TEXT,              -- an embedding host's own word on what it's for (NULL = none)
  created_at    INTEGER, updated_at INTEGER
);

CREATE TABLE IF NOT EXISTS pages (
  id            TEXT PRIMARY KEY,
  session_id    TEXT REFERENCES sessions(id),
  seq           INTEGER NOT NULL,
  question      TEXT NOT NULL,
  directives    TEXT,
  model         TEXT NOT NULL,
  modifiers     TEXT NOT NULL,
  answer_md     TEXT,
  trace         TEXT,
  touched_files TEXT,
  artifacts     TEXT,
  status        TEXT,
  bookmarked    INTEGER DEFAULT 0,
  pinned        INTEGER DEFAULT 0,
  input_tokens  INTEGER, output_tokens INTEGER,
  cache_read    INTEGER, cache_write INTEGER,
  cost_usd      REAL, duration_ms INTEGER,
  started_at    INTEGER, finished_at INTEGER,
  UNIQUE(session_id, seq)
);

CREATE TABLE IF NOT EXISTS events (
  session_id TEXT, page_seq INTEGER, n INTEGER,
  kind TEXT, at INTEGER, data TEXT, raw TEXT,
  PRIMARY KEY (session_id, page_seq, n)
);

CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT);

-- The user's safe list: corrections to what UNCLI counts as safe. Each
-- entry is a command class (words and risk flags) or a tool, with a
-- verdict (safe, unsafe, blocked), for one project ('' = all projects).
CREATE TABLE IF NOT EXISTS safe_list (
  scope      TEXT NOT NULL,            -- '' or the project key (projectKey)
  folder     TEXT NOT NULL DEFAULT '', -- the project folder as the user knows it
  kind       TEXT NOT NULL,            -- command | tool
  words      TEXT NOT NULL,            -- "npm run test", a git class "git:local", or a tool name
  flags      TEXT NOT NULL DEFAULT '', -- risk flags, sorted, space separated
  verdict    TEXT NOT NULL,            -- safe | unsafe | blocked
  label      TEXT NOT NULL DEFAULT '', -- the user's own name for it
  created_at INTEGER,
  PRIMARY KEY (scope, kind, words, flags)
);

-- What the quick-task model said about commands UNCLI didn't recognise,
-- so each (command class, where one can be told) is judged once.
CREATE TABLE IF NOT EXISTS risk_judgements (
  key        TEXT PRIMARY KEY,
  level      TEXT NOT NULL,
  risk       TEXT,
  note       TEXT,
  model      TEXT,
  decider    TEXT,               -- which decision model said it (core.DeciderInfo.Key)
  confidence REAL,               -- how sure, of the level
  created_at INTEGER
);
`

// migrate adds columns introduced after the first schema.
func migrate(db *sql.DB) error {
	has := func(table, col string) bool {
		rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
		if err != nil {
			return false
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if rows.Scan(&n) == nil && n == col {
				return true
			}
		}
		return false
	}
	for _, c := range []struct{ table, col, def string }{
		{"pages", "outline", "TEXT"}, {"pages", "attachments", "TEXT"}, {"pages", "origin", "TEXT"}, {"pages", "head_move", "TEXT"}, {"pages", "explanation", "TEXT"}, {"pages", "bookmark_reason", "TEXT"},
		{"sessions", "mode", "TEXT"}, {"sessions", "shares", "TEXT"}, {"sessions", "folders", "TEXT"}, {"sessions", "worktree", "TEXT"}, {"sessions", "own_copy", "INTEGER DEFAULT 0"}, {"sessions", "meta", "TEXT"},
		{"risk_judgements", "decider", "TEXT"}, {"risk_judgements", "confidence", "REAL"},
		{"safe_list", "label", "TEXT NOT NULL DEFAULT ''"},
	} {
		if !has(c.table, c.col) {
			if _, err := db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.col + " " + c.def); err != nil {
				return err
			}
		}
	}
	// Session modes before "when to prompt": Read-only, Ask and Full.
	for old, level := range map[string]string{"readonly": "always", "ask": "unsafe", "full": "never"} {
		if _, err := db.Exec("UPDATE sessions SET mode=? WHERE mode=?", level, old); err != nil {
			return err
		}
	}
	// MCP status replies carried each server's config, request headers
	// (tokens) included, and were logged every second while watched; they
	// aren't logged any more (session.unlogged), and old ones go.
	if err := dropLoggedMCPStatus(db); err != nil {
		return err
	}
	return migrateSafeList(db)
}

type Store struct {
	db *sql.DB
	// indexMu: one page is put in the search index at a time, from reading
	// it to writing it, or an older text could land after a newer one.
	indexMu sync.Mutex
	// EventCap is the most raw events kept per session; oldest pages go first.
	EventCap int
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; keeps SQLite simple and safe
	if _, err := db.Exec(schema + changesSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if err := setupSearch(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, EventCap: 20000}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type Session struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Adapter     string   `json:"adapter"`
	Runtime     string   `json:"runtime"`
	RuntimeRef  string   `json:"runtimeRef,omitempty"` // which place of that runtime: a container profile id
	ProfileID   string   `json:"profileId"`
	Workdir     string   `json:"workdir"`
	ProviderSID string   `json:"providerSid"`
	CLIVersion  string   `json:"cliVersion"`
	Model       string   `json:"model"`
	Modifiers   []string `json:"modifiers"`
	SortOrder   float64  `json:"sortOrder"`
	Archived    bool     `json:"archived"`
	// Mode is when Claude stops to prompt the user: always (anything but
	// reading), unsafe (only what's unsafe; empty means this) or never.
	Mode string `json:"mode"`
	// ShareChoice is what an isolated session shares of the user's own
	// (profile.ShareTools, ShareSkills); nil: what its type does.
	ShareChoice []string `json:"-"`
	// Folders are more folders the session sees beside its own, chosen when
	// it was created, where it runs somewhere that sees only what it's given
	// (a container).
	Folders []Folder `json:"folders"`
	// Worktree: the session's folder is a git worktree UNCLI made for it.
	Worktree *Worktree `json:"worktree,omitempty"`
	// OwnCopy: it runs in a copy of its container (RuntimeRef) made for it
	// alone, kept until it's archived (decision 0037).
	OwnCopy bool `json:"ownCopy,omitempty"`
	// Meta is an embedding host's own word on what the session is for (a
	// card's id, say); set once, as it's made.
	Meta      string `json:"meta,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

// Worktree is the repository a session's folder is a git worktree of, and
// the branch it was made on.
type Worktree struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
}

// worktreeCol stores a session's worktree: NULL for none.
func worktreeCol(w *Worktree) any {
	if w == nil {
		return nil
	}
	b, _ := json.Marshal(w)
	return string(b)
}

// Folder is a folder a session sees beside its own.
type Folder struct {
	Path   string `json:"path"`
	Access string `json:"access"` // ro or rw
}

// foldersCol stores a session's folders: NULL for none.
func foldersCol(v []Folder) any {
	if len(v) == 0 {
		return nil
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func now() int64 { return time.Now().UnixMilli() }

func jsonList(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// sharesCol stores a session's share choice: NULL for none made.
func sharesCol(v []string) any {
	if v == nil {
		return nil
	}
	return jsonList(v)
}

func parseList(s sql.NullString) []string {
	out := []string{}
	if s.Valid {
		_ = json.Unmarshal([]byte(s.String), &out)
	}
	return out
}

func (s *Store) CreateSession(x *Session) error {
	t := now()
	x.CreatedAt, x.UpdatedAt = t, t
	if x.SortOrder == 0 {
		var max sql.NullFloat64
		_ = s.db.QueryRow(`SELECT MAX(sort_order) FROM sessions`).Scan(&max)
		x.SortOrder = max.Float64 + 1
	}
	_, err := s.db.Exec(`INSERT INTO sessions (id, title, adapter, runtime, runtime_ref, profile_id, workdir, provider_sid, cli_version,
		model, modifiers, sort_order, archived, mode, shares, folders, worktree, own_copy, meta, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		x.ID, x.Title, x.Adapter, x.Runtime, nullStr(x.RuntimeRef), x.ProfileID, x.Workdir, nullStr(x.ProviderSID), nullStr(x.CLIVersion),
		x.Model, jsonList(x.Modifiers), x.SortOrder, x.Archived, nullStr(x.Mode), sharesCol(x.ShareChoice), foldersCol(x.Folders), worktreeCol(x.Worktree), x.OwnCopy, nullStr(x.Meta), x.CreatedAt, x.UpdatedAt)
	return err
}

func (s *Store) UpdateSession(x *Session) error {
	x.UpdatedAt = now()
	var old sql.NullString
	_ = s.db.QueryRow(`SELECT title FROM sessions WHERE id=?`, x.ID).Scan(&old)
	_, err := s.db.Exec(`UPDATE sessions SET title=?, workdir=?, provider_sid=?, cli_version=?, model=?, modifiers=?,
		sort_order=?, archived=?, mode=?, shares=?, updated_at=? WHERE id=?`,
		x.Title, x.Workdir, nullStr(x.ProviderSID), nullStr(x.CLIVersion), x.Model, jsonList(x.Modifiers),
		x.SortOrder, x.Archived, nullStr(x.Mode), sharesCol(x.ShareChoice), x.UpdatedAt, x.ID)
	if err == nil && old.String != x.Title {
		s.indexMu.Lock()
		defer s.indexMu.Unlock()
		err = retitleSession(s.db, x.ID, x.Title)
	}
	return err
}

const sessionCols = `id, title, adapter, runtime, runtime_ref, profile_id, workdir, provider_sid, cli_version, model, modifiers,
	sort_order, archived, mode, shares, folders, worktree, own_copy, meta, created_at, updated_at`

func scanSession(r interface{ Scan(...any) error }) (Session, error) {
	var x Session
	var title, ref, sid, ver, mods, mode, shares, folders, worktree, meta sql.NullString
	var order sql.NullFloat64
	var archived, own sql.NullBool
	var created, updated sql.NullInt64
	err := r.Scan(&x.ID, &title, &x.Adapter, &x.Runtime, &ref, &x.ProfileID, &x.Workdir, &sid, &ver, &x.Model, &mods,
		&order, &archived, &mode, &shares, &folders, &worktree, &own, &meta, &created, &updated)
	x.Title, x.RuntimeRef, x.ProviderSID, x.CLIVersion, x.Mode, x.Meta = title.String, ref.String, sid.String, ver.String, mode.String, meta.String
	x.Modifiers = parseList(mods)
	if shares.Valid {
		x.ShareChoice = parseList(shares)
	}
	x.Folders = []Folder{} // the UI gets a list, never null
	if folders.Valid {
		_ = json.Unmarshal([]byte(folders.String), &x.Folders)
	}
	if worktree.Valid {
		var w Worktree
		if json.Unmarshal([]byte(worktree.String), &w) == nil && w.Repo != "" {
			x.Worktree = &w
		}
	}
	x.SortOrder, x.Archived, x.OwnCopy, x.CreatedAt, x.UpdatedAt = order.Float64, archived.Bool, own.Bool, created.Int64, updated.Int64
	return x, err
}

func (s *Store) GetSession(id string) (Session, error) {
	return scanSession(s.db.QueryRow(`SELECT `+sessionCols+` FROM sessions WHERE id=?`, id))
}

// ListSessions lists every session, archived ones included (Archived says).
func (s *Store) ListSessions() ([]Session, error) {
	rows, err := s.db.Query(`SELECT ` + sessionCols + ` FROM sessions ORDER BY sort_order DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// DeleteSession removes a session with its pages and events.
func (s *Store) DeleteSession(id string) error {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := unindexSession(tx, id); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM events WHERE session_id=?`, `DELETE FROM page_changes WHERE session_id=?`, `DELETE FROM pages WHERE session_id=?`, `DELETE FROM sessions WHERE id=?`} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TraceItem is one tool call on a page.
type TraceItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Done    bool   `json:"done"`
	OK      bool   `json:"ok"`
	Denied  bool   `json:"denied,omitempty"`
	Output  string `json:"output,omitempty"`
	// Approved says who let a tool use run when the CLI asked first: "you"
	// (on its card), "rule" (a project rule), "session" (a session rule),
	// "profile" (the session type's allowlist), "looks" (it only looks),
	// "full" (Full mode) or "mixed" (a command whose parts were allowed for
	// different reasons). Empty when it didn't ask.
	Approved string `json:"approved,omitempty"`
	// Device is the paired device the user answered on (decision 0022);
	// empty for this machine's window.
	Device string `json:"device,omitempty"`
	// Why gives the reason for each part of a command (or the tool) when
	// UNCLI answered without the user, allowed or denied.
	Why []TraceReason `json:"why,omitempty"`
	// View is an MCP tool's view (MCP Apps, decision 0044): what UNCLI
	// shows its result in.
	View *ToolView `json:"view,omitempty"`
}

// ToolView is the view of one MCP tool call: its server, the ui://
// resource to show, and what the view is given (the call's arguments and,
// once it's done, its whole result as MCP's CallToolResult).
type ToolView struct {
	Server string          `json:"server"`
	URI    string          `json:"uri"`
	Input  json.RawMessage `json:"input,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

// TraceReason is why one part of a command (or a whole tool use) was
// allowed, asked about or refused.
type TraceReason struct {
	Part string `json:"part,omitempty"` // the part of the command; empty for a whole tool use
	// By says what decided it. It ran: looks (reading), safe (UNCLI or the
	// quick-task model judged it safe), listed (the user's safe list),
	// builtin (the session type's list), never (Run without prompting).
	// It prompted: always (Always prompt me), unsafe, unknown (UNCLI can't
	// tell), unnamed (UNCLI can't tell which MCP server's tool it is),
	// judging (the model is checking it), user (a question for the
	// user). blocked: the user's safe list blocks it. host: an embedding
	// host's policy decided; limit: it has turned the tool off. (Older traces also
	// hold rule, session, profile, routine, full, deny, readonly, ask…)
	By    string     `json:"by"`
	Entry *SafeEntry `json:"entry,omitempty"` // the safe-list entry that decided it
	Allow string     `json:"allow,omitempty"` // the session type's entry that matched (builtin), as written
	// Class is what "This is safe" or "This should prompt" would remember;
	// Fixed says why nothing can be (inline code, too complex, or unsafe
	// because of where it works rather than what it is).
	Class *SafeClass `json:"class,omitempty"`
	Fixed string     `json:"fixed,omitempty"`
	// Risk says how an unsafe part could do harm (deletes, outside, publishes…).
	Risk string `json:"risk,omitempty"`
	// Judged names the model that judged a part UNCLI didn't recognise, and
	// Note is its one-line reason.
	Judged string `json:"judged,omitempty"`
	Note   string `json:"note,omitempty"`
	// Declared: it counts as only reading because its MCP server says so
	// (the tool's readOnlyHint), which UNCLI takes at its word.
	Declared bool `json:"declared,omitempty"`
}

// TouchedFile is a file Claude changed during a page's turn.
type TouchedFile struct {
	Path string `json:"path"`           // absolute
	Line int    `json:"line,omitempty"` // the latest edit's first changed line
	How  string `json:"how"`            // write (created or replaced) | edit | command (a command changed it) | deleted (a command deleted it)
	// Lines added and removed, summed over the turn's tool writes; zero
	// for both when no tool said (a command's change).
	Added   int `json:"added,omitempty"`
	Removed int `json:"removed,omitempty"`
	// Hunks is how many of its changed places were recorded for the
	// walkthrough (page_changes, decision 0029); zero when none were.
	Hunks int `json:"hunks,omitempty"`
}

// ArtifactVersion is an artifact as a page's turn left it: its content
// by hash in the artifact store, or deleted.
type ArtifactVersion struct {
	Path    string `json:"path"` // relative to the artifacts folder, with slashes
	Hash    string `json:"hash,omitempty"`
	Size    int64  `json:"size"`
	Deleted bool   `json:"deleted,omitempty"`
}

type Page struct {
	ID           string            `json:"id"`
	SessionID    string            `json:"sessionId"`
	Seq          int               `json:"seq"`
	Question     string            `json:"question"`
	Directives   string            `json:"directives,omitempty"`
	Model        string            `json:"model"`
	Modifiers    []string          `json:"modifiers"`
	AnswerMD     string            `json:"answerMd"`
	Trace        []TraceItem       `json:"trace"`
	TouchedFiles []TouchedFile     `json:"touchedFiles"`
	Artifacts    []ArtifactVersion `json:"artifacts"` // artifacts the turn added, changed or deleted
	Status       string            `json:"status"`    // open | done | error | interrupted
	Error        string            `json:"error,omitempty"`
	Bookmarked   bool              `json:"bookmarked"`
	// BookmarkReason says why Smart Bookmark bookmarked the page (its
	// detectors, comma-separated); empty when the user did, or it isn't.
	BookmarkReason string       `json:"bookmarkReason,omitempty"`
	Pinned         bool         `json:"pinned"`
	InputTokens    int          `json:"inputTokens"`
	OutputTokens   int          `json:"outputTokens"`
	CacheRead      int          `json:"cacheRead"`
	CacheWrite     int          `json:"cacheWrite"`
	CostUSD        float64      `json:"costUsd"`
	DurationMS     int          `json:"durationMs"`
	StartedAt      int64        `json:"startedAt"`
	FinishedAt     int64        `json:"finishedAt"`
	Outline        *PageOutline `json:"outline,omitempty"` // a summary table of contents, if one was made
	// Explanation is a model's explanation of the page's changes, for the
	// walkthrough (decision 0029), if one was asked for.
	Explanation *PageExplanation `json:"explanation,omitempty"`
	Attachments []PageAttachment `json:"attachments"` // files sent with the question (their content is in the CLI's transcript)
	// Origin is who started the turn: empty for the user; "cli" when the CLI
	// carried on by itself (a background task finished), with no question.
	Origin string `json:"origin,omitempty"`
	// HeadMove is where the repo's HEAD went during the turn (a checkout,
	// pull, merge, rebase or reset): the files commands changed are then
	// mostly the move's, not the agent's own work.
	HeadMove *HeadMove `json:"headMove,omitempty"`
	// RanOn is the model the CLI said the turn ran on, else Model: known as
	// the turn ends, and not kept.
	RanOn string `json:"-"`
}

// HeadMove is a repo's HEAD at the start and end of a turn.
type HeadMove struct {
	From GitHead `json:"from"`
	To   GitHead `json:"to"`
}

// GitHead is a branch ("" when detached) and commit.
type GitHead struct {
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit"`
}

// PageAttachment records a file sent with a page's question.
type PageAttachment struct {
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"` // empty for pasted data
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
}

// PageOutline is a table of contents written by the quick-task model,
// anchored to the answer's top-level markdown blocks.
type PageOutline struct {
	Provider string           `json:"provider"`
	Model    string           `json:"model"`
	Sections []OutlineSection `json:"sections"`
	CostUSD  float64          `json:"costUsd"`
	At       int64            `json:"at"`
}

type OutlineSection struct {
	Block int    `json:"block"`
	Title string `json:"title"`
	Kind  string `json:"kind,omitempty"` // one of the section kinds; empty = let the UI guess
}

// SetPageOutline stores (or with nil, clears) a page's summary outline.
// SavePage never touches it, so a live page can't overwrite it.
func (s *Store) SetPageOutline(pageID string, o *PageOutline) error {
	var v any
	if o != nil {
		b, err := json.Marshal(o)
		if err != nil {
			return err
		}
		v = string(b)
	}
	res, err := s.db.Exec(`UPDATE pages SET outline=? WHERE id=?`, v, pageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("page not found")
	}
	return s.index(pageID) // summary titles are searchable
}

// The pages table has no error column; errors ride in the trace JSON so
// the schema stays as the brief describes it.
type traceDoc struct {
	Items []TraceItem `json:"items"`
	Error string      `json:"error,omitempty"`
}

func (s *Store) NextSeq(sessionID string) (int, error) {
	var max sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(seq) FROM pages WHERE session_id=?`, sessionID).Scan(&max)
	return int(max.Int64) + 1, err
}

// SavePage writes a page as its turn goes. Bookmarked and pinned are set
// only on insert: afterwards SetBookmark and SetPinned own them, so a
// bookmark or pin set while the answer streams isn't lost.
func (s *Store) SavePage(p *Page) error {
	trace, _ := json.Marshal(traceDoc{Items: nonNil(p.Trace), Error: p.Error})
	touched, _ := json.Marshal(nonNil(p.TouchedFiles))
	attached, _ := json.Marshal(nonNil(p.Attachments))
	_, err := s.db.Exec(`INSERT INTO pages (id, session_id, seq, question, directives, model, modifiers, answer_md, trace,
		touched_files, artifacts, status, bookmarked, pinned, input_tokens, output_tokens, cache_read, cache_write,
		cost_usd, duration_ms, started_at, finished_at, attachments, origin) VALUES (?,?,?,?,?,?,?,?,?,?,'[]',?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET answer_md=excluded.answer_md, trace=excluded.trace, touched_files=excluded.touched_files,
		status=excluded.status, model=excluded.model,
		input_tokens=excluded.input_tokens, output_tokens=excluded.output_tokens, cache_read=excluded.cache_read,
		cache_write=excluded.cache_write, cost_usd=excluded.cost_usd, duration_ms=excluded.duration_ms,
		finished_at=excluded.finished_at`,
		p.ID, p.SessionID, p.Seq, p.Question, p.Directives, p.Model, jsonList(p.Modifiers), p.AnswerMD, string(trace),
		string(touched), p.Status, p.Bookmarked, p.Pinned, p.InputTokens, p.OutputTokens, p.CacheRead, p.CacheWrite,
		p.CostUSD, p.DurationMS, p.StartedAt, p.FinishedAt, string(attached), nullStr(p.Origin))
	if err != nil {
		return err
	}
	return s.index(p.ID)
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// SetPageFiles stores what a page's turn changed, found after it closed:
// its touched files, artifact versions and where the repo's HEAD went (nil:
// nowhere). Only those columns change, so a bookmark set meanwhile is kept.
func (s *Store) SetPageFiles(pageID string, touched []TouchedFile, artifacts []ArtifactVersion, head *HeadMove) error {
	t, _ := json.Marshal(nonNil(touched))
	a, _ := json.Marshal(nonNil(artifacts))
	var h any
	if head != nil {
		b, _ := json.Marshal(head)
		h = string(b)
	}
	res, err := s.db.Exec(`UPDATE pages SET touched_files=?, artifacts=?, head_move=? WHERE id=?`, string(t), string(a), h, pageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("page not found")
	}
	return nil
}

const pageColumns = `id, session_id, seq, question, directives, model, modifiers, answer_md, trace,
		touched_files, status, bookmarked, pinned, input_tokens, output_tokens, cache_read, cache_write, cost_usd,
		duration_ms, started_at, finished_at, outline, attachments, artifacts, origin, head_move, explanation, bookmark_reason`

// Page reads one page.
func (s *Store) Page(pageID string) (Page, error) {
	rows, err := s.db.Query(`SELECT `+pageColumns+` FROM pages WHERE id=?`, pageID)
	if err != nil {
		return Page{}, err
	}
	pages, err := scanPages(rows)
	if err != nil {
		return Page{}, err
	}
	if len(pages) == 0 {
		return Page{}, errors.New("page not found")
	}
	return pages[0], nil
}

func (s *Store) ListPages(sessionID string) ([]Page, error) {
	rows, err := s.db.Query(`SELECT `+pageColumns+` FROM pages WHERE session_id=? ORDER BY seq`, sessionID)
	if err != nil {
		return nil, err
	}
	return scanPages(rows)
}

func scanPages(rows *sql.Rows) ([]Page, error) {
	defer rows.Close()
	out := []Page{}
	for rows.Next() {
		var p Page
		var directives, mods, answer, trace, touched, status sql.NullString
		var bm, pin sql.NullBool
		var in, outT, cr, cw, dur, st, fin sql.NullInt64
		var cost sql.NullFloat64
		var outline, attached, artifacts, origin, head, explained, reason sql.NullString
		if err := rows.Scan(&p.ID, &p.SessionID, &p.Seq, &p.Question, &directives, &p.Model, &mods, &answer, &trace,
			&touched, &status, &bm, &pin, &in, &outT, &cr, &cw, &cost, &dur, &st, &fin, &outline, &attached, &artifacts, &origin, &head, &explained, &reason); err != nil {
			return nil, err
		}
		p.Origin = origin.String
		if head.Valid && head.String != "" {
			var h HeadMove
			if json.Unmarshal([]byte(head.String), &h) == nil {
				p.HeadMove = &h
			}
		}
		_ = json.Unmarshal([]byte(artifacts.String), &p.Artifacts)
		p.Artifacts = nonNil(p.Artifacts)
		_ = json.Unmarshal([]byte(attached.String), &p.Attachments)
		p.Attachments = nonNil(p.Attachments)
		if outline.Valid && outline.String != "" {
			var o PageOutline
			if json.Unmarshal([]byte(outline.String), &o) == nil {
				p.Outline = &o
			}
		}
		if explained.Valid && explained.String != "" {
			var e PageExplanation
			if json.Unmarshal([]byte(explained.String), &e) == nil {
				p.Explanation = &e
			}
		}
		p.Directives, p.AnswerMD, p.Status = directives.String, answer.String, status.String
		p.Modifiers = parseList(mods)
		var td traceDoc
		_ = json.Unmarshal([]byte(trace.String), &td)
		p.Trace, p.Error = nonNil(td.Items), td.Error
		_ = json.Unmarshal([]byte(touched.String), &p.TouchedFiles)
		p.TouchedFiles = nonNil(p.TouchedFiles)
		p.Bookmarked, p.Pinned = bm.Bool, pin.Bool
		if p.Bookmarked {
			p.BookmarkReason = reason.String
		}
		p.InputTokens, p.OutputTokens, p.CacheRead, p.CacheWrite = int(in.Int64), int(outT.Int64), int(cr.Int64), int(cw.Int64)
		p.CostUSD, p.DurationMS, p.StartedAt, p.FinishedAt = cost.Float64, int(dur.Int64), st.Int64, fin.Int64
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetBookmark bookmarks a page for the user, or removes its bookmark,
// whoever made it; either way it's no longer Smart Bookmark's.
func (s *Store) SetBookmark(pageID string, on bool) error {
	res, err := s.db.Exec(`UPDATE pages SET bookmarked=?, bookmark_reason=NULL WHERE id=?`, on, pageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("page not found")
	}
	return nil
}

// SmartBookmark bookmarks a page for Smart Bookmark, saying why, unless
// it's bookmarked already. It reports whether it did.
func (s *Store) SmartBookmark(pageID, reason string) (bool, error) {
	res, err := s.db.Exec(`UPDATE pages SET bookmarked=1, bookmark_reason=? WHERE id=? AND COALESCE(bookmarked, 0)=0`, reason, pageID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetPinned pins or unpins a page.
func (s *Store) SetPinned(pageID string, on bool) error {
	res, err := s.db.Exec(`UPDATE pages SET pinned=? WHERE id=?`, on, pageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("page not found")
	}
	return nil
}

// PinnedPage is a pinned page as the sidebar lists it.
type PinnedPage struct {
	PageID       string `json:"pageId"`
	SessionID    string `json:"sessionId"`
	Seq          int    `json:"seq"`
	Question     string `json:"question"`
	SessionTitle string `json:"sessionTitle"`
	ProfileID    string `json:"profileId"`
	Archived     bool   `json:"archived"`
	StartedAt    int64  `json:"startedAt"`
}

// Pinned lists the pinned pages of every session, newest first.
func (s *Store) Pinned() ([]PinnedPage, error) {
	rows, err := s.db.Query(`SELECT p.id, p.session_id, p.seq, p.question, COALESCE(s.title, ''), s.profile_id, COALESCE(s.archived, 0), COALESCE(p.started_at, 0)
		FROM pages p JOIN sessions s ON s.id = p.session_id WHERE p.pinned = 1 ORDER BY p.started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PinnedPage{}
	for rows.Next() {
		var x PinnedPage
		if err := rows.Scan(&x.PageID, &x.SessionID, &x.Seq, &x.Question, &x.SessionTitle, &x.ProfileID, &x.Archived, &x.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// OpenPageSessions is the sessions with a page still open: a turn a crash
// or a forced quit cut off.
func (s *Store) OpenPageSessions() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT session_id FROM pages WHERE status='open'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MarkOpenPages closes pages left open by a crash or quit mid-turn.
func (s *Store) MarkOpenPages(status string) error {
	_, err := s.db.Exec(`UPDATE pages SET status=?, finished_at=? WHERE status='open'`, status, now())
	return err
}

// AppendEvent adds one raw event to the log.
func (s *Store) AppendEvent(sessionID string, pageSeq, n int, kind string, at time.Time, data, raw []byte) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO events (session_id, page_seq, n, kind, at, data, raw) VALUES (?,?,?,?,?,?,?)`,
		sessionID, pageSeq, n, kind, at.UnixMilli(), string(data), string(raw))
	return err
}

// PruneEvents keeps the event log under EventCap rows per session by
// dropping the oldest pages' events first.
func (s *Store) PruneEvents(sessionID string) error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM events WHERE session_id=?`, sessionID).Scan(&count); err != nil {
		return err
	}
	for count > s.EventCap {
		var oldest sql.NullInt64
		if err := s.db.QueryRow(`SELECT MIN(page_seq) FROM events WHERE session_id=?`, sessionID).Scan(&oldest); err != nil || !oldest.Valid {
			return err
		}
		var last sql.NullInt64
		_ = s.db.QueryRow(`SELECT MAX(page_seq) FROM events WHERE session_id=?`, sessionID).Scan(&last)
		if oldest.Int64 == last.Int64 { // never drop the current page
			return nil
		}
		res, err := s.db.Exec(`DELETE FROM events WHERE session_id=? AND page_seq=?`, sessionID, oldest.Int64)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		count -= int(n)
	}
	return nil
}

func (s *Store) CountEvents(sessionID string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM events WHERE session_id=?`, sessionID).Scan(&n)
	return n, err
}

func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// dropLoggedMCPStatus deletes the MCP status events an older UNCLI logged,
// with secure_delete on (one connection, so it applies), so the tokens
// they held are overwritten in the file, not just unlinked.
func dropLoggedMCPStatus(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE kind IN ('tool_hints', 'mcp_servers', 'mcp_auth')`).Scan(&n); err != nil || n == 0 {
		return err
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, `PRAGMA secure_delete = OFF`) //nolint:errcheck
	if _, err := conn.ExecContext(ctx, `DELETE FROM events WHERE kind IN ('tool_hints', 'mcp_servers', 'mcp_auth')`); err != nil {
		return err
	}
	// Move the overwritten pages out of the write-ahead log too.
	_, err = conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}
