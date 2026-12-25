package remote

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The screen lock (decision 0057): before a paired device changes who can
// reach this PC, or enables a plugin, its owner unlocks it with their
// fingerprint, face or PIN. The device's browser does that through WebAuthn
// and signs this server's challenge with a key only that unlocks; the
// server checks the signature, so a token on its own (a copied one, a phone
// picked up while open) can't make these changes.
//
// A device sets its key up the first time it's asked. The key never changes
// after that: a device that lost it pairs again.

const (
	challengeLife = 2 * time.Minute
	unlockedFor   = 5 * time.Minute // as long as a pairing code: one unlock covers pairing a device
)

// Unlock errors. errLocked has a code of its own (errDeviceLocked), so the
// device asks for its unlock and calls again.
var (
	errLocked    = errors.New("unlock this device to do that")
	errNotUnlock = errors.New("this device couldn't be unlocked: try again")
	errHasKey    = errors.New("this device's screen lock is already set up: pair it again to set up another")
	errNoKey     = errors.New("this device's screen lock isn't set up")
)

// screenKey is a device's WebAuthn credential.
type screenKey struct {
	ID   string `json:"id"`   // the credential's, base64url
	Host string `json:"host"` // the name it was made for (WebAuthn's relying party)
	Key  []byte `json:"key"`  // the public key, DER
}

// UnlockAsk is what a device's browser needs to unlock: a challenge to
// sign, and with which key; none (Credential "") means set one up.
type UnlockAsk struct {
	Challenge  string `json:"challenge"` // base64url
	Host       string `json:"host"`
	Credential string `json:"credential"`
	Device     string `json:"device"`
	Name       string `json:"name"`
}

// UnlockAnswer is what the browser made of it, each part base64url. Key is
// the new credential's public key (DER), when setting up; Signature is over
// the rest, when unlocking.
type UnlockAnswer struct {
	Credential string `json:"credential"`
	ClientData string `json:"clientData"`
	AuthData   string `json:"authData"`
	Signature  string `json:"signature,omitempty"`
	Key        string `json:"key,omitempty"`
}

// unlocks is each device's open challenge, and until when it's unlocked.
type unlocks struct {
	now func() time.Time

	mu   sync.Mutex
	asks map[string]challenge
	open map[string]time.Time
}

type challenge struct {
	value   string
	expires time.Time
}

func newUnlocks() *unlocks {
	return &unlocks{now: time.Now, asks: map[string]challenge{}, open: map[string]time.Time{}}
}

func (u *unlocks) ask(device string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := challenge{value: base64.RawURLEncoding.EncodeToString(randomBytes(32)), expires: u.now().Add(challengeLife)}
	u.asks[device] = c
	return c.value
}

// take is the device's open challenge, which works once.
func (u *unlocks) take(device string) (string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	c, ok := u.asks[device]
	delete(u.asks, device)
	return c.value, ok && u.now().Before(c.expires)
}

func (u *unlocks) unlock(device string) {
	u.mu.Lock()
	u.open[device] = u.now().Add(unlockedFor)
	u.mu.Unlock()
}

func (u *unlocks) unlocked(device string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.now().Before(u.open[device])
}

func (u *unlocks) forget(device string) {
	u.mu.Lock()
	delete(u.asks, device)
	delete(u.open, device)
	u.mu.Unlock()
}

// authenticator data's flags
const (
	flagVerified = 0x04 // the owner was verified: fingerprint, face or PIN
	flagHasKey   = 0x40 // a new credential's id and key follow
)

// checkAnswer checks what a browser signed: that it's for this challenge,
// on a page of this server's at host, by an owner the device verified.
// It returns the raw client data and authenticator data.
func checkAnswer(a UnlockAnswer, kind, want, host string, port int) (client, auth []byte, err error) {
	client, err1 := base64.RawURLEncoding.DecodeString(a.ClientData)
	auth, err2 := base64.RawURLEncoding.DecodeString(a.AuthData)
	if err1 != nil || err2 != nil || len(auth) < 37 {
		return nil, nil, errNotUnlock
	}
	var c struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}
	if json.Unmarshal(client, &c) != nil || c.Type != kind || c.CrossOrigin ||
		subtle.ConstantTimeCompare([]byte(c.Challenge), []byte(want)) != 1 || !pageOf(c.Origin, host, port) {
		return nil, nil, errNotUnlock
	}
	sum := sha256.Sum256([]byte(host))
	if !bytes.Equal(auth[:32], sum[:]) || auth[32]&flagVerified == 0 {
		return nil, nil, errNotUnlock
	}
	return client, auth, nil
}

