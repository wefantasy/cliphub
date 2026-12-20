package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
)

// --- Mocks ---

type mockClipboardProvider struct {
	mu          sync.Mutex
	current     *platform.ClipboardPayload
	writes      []platform.ClipboardPayload
	watchCh     chan platform.ClipboardEvent
	changeToken int64
	activeApp   *platform.ActiveAppInfo
}

func newMockClipboard() *mockClipboardProvider {
	return &mockClipboardProvider{
		watchCh: make(chan platform.ClipboardEvent, 32),
	}
}

func (m *mockClipboardProvider) ReadAll(ctx context.Context) (*platform.ClipboardPayload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return &platform.ClipboardPayload{}, nil
	}
	cp := *m.current
	return &cp, nil
}

func (m *mockClipboardProvider) Write(ctx context.Context, payload *platform.ClipboardPayload) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *payload
	m.current = &cp
	m.writes = append(m.writes, cp)
	m.changeToken++
	return nil
}

func (m *mockClipboardProvider) Clear(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = nil
	m.changeToken++
	return nil
}

func (m *mockClipboardProvider) ChangeToken(ctx context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.changeToken, nil
}

func (m *mockClipboardProvider) Watch(ctx context.Context, interval time.Duration) (<-chan platform.ClipboardEvent, error) {
	return m.watchCh, nil
}

func (m *mockClipboardProvider) ActiveApp(ctx context.Context) (*platform.ActiveAppInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeApp == nil {
		return nil, nil
	}
	cp := *m.activeApp
	return &cp, nil
}

func (m *mockClipboardProvider) Emit(p platform.ClipboardPayload) {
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

type mockInputProvider struct {
	mu         sync.Mutex
	pasteCount int
}

func (m *mockInputProvider) SimulatePaste(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pasteCount++
	return nil
}

func (m *mockInputProvider) SimulateKeys(ctx context.Context, sequence string) error {
	return nil
}

func (m *mockInputProvider) CaptureSelection(ctx context.Context) (string, error) {
	return "", nil
}

func (m *mockInputProvider) PasteCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pasteCount
}

type mockRepo struct {
	mu    sync.Mutex
	items map[string]*domain.ClipboardItem
	order []string
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		items: make(map[string]*domain.ClipboardItem),
	}
}

func (r *mockRepo) Save(ctx context.Context, item *domain.ClipboardItem, deduplicate bool) (*domain.ClipboardItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if deduplicate {
		for _, id := range r.order {
			existing := r.items[id]
			if existing == nil {
				continue
			}
			if existing.ContentHash == item.ContentHash {
				existing.UpdatedAt = item.UpdatedAt
				existing.UseCount++
				cp := *existing
				return &cp, nil
			}
		}
	}
	cp := *item
	if cp.ID == "" {
		cp.ID = fmt.Sprintf("mock-%d", len(r.order)+1)
	}
	r.items[cp.ID] = &cp
	r.order = append(r.order, cp.ID)
	ret := cp
	return &ret, nil
}

func (r *mockRepo) GetByID(ctx context.Context, id string) (*domain.ClipboardItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	it, ok := r.items[id]
	if !ok {
		return nil, errors.New("not found")
	}
	cp := *it
	return &cp, nil
}

func (r *mockRepo) IncrementUseCount(ctx context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if it, ok := r.items[id]; ok {
		now := time.Now().UTC()
		it.UseCount++
		it.LastUsedAt = &now
		it.UpdatedAt = now
	}
	return nil
}

func (r *mockRepo) Prune(ctx context.Context, retention domain.RetentionSettings) error {
	return nil
}

func (r *mockRepo) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.items)
}

func (r *mockRepo) All() []domain.ClipboardItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.ClipboardItem, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, *r.items[id])
	}
	return out
}

type mockBlobStore struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

func newMockBlobStore() *mockBlobStore {
	return &mockBlobStore{blobs: make(map[string][]byte)}
}

func (b *mockBlobStore) SaveImage(id string, pngBytes []byte, thumbBytes []byte) (string, string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	imgPath := "2026-11/" + id + ".png"
	thumbPath := "2026-11/" + id + "_thumb.png"
	b.blobs[imgPath] = append([]byte(nil), pngBytes...)
	b.blobs[thumbPath] = append([]byte(nil), thumbBytes...)
	return imgPath, thumbPath, nil
}

func (b *mockBlobStore) ReadImage(path string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	data, ok := b.blobs[path]
	if !ok {
		return nil, errors.New("blob not found")
	}
	return append([]byte(nil), data...), nil
}

type mockAutomationHook struct {
	mu    sync.Mutex
	items []domain.ClipboardItem
}

func (a *mockAutomationHook) OnClipboardCaptured(ctx context.Context, item domain.ClipboardItem) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.items = append(a.items, item)
}

