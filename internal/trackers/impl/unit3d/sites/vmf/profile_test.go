// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package vmf

import (
	"context"
	"testing"

	"github.com/autobrr/upbrr/internal/trackers"
	trackerdata "github.com/autobrr/upbrr/internal/trackers/data"
	"github.com/autobrr/upbrr/internal/trackers/impl/unit3d"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestProfileIdentityAndPolicies(t *testing.T) {
	t.Parallel()

	profile := Profile()
	if profile.Name != "VMF" {
		t.Fatalf("profile name = %q", profile.Name)
	}
	if profile.BaseURL != "https://tracker.vietmediaf.store" {
		t.Fatalf("profile base URL = %q", profile.BaseURL)
	}
	if profile.Site.BuildName == nil || profile.Site.BuildNameVersion != "v1" {
		t.Fatalf("name policy = %#v", profile.Site)
	}
	if profile.MetadataPolicy != nil {
		t.Fatalf("VMF must retain the default strict Unit3D metadata policy, got %#v", profile.MetadataPolicy)
	}

	definition := unit3d.NewWithProfile(profile)
	rules := definition.Rules()
	if rules.RequireValidMISetting {
		t.Fatal("VMF must allow MediaInfo without encode settings")
	}
	if !rules.AllowHeuristicModifiedRelease {
		t.Fatal("VMF must allow heuristic modified-release detections")
	}

	metadata := definition.MetadataPolicy()
	if len(metadata.Requirements) != 1 {
		t.Fatalf("metadata requirements = %#v", metadata.Requirements)
	}
	requirement := metadata.Requirements[0]
	if requirement.Disposition != api.RuleDispositionStrict ||
		len(requirement.AnyOf) != 1 || requirement.AnyOf[0] != trackers.MetadataFieldTMDB {
		t.Fatalf("VMF metadata requirement = %#v", requirement)
	}

	if got := definition.ReleaseNamePolicy().ID; got != "unit3d/vmf/v1" {
		t.Fatalf("release-name policy ID = %q", got)
	}
}

func TestProfileUsesSharedUnit3DMappings(t *testing.T) {
	t.Parallel()

	profile := Profile()
	if profile.Site.ResolveTypeID != nil || profile.Site.ResolveResolutionID != nil {
		t.Fatal("VMF must not override the shared Unit3D type or resolution mappings")
	}

	resolutionMeta := api.UploadSubject{Release: api.ReleaseInfo{Resolution: "1440p"}}
	if got := trackerdata.ResolutionID(unit3d.Resolution(resolutionMeta)); got != "3" {
		t.Fatalf("shared Unit3D resolution_id = %q", got)
	}
	typeMeta := api.UploadSubject{Type: "DVDRIP"}
	if got := trackerdata.TypeID(unit3d.InferType(typeMeta)); got != "3" {
		t.Fatalf("shared Unit3D type_id = %q", got)
	}
}

func TestRulesAllowHeuristicModificationButKeepSceneRenameStrict(t *testing.T) {
	t.Parallel()

	registry := trackers.NewRegistry()
	if err := registry.Register(unit3d.NewWithProfile(Profile())); err != nil {
		t.Fatalf("register VMF: %v", err)
	}

	heuristic := api.RuleSubject{
		SourcePath: "Example Movie 2026 2160p WEB-DL DDP5 1 H 265-GRP",
		Release:    api.ReleaseInfo{Group: "GRP"},
	}
	failures, err := trackers.EvaluateRulesWithRegistry(context.Background(), registry, "VMF", heuristic, api.NopLogger{})
	if err != nil {
		t.Fatalf("evaluate heuristic modification: %v", err)
	}
	if failure, ok := findFailure(failures, "modified_release"); ok {
		t.Fatalf("unexpected heuristic modified-release failure: %#v", failure)
	}

	scene := heuristic
	scene.SceneRenamed = true
	scene.SceneRenamedReason = "source does not match its original scene release name"
	failures, err = trackers.EvaluateRulesWithRegistry(context.Background(), registry, "VMF", scene, api.NopLogger{})
	if err != nil {
		t.Fatalf("evaluate scene rename: %v", err)
	}
	failure, ok := findFailure(failures, "modified_release")
	if !ok {
		t.Fatalf("expected strict scene modified-release failure, got %#v", failures)
	}
	if failure.Disposition != api.RuleDispositionStrict {
		t.Fatalf("scene modified-release disposition = %q", failure.Disposition)
	}
}

func findFailure(failures []api.RuleFailure, rule string) (api.RuleFailure, bool) {
	for _, failure := range failures {
		if failure.Rule == rule {
			return failure, true
		}
	}
	return api.RuleFailure{}, false
}
