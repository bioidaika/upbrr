// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package unit3d

import "testing"

func TestMediaInfoEncodeSettingsPolicyDefaultsToRequired(t *testing.T) {
	t.Parallel()

	definition := NewWithProfile(Profile{Name: "EXAMPLE"})
	if !definition.Rules().RequireValidMISetting {
		t.Fatal("default Unit3D profile must require MediaInfo encode settings")
	}
}

func TestMediaInfoEncodeSettingsPolicyCanBeOptional(t *testing.T) {
	t.Parallel()

	definition := NewWithProfile(Profile{
		Name:                    "EXAMPLE",
		MediaInfoEncodeSettings: MediaInfoEncodeSettingsOptional,
	})
	if definition.Rules().RequireValidMISetting {
		t.Fatal("optional Unit3D profile must not require MediaInfo encode settings")
	}
}
