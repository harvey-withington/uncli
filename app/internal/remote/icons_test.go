package remote

import (
	"bytes"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// Every icon is the PC's own: its colour behind Android's, and a badge on
// each. UNCLI_TEST_ICONS names a folder to leave them in, to look at.
func TestPCIcons(t *testing.T) {
	files := os.DirFS("../../frontend/m/public")
	dir := os.Getenv("UNCLI_TEST_ICONS")
	for _, name := range []string{"icon-192.png", "icon-512.png", maskableIcon} {
		seen := map[string]string{}
		for _, machine := range []string{"desktop", "laptop", "homeserver"} {
			b, err := pcIcon(files, name, machine, colourFor(machine, ""))
			if err != nil {
				t.Fatal(err)
			}
			if other := seen[string(b)]; other != "" {
				t.Errorf("%s is the same on %s and %s", name, machine, other)
			}
			seen[string(b)] = machine
			img, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if name == maskableIcon {
				if got := color.NRGBAModel.Convert(img.At(2, 2)); got != pcColours[colourFor(machine, "")] {
					t.Errorf("%s's background = %v", machine, got)
				}
			}
			if dir != "" {
				if err := os.WriteFile(filepath.Join(dir, machine+"-"+name), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if colourFor("Desktop", "") != colourFor("desktop", "") || colourFor("desktop", "pink") != "pink" {
		t.Error("a PC's colour is the chosen one, else its name's, however that's written")
	}
	for _, c := range app.IconColours {
		if _, ok := pcColours[c]; !ok {
			t.Errorf("%s can be chosen and isn't drawn", c)
		}
	}
}

// The server gives its own icons, in the colour chosen in Settings, and its
// manifest names them anew when that changes.
func TestPCIconsServed(t *testing.T) {
	files := os.DirFS("../../frontend/m/public")
	r := newRigWith(t, Config{PWA: files})
	get := func(c *http.Client, url string) []byte {
		resp, err := c.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s = %d", url, resp.StatusCode)
		}
		return b
	}
	for _, chosen := range []string{"", "pink", "green"} {
		p := r.svc.Preferences()
		p.IconColour = chosen
		if _, err := r.svc.SetPreferences(p); err != nil {
			t.Fatal(err)
		}
		colour := colourFor("test", chosen)
		if m := string(get(r.https, r.base()+"/m/manifest.webmanifest")); strings.Count(m, ".png?pc=test-"+colour) != 3 {
			t.Errorf("manifest = %s", m)
		}
		want, err := pcIcon(files, maskableIcon, "test", colour)
		if err != nil {
			t.Fatal(err)
		}
		if got := get(r.https, r.base()+"/m/"+maskableIcon); !bytes.Equal(got, want) {
			t.Errorf("chosen %q: the icon served isn't the PC's own", chosen)
		}
	}
	p := r.svc.Preferences()
	p.IconColour = "beige"
	if saved, err := r.svc.SetPreferences(p); err == nil || saved.IconColour != "green" {
		t.Errorf("a colour there isn't: %v, %q", err, saved.IconColour)
	}
}
