// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	mkbrr "github.com/autobrr/mkbrr/torrent"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestParseUploadResultAcceptsStandardAndSEOURLs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		location string
		wantID   string
	}{
		{location: "/details.php?id=123&uploaded=1", wantID: "123"},
		{location: "/example-release-torrent-456.html", wantID: "456"},
		{location: "/torrent-789-example-release.html", wantID: "789"},
	}
	for _, test := range tests {
		id, detailURL, err := parseUploadResult(defaultBaseURL, test.location)
		if err != nil {
			t.Fatalf("parseUploadResult(%q): %v", test.location, err)
		}
		if id != test.wantID || strings.Contains(detailURL, "uploaded=") {
			t.Errorf("result = id %q URL %q", id, detailURL)
		}
	}
	if _, _, err := parseUploadResult(defaultBaseURL, "https://outside.example/details.php?id=123"); err == nil {
		t.Fatal("expected cross-origin redirect rejection")
	}
	if _, _, err := parseUploadResult(defaultBaseURL, "https://user@nethd.org/details.php?id=123"); err == nil {
		t.Fatal("expected redirect user-info rejection")
	}
	_, detailURL, err := parseUploadResult(defaultBaseURL, "/details.php?id=123&uploaded=1&passkey=secret#private")
	if err != nil {
		t.Fatalf("parse sensitive redirect: %v", err)
	}
	if detailURL != defaultBaseURL+"/details.php?id=123" {
		t.Fatalf("canonical detail URL = %q", detailURL)
	}
}

