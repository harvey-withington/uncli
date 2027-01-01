package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/harvey-withington/uncli/app/internal/core"
	"github.com/harvey-withington/uncli/app/internal/ide"
	"github.com/harvey-withington/uncli/app/internal/runtime/local"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/smartmark"
	"github.com/harvey-withington/uncli/app/internal/store"
	"github.com/harvey-withington/uncli/app/internal/texttask"
)

// Quick tasks are one-off text jobs outside any session: page summaries
// now, things like commit messages later. They all use one model the user
// picks (provider and model), so a light or local model can take them.

type ModelRef struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type Preferences struct {
	QuickTaskModel ModelRef `json:"quickTaskModel"` // the model for every quick task
	AutoSummary    string   `json:"autoSummary"`    // which answers summarise themselves as they finish: off, long or always
	// UnknownCommands is what Ask mode does with a command UNCLI doesn't
	// recognise: model (the quick-task model judges it), inside (it runs if
	// it stays in the session folder) or ask.
	UnknownCommands string `json:"unknownCommands"`
	// NeverAllowsWaiting: switching a session to the prompt level Never also
	// allows what is already waiting for an answer. Off to start with.
	NeverAllowsWaiting bool `json:"neverAllowsWaiting"`
	// DecisionModel answers fixed-answer questions such as "is this safe?"
	// (decide.go); the quick-task model unless set.
	DecisionModel DecisionModel `json:"decisionModel"`
	// Notifications says which desktop notifications to show (notify.go):
	// all, approvals or off.
	Notifications string `json:"notifications"`
	// Editor opens files from sessions that link to an IDE (files.go): a
	// preset id, auto (the first installed) or custom (EditorCommand).
	Editor        string `json:"editor"`
	EditorCommand string `json:"editorCommand,omitempty"`
	// PromptCache is how long a session's conversation stays cached after
	// its last message: auto (the CLI decides), 5m or 1h. The hour costs
	// more to write on an API key (2x input price instead of 1.25x).
	PromptCache string `json:"promptCache"`
	// MCPApps shows MCP servers' views of their results (MCP Apps, decision
	// 0044) in sessions whose CLI can: on to start with. Off, CLIs aren't
	// told UNCLI shows them, and tools answer as before.
	MCPApps bool `json:"mcpApps"`
	// StartWithWindows starts UNCLI, minimised to the tray, when the user
	// signs in to Windows (startup.go).
	StartWithWindows bool `json:"startWithWindows"`
	// UpdateCheck is whether a release build looks for newer releases by
	// itself (updates.go): auto or off.
	UpdateCheck string `json:"updateCheck"`
	// ResumeCutOff carries on, as UNCLI starts, the turns its last quit
	// (an update, a restart) or crash cut off (resume.go).
	ResumeCutOff bool `json:"resumeCutOff"`
	// SmartBookmark bookmarks finished pages of the kinds ticked
	// (internal/smartmark): off to start with.
	SmartBookmark smartmark.Settings `json:"smartBookmark"`
	// IconColour is the phone app's icon for this PC, one of IconColours, or
	// "" for one picked from the PC's name.
	IconColour string `json:"iconColour"`
}

// Conversation cache lifetimes. Auto leaves it to the CLI: Claude Code
// keeps an hour on a subscription within its plan and five minutes on an
// API key or once drawing on usage credits.
const (
	CacheAuto  = "auto"
	CacheShort = "5m"
	CacheLong  = "1h"
)

func validCache(v string) bool { return v == CacheAuto || v == CacheShort || v == CacheLong }

// PromptCacheTTL is the lifetime to launch sessions with; "" = the CLI's own.
func (p Preferences) PromptCacheTTL() string {
	if p.PromptCache == CacheAuto {
		return ""
	}
	return p.PromptCache
}

// Automatic summaries: none, answers long enough to need one (the UI
// decides what's long), or every answer of more than one block.
const (
	SummaryOff    = "off"
	SummaryLong   = "long"
	SummaryAlways = "always"
)

