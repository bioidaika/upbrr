// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
)

func TestAnnounceURLBlocker(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "missing", want: announceMissingMessage},
		{
			name:  "relative",
			value: "/announce.php?passkey=fixture",
			want:  announceInvalidMessage,
		},
		{
			name:  "unsupported scheme",
			value: "ftp://nethd.org/announce.php?passkey=fixture",
			want:  announceInvalidMessage,
		},
		{
			name:  "userinfo",
			value: "https://user@nethd.org/announce.php?passkey=fixture",
			want:  announceInvalidMessage,
		},
		{
			name:  "missing passkey",
			value: "https://nethd.org/announce.php",
			want:  announcePasskeyMessage,
		},
		{
			name:  "blank passkey",
			value: "https://nethd.org/announce.php?passkey=%20",
			want:  announcePasskeyMessage,
		},
		{
			name:  "placeholder",
			value: "https://nethd.org/announce.php?passkey=%3CPASSKEY%3E",
			want:  announcePlaceholderMessage,
		},
		{
			name:  "named placeholder",
			value: "https://nethd.org/announce.php?passkey=your_passkey",
			want:  announcePlaceholderMessage,
		},
		{
			name:  "duplicate blank",
			value: "https://nethd.org/announce.php?passkey=fixture&PASSKEY=",
			want:  announcePasskeyMessage,
		},
		{name: "valid", value: "https://nethd.org/announce.php?PassKey=fixture"},
		{name: "valid HTTP", value: "http://nethd.org/announce.php?passkey=fixture"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := announceURLBlocker(test.value); got != test.want {
				t.Fatalf("announceURLBlocker() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestResolveAuthSessionRejectsAnnounceBeforeRemoteRequest(t *testing.T) {
	t.Parallel()

	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requested = true
		_, _ = w.Write([]byte(`<a href="/logout.php">Logout</a>`))
	}))
	defer server.Close()

	err := resolveAuthSessionAt(context.Background(), config.TrackerConfig{}, filepath.Join(t.TempDir(), "upbrr.db"), server.URL, server.Client())
	var resolution *trackers.AuthResolutionError
	if !errors.As(err, &resolution) || !resolution.AuthRequired || resolution.Reason != announceMissingMessage {
		t.Fatalf("auth resolution error = %#v, %v", resolution, err)
	}
	if requested {
		t.Fatal("invalid announce URL must fail before a remote request")
	}
}

func TestValidateAuthCookiesClassifiesRemoteResponses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		status        int
		location      string
		body          string
		wantInvalid   bool
		wantTransient bool
		wantValid     bool
	}{
		{
			name:      "logged in",
			status:    http.StatusOK,
			body:      `<a href="/logout.php">Logout</a>`,
			wantValid: true,
		},
		{
			name:        "login redirect",
			status:      http.StatusFound,
			location:    "/login.php",
			wantInvalid: true,
		},
		{
			name:        "login form",
			status:      http.StatusOK,
			body:        `<form action="takelogin.php"><input name="username"></form>`,
			wantInvalid: true,
		},
		{
			name:        "unauthorized",
			status:      http.StatusUnauthorized,
			body:        `unauthorized`,
			wantInvalid: true,
		},
		{
			name:          "forbidden without login evidence",
			status:        http.StatusForbidden,
			body:          `request blocked by edge policy`,
			wantTransient: true,
		},
		{
			name:        "forbidden login form",
			status:      http.StatusForbidden,
			body:        `<form action="takelogin.php"><input name="password"></form>`,
			wantInvalid: true,
		},
		{
			name:        "forbidden login location",
			status:      http.StatusForbidden,
			location:    "/login.php",
			body:        `forbidden`,
			wantInvalid: true,
		},
		{
			name:          "missing marker",
			status:        http.StatusOK,
			body:          `maintenance notice`,
			wantTransient: true,
		},
		{
			name:          "server failure with login marker",
			status:        http.StatusServiceUnavailable,
			body:          `<input name="username">`,
			wantTransient: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if test.location != "" {
					w.Header().Set("Location", test.location)
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			err := validateAuthCookies(context.Background(), server.URL, []*http.Cookie{{Name: "session", Value: "fixture"}}, server.Client())
			if test.wantValid {
				if err != nil {
					t.Fatalf("validate auth cookies: %v", err)
				}
				return
			}
			var resolution *trackers.AuthResolutionError
			if !errors.As(err, &resolution) {
				t.Fatalf("expected AuthResolutionError, got %v", err)
			}
			if resolution.ConfirmedInvalid != test.wantInvalid || resolution.Transient != test.wantTransient {
				t.Fatalf("classification = %#v", resolution)
			}
		})
	}
}

func TestLoadCookiesSupportsLegacyNetscapeFile(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "upbrr.db")
	writeLegacyCookie(t, dbPath, parsed.Hostname(), "session", "fixture-cookie")
	values, err := loadCookies(context.Background(), dbPath, server.URL)
	if err != nil {
		t.Fatalf("load cookies: %v", err)
	}
	if len(values) != 1 || values[0].Name != "session" || values[0].Value != "fixture-cookie" {
		t.Fatalf("loaded cookies = %#v", values)
	}
}

func writeLegacyCookie(t *testing.T, dbPath string, domain string, name string, value string) {
	t.Helper()
	cookieDir := filepath.Join(filepath.Dir(dbPath), "cookies")
	if err := os.MkdirAll(cookieDir, 0o700); err != nil {
		t.Fatalf("create cookie dir: %v", err)
	}
	payload := "# Netscape HTTP Cookie File\n" + domain + "\tFALSE\t/\tFALSE\t0\t" + name + "\t" + value + "\n"
	if err := os.WriteFile(filepath.Join(cookieDir, trackerName+".txt"), []byte(payload), 0o600); err != nil {
		t.Fatalf("write cookie file: %v", err)
	}
}
