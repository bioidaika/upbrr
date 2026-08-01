// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"net/url"
	"strings"

	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/internal/providerid"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func readTechnicalInfo(dbPath string, meta api.UploadSubject) string {
	return trackers.ReadBDinfoOrMediaInfo(dbPath, meta)
}

func resolveYear(meta api.UploadSubject) int {
	if tmdb := meta.ProviderMetadata.TMDB; tmdb != nil && tmdb.Year > 0 {
		return tmdb.Year
	}
	if imdb := meta.ProviderMetadata.IMDB; imdb != nil && imdb.Year > 0 {
		return imdb.Year
	}
	if tvdb := meta.ProviderMetadata.TVDB; tvdb != nil && tvdb.Year > 0 {
		return tvdb.Year
	}
	return meta.Release.Year
}

func resolvePoster(meta api.UploadSubject) string {
	if tmdb := meta.ProviderMetadata.TMDB; tmdb != nil {
		if poster := strings.TrimSpace(tmdb.Poster); poster != "" {
			return poster
		}
		if posterPath := strings.TrimSpace(tmdb.TMDBPosterPath); posterPath != "" {
			return "https://image.tmdb.org/t/p/original/" + strings.TrimPrefix(posterPath, "/")
		}
	}
	if imdb := meta.ProviderMetadata.IMDB; imdb != nil {
		return strings.TrimSpace(imdb.Cover)
	}
	return ""
}

func resolveLogo(meta api.UploadSubject) string {
	if meta.ProviderMetadata.TMDB == nil {
		return ""
	}
	logo := metautil.FirstNonEmptyTrimmed(meta.ProviderMetadata.TMDB.TMDBLogo, meta.ProviderMetadata.TMDB.Logo)
	if logo == "" {
		return ""
	}
	if parsed, err := url.Parse(logo); err == nil && parsed.IsAbs() {
		return logo
	}
	return "https://image.tmdb.org/t/p/w300/" + strings.TrimPrefix(logo, "/")
}

func resolveEpisodeImage(meta api.UploadSubject) string {
	if meta.TVPack {
		if tvmaze := meta.ProviderMetadata.TVmaze; tvmaze != nil {
			if poster := metautil.FirstNonEmptyTrimmed(tvmaze.PosterMedium, tvmaze.Poster); poster != "" {
				return poster
			}
		}
		if tvdb := meta.ProviderMetadata.TVDB; tvdb != nil {
			if poster := strings.TrimSpace(tvdb.Poster); poster != "" {
				return poster
			}
		}
		if tmdb := meta.ProviderMetadata.TMDB; tmdb != nil {
			return strings.TrimSpace(tmdb.Poster)
		}
		return ""
	}
	if tvdb := meta.ProviderMetadata.TVDB; tvdb != nil {
		return strings.TrimSpace(tvdb.EpisodeImage)
	}
	return ""
}

func resolveIMDbURL(meta api.UploadSubject) string {
	if meta.Identity.IMDBID <= 0 {
		return ""
	}
	return providerid.IMDb(meta.Identity.IMDBID).URL() + "/"
}
