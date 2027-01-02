package remote

import (
	"errors"
	"time"

	"github.com/harvey-withington/uncli/app/internal/notify"
)

// Remote access managed from a paired device (decision 0057): seeing the
// devices, pairing another, revoking one and turning Remote access off.
// Each change needs the device's screen lock, and the PC and the other
// devices are told of it.

// The events a paired device gets about Remote access, as the window does.
const (
	evtPairRequest  = "remote:pair"          // PairRequest, to the device that showed the code
	evtPairAnswered = "remote:pair-answered" // the request's id
	evtDevices      = "remote:devices"       // []PairedDevice
)

// tell says on this PC, and to the paired devices' notifications, what a
// device changed about who can reach this PC.
func (s *Server) tell(what string) {
	n := notify.Note{Key: "remote-access", Title: "Remote access", Body: what}
	if s.svc != nil {
		s.svc.RemoteAccessNote(n)
	}
	go s.pushNote(n, "", true)
}

func (c *client) RemoteStatus() Status { return c.server.Status() }

// PairedDevices lists the devices, saying which is the one asking.
func (c *client) PairedDevices() []PairedDevice {
	l := c.server.Devices()
	for i := range l {
		l[i].This = l[i].ID == c.device.ID
	}
	return l
}

// StartPairing shows a code on this device, which then answers for the
// device that uses it.
func (c *client) StartPairing() (Pairing, error) {
	if err := c.locked(); err != nil {
		return Pairing{}, err
	}
	return c.server.startPairing(c.device)
}

// CancelPairing closes the code this device shows, not another's.
func (c *client) CancelPairing() { c.server.pair.cancelBy(c.device.ID) }

// AnswerPairing answers for a device that used this one's code. Denying
// needs no unlock.
func (c *client) AnswerPairing(id string, allow bool) error {
	if allow {
		if err := c.locked(); err != nil {
			return err
		}
	}
	r, err := c.server.answerPairing(id, allow, c.device.ID)
	if err == nil && allow {
		c.server.tell(c.device.Name + " let a new device reach this PC: " + r.Name + ".")
	}
	return err
}

// RevokeDevice unpairs another device; this one is forgotten on it.
func (c *client) RevokeDevice(id string, approved bool) error {
	if err := c.locked(); err != nil {
		return err
	}
	if id == c.device.ID {
		return errors.New("forget the pairing on this device instead")
	}
	name := c.server.devices.name(id)
	if err := c.server.revoke(id, approved, c.device.ID); err != nil {
		return err
	}
	c.server.tell(c.device.Name + " revoked " + name + ".")
	return nil
}

// Unpair takes the device that asks off this PC's list: its user unpaired
// it there. Giving access up needs no unlock.
func (c *client) Unpair() {
	time.AfterFunc(offAfter, func() {
		if c.server.shutOut(c.device.ID) == nil {
			c.server.tell(c.device.Name + " unpaired itself.")
		}
	})
}

// offAfter leaves time for the answer to reach the device that asked.
const offAfter = 500 * time.Millisecond

// TurnOffRemoteAccess cuts every device off, this one too, until it's
// turned on again at the PC.
func (c *client) TurnOffRemoteAccess() error {
	if err := c.locked(); err != nil {
		return err
	}
	c.server.tell(c.device.Name + " turned Remote access off. Turn it on again in Settings, on the PC.")
	time.AfterFunc(offAfter, func() {
		_, _ = c.server.SetSettings(Settings{Port: c.server.Status().Port})
	})
	return nil
}
