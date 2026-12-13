//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// parseWindowID parses a decimal ("67108871") or hex ("0x4000007") window id; 0 when invalid.
func parseWindowID(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	id, err := strconv.ParseUint(s, 0, 64)
	if err != nil {
		return 0
	}
	return id
}

// ActivateApp refocuses the window recorded in app.Handle using the compositor / X11 tool that
// produced it, so a simulated paste that follows reaches it rather than ClipHub.
func (p *LinuxSystemProvider) ActivateApp(ctx context.Context, app *ActiveAppInfo) error {
	if app == nil || app.Handle == 0 {
		return nil
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("hyprctl"); err == nil {
			addr := fmt.Sprintf("address:0x%x", app.Handle)
			return exec.CommandContext(ctx, "hyprctl", "dispatch", "focuswindow", addr).Run()
		}
		if _, err := exec.LookPath("swaymsg"); err == nil {
			sel := fmt.Sprintf("[con_id=%d] focus", app.Handle)
			return exec.CommandContext(ctx, "swaymsg", sel).Run()
		}
	}
	if _, err := exec.LookPath("xdotool"); err == nil {
		id := strconv.FormatUint(app.Handle, 10)
		return exec.CommandContext(ctx, "xdotool", "windowactivate", "--sync", id).Run()
	}
	if _, err := exec.LookPath("wmctrl"); err == nil {
		id := fmt.Sprintf("0x%x", app.Handle)
		return exec.CommandContext(ctx, "wmctrl", "-i", "-a", id).Run()
	}
	return ErrAppActivationUnsupported
}
