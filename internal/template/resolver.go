package template

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const alphaNumChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// SelectionFetcher lazily retrieves the currently selected text at the cursor.
type SelectionFetcher func(ctx context.Context) (string, error)

// ResolveContext supplies runtime values and callbacks used during template resolution.
type ResolveContext struct {
	ClipboardText    string
	ClipboardHTML    string
	Selection        string
	SelectionFetcher SelectionFetcher
	FormValues       map[string]string
	SourceApp        string
	Custom           map[string]string
	Now              func() time.Time
}

// Resolve expands all supported {{...}} placeholders in text and returns the resolved
// string along with a map of variable keys to their resolved values.
func Resolve(ctx context.Context, text string, vars ResolveContext) (string, map[string]string, error) {
	resolvedVars := make(map[string]string)
	if text == "" {
		return "", resolvedVars, nil
	}

	tokens := Parse(text)
	nowFn := vars.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	var (
		selectionFetched bool
		selectionValue   string
		selectionErr     error
	)
	getSelection := func() (string, error) {
		if vars.Selection != "" {
			return vars.Selection, nil
		}
		if selectionFetched {
			return selectionValue, selectionErr
		}
		selectionFetched = true
		if vars.SelectionFetcher != nil {
			selectionValue, selectionErr = vars.SelectionFetcher(ctx)
		}
		return selectionValue, selectionErr
	}

	var out strings.Builder
	out.Grow(len(text))

	for _, tok := range tokens {
		if tok.Kind == TokenLiteral {
			out.WriteString(tok.Raw)
			continue
		}

		val, varKey, matched, err := resolveExpr(tok.Expr, now, vars, getSelection)
		if err != nil {
			return "", resolvedVars, err
		}
		if !matched {
			out.WriteString(tok.Raw)
			continue
		}
		resolvedVars[varKey] = val
		out.WriteString(val)
	}

	return out.String(), resolvedVars, nil
}

func resolveExpr(
	expr string,
	now time.Time,
	vars ResolveContext,
	getSelection func() (string, error),
) (val string, varKey string, matched bool, err error) {
	switch expr {
	case "date":
		return now.Format("2006-01-02"), "date", true, nil
	case "time":
		return now.Format("15:04:05"), "time", true, nil
	case "datetime":
		return now.Format("2006-01-02 15:04:05"), "datetime", true, nil
	case "timestamp":
		return strconv.FormatInt(now.Unix(), 10), "timestamp", true, nil
	case "timestamp_ms":
		return strconv.FormatInt(now.UnixMilli(), 10), "timestamp_ms", true, nil
	case "year":
		return now.Format("2006"), "year", true, nil
	case "month":
		return now.Format("01"), "month", true, nil
	case "day":
		return now.Format("02"), "day", true, nil
	case "weekday":
		return now.Format("Monday"), "weekday", true, nil
	case "clipboard":
		return vars.ClipboardText, "clipboard", true, nil
	case "clipboard_html":
		return vars.ClipboardHTML, "clipboard_html", true, nil
	case "clipboard_trim":
		return strings.TrimSpace(vars.ClipboardText), "clipboard_trim", true, nil
	case "clipboard_upper":
		return strings.ToUpper(vars.ClipboardText), "clipboard_upper", true, nil
	case "clipboard_lower":
		return strings.ToLower(vars.ClipboardText), "clipboard_lower", true, nil
	case "source_app":
		return vars.SourceApp, "source_app", true, nil
	case "selection":
		sel, selErr := getSelection()
		if selErr != nil {
			return "", "", false, selErr
		}
		return sel, "selection", true, nil
	case "uuid":
		return uuid.NewString(), "uuid", true, nil
	case "random":
		n, rErr := randomIntRange(0, 100)
		if rErr != nil {
			return "", "", false, rErr
		}
		return strconv.FormatInt(n, 10), "random", true, nil
	case "random_str":
		s, rErr := randomAlphaNum(12)
		if rErr != nil {
			return "", "", false, rErr
		}
		return s, "random_str", true, nil
	}

	if strings.HasPrefix(expr, "datetime:") {
		layout := strings.TrimSpace(strings.TrimPrefix(expr, "datetime:"))
		if layout == "" {
			return now.Format("2006-01-02 15:04:05"), "datetime", true, nil
		}
		return formatDatetime(now, layout), expr, true, nil
	}

	if strings.HasPrefix(expr, "random:") {
		spec := strings.TrimSpace(strings.TrimPrefix(expr, "random:"))
		minVal, maxVal, pErr := parseRandomRange(spec)
		if pErr != nil {
			return "", "", false, pErr
		}
		n, rErr := randomIntRange(minVal, maxVal)
		if rErr != nil {
			return "", "", false, rErr
		}
		return strconv.FormatInt(n, 10), expr, true, nil
	}

	if strings.HasPrefix(expr, "random_str:") {
		spec := strings.TrimSpace(strings.TrimPrefix(expr, "random_str:"))
		length, pErr := strconv.Atoi(spec)
		if pErr != nil || length <= 0 {
			return "", "", false, fmt.Errorf("invalid random_str length %q", spec)
		}
		s, rErr := randomAlphaNum(length)
		if rErr != nil {
			return "", "", false, rErr
		}
		return s, expr, true, nil
	}

	if field, ok := ParseInputPlaceholder(expr); ok {
		if vars.FormValues != nil {
			if v, exists := vars.FormValues[field.Name]; exists {
				return v, "input:" + field.Name, true, nil
			}
		}
		return field.DefaultValue, "input:" + field.Name, true, nil
	}

	if vars.Custom != nil {
		if v, ok := vars.Custom[expr]; ok {
			return v, expr, true, nil
		}
	}

	return "", "", false, nil
}

