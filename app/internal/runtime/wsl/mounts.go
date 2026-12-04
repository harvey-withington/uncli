package wsl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Mount is a Windows folder UNCLI mounted in the distro, or a folder of
// the distro's own over part of the project (KindLocal). Each one is
// recorded, so the manifest (ManifestPath) lists everything a session can
// see and where it comes from, and a share that's turned off can be taken
// out again.
type Mount struct {
	Name   string `json:"name"`   // what it is: project, skills/<name>, secrets, a custom or session folder's name, a local path
	Source string `json:"source"` // the Windows folder; for a local path, the folder on the distro's own disk
	Target string `json:"target"` // where it is in the distro
	Access string `json:"access"` // rw or ro
	Kind   string `json:"kind"`   // builtin, share, custom, session, local or file
}

// Mount kinds.
const (
	KindBuiltin = "builtin" // UNCLI's own: the session folder, conversations, the account
	KindShare   = "share"   // one of the user's, given by a share (memories, skills, secrets)
	KindCustom  = "custom"  // a folder the container profile lists
	KindSession = "session" // a folder a session was given beside its own (StartWith)
	KindLocal   = "local"   // a path in the project the container keeps on its own disk (Runtime.Local)
	KindFile    = "file"    // a file the container shows with content of its own (StartWith's files)
)

// LocalRoot is where the distro keeps its own copies of local paths, one
// folder per project mount (named as under WorkspaceRoot). It's on the
// distro's disk, so it lasts between sessions and goes with the container.
const LocalRoot = "/var/lib/uncli/local"

// Access modes.
const (
	ReadWrite = "rw"
	ReadOnly  = "ro"
)

// ManifestPath is where the distro lists its mounts, written by root and
// readable by the CLI's user (MountsEnv points at it).
const ManifestPath = "/etc/uncli/mounts.json"

// MountsEnv names the manifest for the CLI and its tools.
const MountsEnv = "UNCLI_MOUNTS"

// mountScript mounts $2 (a Windows folder) at $1 unless something already
// is, then sets it to $3 (rw or ro). drvfs with metadata keeps Linux
// permissions, owned by the CLI's user; it ignores -o ro, so read-only
// comes from a remount, which only root can undo. Folders it creates in
// the user's home are the user's.
const mountScript = `if ! mountpoint -q "$1"; then
mkdir -p "$1"
d="$1"
while d=$(dirname "$d"); [ "$d" != / ] && [ "$d" != /home ]; do
  case "$d" in /home/uncli|/home/uncli/*) chown 1000:1000 "$d" ;; esac
done
mount -t drvfs "$2" "$1" -o metadata,uid=1000,gid=1000 || exit 1
fi
mount -o remount,"$3" "$1"`

// MountFolder mounts m.Source at m.Target with its access (read-write
// unless it says ro), replacing whatever else was there.
func (r *Runtime) MountFolder(ctx context.Context, m Mount) error {
	if m.Access != ReadOnly {
		m.Access = ReadWrite
	}
	if m.Kind == "" {
		m.Kind = KindBuiltin
	}
	m.Source = filepath.Clean(m.Source)
	if err := r.keepRunning(ctx); err != nil {
		return err
	}
	r.mu.Lock()
	had, known := r.mounts[m.Target]
	r.mu.Unlock()
	// A folder mounted from elsewhere (or before UNCLI knew of it) goes
	// first, so the target shows what it says it does.
	if !known || had.Source != m.Source {
		if err := r.Unmount(ctx, m.Target); err != nil {
			return err
		}
	}
	if _, err := r.run(ctx, nil, "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", mountScript, "sh", m.Target, m.Source, m.Access); err != nil {
		return fmt.Errorf("could not mount %s in %s: %w", m.Source, r.Distro, err)
	}
	r.mu.Lock()
	if r.mounts == nil {
		r.mounts = map[string]Mount{}
	}
	r.mounts[m.Target] = m
	r.mu.Unlock()
	return nil
}

