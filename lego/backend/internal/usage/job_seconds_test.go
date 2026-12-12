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
	"errors"
	"math/big"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// job_seconds_test.go pins w6/m998 t005: "While a one-off job is running,
// it's billed at the per-second rate for its specified compute plan"
// (render.com/docs/one-off-jobs). A job's run time is its service's instance
// time at the job's plan, from its command's start to its end or cancel; a job
// that never started is not billed.

func jobAt(id, plan string, started, finished *time.Time) store.Job {
	return store.Job{ID: id, ServiceName: "srv-jobs", PlanID: plan, StartedAt: started, FinishedAt: finished}
}

func meterJobsWindow(t *testing.T, app store.App, jobs []store.Job, window time.Time) *memUsageStore {
	t.Helper()
	st := newMemUsageStore(app)
	st.jobs = map[string][]store.Job{app.ID: jobs}
	prom := fakeProm(0) // the service's own instances ran no time this hour
	t.Cleanup(prom.Close)
	cl := appMeterClient(t, app)
	if app.Type != "" {
		cr := &appv1alpha1.App{}
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: app.TenantID + "-" + app.Name}, cr); err != nil {
			t.Fatal(err)
		}
		cr.Spec.Type = app.Type
		if err := cl.Update(context.Background(), cr); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
		t.Fatalf("instance_seconds window = %v, want success", got)
	}
	return st
}

func instanceRow(st *memUsageStore, app store.App, kind, tier string, window time.Time) (store.HourlyRow, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	row, ok := st.rows[usageKey{store.ResourceKindService, app.ID, kind, tier, window}]
	return row, ok
}

func TestJobRunTimeBillsAtItsPlansPerSecondRate(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "web", Tier: "starter"}
	window := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	at := func(minute, second int) *time.Time {
		t := window.Add(time.Duration(minute)*time.Minute + time.Duration(second)*time.Second)
		return &t
	}
	st := meterJobsWindow(t, app, []store.Job{
		jobAt("job-starter", "plan-srv-006", at(5, 0), at(6, 30)),   // 90 s on the service's own plan
		jobAt("job-pro", "plan-srv-010", at(10, 0), at(10, 45)),     // 45 s on Pro
		jobAt("job-canceled", "plan-srv-010", at(20, 0), at(20, 5)), // canceled after 5 s
		jobAt("job-never", "plan-srv-006", nil, nil),                // never started
	}, window)

	starter, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "starter", window)
	if !ok || starter.Quantity != 90 {
		t.Fatalf("starter row = %+v (present %v), want the 90 s Starter job on the service's own row", starter, ok)
	}
	pro, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "pro", window)
	if !ok || pro.Quantity != 50 {
		t.Fatalf("pro row = %+v (present %v), want 45 s + 5 s to its cancel at Pro", pro, ok)
	}
	// Each row is priced per second at its plan: 90 Starter seconds cost 90
	// times a Starter second, and the Pro seconds a Pro second's rate.
	for _, c := range []struct {
		tier    string
		seconds int64
	}{{"starter", starter.Quantity}, {"pro", pro.Quantity}} {
		perSecond := pricing.Default.ServiceInstanceMicroUSD(c.tier, 1)
		want := new(big.Rat).Mul(perSecond, big.NewRat(c.seconds, 1))
		if got := pricing.Default.ServiceInstanceMicroUSD(c.tier, c.seconds); got.Cmp(want) != 0 || perSecond.Sign() <= 0 {
			t.Fatalf("%d %s seconds = %s micro-USD, want %s", c.seconds, c.tier, got.FloatString(4), want.FloatString(4))
		}
	}
}

func TestJobRunTimeIsClippedToEachHour(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "web", Tier: "starter"}
	window := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	before := window.Add(-30 * time.Minute)
	st := meterJobsWindow(t, app, []store.Job{
		jobAt("job-running", "plan-srv-006", &before, nil), // still running: counted to the hour's end
	}, window)
	if row, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "starter", window); !ok || row.Quantity != 3600 {
		t.Fatalf("a job running through the hour = %+v, want 3600 s", row)
	}
}

