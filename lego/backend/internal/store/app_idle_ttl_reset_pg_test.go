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

package store_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w1/m1124: bex-api's startup reset turns every stored spin-down window back
// into 0, Render's fixed 15 minutes, once. Each service it changed has one
// apps.SetIdleTTL audit row naming the reset, which its events feed shows; a
// service already at 0 gets none, and a second run changes and records
// nothing.
func TestPGResetAppIdleTTLsResetsEachWindowOnceWithOneAuditRow(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	ws, err := st.CreateWorkspace(ctx, "idle-"+stamp, store.PlanHobby, "idle-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	create := func(name string, idle int32) store.App {
		t.Helper()
		app, err := st.CreateApp(ctx, store.App{TenantID: ws.ID, Name: name + "-" + stamp, Type: "web_service",
			Repo: "https://github.com/acme/app", Branch: "main", Port: 10000, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		if idle != 0 {
			if err := st.SetAppIdleTTL(ctx, app.ID, idle); err != nil {
				t.Fatal(err)
			}
		}
		return app
	}
	week := create("week", 7*24*60*60)
	hour := create("hour", 3600)
	unset := create("unset", 0)

	idleOf := func(id string) int32 {
		t.Helper()
		var v int32
		if err := pool.QueryRow(ctx, `SELECT idle_ttl_seconds FROM apps WHERE id = $1`, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	// resetRows is the callers of the service's idle_timeout_changed events.
	resetRows := func(app store.App) []string {
		t.Helper()
		feed, err := st.ListServiceEvents(ctx, app.ID, ws.ID, store.ServiceEventFilter{Verbs: []string{core.AuditVerbSetIdleTTL}})
		if err != nil {
			t.Fatal(err)
		}
		callers := make([]string, 0, len(feed))
		for _, row := range feed {
			callers = append(callers, row.Caller)
		}
		return callers
	}

	reset, err := st.ResetAppIdleTTLs(ctx)
	if err != nil {
		t.Fatalf("first reset: %v", err)
	}
	for _, app := range []store.App{week, hour} {
		if !slices.Contains(reset, app.ID) {
			t.Errorf("first reset returned %v, missing %s", reset, app.Name)
		}
		if got := idleOf(app.ID); got != 0 {
			t.Errorf("%s idle_ttl_seconds = %d after the reset, want 0", app.Name, got)
		}
		feed := resetRows(app)
		if len(feed) != 1 || feed[0] != store.IdleTTLResetCaller {
			t.Fatalf("%s feed after the reset holds rows by %q, want one by %q", app.Name, feed, store.IdleTTLResetCaller)
		}
	}
	if slices.Contains(reset, unset.ID) {
		t.Errorf("first reset returned %v, which names %s, already at 0", reset, unset.Name)
	}
	if feed := resetRows(unset); len(feed) != 0 {
		t.Errorf("%s, already at 0, got reset rows by %q", unset.Name, feed)
	}
	var auditRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE workspace_id = $1 AND verb = $2 AND caller_method = 'internal'`,
		ws.ID, core.AuditVerbSetIdleTTL).Scan(&auditRows); err != nil {
		t.Fatal(err)
	}
	if auditRows != 2 {
		t.Fatalf("workspace audit log holds %d reset rows, want 2 (one per reset service)", auditRows)
	}

	again, err := st.ResetAppIdleTTLs(ctx)
	if err != nil {
		t.Fatalf("second reset: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second reset changed %v, want nothing", again)
	}
	for _, app := range []store.App{week, hour} {
		if feed := resetRows(app); len(feed) != 1 {
			t.Fatalf("%s feed after a second reset holds %d rows, want still 1", app.Name, len(feed))
		}
	}
}
