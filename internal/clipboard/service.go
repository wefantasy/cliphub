package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
)

const (
	defaultPollInterval      = 300 * time.Millisecond
	defaultSuppressionTTL    = 2 * time.Second
	defaultRestoreDelayMs    = 300
	defaultPasteDelayMs      = 50
	maxLocalImageImportBytes = 32 << 20
)

var (
	// ErrClipboardUnavailable is returned when no ClipboardProvider is configured.
	ErrClipboardUnavailable = errors.New("clipboard provider not configured")
	// ErrRepositoryUnavailable is returned when no Repository is configured.
	ErrRepositoryUnavailable = errors.New("clipboard repository not configured")
	// ErrEmptyPastePayload is returned when an item has no content compatible with the requested paste mode.
	ErrEmptyPastePayload = errors.New("item has no pasteable content")
)

// Repository defines the narrow persistence contract required by the clipboard service.
type Repository interface {
	Save(ctx context.Context, item *domain.ClipboardItem, deduplicate bool) (*domain.ClipboardItem, error)
	GetByID(ctx context.Context, id string) (*domain.ClipboardItem, error)
	IncrementUseCount(ctx context.Context, id string) error
	Prune(ctx context.Context, retention domain.RetentionSettings) error
}

// BlobStore defines the narrow binary image storage contract required by the clipboard service.
type BlobStore interface {
	SaveImage(id string, pngBytes []byte, thumbBytes []byte) (imagePath string, thumbPath string, err error)
	ReadImage(path string) ([]byte, error)
}

// SettingsProvider supplies the current application settings.
type SettingsProvider interface {
	GetSettings(ctx context.Context) (domain.AppSettings, error)
}

// AutomationHook receives non-suppressed captured clipboard items.
type AutomationHook interface {
	OnClipboardCaptured(ctx context.Context, item domain.ClipboardItem)
}

// Config configures a clipboard Service instance.
type Config struct {
	Clipboard    platform.ClipboardProvider
	Input        platform.InputProvider
	Repo         Repository
	Blobs        BlobStore
	Settings     SettingsProvider
	Automation   AutomationHook
	PollInterval time.Duration
	MaxThumbSize int
}

// Service manages OS clipboard watching, intelligence, privacy filtering, self-write suppression,
// paste/restore orchestration, and the sequential paste stack.
type Service struct {
	clipboard    platform.ClipboardProvider
	input        platform.InputProvider
	repo         Repository
	blobs        BlobStore
	settingsProv SettingsProvider
	automation   AutomationHook
	pollInterval time.Duration
	maxThumbSize int

	mu             sync.RWMutex
	settings       domain.AppSettings
	incognito      bool
	incognitoUntil time.Time
	currentHash    string
	running        bool
	cancel         context.CancelFunc
	wg             sync.WaitGroup

	suppressMu sync.Mutex
	suppressed map[string]time.Time

	stackMu sync.Mutex
	stack   []domain.ClipboardItem

	cbMu               sync.RWMutex
	captureListeners   []func(item domain.ClipboardItem)
	incognitoListeners []func(enabled bool)
	currentListeners   []func(hash string)
	stackListeners     []func(items []domain.ClipboardItem)
}

// NewService constructs a clipboard Service with the provided dependencies.
func NewService(cfg Config) *Service {
	poll := cfg.PollInterval
	if poll <= 0 {
		poll = defaultPollInterval
	}
	thumbSize := cfg.MaxThumbSize
	if thumbSize <= 0 {
		thumbSize = defaultMaxThumbSize
	}

	settings := domain.DefaultAppSettings()
	if cfg.Settings != nil {
		if loaded, err := cfg.Settings.GetSettings(context.Background()); err == nil {
			settings = loaded
		}
	}

	s := &Service{
		clipboard:    cfg.Clipboard,
		input:        cfg.Input,
		repo:         cfg.Repo,
		blobs:        cfg.Blobs,
		settingsProv: cfg.Settings,
		automation:   cfg.Automation,
		pollInterval: poll,
		maxThumbSize: thumbSize,
		settings:     settings,
		suppressed:   make(map[string]time.Time),
	}
	s.applyIncognitoLocked(settings.Privacy.IncognitoMode, settings.Privacy.IncognitoTimeoutMinutes)
	return s
}

