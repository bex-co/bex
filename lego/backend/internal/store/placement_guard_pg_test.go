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
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// guardFixture is one workspace with a project holding a production and a
// staging environment, against the real database.
type guardFixture struct {
	s             *PGStore
	pool          *pgxpool.Pool
	ten           Tenant
	proj          Project
	prod, staging Environment
	stamp         string
}

func newGuardFixture(t *testing.T) guardFixture {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := NewPGStore(pool)
	f := guardFixture{s: s, pool: pool, stamp: fmt.Sprintf("%d", time.Now().UnixNano())}
	if f.ten, err = s.CreateWorkspace(ctx, "guard-"+f.stamp, PlanHobby, "alice-"+f.stamp); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), f.ten.ID) })
	if f.proj, err = s.CreateProject(ctx, f.ten.ID, "stack-"+f.stamp); err != nil {
		t.Fatalf("create project: %v", err)
	}
	if f.prod, err = s.CreateEnvironment(ctx, f.proj.ID, f.ten.ID, "production"); err != nil {
		t.Fatalf("create prod: %v", err)
	}
	if f.staging, err = s.CreateEnvironment(ctx, f.proj.ID, f.ten.ID, "staging"); err != nil {
		t.Fatalf("create staging: %v", err)
	}
	return f
}

