package automation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
	"github.com/wefantasy/cliphub/internal/runner"
)

const defaultRuleCooldown = 1500 * time.Millisecond

// CommandRepository provides access to persisted commands.
type CommandRepository interface {
	ListCommands(ctx context.Context) ([]domain.Command, error)
}

// CommandExecutor executes a command given an ExecutionRequest.
type CommandExecutor interface {
	Execute(ctx context.Context, req runner.ExecutionRequest) (*domain.ExecutionResult, error)
}

// RewriteClipboardFunc replaces the current clipboard content with newText while
// suppressing re-capture to prevent automation feedback loops.
type RewriteClipboardFunc func(ctx context.Context, newText string, autoPaste bool) error

// HotkeyTriggerHandler handles a triggered command hotkey (e.g. prompting for form inputs or running).
type HotkeyTriggerHandler func(ctx context.Context, cmd domain.Command)

// ExecutionObserver is notified after an automated rule finishes executing.
type ExecutionObserver func(ctx context.Context, cmd domain.Command, res *domain.ExecutionResult)

type compiledRule struct {
	key     string
	rule    domain.TriggerRule
	pattern *regexp.Regexp
}

type cachedCommand struct {
	cmd   domain.Command
	rules []compiledRule
}

// Engine coordinates command hotkey registration and automatic clipboard/keyword triggers.
type Engine struct {
	mu            sync.RWMutex
	repo          CommandRepository
	executor      CommandExecutor
	hotkeys       platform.HotkeyProvider
	rewriteFn     RewriteClipboardFunc
	hotkeyHandler HotkeyTriggerHandler
	onExecuted    ExecutionObserver

	commands          []cachedCommand
	registeredHotkeys []string

	guardMu        sync.Mutex
	cooldown       time.Duration
	activeRules    map[string]bool
	lastTriggered  map[string]time.Time
	suppressedText map[string]time.Time

	wg  sync.WaitGroup
	now func() time.Time
}

// NewEngine creates an automation Engine with the given dependencies.
func NewEngine(
	repo CommandRepository,
	executor CommandExecutor,
	hotkeys platform.HotkeyProvider,
	rewriteFn RewriteClipboardFunc,
) *Engine {
	return &Engine{
		repo:           repo,
		executor:       executor,
		hotkeys:        hotkeys,
		rewriteFn:      rewriteFn,
		cooldown:       defaultRuleCooldown,
		activeRules:    make(map[string]bool),
		lastTriggered:  make(map[string]time.Time),
		suppressedText: make(map[string]time.Time),
		now:            time.Now,
	}
}

// SetHotkeyHandler configures a custom handler invoked when a command's global hotkey fires.
func (e *Engine) SetHotkeyHandler(fn HotkeyTriggerHandler) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hotkeyHandler = fn
}

// SetOnExecuted configures an observer invoked after automated rule executions complete.
func (e *Engine) SetOnExecuted(fn ExecutionObserver) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onExecuted = fn
}

// SetCooldown configures the minimum interval between repeated triggers of the same rule.
func (e *Engine) SetCooldown(d time.Duration) {
	e.guardMu.Lock()
	defer e.guardMu.Unlock()
	e.cooldown = d
}

// SetNow overrides the clock function (primarily for tests).
func (e *Engine) SetNow(fn func() time.Time) {
	if fn == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = fn
}

// ReloadCommands loads commands from the repository, compiles trigger patterns, and syncs hotkeys.
func (e *Engine) ReloadCommands(ctx context.Context) error {
	if e.repo == nil {
		return nil
	}
	cmds, err := e.repo.ListCommands(ctx)
	if err != nil {
		return err
	}

	cached := make([]cachedCommand, 0, len(cmds))
	for _, cmd := range cmds {
		if !cmd.Enabled {
			continue
		}
		cc := cachedCommand{
			cmd:   cmd,
			rules: make([]compiledRule, 0, len(cmd.Triggers)),
		}
		for idx, rule := range cmd.Triggers {
			if !rule.Enabled {
				continue
			}
			var re *regexp.Regexp
			if rule.Pattern != "" {
				compiled, compErr := regexp.Compile(rule.Pattern)
				if compErr != nil {
					// Skip invalid regex rule without breaking valid rules.
					continue
				}
				re = compiled
			}
			ruleID := rule.ID
			if ruleID == "" {
				ruleID = fmt.Sprintf("%s-%d", rule.Type, idx)
			}
			cc.rules = append(cc.rules, compiledRule{
				key:     cmd.ID + ":" + ruleID,
				rule:    rule,
				pattern: re,
			})
		}
		cached = append(cached, cc)
	}

	e.mu.Lock()
	e.commands = cached
	e.mu.Unlock()

	return e.SyncHotkeys(ctx)
}

