package main

import (
	"context"
	"embed"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	appassets "github.com/wefantasy/cliphub/internal/assets"
	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/service"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is overridden at build time via -ldflags "-X main.version=x.y.z".
var version = "0.0.1-dev"

// AppService exposes core application lifecycle methods to the frontend.
type AppService struct{}

// Version returns the current application version string.
func (s *AppService) Version() string {
	return version
}

type wailsWindowController struct {
	win *application.WebviewWindow
}

func (w *wailsWindowController) Show() {
	if w.win != nil {
		if w.win.IsMinimised() {
			w.win.UnMinimise()
		}
		w.win.Show()
	}
}

func (w *wailsWindowController) Hide() {
	if w.win != nil {
		w.win.Hide()
	}
}

func (w *wailsWindowController) Focus() {
	if w.win != nil {
		w.win.Focus()
	}
}

func (w *wailsWindowController) IsVisible() bool {
	if w.win == nil {
		return false
	}
	return w.win.IsVisible() && !w.win.IsMinimised()
}

type trayStrings struct {
	showWindow       string
	incognito        string
	popStack         string
	settings         string
	quit             string
	labelNormal      string
	labelIncognito   string
	tooltip          string
	tooltipIncognito string
}

func trayStringsForLanguage(lang string) trayStrings {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "zh") {
		return trayStrings{
			showWindow:       "显示 ClipHub",
			incognito:        "无痕模式",
			popStack:         "弹出并粘贴队首",
			settings:         "偏好设置...",
			quit:             "退出",
			labelNormal:      "ClipHub",
			labelIncognito:   "ClipHub（无痕）",
			tooltip:          "ClipHub — 剪贴板历史与命令自动化",
			tooltipIncognito: "ClipHub（无痕）— 剪贴板历史与命令自动化",
		}
	}
	return trayStrings{
		showWindow:       "Show ClipHub",
		incognito:        "Incognito Mode",
		popStack:         "Pop Paste Queue",
		settings:         "Settings...",
		quit:             "Quit",
		labelNormal:      "ClipHub",
		labelIncognito:   "ClipHub (Incognito)",
		tooltip:          "ClipHub — Clipboard & Command Automation",
		tooltipIncognito: "ClipHub (Incognito) — Clipboard & Command Automation",
	}
}

