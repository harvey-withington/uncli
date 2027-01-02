// Package statefile writes the files UNCLI keeps for a CLI (its settings,
// its MCP servers), which several of its sessions may share.
package statefile

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"time"
)

// one write at a time: sessions starting together write the same files.
var one sync.Mutex

// patience is how long a file something else has open (a CLI reading its
// settings, a virus scanner) is tried again for: Windows won't replace it
// until it's closed.
const patience = 2 * time.Second

// Write makes path hold b: nothing is written when it does already, and a
// reader sees the old contents or the new, never part of them.
func Write(path string, b []byte, mode os.FileMode) error {
	one.Lock()
	defer one.Unlock()
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	tmp := path + ".tmp"
	deadline := time.Now().Add(patience)
	for {
		err := os.WriteFile(tmp, b, mode)
		if err == nil {
			err = os.Rename(tmp, path)
		}
		if err == nil {
			return nil
		}
		if os.IsNotExist(err) || time.Now().After(deadline) {
			return fmt.Errorf("writing %s: %w", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
