// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package metadata

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyTagOverrides(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "tags.json")
	data := []byte(`{"SubsPlease":{"type":"WEBDL","source":"WEB","in_name":"SubsPlease","personalrelease":"true"},"Pasta":{"type":"WEBRIP"}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write tags json: %v", err)
	}

	t.Run("in-name override", func(t *testing.T) {
		t.Parallel()
		tag, override, err := ApplyTagOverrides("/media/SubsPlease.Show.mkv", "", path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tag != "-SubsPlease" {
			t.Fatalf("expected tag -SubsPlease, got %q", tag)
		}
		if override == nil || override.Type != "WEBDL" || override.Source != "WEB" || !override.PersonalRelease {
			t.Fatalf("unexpected override: %+v", override)
		}
	})

	t.Run("explicit tag override", func(t *testing.T) {
		t.Parallel()
		tag, override, err := ApplyTagOverrides("/media/Pasta.Show.mkv", "-Pasta", path)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tag != "-Pasta" {
			t.Fatalf("expected tag -Pasta, got %q", tag)
		}
		if override == nil || override.Type != "WEBRIP" {
			t.Fatalf("unexpected override: %+v", override)
		}
	})
}

func TestEnsureDefaultTagOverridesCreatesBundledDefaults(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "nested", "db.sqlite")
	tagsPath, err := EnsureDefaultTagOverrides(dbPath)
	if err != nil {
		t.Fatalf("ensure default tag overrides: %v", err)
	}
	expectedPath := filepath.Join(filepath.Dir(dbPath), "tags.json")
	if tagsPath != expectedPath {
		t.Fatalf("tag overrides path got %q want %q", tagsPath, expectedPath)
	}

	data, err := os.ReadFile(tagsPath)
	if err != nil {
		t.Fatalf("read default tag overrides: %v", err)
	}
	entries := map[string]tagOverrideEntry{}
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("unmarshal default tag overrides: %v", err)
	}
	if len(entries) != 6 {
		t.Fatalf("default tag override count got %d want 6", len(entries))
	}
	expected := map[string]tagOverrideEntry{
		"SubsPlease":   {Type: "WEBDL", Source: "WEB"},
		"Pasta":        {Type: "WEBRIP"},
		"Sootery":      {Type: "WEBRIP"},
		"YameteTomete": {Type: "WEBRIP"},
		"Golumpa":      {Type: "WEBDL"},
		"NanDesuKa":    {InName: "NanDesuKa"},
	}
	for key, want := range expected {
		got, ok := entries[key]
		if !ok {
			t.Fatalf("default tag override %q is missing", key)
		}
		if got != want {
			t.Fatalf("default tag override %q got %+v want %+v", key, got, want)
		}
	}

	tag, override, err := ApplyTagOverrides("[SubsPlease] Example Show - 01.mkv", "-SubsPlease", tagsPath)
	if err != nil {
		t.Fatalf("apply bundled SubsPlease override: %v", err)
	}
	if tag != "-SubsPlease" || override == nil || override.Type != "WEBDL" || override.Source != "WEB" {
		t.Fatalf("unexpected bundled SubsPlease override: tag=%q override=%+v", tag, override)
	}
}

func TestEnsureDefaultTagOverridesPreservesExistingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	tagsPath := filepath.Join(dir, "tags.json")
	legacyPath := filepath.Join(dir, "data", "tags.json")
	existing := []byte(`{"Custom":{"type":"REMUX"}}`)
	if err := os.WriteFile(tagsPath, existing, 0o600); err != nil {
		t.Fatalf("write existing tag overrides: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatalf("mkdir legacy tag overrides: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"Legacy":{"type":"WEBDL"}}`), 0o600); err != nil {
		t.Fatalf("write legacy tag overrides: %v", err)
	}

	resolvedPath, err := EnsureDefaultTagOverrides(dbPath)
	if err != nil {
		t.Fatalf("ensure default tag overrides: %v", err)
	}
	if resolvedPath != tagsPath {
		t.Fatalf("tag overrides path got %q want %q", resolvedPath, tagsPath)
	}
	got, err := os.ReadFile(tagsPath)
	if err != nil {
		t.Fatalf("read existing tag overrides: %v", err)
	}
	if string(got) != string(existing) {
		t.Fatalf("existing tag overrides were modified")
	}
}

