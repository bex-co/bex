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

package apps

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// restartVerbStore is the real deploys.Service's narrow seam for the
// agreement cells below. It embeds deploys.DeployStore (any seam beyond
// ListDeploys/CreateRestartDeploy panics, documenting what the path reads)
// and answers ListDeploys from the same recordingStore seed the row reads,
// so the projection and the verb judge one fixture. CreateRestartDeploy
// records the row an accepted restart opens.
type restartVerbStore struct {
	deploys.DeployStore
	rec     *recordingStore
	created []store.Deploy
}

func (f *restartVerbStore) ListDeploys(ctx context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error) {
	return f.rec.ListDeploys(ctx, appID, filter)
}

func (f *restartVerbStore) CreateRestartDeploy(_ context.Context, appID, image string, generation int64, commit store.CommitInfo, _ string) (store.Deploy, error) {
	d := store.Deploy{
		ID:         "dep-restart-1",
		AppID:      appID,
		Trigger:    store.TriggerRestart,
		Image:      image,
		Generation: generation,
		Commit:     commit.Hash,
		Status:     store.DeployCreated,
	}
	f.created = append(f.created, d)
	return d, nil
}

// noDeployListStore is an IntentStore that cannot list deploys, for the row's
// degrade path. Only GetAppProtectedStatus is implemented: the row reads it
// before the lister assertion, and nothing else on this path may touch the
// store.
type noDeployListStore struct {
	IntentStore
}

func (noDeployListStore) GetAppProtectedStatus(context.Context, string) (string, error) {
	return "unprotected", nil
}

// liveTenantApp is a managed, running web service in the fixture workspace.
func liveTenantApp() *appv1alpha1.App {
	a := managedApp("web", "srv-1")
	a.Labels[core.LabelTenant] = "tea-a"
	return a
}

func liveRow() store.Deploy {
	return store.Deploy{
		ID:            "dep-live",
		AppID:         "srv-1",
		Trigger:       store.TriggerAPI,
		Image:         "web:v1",
		ResolvedImage: "web:v1",
		Status:        store.DeployLive,
	}
}

// wireRealRestart replaces the fixture's no-op RestartDeploy with the real
// deploys.Service.Restart over verbStore, the production wiring (cmd/api
// wires deploys.Service.Restart): the row under test then describes this
// exact verb's guards.
func wireRealRestart(t *testing.T, svc *Service, rec *recordingStore, billing core.BillingMutationGate) *restartVerbStore {
	t.Helper()
	verbStore := &restartVerbStore{rec: rec}
	base := &core.Base{Client: svc.Client, Namespace: "default", Billing: billing}
	deploysSvc := &deploys.Service{Base: base, Store: verbStore}
	// The production wiring (api/server.go): the error projection of the
	// real verb, not a stub.
	svc.RestartDeploy = func(ctx context.Context, service string) error {
		_, err := deploysSvc.Restart(ctx, service)
		return err
	}
	return verbStore
}

func restartRowOf(t *testing.T, svc *Service, name string) core.ActionDecision {
	t.Helper()
	acts, err := svc.ActionCapabilities(ctxAs("developer-1"), name)
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	for _, a := range acts {
		if a.Action == core.ActionRestart {
			return a
		}
	}
	t.Fatalf("no restart row for %q", name)
	return core.ActionDecision{}
}

