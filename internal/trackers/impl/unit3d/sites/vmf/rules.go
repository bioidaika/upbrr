// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package vmf

import "github.com/autobrr/upbrr/internal/trackers"

// Rules permits heuristic modified-release detections for VMF. Authoritative
// scene-renamed releases remain strict under the shared tracker rule evaluator.
func Rules() *trackers.RuleSet {
	return &trackers.RuleSet{AllowHeuristicModifiedRelease: true}
}