func (f guardFixture) app(t *testing.T, name string) App {
	t.Helper()
	app, err := f.s.CreateApp(context.Background(), App{TenantID: f.ten.ID, Name: name + "-" + f.stamp, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	return app
}

// awaitLockWait returns once a statement in the database waits for a lock.
func (f guardFixture) awaitLockWait(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var waiting bool
		if err := f.pool.QueryRow(context.Background(),
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`,
		).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no statement ever waited for a lock")
		}
	}
}

// placement is the app row's (project, environment), "" for NULL.
func (f guardFixture) placement(t *testing.T, appID string) (string, string) {
	t.Helper()
	var project, environment *string
	if err := f.pool.QueryRow(context.Background(), `SELECT project_id, environment_id FROM apps WHERE id = $1`, appID).Scan(&project, &environment); err != nil {
		t.Fatal(err)
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return deref(project), deref(environment)
}

// TestPGPlacementGuardRefusalRollsBackTheWrite is w4/m232 against the real
// transactions: each placement writer hands its guard the environment a row
// leaves while the row is locked, and a refusal commits nothing.
func TestPGPlacementGuardRefusalRollsBackTheWrite(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	s, pool, ten, proj, prod, staging := f.s, f.pool, f.ten, f.proj, f.prod, f.staging
	app := f.app(t, "web")
	place := func() *string {
		t.Helper()
		var env *string
		if err := pool.QueryRow(ctx, `SELECT environment_id FROM apps WHERE id = $1`, app.ID).Scan(&env); err != nil {
			t.Fatal(err)
		}
		return env
	}
	inProd := func(label string) {
		t.Helper()
		if env := place(); env == nil || *env != prod.ID {
			t.Fatalf("%s: environment = %v, want prod (the refused write must roll back)", label, env)
		}
	}
	if _, err := s.SetEnvironmentServices(ctx, prod.ID, proj.ID, ten.ID, []string{app.ID}, nil); err != nil {
		t.Fatalf("seed prod: %v", err)
	}

	refused := errors.New("refused")
	var left []string
	refuse := func(ids ...string) error {
		left = ids
		return refused
	}
	if _, err := s.SetEnvironmentServices(ctx, staging.ID, proj.ID, ten.ID, []string{app.ID}, refuse); !errors.Is(err, refused) {
		t.Fatalf("SetEnvironmentServices = %v, want the refusal", err)
	}
	if !slices.Equal(left, []string{prod.ID}) {
		t.Fatalf("guard saw %v leaving, want prod", left)
	}
	inProd("SetEnvironmentServices")

	left = nil
	if _, err := s.SetProjectServices(ctx, proj.ID, ten.ID, nil, refuse); !errors.Is(err, refused) {
		t.Fatalf("SetProjectServices = %v, want the refusal", err)
	}
	if !slices.Equal(left, []string{prod.ID}) {
		t.Fatalf("guard saw %v leaving, want prod", left)
	}
	inProd("SetProjectServices")

	left = nil
	if move, err := s.SetAppEnvironment(ctx, app.ID, proj.ID, staging.ID, refuse); !errors.Is(err, refused) || move != nil || !slices.Equal(left, []string{prod.ID}) {
		t.Fatalf("SetAppEnvironment = %+v, %v (exits %v), want the refusal of prod and no move", move, err, left)
	}
	inProd("SetAppEnvironment")

	// Admitted, the same write lands.
	if _, err := s.SetEnvironmentServices(ctx, staging.ID, proj.ID, ten.ID, []string{app.ID}, func(...string) error { return nil }); err != nil {
		t.Fatalf("admitted SetEnvironmentServices: %v", err)
	}
	if env := place(); env == nil || *env != staging.ID {
		t.Fatalf("admitted move left environment %v, want staging", env)
	}
}

// TestPGSetAppEnvironmentReportsTheMoveItMade (w9/093): the Blueprint
// regroup's row write moves a row only when its placement differs, and returns
// the move with both sides, nil for a repeat, which leaves updated_at alone. A
// Blueprint apply retried after a failed patch then records its move once.
func TestPGSetAppEnvironmentReportsTheMoveItMade(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	other, err := f.s.CreateProject(ctx, f.ten.ID, "other-"+f.stamp)
	if err != nil {
		t.Fatal(err)
	}
	otherProd, err := f.s.CreateEnvironment(ctx, other.ID, f.ten.ID, "production")
	if err != nil {
		t.Fatal(err)
	}
	app := f.app(t, "web")
	updatedAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := f.pool.QueryRow(ctx, `SELECT updated_at FROM apps WHERE id = $1`, app.ID).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	side := func(p *string) string {
		if p == nil {
			return "none"
		}
		return *p
	}
	var exits []string
	exit := func(ids ...string) error {
		exits = append(exits, ids...)
		return nil
	}
	in := func(project, environment string) string { return project + "/" + environment }
	for _, step := range []struct {
		name, project, environment string
		want                       string // "" = no move
		exits                      []string
	}{
		{"assign", f.proj.ID, f.staging.ID, "none/none->" + in(f.proj.ID, f.staging.ID), nil},
		{"keep", f.proj.ID, f.staging.ID, "", nil},
		{"another environment", f.proj.ID, f.prod.ID, in(f.proj.ID, f.staging.ID) + "->" + in(f.proj.ID, f.prod.ID), []string{f.staging.ID}},
		{"another project", other.ID, otherProd.ID, in(f.proj.ID, f.prod.ID) + "->" + in(other.ID, otherProd.ID), []string{f.prod.ID}},
		{"ungrouped", "", "", in(other.ID, otherProd.ID) + "->none/none", []string{otherProd.ID}},
		{"kept ungrouped", "", "", "", nil},
	} {
		exits = nil
		before := updatedAt()
		move, err := f.s.SetAppEnvironment(ctx, app.ID, step.project, step.environment, exit)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got := ""
		if move != nil {
			got = in(side(move.ProjectFrom), side(move.EnvironmentFrom)) + "->" + in(side(move.ProjectTo), side(move.EnvironmentTo))
		}
		if got != step.want || !slices.Equal(exits, step.exits) {
			t.Fatalf("%s: move %q exits %v, want %q exits %v", step.name, got, exits, step.want, step.exits)
		}
		if project, environment := f.placement(t, app.ID); project != step.project || environment != step.environment {
			t.Fatalf("%s: row placed in %q/%q, want %q/%q", step.name, project, environment, step.project, step.environment)
		}
		if moved := !updatedAt().Equal(before); moved != (move != nil) {
			t.Fatalf("%s: updated_at moved %t, want %t", step.name, moved, move != nil)
		}
	}
	if move, err := f.s.SetAppEnvironment(ctx, "srv-missing-"+f.stamp, f.proj.ID, f.prod.ID, nil); !errors.Is(err, ErrNotFound) || move != nil {
		t.Fatalf("a missing row = %+v, %v; want not found", move, err)
	}
}

// TestPGPlacementFunnelLocksItsRowsAgainstAConcurrentMove: a project
// membership write racing a transaction that moves one member into prod and a
// second service into the project. The funnel waits for the member's row and
// vets the environment it actually leaves (prod, not the staging an unlocked
// read saw), and the newcomer it never locked is left alone rather than pulled
// out of prod unvetted.
func TestPGPlacementFunnelLocksItsRowsAgainstAConcurrentMove(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()
	member, newcomer := f.app(t, "member"), f.app(t, "newcomer")
	if _, err := f.s.SetEnvironmentServices(ctx, f.staging.ID, f.proj.ID, f.ten.ID, []string{member.ID}, nil); err != nil {
		t.Fatalf("seed staging: %v", err)
	}

	mover, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mover.Rollback(ctx) }()
	if _, err := mover.Exec(ctx, `UPDATE apps SET environment_id = $2 WHERE id = $1`, member.ID, f.prod.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := mover.Exec(ctx, `UPDATE apps SET project_id = $2, environment_id = $3 WHERE id = $1`, newcomer.ID, f.proj.ID, f.prod.ID); err != nil {
		t.Fatal(err)
	}

	var left []string
	done := make(chan error, 1)
	go func() {
		_, err := f.s.SetProjectServices(ctx, f.proj.ID, f.ten.ID, nil, func(ids ...string) error {
			left = ids
			return nil
		})
		done <- err
	}()
	// Commit the move only once the funnel is waiting on its row lock.
	f.awaitLockWait(t)
	if err := mover.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("SetProjectServices: %v", err)
	}

	if !slices.Equal(left, []string{f.prod.ID}) {
		t.Fatalf("guard saw %v leaving, want prod (the member's committed environment)", left)
	}
	if project, environment := f.placement(t, member.ID); project != "" || environment != "" {
		t.Fatalf("member = (%q, %q), want out of the project", project, environment)
	}
	if project, environment := f.placement(t, newcomer.ID); project != f.proj.ID || environment != f.prod.ID {
		t.Fatalf("newcomer = (%q, %q), want untouched in prod", project, environment)
	}
}

// w31/039 + w31/482: SetProjectServices, SetEnvironmentServices, and
// ChangeEnvironmentServices(add=true) reject unknown, foreign-workspace, and
// build-source-carrier service IDs with core.ErrForbidden before clearing any
// existing member, without echoing arbitrary caller strings verbatim. Explicit
// empty lists still clear, legacy names still match, and ChangeEnvironmentServices(add=false)
// stays idempotent for non-members.
func TestPGServiceMembershipRejectsUnknownOrForeignBeforeClearing(t *testing.T) {
	f := newGuardFixture(t)
	ctx := context.Background()

	otherTenant, err := f.s.CreateWorkspace(ctx, "foreign-placement-"+ids.New(ids.Workspace), PlanHobby, "owner-foreign")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.s.DeleteTenant(context.Background(), otherTenant.ID) })

	member := f.app(t, "kept-web")
	foreignApp, err := f.s.CreateApp(ctx, App{TenantID: otherTenant.ID, Name: "foreign-web", Image: "nginx:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, []string{member.ID}, nil); err != nil {
		t.Fatal(err)
	}

	assertUntouched := func(label string) {
		t.Helper()
		if p, e := f.placement(t, member.ID); p != f.proj.ID || e != f.prod.ID {
			t.Fatalf("%s wiped existing member placement: got (%q, %q), want (%q, %q)", label, p, e, f.proj.ID, f.prod.ID)
		}
	}

	canary := "SECRET_CANARY_SRV_ID"
	for name, list := range map[string][]string{
		"unknown alone":     {canary},
		"unknown mixed":     {member.ID, canary},
		"foreign alone":     {foreignApp.ID},
		"foreign mixed":     {member.ID, foreignApp.ID},
		"empty string item": {""},
	} {
		t.Run(name, func(t *testing.T) {
			want := fmt.Sprintf("forbidden: serviceIds[%d] does not belong to workspace %q", len(list)-1, f.ten.ID)
			if _, err := f.s.SetProjectServices(ctx, f.proj.ID, f.ten.ID, list, nil); !errors.Is(err, core.ErrForbidden) || err.Error() != want {
				t.Fatalf("SetProjectServices(%v) = %v, want %q", list, err, want)
			}
			assertUntouched("SetProjectServices/" + name)

			if err := f.s.PreflightProjectServices(ctx, f.proj.ID, f.ten.ID, list, nil); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("PreflightProjectServices(%v) = %v, want ErrForbidden", list, err)
			}

			if _, err := f.s.SetEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, list, nil); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("SetEnvironmentServices(%v) = %v, want ErrForbidden", list, err)
			} else if strings.Contains(err.Error(), canary) || strings.Contains(err.Error(), foreignApp.ID) {
				t.Fatalf("SetEnvironmentServices echoed untrusted ID: %v", err)
			}
			assertUntouched("SetEnvironmentServices/" + name)

			if err := f.s.PreflightEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, list, true, false, nil); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("PreflightEnvironmentServices(replace, %v) = %v, want ErrForbidden", list, err)
			}

			if _, err := f.s.ChangeEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, list, true, nil); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("ChangeEnvironmentServices(add, %v) = %v, want ErrForbidden", list, err)
			}
			assertUntouched("ChangeEnvironmentServices(add)/" + name)

			if err := f.s.PreflightEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, list, false, true, nil); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("PreflightEnvironmentServices(add, %v) = %v, want ErrForbidden", list, err)
			}
		})
	}

	// Removing a non-member stays an idempotent no-op.
	if _, err := f.s.ChangeEnvironmentServices(ctx, f.prod.ID, f.proj.ID, f.ten.ID, []string{canary}, false, nil); err != nil {
		t.Fatalf("ChangeEnvironmentServices(remove non-member) = %v, want nil", err)
	}
	assertUntouched("ChangeEnvironmentServices(remove non-member)")

	// Legacy name matching continues to work.
	if _, err := f.s.SetEnvironmentServices(ctx, f.staging.ID, f.proj.ID, f.ten.ID, []string{member.Name}, nil); err != nil {
		t.Fatalf("SetEnvironmentServices by legacy name: %v", err)
	}
	if p, e := f.placement(t, member.ID); p != f.proj.ID || e != f.staging.ID {
		t.Fatalf("legacy name placement = (%q, %q), want (%q, %q)", p, e, f.proj.ID, f.staging.ID)
	}

	// Explicit empty list still clears membership intentionally.
	if _, err := f.s.SetEnvironmentServices(ctx, f.staging.ID, f.proj.ID, f.ten.ID, []string{}, nil); err != nil {
		t.Fatalf("SetEnvironmentServices([]): %v", err)
	}
	if p, e := f.placement(t, member.ID); p != "" || e != "" {
		t.Fatalf("after empty clear: (%q, %q), want empty", p, e)
	}
}