func validSummary(v string) bool {
	return v == SummaryOff || v == SummaryLong || v == SummaryAlways
}

const settingPrefs = "prefs"

// defaultPrefs are the preferences until they're set. A host's UNCLI has no
// quick-task model of its own accord: quick tasks run on the CLI the session
// they're for runs on (quickModel), never on one the host doesn't use.
func (s *Service) defaultPrefs() Preferences {
	p := defaultPreferences()
	if s.embedded {
		p.QuickTaskModel = ModelRef{}
	}
	return p
}

func defaultPreferences() Preferences {
	return Preferences{QuickTaskModel: ModelRef{Provider: "claude", Model: "haiku"}, AutoSummary: SummaryOff, UnknownCommands: session.UnknownModel,
		DecisionModel: DecisionModel{Provider: DeciderQuickTask}, Notifications: NotifyAll, Editor: ide.Auto, PromptCache: CacheAuto, MCPApps: true, UpdateCheck: UpdateAuto,
		SmartBookmark: smartmark.Default()}
}

func (s *Service) Preferences() Preferences {
	saved := struct {
		Preferences
		AutoSummarise bool `json:"autoSummarise"` // before AutoSummary: on meant long answers
	}{Preferences: s.defaultPrefs()}
	saved.AutoSummary = "" // unset until read, so the old switch can fill it
	if raw := s.savedPrefs(); raw != "" {
		_ = json.Unmarshal([]byte(raw), &saved)
	}
	p := saved.Preferences
	p.QuickTaskModel = s.orDefault(p.QuickTaskModel)
	if !validSummary(p.AutoSummary) {
		p.AutoSummary = SummaryOff
		if saved.AutoSummarise {
			p.AutoSummary = SummaryLong
		}
	}
	if !session.ValidUnknown(p.UnknownCommands) {
		p.UnknownCommands = session.UnknownModel
	}
	if p.DecisionModel.Provider == "" || validDecisionModel(p.DecisionModel) != nil {
		p.DecisionModel = defaultPreferences().DecisionModel
	}
	if !validNotify(p.Notifications) {
		p.Notifications = NotifyAll
	}
	if validEditor(p.Editor, p.EditorCommand) != nil {
		p.Editor, p.EditorCommand = ide.Auto, ""
	}
	if !validCache(p.PromptCache) {
		p.PromptCache = CacheAuto
	}
	p.SmartBookmark.Kinds = smartmark.Clean(p.SmartBookmark.Kinds)
	if !validIconColour(p.IconColour) {
		p.IconColour = ""
	}
	return p
}

// EvtPreferences is the preferences as saved, for every window and paired
// device showing them: each saves them whole, so an old copy would put back
// what another changed.
const EvtPreferences = "preferences:changed" // Preferences

