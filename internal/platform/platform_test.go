package platform

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestParseHotkey(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantNorm   string
		wantMods   ModifierMask
		wantKey    string
		wantErr    bool
		darwinOnly bool
	}{
		{
			name:     "Alt+V",
			input:    "Alt+V",
			wantNorm: "Alt+V",
			wantMods: ModAlt,
			wantKey:  "V",
		},
		{
			name:     "lowercase and spaces",
			input:    "  ctrl + shift + v ",
			wantNorm: "Ctrl+Shift+V",
			wantMods: ModCtrl | ModShift,
			wantKey:  "V",
		},
		{
			name:     "Cmd+Shift+V",
			input:    "Cmd+Shift+V",
			wantNorm: "Shift+Super+V",
			wantMods: ModShift | ModSuper,
			wantKey:  "V",
		},
		{
			name:     "Option alias",
			input:    "Option+Space",
			wantNorm: "Alt+Space",
			wantMods: ModAlt,
			wantKey:  "Space",
		},
		{
			name:     "Super+1",
			input:    "Super+1",
			wantNorm: "Super+1",
			wantMods: ModSuper,
			wantKey:  "1",
		},
		{
			name:     "Win+0",
			input:    "Win+0",
			wantNorm: "Super+0",
			wantMods: ModSuper,
			wantKey:  "0",
		},
		{
			name:     "Function key F1",
			input:    "F1",
			wantNorm: "F1",
			wantMods: 0,
			wantKey:  "F1",
		},
		{
			name:     "Function key F12 with modifiers",
			input:    "Control+Alt+f12",
			wantNorm: "Ctrl+Alt+F12",
			wantMods: ModCtrl | ModAlt,
			wantKey:  "F12",
		},
		{
			name:     "Return alias to Enter",
			input:    "Cmd+Return",
			wantNorm: "Super+Enter",
			wantMods: ModSuper,
			wantKey:  "Enter",
		},
		{
			name:     "Tab key",
			input:    "Shift+Tab",
			wantNorm: "Shift+Tab",
			wantMods: ModShift,
			wantKey:  "Tab",
		},
		{
			name:     "Escape alias",
			input:    "Esc",
			wantNorm: "Escape",
			wantMods: 0,
			wantKey:  "Escape",
		},
		{
			name:    "Empty",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "Trailing plus",
			input:   "Ctrl+",
			wantErr: true,
		},
		{
			name:    "Modifier only",
			input:   "Ctrl+Shift",
			wantErr: true,
		},
		{
			name:    "Unknown modifier",
			input:   "Hyper+V",
			wantErr: true,
		},
		{
			name:    "Unsupported key",
			input:   "Ctrl+FooBar",
			wantErr: true,
		},
		{
			name:    "F25 out of range",
			input:   "F25",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := ParseHotkey(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseHotkey(%q) expected error, got %+v", tc.input, spec)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseHotkey(%q) unexpected error: %v", tc.input, err)
			}
			if spec.Normalized != tc.wantNorm || spec.Modifiers != tc.wantMods || spec.Key != tc.wantKey {
				t.Fatalf("ParseHotkey(%q) = %+v, want norm=%q mods=%v key=%q",
					tc.input, spec, tc.wantNorm, tc.wantMods, tc.wantKey)
			}
		})
	}

	t.Run("CmdOrCtrl", func(t *testing.T) {
		spec, err := ParseHotkey("CmdOrCtrl+K")
		if err != nil {
			t.Fatalf("ParseHotkey(CmdOrCtrl+K) failed: %v", err)
		}
		if runtime.GOOS == "darwin" && spec.Modifiers != ModSuper {
			t.Fatalf("expected ModSuper on darwin, got %v", spec.Modifiers)
		}
		if runtime.GOOS != "darwin" && spec.Modifiers != ModCtrl {
			t.Fatalf("expected ModCtrl on %s, got %v", runtime.GOOS, spec.Modifiers)
		}
	})

	t.Run("Empty error sentinel", func(t *testing.T) {
		_, err := ParseHotkey("")
		if !errors.Is(err, ErrEmptyHotkey) {
			t.Fatalf("expected ErrEmptyHotkey, got %v", err)
		}
	})
}

