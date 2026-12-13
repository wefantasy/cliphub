package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode"

	"github.com/dop251/goja"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/template"
)

func (r *Runner) executeScript(
	ctx context.Context,
	req ExecutionRequest,
	getSelection template.SelectionFetcher,
	result *domain.ExecutionResult,
) error {
	cmd := req.Command

	if cmd.ScriptLang == domain.ScriptLangJavaScript && (cmd.RuntimeMode == "" || cmd.RuntimeMode == "embedded") {
		return r.executeEmbeddedJS(ctx, req, getSelection, result)
	}

	var selection string
	if strings.Contains(cmd.Content, "CLIPHUB_SELECTION") {
		sel, err := getSelection(ctx)
		if err != nil {
			result.Status = statusFromErr(ctx, err)
			result.Error = err.Error()
			return err
		}
		selection = sel
	}

	execCmd, cleanup, err := buildScriptCommand(ctx, cmd)
	if err != nil {
		result.Status = domain.ExecutionStatusError
		result.Error = err.Error()
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}

	if cmd.WorkingDir != "" {
		execCmd.Dir = cmd.WorkingDir
	}
	execCmd.Stdin = strings.NewReader(req.ClipboardText)
	execCmd.Env = append(os.Environ(), buildScriptEnv(req, selection)...)

	var stdout, stderr bytes.Buffer
	execCmd.Stdout = &stdout
	execCmd.Stderr = &stderr

	err = execCmd.Run()
	outStr := strings.TrimSuffix(stdout.String(), "\n")
	errStr := strings.TrimSpace(stderr.String())
	result.Output = outStr

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = 1
		}
		result.Status = statusFromErr(ctx, err)
		if result.Status == domain.ExecutionStatusTimeout {
			result.Error = "script execution timed out"
			return context.DeadlineExceeded
		}
		if errStr != "" {
			result.Error = fmt.Sprintf("%s: %s", err.Error(), errStr)
		} else {
			result.Error = err.Error()
		}
		return err
	}

	result.Status = domain.ExecutionStatusSuccess
	result.ExitCode = 0
	return nil
}

func buildScriptCommand(ctx context.Context, cmd domain.Command) (*exec.Cmd, func(), error) {
	switch cmd.ScriptLang {
	case domain.ScriptLangShell:
		if runtime.GOOS == "windows" {
			if shPath, err := exec.LookPath("sh"); err == nil {
				return exec.CommandContext(ctx, shPath, "-c", cmd.Content), nil, nil
			}
			tmpFile, err := writeTempScript("cliphub-*.cmd", cmd.Content)
			if err != nil {
				return nil, nil, err
			}
			cleanup := func() { _ = os.Remove(tmpFile) }
			return exec.CommandContext(ctx, "cmd", "/C", tmpFile), cleanup, nil
		}
		bin, err := findFirstExecutable("zsh", "bash", "sh")
		if err != nil {
			return nil, nil, err
		}
		return exec.CommandContext(ctx, bin, "-c", cmd.Content), nil, nil

	case domain.ScriptLangPowerShell:
		bin, err := findFirstExecutable("pwsh", "powershell")
		if err != nil {
			return nil, nil, err
		}
		return exec.CommandContext(ctx, bin, "-NoProfile", "-NonInteractive", "-Command", cmd.Content), nil, nil

	case domain.ScriptLangAppleScript:
		if runtime.GOOS != "darwin" {
			return nil, nil, fmt.Errorf("applescript is only supported on macOS (current OS: %s)", runtime.GOOS)
		}
		bin, err := findFirstExecutable("osascript")
		if err != nil {
			return nil, nil, err
		}
		tmpFile, err := writeTempScript("cliphub-*.applescript", cmd.Content)
		if err != nil {
			return nil, nil, err
		}
		cleanup := func() { _ = os.Remove(tmpFile) }
		return exec.CommandContext(ctx, bin, tmpFile), cleanup, nil

	case domain.ScriptLangPython:
		bin, err := findFirstExecutable("python3", "python")
		if err != nil {
			return nil, nil, err
		}
		return exec.CommandContext(ctx, bin, "-c", cmd.Content), nil, nil

	case domain.ScriptLangJavaScript:
		if cmd.RuntimeMode != "node" {
			return nil, nil, fmt.Errorf("unsupported javascript runtime mode %q", cmd.RuntimeMode)
		}
		bin, err := findFirstExecutable("node")
		if err != nil {
			return nil, nil, err
		}
		return exec.CommandContext(ctx, bin, "-e", cmd.Content), nil, nil

	default:
		return nil, nil, fmt.Errorf("unsupported script language %q", cmd.ScriptLang)
	}
}

func findFirstExecutable(candidates ...string) (string, error) {
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("no executable found among %v", candidates)
}

