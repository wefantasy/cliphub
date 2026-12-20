package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
	"github.com/wefantasy/cliphub/internal/storage"
	"github.com/wefantasy/cliphub/internal/updater"
)

// --- Test Mocks ---

type mockClipboard struct {
	mu          sync.Mutex
	current     *platform.ClipboardPayload
	writes      []platform.ClipboardPayload
	watchCh     chan platform.ClipboardEvent
	changeToken int64
	activeApp   *platform.ActiveAppInfo
}

func newMockClipboard() *mockClipboard {
	return &mockClipboard{
		watchCh: make(chan platform.ClipboardEvent, 32),
	}
}

func (m *mockClipboard) ReadAll(context.Context) (*platform.ClipboardPayload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return &platform.ClipboardPayload{}, nil
	}
	cp := *m.current
	return &cp, nil
}

func (m *mockClipboard) Write(_ context.Context, payload *platform.ClipboardPayload) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *payload
	m.current = &cp
	m.writes = append(m.writes, cp)
	m.changeToken++
	return nil
}

func (m *mockClipboard) Clear(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = nil
	m.changeToken++
	return nil
}

func (m *mockClipboard) ChangeToken(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.changeToken, nil
}

func (m *mockClipboard) Watch(context.Context, time.Duration) (<-chan platform.ClipboardEvent, error) {
	return m.watchCh, nil
}

func (m *mockClipboard) setActiveApp(app *platform.ActiveAppInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activeApp = app
}

func (m *mockClipboard) ActiveApp(context.Context) (*platform.ActiveAppInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeApp == nil {
		return nil, nil
	}
	cp := *m.activeApp
	return &cp, nil
}

func (m *mockClipboard) Emit(p platform.ClipboardPayload) {
	m.mu.Lock()
	m.changeToken++
	tok := m.changeToken
	cp := p
	m.current = &cp
	m.mu.Unlock()
	m.watchCh <- platform.ClipboardEvent{
		ChangeToken: tok,
		Payload:     p,
		Timestamp:   time.Now().UTC(),
	}
}

func (m *mockClipboard) LastWrite() (platform.ClipboardPayload, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.writes) == 0 {
		return platform.ClipboardPayload{}, false
	}
	return m.writes[len(m.writes)-1], true
}

type mockHotkey struct {
	mu        sync.Mutex
	callbacks map[string]platform.HotkeyCallback
	combos    map[string]string
}

func newMockHotkey() *mockHotkey {
	return &mockHotkey{
		callbacks: make(map[string]platform.HotkeyCallback),
		combos:    make(map[string]string),
	}
}

func (m *mockHotkey) Register(id string, combo string, callback platform.HotkeyCallback) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks[id] = callback
	m.combos[id] = combo
	return nil
}

func (m *mockHotkey) Unregister(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.callbacks, id)
	delete(m.combos, id)
	return nil
}

func (m *mockHotkey) UnregisterAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callbacks = make(map[string]platform.HotkeyCallback)
	m.combos = make(map[string]string)
	return nil
}

func (m *mockHotkey) Trigger(id string) bool {
	m.mu.Lock()
	cb := m.callbacks[id]
	combo := m.combos[id]
	m.mu.Unlock()
	if cb == nil {
		return false
	}
	cb(id, combo)
	return true
}

func (m *mockHotkey) Has(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.combos[id]
	return c, ok
}

type mockInput struct {
	mu          sync.Mutex
	pasteEvents []string
	win         *mockWindow
	keys        []string
}

func (m *mockInput) SimulatePaste(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := "no-window"
	if m.win != nil {
		if m.win.IsVisible() {
			state = "visible"
		} else {
			state = "hidden"
		}
	}
	m.pasteEvents = append(m.pasteEvents, state)
	return nil
}

func (m *mockInput) SimulateKeys(_ context.Context, sequence string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys = append(m.keys, sequence)
	return nil
}

func (m *mockInput) CaptureSelection(context.Context) (string, error) {
	return "selected-text", nil
}

func (m *mockInput) PasteStates() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.pasteEvents...)
}

type mockSystem struct {
	mu                        sync.Mutex
	launchAtLogin             []bool
	accessibilityOK           bool
	requestAccessibilityCalls int
	openA11ySettingsCalls     int
	openedURLs                []string
	launchedApps              []string
	activatedApps             []string
}

func (m *mockSystem) OpenURL(_ context.Context, rawURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openedURLs = append(m.openedURLs, rawURL)
	return nil
}

func (m *mockSystem) LaunchApp(_ context.Context, target string, _ ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.launchedApps = append(m.launchedApps, target)
	return nil
}

func (m *mockSystem) SetLaunchAtLogin(_ context.Context, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.launchAtLogin = append(m.launchAtLogin, enabled)
	return nil
}

func (m *mockSystem) IsAccessibilityGranted(context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accessibilityOK
}

func (m *mockSystem) RequestAccessibility(context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requestAccessibilityCalls++
	return m.accessibilityOK
}

func (m *mockSystem) OpenAccessibilitySettings(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.openA11ySettingsCalls++
	return nil
}

func (m *mockSystem) RequestAccessibilityCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.requestAccessibilityCalls
}

func (m *mockSystem) OpenAccessibilitySettingsCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.openA11ySettingsCalls
}

func (m *mockSystem) ActivateApp(_ context.Context, app *platform.ActiveAppInfo) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if app == nil {
		m.activatedApps = append(m.activatedApps, "")
	} else {
		m.activatedApps = append(m.activatedApps, app.Identifier)
	}
	return nil
}

func (m *mockSystem) ActivatedApps() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.activatedApps...)
}

func (m *mockSystem) LaunchAtLoginCalls() []bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]bool(nil), m.launchAtLogin...)
}

type mockWindow struct {
	mu      sync.Mutex
	visible bool
	focused bool
	shows   int
	hides   int
}

func (m *mockWindow) Show() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.visible = true
	m.shows++
}

func (m *mockWindow) Hide() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.visible = false
	m.focused = false
	m.hides++
}

func (m *mockWindow) Focus() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.focused = true
}

func (m *mockWindow) IsVisible() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visible
}

