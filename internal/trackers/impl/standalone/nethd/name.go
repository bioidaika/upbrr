// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import (
	"strings"

	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/pkg/api"
)

func resolveUploadName(meta api.UploadSubject) string {
	name := metautil.FirstNonEmptyTrimmed(meta.ReleaseName, meta.ReleaseNameNoTag, meta.Release.Title, meta.Filename)
	return strings.Join(strings.Fields(name), " ")
}

func resolveSearchName(meta api.UploadSubject) string {
	return metautil.FirstNonEmptyTrimmed(meta.Release.Title, resolveUploadName(meta))
}