func TestUploadPostsPreparedMultipartAndRetainsSubmittedTorrent(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "upbrr.db")
	mediaPath := filepath.Join(tmp, "Example.Release.2026.mkv")
	baseTorrentPath := filepath.Join(tmp, "base.torrent")
	preparedTorrentPath := filepath.Join(tmp, "[nethd].example.torrent")
	createTestTorrent(t, mediaPath, baseTorrentPath)

	var (
		mu               sync.Mutex
		uploadedTorrent  []byte
		uploadFields     map[string]string
		fileContentType  string
		downloadRequests int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "fixture-cookie" {
			http.Error(w, "missing session", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case uploadFormPath:
			fields, torrentBytes, contentType, err := readUploadRequest(r)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			uploadFields = fields
			uploadedTorrent = torrentBytes
			fileContentType = contentType
			mu.Unlock()
			w.Header().Set("Location", "/details.php?id=123&uploaded=1")
			w.WriteHeader(http.StatusFound)
		case "/download.php":
			mu.Lock()
			downloadRequests++
			mu.Unlock()
			http.Error(w, "unexpected download", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	writeLegacyCookie(t, dbPath, parsed.Hostname())
	announceURL := server.URL + "/announce.php?passkey=fixture-passkey"
	if err := trackers.WritePersonalizedTorrent(baseTorrentPath, preparedTorrentPath, announceURL, "", sourceFlag); err != nil {
		t.Fatalf("prepare tracker torrent: %v", err)
	}

	meta := api.UploadSubject{
		SourcePath:  mediaPath,
		TorrentPath: preparedTorrentPath,
		ReleaseName: "Example.Release.2026.1080p-GRP",
		Type:        "WEBDL",
		Release:     api.ReleaseInfo{Year: 2026, Resolution: "1080p"},
		Identity: api.ExternalIdentity{
			Category: api.CanonicalCategoryMovie,
			IMDBID:   1234567,
		},
	}
	profile := Profile()
	profile.BaseURL = server.URL
	profile.PrepareUpload = func(ctx context.Context, req trackers.PreparationInput) (trackers.PreparedOperation, error) {
		return prepareUploadAt(ctx, req, server.URL, server.Client())
	}
	definition := standalone.MustNew(profile)
	input := preparationInput(meta, meta.ReleaseName)
	input.Intent = trackers.PreparationIntentUpload
	input.TrackerConfig = config.TrackerConfig{AnnounceURL: announceURL}
	input.Runtime = trackers.PreparationRuntime{DBPath: dbPath}
	input.Logger = api.NopLogger{}
	plan, failure := definition.Prepare(context.Background(), input)
	if failure != nil {
		t.Fatalf("prepare upload: %v", failure)
	}
	if err := os.WriteFile(preparedTorrentPath, []byte("replaced after preparation"), 0o600); err != nil {
		t.Fatalf("replace prepared torrent after preparation: %v", err)
	}
	summary, err := plan.Submit(context.Background())
	if err != nil {
		t.Fatalf("submit upload: %v", err)
	}
	if summary.Uploaded != 1 || len(summary.UploadedTorrents) != 1 {
		t.Fatalf("upload summary = %#v", summary)
	}
	artifact := summary.UploadedTorrents[0]
	if artifact.TorrentID != "123" || artifact.TorrentPath == preparedTorrentPath || artifact.TorrentURL != server.URL+"/details.php?id=123" {
		t.Fatalf("uploaded artifact = %#v", artifact)
	}
	if err := plan.Release(); err != nil {
		t.Fatalf("release plan: %v", err)
	}

	mu.Lock()
	fields := uploadFields
	payload := append([]byte(nil), uploadedTorrent...)
	partType := fileContentType
	downloadCount := downloadRequests
	mu.Unlock()
	if fields["name"] != meta.ReleaseName || fields["type"] != "401" || fields["source"] != "410" || fields["standard"] != "415" {
		t.Fatalf("upload fields = %#v", fields)
	}
	if downloadCount != 0 {
		t.Fatalf("unexpected download requests = %d", downloadCount)
	}
	localPayload, err := os.ReadFile(artifact.TorrentPath)
	if err != nil {
		t.Fatalf("read local artifact: %v", err)
	}
	if !bytes.Equal(localPayload, payload) {
		t.Fatal("submitted torrent differs from retained local artifact")
	}
	if bytes.Equal(localPayload, []byte("replaced after preparation")) {
		t.Fatal("submitted artifact used torrent bytes replaced after preparation")
	}
	if partType != "application/x-bittorrent" {
		t.Fatalf("multipart torrent content type = %q, want application/x-bittorrent", partType)
	}
}

func TestDryRunReportsInvalidAnnounceWithoutSubmission(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "upbrr.db")
	mediaPath := filepath.Join(tmp, "Example.Release.2026.mkv")
	torrentPath := filepath.Join(tmp, "prepared.torrent")
	createTestTorrent(t, mediaPath, torrentPath)
	writeLegacyCookie(t, dbPath, "nethd.org")
	meta := api.UploadSubject{
		SourcePath:  mediaPath,
		TorrentPath: torrentPath,
		ReleaseName: "Example.Release.2026-GRP",
	}
	input := preparationInput(meta, meta.ReleaseName)
	input.Intent = trackers.PreparationIntentDryRun
	input.Runtime = trackers.PreparationRuntime{DBPath: dbPath}
	input.TrackerConfig = config.TrackerConfig{AnnounceURL: "https://nethd.org/announce.php"}
	plan, failure := New().Prepare(context.Background(), input)
	if failure != nil {
		t.Fatalf("prepare dry run: %v", failure)
	}
	if preview := plan.DryRun(); preview.Status != "blocked" || preview.Message != announceQueryValueMessage {
		t.Fatalf("dry-run preview = %#v", preview)
	}
	if _, err := plan.Submit(context.Background()); !errors.Is(err, trackers.ErrPlanNotSubmittable) {
		t.Fatalf("dry-run submit error = %v", err)
	}
}

func createTestTorrent(t *testing.T, sourcePath string, torrentPath string) {
	t.Helper()
	if err := os.WriteFile(sourcePath, []byte("test media data"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := mkbrr.Create(mkbrr.CreateOptions{
		Path:       sourcePath,
		OutputPath: torrentPath,
		IsPrivate:  true,
	}); err != nil {
		t.Fatalf("create torrent: %v", err)
	}
}

func readUploadRequest(request *http.Request) (map[string]string, []byte, string, error) {
	reader, err := request.MultipartReader()
	if err != nil {
		return nil, nil, "", fmt.Errorf("read upload multipart body: %w", err)
	}
	fields := map[string]string{}
	var torrentBytes []byte
	contentType := ""
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, "", fmt.Errorf("read next upload multipart part: %w", err)
		}
		payload, err := io.ReadAll(part)
		if err != nil {
			return nil, nil, "", fmt.Errorf("read upload multipart part: %w", err)
		}
		if part.FileName() != "" {
			if part.FormName() == "file" {
				torrentBytes = payload
				contentType = part.Header.Get("Content-Type")
			}
			continue
		}
		fields[part.FormName()] = string(payload)
	}
	if len(torrentBytes) == 0 {
		return nil, nil, "", io.ErrUnexpectedEOF
	}
	return fields, torrentBytes, contentType, nil
}
