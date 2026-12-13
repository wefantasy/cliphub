//go:build linux

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// LinuxInputProvider implements InputProvider using xdotool (X11) or wtype/ydotool (Wayland).
type LinuxInputProvider struct {
	clip ClipboardProvider
}

// NewLinuxInputProvider creates a Linux synthetic input provider.
func NewLinuxInputProvider(clip ClipboardProvider) *LinuxInputProvider {
	return &LinuxInputProvider{clip: clip}
}

func (p *LinuxInputProvider) SimulatePaste(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.sendChord(ctx, HotkeySpec{Modifiers: ModCtrl, Key: "V", Normalized: "Ctrl+V"})
}

func (p *LinuxInputProvider) SimulateKeys(ctx context.Context, sequence string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sequence == "" {
		return nil
	}

	if spec, err := ParseHotkey(sequence); err == nil {
		if spec.Modifiers != 0 || IsSpecialKey(spec.Key) {
			return p.sendChord(ctx, spec)
		}
	}

	return p.typeText(ctx, sequence)
}

func (p *LinuxInputProvider) CaptureSelection(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.clip == nil {
		return "", errors.New("clipboard provider is not configured")
	}

	beforeToken, err := p.clip.ChangeToken(ctx)
	if err != nil {
		return "", err
	}
	saved, _ := p.clip.ReadAll(ctx)

	defer func() {
		restoreCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if saved != nil && len(saved.Types) > 0 {
			_ = p.clip.Write(restoreCtx, saved)
		} else {
			_ = p.clip.Clear(restoreCtx)
		}
	}()

	if err := p.sendChord(ctx, HotkeySpec{Modifiers: ModCtrl, Key: "C", Normalized: "Ctrl+C"}); err != nil {
		return "", err
	}

	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		tok, err := p.clip.ChangeToken(ctx)
		if err == nil && tok != beforeToken {
			payload, readErr := p.clip.ReadAll(ctx)
			if readErr != nil {
				return "", readErr
			}
			return payload.Text, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}

	return "", errors.New("timed out waiting for selection copy")
}

func (p *LinuxInputProvider) sendChord(ctx context.Context, spec HotkeySpec) error {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wtype"); err == nil {
			args := buildWtypeArgs(spec)
			return exec.CommandContext(ctx, "wtype", args...).Run()
		}
		if _, err := exec.LookPath("ydotool"); err == nil {
			if codes, ok := buildYdotoolKeyCodes(spec); ok {
				return exec.CommandContext(ctx, "ydotool", append([]string{"key"}, codes...)...).Run()
			}
		}
	}

	if _, err := exec.LookPath("xdotool"); err == nil {
		combo := buildXdotoolCombo(spec)
		return exec.CommandContext(ctx, "xdotool", "key", "--clearmodifiers", combo).Run()
	}

	return fmt.Errorf("no Linux input simulation tool found for %q (install xdotool on X11 or wtype/ydotool on Wayland)", spec.Normalized)
}

func (p *LinuxInputProvider) typeText(ctx context.Context, text string) error {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wtype"); err == nil {
			return exec.CommandContext(ctx, "wtype", "--", text).Run()
		}
		if _, err := exec.LookPath("ydotool"); err == nil {
			return exec.CommandContext(ctx, "ydotool", "type", "--", text).Run()
		}
	}
	if _, err := exec.LookPath("xdotool"); err == nil {
		return exec.CommandContext(ctx, "xdotool", "type", "--clearmodifiers", "--", text).Run()
	}
	return errors.New("no Linux input simulation tool found (install xdotool, wtype, or ydotool)")
}

func buildXdotoolCombo(spec HotkeySpec) string {
	var parts []string
	if spec.Modifiers&ModCtrl != 0 {
		parts = append(parts, "ctrl")
	}
	if spec.Modifiers&ModAlt != 0 {
		parts = append(parts, "alt")
	}
	if spec.Modifiers&ModShift != 0 {
		parts = append(parts, "shift")
	}
	if spec.Modifiers&ModSuper != 0 {
		parts = append(parts, "super")
	}
	parts = append(parts, linuxKeySym(spec.Key))
	return strings.Join(parts, "+")
}

