package template

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
)

func TestParsePreservesNonMatchingBraces(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single braces and json",
			input:    `{"key": "{{date}}", "other": {123}}`,
			expected: `{"key": "2026-11-26", "other": {123}}`,
		},
		{
			name:     "unclosed double brace",
			input:    "hello {{world and {{date}}",
			expected: "hello {{world and 2026-11-26",
		},
		{
			name:     "empty double brace",
			input:    "empty {{}} end",
			expected: "empty {{}} end",
		},
		{
			name:     "unknown placeholder preserved",
			input:    "keep {{unknown_var}} intact",
			expected: "keep {{unknown_var}} intact",
		},
		{
			name:     "multiline unclosed brace",
			input:    "{{line1\n{{date}}",
			expected: "{{line1\n2026-11-26",
		},
	}

	fixedNow := time.Date(2026, 11, 26, 15, 4, 5, 123000000, time.UTC)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := Resolve(context.Background(), tc.input, ResolveContext{
				Now: func() time.Time { return fixedNow },
			})
			if err != nil {
				t.Fatalf("Resolve failed: %v", err)
			}
			if got != tc.expected {
				t.Fatalf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestResolveDateTimeVariables(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 9, 5, 7, 456000000, time.UTC)
	ctx := ResolveContext{
		Now: func() time.Time { return fixedNow },
	}

	tpl := strings.Join([]string{
		"date={{date}}",
		"time={{time}}",
		"dt={{datetime}}",
		"moment={{datetime:YYYY-MM-DD HH:mm:ss}}",
		"moment2={{datetime:YYYY/MM/DD hh:mm A}}",
		"go={{datetime:2006-01-02 15:04:05}}",
		"go2={{datetime:Mon, 02 Jan 2006}}",
		"ts={{timestamp}}",
		"tsms={{timestamp_ms}}",
		"y={{year}}",
		"m={{month}}",
		"d={{day}}",
		"wd={{weekday}}",
	}, "|")

	got, vars, err := Resolve(context.Background(), tpl, ctx)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	want := strings.Join([]string{
		"date=2026-11-26",
		"time=09:05:07",
		"dt=2026-11-26 09:05:07",
		"moment=2026-11-26 09:05:07",
		"moment2=2026/11/26 09:05 AM",
		"go=2026-11-26 09:05:07",
		"go2=Thu, 26 Nov 2026",
		"ts=" + strconv.FormatInt(fixedNow.Unix(), 10),
		"tsms=" + strconv.FormatInt(fixedNow.UnixMilli(), 10),
		"y=2026",
		"m=11",
		"d=26",
		"wd=Thursday",
	}, "|")

	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if vars["date"] != "2026-11-26" || vars["weekday"] != "Thursday" {
		t.Fatalf("unexpected resolved vars: %#v", vars)
	}
}

func TestResolveClipboardVariables(t *testing.T) {
	got, vars, err := Resolve(
		context.Background(),
		"[{{clipboard}}][{{clipboard_html}}][{{clipboard_trim}}][{{clipboard_upper}}][{{clipboard_lower}}]",
		ResolveContext{
			ClipboardText: "  Hello World  ",
			ClipboardHTML: "<b>Hello</b>",
		},
	)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	want := "[  Hello World  ][<b>Hello</b>][Hello World][  HELLO WORLD  ][  hello world  ]"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if vars["clipboard_trim"] != "Hello World" {
		t.Fatalf("unexpected clipboard_trim var: %q", vars["clipboard_trim"])
	}
}