func (s *Service) SetPreferences(p Preferences) (Preferences, error) {
	p.QuickTaskModel.Model = strings.TrimSpace(p.QuickTaskModel.Model)
	p.QuickTaskModel = s.orDefault(p.QuickTaskModel)
	// One already chosen may have been uninstalled since: the tasks say so,
	// and the other settings can still be saved.
	if id := p.QuickTaskModel.Provider; id != "" && id != s.Preferences().QuickTaskModel.Provider {
		c, err := s.cli(id)
		if err == nil {
			err = canRunTasks(c.adapter)
		}
		if err != nil {
			return s.Preferences(), err
		}
	}
	if !validSummary(p.AutoSummary) {
		return s.Preferences(), fmt.Errorf("unknown summary setting %q", p.AutoSummary)
	}
	if p.UnknownCommands == "" {
		p.UnknownCommands = session.UnknownModel
	}
	if !session.ValidUnknown(p.UnknownCommands) {
		return s.Preferences(), fmt.Errorf("unknown setting for unrecognised commands %q", p.UnknownCommands)
	}
	if p.DecisionModel.Provider == "" {
		p.DecisionModel.Provider = DeciderQuickTask
	}
	if err := validDecisionModel(p.DecisionModel); err != nil {
		return s.Preferences(), err
	}
	if p.Notifications == "" {
		p.Notifications = NotifyAll
	}
	if !validNotify(p.Notifications) {
		return s.Preferences(), fmt.Errorf("unknown notification setting %q", p.Notifications)
	}
	if p.Editor == "" {
		p.Editor = ide.Auto
	}
	if err := validEditor(p.Editor, p.EditorCommand); err != nil {
		return s.Preferences(), err
	}
	if p.PromptCache == "" {
		p.PromptCache = CacheAuto
	}
	if !validCache(p.PromptCache) {
		return s.Preferences(), fmt.Errorf("unknown conversation cache setting %q", p.PromptCache)
	}
	for _, k := range p.SmartBookmark.Kinds {
		if !smartmark.Valid(k) {
			return s.Preferences(), fmt.Errorf("unknown Smart Bookmark kind %q", k)
		}
	}
	p.SmartBookmark.Kinds = smartmark.Clean(p.SmartBookmark.Kinds)
	if !validIconColour(p.IconColour) {
		return s.Preferences(), fmt.Errorf("unknown icon colour %q", p.IconColour)
	}
	if p.UpdateCheck == "" {
		p.UpdateCheck = UpdateAuto
	}
	if p.UpdateCheck != UpdateAuto && p.UpdateCheck != UpdateOff {
		return s.Preferences(), fmt.Errorf("unknown update check setting %q", p.UpdateCheck)
	}
	if p.StartWithWindows != s.Preferences().StartWithWindows {
		if s.embedded {
			return s.Preferences(), errEmbedded
		}
		if p.StartWithWindows && !StartupSupported {
			return s.Preferences(), errors.New("starting with the system is only on Windows for now")
		}
		if err := applyStartup(p.StartWithWindows); err != nil {
			return s.Preferences(), fmt.Errorf("couldn't change starting with Windows: %w", err)
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return s.Preferences(), err
	}
	if err := s.savePrefs(string(b)); err != nil {
		return s.Preferences(), err
	}
	saved := s.Preferences()
	if s.emit != nil {
		s.emit.Emit(EvtPreferences, saved)
	}
	return saved, nil
}

// orDefault fills in a choice of nothing. A provider with no model named is
// a choice, its CLI's own default, except on the default one, where it's the
// light model quick tasks start with. A host's choice of nothing stays one:
// quickModel settles it for each task.
func (s *Service) orDefault(r ModelRef) ModelRef {
	if s.embedded {
		return r
	}
	def := defaultPreferences().QuickTaskModel
	if r.Provider == "" || (r.Provider == def.Provider && r.Model == "") {
		return def
	}
	return r
}

// canRunTasks says why a provider can't run quick tasks; nil when it can:
// with its CLI's own command for one, or as a conversation of one turn.
func canRunTasks(ad core.Adapter) error {
	if _, ok := ad.(core.TextTasker); ok {
		return nil
	}
	return texttask.Supports(ad)
}

// RunTextTask runs a quick task on the user's chosen model.
func (s *Service) RunTextTask(ctx context.Context, t core.TextTask) (core.TextResult, ModelRef, error) {
	return s.runTextTaskOn(ctx, s.Preferences().QuickTaskModel, t)
}

// runTextTaskFor runs a quick task for a session on the provider given.
func (s *Service) runTextTaskFor(ctx context.Context, provider string, t core.TextTask) (core.TextResult, ModelRef, error) {
	return s.runTextTaskOn(ctx, s.quickModel(ctx, provider), t)
}

// quickModel is what a quick task for a session on provider runs on: the
// preference, and where a host's leaves it open, the session's own CLI and
// that CLI's light model. "" for the model is the CLI's default.
func (s *Service) quickModel(ctx context.Context, provider string) ModelRef {
	ref := s.Preferences().QuickTaskModel
	if !s.embedded {
		return ref
	}
	if ref.Provider == "" {
		ref.Provider = provider
	}
	if ref.Model == "" {
		ref.Model = s.lightModel(ctx, ref.Provider)
	}
	return ref
}

// lightModel is a provider's light model, of those its CLI says it has;
// "" when it names none.
func (s *Service) lightModel(ctx context.Context, provider string) string {
	c, err := s.cli(provider)
	if err != nil {
		return ""
	}
	return core.Light(c.adapter, s.knownModels(ctx, c))
}

// runTextTaskOn runs a quick task on the given model: a call of its own,
// outside any session.
func (s *Service) runTextTaskOn(ctx context.Context, ref ModelRef, t core.TextTask) (core.TextResult, ModelRef, error) {
	c, err := s.cli(ref.Provider)
	if err != nil {
		return core.TextResult{}, ref, err
	}
	if err := canRunTasks(c.adapter); err != nil {
		return core.TextResult{}, ref, err
	}
	bin, _, err := s.binaryOf(ctx, c.adapter.ID())
	if err != nil {
		return core.TextResult{}, ref, err
	}
	t.Model = ref.Model
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	// It stops when UNCLI closes, too, whoever asked for it.
	if s.life != nil {
		stop := context.AfterFunc(s.life, cancel)
		defer stop()
	}
	// An empty folder of its own: from any other the CLI would read that
	// folder's instructions and memory into the task.
	dir := filepath.Join(s.Paths.Cache, "quick-tasks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return core.TextResult{}, ref, err
	}
	tasker, ok := c.adapter.(core.TextTasker)
	if !ok {
		res, err := texttask.Run(ctx, local.New(), c.adapter, bin, dir, t)
		s.learnModels(c, res.Models)
		return res.TextResult, ref, err
	}
	out, runErr := local.RunInputIn(ctx, dir, tasker.TextTaskCommand(bin, t), t.Prompt)
	res, err := tasker.ParseTextTask(out)
	if err != nil {
		if runErr != nil && len(out) == 0 {
			return core.TextResult{}, ref, runErr
		}
		return core.TextResult{}, ref, err
	}
	return res, ref, nil
}

// sectionKinds is what a section of an answer can be; the outline shows
// an icon for each. Kept in step with SECTION_KINDS in
// frontend/packages/client/src/sections.ts (a test checks).
var sectionKinds = []struct{ ID, Meaning string }{
	{"overview", "introduces the topic or sets the context"},
	{"commentary", "general explanation or discussion"},
	{"analysis", "compares, evaluates, diagnoses or reasons about causes"},
	{"steps", "instructions or a procedure to follow"},
	{"code", "mostly code"},
	{"data", "tables, figures, results or numbers"},
	{"example", "a worked example or sample"},
	{"tip", "a recommendation, hint or best practice"},
	{"warning", "a caveat, risk or something to be careful about"},
	{"conclusion", "a summary, verdict or next steps"},
}

func validKind(k string) bool {
	for _, sk := range sectionKinds {
		if sk.ID == k {
			return true
		}
	}
	return false
}

var outlineSchema = func() json.RawMessage {
	ids := make([]string, len(sectionKinds))
	for i, k := range sectionKinds {
		ids[i] = k.ID
	}
	enum, _ := json.Marshal(ids)
	return json.RawMessage(`{"type":"object","properties":{"sections":{"type":"array","items":{"type":"object","properties":{"block":{"type":"integer"},"title":{"type":"string"},"kind":{"type":"string","enum":` + string(enum) + `}},"required":["block","title","kind"]}}},"required":["sections"]}`)
}()

const (
	maxBlockChars  = 300   // per block in the prompt
	maxPromptChars = 40000 // keeps a summary cheap on very long answers
)

// SummarisePage asks the quick-task model for a table of contents of a
// page's answer. blocks are the answer's top-level markdown blocks as the
// UI numbers them (code blocks described, not quoted), so each section
// title anchors to a block the UI can scroll to.
//
// Every window and device showing the session asks as its answer finishes
// (automatic summaries): they share one, rather than each paying for its own.
func (s *Service) SummarisePage(ctx context.Context, sessionID, pageID string, blocks []string) (store.Page, error) {
	p, err, _ := s.summaries.Do(pageID, func() (any, error) { return s.summarisePage(ctx, sessionID, pageID, blocks) })
	if err != nil {
		return store.Page{}, err
	}
	return p.(store.Page), nil
}

func (s *Service) summarisePage(ctx context.Context, sessionID, pageID string, blocks []string) (store.Page, error) {
	if len(blocks) == 0 {
		return store.Page{}, errors.New("this answer is empty")
	}
	var b strings.Builder
	b.WriteString("Make a table of contents for the answer below so a reader can jump around it. Give between 3 and 12 sections in reading order, fewer if the answer is short. Each title is at most 6 words, in the answer's language. \"block\" is the number of the block where that section starts; the first section starts at block 0. \"kind\" says what the section is, one of:\n")
	for _, k := range sectionKinds {
		fmt.Fprintf(&b, "- %s: %s\n", k.ID, k.Meaning)
	}
	b.WriteString("\n")
	for i, text := range blocks {
		line := fmt.Sprintf("[%d] %s\n", i, clip(strings.Join(strings.Fields(text), " "), maxBlockChars))
		if b.Len()+len(line) > maxPromptChars {
			fmt.Fprintf(&b, "[%d…%d] (rest of the answer omitted)\n", i, len(blocks)-1)
			break
		}
		b.WriteString(line)
	}
	rec, err := s.Store.GetSession(sessionID)
	if err != nil {
		return store.Page{}, err
	}
	res, ref, err := s.runTextTaskFor(ctx, rec.Adapter, core.TextTask{
		System: "You write short, plain tables of contents for answers. Reply only with the requested JSON.",
		Prompt: b.String(),
		Schema: outlineSchema,
	})
	if err != nil {
		return store.Page{}, fmt.Errorf("couldn't summarise this page: %w", err)
	}
	sections, err := parseSections(res, len(blocks))
	if err != nil {
		return store.Page{}, fmt.Errorf("couldn't summarise this page: %w", err)
	}
	o := &store.PageOutline{Provider: ref.Provider, Model: ref.Model, Sections: sections, CostUSD: res.CostUSD, At: time.Now().UnixMilli()}
	if err := s.Store.SetPageOutline(pageID, o); err != nil {
		return store.Page{}, err
	}
	pages, err := s.Store.ListPages(sessionID)
	if err != nil {
		return store.Page{}, err
	}
	for _, p := range pages {
		if p.ID == pageID {
			s.emit.Emit(EvtPage, p)
			return p, nil
		}
	}
	return store.Page{}, errors.New("page not found")
}

// parseSections keeps the model's sections that point at real blocks, in
// order, one per block.
func parseSections(res core.TextResult, nBlocks int) ([]store.OutlineSection, error) {
	raw := res.Structured
	if len(raw) == 0 {
		raw = json.RawMessage(res.Text) // a provider without structured output may answer in plain JSON
	}
	var v struct {
		Sections []store.OutlineSection `json:"sections"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, errors.New("the model's answer wasn't the expected JSON")
	}
	out := []store.OutlineSection{}
	last := -1
	for _, sec := range v.Sections {
		title := clip(strings.Join(strings.Fields(sec.Title), " "), 80)
		if sec.Block <= last || sec.Block < 0 || sec.Block >= nBlocks || title == "" {
			continue
		}
		kind := sec.Kind
		if !validKind(kind) {
			kind = "" // the UI guesses
		}
		out = append(out, store.OutlineSection{Block: sec.Block, Title: title, Kind: kind})
		last = sec.Block
		if len(out) == 20 {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the model gave no usable sections")
	}
	return out, nil
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}