func main() {
	appService := &AppService{}

	container, err := service.NewContainer(service.Config{
		AppVersion:       version,
		AutoCheckUpdates: true,
	})
	if err != nil {
		log.Fatalf("cliphub: initialize services: %v", err)
	}

	initialSettings, err := container.Settings().GetSettings()
	startHidden := err == nil && initialSettings.Startup.StartMinimized
	shouldPromptAccessibility := err != nil || initialSettings.Paste.DefaultBehavior != domain.CopyOnly
	initialIncognito := err == nil && initialSettings.Privacy.IncognitoMode
	showTray := err != nil || initialSettings.Appearance.ShowTrayIcon
	initialLanguage := "en"
	if err == nil && strings.TrimSpace(initialSettings.Appearance.Language) != "" {
		initialLanguage = initialSettings.Appearance.Language
	}

	var quitting atomic.Bool

	app := application.New(application.Options{
		Name:        "ClipHub",
		Description: "Clipboard history and command automation",
		Icon:        appassets.AppIcon(),
		Services: []application.Service{
			application.NewService(appService),
			application.NewService(container.Clipboard()),
			application.NewService(container.Command()),
			application.NewService(container.Settings()),
			application.NewService(container.Window()),
			application.NewService(container.Update()),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
			ActivationPolicy:                                application.ActivationPolicyAccessory,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.wefantasy.cliphub",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				container.ShowWindow()
			},
		},
		OnShutdown: func() {
			if err := container.Close(); err != nil {
				log.Printf("cliphub: shutdown error: %v", err)
			}
		},
	})

	if runtime.GOOS == "darwin" {
		// ActivationPolicyAccessory hides the top-left menu bar, while keeping
		// AppMenu and EditMenu attached preserves Cmd+C/V/X/A/Z/Q/H in WKWebView inputs.
		appMenu := app.Menu.New()
		appMenu.AddRole(application.AppMenu)
		appMenu.AddRole(application.EditMenu)
		app.Menu.SetApplicationMenu(appMenu)
	}

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "main",
		Title:                      "ClipHub",
		Width:                      1040,
		Height:                     680,
		MinWidth:                   760,
		MinHeight:                  500,
		Hidden:                     startHidden,
		DefaultContextMenuDisabled: true,
		URL:                        "/",
	})

	// Hide to tray on close button unless the user explicitly invoked Quit.
	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !quitting.Load() {
			mainWindow.Hide()
			e.Cancel()
		}
	})

	if runtime.GOOS == "darwin" {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(_ *application.ApplicationEvent) {
			if !startHidden {
				mainWindow.Focus()
			}
			if shouldPromptAccessibility {
				go func() {
					if !container.Settings().GetPlatformInfo().AccessibilityGranted {
						_ = container.Settings().RequestAccessibility()
					}
				}()
			}
		})
	}

	container.SetEventEmitter(app.Event)
	container.SetWindowController(&wailsWindowController{win: mainWindow})

	initialTray := trayStringsForLanguage(initialLanguage)

	trayMenu := app.Menu.New()
	showMenuItem := trayMenu.Add(initialTray.showWindow)
	showMenuItem.OnClick(func(ctx *application.Context) {
		container.ShowWindow()
	})

	incognitoMenuItem := trayMenu.AddCheckbox(initialTray.incognito, initialIncognito)
	incognitoMenuItem.OnClick(func(ctx *application.Context) {
		_, _ = container.Clipboard().ToggleIncognito()
	})

	popStackMenuItem := trayMenu.Add(initialTray.popStack)
	popStackMenuItem.OnClick(func(ctx *application.Context) {
		_, _ = container.Clipboard().PopAndPasteStack()
	})

	settingsMenuItem := trayMenu.Add(initialTray.settings)
	settingsMenuItem.OnClick(func(ctx *application.Context) {
		container.ShowWindow()
		app.Event.Emit("navigate:tab", "settings")
	})

	trayMenu.AddSeparator()
	quitMenuItem := trayMenu.Add(initialTray.quit)
	quitMenuItem.OnClick(func(ctx *application.Context) {
		quitting.Store(true)
		app.Quit()
	})

	tray := app.SystemTray.New()
	applyTrayIcon := func(incognito bool) {
		icon := appassets.TrayIcon(incognito)
		if appassets.IsTemplateTrayOS(runtime.GOOS) {
			tray.SetTemplateIcon(icon)
		} else {
			tray.SetIcon(icon)
		}
	}
	applyTrayIcon(initialIncognito)
	if appassets.IsTemplateTrayOS(runtime.GOOS) {
		tray.SetIconPosition(application.NSImageOnly)
	} else if initialIncognito {
		tray.SetLabel(initialTray.labelIncognito)
	} else {
		tray.SetLabel(initialTray.labelNormal)
	}
	if initialIncognito {
		tray.SetTooltip(initialTray.tooltipIncognito)
	} else {
		tray.SetTooltip(initialTray.tooltip)
	}
	tray.SetMenu(trayMenu)
	tray.OnDoubleClick(func() {
		container.ToggleWindow()
	})
	if runtime.GOOS == "linux" {
		// Linux StatusNotifierItem has no double-click event; left-click (Activate) toggles the window
		// while right-click opens the D-Bus menu. Keep OnClick unset on Windows (so single-click does
		// not interfere with double-click) and on macOS (so left-click keeps native menu dropdown).
		tray.OnClick(func() {
			container.ToggleWindow()
		})
	}
	if !showTray {
		tray.Hide()
	}

	var trayMu sync.Mutex
	currentLang := initialLanguage
	currentIncognito := initialIncognito

	syncTrayState := func(lang string, incognito bool, updateIcon bool) {
		ts := trayStringsForLanguage(lang)
		showMenuItem.SetLabel(ts.showWindow)
		incognitoMenuItem.SetLabel(ts.incognito)
		incognitoMenuItem.SetChecked(incognito)
		popStackMenuItem.SetLabel(ts.popStack)
		settingsMenuItem.SetLabel(ts.settings)
		quitMenuItem.SetLabel(ts.quit)
		trayMenu.Update()
		if updateIcon {
			applyTrayIcon(incognito)
		}
		if !appassets.IsTemplateTrayOS(runtime.GOOS) {
			if incognito {
				tray.SetLabel(ts.labelIncognito)
			} else {
				tray.SetLabel(ts.labelNormal)
			}
		}
		if incognito {
			tray.SetTooltip(ts.tooltipIncognito)
		} else {
			tray.SetTooltip(ts.tooltip)
		}
	}

	container.SetIncognitoObserver(func(enabled bool) {
		trayMu.Lock()
		currentIncognito = enabled
		lang := currentLang
		trayMu.Unlock()
		syncTrayState(lang, enabled, true)
	})

	container.SetLanguageObserver(func(language string) {
		trayMu.Lock()
		currentLang = language
		incog := currentIncognito
		trayMu.Unlock()
		syncTrayState(language, incog, false)
	})

	container.SetTrayVisibilityObserver(func(visible bool) {
		if visible {
			tray.Show()
		} else {
			tray.Hide()
		}
	})

	if err := container.Start(context.Background()); err != nil {
		log.Printf("cliphub: start services: %v", err)
	}

	if err := app.Run(); err != nil {
		_ = container.Close()
		log.Fatal(err)
	}
}
