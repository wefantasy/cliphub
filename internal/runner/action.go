package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/template"
)

const maxHTTPResponseBytes = 10 << 20 // 10 MiB

func (r *Runner) executeAction(
	ctx context.Context,
	req ExecutionRequest,
	getSelection template.SelectionFetcher,
	result *domain.ExecutionResult,
) error {
	cmd := req.Command
	resolveCtx := r.buildResolveContext(req, getSelection)

	target, vars, err := template.Resolve(ctx, cmd.ActionTarget, resolveCtx)
	result.Variables = vars
	if err != nil {
		result.Status = statusFromErr(ctx, err)
		result.Error = err.Error()
		return err
	}

	switch cmd.ActionKind {
	case domain.ActionKindOpenURL:
		if strings.TrimSpace(target) == "" {
			err = errors.New("open_url action requires a non-empty target URL")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if r.system == nil {
			err = errors.New("system provider is not configured")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if err = r.system.OpenURL(ctx, target); err != nil {
			result.Status = statusFromErr(ctx, err)
			result.Error = err.Error()
			return err
		}
		result.Output = target
		result.Status = domain.ExecutionStatusSuccess
		return nil

	case domain.ActionKindLaunchApp:
		if strings.TrimSpace(target) == "" {
			err = errors.New("launch_app action requires a non-empty target application")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if r.system == nil {
			err = errors.New("system provider is not configured")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if err = r.system.LaunchApp(ctx, target); err != nil {
			result.Status = statusFromErr(ctx, err)
			result.Error = err.Error()
			return err
		}
		result.Output = target
		result.Status = domain.ExecutionStatusSuccess
		return nil

	case domain.ActionKindSimulateKeys:
		if strings.TrimSpace(target) == "" {
			err = errors.New("simulate_keys action requires a non-empty key sequence")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if r.input == nil {
			err = errors.New("input provider is not configured")
			result.Status = domain.ExecutionStatusError
			result.Error = err.Error()
			return err
		}
		if err = r.input.SimulateKeys(ctx, target); err != nil {
			result.Status = statusFromErr(ctx, err)
			result.Error = err.Error()
			return err
		}
		result.Output = target
		result.Status = domain.ExecutionStatusSuccess
		return nil

	case domain.ActionKindHTTP:
		return r.executeHTTPAction(ctx, cmd, target, resolveCtx, result)

	default:
		err = fmt.Errorf("unsupported action kind %q", cmd.ActionKind)
		result.Status = domain.ExecutionStatusError
		result.Error = err.Error()
		return err
	}
}

func (r *Runner) executeHTTPAction(
	ctx context.Context,
	cmd domain.Command,
	targetURL string,
	resolveCtx template.ResolveContext,
	result *domain.ExecutionResult,
) error {
	if strings.TrimSpace(targetURL) == "" {
		err := errors.New("http action requires a non-empty URL")
		result.Status = domain.ExecutionStatusError
		result.Error = err.Error()
		return err
	}

	if result.Variables == nil {
		result.Variables = make(map[string]string)
	}

	bodyStr, bodyVars, err := template.Resolve(ctx, cmd.ActionBody, resolveCtx)
	for k, v := range bodyVars {
		result.Variables[k] = v
	}
	if err != nil {
		result.Status = statusFromErr(ctx, err)
		result.Error = err.Error()
		return err
	}

	resolvedHeaders := make(map[string]string, len(cmd.ActionHeaders))
	if len(cmd.ActionHeaders) > 0 {
		keys := make([]string, 0, len(cmd.ActionHeaders))
		for k := range cmd.ActionHeaders {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, rawKey := range keys {
			rk, kv, err := template.Resolve(ctx, rawKey, resolveCtx)
			for k, v := range kv {
				result.Variables[k] = v
			}
			if err != nil {
				result.Status = statusFromErr(ctx, err)
				result.Error = err.Error()
				return err
			}
			rv, vv, err := template.Resolve(ctx, cmd.ActionHeaders[rawKey], resolveCtx)
			for k, v := range vv {
				result.Variables[k] = v
			}
			if err != nil {
				result.Status = statusFromErr(ctx, err)
				result.Error = err.Error()
				return err
			}
			resolvedHeaders[rk] = rv
		}
	}

	method := strings.ToUpper(strings.TrimSpace(cmd.ActionMethod))
	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	if bodyStr != "" {
		bodyReader = strings.NewReader(bodyStr)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		result.Status = domain.ExecutionStatusError
		result.Error = err.Error()
		return err
	}
	for k, v := range resolvedHeaders {
		httpReq.Header.Set(k, v)
	}

	client := r.httpClient
	if client == nil {
		client = &http.Client{}
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		result.Status = statusFromErr(ctx, err)
		result.Error = err.Error()
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPResponseBytes))
	if err != nil {
		result.Status = statusFromErr(ctx, err)
		result.Error = err.Error()
		return err
	}
	result.Output = string(respBytes)

	if resp.StatusCode >= 400 {
		err = fmt.Errorf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
		result.Status = domain.ExecutionStatusError
		result.ExitCode = resp.StatusCode
		result.Error = err.Error()
		return err
	}

	result.Status = domain.ExecutionStatusSuccess
	result.ExitCode = 0
	return nil
}