func TestLazySelectionFetcher(t *testing.T) {
	calls := 0
	fetcher := func(ctx context.Context) (string, error) {
		calls++
		return "selected text", nil
	}

	// Not used -> fetcher must NOT be invoked.
	got, _, err := Resolve(context.Background(), "plain {{clipboard}}", ResolveContext{
		ClipboardText:    "clip",
		SelectionFetcher: fetcher,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "plain clip" {
		t.Fatalf("got %q, want %q", got, "plain clip")
	}
	if calls != 0 {
		t.Fatalf("expected 0 selection calls, got %d", calls)
	}

	// Used multiple times -> fetcher invoked exactly once.
	got, vars, err := Resolve(context.Background(), "{{selection}} / {{selection}}", ResolveContext{
		SelectionFetcher: fetcher,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "selected text / selected text" {
		t.Fatalf("got %q, want %q", got, "selected text / selected text")
	}
	if calls != 1 {
		t.Fatalf("expected 1 selection call, got %d", calls)
	}
	if vars["selection"] != "selected text" {
		t.Fatalf("expected selection in resolved vars, got %#v", vars)
	}

	// Fetcher error propagates when selection is used.
	errFetcher := func(ctx context.Context) (string, error) {
		return "", errors.New("capture failed")
	}
	_, _, err = Resolve(context.Background(), "{{selection}}", ResolveContext{
		SelectionFetcher: errFetcher,
	})
	if err == nil {
		t.Fatal("expected error from selection fetcher")
	}
}

func TestResolveRandomVariables(t *testing.T) {
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	alphaNumRe := regexp.MustCompile(`^[A-Za-z0-9]+$`)

	for i := 0; i < 20; i++ {
		got, vars, err := Resolve(context.Background(), "{{uuid}}|{{random}}|{{random:5-10}}|{{random:-3-2}}|{{random_str}}|{{random_str:20}}", ResolveContext{})
		if err != nil {
			t.Fatalf("Resolve failed: %v", err)
		}
		parts := strings.Split(got, "|")
		if len(parts) != 6 {
			t.Fatalf("unexpected parts: %v", parts)
		}
		if !uuidRe.MatchString(parts[0]) {
			t.Fatalf("invalid uuid: %q", parts[0])
		}
		defRand, err := strconv.Atoi(parts[1])
		if err != nil || defRand < 0 || defRand > 100 {
			t.Fatalf("default random out of range [0,100]: %q", parts[1])
		}
		ranged, err := strconv.Atoi(parts[2])
		if err != nil || ranged < 5 || ranged > 10 {
			t.Fatalf("ranged random out of range [5,10]: %q", parts[2])
		}
		negRanged, err := strconv.Atoi(parts[3])
		if err != nil || negRanged < -3 || negRanged > 2 {
			t.Fatalf("negative ranged random out of range [-3,2]: %q", parts[3])
		}
		if len(parts[4]) != 12 || !alphaNumRe.MatchString(parts[4]) {
			t.Fatalf("invalid default random_str: %q", parts[4])
		}
		if len(parts[5]) != 20 || !alphaNumRe.MatchString(parts[5]) {
			t.Fatalf("invalid sized random_str: %q", parts[5])
		}
		if vars["uuid"] != parts[0] {
			t.Fatalf("missing uuid in vars: %#v", vars)
		}
	}

	if _, _, err := Resolve(context.Background(), "{{random:10-5}}", ResolveContext{}); err == nil {
		t.Fatal("expected error for invalid random range 10-5")
	}
	if _, _, err := Resolve(context.Background(), "{{random_str:0}}", ResolveContext{}); err == nil {
		t.Fatal("expected error for invalid random_str:0")
	}
}

func TestResolveInputsAndExtractFormFields(t *testing.T) {
	cmd := domain.Command{
		Content:      "Hello {{input:topic|Topic|text|General}} and {{input:env|Environment|select|prod|dev,staging,prod}}",
		ActionTarget: "https://api.example.com/{{input:topic}}?token={{input:token|API Token|text}}",
		ActionBody:   `{"notes":"{{input:notes|Notes|textarea}}"}`,
		ActionHeaders: map[string]string{
			"X-Region": "{{input:region|Region|select|us-east|us-east,eu-west}}",
		},
		Fields: []domain.FormField{
			{
				Name:        "topic",
				Label:       "Custom Topic Label",
				Type:        domain.FormFieldText,
				Required:    true,
				Placeholder: "Enter topic",
			},
		},
	}

	fields := ExtractFormFields(cmd)
	if len(fields) != 5 {
		t.Fatalf("expected 5 deduplicated fields, got %d: %#v", len(fields), fields)
	}

	// Explicit field stays first and retains Required/Placeholder/Label while inheriting DefaultValue from placeholder.
	if fields[0].Name != "topic" || fields[0].Label != "Custom Topic Label" || !fields[0].Required || fields[0].DefaultValue != "General" {
		t.Fatalf("unexpected merged topic field: %#v", fields[0])
	}
	if fields[1].Name != "env" || fields[1].Type != domain.FormFieldSelect || len(fields[1].Options) != 3 {
		t.Fatalf("unexpected env field: %#v", fields[1])
	}
	if fields[2].Name != "token" || fields[2].Label != "API Token" {
		t.Fatalf("unexpected token field: %#v", fields[2])
	}
	if fields[3].Name != "notes" || fields[3].Type != domain.FormFieldTextarea {
		t.Fatalf("unexpected notes field: %#v", fields[3])
	}
	if fields[4].Name != "region" || fields[4].DefaultValue != "us-east" {
		t.Fatalf("unexpected region field: %#v", fields[4])
	}

	// Resolve with partial FormValues (falls back to placeholder defaults).
	resolved, vars, err := Resolve(context.Background(), cmd.Content, ResolveContext{
		FormValues: map[string]string{
			"topic": "Release",
		},
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if resolved != "Hello Release and prod" {
		t.Fatalf("got %q, want %q", resolved, "Hello Release and prod")
	}
	if vars["input:topic"] != "Release" || vars["input:env"] != "prod" {
		t.Fatalf("unexpected resolved input vars: %#v", vars)
	}
}
