//go:build windows

package platform

// NewProviders constructs the Windows implementations of all platform provider interfaces.
func NewProviders() (ClipboardProvider, HotkeyProvider, InputProvider, SystemProvider, error) {
	clip := NewWindowsClipboardProvider()
	hk := NewWindowsHotkeyProvider()
	inp := NewWindowsInputProvider(clip)
	sys := NewWindowsSystemProvider()
	return clip, hk, inp, sys, nil
}
