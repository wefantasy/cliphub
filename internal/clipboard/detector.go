package clipboard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/wefantasy/cliphub/internal/domain"
	"github.com/wefantasy/cliphub/internal/platform"
)

const maxPreviewRunes = 240

var (
	hexColorRe    = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	rgbColorRe    = regexp.MustCompile(`(?i)^rgba?\(\s*\d{1,3}%?\s*,\s*\d{1,3}%?\s*,\s*\d{1,3}%?(?:\s*,\s*(?:0|1|0?\.\d+|\d{1,3}%))?\s*\)$`)
	hslColorRe    = regexp.MustCompile(`(?i)^hsla?\(\s*\d{1,3}(?:deg|rad|turn)?\s*,\s*\d{1,3}%\s*,\s*\d{1,3}%(?:\s*,\s*(?:0|1|0?\.\d+|\d{1,3}%))?\s*\)$`)
	emailDomainRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
	dateLikeRe    = regexp.MustCompile(`^\d{4}[-/.]\d{1,2}[-/.]\d{1,2}$|^\d{1,2}[-/.]\d{1,2}[-/.]\d{2,4}$`)
	versionLikeRe = regexp.MustCompile(`^\d+(?:\.\d+){2,3}$`)
	winDriveRe    = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	uncPathRe     = regexp.MustCompile(`^\\\\[^\\/\s]+\\[^\\/\s]+`)

	mdHeadingRe    = regexp.MustCompile(`(?m)^#{1,6}\s+\S`)
	mdListRe       = regexp.MustCompile(`(?m)^(?:[\*\-\+]|\d+\.)\s+\S`)
	mdBlockquoteRe = regexp.MustCompile(`(?m)^>\s+\S`)
	mdLinkRe       = regexp.MustCompile(`!?\[[^\]]+\]\([^)\s]+\)`)
	mdBoldRe       = regexp.MustCompile(`\*\*[^\*\n]+\*\*`)
	mdFenceRe      = regexp.MustCompile("(?m)^```")

	codeKeywordRe  = regexp.MustCompile(`\b(?:func|package|import|export|const|let|var|function|class|interface|struct|enum|impl|fn|def|async|await|return|switch|typedef|namespace|public|private|protected)\b`)
	codeOperatorRe = regexp.MustCompile(`(?:=>|:=|===|!==|->|::|&&|\|\|)`)
	codeIncludeRe  = regexp.MustCompile(`(?m)^\s*#include\s+[<"]`)
	codeSQLRe      = regexp.MustCompile(`(?is)\bSELECT\b.+\bFROM\b|\bINSERT\s+INTO\b|\bUPDATE\b.+\bSET\b|\bCREATE\s+TABLE\b`)
	codeLineEndRe  = regexp.MustCompile(`(?m)[;{}]\s*$`)

	htmlTagStripRe = regexp.MustCompile(`<[^>]*>`)
	rtfCtrlStripRe = regexp.MustCompile(`\\[a-zA-Z]+-?\d* ?|[{}]`)

	compiledRegexCache sync.Map // map[string]*regexp.Regexp
)

// DetectContentKind classifies a plain-text string into a semantic ContentKind.
func DetectContentKind(text string) domain.ContentKind {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return domain.ContentKindPlain
	}

	singleLine := !strings.ContainsAny(trimmed, "\r\n")
	if singleLine {
		if isColor(trimmed) {
			return domain.ContentKindColor
		}
		if isHTTPURL(trimmed) {
			return domain.ContentKindURL
		}
		if isEmail(trimmed) {
			return domain.ContentKindEmail
		}
		if isFilePath(trimmed) {
			if IsImageFilePath(trimmed) {
				return domain.ContentKindImagePath
			}
			return domain.ContentKindPath
		}
		if isPhone(trimmed) {
			return domain.ContentKindPhone
		}
	}

	if isJSONObjectOrArray(trimmed) {
		return domain.ContentKindJSON
	}
	if isXMLOrSVG(trimmed) {
		return domain.ContentKindXML
	}

	mdScore := markdownScore(trimmed)
	cdScore := codeScore(trimmed)

	// Headings or fenced documents with prose signals prefer markdown unless code clearly dominates.
	if mdScore >= 2 && cdScore < 3 {
		return domain.ContentKindMarkdown
	}
	if cdScore >= 2 {
		return domain.ContentKindCode
	}
	if mdScore >= 1 {
		return domain.ContentKindMarkdown
	}

	return domain.ContentKindPlain
}

