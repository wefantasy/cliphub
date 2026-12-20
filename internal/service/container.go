package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wefantasy/cliphub/internal/automation"
	"github.com/wefantasy/cliphub/internal/clipboard"
	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
	"github.com/wefantasy/cliphub/internal/runner"
	"github.com/wefantasy/cliphub/internal/storage"
	"github.com/wefantasy/cliphub/internal/template"
	"github.com/wefantasy/cliphub/internal/updater"
)

const (
	defaultAppDirName     = "ClipHub"
	defaultPruneInterval  = 1 * time.Hour
	defaultHidePasteDelay = 40 * time.Millisecond
	// defaultActivateTimeout bounds how long restoring focus to the previous app may take.
	defaultActivateTimeout = 600 * time.Millisecond
	defaultRewriteTTL      = 2 * time.Second
	defaultPruneMaxLogs       = 500
	defaultPruneLogDays       = 30
	defaultUpdateCheckDelay   = 5 * time.Second
	defaultUpdateCheckInterval = 24 * time.Hour
)

// EventEmitter abstracts Wails v3 event broadcasting so services can be tested headlessly.
type EventEmitter interface {
	Emit(name string, data ...any) bool
}

// WindowController abstracts main window visibility and focus operations.
type WindowController interface {
	Show()
	Hide()
	Focus()
	IsVisible() bool
}

// CommandFormRequestPayload is emitted via "command:form_requested" when a global hotkey
// triggers a parameterized command requiring interactive user input.
type CommandFormRequestPayload struct {
	Command domain.Command     `json:"command"`
	Fields  []domain.FormField `json:"fields"`
}

// Config configures a Container instance. Zero-valued fields fall back to OS defaults.
type Config struct {
	DataDir       string
	DB            *storage.DB
	Clipboard     platform.ClipboardProvider
	Hotkeys       platform.HotkeyProvider
	Input         platform.InputProvider
	System        platform.SystemProvider
	Events        EventEmitter
	Window        WindowController
	PruneInterval time.Duration
	// DetectLanguage returns the UI language to persist on first launch.
	// Nil uses platform.SystemLanguage (OS UI language).
	DetectLanguage func() string
	// AppVersion is the running application version passed to the update checker.
	AppVersion string
	// UpdateChecker overrides the GitHub Releases checker (primarily for tests).
	UpdateChecker *updater.Checker
	// AutoCheckUpdates enables background startup/periodic update checks when Startup.CheckUpdates is true.
	AutoCheckUpdates    bool
	UpdateCheckDelay    time.Duration
	UpdateCheckInterval time.Duration
}

// Container wires persistence, platform providers, core engines, and Wails-bound services.
type Container struct {
	db           *storage.DB
	ownsDB       bool
	blobs        *storage.BlobStore
	clipRepo     *storage.ClipboardRepo
	cmdRepo      *storage.CommandRepo
	logRepo      *storage.LogRepo
	settingsRepo *storage.SettingsRepo

	clipboardProv platform.ClipboardProvider
	hotkeyProv    platform.HotkeyProvider
	inputProv     platform.InputProvider
	systemProv    platform.SystemProvider

	clipSvc    *clipboard.Service
	runner     *runner.Runner
	autoEngine *automation.Engine

	clipboardSvc *ClipboardService
	commandSvc   *CommandService
	settingsSvc  *SettingsService
	windowSvc    *WindowService
	updateSvc    *UpdateService

	updateChecker       *updater.Checker
	autoCheckUpdates    bool
	updateCheckDelay    time.Duration
	updateCheckInterval time.Duration
	updateMu            sync.RWMutex
	lastUpdate          *UpdateInfo
	updateCancel        context.CancelFunc
	updateWg            sync.WaitGroup

	mu                sync.RWMutex
	events            EventEmitter
	window            WindowController
	incognitoObserver func(bool)
	trayObserver      func(bool)
	languageObserver  func(string)

	focusMu      sync.Mutex
	lastFrontApp *platform.ActiveAppInfo

	hkMu          sync.Mutex
	appHotkeyIDs  []string
	pruneInterval time.Duration
	pruneCancel   context.CancelFunc
	pruneWg       sync.WaitGroup
	closeOnce     sync.Once
}

