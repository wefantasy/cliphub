package template

import (
	"sort"
	"strings"

	"github.com/wefantasy/cliphub/internal/domain"
)

// TokenKind identifies whether a template token is literal text or a placeholder expression.
type TokenKind int

const (
	TokenLiteral TokenKind = iota
	TokenPlaceholder
)

// Token represents a parsed segment of a template string.
type Token struct {
	Kind TokenKind
	Raw  string
	Expr string
}

// Parse splits text into literal and {{...}} placeholder tokens while preserving
// unmatched or malformed braces safely as literal text.
func Parse(text string) []Token {
	if text == "" {
		return nil
	}

	var tokens []Token
	appendLiteral := func(s string) {
		if s == "" {
			return
		}
		if n := len(tokens); n > 0 && tokens[n-1].Kind == TokenLiteral {
			tokens[n-1].Raw += s
			return
		}
		tokens = append(tokens, Token{Kind: TokenLiteral, Raw: s})
	}

	pos := 0
	for pos < len(text) {
		openRel := strings.Index(text[pos:], "{{")
		if openRel < 0 {
			appendLiteral(text[pos:])
			break
		}
		openIdx := pos + openRel
		appendLiteral(text[pos:openIdx])

		// Scan from after "{{" to find matching "}}" without crossing newlines or nested "{{".
		scanStart := openIdx + 2
		closeIdx := -1
		aborted := false
		for i := scanStart; i < len(text); i++ {
			if text[i] == '\n' || text[i] == '\r' {
				aborted = true
				break
			}
			if i+1 < len(text) && text[i] == '{' && text[i+1] == '{' {
				aborted = true
				break
			}
			if i+1 < len(text) && text[i] == '}' && text[i+1] == '}' {
				closeIdx = i
				break
			}
		}

		if aborted || closeIdx < 0 {
			appendLiteral("{{")
			pos = scanStart
			continue
		}

		raw := text[openIdx : closeIdx+2]
		expr := strings.TrimSpace(text[scanStart:closeIdx])
		if expr == "" {
			appendLiteral(raw)
			pos = closeIdx + 2
			continue
		}

		tokens = append(tokens, Token{
			Kind: TokenPlaceholder,
			Raw:  raw,
			Expr: expr,
		})
		pos = closeIdx + 2
	}

	return tokens
}

// ParseInputPlaceholder parses an input placeholder expression of the form:
// "input:name" or "input:name|label|type|default|opt1,opt2".
func ParseInputPlaceholder(expr string) (domain.FormField, bool) {
	if !strings.HasPrefix(expr, "input:") {
		return domain.FormField{}, false
	}
	spec := strings.TrimPrefix(expr, "input:")
	parts := strings.SplitN(spec, "|", 5)

	name := strings.TrimSpace(parts[0])
	if name == "" {
		return domain.FormField{}, false
	}

	field := domain.FormField{
		Name:  name,
		Label: name,
		Type:  domain.FormFieldText,
	}

	if len(parts) > 1 {
		if label := strings.TrimSpace(parts[1]); label != "" {
			field.Label = label
		}
	}
	if len(parts) > 2 {
		if ft, ok := parseFormFieldType(strings.TrimSpace(parts[2])); ok {
			field.Type = ft
		}
	}
	if len(parts) > 3 {
		field.DefaultValue = strings.TrimSpace(parts[3])
	}
	if len(parts) > 4 {
		rawOpts := strings.Split(parts[4], ",")
		for _, opt := range rawOpts {
			if trimmed := strings.TrimSpace(opt); trimmed != "" {
				field.Options = append(field.Options, trimmed)
			}
		}
	}

	return field, true
}

func parseFormFieldType(raw string) (domain.FormFieldType, bool) {
	switch domain.FormFieldType(strings.ToLower(raw)) {
	case domain.FormFieldText:
		return domain.FormFieldText, true
	case domain.FormFieldTextarea:
		return domain.FormFieldTextarea, true
	case domain.FormFieldSelect:
		return domain.FormFieldSelect, true
	case domain.FormFieldNumber:
		return domain.FormFieldNumber, true
	case domain.FormFieldCheckbox:
		return domain.FormFieldCheckbox, true
	case domain.FormFieldDate:
		return domain.FormFieldDate, true
	default:
		return "", false
	}
}

// ExtractFormFields merges explicit cmd.Fields with any {{input:...}} placeholders
// discovered in cmd.Content, cmd.ActionTarget, cmd.ActionBody, or cmd.ActionHeaders,
// deduplicating by field Name while preserving explicit field definitions first.
func ExtractFormFields(cmd domain.Command) []domain.FormField {
	fields := make([]domain.FormField, 0, len(cmd.Fields))
	indexByName := make(map[string]int, len(cmd.Fields))

	for _, f := range cmd.Fields {
		name := strings.TrimSpace(f.Name)
		if name == "" {
			continue
		}
		f.Name = name
		if f.Label == "" {
			f.Label = name
		}
		if f.Type == "" {
			f.Type = domain.FormFieldText
		}
		if idx, exists := indexByName[name]; exists {
			fields[idx] = f
			continue
		}
		indexByName[name] = len(fields)
		fields = append(fields, f)
	}

	scanText := func(text string) {
		for _, tok := range Parse(text) {
			if tok.Kind != TokenPlaceholder {
				continue
			}
			parsed, ok := ParseInputPlaceholder(tok.Expr)
			if !ok {
				continue
			}
			if idx, exists := indexByName[parsed.Name]; exists {
				existing := fields[idx]
				if existing.Label == "" || existing.Label == existing.Name {
					if parsed.Label != "" {
						existing.Label = parsed.Label
					}
				}
				if existing.Type == "" {
					existing.Type = parsed.Type
				}
				if existing.DefaultValue == "" && parsed.DefaultValue != "" {
					existing.DefaultValue = parsed.DefaultValue
				}
				if len(existing.Options) == 0 && len(parsed.Options) > 0 {
					existing.Options = parsed.Options
				}
				fields[idx] = existing
				continue
			}
			indexByName[parsed.Name] = len(fields)
			fields = append(fields, parsed)
		}
	}

	scanText(cmd.Content)
	scanText(cmd.ActionTarget)
	scanText(cmd.ActionBody)

	if len(cmd.ActionHeaders) > 0 {
		keys := make([]string, 0, len(cmd.ActionHeaders))
		for k := range cmd.ActionHeaders {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			scanText(k)
			scanText(cmd.ActionHeaders[k])
		}
	}

	return fields
}

// UsesSelection reports whether text references the {{selection}} placeholder.
func UsesSelection(text string) bool {
	for _, tok := range Parse(text) {
		if tok.Kind == TokenPlaceholder && tok.Expr == "selection" {
			return true
		}
	}
	return false
}

// CommandUsesSelection reports whether any templated field of cmd references {{selection}}.
func CommandUsesSelection(cmd domain.Command) bool {
	if UsesSelection(cmd.Content) || UsesSelection(cmd.ActionTarget) || UsesSelection(cmd.ActionBody) {
		return true
	}
	for k, v := range cmd.ActionHeaders {
		if UsesSelection(k) || UsesSelection(v) {
			return true
		}
	}
	return false
}
