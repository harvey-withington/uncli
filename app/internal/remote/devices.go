package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"
)

// Paired devices (decision 0022): each has its own token, shown to it
// once when it's allowed and stored here only as a SHA-256 hash (the
// token is 32 random bytes, so a fast hash is enough). Revoking a device
// forgets it and ends its open streams at once.

const devicesKey = "remote.devices"

// seenEvery is how often a device's last-seen time is saved.
const seenEvery = time.Minute

// PairedDevice is a device as Settings lists it.
type PairedDevice struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Paired   time.Time `json:"paired"`
	LastSeen time.Time `json:"lastSeen"`
	// ApprovedBy is the paired device that let this one in (its id, and its
	// name then), or empty: the PC did.
	ApprovedBy   string `json:"approvedBy,omitempty"`
	ApprovedName string `json:"approvedName,omitempty"`
	// This: it's the device asking.
	This bool `json:"this,omitempty"`
}

type deviceRecord struct {
	PairedDevice
	TokenHash string     `json:"tokenHash"`
	Screen    *screenKey `json:"screen,omitempty"` // its screen lock, once set up (unlock.go)
}

// Devices is the paired-device list, kept in the app's settings store.
type Devices struct {
	store   Store
	now     func() time.Time
	changed func() // the list changed (paired, revoked, renamed)

	mu   sync.Mutex
	list []deviceRecord
}

func NewDevices(store Store) *Devices {
	d := &Devices{store: store, now: time.Now}
	if raw, _ := store.Setting(devicesKey); raw != "" {
		_ = json.Unmarshal([]byte(raw), &d.list)
	}
	return d
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func randomHex(n int) string { return hex.EncodeToString(randomBytes(n)) }

// saveLocked writes the list. Caller holds d.mu.
func (d *Devices) saveLocked() error {
	b, err := json.Marshal(d.list)
	if err != nil {
		return err
	}
	return d.store.SetSetting(devicesKey, string(b))
}

// Authenticate finds the device a token belongs to, and notes it was seen.
func (d *Devices) Authenticate(token string) (Device, bool) {
	h := hashToken(token)
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.list {
		if subtle.ConstantTimeCompare([]byte(d.list[i].TokenHash), []byte(h)) == 1 {
			r := &d.list[i]
			if now := d.now(); now.Sub(r.LastSeen) > seenEvery {
				r.LastSeen = now
				_ = d.saveLocked()
			}
			return Device{ID: r.ID, Name: r.Name}, true
		}
	}
	return Device{}, false
}

// add pairs a device, let in by another (or the PC: none), and returns its
// token, which is never stored.
func (d *Devices) add(name string, by Device) (Device, string, error) {
	token := randomHex(32)
	now := d.now()
	r := deviceRecord{PairedDevice: PairedDevice{ID: randomHex(8), Name: name, Paired: now, LastSeen: now, ApprovedBy: by.ID, ApprovedName: by.Name}, TokenHash: hashToken(token)}
	d.mu.Lock()
	d.list = append(d.list, r)
	err := d.saveLocked()
	d.mu.Unlock()
	if err != nil {
		return Device{}, "", err
	}
	d.notify()
	return Device{ID: r.ID, Name: r.Name}, token, nil
}

// List is the paired devices, most recently seen first.
func (d *Devices) List() []PairedDevice {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]PairedDevice, 0, len(d.list))
	for _, r := range d.list {
		out = append(out, r.PairedDevice)
	}
	slices.SortFunc(out, func(a, b PairedDevice) int { return b.LastSeen.Compare(a.LastSeen) })
	return out
}

// Has says whether a device is paired.
func (d *Devices) Has(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.list, func(r deviceRecord) bool { return r.ID == id })
}

// Revoke forgets a device: its token stops working at once.
func (d *Devices) Revoke(id string) error {
	d.mu.Lock()
	i := slices.IndexFunc(d.list, func(r deviceRecord) bool { return r.ID == id })
	if i < 0 {
		d.mu.Unlock()
		return errors.New("no such device")
	}
	d.list = slices.Delete(d.list, i, i+1)
	err := d.saveLocked()
	d.mu.Unlock()
	d.notify()
	return err
}

// letInBy is every device a device let in, and those they let in.
func (d *Devices) letInBy(id string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	found := []string{id}
	for i := 0; i < len(found); i++ {
		for _, r := range d.list {
			if r.ApprovedBy == found[i] && !slices.Contains(found, r.ID) {
				found = append(found, r.ID)
			}
		}
	}
	return found[1:]
}

func (d *Devices) name(id string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if i := d.findLocked(id); i >= 0 {
		return d.list[i].Name
	}
	return ""
}

func (d *Devices) findLocked(id string) int {
	return slices.IndexFunc(d.list, func(r deviceRecord) bool { return r.ID == id })
}

func (d *Devices) screenKey(id string) (screenKey, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if i := d.findLocked(id); i >= 0 && d.list[i].Screen != nil {
		return *d.list[i].Screen, true
	}
	return screenKey{}, false
}

// setScreenKey keeps a device's key, once: another can't take its place.
func (d *Devices) setScreenKey(id string, k screenKey) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := d.findLocked(id)
	switch {
	case i < 0:
		return errors.New("no such device")
	case d.list[i].Screen != nil:
		return errHasKey
	}
	d.list[i].Screen = &k
	return d.saveLocked()
}

func (d *Devices) notify() {
	if d.changed != nil {
		d.changed()
	}
}