// SyncHotkeys unregisters previously registered command hotkeys and registers all enabled
// TriggerTypeHotkey rules from the current command cache.
func (e *Engine) SyncHotkeys(ctx context.Context) error {
	e.mu.Lock()
	hotkeys := e.hotkeys
	prevIDs := make([]string, len(e.registeredHotkeys))
	copy(prevIDs, e.registeredHotkeys)
	commands := make([]cachedCommand, len(e.commands))
	copy(commands, e.commands)
	e.registeredHotkeys = nil
	e.mu.Unlock()

	if hotkeys == nil {
		return nil
	}

	for _, id := range prevIDs {
		_ = hotkeys.Unregister(id)
	}

	var newIDs []string
	var regErrors []string

	for _, cc := range commands {
		for _, cr := range cc.rules {
			if cr.rule.Type != domain.TriggerTypeHotkey || strings.TrimSpace(cr.rule.Hotkey) == "" {
				continue
			}
			hkID := "cmd:" + cr.key
			cmdCopy := cc.cmd
			err := hotkeys.Register(hkID, cr.rule.Hotkey, func(id string, combo string) {
				e.dispatchHotkey(cmdCopy)
			})
			if err != nil {
				regErrors = append(regErrors, fmt.Sprintf("%s (%s): %v", cc.cmd.Name, cr.rule.Hotkey, err))
				continue
			}
			newIDs = append(newIDs, hkID)
		}
	}

	e.mu.Lock()
	e.registeredHotkeys = newIDs
	e.mu.Unlock()

	if len(regErrors) > 0 {
		return fmt.Errorf("failed to register hotkeys: %s", strings.Join(regErrors, "; "))
	}
	return nil
}

// UnregisterHotkeys removes all command hotkeys currently registered by this Engine.
func (e *Engine) UnregisterHotkeys() {
	e.mu.Lock()
	hotkeys := e.hotkeys
	prevIDs := e.registeredHotkeys
	e.registeredHotkeys = nil
	e.mu.Unlock()

	if hotkeys == nil {
		return
	}
	for _, id := range prevIDs {
		_ = hotkeys.Unregister(id)
	}
}

func (e *Engine) dispatchHotkey(cmd domain.Command) {
	e.mu.RLock()
	handler := e.hotkeyHandler
	executor := e.executor
	observer := e.onExecuted
	e.mu.RUnlock()

	ctx := context.Background()
	if handler != nil {
		handler(ctx, cmd)
		return
	}
	if executor == nil {
		return
	}
	res, _ := executor.Execute(ctx, runner.ExecutionRequest{
		Command:     cmd,
		TriggerType: domain.TriggerTypeHotkey,
	})
	if observer != nil && res != nil {
		observer(ctx, cmd, res)
	}
}

// HandleClipboardChange evaluates all enabled clipboard_change and keyword_rewrite rules
// against the captured ClipboardItem.
func (e *Engine) HandleClipboardChange(ctx context.Context, item domain.ClipboardItem) {
	if e.isTextSuppressed(item.TextContent) {
		return
	}

	e.mu.RLock()
	commands := make([]cachedCommand, len(e.commands))
	copy(commands, e.commands)
	executor := e.executor
	rewriteFn := e.rewriteFn
	observer := e.onExecuted
	e.mu.RUnlock()

	if executor == nil {
		return
	}

	for _, cc := range commands {
		for _, cr := range cc.rules {
			switch cr.rule.Type {
			case domain.TriggerTypeKeywordRewrite, domain.TriggerTypeClipboardChange:
			default:
				continue
			}

			if !matchesRule(cr, item) {
				continue
			}
			if !e.tryAcquireRule(cr.key) {
				continue
			}

			if cr.rule.Type == domain.TriggerTypeKeywordRewrite {
				e.runKeywordRewrite(ctx, cc.cmd, cr, item, executor, rewriteFn, observer)
			} else {
				e.runClipboardChangeAsync(ctx, cc.cmd, cr, item, executor, observer)
			}
		}
	}
}

