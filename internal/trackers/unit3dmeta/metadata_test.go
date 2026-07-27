// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package unit3dmeta

import "testing"

func TestAllowsMissingMediaInfoEncodeSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		tracker string
		want    bool
	}{
		{tracker: "VMF", want: true},
		{tracker: " vmf ", want: true},
		{tracker: "AITHER", want: false},
		{tracker: "RF", want: false},
		{tracker: "BHD", want: false},
		{tracker: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.tracker, func(t *testing.T) {
			t.Parallel()
			if got := AllowsMissingMediaInfoEncodeSettings(tt.tracker); got != tt.want {
				t.Fatalf("AllowsMissingMediaInfoEncodeSettings(%q) = %t, want %t", tt.tracker, got, tt.want)
			}
		})
	}
}
