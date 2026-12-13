package platform

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
)

// ModifierMask represents platform-independent modifier keys in a hotkey combination.
type ModifierMask uint32

const (
	ModCtrl ModifierMask = 1 << iota
	ModAlt
	ModShift
	ModSuper
)

// HotkeySpec represents a parsed and normalized global hotkey combination.
type HotkeySpec struct {
	Modifiers  ModifierMask
	Key        string
	Normalized string
}

var (
	// ErrEmptyHotkey indicates an empty hotkey string was supplied.
	ErrEmptyHotkey = errors.New("hotkey combination cannot be empty")
	// ErrInvalidHotkey indicates a malformed or unsupported hotkey combination.
	ErrInvalidHotkey = errors.New("invalid hotkey combination")
)

var specialKeyAliases = map[string]string{
	"space":       "Space",
	"spacebar":    "Space",
	" ":           "Space",
	"enter":       "Enter",
	"return":      "Enter",
	"tab":         "Tab",
	"escape":      "Escape",
	"esc":         "Escape",
	"backspace":   "Backspace",
	"back":        "Backspace",
	"delete":      "Delete",
	"del":         "Delete",
	"insert":      "Insert",
	"ins":         "Insert",
	"home":        "Home",
	"end":         "End",
	"pageup":      "PageUp",
	"pgup":        "PageUp",
	"pagedown":    "PageDown",
	"pgdn":        "PageDown",
	"up":          "Up",
	"arrowup":     "Up",
	"down":        "Down",
	"arrowdown":   "Down",
	"left":        "Left",
	"arrowleft":   "Left",
	"right":       "Right",
	"arrowright":  "Right",
	"capslock":    "CapsLock",
	"printscreen": "PrintScreen",
	"prtsc":       "PrintScreen",
	"minus":       "-",
	"-":           "-",
	"equal":       "=",
	"equals":      "=",
	"=":           "=",
	"comma":       ",",
	",":           ",",
	"period":      ".",
	".":           ".",
	"slash":       "/",
	"/":           "/",
	"backslash":   `\`,
	`\`:           `\`,
	"semicolon":   ";",
	";":           ";",
	"quote":       "'",
	"'":           "'",
	"bracketleft": "[",
	"[":           "[",
	"bracketright": "]",
	"]":           "]",
	"backquote":   "`",
	"grave":       "`",
	"`":           "`",
}

// ParseHotkey parses and normalizes a hotkey combination string such as
// "Alt+V", "Cmd+Shift+V", "Ctrl+Shift+V", "Super+1", "F1", "Space", etc.
func ParseHotkey(combo string) (HotkeySpec, error) {
	trimmed := strings.TrimSpace(combo)
	if trimmed == "" {
		return HotkeySpec{}, ErrEmptyHotkey
	}

	parts := splitHotkeyParts(trimmed)
	if len(parts) == 0 {
		return HotkeySpec{}, ErrEmptyHotkey
	}

	var mods ModifierMask
	var key string

	for i, rawPart := range parts {
		token := strings.TrimSpace(rawPart)
		if token == "" {
			return HotkeySpec{}, fmt.Errorf("%w: empty token in %q", ErrInvalidHotkey, combo)
		}

		if mod, ok := parseModifier(token); ok {
			if i == len(parts)-1 {
				return HotkeySpec{}, fmt.Errorf("%w: missing key after modifier in %q", ErrInvalidHotkey, combo)
			}
			mods |= mod
			continue
		}

		if i != len(parts)-1 {
			return HotkeySpec{}, fmt.Errorf("%w: unknown modifier %q in %q", ErrInvalidHotkey, token, combo)
		}

		normKey, ok := normalizeKey(token)
		if !ok {
			return HotkeySpec{}, fmt.Errorf("%w: unsupported key %q in %q", ErrInvalidHotkey, token, combo)
		}
		key = normKey
	}

	if key == "" {
		return HotkeySpec{}, fmt.Errorf("%w: missing key in %q", ErrInvalidHotkey, combo)
	}

	return HotkeySpec{
		Modifiers:  mods,
		Key:        key,
		Normalized: formatNormalizedHotkey(mods, key),
	}, nil
}

// splitHotkeyParts splits on '+' while preserving a literal '+' key if escaped/trailing,
// though rejecting malformed empty segments like "Ctrl++" -> wait: "Ctrl++" has "+" as final key?
// Let's handle "Ctrl++" cleanly as ["Ctrl", "+"]? No, '+' isn't in standard keys unless Equal/Plus,
// so standard split on '+' catches trailing '+' as empty token.
func splitHotkeyParts(s string) []string {
	return strings.Split(s, "+")
}

func parseModifier(token string) (ModifierMask, bool) {
	switch strings.ToLower(token) {
	case "ctrl", "control", "ctl":
		return ModCtrl, true
	case "alt", "option", "opt":
		return ModAlt, true
	case "shift":
		return ModShift, true
	case "super", "cmd", "command", "meta", "win", "windows":
		return ModSuper, true
	case "cmdorctrl", "commandorcontrol":
		if runtime.GOOS == "darwin" {
			return ModSuper, true
		}
		return ModCtrl, true
	default:
		return 0, false
	}
}

func normalizeKey(token string) (string, bool) {
	if len(token) == 1 {
		ch := token[0]
		if ch >= 'a' && ch <= 'z' {
			return strings.ToUpper(token), true
		}
		if ch >= 'A' && ch <= 'Z' {
			return token, true
		}
		if ch >= '0' && ch <= '9' {
			return token, true
		}
	}

	lower := strings.ToLower(token)
	if mapped, ok := specialKeyAliases[lower]; ok {
		return mapped, true
	}

	// Support F1..F24
	if strings.HasPrefix(lower, "f") && len(lower) >= 2 && len(lower) <= 3 {
		n := 0
		valid := true
		for i := 1; i < len(lower); i++ {
			c := lower[i]
			if c < '0' || c > '9' {
				valid = false
				break
			}
			n = n*10 + int(c-'0')
		}
		if valid && n >= 1 && n <= 24 {
			return fmt.Sprintf("F%d", n), true
		}
	}

	return "", false
}

func formatNormalizedHotkey(mods ModifierMask, key string) string {
	var parts []string
	if mods&ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ModSuper != 0 {
		parts = append(parts, "Super")
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

// IsSpecialKey reports whether a normalized key name is a non-character control/navigation/function key.
func IsSpecialKey(normalizedKey string) bool {
	if strings.HasPrefix(normalizedKey, "F") && len(normalizedKey) >= 2 {
		return true
	}
	switch normalizedKey {
	case "Space", "Enter", "Tab", "Escape", "Backspace", "Delete", "Insert",
		"Home", "End", "PageUp", "PageDown", "Up", "Down", "Left", "Right",
		"CapsLock", "PrintScreen":
		return true
	default:
		return false
	}
}