// Start begins watching the OS clipboard until ctx is cancelled or Stop is called.
func (s *Service) Start(ctx context.Context) error {
	if s.clipboard == nil {
		return ErrClipboardUnavailable
	}

	if s.settingsProv != nil {
		if loaded, err := s.settingsProv.GetSettings(ctx); err == nil {
			s.UpdateSettings(loaded)
		}
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}
	watchCtx, cancel := context.WithCancel(ctx)
	events, err := s.clipboard.Watch(watchCtx, s.pollInterval)
	if err != nil {
		cancel()
		s.mu.Unlock()
		return fmt.Errorf("watch clipboard: %w", err)
	}
	s.running = true
	s.cancel = cancel
	s.wg.Add(1)
	s.mu.Unlock()

	if initial, readErr := s.clipboard.ReadAll(watchCtx); readErr == nil && !isPayloadEmpty(initial) {
		curSettings := s.GetSettings()
		if !curSettings.Privacy.IgnoreConcealedTypes || (!initial.Concealed && !initial.Transient) {
			filtered := filterPayloadFormats(*initial, curSettings.Retention)
			if !isPayloadEmpty(&filtered) {
				s.setCurrentHash(ComputeHash(&filtered))
			}
		}
	}

	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			s.running = false
			s.cancel = nil
			s.mu.Unlock()
		}()

		for {
			select {
			case <-watchCtx.Done():
				return
			case ev, ok := <-events:
				if !ok {
					return
				}
				s.handleEvent(watchCtx, ev)
			}
		}
	}()

	return nil
}

// Stop stops the clipboard watcher and waits for background work to finish.
func (s *Service) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

// OnItemCaptured registers a callback invoked whenever a new clipboard item is captured and saved.
func (s *Service) OnItemCaptured(fn func(item domain.ClipboardItem)) {
	if fn == nil {
		return
	}
	s.cbMu.Lock()
	s.captureListeners = append(s.captureListeners, fn)
	s.cbMu.Unlock()
}

// OnIncognitoChanged registers a callback invoked whenever incognito mode changes.
func (s *Service) OnIncognitoChanged(fn func(enabled bool)) {
	if fn == nil {
		return
	}
	s.cbMu.Lock()
	s.incognitoListeners = append(s.incognitoListeners, fn)
	s.cbMu.Unlock()
}

// OnCurrentChanged registers a callback invoked whenever the live system clipboard hash changes.
func (s *Service) OnCurrentChanged(fn func(hash string)) {
	if fn == nil {
		return
	}
	s.cbMu.Lock()
	s.currentListeners = append(s.currentListeners, fn)
	s.cbMu.Unlock()
}

// OnStackChanged registers a callback invoked whenever the paste queue changes.
func (s *Service) OnStackChanged(fn func(items []domain.ClipboardItem)) {
	if fn == nil {
		return
	}
	s.cbMu.Lock()
	s.stackListeners = append(s.stackListeners, fn)
	s.cbMu.Unlock()
}

// CurrentHash returns the content hash currently on the OS clipboard (or "" when untracked/empty).
func (s *Service) CurrentHash() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.currentHash
}

func (s *Service) setCurrentHash(hash string) {
	s.mu.Lock()
	if s.currentHash == hash {
		s.mu.Unlock()
		return
	}
	s.currentHash = hash
	s.mu.Unlock()

	s.notifyCurrentChanged(hash)
}

// UpdateSettings replaces the active application settings and updates incognito state.
func (s *Service) UpdateSettings(settings domain.AppSettings) {
	s.mu.Lock()
	prevIncognito := s.incognito
	s.settings = settings
	s.applyIncognitoLocked(settings.Privacy.IncognitoMode, settings.Privacy.IncognitoTimeoutMinutes)
	changed := s.incognito != prevIncognito
	newIncognito := s.incognito
	s.mu.Unlock()

	if changed {
		s.notifyIncognito(newIncognito)
	}
}

// GetSettings returns a snapshot of the active application settings.
func (s *Service) GetSettings() domain.AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

// ToggleIncognito flips incognito mode on or off and returns the resulting state.
func (s *Service) ToggleIncognito() bool {
	s.mu.Lock()
	current := s.isIncognitoLocked()
	next := !current
	s.applyIncognitoLocked(next, s.settings.Privacy.IncognitoTimeoutMinutes)
	s.settings.Privacy.IncognitoMode = next
	s.mu.Unlock()

	s.notifyIncognito(next)
	return next
}

