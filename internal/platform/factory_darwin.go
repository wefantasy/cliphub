//go:build darwin

package platform

// NewProviders constructs the macOS implementations of all platform provider interfaces.
func NewProviders() (ClipboardProvider, HotkeyProvider, InputProvider, SystemProvider, error) {
	clip := NewDarwinClipboardProvider()
	hk := NewDarwinHotkeyProvider()
	inp := NewDarwinInputProvider(clip)
	sys := NewDarwinSystemProvider()
	return clip, hk, inp, sys, nil
}
