package assets

import (
	_ "embed"
	"runtime"
)

var (
	//go:embed icons/app-icon-512.png
	appIcon512 []byte

	//go:embed icons/app-icon-256.png
	appIcon256 []byte

	//go:embed icons/tray-darwin-template.png
	trayDarwinTemplate []byte

	//go:embed icons/tray-darwin-template-incognito.png
	trayDarwinTemplateIncognito []byte

	//go:embed icons/tray-windows.ico
	trayWindows []byte

	//go:embed icons/tray-windows-incognito.ico
	trayWindowsIncognito []byte

	//go:embed icons/tray-linux.png
	trayLinux []byte

	//go:embed icons/tray-linux-incognito.png
	trayLinuxIncognito []byte
)

// AppIcon returns the application icon sized for the current operating system.
func AppIcon() []byte {
	return AppIconForOS(runtime.GOOS)
}

// AppIconForOS returns the application icon sized for the given GOOS value.
func AppIconForOS(goos string) []byte {
	if goos == "darwin" {
		return appIcon512
	}
	return appIcon256
}

// TrayIcon returns the system tray icon for the current OS and incognito state.
func TrayIcon(incognito bool) []byte {
	return TrayIconForOS(runtime.GOOS, incognito)
}

// TrayIconForOS returns the system tray icon for the given GOOS and incognito state.
func TrayIconForOS(goos string, incognito bool) []byte {
	switch goos {
	case "darwin":
		if incognito {
			return trayDarwinTemplateIncognito
		}
		return trayDarwinTemplate
	case "windows":
		if incognito {
			return trayWindowsIncognito
		}
		return trayWindows
	default:
		if incognito {
			return trayLinuxIncognito
		}
		return trayLinux
	}
}

// IsTemplateTrayOS reports whether the given GOOS renders tray icons as macOS template images.
func IsTemplateTrayOS(goos string) bool {
	return goos == "darwin"
}