// IsIncognito reports whether incognito mode is currently active (enforcing auto-timeout).
func (s *Service) IsIncognito() bool {
	s.mu.Lock()
	was := s.incognito
	now := s.isIncognitoLocked()
	if was && !now {
		s.settings.Privacy.IncognitoMode = false
	}
	s.mu.Unlock()

	if was && !now {
		s.notifyIncognito(false)
	}
	return now
}

func (s *Service) applyIncognitoLocked(enabled bool, timeoutMinutes int) {
	s.incognito = enabled
	if enabled && timeoutMinutes > 0 {
		s.incognitoUntil = time.Now().Add(time.Duration(timeoutMinutes) * time.Minute)
	} else {
		s.incognitoUntil = time.Time{}
	}
}

func (s *Service) isIncognitoLocked() bool {
	if !s.incognito {
		return false
	}
	if !s.incognitoUntil.IsZero() && time.Now().After(s.incognitoUntil) {
		s.incognito = false
		s.incognitoUntil = time.Time{}
		return false
	}
	return true
}

// SuppressHash marks a content hash as self-written for ttl so the watcher ignores it.
func (s *Service) SuppressHash(hash string, ttl time.Duration) {
	if hash == "" {
		return
	}
	if ttl <= 0 {
		ttl = defaultSuppressionTTL
	}
	now := time.Now()
	s.suppressMu.Lock()
	for k, exp := range s.suppressed {
		if now.After(exp) {
			delete(s.suppressed, k)
		}
	}
	s.suppressed[hash] = now.Add(ttl)
	s.suppressMu.Unlock()
}

func (s *Service) isSuppressed(hash string) bool {
	if hash == "" {
		return false
	}
	now := time.Now()
	s.suppressMu.Lock()
	defer s.suppressMu.Unlock()
	exp, ok := s.suppressed[hash]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(s.suppressed, hash)
		return false
	}
	return true
}

func (s *Service) clearSuppression(hash string) {
	if hash == "" {
		return
	}
	s.suppressMu.Lock()
	delete(s.suppressed, hash)
	s.suppressMu.Unlock()
}

func suppressionHashes(payload *platform.ClipboardPayload) []string {
	if payload == nil {
		return nil
	}
	hashes := []string{ComputeHash(payload)}
	if len(payload.Image) > 0 && len(payload.Files) > 0 {
		noFiles := *payload
		noFiles.Files = nil
		noImg := *payload
		noImg.Image = nil
		noImg.ImageFormat = ""
		for _, h := range []string{ComputeHash(&noFiles), ComputeHash(&noImg)} {
			seen := false
			for _, existing := range hashes {
				if existing == h {
					seen = true
					break
				}
			}
			if !seen {
				hashes = append(hashes, h)
			}
		}
	}
	return hashes
}

// WriteAndSuppress registers the payload's hash as self-written before writing it to the OS clipboard.
func (s *Service) WriteAndSuppress(ctx context.Context, payload *platform.ClipboardPayload, ttl time.Duration) error {
	return s.writeAndSuppressWithHash(ctx, payload, ttl, ComputeHash(payload))
}

func (s *Service) writeAndSuppressWithHash(ctx context.Context, payload *platform.ClipboardPayload, ttl time.Duration, logicalHash string) error {
	if s.clipboard == nil {
		return ErrClipboardUnavailable
	}
	if payload == nil {
		return errors.New("nil clipboard payload")
	}
	hashes := suppressionHashes(payload)
	for _, h := range hashes {
		s.SuppressHash(h, ttl)
	}
	if err := s.clipboard.Write(ctx, payload); err != nil {
		for _, h := range hashes {
			s.clearSuppression(h)
		}
		return err
	}
	s.setCurrentHash(logicalHash)
	return nil
}

func (s *Service) handleEvent(ctx context.Context, ev platform.ClipboardEvent) {
	rawPayload := ev.Payload
	if isPayloadEmpty(&rawPayload) {
		s.setCurrentHash("")
		return
	}

	rawHash := ComputeHash(&rawPayload)
	if s.isSuppressed(rawHash) {
		return
	}

	if s.IsIncognito() {
		s.setCurrentHash("")
		return
	}

	if item, ok := s.capture(ctx, rawPayload, ev.Timestamp); ok {
		s.setCurrentHash(item.ContentHash)
		s.notifyCaptured(item)
		if s.automation != nil {
			s.invokeAutomation(ctx, item)
		}
	} else {
		s.setCurrentHash("")
	}
}

