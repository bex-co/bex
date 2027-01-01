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
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The plan fee against a real database: what each way onto a paid plan is
// charged, and what an idle month is not (w4/m689, docs/ADR030 §2, §19).

// feeMonth is a past month no test's own rows, written at the real present,
// fall in.
var feeMonth = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// feeClose is the first moment feeMonth's fees are written.
var feeClose = feeMonth.AddDate(0, 1, 0).Add(monthCloseDelay)

type planFeeFixture struct {
	*testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	st   *store.PGStore
	svc  *Service
}

// newPlanFeeFixture is a usage service whose plan fees went live a year before
// feeMonth, on a clock at now.
func newPlanFeeFixture(t *testing.T, now time.Time) planFeeFixture {
	t.Helper()
	st, pool, ctx := newCronMinimumStore(t)
	st.PlanFeeStart = feeMonth.AddDate(-1, 0, 0)
	svc := NewService(&core.Base{Client: datastoreClient(t, "", nil, nil), Clock: clockAt(now)}, st, "", nil)
	svc.PlanFees = st
	return planFeeFixture{T: t, ctx: ctx, pool: pool, st: st, svc: svc}
}

// reopen makes February the last month whose fees are written.
func (f planFeeFixture) reopen() {
	f.Helper()
	f.exec(`INSERT INTO usage_meter_cursors (kind, last_window) VALUES ('plan_fee_microusd', $1)
		ON CONFLICT (kind) DO UPDATE SET last_window = EXCLUDED.last_window`, feeMonth.AddDate(0, -1, 0))
}

func (f planFeeFixture) exec(sql string, args ...any) {
	f.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		f.Fatal(err)
	}
}

// workspace is a workspace on plan since before feeMonth, charged from from
// (never, when zero).
func (f planFeeFixture) workspace(name, plan string, from time.Time) string {
	f.Helper()
	w, err := f.st.CreateTenant(f.ctx, name, plan)
	if err != nil {
		f.Fatal(err)
	}
	f.exec(`UPDATE workspace_plan_periods SET started_at = $2, fee_from = $3 WHERE workspace_id = $1`,
		w.ID, feeMonth.AddDate(0, -3, 0), nullable(from))
	return w.ID
}