// DefaultDataDir returns the OS-appropriate user configuration directory for ClipHub.
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, defaultAppDirName), nil
}

// NewContainer builds and wires all repositories, engines, and frontend-facing services.
func NewContainer(cfg Config) (*Container, error) {
	db := cfg.DB
	ownsDB := false
	dataDir := strings.TrimSpace(cfg.DataDir)

	if db == nil {
		if dataDir == "" {
			var err error
			dataDir, err = DefaultDataDir()
			if err != nil {
				return nil, err
			}
		}
		var err error
		db, err = storage.Open(dataDir)
		if err != nil {
			return nil, fmt.Errorf("open database: %w", err)
		}
		ownsDB = true
	} else if dataDir == "" {
		dataDir = db.DataDir()
	}

	blobs, err := storage.NewBlobStore(dataDir)
	if err != nil {
		if ownsDB {
			_ = db.Close()
		}
		return nil, fmt.Errorf("init blob store: %w", err)
	}

	clipProv := cfg.Clipboard
	hkProv := cfg.Hotkeys
	inpProv := cfg.Input
	sysProv := cfg.System
	if clipProv == nil && hkProv == nil && inpProv == nil && sysProv == nil {
		cProv, hProv, iProv, sProv, pErr := platform.NewProviders()
		if pErr != nil {
			if ownsDB {
				_ = db.Close()
			}
			return nil, fmt.Errorf("init platform providers: %w", pErr)
		}
		clipProv, hkProv, inpProv, sysProv = cProv, hProv, iProv, sProv
	}

	pruneInterval := cfg.PruneInterval
	if pruneInterval <= 0 {
		pruneInterval = defaultPruneInterval
	}

	updateChecker := cfg.UpdateChecker
	if updateChecker == nil {
		updateChecker = updater.NewChecker(updater.Config{CurrentVersion: cfg.AppVersion})
	}
	updateDelay := cfg.UpdateCheckDelay
	if updateDelay <= 0 {
		updateDelay = defaultUpdateCheckDelay
	}
	updateInterval := cfg.UpdateCheckInterval
	if updateInterval <= 0 {
		updateInterval = defaultUpdateCheckInterval
	}

	c := &Container{
		db:                  db,
		ownsDB:              ownsDB,
		blobs:               blobs,
		clipRepo:            storage.NewClipboardRepo(db, blobs),
		cmdRepo:             storage.NewCommandRepo(db),
		logRepo:             storage.NewLogRepo(db),
		settingsRepo:        storage.NewSettingsRepo(db),
		clipboardProv:       clipProv,
		hotkeyProv:          hkProv,
		inputProv:           inpProv,
		systemProv:          sysProv,
		events:              cfg.Events,
		window:              cfg.Window,
		pruneInterval:       pruneInterval,
		updateChecker:       updateChecker,
		autoCheckUpdates:    cfg.AutoCheckUpdates,
		updateCheckDelay:    updateDelay,
		updateCheckInterval: updateInterval,
	}

	detectLang := cfg.DetectLanguage
	if detectLang == nil {
		detectLang = platform.SystemLanguage
	}
	if err := c.seedInitialSettings(context.Background(), detectLang); err != nil {
		log.Printf("cliphub: seed initial settings: %v", err)
	}

	repoAdapter := &clipboardRepoAdapter{repo: c.clipRepo}
	blobAdapter := &blobStoreAdapter{blobs: c.blobs}
	autoHook := &automationHookAdapter{container: c}

	c.clipSvc = clipboard.NewService(clipboard.Config{
		Clipboard:  c.clipboardProv,
		Input:      c.inputProv,
		Repo:       repoAdapter,
		Blobs:      blobAdapter,
		Settings:   c.settingsRepo,
		Automation: autoHook,
	})

	c.runner = runner.NewRunner(
		c.inputProv,
		c.systemProv,
		&runnerOutputDriver{container: c},
		&logStoreAdapter{container: c},
	)

	c.autoEngine = automation.NewEngine(
		&commandRepoAdapter{repo: c.cmdRepo},
		c.runner,
		c.hotkeyProv,
		c.rewriteClipboard,
	)

	c.autoEngine.SetHotkeyHandler(func(ctx context.Context, cmd domain.Command) {
		c.handleCommandHotkey(ctx, cmd)
	})

	c.clipSvc.OnItemCaptured(func(item domain.ClipboardItem) {
		c.emitEvent("clipboard:captured", item)
	})

	c.clipSvc.OnCurrentChanged(func(hash string) {
		c.emitEvent("clipboard:current_changed", hash)
	})

	c.clipSvc.OnStackChanged(func(items []domain.ClipboardItem) {
		if items == nil {
			items = []domain.ClipboardItem{}
		}
		c.emitEvent("clipboard:stack_changed", items)
	})

	c.clipSvc.OnIncognitoChanged(func(enabled bool) {
		c.emitEvent("incognito:changed", enabled)
		c.mu.RLock()
		obs := c.incognitoObserver
		c.mu.RUnlock()
		if obs != nil {
			obs(enabled)
		}
	})

	c.clipboardSvc = &ClipboardService{c: c}
	c.commandSvc = &CommandService{c: c}
	c.settingsSvc = &SettingsService{c: c}
	c.windowSvc = &WindowService{c: c}
	c.updateSvc = &UpdateService{c: c}

	return c, nil
}

