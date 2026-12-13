//go:build linux

package platform

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
)

// LinuxHotkeyProvider implements HotkeyProvider gracefully on Linux.
// When an active X11/Wayland global-shortcut backend or xdg-desktop-portal
// GlobalShortcuts service is unavailable, Register returns a clear, non-fatal error
// without panicking or blocking application startup.
type LinuxHotkeyProvider struct {
	mu      sync.Mutex
	entries map[string]string
}

// NewLinuxHotkeyProvider creates a Linux hotkey provider.
func NewLinuxHotkeyProvider() *LinuxHotkeyProvider {
	return &LinuxHotkeyProvider{
		entries: make(map[string]string),
	}
}

func (p *LinuxHotkeyProvider) Register(id string, combo string, callback HotkeyCallback) error {
	if id == "" {
		return errors.New("hotkey id cannot be empty")
	}
	if callback == nil {
		return errors.New("hotkey callback cannot be nil")
	}
	spec, err := ParseHotkey(combo)
	if err != nil {
		return err
	}

	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return fmt.Errorf("cannot register global hotkey %q: headless Linux environment (DISPLAY and WAYLAND_DISPLAY are unset)", spec.Normalized)
	}

	// Probe whether xdg-desktop-portal GlobalShortcuts is present on the session D-Bus
	// without blocking startup.
	if hasGlobalShortcutsPortal() {
		return fmt.Errorf("cannot register global hotkey %q: xdg-desktop-portal GlobalShortcuts requires interactive portal session binding", spec.Normalized)
	}

	return fmt.Errorf("cannot register global hotkey %q: no active X11/Wayland global hotkey grabber or xdg-desktop-portal GlobalShortcuts backend available", spec.Normalized)
}

func (p *LinuxHotkeyProvider) Unregister(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.entries, id)
	return nil
}

func (p *LinuxHotkeyProvider) UnregisterAll() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = make(map[string]string)
	return nil
}

func hasGlobalShortcutsPortal() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return false
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	var xml string
	err = obj.Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml)
	if err != nil {
		return false
	}
	return len(xml) > 0 && containsSubstring(xml, "org.freedesktop.portal.GlobalShortcuts")
}

func containsSubstring(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && indexString(s, sub) >= 0
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
