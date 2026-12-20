package domain

import "time"

// ThemeMode selects the color theme used by the desktop UI.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// PasteBehavior controls what happens when a user activates a clipboard item.
type PasteBehavior string

const (
	PasteAndHide   PasteBehavior = "paste_and_hide"
	CopyOnly       PasteBehavior = "copy_only"
	PastePlainText PasteBehavior = "paste_plain_text"
)

// HotkeySettings defines global keyboard shortcuts managed by the application.
type HotkeySettings struct {
	ToggleWindow         string   `json:"toggleWindow"`
	ToggleCommandPalette string   `json:"toggleCommandPalette"`
	PasteAsPlainText     string   `json:"pasteAsPlainText"`
	PopPasteQueue        string   `json:"popPasteQueue"`
	ToggleIncognito      string   `json:"toggleIncognito"`
	QuickPasteSlots      []string `json:"quickPasteSlots,omitempty"`
}

// RetentionSettings controls clipboard history pruning, deduplication, and captured formats.
type RetentionSettings struct {
	MaxItems         int   `json:"maxItems"`
	MaxAgeDays       int   `json:"maxAgeDays"`
	MaxItemSizeBytes int64 `json:"maxItemSizeBytes"`
	KeepPinned       bool  `json:"keepPinned"`
	KeepFavorites    bool  `json:"keepFavorites"`
	Deduplicate      bool  `json:"deduplicate"`
	SaveImages       bool  `json:"saveImages"`
	SaveFiles        bool  `json:"saveFiles"`
	SaveHTML         bool  `json:"saveHtml"`
	SaveRTF          bool  `json:"saveRtf"`
}

// PrivacySettings configures incognito mode and exclusion filters for sensitive data.
type PrivacySettings struct {
	IncognitoMode           bool     `json:"incognitoMode"`
	IncognitoTimeoutMinutes int      `json:"incognitoTimeoutMinutes"`
	IgnoredApps             []string `json:"ignoredApps,omitempty"`
	SensitivePatterns       []string `json:"sensitivePatterns,omitempty"`
	IgnoreConcealedTypes    bool     `json:"ignoreConcealedTypes"`
	ClearOnExit             bool     `json:"clearOnExit"`
}

// AppearanceSettings controls UI presentation and localization preferences.
type AppearanceSettings struct {
	Theme         ThemeMode `json:"theme"`
	CompactMode   bool      `json:"compactMode"`
	ShowTrayIcon  bool      `json:"showTrayIcon"`
	ShowSourceApp bool      `json:"showSourceApp"`
	FontSize      int       `json:"fontSize"`
	UIScale       int       `json:"uiScale"`
	UIFont        string    `json:"uiFont"`
	MonoFont      string    `json:"monoFont"`
	Language      string    `json:"language"`
}

// StartupSettings configures OS login startup and update checks.
type StartupSettings struct {
	LaunchAtLogin  bool `json:"launchAtLogin"`
	StartMinimized bool `json:"startMinimized"`
	CheckUpdates   bool `json:"checkUpdates"`
}

// PasteSettings configures paste simulation and clipboard restoration timing.
type PasteSettings struct {
	DefaultBehavior            PasteBehavior `json:"defaultBehavior"`
	HideAfterAction            bool          `json:"hideAfterAction"`
	RestoreClipboardAfterPaste bool          `json:"restoreClipboardAfterPaste"`
	RestoreDelayMs             int           `json:"restoreDelayMs"`
	SimulatePasteDelayMs       int           `json:"simulatePasteDelayMs"`
	// RecordCommandOutput stores the clipboard content written by command paste/copy/rewrite in history.
	RecordCommandOutput bool `json:"recordCommandOutput"`
}

// AppSettings aggregates all user-configurable application settings.
type AppSettings struct {
	Hotkeys    HotkeySettings     `json:"hotkeys"`
	Retention  RetentionSettings  `json:"retention"`
	Privacy    PrivacySettings    `json:"privacy"`
	Appearance AppearanceSettings `json:"appearance"`
	Startup    StartupSettings    `json:"startup"`
	Paste      PasteSettings      `json:"paste"`
	UpdatedAt  time.Time          `json:"updatedAt"`
}

// DefaultAppSettings returns sensible baseline settings for a new ClipHub installation.
func DefaultAppSettings() AppSettings {
	return AppSettings{
		Hotkeys: HotkeySettings{
			ToggleWindow:         "Alt+X",
			ToggleCommandPalette: "Alt+Shift+V",
			PasteAsPlainText:     "Ctrl+Shift+V",
			PopPasteQueue:        "",
			ToggleIncognito:      "",
		},
		Retention: RetentionSettings{
			MaxItems:         1000,
			MaxAgeDays:       30,
			MaxItemSizeBytes: 10 * 1024 * 1024, // 10 MiB
			KeepPinned:       true,
			KeepFavorites:    true,
			Deduplicate:      true,
			SaveImages:       true,
			SaveFiles:        true,
			SaveHTML:         true,
			SaveRTF:          true,
		},
		Privacy: PrivacySettings{
			IncognitoMode:           false,
			IncognitoTimeoutMinutes: 30,
			IgnoredApps: []string{
				"com.1password.1password",
				"com.agilebits.onepassword7",
				"com.bitwarden.desktop",
				"com.apple.keychainaccess",
				"org.keepassxc.keepassxc",
			},
			SensitivePatterns:    []string{},
			IgnoreConcealedTypes: true,
			ClearOnExit:          false,
		},
		Appearance: AppearanceSettings{
			Theme:         ThemeSystem,
			CompactMode:   true,
			ShowTrayIcon:  true,
			ShowSourceApp: true,
			FontSize:      14,
			UIScale:       100,
			UIFont:        "",
			MonoFont:      "",
			Language:      "en",
		},
		Startup: StartupSettings{
			LaunchAtLogin:  false,
			StartMinimized: true,
			CheckUpdates:   true,
		},
		Paste: PasteSettings{
			DefaultBehavior:            CopyOnly,
			HideAfterAction:            true,
			RestoreClipboardAfterPaste: true,
			RestoreDelayMs:             300,
			SimulatePasteDelayMs:       50,
			RecordCommandOutput:        false,
		},
		UpdatedAt: time.Now().UTC(),
	}
}
