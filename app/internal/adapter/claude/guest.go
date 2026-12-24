package claude

import (
	"fmt"
	"runtime"

	"github.com/harvey-withington/uncli/app/internal/core"
)

// GuestInstaller fetches the CLI's Linux build (core.GuestAdapter), kept
// beside the Windows one's folder. Alpine runs the build made for musl.
func (a *Adapter) GuestInstaller(system string) (core.Installer, error) {
	platform := DetectPlatform("linux", runtime.GOARCH)
	switch system {
	case core.GuestUbuntu:
	case core.GuestAlpine:
		platform += "-musl"
	default:
		return nil, fmt.Errorf("Claude Code has no build for %s", system)
	}
	i := NewInstaller(a.installer.Dir + "-" + platform)
	i.BaseURL, i.Client, i.Platform = a.installer.BaseURL, a.installer.Client, platform
	return i, nil
}

// GuestSignIn: a container signs the CLI in with a token, or the account
// (the app's container sign-in). The token is from claude setup-token.
func (a *Adapter) GuestSignIn() core.GuestSignIn {
	return core.GuestSignIn{TokenEnv: "CLAUDE_CODE_OAUTH_TOKEN"}
}

// InGuest: the CLI keeps its state in the container's home folder, so what
// it's started with is the same there.
func (a *Adapter) InGuest(core.GuestPlace) core.Adapter { return a }
