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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Where a push is when a save of the table below is made.
const (
	pushBuilds         = "that still builds"
	pushRolls          = "that rolls out"
	pushQueued         = "queued behind a deploy"
	pushBehindRollback = "queued behind a rollback"
	pushUnadopted      = "queued before the operator adopts the deploy ahead"
	pushNext           = "queued behind a deploy that has just ended"
)

// savesTag saves tag 1.n as the image of c, a prebuilt image.
func (r *earlierWork) savesTag(t *testing.T, c saveCell, n int) {
	t.Helper()
	var answer any
	r.rest(t, http.MethodPatch, "/v1/services/"+c.id, fmt.Sprintf(`{"image":{"ownerId":%q,"imagePath":"docker.io/library/nginx:1.%d"}}`, r.owner, n), http.StatusOK, &answer)
}

// ships deploys the next build of c, as a push does, and answers its number: a
// git push to the service's repository or its build source's, whose build then
// ends, and for a prebuilt image a new saved tag and a deploy of it.
func (r *earlierWork) ships(t *testing.T, c saveCell) int {
	t.Helper()
	switch {
	case r.service.image:
		r.pushed++
		r.savesTag(t, c, r.pushed)
		callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
	case r.service.linked:
		r.gitPush(t, "https://github.com/acme/mono")
		r.ends(t, r.newest(t))
	default:
		r.gitPush(t, "https://github.com/acme/web")
	}
	return r.pushed
}

// w7/m1097: no save loses a push that is queued or in progress. A save that
// waits for the push runs the build it leaves, and one that takes its place
// (a queued push under Wait, any under Override) runs its build or builds its
// commit, whether or not the operator had adopted the deploy ahead of it. The
// save's deploy names the push's commit, and a push it replaced reads
// superseded by it. While a build source still builds a push, no deploy of the
// service exists to lose: the save reruns the live build and the push follows.
func TestPGNoSaveDropsAPushThatIsQueuedOrInProgress(t *testing.T) {
	states := map[string][]string{
		store.OverlapWait:     {pushBuilds, pushRolls, pushQueued, pushBehindRollback, pushUnadopted, pushNext},
		store.OverlapOverride: {pushBuilds, pushRolls},
	}
	for _, service := range tableServices {
		for policy, states := range states {
			t.Run(service.name+", "+policy, func(t *testing.T) {
				r := newEarlierWork(t, service.name)
				t.Parallel()
				if err := r.st.SetOverlappingDeployPolicy(r.ctx, r.owner, policy); err != nil {
					t.Fatal(err)
				}
				type cell struct {
					saveCell
					state string
				}
				var cells []cell
				for _, save := range tableSaves {
					for _, state := range states {
						if c, ok := r.cell(t, save); ok && !(service.image && state == pushBuilds) {
							cells = append(cells, cell{c, state})
						}
					}
				}
				r.build(t, 2)
				for _, c := range cells {
					t.Run(c.save+", a push "+c.state, func(t *testing.T) { r.saveBehindAPush(t, c.saveCell, c.state, policy) })
				}
			})
		}
	}
}