// seedInitialSettings persists default settings on first launch, choosing the UI language
// from the OS so the tray menu and UI start in the user's language.
func (c *Container) seedInitialSettings(ctx context.Context, detectLang func() string) error {
	exists, err := c.settingsRepo.HasSettings(ctx)
	if err != nil || exists {
		return err
	}
	settings := domain.DefaultAppSettings()
	if lang := strings.TrimSpace(detectLang()); lang != "" {
		settings.Appearance.Language = lang
	}
	_, err = c.settingsRepo.SaveSettings(ctx, settings)
	return err
}

// Start seeds default commands, loads settings, syncs hotkeys, starts clipboard watching,
// and begins background retention pruning.
func (c *Container) Start(ctx context.Context) error {
	if err := c.cmdRepo.SeedDefaults(ctx); err != nil {
		return fmt.Errorf("seed default commands: %w", err)
	}

	settings, err := c.settingsRepo.GetSettings(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	c.clipSvc.UpdateSettings(settings)

	if err := c.autoEngine.ReloadCommands(ctx); err != nil {
		log.Printf("cliphub: reload automation commands: %v", err)
	}
	if err := c.SyncAppHotkeys(settings.Hotkeys); err != nil {
		log.Printf("cliphub: register global hotkeys: %v", err)
	}

	if c.clipboardProv != nil {
		if err := c.clipSvc.Start(ctx); err != nil {
			return fmt.Errorf("start clipboard watcher: %w", err)
		}
	}

	c.PruneExpired(ctx)
	c.startPruneLoop(ctx)
	c.startUpdateLoop(ctx)
	return nil
}

// Close stops background watchers/tickers, unregisters global hotkeys, optionally clears
// history on exit, and closes the database if owned by the container.
func (c *Container) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		c.stopPruneLoop()
		c.stopUpdateLoop()

		c.UnregisterAppHotkeys()
		if c.autoEngine != nil {
			c.autoEngine.UnregisterHotkeys()
		}
		if c.hotkeyProv != nil {
			_ = c.hotkeyProv.UnregisterAll()
		}

		if c.clipSvc != nil {
			c.clipSvc.Stop()
		}
		if c.autoEngine != nil {
			c.autoEngine.Wait()
		}

		ctx := context.Background()
		if c.settingsRepo != nil && c.clipRepo != nil {
			if settings, err := c.settingsRepo.GetSettings(ctx); err == nil && settings.Privacy.ClearOnExit {
				if _, clearErr := c.clipRepo.ClearHistory(ctx, settings.Retention.KeepPinned, settings.Retention.KeepFavorites); clearErr != nil {
					log.Printf("cliphub: clear history on exit: %v", clearErr)
				}
			}
		}

		if c.ownsDB && c.db != nil {
			closeErr = c.db.Close()
		}
	})
	return closeErr
}

