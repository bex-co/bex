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

package api

import (
	"fmt"
	"net/http"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w7/124: deploy_only ships the commit of the service's newest deploy, whatever
// became of it, as Render does (docs/render-artifacts/save-behind-a-push.md):
// on a stored build of that commit, or by building it when there is none.
// Before, it put the build that was live back.
func TestPGDeployOnlyShipsTheNewestDeploysCommit(t *testing.T) {
	surfaces := map[string]func(t *testing.T, r *earlierWork, id string, waits bool){
		"REST": func(t *testing.T, r *earlierWork, id string, waits bool) {
			status := http.StatusCreated
			if waits {
				status = http.StatusAccepted
			}
			if got := do(t, r.h, http.MethodPost, "/v1/services/"+id+"/deploys", testToken, `{"deployMode":"deploy_only"}`); got.Code != status {
				t.Fatalf("deploy_only = %d %s, want %d", got.Code, got.Body, status)
			}
		},
		"GraphQL": func(t *testing.T, r *earlierWork, id string, _ bool) {
			gql(t, r.h, fmt.Sprintf(`mutation { triggerDeploy(serviceId:%q, deployMode:"deploy_only") { id } }`, id))
		},
		"MCP": func(t *testing.T, r *earlierWork, id string, _ bool) {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": id, "deployMode": "deploy_only"})
		},
	}
	const live = 2
	cancel := func(t *testing.T, r *earlierWork, c saveCell, d store.Deploy) {
		t.Helper()
		callTool[any](t, r.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": d.ID})
	}
	// building pushes the next commit, whose deploy the operator starts building.
	building := func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int) {
		t.Helper()
		n := r.ships(t, c)
		d := c.deploys(t)[0]
		c.reportRelease(t, appv1alpha1.PhaseBuilding, d.Generation, metav1.ConditionFalse)
		return d, n
	}
	fails := func(t *testing.T, c saveCell, d store.Deploy) {
		t.Helper()
		c.reportRelease(t, appv1alpha1.PhaseFailed, d.Generation, metav1.ConditionFalse)
	}
	rollsBack := func(t *testing.T, r *earlierWork, c saveCell) store.Deploy {
		t.Helper()
		callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
		return c.start(t)
	}
	cases := []struct {
		name string
		// newest makes the newest deploy, with build 2 live, and answers it with
		// the commit it runs, and what ends it once the deploy_only waits for it.
		newest func(*testing.T, *earlierWork, saveCell) (d store.Deploy, n int, end func())
		builds bool
	}{
		{name: "is live", newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			return c.deploys(t)[0], live, nil
		}},
		{name: "still builds", builds: true, newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			d, n := building(t, r, c)
			return d, n, func() { fails(t, c, d) }
		}},
		{name: "still builds, and is canceled", builds: true, newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			d, n := building(t, r, c)
			return d, n, func() { cancel(t, r, c, d); c.settleCanceled(t) }
		}},
		{name: "was canceled while it built", builds: true, newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			d, n := building(t, r, c)
			cancel(t, r, c, d)
			c.settleCanceled(t)
			return d, n, nil
		}},
		{name: "failed its build", builds: true, newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			d, n := building(t, r, c)
			fails(t, c, d)
			return d, n, nil
		}},
		{name: "failed to build a commit that an earlier deploy built", newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			r.push(1)
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "commitId": r.commit(1)})
			d := c.deploys(t)[0]
			fails(t, c, d)
			return d, 1, nil
		}},
		{name: "is a rollback that rolls out", newest: func(t *testing.T, r *earlierWork, c saveCell) (store.Deploy, int, func()) {
			d := rollsBack(t, r, c)
			return d, 1, func() { cancel(t, r, c, d); c.settleCanceled(t) }
		}},
	}
	for _, policy := range []string{store.OverlapOverride, store.OverlapWait} {
		for on, deployOnly := range surfaces {
			t.Run(policy+", "+on, func(t *testing.T) {
				r := newEarlierWork(t, "docker")
				t.Parallel()
				if err := r.st.SetOverlappingDeployPolicy(r.ctx, r.owner, policy); err != nil {
					t.Fatal(err)
				}
				for _, tc := range cases {
					t.Run("the newest deploy "+tc.name, func(t *testing.T) {
						r.push(1)
						c := r.newService(t)
						r.push(live)
						callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
						c.deployed(t, r.image(c.name, live))
						c.autoDeployOn(t) // for this service alone
						defer gql(t, r.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:false) { id } }`, c.id))

						ahead, n, end := tc.newest(t, r, c)
						open := store.IsOpenDeployStatus(c.deploy(t, ahead.ID).Status)
						waits := open && policy == store.OverlapWait
						deployOnly(t, r, c.id, waits)
						d := c.deploys(t)[0]
						if d.ID == ahead.ID {
							t.Fatal("deploy_only opened no deploy")
						}
						switch {
						case waits:
							if d.Status != store.DeployQueued || !store.IsOpenDeployStatus(c.deploy(t, ahead.ID).Status) {
								t.Fatalf("its deploy is %s, want it waiting for the newest one", d.Status)
							}
							end()
							c.runWaiting(t, d.ID)
						case open:
							r.canceledFor(t, c.id, []store.Deploy{ahead}, d.ID)
						}

						want := r.image(c.name, n)
						if tc.builds {
							want = "builds " + r.commit(n)
						}
						if got := c.runs(c.app(t, c.id)); got != want {
							t.Fatalf("deploy_only runs %s, want %s", got, want)
						}
						if d = c.deploy(t, d.ID); (d.Repo != "") != tc.builds {
							t.Errorf("its deploy = %+v, want one that names a repository: %v", d, tc.builds)
						}
						c.live(t, d, r.image(c.name, n))
						r.named(t, c.id, d.ID, r.commit(n))
					})
				}
			})
		}
	}
}

// Under Wait a push can queue before the operator takes up the deploy ahead,
// and then records its commit only in what it asked for. A deploy_only that
// takes its place, or follows its cancel, still ships that commit.
func TestPGDeployOnlyShipsAPushThatWaited(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(fmt.Sprintf("canceled first: %v", canceled), func(t *testing.T) {
			r := newEarlierWork(t, "docker")
			t.Parallel()
			c := r.newService(t)
			c.autoDeployOn(t)
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
			ahead := c.deploys(t)[0]
			n := r.ships(t, c)
			push := c.deploys(t)[0]
			if !push.Deferred || push.Commit != "" || push.Request.CommitID != r.commit(n) {
				t.Fatalf("the push's deploy = %+v, want it waiting with its commit asked for", push)
			}
			if canceled {
				callTool[any](t, r.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": push.ID})
			}
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "deployMode": "deploy_only"})
			d := c.deploys(t)[0]
			if got := c.deploy(t, push.ID); got.Status != store.DeployCanceled {
				t.Fatalf("the push's deploy is %s, want it canceled", got.Status)
			}
			c.reportRelease(t, appv1alpha1.PhaseDeploying, ahead.Generation, metav1.ConditionFalse)
			c.adopt(t, r.image(c.name, 1))
			c.live(t, ahead, r.image(c.name, 1))
			c.runWaiting(t, d.ID)
			if got, want := c.runs(c.app(t, c.id)), "builds "+r.commit(n); got != want {
				t.Fatalf("deploy_only runs %s, want %s", got, want)
			}
			if d = c.deploy(t, d.ID); d.CommitChosen || d.Commit != r.commit(n) {
				t.Errorf("its deploy = %+v, want the push's commit, which nobody chose", d)
			}
		})
	}
}
