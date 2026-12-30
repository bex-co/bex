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

package usage

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// retiredCron is a cron job created three hours ago in a real Postgres, whose
// App CR stays in the cluster for the whole test: a deletion removes the row
// first, and the CR can still show a run in flight when the hour is metered.
// now is in whole seconds, as Kubernetes stamps every start: reading a run back
// drops what a start has past them (recordedCronRunStart).
type retiredCron struct {
	st   *store.PGStore
	pool *pgxpool.Pool
	svc  *Service
	app  store.App
	runs []appv1alpha1.CronRun
	now  time.Time
}

func newRetiredCron(t *testing.T, runs func(ago func(time.Duration) string) []appv1alpha1.CronRun) (*retiredCron, context.Context) {
	t.Helper()
	st, pool, ctx := newCronMinimumStore(t)
	tenant, err := st.CreateTenant(ctx, "retired-cron", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	app, err := st.CreateApp(ctx, store.App{TenantID: tenant.ID, Name: "nightly", Type: appv1alpha1.TypeCronJob, Image: "busybox:1", Branch: "main", Port: 3000, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	c := &retiredCron{st: st, pool: pool, app: app, now: time.Now().UTC().Truncate(time.Second)}
	c.app.CreatedAt = c.now.Add(-3 * time.Hour)
	c.exec(t, ctx, `UPDATE apps SET created_at = $2 WHERE id = $1`, app.ID, c.app.CreatedAt)
	c.runs = runs(func(d time.Duration) string { return c.now.Add(-d).Format(time.RFC3339Nano) })
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cr := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: app.AppObjectName(), Namespace: "default", Labels: map[string]string{store.LabelAppID: app.ID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Replicas: 1},
		Status:     appv1alpha1.AppStatus{Runs: c.runs},
	}
	c.svc = &Service{Base: &core.Base{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(cr).Build(), Namespace: "default"}, Store: st}
	return c, ctx
}

func (c *retiredCron) exec(t *testing.T, ctx context.Context, sql string, args ...any) {
	t.Helper()
	if _, err := c.pool.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

// recordFacts writes a run's facts as the reconciler does.
func (c *retiredCron) recordFacts(t *testing.T, ctx context.Context, name string, jobStart time.Time, containerStart *time.Time, end *time.Time) {
	t.Helper()
	key := "cron:" + c.app.ID + ":" + name
	facts := []store.ServiceEventFact{{SourceKey: key + ":started", AppID: c.app.ID, Type: store.EventFactCronRunStarted, At: jobStart, RunID: "crr-" + name}}
	if end != nil {
		facts = append(facts, store.ServiceEventFact{SourceKey: key + ":ended", AppID: c.app.ID, Type: store.EventFactCronRunEnded, At: *end,
			Status: store.EventStatusSucceeded, RunID: "crr-" + name, ContainerStartedAt: containerStart, ContainerStartTracked: true})
	}
	if err := c.st.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatal(err)
	}
}

// delete removes the row and records the CR's runs, as the delete verb does.
func (c *retiredCron) delete(t *testing.T, ctx context.Context) {
	t.Helper()
	if err := c.st.DeleteApp(ctx, c.app.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.st.RecordRetiredCronRuns(ctx, c.app.ID, c.runs); err != nil {
		t.Fatal(err)
	}
}

func (c *retiredCron) retiredAt(t *testing.T, ctx context.Context) time.Time {
	t.Helper()
	var at time.Time
	if err := c.pool.QueryRow(ctx, `SELECT retired_at FROM usage_retired_resources WHERE resource_id = $1`, c.app.ID).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// meterRetired is the retired pass once the deletion hour has closed.
func (c *retiredCron) meterRetired(t *testing.T, ctx context.Context) {
	t.Helper()
	c.svc.meterRetiredThrough(ctx, nil, c.retiredAt(t, ctx).UTC().Truncate(time.Hour).Add(time.Hour))
}

// wantBilled asserts the seconds billed over every hour together, so an hour
// boundary falling inside a run changes nothing. Of a run's moments only the
// deletion has a fraction of a second, which its own hour rounds.
func (c *retiredCron) wantBilled(t *testing.T, ctx context.Context, when string, want time.Duration) {
	t.Helper()
	var got int64
	if err := c.pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity), 0) FROM usage_hourly WHERE service_id = $1 AND kind = $2`,
		c.app.ID, store.UsageKindCronInstanceSeconds).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := int64(math.Round(want.Seconds())); got != want {
		t.Errorf("%s: cron_instance_seconds = %d, want %d", when, got, want)
	}
}

// w4/870: a cron job deleted before its hour is rolled up is billed the run
// time it had: a finished run from its container's start, a run in flight up
// to the deletion and no further, though its CR still shows it running. A run
// whose container had not started bills nothing. Metering or deleting again
// adds nothing.
func TestPGDeletedCronJobIsBilledItsLastRuns(t *testing.T) {
	c, ctx := newRetiredCron(t, func(ago func(time.Duration) string) []appv1alpha1.CronRun {
		return []appv1alpha1.CronRun{
			// Its Job waited five minutes for a node.
			{Name: "in-flight", StartedAt: ago(10 * time.Minute), ContainerStartedAt: ago(5 * time.Minute), ContainerStartTracked: true, Status: appv1alpha1.CronRunRunning},
			{Name: "waiting", StartedAt: ago(4 * time.Minute), ContainerStartTracked: true, Status: appv1alpha1.CronRunRunning},
			// Finished, but its facts are not written yet.
			{Name: "no-fact", StartedAt: ago(15 * time.Minute), ContainerStartedAt: ago(14 * time.Minute), ContainerStartTracked: true, FinishedAt: ago(12 * time.Minute), Status: appv1alpha1.CronRunSucceeded},
			// Its fact says it ended; the status read here is older.
			{Name: "finished", StartedAt: ago(30 * time.Minute), ContainerStartedAt: ago(28 * time.Minute), ContainerStartTracked: true, Status: appv1alpha1.CronRunRunning},
		}
	})
	at := func(ago time.Duration) *time.Time { v := c.now.Add(-ago); return &v }
	c.recordFacts(t, ctx, "finished", *at(30 * time.Minute), at(28*time.Minute), at(25*time.Minute))
	c.recordFacts(t, ctx, "never-started", *at(24 * time.Minute), nil, at(22*time.Minute))
	c.recordFacts(t, ctx, "in-flight", *at(10 * time.Minute), nil, nil)
	c.recordFacts(t, ctx, "waiting", *at(4 * time.Minute), nil, nil)

	c.delete(t, ctx)
	want := 3*time.Minute + 2*time.Minute + c.retiredAt(t, ctx).Sub(*at(5 * time.Minute))
	c.meterRetired(t, ctx)
	c.wantBilled(t, ctx, "after the deletion hour closed", want)

	// The delete is retried once the run has ended by itself, and the hour is
	// metered again from nothing.
	later := c.runs
	later[0].FinishedAt = c.now.Add(20 * time.Minute).Format(time.RFC3339Nano)
	if err := c.st.RecordRetiredCronRuns(ctx, c.app.ID, later); err != nil {
		t.Fatal(err)
	}
	c.meterRetired(t, ctx)
	c.wantBilled(t, ctx, "after a retried delete", want)
	c.exec(t, ctx, `DELETE FROM usage_hourly WHERE service_id = $1`, c.app.ID)
	c.meterRetired(t, ctx)
	c.wantBilled(t, ctx, "metered from nothing after a retried delete", want)
}

// w4/870: hours rolled up while the cron job lived are not billed again once
// it is deleted, nor when its row is restored and deleted a second time.
func TestPGDeletedCronJobIsNotBilledTwice(t *testing.T) {
	c, ctx := newRetiredCron(t, func(ago func(time.Duration) string) []appv1alpha1.CronRun {
		// In flight across at least one closed hour.
		return []appv1alpha1.CronRun{{Name: "long", StartedAt: ago(100 * time.Minute), ContainerStartedAt: ago(100 * time.Minute), ContainerStartTracked: true, Status: appv1alpha1.CronRunRunning}}
	})
	began := c.now.Add(-100 * time.Minute)
	closed := c.now.Truncate(time.Hour)
	c.svc.catchUpAppMeterThrough(ctx, c.app, store.UsageKindInstanceSeconds, closed.Add(-time.Hour))
	c.wantBilled(t, ctx, "rolled up while live", closed.Sub(began))

	c.delete(t, ctx)
	c.meterRetired(t, ctx)
	want := c.retiredAt(t, ctx).Sub(began)
	c.wantBilled(t, ctx, "after the deletion", want)

	c.exec(t, ctx, `INSERT INTO apps (id, tenant_id, name, type, image, branch, port, replicas, tier, slug, created_at)
		VALUES ($1, $2, 'nightly', 'cron_job', 'busybox:1', 'main', 3000, 1, 'starter', $3, $4)`, c.app.ID, c.app.TenantID, "restored-"+c.app.ID, c.app.CreatedAt)
	c.delete(t, ctx)
	c.meterRetired(t, ctx)
	c.wantBilled(t, ctx, "after a restore and a second deletion", want)
}
