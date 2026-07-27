// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package metadata

import "testing"

func TestExtractMediaInfoLanguagesSkipsCommentary(t *testing.T) {
	doc := mediaInfoDoc{}
	doc.Media.Track = []map[string]any{
		{
			"@type":    "Audio",
			"Language": "en",
			"Title":    "Director Commentary",
		},
		{"@type": "Audio", "Language": "fr"},
		{"@type": "Text", "Language": "en"},
	}
	audio, subs := extractMediaInfoLanguages(doc)
	if len(audio) != 1 || audio[0] != "French" {
		t.Fatalf("unexpected audio languages: %#v", audio)
	}
	if len(subs) != 1 || subs[0] != "English" {
		t.Fatalf("unexpected subtitle languages: %#v", subs)
	}
}

func TestExtractMediaInfoLanguagesSkipsCompatibility(t *testing.T) {
	doc := mediaInfoDoc{}
	doc.Media.Track = []map[string]any{
		{
			"@type":    "Audio",
			"Language": "en",
			"Title":    "Compatibility Track",
		},
		{"@type": "Audio", "Language": "ja"},
	}
	audio, _ := extractMediaInfoLanguages(doc)
	if len(audio) != 1 || audio[0] != "Japanese" {
		t.Fatalf("unexpected audio languages: %#v", audio)
	}
}

func TestExtractMediaInfoAudioTitlesPreservesTrackOrderAndLabels(t *testing.T) {
	doc := mediaInfoDoc{}
	doc.Media.Track = []map[string]any{
		{"@type": "General", "Title": "Ignored"},
		{"@type": "Audio", "Title": "L\u1ed3ng Ti\u1ebfng"},
		{"@type": "Audio", "Title_String": "Thuy\u1ebft Minh"},
		{"@type": "Audio", "Title": "  "},
		{"@type": "Text", "Title": "Vietnamese"},
	}

	titles := extractMediaInfoAudioTitles(doc)
	if len(titles) != 2 || titles[0] != "L\u1ed3ng Ti\u1ebfng" || titles[1] != "Thuy\u1ebft Minh" {
		t.Fatalf("unexpected audio titles: %#v", titles)
	}
}
