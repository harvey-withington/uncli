package session

import (
	"regexp"

	"github.com/harvey-withington/uncli/app/internal/attach"
	"github.com/harvey-withington/uncli/app/internal/core"
)

// inlineText is what a turn sends to a CLI that doesn't take text
// files (text/plain in Capabilities.Attachments): its text attachments go at the end of the message
// (attach.Inline). A CLI that can take them gets them as they are. The page
// keeps the question as typed and the attachments, so either way the user
// sees the same.
func inlineText(text string, files []core.Attachment, asFiles bool) (string, []core.Attachment) {
	if asFiles {
		return text, files
	}
	return attach.Inline(text, files)
}

// pastedBlock is a large paste as the composer wraps it (the frontend's
// lib/pastedtext): shown as a placeholder, and named in titles.
var pastedBlock = regexp.MustCompile(`(?s)<pasted-text lines="\d+">\n.*?\n</pasted-text>`)
