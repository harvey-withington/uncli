package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A container build's record of itself: each build's start, steps and
// outcome are appended to <config>/logs/containers.log, and why the last one
// failed is kept beside its build record (build-error.txt), so Settings
// still says so after UNCLI restarts. A build that starts, or succeeds,
// clears it. A build UNCLI quits in the middle of (the tray's Quit asks
// first; the installer and Windows can't) is recorded as stopped: past its
// downloads it has removed the old distro, so the container is left unbuilt.

func (s *Service) containersLogPath() string {
	return filepath.Join(s.Paths.Config, "logs", "containers.log")
}

// logBuild appends a line about container id's build. Logging never stops a
// build: a log that can't be written is skipped.
func (s *Service) logBuild(id, format string, args ...any) {
	path := s.containersLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s %s\n", time.Now().Format(time.RFC3339), id, fmt.Sprintf(format, args...))
}

func (s *Service) buildErrorPath(id string) string {
	return filepath.Join(s.Paths.Config, "wsl-data", id, "build-error.txt")
}

func (s *Service) saveBuildError(id, why string) {
	path := s.buildErrorPath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(why), 0o644)
}

func (s *Service) clearBuildError(id string) {
	_ = os.Remove(s.buildErrorPath(id))
}

// lastBuildError is why container id's last build failed, kept across
// restarts, or "".
func (s *Service) lastBuildError(id string) string {
	b, err := os.ReadFile(s.buildErrorPath(id))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// buildingLabels names the containers being built now.
func (s *Service) buildingLabels() []string {
	c := &s.containers
	c.mu.Lock()
	defer c.mu.Unlock()
	var names []string
	for _, p := range c.cfg.Containers {
		if c.building[p.ID] != "" {
			names = append(names, p.Label)
		}
	}
	return names
}

// interruptedBuildError is what a build UNCLI quit in the middle of leaves.
func interruptedBuildError(step string) string {
	return "the build was stopped when UNCLI quit (at " + step + "), so the container isn't built. Build it again"
}

// markInterruptedBuilds records each build still running as UNCLI quits.
func (s *Service) markInterruptedBuilds() {
	c := &s.containers
	c.mu.Lock()
	stopped := map[string]string{}
	for id, step := range c.building {
		if step != "" {
			stopped[id] = step
		}
	}
	c.mu.Unlock()
	for id, step := range stopped {
		if step == "download" {
			// Downloads come before the old distro is removed: it's as it was.
			s.logBuild(id, "stopped: UNCLI quit while downloading, before the container was changed")
			continue
		}
		s.saveBuildError(id, interruptedBuildError(step))
		s.logBuild(id, "stopped: UNCLI quit during the build (at %s)", step)
	}
}
