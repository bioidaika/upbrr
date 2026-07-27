// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"testing"

	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestBuildPayloadMatchesNetHDForm(t *testing.T) {
	t.Parallel()

	meta := api.UploadSubject{
		ReleaseName:       "Example.Release.2026.2160p-GRP",
		TVPack:            true,
		AudioLanguages:    []string{"Vietnamese"},
		SubtitleLanguages: []string{"vi-VN"},
		Type:              "WEB-DL",
		Release:           api.ReleaseInfo{Year: 2026, Resolution: "2160p"},
		Identity: api.ExternalIdentity{
			TMDBID:   123456,
			IMDBID:   1234567,
			Category: api.CanonicalCategoryTV,
		},
		ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{
			Year:   2026,
			Poster: "https://images.example/poster.jpg",
		}},
	}
	payload, err := buildPayload(preparationInput(meta, "Example.Release.2026.2160p-GRP"), "description")
	if err != nil {
		t.Fatalf("build payload: %v", err)
	}
	want := map[string]string{
		"name":        "Example.Release.2026.2160p-GRP",
		"small_descr": "(2026) (TM/LT) (VietSub) tv/123456",
		"poster":      "https://images.example/poster.jpg",
		"type":        "401",
		"subcategory": "550",
		"source":      "410",
		"standard":    "419",
		"url":         "https://www.imdb.com/title/tt1234567/",
		"descr":       "description",
		"team_sel":    "0",
	}
	for key, expected := range want {
		if got := payload[key]; got != expected {
			t.Errorf("payload[%q] = %q, want %q", key, got, expected)
		}
	}
}

func TestBuildPayloadAllowsMissingProviderIDs(t *testing.T) {
	t.Parallel()

	payload, err := buildPayload(preparationInput(api.UploadSubject{
		ReleaseName: "Example.Release.2026.1080p-GRP",
		Release:     api.ReleaseInfo{Year: 2026, Resolution: "1080p"},
		Identity:    api.ExternalIdentity{Category: api.CanonicalCategoryMovie},
	}, "Example.Release.2026.1080p-GRP"), "description")
	if err != nil {
		t.Fatalf("build payload: %v", err)
	}
	if payload["url"] != "" || payload["small_descr"] != "(2026)" {
		t.Fatalf("payload with no provider IDs = %#v", payload)
	}
}

func TestResolveSubcategoryPriorityAndTV(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		meta api.UploadSubject
		want int
	}{
		{
			name: "animation wins",
			meta: api.UploadSubject{ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{Genres: "Action, Animation"}}},
			want: 425,
		},
		{
			name: "keywords",
			meta: api.UploadSubject{ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{Keywords: "science fiction"}}},
			want: 431,
		},
		{
			name: "award and transport do not match partial tokens",
			meta: api.UploadSubject{ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{Genres: "Award, Transport"}}},
			want: 439,
		},
		{
			name: "exact war token",
			meta: api.UploadSubject{ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{Genres: "War"}}},
			want: 537,
		},
		{
			name: "exact sport token",
			meta: api.UploadSubject{ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{Genres: "Sport"}}},
			want: 433,
		},
		{
			name: "other",
			meta: api.UploadSubject{},
			want: 439,
		},
		{
			name: "TV episode",
			meta: api.UploadSubject{SeasonInt: 1, EpisodeInt: 2},
			want: 511,
		},
		{
			name: "TV pack",
			meta: api.UploadSubject{TVPack: true},
			want: 550,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := resolveSubcategoryID(test.meta); got != test.want {
				t.Fatalf("resolveSubcategoryID() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestResolveSourceAndStandardIDs(t *testing.T) {
	t.Parallel()

	sourceTests := []struct {
		name string
		meta api.UploadSubject
		want int
	}{
		{
			name: "bluray disc",
			meta: api.UploadSubject{DiscType: "BDMV", Type: "ENCODE"},
			want: 411,
		},
		{
			name: "DVD disc",
			meta: api.UploadSubject{DiscType: "DVD"},
			want: 414,
		},
		{
			name: "remux",
			meta: api.UploadSubject{Type: "REMUX"},
			want: 555,
		},
		{
			name: "encode",
			meta: api.UploadSubject{Type: "ENCODE"},
			want: 556,
		},
		{
			name: "web dl",
			meta: api.UploadSubject{Type: "WEBDL"},
			want: 410,
		},
		{
			name: "web rip",
			meta: api.UploadSubject{Type: "WEBRIP"},
			want: 556,
		},
		{
			name: "HDTV",
			meta: api.UploadSubject{Type: "HDTV"},
			want: 413,
		},
		{
			name: "DVD rip",
			meta: api.UploadSubject{Type: "DVDRIP"},
			want: 414,
		},
		{
			name: "fallback release type",
			meta: api.UploadSubject{Type: "MOVIE", Release: api.ReleaseInfo{Type: "REMUX"}},
			want: 555,
		},
		{
			name: "other",
			meta: api.UploadSubject{},
			want: 530,
		},
	}
	for _, test := range sourceTests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := resolveSourceID(test.meta); got != test.want {
				t.Fatalf("resolveSourceID() = %d, want %d", got, test.want)
			}
		})
	}

	standardTests := map[string]int{
		"4320p": 557,
		"2160p": 419,
		"1080p": 415,
		"1080i": 415,
		"720p":  416,
		"576p":  418,
		"480i":  418,
		"":      418,
	}
	for resolution, expected := range standardTests {
		if got := resolveStandardID(api.UploadSubject{Release: api.ReleaseInfo{Resolution: resolution}}); got != expected {
			t.Errorf("resolveStandardID(%q) = %d, want %d", resolution, got, expected)
		}
	}
}

func preparationInput(meta api.UploadSubject, releaseName string) trackers.PreparationInput {
	return trackers.PreparationInput{
		Tracker: trackerName,
		Meta:    meta,
		Projection: &api.TrackerReleaseProjection{
			TrackerID:         api.TrackerID(trackerName),
			Readiness:         api.ReadinessStatusReady,
			UploadReady:       true,
			UploadReleaseName: releaseName,
			DuplicateCriteria: api.TrackerDuplicateCriteria{Name: releaseName},
		},
	}
}
