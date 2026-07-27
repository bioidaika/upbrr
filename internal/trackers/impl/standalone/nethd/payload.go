// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func buildPayload(req trackers.PreparationInput, description string) (map[string]string, error) {
	releaseName, err := req.ReviewedUploadName()
	if err != nil {
		return nil, fmt.Errorf("trackers: NETHD release name: %w", err)
	}
	meta := req.Meta
	return map[string]string{
		"name":        releaseName,
		"small_descr": buildSmallDescription(meta),
		"poster":      resolvePoster(meta),
		"type":        "401",
		"subcategory": strconv.Itoa(resolveSubcategoryID(meta)),
		"source":      strconv.Itoa(resolveSourceID(meta)),
		"standard":    strconv.Itoa(resolveStandardID(meta)),
		"url":         resolveIMDbURL(meta),
		"descr":       description,
		"team_sel":    "0",
	}, nil
}

func buildSmallDescription(meta api.UploadSubject) string {
	parts := make([]string, 0, 4)
	if year := resolveYear(meta); year > 0 {
		parts = append(parts, fmt.Sprintf("(%d)", year))
	}
	if hasVietnameseLanguage(meta.AudioLanguages) {
		parts = append(parts, "(TM/LT)")
	}
	if hasVietnameseLanguage(meta.SubtitleLanguages) {
		parts = append(parts, "(VietSub)")
	}
	if tmdbID := meta.Identity.TMDBID; tmdbID > 0 {
		kind := "movie"
		if isTV(meta) {
			kind = "tv"
		}
		parts = append(parts, fmt.Sprintf("%s/%d", kind, tmdbID))
	}
	return strings.Join(parts, " ")
}
