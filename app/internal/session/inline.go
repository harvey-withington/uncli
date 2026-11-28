package session

import (
	"regexp"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// inlineText is what a turn sends to a CLI that can't take documents (the
// Documents capability): its text attachments, pasted blocks and text files
// alike, go at the end of the message, each under its name in a code fence
// longer than any run of backticks in it. A CLI that can take them gets them
// as they are. The page keeps the question as typed and the attachments, so
// either way the user sees the same.
func inlineText(text string, files []core.Attachment, documents bool) (string, []core.Attachment) {
	if documents {
		return text, files
	}
	var keep []core.Attachment
	var b strings.Builder
	b.WriteString(text)
	for _, f := range files {
		if f.MediaType != "text/plain" {
			keep = append(keep, f)
			continue
		}
		body := strings.TrimRight(string(f.Data), "\r\n")
		fence := strings.Repeat("`", max(3, longestRun(body, '`')+1))
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(f.Name + ":\n" + fence + "\n" + body + "\n" + fence)
	}
	return b.String(), keep
}

// longestRun is the longest run of c in s.
func longestRun(s string, c byte) int {
	best, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}

// pastedBlock is a large paste as the composer wraps it (the frontend's
// lib/pastedtext): shown as a placeholder, and named in titles.
var pastedBlock = regexp.MustCompile(`(?s)<pasted-text lines="\d+">\n.*?\n</pasted-text>`)