func buildWtypeArgs(spec HotkeySpec) []string {
	var args []string
	var mods []string
	if spec.Modifiers&ModCtrl != 0 {
		mods = append(mods, "ctrl")
	}
	if spec.Modifiers&ModAlt != 0 {
		mods = append(mods, "alt")
	}
	if spec.Modifiers&ModShift != 0 {
		mods = append(mods, "shift")
	}
	if spec.Modifiers&ModSuper != 0 {
		mods = append(mods, "logo")
	}
	for _, m := range mods {
		args = append(args, "-M", m)
	}
	args = append(args, "-k", linuxKeySym(spec.Key))
	for i := len(mods) - 1; i >= 0; i-- {
		args = append(args, "-m", mods[i])
	}
	return args
}

func buildYdotoolKeyCodes(spec HotkeySpec) ([]string, bool) {
	// Linux input-event-codes.h keycodes for common modifiers + keys.
	keyCode, ok := linuxEvdevCode(spec.Key)
	if !ok {
		return nil, false
	}
	var modCodes []int
	if spec.Modifiers&ModCtrl != 0 {
		modCodes = append(modCodes, 29) // KEY_LEFTCTRL
	}
	if spec.Modifiers&ModAlt != 0 {
		modCodes = append(modCodes, 56) // KEY_LEFTALT
	}
	if spec.Modifiers&ModShift != 0 {
		modCodes = append(modCodes, 42) // KEY_LEFTSHIFT
	}
	if spec.Modifiers&ModSuper != 0 {
		modCodes = append(modCodes, 125) // KEY_LEFTMETA
	}

	var seq []string
	for _, mc := range modCodes {
		seq = append(seq, fmt.Sprintf("%d:1", mc))
	}
	seq = append(seq, fmt.Sprintf("%d:1", keyCode), fmt.Sprintf("%d:0", keyCode))
	for i := len(modCodes) - 1; i >= 0; i-- {
		seq = append(seq, fmt.Sprintf("%d:0", modCodes[i]))
	}
	return seq, true
}

func linuxKeySym(key string) string {
	switch key {
	case "Space":
		return "space"
	case "Enter":
		return "Return"
	case "Tab":
		return "Tab"
	case "Escape":
		return "Escape"
	case "Backspace":
		return "BackSpace"
	case "Delete":
		return "Delete"
	case "Insert":
		return "Insert"
	case "Home":
		return "Home"
	case "End":
		return "End"
	case "PageUp":
		return "Prior"
	case "PageDown":
		return "Next"
	case "Up", "Down", "Left", "Right":
		return key
	case "-":
		return "minus"
	case "=":
		return "equal"
	case ",":
		return "comma"
	case ".":
		return "period"
	case "/":
		return "slash"
	case `\`:
		return "backslash"
	case ";":
		return "semicolon"
	case "'":
		return "apostrophe"
	case "[":
		return "bracketleft"
	case "]":
		return "bracketright"
	case "`":
		return "grave"
	default:
		if len(key) == 1 {
			return strings.ToLower(key)
		}
		return key
	}
}

var linuxEvdevMap = map[string]int{
	"Escape": 1, "1": 2, "2": 3, "3": 4, "4": 5, "5": 6, "6": 7, "7": 8, "8": 9, "9": 10, "0": 11,
	"-": 12, "=": 13, "Backspace": 14, "Tab": 15,
	"Q": 16, "W": 17, "E": 18, "R": 19, "T": 20, "Y": 21, "U": 22, "I": 23, "O": 24, "P": 25, "[": 26, "]": 27, "Enter": 28,
	"A": 30, "S": 31, "D": 32, "F": 33, "G": 34, "H": 35, "J": 36, "K": 37, "L": 38, ";": 39, "'": 40, "`": 41,
	`\`: 43, "Z": 44, "X": 45, "C": 46, "V": 47, "B": 48, "N": 49, "M": 50, ",": 51, ".": 52, "/": 53,
	"Space": 57, "CapsLock": 58,
	"F1": 59, "F2": 60, "F3": 61, "F4": 62, "F5": 63, "F6": 64, "F7": 65, "F8": 66, "F9": 67, "F10": 68,
	"F11": 87, "F12": 88,
	"Home": 102, "Up": 103, "PageUp": 104, "Left": 105, "Right": 106, "End": 107, "Down": 108, "PageDown": 109, "Insert": 110, "Delete": 111,
}

func linuxEvdevCode(key string) (int, bool) {
	c, ok := linuxEvdevMap[key]
	return c, ok
}
