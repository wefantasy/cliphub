package automation

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
	"github.com/wefantasy/cliphub/internal/runner"
)

type mockCommandRepo struct {
	mu       sync.Mutex
	commands []domain.Command
}

func (m *mockCommandRepo) ListCommands(ctx context.Context) ([]domain.Command, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Command, len(m.commands))
	copy(out, m.commands)
	return out, nil
}

type mockHotkeyProvider struct {
	mu        sync.Mutex
	callbacks map[string]platform.HotkeyCallback
	combos    map[string]string
}

func newMockHotkeyProvider() *mockHotkeyProvider {
	return &mockHotkeyProvider{
		callbacks: make(map[string]platform.HotkeyCallback),
		combos:    make(map[string]string),
	}
}

func (m *mockHotkeyProvider) Register(id string, combo string, callback platform.HotkeyCallback) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks[id] = callback
	m.combos[id] = combo
	return nil
}

func (m *mockHotkeyProvider) Unregister(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.callbacks, id)
	delete(m.combos, id)
	return nil
}

func (m *mockHotkeyProvider) UnregisterAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = make(map[string]platform.HotkeyCallback)
	m.combos = make(map[string]string)
	return nil
}

func (m *mockHotkeyProvider) Trigger(id string) {
	m.mu.Lock()
	cb := m.callbacks[id]
	combo := m.combos[id]
	m.mu.Unlock()
	if cb != nil {
		cb(id, combo)
	}
}

func TestHotkeySyncAndDispatch(t *testing.T) {
	repo := &mockCommandRepo{
		commands: []domain.Command{
			{
				ID:      "cmd-1",
				Name:    "Date Snippet",
				Kind:    domain.CommandKindSnippet,
				Content: "hello",
				Enabled: true,
				Triggers: []domain.TriggerRule{
					{ID: "r1", Type: domain.TriggerTypeHotkey, Enabled: true, Hotkey: "Alt+1"},
				},
			},
			{
				ID:      "cmd-disabled",
				Name:    "Disabled",
				Kind:    domain.CommandKindSnippet,
				Enabled: false,
				Triggers: []domain.TriggerRule{
					{ID: "r2", Type: domain.TriggerTypeHotkey, Enabled: true, Hotkey: "Alt+2"},
				},
			},
		},
	}

	hotkeys := newMockHotkeyProvider()
	// Pre-existing app hotkey not owned by Engine must remain untouched!
	_ = hotkeys.Register("app:toggle", "Alt+V", func(id, combo string) {})

	r := runner.NewRunner(nil, nil, nil, nil)
	eng := NewEngine(repo, r, hotkeys, nil)

	var triggered []string
	eng.SetHotkeyHandler(func(ctx context.Context, cmd domain.Command) {
		triggered = append(triggered, cmd.ID)
	})

	if err := eng.ReloadCommands(context.Background()); err != nil {
		t.Fatalf("ReloadCommands failed: %v", err)
	}

	if _, ok := hotkeys.combos["app:toggle"]; !ok {
		t.Fatal("expected app:toggle hotkey to remain registered")
	}
	if hotkeys.combos["cmd:cmd-1:r1"] != "Alt+1" {
		t.Fatalf("expected cmd:cmd-1:r1 registered with Alt+1, got %#v", hotkeys.combos)
	}
	if _, ok := hotkeys.combos["cmd:cmd-disabled:r2"]; ok {
		t.Fatal("disabled command hotkey should not be registered")
	}

	hotkeys.Trigger("cmd:cmd-1:r1")
	if len(triggered) != 1 || triggered[0] != "cmd-1" {
		t.Fatalf("expected cmd-1 triggered, got %#v", triggered)
	}

	// Update commands -> old cmd hotkey must be unregistered, new one registered.
	repo.mu.Lock()
	repo.commands = []domain.Command{
		{
			ID:      "cmd-3",
			Name:    "New",
			Kind:    domain.CommandKindSnippet,
			Enabled: true,
			Triggers: []domain.TriggerRule{
				{ID: "r3", Type: domain.TriggerTypeHotkey, Enabled: true, Hotkey: "Ctrl+Shift+K"},
			},
		},
	}
	repo.mu.Unlock()

	if err := eng.ReloadCommands(context.Background()); err != nil {
		t.Fatalf("ReloadCommands failed: %v", err)
	}
	if _, ok := hotkeys.combos["cmd:cmd-1:r1"]; ok {
		t.Fatal("old hotkey cmd:cmd-1:r1 should have been unregistered")
	}
	if hotkeys.combos["cmd:cmd-3:r3"] != "Ctrl+Shift+K" {
		t.Fatalf("new hotkey not registered: %#v", hotkeys.combos)
	}
}

