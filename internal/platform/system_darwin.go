//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation

#include <ApplicationServices/ApplicationServices.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static char *cliphubCopyMainBundleID(void) {
	CFBundleRef bundle = CFBundleGetMainBundle();
	if (bundle == NULL) {
		return NULL;
	}
	CFStringRef bid = CFBundleGetIdentifier(bundle);
	if (bid == NULL) {
		return NULL;
	}
	CFIndex len = CFStringGetLength(bid);
	CFIndex maxSize = CFStringGetMaximumSizeForEncoding(len, kCFStringEncodingUTF8) + 1;
	char *buf = (char *)malloc((size_t)maxSize);
	if (buf == NULL) {
		return NULL;
	}
	if (!CFStringGetCString(bid, buf, maxSize, kCFStringEncodingUTF8)) {
		free(buf);
		return NULL;
	}
	return buf;
}

static int cliphubIsAccessibilityTrusted(void) {
	return AXIsProcessTrusted() ? 1 : 0;
}

static int cliphubRequestAccessibilityTrust(void) {
	const void *keys[] = { kAXTrustedCheckOptionPrompt };
	const void *values[] = { kCFBooleanTrue };
	CFDictionaryRef options = CFDictionaryCreate(
		kCFAllocatorDefault,
		keys,
		values,
		1,
		&kCFTypeDictionaryKeyCallBacks,
		&kCFTypeDictionaryValueCallBacks
	);
	if (options == NULL) {
		return AXIsProcessTrusted() ? 1 : 0;
	}
	Boolean trusted = AXIsProcessTrustedWithOptions(options);
	CFRelease(options);
	return trusted ? 1 : 0;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	darwinLaunchAgentLabel         = "com.cliphub.app"
	darwinAccessibilitySettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"
)

// DarwinSystemProvider implements SystemProvider for macOS.
type DarwinSystemProvider struct {
	prompted atomic.Bool
}

// NewDarwinSystemProvider creates a macOS system provider.
func NewDarwinSystemProvider() *DarwinSystemProvider {
	return &DarwinSystemProvider{}
}

func (p *DarwinSystemProvider) OpenURL(ctx context.Context, rawURL string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(rawURL) == "" {
		return errors.New("url cannot be empty")
	}
	return exec.CommandContext(ctx, "open", rawURL).Run()
}

func (p *DarwinSystemProvider) LaunchApp(ctx context.Context, target string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("application target cannot be empty")
	}

	// If target points to an executable binary directly (not a .app bundle), start it directly.
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		cmd := exec.CommandContext(ctx, target, args...)
		return cmd.Start()
	}

	var openArgs []string
	if strings.Contains(target, ".") && !strings.Contains(target, "/") && !strings.HasSuffix(strings.ToLower(target), ".app") {
		openArgs = append(openArgs, "-b", target)
	} else {
		openArgs = append(openArgs, "-a", target)
	}
	if len(args) > 0 {
		openArgs = append(openArgs, "--args")
		openArgs = append(openArgs, args...)
	}

	cmd := exec.CommandContext(ctx, "open", openArgs...)
	if err := cmd.Run(); err != nil {
		// Fallback from -b to -a if a target with dots was actually an app name.
		if len(openArgs) >= 2 && openArgs[0] == "-b" {
			openArgs[0] = "-a"
			return exec.CommandContext(ctx, "open", openArgs...).Run()
		}
		return err
	}
	return nil
}

func (p *DarwinSystemProvider) SetLaunchAtLogin(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	plistPath := filepath.Join(home, "Library", "LaunchAgents", darwinLaunchAgentLabel+".plist")

	if !enabled {
		if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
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

	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, darwinLaunchAgentLabel, xmlEscape(exePath))

	return os.WriteFile(plistPath, []byte(plist), 0o644)
}

func (p *DarwinSystemProvider) IsAccessibilityGranted(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	return C.cliphubIsAccessibilityTrusted() != 0
}

func currentDarwinBundleID() string {
	cstr := C.cliphubCopyMainBundleID()
	if cstr == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cstr))
	return strings.TrimSpace(C.GoString(cstr))
}

func (p *DarwinSystemProvider) resetAccessibilityTCC(ctx context.Context) {
	bundleID := currentDarwinBundleID()
	if bundleID == "" {
		return
	}
	resetCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = exec.CommandContext(resetCtx, "/usr/bin/tccutil", "reset", "Accessibility", bundleID).Run()
}

func (p *DarwinSystemProvider) RequestAccessibility(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	if p.IsAccessibilityGranted(ctx) {
		return true
	}
	p.resetAccessibilityTCC(ctx)
	alreadyPrompted := p.prompted.Swap(true)
	granted := C.cliphubRequestAccessibilityTrust() != 0
	if !granted && alreadyPrompted {
		_ = p.OpenAccessibilitySettings(ctx)
	}
	return granted
}

func (p *DarwinSystemProvider) OpenAccessibilitySettings(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return p.OpenURL(ctx, darwinAccessibilitySettingsURL)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}