// TestJobOnARungWithoutAJobPlanIsBilled: a cron job on Pro Max has no
// Render job plan id, so its jobs keep the plan's name, and still bill at it.
func TestJobOnARungWithoutAJobPlanIsBilled(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "nightly", Tier: "pro-max", Type: "cron_job"}
	window := pricing.Default.CronBilledFrom().Add(24 * time.Hour)
	started, finished := window.Add(time.Minute), window.Add(91*time.Second+time.Minute)
	st := meterJobsWindow(t, app, []store.Job{jobAt("job-cron", "pro_max", &started, &finished)}, window)
	if row, ok := instanceRow(st, app, store.UsageKindCronInstanceSeconds, "pro-max", window); !ok || row.Quantity != 91 {
		t.Fatalf("a Pro Max cron job's job = %+v (present %v), want 91 s", row, ok)
	}
}

func TestCronJobsJobBillsAtCronRates(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "nightly", Tier: "starter", Type: "cron_job"}
	window := pricing.Default.CronBilledFrom().Add(24 * time.Hour)
	started, finished := window.Add(time.Minute), window.Add(2*time.Minute)
	st := meterJobsWindow(t, app, []store.Job{jobAt("job-cron", "plan-crn-005", &started, &finished)}, window)
	if row, ok := instanceRow(st, app, store.UsageKindCronInstanceSeconds, "standard", window); !ok || row.Quantity != 60 {
		t.Fatalf("a cron job's Standard job = %+v (present %v), want 60 s at the cron rate", row, ok)
	}
}

// TestJobStoreFailureHoldsTheHour: a job read that fails writes nothing, so the
// hour is metered again, jobs and all.
func TestJobStoreFailureHoldsTheHour(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "web", Tier: "starter"}
	st := newMemUsageStore(app)
	st.jobsErr = errors.New("store down")
	prom := fakeProm(0)
	defer prom.Close()
	svc := NewService(&core.Base{Client: appMeterClient(t, app), Namespace: "default"}, st, prom.URL, prom.Client())
	window := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowStoreFailure {
		t.Fatalf("window = %v, want a store failure", got)
	}
	if _, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "starter", window); ok {
		t.Fatal("the hour was written without its jobs")
	}
}

// w6/m1000 t004: "You are billed for the duration of your SSH connection at
// the instance's rate" (render.com/docs/ssh). An ephemeral shell's record
// carries its connection's start and end and its plan, which the meter bills
// as it does a one-off job's run: a 10-minute connection is 600 seconds.
func TestEphemeralShellConnectionBillsAtItsPlansRate(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "web", Tier: "starter"}
	window := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	started, finished := window.Add(5*time.Minute), window.Add(15*time.Minute)
	shell := jobAt("shl-connected", "plan-srv-008", &started, &finished)
	shell.Kind = store.JobKindShell
	st := meterJobsWindow(t, app, []store.Job{shell}, window)
	if row, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "standard", window); !ok || row.Quantity != 600 {
		t.Fatalf("standard row = %+v (present %v), want the 10-minute connection as 600 s at Standard's rate", row, ok)
	}
	if row, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "starter", window); ok && row.Quantity != 0 {
		t.Fatalf("starter row = %+v, want the shell billed on its own plan only", row)
	}
}

func TestJobCancelInterruptedAtHourClose(t *testing.T) {
	app := store.App{ID: "srv-jobs", TenantID: "tea-jobs", Name: "web", Tier: "starter"}
	window := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	started, cutoff := window.Add(5*time.Minute), window.Add(6*time.Minute)
	running := jobAt("job-running", "plan-srv-006", &started, nil)
	running.CancelRequestedAt = &cutoff
	pending := jobAt("job-pending", "plan-srv-006", nil, nil)
	pending.CancelRequestedAt = &cutoff
	for _, finished := range []*time.Time{nil, &cutoff} {
		running.FinishedAt, pending.FinishedAt = finished, finished
		st := meterJobsWindow(t, app, []store.Job{running, pending}, window)
		if row, ok := instanceRow(st, app, store.UsageKindInstanceSeconds, "starter", window); !ok || row.Quantity != 60 {
			t.Fatalf("finished=%v: usage = %+v, want 60 seconds", finished, row)
		}
	}
}
