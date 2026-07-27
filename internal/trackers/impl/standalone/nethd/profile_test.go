// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"slices"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
)

func TestProfilePublishesNetHDCapabilities(t *testing.T) {
	t.Parallel()

	definition := New()
	if definition.Name() != trackerName || definition.DefaultBaseURL() != defaultBaseURL {
		t.Fatalf("definition identity = %s %s", definition.Name(), definition.DefaultBaseURL())
	}
	if definition.TrackerFamily() != trackers.FamilyStandalone || definition.UploadContentMode() != trackers.UploadContentModeDescription {
		t.Fatalf("definition family/content = %s/%s", definition.TrackerFamily(), definition.UploadContentMode())
	}
	if policy := definition.UploadArtifactPolicy(); policy == nil || policy.Source != sourceFlag || !policy.RequireAnnounce {
		t.Fatalf("upload artifact policy = %#v", policy)
	}
	identity := definition.TorrentIdentityPolicy()
	if identity == nil || !slices.Contains(identity.TrackerURLPatterns, "nethd.org") || identity.DetailIDPattern == "" {
		t.Fatalf("torrent identity policy = %#v", identity)
	}
	capability := definition.AuthCapabilityDescriptor()
	if capability == nil || !capability.SupportsCookieFile || capability.SupportsLogin || capability.AuthKind != "cookies_and_announce" {
		t.Fatalf("auth capability = %#v", capability)
	}
	policy := definition.AuthPolicy()
	requirements := policy.ResolveRequirements(config.Config{}, config.TrackerConfig{})
	if requirements.Mode != "cookies_and_announce" || len(requirements.Alternatives) != 1 {
		t.Fatalf("auth requirements = %#v", requirements)
	}
	want := []trackers.AuthRequirement{trackers.AuthRequirementStoredCookie, trackers.AuthRequirementAnnounceURL}
	if !slices.Equal(requirements.Alternatives[0].AllOf, want) {
		t.Fatalf("auth requirements = %#v, want %#v", requirements.Alternatives[0].AllOf, want)
	}
	if blocker := policy.ResolveConfigBlocker(config.Config{}, config.TrackerConfig{}); blocker != announceMissingMessage {
		t.Fatalf("missing announce blocker = %q", blocker)
	}
}
