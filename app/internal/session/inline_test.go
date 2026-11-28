package session

import (
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// A CLI without documents gets text attachments in the message, fenced so
// backticks inside can't close the fence; images stay attachments (the
// caller still refuses them where images aren't taken). A CLI with
// documents gets everything as it was.
func TestInlineText(t *testing.T) {
	pasted := core.Attachment{Name: "Pasted text", MediaType: "text/plain", Data: []byte("ERROR x\nsee ```code```\n\n")}
	img := core.Attachment{Name: "shot.png", MediaType: "image/png", Data: []byte{1}}

	text, files := inlineText("What failed?", []core.Attachment{pasted, img}, false)
	want := "What failed?\n\nPasted text:\n````\nERROR x\nsee ```code```\n````"
	if text != want {
		t.Errorf("text = %q\nwant  %q", text, want)
	}
	if len(files) != 1 || files[0].Name != "shot.png" {
		t.Errorf("files = %+v", files)
	}

	if text, files := inlineText("", []core.Attachment{{Name: "log.txt", MediaType: "text/plain", Data: []byte("a")}}, false); text != "log.txt:\n```\na\n```" || len(files) != 0 {
		t.Errorf("text only = %q, %+v", text, files)
	}

	if text, files := inlineText("Q", []core.Attachment{pasted}, true); text != "Q" || len(files) != 1 {
		t.Errorf("with documents = %q, %+v", text, files)
	}
}

// A title from a question with a large paste names the paste.
func TestTitleNamesAPaste(t *testing.T) {
	q := "Why does this fail?\n<pasted-text lines=\"240\">\nERROR one\nERROR two\n</pasted-text>\nthanks"
	if got := titleFrom(q); got != "Why does this fail? [pasted text] thanks" {
		t.Errorf("title = %q", got)
	}
}