// Clipboard returns the Wails-bound ClipboardService.
func (c *Container) Clipboard() *ClipboardService { return c.clipboardSvc }

// Command returns the Wails-bound CommandService.
func (c *Container) Command() *CommandService { return c.commandSvc }

// Settings returns the Wails-bound SettingsService.
func (c *Container) Settings() *SettingsService { return c.settingsSvc }

// Window returns the Wails-bound WindowService.
func (c *Container) Window() *WindowService { return c.windowSvc }

// Update returns the Wails-bound UpdateService.
func (c *Container) Update() *UpdateService { return c.updateSvc }

// ClipboardEngine returns the underlying clipboard watcher/manager service.
func (c *Container) ClipboardEngine() *clipboard.Service { return c.clipSvc }

// AutomationEngine returns the underlying automation engine.
func (c *Container) AutomationEngine() *automation.Engine { return c.autoEngine }

// Runner returns the underlying command execution runner.
func (c *Container) Runner() *runner.Runner { return c.runner }

// DB returns the underlying storage DB handle.
func (c *Container) DB() *storage.DB { return c.db }

// SetEventEmitter sets the event emitter used to push events to the frontend.
func (c *Container) SetEventEmitter(em EventEmitter) {
	c.mu.Lock()
	c.events = em
	c.mu.Unlock()
}

// SetWindowController sets the window controller used for show/hide/focus operations.
func (c *Container) SetWindowController(win WindowController) {
	c.mu.Lock()
	c.window = win
	c.mu.Unlock()
}

// SetIncognitoObserver registers a callback invoked whenever incognito mode changes.
func (c *Container) SetIncognitoObserver(fn func(enabled bool)) {
	c.mu.Lock()
	c.incognitoObserver = fn
	c.mu.Unlock()
}

// SetTrayVisibilityObserver registers a callback invoked when showTrayIcon changes in settings.
func (c *Container) SetTrayVisibilityObserver(fn func(visible bool)) {
	c.mu.Lock()
	c.trayObserver = fn
	c.mu.Unlock()
}

// SetLanguageObserver registers a callback invoked when the UI language changes in settings.
func (c *Container) SetLanguageObserver(fn func(language string)) {
	c.mu.Lock()
	c.languageObserver = fn
	c.mu.Unlock()
}

// ShowWindow makes the main window visible and focuses it.
func (c *Container) ShowWindow() {
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win == nil {
		return
	}
	win.Show()
	win.Focus()
}

// HideWindow hides the main window if currently visible.
func (c *Container) HideWindow() {
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win == nil {
		return
	}
	win.Hide()
}

// ToggleWindow shows and focuses the main window when hidden, or hides it when visible.
func (c *Container) ToggleWindow() {
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win == nil {
		return
	}
	if win.IsVisible() {
		win.Hide()
		return
	}
	c.rememberFrontApp()
	win.Show()
	win.Focus()
}

func (c *Container) hideWindowBeforePaste() {
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win == nil || !win.IsVisible() {
		return
	}
	win.Hide()
	time.Sleep(defaultHidePasteDelay)
	// Hiding a window is not enough on macOS: without handing activation back, the simulated
	// paste keystroke still goes to ClipHub's (now hidden) window instead of the app the user
	// was in before ClipHub appeared.
	c.restoreFrontApp()
}

// focusPreviousAppBeforePaste hands focus back to the previously active app without hiding ClipHub,
// so simulated paste keystrokes reach the target app when HideAfterAction is disabled.
func (c *Container) focusPreviousAppBeforePaste() {
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win == nil || !win.IsVisible() {
		return
	}
	c.restoreFrontApp()
	time.Sleep(defaultHidePasteDelay)
}

