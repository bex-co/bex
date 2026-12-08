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

package environments

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type recordingStore struct {
	*fakeStore
	renames int
	acls    int
}

func (s *recordingStore) RenameEnvironment(ctx context.Context, id, name string) error {
	s.renames++
	return s.fakeStore.RenameEnvironment(ctx, id, name)
}

func (s *recordingStore) SetEnvironmentACL(ctx context.Context, id, protectedStatus string, networkIsolationEnabled bool, ipAllowList []core.IPAllowListEntry) error {
	s.acls++
	return s.fakeStore.SetEnvironmentACL(ctx, id, protectedStatus, networkIsolationEnabled, ipAllowList)
}

type noopAuditSink struct {
	events []core.AuditEvent
}

func (s *noopAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.events = append(s.events, ev)
	return nil
}

func (s *noopAuditSink) allowed() []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev)
		}
	}
	return out
}

// w31/137 + w34-routine/122: refused and no-op environment renames, updates,
// and membership replacements must skip store writes and emit zero allowed
// audit rows, while genuine mutations write once and emit their canonical row.
func TestEnvironmentRenameUpdateAndMembersDeferredAuditAndNoOp(t *testing.T) {
	st := &recordingStore{fakeStore: newFakeStore()}
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web"})
	sink := &noopAuditSink{}
	dbs := newDatabaseIndex()
	svc := &Service{
		Base:      &core.Base{Authz: allowChecker{}, Audit: sink},
		Store:     st,
		Databases: dbs,
		KeyValues: newKeyValueIndex(),
		EnvGroups: &fakeEnvGroupIndex{},
	}
	ctx := ctxAs("user-a")
	e, err := svc.Create(ctx, "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	dbs.add(postgres.PostgresView{ID: "dpg-1", OwnerID: "tea-a", EnvironmentID: e.ID})
	sink.events = nil

	// 1. Refused Rename / Update / Set* emit zero allowed audit rows.
	blank := "   "
	if _, err := svc.Rename(ctx, e.ID, blank); err == nil {
		t.Fatal("blank Rename must fail")
	}
	if _, err := svc.Rename(ctx, "evm-00000000000000000000", "x"); err == nil {
		t.Fatal("missing Rename must fail")
	}
	if _, err := svc.Update(ctx, e.ID, EnvironmentPatch{Name: &blank}); err == nil {
		t.Fatal("blank Update must fail")
	}
	if _, err := svc.Update(ctx, e.ID, EnvironmentPatch{}); err == nil {
		t.Fatal("empty Update must fail")
	}
	if _, err := svc.SetDatabases(ctx, e.ID, []string{"dpg-unknown"}); err == nil {
		t.Fatal("unknown SetDatabases must fail")
	}
	if _, err := svc.SetKeyValues(ctx, e.ID, []string{"red-unknown"}); err == nil {
		t.Fatal("unknown SetKeyValues must fail")
	}
	if _, err := svc.SetEnvGroups(ctx, e.ID, []string{"evg-unknown"}); err == nil {
		t.Fatal("unknown SetEnvGroups must fail")
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("refused calls emitted allowed audit rows: %+v", got)
	}

	// 2. No-op Rename, Update (same name + unchanged ACL), and Set* perform zero
	// store writes and emit zero allowed audit rows.
	same := "staging"
	unprot := ProtectedStatusUnprotected
	isoFalse := false
	defACL := core.DefaultEnvironmentAllowList()
	if _, err := svc.Rename(ctx, e.ID, "  staging  "); err != nil {
		t.Fatalf("no-op Rename: %v", err)
	}
	if _, err := svc.Update(ctx, e.ID, EnvironmentPatch{Name: &same}); err != nil {
		t.Fatalf("no-op Update(name): %v", err)
	}
	if _, err := svc.Update(ctx, e.ID, EnvironmentPatch{
		Name:                    &same,
		ProtectedStatus:         &unprot,
		NetworkIsolationEnabled: &isoFalse,
		IPAllowList:             &defACL,
	}); err != nil {
		t.Fatalf("no-op Update(name+acl): %v", err)
	}
	if _, err := svc.SetDatabases(ctx, e.ID, []string{"dpg-1"}); err != nil {
		t.Fatalf("no-op SetDatabases: %v", err)
	}
	if _, err := svc.SetKeyValues(ctx, e.ID, []string{}); err != nil {
		t.Fatalf("no-op SetKeyValues: %v", err)
	}
	if _, err := svc.SetEnvGroups(ctx, e.ID, []string{}); err != nil {
		t.Fatalf("no-op SetEnvGroups: %v", err)
	}
	if st.renames != 0 || st.acls != 0 {
		t.Fatalf("no-op calls wrote to store: renames=%d acls=%d", st.renames, st.acls)
	}
	if got := sink.allowed(); len(got) != 0 {
		t.Fatalf("no-op calls emitted allowed audit rows: %+v", got)
	}

	// 3. Genuine Rename, Update, and SetDatabases execute store writes and emit one row each.
	if _, err := svc.Rename(ctx, e.ID, "qa"); err != nil {
		t.Fatalf("real Rename: %v", err)
	}
	prod := "prod"
	if _, err := svc.Update(ctx, e.ID, EnvironmentPatch{Name: &prod}); err != nil {
		t.Fatalf("real Update: %v", err)
	}
	if _, err := svc.SetDatabases(ctx, e.ID, []string{}); err != nil {
		t.Fatalf("real SetDatabases: %v", err)
	}
	if st.renames != 2 {
		t.Fatalf("renames = %d, want 2", st.renames)
	}
	got := sink.allowed()
	if len(got) != 3 || got[0].Verb != "environments.Rename" || got[1].Verb != "environments.Update" || got[2].Verb != "environments.SetDatabases" {
		t.Fatalf("allowed rows = %+v, want Rename, Update, SetDatabases", got)
	}
}
