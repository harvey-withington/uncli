package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// How an update proves itself (decision 0053). A running UNCLI says so in
// ready.json: which process it is and whether paired devices can reach it.
// After installing, the install script waits for the new one's; if it
// doesn't come, or devices could reach the old one and can't reach this
// one, it puts the previous version back and says so in went-back.json.

const (
	readyFile    = "ready.json"
	wentBackFile = "went-back.json"
)

// Ready is what a running UNCLI says of itself.
type Ready struct {
	PID       int  `json:"pid"`
	Reachable bool `json:"reachable"` // paired devices can reach it, over the tailnet
}

// MarkReady says this UNCLI is up.
func MarkReady(dir string, reachable bool) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(Ready{PID: os.Getpid(), Reachable: reachable})
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, readyFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, readyFile))
}

// Why an update went back to the previous version.
const (
	BackExited      = "exited"      // the new one quit by itself
	BackSilent      = "silent"      // it ran but never said it was up
	BackUnreachable = "unreachable" // paired devices could reach the old one, not this
)

// Back is an update the install script undid.
type Back struct {
	Version string    `json:"version,omitempty"` // the one that didn't work, if known
	Why     string    `json:"why"`
	At      time.Time `json:"at"`
}

// WentBack is the last update, when it was undone; nil when it wasn't.
func WentBack(dir string) *Back {
	b, err := os.ReadFile(filepath.Join(dir, wentBackFile))
	if err != nil {
		return nil
	}
	var back Back
	if json.Unmarshal(b, &back) != nil || back.Why == "" {
		return nil
	}
	return &back
}