func TestCFHTMLRoundTripAndParse(t *testing.T) {
	fragment := `<b>Hello, 世界!</b><span>test</span>`
	formatted := FormatCFHTML(fragment)

	if !strings.Contains(formatted, "Version:0.9\r\n") {
		t.Fatalf("missing CF_HTML Version header: %q", formatted)
	}
	if !strings.Contains(formatted, "<!--StartFragment-->"+fragment+"<!--EndFragment-->") {
		t.Fatalf("missing fragment markers: %q", formatted)
	}

	parsed := ParseCFHTML(formatted)
	if parsed != fragment {
		t.Fatalf("ParseCFHTML() = %q, want %q", parsed, fragment)
	}

	t.Run("Fallback markers when offsets omitted", func(t *testing.T) {
		raw := "Version:0.9\r\n<html><body><!--StartFragment--><i>Marker</i><!--EndFragment--></body></html>"
		if got := ParseCFHTML(raw); got != "<i>Marker</i>" {
			t.Fatalf("got %q, want <i>Marker</i>", got)
		}
	})

	t.Run("Fallback StartHTML/EndHTML when fragment offsets absent", func(t *testing.T) {
		raw := "Version:0.9\r\nStartHTML:0000000037\r\nEndHTML:0000000054\r\n<p>PlainHTML</p>"
		raw = "Version:0.9\r\nStartHTML:0000000059\r\nEndHTML:0000000075\r\n<p>PlainHTML</p>"
		got := ParseCFHTML(raw)
		if got != "<p>PlainHTML</p>" {
			t.Fatalf("got %q, want <p>PlainHTML</p>", got)
		}
	})
}

func TestURIListParseAndFormat(t *testing.T) {
	raw := strings.Join([]string{
		"# comment line",
		"file:///tmp/hello%20world.txt",
		"file://localhost/Users/test/doc.pdf",
		"https://example.com/ignored",
		"file:///tmp/hello%20world.txt", // duplicate
		"file:///C:/Users/alice/My%20File.png",
		"",
	}, "\r\n")

	paths := ParseURIList(raw)
	want := []string{
		"/tmp/hello world.txt",
		"/Users/test/doc.pdf",
		"C:/Users/alice/My File.png",
	}

	if len(paths) != len(want) {
		t.Fatalf("ParseURIList len = %d (%v), want %d (%v)", len(paths), paths, len(want), want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("paths[%d] = %q, want %q", i, paths[i], want[i])
		}
	}

	formatted := FormatURIList([]string{"/tmp/hello world.txt", "/var/log/a.log"})
	roundTrip := ParseURIList(formatted)
	if len(roundTrip) != 2 || roundTrip[0] != "/tmp/hello world.txt" || roundTrip[1] != "/var/log/a.log" {
		t.Fatalf("FormatURIList round-trip failed: formatted=%q roundTrip=%v", formatted, roundTrip)
	}
}

func TestNewProvidersInstantiation(t *testing.T) {
	clip, hk, inp, sys, err := NewProviders()
	if err != nil {
		t.Fatalf("NewProviders() error: %v", err)
	}
	if clip == nil || hk == nil || inp == nil || sys == nil {
		t.Fatalf("NewProviders() returned nil provider: clip=%v hk=%v inp=%v sys=%v", clip, hk, inp, sys)
	}

	ctx := context.Background()
	if _, err := clip.ChangeToken(ctx); err != nil {
		t.Fatalf("ChangeToken failed: %v", err)
	}
	if app, err := clip.ActiveApp(ctx); err != nil || app == nil {
		t.Fatalf("ActiveApp failed: app=%v err=%v", app, err)
	}
	_ = sys.IsAccessibilityGranted(ctx)
}