// pageOf says whether an origin is this server's own page at host.
func pageOf(origin, host string, port int) bool {
	o, err := url.Parse(origin)
	return err == nil && strings.EqualFold(o.Hostname(), host) && o.Port() == strconv.Itoa(port) &&
		(o.Scheme == "https" || (o.Scheme == "http" && host == "localhost"))
}

// newKey reads the key a device set up.
func newKey(a UnlockAnswer, want, host string, port int) (screenKey, error) {
	_, auth, err := checkAnswer(a, "webauthn.create", want, host, port)
	if err != nil {
		return screenKey{}, err
	}
	id, err1 := base64.RawURLEncoding.DecodeString(a.Credential)
	der, err2 := base64.RawURLEncoding.DecodeString(a.Key)
	// The credential's id, after the authenticator's own (16 bytes) and a length.
	if err1 != nil || err2 != nil || len(id) == 0 || auth[32]&flagHasKey == 0 || len(auth) < 55 {
		return screenKey{}, errNotUnlock
	}
	n := int(binary.BigEndian.Uint16(auth[53:55]))
	if len(auth) < 55+n || !bytes.Equal(auth[55:55+n], id) {
		return screenKey{}, errNotUnlock
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return screenKey{}, errNotUnlock
	}
	switch pub.(type) {
	case *ecdsa.PublicKey, *rsa.PublicKey:
	default:
		return screenKey{}, errNotUnlock
	}
	return screenKey{ID: a.Credential, Host: host, Key: der}, nil
}

// verify checks an unlock against the device's key.
func (k screenKey) verify(a UnlockAnswer, want string, port int) error {
	client, auth, err := checkAnswer(a, "webauthn.get", want, k.Host, port)
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(a.Signature)
	if err != nil || a.Credential != k.ID {
		return errNotUnlock
	}
	pub, err := x509.ParsePKIXPublicKey(k.Key)
	if err != nil {
		return errNotUnlock
	}
	hash := sha256.Sum256(client)
	signed := sha256.Sum256(append(bytes.Clone(auth), hash[:]...))
	ok := false
	switch pub := pub.(type) {
	case *ecdsa.PublicKey:
		ok = ecdsa.VerifyASN1(pub, signed[:], sig)
	case *rsa.PublicKey:
		ok = rsa.VerifyPKCS1v15(pub, crypto.SHA256, signed[:], sig) == nil
	}
	if !ok {
		return errNotUnlock
	}
	return nil
}

// UnlockStart begins unlocking this device.
func (c *client) UnlockStart() (UnlockAsk, error) {
	k, ok := c.server.devices.screenKey(c.device.ID)
	host := k.Host
	if !ok {
		host = hostName(c.host)
	}
	return UnlockAsk{Challenge: c.server.unlocks.ask(c.device.ID), Host: host, Credential: k.ID, Device: c.device.ID, Name: c.device.Name}, nil
}

// UnlockFinish unlocks this device for a few minutes, or sets its screen
// lock up the first time, which the PC and the other devices are told.
func (c *client) UnlockFinish(a UnlockAnswer) error {
	want, ok := c.server.unlocks.take(c.device.ID)
	if !ok {
		return errNotUnlock
	}
	port := c.server.Status().Port
	k, has := c.server.devices.screenKey(c.device.ID)
	switch {
	case has && a.Key != "":
		return errHasKey
	case has:
		if err := k.verify(a, want, port); err != nil {
			return err
		}
	case a.Key == "":
		return errNoKey
	default:
		k, err := newKey(a, want, hostName(c.host), port)
		if err != nil {
			return err
		}
		if err := c.server.devices.setScreenKey(c.device.ID, k); err != nil {
			return err
		}
		c.server.tell(c.device.Name + " set up its screen lock, to manage devices and plugins from there.")
	}
	c.server.unlocks.unlock(c.device.ID)
	return nil
}

// locked is errLocked unless this device was unlocked in the last minutes.
func (c *client) locked() error {
	if c.server.unlocks.unlocked(c.device.ID) {
		return nil
	}
	return errLocked
}

func hostName(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(hostport)
}
