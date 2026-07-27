// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package vmf

import "github.com/autobrr/upbrr/internal/trackers/impl/unit3d"

// Profile returns VMF's Unit3D site manifest.
func Profile() unit3d.Profile {
	return unit3d.Profile{
		Name:                    "VMF",
		BaseURL:                 "https://tracker.vietmediaf.store",
		Rules:                   Rules(),
		MediaInfoEncodeSettings: unit3d.MediaInfoEncodeSettingsOptional,
		Site: unit3d.SiteProfile{
			BuildName:        buildName,
			BuildNameVersion: "v1",
		},
	}
}
