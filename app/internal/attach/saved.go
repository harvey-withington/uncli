package attach

// Giving a turn's attachments to a CLI that can't be sent files itself but
// reads them with its own tools (the Antigravity CLI, whose stream input
// takes text only, recorded 1.5.23; a plugin whose turn line is text; an
// ACP agent that takes no images or embedded documents). Text files go in
// the message; any other file is saved, and the message lists where, for
// the model to read as it reads any file, which UNCLI counts as safe.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// Message is a turn as one text message: its directives, the question with
// its text files, then where its other files are, saved in dir.
func Message(t core.UserTurn, dir string) (string, error) {
	text, rest := Inline(t.Text, t.Attachments)
	paths, err := Save(dir, rest)
	if err != nil {
		return "", err
	}
	if t.Directives == "" && len(paths) == 0 {
		return text, nil
	}
	var parts []string
	for _, p := range []string{t.Directives, text, Note(paths)} {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, p)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n")), nil
}

// Inline puts text attachments, pasted blocks and text files alike, at the
// end of the message, each under its name in a code fence longer than any
// run of backticks in it, and returns the other files.
func Inline(text string, files []core.Attachment) (string, []core.Attachment) {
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

// Save writes each attachment into dir, named by its content (so the same
// file sent twice is one file) and its own name, and returns their paths.
func Save(dir string, files []core.Attachment) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if dir == "" {
		return nil, fmt.Errorf("no folder to put %s in", files[0].Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		sum := sha256.Sum256(f.Data)
		path := filepath.Join(dir, hex.EncodeToString(sum[:8])+"-"+safeName(f.Name))
		if old, err := os.Stat(path); err != nil || old.Size() != int64(len(f.Data)) {
			if err := os.WriteFile(path, f.Data, 0o644); err != nil {
				return nil, fmt.Errorf("saving %s: %w", f.Name, err)
			}
		}
		paths = append(paths, path)
	}
	return paths, nil
}

// Note is what the message says after the question: where the files are,
// one a line, for the model to read before it answers (recorded with the
// Antigravity CLI 1.5.23: it reads each, a path with spaces too, which its
// own @mention doesn't take).
func Note(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("[Attached files, on this computer: read each one before you answer.]")
	for _, p := range paths {
		b.WriteString("\n- " + p)
	}
	return b.String()
}

// safeName keeps a file's name, without what a path can't hold.
func safeName(name string) string {
	// The last part of a path (not filepath.Base: on Windows, "a:b" is a drive).
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	out := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
	if out == "" || out == "." || out == ".." {
		return "attachment"
	}
	return out
}
