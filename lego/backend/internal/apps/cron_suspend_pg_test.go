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
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type failSuspendAppStore struct {
	IntentStore
	err error
}

func (f failSuspendAppStore) SetAppSuspended(context.Context, string, bool) error {
	return f.err
}

// w37/027 on real Postgres: a refused Suspend (deleting cron job or failed
// SetAppSuspended row write) leaves zero rows in cron_run_actors, and a Suspend
// that lands names its caller on the run's cron_job_run_ended event on both
// List and Get — even if the operator settles the run and the reconciler
// inserts the cron_job_run_ended fact right after the App patch, before
// recordCronRunCancel commits.
func TestPGSuspendCronJobNamesCallerOnCronJobRunEndedAndRefusedWritesNone(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	const actor = "id-bob"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: actor, Method: "session"})
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ws, err := st.CreateWorkspace(ctx, "cron-suspend-"+ids.New(ids.Owner), store.PlanHobby, actor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, ws.ID)
		_ = st.DeleteTenant(context.Background(), ws.ID)
	})

	at := time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC)
	baseClient := fakeClient()
	svc := &Service{
		Base: &core.Base{
			Client:    baseClient,
			Namespace: "default",
			Workspace: fakeWorkspace{actor: ws.ID},
			Audit:     st,
			Clock:     func() time.Time { return at },
		},
		Store:         st,
		CronRunActors: st,
		ActorEmails:   fakeEmails{actor: "bob@example.com"},
		DomainTraffic: allowDomainTraffic{},
	}
	feed := &events.Service{
		Base:       svc.Base,
		Store:      st,
		Identities: fakeEmails{actor: "bob@example.com"},
	}

	createCronWithLiveRun := func(name string) (*appv1alpha1.App, string, string) {
		t.Helper()
		view, err := svc.Create(ctx, CreateRequest{
			Name:     name,
			Type:     appv1alpha1.TypeCronJob,
			Image:    "busybox",
			Schedule: "*/5 * * * *",
		})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		app := getTenantApp(t, baseClient, ws.ID, name)
		liveJob := app.Name + "-run-live"
		app.Status.ActiveRevision = "rev-1"
		app.Status.Image = "busybox"
		app.Status.Runs = []appv1alpha1.CronRun{
			{Name: liveJob, StartedAt: "2026-07-14T12:03:00Z", Status: appv1alpha1.CronRunRunning},
		}
		if err := baseClient.Update(ctx, app); err != nil {
			t.Fatalf("seed live run on %s: %v", name, err)
		}
		return app, view.ID, ids.Derive(ids.CronRun, liveJob)
	}

	// 1. Deleting cron job with a live run: 404 and zero cron_run_actors rows.
	// Hold a finalizer and delete only the CR so the apps row stays in Postgres
	// and an accidental RecordCronRunCancel would have committed.
	deletingApp, deletingID, deletingRunID := createCronWithLiveRun("deleting-cron")
	deletingApp.Finalizers = []string{"app.bex.co/finalizer"}
	if err := baseClient.Update(ctx, deletingApp); err != nil {
		t.Fatalf("add finalizer: %v", err)
	}
	if err := baseClient.Delete(ctx, deletingApp); err != nil {
		t.Fatalf("mark deleting: %v", err)
	}
	if _, err := svc.Suspend(ctx, deletingID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Suspend deleting cron = %v, want core.ErrNotFound", err)
	}
	gotActors, err := st.CronRunActors(ctx, deletingApp.Labels[store.LabelAppID], []string{deletingRunID})
	if err != nil || len(gotActors) != 0 {
		t.Fatalf("deleting cron actors = %+v (%v), want empty", gotActors, err)
	}

	// 2. Failed row write against a live managed cron job whose apps row exists
	// in Postgres (so an eager recordCronRunCancel would have committed): zero
	// cron_run_actors rows.
	liveApp, liveServiceID, liveRunID := createCronWithLiveRun("nightly")
	liveAppID := liveApp.Labels[store.LabelAppID]
	svc.Store = failSuspendAppStore{IntentStore: st, err: errors.New("db down")}
	if _, err := svc.Suspend(ctx, liveServiceID); err == nil {
		t.Fatal("Suspend with failing row write succeeded")
	}
	gotActors, err = st.CronRunActors(ctx, liveAppID, []string{liveRunID})
	if err != nil || len(gotActors) != 0 {
		t.Fatalf("failed row write actors = %+v (%v), want empty", gotActors, err)
	}

	// 3. Landed Suspend: even if the operator + reconciler observe spec.cancelRun
	// and insert the cron_job_run_ended fact immediately after the App patch
	// (before Suspend calls recordCronRunCancel), both List and Get on the
	// events feed join cron_run_actors at read time and name the caller.
	svc.Store = st
	factInserted := false
	svc.Client = interceptor.NewClient(baseClient.(client.WithWatch), interceptor.Funcs{
		Patch: func(pctx context.Context, cl client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			if err := cl.Patch(pctx, obj, p, opts...); err != nil {
				return err
			}
			if a, ok := obj.(*appv1alpha1.App); ok && a.Labels[store.LabelAppID] == liveAppID && a.Spec.CancelRun != nil && !factInserted {
				factInserted = true
				if err := st.InsertServiceEventFacts(pctx, []store.ServiceEventFact{{
					SourceKey: "cron:" + liveAppID + ":" + a.Spec.CancelRun.Name + ":ended",
					AppID:     liveAppID,
					Type:      store.EventFactCronRunEnded,
					At:        at,
					Status:    store.EventStatusCanceled,
					RunID:     liveRunID,
				}}); err != nil {
					return err
				}
			}
			return nil
		},
	})
	if _, err := svc.Suspend(ctx, liveServiceID); err != nil {
		t.Fatalf("Suspend: %v", err)
	}
	if !factInserted {
		t.Fatal("test setup error: suspend patch did not write spec.cancelRun")
	}

	gotActors, err = st.CronRunActors(ctx, liveAppID, []string{liveRunID})
	if err != nil || gotActors[liveRunID].CanceledBy != actor {
		t.Fatalf("landed suspend actors = %+v (%v), want canceled by %s", gotActors, err, actor)
	}

	evs, err := feed.List(ctx, liveServiceID, events.Filter{Types: []string{events.TypeCronJobRunEnded}})
	if err != nil || len(evs) != 1 {
		t.Fatalf("cron_job_run_ended list = %+v (%v), want 1 event", evs, err)
	}
	ev := evs[0]
	if ev.Details.Status != store.EventStatusCanceled || ev.Details.CronJobRunID != liveRunID {
		t.Fatalf("cron_job_run_ended details = %+v, want canceled %s", ev.Details, liveRunID)
	}
	if ev.Details.User == nil || ev.Details.User.ID != actor || ev.Details.User.Email != "bob@example.com" {
		t.Fatalf("cron_job_run_ended list user = %+v, want %s / bob@example.com", ev.Details.User, actor)
	}
	byID, err := feed.Get(ctx, ev.ID)
	if err != nil {
		t.Fatalf("events.Get(%s): %v", ev.ID, err)
	}
	if byID.Details.User == nil || byID.Details.User.ID != actor || byID.Details.User.Email != "bob@example.com" {
		t.Fatalf("cron_job_run_ended get user = %+v, want %s / bob@example.com", byID.Details.User, actor)
	}
}
