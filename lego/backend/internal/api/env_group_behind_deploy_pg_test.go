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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// groupDeployPG is a service on buildSourcePG and the environment groups it
// links, with the operator's part of a deploy in flight played step by step.
type groupDeployPG struct {
	*buildSourcePG
	id string
}

func (f groupDeployPG) deploys(t *testing.T) []store.Deploy {
	t.Helper()
	rows, err := f.st.ListDeploys(f.ctx, f.id, store.DeployFilter{})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func (f groupDeployPG) deploy(t *testing.T, id string) store.Deploy {
	t.Helper()
	rows := f.deploys(t)
	i := slices.IndexFunc(rows, func(d store.Deploy) bool { return d.ID == id })
	if i < 0 {
		t.Fatalf("deploy %s is not among %+v", id, rows)
	}
	return rows[i]
}

// report is the operator reporting phase for the release it runs, and the
// control plane recording it.
func (f groupDeployPG) report(t *testing.T, phase appv1alpha1.AppPhase) {
	t.Helper()
	f.reportRelease(t, phase, f.app(t, f.id).Generation, metav1.ConditionFalse)
}

// settleCanceled is the operator settling a canceled release on the one that
// still serves.
func (f groupDeployPG) settleCanceled(t *testing.T) {
	t.Helper()
	served, _ := appv1alpha1.RevisionGeneration(f.app(t, f.id).Status.ActiveRevision)
	f.reportRelease(t, appv1alpha1.PhaseRunning, served, metav1.ConditionTrue)
}

func (f groupDeployPG) reportRelease(t *testing.T, phase appv1alpha1.AppPhase, release int64, ready metav1.ConditionStatus) {
	t.Helper()
	a := f.app(t, f.id)
	a.Status.Phase, a.Status.ReleaseGeneration, a.Status.ObservedGeneration = phase, release, a.Generation
	meta.SetStatusCondition(&a.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: ready, Reason: string(phase), ObservedGeneration: a.Generation,
	})
	if err := f.cl.Update(f.ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := f.rec.ReconcileOnce(f.ctx); err != nil {
		t.Fatal(err)
	}
}

// start is the operator adopting the newest deploy, which it then rolls out.
func (f groupDeployPG) start(t *testing.T) store.Deploy {
	t.Helper()
	f.report(t, appv1alpha1.PhaseDeploying)
	d := f.deploys(t)[0]
	if d.Status != store.DeployUpdateInProgress {
		t.Fatalf("the newest deploy = %+v, want it in progress", d)
	}
	return d
}

// runWaiting runs the deferred-deploy worker until deploy id has its release.
func (f groupDeployPG) runWaiting(t *testing.T, id string) {
	t.Helper()
	ctx, stop := context.WithTimeout(f.ctx, 20*time.Second)
	defer stop()
	done := make(chan struct{})
	worker := *f.srv.DeferredDeploys
	worker.Interval = 20 * time.Millisecond
	go func() { defer close(done); worker.Run(ctx) }()
	for d := f.deploy(t, id); d.Deferred && ctx.Err() == nil; d = f.deploy(t, id) {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	<-done
	if d := f.deploy(t, id); d.Status != store.DeployCreated || d.Generation == 0 {
		t.Fatalf("the waiting deploy = %+v, want its release opened", d)
	}
}

// w34-routine/646: a change to a linked environment group behind a deploy in
// progress waits for it, whatever that deploy runs, and then runs the image it
// left live with the group's new configuration: the new one, or the older one
// when that deploy failed. It selected the image live at the save, so it
// replaced a new image, or a rollback, with the older version.
func TestPGAGroupChangeWaitsForTheDeployInProgress(t *testing.T) {
	f := newBuildSourcePG(t, func(d *Deps) { d.EnvGroupsStore, d.Secrets = d.Store.(*store.PGStore), newMemSecretStore() })
	digest := func(n int) string {
		return "docker.io/library/nginx@sha256:" + strings.Repeat(fmt.Sprint(n), 64)
	}
	const saved, next = "docker.io/library/nginx:1.27", "docker.io/library/nginx:1.28"

	inProgress := []struct {
		name string
		// start opens the deploy in progress on a service whose first deploy
		// ran digest 1, and answers the digest live before it and its own.
		start func(t *testing.T, s groupDeployPG, first store.Deploy) (live, runs string)
	}{
		{"an imageUrl deploy", func(t *testing.T, s groupDeployPG, _ store.Deploy) (string, string) {
			callTool[any](t, s.session, "trigger_deploy", map[string]any{"serviceId": s.id, "imageUrl": next})
			return digest(1), digest(2)
		}},
		{"a deploy of a changed saved image", func(t *testing.T, s groupDeployPG, _ store.Deploy) (string, string) {
			var answer any
			s.rest(t, http.MethodPatch, "/v1/services/"+s.id, fmt.Sprintf(`{"image":{"ownerId":%q,"imagePath":%q}}`, s.owner, next), http.StatusOK, &answer)
			callTool[any](t, s.session, "trigger_deploy", map[string]any{"serviceId": s.id})
			return digest(1), digest(2)
		}},
		{"a rollback", func(t *testing.T, s groupDeployPG, first store.Deploy) (string, string) {
			callTool[any](t, s.session, "trigger_deploy", map[string]any{"serviceId": s.id, "imageUrl": next})
			s.serve(t, s.id, digest(2))
			callTool[any](t, s.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": first.ID})
			return digest(2), digest(1)
		}},
	}
	writes := []struct {
		name    string
		trigger string
		linked  bool // the group is linked before the write
		write   func(t *testing.T, s groupDeployPG, group, name string)
		links   bool // and after its deploy
	}{
		{"a variable", store.TriggerConfigChange, true, func(t *testing.T, s groupDeployPG, group, _ string) {
			callTool[any](t, s.session, "set_env_group_var", map[string]any{"id": group, "key": "A", "value": "2"})
		}, true},
		{"a link", store.TriggerConfigChange, false, func(t *testing.T, s groupDeployPG, group, _ string) {
			callTool[any](t, s.session, "link_env_group", map[string]any{"id": group, "serviceId": s.id})
		}, true},
		{"an unlink", store.TriggerConfigChange, true, func(t *testing.T, s groupDeployPG, group, _ string) {
			callTool[any](t, s.session, "unlink_env_group", map[string]any{"id": group, "serviceId": s.id})
		}, false},
		{"a Blueprint's link", store.TriggerBlueprintSync, false, func(t *testing.T, s groupDeployPG, _, name string) {
			image := s.app(t, s.id).Spec.Image
			body, _ := json.Marshal(map[string]string{"ownerId": s.owner, "bexYaml": fmt.Sprintf(
				"services:\n- type: web\n  name: %s\n  plan: free\n  runtime: image\n  image:\n    url: %s\n  envVars:\n  - fromGroup: group-%s\n", name, image, name)})
			var applied any
			s.rest(t, http.MethodPost, "/v1/blueprints/deploy", string(body), http.StatusOK, &applied)
		}, true},
	}

	n := 0
	for _, ahead := range inProgress {
		for _, w := range writes {
			for _, fails := range []bool{false, true} {
				n++
				name := fmt.Sprintf("behind-%d", n)
				t.Run(fmt.Sprintf("%s behind %s, failed %v", w.name, ahead.name, fails), func(t *testing.T) {
					var created struct {
						Service struct {
							ID string `json:"id"`
						} `json:"service"`
					}
					f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service","image":{"ownerId":%q,"imagePath":%q},"serviceDetails":{"plan":"free","runtime":"image"}}`,
						f.owner, name, f.owner, saved), http.StatusCreated, &created)
					s := groupDeployPG{f, created.Service.ID}
					group := callTool[struct {
						ID string `json:"id"`
					}](t, f.session, "create_env_group", map[string]any{"name": "group-" + name, "envVars": []map[string]any{{"key": "A", "value": "1"}}}).ID
					f.serve(t, s.id, digest(1))
					if w.linked {
						callTool[any](t, f.session, "link_env_group", map[string]any{"id": group, "serviceId": s.id})
						f.serve(t, s.id, digest(1))
					}
					live, runs := ahead.start(t, s, s.deploys(t)[0])
					first := s.start(t)
					released := s.app(t, s.id)

					w.write(t, s, group, name)
					waiting := s.deploys(t)[0]
					if waiting.ID == first.ID || waiting.Status != store.DeployQueued || waiting.Trigger != w.trigger {
						t.Fatalf("the group's deploy = %+v, want a %s deploy queued behind %s", waiting, w.trigger, first.ID)
					}
					if a := s.app(t, s.id); a.Generation != released.Generation {
						t.Fatalf("the change released %+v over the deploy in progress", a.Spec.ReleaseConfig)
					}

					want := runs
					if fails {
						want = live
						s.report(t, appv1alpha1.PhaseFailed)
						if d := s.deploy(t, first.ID); d.Status != store.DeployUpdateFailed {
							t.Fatalf("the deploy in progress = %+v, want it failed", d)
						}
					} else {
						f.serve(t, s.id, runs)
						if d := s.deploy(t, first.ID); d.Status != store.DeployLive {
							t.Fatalf("the deploy in progress = %+v, want it live", d)
						}
					}
					s.runWaiting(t, waiting.ID)
					a := s.app(t, s.id)
					if ref := a.ActiveReleaseConfig(); ref == nil || ref.Image != want {
						t.Fatalf("the group's deploy selects %+v, want %s, which is live", ref, want)
					}
					env, _ := rollout.EffectiveGroupSecrets(a)
					if mounts := slices.Contains(a.Spec.EnvFromSecrets, group+"-env"); mounts != w.links || slices.Contains(env, group+"-env") != w.links {
						t.Fatalf("its release mounts the group: %v (staged %v), want %v", mounts, env, w.links)
					}
					f.serve(t, s.id, want)
					if d := s.deploy(t, waiting.ID); d.Status != store.DeployLive || d.Trigger != w.trigger || d.Image != want {
						t.Fatalf("the group's deploy = %+v, want it live on %s", d, want)
					}
				})
			}
		}
	}
}

// The same on a service built from its repository: the group's deploy reruns
// the build the deploy in progress leaves, with no build of its own. Behind a
// second deploy already waiting with a newer commit it takes that one's place
// and builds its commit, which would otherwise never ship.
func TestPGAGroupChangeOnARepositoryKeepsTheNewestCommit(t *testing.T) {
	f := newBuildSourcePG(t, func(d *Deps) { d.EnvGroupsStore, d.Secrets = d.Store.(*store.PGStore), newMemSecretStore() })
	build := func(n int) string {
		return fmt.Sprintf("zot.bex-registry.svc:5000/%s/repo:gen-%d@sha256:%s", f.owner, n, strings.Repeat(fmt.Sprint(n), 64))
	}
	commit := func(n int) string { return strings.Repeat(fmt.Sprint(n), 40) }
	push := func(n int) {
		resolver := fixedCommitResolver{commit: store.CommitInfo{Hash: commit(n), Message: "ship"}}
		f.srv.Apps.Commits, f.srv.Deploys.Commits = resolver, resolver
	}
	push(1)
	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":"repo","repo":"https://github.com/acme/web","branch":"main","autoDeploy":"yes","type":"web_service","serviceDetails":{"plan":"free","runtime":"docker"}}`,
		f.owner), http.StatusCreated, &created)
	s := groupDeployPG{f, created.Service.ID}
	f.serve(t, s.id, build(1))
	group := callTool[struct {
		ID string `json:"id"`
	}](t, f.session, "create_env_group", map[string]any{"name": "shared", "envVars": []map[string]any{{"key": "A", "value": "1"}}, "serviceIds": []string{s.id}}).ID
	f.serve(t, s.id, build(1))
	deploy := func(n int) {
		t.Helper()
		push(n)
		callTool[any](t, f.session, "trigger_deploy", map[string]any{"serviceId": s.id})
	}
	change := func(value string) store.Deploy {
		t.Helper()
		callTool[any](t, f.session, "set_env_group_var", map[string]any{"id": group, "key": "A", "value": value})
		d := s.deploys(t)[0]
		if d.Trigger != store.TriggerConfigChange || d.Status != store.DeployQueued {
			t.Fatalf("the group's deploy = %+v, want it queued", d)
		}
		return d
	}

	deploy(2)
	s.start(t)
	waiting := change("2")
	f.serve(t, s.id, build(2))
	s.runWaiting(t, waiting.ID)
	if ref := s.app(t, s.id).ActiveReleaseConfig(); ref == nil || ref.Image != build(2) {
		t.Fatalf("the group's deploy selects %+v, want the build that went live, %s", ref, build(2))
	}
	f.serve(t, s.id, build(2))
	if d := s.deploy(t, waiting.ID); d.Status != store.DeployLive || d.Commit != commit(2) {
		t.Fatalf("the group's deploy = %+v, want it live on %s", d, commit(2))
	}

	deploy(3)
	s.start(t)
	deploy(4)
	replaced := s.deploys(t)[0]
	next := change("3")
	if d := s.deploy(t, replaced.ID); d.Status != store.DeployCanceled || replaced.Commit != commit(4) || next.Deferred {
		t.Fatalf("the waiting deploy = %+v, the group's %+v; want the group's release in its place", d, next)
	}
	if a := s.app(t, s.id); a.ActiveReleaseConfig() != nil || a.Spec.BuildCommit != commit(4) || next.Commit != commit(4) {
		t.Fatalf("the group's release selects %+v and builds %q for %+v, want commit %s built", a.ActiveReleaseConfig(), a.Spec.BuildCommit, next, commit(4))
	}
}
