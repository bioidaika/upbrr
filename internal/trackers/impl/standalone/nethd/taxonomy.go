// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"strings"
	"unicode"

	"github.com/autobrr/upbrr/pkg/api"
)

func resolveSubcategoryID(meta api.UploadSubject) int {
	if isTV(meta) {
		if meta.TVPack {
			return 550
		}
		return 511
	}

	genreTokens := keywordTokens(strings.Join(resolveGenreKeywords(meta), " "))
	for _, candidate := range []struct {
		keywords []string
		id       int
	}{
		{keywords: []string{"animation", "anime"}, id: 425},
		{keywords: []string{"documentary"}, id: 430},
		{keywords: []string{"horror"}, id: 551},
		{keywords: []string{"sci-fi", "science fiction"}, id: 431},
		{keywords: []string{"thriller"}, id: 427},
		{keywords: []string{"action"}, id: 423},
		{keywords: []string{"comedy"}, id: 424},
		{keywords: []string{"crime"}, id: 429},
		{keywords: []string{"drama"}, id: 432},
		{keywords: []string{"fantasy"}, id: 437},
		{keywords: []string{"war"}, id: 537},
		{keywords: []string{"adventure"}, id: 538},
		{keywords: []string{"sport"}, id: 433},
		{keywords: []string{"musical", "music"}, id: 512},
	} {
		for _, keyword := range candidate.keywords {
			if containsTokenSequence(genreTokens, keywordTokens(keyword)) {
				return candidate.id
			}
		}
	}
	return 439
}

func keywordTokens(value string) []string {
	return strings.FieldsFunc(strings.ToLower(value), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
}

func containsTokenSequence(values []string, wanted []string) bool {
	if len(wanted) == 0 || len(wanted) > len(values) {
		return false
	}
	for start := 0; start <= len(values)-len(wanted); start++ {
		matched := true
		for offset := range wanted {
			if values[start+offset] != wanted[offset] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func resolveSourceID(meta api.UploadSubject) int {
	switch strings.ToUpper(strings.TrimSpace(meta.DiscType)) {
	case "BDMV":
		return 411
	case "DVD":
		return 414
	}
	for _, value := range []string{meta.Type, meta.Release.Type} {
		switch normalizeType(value) {
		case "DISC":
			return 411
		case "REMUX":
			return 555
		case "ENCODE", "WEBRIP":
			return 556
		case "WEBDL":
			return 410
		case "HDTV":
			return 413
		case "DVDRIP":
			return 414
		}
	}
	return 530
}

func resolveStandardID(meta api.UploadSubject) int {
	switch strings.ToLower(resolveResolution(meta)) {
	case "4320p":
		return 557
	case "2160p":
		return 419
	case "1080p", "1080i":
		return 415
	case "720p":
		return 416
	default:
		return 418
	}
}

func normalizeType(value string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToUpper(strings.TrimSpace(value)))
}

func resolveResolution(meta api.UploadSubject) string {
	if resolution := strings.TrimSpace(meta.Release.Resolution); resolution != "" {
		return resolution
	}
	lower := strings.ToLower(meta.ReleaseName)
	for _, resolution := range []string{"4320p", "2160p", "1080p", "1080i", "720p", "576p", "576i", "480p", "480i"} {
		if strings.Contains(lower, resolution) {
			return resolution
		}
	}
	return ""
}

func resolveGenreKeywords(meta api.UploadSubject) []string {
	values := make([]string, 0, 6)
	if meta.Anime {
		values = append(values, "anime")
	}
	if tmdb := meta.ProviderMetadata.TMDB; tmdb != nil {
		values = append(values, tmdb.Genres, tmdb.Keywords)
	}
	if imdb := meta.ProviderMetadata.IMDB; imdb != nil {
		values = append(values, imdb.Genres)
	}
	values = append(values, meta.Release.Genre)
	return values
}

func hasVietnameseLanguage(languages []string) bool {
	for _, language := range languages {
		switch strings.ToLower(strings.TrimSpace(language)) {
		case "vietnamese", "vi", "vi-vn":
			return true
		}
	}
	return false
}

func isTV(meta api.UploadSubject) bool {
	if category, err := meta.Identity.RequireCategory(); err == nil {
		return category == api.CanonicalCategoryTV
	}
	season, episode := meta.CanonicalSeasonEpisode()
	return meta.TVPack || season > 0 || episode > 0
}
