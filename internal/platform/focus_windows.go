//go:build windows

package platform

import (
	"context"
	"fmt"
	"time"
)

const (
	swRestore               = 9
	winActivateTimeout      = 500 * time.Millisecond
	winActivatePollInterval = 10 * time.Millisecond
)

var (
	procSetForegroundWindow = user32DLL.NewProc("SetForegroundWindow")
	procIsIconic            = user32DLL.NewProc("IsIconic")
	procIsWindow            = user32DLL.NewProc("IsWindow")
	procShowWindowAsync     = user32DLL.NewProc("ShowWindowAsync")
)

// ActivateApp brings the window recorded in app.Handle back to the foreground and waits until it is,
// so a simulated paste that follows is delivered to it rather than to ClipHub.
func (p *WindowsSystemProvider) ActivateApp(ctx context.Context, app *ActiveAppInfo) error {
	if app == nil || app.Handle == 0 {
		return nil
	}
	hwnd := uintptr(app.Handle)
	if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
		return fmt.Errorf("activate window %#x: window no longer exists", hwnd)
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindowAsync.Call(hwnd, swRestore)
	}
	// ClipHub owns the foreground at this point (its window was just focused), which is what
	// Windows requires for SetForegroundWindow to succeed.
	if ok, _, err := procSetForegroundWindow.Call(hwnd); ok == 0 {
		return fmt.Errorf("activate window %#x: %v", hwnd, err)
	}
	deadline := time.Now().Add(winActivateTimeout)
	for {
		fg, _, _ := procGetForegroundWindow.Call()
		if fg == hwnd {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("activate window %#x: timed out waiting for focus", hwnd)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(winActivatePollInterval):
		}
	}
}