// rememberFrontApp records the application in front of the screen so it can be reactivated later,
// before ClipHub takes focus. Called right before showing a window; a no-op when ClipHub already
// owns the foreground, so the record is never ClipHub itself.
func (c *Container) rememberFrontApp() {
	if c.clipboardProv == nil {
		return
	}
	c.mu.RLock()
	win := c.window
	c.mu.RUnlock()
	if win != nil && win.IsVisible() {
		return // ClipHub is already in front; the record would point at ourselves.
	}
	app, err := c.clipboardProv.ActiveApp(context.Background())
	if err != nil || app == nil || (app.PID == 0 && app.Identifier == "" && app.Handle == 0) {
		return
	}
	if app.PID == os.Getpid() {
		return
	}
	c.focusMu.Lock()
	c.lastFrontApp = app
	c.focusMu.Unlock()
}

// restoreFrontApp reactivates the application recorded by rememberFrontApp so simulated input
// reaches it. Best effort: failures (app quit, compositor refuses) are ignored.
func (c *Container) restoreFrontApp() {
	c.focusMu.Lock()
	app := c.lastFrontApp
	c.focusMu.Unlock()
	if app == nil || c.systemProv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultActivateTimeout)
	defer cancel()
	_ = c.systemProv.ActivateApp(ctx, app)
}

func (c *Container) emitEvent(name string, data ...any) {
	c.mu.RLock()
	em := c.events
	c.mu.RUnlock()
	if em != nil {
		em.Emit(name, data...)
	}
}

func (c *Container) notifyTrayVisibility(visible bool) {
	c.mu.RLock()
	fn := c.trayObserver
	c.mu.RUnlock()
	if fn != nil {
		fn(visible)
	}
}

func (c *Container) notifyLanguage(language string) {
	c.mu.RLock()
	fn := c.languageObserver
	c.mu.RUnlock()
	if fn != nil {
		fn(language)
	}
}

// SyncAppHotkeys unregisters previous application-level hotkeys and registers the configured shortcuts.
func (c *Container) SyncAppHotkeys(hotkeys domain.HotkeySettings) error {
	c.hkMu.Lock()
	prev := c.appHotkeyIDs
	c.appHotkeyIDs = nil
	c.hkMu.Unlock()

	if c.hotkeyProv == nil {
		return nil
	}

	for _, id := range prev {
		_ = c.hotkeyProv.Unregister(id)
	}

	bindings := []struct {
		id    string
		combo string
		fn    func()
	}{
		{
			id:    "app:toggle_window",
			combo: strings.TrimSpace(hotkeys.ToggleWindow),
			fn:    c.onToggleWindowHotkey,
		},
		{
			id:    "app:toggle_command_palette",
			combo: strings.TrimSpace(hotkeys.ToggleCommandPalette),
			fn:    c.onToggleCommandPaletteHotkey,
		},
		{
			id:    "app:paste_as_plain_text",
			combo: strings.TrimSpace(hotkeys.PasteAsPlainText),
			fn:    c.onPasteAsPlainTextHotkey,
		},
		{
			id:    "app:pop_paste_queue",
			combo: strings.TrimSpace(hotkeys.PopPasteQueue),
			fn:    c.onPopPasteQueueHotkey,
		},
		{
			id:    "app:toggle_incognito",
			combo: strings.TrimSpace(hotkeys.ToggleIncognito),
			fn:    func() { c.clipSvc.ToggleIncognito() },
		},
	}

	var registered []string
	var regErrs []string

	for _, b := range bindings {
		if b.combo == "" {
			continue
		}
		fn := b.fn
		if err := c.hotkeyProv.Register(b.id, b.combo, func(string, string) {
			fn()
		}); err != nil {
			regErrs = append(regErrs, fmt.Sprintf("%s (%s): %v", b.id, b.combo, err))
			continue
		}
		registered = append(registered, b.id)
	}

	c.hkMu.Lock()
	c.appHotkeyIDs = registered
	c.hkMu.Unlock()

	if len(regErrs) > 0 {
		return errors.New(strings.Join(regErrs, "; "))
	}
	return nil
}

// UnregisterAppHotkeys removes all application-level global hotkeys.
func (c *Container) UnregisterAppHotkeys() {
	c.hkMu.Lock()
	prev := c.appHotkeyIDs
	c.appHotkeyIDs = nil
	c.hkMu.Unlock()

	if c.hotkeyProv == nil {
		return
	}
	for _, id := range prev {
		_ = c.hotkeyProv.Unregister(id)
	}
}