func isColor(s string) bool {
	return hexColorRe.MatchString(s) || rgbColorRe.MatchString(s) || hslColorRe.MatchString(s)
}

func isHTTPURL(s string) bool {
	if strings.ContainsAny(s, " \t") {
		return false
	}
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	u, err := url.ParseRequestURI(s)
	if err != nil {
		return false
	}
	return (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Host != ""
}

func isEmail(s string) bool {
	if strings.ContainsAny(s, " \t<>") || strings.Count(s, "@") != 1 {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	parts := strings.SplitN(s, "@", 2)
	if len(parts) != 2 || parts[0] == "" {
		return false
	}
	domainPart := parts[1]
	if !emailDomainRe.MatchString(domainPart) {
		return false
	}
	lastDot := strings.LastIndexByte(domainPart, '.')
	return lastDot >= 0 && len(domainPart[lastDot+1:]) >= 2
}

func isPhone(s string) bool {
	if dateLikeRe.MatchString(s) || versionLikeRe.MatchString(s) {
		return false
	}
	hasPlus := strings.HasPrefix(s, "+")
	hasSeparator := false
	digits := 0
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+':
			if i != 0 {
				return false
			}
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			hasSeparator = true
		default:
			return false
		}
	}
	if digits < 7 || digits > 15 {
		return false
	}
	// Require explicit international prefix, formatting separators, or 10-11 digit phone length
	// so arbitrary short numeric IDs are not misclassified as phone numbers.
	return hasPlus || hasSeparator || digits == 10 || digits == 11
}

func isFilePath(s string) bool {
	if strings.ContainsAny(s, "\t") {
		return false
	}
	if winDriveRe.MatchString(s) || uncPathRe.MatchString(s) {
		return true
	}
	// "file:///Users/me/a.png" is a path, not a URL. Strip the scheme before the shape checks.
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		rest := strings.TrimPrefix(strings.TrimPrefix(s, "file://"), "/")
		return rest != "" && (strings.Contains(rest, "/") || strings.Contains(rest, "."))
	}
	if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") {
		return len(s) > 2 && !strings.Contains(s, "://")
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		// Require at least two segments or a filename with an extension to avoid matching "/".
		rest := strings.TrimPrefix(s, "/")
		if rest == "" {
			return false
		}
		// Screenshot folders often contain spaces ("Application Support/PixPin/Temp/x.jpg");
		// accept them only when the remainder still looks like a file path.
		return strings.Contains(rest, "/") || strings.Contains(rest, ".")
	}
	return false
}