// RecordPayload writes payload to the OS clipboard and stores it in history as an entry produced by
// a command (output of paste/copy/rewrite). Self-writes are suppressed, so the clipboard watcher
// must not also capture it; history retention and privacy filters still apply. When the clipboard
// is unavailable the payload is still recorded, with no OS write.
func (s *Service) RecordPayload(ctx context.Context, payload *platform.ClipboardPayload) error {
	if payload == nil {
		return errors.New("nil clipboard payload")
	}
	if s.IsIncognito() {
		return nil
	}
	if isPayloadEmpty(payload) {
		return nil
	}

	if s.clipboard != nil {
		if err := s.WriteAndSuppress(ctx, payload, defaultSuppressionTTL); err != nil {
			return err
		}
	}

	if item, ok := s.capture(ctx, *payload, time.Now()); ok {
		s.setCurrentHash(item.ContentHash)
		s.notifyCaptured(item)
	}
	return nil
}

// capture applies privacy, retention and dedup rules to a clipboard payload and persists the
// resulting item. ok is false when the payload was filtered out or could not be saved.
func (s *Service) capture(ctx context.Context, rawPayload platform.ClipboardPayload, at time.Time) (domain.ClipboardItem, bool) {
	settings := s.GetSettings()

	if settings.Privacy.IgnoreConcealedTypes && (rawPayload.Concealed || rawPayload.Transient) {
		return domain.ClipboardItem{}, false
	}

	if rawPayload.SourceApp == "" && rawPayload.SourceAppName == "" && s.clipboard != nil {
		if appInfo, err := s.clipboard.ActiveApp(ctx); err == nil && appInfo != nil {
			rawPayload.SourceApp = appInfo.Identifier
			rawPayload.SourceAppName = appInfo.Name
			if rawPayload.SourceTitle == "" {
				rawPayload.SourceTitle = appInfo.WindowTitle
			}
		}
	}

	if isIgnoredApp(rawPayload.SourceApp, rawPayload.SourceAppName, settings.Privacy.IgnoredApps) {
		return domain.ClipboardItem{}, false
	}

	if MatchesSensitivePattern(rawPayload.Text, settings.Privacy.SensitivePatterns) {
		return domain.ClipboardItem{}, false
	}
	if rawPayload.Text == "" && MatchesSensitivePattern(rawPayload.HTML, settings.Privacy.SensitivePatterns) {
		return domain.ClipboardItem{}, false
	}

	filtered := filterPayloadFormats(rawPayload, settings.Retention)
	if len(filtered.Image) > 0 && len(filtered.Files) > 0 && !IsSingleImageFile(filtered.Files) {
		filtered.Image = nil
		filtered.ImageFormat = ""
	}
	if settings.Retention.SaveImages && len(filtered.Image) == 0 && IsSingleImageFile(rawPayload.Files) {
		limit := int64(maxLocalImageImportBytes)
		if settings.Retention.MaxItemSizeBytes > 0 {
			remaining := settings.Retention.MaxItemSizeBytes - payloadDataBytes(&filtered)
			if remaining < limit {
				limit = remaining
			}
		}
		if limit > 0 {
			if imgBytes, err := readLocalImageFile(rawPayload.Files[0].Path, limit); err == nil && len(imgBytes) > 0 {
				filtered.Image = imgBytes
			}
		}
	}
	if isPayloadEmpty(&filtered) {
		return domain.ClipboardItem{}, false
	}

	if settings.Retention.MaxItemSizeBytes > 0 && payloadDataBytes(&filtered) > settings.Retention.MaxItemSizeBytes {
		return domain.ClipboardItem{}, false
	}

	now := at.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	item := domain.ClipboardItem{
		ID:            uuid.NewString(),
		TextContent:   filtered.Text,
		HTMLContent:   filtered.HTML,
		RTFContent:    filtered.RTF,
		Files:         filtered.Files,
		SourceApp:     filtered.SourceApp,
		SourceAppName: filtered.SourceAppName,
		SourceTitle:   filtered.SourceTitle,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if settings.Retention.MaxAgeDays > 0 {
		exp := now.AddDate(0, 0, settings.Retention.MaxAgeDays)
		item.ExpiresAt = &exp
	}

	if len(filtered.Image) > 0 {
		pngBytes, thumbBytes, w, h, _, err := ProcessImage(filtered.Image, s.maxThumbSize)
		if err == nil {
			filtered.ImageFormat = "png"
			item.ImageWidth = w
			item.ImageHeight = h
			item.ImageFormat = "png"
			if s.blobs != nil {
				imgPath, thumbPath, saveErr := s.blobs.SaveImage(item.ID, pngBytes, thumbBytes)
				if saveErr == nil {
					item.ImagePath = imgPath
					item.ThumbnailPath = thumbPath
				}
			}
		} else {
			filtered.Image = nil
			filtered.ImageFormat = ""
			if isPayloadEmpty(&filtered) {
				return domain.ClipboardItem{}, false
			}
		}
	}

	primaryType, preview, charCount, lineCount, byteSize := BuildPreview(&filtered)
	if primaryType == domain.ContentTypeImage && filtered.Text == "" && item.ImageWidth > 0 && item.ImageHeight > 0 {
		preview = fmt.Sprintf("[Image %dx%d]", item.ImageWidth, item.ImageHeight)
	}

	item.ContentType = primaryType
	item.Preview = preview
	item.CharCount = charCount
	item.LineCount = lineCount
	item.ByteSize = byteSize
	item.ContentHash = ComputeHash(&filtered)

	switch {
	case primaryType == domain.ContentTypeImage:
		if filtered.Text != "" {
			item.ContentKind = DetectContentKind(filtered.Text)
		} else {
			item.ContentKind = domain.ContentKindPlain
		}
	case primaryType == domain.ContentTypeFiles && filtered.Text == "":
		if IsSingleImageFile(filtered.Files) {
			item.ContentKind = domain.ContentKindImagePath
		} else {
			item.ContentKind = domain.ContentKindPath
		}
	case filtered.Text != "":
		item.ContentKind = DetectContentKind(filtered.Text)
	default:
		item.ContentKind = domain.ContentKindPlain
	}

	saved := &item
	if s.repo != nil {
		var err error
		saved, err = s.repo.Save(ctx, &item, settings.Retention.Deduplicate)
		if err != nil {
			return domain.ClipboardItem{}, false
		}
		_ = s.repo.Prune(ctx, settings.Retention)
	}

	return *saved, true
}

func (s *Service) invokeAutomation(ctx context.Context, item domain.ClipboardItem) {
	defer func() {
		_ = recover()
	}()
	s.automation.OnClipboardCaptured(ctx, item)
}

func (s *Service) notifyCaptured(item domain.ClipboardItem) {
	s.cbMu.RLock()
	listeners := append([]func(domain.ClipboardItem){}, s.captureListeners...)
	s.cbMu.RUnlock()

	for _, fn := range listeners {
		fn(item)
	}
}

func (s *Service) notifyIncognito(enabled bool) {
	s.cbMu.RLock()
	listeners := append([]func(bool){}, s.incognitoListeners...)
	s.cbMu.RUnlock()

	for _, fn := range listeners {
		fn(enabled)
	}
}

func (s *Service) notifyCurrentChanged(hash string) {
	s.cbMu.RLock()
	listeners := append([]func(string){}, s.currentListeners...)
	s.cbMu.RUnlock()

	for _, fn := range listeners {
		fn(hash)
	}
}

func (s *Service) notifyStackChanged(items []domain.ClipboardItem) {
	s.cbMu.RLock()
	listeners := append([]func([]domain.ClipboardItem){}, s.stackListeners...)
	s.cbMu.RUnlock()

	for _, fn := range listeners {
		cp := make([]domain.ClipboardItem, len(items))
		copy(cp, items)
		fn(cp)
	}
}

func isPayloadEmpty(p *platform.ClipboardPayload) bool {
	return p == nil || (p.Text == "" && p.HTML == "" && p.RTF == "" && len(p.Image) == 0 && len(p.Files) == 0)
}

func isIgnoredApp(appID, appName string, ignored []string) bool {
	if len(ignored) == 0 {
		return false
	}
	idLower := strings.ToLower(strings.TrimSpace(appID))
	nameLower := strings.ToLower(strings.TrimSpace(appName))
	for _, entry := range ignored {
		target := strings.ToLower(strings.TrimSpace(entry))
		if target == "" {
			continue
		}
		if (idLower != "" && idLower == target) || (nameLower != "" && nameLower == target) {
			return true
		}
	}
	return false
}

func filterPayloadFormats(p platform.ClipboardPayload, retention domain.RetentionSettings) platform.ClipboardPayload {
	if !retention.SaveImages {
		p.Image = nil
		p.ImageFormat = ""
	}
	if !retention.SaveFiles {
		p.Files = nil
	}
	if !retention.SaveHTML {
		p.HTML = ""
	}
	if !retention.SaveRTF {
		p.RTF = ""
	}
	return p
}

func readLocalImageFile(rawPath string, maxBytes int64) ([]byte, error) {
	p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rawPath), "file://"))
	if p == "" || !IsImageFilePath(p) {
		return nil, os.ErrInvalid
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return nil, os.ErrNotExist
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return nil, fmt.Errorf("image file exceeds %d bytes", maxBytes)
	}
	return os.ReadFile(p)
}

