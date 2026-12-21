package updater

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRepoOwner             = "wefantasy"
	DefaultRepoName              = "cliphub"
	DefaultLatestReleaseEndpoint = "https://api.github.com/repos/wefantasy/cliphub/releases/latest"
	DefaultLatestReleaseWebURL   = "https://github.com/wefantasy/cliphub/releases/latest"
	DefaultReleasesAtomURL       = "https://github.com/wefantasy/cliphub/releases.atom"
	DefaultReleasesPageURL       = "https://github.com/wefantasy/cliphub/releases"

	defaultTimeout    = 12 * time.Second
	atomEnrichTimeout = 6 * time.Second
	maxWebRedirects   = 4
	maxResponseBytes  = 1 << 20 // 1 MiB
)

// Config configures a GitHub Releases update Checker.
type Config struct {
	CurrentVersion  string
	Endpoint        string
	WebLatestURL    string
	AtomFeedURL     string
	ReleasesPageURL string
	HTTPClient      *http.Client
}

// Info describes the result of a release check.
type Info struct {
	CurrentVersion string
	LatestVersion  string
	HasUpdate      bool
	ReleaseName    string
	ReleaseURL     string
	ReleaseNotes   string
	PublishedAt    string
	CheckedAt      time.Time
}

// Checker queries GitHub Releases for newer stable versions of ClipHub.
type Checker struct {
	currentVersion  string
	endpoint        string
	webLatestURL    string
	atomFeedURL     string
	releasesPageURL string
	preferWeb       bool
	client          *http.Client

	apiMu     sync.Mutex
	apiETag   string
	apiCached *Info
}

// NewChecker creates a Checker with sensible defaults.
// When neither Endpoint nor WebLatestURL is specified, it prefers the non-API GitHub Releases
// web redirect (+ Atom feed enrichment) to avoid unauthenticated REST API rate limits (HTTP 403),
// falling back to the REST API only if the web check fails.
func NewChecker(cfg Config) *Checker {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	webLatestURL := strings.TrimSpace(cfg.WebLatestURL)
	atomFeedURL := strings.TrimSpace(cfg.AtomFeedURL)

	var preferWeb bool
	if endpoint == "" && webLatestURL == "" {
		webLatestURL = DefaultLatestReleaseWebURL
		if atomFeedURL == "" {
			atomFeedURL = DefaultReleasesAtomURL
		}
		endpoint = DefaultLatestReleaseEndpoint
		preferWeb = true
	} else {
		preferWeb = webLatestURL != "" && endpoint == ""
	}

	releasesURL := strings.TrimSpace(cfg.ReleasesPageURL)
	if releasesURL == "" {
		releasesURL = DefaultReleasesPageURL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	return &Checker{
		currentVersion:  NormalizeVersion(cfg.CurrentVersion),
		endpoint:        endpoint,
		webLatestURL:    webLatestURL,
		atomFeedURL:     atomFeedURL,
		releasesPageURL: releasesURL,
		preferWeb:       preferWeb,
		client:          client,
	}
}

func (c *Checker) userAgent() string {
	ver := c.currentVersion
	if ver == "" {
		ver = "dev"
	}
	return "ClipHub/" + ver
}

// Check queries the configured release source(s) and compares the latest stable release
// against CurrentVersion.
func (c *Checker) Check(ctx context.Context) (*Info, error) {
	if c.preferWeb {
		info, err := c.checkViaWeb(ctx)
		if err == nil {
			return info, nil
		}
		if c.endpoint != "" && ctx.Err() == nil {
			apiInfo, apiErr := c.checkViaAPI(ctx)
			if apiErr == nil {
				return apiInfo, nil
			}
			return nil, fmt.Errorf("%w (api fallback: %v)", err, apiErr)
		}
		return nil, err
	}

	info, err := c.checkViaAPI(ctx)
	if err == nil {
		return info, nil
	}
	if c.webLatestURL != "" && ctx.Err() == nil {
		webInfo, webErr := c.checkViaWeb(ctx)
		if webErr == nil {
			return webInfo, nil
		}
		return nil, fmt.Errorf("%w (web fallback: %v)", err, webErr)
	}
	return nil, err
}

func (c *Checker) checkViaWeb(ctx context.Context) (*Info, error) {
	client := *c.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	target := c.webLatestURL
	for hop := 0; hop < maxWebRedirects; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, fmt.Errorf("create web update request: %w", err)
		}
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		req.Header.Set("User-Agent", c.userAgent())

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request latest release page: %w", err)
		}
		status := resp.StatusCode
		loc := strings.TrimSpace(resp.Header.Get("Location"))
		reqURL := resp.Request.URL
		_ = resp.Body.Close()

		now := time.Now().UTC()
		cur := c.currentVersion

		if status == http.StatusNotFound {
			return &Info{
				CurrentVersion: cur,
				HasUpdate:      false,
				ReleaseURL:     c.releasesPageURL,
				CheckedAt:      now,
			}, nil
		}

		if status >= 300 && status < 400 {
			if loc == "" {
				return nil, fmt.Errorf("github releases redirect missing location (HTTP %d)", status)
			}
			locURL, err := reqURL.Parse(loc)
			if err != nil {
				return nil, fmt.Errorf("parse github releases redirect: %w", err)
			}
			if rawTag := extractReleaseTagFromURL(locURL); rawTag != "" {
				latest := NormalizeVersion(rawTag)
				if latest == "" {
					return nil, fmt.Errorf("release redirect missing valid tag")
				}
				info := &Info{
					CurrentVersion: cur,
					LatestVersion:  latest,
					HasUpdate:      IsNewer(cur, latest),
					ReleaseName:    rawTag,
					ReleaseURL:     c.sanitizeReleaseURL(locURL.String()),
					CheckedAt:      now,
				}
				if c.atomFeedURL != "" {
					c.enrichFromAtom(ctx, info, rawTag)
				}
				return info, nil
			}
			if strings.HasSuffix(strings.TrimRight(locURL.Path, "/"), "/releases") {
				return &Info{
					CurrentVersion: cur,
					HasUpdate:      false,
					ReleaseURL:     c.releasesPageURL,
					CheckedAt:      now,
				}, nil
			}
			target = locURL.String()
			continue
		}

		return nil, fmt.Errorf("unexpected response from github releases (HTTP %d)", status)
	}

	return nil, fmt.Errorf("too many redirects checking github releases")
}

