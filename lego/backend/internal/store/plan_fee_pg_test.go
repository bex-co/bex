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

package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// openPlanPeriod is a workspace's current plan period.
type openPlanPeriod struct {
	plan    string
	exempt  bool
	feeFrom *time.Time
	noticed bool
}

func readOpenPlanPeriod(t *testing.T, st *PGStore, workspaceID string) openPlanPeriod {
	t.Helper()
	var p openPlanPeriod
	if err := st.Pool.QueryRow(context.Background(), `
		SELECT plan, fee_exempt, fee_from, fee_notice_sent_at IS NOT NULL FROM workspace_plan_periods
		WHERE workspace_id = $1 AND ended_at IS NULL`, workspaceID).Scan(&p.plan, &p.exempt, &p.feeFrom, &p.noticed); err != nil {
		t.Fatalf("open plan period of %s: %v", workspaceID, err)
	}
	return p
}

// w4/m689: a plan's fee starts at once for a customer who chose the plan after
// the fees went live, and never by itself for one who was already on it, was
// put on it by bex, or owes no fee of its own. A change between paid plans
// keeps the announced date, except that an upgrade is charged from the upgrade.
func TestPGPlanFeeStartsWithTheCustomersChoice(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	var tb testing.TB = t // the running subtest
	must := func(err error) {
		tb.Helper()
		if err != nil {
			tb.Fatal(err)
		}
	}
	started := time.Now().Add(-time.Second)
	announced := started.AddDate(0, 0, 30).UTC().Truncate(time.Second)
	existing := func(plan string) func() string {
		return func() string {
			w, err := st.CreateTenant(ctx, "fee-existing", plan)
			must(err)
			return w.ID
		}
	}
	noticed := func(plan string) func() string {
		return func() string {
			id := existing(plan)()
			_, err := st.Pool.Exec(ctx, `UPDATE workspace_plan_periods SET fee_from = $2, fee_notice_sent_at = now() WHERE workspace_id = $1`, id, announced)
			must(err)
			return id
		}
	}
	move := func(plans ...string) func(id string) string {
		return func(id string) string {
			for _, p := range plans {
				_, err := st.UpdateTenantPlan(ctx, id, p)
				must(err)
			}
			return id
		}
	}
	flagged := func(flag string, on bool) func(id string) string {
		return func(id string) string {
			_, _, err := st.SetBillingException(ctx, id, flag, on, "operator", "test", time.Now())
			must(err)
			return id
		}
	}
	type start string
	const (
		never, now, later start = "never", "from now", "from the announced date"
	)
	for name, tc := range map[string]struct {
		before func() string // runs before the fees are live
		after  func(id string) string
		plan   string
		exempt bool
		want   start
	}{
		"a new Pro workspace": {after: func(string) string {
			w, err := st.CreateWorkspace(ctx, "fee-new", PlanPro, "fee-owner")
			must(err)
			return w.ID
		}, plan: PlanPro, want: now},
		"a new Pro workspace with a payment method": {after: func(string) string {
			a, err := st.CreateWorkspaceCreationAttempt(ctx, "fee-owner", "fee-attempt", PlanPro, "owner@example.com", false, time.Now().Add(time.Hour))
			must(err)
			w, err := st.FinalizeWorkspaceCreation(ctx, a.ID, "fee-owner", time.Now())
			must(err)
			return w.ID
		}, plan: PlanPro, want: now},
		"a new Hobby workspace": {after: func(string) string {
			w, err := st.CreateWorkspace(ctx, "fee-hobby", PlanHobby, "fee-owner")
			must(err)
			return w.ID
		}, plan: PlanHobby, want: never},
		"a workspace bex creates":            {after: func(string) string { return existing(PlanPro)() }, plan: PlanPro, want: never},
		"on Pro already":                     {before: existing(PlanPro), plan: PlanPro, want: never},
		"upgraded to Pro before the start":   {before: func() string { return move(PlanPro)(existing(PlanHobby)()) }, plan: PlanPro, want: never},
		"upgraded to Pro":                    {before: existing(PlanHobby), after: move(PlanPro), plan: PlanPro, want: now},
		"a retried upgrade":                  {before: existing(PlanHobby), after: move(PlanPro, PlanPro), plan: PlanPro, want: now},
		"upgraded with no notice yet":        {before: existing(PlanPro), after: move(PlanScale), plan: PlanScale, want: now},
		"upgraded after its notice":          {before: noticed(PlanPro), after: move(PlanScale), plan: PlanScale, want: now},
		"downgraded with no notice yet":      {before: existing(PlanScale), after: move(PlanPro), plan: PlanPro, want: never},
		"downgraded after its notice":        {before: noticed(PlanScale), after: move(PlanPro), plan: PlanPro, want: later},
		"downgraded to Hobby after a notice": {before: noticed(PlanPro), after: move(PlanHobby), plan: PlanHobby, want: never},
		"excluded from billing":              {before: noticed(PlanPro), after: flagged(BillingExcluded, true), plan: PlanPro, exempt: true, want: never},
		"comped, then upgraded":              {before: func() string { return flagged(BillingComped, true)(existing(PlanPro)()) }, after: move(PlanScale), plan: PlanScale, exempt: true, want: never},
		"no longer comped":                   {before: func() string { return flagged(BillingComped, true)(existing(PlanPro)()) }, after: flagged(BillingComped, false), plan: PlanPro, want: never},
	} {
		t.Run(name, func(t *testing.T) {
			tb = t
			st.PlanFeeStart = time.Time{}
			id := ""
			if tc.before != nil {
				id = tc.before()
			}
			st.PlanFeeStart = started
			if tc.after != nil {
				id = tc.after(id)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(ctx, id) })
			got := readOpenPlanPeriod(t, st, id)
			if got.plan != tc.plan || got.exempt != tc.exempt {
				t.Errorf("open period = %s, exempt %t; want %s, %t", got.plan, got.exempt, tc.plan, tc.exempt)
			}
			at := never
			switch {
			case got.feeFrom == nil:
			case got.feeFrom.Equal(announced):
				at = later
			case !got.feeFrom.Before(started) && !got.feeFrom.After(time.Now().Add(time.Second)):
				at = now
			default:
				at = start(got.feeFrom.String())
			}
			if at != tc.want {
				t.Errorf("the fee starts %s, want %s", at, tc.want)
			}
		})
	}
}

