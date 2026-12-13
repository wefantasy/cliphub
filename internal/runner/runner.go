package runner

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
	"github.com/wefantasy/cliphub/internal/template"
)

const (
	defaultCommandTimeout = 15 * time.Second
	maxLogPreviewRunes    = 240
)

// OutputDriver applies the output of a successful command execution according to Command.OutputMode.
type OutputDriver interface {
	Paste(ctx context.Context, text string) error
	Copy(ctx context.Context, text string) error
	Rewrite(ctx context.Context, text string) error
	Notify(ctx context.Context, title, message string) error
}

// LogStore records execution audit logs.
type LogStore interface {
	AppendLog(ctx context.Context, log *domain.ExecutionLog) error
}

// ExecutionRequest describes a single command execution invocation.
type ExecutionRequest struct {
	Command       domain.Command
	ClipboardText string
	ClipboardHTML string
	FormValues    map[string]string
	TriggerType   domain.TriggerType
	SourceApp     string
	DryRun        bool
}

// Runner orchestrates execution of snippets, templates, scripts, and system actions.
type Runner struct {
	input      platform.InputProvider
	system     platform.SystemProvider
	output     OutputDriver
	logs       LogStore
	httpClient *http.Client
	now        func() time.Time
}

// NewRunner creates a Runner with the required platform, output, and logging collaborators.
func NewRunner(
	input platform.InputProvider,
	system platform.SystemProvider,
	output OutputDriver,
	logs LogStore,
) *Runner {
	return &Runner{
		input:      input,
		system:     system,
		output:     output,
		logs:       logs,
		httpClient: &http.Client{},
		now:        time.Now,
	}
}

// SetHTTPClient overrides the HTTP client used by ActionKindHTTP (primarily for tests).
func (r *Runner) SetHTTPClient(client *http.Client) {
	if client != nil {
		r.httpClient = client
	}
}

// SetNow overrides the clock function used for timestamps and template resolution (primarily for tests).
func (r *Runner) SetNow(fn func() time.Time) {
	if fn != nil {
		r.now = fn
	}
}

// Execute runs the requested command, applies OutputMode (unless DryRun), and records an ExecutionLog.
func (r *Runner) Execute(ctx context.Context, req ExecutionRequest) (*domain.ExecutionResult, error) {
	nowFn := r.now
	if nowFn == nil {
		nowFn = time.Now
	}
	startedAt := nowFn()

	timeout := defaultCommandTimeout
	if req.Command.TimeoutSeconds > 0 {
		timeout = time.Duration(req.Command.TimeoutSeconds) * time.Second
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		selOnce sync.Once
		selText string
		selErr  error
	)
	getSelection := func(c context.Context) (string, error) {
		selOnce.Do(func() {
			if r.input == nil {
				return
			}
			selText, selErr = r.input.CaptureSelection(c)
		})
		return selText, selErr
	}

	result := &domain.ExecutionResult{
		CommandID:  req.Command.ID,
		Status:     domain.ExecutionStatusSuccess,
		ExecutedAt: startedAt,
	}

	var execErr error
	switch req.Command.Kind {
	case domain.CommandKindSnippet:
		result.Output = req.Command.Content

	case domain.CommandKindTemplate:
		resolved, vars, err := template.Resolve(execCtx, req.Command.Content, r.buildResolveContext(req, getSelection))
		result.Variables = vars
		if err != nil {
			result.Status = statusFromErr(execCtx, err)
			result.Error = err.Error()
			execErr = err
		} else {
			result.Output = resolved
		}

	case domain.CommandKindScript:
		execErr = r.executeScript(execCtx, req, getSelection, result)

	case domain.CommandKindAction:
		execErr = r.executeAction(execCtx, req, getSelection, result)

	default:
		execErr = fmt.Errorf("unsupported command kind %q", req.Command.Kind)
		result.Status = domain.ExecutionStatusError
		result.Error = execErr.Error()
	}

	if !req.DryRun && result.Status == domain.ExecutionStatusSuccess && r.output != nil {
		if outErr := r.applyOutputMode(ctx, req.Command, result.Output); outErr != nil {
			result.Status = domain.ExecutionStatusError
			result.Error = outErr.Error()
			execErr = outErr
		}
	}

	result.DurationMs = nowFn().Sub(startedAt).Milliseconds()

	if !req.DryRun && r.logs != nil {
		trigger := req.TriggerType
		if trigger == "" {
			trigger = domain.TriggerTypeManual
		}
		logEntry := &domain.ExecutionLog{
			ID:            uuid.NewString(),
			CommandID:     req.Command.ID,
			CommandName:   req.Command.Name,
			TriggerType:   trigger,
			Status:        result.Status,
			InputPreview:  truncatePreview(req.ClipboardText, maxLogPreviewRunes),
			OutputPreview: truncatePreview(result.Output, maxLogPreviewRunes),
			Error:         result.Error,
			ExitCode:      result.ExitCode,
			DurationMs:    result.DurationMs,
			CreatedAt:     nowFn(),
		}
		_ = r.logs.AppendLog(ctx, logEntry)
	}

	return result, execErr
}

func (r *Runner) buildResolveContext(req ExecutionRequest, getSelection template.SelectionFetcher) template.ResolveContext {
	return template.ResolveContext{
		ClipboardText:    req.ClipboardText,
		ClipboardHTML:    req.ClipboardHTML,
		SelectionFetcher: getSelection,
		FormValues:       req.FormValues,
		SourceApp:        req.SourceApp,
		Now:              r.now,
	}
}

func (r *Runner) applyOutputMode(ctx context.Context, cmd domain.Command, output string) error {
	switch cmd.OutputMode {
	case "paste":
		return r.output.Paste(ctx, output)
	case "copy":
		return r.output.Copy(ctx, output)
	case "rewrite":
		return r.output.Rewrite(ctx, output)
	case "notify":
		return r.output.Notify(ctx, cmd.Name, output)
	case "none", "":
		return nil
	default:
		return fmt.Errorf("unsupported output mode %q", cmd.OutputMode)
	}
}

func statusFromErr(ctx context.Context, err error) domain.ExecutionStatus {
	if ctx != nil {
		switch ctx.Err() {
		case context.DeadlineExceeded:
			return domain.ExecutionStatusTimeout
		case context.Canceled:
			return domain.ExecutionStatusCancelled
		}
	}
	if err != nil {
		return domain.ExecutionStatusError
	}
	return domain.ExecutionStatusSuccess
}

func truncatePreview(s string, maxRunes int) string {
	if maxRunes <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "..."
}
