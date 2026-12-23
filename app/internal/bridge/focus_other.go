//go:build !windows

package bridge

// guardFocus is for WebView2 alone (focus_windows.go).
func guardFocus() {}
