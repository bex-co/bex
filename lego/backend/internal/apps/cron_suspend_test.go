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
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m775: suspending a cron job with a run in progress cancels that run, as
// Render's suspend does (render-mcp-server #291: "Suspending also cancels a
// deploy or cron job run that is in progress"). The suspend's own write names
// the run in spec.cancelRun, at the suspend's time, and the caller is recorded
// as its canceler, on every surface.
func TestSuspendCancelsTheCronRunInProgressAsTheCaller(t *testing.T) {
	live := ids.Derive(ids.CronRun, "nightly-run-live")
	at := time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC)
	for _, surface := range []struct {
		name    string
		suspend func(t *testing.T, svc *Service)
	}{
		{"REST", func(t *testing.T, svc *Service) {
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/services/nightly/suspend", nil)
			validated(t, mux).ServeHTTP(rec, req.WithContext(asUser(req.Context(), "id-bob")))
			if rec.Code != http.StatusAccepted {
				t.Fatalf("suspend status=%d body=%s", rec.Code, rec.Body.String())
			}
		}},
		{"GraphQL", func(t *testing.T, svc *Service) {
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: asUser(context.Background(), "id-bob"),
				RequestString: `mutation { suspendService(id:"nightly") { suspended } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("graphql: %v", res.Errors)
			}
		}},
		{"service", func(t *testing.T, svc *Service) {
			if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), "nightly"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(surface.name, func(t *testing.T) {
			svc, actors := cronWithActors(t)
			surface.suspend(t, svc)
			app := getApp(t, svc.Client, "nightly")
			if !app.Spec.Suspended {
				t.Fatal("the cron job was not suspended")
			}
			want := appv1alpha1.CronRunCancellation{Name: "nightly-run-live", RequestedAt: at.Format(time.RFC3339Nano)}
			if app.Spec.CancelRun == nil || *app.Spec.CancelRun != want {
				t.Fatalf("cancel intent = %+v, want %+v", app.Spec.CancelRun, want)
			}
			if got := actors.rows["srv-nightly/"+live]; got.CanceledBy != "id-bob" {
				t.Errorf("run actors = %+v, want canceled by id-bob", got)
			}
			// Once the operator records the run canceled, it reads canceled
			// by the user who suspended the cron job.
			app.Status.Runs[0].Status, app.Status.Runs[0].FinishedAt = appv1alpha1.CronRunCanceled, want.RequestedAt
			if err := svc.Client.Update(context.Background(), app); err != nil {
				t.Fatal(err)
			}
			run, err := svc.GetCronRun(context.Background(), "nightly", live)
			if err != nil || run.Status != cronRunCanceled || run.CanceledBy != "bob@example.com" {
				t.Fatalf("run after the operator = %+v (%v), want canceled by bob", run, err)
			}
		})
	}
}

// MCP's suspend_service reaches the same write: the run in progress is
// canceled with the tool's suspend.
func TestMCPSuspendServiceCancelsTheCronRunInProgress(t *testing.T) {
	svc, _ := cronWithActors(t)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	if got := call("suspend_service", map[string]any{"serviceId": "nightly"}); got["status"] != suspensionSuspended {
		t.Fatalf("suspend_service = %v", got)
	}
	if app := getApp(t, svc.Client, "nightly"); !app.Spec.Suspended || app.Spec.CancelRun == nil || app.Spec.CancelRun.Name != "nightly-run-live" {
		t.Fatalf("suspended %v, cancel intent %+v; want the live run canceled", app.Spec.Suspended, app.Spec.CancelRun)
	}
}

// A suspend with no run in progress, or of a service that is not a cron job,
// writes no cancel and names no canceler; one already suspended writes
// nothing at all.
func TestSuspendWithoutACronRunInProgressCancelsNothing(t *testing.T) {
	finished := cronWithRuns("nightly")
	finished.Status.Runs = finished.Status.Runs[1:] // ok, bad, canceled: none in progress
	web := sampleApp("web")
	suspended := cronWithRuns("nightly")
	suspended.Spec.Suspended = true
	for name, app := range map[string]*appv1alpha1.App{"no run in progress": finished, "a web service": web, "already suspended": suspended} {
		t.Run(name, func(t *testing.T) {
			app.Labels = map[string]string{store.LabelAppID: "srv-" + app.Name}
			svc, _ := newService(nil, app)
			actors := &fakeCronRunActors{rows: map[string]store.CronRunActor{}}
			svc.CronRunActors = actors
			if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), app.Name); err != nil {
				t.Fatal(err)
			}
			got := getApp(t, svc.Client, app.Name)
			if !got.Spec.Suspended || got.Spec.CancelRun != nil {
				t.Fatalf("suspended %v, cancel intent %+v; want suspended with no cancel", got.Spec.Suspended, got.Spec.CancelRun)
			}
			if len(actors.rows) != 0 {
				t.Errorf("recorded actors %+v for no canceled run", actors.rows)
			}
		})
	}
}

// The run's canceler is a record beside the suspend, never its gate: a
// failing actor store still suspends the cron job and cancels the run.
func TestSuspendCancelsTheRunWhenItsCancelerCannotBeRecorded(t *testing.T) {
	svc, actors := cronWithActors(t)
	actors.err = errors.New("db down")
	if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), "nightly"); err != nil {
		t.Fatalf("suspend with a failing actor store: %v", err)
	}
	if app := getApp(t, svc.Client, "nightly"); !app.Spec.Suspended || app.Spec.CancelRun == nil || app.Spec.CancelRun.Name != "nightly-run-live" {
		t.Fatalf("suspended %v, cancel intent %+v", app.Spec.Suspended, app.Spec.CancelRun)
	}
}

// w37/027: a suspend that is refused — a deleting cron job, a failed row write,
// or a failed App patch — cancels no run and writes no cron_run_actors row.
func TestRefusedSuspendRecordsNoCronRunCancel(t *testing.T) {
	at := time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC)

	newManagedCron := func(st IntentStore, deleting bool) (*Service, *fakeCronRunActors) {
		app := manage(cronWithRuns("nightly"), "srv-nightly")
		if deleting {
			ts := metav1.NewTime(at)
			app.DeletionTimestamp = &ts
			app.Finalizers = []string{"app.bex.co/finalizer"}
		}
		svc, _ := newService(st, app)
		actors := &fakeCronRunActors{rows: map[string]store.CronRunActor{}}
		svc.CronRunActors = actors
		svc.Clock = func() time.Time { return at }
		return svc, actors
	}

	t.Run("deleting cron job", func(t *testing.T) {
		svc, actors := newManagedCron(&recordingStore{}, true)
		if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), "nightly"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("Suspend deleting cron = %v, want core.ErrNotFound", err)
		}
		if len(actors.rows) != 0 {
			t.Fatalf("deleting suspend recorded canceler rows: %+v", actors.rows)
		}
		if app := getApp(t, svc.Client, "nightly"); app.Spec.Suspended || app.Spec.CancelRun != nil {
			t.Fatalf("deleting suspend patched App: suspended=%v cancel=%+v", app.Spec.Suspended, app.Spec.CancelRun)
		}
	})

	t.Run("row write fails", func(t *testing.T) {
		svc, actors := newManagedCron(&recordingStore{err: errors.New("db down")}, false)
		if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), "nightly"); err == nil {
			t.Fatal("Suspend with failing row write succeeded")
		}
		if len(actors.rows) != 0 {
			t.Fatalf("failed row write recorded canceler rows: %+v", actors.rows)
		}
		if app := getApp(t, svc.Client, "nightly"); app.Spec.Suspended || app.Spec.CancelRun != nil {
			t.Fatalf("failed row write patched App: suspended=%v cancel=%+v", app.Spec.Suspended, app.Spec.CancelRun)
		}
	})

	t.Run("App patch fails", func(t *testing.T) {
		svc, actors := newManagedCron(&recordingStore{}, false)
		svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
			Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				return errors.New("apiserver unavailable")
			},
		})
		if _, err := svc.Suspend(asUser(context.Background(), "id-bob"), "nightly"); err == nil {
			t.Fatal("Suspend with failing App patch succeeded")
		}
		if len(actors.rows) != 0 {
			t.Fatalf("failed App patch recorded canceler rows: %+v", actors.rows)
		}
		if app := getApp(t, svc.Client, "nightly"); app.Spec.Suspended || app.Spec.CancelRun != nil {
			t.Fatalf("failed App patch mutated App: suspended=%v cancel=%+v", app.Spec.Suspended, app.Spec.CancelRun)
		}
	})

	t.Run("MCP suspend_service with failing row write", func(t *testing.T) {
		svc, actors := newManagedCron(&recordingStore{err: errors.New("db down")}, false)
		if _, err := svc.suspendServiceMCP(asUser(context.Background(), "id-bob"), serviceConfirmArgs{ServiceID: "nightly"}); err == nil {
			t.Fatal("suspendServiceMCP with failing row write succeeded")
		}
		if len(actors.rows) != 0 {
			t.Fatalf("failed MCP suspend recorded canceler rows: %+v", actors.rows)
		}
		if app := getApp(t, svc.Client, "nightly"); app.Spec.Suspended || app.Spec.CancelRun != nil {
			t.Fatalf("failed MCP suspend patched App: suspended=%v cancel=%+v", app.Spec.Suspended, app.Spec.CancelRun)
		}
	})
}
