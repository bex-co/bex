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
	"time"
)

// w41/m5: a rollback rule reads a build's age and runtime off the first of the
// service's deploys that ran it, since a deploy that reused the build (a
// configuration-only deploy, a restart, a rollback) records neither. A deploy
// runs a digest by its image.sha or by the digest its resolved reference pins.
// w41/016: the build's plan is that first deploy's too, even when it recorded
// none, since a later deploy that reused the build ran the plan of its day.
func TestPGBuildOriginsReadTheFirstDeployOfEachDigest(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "build-origins")
	ctx := context.Background()
	digestA := "sha256:" + strings.Repeat("a", 64)
	digestB := "sha256:" + strings.Repeat("b", 64)
	const repo = "zot.bex-registry.svc:5000/ws/web"
	app, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: "origins", Repo: "https://github.com/a/app", Port: 8080, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	live := func(id string, ran RanImage) {
		t.Helper()
		if ok, err := s.TransitionDeploy(ctx, id, DeployLive, ran, "", "", "", nil); err != nil || !ok {
			t.Fatalf("close %s live: ok=%v err=%v", id, ok, err)
		}
	}
	deploy := func(generation int64) Deploy {
		t.Helper()
		d, err := s.CreateDeploy(ctx, app.ID, TriggerAPI, "", generation, CommitInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	// The build of A, recorded with no runtime (a row from before deploys
	// recorded one); a deploy that reused it by its resolved reference alone,
	// recording node; and B's build, by its image.sha alone.
	live(app.FirstDeployID, RanImage{Ref: repo + ":gen-1@" + digestA, SHA: digestA})
	reused := deploy(2)
	live(reused.ID, RanImage{Ref: repo + ":gen-1@" + digestA})
	other := deploy(3)
	live(other.ID, RanImage{Ref: repo + ":gen-3", SHA: digestB})
	built := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for id, row := range map[string]struct {
		at            time.Time
		runtime, plan string
	}{
		app.FirstDeployID: {built, "", ""},
		reused.ID:         {built.Add(48 * time.Hour), "node", "starter"},
		other.ID:          {built.Add(72 * time.Hour), "docker", "free"},
	} {
		if _, err := pool.Exec(ctx, `UPDATE deploys SET created_at = $2, runtime = $3, plan = $4 WHERE id = $1`, id, row.at, row.runtime, row.plan); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.BuildOrigins(ctx, app.ID, []string{digestA, digestB, "sha256:" + strings.Repeat("c", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if a := got[digestA]; !a.FirstDeployedAt.Equal(built) || a.Runtime != "node" || a.Plan != "" {
		t.Errorf("A's origin = %+v, want its first deploy's creation and no plan, and the first runtime recorded, node", a)
	}
	if b := got[digestB]; !b.FirstDeployedAt.Equal(built.Add(72*time.Hour)) || b.Runtime != "docker" || b.Plan != "free" {
		t.Errorf("B's origin = %+v, want its only deploy's", b)
	}
	if _, ok := got["sha256:"+strings.Repeat("c", 64)]; ok {
		t.Error("a digest no deploy ran has an origin")
	}
	if none, err := s.BuildOrigins(ctx, app.ID, nil); err != nil || len(none) != 0 {
		t.Errorf("BuildOrigins(no digests) = %v, %v; want none", none, err)
	}
}