// w4/m689, ADR030 §2: an organization pays one fee, on its primary workspace:
// a workspace it creates or takes in owes none, and when the organization is
// dissolved its primary goes on paying on the plan it moves to.
func TestPGPlanFeeOfAnOrganization(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	st.PlanFeeStart = time.Now().Add(-time.Hour)
	primary, err := st.CreateWorkspace(ctx, "fee-primary", PlanPro, "fee-org-owner")
	if err != nil {
		t.Fatal(err)
	}
	joined, err := st.CreateWorkspace(ctx, "fee-joined", PlanPro, "fee-org-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(ctx, joined.ID); _ = st.DeleteTenant(ctx, primary.ID) })
	_, org, _, err := st.UpgradeToOrganization(ctx, primary.ID, PlanScale, []string{"fee-org-owner"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	secondary, err := st.CreateOrganizationWorkspace(ctx, org.ID, "fee-secondary", PrivacyPublic, "fee-org-owner")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AttachWorkspaceToOrganization(ctx, joined.ID, org.ID); err != nil {
		t.Fatal(err)
	}
	if p := readOpenPlanPeriod(t, st, primary.ID); p.plan != PlanScale || p.exempt || p.feeFrom == nil {
		t.Errorf("primary = %+v, want the charged Scale fee", p)
	}
	for name, id := range map[string]string{"created": secondary.ID, "joined": joined.ID} {
		if p := readOpenPlanPeriod(t, st, id); p.plan != PlanScale || !p.exempt || p.feeFrom != nil {
			t.Errorf("%s workspace = %+v, want Scale with no fee of its own", name, p)
		}
	}

	if err := st.DeleteTenant(ctx, secondary.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteTenant(ctx, joined.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DissolveOrganization(ctx, org.ID, PlanPro); err != nil {
		t.Fatal(err)
	}
	if p := readOpenPlanPeriod(t, st, primary.ID); p.plan != PlanPro || p.exempt || p.feeFrom == nil {
		t.Errorf("former primary = %+v, want the charged Pro fee", p)
	}
	// Each stretch of time is on one plan: no gap, no overlap.
	var broken int
	if err := st.Pool.QueryRow(ctx, `
		SELECT count(*) FROM (SELECT ended_at, lead(started_at) OVER (ORDER BY started_at) AS next
			FROM workspace_plan_periods WHERE workspace_id = $1) p
		WHERE ended_at IS DISTINCT FROM next`, primary.ID).Scan(&broken); err != nil || broken != 0 {
		t.Errorf("%d plan periods of the primary do not meet the next (%v)", broken, err)
	}
}

// w4/m689: a notice is claimed by one sender at a time, gives the period its
// start date only once it was sent, and is not owed again.
func TestPGPlanFeeNoticeClaims(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	fees := []string{PlanPro, PlanScale}
	ids := map[string]string{}
	for name, plan := range map[string]string{"pro": PlanPro, "scale": PlanScale, "changes": PlanScale, "hobby": PlanHobby, "enterprise": PlanEnterprise, "excluded": PlanPro} {
		w, err := st.CreateTenant(ctx, "fee-notice-"+name, plan)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = w.ID
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, w.ID) })
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE tenants SET billing_excluded = true WHERE id = $1`, ids["excluded"]); err != nil {
		t.Fatal(err)
	}
	st.PlanFeeStart = time.Now().Add(-time.Hour)
	claim := func(lease time.Duration) map[string]PlanFeeNotice {
		t.Helper()
		due, err := st.ClaimPlanFeeNotices(ctx, fees, lease)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]PlanFeeNotice{}
		for _, n := range due {
			for name, id := range ids {
				if n.WorkspaceID == id {
					out[name] = n
				}
			}
		}
		return out
	}
	want := func(got map[string]PlanFeeNotice, names ...string) {
		t.Helper()
		var have []string
		for name, n := range got {
			have = append(have, name)
			if n.WorkspaceName != "fee-notice-"+name {
				t.Errorf("notice for %s names the workspace %q", name, n.WorkspaceName)
			}
		}
		slices.Sort(have)
		if fmt.Sprint(have) != fmt.Sprint(names) {
			t.Errorf("claimed %v, want %v", have, names)
		}
	}
	due := claim(0) // a lease that is over at once, as after a failed send
	want(due, "changes", "pro", "scale")
	due = claim(time.Hour)
	want(due, "changes", "pro", "scale")
	want(claim(time.Hour)) // another replica while this one sends

	sent := time.Now().UTC().Truncate(time.Microsecond)
	from := sent.AddDate(0, 0, 31)
	// The customer moves to Pro while the Scale notice is being sent: that
	// notice named another price, so the new plan is owed its own.
	if _, err := st.UpdateTenantPlan(ctx, ids["changes"], PlanPro); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pro", "changes"} {
		if err := st.RecordPlanFeeNotice(ctx, due[name], sent, from); err != nil {
			t.Fatal(err)
		}
	}
	if p := readOpenPlanPeriod(t, st, ids["pro"]); p.feeFrom == nil || !p.feeFrom.Equal(from) || !p.noticed {
		t.Errorf("after the notice = %+v, want the fee from %s", p, from)
	}
	for _, name := range []string{"scale", "changes"} {
		if p := readOpenPlanPeriod(t, st, ids[name]); p.feeFrom != nil || p.noticed {
			t.Errorf("%s = %+v, want no start date without a recorded notice", name, p)
		}
	}
	want(claim(time.Hour), "changes")
}