func (c *Container) onToggleWindowHotkey() {
	c.ToggleWindow()
}

func (c *Container) onToggleCommandPaletteHotkey() {
	c.rememberFrontApp()
	c.ShowWindow()
	c.emitEvent("navigate:tab", "commands")
}

func (c *Container) onPopPasteQueueHotkey() {
	_, _ = c.clipboardSvc.PopAndPasteStack()
}

func (c *Container) onPasteAsPlainTextHotkey() {
	ctx := context.Background()
	if c.clipboardProv != nil {
		if payload, err := c.clipboardProv.ReadAll(ctx); err == nil && payload != nil {
			plain := extractPlainTextFromPayload(payload)
			if plain != "" {
				c.hideWindowBeforePaste()
				plainPayload := &platform.ClipboardPayload{
					Text:  plain,
					Types: []domain.ContentType{domain.ContentTypeText},
				}
				if err := c.clipSvc.WriteAndSuppress(ctx, plainPayload, defaultRewriteTTL); err == nil {
					delay := time.Duration(c.clipSvc.GetSettings().Paste.SimulatePasteDelayMs) * time.Millisecond
					if delay > 0 {
						time.Sleep(delay)
					}
					if c.inputProv != nil {
						_ = c.inputProv.SimulatePaste(ctx)
					}
				}
				return
			}
		}
	}

	items, err := c.clipRepo.List(ctx, domain.ClipboardFilter{Limit: 1})
	if err == nil && len(items) > 0 {
		_ = c.clipboardSvc.PasteItem(items[0].ID, true)
	}
}

func (c *Container) handleCommandHotkey(ctx context.Context, cmd domain.Command) {
	fields := template.ExtractFormFields(cmd)
	if len(fields) > 0 {
		c.rememberFrontApp()
		c.ShowWindow()
		c.emitEvent("command:form_requested", CommandFormRequestPayload{
			Command: cmd,
			Fields:  fields,
		})
		return
	}

	clipText, clipHTML, sourceApp := c.currentClipboardContext(ctx)
	res, err := c.runner.Execute(ctx, runner.ExecutionRequest{
		Command:       cmd,
		ClipboardText: clipText,
		ClipboardHTML: clipHTML,
		TriggerType:   domain.TriggerTypeHotkey,
		SourceApp:     sourceApp,
	})
	if err == nil && res != nil && res.Status == domain.ExecutionStatusSuccess {
		_ = c.cmdRepo.IncrementCommandUse(ctx, cmd.ID)
	}
}

func (c *Container) currentClipboardContext(ctx context.Context) (text string, html string, sourceApp string) {
	if c.clipboardProv != nil {
		if p, err := c.clipboardProv.ReadAll(ctx); err == nil && p != nil {
			text = p.Text
			html = p.HTML
			sourceApp = p.SourceApp
		}
		if sourceApp == "" {
			if appInfo, err := c.clipboardProv.ActiveApp(ctx); err == nil && appInfo != nil {
				sourceApp = appInfo.Identifier
			}
		}
	}
	if text == "" && html == "" && c.clipRepo != nil {
		if items, err := c.clipRepo.List(ctx, domain.ClipboardFilter{Limit: 1}); err == nil && len(items) > 0 {
			text = items[0].TextContent
			html = items[0].HTMLContent
			if sourceApp == "" {
				sourceApp = items[0].SourceApp
			}
		}
	}
	return text, html, sourceApp
}

func (c *Container) rewriteClipboard(ctx context.Context, newText string, autoPaste bool) error {
	payload := &platform.ClipboardPayload{
		Text:  newText,
		Types: []domain.ContentType{domain.ContentTypeText},
	}
	if err := c.clipSvc.WriteAndSuppress(ctx, payload, defaultRewriteTTL); err != nil {
		return err
	}
	if autoPaste && c.inputProv != nil {
		c.hideWindowBeforePaste()
		delay := time.Duration(c.clipSvc.GetSettings().Paste.SimulatePasteDelayMs) * time.Millisecond
		if delay > 0 {
			time.Sleep(delay)
		}
		return c.inputProv.SimulatePaste(ctx)
	}
	return nil
}

