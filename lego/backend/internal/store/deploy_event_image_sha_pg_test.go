/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package store

import (
	"context"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w37/m1121: a deploy event row carries the digest its deploy's image
// resolved to when it went live (deploys.image_sha), on the feed and by id,
// for both phases; a deploy that never went live carries none.
func TestPGServiceEventsCarryTheDeployImageDigest(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "event-image-sha")
	ctx := context.Background()
	const image = "docker.io/library/nginx:latest"
	sha := "sha256:9f86d081884c7d659a2feaa0c55ad015" + strings.Repeat("0", 32)
	app, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: "tag-only", Image: image, Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, app.FirstDeployID, DeployLive, RanImage{Ref: image, SHA: sha}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("close the first deploy live: ok=%v err=%v", ok, err)
	}
	failed, err := s.CreateDeploy(ctx, app.ID, TriggerAPI, image, 2, CommitInfo{}, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, failed.ID, DeployUpdateFailed, RanImage{}, "image pull is failing", "", "", nil); err != nil || !ok {
		t.Fatalf("close the second deploy failed: ok=%v err=%v", ok, err)
	}

	want := map[string]string{
		app.FirstDeployID + ":" + EventPhaseStarted: sha,
		app.FirstDeployID + ":" + EventPhaseEnded:   sha,
		failed.ID + ":" + EventPhaseStarted:         "",
		failed.ID + ":" + EventPhaseEnded:           "",
	}
	rows, err := s.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{Phases: []string{EventPhaseStarted, EventPhaseEnded}})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, r := range rows {
		w, ok := want[r.Key]
		if !ok {
			continue
		}
		seen++
		if r.ImageSHA != w {
			t.Errorf("ListServiceEvents %s ImageSHA = %q, want %q", r.Key, r.ImageSHA, w)
		}
		got, err := s.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, r.Key))
		if err != nil {
			t.Fatalf("GetServiceEvent(%s): %v", r.Key, err)
		}
		if got.Event.ImageSHA != w {
			t.Errorf("GetServiceEvent %s ImageSHA = %q, want %q", r.Key, got.Event.ImageSHA, w)
		}
	}
	if seen != len(want) {
		t.Fatalf("saw %d of the %d deploy event rows: %+v", seen, len(want), rows)
	}
}