// TestActionCapabilities_RestartNamesNoLiveRelease: the serverActions restart
// row must name no_running_instance exactly when the wired verb would refuse
// for lack of a live release. Every cell invokes the real projection
// (ActionCapabilities) and the real verb (deploys.Service.Restart, wired as
// in production) against one fixture: a first deploy still in flight or
// failed leaves an enabled Restart control whose click always fails 409
// "has no live deploy to restart; deploy it first".
func TestActionCapabilities_RestartNamesNoLiveRelease(t *testing.T) {
	t.Run("live release restarts ready, opening a row", func(t *testing.T) {
		rec := &recordingStore{liveDeploys: []store.Deploy{liveRow()}}
		svc, _ := newService(rec, liveTenantApp())
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		verbStore := wireRealRestart(t, svc, rec, nil)
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != "" {
			t.Fatalf("restart = %+v, want allowed with no precondition", got)
		}
		if err := svc.RestartDeploy(context.Background(), "web"); err != nil {
			t.Fatalf("Restart with a live release: %v", err)
		}
		if len(verbStore.created) != 1 || verbStore.created[0].Trigger != store.TriggerRestart {
			t.Fatalf("accepted restart opened %+v, want one restart row", verbStore.created)
		}
	})

	t.Run("no live release names it on the row and refuses in the verb", func(t *testing.T) {
		rec := &recordingStore{liveDeploys: []store.Deploy{
			{ID: "dep-failed", AppID: "srv-1", Trigger: store.TriggerAPI, Image: "web:v1", Status: store.DeployBuildFailed},
		}}
		svc, _ := newService(rec, liveTenantApp())
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		verbStore := wireRealRestart(t, svc, rec, nil)
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondNoRunningInstance {
			t.Fatalf("restart = %+v, want allowed/no_running_instance", got)
		}
		err := svc.RestartDeploy(context.Background(), "web")
		if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "has no live deploy") {
			t.Fatalf("Restart with no live deploy = %v, want Conflict naming no live deploy", err)
		}
		if len(verbStore.created) != 0 {
			t.Fatalf("refused restart opened %+v", verbStore.created)
		}
	})

	t.Run("suspended still names the state block first", func(t *testing.T) {
		rec := &recordingStore{}
		a := liveTenantApp()
		a.Spec.Suspended = true
		svc, _ := newService(rec, a)
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		wireRealRestart(t, svc, rec, nil)
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondSuspended {
			t.Fatalf("restart = %+v, want allowed/suspended", got)
		}
		err := svc.RestartDeploy(context.Background(), "web")
		if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "is suspended") {
			t.Fatalf("Restart while suspended = %v, want Conflict naming suspension", err)
		}
	})

	t.Run("billing block still names dunning first", func(t *testing.T) {
		rec := &recordingStore{liveDeploys: []store.Deploy{liveRow()}}
		svc, _ := newService(rec, liveTenantApp())
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		gate := &restartBillingGate{err: core.ErrBillingEnforced}
		svc.Billing = gate
		wireRealRestart(t, svc, rec, gate)
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondBillingBlocked {
			t.Fatalf("restart = %+v, want allowed/billing_blocked", got)
		}
		err := svc.RestartDeploy(context.Background(), "web")
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Restart while billing-blocked = %v, want %v", err, core.ErrBillingEnforced)
		}
	})

	t.Run("list failure reads unavailable on the row and fails the verb", func(t *testing.T) {
		boom := errors.New("deploy history unreachable")
		rec := &recordingStore{listErr: boom}
		svc, _ := newService(rec, liveTenantApp())
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		wireRealRestart(t, svc, rec, nil)
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondUnavailable {
			t.Fatalf("restart = %+v, want allowed/unavailable", got)
		}
		if err := svc.RestartDeploy(context.Background(), "web"); !errors.Is(err, boom) {
			t.Fatalf("Restart with an unreadable history = %v, want %v", err, boom)
		}
	})

	t.Run("store without a lister reads unavailable", func(t *testing.T) {
		// The verb's own DeployStore always lists, so this degrades only the
		// row: blocked, never a block the verb would not raise.
		svc, _ := newService(noDeployListStore{}, liveTenantApp())
		svc.Workspace = fakeWorkspace{"developer-1": "tea-a"}
		asNonAdmin(svc)
		svc.RestartDeploy = func(context.Context, string) error { return nil }
		if got := restartRowOf(t, svc, "web"); got.Outcome != core.DecisionAllowed || got.Precondition != core.PrecondUnavailable {
			t.Fatalf("restart = %+v, want allowed/unavailable", got)
		}
	})
}