func nullable(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// activity records an allowed audit event of a member in feeMonth.
func (f planFeeFixture) activity(workspaceID, method, verb string, outcome core.AuditOutcome) {
	f.Helper()
	f.exec(`INSERT INTO audit_events (id, workspace_id, caller, caller_method, verb, resource, outcome, at)
		VALUES ($1, $2, 'user-1', $3, $4, 'service', $5, $6)`,
		fmt.Sprintf("aud-%s-%s-%s-%s", workspaceID, method, verb, outcome), workspaceID, method, verb, string(outcome), feeMonth.AddDate(0, 0, 9))
}

// fees are the plan fee rows written, in cents, a waiver's negative, as
// "workspace plan window cents", sorted.
func (f planFeeFixture) fees() []string {
	f.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT workspace_id, kind, tier, service_id, resource_kind, window_start, quantity FROM usage_hourly
		WHERE kind IN ('plan_fee_microusd', 'plan_fee_waived_microusd')`)
	if err != nil {
		f.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var r store.HourlyRow
		if err := rows.Scan(&r.WorkspaceID, &r.Kind, &r.Tier, &r.ServiceID, &r.ResourceKind, &r.WindowStart, &r.Quantity); err != nil {
			f.Fatal(err)
		}
		if r.ServiceID != r.WorkspaceID || r.ResourceKind != store.ResourceKindWorkspacePlan || r.Quantity%10_000 != 0 {
			f.Errorf("row %+v: want the workspace's own plan line in whole cents", r)
		}
		cents := r.Quantity / 10_000
		if r.Kind == store.UsageKindPlanFeeWaivedMicroUSD {
			cents = -cents
		}
		out = append(out, fee(r.WorkspaceID, r.Tier, r.WindowStart, cents))
	}
	if err := rows.Err(); err != nil {
		f.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func fee(workspaceID, plan string, window time.Time, cents int64) string {
	return fmt.Sprintf("%s %s %s %d", workspaceID, plan, window.UTC().Format("2006-01-02T15"), cents)
}

func (f planFeeFixture) want(want ...string) {
	f.Helper()
	slices.Sort(want)
	if got := f.fees(); !slices.Equal(got, want) && len(got)+len(want) > 0 {
		f.Errorf("plan fee rows:\n got %q\nwant %q", got, want)
	}
}

// closes closes feeMonth at now and wants the workspace's fee, with its waiver
// when waived.
func (f planFeeFixture) closes(now time.Time, id, plan string, cents int64, waived bool) {
	f.Helper()
	want := []string{fee(id, plan, lastHour(feeMonth), cents)}
	if waived {
		want = append(want, fee(id, plan, lastHour(feeMonth), -cents))
	}
	f.svc.chargePlanFees(f.ctx, now)
	f.want(want...)
}

// A closed month charges each workspace once: the whole fee, the part of it
// from the day it started, each plan of a month that changed plans, and nothing
// where there was no notice, no fee of its own or no bill.
func TestPlanFeesOfAClosedMonth(t *testing.T) {
	f := newPlanFeeFixture(t, feeClose)
	long, end, last := feeMonth.AddDate(0, -2, 0), feeMonth.AddDate(0, 1, 0), lastHour(feeMonth)

	pro := f.workspace("pro", store.PlanPro, long)
	scale := f.workspace("scale", store.PlanScale, long)
	noticed := f.workspace("noticed", store.PlanPro, feeMonth.AddDate(0, 0, 15).Add(12*time.Hour)) // half of March
	later := f.workspace("later", store.PlanPro, end)
	unnoticed := f.workspace("unnoticed", store.PlanPro, time.Time{})
	f.workspace("enterprise", store.PlanEnterprise, long)
	f.workspace("hobby", store.PlanHobby, time.Time{})

	// Pro until the 11th, Scale after it.
	upgraded := f.workspace("upgraded", store.PlanPro, long)
	tenDays := feeMonth.AddDate(0, 0, 10)
	f.exec(`UPDATE workspace_plan_periods SET ended_at = $2 WHERE workspace_id = $1`, upgraded, tenDays)
	f.exec(`INSERT INTO workspace_plan_periods (workspace_id, started_at, plan, fee_exempt, fee_from) VALUES ($1, $2, 'scale', false, $3)`, upgraded, tenDays, long)
	// Down to Hobby on the 11th: the fee stops there.
	downgraded := f.workspace("downgraded", store.PlanPro, long)
	f.exec(`UPDATE workspace_plan_periods SET ended_at = $2 WHERE workspace_id = $1`, downgraded, tenDays)

	for _, id := range []string{pro, scale, noticed, later, unnoticed, upgraded, downgraded} {
		f.activity(id, core.MethodSession, "services.Create", core.AuditAllowed)
	}

	f.reopen()
	f.svc.chargePlanFees(f.ctx, feeClose.Add(-time.Second))
	f.want() // the month may still change

	want := []string{
		fee(pro, store.PlanPro, last, 1750),
		fee(scale, store.PlanScale, last, 34930),
		fee(noticed, store.PlanPro, last, 875),
		fee(upgraded, store.PlanPro, last, 565),     // 1750 × 10/31
		fee(upgraded, store.PlanScale, last, 23662), // 34930 × 21/31
		fee(downgraded, store.PlanPro, last, 565),
	}
	f.svc.chargePlanFees(f.ctx, feeClose)
	f.want(want...)
	// A second pass, and one that finds the month open again, charge nothing more.
	f.svc.chargePlanFees(f.ctx, feeClose.Add(time.Hour))
	f.reopen()
	f.svc.chargePlanFees(f.ctx, feeClose.Add(2*time.Hour))
	f.want(want...)
	// Nor does one after the month's rows were compacted.
	if _, err := f.st.CompactUsage(f.ctx, end); err != nil {
		t.Fatal(err)
	}
	f.reopen()
	f.svc.chargePlanFees(f.ctx, feeClose.Add(3*time.Hour))
	f.want()
}

// Before the start date, and without one, nothing is charged or recorded.
func TestPlanFeesNotLive(t *testing.T) {
	for name, start := range map[string]time.Time{"unset": {}, "in the future": feeClose.Add(time.Hour)} {
		t.Run(name, func(t *testing.T) {
			f := newPlanFeeFixture(t, feeClose)
			f.st.PlanFeeStart = start
			id := f.workspace("pro", store.PlanPro, feeMonth.AddDate(0, -2, 0))
			f.svc.chargePlanFees(f.ctx, feeClose)
			if err := (PlanFeeSettlement{f.svc}).SettlePlanFee(f.ctx, id); err != nil {
				t.Fatal(err)
			}
			f.want()
			var months, cursors int
			if err := f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM workspace_service_months), (SELECT count(*) FROM usage_meter_cursors)`).Scan(&months, &cursors); err != nil {
				t.Fatal(err)
			}
			if months+cursors != 0 {
				t.Errorf("recorded %d service months and %d cursors, want none", months, cursors)
			}
			accrued, planFee, _, err := f.svc.planFeeUsage(f.ctx, id, nil, feeClose)
			if err != nil || len(accrued) != 0 || planFee != nil {
				t.Errorf("a usage read shows %v, %v (%v), want no fee", accrued, planFee, err)
			}
		})
	}
}