func (r *earlierWork) saveBehindAPush(t *testing.T, c saveCell, state, policy string) {
	// The service runs the newest build, over its first.
	live := r.pushed
	if r.service.image {
		r.savesTag(t, c, live)
	}
	callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
	c.deployed(t, r.image(c.name, live))
	autoDeploy := func(on bool) {
		if !r.service.image {
			gql(t, r.h, fmt.Sprintf(`mutation { setAutoDeploy(id:%q, enabled:%v) { id } }`, c.id, on))
		}
	}
	// Only the service under test takes the pushes.
	autoDeploy(true)
	defer autoDeploy(false)

	// ahead is the deploy in progress when the save is made, build its build,
	// and requested the spec it runs.
	var ahead store.Deploy
	var requested appv1alpha1.AppSpec
	build := live
	opened := func(n int) {
		t.Helper()
		ahead, build, requested = c.deploys(t)[0], n, *c.app(t, c.id).Spec.DeepCopy()
	}
	rolls := func() {
		t.Helper()
		c.reportRelease(t, appv1alpha1.PhaseDeploying, ahead.Generation, metav1.ConditionFalse)
		c.adopted, c.artifact = requested, r.image(c.name, build)
	}
	ends := func() {
		t.Helper()
		rolls()
		c.live(t, ahead, r.image(c.name, build))
	}

	var push store.Deploy
	var pushed int
	switch state {
	case pushBuilds:
		if r.service.linked {
			r.gitPush(t, "https://github.com/acme/mono")
			b := r.newest(t)
			saved := r.save(t, &c)
			r.runsBuild(t, c, saved, live)
			r.ends(t, b)
			r.runsBuild(t, c, c.deploy(t, r.deployOf(t, c, b)), b.n)
			return
		}
		pushed = r.ships(t, c)
		opened(pushed)
		push = ahead
		c.reportRelease(t, appv1alpha1.PhaseBuilding, ahead.Generation, metav1.ConditionFalse)
	case pushRolls:
		pushed = r.ships(t, c)
		opened(pushed)
		push = ahead
		rolls()
	default:
		if state == pushBehindRollback {
			callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
			opened(1)
			autoDeploy(true)
		} else {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
			opened(live)
		}
		unadopted := state == pushUnadopted || state == pushNext
		if !unadopted {
			rolls()
		}
		pushed = r.ships(t, c)
		push = c.deploys(t)[0]
		if push.ID == ahead.ID || push.Status != store.DeployQueued || (unadopted && !push.Deferred) {
			t.Fatalf("the push's deploy = %+v, want it queued", push)
		}
		if state == pushNext {
			ends()
		}
	}

	saved := r.save(t, &c)
	if saved.ID == push.ID || saved.ID == ahead.ID {
		t.Fatal("the save opened no deploy")
	}
	if replaced := c.deploy(t, push.ID); push.ID != ahead.ID || policy == store.OverlapOverride {
		if replaced.Status != store.DeployCanceled {
			t.Errorf("the push's deploy is %s, want the save's to take its place", replaced.Status)
		}
		r.canceledFor(t, c.id, []store.Deploy{push}, saved.ID)
	} else if !store.IsOpenDeployStatus(replaced.Status) || saved.Status != store.DeployQueued {
		t.Fatalf("the push is %s and the save's deploy %s, want the save waiting for it", replaced.Status, saved.Status)
	}
	if policy == store.OverlapWait && state != pushNext {
		if d := c.deploy(t, ahead.ID); !store.IsOpenDeployStatus(d.Status) {
			t.Fatalf("the save left the deploy ahead %s (%s), want it in progress", d.Status, d.CancelReason)
		}
		ends()
	}
	if c.deploy(t, saved.ID).Deferred {
		c.runWaiting(t, saved.ID)
	}
	runs := c.runs(c.app(t, c.id))
	if got := sequenceBuild(runs); got != pushed {
		t.Fatalf("the save runs %s, build %d; want the push's build %d", runs, got, pushed)
	}
	c.live(t, c.deploy(t, saved.ID), r.image(c.name, pushed))
	named := r.commit(pushed)
	if r.service.image {
		named = runs
	}
	r.named(t, c.id, saved.ID, named)
}

// w7/m1097: a save that takes the place of any other waiting deploy of code
// ships that one's too: a manual deploy of a chosen commit, which stays chosen,
// an imageUrl deploy, and a rebuild; and a second save keeps what the first one
// carries. A waiting rollback or Restart brings no code of its own, so the save
// runs what the deploy ahead leaves.
func TestPGASaveShipsTheDeployWhosePlaceItTakes(t *testing.T) {
	const live, next = 2, 3
	for _, tc := range []struct {
		name, service string
		queue         func(*testing.T, *earlierWork, saveCell)
		runs          int
		chosen        bool
	}{
		{"a push", "docker", func(t *testing.T, r *earlierWork, c saveCell) { r.ships(t, c) }, next, false},
		{"a deploy of a chosen commit", "docker", func(t *testing.T, r *earlierWork, c saveCell) {
			r.push(next)
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "commitId": r.commit(next)})
		}, next, true},
		{"a rebuild", "docker", func(t *testing.T, r *earlierWork, c saveCell) {
			r.push(next)
			gql(t, r.h, fmt.Sprintf(`mutation { patchServiceEnvironment(serviceId:%q, saveMode:"rebuild", envVars:[{key:"R", value:"1"}]) { rolledOut } }`, c.id))
		}, next, false},
		{"an imageUrl deploy", "image", func(t *testing.T, r *earlierWork, c saveCell) {
			callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id, "imageUrl": "docker.io/library/nginx:2.3"})
		}, next, false},
		{"a rollback", "docker", func(t *testing.T, r *earlierWork, c saveCell) {
			callTool[any](t, r.session, "rollback_deploy", map[string]any{"serviceId": c.id, "deployId": c.first.ID})
		}, live, false},
		{"a Restart", "docker", func(t *testing.T, r *earlierWork, c saveCell) {
			callTool[any](t, r.session, "restart_service", map[string]any{"serviceId": c.id})
		}, live, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newEarlierWork(t, tc.service)
			t.Parallel()
			c, _ := r.cell(t, tableSaveNamed(saveEnv))
			r.build(t, live)
			deploy := func() {
				t.Helper()
				if r.service.image {
					r.savesTag(t, c, live)
				}
				callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
			}
			deploy()
			c.deployed(t, r.image(c.name, live))
			if !r.service.image {
				c.autoDeployOn(t)
			}
			deploy()
			ahead, requested := c.deploys(t)[0], *c.app(t, c.id).Spec.DeepCopy()
			tc.queue(t, r, c)
			if queued := c.deploys(t)[0]; queued.ID == ahead.ID || !queued.Deferred {
				t.Fatalf("the newest deploy = %+v, want one that waits", queued)
			}

			first := r.save(t, &c)
			setting := c
			setting.save, setting.mutation = saveSetting, tableSaveNamed(saveSetting).mutation
			saved := r.save(t, &setting)
			if d := c.deploy(t, first.ID); saved.ID == first.ID || d.Status != store.DeployCanceled {
				t.Fatalf("the first save's deploy = %+v, want the second's %s in its place", d, saved.ID)
			}
			c.reportRelease(t, appv1alpha1.PhaseDeploying, ahead.Generation, metav1.ConditionFalse)
			c.adopted, c.artifact = requested, r.image(c.name, live)
			c.live(t, ahead, r.image(c.name, live))
			if d := c.deploy(t, saved.ID); d.Deferred {
				c.runWaiting(t, saved.ID)
			}
			if runs := c.runs(c.app(t, c.id)); sequenceBuild(runs) != tc.runs {
				t.Fatalf("the save runs %s, want build %d", runs, tc.runs)
			}
			d := c.deploy(t, saved.ID)
			if d.CommitChosen != tc.chosen || d.Trigger != store.TriggerSettingsChange {
				t.Errorf("the save's deploy = %+v, want a setting's, its commit chosen: %v", d, tc.chosen)
			}
			a := c.app(t, c.id)
			if got := a.Spec.MaxShutdownDelaySeconds; got == nil || a.Spec.EnvFromSecret == "" {
				t.Errorf("the release carries delay %v and environment %q, want both saves", got, a.Spec.EnvFromSecret)
			}
		})
	}
}

