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

package deploys

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rollback_runtime_test.go is w41/m5/t004. Render's rollback eligibility (read
// 2026-12-21): "The service's current runtime (Node.js, Docker, etc.) matches
// the runtime used by the target deploy." bex let a service that changed its
// runtime roll back onto a build its current runtime cannot run.

// builtDeploy records a deploy of appID built with runtime ("" for none) that
// went live on resolved.
func builtDeploy(t *testing.T, ds *fakeStore, runtime string, generation int64, resolved string) store.Deploy {
	t.Helper()
	ctx := store.WithDeployRuntime(context.Background(), runtime)
	d, err := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, "", generation, store.CommitInfo{Hash: "7e9ae1d5bf898167b01d5fad9327d8d08daabc03"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(context.Background(), d.ID, store.DeployLive, resolved); err != nil || !won {
		t.Fatalf("close %s live: won=%v err=%v", d.ID, won, err)
	}
	return mustDeploy(t, ds, "srv-1", d.ID)
}

// runtimeHistory is a repository service with auto-deploy on that built
// node, then reused that build in a configuration-only deploy, then switched
// to runtime docker, whose build is live.
func runtimeHistory(t *testing.T) (svc *Service, ds *fakeStore, node, reused, docker store.Deploy) {
	t.Helper()
	ds = newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Image, app.Spec.Repo, app.Spec.Runtime, app.Spec.AutoDeploy = "", "https://github.com/a/app", "docker", true
	node = builtDeploy(t, ds, "node", 1, clusterRepo+":gen-1@"+digestOld)
	reused = builtDeploy(t, ds, "", 2, clusterRepo+":gen-1@"+digestOld)
	docker = builtDeploy(t, ds, "docker", 3, clusterRepo+":gen-3@"+digestLive)
	app.Status.Image = clusterRepo + ":gen-3@" + digestLive
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 3, Digest: digestLive}
	svc, _ = newService(ds, app)
	recordLiveReleases(t, svc)
	return svc, ds, node, reused, docker
}

// setRuntime saves runtime on web, as a runtime change does.
func setRuntime(t *testing.T, svc *Service, runtime string) {
	t.Helper()
	app := getApp(t, svc.Client, "web")
	app.Spec.Runtime = runtime
	if err := svc.Client.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
}

// runtimeChangedByID is each listed deploy's RuntimeChanged, which Get and
// GraphQL's runtimeChanged agree with.
func runtimeChangedByID(t *testing.T, svc *Service) map[string]bool {
	t.Helper()
	rows, err := svc.List(context.Background(), "web", ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	resolve := deployGQLType.Fields()["runtimeChanged"].Resolve
	changed := map[string]bool{}
	for _, r := range rows {
		changed[r.ID] = r.RuntimeChanged
		if got, err := resolve(graphql.ResolveParams{Source: r}); err != nil || got != r.RuntimeChanged {
			t.Errorf("deploy %s: runtimeChanged = %v (err %v) with RuntimeChanged %v", r.ID, got, err, r.RuntimeChanged)
		}
		if one, err := svc.Get(context.Background(), "web", r.ID); err != nil || one.RuntimeChanged != r.RuntimeChanged {
			t.Errorf("Get(%s) RuntimeChanged = %v (err %v), List says %v", r.ID, one.RuntimeChanged, err, r.RuntimeChanged)
		}
		if r.RuntimeChanged && r.BuildGone {
			t.Errorf("deploy %s: a build of another runtime reads as gone", r.ID)
		}
	}
	return changed
}

// A service switched from Node to Docker rolls back to neither its Node build
// nor the configuration-only deploy that reused it, on any surface. The
// refusal names both runtimes, opens no deploy and leaves auto-deploy on.
func TestARollbackToADeployBuiltForAnotherRuntimeIsRefused(t *testing.T) {
	for _, surface := range rollbackSurfaces() {
		t.Run(surface.name, func(t *testing.T) {
			svc, ds, node, reused, _ := runtimeHistory(t)
			for _, target := range []store.Deploy{node, reused} {
				before, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{Limit: 50})
				accepted, body := surface.roll(t, svc, target.ID)
				if accepted {
					t.Fatalf("rollback to %s, built for Node, was accepted", target.ID)
				}
				for _, want := range []string{target.ID, "built for Node", "runtime is now Docker"} {
					if !strings.Contains(body, want) {
						t.Errorf("refusal %q does not say %q", body, want)
					}
				}
				if after, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
					t.Fatalf("the refused rollback added a deploy row: %d, was %d", len(after), len(before))
				}
				got := getApp(t, svc.Client, "web")
				if !got.Spec.AutoDeploy || got.Spec.ReleaseConfig != nil {
					t.Fatalf("the refused rollback turned auto-deploy off (%v) or selected a release (%+v)", got.Spec.AutoDeploy, got.Spec.ReleaseConfig)
				}
			}
		})
	}
	svc, _, node, reused, docker := runtimeHistory(t)
	_, err := svc.Rollback(context.Background(), "web", node.ID)
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "Deploy its commit again instead") {
		t.Fatalf("refusal = %v, want a 409 saying to deploy its commit again", err)
	}
	if changed := runtimeChangedByID(t, svc); !changed[node.ID] || !changed[reused.ID] || changed[docker.ID] {
		t.Errorf("RuntimeChanged = %v, want both deploys of the Node build marked", changed)
	}
}

