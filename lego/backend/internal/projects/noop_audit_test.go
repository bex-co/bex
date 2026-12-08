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

package projects

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

type auditCaptureSink struct {
	events []core.AuditEvent
}

func (s *auditCaptureSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

func (s *auditCaptureSink) allowed() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev)
		}
	}
	return out
}

func (s *auditCaptureSink) denied() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Outcome == core.AuditDenied {
			out = append(out, ev)
		}
	}
	return out
}

// w31/137 + w34-routine/122: refused and no-op project renames and datastore
// membership writes must emit zero allowed audit rows and leave updatedAt
// untouched; genuine mutations still advance updatedAt and record one allowed
// audit row; denied calls still record AuditDenied.
func TestProjectRenameAndMembershipDeferredAuditAndNoOp(t *testing.T) {
	created := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	st := withEnvironments(
		newFakeProjectStore(
			store.Project{ID: "prj-1", TenantID: "tea-1", Name: "alpha", CreatedAt: created, UpdatedAt: created},
			store.Project{ID: "prj-2", TenantID: "tea-1", Name: "taken", CreatedAt: created, UpdatedAt: created},
		),
		store.Environment{ID: "env-1", ProjectID: "prj-1", TenantID: "tea-1"},
	)
	sink := &auditCaptureSink{}
	svc := &Service{
		Base:  &core.Base{Authz: allowChecker{}, Audit: sink},
		Store: st,
		Databases: newFakeResourceIndex("tea-1",
			projectResource{id: "dpg-in", projectID: "prj-1", environmentID: "env-1"},
			projectResource{id: "dpg-outside"}),
		KeyValues: newFakeResourceIndex("tea-1",
			projectResource{id: "red-in", projectID: "prj-1", environmentID: "env-1"},
			projectResource{id: "red-outside"}),
	}
	ctx := ctxAs("user-a")

	// 1. Refused renames (400 blank, 409 taken) emit zero allowed rows and keep updatedAt.
	if _, err := svc.Rename(ctx, "prj-1", "   "); err == nil {
		t.Fatal("blank rename must fail")
	}
	if _, err := svc.Rename(ctx, "prj-1", "taken"); err == nil {
		t.Fatal("conflict rename must fail")
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("refused renames recorded allowed audit rows: %+v", got)
	}
	if !st.projects["prj-1"].UpdatedAt.Equal(created) {
		t.Fatalf("refused rename bumped updatedAt: %v", st.projects["prj-1"].UpdatedAt)
	}

	// 2. No-op rename (identical name, with or without outer whitespace) emits zero audit rows and keeps updatedAt.
	v, err := svc.Rename(ctx, "prj-1", "  alpha  ")
	if err != nil {
		t.Fatalf("no-op rename: %v", err)
	}
	if !v.UpdatedAt.Equal(created) {
		t.Fatalf("no-op rename bumped updatedAt: %v -> %v", created, v.UpdatedAt)
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("no-op rename recorded allowed audit rows: %+v", got)
	}

	// 3. Real rename advances updatedAt and records one projects.Rename row.
	v, err = svc.Rename(ctx, "prj-1", "beta")
	if err != nil {
		t.Fatalf("real rename: %v", err)
	}
	if !v.UpdatedAt.After(created) {
		t.Fatalf("real rename did not advance updatedAt: %v", v.UpdatedAt)
	}
	if got := sink.allowed(); len(got) != 1 || got[0].Verb != "projects.Rename" || got[0].Target != core.ProjectTarget("prj-1") || got[0].TargetName != "beta" {
		t.Fatalf("real rename allowed rows = %+v, want one projects.Rename", got)
	}
	afterRename := v.UpdatedAt

	// 4. Refused SetDatabases / SetKeyValues (unknown 403, outside-env 409) emit zero allowed rows.
	if _, err := svc.SetDatabases(ctx, "prj-1", []string{"dpg-unknown"}); err == nil {
		t.Fatal("unknown database must fail")
	}
	if _, err := svc.SetDatabases(ctx, "prj-1", []string{"dpg-outside"}); err == nil {
		t.Fatal("outside-env database must fail")
	}
	if _, err := svc.SetKeyValues(ctx, "prj-1", []string{"red-unknown"}); err == nil {
		t.Fatal("unknown keyvalue must fail")
	}
	if _, err := svc.SetKeyValues(ctx, "prj-1", []string{"red-outside"}); err == nil {
		t.Fatal("outside-env keyvalue must fail")
	}
	if got := sink.allowed(); len(got) != 1 {
		t.Fatalf("refused datastore sets recorded extra allowed rows: %+v", got[1:])
	}

	// 5. No-op SetDatabases / SetKeyValues (unchanged membership) leave updatedAt untouched and emit zero rows.
	if v, err = svc.SetDatabases(ctx, "prj-1", []string{"dpg-in"}); err != nil {
		t.Fatalf("no-op SetDatabases: %v", err)
	}
	if !v.UpdatedAt.Equal(afterRename) {
		t.Fatalf("no-op SetDatabases bumped updatedAt: %v -> %v", afterRename, v.UpdatedAt)
	}
	if v, err = svc.SetKeyValues(ctx, "prj-1", []string{"red-in"}); err != nil {
		t.Fatalf("no-op SetKeyValues: %v", err)
	}
	if !v.UpdatedAt.Equal(afterRename) {
		t.Fatalf("no-op SetKeyValues bumped updatedAt: %v -> %v", afterRename, v.UpdatedAt)
	}
	if got := sink.allowed(); len(got) != 1 {
		t.Fatalf("no-op datastore sets recorded extra allowed rows: %+v", got[1:])
	}

	// 6. Real SetDatabases / SetKeyValues advance updatedAt and record one row each;
	// replaying the resulting empty list is a no-op.
	if v, err = svc.SetDatabases(ctx, "prj-1", []string{}); err != nil {
		t.Fatalf("real SetDatabases: %v", err)
	}
	if !v.UpdatedAt.After(afterRename) {
		t.Fatalf("real SetDatabases did not advance updatedAt: %v", v.UpdatedAt)
	}
	afterDB := v.UpdatedAt
	if v, err = svc.SetDatabases(ctx, "prj-1", []string{}); err != nil {
		t.Fatalf("replay empty SetDatabases: %v", err)
	}
	if !v.UpdatedAt.Equal(afterDB) {
		t.Fatalf("empty SetDatabases replay bumped updatedAt: %v -> %v", afterDB, v.UpdatedAt)
	}
	if v, err = svc.SetKeyValues(ctx, "prj-1", []string{}); err != nil {
		t.Fatalf("real SetKeyValues: %v", err)
	}
	if !v.UpdatedAt.After(afterDB) {
		t.Fatalf("real SetKeyValues did not advance updatedAt: %v", v.UpdatedAt)
	}
	afterKV := v.UpdatedAt
	if v, err = svc.SetKeyValues(ctx, "prj-1", []string{}); err != nil {
		t.Fatalf("replay empty SetKeyValues: %v", err)
	}
	if !v.UpdatedAt.Equal(afterKV) {
		t.Fatalf("empty SetKeyValues replay bumped updatedAt: %v -> %v", afterKV, v.UpdatedAt)
	}
	got := sink.allowed()
	if len(got) != 3 || got[1].Verb != "projects.SetDatabases" || got[2].Verb != "projects.SetKeyValues" {
		t.Fatalf("allowed rows = %+v, want Rename, SetDatabases, SetKeyValues", got)
	}

	// 7. Denied rename still records AuditDenied immediately.
	svc.Authz = viewerChecker{}
	if _, err := svc.Rename(ctx, "prj-1", "gamma"); err == nil {
		t.Fatal("denied rename must fail")
	}
	if len(sink.denied()) != 1 {
		t.Fatalf("denied rows = %+v, want 1", sink.denied())
	}
}

