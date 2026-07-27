// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers/dupe"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestDuplicateSearchUsesIMDbAndParsesNexusLinks(t *testing.T) {
	t.Parallel()

	queryCh := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/torrents.php" {
			http.NotFound(w, r)
			return
		}
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "fixture-cookie" {
			http.Error(w, "missing cookie", http.StatusUnauthorized)
			return
		}
		queryCh <- r.URL.Query()
		_, _ = w.Write([]byte(`<table>
			<tr><td><a href="/details.php?id=41&amp;hit=1" title="Example.Release.2026.1080p.WEB-DL-GRP">Example</a></td><td>1.50 GiB</td></tr>
			<tr><td><a href="/Example-Release-2026-2160p-WEB-DL-GRP-torrent-42.html">Example Release</a></td><td>12 GB</td></tr>
			<tr><td><a href="/torrent-43-Example-Release-2026-720p-GRP.html">Short</a></td><td>900 MiB</td></tr>
		</table>`))
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	dbPath := filepath.Join(t.TempDir(), "upbrr.db")
	writeLegacyCookie(t, dbPath, parsed.Hostname(), "session", "fixture-cookie")
	deps := dupe.NewDependencies(trackerName, config.TrackerConfig{}, dbPath, server.Client(), api.NopLogger{})
	result := newDuplicateAdapterAt(deps, server.URL).Search(context.Background(), api.DuplicateSubject{
		Identity: api.ExternalIdentity{IMDBID: 1234567},
	})
	if result.Disposition() != dupe.DispositionResolved {
		t.Fatalf("search result = disposition %v code %q cause %v", result.Disposition(), result.Code(), result.Cause())
	}
	query := <-queryCh
	for key, want := range map[string]string{
		"search":      "tt1234567",
		"search_area": "4",
		"search_mode": "0",
		"incldead":    "0",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("query %s = %q, want %q", key, got, want)
		}
	}
	entries := result.Entries()
	if len(entries) != 3 {
		t.Fatalf("entries = %#v", entries)
	}
	if entries[0].ID != "41" || entries[0].Name != "Example.Release.2026.1080p.WEB-DL-GRP" || entries[0].SizeText != "1.50 GiB" {
		t.Errorf("standard entry = %#v", entries[0])
	}
	if entries[1].ID != "42" || entries[1].Name != "Example Release 2026 2160p WEB DL GRP" || entries[1].SizeBytes != 12_000_000_000 {
		t.Errorf("name-first entry = %#v", entries[1])
	}
	if entries[2].ID != "43" || !strings.HasSuffix(entries[2].Link, "/torrent-43-Example-Release-2026-720p-GRP.html") {
		t.Errorf("ID-first entry = %#v", entries[2])
	}
}

func TestDuplicateSearchUsesProjectedTitleFallback(t *testing.T) {
	t.Parallel()

	queryCh := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queryCh <- r.URL.Query()
		_, _ = w.Write([]byte(`<table class="torrents"></table>`))
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	dbPath := filepath.Join(t.TempDir(), "upbrr.db")
	writeLegacyCookie(t, dbPath, parsed.Hostname(), "session", "fixture-cookie")
	deps := dupe.NewDependencies(trackerName, config.TrackerConfig{}, dbPath, server.Client(), api.NopLogger{})
	result := newDuplicateAdapterAt(deps, server.URL).Search(context.Background(), api.DuplicateSubject{
		ReleaseName: "Fallback Name",
		Projection: &api.TrackerReleaseProjection{
			DuplicateCriteria: api.TrackerDuplicateCriteria{Name: "Reviewed Search Name"},
		},
	})
	if result.Disposition() != dupe.DispositionResolved {
		t.Fatalf("search result = %#v", result)
	}
	query := <-queryCh
	if query.Get("search") != "Reviewed Search Name" || query.Get("search_area") != "0" {
		t.Fatalf("query = %v", query)
	}
}

