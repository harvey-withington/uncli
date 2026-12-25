package bridge

import "github.com/harvey-withington/uncli/app/internal/app"

// FileLink is a link to a file of a session's for the window to show: a
// picture, sound or video on the File tab.
func (a *App) FileLink(sessionID, path string) (string, error) {
	return a.remote.WindowFileLink(sessionID, path)
}

// ArtifactLink is a link to an artifact for the window to show.
func (a *App) ArtifactLink(sessionID string, ref app.ArtifactRef) string {
	return a.remote.WindowArtifactLink(sessionID, ref)
}
