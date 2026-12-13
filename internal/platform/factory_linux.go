//go:build linux

package platform

// NewProviders constructs the Linux implementations of all platform provider interfaces.
func NewProviders() (ClipboardProvider, HotkeyProvider, InputProvider, SystemProvider, error) {
	clip := NewLinuxClipboardProvider()
	hk := NewLinuxHotkeyProvider()
	inp := NewLinuxInputProvider(clip)
	sys := NewLinuxSystemProvider()
	return clip, hk, inp, sys, nil
}
