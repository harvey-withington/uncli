package local

import (
	"io"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// Terminal is a command running in a terminal of its own that has no
// window: what it draws is read, and keys are written, by whoever shows it
// (a CLI's sign-in on a paired phone, decision 0056). Read ends once the
// command has and everything it drew was read.
type Terminal interface {
	io.ReadWriter
	Resize(cols, rows int) error
	// Close ends the command and everything it started.
	Close()
	// Done is closed when the command has ended.
	Done() <-chan struct{}
}

// StartTerminal runs the command in a terminal of the given size.
func StartTerminal(cmd core.Command, cols, rows int) (Terminal, error) {
	return startTerminal(cmd, cols, rows)
}