func writeTempScript(pattern string, content string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func buildScriptEnv(req ExecutionRequest, selection string) []string {
	env := []string{
		"CLIPHUB_CLIPBOARD=" + req.ClipboardText,
		"CLIPHUB_CLIPBOARD_HTML=" + req.ClipboardHTML,
		"CLIPHUB_SELECTION=" + selection,
		"CLIPHUB_SOURCE_APP=" + req.SourceApp,
		"CLIPHUB_TRIGGER=" + string(req.TriggerType),
	}
	for k, v := range req.FormValues {
		env = append(env, "CLIPHUB_INPUT_"+sanitizeEnvName(k)+"="+v)
	}
	return env
}

func sanitizeEnvName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(unicode.ToUpper(r))
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func (r *Runner) executeEmbeddedJS(
	ctx context.Context,
	req ExecutionRequest,
	getSelection template.SelectionFetcher,
	result *domain.ExecutionResult,
) error {
	rt := goja.New()

	envMap := map[string]string{
		"CLIPHUB_CLIPBOARD":      req.ClipboardText,
		"CLIPHUB_CLIPBOARD_HTML": req.ClipboardHTML,
		"CLIPHUB_SOURCE_APP":     req.SourceApp,
		"CLIPHUB_TRIGGER":        string(req.TriggerType),
	}
	for k, v := range req.FormValues {
		envMap["CLIPHUB_INPUT_"+sanitizeEnvName(k)] = v
	}

	varsObj := rt.NewObject()
	for k, v := range req.FormValues {
		_ = varsObj.Set(k, v)
	}

	cliphubObj := rt.NewObject()
	_ = cliphubObj.Set("clipboard", req.ClipboardText)
	_ = cliphubObj.Set("clipboardHtml", req.ClipboardHTML)
	_ = cliphubObj.Set("vars", varsObj)
	_ = cliphubObj.Set("sourceApp", req.SourceApp)
	_ = cliphubObj.Set("trigger", string(req.TriggerType))
	_ = cliphubObj.Set("readEnv", func(key string) string {
		if key == "CLIPHUB_SELECTION" {
			sel, err := getSelection(ctx)
			if err != nil {
				panic(rt.NewGoError(err))
			}
			return sel
		}
		if v, ok := envMap[key]; ok {
			return v
		}
		return os.Getenv(key)
	})
	_ = cliphubObj.DefineAccessorProperty(
		"selection",
		rt.ToValue(func(call goja.FunctionCall) goja.Value {
			sel, err := getSelection(ctx)
			if err != nil {
				panic(rt.NewGoError(err))
			}
			return rt.ToValue(sel)
		}),
		nil,
		goja.FLAG_FALSE,
		goja.FLAG_TRUE,
	)

	var stdoutBuf, stderrBuf strings.Builder
	writeConsole := func(buf *strings.Builder, args []goja.Value) {
		for i, arg := range args {
			if i > 0 {
				buf.WriteByte(' ')
			}
			if arg != nil {
				buf.WriteString(arg.String())
			}
		}
		buf.WriteByte('\n')
	}

	consoleObj := rt.NewObject()
	_ = consoleObj.Set("log", func(call goja.FunctionCall) goja.Value {
		writeConsole(&stdoutBuf, call.Arguments)
		return goja.Undefined()
	})
	_ = consoleObj.Set("info", func(call goja.FunctionCall) goja.Value {
		writeConsole(&stdoutBuf, call.Arguments)
		return goja.Undefined()
	})
	_ = consoleObj.Set("warn", func(call goja.FunctionCall) goja.Value {
		writeConsole(&stdoutBuf, call.Arguments)
		return goja.Undefined()
	})
	_ = consoleObj.Set("error", func(call goja.FunctionCall) goja.Value {
		writeConsole(&stderrBuf, call.Arguments)
		return goja.Undefined()
	})

	_ = rt.Set("cliphub", cliphubObj)
	_ = rt.Set("console", consoleObj)

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			rt.Interrupt(ctx.Err())
		case <-done:
		}
	}()

	val, err := rt.RunString(req.Command.Content)
	close(done)

	if ctx.Err() != nil {
		result.Status = statusFromErr(ctx, ctx.Err())
		result.ExitCode = 1
		if result.Status == domain.ExecutionStatusTimeout {
			result.Error = "javascript execution timed out"
			return context.DeadlineExceeded
		}
		result.Error = ctx.Err().Error()
		return ctx.Err()
	}

	if err != nil {
		result.Status = domain.ExecutionStatusError
		result.ExitCode = 1
		errMsg := err.Error()
		if stderrStr := strings.TrimSpace(stderrBuf.String()); stderrStr != "" {
			errMsg = errMsg + "\n" + stderrStr
		}
		result.Error = errMsg
		return err
	}

	if stdoutBuf.Len() > 0 {
		result.Output = strings.TrimSuffix(stdoutBuf.String(), "\n")
	} else if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		result.Output = val.String()
	} else if stderrBuf.Len() > 0 {
		result.Output = strings.TrimSuffix(stderrBuf.String(), "\n")
	}

	result.Status = domain.ExecutionStatusSuccess
	result.ExitCode = 0
	return nil
}
