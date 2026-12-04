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

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w1/m764 t004 against the real store: every service in a project with no
// environment moves into the first environment of its project, oldest first,
// that is not protected, isolated or IP-restricted, or leaves the project when
// it has none; each move is a service_moved row of the repair's system caller,
// and a second run changes nothing.
func TestPGSettleProjectOnlyServices(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	tenant, err := st.CreateWorkspace(ctx, "settle-"+ids.New(ids.Workspace), PlanHobby, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	project := func(name string) Project {
		t.Helper()
		p, err := st.CreateProject(ctx, tenant.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	environment := func(p Project, name, protected string, isolated bool, rules []core.IPAllowListEntry) Environment {
		t.Helper()
		e, err := st.CreateEnvironment(ctx, p.ID, tenant.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		if rules == nil {
			rules = core.DefaultEnvironmentAllowList()
		}
		if err := st.SetEnvironmentACL(ctx, e.ID, protected, isolated, rules); err != nil {
			t.Fatal(err)
		}
		return e
	}
	app := func(name string, p Project) App {
		t.Helper()
		a, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		// Project-only, as no write makes one any more.
		if _, err := pool.Exec(ctx, `UPDATE apps SET project_id = $1 WHERE id = $2`, p.ID, a.ID); err != nil {
			t.Fatal(err)
		}
		return a
	}
	mixed, guarded, empty, placed := project("mixed"), project("guarded"), project("empty"), project("placed")
	environment(mixed, "protected", "protected", false, nil)
	environment(mixed, "isolated", "unprotected", true, nil)
	environment(mixed, "restricted", "unprotected", false, []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24"}})
	open := environment(mixed, "open", "unprotected", false, nil)
	environment(mixed, "later", "unprotected", false, nil)
	environment(guarded, "protected", "protected", false, nil)
	settledEnv := environment(placed, "production", "unprotected", false, nil)

	web, worker, cron := app("web", mixed), app("worker", guarded), app("cron", empty)
	kept, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "kept", Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetEnvironmentServices(ctx, settledEnv.ID, placed.ID, tenant.ID, []string{kept.ID}, nil); err != nil {
		t.Fatal(err)
	}

	settled, err := st.SettleProjectOnlyServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mine := map[string]core.ServicePlacementChange{}
	for _, c := range settled {
		mine[c.ServiceID] = c
	}
	for _, c := range []struct {
		app                  App
		project, environment string
	}{{web, mixed.ID, open.ID}, {worker, "", ""}, {cron, "", ""}, {kept, placed.ID, settledEnv.ID}} {
		row, err := st.GetApp(ctx, c.app.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.ProjectID != c.project || row.EnvironmentID != c.environment {
			t.Errorf("%s: project %q environment %q, want %q and %q", c.app.Name, row.ProjectID, row.EnvironmentID, c.project, c.environment)
		}
		if _, moved := mine[c.app.ID]; moved == (c.app.ID == kept.ID) {
			t.Errorf("%s reported moved=%v", c.app.Name, moved)
		}
	}
	var rows int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM audit_events WHERE workspace_id = $1 AND verb = $2 AND caller = $3 AND caller_method = 'internal'
		   AND ((target = $4 AND project_to = $5 AND environment_to = $6) OR (target IN ($7, $8) AND project_to IS NULL AND environment_to IS NULL))`,
		tenant.ID, core.AuditVerbEnvironmentServiceMoved, placementRepairCaller,
		core.ServiceTarget(web.ID), mixed.ID, open.ID, core.ServiceTarget(worker.ID), core.ServiceTarget(cron.ID)).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 3 {
		t.Errorf("repair recorded %d service_moved rows, want 3", rows)
	}

	again, err := st.SettleProjectOnlyServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again {
		if _, ours := mine[c.ServiceID]; ours || c.ServiceID == kept.ID {
			t.Errorf("a second run moved %s", c.ServiceID)
		}
	}
}

// w1/m764 t004's guard: no service placement write leaves a service in a
// project with no environment. Every write a caller can reach is driven in
// turn, and after each one no row of the workspace is project-only.
func TestPGNoPlacementWriteLeavesAProjectOnlyService(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	t.Cleanup(pool.Close)
	tenant, err := st.CreateWorkspace(ctx, "no-loose-"+ids.New(ids.Workspace), PlanHobby, "fixture-owner")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	left, err := st.CreateProject(ctx, tenant.ID, "left")
	if err != nil {
		t.Fatal(err)
	}
	right, err := st.CreateProject(ctx, tenant.ID, "right")
	if err != nil {
		t.Fatal(err)
	}
	staging, err := st.CreateEnvironment(ctx, left.ID, tenant.ID, "staging")
	if err != nil {
		t.Fatal(err)
	}
	production, err := st.CreateEnvironment(ctx, right.ID, tenant.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	addSiblingEnvironment(t, st, production)
	var services []string
	for _, name := range []string{"web", "worker", "cron"} {
		a, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "nginx:1", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		services = append(services, a.ID)
	}
	noneLoose := func(step string) {
		t.Helper()
		var loose int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM apps WHERE tenant_id = $1 AND project_id IS NOT NULL AND environment_id IS NULL`, tenant.ID).Scan(&loose); err != nil {
			t.Fatal(err)
		}
		if loose != 0 {
			t.Fatalf("after %s, %d service(s) are in a project with no environment", step, loose)
		}
	}
	steps := []struct {
		name  string
		write func() error
	}{
		{"an environment's full list", func() error {
			_, err := st.SetEnvironmentServices(ctx, staging.ID, left.ID, tenant.ID, services, nil)
			return err
		}},
		{"a full list that drops one", func() error {
			_, err := st.SetEnvironmentServices(ctx, staging.ID, left.ID, tenant.ID, services[1:], nil)
			return err
		}},
		{"an environment's add", func() error {
			_, err := st.ChangeEnvironmentServices(ctx, production.ID, right.ID, tenant.ID, services[:1], true, nil)
			return err
		}},
		{"an environment's removal", func() error {
			_, err := st.ChangeEnvironmentServices(ctx, production.ID, right.ID, tenant.ID, services[:1], false, nil)
			return err
		}},
		{"a project's list that adds an outsider", func() error {
			_, err := st.SetProjectServices(ctx, right.ID, tenant.ID, services, nil)
			if err == nil {
				t.Error("a project's list added services in none of its environments")
			}
			return nil
		}},
		{"a project's list that drops a member", func() error {
			_, err := st.SetProjectServices(ctx, left.ID, tenant.ID, services[2:], nil)
			return err
		}},
		{"an environment's delete with a service in it", func() error {
			if _, err := st.ChangeEnvironmentServices(ctx, production.ID, right.ID, tenant.ID, services[:1], true, nil); err != nil {
				return err
			}
			return st.DeleteEnvironment(ctx, production.ID)
		}},
		{"the settle of what is left", func() error {
			_, err := st.SettleProjectOnlyServices(ctx)
			return err
		}},
	}
	for _, step := range steps {
		if err := step.write(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		noneLoose(step.name)
	}
}
