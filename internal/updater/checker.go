package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultRepoOwner             = "wefantasy"
	DefaultRepoName              = "cliphub"
	DefaultLatestReleaseEndpoint = "https://api.github.com/repos/wefantasy/cliphub/releases/latest"
	DefaultReleasesPageURL       = "https://github.com/wefantasy/cliphub/releases"

	defaultTimeout   = 12 * time.Second
	maxResponseBytes = 1 << 20 // 1 MiB
)

// Config configures a GitHub Releases update Checker.
type Config struct {
	CurrentVersion  string
	Endpoint        string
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
	releasesPageURL string
	client          *http.Client
}

// NewChecker creates a Checker with sensible defaults.
func NewChecker(cfg Config) *Checker {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = DefaultLatestReleaseEndpoint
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
		releasesPageURL: releasesURL,
		client:          client,
	}
}

// Check queries the configured release endpoint and compares the latest stable release
// against CurrentVersion.
func (c *Checker) Check(ctx context.Context) (*Info, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create update request: %w", err)
	}

	userAgentVer := c.currentVersion
	if userAgentVer == "" {
		userAgentVer = "dev"
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "ClipHub/"+userAgentVer)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request latest release: %w", err)
	}
	defer resp.Body.Close()

	now := time.Now().UTC()
	cur := c.currentVersion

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
		return &Info{
			CurrentVersion: cur,
			HasUpdate:      false,
			ReleaseURL:     c.releasesPageURL,
			CheckedAt:      now,
		}, nil
	}

	latest := NormalizeVersion(rel.TagName)
	if latest == "" {
		return nil, fmt.Errorf("release response missing tag_name")
	}

	releaseURL := c.sanitizeReleaseURL(rel.HTMLURL)

	return &Info{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      IsNewer(cur, latest),
		ReleaseName:    strings.TrimSpace(rel.Name),
		ReleaseURL:     releaseURL,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		CheckedAt:      now,
	}, nil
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
