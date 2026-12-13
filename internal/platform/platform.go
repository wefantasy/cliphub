package platform

import (
	"context"
	"errors"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
)

// ClipboardPayload represents multi-format clipboard contents read from or written to the OS pasteboard.
type ClipboardPayload struct {
	Text          string               `json:"text,omitempty"`
	HTML          string               `json:"html,omitempty"`
	RTF           string               `json:"rtf,omitempty"`
	Image         []byte               `json:"image,omitempty"`
	ImageFormat   string               `json:"imageFormat,omitempty"`
	Files         []domain.FileEntry   `json:"files,omitempty"`
	Types         []domain.ContentType `json:"types,omitempty"`
	Concealed     bool                 `json:"concealed,omitempty"`
	Transient     bool                 `json:"transient,omitempty"`
	SourceApp     string               `json:"sourceApp,omitempty"`
	SourceAppName string               `json:"sourceAppName,omitempty"`
	SourceTitle   string               `json:"sourceTitle,omitempty"`
}

// ActiveAppInfo identifies the currently focused foreground application.
type ActiveAppInfo struct {
	Identifier  string `json:"identifier"`
	Name        string `json:"name"`
	WindowTitle string `json:"windowTitle,omitempty"`
	PID         int    `json:"pid,omitempty"`
	// Handle is the platform window identifier of the focused window (an HWND on Windows), used to
	// restore focus without guessing by process id. Zero when unknown.
	Handle uint64 `json:"handle,omitempty"`
}

// ClipboardEvent is emitted when the system clipboard change counter advances.
type ClipboardEvent struct {
	ChangeToken int64            `json:"changeToken"`
	Payload     ClipboardPayload `json:"payload"`
	Timestamp   time.Time        `json:"timestamp"`
}

// ClipboardProvider abstracts OS-specific clipboard reading, writing, watching, and active-app detection.
type ClipboardProvider interface {
	// ReadAll reads all available representations (text, HTML, RTF, image, files) from the OS clipboard.
	ReadAll(ctx context.Context) (*ClipboardPayload, error)
	// Write sets one or more representations onto the OS clipboard.
	Write(ctx context.Context, payload *ClipboardPayload) error
	// Clear empties the OS clipboard.
	Clear(ctx context.Context) error
	// ChangeToken returns a monotonically changing token/counter for the current clipboard state.
	ChangeToken(ctx context.Context) (int64, error)
	// Watch monitors the OS clipboard at the given polling interval (or native event hook) and streams changes.
	Watch(ctx context.Context, interval time.Duration) (<-chan ClipboardEvent, error)
	// ActiveApp returns metadata about the currently focused foreground application.
	ActiveApp(ctx context.Context) (*ActiveAppInfo, error)
}

// HotkeyCallback is invoked when a registered global hotkey is pressed.
type HotkeyCallback func(id string, combo string)

// HotkeyProvider abstracts global system-wide hotkey registration across operating systems.
type HotkeyProvider interface {
	// Register binds a normalized hotkey combination (e.g. "Alt+V") to an identifier and callback.
	Register(id string, combo string, callback HotkeyCallback) error
	// Unregister removes a previously registered global hotkey by its identifier.
	Unregister(id string) error
	// UnregisterAll removes all global hotkeys registered through this provider.
	UnregisterAll() error
}

// InputProvider abstracts synthetic keyboard input and active-selection capture.
type InputProvider interface {
	// SimulatePaste sends the OS-standard paste shortcut (Cmd+V on macOS, Ctrl+V on Windows/Linux).
	SimulatePaste(ctx context.Context) error
	// SimulateKeys sends an arbitrary key sequence or shortcut chord to the focused application.
	SimulateKeys(ctx context.Context, sequence string) error
	// CaptureSelection copies the current selection in the foreground app while preserving and restoring the prior clipboard contents.
	CaptureSelection(ctx context.Context) (string, error)
}

// SystemProvider abstracts OS-level launcher, startup registration, and permission checks.
type SystemProvider interface {
	// OpenURL opens a URL using the operating system's default browser or handler.
	OpenURL(ctx context.Context, rawURL string) error
	// LaunchApp launches an application by path, bundle ID, or executable name with optional arguments.
	LaunchApp(ctx context.Context, target string, args ...string) error
	// SetLaunchAtLogin enables or disables starting the application automatically at user login.
	SetLaunchAtLogin(ctx context.Context, enabled bool) error
	// IsAccessibilityGranted reports whether input simulation / global key capture permissions are granted.
	IsAccessibilityGranted(ctx context.Context) bool
	// RequestAccessibility prompts the OS to grant accessibility / input-simulation permission
	// where supported (e.g. macOS AXIsProcessTrustedWithOptions) and reports whether it is granted.
	RequestAccessibility(ctx context.Context) bool
	// OpenAccessibilitySettings opens the OS settings pane for accessibility permissions where supported.
	OpenAccessibilitySettings(ctx context.Context) error
	// ActivateApp brings a previously focused application back to the foreground (best effort).
	ActivateApp(ctx context.Context, app *ActiveAppInfo) error
}

// ErrAppActivationUnsupported is returned by SystemProvider.ActivateApp when the platform or the
// session (e.g. some Wayland compositors) does not allow focus to be reassigned programmatically.
var ErrAppActivationUnsupported = errors.New("platform: activating another application is not supported")
