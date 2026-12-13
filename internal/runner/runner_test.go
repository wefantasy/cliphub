package runner

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
)

type mockInputProvider struct {
	mu           sync.Mutex
	selection    string
	captureCalls int
	simulatedSeq []string
}

func (m *mockInputProvider) SimulatePaste(ctx context.Context) error { return nil }

func (m *mockInputProvider) SimulateKeys(ctx context.Context, sequence string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.simulatedSeq = append(m.simulatedSeq, sequence)
	return nil
}

func (m *mockInputProvider) CaptureSelection(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.captureCalls++
	return m.selection, nil
}

type mockSystemProvider struct {
	openedURLs   []string
	launchedApps []string
}

func (m *mockSystemProvider) OpenURL(ctx context.Context, rawURL string) error {
	m.openedURLs = append(m.openedURLs, rawURL)
	return nil
}

func (m *mockSystemProvider) LaunchApp(ctx context.Context, target string, args ...string) error {
	m.launchedApps = append(m.launchedApps, target)
	return nil
}

func (m *mockSystemProvider) SetLaunchAtLogin(ctx context.Context, enabled bool) error { return nil }
func (m *mockSystemProvider) IsAccessibilityGranted(ctx context.Context) bool          { return true }
func (m *mockSystemProvider) RequestAccessibility(ctx context.Context) bool            { return true }
func (m *mockSystemProvider) OpenAccessibilitySettings(ctx context.Context) error      { return nil }
func (m *mockSystemProvider) ActivateApp(ctx context.Context, app *platform.ActiveAppInfo) error {
	return nil
}

type mockOutputDriver struct {
	pasted   []string
	copied   []string
	rewrote  []string
	notified []string
}

func (m *mockOutputDriver) Paste(ctx context.Context, text string) error {
	m.pasted = append(m.pasted, text)
	return nil
}

func (m *mockOutputDriver) Copy(ctx context.Context, text string) error {
	m.copied = append(m.copied, text)
	return nil
}

func (m *mockOutputDriver) Rewrite(ctx context.Context, text string) error {
	m.rewrote = append(m.rewrote, text)
	return nil
}

func (m *mockOutputDriver) Notify(ctx context.Context, title, message string) error {
	m.notified = append(m.notified, title+":"+message)
	return nil
}

type mockLogStore struct {
	mu   sync.Mutex
	logs []*domain.ExecutionLog
}

func (m *mockLogStore) AppendLog(ctx context.Context, log *domain.ExecutionLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logs = append(m.logs, log)
	return nil
}

func TestExecuteSnippetAndOutputModes(t *testing.T) {
	out := &mockOutputDriver{}
	logs := &mockLogStore{}
	r := NewRunner(nil, nil, out, logs)

	res, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:         "cmd-1",
			Name:       "Greeting",
			Kind:       domain.CommandKindSnippet,
			Content:    "Best regards,\nTeam",
			OutputMode: "paste",
		},
		ClipboardText: "ignored",
		TriggerType:   domain.TriggerTypeManual,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Status != domain.ExecutionStatusSuccess || res.Output != "Best regards,\nTeam" {
		t.Fatalf("unexpected result: %#v", res)
	}
	if len(out.pasted) != 1 || out.pasted[0] != "Best regards,\nTeam" {
		t.Fatalf("expected paste output, got %#v", out.pasted)
	}
	if len(logs.logs) != 1 || logs.logs[0].CommandID != "cmd-1" {
		t.Fatalf("expected 1 execution log, got %#v", logs.logs)
	}
}