// The waiver (ADR030 §19): a month with no service, in any state, and no
// activity of a member or an API key gets one line that takes the fee off.
func TestPlanFeeWaiver(t *testing.T) {
	charged, from := feeMonth.AddDate(0, 0, 3), feeMonth.AddDate(0, -2, 0)
	for _, tc := range []struct {
		name   string
		setup  func(f planFeeFixture, id string)
		waived bool
	}{
		{"empty", func(planFeeFixture, string) {}, true},
		{"only a sign-in, a sign-out, a refusal and bex's own work", func(f planFeeFixture, id string) {
			f.activity(id, core.MethodSession, core.AuditVerbLogin, core.AuditAllowed)
			f.activity(id, core.MethodSession, core.AuditVerbLogout, core.AuditAllowed)
			f.activity(id, core.MethodSession, "services.Create", core.AuditDenied)
			f.activity(id, "internal", "services.Move", core.AuditAllowed)
			f.activity(id, "control-plane", "billing.CompChanged", core.AuditAllowed)
		}, true},
		{"a service created after the month", func(f planFeeFixture, id string) {
			f.app(id, feeMonth.AddDate(0, 1, 0), false)
		}, true},
		{"a member's deploy", func(f planFeeFixture, id string) {
			f.activity(id, core.MethodSession, "deploys.Create", core.AuditAllowed)
		}, false},
		{"an API key's deploy", func(f planFeeFixture, id string) {
			f.activity(id, core.MethodOAuth2, "deploys.Create", core.AuditAllowed)
		}, false},
		{"a suspended service", func(f planFeeFixture, id string) {
			f.app(id, feeMonth.AddDate(0, -2, 0), true)
		}, false},
		{"a suspended service held for an hour", func(f planFeeFixture, id string) {
			app := f.app(id, charged, true)
			f.svc.chargePlanFees(f.ctx, charged.Add(30*time.Minute))
			f.exec(`DELETE FROM apps WHERE id = $1`, app)
		}, false},
		{"a database", func(f planFeeFixture, id string) {
			f.database(id, feeMonth.AddDate(0, -1, 0))
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPlanFeeFixture(t, feeClose)
			id := f.workspace("pro", store.PlanPro, from)
			f.reopen()
			tc.setup(f, id)
			f.closes(feeClose, id, store.PlanPro, 1750, tc.waived)
			f.reopen()
			f.closes(feeClose.Add(time.Hour), id, store.PlanPro, 1750, tc.waived)
		})
	}
}

// app is a service of the workspace created at at.
func (f planFeeFixture) app(workspaceID string, at time.Time, suspended bool) string {
	f.Helper()
	app, err := f.st.CreateApp(f.ctx, store.App{TenantID: workspaceID, Name: "web", Type: appv1alpha1.TypeWebService, Image: "busybox:1", Branch: "main", Port: 3000, Replicas: 1, Tier: "starter"})
	if err != nil {
		f.Fatal(err)
	}
	f.exec(`UPDATE apps SET created_at = $2, suspended = $3 WHERE id = $1`, app.ID, at, suspended)
	return app.ID
}

func (f planFeeFixture) database(workspaceID string, at time.Time) {
	f.Helper()
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-fee", Namespace: "default",
		Labels: map[string]string{core.LabelTenant: workspaceID}, CreationTimestamp: metav1.NewTime(at)}}
	if err := f.svc.Client.Create(f.ctx, db); err != nil {
		f.Fatal(err)
	}
}

