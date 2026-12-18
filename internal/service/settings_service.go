package service

import (
	"context"
	"log"
	"runtime"

	"github.com/wefantasy/cliphub/internal/domain"
)

// PlatformInfo describes the host OS and whether accessibility permissions are granted.
type PlatformInfo struct {
	OS                   string `json:"os"`
	AccessibilityGranted bool   `json:"accessibilityGranted"`
}

// SettingsService exposes application settings and host platform metadata to the frontend.
type SettingsService struct {
	c *Container
}

// GetSettings loads persisted application settings and reflects the live incognito state.
func (s *SettingsService) GetSettings() (*domain.AppSettings, error) {
	settings, err := s.c.settingsRepo.GetSettings(context.Background())
	if err != nil {
		return nil, err
	}
	if s.c.clipSvc != nil {
		settings.Privacy.IncognitoMode = s.c.clipSvc.IsIncognito()
	}
	return &settings, nil
}

// SaveSettings persists application settings, updates the clipboard service, syncs global hotkeys,
// and updates login startup registration when changed.
func (s *SettingsService) SaveSettings(settings domain.AppSettings) (*domain.AppSettings, error) {
	ctx := context.Background()
	prev, err := s.c.settingsRepo.GetSettings(ctx)
	if err != nil {
		prev = domain.DefaultAppSettings()
	}

	saved, err := s.c.settingsRepo.SaveSettings(ctx, settings)
	if err != nil {
		return nil, err
	}

	if s.c.clipSvc != nil {
		s.c.clipSvc.UpdateSettings(saved)
	}

	if err := s.c.SyncAppHotkeys(saved.Hotkeys); err != nil {
		log.Printf("cliphub: sync global hotkeys: %v", err)
	}

	if s.c.systemProv != nil && saved.Startup.LaunchAtLogin != prev.Startup.LaunchAtLogin {
		if err := s.c.systemProv.SetLaunchAtLogin(ctx, saved.Startup.LaunchAtLogin); err != nil {
			log.Printf("cliphub: set launch at login (%v): %v", saved.Startup.LaunchAtLogin, err)
		}
	}

	if saved.Appearance.ShowTrayIcon != prev.Appearance.ShowTrayIcon {
		s.c.notifyTrayVisibility(saved.Appearance.ShowTrayIcon)
	}

	if saved.Appearance.Language != prev.Appearance.Language {
		s.c.notifyLanguage(saved.Appearance.Language)
	}

	if saved.Startup.CheckUpdates && !prev.Startup.CheckUpdates && s.c.autoCheckUpdates && s.c.getUpdateStatus() == nil {
		go func() {
			if _, err := s.c.checkForUpdates(context.Background()); err != nil {
				log.Printf("cliphub: check updates: %v", err)
			}
		}()
	}

	return &saved, nil
}

// GetPlatformInfo reports the current OS and accessibility permission status.
func (s *SettingsService) GetPlatformInfo() PlatformInfo {
	granted := false
	if s.c.systemProv != nil {
		granted = s.c.systemProv.IsAccessibilityGranted(context.Background())
	}
	return PlatformInfo{
		OS:                   runtime.GOOS,
		AccessibilityGranted: granted,
	}
}

// RequestAccessibility triggers the OS accessibility permission prompt where supported
// and returns the updated PlatformInfo.
func (s *SettingsService) RequestAccessibility() PlatformInfo {
	granted := false
	if s.c.systemProv != nil {
		granted = s.c.systemProv.RequestAccessibility(context.Background())
	}
	return PlatformInfo{
		OS:                   runtime.GOOS,
		AccessibilityGranted: granted,
	}
}

// OpenAccessibilitySettings opens the OS settings page for accessibility permissions where supported.
func (s *SettingsService) OpenAccessibilitySettings() error {
	if s.c.systemProv == nil {
		return nil
	}
	return s.c.systemProv.OpenAccessibilitySettings(context.Background())
}
