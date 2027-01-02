package remote

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

var b64 = base64.RawURLEncoding

// phone is a paired device with a screen lock of its own: what a browser's
// WebAuthn does, in Go.
type phone struct {
	r     *rig
	token string
	id    string
	key   *ecdsa.PrivateKey
	cred  []byte

	// What a test makes it get wrong.
	flags  byte
	origin string
}

func (r *rig) phone(name string, by Device) *phone {
	r.t.Helper()
	d, token, err := r.srv.devices.add(name, by)
	if err != nil {
		r.t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return &phone{r: r, token: token, id: d.ID, key: key, cred: randomBytes(16), flags: 0x05, origin: r.base()}
}

func (p *phone) call(out any, method string, params ...any) *rpcError {
	p.r.t.Helper()
	if params == nil {
		params = []any{}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", p.r.base()+"/rpc", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+p.token)
	resp, err := p.r.https.Do(req)
	if err != nil {
		p.r.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &rpcError{Code: resp.StatusCode, Message: resp.Status}
	}
	var res struct {
		Result json.RawMessage
		Error  *rpcError
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		p.r.t.Fatal(err)
	}
	if res.Error == nil && out != nil {
		if err := json.Unmarshal(res.Result, out); err != nil {
			p.r.t.Fatal(err)
		}
	}
	return res.Error
}

func (p *phone) answer(ask UnlockAsk) UnlockAnswer {
	kind := "webauthn.get"
	if ask.Credential == "" {
		kind = "webauthn.create"
	}
	client, _ := json.Marshal(map[string]any{"type": kind, "challenge": ask.Challenge, "origin": p.origin, "crossOrigin": false})
	host := sha256.Sum256([]byte(ask.Host))
	auth := append(host[:], p.flags, 0, 0, 0, 0)
	a := UnlockAnswer{Credential: b64.EncodeToString(p.cred), ClientData: b64.EncodeToString(client)}
	if ask.Credential == "" {
		auth[32] |= flagHasKey
		auth = append(auth, make([]byte, 16)...)
		auth = binary.BigEndian.AppendUint16(auth, uint16(len(p.cred)))
		auth = append(auth, p.cred...)
		der, _ := x509.MarshalPKIXPublicKey(&p.key.PublicKey)
		a.Key = b64.EncodeToString(der)
	} else {
		sum := sha256.Sum256(client)
		signed := sha256.Sum256(append(bytes.Clone(auth), sum[:]...))
		sig, _ := ecdsa.SignASN1(rand.Reader, p.key, signed[:])
		a.Signature = b64.EncodeToString(sig)
	}
	a.AuthData = b64.EncodeToString(auth)
	return a
}

func (p *phone) unlock() *rpcError {
	var ask UnlockAsk
	if err := p.call(&ask, "UnlockStart"); err != nil {
		return err
	}
	return p.call(nil, "UnlockFinish", p.answer(ask))
}

func (p *phone) mustUnlock() {
	p.r.t.Helper()
	if err := p.unlock(); err != nil {
		p.r.t.Fatal(err.Message)
	}
}

func isLocked(e *rpcError) bool { return e != nil && e.Code == errDeviceLocked }

// The changes that need the screen lock are refused without it, with a code
// the device knows, and seeing and denying aren't.
func TestLockedCalls(t *testing.T) {
	r := newRigWith(t, Config{})
	p, other := r.phone("Pixel", Device{}), r.phone("Tablet", Device{})
	for name, params := range map[string][]any{
		"StartPairing": {}, "AnswerPairing": {"x", true}, "RevokeDevice": {other.id, false},
		"TurnOffRemoteAccess": {}, "EnablePlugin": {"codex", "hash"},
	} {
		if err := p.call(nil, name, params...); !isLocked(err) {
			t.Errorf("%s without an unlock = %+v", name, err)
		}
	}
	if err := p.call(nil, "AnswerPairing", "x", false); isLocked(err) || err == nil {
		t.Errorf("denying an unknown request = %+v", err)
	}
	var st Status
	if err := p.call(&st, "RemoteStatus"); err != nil || st.State != StateOn {
		t.Errorf("status = %+v, %+v", st, err)
	}
	var l []PairedDevice
	if err := p.call(&l, "PairedDevices"); err != nil || len(l) != 2 {
		t.Fatalf("devices = %+v, %+v", l, err)
	}
	for _, d := range l {
		if d.This != (d.ID == p.id) {
			t.Errorf("%s: this = %v", d.Name, d.This)
		}
	}
	if raw, _ := r.svc.Store.Setting(devicesKey); strings.Contains(raw, `"this"`) {
		t.Error("which device asked was stored")
	}
}

func TestUnlock(t *testing.T) {
	r := newRigWith(t, Config{})
	now := time.Now()
	r.srv.unlocks.now = func() time.Time { return now }
	p, other := r.phone("Pixel", Device{}), r.phone("Tablet", Device{})
	port := fmt.Sprint(r.port)

	// Setting up is refused from another page, or without the owner verified.
	for name, wrong := range map[string]func(){
		"not verified": func() { p.flags = 0x01 },
		"another site": func() { p.origin = "https://evil.example:" + port },
		"another port": func() { p.origin = "https://" + testName + ":1" },
		"plain http":   func() { p.origin = "http://" + testName + ":" + port },
	} {
		wrong()
		if err := p.unlock(); err == nil {
			t.Errorf("set up with %s", name)
		}
		p.flags, p.origin = 0x05, r.base()
	}
	if _, ok := r.srv.devices.screenKey(p.id); ok {
		t.Fatal("a refused set-up was kept")
	}

	p.mustUnlock()
	if err := p.call(nil, "StartPairing"); err != nil {
		t.Errorf("unlocked = %+v", err)
	}
	// Only this device, and only for a few minutes.
	if err := other.call(nil, "StartPairing"); !isLocked(err) {
		t.Errorf("another device = %+v", err)
	}
	now = now.Add(unlockedFor + time.Second)
	if err := p.call(nil, "StartPairing"); !isLocked(err) {
		t.Errorf("minutes later = %+v", err)
	}

	// Again, with the key it has.
	p.mustUnlock()
	now = now.Add(unlockedFor + time.Second)
	for name, wrong := range map[string]func(){
		"not verified": func() { p.flags = 0x01 },
		"another site": func() { p.origin = "https://evil.example:" + port },
	} {
		wrong()
		if err := p.unlock(); err == nil {
			t.Errorf("unlocked with %s", name)
		}
		p.flags, p.origin = 0x05, r.base()
	}
	// A challenge works once, and not for long.
	var ask UnlockAsk
	_ = p.call(&ask, "UnlockStart")
	a := p.answer(ask)
	now = now.Add(challengeLife + time.Second)
	if err := p.call(nil, "UnlockFinish", a); err == nil {
		t.Error("an old challenge worked")
	}
	_ = p.call(&ask, "UnlockStart")
	a = p.answer(ask)
	if err := p.call(nil, "UnlockFinish", a); err != nil {
		t.Errorf("a fresh one = %+v", err)
	}
	now = now.Add(unlockedFor + time.Second)
	if err := p.call(nil, "UnlockFinish", a); err == nil {
		t.Error("the same answer worked twice")
	}

	// A copied token has no key, and can't put its own in place.
	thief := *p
	thief.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err := thief.unlock(); err == nil {
		t.Error("another key unlocked the device")
	}
	_ = thief.call(&ask, "UnlockStart")
	ask.Credential = ""
	if err := thief.call(nil, "UnlockFinish", thief.answer(ask)); err == nil {
		t.Error("another key took the place of the device's")
	}
	if err := p.call(nil, "StartPairing"); !isLocked(err) {
		t.Errorf("still locked = %+v", err)
	}
}

// Pairing from a phone: it shows the code, is asked, and answers; the PC is
// asked too, and told when the phone has answered.
func TestPairFromDevice(t *testing.T) {
	asked, answered := make(chan PairRequest, 4), make(chan string, 4)
	r := newRigWith(t, Config{OnPairRequest: func(p PairRequest) { asked <- p }, OnPairAnswered: func(id string) { answered <- id }})
	p, other := r.phone("Pixel", Device{}), r.phone("Tablet", Device{})
	p.mustUnlock()
	other.mustUnlock()
	mine, _ := r.srv.hub.Subscribe(p.id, "")
	theirs, _ := r.srv.hub.Subscribe(other.id, "")
	cursor := r.srv.hub.cursorLocked(r.srv.hub.seq)

	var code Pairing
	if err := p.call(&code, "StartPairing"); err != nil {
		t.Fatal(err)
	}
	// Another device closing its own dialog leaves this one's code open.
	_ = other.call(nil, "CancelPairing")
	status, req := r.post("/pair/request", map[string]string{"code": code.Code, "name": "New phone"})
	if status != http.StatusOK {
		t.Fatalf("request = %d %v", status, req)
	}
	id := req["id"].(string)
	if got := <-asked; got.By != "Pixel" || got.ID != id {
		t.Errorf("the PC was asked %+v", got)
	}
	select {
	case ev := <-mine.C:
		if ev.Name != evtPairRequest || !strings.Contains(string(ev.Data), id) {
			t.Errorf("event = %s %s", ev.Name, ev.Data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the phone wasn't asked")
	}
	if err := other.call(nil, "AnswerPairing", id, true); err == nil {
		t.Error("a device answered for another's code")
	}
	if err := p.call(nil, "AnswerPairing", id, true); err != nil {
		t.Fatal(err)
	}
	if got := <-answered; got != id {
		t.Errorf("answered = %s", got)
	}
	if status, _ := r.post("/pair/claim", map[string]string{"id": id, "claim": req["claim"].(string)}); status != http.StatusOK {
		t.Errorf("claim = %d", status)
	}
	i := slices.IndexFunc(r.srv.Devices(), func(d PairedDevice) bool { return d.Name == "New phone" })
	if i < 0 || r.srv.Devices()[i].ApprovedBy != p.id || r.srv.Devices()[i].ApprovedName != "Pixel" {
		t.Errorf("devices = %+v", r.srv.Devices())
	}
	// The question is the phone's alone, live or caught up on; the list is everyone's.
	_, c := r.srv.hub.Subscribe(other.id, cursor)
	list := false
	for _, ev := range c.Missed {
		if ev.Name == evtPairRequest || ev.Name == evtPairAnswered {
			t.Errorf("another device caught up on %s", ev.Name)
		}
		list = list || ev.Name == evtDevices
	}
	for len(theirs.C) > 0 {
		if ev := <-theirs.C; ev.Name == evtPairRequest {
			t.Error("another device was asked")
		}
	}
	if !list {
		t.Error("the new device isn't on the others' lists")
	}
}

func TestRevokeFromDevice(t *testing.T) {
	r := newRigWith(t, Config{})
	p := r.phone("Pixel", Device{})
	lost := r.phone("Lost", Device{})
	second := r.phone("Second", Device{ID: lost.id, Name: "Lost"})
	third := r.phone("Third", Device{ID: second.id, Name: "Second"})
	kept := r.phone("Kept", Device{ID: p.id, Name: "Pixel"})
	p.mustUnlock()
	if err := p.call(nil, "RevokeDevice", p.id, false); err == nil {
		t.Error("a device revoked itself")
	}
	if err := p.call(nil, "RevokeDevice", lost.id, true); err != nil {
		t.Fatal(err)
	}
	for _, d := range []*phone{lost, second, third} {
		if err := d.call(nil, "RemoteStatus"); err == nil || err.Code != http.StatusUnauthorized {
			t.Errorf("revoked = %+v", err)
		}
	}
	if err := kept.call(nil, "RemoteStatus"); err != nil {
		t.Errorf("another = %+v", err)
	}

	// The device this one was let in by goes, and this one stays.
	parent := r.phone("Parent", Device{})
	child := r.phone("Child", Device{ID: parent.id, Name: "Parent"})
	child.mustUnlock()
	if err := child.call(nil, "RevokeDevice", parent.id, true); err != nil {
		t.Fatal(err)
	}
	if err := child.call(nil, "RemoteStatus"); err != nil {
		t.Errorf("the device that asked = %+v", err)
	}
}

// A device that unpairs is answered, then is off the list and shut out;
// it needs no unlock, and no other device goes with it.
func TestUnpair(t *testing.T) {
	r := newRigWith(t, Config{})
	p := r.phone("Pixel", Device{})
	child := r.phone("Child", Device{ID: p.id, Name: "Pixel"})
	if err := p.call(nil, "Unpair"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if err := p.call(nil, "RemoteStatus"); err != nil && err.Code == http.StatusUnauthorized {
			break
		}
		if time.Now().After(end) {
			t.Fatal("still paired")
		}
	}
	if err := child.call(nil, "RemoteStatus"); err != nil {
		t.Errorf("a device it let in = %+v", err)
	}
	if l := r.srv.Devices(); len(l) != 1 || l[0].ID != child.id {
		t.Errorf("devices = %+v", l)
	}
}

// Turning Remote access off answers before it cuts the device off.
func TestTurnOffFromDevice(t *testing.T) {
	off := make(chan Status, 8)
	r := newRigWith(t, Config{OnStatus: func(s Status) { off <- s }})
	p := r.phone("Pixel", Device{})
	p.mustUnlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := p.call(nil, "TurnOffRemoteAccess"); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case s := <-off:
			if s.State != StateOff {
				continue
			}
			if s.Port != r.port || r.srv.loadSettings().Enabled {
				t.Errorf("off = %+v", s)
			}
			return
		case <-ctx.Done():
			t.Fatal("still on")
		}
	}
}