// CopyItem writes the specified history item to the OS clipboard without re-capturing it.
func (s *Service) CopyItem(ctx context.Context, id string, plainOnly bool) error {
	if s.repo == nil {
		return ErrRepositoryUnavailable
	}
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	payload, err := s.buildPayloadFromItem(item, plainOnly)
	if err != nil {
		return err
	}
	targetHash := item.ContentHash
	if plainOnly || targetHash == "" {
		targetHash = ComputeHash(payload)
	}
	if err := s.writeAndSuppressWithHash(ctx, payload, defaultSuppressionTTL, targetHash); err != nil {
		return err
	}
	_ = s.repo.IncrementUseCount(ctx, id)
	return nil
}

// PasteItem writes the item to the OS clipboard, simulates paste, and optionally restores the prior clipboard.
func (s *Service) PasteItem(ctx context.Context, id string, plainOnly bool) error {
	if s.repo == nil {
		return ErrRepositoryUnavailable
	}
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	payload, err := s.buildPayloadFromItem(item, plainOnly)
	if err != nil {
		return err
	}
	targetHash := item.ContentHash
	if plainOnly || targetHash == "" {
		targetHash = ComputeHash(payload)
	}
	return s.pastePayload(ctx, payload, []string{id}, targetHash)
}

func (s *Service) pastePayload(ctx context.Context, payload *platform.ClipboardPayload, itemIDs []string, targetHash string) error {
	if s.clipboard == nil {
		return ErrClipboardUnavailable
	}

	settings := s.GetSettings()

	var prevPayload *platform.ClipboardPayload
	var prevHash string
	if settings.Paste.RestoreClipboardAfterPaste {
		prevHash = s.CurrentHash()
		if prev, err := s.clipboard.ReadAll(ctx); err == nil && !isPayloadEmpty(prev) {
			prevPayload = prev
			if prevHash == "" {
				prevHash = ComputeHash(prev)
			}
		}
	}

	if err := s.writeAndSuppressWithHash(ctx, payload, defaultSuppressionTTL, targetHash); err != nil {
		return err
	}

	if s.repo != nil {
		for _, id := range itemIDs {
			_ = s.repo.IncrementUseCount(ctx, id)
		}
	}

	if settings.Paste.SimulatePasteDelayMs > 0 {
		if err := sleepWithContext(ctx, time.Duration(settings.Paste.SimulatePasteDelayMs)*time.Millisecond); err != nil {
			return err
		}
	}

	if s.input != nil {
		if err := s.input.SimulatePaste(ctx); err != nil {
			return err
		}
	}

	if settings.Paste.RestoreClipboardAfterPaste && prevPayload != nil {
		restoreDelay := time.Duration(settings.Paste.RestoreDelayMs) * time.Millisecond
		if restoreDelay <= 0 {
			_ = s.writeAndSuppressWithHash(context.WithoutCancel(ctx), prevPayload, defaultSuppressionTTL, prevHash)
		} else {
			restoreCtx := context.WithoutCancel(ctx)
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				timer := time.NewTimer(restoreDelay)
				defer timer.Stop()
				<-timer.C
				_ = s.writeAndSuppressWithHash(restoreCtx, prevPayload, defaultSuppressionTTL, prevHash)
			}()
		}
	}

	return nil
}