func (m *mockWindow) IsFocused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.focused
}

type emittedEvent struct {
	name string
	data []any
}

type mockEvents struct {
	mu     sync.Mutex
	events []emittedEvent
}

func (m *mockEvents) Emit(name string, data ...any) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, emittedEvent{name: name, data: data})
	return true
}

func (m *mockEvents) Find(name string) []emittedEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []emittedEvent
	for _, ev := range m.events {
		if ev.name == name {
			out = append(out, ev)
		}
	}
	return out
}

func (m *mockEvents) WaitFor(t *testing.T, name string, count int) []emittedEvent {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		found := m.Find(name)
		if len(found) >= count {
			return found
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d %q event(s); got %d", count, name, len(m.Find(name)))
	return nil
}

// --- Harness ---

type testHarness struct {
	container *Container
	clip      *mockClipboard
	hotkeys   *mockHotkey
	input     *mockInput
	system    *mockSystem
	win       *mockWindow
	events    *mockEvents
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	tempDir := t.TempDir()
	db, err := storage.OpenInMemory(tempDir)
	if err != nil {
		t.Fatalf("OpenInMemory: %v", err)
	}

	win := &mockWindow{}
	clip := newMockClipboard()
	hk := newMockHotkey()
	inp := &mockInput{win: win}
	sys := &mockSystem{accessibilityOK: true}
	evs := &mockEvents{}

	c, err := NewContainer(Config{
		DataDir:   tempDir,
		DB:        db,
		Clipboard: clip,
		Hotkeys:   hk,
		Input:     inp,
		System:    sys,
		Events:    evs,
		Window:    win,

		DetectLanguage: func() string { return "en" },
	})
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewContainer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := c.Start(ctx); err != nil {
		cancel()
		_ = c.Close()
		_ = db.Close()
		t.Fatalf("Container.Start: %v", err)
	}

	// Speed up tests by reducing paste restore/simulate delays in settings.
	settings := domain.DefaultAppSettings()
	settings.Paste.SimulatePasteDelayMs = 0
	settings.Paste.RestoreDelayMs = 10
	settings.Paste.RestoreClipboardAfterPaste = false
	if _, err := c.Settings().SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	t.Cleanup(func() {
		cancel()
		_ = c.Close()
		_ = db.Close()
	})

	return &testHarness{
		container: c,
		clip:      clip,
		hotkeys:   hk,
		input:     inp,
		system:    sys,
		win:       win,
		events:    evs,
	}
}

func makeSamplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 79, G: 70, B: 229, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

// --- Tests ---

func TestClipboardServiceLifecycleAndStack(t *testing.T) {
	h := newTestHarness(t)
	svc := h.container.Clipboard()

	// 1. Capture text, HTML, and image items via clipboard watcher.
	h.clip.Emit(platform.ClipboardPayload{
		Text:          "https://example.com/docs",
		Types:         []domain.ContentType{domain.ContentTypeText},
		SourceApp:     "com.apple.Safari",
		SourceAppName: "Safari",
	})
	h.clip.Emit(platform.ClipboardPayload{
		Text:          "Hello Rich",
		HTML:          "<b>Hello Rich</b>",
		Types:         []domain.ContentType{domain.ContentTypeHTML, domain.ContentTypeText},
		SourceApp:     "com.notion.id",
		SourceAppName: "Notion",
	})
	h.clip.Emit(platform.ClipboardPayload{
		Image:       makeSamplePNG(t, 32, 32),
		ImageFormat: "png",
		Types:       []domain.ContentType{domain.ContentTypeImage},
	})

	captured := h.events.WaitFor(t, "clipboard:captured", 3)
	if len(captured) < 3 {
		t.Fatalf("expected 3 captured events, got %d", len(captured))
	}

	// 2. ListItems + GetItem + GetImageDataURI.
	listRes, err := svc.ListItems(domain.ClipboardFilter{Limit: 50})
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if listRes.Total != 3 || len(listRes.Items) != 3 {
		t.Fatalf("expected 3 items, got total=%d len=%d", listRes.Total, len(listRes.Items))
	}

	var urlID, htmlID, imgID string
	for _, it := range listRes.Items {
		switch it.ContentType {
		case domain.ContentTypeText:
			urlID = it.ID
		case domain.ContentTypeHTML:
			htmlID = it.ID
		case domain.ContentTypeImage:
			imgID = it.ID
		}
	}
	if urlID == "" || htmlID == "" || imgID == "" {
		t.Fatalf("missing expected item types: %+v", listRes.Items)
	}

	gotItem, err := svc.GetItem(urlID)
	if err != nil || gotItem.TextContent != "https://example.com/docs" {
		t.Fatalf("GetItem failed: item=%+v err=%v", gotItem, err)
	}

	thumbURI, err := svc.GetImageDataURI(imgID, true)
	if err != nil || !strings.HasPrefix(thumbURI, "data:image/png;base64,") {
		t.Fatalf("GetImageDataURI(thumbnail=true) = %q, err=%v", thumbURI, err)
	}
	fullURI, err := svc.GetImageDataURI(imgID, false)
	if err != nil || !strings.HasPrefix(fullURI, "data:image/png;base64,") {
		t.Fatalf("GetImageDataURI(thumbnail=false) = %q, err=%v", fullURI, err)
	}

	// 3. Pin, Favorite, GetStats.
	if err := svc.SetPinned(urlID, true); err != nil {
		t.Fatalf("SetPinned: %v", err)
	}
	if err := svc.SetFavorite(htmlID, true); err != nil {
		t.Fatalf("SetFavorite: %v", err)
	}
	updated, err := svc.GetItem(urlID)
	if err != nil {
		t.Fatalf("GetItem after pin: %v", err)
	}
	if !updated.Pinned {
		t.Fatalf("unexpected updated item: %+v", updated)
	}

	stats, err := svc.GetStats()
	if err != nil {
		t.Fatalf("GetStats: %v", err)
	}
	if stats.TotalItems != 3 || stats.PinnedCount != 1 || stats.FavoriteCount != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// 4. PasteItem hides visible window BEFORE simulating paste!
	cfg, err := h.container.Settings().GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.Paste.DefaultBehavior = domain.PasteAndHide
	if _, err := h.container.Settings().SaveSettings(*cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	h.win.Show()
	if err := svc.PasteItem(htmlID, true); err != nil {
		t.Fatalf("PasteItem: %v", err)
	}
	states := h.input.PasteStates()
	if len(states) == 0 || states[len(states)-1] != "hidden" {
		t.Fatalf("expected window hidden before SimulatePaste, states=%v", states)
	}
	lastW, ok := h.clip.LastWrite()
	if !ok || lastW.Text != "Hello Rich" || lastW.HTML != "" {
		t.Fatalf("expected plainOnly paste payload, got %+v", lastW)
	}

	// 5. CopyItem without paste.
	prevPasteCount := len(h.input.PasteStates())
	if err := svc.CopyItem(htmlID, false); err != nil {
		t.Fatalf("CopyItem: %v", err)
	}
	if len(h.input.PasteStates()) != prevPasteCount {
		t.Fatalf("CopyItem should not simulate paste")
	}
	lastW, _ = h.clip.LastWrite()
	if lastW.HTML != "<b>Hello Rich</b>" {
		t.Fatalf("expected rich HTML copy, got %+v", lastW)
	}

	// 6. Paste Stack & MergeAndPaste.
	stack, err := svc.EnqueueStack([]string{urlID, htmlID})
	if err != nil || len(stack) != 2 {
		t.Fatalf("EnqueueStack: len=%d err=%v", len(stack), err)
	}
	gotStack, err := svc.GetStack()
	if err != nil || len(gotStack) != 2 {
		t.Fatalf("GetStack: len=%d err=%v", len(gotStack), err)
	}
	h.win.Show()
	popped, err := svc.PopAndPasteStack()
	if err != nil || popped == nil || popped.ID != urlID {
		t.Fatalf("PopAndPasteStack: popped=%+v err=%v", popped, err)
	}
	if err := svc.ClearStack(); err != nil {
		t.Fatalf("ClearStack: %v", err)
	}
	if rem, _ := svc.GetStack(); len(rem) != 0 {
		t.Fatalf("expected empty stack after ClearStack, got %d", len(rem))
	}

	if err := svc.MergeAndPaste([]string{urlID, htmlID}, " | "); err != nil {
		t.Fatalf("MergeAndPaste: %v", err)
	}
	lastW, _ = h.clip.LastWrite()
	if lastW.Text != "https://example.com/docs | Hello Rich" {
		t.Fatalf("unexpected merged paste text: %q", lastW.Text)
	}

	// 7. Incognito toggle & event.
	incog, err := svc.ToggleIncognito()
	if err != nil || !incog || !svc.GetIncognitoState() {
		t.Fatalf("ToggleIncognito on failed: incog=%v err=%v", incog, err)
	}
	h.events.WaitFor(t, "incognito:changed", 1)
	incog, err = svc.ToggleIncognito()
	if err != nil || incog || svc.GetIncognitoState() {
		t.Fatalf("ToggleIncognito off failed: incog=%v err=%v", incog, err)
	}

	// 8. DeleteItem & ClearHistory with events.
	if err := svc.DeleteItem(imgID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	h.events.WaitFor(t, "clipboard:deleted", 1)

	if err := svc.ClearHistory(true, false); err != nil {
		t.Fatalf("ClearHistory: %v", err)
	}
	h.events.WaitFor(t, "clipboard:cleared", 1)

	afterClear, err := svc.ListItems(domain.ClipboardFilter{})
	if err != nil {
		t.Fatalf("ListItems after clear: %v", err)
	}
	if afterClear.Total != 1 || afterClear.Items[0].ID != urlID {
		t.Fatalf("expected only pinned item %q to survive ClearHistory, got %+v", urlID, afterClear.Items)
	}
}

func TestCommandServiceCRUDExecutionAndHotkeys(t *testing.T) {
	h := newTestHarness(t)
	cmdSvc := h.container.Command()

	// SeedDefaults should have populated folders & commands on Start.
	folders, err := cmdSvc.ListFolders()
	if err != nil || len(folders) == 0 {
		t.Fatalf("expected seeded folders, got len=%d err=%v", len(folders), err)
	}
	seededCmds, err := cmdSvc.ListCommands()
	if err != nil || len(seededCmds) == 0 {
		t.Fatalf("expected seeded commands, got len=%d err=%v", len(seededCmds), err)
	}

	// Folder CRUD.
	folder, err := cmdSvc.SaveFolder(domain.CommandFolder{Name: "Custom Folder", SortOrder: 9})
	if err != nil || folder.ID == "" {
		t.Fatalf("SaveFolder create: %v", err)
	}
	folder.Name = "Renamed Folder"
	folder, err = cmdSvc.SaveFolder(*folder)
	if err != nil || folder.Name != "Renamed Folder" {
		t.Fatalf("SaveFolder update: folder=%+v err=%v", folder, err)
	}

	// SaveCommand with hotkey trigger & form field extraction.
	savedCmd, err := cmdSvc.SaveCommand(domain.Command{
		FolderID:   folder.ID,
		Name:       "Greeting Template",
		Kind:       domain.CommandKindTemplate,
		Content:    "Hi {{input:recipient|Recipient|text|Team}}, clip={{clipboard}}",
		OutputMode: "copy",
		Enabled:    true,
		Triggers: []domain.TriggerRule{
			{
				ID:      "hk-greet",
				Type:    domain.TriggerTypeHotkey,
				Enabled: true,
				Hotkey:  "Alt+Shift+G",
			},
		},
	})
	if err != nil || savedCmd.ID == "" {
		t.Fatalf("SaveCommand: %v", err)
	}

	// Verify hotkey was synced to HotkeyProvider.
	hkID := "cmd:" + savedCmd.ID + ":hk-greet"
	if combo, ok := h.hotkeys.Has(hkID); !ok || combo != "Alt+Shift+G" {
		t.Fatalf("expected command hotkey %q registered, got ok=%v combo=%q", hkID, ok, combo)
	}

	// ExtractFormFields.
	fields, err := cmdSvc.ExtractFormFields(*savedCmd)
	if err != nil || len(fields) != 1 || fields[0].Name != "recipient" {
		t.Fatalf("ExtractFormFields: fields=%+v err=%v", fields, err)
	}

	// Triggering hotkey on a parameterized command must show window + emit command:form_requested.
	if !h.hotkeys.Trigger(hkID) {
		t.Fatalf("failed to trigger hotkey %q", hkID)
	}
	formEvs := h.events.WaitFor(t, "command:form_requested", 1)
	if !h.win.IsVisible() || !h.win.IsFocused() {
		t.Fatalf("expected window shown and focused for command:form_requested")
	}
	payload, ok := formEvs[0].data[0].(CommandFormRequestPayload)
	if !ok || payload.Command.ID != savedCmd.ID || len(payload.Fields) != 1 {
		t.Fatalf("unexpected command:form_requested payload: %#v", formEvs[0].data)
	}

	// TestCommand (dry run) must not create execution logs.
	testRes, err := cmdSvc.TestCommand(*savedCmd, map[string]string{"recipient": "Alice"}, "sample-clip")
	if err != nil || testRes.Status != domain.ExecutionStatusSuccess || testRes.Output != "Hi Alice, clip=sample-clip" {
		t.Fatalf("TestCommand failed: res=%+v err=%v", testRes, err)
	}
	logsBefore, _ := cmdSvc.ListExecutionLogs(50)
	if len(logsBefore) != 0 {
		t.Fatalf("TestCommand should not create execution logs, got %d", len(logsBefore))
	}

	// ExecuteCommand writes clipboard, creates log, and emits command:executed.
	_ = h.clip.Write(context.Background(), &platform.ClipboardPayload{
		Text:  "world",
		Types: []domain.ContentType{domain.ContentTypeText},
	})
	execRes, err := cmdSvc.ExecuteCommand(savedCmd.ID, map[string]string{"recipient": "Bob"})
	if err != nil || execRes.Status != domain.ExecutionStatusSuccess || execRes.Output != "Hi Bob, clip=world" {
		t.Fatalf("ExecuteCommand failed: res=%+v err=%v", execRes, err)
	}
	h.events.WaitFor(t, "command:executed", 1)

	logsAfter, err := cmdSvc.ListExecutionLogs(50)
	if err != nil || len(logsAfter) != 1 || logsAfter[0].CommandID != savedCmd.ID {
		t.Fatalf("unexpected execution logs: %+v err=%v", logsAfter, err)
	}

	// Export & Import JSON.
	exported, err := cmdSvc.ExportCommandsJSON()
	if err != nil || !json.Valid([]byte(exported)) {
		t.Fatalf("ExportCommandsJSON invalid: err=%v", err)
	}

	// DeleteCommand removes hotkey.
	if err := cmdSvc.DeleteCommand(savedCmd.ID); err != nil {
		t.Fatalf("DeleteCommand: %v", err)
	}
	if _, ok := h.hotkeys.Has(hkID); ok {
		t.Fatalf("expected hotkey %q unregistered after DeleteCommand", hkID)
	}

	// ImportCommandsJSON restores command and re-registers hotkey.
	importedCount, err := cmdSvc.ImportCommandsJSON(exported)
	if err != nil || importedCount == 0 {
		t.Fatalf("ImportCommandsJSON: count=%d err=%v", importedCount, err)
	}
	if _, ok := h.hotkeys.Has(hkID); !ok {
		t.Fatalf("expected hotkey %q re-registered after ImportCommandsJSON", hkID)
	}

	if err := cmdSvc.ClearExecutionLogs(); err != nil {
		t.Fatalf("ClearExecutionLogs: %v", err)
	}
	if clearedLogs, _ := cmdSvc.ListExecutionLogs(50); len(clearedLogs) != 0 {
		t.Fatalf("expected 0 logs after ClearExecutionLogs, got %d", len(clearedLogs))
	}
	if err := cmdSvc.DeleteFolder(folder.ID); err != nil {
		t.Fatalf("DeleteFolder: %v", err)
	}
}

func TestSettingsServiceAndAppHotkeysAndAutomationWiring(t *testing.T) {
	h := newTestHarness(t)
	setSvc := h.container.Settings()

	// PlatformInfo check.
	pInfo := setSvc.GetPlatformInfo()
	if pInfo.OS != runtime.GOOS || !pInfo.AccessibilityGranted {
		t.Fatalf("unexpected PlatformInfo: %+v", pInfo)
	}

	// SaveSettings syncs hotkeys, LaunchAtLogin, and clipboard settings.
	cfg, err := setSvc.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.Hotkeys.ToggleWindow = "Alt+Space"
	cfg.Hotkeys.ToggleCommandPalette = "Alt+Shift+Space"
	cfg.Hotkeys.PasteAsPlainText = "Ctrl+Shift+V"
	cfg.Hotkeys.ToggleIncognito = "Alt+I"
	cfg.Startup.LaunchAtLogin = true

	saved, err := setSvc.SaveSettings(*cfg)
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if saved.Hotkeys.ToggleWindow != "Alt+Space" {
		t.Fatalf("unexpected saved hotkeys: %+v", saved.Hotkeys)
	}
	if calls := h.system.LaunchAtLoginCalls(); len(calls) != 1 || !calls[0] {
		t.Fatalf("expected SetLaunchAtLogin(true) call, got %v", calls)
	}

	// Verify all 4 app hotkeys trigger expected actions.
	if !h.hotkeys.Trigger("app:toggle_window") || !h.win.IsVisible() {
		t.Fatalf("app:toggle_window should show window")
	}
	if !h.hotkeys.Trigger("app:toggle_window") || h.win.IsVisible() {
		t.Fatalf("app:toggle_window should hide window when visible")
	}
	if !h.hotkeys.Trigger("app:toggle_command_palette") || !h.win.IsVisible() {
		t.Fatalf("app:toggle_command_palette should show window")
	}
	navEvs := h.events.WaitFor(t, "navigate:tab", 1)
	if navEvs[0].data[0] != "commands" {
		t.Fatalf("expected navigate:tab=commands, got %v", navEvs[0].data)
	}

	if !h.hotkeys.Trigger("app:toggle_incognito") || !h.container.Clipboard().GetIncognitoState() {
		t.Fatalf("app:toggle_incognito should enable incognito")
	}
	// Disable incognito again so clipboard capture works for the automation test below.
	h.hotkeys.Trigger("app:toggle_incognito")

	// Test pasteAsPlainText hotkey strips rich HTML and simulates paste.
	_ = h.clip.Write(context.Background(), &platform.ClipboardPayload{
		Text:  "plain text",
		HTML:  "<b>plain text</b>",
		Types: []domain.ContentType{domain.ContentTypeHTML, domain.ContentTypeText},
	})
	h.win.Show()
	h.hotkeys.Trigger("app:paste_as_plain_text")
	lastW, ok := h.clip.LastWrite()
	if !ok || lastW.Text != "plain text" || lastW.HTML != "" {
		t.Fatalf("expected pasteAsPlainText to strip HTML, got %+v", lastW)
	}
	if h.win.IsVisible() {
		t.Fatalf("expected window hidden on pasteAsPlainText")
	}

	// Verify Clipboard -> Automation Engine wiring with a keyword_rewrite JS command.
	_, err = h.container.Command().SaveCommand(domain.Command{
		Name:        "Uppercase Rewrite",
		Kind:        domain.CommandKindScript,
		ScriptLang:  domain.ScriptLangJavaScript,
		RuntimeMode: "embedded",
		Content:     `cliphub.clipboard.toUpperCase()`,
		OutputMode:  "rewrite",
		Enabled:     true,
		Triggers: []domain.TriggerRule{
			{
				ID:        "trg-up",
				Type:      domain.TriggerTypeKeywordRewrite,
				Enabled:   true,
				Keyword:   ":upper:",
				AutoPaste: false,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveCommand rewrite rule: %v", err)
	}

	h.clip.Emit(platform.ClipboardPayload{
		Text:  ":upper: hello",
		Types: []domain.ContentType{domain.ContentTypeText},
	})

	h.events.WaitFor(t, "command:executed", 1)
	rewritten, ok := h.clip.LastWrite()
	if !ok || rewritten.Text != ":UPPER: HELLO" {
		t.Fatalf("expected rewritten clipboard ':UPPER: HELLO', got %+v", rewritten)
	}

	// WindowService direct checks.
	winSvc := h.container.Window()
	if err := winSvc.ShowWindow(); err != nil || !h.win.IsVisible() {
		t.Fatalf("ShowWindow failed: err=%v visible=%v", err, h.win.IsVisible())
	}
	if err := winSvc.HideWindow(); err != nil || h.win.IsVisible() {
		t.Fatalf("HideWindow failed: err=%v visible=%v", err, h.win.IsVisible())
	}
}

func TestFirstLaunchSeedsDetectedLanguageOnce(t *testing.T) {
	tempDir := t.TempDir()
	db, err := storage.OpenInMemory(tempDir)
	if err != nil {
		t.Fatalf("OpenInMemory: %v", err)
	}
	defer db.Close()

	newContainer := func(lang string) *Container {
		c, err := NewContainer(Config{
			DataDir:        tempDir,
			DB:             db,
			Clipboard:      newMockClipboard(),
			Hotkeys:        newMockHotkey(),
			Input:          &mockInput{win: &mockWindow{}},
			System:         &mockSystem{accessibilityOK: true},
			Events:         &mockEvents{},
			Window:         &mockWindow{},
			DetectLanguage: func() string { return lang },
		})
		if err != nil {
			t.Fatalf("NewContainer: %v", err)
		}
		return c
	}

	first := newContainer("zh-CN")
	got, err := first.Settings().GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if got.Appearance.Language != "zh-CN" {
		t.Fatalf("first launch language = %q, want zh-CN", got.Appearance.Language)
	}

	// Later launches keep the persisted choice even if the OS language changes.
	second := newContainer("en")
	got, err = second.Settings().GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if got.Appearance.Language != "zh-CN" {
		t.Fatalf("second launch language = %q, want persisted zh-CN", got.Appearance.Language)
	}
}

func TestPasteRestoresPreviousAppFocus(t *testing.T) {
	h := newTestHarness(t)
	h.clip.setActiveApp(&platform.ActiveAppInfo{Identifier: "com.apple.Safari", Name: "Safari", PID: 4242})

	// Put one item in history so there is something to paste.
	h.clip.Emit(platform.ClipboardPayload{Text: "copied-earlier"})
	deadline := time.Now().Add(3 * time.Second)
	var items []domain.ClipboardItem
	for time.Now().Before(deadline) {
		res, err := h.container.Clipboard().ListItems(domain.ClipboardFilter{Limit: 5})
		if err == nil && len(res.Items) > 0 {
			items = res.Items
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(items) == 0 {
		t.Fatalf("no history items captured")
	}

	// The front app is recorded while ClipHub is still hidden, i.e. before its hotkey reveals it.
	cfg, err := h.container.Settings().GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.Paste.DefaultBehavior = domain.PasteAndHide
	if _, err := h.container.Settings().SaveSettings(*cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	h.container.rememberFrontApp()
	h.container.ShowWindow()
	if got := h.system.ActivatedApps(); got != nil {
		t.Fatalf("nothing should be activated before pasting, got %v", got)
	}

	if err := h.container.Clipboard().PasteItem(items[0].ID, false); err != nil {
		t.Fatalf("PasteItem: %v", err)
	}
	if got := h.system.ActivatedApps(); len(got) != 1 || got[0] != "com.apple.Safari" {
		t.Fatalf("expected focus handed back to Safari before the paste, got %v", got)
	}
	if states := h.input.PasteStates(); len(states) != 1 || states[0] != "hidden" {
		t.Fatalf("expected the paste to be simulated with the window hidden, got %v", states)
	}
}

func TestGetPathImageDataURIAndAccessibilityActions(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "PixPin_shot.png")
	if err := os.WriteFile(pngPath, makeSamplePNG(t, 40, 30), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// 1. Text item with ContentKindImagePath.
	textItem, err := h.container.clipRepo.Save(ctx, domain.ClipboardItem{
		ID:          "img-path-text",
		ContentType: domain.ContentTypeText,
		ContentKind: domain.ContentKindImagePath,
		TextContent: pngPath,
		ContentHash: "hash-text-img",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)
	if err != nil {
		t.Fatalf("Save textItem: %v", err)
	}

	// 2. Legacy files item (PixPin stored as files + path).
	fileItem, err := h.container.clipRepo.Save(ctx, domain.ClipboardItem{
		ID:          "img-path-file",
		ContentType: domain.ContentTypeFiles,
		ContentKind: domain.ContentKindPath,
		Files: []domain.FileEntry{
			{Path: pngPath, Name: "PixPin_shot.png", Size: 128},
		},
		ContentHash: "hash-file-img",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)
	if err != nil {
		t.Fatalf("Save fileItem: %v", err)
	}

	clipSvc := h.container.Clipboard()
	for _, id := range []string{textItem.ID, fileItem.ID} {
		uri, err := clipSvc.GetPathImageDataURI(id)
		if err != nil {
			t.Fatalf("GetPathImageDataURI(%s): %v", id, err)
		}
		if !strings.HasPrefix(uri, "data:image/png;base64,") {
			t.Fatalf("GetPathImageDataURI(%s) = %q, want data:image/png;base64,...", id, uri)
		}
	}

	// 3. Accessibility request & open settings delegation.
	setSvc := h.container.Settings()
	info := setSvc.RequestAccessibility()
	if info.OS != runtime.GOOS || !info.AccessibilityGranted {
		t.Fatalf("unexpected RequestAccessibility result: %+v", info)
	}
	if err := setSvc.OpenAccessibilitySettings(); err != nil {
		t.Fatalf("OpenAccessibilitySettings: %v", err)
	}
	if got := h.system.RequestAccessibilityCalls(); got != 1 {
		t.Fatalf("RequestAccessibilityCalls = %d, want 1", got)
	}
	if got := h.system.OpenAccessibilitySettingsCalls(); got != 1 {
		t.Fatalf("OpenAccessibilitySettingsCalls = %d, want 1", got)
	}
}

func TestPasteItemHideAfterActionCombinations(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	h.clip.setActiveApp(&platform.ActiveAppInfo{Identifier: "com.apple.TextEdit", Name: "TextEdit", PID: 5150})

	item, err := h.container.clipRepo.Save(ctx, domain.ClipboardItem{
		ID:          "hide-combo-item",
		ContentType: domain.ContentTypeHTML,
		TextContent: "hello-plain",
		HTMLContent: "<b>hello-plain</b>",
		ContentHash: "hash-hide-combo",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	setPaste := func(behavior domain.PasteBehavior, hide bool) {
		cfg, err := h.container.Settings().GetSettings()
		if err != nil {
			t.Fatalf("GetSettings: %v", err)
		}
		cfg.Paste.DefaultBehavior = behavior
		cfg.Paste.HideAfterAction = hide
		cfg.Paste.SimulatePasteDelayMs = 0
		cfg.Paste.RestoreClipboardAfterPaste = false
		if _, err := h.container.Settings().SaveSettings(*cfg); err != nil {
			t.Fatalf("SaveSettings: %v", err)
		}
	}

	// 1. CopyOnly + HideAfterAction=false: copies without pasting, window stays visible.
	h.container.rememberFrontApp()
	h.container.ShowWindow()
	setPaste(domain.CopyOnly, false)
	if err := h.container.Clipboard().PasteItem(item.ID, false); err != nil {
		t.Fatalf("CopyOnly hide=false PasteItem: %v", err)
	}
	if !h.win.IsVisible() {
		t.Fatal("expected window to stay visible for CopyOnly with HideAfterAction=false")
	}
	if got := len(h.input.PasteStates()); got != 0 {
		t.Fatalf("expected 0 paste simulations for CopyOnly, got %d", got)
	}
	if last, ok := h.clip.LastWrite(); !ok || last.HTML != "<b>hello-plain</b>" {
		t.Fatalf("expected HTML copied to clipboard, got %+v", last)
	}

	// 2. CopyOnly + HideAfterAction=true: copies without pasting, hides window.
	h.container.ShowWindow()
	setPaste(domain.CopyOnly, true)
	if err := h.container.Clipboard().PasteItem(item.ID, false); err != nil {
		t.Fatalf("CopyOnly hide=true PasteItem: %v", err)
	}
	if h.win.IsVisible() {
		t.Fatal("expected window to hide for CopyOnly with HideAfterAction=true")
	}
	if got := len(h.input.PasteStates()); got != 0 {
		t.Fatalf("expected 0 paste simulations for CopyOnly, got %d", got)
	}

	// 3. PasteAndHide + HideAfterAction=false: keeps window visible, activates previous app, pastes.
	h.container.ShowWindow()
	setPaste(domain.PasteAndHide, false)
	if err := h.container.Clipboard().PasteItem(item.ID, false); err != nil {
		t.Fatalf("PasteAndHide hide=false PasteItem: %v", err)
	}
	if !h.win.IsVisible() {
		t.Fatal("expected window to stay visible for PasteAndHide with HideAfterAction=false")
	}
	if states := h.input.PasteStates(); len(states) != 1 || states[0] != "visible" {
		t.Fatalf("expected paste simulated while window visible, got %v", states)
	}

	// 4. PastePlainText + HideAfterAction=true: hides window and pastes plain text.
	h.container.ShowWindow()
	setPaste(domain.PastePlainText, true)
	if err := h.container.Clipboard().PasteItem(item.ID, false); err != nil {
		t.Fatalf("PastePlainText hide=true PasteItem: %v", err)
	}
	if h.win.IsVisible() {
		t.Fatal("expected window to hide for PastePlainText with HideAfterAction=true")
	}
	if states := h.input.PasteStates(); len(states) != 2 || states[1] != "hidden" {
		t.Fatalf("expected paste simulated while window hidden, got %v", states)
	}
	if last, ok := h.clip.LastWrite(); !ok || last.Text != "hello-plain" || last.HTML != "" {
		t.Fatalf("expected plain text write, got %+v", last)
	}
}

func TestGetCurrentClipboardHashAndEvent(t *testing.T) {
	h := newTestHarness(t)
	h.clip.Emit(platform.ClipboardPayload{
		Text:  "live-clipboard-text",
		Types: []domain.ContentType{domain.ContentTypeText},
	})

	captured := h.events.WaitFor(t, "clipboard:captured", 1)
	if len(captured) == 0 {
		t.Fatal("expected clipboard:captured event")
	}
	item, ok := captured[0].data[0].(domain.ClipboardItem)
	if !ok {
		t.Fatalf("unexpected captured payload: %T", captured[0].data[0])
	}

	curEvents := h.events.WaitFor(t, "clipboard:current_changed", 1)
	if len(curEvents) == 0 || curEvents[0].data[0] != item.ContentHash {
		t.Fatalf("expected clipboard:current_changed=%q, got %#v", item.ContentHash, curEvents)
	}

	if got := h.container.Clipboard().GetCurrentClipboardHash(); got != item.ContentHash {
		t.Fatalf("GetCurrentClipboardHash = %q, want %q", got, item.ContentHash)
	}
}

func TestToggleWindowAndDefaultPasteBehavior(t *testing.T) {
	h := newTestHarness(t)
	h.clip.setActiveApp(&platform.ActiveAppInfo{Identifier: "com.apple.Notes", Name: "Notes", PID: 6160})

	// 1. Verify fresh container defaults: Alt+X toggle hotkey and CopyOnly paste behavior.
	settings, err := h.container.Settings().GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if settings.Hotkeys.ToggleWindow != "Alt+X" {
		t.Fatalf("default ToggleWindow = %q, want %q", settings.Hotkeys.ToggleWindow, "Alt+X")
	}
	if settings.Paste.DefaultBehavior != domain.CopyOnly {
		t.Fatalf("default Paste.DefaultBehavior = %q, want %q", settings.Paste.DefaultBehavior, domain.CopyOnly)
	}

	// 2. ToggleWindow shows & focuses when hidden, and hides when visible.
	if h.win.IsVisible() {
		t.Fatal("expected window initially hidden")
	}
	h.container.ToggleWindow()
	if !h.win.IsVisible() {
		t.Fatal("expected ToggleWindow to show hidden window")
	}
	h.container.ToggleWindow()
	if h.win.IsVisible() {
		t.Fatal("expected ToggleWindow to hide visible window")
	}

	// 3. Default PasteItem uses CopyOnly + HideAfterAction=true: copies without simulating paste, then hides window.
	item, err := h.container.clipRepo.Save(context.Background(), domain.ClipboardItem{
		ID:          "default-copy-only-item",
		ContentType: domain.ContentTypeText,
		TextContent: "copied-by-default",
		ContentHash: "hash-default-copy-only",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	h.container.ToggleWindow()
	if !h.win.IsVisible() {
		t.Fatal("expected window visible before PasteItem")
	}
	if err := h.container.Clipboard().PasteItem(item.ID, false); err != nil {
		t.Fatalf("PasteItem: %v", err)
	}
	if h.win.IsVisible() {
		t.Fatal("expected window to hide after default PasteItem (HideAfterAction=true)")
	}
	if got := len(h.input.PasteStates()); got != 0 {
		t.Fatalf("expected 0 simulated pastes in default CopyOnly mode, got %d", got)
	}
	if last, ok := h.clip.LastWrite(); !ok || last.Text != "copied-by-default" {
		t.Fatalf("expected clipboard write %q, got %+v (ok=%v)", "copied-by-default", last, ok)
	}
	if activated := h.system.ActivatedApps(); len(activated) != 1 || activated[0] != "com.apple.Notes" {
		t.Fatalf("expected front app Notes remembered on ToggleWindow and reactivated on hide, got %v", activated)
	}
}

func newUpdateTestContainer(t *testing.T, cfg Config) (*Container, *mockEvents) {
	t.Helper()
	tempDir := t.TempDir()
	db, err := storage.OpenInMemory(tempDir)
	if err != nil {
		t.Fatalf("OpenInMemory: %v", err)
	}
	evs := &mockEvents{}
	cfg.DataDir = tempDir
	cfg.DB = db
	cfg.Clipboard = newMockClipboard()
	cfg.Hotkeys = newMockHotkey()
	cfg.Input = &mockInput{win: &mockWindow{}}
	cfg.System = &mockSystem{accessibilityOK: true}
	cfg.Events = evs
	cfg.Window = &mockWindow{}
	cfg.DetectLanguage = func() string { return "en" }

	c, err := NewContainer(cfg)
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, evs
}

func TestUpdateService_ManualCheckAndStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"name": "ClipHub v0.2.0",
			"body": "Release notes",
			"html_url": "https://github.com/wefantasy/cliphub/releases/tag/v0.2.0",
			"published_at": "2026-12-01T10:00:00Z"
		}`))
	}))
	defer srv.Close()

	c, evs := newUpdateTestContainer(t, Config{
		UpdateChecker: updater.NewChecker(updater.Config{
			CurrentVersion: "0.1.0",
			Endpoint:       srv.URL,
		}),
	})

	if got := c.Update().GetUpdateStatus(); got != nil {
		t.Fatalf("expected initial GetUpdateStatus = nil, got %+v", got)
	}

	info, err := c.Update().CheckForUpdates()
	if err != nil {
		t.Fatalf("CheckForUpdates: %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "0.2.0" || info.CurrentVersion != "0.1.0" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}

	cached := c.Update().GetUpdateStatus()
	if cached == nil || !cached.HasUpdate || cached.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected cached status: %+v", cached)
	}

	checked := evs.WaitFor(t, "update:checked", 1)
	emitted, ok := checked[0].data[0].(UpdateInfo)
	if !ok || !emitted.HasUpdate || emitted.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected update:checked event payload: %#v", checked[0].data)
	}
}

func TestUpdateService_AutoCheckEnabled(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.3.0","html_url":"https://github.com/wefantasy/cliphub/releases/tag/v0.3.0"}`))
	}))
	defer srv.Close()

	c, evs := newUpdateTestContainer(t, Config{
		UpdateChecker: updater.NewChecker(updater.Config{
			CurrentVersion: "0.1.0",
			Endpoint:       srv.URL,
		}),
		AutoCheckUpdates:    true,
		UpdateCheckDelay:    10 * time.Millisecond,
		UpdateCheckInterval: time.Hour,
	})

	evs.WaitFor(t, "update:checked", 1)
	if hits.Load() != 1 {
		t.Fatalf("expected 1 auto-check request, got %d", hits.Load())
	}
	cached := c.Update().GetUpdateStatus()
	if cached == nil || !cached.HasUpdate || cached.LatestVersion != "0.3.0" {
		t.Fatalf("unexpected auto-checked status: %+v", cached)
	}
}

func TestUpdateService_AutoCheckDisabledBySetting(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.3.0"}`))
	}))
	defer srv.Close()

	tempDir := t.TempDir()
	db, err := storage.OpenInMemory(tempDir)
	if err != nil {
		t.Fatalf("OpenInMemory: %v", err)
	}
	s := domain.DefaultAppSettings()
	s.Startup.CheckUpdates = false
	if _, err := storage.NewSettingsRepo(db).SaveSettings(context.Background(), s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	evs := &mockEvents{}
	c, err := NewContainer(Config{
		DataDir:   tempDir,
		DB:        db,
		Clipboard: newMockClipboard(),
		Hotkeys:   newMockHotkey(),
		Input:     &mockInput{win: &mockWindow{}},
		System:    &mockSystem{accessibilityOK: true},
		Events:    evs,
		Window:    &mockWindow{},
		UpdateChecker: updater.NewChecker(updater.Config{
			CurrentVersion: "0.1.0",
			Endpoint:       srv.URL,
		}),
		AutoCheckUpdates:    true,
		UpdateCheckDelay:    10 * time.Millisecond,
		UpdateCheckInterval: time.Hour,
		DetectLanguage:      func() string { return "en" },
	})
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	time.Sleep(60 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("expected 0 requests when Startup.CheckUpdates=false, got %d", hits.Load())
	}
	if got := c.Update().GetUpdateStatus(); got != nil {
		t.Fatalf("expected nil status when auto-check disabled, got %+v", got)
	}
}

func TestPasteQueueServiceOperationsAndGlobalHotkey(t *testing.T) {
	h := newTestHarness(t)
	setSvc := h.container.Settings()
	clipSvc := h.container.Clipboard()

	// Configure CopyOnly=false (PasteAndHide) so SimulatePaste runs, and bind PopPasteQueue hotkey.
	cfg, err := setSvc.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.Paste.DefaultBehavior = domain.PasteAndHide
	cfg.Paste.RestoreClipboardAfterPaste = false
	cfg.Paste.SimulatePasteDelayMs = 0
	cfg.Hotkeys.PopPasteQueue = "Ctrl+Shift+Q"
	if _, err := setSvc.SaveSettings(*cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	old := time.Now().UTC().Add(-2 * time.Minute)
	item1, err := h.container.clipRepo.Save(context.Background(), domain.ClipboardItem{
		ID:          "q1",
		ContentType: domain.ContentTypeText,
		TextContent: "queue-one",
		ContentHash: "qh1",
		CreatedAt:   old,
		UpdatedAt:   old,
	}, false)
	if err != nil {
		t.Fatalf("Save q1: %v", err)
	}
	item2, err := h.container.clipRepo.Save(context.Background(), domain.ClipboardItem{
		ID:          "q2",
		ContentType: domain.ContentTypeText,
		TextContent: "queue-two",
		ContentHash: "qh2",
		CreatedAt:   old,
		UpdatedAt:   old,
	}, false)
	if err != nil {
		t.Fatalf("Save q2: %v", err)
	}

	if _, err := clipSvc.EnqueueStack([]string{item1.ID, item2.ID}); err != nil {
		t.Fatalf("EnqueueStack: %v", err)
	}

	rev, err := clipSvc.ReverseStack()
	if err != nil || len(rev) != 2 || rev[0].ID != item2.ID || rev[1].ID != item1.ID {
		t.Fatalf("ReverseStack = %+v, err=%v", rev, err)
	}

	moved, err := clipSvc.MoveStackItem(1, 0)
	if err != nil || len(moved) != 2 || moved[0].ID != item1.ID || moved[1].ID != item2.ID {
		t.Fatalf("MoveStackItem = %+v, err=%v", moved, err)
	}

	rem, err := clipSvc.RemoveStackItem(1)
	if err != nil || len(rem) != 1 || rem[0].ID != item1.ID {
		t.Fatalf("RemoveStackItem = %+v, err=%v", rem, err)
	}

	// Trigger the registered global hotkey to pop and paste q1.
	h.win.Show()
	if !h.hotkeys.Trigger("app:pop_paste_queue") {
		t.Fatal("expected app:pop_paste_queue hotkey to be registered")
	}

	if h.win.IsVisible() {
		t.Fatal("expected window hidden before pasting via hotkey")
	}
	if lastW, ok := h.clip.LastWrite(); !ok || lastW.Text != "queue-one" {
		t.Fatalf("expected clipboard write 'queue-one', got %+v (ok=%v)", lastW, ok)
	}
	if got := len(h.input.PasteStates()); got != 1 {
		t.Fatalf("expected 1 simulated paste, got %d", got)
	}
	if rem, _ := clipSvc.GetStack(); len(rem) != 0 {
		t.Fatalf("expected empty queue after pop, got %d", len(rem))
	}

	// Verify DB history was updated and events emitted.
	updated, err := clipSvc.GetItem(item1.ID)
	if err != nil {
		t.Fatalf("GetItem(q1): %v", err)
	}
	if updated.UseCount != 1 || !updated.UpdatedAt.After(old) {
		t.Fatalf("expected q1 UseCount=1 and UpdatedAt bumped, got use=%d updated=%v", updated.UseCount, updated.UpdatedAt)
	}
	h.events.WaitFor(t, "clipboard:stack_changed", 1)
	h.events.WaitFor(t, "clipboard:captured", 1)
}
