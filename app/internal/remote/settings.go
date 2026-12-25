package remote

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// This PC's own settings changed from a paired device (decision 0058): its
// preferences, the decision model's key and the servers it's paired with.
// The PC says which device did it.

func (c *client) saidSettings(did string, err error) {
	if err == nil {
		c.svc.SettingsFrom(c.device.Name, did)
	}
}

// SetPreferences saves the preferences sent over those here, so a device
// with an older app keeps what it doesn't know of. What would run a program
// here (the editor's command) or send the decision model's key somewhere
// else needs the device's screen lock.
func (c *client) SetPreferences(raw json.RawMessage) (app.Preferences, error) {
	was, next := c.svc.Preferences(), c.svc.Preferences()
	var sent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sent); err != nil {
		return was, errors.New("those aren't preferences")
	}
	// These are sent whole: a part left out was cleared.
	if _, ok := sent["decisionModel"]; ok {
		next.DecisionModel = app.DecisionModel{}
	}
	if _, ok := sent["smartBookmark"]; ok {
		next.SmartBookmark.Kinds = nil
	}
	if err := json.Unmarshal(raw, &next); err != nil {
		return was, errors.New("those aren't preferences")
	}
	if next.EditorCommand != was.EditorCommand || !reflect.DeepEqual(next.DecisionModel, was.DecisionModel) {
		if err := c.locked(); err != nil {
			return was, err
		}
	}
	saved, err := c.API.SetPreferences(next)
	if !reflect.DeepEqual(saved, was) {
		c.saidSettings("changed UNCLI's settings", err)
	}
	return saved, err
}

func (c *client) SetDecisionKey(key string) error {
	if err := c.locked(); err != nil {
		return err
	}
	err := c.API.SetDecisionKey(key)
	c.saidSettings("changed the decision model's API key", err)
	return err
}

// SetPeers gives the devices the servers this PC is paired with; before
// Start.
func (s *Server) SetPeers(p *Peers) { s.peers = p }

var errNoPeers = errors.New("this UNCLI doesn't pair with other servers")

func (c *client) RemoteServers() []PeerState {
	if c.server.peers == nil {
		return []PeerState{}
	}
	return c.server.peers.List()
}

// AddRemoteServer pairs this PC with a server, whose sessions then show in
// its window, so it needs the device's screen lock. It waits for Allow
// there past this request: a phone may go to sleep meanwhile.
func (c *client) AddRemoteServer(link, name string) (PeerState, error) {
	if c.server.peers == nil {
		return PeerState{}, errNoPeers
	}
	if err := c.locked(); err != nil {
		return PeerState{}, err
	}
	if name == "" {
		name = c.ThisPCName()
	}
	p, err := c.server.peers.Add(context.Background(), link, name)
	c.saidSettings("paired this PC with "+p.Name, err)
	return p, err
}

func (c *client) CancelAddRemoteServer() {
	if c.server.peers != nil {
		c.server.peers.CancelAdd()
	}
}

func (c *client) RemoveRemoteServer(key string) error {
	if c.server.peers == nil {
		return errNoPeers
	}
	name := key
	for _, p := range c.server.peers.List() {
		if p.Key == key {
			name = p.Name
		}
	}
	err := c.server.peers.Remove(key)
	c.saidSettings("removed the server "+name+" from this PC", err)
	return err
}

// ThisPCName is the name this PC pairs as, unless the user gives another.
func (c *client) ThisPCName() string {
	n, _ := os.Hostname()
	return n
}