func (s *Service) buildPayloadFromItem(item *domain.ClipboardItem, plainOnly bool) (*platform.ClipboardPayload, error) {
	if item == nil {
		return nil, ErrEmptyPastePayload
	}

	if plainOnly {
		text := itemPlainText(item)
		if text == "" {
			return nil, ErrEmptyPastePayload
		}
		return &platform.ClipboardPayload{
			Text:  text,
			Types: []domain.ContentType{domain.ContentTypeText},
		}, nil
	}

	payload := &platform.ClipboardPayload{
		Text:  item.TextContent,
		HTML:  item.HTMLContent,
		RTF:   item.RTFContent,
		Files: append([]domain.FileEntry(nil), item.Files...),
	}
	if item.ContentType == domain.ContentTypeImage && item.ImagePath != "" && s.blobs != nil {
		imgBytes, err := s.blobs.ReadImage(item.ImagePath)
		if err != nil {
			return nil, fmt.Errorf("read image blob: %w", err)
		}
		payload.Image = imgBytes
		payload.ImageFormat = item.ImageFormat
		if len(payload.Files) > 0 {
			existing := payload.Files[:0]
			for _, f := range payload.Files {
				if f.Path == "" {
					continue
				}
				if _, statErr := os.Stat(f.Path); statErr == nil {
					existing = append(existing, f)
				}
			}
			if len(existing) == 0 {
				payload.Files = nil
			} else {
				payload.Files = existing
			}
		}
	}

	if payload.Text != "" {
		payload.Types = append(payload.Types, domain.ContentTypeText)
	}
	if payload.HTML != "" {
		payload.Types = append(payload.Types, domain.ContentTypeHTML)
	}
	if payload.RTF != "" {
		payload.Types = append(payload.Types, domain.ContentTypeRTF)
	}
	if len(payload.Image) > 0 {
		payload.Types = append(payload.Types, domain.ContentTypeImage)
	}
	if len(payload.Files) > 0 {
		payload.Types = append(payload.Types, domain.ContentTypeFiles)
	}

	if isPayloadEmpty(payload) {
		return nil, ErrEmptyPastePayload
	}
	return payload, nil
}