// PruneExpired prunes expired/excess clipboard items and aged execution logs.
func (c *Container) PruneExpired(ctx context.Context) {
	if c.settingsRepo == nil || c.clipRepo == nil {
		return
	}
	settings, err := c.settingsRepo.GetSettings(ctx)
	if err == nil {
		_, _ = c.clipRepo.Prune(ctx, settings.Retention)
	}
	if c.logRepo != nil {
		_, _ = c.logRepo.PruneLogs(ctx, defaultPruneMaxLogs, defaultPruneLogDays)
	}
}

func (c *Container) startPruneLoop(ctx context.Context) {
	c.stopPruneLoop()
	loopCtx, cancel := context.WithCancel(ctx)
	c.pruneCancel = cancel
	c.pruneWg.Add(1)
	go func() {
		defer c.pruneWg.Done()
		ticker := time.NewTicker(c.pruneInterval)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				c.PruneExpired(loopCtx)
			}
		}
	}()
}

func (c *Container) stopPruneLoop() {
	if c.pruneCancel != nil {
		c.pruneCancel()
		c.pruneCancel = nil
	}
	c.pruneWg.Wait()
}

func (c *Container) checkForUpdates(ctx context.Context) (*UpdateInfo, error) {
	info, err := c.updateChecker.Check(ctx)
	if err != nil {
		return nil, err
	}
	res := &UpdateInfo{
		CurrentVersion: info.CurrentVersion,
		LatestVersion:  info.LatestVersion,
		HasUpdate:      info.HasUpdate,
		ReleaseName:    info.ReleaseName,
		ReleaseURL:     info.ReleaseURL,
		ReleaseNotes:   info.ReleaseNotes,
		PublishedAt:    info.PublishedAt,
		CheckedAt:      info.CheckedAt.UTC().Format(time.RFC3339),
	}
	c.updateMu.Lock()
	cp := *res
	c.lastUpdate = &cp
	c.updateMu.Unlock()

	c.emitEvent("update:checked", *res)
	ret := *res
	return &ret, nil
}

func (c *Container) getUpdateStatus() *UpdateInfo {
	c.updateMu.RLock()
	defer c.updateMu.RUnlock()
	if c.lastUpdate == nil {
		return nil
	}
	cp := *c.lastUpdate
	return &cp
}

func (c *Container) startUpdateLoop(ctx context.Context) {
	c.stopUpdateLoop()
	if !c.autoCheckUpdates || c.updateChecker == nil {
		return
	}
	loopCtx, cancel := context.WithCancel(ctx)
	c.updateCancel = cancel
	c.updateWg.Add(1)
	go func() {
		defer c.updateWg.Done()

		timer := time.NewTimer(c.updateCheckDelay)
		select {
		case <-loopCtx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		if c.getUpdateStatus() == nil {
			if settings, err := c.settingsRepo.GetSettings(loopCtx); err == nil && settings.Startup.CheckUpdates {
				if _, err := c.checkForUpdates(loopCtx); err != nil && loopCtx.Err() == nil {
					log.Printf("cliphub: check updates: %v", err)
				}
			}
		}

		ticker := time.NewTicker(c.updateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
				if settings, err := c.settingsRepo.GetSettings(loopCtx); err == nil && settings.Startup.CheckUpdates {
					if _, err := c.checkForUpdates(loopCtx); err != nil && loopCtx.Err() == nil {
						log.Printf("cliphub: check updates: %v", err)
					}
				}
			}
		}
	}()
}

func (c *Container) stopUpdateLoop() {
	if c.updateCancel != nil {
		c.updateCancel()
		c.updateCancel = nil
	}
	c.updateWg.Wait()
}

