// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestBuildDescriptionPreservesFinalAssets(t *testing.T) {
	t.Parallel()

	final := "[center]Reviewed body[/center]\n\n[right]Signature[/right]"
	got := buildDescription(trackers.PreparationInput{}, trackers.DescriptionAssets{Final: true, Description: "\n" + final + "\n"})
	if got != final {
		t.Fatalf("final description changed: got %q want %q", got, final)
	}
}

func TestBuildDescriptionGatesTVOverviewAndIncludesEpisodeImage(t *testing.T) {
	t.Parallel()

	req := trackers.PreparationInput{
		Meta: api.UploadSubject{
			Identity:        api.ExternalIdentity{Category: api.CanonicalCategoryTV},
			EpisodeTitle:    "Example Episode",
			EpisodeOverview: "Example overview.",
			ProviderMetadata: api.SourceScopedMetadata{TVDB: &api.TVDBMetadata{
				EpisodeImage: "https://img.example/episode.jpg",
			}},
		},
	}
	withoutOverview := buildDescription(req, trackers.DescriptionAssets{})
	if strings.Contains(withoutOverview, "Example Episode") || strings.Contains(withoutOverview, "Example overview.") {
		t.Fatalf("description ignored disabled episode overview setting: %q", withoutOverview)
	}
	req.Runtime.Description = config.DescriptionSettingsConfig{EpisodeOverview: true}
	withOverview := buildDescription(req, trackers.DescriptionAssets{})
	for _, expected := range []string{
		"[center]Example Episode[/center]",
		"[center][img]https://img.example/episode.jpg[/img][/center]",
		"[center]Example overview.[/center]",
	} {
		if !strings.Contains(withOverview, expected) {
			t.Errorf("description missing %q: %q", expected, withOverview)
		}
	}
}

func TestFinalizeDescriptionUsesNetHDBBCode(t *testing.T) {
	t.Parallel()

	input := strings.Join([]string{
		"[user]ExampleUser[/user]",
		"",
		"",
		"[spoiler=Details]named[/spoiler]",
		"[img width=500]https://img.example/main.png[/img]",
		"[comparison=A, B]https://img.example/a.png https://img.example/b.png[/comparison]",
	}, "\n")
	got := finalizeDescription(input)
	for _, unwanted := range []string{"[user]", "[/user]", "[spoiler=", "[comparison=", "\n\n\n"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("finalized description retained %q: %q", unwanted, got)
		}
	}
	for _, expected := range []string{"[hide=Details]named[/hide]", "[img]https://img.example/main.png[/img]", "[center]A | B"} {
		if !strings.Contains(got, expected) {
			t.Errorf("finalized description missing %q: %q", expected, got)
		}
	}
}
