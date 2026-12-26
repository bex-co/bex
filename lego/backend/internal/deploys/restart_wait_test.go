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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deferringStore adds the Wait-policy capabilities PGStore has to fakeStore.
type deferringStore struct {
	*fakeStore
	requests map[string]store.DeferredRequest
}

func newDeferringStore() deferringStore {
	return deferringStore{fakeStore: newFakeStore(), requests: map[string]store.DeferredRequest{}}
}

func (f deferringStore) CreateDeferredDeploy(ctx context.Context, d store.Deploy, req store.DeferredRequest) (store.Deploy, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	busy := false
	for _, o := range f.byApp[d.AppID] {
		busy = busy || (store.IsOpenDeployStatus(o.Status) && !o.OverlapPending)
	}
	if !busy {
		return store.Deploy{}, false, nil
	}
	for i, o := range f.byApp[d.AppID] {
		if o.Status == store.DeployQueued && o.OverlapPending {
			f.byApp[d.AppID][i].Status, f.byApp[d.AppID][i].OverlapPending = store.DeployCanceled, false
		}
	}
	f.nextID++
	d.ID, d.Status, d.OverlapPending, d.Deferred, d.CreatedAt = fmt.Sprintf("dep-%d", f.nextID), store.DeployQueued, true, true, time.Now()
	if f.mintIDs {
		d.ID = ids.New(ids.Deploy)
	}
	d.BuildDeployScope = cmp.Or(d.BuildDeployScope, req.BuildDeployScope, store.BuildDeployScopeFrom(ctx))
	if req.BuildDeployScope == "" {
		req.BuildDeployScope = d.BuildDeployScope
	}
	f.requests[d.ID] = req
	f.byApp[d.AppID] = append([]store.Deploy{d}, f.byApp[d.AppID]...)
	return d, true, nil
}

func (f deferringStore) ListDeferredDeploys(_ context.Context, _ int) ([]store.DeferredDeploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.DeferredDeploy
	for appID, rows := range f.byApp {
		for _, d := range rows {
			if !d.Deferred || d.Status != store.DeployQueued {
				continue
			}
			ready := true
			for _, o := range f.byApp[appID] {
				if o.ID != d.ID && store.IsOpenDeployStatus(o.Status) && !o.OverlapPending {
					ready = false
				}
			}
			out = append(out, store.DeferredDeploy{Deploy: d, Request: f.requests[d.ID], Ready: ready})
		}
	}
	return out, nil
}

func (f deferringStore) CancelDeferredDeploy(_ context.Context, id, reason string, by store.DeployCanceler) (bool, error) {
	won := false
	f.set(id, func(d *store.Deploy) {
		if d.Deferred && d.Status == store.DeployQueued {
			d.Status, d.CancelReason, d.CanceledBy, d.OverlapPending, won = store.DeployCanceled, reason, by, false, true
		}
	})
	return won, nil
}

func (f deferringStore) set(id string, mutate func(*store.Deploy)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for appID, rows := range f.byApp {
		for i := range rows {
			if rows[i].ID == id {
				mutate(&f.byApp[appID][i])
			}
		}
	}
}

// CreateDeploy promotes the deferred row its context names, as PGStore does.
func (f deferringStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	id := store.DeferredDeployID(ctx)
	if id == "" {
		return f.fakeStore.CreateDeploy(ctx, appID, trigger, image, generation, commit, triggeredBy, clearCache...)
	}
	return f.promote(ctx, id, image, image, generation, commit)
}

// CreateRollbackDeploy promotes the deferred rollback its context names.
func (f deferringStore) CreateRollbackDeploy(ctx context.Context, appID, image, resolved, rollbackOf string, generation int64, commit store.CommitInfo, triggeredBy string) (store.Deploy, error) {
	id := store.DeferredDeployID(ctx)
	if id == "" {
		return f.fakeStore.CreateRollbackDeploy(ctx, appID, image, resolved, rollbackOf, generation, commit, triggeredBy)
	}
	return f.promote(ctx, id, image, resolved, generation, commit)
}

