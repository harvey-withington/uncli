package uncli

import (
	"slices"

	"github.com/harvey-withington/uncli/app/internal/app"
	"github.com/harvey-withington/uncli/app/internal/session"
	"github.com/harvey-withington/uncli/app/internal/smartmark"
)

// Preferences are the settings a UNCLI user has in Settings and a host's
// has from its host (decision 0061). The zero value is UNCLI's defaults, so
// set only what you want different. They aren't kept: give them each time
// you start UNCLI. Pages see them and can't change them.
type Preferences struct {
	// QuickTasks is the model for the small jobs around a chat: summaries of
	// answers, and saying whether a command is safe. Left empty, each runs
	// on the CLI of the session it's for.
	QuickTasks ModelChoice `json:"quickTasks"`
	// Decisions is a service of its own that says whether a command is safe.
	// Left empty, the quick-task model does.
	Decisions DecisionService `json:"decisions"`
	// UnknownCommands is what happens, at the prompt level that asks about
	// what isn't known to be safe, to a command UNCLI doesn't recognise:
	// CommandsJudged (the default), CommandsInside or CommandsAsked.
	UnknownCommands string `json:"unknownCommands"`
	// NeverAllowsWaiting makes switching a chat to the prompt level Never also
	// allow what is already waiting for an answer. Otherwise that goes on
	// waiting.
	NeverAllowsWaiting bool `json:"neverAllowsWaiting"`
	// PromptCache is how long a conversation stays cached after its last
	// message, on CLIs that let it be chosen: CacheAuto (the default: the CLI
	// decides), CacheShort or CacheLong.
	PromptCache string `json:"promptCache"`
	// AutoSummary is which answers summarise themselves as they finish:
	// SummaryOff (the default), SummaryLong or SummaryAlways. Each summary is
	// a quick task, and only a page that's open asks for one.
	AutoSummary string `json:"autoSummary"`
	// SmartBookmark bookmarks answers worth coming back to.
	SmartBookmark SmartBookmark `json:"smartBookmark"`
	// NoMCPApps stops MCP servers' own views of their results (MCP Apps)
	// being shown, on CLIs that have them.
	NoMCPApps bool `json:"noMcpApps"`
}

// ModelChoice is a CLI and one of its models. Without a Model it's the CLI's
// light one (Model.Light), or its default when it has none. Without a
// Provider it's the CLI of the session the task is for.
type ModelChoice struct {
	Provider string `json:"provider"` // Provider.ID
	Model    string `json:"model"`    // Model.ID
}

// DecisionService answers "is this safe?" with a probability, over
// SystemOne's API.
type DecisionService struct {
	Endpoint  string  `json:"endpoint"`  // its base URL; "" for none
	Model     string  `json:"model"`     //
	Version   string  `json:"version"`   // pinned, as how sure it is changes with the version
	Key       string  `json:"key"`       // its API key; kept in memory, and never sent to a page
	LocalOnly bool    `json:"localOnly"` // refuse one that isn't on this computer or network
	Threshold float64 `json:"threshold"` // how sure "safe" must be, 0.5 to 1; 0 for UNCLI's own
}

// SmartBookmark says which finished answers bookmark themselves.
type SmartBookmark struct {
	On    bool     `json:"on"`
	Kinds []string `json:"kinds"` // of BookmarkKinds; nil for UNCLI's choice
}

// BookmarkKinds are the kinds of answer SmartBookmark can look for.
func BookmarkKinds() []string { return slices.Clone(smartmark.Kinds) }

// The values Preferences' settings take; "" is each one's default.
const (
	CommandsJudged = session.UnknownModel  // the decision model says whether it's safe
	CommandsInside = session.UnknownInside // it runs if it stays in the session's folder
	CommandsAsked  = session.UnknownAsk    // the user is asked

	CacheAuto  = app.CacheAuto
	CacheShort = app.CacheShort // five minutes
	CacheLong  = app.CacheLong  // an hour, which costs more to write on an API key

	SummaryOff    = app.SummaryOff
	SummaryLong   = app.SummaryLong // answers long enough to need one
	SummaryAlways = app.SummaryAlways
)

// Preferences are the ones in use, with each default filled in, so a host
// can change one and give them back to SetPreferences.
func (c *Core) Preferences() Preferences { return fromApp(c.svc.Preferences(), c.svc.DecisionKey()) }

// SetPreferences changes them while UNCLI runs, all together; open pages
// show the change at once. A value UNCLI doesn't know, or a CLI it doesn't
// have, is an error and changes nothing.
func (c *Core) SetPreferences(p Preferences) error {
	_, err := c.svc.SetHostPreferences(p.toApp(c.svc.Preferences()), p.Decisions.Key)
	return err
}

// toApp puts them over was, which has the desktop's own settings too.
func (p Preferences) toApp(was app.Preferences) app.Preferences {
	was.QuickTaskModel = app.ModelRef{Provider: p.QuickTasks.Provider, Model: p.QuickTasks.Model}
	was.DecisionModel = app.DecisionModel{Provider: app.DeciderQuickTask}
	if d := p.Decisions; d.Endpoint != "" {
		was.DecisionModel = app.DecisionModel{Provider: app.DeciderSystemOne, Endpoint: d.Endpoint, Model: d.Model, Version: d.Version,
			LocalOnly: d.LocalOnly, Threshold: d.Threshold}
	}
	was.UnknownCommands, was.PromptCache, was.AutoSummary = p.UnknownCommands, p.PromptCache, p.AutoSummary
	if was.AutoSummary == "" {
		was.AutoSummary = SummaryOff
	}
	was.SmartBookmark = smartmark.Settings{On: p.SmartBookmark.On, Kinds: slices.Clone(p.SmartBookmark.Kinds)}
	if p.SmartBookmark.Kinds == nil {
		was.SmartBookmark.Kinds = slices.Clone(smartmark.DefaultKinds)
	}
	was.MCPApps, was.NeverAllowsWaiting = !p.NoMCPApps, p.NeverAllowsWaiting
	return was
}

func fromApp(a app.Preferences, key string) Preferences {
	p := Preferences{QuickTasks: ModelChoice{Provider: a.QuickTaskModel.Provider, Model: a.QuickTaskModel.Model},
		UnknownCommands: a.UnknownCommands, PromptCache: a.PromptCache, AutoSummary: a.AutoSummary,
		SmartBookmark: SmartBookmark{On: a.SmartBookmark.On, Kinds: slices.Clone(a.SmartBookmark.Kinds)}, NoMCPApps: !a.MCPApps, NeverAllowsWaiting: a.NeverAllowsWaiting}
	if d := a.DecisionModel; d.Provider == app.DeciderSystemOne {
		p.Decisions = DecisionService{Endpoint: d.Endpoint, Model: d.Model, Version: d.Version, Key: key, LocalOnly: d.LocalOnly, Threshold: d.Threshold}
	}
	return p
}