func (a *mockAutomationHook) CapturedCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.items)
}

func makeSyntheticPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func makeSyntheticJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// --- Tests ---

func TestDetectContentKind(t *testing.T) {
	cases := []struct {
		name string
		text string
		want domain.ContentKind
	}{
		{"url https", "https://example.com/docs?q=1&b=2", domain.ContentKindURL},
		{"url http", "http://localhost:8080/health", domain.ContentKindURL},
		{"color hex 3", "#f0a", domain.ContentKindColor},
		{"color hex 6", "#1E90FF", domain.ContentKindColor},
		{"color hex 8", "#1E90FF80", domain.ContentKindColor},
		{"color rgb", "rgb(255, 128, 0)", domain.ContentKindColor},
		{"color rgba", "rgba(10, 20, 30, 0.5)", domain.ContentKindColor},
		{"color hsl", "hsl(120, 50%, 40%)", domain.ContentKindColor},
		{"json object", `{"name":"cliphub","version":3}`, domain.ContentKindJSON},
		{"json array", `[1, 2, "three"]`, domain.ContentKindJSON},
		{"xml", `<?xml version="1.0"?><note><to>User</to></note>`, domain.ContentKindXML},
		{"svg", `<svg width="24" height="24"><circle cx="12" cy="12" r="10"/></svg>`, domain.ContentKindXML},
		{"email", "alice.smith@example.org", domain.ContentKindEmail},
		{"phone intl", "+1 (555) 123-4567", domain.ContentKindPhone},
		{"unix path", "/usr/local/bin/cliphub", domain.ContentKindPath},
		{"home path", "~/Documents/notes.md", domain.ContentKindPath},
		{"windows path", `C:\Users\Alice\report.pdf`, domain.ContentKindPath},
		{"image path png", "/Users/me/Pictures/shot.png", domain.ContentKindImagePath},
		{"image path spaces", "/Users/me/Library/Application Support/PixPin/Temp/PixPin_20261203_182746.jpg", domain.ContentKindImagePath},
		{"image path home", "~/Desktop/a.webp", domain.ContentKindImagePath},
		{"image path file url", "file:///tmp/a.heic", domain.ContentKindImagePath},
		{"image path relative", "./out/chart.svg", domain.ContentKindImagePath},
		{"image path uppercase ext", "/tmp/PHOTO.PNG", domain.ContentKindImagePath},
		{"image path trailing spaces", "  /tmp/a.jpeg  ", domain.ContentKindImagePath},
		{"non image path", "/tmp/notes.txt", domain.ContentKindPath},
		{"image ext without dir", "shot.png", domain.ContentKindPlain},
		{"image path multiline", "/tmp/a.png\n/tmp/b.png", domain.ContentKindPlain},
		{"markdown", "# Title\n\n- item one\n- [link](https://example.com)", domain.ContentKindMarkdown},
		{"code go", "package main\n\nfunc add(a, b int) int {\n\treturn a + b\n}", domain.ContentKindCode},
		{"code js", "const greet = (name) => {\n  return `Hello ${name}`;\n};", domain.ContentKindCode},
		{"plain", "Remember to buy milk and coffee tomorrow morning.", domain.ContentKindPlain},
		{"empty", "   ", domain.ContentKindPlain},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectContentKind(tc.text)
			if got != tc.want {
				t.Fatalf("DetectContentKind(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestComputeHashDeterministic(t *testing.T) {
	p1 := &platform.ClipboardPayload{
		Text: "hello\r\nworld",
		Files: []domain.FileEntry{
			{Path: "/tmp/b.txt"},
			{Path: "/tmp/a.txt"},
		},
	}
	p2 := &platform.ClipboardPayload{
		Text: "hello\nworld",
		Files: []domain.FileEntry{
			{Path: "/tmp/a.txt"},
			{Path: "/tmp/b.txt"},
		},
	}

	h1 := ComputeHash(p1)
	h2 := ComputeHash(p2)
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected deterministic matching hashes, got %q vs %q", h1, h2)
	}
}

func TestProcessImageThumbnail(t *testing.T) {
	raw := makeSyntheticPNG(640, 320)
	pngBytes, thumbBytes, w, h, format, err := ProcessImage(raw, 320)
	if err != nil {
		t.Fatalf("ProcessImage failed: %v", err)
	}
	if w != 640 || h != 320 || format != "png" {
		t.Fatalf("unexpected metadata: w=%d h=%d format=%q", w, h, format)
	}
	if len(pngBytes) == 0 || len(thumbBytes) == 0 {
		t.Fatal("expected non-empty png and thumb bytes")
	}

	thumbCfg, err := png.DecodeConfig(bytes.NewReader(thumbBytes))
	if err != nil {
		t.Fatalf("decode thumb config failed: %v", err)
	}
	if thumbCfg.Width != 320 || thumbCfg.Height != 160 {
		t.Fatalf("unexpected thumb dimensions %dx%d, want 320x160", thumbCfg.Width, thumbCfg.Height)
	}

	// Small image should not be upscaled.
	small := makeSyntheticPNG(100, 80)
	_, smallThumb, sw, sh, _, err := ProcessImage(small, 320)
	if err != nil {
		t.Fatalf("ProcessImage small failed: %v", err)
	}
	if sw != 100 || sh != 80 {
		t.Fatalf("unexpected small dimensions %dx%d", sw, sh)
	}
	smallCfg, err := png.DecodeConfig(bytes.NewReader(smallThumb))
	if err != nil {
		t.Fatalf("decode small thumb failed: %v", err)
	}
	if smallCfg.Width != 100 || smallCfg.Height != 80 {
		t.Fatalf("expected unscaled thumb 100x80, got %dx%d", smallCfg.Width, smallCfg.Height)
	}
}

func TestServiceWatchFiltersAndCapture(t *testing.T) {
	cb := newMockClipboard()
	inp := &mockInputProvider{}
	repo := newMockRepo()
	blobs := newMockBlobStore()
	auto := &mockAutomationHook{}

	svc := NewService(Config{
		Clipboard:    cb,
		Input:        inp,
		Repo:         repo,
		Blobs:        blobs,
		Automation:   auto,
		PollInterval: 10 * time.Millisecond,
		MaxThumbSize: 320,
	})

	settings := domain.DefaultAppSettings()
	settings.Privacy.SensitivePatterns = []string{`(?i)secret-[0-9]{4}`, `[invalid(`}
	svc.UpdateSettings(settings)

	var captured []domain.ClipboardItem
	var capMu sync.Mutex
	doneCh := make(chan struct{}, 16)
	svc.OnItemCaptured(func(item domain.ClipboardItem) {
		capMu.Lock()
		captured = append(captured, item)
		capMu.Unlock()
		doneCh <- struct{}{}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer svc.Stop()

	// 1. Ignored app should be skipped.
	cb.Emit(platform.ClipboardPayload{
		Text:      "vault-password",
		SourceApp: "com.1password.1password",
	})
	// 2. Concealed payload should be skipped.
	cb.Emit(platform.ClipboardPayload{
		Text:      "concealed-otp",
		Concealed: true,
	})
	// 3. Sensitive regex match should be skipped (and invalid regex ignored safely).
	cb.Emit(platform.ClipboardPayload{
		Text: "token is secret-9876",
	})
	// 4. Incognito mode should skip capture.
	if !svc.ToggleIncognito() {
		t.Fatal("expected incognito to toggle on")
	}
	cb.Emit(platform.ClipboardPayload{
		Text: "incognito-note",
	})
	// Allow the watcher goroutine to consume the event while incognito is active.
	time.Sleep(30 * time.Millisecond)
	if svc.ToggleIncognito() {
		t.Fatal("expected incognito to toggle off")
	}

	// 5. Valid text/HTML item should be captured.
	cb.Emit(platform.ClipboardPayload{
		Text:      "https://cliphub.dev",
		HTML:      `<a href="https://cliphub.dev">ClipHub</a>`,
		SourceApp: "com.apple.Safari",
	})
	// 6. Valid image item should be captured and thumbnailed.
	cb.Emit(platform.ClipboardPayload{
		Image:       makeSyntheticPNG(640, 480),
		ImageFormat: "png",
	})
	// 7. Valid files item should be captured.
	cb.Emit(platform.ClipboardPayload{
		Files: []domain.FileEntry{
			{Path: "/tmp/demo.txt", Name: "demo.txt", Size: 512},
		},
	})

	for i := 0; i < 3; i++ {
		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for captured items (received %d)", i)
		}
	}
	// Give any stray event a brief moment to ensure filtered items did not enter.
	time.Sleep(30 * time.Millisecond)

	if repo.Count() != 3 {
		t.Fatalf("expected 3 captured items, got %d", repo.Count())
	}
	if auto.CapturedCount() != 3 {
		t.Fatalf("expected 3 automation triggers, got %d", auto.CapturedCount())
	}

	all := repo.All()
	if all[0].ContentType != domain.ContentTypeHTML || all[0].ContentKind != domain.ContentKindURL {
		t.Fatalf("unexpected first item classification: type=%q kind=%q", all[0].ContentType, all[0].ContentKind)
	}
	if all[1].ContentType != domain.ContentTypeImage || all[1].ImagePath == "" || all[1].ThumbnailPath == "" {
		t.Fatalf("expected saved image and thumbnail paths on item 2: %+v", all[1])
	}
	if all[2].ContentType != domain.ContentTypeFiles || all[2].ContentKind != domain.ContentKindPath {
		t.Fatalf("unexpected third item classification: type=%q kind=%q", all[2].ContentType, all[2].ContentKind)
	}
}

func TestServiceSelfWriteSuppression(t *testing.T) {
	cb := newMockClipboard()
	repo := newMockRepo()
	auto := &mockAutomationHook{}

	svc := NewService(Config{
		Clipboard:    cb,
		Repo:         repo,
		Automation:   auto,
		PollInterval: 10 * time.Millisecond,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer svc.Stop()

	payload := &platform.ClipboardPayload{Text: "rewritten-by-cliphub"}
	if err := svc.WriteAndSuppress(ctx, payload, time.Second); err != nil {
		t.Fatalf("WriteAndSuppress failed: %v", err)
	}

	// Simulate OS watcher reporting the self-write.
	cb.Emit(*payload)
	time.Sleep(40 * time.Millisecond)

	if repo.Count() != 0 {
		t.Fatalf("expected suppressed self-write not to be stored, got %d items", repo.Count())
	}
	if auto.CapturedCount() != 0 {
		t.Fatalf("expected suppressed self-write not to trigger automation, got %d", auto.CapturedCount())
	}

	// Non-suppressed event should still be captured normally.
	captured := make(chan domain.ClipboardItem, 1)
	svc.OnItemCaptured(func(item domain.ClipboardItem) {
		captured <- item
	})
	cb.Emit(platform.ClipboardPayload{Text: "user-copied-text"})

	select {
	case item := <-captured:
		if item.TextContent != "user-copied-text" {
			t.Fatalf("unexpected item text %q", item.TextContent)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for non-suppressed item")
	}
}

func TestServicePasteStackAndMergeAndPaste(t *testing.T) {
	cb := newMockClipboard()
	inp := &mockInputProvider{}
	repo := newMockRepo()

	svc := NewService(Config{
		Clipboard: cb,
		Input:     inp,
		Repo:      repo,
	})

	settings := domain.DefaultAppSettings()
	settings.Paste.SimulatePasteDelayMs = 0
	settings.Paste.RestoreDelayMs = 0
	settings.Paste.RestoreClipboardAfterPaste = true
	svc.UpdateSettings(settings)

	ctx := context.Background()
	// Pre-populate OS clipboard to verify restore-after-paste works cleanly.
	_ = cb.Write(ctx, &platform.ClipboardPayload{Text: "prior-clipboard"})

	item1, _ := repo.Save(ctx, &domain.ClipboardItem{
		ID:          "1",
		ContentType: domain.ContentTypeText,
		TextContent: "alpha",
		ContentHash: "h1",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)
	item2, _ := repo.Save(ctx, &domain.ClipboardItem{
		ID:          "2",
		ContentType: domain.ContentTypeHTML,
		TextContent: "beta",
		HTMLContent: "<b>beta</b>",
		ContentHash: "h2",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}, false)

	stack, err := svc.EnqueueStack(ctx, []string{item1.ID, item2.ID})
	if err != nil {
		t.Fatalf("EnqueueStack failed: %v", err)
	}
	if len(stack) != 2 || len(svc.GetStack()) != 2 {
		t.Fatalf("expected stack length 2, got %d", len(stack))
	}

	popped1, err := svc.PopAndPasteStack(ctx)
	if err != nil || popped1 == nil || popped1.ID != "1" {
		t.Fatalf("unexpected first pop: item=%+v err=%v", popped1, err)
	}
	popped2, err := svc.PopAndPasteStack(ctx)
	if err != nil || popped2 == nil || popped2.ID != "2" {
		t.Fatalf("unexpected second pop: item=%+v err=%v", popped2, err)
	}
	popped3, err := svc.PopAndPasteStack(ctx)
	if err != nil || popped3 != nil {
		t.Fatalf("expected empty stack pop (nil, nil), got (%+v, %v)", popped3, err)
	}

	// Verify ClearStack
	_, _ = svc.EnqueueStack(ctx, []string{item1.ID})
	svc.ClearStack()
	if len(svc.GetStack()) != 0 {
		t.Fatal("expected stack to be empty after ClearStack")
	}

	// Verify MergeAndPaste
	if err := svc.MergeAndPaste(ctx, []string{item1.ID, item2.ID}, " | "); err != nil {
		t.Fatalf("MergeAndPaste failed: %v", err)
	}

	if inp.PasteCount() != 3 {
		t.Fatalf("expected 3 simulated pastes (2 stack + 1 merge), got %d", inp.PasteCount())
	}

	// Writes should include: alpha, restore prior, <b>beta</b>, restore prior, "alpha | beta", restore prior.
	cb.mu.Lock()
	writes := append([]platform.ClipboardPayload(nil), cb.writes...)
	cb.mu.Unlock()

	foundMerged := false
	for _, w := range writes {
		if w.Text == "alpha | beta" {
			foundMerged = true
		}
	}
	if !foundMerged {
		t.Fatalf("expected merged write 'alpha | beta' in %+v", writes)
	}
	cur, _ := cb.ReadAll(ctx)
	if cur.Text != "prior-clipboard" {
		t.Fatalf("expected clipboard restored to 'prior-clipboard', got %q", cur.Text)
	}
}

func TestServicePasteQueueOrderRemoveAndHistoryUpdate(t *testing.T) {
	cb := newMockClipboard()
	inp := &mockInputProvider{}
	repo := newMockRepo()

	svc := NewService(Config{
		Clipboard: cb,
		Input:     inp,
		Repo:      repo,
	})
	settings := domain.DefaultAppSettings()
	settings.Paste.SimulatePasteDelayMs = 0
	settings.Paste.RestoreDelayMs = 0
	settings.Paste.RestoreClipboardAfterPaste = false
	svc.UpdateSettings(settings)

	var stackUpdates [][]domain.ClipboardItem
	svc.OnStackChanged(func(items []domain.ClipboardItem) {
		stackUpdates = append(stackUpdates, items)
	})
	var captured []domain.ClipboardItem
	svc.OnItemCaptured(func(item domain.ClipboardItem) {
		captured = append(captured, item)
	})

	ctx := context.Background()
	base := time.Now().UTC().Add(-time.Minute)
	itemA, _ := repo.Save(ctx, &domain.ClipboardItem{ID: "a", ContentType: domain.ContentTypeText, TextContent: "A", ContentHash: "ha", CreatedAt: base, UpdatedAt: base}, false)
	itemB, _ := repo.Save(ctx, &domain.ClipboardItem{ID: "b", ContentType: domain.ContentTypeText, TextContent: "B", ContentHash: "hb", CreatedAt: base, UpdatedAt: base}, false)
	itemC, _ := repo.Save(ctx, &domain.ClipboardItem{ID: "c", ContentType: domain.ContentTypeText, TextContent: "C", ContentHash: "hc", CreatedAt: base, UpdatedAt: base}, false)

	// Enqueue with duplicate ID ("a", "b", "a", "c") to verify index-based operations.
	_, err := svc.EnqueueStack(ctx, []string{itemA.ID, itemB.ID, itemA.ID, itemC.ID})
	if err != nil {
		t.Fatalf("EnqueueStack failed: %v", err)
	}

	// ReverseStack: [c, a, b, a]
	rev := svc.ReverseStack()
	if len(rev) != 4 || rev[0].ID != "c" || rev[1].ID != "a" || rev[2].ID != "b" || rev[3].ID != "a" {
		t.Fatalf("unexpected ReverseStack order: %+v", rev)
	}

	// MoveStackItem forward (0 -> 2): [a, b, c, a]
	moved, err := svc.MoveStackItem(0, 2)
	if err != nil {
		t.Fatalf("MoveStackItem forward failed: %v", err)
	}
	if moved[0].ID != "a" || moved[1].ID != "b" || moved[2].ID != "c" || moved[3].ID != "a" {
		t.Fatalf("unexpected MoveStackItem(0, 2): %+v", moved)
	}

	// MoveStackItem backward (3 -> 1): [a, a, b, c]
	moved, err = svc.MoveStackItem(3, 1)
	if err != nil {
		t.Fatalf("MoveStackItem backward failed: %v", err)
	}
	if moved[0].ID != "a" || moved[1].ID != "a" || moved[2].ID != "b" || moved[3].ID != "c" {
		t.Fatalf("unexpected MoveStackItem(3, 1): %+v", moved)
	}

	// Out-of-range MoveStackItem returns error.
	if _, err := svc.MoveStackItem(-1, 0); err == nil {
		t.Fatal("expected error for negative fromIndex")
	}
	if _, err := svc.MoveStackItem(0, 10); err == nil {
		t.Fatal("expected error for out-of-range toIndex")
	}

	// RemoveStackItem removes specific duplicate index (index 1 -> [a, b, c]).
	rem, err := svc.RemoveStackItem(1)
	if err != nil {
		t.Fatalf("RemoveStackItem failed: %v", err)
	}
	if len(rem) != 3 || rem[0].ID != "a" || rem[1].ID != "b" || rem[2].ID != "c" {
		t.Fatalf("unexpected RemoveStackItem(1): %+v", rem)
	}
	if _, err := svc.RemoveStackItem(99); err == nil {
		t.Fatal("expected error for out-of-range RemoveStackItem")
	}

	// PopAndPasteStack updates existing item history & emits OnItemCaptured.
	popped, err := svc.PopAndPasteStack(ctx)
	if err != nil || popped == nil || popped.ID != "a" {
		t.Fatalf("PopAndPasteStack(a): popped=%+v err=%v", popped, err)
	}
	if popped.UseCount != 1 || !popped.UpdatedAt.After(base) {
		t.Fatalf("expected UseCount=1 and updated timestamp, got use=%d updated=%v", popped.UseCount, popped.UpdatedAt)
	}
	if len(captured) != 1 || captured[0].ID != "a" {
		t.Fatalf("expected OnItemCaptured for a, got %+v", captured)
	}

	// Simulate item "b" deleted from repo after being queued; popping re-saves & emits OnItemCaptured.
	repo.mu.Lock()
	delete(repo.items, "b")
	repo.mu.Unlock()

	poppedB, err := svc.PopAndPasteStack(ctx)
	if err != nil || poppedB == nil || poppedB.TextContent != "B" {
		t.Fatalf("PopAndPasteStack(deleted b): popped=%+v err=%v", poppedB, err)
	}
	if len(captured) != 2 || captured[1].TextContent != "B" || captured[1].UseCount != 1 {
		t.Fatalf("expected re-saved item B captured, got %+v", captured)
	}
	if len(stackUpdates) < 6 {
		t.Fatalf("expected OnStackChanged notifications, got %d", len(stackUpdates))
	}
}

func TestServiceRecordPayloadWritesAndCaptures(t *testing.T) {
	cb := newMockClipboard()
	repo := newMockRepo()
	svc := NewService(Config{Clipboard: cb, Input: &mockInputProvider{}, Repo: repo})
	svc.UpdateSettings(domain.DefaultAppSettings())

	var captured []domain.ClipboardItem
	svc.OnItemCaptured(func(item domain.ClipboardItem) { captured = append(captured, item) })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer svc.Stop()

	if err := svc.RecordPayload(ctx, &platform.ClipboardPayload{Text: "command-output"}); err != nil {
		t.Fatalf("RecordPayload failed: %v", err)
	}
	if repo.Count() != 1 {
		t.Fatalf("expected the command output in history, got %d items", repo.Count())
	}
	if len(captured) != 1 || captured[0].TextContent != "command-output" {
		t.Fatalf("unexpected captured items: %#v", captured)
	}

	// The watcher reports the self-write; it must not be recorded a second time.
	cb.Emit(platform.ClipboardPayload{Text: "command-output"})
	time.Sleep(40 * time.Millisecond)
	if repo.Count() != 1 {
		t.Fatalf("expected the self-write to be suppressed, got %d items", repo.Count())
	}

	// Incognito mode records nothing.
	svc.ToggleIncognito()
	if err := svc.RecordPayload(ctx, &platform.ClipboardPayload{Text: "secret-output"}); err != nil {
		t.Fatalf("RecordPayload in incognito failed: %v", err)
	}
	if repo.Count() != 1 {
		t.Fatalf("expected no capture in incognito mode, got %d items", repo.Count())
	}
}

func TestSingleImageFileCaptureAndFallbacks(t *testing.T) {
	t.Run("image bytes alongside single image file win as image without double counting size", func(t *testing.T) {
		cb := newMockClipboard()
		repo := newMockRepo()
		blobs := newMockBlobStore()
		svc := NewService(Config{Clipboard: cb, Repo: repo, Blobs: blobs})

		imgBytes := makeSyntheticPNG(120, 80)
		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Image:       imgBytes,
			ImageFormat: "png",
			Files: []domain.FileEntry{
				{Path: "/Users/me/Library/Application Support/PixPin/Temp/PixPin_20261207_172824.jpg", Name: "PixPin_20261207_172824.jpg", Size: 102400},
			},
			Types: []domain.ContentType{domain.ContentTypeFiles, domain.ContentTypeImage},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected capture to succeed")
		}
		if item.ContentType != domain.ContentTypeImage || item.ContentKind != domain.ContentKindPlain {
			t.Fatalf("unexpected classification: type=%q kind=%q", item.ContentType, item.ContentKind)
		}
		if item.ByteSize != int64(len(imgBytes)) {
			t.Fatalf("ByteSize = %d, want %d (must not double count file size)", item.ByteSize, len(imgBytes))
		}
		if item.ImagePath == "" || item.ThumbnailPath == "" {
			t.Fatalf("expected saved image and thumbnail paths, got %+v", item)
		}
	})

	t.Run("files-only local jpeg is imported as image and survives temp file deletion on copy", func(t *testing.T) {
		dir := t.TempDir()
		jpgPath := filepath.Join(dir, "PixPin_20261207_172824.jpg")
		jpgBytes := makeSyntheticJPEG(320, 180)
		if err := os.WriteFile(jpgPath, jpgBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		cb := newMockClipboard()
		repo := newMockRepo()
		blobs := newMockBlobStore()
		svc := NewService(Config{Clipboard: cb, Repo: repo, Blobs: blobs})

		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Files: []domain.FileEntry{
				{Path: jpgPath, Name: "PixPin_20261207_172824.jpg", Size: int64(len(jpgBytes))},
			},
			Types: []domain.ContentType{domain.ContentTypeFiles},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected capture to succeed")
		}
		if item.ContentType != domain.ContentTypeImage || item.ContentKind != domain.ContentKindPlain {
			t.Fatalf("unexpected classification: type=%q kind=%q", item.ContentType, item.ContentKind)
		}
		if item.ImageWidth != 320 || item.ImageHeight != 180 || item.ImagePath == "" {
			t.Fatalf("unexpected image metadata: %+v", item)
		}

		// Delete temp file (like PixPin cleaning up Temp) and copy item back.
		if err := os.Remove(jpgPath); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		if err := svc.CopyItem(context.Background(), item.ID, false); err != nil {
			t.Fatalf("CopyItem: %v", err)
		}
		cur, err := cb.ReadAll(context.Background())
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if len(cur.Image) == 0 || len(cur.Files) != 0 {
			t.Fatalf("expected image bytes and pruned deleted temp file, got image=%d files=%v", len(cur.Image), cur.Files)
		}
	})

	t.Run("non-image single file with icon bitmap stays files", func(t *testing.T) {
		cb := newMockClipboard()
		repo := newMockRepo()
		blobs := newMockBlobStore()
		svc := NewService(Config{Clipboard: cb, Repo: repo, Blobs: blobs})

		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Image: makeSyntheticPNG(64, 64),
			Files: []domain.FileEntry{
				{Path: "/tmp/report.pdf", Name: "report.pdf", Size: 2048},
			},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected capture to succeed")
		}
		if item.ContentType != domain.ContentTypeFiles || item.ContentKind != domain.ContentKindPath || item.ImagePath != "" {
			t.Fatalf("expected files/path without image blob, got %+v", item)
		}
	})

	t.Run("multiple image files stay files", func(t *testing.T) {
		svc := NewService(Config{Repo: newMockRepo(), Blobs: newMockBlobStore()})
		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Files: []domain.FileEntry{
				{Path: "/tmp/a.jpg", Name: "a.jpg", Size: 100},
				{Path: "/tmp/b.jpg", Name: "b.jpg", Size: 200},
			},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected capture to succeed")
		}
		if item.ContentType != domain.ContentTypeFiles || item.ContentKind != domain.ContentKindPath {
			t.Fatalf("expected files/path, got type=%q kind=%q", item.ContentType, item.ContentKind)
		}
	})

	t.Run("missing or svg image file falls back to files with image_path kind", func(t *testing.T) {
		dir := t.TempDir()
		svgPath := filepath.Join(dir, "icon.svg")
		if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		svc := NewService(Config{Repo: newMockRepo(), Blobs: newMockBlobStore()})

		for _, fp := range []string{"/nonexistent/shot.png", svgPath} {
			item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
				Files: []domain.FileEntry{{Path: fp, Name: filepath.Base(fp), Size: 64}},
			}, time.Now().UTC())
			if !ok {
				t.Fatalf("expected fallback capture for %s", fp)
			}
			if item.ContentType != domain.ContentTypeFiles || item.ContentKind != domain.ContentKindImagePath {
				t.Fatalf("for %s: got type=%q kind=%q, want files/image_path", fp, item.ContentType, item.ContentKind)
			}
		}
	})

	t.Run("oversized local image file is kept as files/image_path instead of dropped", func(t *testing.T) {
		dir := t.TempDir()
		jpgPath := filepath.Join(dir, "big.jpg")
		jpgBytes := makeSyntheticJPEG(400, 300)
		if err := os.WriteFile(jpgPath, jpgBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		svc := NewService(Config{Repo: newMockRepo(), Blobs: newMockBlobStore()})
		settings := domain.DefaultAppSettings()
		settings.Retention.MaxItemSizeBytes = 100 // smaller than jpgBytes
		svc.UpdateSettings(settings)

		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Files: []domain.FileEntry{{Path: jpgPath, Name: "big.jpg", Size: int64(len(jpgBytes))}},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected oversized local image file to fall back to files/image_path")
		}
		if item.ContentType != domain.ContentTypeFiles || item.ContentKind != domain.ContentKindImagePath || item.ImagePath != "" {
			t.Fatalf("unexpected item: %+v", item)
		}
	})

	t.Run("SaveImages disabled does not import local jpeg as image blob", func(t *testing.T) {
		dir := t.TempDir()
		jpgPath := filepath.Join(dir, "shot.jpg")
		jpgBytes := makeSyntheticJPEG(160, 120)
		if err := os.WriteFile(jpgPath, jpgBytes, 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		svc := NewService(Config{Repo: newMockRepo(), Blobs: newMockBlobStore()})
		settings := domain.DefaultAppSettings()
		settings.Retention.SaveImages = false
		svc.UpdateSettings(settings)

		item, ok := svc.capture(context.Background(), platform.ClipboardPayload{
			Files: []domain.FileEntry{{Path: jpgPath, Name: "shot.jpg", Size: int64(len(jpgBytes))}},
		}, time.Now().UTC())
		if !ok {
			t.Fatal("expected capture to succeed")
		}
		if item.ContentType != domain.ContentTypeFiles || item.ContentKind != domain.ContentKindImagePath || item.ImagePath != "" {
			t.Fatalf("expected files/image_path without image blob, got %+v", item)
		}
	})
}

func TestCurrentHashTrackingAndRestore(t *testing.T) {
	cb := newMockClipboard()
	inp := &mockInputProvider{}
	repo := newMockRepo()

	svc := NewService(Config{
		Clipboard:    cb,
		Input:        inp,
		Repo:         repo,
		PollInterval: 10 * time.Millisecond,
	})
	settings := domain.DefaultAppSettings()
	settings.Paste.SimulatePasteDelayMs = 0
	settings.Paste.RestoreDelayMs = 0
	settings.Paste.RestoreClipboardAfterPaste = true
	svc.UpdateSettings(settings)

	var changes []string
	var chMu sync.Mutex
	svc.OnCurrentChanged(func(hash string) {
		chMu.Lock()
		changes = append(changes, hash)
		chMu.Unlock()
	})

	captured := make(chan domain.ClipboardItem, 8)
	svc.OnItemCaptured(func(item domain.ClipboardItem) {
		captured <- item
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer svc.Stop()

	cb.Emit(platform.ClipboardPayload{Text: "alpha"})
	itemA := <-captured
	if got := svc.CurrentHash(); got != itemA.ContentHash {
		t.Fatalf("CurrentHash after A = %q, want %q", got, itemA.ContentHash)
	}

	cb.Emit(platform.ClipboardPayload{Text: "beta"})
	itemB := <-captured
	if got := svc.CurrentHash(); got != itemB.ContentHash {
		t.Fatalf("CurrentHash after B = %q, want %q", got, itemB.ContentHash)
	}

	// Copy A -> CurrentHash becomes A.
	if err := svc.CopyItem(ctx, itemA.ID, false); err != nil {
		t.Fatalf("CopyItem(A): %v", err)
	}
	if got := svc.CurrentHash(); got != itemA.ContentHash {
		t.Fatalf("CurrentHash after CopyItem(A) = %q, want %q", got, itemA.ContentHash)
	}

	// Paste B with restore enabled -> CurrentHash transitions B -> A.
	chMu.Lock()
	changes = nil
	chMu.Unlock()
	if err := svc.PasteItem(ctx, itemB.ID, false); err != nil {
		t.Fatalf("PasteItem(B): %v", err)
	}
	if got := svc.CurrentHash(); got != itemA.ContentHash {
		t.Fatalf("CurrentHash after PasteItem(B)+restore = %q, want %q", got, itemA.ContentHash)
	}
	chMu.Lock()
	gotSeq := append([]string(nil), changes...)
	chMu.Unlock()
	if len(gotSeq) != 2 || gotSeq[0] != itemB.ContentHash || gotSeq[1] != itemA.ContentHash {
		t.Fatalf("expected transitions [B, A], got %v", gotSeq)
	}

	// Concealed payload clears CurrentHash so stale items are not marked current.
	cb.Emit(platform.ClipboardPayload{Text: "secret", Concealed: true})
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && svc.CurrentHash() != "" {
		time.Sleep(10 * time.Millisecond)
	}
	if got := svc.CurrentHash(); got != "" {
		t.Fatalf("expected CurrentHash cleared on concealed copy, got %q", got)
	}

	// Incognito copy also clears CurrentHash.
	if err := svc.CopyItem(ctx, itemA.ID, false); err != nil {
		t.Fatalf("CopyItem(A) before incognito: %v", err)
	}
	svc.ToggleIncognito()
	cb.Emit(platform.ClipboardPayload{Text: "incognito-secret"})
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && svc.CurrentHash() != "" {
		time.Sleep(10 * time.Millisecond)
	}
	if got := svc.CurrentHash(); got != "" {
		t.Fatalf("expected CurrentHash cleared on incognito copy, got %q", got)
	}
}