func (e *Engine) runKeywordRewrite(
	ctx context.Context,
	cmd domain.Command,
	cr compiledRule,
	item domain.ClipboardItem,
	executor CommandExecutor,
	rewriteFn RewriteClipboardFunc,
	observer ExecutionObserver,
) {
	defer e.releaseRule(cr.key)

	// Avoid double-writing via Runner's OutputDriver when automation performs the rewrite.
	execCmd := cmd
	if execCmd.OutputMode == "rewrite" {
		execCmd.OutputMode = "none"
	}

	res, err := executor.Execute(ctx, runner.ExecutionRequest{
		Command:       execCmd,
		ClipboardText: item.TextContent,
		ClipboardHTML: item.HTMLContent,
		TriggerType:   domain.TriggerTypeKeywordRewrite,
		SourceApp:     item.SourceApp,
	})
	if err == nil && res != nil && res.Status == domain.ExecutionStatusSuccess && res.Output != item.TextContent {
		e.suppressText(res.Output)
		if rewriteFn != nil {
			_ = rewriteFn(ctx, res.Output, cr.rule.AutoPaste)
		}
	}
	if observer != nil && res != nil {
		observer(ctx, cmd, res)
	}
}

func (e *Engine) runClipboardChangeAsync(
	ctx context.Context,
	cmd domain.Command,
	cr compiledRule,
	item domain.ClipboardItem,
	executor CommandExecutor,
	observer ExecutionObserver,
) {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		defer e.releaseRule(cr.key)
		defer func() {
			_ = recover()
		}()

		runCtx := context.WithoutCancel(ctx)
		res, _ := executor.Execute(runCtx, runner.ExecutionRequest{
			Command:       cmd,
			ClipboardText: item.TextContent,
			ClipboardHTML: item.HTMLContent,
			TriggerType:   domain.TriggerTypeClipboardChange,
			SourceApp:     item.SourceApp,
		})
		if observer != nil && res != nil {
			observer(runCtx, cmd, res)
		}
	}()
}

// Wait blocks until all in-flight asynchronous clipboard_change handlers finish.
func (e *Engine) Wait() {
	e.wg.Wait()
}

func matchesRule(cr compiledRule, item domain.ClipboardItem) bool {
	rule := cr.rule
	if !rule.Enabled {
		return false
	}

	if len(rule.ContentTypes) > 0 {
		matchedType := false
		for _, ct := range rule.ContentTypes {
			if ct == item.ContentType {
				matchedType = true
				break
			}
		}
		if !matchedType {
			return false
		}
	}

	if len(rule.SourceApps) > 0 {
		appID := strings.ToLower(item.SourceApp)
		appName := strings.ToLower(item.SourceAppName)
		matchedApp := false
		for _, allowed := range rule.SourceApps {
			needle := strings.ToLower(strings.TrimSpace(allowed))
			if needle == "" {
				continue
			}
			if strings.Contains(appID, needle) || strings.Contains(appName, needle) {
				matchedApp = true
				break
			}
		}
		if !matchedApp {
			return false
		}
	}

	if rule.Keyword != "" && !strings.Contains(item.TextContent, rule.Keyword) {
		return false
	}

	if cr.pattern != nil && !cr.pattern.MatchString(item.TextContent) {
		return false
	}

	return true
}

func (e *Engine) currentTime() time.Time {
	e.mu.RLock()
	fn := e.now
	e.mu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}

func (e *Engine) tryAcquireRule(ruleKey string) bool {
	now := e.currentTime()
	e.guardMu.Lock()
	defer e.guardMu.Unlock()

	if e.activeRules[ruleKey] {
		return false
	}
	if e.cooldown > 0 {
		if prev, ok := e.lastTriggered[ruleKey]; ok && now.Sub(prev) < e.cooldown {
			return false
		}
	}
	e.activeRules[ruleKey] = true
	e.lastTriggered[ruleKey] = now
	return true
}

func (e *Engine) releaseRule(ruleKey string) {
	e.guardMu.Lock()
	defer e.guardMu.Unlock()
	delete(e.activeRules, ruleKey)
}

func (e *Engine) suppressText(text string) {
	if text == "" {
		return
	}
	now := e.currentTime()
	e.guardMu.Lock()
	defer e.guardMu.Unlock()

	ttl := e.cooldown
	if ttl < 2*time.Second {
		ttl = 2 * time.Second
	}
	e.suppressedText[hashText(text)] = now.Add(ttl)

	for k, exp := range e.suppressedText {
		if now.After(exp) {
			delete(e.suppressedText, k)
		}
	}
}

func (e *Engine) isTextSuppressed(text string) bool {
	if text == "" {
		return false
	}
	now := e.currentTime()
	key := hashText(text)

	e.guardMu.Lock()
	defer e.guardMu.Unlock()

	exp, ok := e.suppressedText[key]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(e.suppressedText, key)
		return false
	}
	return true
}

func hashText(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
