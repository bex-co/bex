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
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// The record starts false, is written once and survives the resource, and a
// workspace that does not exist is not "never created one" (w1/m686).
func TestPGFirstServiceCreatedIsWrittenOnceAndKept(t *testing.T) {
	st := openLifecyclePG(t)
	ctx := context.Background()
	tenant, other := lifecycleTenant(t, st, "first-service"), lifecycleTenant(t, st, "first-service-other")
	want := func(id string, created bool) {
		t.Helper()
		got, err := st.FirstServiceCreated(ctx, id)
		if err != nil || got != created {
			t.Fatalf("FirstServiceCreated(%s) = %v, %v; want %v", id, got, err, created)
		}
	}
	want(tenant.ID, false)
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "nginx:alpine", Branch: "main", Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	// Every create marks it, so a repeat must not write the row again: the
	// row's xmin names the transaction that last wrote it.
	var written [2]string
	for i := range written {
		if err := st.MarkFirstServiceCreated(ctx, tenant.ID); err != nil {
			t.Fatal(err)
		}
		want(tenant.ID, true)
		if err := st.Pool.QueryRow(ctx, `SELECT xmin::text FROM tenants WHERE id = $1`, tenant.ID).Scan(&written[i]); err != nil {
			t.Fatal(err)
		}
	}
	if written[0] != written[1] {
		t.Fatalf("the second mark wrote the row again (xmin %s, then %s)", written[0], written[1])
	}
	if err := st.DeleteApp(ctx, app.ID); err != nil {
		t.Fatal(err)
	}
	want(tenant.ID, true)
	want(other.ID, false)

	gone := ids.New(ids.Workspace)
	if err := st.MarkFirstServiceCreated(ctx, gone); err != nil {
		t.Fatalf("marking a workspace that is gone = %v, want nothing to do", err)
	}
	if _, err := st.FirstServiceCreated(ctx, gone); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reading a workspace that is gone = %v, want ErrNotFound", err)
	}
}

// Migration 0358 runs on databases that already have customers, so it is run
// here on one that does: whatever a workspace holds, or once held, every
// workspace from before it answers true, and one created after it false. A
// wrong false would put an existing customer's next resource in a "My project"
// nobody made.
func TestFirstServiceMigrationKeepsEveryExistingWorkspaceAsItIs(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	dbURI := throwawayDatabase(t, ctx, uri)
	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(dbURI))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.Close() })
	const migration = 358
	if err := m.Migrate(migration - 1); err != nil {
		t.Fatalf("migrate to just before %d: %v", migration, err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := NewPGStore(pool)

	// Rows are written with the old schema's own SQL: this package's writes
	// follow the newest one.
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	workspace := func(name string) string {
		t.Helper()
		id := ids.New(ids.Workspace)
		exec(`INSERT INTO tenants (id, name, plan) VALUES ($1, $2, 'hobby')`, id, name)
		return id
	}
	service := func(workspaceID string) string {
		t.Helper()
		id := ids.New(ids.Service)
		exec(`INSERT INTO apps (id, tenant_id, name, slug, type, image) VALUES ($1, $2, $1, $1, 'web_service', 'nginx')`, id, workspaceID)
		return id
	}
	const forgotten = "whose services were deleted so long ago that nothing records them"
	existing := map[string]string{
		"with a service":                  workspace("live"),
		"whose services were all deleted": workspace("emptied"),
		forgotten:                         workspace("forgotten"),
		// Postgres and Key Value live only in the cluster: no row here says
		// this workspace has one.
		"with only a database":          workspace("database-only"),
		"with only an empty project":    workspace("project-only"),
		"that never created a resource": workspace("untouched"),
	}
	service(existing["with a service"])
	for _, emptied := range []string{"whose services were all deleted", forgotten} {
		for range 2 {
			exec(`DELETE FROM apps WHERE id = $1`, service(existing[emptied]))
		}
	}
	for _, record := range []string{"usage_retired_resources", "product_activity_events"} {
		exec(`DELETE FROM `+record+` WHERE workspace_id = $1`, existing[forgotten])
	}
	exec(`INSERT INTO projects (id, tenant_id, name) VALUES ($1, $2, 'Site')`, ids.New(ids.Project), existing["with only an empty project"])

	answers := func(when string, workspaces map[string]string, want bool) {
		t.Helper()
		for what, id := range workspaces {
			if got, err := st.FirstServiceCreated(ctx, id); err != nil || got != want {
				t.Errorf("%s, a workspace %s answers %v, %v; want %v", when, what, got, err, want)
			}
		}
	}
	if err := m.Migrate(migration); err != nil {
		t.Fatalf("apply %d: %v", migration, err)
	}
	answers("after the migration", existing, true)

	// A workspace created from now on starts false, by a bex-api replica still
	// on the previous release too: its INSERT does not name the column.
	created := map[string]string{"created after it": workspace("new")}
	answers("after the migration", created, false)

	// Down and up again, as a rolled-back release would: what exists by then
	// is existing, and answers true.
	if err := m.Migrate(migration - 1); err != nil {
		t.Fatalf("roll back %d: %v", migration, err)
	}
	if err := m.Migrate(migration); err != nil {
		t.Fatalf("apply %d again: %v", migration, err)
	}
	answers("after a rollback", existing, true)
	answers("after a rollback", created, true)
}
