// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"github.com/autobrr/upbrr/internal/trackers"
	authcontract "github.com/autobrr/upbrr/internal/trackers/auth/contract"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

const (
	trackerName      = "NETHD"
	defaultBaseURL   = "https://nethd.org"
	descriptionGroup = "nethd"
	sourceFlag       = "[nethd.org] NetHD.org"
)

// Profile returns NetHD identity, preparation, duplicate-search, auth, and
// torrent-artifact behavior.
func Profile() standalone.Profile {
	return standalone.Profile{
		Name:                  trackerName,
		BaseURL:               defaultBaseURL,
		DescriptionGroup:      descriptionGroup,
		UploadContentMode:     trackers.UploadContentModeDescription,
		PrepareDescription:    prepareDescription,
		PrepareUpload:         prepareUpload,
		ReleaseNamePolicy:     trackers.SimpleSubjectReleaseNameSearchPolicy("standalone/nethd/v1", resolveUploadName, resolveSearchName),
		NewDuplicateAdapter:   newDuplicateAdapter,
		ValidationPolicy:      validationPolicy(),
		UploadArtifactPolicy:  &trackers.UploadArtifactPolicy{Source: sourceFlag, RequireAnnounce: true},
		TorrentIdentityPolicy: torrentIdentityPolicy(),
		AuthCapability:        authCapability(),
		AuthResolver:          resolveAuthSessionForTrackerAuth,
		AuthPolicy:            authPolicy(),
	}
}

func torrentIdentityPolicy() *trackers.TorrentIdentityPolicy {
	return &trackers.TorrentIdentityPolicy{
		TrackerURLPatterns: []string{"nethd.org"},
		CommentURLPatterns: []string{defaultBaseURL},
		DetailIDPattern:    `(?i)(?:details\.php\?id=|(?:[^/?#]+-)?torrent-)(\d+)`,
	}
}

func authCapability() *api.TrackerAuthCapability {
	return &api.TrackerAuthCapability{
		TrackerID:          trackerName,
		DisplayName:        trackerName,
		AuthKind:           "cookies_and_announce",
		SupportsCookieFile: true,
		Notes: []string{
			"A personal announce_url containing a passkey query parameter is required in addition to imported cookies.",
		},
	}
}

func authPolicy() *trackers.AuthPolicy {
	return &trackers.AuthPolicy{
		ResolveRequirements: authcontract.StaticRequirements(authcontract.Requirements(
			"cookies_and_announce",
			false,
			[]trackers.AuthRequirement{trackers.AuthRequirementStoredCookie, trackers.AuthRequirementAnnounceURL},
		)),
		ResolveConfigBlocker: resolveAuthConfigBlocker,
	}
}

// New returns a fresh NetHD definition from its tracker-local profile.
func New() *standalone.Definition { return standalone.MustNew(Profile()) }
