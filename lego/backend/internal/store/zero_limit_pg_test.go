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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestPGHistoryReadsTakeAZeroLimitsFirstThousand: Render answers an explicit
// zero limit on a service's events with the first 1000 and a cursor at the
// 1000th with the rest, and on its deploys with every row (read live
// 2026-12-24, w6/m1164); bex bounds both at the first 1000
// (core.ZeroFirstThousand). Of 1,003 rows each history read answers 1000 for
// that page and the other three after the 1000th, while every other limit
// past Render's 100 keeps the store's own clamp.
func TestPGHistoryReadsTakeAZeroLimitsFirstThousand(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	tenant, err := st.CreateWorkspace(ctx, "zero-limit-"+ids.New(ids.Workspace), PlanHobby, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_ = st.DeleteTenant(context.Background(), tenant.ID)
	})
	newApp := func(name string) App {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "nginx:1", Type: "web_service",
			Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	const total, zero = 1003, int(core.ZeroFirstThousand)
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-2 * time.Hour)

	deployed := newApp("deployed")
	if _, err := pool.Exec(ctx, `DELETE FROM deploys WHERE app_id = $1`, deployed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO deploys (id, app_id, trigger, status, created_at, finished_at)
		SELECT 'dep-' || lpad(g::text, 20, '0'), $1, 'api', 'live', $2::timestamptz + g * interval '1 second', $2::timestamptz + g * interval '1 second'
		FROM generate_series(1, $3) g`, deployed.ID, base, total); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[int]int{0: core.MaxPageLimit, 101: core.MaxPageLimit, 999: core.MaxPageLimit, zero: zero} {
		if got, err := st.ListDeploys(ctx, deployed.ID, DeployFilter{Limit: limit}); err != nil || len(got) != want {
			t.Errorf("ListDeploys(limit %d) = %d deploys, %v; want %d", limit, len(got), err, want)
		}
	}
	first, err := st.ListDeploys(ctx, deployed.ID, DeployFilter{Limit: zero})
	if err != nil || len(first) != zero {
		t.Fatalf("ListDeploys(the first 1000) = %d, %v", len(first), err)
	}
	if rest, err := st.ListDeploys(ctx, deployed.ID, DeployFilter{Limit: zero, Cursor: first[zero-1].ID}); err != nil || len(rest) != total-zero {
		t.Errorf("ListDeploys(the first 1000 after the 1000th) = %d deploys, %v; want the other %d", len(rest), err, total-zero)
	}

	audited := newApp("audited")
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_events (id, workspace_id, resource, target, verb, caller, outcome, at)
		SELECT 'aud-' || lpad(g::text, 20, '0'), $1, $2, $3, 'apps.Scale', 'fixture-owner', 'allowed', $4::timestamptz + g * interval '1 second'
		FROM generate_series(1, $5) g`,
		tenant.ID, core.WorkspaceObject(tenant.ID), core.ServiceTarget(audited.ID), base, total); err != nil {
		t.Fatal(err)
	}
	read := func(limit int, after ServiceEventRow) []ServiceEventRow {
		t.Helper()
		rows, err := st.ListServiceEvents(ctx, audited.ID, tenant.ID, ServiceEventFilter{
			Since: base, Verbs: []string{"apps.Scale"}, AfterAt: after.At, AfterKey: after.Key, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	for limit, want := range map[int]int{0: core.DefaultPageLimit, 101: core.DefaultPageLimit, zero: zero} {
		if got := read(limit, ServiceEventRow{}); len(got) != want {
			t.Errorf("ListServiceEvents(limit %d) = %d events, want %d", limit, len(got), want)
		}
	}
	events := read(zero, ServiceEventRow{})
	if rest := read(zero, events[zero-1]); len(rest) != total-zero {
		t.Errorf("ListServiceEvents(the first 1000 after the 1000th) = %d events, want the other %d", len(rest), total-zero)
	}
}