func TestEnsureDefaultTagOverridesMigratesLegacyFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	legacyPath := filepath.Join(dir, "data", "tags.json")
	legacy := []byte("{\n  \"Custom\": {\"type\": \"REMUX\"}\n}\n")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatalf("mkdir legacy tag overrides: %v", err)
	}
	if err := os.WriteFile(legacyPath, legacy, 0o600); err != nil {
		t.Fatalf("write legacy tag overrides: %v", err)
	}

	tagsPath, err := ensureDefaultTagOverrides(dbPath, []byte(`{"Bundled":{}}`))
	if err != nil {
		t.Fatalf("ensure default tag overrides: %v", err)
	}
	got, err := os.ReadFile(tagsPath)
	if err != nil {
		t.Fatalf("read migrated tag overrides: %v", err)
	}
	if !bytes.Equal(got, legacy) {
		t.Fatalf("migrated tag overrides differ from legacy bytes")
	}
	legacyAfter, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read retained legacy tag overrides: %v", err)
	}
	if !bytes.Equal(legacyAfter, legacy) {
		t.Fatal("legacy tag overrides were modified")
	}
}

func TestEnsureDefaultTagOverridesRejectsNonRegularPaths(t *testing.T) {
	t.Parallel()

	t.Run("canonical", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "tags.json"), 0o700); err != nil {
			t.Fatalf("mkdir canonical tag overrides: %v", err)
		}
		_, err := ensureDefaultTagOverrides(filepath.Join(dir, "db.sqlite"), []byte(`{"Bundled":{}}`))
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("expected non-regular canonical path error, got %v", err)
		}
	})

	t.Run("legacy", func(t *testing.T) {
		dir := t.TempDir()
		legacyPath := filepath.Join(dir, "data", "tags.json")
		if err := os.MkdirAll(legacyPath, 0o700); err != nil {
			t.Fatalf("mkdir legacy tag overrides: %v", err)
		}
		_, err := ensureDefaultTagOverrides(filepath.Join(dir, "db.sqlite"), []byte(`{"Bundled":{}}`))
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("expected non-regular legacy path error, got %v", err)
		}
		if _, statErr := os.Lstat(filepath.Join(dir, "tags.json")); !os.IsNotExist(statErr) {
			t.Fatalf("canonical tag overrides should not be created, stat error: %v", statErr)
		}
	})
}

func TestEnsureDefaultTagOverridesConcurrentInitialization(t *testing.T) {
	t.Parallel()

	const initializerCount = 32

	largeValue := bytes.Repeat([]byte("X"), 8<<20)
	defaults := append([]byte(`{"Concurrent":{"type":"`), largeValue...)
	defaults = append(defaults, []byte(`"}}`)...)

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	expectedPath := filepath.Join(dir, "tags.json")
	start := make(chan struct{})
	type result struct {
		path     string
		complete bool
		err      error
	}
	results := make(chan result, initializerCount)

	for range initializerCount {
		go func() {
			<-start
			path, err := ensureDefaultTagOverrides(dbPath, defaults)
			if err != nil {
				results <- result{err: err}
				return
			}
			data, err := os.ReadFile(path)
			results <- result{
				path:     path,
				complete: bytes.Equal(data, defaults),
				err:      err,
			}
		}()
	}

	close(start)
	for range initializerCount {
		result := <-results
		if result.err != nil {
			t.Fatalf("concurrent ensure default tag overrides: %v", result.err)
		}
		if result.path != expectedPath {
			t.Fatalf("tag overrides path got %q want %q", result.path, expectedPath)
		}
		if !result.complete {
			t.Fatal("concurrent initializer observed incomplete default tag overrides")
		}
	}
}

func TestEnsureDefaultTagOverridesConcurrentLegacyMigration(t *testing.T) {
	t.Parallel()

	const initializerCount = 32

	legacy := append([]byte(`{"Legacy":{"type":"`), bytes.Repeat([]byte("L"), 256<<10)...)
	legacy = append(legacy, []byte(`"}}`)...)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	legacyPath := filepath.Join(dir, "data", "tags.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatalf("mkdir legacy tag overrides: %v", err)
	}
	if err := os.WriteFile(legacyPath, legacy, 0o600); err != nil {
		t.Fatalf("write legacy tag overrides: %v", err)
	}

	start := make(chan struct{})
	results := make(chan error, initializerCount)
	for range initializerCount {
		go func() {
			<-start
			path, err := ensureDefaultTagOverrides(dbPath, []byte(`{"Bundled":{}}`))
			if err == nil {
				var data []byte
				data, err = os.ReadFile(path)
				if err == nil && !bytes.Equal(data, legacy) {
					err = errors.New("concurrent initializer observed incomplete legacy tag overrides")
				}
			}
			results <- err
		}()
	}

	close(start)
	for range initializerCount {
		if err := <-results; err != nil {
			t.Fatalf("concurrent legacy migration: %v", err)
		}
	}
	legacyAfter, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read retained legacy tag overrides: %v", err)
	}
	if !bytes.Equal(legacyAfter, legacy) {
		t.Fatal("legacy tag overrides were modified")
	}
}