func itemPlainText(item *domain.ClipboardItem) string {
	if item == nil {
		return ""
	}
	if item.TextContent != "" {
		return item.TextContent
	}
	if len(item.Files) > 0 {
		paths := make([]string, len(item.Files))
		for i, f := range item.Files {
			paths[i] = f.Path
		}
		return strings.Join(paths, "\n")
	}
	if item.HTMLContent != "" {
		cleaned := strings.TrimSpace(stripHTMLTags(item.HTMLContent))
		if cleaned != "" {
			return cleaned
		}
		return item.HTMLContent
	}
	if item.RTFContent != "" {
		cleaned := strings.TrimSpace(stripRTFControls(item.RTFContent))
		if cleaned != "" {
			return cleaned
		}
		return item.RTFContent
	}
	return ""
}

// EnqueueStack appends the referenced clipboard items to the sequential paste stack.
func (s *Service) EnqueueStack(ctx context.Context, ids []string) ([]domain.ClipboardItem, error) {
	if s.repo == nil {
		return nil, ErrRepositoryUnavailable
	}
	items := make([]domain.ClipboardItem, 0, len(ids))
	for _, id := range ids {
		item, err := s.repo.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}

	s.stackMu.Lock()
	s.stack = append(s.stack, items...)
	snapshot := append([]domain.ClipboardItem(nil), s.stack...)
	s.stackMu.Unlock()

	s.notifyStackChanged(snapshot)
	return snapshot, nil
}

// PopAndPasteStack pops the next item from the front of the paste queue, pastes it,
// and updates clipboard history. Returns (nil, nil) when the queue is empty.
func (s *Service) PopAndPasteStack(ctx context.Context) (*domain.ClipboardItem, error) {
	s.stackMu.Lock()
	if len(s.stack) == 0 {
		s.stackMu.Unlock()
		return nil, nil
	}
	next := s.stack[0]
	s.stack = append([]domain.ClipboardItem(nil), s.stack[1:]...)
	snapshot := append([]domain.ClipboardItem(nil), s.stack...)
	s.stackMu.Unlock()

	s.notifyStackChanged(snapshot)

	sourceItem := &next
	var existing *domain.ClipboardItem
	var useIDs []string
	if s.repo != nil {
		if found, err := s.repo.GetByID(ctx, next.ID); err == nil && found != nil {
			existing = found
			sourceItem = found
			useIDs = []string{found.ID}
		}
	}

	payload, err := s.buildPayloadFromItem(sourceItem, false)
	if err != nil {
		return nil, err
	}
	targetHash := sourceItem.ContentHash
	if targetHash == "" {
		targetHash = ComputeHash(payload)
	}
	if err := s.pastePayload(ctx, payload, useIDs, targetHash); err != nil {
		return nil, err
	}

	if s.repo != nil {
		if existing != nil {
			if refreshed, err := s.repo.GetByID(ctx, existing.ID); err == nil && refreshed != nil {
				s.notifyCaptured(*refreshed)
				return refreshed, nil
			}
		} else {
			now := time.Now().UTC()
			settings := s.GetSettings()
			reinsert := next
			reinsert.ID = ""
			reinsert.UseCount = 1
			reinsert.CreatedAt = now
			reinsert.UpdatedAt = now
			reinsert.LastUsedAt = &now
			if settings.Retention.MaxAgeDays > 0 {
				exp := now.AddDate(0, 0, settings.Retention.MaxAgeDays)
				reinsert.ExpiresAt = &exp
			} else {
				reinsert.ExpiresAt = nil
			}
			if saved, err := s.repo.Save(ctx, &reinsert, settings.Retention.Deduplicate); err == nil && saved != nil {
				s.notifyCaptured(*saved)
				return saved, nil
			}
		}
	}

	return &next, nil
}

