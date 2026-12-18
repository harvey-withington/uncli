package attach

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// A turn for a CLI that reads its files itself: text files in the message,
// other files saved once each, under their own names, and listed.
func TestMessage(t *testing.T) {
	dir := t.TempDir()
	img := core.Attachment{Name: "my photo.jpg", MediaType: "image/jpeg", Data: []byte("jpg")}
	log := core.Attachment{Name: "log.txt", MediaType: "text/plain", Data: []byte("a ``` b\n")}
	turn := core.UserTurn{Text: "What's this?", Directives: "[Be brief.]", Attachments: []core.Attachment{img, log}}
	msg, err := Message(turn, dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(saved) != 1 || !strings.HasSuffix(saved[0], "-my photo.jpg") {
		t.Fatalf("saved = %v", saved)
	}
	want := "[Be brief.]\n\nWhat's this?\n\nlog.txt:\n````\na ``` b\n````\n\n" +
		"[Attached files, on this computer: read each one before you answer.]\n- " + saved[0]
	if msg != want {
		t.Errorf("message =\n%s\nwant\n%s", msg, want)
	}
	// The same file again is the same file.
	if _, err := Message(turn, dir); err != nil {
		t.Fatal(err)
	}
	if again, _ := filepath.Glob(filepath.Join(dir, "*")); len(again) != 1 {
		t.Errorf("saved again = %v", again)
	}
	// No files, no directives: the text as typed, and nothing saved.
	if msg, _ := Message(core.UserTurn{Text: "hi"}, filepath.Join(dir, "none")); msg != "hi" {
		t.Errorf("plain = %q", msg)
	}
	if _, err := os.Stat(filepath.Join(dir, "none")); err == nil {
		t.Error("folder made for no files")
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{`a:b?.png`: "a_b_.png", `..\..\x.txt`: "x.txt", "..": "attachment", "": "attachment"} {
		if got := safeName(in); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}