// mountMore mounts the folders a session was given beside its own (by
// path, true for those it may write to), each at its place under
// /workspace as a session folder is (MountPoint), read-only unless it may
// be written to. The distro's mounts are shared by its sessions, so a
// folder that's already there to write to (another session's own folder,
// or one another session may write to) stays so rather than being taken
// from under that session.
func (r *Runtime) mountMore(ctx context.Context, more map[string]bool) error {
	if len(more) == 0 {
		return nil
	}
	if err := r.keepRunning(ctx); err != nil { // so what's recorded is what's mounted
		return err
	}
	for _, host := range slices.Sorted(maps.Keys(more)) {
		if !filepath.IsAbs(host) {
			return fmt.Errorf("%q is not a full path", host)
		}
		m := Mount{Name: filepath.Base(filepath.Clean(host)), Source: filepath.Clean(host), Target: MountPoint(host), Access: ReadOnly, Kind: KindSession}
		if more[host] {
			m.Access = ReadWrite
		}
		r.mu.Lock()
		had, known := r.mounts[m.Target]
		r.mu.Unlock()
		if known && had.Source == m.Source && had.Access == ReadWrite {
			continue
		}
		if err := r.MountFolder(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

// FileRoot is where the distro keeps the files it shows in place of ones
// in mounted folders (showFiles), named by a hash of where they're shown.
const FileRoot = "/var/lib/uncli/files"

// fileScript shows the content on its input at $1 (a file in a mounted
// folder), from $2 on the distro's disk, as root. A bind already there
// with the same content is left; otherwise it's replaced. The copy is the
// CLI's user's, so a program that rewrites the file (git does, to a
// worktree's links) changes the distro's copy and never Windows'.
const fileScript = `t=$1; s=$2
mkdir -p "$(dirname "$s")" && cat > "$s.new" || exit 1
bound() { awk -v t="$t" '$5 == t { f = 1 } END { exit !f }' /proc/self/mountinfo; }
if bound && cmp -s "$s" "$s.new"; then rm -f "$s.new"; exit 0; fi
if bound; then umount "$t" 2>/dev/null || umount -l "$t"; fi
mv "$s.new" "$s" && chown 1000:1000 "$s" && chmod 644 "$s" || exit 1
[ -f "$t" ] || { echo "$t isn't a file" >&2; exit 1; }
mount --bind "$s" "$t"`

// showFiles makes the distro show its own content for files in mounted
// folders: files is content by Windows path, and each file must be in one
// of roots (Windows folders already mounted at their MountPoint). The file
// on Windows is untouched, and Windows never sees the distro's.
func (r *Runtime) showFiles(ctx context.Context, roots []string, files map[string]string) error {
	for _, host := range slices.Sorted(maps.Keys(files)) {
		at, ok := guestFile(roots, host)
		if !ok {
			return fmt.Errorf("%s isn't in a folder the container has", host)
		}
		sum := sha256.Sum256([]byte(at))
		src := FileRoot + "/" + hex.EncodeToString(sum[:8])
		if _, err := r.run(ctx, strings.NewReader(files[host]), "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c", fileScript, "sh", at, src); err != nil {
			return fmt.Errorf("could not show the container's own %s: %w", at, err)
		}
		r.mu.Lock()
		if r.mounts == nil {
			r.mounts = map[string]Mount{}
		}
		r.mounts[at] = Mount{Name: path.Base(at), Source: src, Target: at, Access: ReadWrite, Kind: KindFile}
		r.mu.Unlock()
	}
	return nil
}

// guestFile is where a Windows file in one of roots is in the distro; the
// deepest root that holds it wins.
func guestFile(roots []string, host string) (string, bool) {
	host = filepath.Clean(host)
	best, rest := "", ""
	for _, root := range roots {
		root = filepath.Clean(root)
		if len(host) > len(root)+1 && strings.EqualFold(host[:len(root)], root) && host[len(root)] == filepath.Separator && len(root) > len(best) {
			best, rest = root, host[len(root)+1:]
		}
	}
	if best == "" {
		return "", false
	}
	return MountPoint(best) + "/" + filepath.ToSlash(rest), true
}

// Mounts is what UNCLI has mounted in the distro, by target.
func (r *Runtime) Mounts() []Mount {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Mount, 0, len(r.mounts))
	for _, m := range r.mounts {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

// forget drops the records of a target and everything mounted under it
// (unmounting a folder takes those with it). Caller holds r.mu.
func (r *Runtime) forget(at string) {
	for t := range r.mounts {
		if t == at || strings.HasPrefix(t, strings.TrimSuffix(at, "/")+"/") {
			delete(r.mounts, t)
		}
	}
}

// WriteManifest writes the list of mounts to ManifestPath, as root, so
// the CLI's user can read it but not change it.
func (r *Runtime) WriteManifest(ctx context.Context) error {
	b, err := json.MarshalIndent(r.Mounts(), "", "  ")
	if err != nil {
		return err
	}
	_, err = r.run(ctx, strings.NewReader(string(b)+"\n"), "--distribution", r.Distro, "--user", "root", "--exec", "sh", "-c",
		`mkdir -p "$(dirname "$1")" && cat > "$1.tmp" && chmod 644 "$1.tmp" && mv "$1.tmp" "$1"`, "sh", ManifestPath)
	if err != nil {
		return fmt.Errorf("could not list the mounts in %s: %w", r.Distro, err)
	}
	return nil
}

// Brief is what a session is told about the container (Briefing).
func (r *Runtime) Brief() string {
	if r.Briefing == nil {
		return ""
	}
	return r.Briefing()
}

// GuestPath is where a session folder is seen in the distro.
func (r *Runtime) GuestPath(host string) string { return MountPoint(host) }