// formatDatetime formats now using either a Go time layout (e.g. "2006-01-02")
// or common user-friendly tokens (e.g. "YYYY-MM-DD HH:mm:ss").
func formatDatetime(now time.Time, layout string) string {
	if isGoTimeLayout(layout) {
		return now.Format(layout)
	}
	return now.Format(convertMomentTokensToGoLayout(layout))
}

func isGoTimeLayout(layout string) bool {
	goMarkers := []string{"2006", "15:04", "01", "02", "03", "04", "05", "Jan", "Mon", "MST"}
	momentMarkers := []string{"YYYY", "MM", "DD", "HH", "hh", "mm", "ss", "dddd", "ddd", "SSS"}
	for _, m := range momentMarkers {
		if strings.Contains(layout, m) {
			return false
		}
	}
	for _, g := range goMarkers {
		if strings.Contains(layout, g) {
			return true
		}
	}
	return false
}

var tokenReplacements = []struct {
	token    string
	goLayout string
}{
	{"YYYY", "2006"},
	{"YY", "06"},
	{"MMMM", "January"},
	{"MMM", "Jan"},
	{"MM", "01"},
	{"M", "1"},
	{"dddd", "Monday"},
	{"DDDD", "Monday"},
	{"ddd", "Mon"},
	{"DDD", "Mon"},
	{"DD", "02"},
	{"D", "2"},
	{"HH", "15"},
	{"H", "15"},
	{"hh", "03"},
	{"h", "3"},
	{"mm", "04"},
	{"m", "4"},
	{"ss", "05"},
	{"s", "5"},
	{"SSS", "000"},
	{"ZZ", "-0700"},
	{"Z", "-07:00"},
	{"A", "PM"},
	{"a", "pm"},
}

func convertMomentTokensToGoLayout(layout string) string {
	var b strings.Builder
	b.Grow(len(layout) + 8)

	for i := 0; i < len(layout); {
		if layout[i] == '[' {
			if end := strings.IndexByte(layout[i+1:], ']'); end >= 0 {
				b.WriteString(layout[i+1 : i+1+end])
				i += end + 2
				continue
			}
		}
		matched := false
		for _, rep := range tokenReplacements {
			if strings.HasPrefix(layout[i:], rep.token) {
				b.WriteString(rep.goLayout)
				i += len(rep.token)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(layout[i])
			i++
		}
	}

	return b.String()
}

func parseRandomRange(spec string) (int64, int64, error) {
	// Support negative min values by searching for '-' separator after index 0.
	sepIdx := -1
	for i := 1; i < len(spec); i++ {
		if spec[i] == '-' {
			sepIdx = i
			break
		}
	}
	if sepIdx < 0 {
		return 0, 0, fmt.Errorf("invalid random range %q: expected min-max", spec)
	}
	minStr := strings.TrimSpace(spec[:sepIdx])
	maxStr := strings.TrimSpace(spec[sepIdx+1:])
	minVal, err := strconv.ParseInt(minStr, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid random min %q: %w", minStr, err)
	}
	maxVal, err := strconv.ParseInt(maxStr, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid random max %q: %w", maxStr, err)
	}
	if minVal > maxVal {
		return 0, 0, fmt.Errorf("invalid random range %d-%d: min > max", minVal, maxVal)
	}
	return minVal, maxVal, nil
}

func randomIntRange(minVal, maxVal int64) (int64, error) {
	if minVal == maxVal {
		return minVal, nil
	}
	span := maxVal - minVal + 1
	n, err := rand.Int(rand.Reader, big.NewInt(span))
	if err != nil {
		return 0, err
	}
	return minVal + n.Int64(), nil
}

func randomAlphaNum(length int) (string, error) {
	b := make([]byte, length)
	maxIdx := big.NewInt(int64(len(alphaNumChars)))
	for i := range b {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		b[i] = alphaNumChars[n.Int64()]
	}
	return string(b), nil
}