func extractPlainTextFromPayload(p *platform.ClipboardPayload) string {
	if p == nil {
		return ""
	}
	if p.Text != "" {
		return p.Text
	}
	if len(p.Files) > 0 {
		paths := make([]string, len(p.Files))
		for i, f := range p.Files {
			paths[i] = f.Path
		}
		return strings.Join(paths, "\n")
	}
	if p.HTML != "" {
		return p.HTML
	}
	return p.RTF
}

// --- Narrow Interface Adapters ---

type clipboardRepoAdapter struct {
	repo *storage.ClipboardRepo
}

func (a *clipboardRepoAdapter) Save(ctx context.Context, item *domain.ClipboardItem, deduplicate bool) (*domain.ClipboardItem, error) {
	if item == nil {
		return nil, errors.New("nil clipboard item")
	}
	saved, err := a.repo.Save(ctx, *item, deduplicate)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (a *clipboardRepoAdapter) GetByID(ctx context.Context, id string) (*domain.ClipboardItem, error) {
	item, err := a.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (a *clipboardRepoAdapter) IncrementUseCount(ctx context.Context, id string) error {
	return a.repo.IncrementUseCount(ctx, id)
}

func (a *clipboardRepoAdapter) Prune(ctx context.Context, retention domain.RetentionSettings) error {
	_, err := a.repo.Prune(ctx, retention)
	return err
}

type blobStoreAdapter struct {
	blobs *storage.BlobStore
}

func (a *blobStoreAdapter) SaveImage(id string, pngBytes []byte, thumbBytes []byte) (string, string, error) {
	return a.blobs.SaveImage(id, time.Now().UTC(), pngBytes, thumbBytes, ".png")
}

func (a *blobStoreAdapter) ReadImage(path string) ([]byte, error) {
	return a.blobs.ReadBytes(path)
}

type automationHookAdapter struct {
	container *Container
}

func (a *automationHookAdapter) OnClipboardCaptured(ctx context.Context, item domain.ClipboardItem) {
	if a.container != nil && a.container.autoEngine != nil {
		a.container.autoEngine.HandleClipboardChange(ctx, item)
	}
}

type commandRepoAdapter struct {
	repo *storage.CommandRepo
}

func (a *commandRepoAdapter) ListCommands(ctx context.Context) ([]domain.Command, error) {
	return a.repo.ListCommands(ctx, "")
}

type logStoreAdapter struct {
	container *Container
}

func (a *logStoreAdapter) AppendLog(ctx context.Context, entry *domain.ExecutionLog) error {
	if entry == nil {
		return nil
	}
	saved, err := a.container.logRepo.AppendLog(ctx, *entry)
	if err != nil {
		return err
	}
	a.container.emitEvent("command:executed", saved)
	return nil
}

type runnerOutputDriver struct {
	container *Container
}

// writeOutput puts command-produced text on the OS clipboard: suppressed so the watcher does not
// double-record it, and written through RecordPayload when the user wants it in history.
func (d *runnerOutputDriver) writeOutput(ctx context.Context, text string) error {
	payload := &platform.ClipboardPayload{
		Text:  text,
		Types: []domain.ContentType{domain.ContentTypeText},
	}
	if d.container.clipSvc.GetSettings().Paste.RecordCommandOutput {
		return d.container.clipSvc.RecordPayload(ctx, payload)
	}
	return d.container.clipSvc.WriteAndSuppress(ctx, payload, defaultRewriteTTL)
}

func (d *runnerOutputDriver) Paste(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	d.container.hideWindowBeforePaste()
	if err := d.writeOutput(ctx, text); err != nil {
		return err
	}
	delay := time.Duration(d.container.clipSvc.GetSettings().Paste.SimulatePasteDelayMs) * time.Millisecond
	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if d.container.inputProv != nil {
		return d.container.inputProv.SimulatePaste(ctx)
	}
	return nil
}

func (d *runnerOutputDriver) Copy(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	return d.writeOutput(ctx, text)
}

func (d *runnerOutputDriver) Rewrite(ctx context.Context, text string) error {
	return d.Copy(ctx, text)
}

func (d *runnerOutputDriver) Notify(_ context.Context, title, message string) error {
	d.container.emitEvent("command:notify", map[string]string{
		"title":   title,
		"message": message,
	})
	return nil
}