func TestKeywordRewriteWithoutLoop(t *testing.T) {
	repo := &mockCommandRepo{
		commands: []domain.Command{
			{
				ID:         "rewrite-utm",
				Name:       "Strip Tracking Params",
				Kind:       domain.CommandKindScript,
				ScriptLang: domain.ScriptLangJavaScript,
				OutputMode: "rewrite",
				Enabled:    true,
				Content:    `cliphub.clipboard.replace(/([?&])utm_[^=&]+=[^&]*/g, '$1').replace(/[?&]+$/, '')`,
				Triggers: []domain.TriggerRule{
					{
						ID:           "rw-1",
						Type:         domain.TriggerTypeKeywordRewrite,
						Enabled:      true,
						ContentTypes: []domain.ContentType{domain.ContentTypeText},
						Keyword:      "utm_",
						Pattern:      `^https?://`,
						AutoPaste:    true,
					},
				},
			},
		},
	}

	r := runner.NewRunner(nil, nil, nil, nil)
	var rewrites []struct {
		text      string
		autoPaste bool
	}

	var eng *Engine
	eng = NewEngine(repo, r, nil, func(ctx context.Context, newText string, autoPaste bool) error {
		rewrites = append(rewrites, struct {
			text      string
			autoPaste bool
		}{newText, autoPaste})
		// Simulate what happens if a clipboard change event fires back for the rewritten text!
		eng.HandleClipboardChange(ctx, domain.ClipboardItem{
			ContentType: domain.ContentTypeText,
			TextContent: newText,
		})
		return nil
	})
	eng.SetCooldown(50 * time.Millisecond)

	if err := eng.ReloadCommands(context.Background()); err != nil {
		t.Fatalf("ReloadCommands failed: %v", err)
	}

	// Non-matching item (no utm_ keyword) should not trigger rewrite.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType: domain.ContentTypeText,
		TextContent: "https://example.com/page",
	})
	if len(rewrites) != 0 {
		t.Fatalf("expected 0 rewrites for non-matching URL, got %#v", rewrites)
	}

	// Matching item should rewrite once and not loop.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType: domain.ContentTypeText,
		TextContent: "https://example.com/page?utm_source=x",
	})
	if len(rewrites) != 1 {
		t.Fatalf("expected exactly 1 rewrite, got %d: %#v", len(rewrites), rewrites)
	}
	if rewrites[0].text != "https://example.com/page" || !rewrites[0].autoPaste {
		t.Fatalf("unexpected rewrite payload: %#v", rewrites[0])
	}

	// Re-feeding the rewritten output immediately must be suppressed.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType: domain.ContentTypeText,
		TextContent: "https://example.com/page",
	})
	if len(rewrites) != 1 {
		t.Fatalf("expected suppressed loop, got %d rewrites", len(rewrites))
	}
}

func TestClipboardChangeFilteringAndPanicRecovery(t *testing.T) {
	repo := &mockCommandRepo{
		commands: []domain.Command{
			{
				ID:      "cc-match",
				Name:    "Upper on Notes",
				Kind:    domain.CommandKindTemplate,
				Content: "{{clipboard_upper}}",
				Enabled: true,
				Triggers: []domain.TriggerRule{
					{
						ID:           "r-match",
						Type:         domain.TriggerTypeClipboardChange,
						Enabled:      true,
						ContentTypes: []domain.ContentType{domain.ContentTypeText},
						SourceApps:   []string{"Notes"},
						Pattern:      `^todo:`,
					},
				},
			},
			{
				ID:      "cc-panic",
				Name:    "Panicking Observer Target",
				Kind:    domain.CommandKindSnippet,
				Content: "ok",
				Enabled: true,
				Triggers: []domain.TriggerRule{
					{
						ID:      "r-panic",
						Type:    domain.TriggerTypeClipboardChange,
						Enabled: true,
						Keyword: "trigger-panic",
					},
				},
			},
		},
	}

	r := runner.NewRunner(nil, nil, nil, nil)
	eng := NewEngine(repo, r, nil, nil)
	eng.SetCooldown(0)

	var mu sync.Mutex
	var results []*domain.ExecutionResult
	eng.SetOnExecuted(func(ctx context.Context, cmd domain.Command, res *domain.ExecutionResult) {
		if cmd.ID == "cc-panic" {
			panic("simulated observer panic")
		}
		mu.Lock()
		results = append(results, res)
		mu.Unlock()
	})

	if err := eng.ReloadCommands(context.Background()); err != nil {
		t.Fatalf("ReloadCommands failed: %v", err)
	}

	// Wrong source app -> filtered out.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType:   domain.ContentTypeText,
		TextContent:   "todo: buy milk",
		SourceApp:     "com.apple.Safari",
		SourceAppName: "Safari",
	})
	eng.Wait()
	if len(results) != 0 {
		t.Fatalf("expected 0 executions for Safari, got %d", len(results))
	}

	// Wrong content type -> filtered out.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType:   domain.ContentTypeImage,
		TextContent:   "todo: buy milk",
		SourceApp:     "com.apple.Notes",
		SourceAppName: "Notes",
	})
	eng.Wait()
	if len(results) != 0 {
		t.Fatalf("expected 0 executions for Image, got %d", len(results))
	}

	// Matching source app, content type, and regex -> executes asynchronously.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType:   domain.ContentTypeText,
		TextContent:   "todo: buy milk",
		SourceApp:     "com.apple.Notes",
		SourceAppName: "Notes",
	})
	eng.Wait()

	mu.Lock()
	if len(results) != 1 || results[0].Output != "TODO: BUY MILK" {
		mu.Unlock()
		t.Fatalf("expected async execution output 'TODO: BUY MILK', got %#v", results)
	}
	mu.Unlock()

	// Panic in async handler is recovered cleanly without crashing the test/process.
	eng.HandleClipboardChange(context.Background(), domain.ClipboardItem{
		ContentType: domain.ContentTypeText,
		TextContent: "trigger-panic",
	})
	eng.Wait()
}