// imageExtRe matches the extension of a local image file ("shot.png", "shot.JPG").
var imageExtRe = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp|bmp|tiff?|heic|heif|avif|svg)$`)

// IsImageFilePath reports whether s looks like the path of a local image file, so the UI can
// preview it instead of showing a bare path. Only the string is inspected: a missing or
// unreadable file is still classified as an image path and renders as unavailable.
func IsImageFilePath(s string) bool {
	path := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "file://"))
	if path == "" || strings.HasSuffix(path, "/") {
		return false
	}
	return imageExtRe.MatchString(path)
}

// IsSingleImageFile reports whether files contains exactly one non-directory entry
// whose path has a recognized image extension.
func IsSingleImageFile(files []domain.FileEntry) bool {
	if len(files) != 1 || files[0].IsDir {
		return false
	}
	return IsImageFilePath(files[0].Path)
}

func isJSONObjectOrArray(s string) bool {
	if len(s) < 2 {
		return false
	}
	if (s[0] != '{' || s[len(s)-1] != '}') && (s[0] != '[' || s[len(s)-1] != ']') {
		return false
	}
	return json.Valid([]byte(s))
}

func isXMLOrSVG(s string) bool {
	if !strings.HasPrefix(s, "<") || !strings.HasSuffix(s, ">") {
		return false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "<?xml") || strings.HasPrefix(lower, "<svg") {
		return true
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Strict = true
	sawStart := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return sawStart
		}
		if err != nil {
			return false
		}
		if _, ok := tok.(xml.StartElement); ok {
			sawStart = true
		}
	}
}

func markdownScore(s string) int {
	score := 0
	if mdHeadingRe.MatchString(s) {
		score += 2
	}
	if mdListRe.MatchString(s) {
		score++
	}
	if mdBlockquoteRe.MatchString(s) {
		score++
	}
	if mdLinkRe.MatchString(s) {
		score += 2
	}
	if mdBoldRe.MatchString(s) {
		score++
	}
	if mdFenceRe.MatchString(s) {
		score++
	}
	return score
}

func codeScore(s string) int {
	score := 0
	if strings.HasPrefix(s, "#!") {
		score += 2
	}
	if codeIncludeRe.MatchString(s) || codeSQLRe.MatchString(s) {
		score += 2
	}
	if kw := codeKeywordRe.FindAllString(s, 4); len(kw) >= 2 {
		score += 2
	} else if len(kw) == 1 {
		score++
	}
	if ops := codeOperatorRe.FindAllString(s, 3); len(ops) >= 2 {
		score += 2
	} else if len(ops) == 1 {
		score++
	}
	if ends := codeLineEndRe.FindAllString(s, 3); len(ends) >= 2 {
		score++
	}
	return score
}

// ComputeHash returns a deterministic SHA-256 hex digest over normalized clipboard payload contents.
func ComputeHash(payload *platform.ClipboardPayload) string {
	h := sha256.New()
	if payload == nil {
		return hex.EncodeToString(h.Sum(nil))
	}

	writeTaggedString(h, "text", normalizeLineEndings(payload.Text))
	writeTaggedString(h, "html", normalizeLineEndings(payload.HTML))
	writeTaggedString(h, "rtf", normalizeLineEndings(payload.RTF))

	_, _ = fmt.Fprintf(h, "image:%d:", len(payload.Image))
	if len(payload.Image) > 0 {
		_, _ = h.Write(payload.Image)
	}
	_, _ = h.Write([]byte{'\n'})

	paths := make([]string, len(payload.Files))
	for i, f := range payload.Files {
		paths[i] = f.Path
	}
	sort.Strings(paths)
	_, _ = fmt.Fprintf(h, "files:%d:", len(paths))
	for _, p := range paths {
		_, _ = fmt.Fprintf(h, "%d:%s;", len(p), p)
	}
	_, _ = h.Write([]byte{'\n'})

	return hex.EncodeToString(h.Sum(nil))
}

func writeTaggedString(w io.Writer, tag, value string) {
	_, _ = fmt.Fprintf(w, "%s:%d:%s\n", tag, len(value), value)
}

func normalizeLineEndings(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// BuildPreview determines the primary ContentType and computes preview text and size metrics.
func BuildPreview(payload *platform.ClipboardPayload) (primaryType domain.ContentType, preview string, charCount int, lineCount int, byteSize int64) {
	if payload == nil {
		return domain.ContentTypeText, "", 0, 0, 0
	}

	imageWins := len(payload.Image) > 0 && (len(payload.Files) == 0 || IsSingleImageFile(payload.Files))

	byteSize = int64(len(payload.Text) + len(payload.HTML) + len(payload.RTF) + len(payload.Image))
	if !imageWins {
		for _, f := range payload.Files {
			byteSize += f.Size
		}
	}

	switch {
	case imageWins:
		primaryType = domain.ContentTypeImage
		if payload.Text != "" {
			preview = truncatePreview(payload.Text, maxPreviewRunes)
			charCount = utf8.RuneCountInString(payload.Text)
			lineCount = countLines(payload.Text)
		} else {
			fmtLabel := strings.ToUpper(strings.TrimSpace(payload.ImageFormat))
			if fmtLabel == "" {
				preview = "[Image]"
			} else {
				preview = fmt.Sprintf("[Image %s]", fmtLabel)
			}
		}
	case len(payload.Files) > 0:
		primaryType = domain.ContentTypeFiles
		preview = buildFilesPreview(payload.Files)
		charCount = utf8.RuneCountInString(preview)
		lineCount = len(payload.Files)
	case payload.HTML != "":
		primaryType = domain.ContentTypeHTML
		src := payload.Text
		if strings.TrimSpace(src) == "" {
			src = stripHTMLTags(payload.HTML)
		}
		preview = truncatePreview(src, maxPreviewRunes)
		if payload.Text != "" {
			charCount = utf8.RuneCountInString(payload.Text)
			lineCount = countLines(payload.Text)
		} else {
			charCount = utf8.RuneCountInString(payload.HTML)
			lineCount = countLines(payload.HTML)
		}
	case payload.RTF != "":
		primaryType = domain.ContentTypeRTF
		src := payload.Text
		if strings.TrimSpace(src) == "" {
			src = stripRTFControls(payload.RTF)
		}
		preview = truncatePreview(src, maxPreviewRunes)
		if payload.Text != "" {
			charCount = utf8.RuneCountInString(payload.Text)
			lineCount = countLines(payload.Text)
		} else {
			charCount = utf8.RuneCountInString(payload.RTF)
			lineCount = countLines(payload.RTF)
		}
	default:
		primaryType = domain.ContentTypeText
		preview = truncatePreview(payload.Text, maxPreviewRunes)
		charCount = utf8.RuneCountInString(payload.Text)
		lineCount = countLines(payload.Text)
	}

	return primaryType, preview, charCount, lineCount, byteSize
}

func buildFilesPreview(files []domain.FileEntry) string {
	if len(files) == 0 {
		return ""
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		name := f.Name
		if name == "" {
			name = f.Path
		}
		names = append(names, name)
	}
	if len(names) == 1 {
		return truncatePreview(names[0], maxPreviewRunes)
	}
	return truncatePreview(fmt.Sprintf("%s (+%d more)", names[0], len(names)-1), maxPreviewRunes)
}

func stripHTMLTags(htmlStr string) string {
	return htmlTagStripRe.ReplaceAllString(htmlStr, " ")
}

func stripRTFControls(rtfStr string) string {
	return rtfCtrlStripRe.ReplaceAllString(rtfStr, " ")
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	normalized := normalizeLineEndings(s)
	return strings.Count(normalized, "\n") + 1
}

func truncatePreview(s string, maxRunes int) string {
	collapsed := collapseWhitespace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(collapsed) <= maxRunes {
		return collapsed
	}
	var b strings.Builder
	b.Grow(maxRunes + 3)
	count := 0
	for _, r := range collapsed {
		if count >= maxRunes-3 {
			break
		}
		b.WriteRune(r)
		count++
	}
	b.WriteString("...")
	return b.String()
}

func collapseWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := true // trim leading whitespace
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		b.WriteRune(r)
		inSpace = false
	}
	return strings.TrimRight(b.String(), " ")
}

// MatchesSensitivePattern reports whether text matches any valid regular expression in patterns.
// Invalid or empty patterns are ignored safely.
func MatchesSensitivePattern(text string, patterns []string) bool {
	if text == "" || len(patterns) == 0 {
		return false
	}
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		re, ok := compileCachedRegex(pattern)
		if !ok {
			continue
		}
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

func compileCachedRegex(pattern string) (*regexp.Regexp, bool) {
	if cached, ok := compiledRegexCache.Load(pattern); ok {
		if cached == nil {
			return nil, false
		}
		return cached.(*regexp.Regexp), true
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		// Cache nil sentinel so repeated invalid patterns do not re-compile.
		compiledRegexCache.Store(pattern, nil)
		return nil, false
	}
	compiledRegexCache.Store(pattern, re)
	return re, true
}

// CompilePattern validates a regular expression pattern string.
func CompilePattern(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(pattern)
}

// NormalizeByteSize returns the raw byte footprint of text/rich/image fields in payload.
func payloadDataBytes(payload *platform.ClipboardPayload) int64 {
	if payload == nil {
		return 0
	}
	return int64(len(payload.Text) + len(payload.HTML) + len(payload.RTF) + len(payload.Image))
}

// FormatInt helper unused check avoidance not needed; keep package clean.
var _ = strconv.Itoa