// deployActions counts no deploy built for another runtime as a target, and
// counts one that matches.
func TestDeployActionsCountNoDeployOfAnotherRuntime(t *testing.T) {
	svc, ds, _, _, _ := runtimeHistory(t)
	if pre := rollbackPrecondition(t, svc, "web"); pre != core.PrecondNoEligibleRollbackTarget {
		t.Errorf("with every replaced deploy built for Node: rollback precondition = %q, want no_eligible_rollback_target", pre)
	}
	newer := builtDeploy(t, ds, "docker", 4, clusterRepo+":gen-4@"+digestPrev)
	app := getApp(t, svc.Client, "web")
	app.Status.Image = newer.ResolvedImage
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 4, Digest: digestPrev}
	if err := svc.Client.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	if pre := rollbackPrecondition(t, svc, "web"); pre != "" {
		t.Errorf("with a replaced Docker deploy: rollback precondition = %q, want none", pre)
	}
}

// Switching back to Node makes the Node build a target again, and the Docker
// build the one of another runtime.
func TestSwitchingTheRuntimeBackRestoresItsBuilds(t *testing.T) {
	svc, _, node, reused, docker := runtimeHistory(t)
	setRuntime(t, svc, "node")
	if changed := runtimeChangedByID(t, svc); changed[node.ID] || changed[reused.ID] || !changed[docker.ID] {
		t.Errorf("RuntimeChanged = %v, want only the Docker deploy marked", changed)
	}
	if _, err := svc.Rollback(context.Background(), "web", node.ID); err != nil {
		t.Fatalf("rollback to the Node build after switching back to Node: %v", err)
	}
}

// Nothing is refused on a guess: a deploy whose build recorded no runtime,
// itself or through the deploy that built it, is a target whatever the
// service runs now, as is any deploy of a service whose runtime is unknown.
func TestADeployWithNoRecordedRuntimeIsNotRefused(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Image, app.Spec.Repo, app.Spec.Runtime = "", "https://github.com/a/app", "docker"
	unrecorded := builtDeploy(t, ds, "", 1, clusterRepo+":gen-1@"+digestOld)
	builtDeploy(t, ds, "docker", 2, clusterRepo+":gen-2@"+digestLive)
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 2, Digest: digestLive}
	svc, _ := newService(ds, app)
	recordLiveReleases(t, svc)
	if changed := runtimeChangedByID(t, svc); changed[unrecorded.ID] {
		t.Error("a deploy with no recorded runtime reads as built for another runtime")
	}
	if _, err := svc.Rollback(context.Background(), "web", unrecorded.ID); err != nil {
		t.Fatalf("rollback to a deploy with no recorded runtime: %v", err)
	}

	// A service whose runtime bex cannot name refuses none either.
	svc, _, node, _, _ := runtimeHistory(t)
	app = getApp(t, svc.Client, "web")
	app.Spec.Runtime, app.Spec.Builder = "", "buildpack"
	if err := svc.Client.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	if got := core.EffectiveRuntime(app.Spec, app.Spec.Type); got != "" {
		t.Fatalf("fixture: effective runtime %q, want none", got)
	}
	if _, err := svc.Rollback(context.Background(), "web", node.ID); err != nil {
		t.Fatalf("rollback on a service with no known runtime: %v", err)
	}
}

// A runtime is compared without regard to case, and named as Render names it.
func TestRuntimeNames(t *testing.T) {
	a := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Repo: "https://github.com/a/app", Runtime: "Node"}}
	if got := otherRuntime(a, store.Deploy{Runtime: "node"}, nil); got != "" {
		t.Errorf("node against Node = %q, want a match", got)
	}
	for runtime, want := range map[string]string{"node": "Node", "python": "Python 3", "docker": "Docker", "image": "Image", "deno": "deno"} {
		if got := runtimeName(runtime); got != want {
			t.Errorf("runtimeName(%q) = %q, want %q", runtime, got, want)
		}
	}
}
