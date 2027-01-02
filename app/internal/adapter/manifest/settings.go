package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/harvey-withington/uncli/app/internal/adapter/statefile"
)

// prepareState writes what the manifest puts in the state folder before the
// CLI runs: its files, whole, and its settings, into the CLI's own.
func (a *Adapter) prepareState() error {
	if err := a.writeFiles(a.M.Files, nil); err != nil {
		return err
	}
	for rel, values := range a.M.Settings {
		path := filepath.FromSlash(a.expand(rel, map[string]string{"state": a.StateDir}))
		if err := mergeSettings(path, values); err != nil {
			return fmt.Errorf("%s's settings: %w", a.M.Name, err)
		}
	}
	return nil
}

// mergeSettings sets values in a JSON settings file, making it if it isn't
// there, and keeps everything else in it: the CLI writes it too (Gemini puts
// the sign-in chosen in it). A file that isn't JSON is left as it is.
func mergeSettings(path string, values map[string]any) error {
	old := map[string]any{}
	mode := fs.FileMode(0o600)
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case len(bytes.TrimSpace(b)) > 0:
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber() // a long number stays as it was written
		if err := dec.Decode(&old); err != nil {
			return fmt.Errorf("%s isn't a JSON object: %w", path, err)
		}
		if old == nil { // null
			old = map[string]any{}
		}
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if !setValues(old, values) {
		return nil
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(old); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return statefile.Write(path, out.Bytes(), mode)
}

// setValues sets values in dst, going into objects both have, and says
// whether anything changed: a file that already has them isn't rewritten.
func setValues(dst, values map[string]any) bool {
	changed := false
	for k, v := range values {
		if in, ok := v.(map[string]any); ok {
			sub, ok := dst[k].(map[string]any)
			if !ok {
				sub = map[string]any{}
				dst[k] = sub
				changed = true
			}
			changed = setValues(sub, in) || changed
			continue
		}
		if !sameJSON(dst[k], v) {
			dst[k] = v
			changed = true
		}
	}
	return changed
}

func sameJSON(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}