func TestDuplicateSearchDoesNotFollowLoginRedirect(t *testing.T) {
	t.Parallel()

	loginRequested := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/torrents.php":
			w.Header().Set("Location", "/login.php")
			w.WriteHeader(http.StatusFound)
		case "/login.php":
			loginRequested <- struct{}{}
			_, _ = w.Write([]byte(`<form action="takelogin.php"><input name="username"></form>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	result := duplicateSearchAgainstServer(t, server)
	if result.Disposition() != dupe.DispositionFailed || result.Code() != dupe.FailureAuthentication {
		t.Fatalf("login redirect result = disposition %v code %q", result.Disposition(), result.Code())
	}
	select {
	case <-loginRequested:
		t.Fatal("NETHD duplicate search followed the login redirect")
	default:
	}
}

func TestDuplicateSearchFailsClosedOnAuthAndLayoutResponses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		body     string
		wantCode string
	}{
		{
			name:     "login form",
			body:     `<html><form action="takelogin.php"><input name="username"><input name="password"></form></html>`,
			wantCode: dupe.FailureAuthentication,
		},
		{
			name:     "bare layout",
			body:     `<html><body>Example tracker notice</body></html>`,
			wantCode: dupe.FailureResponseParse,
		},
		{
			name:     "malformed torrent row",
			body:     `<table class="torrents"><tr><td><a href="/details.php?id=invalid">Example.Release.2026</a></td></tr></table>`,
			wantCode: dupe.FailureResponseParse,
		},
		{
			name:     "off-origin torrent row",
			body:     `<table class="torrents"><tr><td><a href="https://outside.example/details.php?id=123">Example.Release.2026</a></td></tr></table>`,
			wantCode: dupe.FailureResponseParse,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			result := duplicateSearchAgainstServer(t, server)
			if result.Disposition() != dupe.DispositionFailed || result.Code() != test.wantCode {
				t.Fatalf("result = disposition %v code %q cause %v", result.Disposition(), result.Code(), result.Cause())
			}
		})
	}
}

func TestDuplicateSearchAcceptsRecognizedEmptyResultTable(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><table class="torrents"><tr><td>No torrents found</td></tr></table></html>`))
	}))
	defer server.Close()
	result := duplicateSearchAgainstServer(t, server)
	if result.Disposition() != dupe.DispositionResolved || len(result.Entries()) != 0 {
		t.Fatalf("empty result = disposition %v code %q entries %#v", result.Disposition(), result.Code(), result.Entries())
	}
}

func TestParseDetailHref(t *testing.T) {
	t.Parallel()

	tests := []struct {
		href     string
		wantID   string
		wantSlug string
		wantURL  string
		wantErr  bool
	}{
		{
			href:    "details.php?id=123&uploaded=1",
			wantID:  "123",
			wantURL: defaultBaseURL + "/details.php?id=123",
		},
		{
			href:     "/Example-Release-1080p-torrent-125.html",
			wantID:   "125",
			wantSlug: "Example-Release-1080p",
			wantURL:  defaultBaseURL + "/Example-Release-1080p-torrent-125.html",
		},
		{
			href:     "/torrent-126-Example-Release-720p.html",
			wantID:   "126",
			wantSlug: "Example-Release-720p",
			wantURL:  defaultBaseURL + "/torrent-126-Example-Release-720p.html",
		},
		{href: "/details.php?id=abc", wantErr: true},
		{href: "/forums/torrent-rules.html", wantErr: true},
		{href: "https://outside.example/details.php?id=123", wantErr: true},
		{href: "https://user@nethd.org/details.php?id=123", wantErr: true},
	}
	for _, test := range tests {
		id, slug, detailURL, err := parseDetailHref(defaultBaseURL, test.href)
		if (err != nil) != test.wantErr || id != test.wantID || slug != test.wantSlug || detailURL != test.wantURL {
			t.Errorf("parseDetailHref(%q) = %q, %q, %q, %v", test.href, id, slug, detailURL, err)
		}
	}
}

func duplicateSearchAgainstServer(t *testing.T, server *httptest.Server) dupe.AdapterResult {
	t.Helper()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "upbrr.db")
	writeLegacyCookie(t, dbPath, parsed.Hostname(), "session", "fixture-cookie")
	deps := dupe.NewDependencies(trackerName, config.TrackerConfig{}, dbPath, server.Client(), api.NopLogger{})
	return newDuplicateAdapterAt(deps, server.URL).Search(context.Background(), api.DuplicateSubject{
		Identity: api.ExternalIdentity{IMDBID: 1234567},
	})
}
