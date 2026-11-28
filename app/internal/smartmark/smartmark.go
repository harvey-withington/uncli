// Package smartmark decides which finished pages bookmark themselves (Smart
// Bookmark): answers worth coming back to, such as instructions, commands
// or a long explanation, as opposed to a report that a task is done.
//
// Each kind of answer is a detector the user ticks in Settings. They read
// the answer's markdown line by line, knowing when a line is inside a code
// block, so a "1." in a shell snippet isn't taken for a numbered step.
package smartmark

import (
	"regexp"
	"slices"
	"strings"
)

// The kinds of answer Smart Bookmark can look for.
const (
	Steps     = "steps"     // a numbered list of three or more steps
	Commands  = "commands"  // shell commands to run
	Code      = "code"      // a code snippet of some size, in the answer itself
	Tables    = "tables"    // a markdown table
	Explainer = "explainer" // a long answer in sections
	Links     = "links"     // several links: research, sources
	Plan      = "plan"      // the CLI proposed a plan
	HowTo     = "howto"     // the question asked how, or for an explanation
)

// Kinds is every detector, in the order Settings lists them.
var Kinds = []string{Steps, Commands, Code, Tables, Explainer, Links, Plan, HowTo}

// DefaultKinds are ticked until the user changes them.
var DefaultKinds = []string{Steps, Commands, Tables, Explainer}

// Settings is the user's Smart Bookmark preference.
type Settings struct {
	On    bool     `json:"on"`
	Kinds []string `json:"kinds"`
}

// Default is Smart Bookmark off, with the default detectors ticked for
// when it's switched on.
func Default() Settings { return Settings{Kinds: slices.Clone(DefaultKinds)} }

// Valid reports whether kind is a detector.
func Valid(kind string) bool { return slices.Contains(Kinds, kind) }

// Clean keeps the known kinds, once each, in Kinds' order.
func Clean(kinds []string) []string {
	out := []string{}
	for _, k := range Kinds {
		if slices.Contains(kinds, k) {
			out = append(out, k)
		}
	}
	return out
}

// Page is what the detectors look at.
type Page struct {
	Question string
	Answer   string // markdown: all the turn said
	// Final is the turn's last text block, its reply after any progress
	// notes between tool calls ("Checking…", "Running the tests."); "" =
	// the whole answer. Whether the page reports finished work is judged on
	// it, since that's where a report is.
	Final        string
	ChangedFiles int  // files the turn touched
	Planned      bool // the CLI asked to approve a plan during the turn
}

// Thresholds.
const (
	minWords       = 40  // shorter answers are never bookmarked
	minSteps       = 3   // numbered list items
	minCodeLines   = 8   // non-blank lines in one code block
	explainerWords = 300 // words, with at least two headings
	minHeadings    = 2
	minLinks       = 3
	reportWords    = 250 // a report of finished work shorter than this is skipped
)

// Detect returns the ticked kinds the page matches, comma-separated in
// Kinds' order, or "" to leave it unbookmarked.
func Detect(p Page, s Settings) string {
	if !s.On || len(s.Kinds) == 0 {
		return ""
	}
	f := scan(p.Answer)
	if f.words < minWords && !p.Planned {
		return ""
	}
	// A turn that changed files and ends by saying so ("Done.", "I've
	// updated…") is a report of the work, not something to keep, even when
	// it lists the changes as numbered points; unless the report is long.
	final := p.Final
	if final == "" {
		final = p.Answer
	}
	if p.ChangedFiles > 0 && scan(final).words < reportWords && reports(final) {
		return ""
	}
	match := map[string]bool{
		Steps:     f.steps >= minSteps,
		Commands:  f.shellBlocks > 0,
		Code:      f.bigCode > 0,
		Tables:    f.tables > 0,
		Explainer: f.headings >= minHeadings && f.words >= explainerWords,
		Links:     len(f.links) >= minLinks,
		Plan:      p.Planned,
		HowTo:     asksHow(p.Question),
	}
	var hit []string
	for _, k := range Kinds {
		if match[k] && slices.Contains(s.Kinds, k) {
			hit = append(hit, k)
		}
	}
	return strings.Join(hit, ",")
}

