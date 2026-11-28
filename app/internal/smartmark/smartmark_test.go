package smartmark

import (
	"strings"
	"testing"
)

func all() Settings { return Settings{On: true, Kinds: Kinds} }

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

func TestDetect(t *testing.T) {
	steps := "To set it up:\n\n1. Install the tool.\n2. Open the settings file.\n3. Add your key and save.\n\n" + words(40)
	cases := []struct {
		name string
		p    Page
		want string
	}{
		{"short answers never", Page{Answer: "1. a\n2. b\n3. c"}, ""},
		{"numbered steps", Page{Answer: steps}, Steps},
		{"two steps aren't enough", Page{Answer: "1. one\n2. two\n\n" + words(50)}, ""},
		{"steps inside a code block don't count", Page{Answer: "```text\n1. a\n2. b\n3. c\n```\n" + words(50)}, ""},
		{"shell block", Page{Answer: words(50) + "\n\n```powershell\nnpm run dev\n```"}, Commands},
		{"prompt lines in an unlabelled block", Page{Answer: words(50) + "\n\n```\n$ git fetch\n$ git pull\n```"}, Commands},
		{"a big code block", Page{Answer: words(50) + "\n\n```go\n" + strings.Repeat("x := 1\n", 8) + "```"}, Code},
		{"a small code block", Page{Answer: words(50) + "\n\n```go\nx := 1\n```"}, ""},
		{"a log isn't code", Page{Answer: words(50) + "\n\n```log\n" + strings.Repeat("line\n", 20) + "```"}, ""},
		{"table", Page{Answer: words(50) + "\n\n| A | B |\n|---|:--:|\n| 1 | 2 |"}, Tables},
		{"long answer in sections", Page{Answer: "## One\n\n" + words(160) + "\n\n**Two**\n\n" + words(160)}, Explainer},
		{"long but one section", Page{Answer: "## One\n\n" + words(400)}, ""},
		{"links", Page{Answer: words(50) + " https://a.example/x, https://b.example/y. (https://c.example/z)"}, Links},
		{"the same link thrice", Page{Answer: words(50) + " https://a.example https://a.example https://a.example"}, ""},
		{"a plan, however short", Page{Answer: "Here's the plan.", Planned: true}, Plan},
		{"a how question", Page{Question: "How do I rotate the logs?", Answer: words(60)}, HowTo},
		{"several at once", Page{Question: "Explain the setup", Answer: steps + "\n\n```bash\nmake\n```"}, "steps,commands,howto"},
		{"a report of changes is skipped", Page{Answer: "Done. I've changed three files:\n\n1. a.go\n2. b.go\n3. c.go\n\n" + words(50), ChangedFiles: 3}, ""},
		{"the same list without changed files", Page{Answer: "Done. Three things:\n\n1. a\n2. b\n3. c\n\n" + words(50)}, Steps},
		// An agentic turn: progress notes between tools, then the report. The
		// report is judged on the final block, not the turn's first line.
		{"a report after progress notes is skipped", Page{
			Answer:       "Checking the tests first.\n\nAll pass. Committing.\n\nDone. I've changed three files:\n\n1. a.go\n2. b.go\n3. c.go\n\n" + words(50),
			Final:        "Done. I've changed three files:\n\n1. a.go\n2. b.go\n3. c.go\n\n" + words(50),
			ChangedFiles: 3}, ""},
		{"the same, judged on the whole answer, slipped through", Page{
			Answer:       "Checking the tests first.\n\nAll pass. Committing.\n\nDone. I've changed three files:\n\n1. a.go\n2. b.go\n3. c.go\n\n" + words(50),
			ChangedFiles: 3}, Steps},
		{"a final reply of steps after progress notes counts", Page{
			Answer:       "Looking at the config.\n\n" + steps,
			Final:        steps,
			ChangedFiles: 1}, Steps},
		{"a long report still counts", Page{Answer: "I've updated it.\n\n1. a\n2. b\n3. c\n\n" + words(300), ChangedFiles: 1}, Steps},
	}
	for _, c := range cases {
		if got := Detect(c.p, all()); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDetectFollowsSettings(t *testing.T) {
	p := Page{Answer: "1. a\n2. b\n3. c\n\n| A | B |\n|---|---|\n\n" + words(50)}
	if got := Detect(p, Settings{On: false, Kinds: Kinds}); got != "" {
		t.Errorf("off: got %q", got)
	}
	if got := Detect(p, Settings{On: true, Kinds: []string{Tables}}); got != Tables {
		t.Errorf("tables only: got %q", got)
	}
	if got := Detect(p, Settings{On: true}); got != "" {
		t.Errorf("nothing ticked: got %q", got)
	}
}

func TestClean(t *testing.T) {
	if got := strings.Join(Clean([]string{"tables", "nope", "steps", "tables"}), ","); got != "steps,tables" {
		t.Errorf("got %q", got)
	}
	if Clean(nil) == nil {
		t.Error("Clean(nil) should be an empty list, not nil")
	}
}