// promote mirrors PGStore's: a rollback's resolved image becomes resolved.
func (f deferringStore) promote(ctx context.Context, id, image, resolved string, generation int64, commit store.CommitInfo) (store.Deploy, error) {
	var promoted store.Deploy
	f.set(id, func(d *store.Deploy) {
		d.Status, d.OverlapPending, d.Deferred, d.Generation, d.Image, d.Commit = store.DeployCreated, false, false, generation, image, commit.Hash
		if d.Trigger == store.TriggerRollback {
			d.ResolvedImage = resolved
		}
		if d.BuildDeployScope == "" {
			d.BuildDeployScope = store.BuildDeployScopeFrom(ctx)
		}
		promoted = *d
	})
	if promoted.ID == "" {
		return store.Deploy{}, store.ErrDeferredDeployGone
	}
	return promoted, nil
}

// w5/m284: under Render's Wait policy a Restart during a deploy waits for it,
// leaves it running, and then restarts what serves once it settled — the new
// release, not the one serving when the restart was requested.
func TestRestartWaitsForTheDeployInFlight(t *testing.T) {
	ds := newDeferringStore()
	const newCommit = "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111"
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Commit: newCommit, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	svc.Commits = &branchResolver{}
	before := getApp(t, cl, "web")

	d, err := svc.Restart(context.Background(), "web")
	if err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if d.Status != store.DeployQueued || d.Trigger != store.TriggerRestart {
		t.Fatalf("restart = %+v, want a queued restart", d)
	}
	after := getApp(t, cl, "web")
	if after.ResourceVersion != before.ResourceVersion {
		t.Fatalf("a waiting restart changed the App (resourceVersion %s→%s)", before.ResourceVersion, after.ResourceVersion)
	}
	if flight := ds.byApp["srv-1"][1]; flight.ID != "dep-flight" || flight.Status != store.DeployBuildInProgress {
		t.Fatalf("deploy in flight = %+v, want left running (Wait, not Override)", flight)
	}

	w := &DeferredDeployWorker{Svc: svc}
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "web"); got.ResourceVersion != before.ResourceVersion {
		t.Fatal("the restart ran while the deploy was still in flight")
	}

	ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployLive })
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	ran := getApp(t, cl, "web")
	if ran.ResourceVersion == before.ResourceVersion || ran.Spec.BuildCommit != newCommit {
		t.Fatalf("after the deploy settled: buildCommit %q; want the restart to rebuild the now-serving %s", ran.Spec.BuildCommit, newCommit)
	}
	if row := ds.byApp["srv-1"][0]; row.ID != d.ID || row.Status != store.DeployCreated || row.Deferred {
		t.Fatalf("restart row = %+v, want %s itself promoted", row, d.ID)
	}
}

// w4/667: an environment "Save and deploy" that waits (a configuration
// deploy, opened by the secrets service) runs through DeploySavedChange once
// nothing is in flight, under its own row.
func TestDeferredEnvironmentDeployRunsOnceNothingIsInFlight(t *testing.T) {
	ds := newDeferringStore()
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	svc, _ := newService(ds, repoApp("web", "srv-1", "main"))
	var ran []string
	svc.DeploySavedChange = func(ctx context.Context, a *appv1alpha1.App, _ string, _ store.DeferredRequest) error {
		ran = append(ran, store.DeferredDeployID(ctx)+" "+a.Name)
		return nil
	}
	waiting, deferred, err := ds.CreateDeferredDeploy(context.Background(), store.Deploy{AppID: "srv-1", Trigger: store.TriggerConfigChange}, store.DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("CreateDeferredDeploy = %v, %v", deferred, err)
	}
	w := &DeferredDeployWorker{Svc: svc}
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 0 {
		t.Fatalf("ran %v while a deploy was in flight", ran)
	}
	ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployLive })
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{waiting.ID + " web"}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
}

// A waiting restart whose service was suspended meanwhile is canceled with
// the reason, not left queued.
func TestDeferredRestartThatCannotRunIsCanceled(t *testing.T) {
	ds := newDeferringStore()
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	d, err := svc.Restart(context.Background(), "web")
	if err != nil || d.Status != store.DeployQueued {
		t.Fatalf("Restart = %+v, %v", d, err)
	}
	a := getApp(t, cl, "web")
	a.Spec.Suspended = true
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployLive })
	if err := (&DeferredDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if row := ds.byApp["srv-1"][0]; row.Status != store.DeployCanceled || row.CancelReason == "" {
		t.Fatalf("restart row = %+v, want canceled with a reason", row)
	}
}