func (c *Checker) enrichFromAtom(ctx context.Context, info *Info, rawTag string) {
	atomCtx, cancel := context.WithTimeout(ctx, atomEnrichTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(atomCtx, http.MethodGet, c.atomFeedURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("Accept", "application/atom+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("User-Agent", c.userAgent())

	resp, err := c.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return
	}

	var feed struct {
		Entries []struct {
			ID    string `xml:"id"`
			Title string `xml:"title"`
			Links []struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
			Updated string `xml:"updated"`
			Content string `xml:"content"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&feed); err != nil {
		return
	}

	for _, entry := range feed.Entries {
		matched := false
		for _, link := range entry.Links {
			u, err := url.Parse(strings.TrimSpace(link.Href))
			if err != nil {
				continue
			}
			if tag := extractReleaseTagFromURL(u); tag != "" && (tag == rawTag || NormalizeVersion(tag) == info.LatestVersion) {
				matched = true
				break
			}
		}
		if !matched && strings.HasSuffix(strings.TrimSpace(entry.ID), "/"+rawTag) {
			matched = true
		}
		if !matched {
			continue
		}

		if title := strings.TrimSpace(entry.Title); title != "" {
			info.ReleaseName = title
		}
		if updated := strings.TrimSpace(entry.Updated); updated != "" {
			info.PublishedAt = updated
		}
		if notes := htmlToPlainText(entry.Content); notes != "" {
			info.ReleaseNotes = notes
		}
		return
	}
}

func (c *Checker) checkViaAPI(ctx context.Context) (*Info, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create update request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", c.userAgent())

	c.apiMu.Lock()
	etag := c.apiETag
	cached := c.apiCached
	c.apiMu.Unlock()
	if etag != "" && cached != nil {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request latest release: %w", err)
	}
	defer resp.Body.Close()

	now := time.Now().UTC()
	cur := c.currentVersion

	if resp.StatusCode == http.StatusNotModified {
		if cached != nil {
			cp := *cached
			cp.CheckedAt = now
			return &cp, nil
		}
		return nil, fmt.Errorf("unexpected response from github api (HTTP %d)", resp.StatusCode)
	}

	if resp.StatusCode == http.StatusNotFound {
		return &Info{
			CurrentVersion: cur,
			HasUpdate:      false,
			ReleaseURL:     c.releasesPageURL,
			CheckedAt:      now,
		}, nil
	}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("github api rate limit exceeded (HTTP %d)", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected response from github api (HTTP %d)", resp.StatusCode)
	}

	var rel struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release response: %w", err)
	}

	if rel.Draft || rel.Prerelease {
		info := &Info{
			CurrentVersion: cur,
			HasUpdate:      false,
			ReleaseURL:     c.releasesPageURL,
			CheckedAt:      now,
		}
		c.storeAPICache(resp.Header.Get("ETag"), info)
		return info, nil
	}

	latest := NormalizeVersion(rel.TagName)
	if latest == "" {
		return nil, fmt.Errorf("release response missing tag_name")
	}

	releaseURL := c.sanitizeReleaseURL(rel.HTMLURL)

	info := &Info{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      IsNewer(cur, latest),
		ReleaseName:    strings.TrimSpace(rel.Name),
		ReleaseURL:     releaseURL,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		CheckedAt:      now,
	}
	c.storeAPICache(resp.Header.Get("ETag"), info)
	return info, nil
}

func (c *Checker) storeAPICache(rawETag string, info *Info) {
	etag := strings.TrimSpace(rawETag)
	if etag == "" || info == nil {
		return
	}
	cp := *info
	c.apiMu.Lock()
	c.apiETag = etag
	c.apiCached = &cp
	c.apiMu.Unlock()
}

func extractReleaseTagFromURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	const marker = "/releases/tag/"
	idx := strings.Index(u.Path, marker)
	if idx < 0 {
		return ""
	}
	rest := u.Path[idx+len(marker):]
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		rest = rest[:slash]
	}
	if decoded, err := url.PathUnescape(rest); err == nil {
		rest = decoded
	}
	return strings.TrimSpace(rest)
}

func htmlToPlainText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	var out strings.Builder
	skipTag := ""
	i := 0
	for i < len(raw) {
		lt := strings.IndexByte(raw[i:], '<')
		if lt < 0 {
			if skipTag == "" {
				out.WriteString(html.UnescapeString(raw[i:]))
			}
			break
		}
		if skipTag == "" && lt > 0 {
			out.WriteString(html.UnescapeString(raw[i : i+lt]))
		}
		tagStart := i + lt + 1
		inQuote := byte(0)
		tagEnd := -1
		for j := tagStart; j < len(raw); j++ {
			ch := raw[j]
			if inQuote != 0 {
				if ch == inQuote {
					inQuote = 0
				}
				continue
			}
			if ch == '"' || ch == '\'' {
				inQuote = ch
				continue
			}
			if ch == '>' {
				tagEnd = j
				break
			}
		}
		if tagEnd < 0 {
			if skipTag == "" {
				out.WriteString(html.UnescapeString(raw[i+lt:]))
			}
			break
		}

		token := strings.TrimSpace(raw[tagStart:tagEnd])
		i = tagEnd + 1
		if token == "" {
			continue
		}
		isClosing := strings.HasPrefix(token, "/")
		if isClosing {
			token = strings.TrimSpace(token[1:])
		}
		nameEnd := len(token)
		for k := 0; k < len(token); k++ {
			ch := token[k]
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '/' {
				nameEnd = k
				break
			}
		}
		name := strings.ToLower(token[:nameEnd])

		if skipTag != "" {
			if isClosing && name == skipTag {
				skipTag = ""
			}
			continue
		}
		if !isClosing && (name == "script" || name == "style") {
			skipTag = name
			continue
		}

		switch {
		case name == "br":
			out.WriteByte('\n')
		case !isClosing && name == "li":
			out.WriteString("- ")
		case isClosing && (name == "p" || name == "div" || name == "li" || name == "pre" || name == "tr" || name == "blockquote" || (len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6')):
			out.WriteByte('\n')
		}
	}

	normalized := strings.ReplaceAll(out.String(), "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	rawLines := strings.Split(normalized, "\n")
	var result strings.Builder
	emptyRun := 0
	for idx, line := range rawLines {
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "" {
			emptyRun++
			if emptyRun > 1 {
				continue
			}
		} else {
			emptyRun = 0
		}
		if idx > 0 {
			result.WriteByte('\n')
		}
		result.WriteString(trimmed)
	}
	return strings.TrimSpace(result.String())
}

func (c *Checker) sanitizeReleaseURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return c.releasesPageURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return c.releasesPageURL
	}
	if (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		return trimmed
	}
	return c.releasesPageURL
}