// w31/137: PGStore.SetProjectServices must leave projects.updated_at unchanged
// on a no-op call while still returning ErrNotFound for a missing project and
// advancing updated_at on real membership changes.
func TestPGSetProjectServicesNoOpLeavesUpdatedAtUnchanged(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := ctxAs("user-a")
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	ws, err := st.CreateWorkspace(ctx, "prj-noop-updated-at", store.PlanHobby, "user-a")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE id = $1", ws.ID) }()

	p, err := st.CreateProject(ctx, ws.ID, "noop-proj")
	if err != nil {
		t.Fatal(err)
	}
	env, err := st.CreateEnvironment(ctx, p.ID, ws.ID, "prod")
	if err != nil {
		t.Fatal(err)
	}
	app, err := st.CreateApp(ctx, store.App{
		TenantID: ws.ID, Name: "web", Type: "web_service",
		Image: "nginx:latest", Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Missing project still returns ErrNotFound on empty list.
	if _, err := st.SetProjectServices(ctx, "prj-missing000000000000", ws.ID, []string{}, nil); err == nil {
		t.Fatal("SetProjectServices on missing project must fail")
	}

	// Empty replacement on already-empty project leaves updated_at unchanged.
	time.Sleep(15 * time.Millisecond)
	moves, err := st.SetProjectServices(ctx, p.ID, ws.ID, []string{}, nil)
	if err != nil {
		t.Fatalf("no-op empty SetProjectServices: %v", err)
	}
	if len(moves) != 0 {
		t.Fatalf("moves = %+v, want empty", moves)
	}
	afterNoOp, err := st.GetProject(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !afterNoOp.UpdatedAt.Equal(p.UpdatedAt) {
		t.Fatalf("no-op SetProjectServices bumped updated_at: %v -> %v", p.UpdatedAt, afterNoOp.UpdatedAt)
	}

	// Place app in env (which puts it in project p), then replay same list -> no-op.
	if _, err := st.SetEnvironmentServices(ctx, env.ID, p.ID, ws.ID, []string{app.ID}, nil); err != nil {
		t.Fatalf("SetEnvironmentServices: %v", err)
	}
	beforeReplay, err := st.GetProject(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if moves, err := st.SetProjectServices(ctx, p.ID, ws.ID, []string{app.ID}, nil); err != nil || len(moves) != 0 {
		t.Fatalf("replay SetProjectServices = %+v, %v; want no moves", moves, err)
	}
	afterReplay, err := st.GetProject(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !afterReplay.UpdatedAt.Equal(beforeReplay.UpdatedAt) {
		t.Fatalf("unchanged SetProjectServices bumped updated_at: %v -> %v", beforeReplay.UpdatedAt, afterReplay.UpdatedAt)
	}

	// Removing the member is a real change and advances updated_at.
	time.Sleep(15 * time.Millisecond)
	moves, err = st.SetProjectServices(ctx, p.ID, ws.ID, []string{}, nil)
	if err != nil || len(moves) != 1 {
		t.Fatalf("remove SetProjectServices = %+v, %v; want 1 move", moves, err)
	}
	afterRemove, err := st.GetProject(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !afterRemove.UpdatedAt.After(afterReplay.UpdatedAt) {
		t.Fatalf("real SetProjectServices did not advance updated_at: %v -> %v", afterReplay.UpdatedAt, afterRemove.UpdatedAt)
	}
}