// One that waits past MaxWait is canceled.
func TestDeferredRestartGivesUpAfterMaxWait(t *testing.T) {
	ds := newDeferringStore()
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	svc, _ := newService(ds, repoApp("web", "srv-1", "main"))
	if _, err := svc.Restart(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	w := &DeferredDeployWorker{Svc: svc, MaxWait: time.Hour, Now: func() time.Time { return time.Now().Add(2 * time.Hour) }}
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := ds.byApp["srv-1"][0]
	if row.Status != store.DeployCanceled {
		t.Fatalf("restart row = %+v, want canceled after MaxWait", row)
	}
	assertCancelReason(t, row.CancelReason, "The deploy this restart waited for did not finish within 1h0m0s",
		appv1alpha1.DeployReasonRestartWaitTimedOut, appv1alpha1.DeployReasonParam{Name: "wait", Value: "1h0m0s"})
}

// One whose service was deleted meanwhile is canceled saying so.
func TestDeferredRestartOfADeletedServiceIsCanceled(t *testing.T) {
	ds := newDeferringStore()
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	if _, err := svc.Restart(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(context.Background(), getApp(t, cl, "web")); err != nil {
		t.Fatal(err)
	}
	ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployLive })
	if err := (&DeferredDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	row := ds.byApp["srv-1"][0]
	if row.Status != store.DeployCanceled {
		t.Fatalf("restart row = %+v, want canceled", row)
	}
	assertCancelReason(t, row.CancelReason, "The service no longer exists", appv1alpha1.DeployReasonRestartServiceGone)
}

// w4/591: a deferred restart's cancelReason parses back to its template and
// values, so the dashboard can word it in its own language.
func assertCancelReason(t *testing.T, got, want, code string, params ...appv1alpha1.DeployReasonParam) {
	t.Helper()
	if got != want {
		t.Fatalf("cancel_reason = %q, want %q", got, want)
	}
	gotCode, gotParams, ok := appv1alpha1.ParseDeployReason(got)
	if !ok || gotCode != code || !slices.Equal(gotParams, params) {
		t.Fatalf("%q parses as %s %v (ok=%v), want %s %v", got, gotCode, gotParams, ok, code, params)
	}
}

// w22/m1211 (w34-routine/370): a workspace that came under billing enforcement
// while a deploy waited runs none of its waiting deploys, a Restart, a
// configuration deploy or a manual deploy alike: the row ends once with the
// refusal as its reason, and no later tick runs or retries it. A gate that
// cannot answer leaves the row waiting for the next tick.
func TestAWaitingDeployUnderBillingEnforcementEndsOnce(t *testing.T) {
	for _, trigger := range []string{store.TriggerRestart, store.TriggerConfigChange, store.TriggerAPI, "unanswerable"} {
		t.Run(trigger, func(t *testing.T) {
			ds := newDeferringStore()
			seedDeploys(ds.fakeStore,
				store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
				store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
			)
			svc, _ := newService(ds, repoApp("web", "srv-1", "main"))
			ran := 0
			svc.DeploySavedChange = func(context.Context, *appv1alpha1.App, string, store.DeferredRequest) error { ran++; return nil }
			if _, err := svc.Restart(context.Background(), "web"); err != nil {
				t.Fatal(err)
			}
			if trigger == store.TriggerConfigChange || trigger == store.TriggerAPI {
				if _, deferred, err := ds.CreateDeferredDeploy(context.Background(), store.Deploy{AppID: "srv-1", Trigger: trigger}, store.DeferredRequest{}); err != nil || !deferred {
					t.Fatalf("CreateDeferredDeploy = %v, %v", deferred, err)
				}
			}
			waiting := ds.byApp["srv-1"][0].ID
			gate := &billingOrderGate{enforced: "tea-acme"}
			svc.Billing = gate
			if trigger == "unanswerable" {
				svc.Billing = unanswerableBilling{}
			}
			ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployLive })
			w := &DeferredDeployWorker{Svc: svc}
			for range 2 {
				if err := w.tick(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			var row store.Deploy
			ds.set(waiting, func(d *store.Deploy) { row = *d })
			if trigger == "unanswerable" {
				if row.Status != store.DeployQueued || !row.Deferred {
					t.Fatalf("row after an unanswerable gate = %+v, want still waiting", row)
				}
				return
			}
			if row.Status != store.DeployCanceled || !strings.Contains(row.CancelReason, core.BillingEnforcedMessage) || ran != 0 {
				t.Fatalf("waiting row = %s %q, environment deploys run %d; want canceled naming billing enforcement, nothing run", row.Status, row.CancelReason, ran)
			}
			if len(gate.calls) != 1 {
				t.Fatalf("gate asked %v, want once: the ended row is not retried", gate.calls)
			}
		})
	}
}

// unanswerableBilling is a billing store that cannot be read.
type unanswerableBilling struct{}

func (unanswerableBilling) CheckBillingMutationAllowed(context.Context, string) error {
	return errors.New("billing store unreachable")
}

// w34-routine/370: a stray copy of the service outside its workspace's
// namespace (ADR043) neither ends a waiting deploy as "service gone" nor
// receives it, whichever copy lists first.
func TestAWaitingDeployRunsOnTheCopyInItsWorkspacesNamespace(t *testing.T) {
	for _, strayNamespace := range []string{"bex-system", "zz-stray"} {
		t.Run(strayNamespace, func(t *testing.T) {
			ds, svc, own, _ := waitingRestart(t)
			stray := repoApp("web", "srv-1", "main")
			stray.Namespace = strayNamespace
			if err := svc.Client.Create(context.Background(), stray); err != nil {
				t.Fatal(err)
			}
			settle(t, ds, svc, "dep-flight")
			if row := ds.byApp["srv-1"][0]; row.Status != store.DeployCreated || row.Deferred {
				t.Fatalf("restart row = %s %q, want it running", row.Status, row.CancelReason)
			}
			for key, restarted := range map[client.ObjectKey]bool{client.ObjectKeyFromObject(own): true, client.ObjectKeyFromObject(stray): false} {
				var a appv1alpha1.App
				if err := svc.Client.Get(context.Background(), key, &a); err != nil {
					t.Fatal(err)
				}
				if (a.Spec.RestartedAt != "") != restarted {
					t.Errorf("%s restartedAt = %q, want restarted %v", key, a.Spec.RestartedAt, restarted)
				}
			}
		})
	}
}

// w34-routine/370: a service whose deletion was accepted is gone to a waiting
// deploy, even while a stray copy outside its workspace's namespace remains.
func TestAWaitingDeployOfAServiceBeingDeletedIsCanceled(t *testing.T) {
	for _, withStray := range []bool{false, true} {
		ds, svc, own, id := waitingRestart(t)
		own.Finalizers = []string{"app.bex.co/finalizer"}
		if err := svc.Client.Update(context.Background(), own); err != nil {
			t.Fatal(err)
		}
		if err := svc.Client.Delete(context.Background(), own); err != nil {
			t.Fatal(err)
		}
		if withStray {
			stray := repoApp("web", "srv-1", "main")
			stray.Namespace = "bex-system"
			if err := svc.Client.Create(context.Background(), stray); err != nil {
				t.Fatal(err)
			}
		}
		settle(t, ds, svc, "dep-flight")
		row := rowOf(t, ds, id)
		if row.Status != store.DeployCanceled {
			t.Fatalf("stray %v: restart row = %+v, want canceled", withStray, row)
		}
		assertCancelReason(t, row.CancelReason, "The service no longer exists", appv1alpha1.DeployReasonRestartServiceGone)
	}
}

// waitingRestart is a restart waiting behind dep-flight on a service in its
// workspace's own namespace, with the service and the restart's id.
func waitingRestart(t *testing.T) (deferringStore, *Service, *appv1alpha1.App, string) {
	t.Helper()
	ds := newDeferringStore()
	seedDeploys(ds.fakeStore,
		store.Deploy{ID: "dep-flight", Status: store.DeployBuildInProgress, Generation: 3},
		store.Deploy{ID: "dep-live", Status: store.DeployLive, Commit: runningCommit, Generation: 2},
	)
	own := repoApp("web", "srv-1", "main")
	own.Namespace = own.Labels[core.LabelTenant]
	svc, _ := newService(ds, own)
	d, err := svc.Restart(context.Background(), "srv-1")
	if err != nil || d.Status != store.DeployQueued {
		t.Fatalf("Restart = %+v, %v, want a queued restart", d, err)
	}
	if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(own), own); err != nil {
		t.Fatal(err)
	}
	return ds, svc, own, d.ID
}
