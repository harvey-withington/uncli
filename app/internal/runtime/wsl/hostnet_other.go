//go:build !windows

package wsl

// WSL runs only on Windows; elsewhere there's no hosts file or store to
// read from.
func hostsFile() string { return "" }

func windowsRoots() ([]byte, error) { return nil, nil }
