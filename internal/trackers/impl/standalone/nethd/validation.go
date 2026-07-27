// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package nethd

import "github.com/autobrr/upbrr/internal/trackers"

func validationPolicy() trackers.ValidationPolicyBinding {
	return trackers.NoExtraValidationPolicy("standalone-nethd-constructibility-v1")
}
