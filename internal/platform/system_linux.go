//go:build linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// LinuxSystemProvider implements SystemProvider for Linux desktops.
type LinuxSystemProvider struct{}

// NewLinuxSystemProvider creates a Linux system provider.
func NewLinuxSystemProvider() *LinuxSystemProvider {
	return &LinuxSystemProvider{}
}

func (p *LinuxSystemProvider) OpenURL(ctx context.Context, rawURL string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(rawURL) == "" {
		return errors.New("url cannot be empty")
	}
	return exec.CommandContext(ctx, "xdg-open", rawURL).Start()
}

func (p *LinuxSystemProvider) LaunchApp(ctx context.Context, target string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("application target cannot be empty")
	}

	if strings.HasSuffix(strings.ToLower(target), ".desktop") {
		if _, err := exec.LookPath("gtk-launch"); err == nil {
			return exec.CommandContext(ctx, "gtk-launch", target).Start()
		}
		return exec.CommandContext(ctx, "xdg-open", target).Start()
	}

	if _, err := exec.LookPath(target); err == nil {
		return exec.CommandContext(ctx, target, args...).Start()
	}
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		return exec.CommandContext(ctx, target, args...).Start()
	}

	return exec.CommandContext(ctx, "xdg-open", target).Start()
}

func (p *LinuxSystemProvider) SetLaunchAtLogin(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return fmt.Errorf("resolve config directory: %w", err)
		}
		configDir = filepath.Join(home, ".config")
	}
	desktopPath := filepath.Join(configDir, "autostart", "cliphub.desktop")

	if !enabled {
		if err := os.Remove(desktopPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}

	if err := os.MkdirAll(filepath.Dir(desktopPath), 0o755); err != nil {
		return err
	}

	entry := fmt.Sprintf(`[Desktop Entry]
Type=Application
Version=1.0
Name=ClipHub
Comment=Cross-platform clipboard history and command palette
Exec=%q
Terminal=false
Categories=Utility;
X-GNOME-Autostart-enabled=true
`, exePath)

	return os.WriteFile(desktopPath, []byte(entry), 0o644)
}

func (p *LinuxSystemProvider) IsAccessibilityGranted(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func (p *LinuxSystemProvider) RequestAccessibility(ctx context.Context) bool {
	return p.IsAccessibilityGranted(ctx)
}

func (p *LinuxSystemProvider) OpenAccessibilitySettings(ctx context.Context) error {
	return ctx.Err()
}