// GetStack returns a copy of the items currently queued in the paste queue.
func (s *Service) GetStack() []domain.ClipboardItem {
	s.stackMu.Lock()
	defer s.stackMu.Unlock()
	return append([]domain.ClipboardItem(nil), s.stack...)
}

// ReverseStack reverses the order of items in the paste queue and returns the updated snapshot.
func (s *Service) ReverseStack() []domain.ClipboardItem {
	s.stackMu.Lock()
	for i, j := 0, len(s.stack)-1; i < j; i, j = i+1, j-1 {
		s.stack[i], s.stack[j] = s.stack[j], s.stack[i]
	}
	snapshot := append([]domain.ClipboardItem(nil), s.stack...)
	s.stackMu.Unlock()

	s.notifyStackChanged(snapshot)
	return snapshot
}

// MoveStackItem moves the item at fromIndex to toIndex within the paste queue.
func (s *Service) MoveStackItem(fromIndex, toIndex int) ([]domain.ClipboardItem, error) {
	s.stackMu.Lock()
	n := len(s.stack)
	if fromIndex < 0 || fromIndex >= n || toIndex < 0 || toIndex >= n {
		s.stackMu.Unlock()
		return nil, fmt.Errorf("paste queue index out of range (%d -> %d, len=%d)", fromIndex, toIndex, n)
	}
	if fromIndex != toIndex {
		item := s.stack[fromIndex]
		if fromIndex < toIndex {
			copy(s.stack[fromIndex:toIndex], s.stack[fromIndex+1:toIndex+1])
		} else {
			copy(s.stack[toIndex+1:fromIndex+1], s.stack[toIndex:fromIndex])
		}
		s.stack[toIndex] = item
	}
	snapshot := append([]domain.ClipboardItem(nil), s.stack...)
	s.stackMu.Unlock()

	s.notifyStackChanged(snapshot)
	return snapshot, nil
}

// RemoveStackItem removes the item at index from the paste queue.
func (s *Service) RemoveStackItem(index int) ([]domain.ClipboardItem, error) {
	s.stackMu.Lock()
	n := len(s.stack)
	if index < 0 || index >= n {
		s.stackMu.Unlock()
		return nil, fmt.Errorf("paste queue index out of range (%d, len=%d)", index, n)
	}
	next := make([]domain.ClipboardItem, 0, n-1)
	next = append(next, s.stack[:index]...)
	next = append(next, s.stack[index+1:]...)
	s.stack = next
	snapshot := append([]domain.ClipboardItem(nil), s.stack...)
	s.stackMu.Unlock()

	s.notifyStackChanged(snapshot)
	return snapshot, nil
}

// ClearStack removes all items from the paste queue.
func (s *Service) ClearStack() {
	s.stackMu.Lock()
	s.stack = nil
	s.stackMu.Unlock()

	s.notifyStackChanged(nil)
}

// MergeAndPaste joins the text of multiple history items with separator and pastes the result.
func (s *Service) MergeAndPaste(ctx context.Context, ids []string, separator string) error {
	if s.repo == nil {
		return ErrRepositoryUnavailable
	}
	if len(ids) == 0 {
		return ErrEmptyPastePayload
	}

	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		item, err := s.repo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if txt := itemPlainText(item); txt != "" {
			parts = append(parts, txt)
		}
	}
	merged := strings.Join(parts, separator)
	if merged == "" {
		return ErrEmptyPastePayload
	}

	payload := &platform.ClipboardPayload{
		Text:  merged,
		Types: []domain.ContentType{domain.ContentTypeText},
	}
	return s.pastePayload(ctx, payload, ids, ComputeHash(payload))
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