func TestExecuteTemplateWithLazySelection(t *testing.T) {
	input := &mockInputProvider{selection: "highlighted"}
	out := &mockOutputDriver{}
	r := NewRunner(input, nil, out, nil)
	r.SetNow(func() time.Time {
		return time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	})

	// Without {{selection}}: CaptureSelection should NOT be called.
	res, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:         "tpl-1",
			Kind:       domain.CommandKindTemplate,
			Content:    "{{date}} {{clipboard_trim}} {{input:tag}}",
			OutputMode: "copy",
		},
		ClipboardText: "  hello  ",
		FormValues:    map[string]string{"tag": "v1"},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Output != "2026-11-26 hello v1" {
		t.Fatalf("got %q, want %q", res.Output, "2026-11-26 hello v1")
	}
	if input.captureCalls != 0 {
		t.Fatalf("expected 0 capture calls, got %d", input.captureCalls)
	}

	// With {{selection}}: CaptureSelection called once.
	res, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:      "tpl-2",
			Kind:    domain.CommandKindTemplate,
			Content: "Quote: {{selection}} ({{selection}})",
		},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Output != "Quote: highlighted (highlighted)" {
		t.Fatalf("got %q", res.Output)
	}
	if input.captureCalls != 1 {
		t.Fatalf("expected 1 capture call, got %d", input.captureCalls)
	}
}

func TestExecuteEmbeddedGojaJS(t *testing.T) {
	input := &mockInputProvider{selection: "selected-js"}
	r := NewRunner(input, nil, nil, nil)

	// Case 1: console.log output + cliphub object + lazy selection not triggered.
	res, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:         "js-1",
			Kind:       domain.CommandKindScript,
			ScriptLang: domain.ScriptLangJavaScript,
			Content: `
				const data = JSON.parse(cliphub.clipboard);
				console.log(JSON.stringify(data, null, 2));
				console.log("app=" + cliphub.sourceApp + ",env=" + cliphub.readEnv("CLIPHUB_INPUT_ENV_NAME"));
			`,
		},
		ClipboardText: `{"a":1}`,
		SourceApp:     "com.apple.Terminal",
		FormValues:    map[string]string{"env-name": "prod"},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	want := "{\n  \"a\": 1\n}\napp=com.apple.Terminal,env=prod"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}
	if input.captureCalls != 0 {
		t.Fatalf("expected 0 capture calls when selection unused, got %d", input.captureCalls)
	}

	// Case 2: returns last expression value when stdout is empty, and accesses lazy cliphub.selection.
	res, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:          "js-2",
			Kind:        domain.CommandKindScript,
			ScriptLang:  domain.ScriptLangJavaScript,
			RuntimeMode: "embedded",
			Content:     `cliphub.selection.toUpperCase() + ":" + cliphub.vars.suffix`,
		},
		FormValues: map[string]string{"suffix": "ok"},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Output != "SELECTED-JS:ok" {
		t.Fatalf("got %q, want %q", res.Output, "SELECTED-JS:ok")
	}
	if input.captureCalls != 1 {
		t.Fatalf("expected 1 capture call, got %d", input.captureCalls)
	}

	// Case 3: embedded JS timeout.
	res, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:             "js-timeout",
			Kind:           domain.CommandKindScript,
			ScriptLang:     domain.ScriptLangJavaScript,
			TimeoutSeconds: 1,
			Content:        `while (true) {}`,
		},
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if res.Status != domain.ExecutionStatusTimeout {
		t.Fatalf("expected ExecutionStatusTimeout, got %q (err=%v)", res.Status, err)
	}
}

func TestExecuteShellScriptAndTimeout(t *testing.T) {
	r := NewRunner(nil, nil, nil, nil)

	res, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:         "sh-1",
			Kind:       domain.CommandKindScript,
			ScriptLang: domain.ScriptLangShell,
			Content:    `INPUT=$(cat); printf "%s|%s|%s" "$INPUT" "$CLIPHUB_SOURCE_APP" "$CLIPHUB_INPUT_GREETING"`,
		},
		ClipboardText: "stdin-data",
		SourceApp:     "Code",
		FormValues:    map[string]string{"greeting": "hi"},
	})
	if err != nil {
		t.Fatalf("Execute shell failed: %v (err=%s)", err, res.Error)
	}
	if res.Output != "stdin-data|Code|hi" {
		t.Fatalf("got %q, want %q", res.Output, "stdin-data|Code|hi")
	}

	// Timeout test.
	res, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:             "sh-timeout",
			Kind:           domain.CommandKindScript,
			ScriptLang:     domain.ScriptLangShell,
			TimeoutSeconds: 1,
			Content:        `sleep 5`,
		},
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if res.Status != domain.ExecutionStatusTimeout {
		t.Fatalf("expected timeout status, got %q (%v)", res.Status, res.Error)
	}
}