type facts struct {
	words, steps, shellBlocks, bigCode, tables, headings int
	links                                                map[string]bool
}

var (
	fenceRe    = regexp.MustCompile("^\\s{0,3}(```+|~~~+)\\s*([\\w+#.-]*)")
	stepRe     = regexp.MustCompile(`^\s{0,3}\d{1,3}[.)]\s+\S`)
	headingRe  = regexp.MustCompile(`^\s{0,3}(#{1,6}\s+\S|\*\*[^*]+\*\*:?\s*$)`) // a heading, or a line that's all bold
	tableSepRe = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$`)
	linkRe     = regexp.MustCompile(`https?://[^\s)\]>"'` + "`" + `]+`)
	promptRe   = regexp.MustCompile(`^\s*(\$|PS [^>]*>|>)\s+\S`)
)

// Code block languages that are shell commands, and ones that aren't code.
var (
	shells   = []string{"bash", "sh", "shell", "zsh", "fish", "console", "shellsession", "powershell", "pwsh", "ps1", "ps", "cmd", "bat", "batch"}
	notCode  = []string{"", "text", "txt", "plain", "plaintext", "log", "output", "mermaid"}
	trimLink = ".,;:!?"
)

func scan(md string) facts {
	f := facts{links: map[string]bool{}}
	var fence, lang string // the open code block's fence and language
	var lines, prompts int // its non-blank lines, and lines that look like a prompt
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			if fence == "" {
				fence, lang, lines, prompts = marker, strings.ToLower(m[2]), 0, 0
				continue
			}
			if marker[0] == fence[0] && len(marker) >= len(fence) && strings.TrimSpace(line) == strings.TrimSpace(marker) {
				f.closeBlock(lang, lines, prompts)
				fence = ""
				continue
			}
		}
		if fence != "" {
			if strings.TrimSpace(line) != "" {
				lines++
				if promptRe.MatchString(line) {
					prompts++
				}
			}
			continue
		}
		f.words += len(strings.Fields(line))
		switch {
		case stepRe.MatchString(line):
			f.steps++
		case headingRe.MatchString(line):
			f.headings++
		case tableSepRe.MatchString(line) && strings.Contains(line, "|"):
			f.tables++
		}
		for _, l := range linkRe.FindAllString(line, -1) {
			f.links[strings.TrimRight(l, trimLink)] = true
		}
	}
	if fence != "" { // an unclosed block runs to the end
		f.closeBlock(lang, lines, prompts)
	}
	return f
}

func (f *facts) closeBlock(lang string, lines, prompts int) {
	switch {
	case slices.Contains(shells, lang), prompts > 0 && prompts*2 >= lines:
		f.shellBlocks++
	case !slices.Contains(notCode, lang) && lines >= minCodeLines:
		f.bigCode++
	}
}

// reportRe is how an answer reporting finished work tends to open.
var reportRe = regexp.MustCompile(`(?i)^\W*(done|all done|all set|finished|fixed|updated|implemented|committed|pushed|i've|i have|i made|i added|i updated|i changed|i fixed|i removed|i renamed|changes made|the change|everything)\b`)

func reports(md string) bool {
	for _, line := range strings.Split(md, "\n") {
		if strings.TrimSpace(line) != "" {
			return reportRe.MatchString(line)
		}
	}
	return false
}

// howRe is a question asking how to do something, or for an explanation.
var howRe = regexp.MustCompile(`(?i)(^\W*(how (do|can|should|would|to|does|is|are)\b|explain\b|walk me through|teach me|show me how|what('s| is| are) the (difference|best way|steps)|why (does|do|is|are|did)\b|can you explain)|step[- ]by[- ]step|\b(guide|tutorial|instructions)\b)`)

func asksHow(q string) bool { return howRe.MatchString(q) }
