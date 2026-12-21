package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestCheckerCheck_WebRedirectWithAtomEnrichment(t *testing.T) {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/wefantasy/cliphub/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/wefantasy/cliphub/releases/tag/v0.2.0", http.StatusFound)
	})
	mux.HandleFunc("/wefantasy/cliphub/releases.atom", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:github.com,2008:Repository/1/v0.2.0</id>
    <updated>2026-12-21T02:45:10Z</updated>
    <link rel="alternate" type="text/html" href="` + srv.URL + `/wefantasy/cliphub/releases/tag/v0.2.0"/>
    <title>ClipHub v0.2.0</title>
    <content type="html">&lt;p&gt;Changes &amp;amp; fixes:&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Fix 403&lt;/li&gt;&lt;li&gt;Add pkg&lt;/li&gt;&lt;/ul&gt;&lt;script&gt;bad()&lt;/script&gt;</content>
  </entry>
</feed>`))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	c := NewChecker(Config{
		CurrentVersion: "0.0.2",
		WebLatestURL:   srv.URL + "/wefantasy/cliphub/releases/latest",
		AtomFeedURL:    srv.URL + "/wefantasy/cliphub/releases.atom",
	})
	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected version result: %+v", info)
	}
	if info.ReleaseName != "ClipHub v0.2.0" {
		t.Errorf("ReleaseName = %q, want %q", info.ReleaseName, "ClipHub v0.2.0")
	}
	if info.PublishedAt != "2026-12-21T02:45:10Z" {
		t.Errorf("PublishedAt = %q", info.PublishedAt)
	}
	if info.ReleaseURL != srv.URL+"/wefantasy/cliphub/releases/tag/v0.2.0" {
		t.Errorf("ReleaseURL = %q", info.ReleaseURL)
	}
	if !strings.Contains(info.ReleaseNotes, "Changes & fixes:") || !strings.Contains(info.ReleaseNotes, "- Fix 403") || strings.Contains(info.ReleaseNotes, "bad()") {
		t.Errorf("unexpected ReleaseNotes: %q", info.ReleaseNotes)
	}
}

func TestCheckerCheck_WebRedirectAtomFailureStillSucceeds(t *testing.T) {
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/releases/tag/v0.3.0", http.StatusFound)
	})
	mux.HandleFunc("/releases.atom", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	c := NewChecker(Config{
		CurrentVersion: "0.0.2",
		WebLatestURL:   srv.URL + "/releases/latest",
		AtomFeedURL:    srv.URL + "/releases.atom",
	})
	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("expected nil error when atom fails, got %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "0.3.0" || info.ReleaseName != "v0.3.0" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestCheckerCheck_WebNoReleasesAnd404(t *testing.T) {
	t.Run("redirect to /releases", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/wefantasy/cliphub/releases", http.StatusFound)
		}))
		defer srv.Close()

		c := NewChecker(Config{
			CurrentVersion: "0.0.2",
			WebLatestURL:   srv.URL + "/wefantasy/cliphub/releases/latest",
		})
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if info.HasUpdate || info.ReleaseURL != DefaultReleasesPageURL {
			t.Errorf("unexpected info: %+v", info)
		}
	})

	t.Run("404", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		c := NewChecker(Config{
			CurrentVersion: "0.0.2",
			WebLatestURL:   srv.URL + "/releases/latest",
		})
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if info.HasUpdate || info.ReleaseURL != DefaultReleasesPageURL {
			t.Errorf("unexpected info: %+v", info)
		}
	})
}

func TestCheckerCheck_WebRelativeAndMultiHopRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/step2")
		w.WriteHeader(http.StatusMovedPermanently)
	})
	mux.HandleFunc("/step2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/wefantasy/cliphub/releases/tag/v1.0.0")
		w.WriteHeader(http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewChecker(Config{
		CurrentVersion: "0.0.2",
		WebLatestURL:   srv.URL + "/latest",
	})
	info, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !info.HasUpdate || info.LatestVersion != "1.0.0" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if info.ReleaseURL != srv.URL+"/wefantasy/cliphub/releases/tag/v1.0.0" {
		t.Errorf("ReleaseURL = %q", info.ReleaseURL)
	}
}

func TestCheckerCheck_Fallbacks(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/wefantasy/cliphub/releases/tag/v0.5.0")
			w.WriteHeader(http.StatusFound)
		}))
		c := NewChecker(Config{
			CurrentVersion: "0.0.2",
			Endpoint:       apiSrv.URL,
			WebLatestURL:   webSrv.URL + "/latest",
		})
		info, err := c.Check(context.Background())
		apiSrv.Close()
		webSrv.Close()
		if err != nil {
			t.Fatalf("API %d should fall back to web, got error: %v", status, err)
		}
		if !info.HasUpdate || info.LatestVersion != "0.5.0" {
			t.Fatalf("API %d fallback info = %+v", status, info)
		}
	}

	t.Run("web 500 falls back to API", func(t *testing.T) {
		webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v0.6.0","html_url":"https://github.com/wefantasy/cliphub/releases/tag/v0.6.0"}`))
		}))
		defer webSrv.Close()
		defer apiSrv.Close()

		c := NewChecker(Config{
			CurrentVersion: "0.0.2",
			Endpoint:       apiSrv.URL,
			WebLatestURL:   webSrv.URL + "/latest",
		})
		// Force preferWeb to exercise the web->API fallback path directly.
		c.preferWeb = true
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("web 500 should fall back to API, got error: %v", err)
		}
		if !info.HasUpdate || info.LatestVersion != "0.6.0" {
			t.Fatalf("web fallback info = %+v", info)
		}
	})
}

func TestCheckerCheck_APIETag304UsesCache(t *testing.T) {
	var hits int
	var gotIfNoneMatch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 {
			w.Header().Set("ETag", `"rel-v0.4.0"`)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v0.4.0","name":"ClipHub v0.4.0","html_url":"https://github.com/wefantasy/cliphub/releases/tag/v0.4.0"}`))
			return
		}
		gotIfNoneMatch = r.Header.Get("If-None-Match")
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()

	c := NewChecker(Config{
		CurrentVersion: "0.0.2",
		Endpoint:       srv.URL,
	})
	first, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("first Check failed: %v", err)
	}
	second, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("second Check failed: %v", err)
	}
	if gotIfNoneMatch != `"rel-v0.4.0"` {
		t.Errorf("If-None-Match = %q, want %q", gotIfNoneMatch, `"rel-v0.4.0"`)
	}
	if !second.HasUpdate || second.LatestVersion != "0.4.0" || second.ReleaseName != "ClipHub v0.4.0" {
		t.Fatalf("unexpected cached info: %+v", second)
	}
	if second.CheckedAt.Before(first.CheckedAt) {
		t.Errorf("expected refreshed CheckedAt: first=%v second=%v", first.CheckedAt, second.CheckedAt)
	}
}