func TestExecuteHTTPAction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("X-Token") != "secret-123" {
			t.Fatalf("expected X-Token header, got %q", r.Header.Get("X-Token"))
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"q":"hello"}` {
			t.Fatalf("unexpected body: %s", string(body))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	out := &mockOutputDriver{}
	r := NewRunner(nil, nil, out, nil)
	r.SetHTTPClient(srv.Client())

	res, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:           "http-1",
			Kind:         domain.CommandKindAction,
			ActionKind:   domain.ActionKindHTTP,
			ActionMethod: "POST",
			ActionTarget: srv.URL + "/items/{{input:id}}",
			ActionHeaders: map[string]string{
				"X-Token": "{{input:token}}",
			},
			ActionBody: `{"q":"{{clipboard_trim}}"}`,
			OutputMode: "copy",
		},
		ClipboardText: "  hello  ",
		FormValues: map[string]string{
			"id":    "42",
			"token": "secret-123",
		},
	})
	if err != nil {
		t.Fatalf("HTTP action failed: %v (err=%s)", err, res.Error)
	}
	if res.Output != `{"ok":true}` {
		t.Fatalf("got %q, want %q", res.Output, `{"ok":true}`)
	}
	if len(out.copied) != 1 || out.copied[0] != `{"ok":true}` {
		t.Fatalf("expected copied response, got %#v", out.copied)
	}

	// Verify 404 returns error status and preserves response body.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer errSrv.Close()

	res, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:           "http-404",
			Kind:         domain.CommandKindAction,
			ActionKind:   domain.ActionKindHTTP,
			ActionTarget: errSrv.URL,
		},
	})
	if err == nil {
		t.Fatal("expected error for HTTP 404")
	}
	if res.Status != domain.ExecutionStatusError || res.ExitCode != 404 || res.Output != "not found" {
		t.Fatalf("unexpected 404 result: %#v", res)
	}
}

func TestExecuteSystemAndInputActions(t *testing.T) {
	input := &mockInputProvider{}
	sys := &mockSystemProvider{}
	r := NewRunner(input, sys, nil, nil)

	_, err := r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:           "act-url",
			Kind:         domain.CommandKindAction,
			ActionKind:   domain.ActionKindOpenURL,
			ActionTarget: "https://example.com/?q={{clipboard_trim}}",
		},
		ClipboardText: " test ",
	})
	if err != nil {
		t.Fatalf("open_url failed: %v", err)
	}
	if len(sys.openedURLs) != 1 || sys.openedURLs[0] != "https://example.com/?q=test" {
		t.Fatalf("unexpected openedURLs: %#v", sys.openedURLs)
	}

	_, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:           "act-app",
			Kind:         domain.CommandKindAction,
			ActionKind:   domain.ActionKindLaunchApp,
			ActionTarget: "Terminal",
		},
	})
	if err != nil {
		t.Fatalf("launch_app failed: %v", err)
	}
	if len(sys.launchedApps) != 1 || sys.launchedApps[0] != "Terminal" {
		t.Fatalf("unexpected launchedApps: %#v", sys.launchedApps)
	}

	_, err = r.Execute(context.Background(), ExecutionRequest{
		Command: domain.Command{
			ID:           "act-keys",
			Kind:         domain.CommandKindAction,
			ActionKind:   domain.ActionKindSimulateKeys,
			ActionTarget: "{{clipboard_upper}}",
		},
		ClipboardText: "abc",
	})
	if err != nil {
		t.Fatalf("simulate_keys failed: %v", err)
	}
	if len(input.simulatedSeq) != 1 || input.simulatedSeq[0] != "ABC" {
		t.Fatalf("unexpected simulatedSeq: %#v", input.simulatedSeq)
	}
}
