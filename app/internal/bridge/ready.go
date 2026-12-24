package bridge

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/harvey-withington/uncli/app/internal/remote"
	"github.com/harvey-withington/uncli/app/internal/update"
)

// start turns Remote access on as it was, then says this UNCLI is up, for
// an update waiting to know (decision 0053). A copy on a data folder of its
// own (tests, wails dev) isn't the installed one, and says nothing.
func (a *App) start() {
	st := a.remote.Start()
	if os.Getenv("UNCLI_DATA_DIR") != "" {
		return
	}
	if dir, err := update.Dir(); err == nil {
		a.markReady(dir, st)
	}
}

func (a *App) markReady(dir string, st remote.Status) {
	a.marking.Lock()
	defer a.marking.Unlock()
	_ = update.MarkReady(dir, reachable(st))
}

// remoteChanged keeps what this UNCLI says of itself current: Tailscale may
// come up after UNCLI, and stop while it runs.
func (a *App) remoteChanged(st remote.Status) {
	a.Emit(EvtRemoteStatus, st)
	if os.Getenv("UNCLI_DATA_DIR") != "" || a.context() == nil {
		return
	}
	go func() {
		if dir, err := update.Dir(); err == nil {
			a.markReady(dir, a.remote.Status()) // as it is by now
		}
	}()
}

// reachable: Remote access is on the tailnet and its server answers.
func reachable(st remote.Status) bool {
	if st.State != remote.StateOn {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.Loopback+"/m/", nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK
}
