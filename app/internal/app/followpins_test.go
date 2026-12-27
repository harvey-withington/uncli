package app

import (
	"context"
	"path/filepath"
	"sort"
	"sync"
	"testing"
)

// pinInstaller is a CLI cache holding the versions given, which records
// what it was asked to download.
type pinInstaller struct {
	pinned string
	dir    string

	mu         sync.Mutex
	have       map[string]bool
	downloaded []string
}

func (p *pinInstaller) Pinned() string { return p.pinned }

func (p *pinInstaller) Installed() ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for v := range p.have {
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

func (p *pinInstaller) Path(v string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return filepath.Join(p.dir, v, "missing-cli"), p.have[v]
}

func (p *pinInstaller) Ensure(_ context.Context, v string, _ func(done, total int64)) (string, error) {
	p.mu.Lock()
	p.have[v] = true
	p.downloaded = append(p.downloaded, v)
	p.mu.Unlock()
	bin, _ := p.Path(v)
	return bin, nil
}

func (p *pinInstaller) Channels(context.Context) (map[string]string, error) { return nil, nil }

// An update that re-pins a CLI downloads the new pin at start when the
// user had set the CLI up, so a phone that updated UNCLI isn't left with a
// PC that can't run anything; anything the user chose, or never set up, is
// left alone.
func TestFollowPins(t *testing.T) {
	cases := []struct {
		name  string
		have  []string
		setup func(s *Service, id string)
		want  []string
	}{
		{name: "set up at the old pin", have: []string{"1.0.0"}, want: []string{"2.0.0"}},
		{name: "never set up", have: nil, want: nil},
		{name: "already has the pin", have: []string{"1.0.0", "2.0.0"}, want: nil},
		{name: "pinned by the user to another version", have: []string{"1.0.0"}, want: nil, setup: func(s *Service, id string) {
			if err := s.Store.SetSetting(cliVersionKey(id), "1.0.0"); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "runs the user's own binary", have: []string{"1.0.0"}, want: nil, setup: func(s *Service, id string) {
			if err := s.Store.SetSetting(cliPathKey(id), `C:\tools\cli.exe`); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestService(t)
			inst := &pinInstaller{pinned: "2.0.0", dir: t.TempDir(), have: map[string]bool{}}
			for _, v := range tc.have {
				inst.have[v] = true
			}
			c := &cliProvider{adapter: s.clis[0].adapter, installer: inst}
			if tc.setup != nil {
				tc.setup(s, c.adapter.ID())
			}
			s.followPins(context.Background(), s.markRepinned([]*cliProvider{c}))
			if len(inst.downloaded) != len(tc.want) || (len(tc.want) > 0 && inst.downloaded[0] != tc.want[0]) {
				t.Errorf("downloaded %v, want %v", inst.downloaded, tc.want)
			}
		})
	}
}

// A CLI not allowed to run (a plugin the user hasn't enabled) isn't
// downloaded either.
func TestFollowPinsSkipsDisallowed(t *testing.T) {
	s := newTestService(t)
	inst := &pinInstaller{pinned: "2.0.0", dir: t.TempDir(), have: map[string]bool{"1.0.0": true}}
	c := &cliProvider{adapter: s.clis[0].adapter, installer: inst, allowed: func() error { return errEmbedded }}
	s.followPins(context.Background(), s.markRepinned([]*cliProvider{c}))
	if len(inst.downloaded) != 0 {
		t.Errorf("downloaded %v", inst.downloaded)
	}
}