// w7/118: a save made while a push is in progress waits for it, and runs what
// one made after it runs. Once the push was canceled that is the build that was
// live, except that a setting that has to build builds the pinned commit. When
// it failed, a setting still ships its code, which may need the setting, also
// when an environment save took the waiting setting's place.
func TestPGASaveBehindAPushRunsWhatTheCancelLeaves(t *testing.T) {
	const (
		whileBuilding = "canceled while it builds"
		whileRolling  = "canceled while it rolls out"
		failed        = "failed"
		live, pushed  = 2, 3
	)
	for _, service := range tableServices {
		for _, ends := range []string{whileBuilding, whileRolling, failed} {
			t.Run(service.name+", a push "+ends, func(t *testing.T) {
				r := newEarlierWork(t, service.name)
				t.Parallel()
				type cell struct {
					saveCell
					then string // the save that takes the first one's place
				}
				var cells []cell
				for _, save := range tableSaves {
					if c, ok := r.cell(t, save); ok {
						cells = append(cells, cell{c, ""})
					}
				}
				c, _ := r.cell(t, tableSaveNamed(saveSetting))
				cells = append(cells, cell{c, saveEnv})
				r.build(t, live)
				for _, c := range cells {
					if service.image {
						r.savesTag(t, c.saveCell, live)
					}
					callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
					c.deployed(t, r.image(c.name, live))
					if !service.image {
						c.autoDeployOn(t)
					}
				}
				r.build(t, pushed)
				for _, c := range cells {
					t.Run(strings.TrimSuffix(c.save+", then "+c.then, ", then "), func(t *testing.T) {
						if service.image {
							r.savesTag(t, c.saveCell, pushed)
						}
						callTool[any](t, r.session, "trigger_deploy", map[string]any{"serviceId": c.id})
						push := c.deploys(t)[0]
						if ends == whileBuilding {
							c.reportRelease(t, appv1alpha1.PhaseBuilding, push.Generation, metav1.ConditionFalse)
						} else {
							push = c.start(t)
							c.adopt(t, r.image(c.name, pushed))
						}
						saved := r.save(t, &c.saveCell)
						if c.then != "" {
							env := c.saveCell
							env.save, env.mutation = c.then, tableSaveNamed(c.then).mutation
							saved = r.save(t, &env)
						}
						if saved.ID == push.ID || !saved.Deferred {
							t.Fatalf("the save's deploy = %+v, want one that waits for the push", saved)
						}
						want := store.DeployCanceled
						if ends == failed {
							want = store.DeployUpdateFailed
							c.reportRelease(t, appv1alpha1.PhaseFailed, push.Generation, metav1.ConditionFalse)
						} else {
							callTool[any](t, r.session, "cancel_deploy", map[string]any{"serviceId": c.id, "deployId": push.ID})
							c.settleCanceled(t)
						}
						if d := c.deploy(t, push.ID); d.Status != want {
							t.Fatalf("the push is %s (%s), want it %s", d.Status, d.CancelReason, want)
						}
						c.runWaiting(t, saved.ID)

						build := live
						if setting := c.save == saveSetting || c.save == saveStarts; c.save == saveBuilds || (setting && ends == failed) {
							build = pushed
						}
						runs := c.runs(c.app(t, c.id))
						if got := sequenceBuild(runs); got != build {
							t.Fatalf("the save runs %s, build %d; want build %d", runs, got, build)
						}
						r.ran(t, c.saveCell, saved, build, runs)
					})
				}
			})
		}
	}
}