// An organization pays one fee, on its primary workspace, and it is waived
// only when every workspace of the organization and the organization itself
// were idle.
func TestPlanFeeOfAnOrganization(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(f planFeeFixture, org, secondary string)
		waived bool
	}{
		{"idle", func(planFeeFixture, string, string) {}, true},
		{"a secondary workspace holds a service", func(f planFeeFixture, _, secondary string) {
			f.app(secondary, feeMonth.AddDate(0, -1, 0), true)
		}, false},
		{"a secondary workspace is active", func(f planFeeFixture, _, secondary string) {
			f.activity(secondary, core.MethodSession, "envgroups.Create", core.AuditAllowed)
		}, false},
		{"the organization is active", func(f planFeeFixture, org, _ string) {
			f.activity(org, core.MethodSession, "organizations.Rename", core.AuditAllowed)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPlanFeeFixture(t, feeClose)
			primary, err := f.st.CreateTenant(f.ctx, "primary", store.PlanPro)
			if err != nil {
				t.Fatal(err)
			}
			f.exec(`INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, 'user-1', 'admin')`, primary.ID)
			_, org, _, err := f.st.UpgradeToOrganization(f.ctx, primary.ID, store.PlanScale, []string{"user-1"}, feeMonth)
			if err != nil {
				t.Fatal(err)
			}
			secondary, err := f.st.CreateOrganizationWorkspace(f.ctx, org.ID, "secondary", store.PrivacyPublic, "user-1")
			if err != nil {
				t.Fatal(err)
			}
			f.exec(`DELETE FROM workspace_plan_periods WHERE ended_at IS NOT NULL`)
			f.exec(`UPDATE workspace_plan_periods SET started_at = $1`, feeMonth.AddDate(0, -3, 0))
			f.exec(`UPDATE workspace_plan_periods SET fee_from = $1 WHERE NOT fee_exempt`, feeMonth.AddDate(0, -2, 0))
			tc.setup(f, org.ID, secondary.ID)

			f.closes(feeClose, primary.ID, store.PlanScale, 34930, tc.waived)
		})
	}
}

// Settling a workspace's balance charges what its month has accrued, in the
// last closed hour. If the workspace then stays, the month's close charges only
// the rest.
func TestSettlePlanFeeThenClose(t *testing.T) {
	now := feeMonth.AddDate(0, 0, 15).Add(12*time.Hour + 10*time.Minute)
	f := newPlanFeeFixture(t, now)
	id := f.workspace("pro", store.PlanPro, feeMonth.AddDate(0, -2, 0))
	other := f.workspace("other", store.PlanPro, feeMonth.AddDate(0, -2, 0))
	for _, ws := range []string{id, other} {
		f.activity(ws, core.MethodSession, "services.Create", core.AuditAllowed)
	}
	// February's close has not run, so it is settled too: idle, so waived.
	for range 2 {
		if err := (PlanFeeSettlement{f.svc}).SettlePlanFee(f.ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	february := lastHour(feeMonth.AddDate(0, -1, 0))
	settled := []string{
		fee(id, store.PlanPro, february, 1750),
		fee(id, store.PlanPro, february, -1750),
		fee(id, store.PlanPro, now.Truncate(time.Hour).Add(-time.Hour), 875),
	}
	f.want(settled...)
	// A later pass closes March for everyone.
	f.reopen()
	f.svc.chargePlanFees(f.ctx, feeClose)
	f.want(append(settled, fee(id, store.PlanPro, lastHour(feeMonth), 875), fee(other, store.PlanPro, lastHour(feeMonth), 1750))...)
}

// A settle in a month that is idle so far writes the waiver with the fee so
// far (the settler's step 2). If the workspace then becomes active before
// the month ends — a card removal's settle leaves it in place to do exactly
// that — the month is not idle, so its close must charge the whole fee: the
// waiver the settle wrote comes back in the fee gross, or the month nets
// only what accrued before the settle.
func TestSettlePlanFeeWhileIdleThenActivityChargesFullFeeAtClose(t *testing.T) {
	now := feeMonth.AddDate(0, 0, 15).Add(12*time.Hour + 10*time.Minute)
	f := newPlanFeeFixture(t, now)
	id := f.workspace("pro", store.PlanPro, feeMonth.AddDate(0, -2, 0))
	if err := (PlanFeeSettlement{f.svc}).SettlePlanFee(f.ctx, id); err != nil {
		t.Fatal(err)
	}
	february := lastHour(feeMonth.AddDate(0, -1, 0))
	settledWindow := now.Truncate(time.Hour).Add(-time.Hour)
	settled := []string{
		fee(id, store.PlanPro, february, 1750),
		fee(id, store.PlanPro, february, -1750),
		fee(id, store.PlanPro, settledWindow, 875),
		fee(id, store.PlanPro, settledWindow, -875),
	}
	f.want(settled...)
	// Activity after the settle, still inside feeMonth.
	f.exec(`INSERT INTO audit_events (id, workspace_id, caller, caller_method, verb, resource, outcome, at)
		VALUES ($1, $2, 'user-1', $3, $4, 'service', $5, $6)`,
		fmt.Sprintf("aud-%s-after-settle", id), id, core.MethodSession, "deploys.Create", string(core.AuditAllowed), feeMonth.AddDate(0, 0, 19))
	f.reopen()
	f.svc.chargePlanFees(f.ctx, feeClose)
	// The close writes the month's whole fee again in gross (1750 at the
	// last hour, beside the settle's 875 and its -875 waiver): net 1750.
	f.want(append(settled, fee(id, store.PlanPro, lastHour(feeMonth), 1750))...)
}
