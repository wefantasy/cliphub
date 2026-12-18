package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeVersion(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"v0.0.1", "0.0.1"},
		{"V1.2.3", "1.2.3"},
		{" 0.0.1-dev ", "0.0.1-dev"},
		{"vv0.1.0", "v0.1.0"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := NormalizeVersion(tc.in); got != tc.want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCompareVersionsAndIsNewer(t *testing.T) {
	tests := []struct {
		current   string
		latest    string
		wantNewer bool
		wantCmp   int
		wantOK    bool
	}{
		{"0.0.1-dev", "v0.0.1", true, 1, true},
		{"0.0.1", "v0.0.1", false, 0, true},
		{"0.0.1", "v0.0.2", true, 1, true},
		{"0.1.0", "v0.10.0", true, 1, true},
		{"1.0.0", "v0.9.9", false, -1, true},
		{"0.2.0-rc.1", "v0.2.0-rc.2", true, 1, true},
		{"0.2.0-rc.2", "v0.2.0-rc.10", true, 1, true},
		{"0.2.0-rc.1", "v0.2.0", true, 1, true},
		{"0.2.0", "v0.2.0-rc.1", false, -1, true},
		{"0.1.0+abc", "v0.1.0", false, 0, true},
		{"1.2", "v1.2.1", true, 1, true},
		{"", "v0.1.0", false, 0, false},
		{"0.1.0", "", false, 0, false},
		{"invalid", "v0.1.0", false, 0, false},
		{"0.1.0", "not-a-version", false, 0, false},
	}

	for _, tc := range tests {
		cmp, ok := CompareVersions(tc.latest, tc.current)
		if ok != tc.wantOK || cmp != tc.wantCmp {
			t.Errorf("CompareVersions(%q, %q) = (%d, %v), want (%d, %v)",
				tc.latest, tc.current, cmp, ok, tc.wantCmp, tc.wantOK)
		}
		if got := IsNewer(tc.current, tc.latest); got != tc.wantNewer {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.wantNewer)
		}
	}
}

func TestCheckerCheck_NewerRelease(t *testing.T) {
	var gotAccept, gotUA, gotAPIVer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		gotUA = r.Header.Get("User-Agent")
		gotAPIVer = r.Header.Get("X-GitHub-Api-Version")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"name": "ClipHub v0.2.0",
			"body": "## Changes\n- Added update checker",
			"html_url": "https://github.com/wefantasy/cliphub/releases/tag/v0.2.0",
			"published_at": "2026-12-01T10:00:00Z",
			"draft": false,
			"prerelease": false
		}`))
	}))
	defer srv.Close()

	c := NewChecker(Config{
		CurrentVersion: "v0.1.0",
		Endpoint:       srv.URL,
	})
	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if gotAccept != "application/vnd.github+json" {
		t.Errorf("Accept = %q", gotAccept)
	}
	if gotUA != "ClipHub/0.1.0" {
		t.Errorf("User-Agent = %q", gotUA)
	}
	if gotAPIVer != "2022-11-28" {
		t.Errorf("X-GitHub-Api-Version = %q", gotAPIVer)
	}
	if !info.HasUpdate {
		t.Fatalf("expected HasUpdate = true")
	}
	if info.CurrentVersion != "0.1.0" || info.LatestVersion != "0.2.0" {
		t.Errorf("versions mismatch: current=%q latest=%q", info.CurrentVersion, info.LatestVersion)
	}
	if info.ReleaseName != "ClipHub v0.2.0" {
		t.Errorf("ReleaseName = %q", info.ReleaseName)
	}
	if info.ReleaseNotes != "## Changes\n- Added update checker" {
		t.Errorf("ReleaseNotes = %q", info.ReleaseNotes)
	}
	if info.PublishedAt != "2026-12-01T10:00:00Z" {
		t.Errorf("PublishedAt = %q", info.PublishedAt)
	}
	if info.ReleaseURL != "https://github.com/wefantasy/cliphub/releases/tag/v0.2.0" {
		t.Errorf("ReleaseURL = %q", info.ReleaseURL)
	}
	if info.CheckedAt.IsZero() {
		t.Errorf("expected CheckedAt to be set")
	}
}

func TestCheckerCheck_SameAndOlderRelease(t *testing.T) {
	for _, current := range []string{"0.2.0", "0.3.0"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/wefantasy/cliphub/releases/tag/v0.2.0"}`))
		}))
		c := NewChecker(Config{CurrentVersion: current, Endpoint: srv.URL})
		info, err := c.Check(context.Background())
		srv.Close()
		if err != nil {
			t.Fatalf("current=%s Check failed: %v", current, err)
		}
		if info.HasUpdate {
			t.Errorf("current=%s expected HasUpdate=false, got true", current)
		}
	}
}

func TestCheckerCheck_DraftAndPrerelease(t *testing.T) {
	for _, body := range []string{
		`{"tag_name":"v9.9.9","draft":true,"prerelease":false}`,
		`{"tag_name":"v9.9.9-rc.1","draft":false,"prerelease":true}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		c := NewChecker(Config{CurrentVersion: "0.1.0", Endpoint: srv.URL})
		info, err := c.Check(context.Background())
		srv.Close()
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if info.HasUpdate {
			t.Errorf("body=%s expected HasUpdate=false", body)
		}
		if info.ReleaseURL != DefaultReleasesPageURL {
			t.Errorf("ReleaseURL = %q, want %q", info.ReleaseURL, DefaultReleasesPageURL)
		}
	}
}

func TestCheckerCheck_HTTPStatusesAndErrors(t *testing.T) {
	t.Run("404 not found", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		c := NewChecker(Config{CurrentVersion: "0.1.0", Endpoint: srv.URL})
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("expected nil error on 404, got %v", err)
		}
		if info.HasUpdate || info.ReleaseURL != DefaultReleasesPageURL {
			t.Errorf("unexpected info on 404: %+v", info)
		}
	})

	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		c := NewChecker(Config{CurrentVersion: "0.1.0", Endpoint: srv.URL})
		_, err := c.Check(context.Background())
		srv.Close()
		if err == nil {
			t.Errorf("expected error for HTTP %d", status)
		}
	}

	t.Run("invalid JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{bad json`))
		}))
		defer srv.Close()

		c := NewChecker(Config{CurrentVersion: "0.1.0", Endpoint: srv.URL})
		if _, err := c.Check(context.Background()); err == nil {
			t.Fatalf("expected error on invalid JSON")
		}
	})

	t.Run("unsafe html_url falls back to releases page", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"javascript:alert(1)"}`))
		}))
		defer srv.Close()

		c := NewChecker(Config{CurrentVersion: "0.1.0", Endpoint: srv.URL})
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if info.ReleaseURL != DefaultReleasesPageURL {
			t.Errorf("ReleaseURL = %q, want %q", info.ReleaseURL, DefaultReleasesPageURL)
		}
	})
}
