// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"context"
	"fmt"
	"strings"

	descriptionunit3d "github.com/autobrr/upbrr/internal/description/unit3d"
	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func prepareDescription(_ context.Context, req trackers.PreparationInput) (trackers.DescriptionResult, error) {
	assets, err := trackers.PreparedDescriptionAssets(req.Assets)
	if err != nil {
		trackers.LogDescriptionAssetResolutionFailure(req.Logger, req.Tracker, err)
		assets = trackers.DescriptionAssets{}
	}
	return trackers.DescriptionResult{Group: descriptionGroup, Description: buildDescription(req, assets)}, nil
}

func buildDescription(req trackers.PreparationInput, assets trackers.DescriptionAssets) string {
	if assets.Final {
		return strings.TrimSpace(assets.Description)
	}

	meta := req.Meta
	parts := make([]string, 0, 12)
	if header := strings.TrimSpace(req.Runtime.Description.CustomDescriptionHeader); header != "" {
		parts = append(parts, header)
	}
	if req.Runtime.Description.AddLogo {
		if logo := resolveLogo(meta); logo != "" {
			parts = append(parts, "[center][img]"+logo+"[/img][/center]")
		}
	}
	if overview := strings.TrimSpace(meta.EpisodeOverview); req.Runtime.Description.EpisodeOverview && isTV(meta) && overview != "" {
		if title := strings.TrimSpace(meta.EpisodeTitle); title != "" {
			parts = append(parts, "[center]"+title+"[/center]")
		}
		if episodeImage := resolveEpisodeImage(meta); episodeImage != "" {
			parts = append(parts, "[center][img]"+episodeImage+"[/img][/center]")
		}
		parts = append(parts, "[center]"+overview+"[/center]")
	}
	if media := readTechnicalInfo(req.Runtime.DBPath, meta); media != "" {
		parts = append(parts, "[quote]"+media+"[/quote]")
	}
	if description := strings.TrimSpace(assets.Description); description != "" {
		parts = append(parts, description)
	}
	if len(assets.MenuImages) > 0 {
		if header := strings.TrimSpace(req.Runtime.Description.DiscMenuHeader); header != "" {
			parts = append(parts, header)
		}
		if images := screenshotBlock(assets.MenuImages); images != "" {
			parts = append(parts, images)
		}
	}
	if tonemapHeader := strings.TrimSpace(req.Runtime.Description.TonemappedHeader); tonemapHeader != "" &&
		descriptionunit3d.ShouldIncludeTonemappedHeader(api.NewDescriptionSubject(meta), req.Runtime.DescriptionConfig(), assets.Screenshots) {
		parts = append(parts, tonemapHeader)
	}
	if header := strings.TrimSpace(req.Runtime.Description.ScreenshotHeader); header != "" {
		parts = append(parts, header)
	}
	if images := screenshotBlock(assets.Screenshots); images != "" {
		parts = append(parts, images)
	}
	if signature := strings.TrimSpace(req.Runtime.Description.CustomSignature); signature != "" {
		parts = append(parts, signature)
	}
	link, text := descriptionunit3d.UppbrrSignatureLink()
	parts = append(parts, fmt.Sprintf("[right][url=%s][size=1]%s[/size][/url][/right]", link, text))

	description := finalizeDescription(strings.TrimSpace(strings.Join(parts, "\n\n")))
	if req.Intent == trackers.PreparationIntentDryRun {
		descriptionunit3d.SaveDescriptionDebug(api.NewDescriptionSubject(meta), trackerName, req.Runtime.DBPath, description, req.Logger)
	}
	return description
}

func screenshotBlock(images []api.ScreenshotImage) string {
	parts := make([]string, 0, len(images))
	for _, image := range images {
		imgURL := metautil.FirstNonEmptyTrimmed(image.ImgURL, image.RawURL)
		rawURL := metautil.FirstNonEmptyTrimmed(image.RawURL, image.WebURL, imgURL)
		if imgURL == "" || rawURL == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("[url=%s][img]%s[/img][/url]", rawURL, imgURL))
	}
	if len(parts) == 0 {
		return ""
	}
	return "[center]\n" + strings.Join(parts, " ") + "\n[/center]"
}
