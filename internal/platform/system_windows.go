//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winRunRegPath  = `Software\Microsoft\Windows\CurrentVersion\Run`
	winRunValueKey = "ClipHub"
	swShowNormal   = 1
)

var procShellExecuteW = shell32DLL.NewProc("ShellExecuteW")

// WindowsSystemProvider implements SystemProvider for Windows.
type WindowsSystemProvider struct{}

// NewWindowsSystemProvider creates a Windows system provider.
func NewWindowsSystemProvider() *WindowsSystemProvider {
	return &WindowsSystemProvider{}
}

func (p *WindowsSystemProvider) OpenURL(ctx context.Context, rawURL string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(rawURL) == "" {
		return errors.New("url cannot be empty")
	}
	return shellExecuteOpen(rawURL, "")
}

func (p *WindowsSystemProvider) LaunchApp(ctx context.Context, target string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("application target cannot be empty")
	}

	cmd := exec.CommandContext(ctx, target, args...)
	if err := cmd.Start(); err == nil {
		return nil
	}

	var params string
	if len(args) > 0 {
		quoted := make([]string, len(args))
		for i, a := range args {
			quoted[i] = quoteWindowsArg(a)
		}
		params = strings.Join(quoted, " ")
	}
	return shellExecuteOpen(target, params)
}

func (p *WindowsSystemProvider) SetLaunchAtLogin(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, winRunRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Windows Run registry key: %w", err)
	}
	defer key.Close()

	if !enabled {
		err := key.DeleteValue(winRunValueKey)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	return key.SetStringValue(winRunValueKey, `"`+exePath+`"`)
}

func (p *WindowsSystemProvider) IsAccessibilityGranted(ctx context.Context) bool {
	return ctx.Err() == nil
}

func (p *WindowsSystemProvider) RequestAccessibility(ctx context.Context) bool {
	return p.IsAccessibilityGranted(ctx)
}

func (p *WindowsSystemProvider) OpenAccessibilitySettings(ctx context.Context) error {
	return ctx.Err()
}

func shellExecuteOpen(file, params string) error {
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var paramsPtr uintptr
	if params != "" {
		pUTF16, err := windows.UTF16PtrFromString(params)
		if err != nil {
			return err
		}
		paramsPtr = uintptr(unsafe.Pointer(pUTF16))
	}

	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		paramsPtr,
		0,
		swShowNormal,
	)
	if ret <= 32 {
		return fmt.Errorf("ShellExecuteW(%q) failed (code=%d): %w", file, ret, callErr)
	}
	return nil
}

func quoteWindowsArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	return `"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`
}
