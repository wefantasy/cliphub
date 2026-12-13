package platform

import (
	"fmt"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wefantasy/cliphub/internal/domain"
)

// ParseCFHTML extracts the HTML body from a Windows CF_HTML clipboard payload.
// It uses StartFragment/EndFragment offsets when valid, falling back to
// StartHTML/EndHTML or HTML comment markers.
func ParseCFHTML(raw string) string {
	if raw == "" {
		return ""
	}

	var startFrag, endFrag, startHTML, endHTML int = -1, -1, -1, -1

	// Scan header lines (CF_HTML headers sit before the first '<').
	headerEnd := strings.IndexByte(raw, '<')
	headerSection := raw
	if headerEnd > 0 {
		headerSection = raw[:headerEnd]
	}

	for _, line := range strings.Split(headerSection, "\n") {
		line = strings.TrimRight(line, "\r")
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:colon])
		val := strings.TrimSpace(line[colon+1:])
		n, err := strconv.Atoi(val)
		if err != nil {
			continue
		}
		switch strings.ToLower(key) {
		case "startfragment":
			startFrag = n
		case "endfragment":
			endFrag = n
		case "starthtml":
			startHTML = n
		case "endhtml":
			endHTML = n
		}
	}

	if startFrag >= 0 && endFrag > startFrag && endFrag <= len(raw) {
		return raw[startFrag:endFrag]
	}

	if startMarker := strings.Index(raw, "<!--StartFragment-->"); startMarker >= 0 {
		after := startMarker + len("<!--StartFragment-->")
		if endMarker := strings.Index(raw[after:], "<!--EndFragment-->"); endMarker >= 0 {
			return raw[after : after+endMarker]
		}
	}

	if startHTML >= 0 && endHTML > startHTML && endHTML <= len(raw) {
		return raw[startHTML:endHTML]
	}

	if headerEnd >= 0 {
		return raw[headerEnd:]
	}
	return raw
}

// FormatCFHTML wraps an HTML fragment or document into Windows CF_HTML clipboard format
// with exact 10-digit UTF-8 byte offsets.
func FormatCFHTML(html string) string {
	const (
		headerTemplate = "Version:0.9\r\n" +
			"StartHTML:%010d\r\n" +
			"EndHTML:%010d\r\n" +
			"StartFragment:%010d\r\n" +
			"EndFragment:%010d\r\n"
		prefix = "<html>\r\n<body>\r\n<!--StartFragment-->"
		suffix = "<!--EndFragment-->\r\n</body>\r\n</html>"
	)

	// Compute header length using zero-filled placeholder offsets.
	headerLen := len(fmt.Sprintf(headerTemplate, 0, 0, 0, 0))
	startHTML := headerLen
	startFragment := startHTML + len(prefix)
	endFragment := startFragment + len(html)
	endHTML := endFragment + len(suffix)

	header := fmt.Sprintf(headerTemplate, startHTML, endHTML, startFragment, endFragment)
	return header + prefix + html + suffix
}

// ParseURIList parses a text/uri-list payload (RFC 2483) into local file paths.
// Comment lines ('#') and non-file URIs are ignored.
func ParseURIList(raw string) []string {
	var paths []string
	seen := make(map[string]struct{})

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parsed, err := url.Parse(line)
		if err != nil {
			continue
		}
		if !strings.EqualFold(parsed.Scheme, "file") {
			continue
		}

		path := parsed.Path
		if path == "" {
			continue
		}
		if unescaped, err := url.PathUnescape(path); err == nil {
			path = unescaped
		}

		// Handle Windows drive paths formatted as /C:/foo/bar.
		if len(path) >= 3 && path[0] == '/' && ((path[1] >= 'A' && path[1] <= 'Z') || (path[1] >= 'a' && path[1] <= 'z')) && path[2] == ':' {
			path = path[1:]
		}

		if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
			// UNC path on Windows or remote host share
			path = "//" + parsed.Host + path
		}

		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}

	return paths
}

// FormatURIList formats local file paths into an RFC 2483 text/uri-list payload.
func FormatURIList(paths []string) string {
	var lines []string
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		slashPath := filepath.ToSlash(p)
		if !strings.HasPrefix(slashPath, "/") {
			slashPath = "/" + slashPath
		}
		u := url.URL{
			Scheme: "file",
			Path:   slashPath,
		}
		lines = append(lines, u.String())
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

// buildFileEntry constructs a domain.FileEntry from a local filesystem path,
// enriching size and directory metadata with os.Stat when accessible.
func buildFileEntry(path string) domain.FileEntry {
	name := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(name))
	entry := domain.FileEntry{
		Path: path,
		Name: name,
		Ext:  ext,
	}

	if ext != "" {
		entry.MimeType = mime.TypeByExtension(ext)
	}

	if info, err := os.Stat(path); err == nil {
		entry.IsDir = info.IsDir()
		if !info.IsDir() {
			entry.Size = info.Size()
		}
		if entry.IsDir {
			entry.MimeType = "inode/directory"
		}
	}
	return entry
}

func appendUniqueContentType(types []domain.ContentType, ct domain.ContentType) []domain.ContentType {
	for _, existing := range types {
		if existing == ct {
			return types
		}
	}
	return append(types, ct)
}
