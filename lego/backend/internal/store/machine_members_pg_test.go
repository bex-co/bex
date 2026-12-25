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
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// machine_members_pg_test.go is w5/m103's store half against REAL Postgres: a
// bound API key must authorize exactly as before while disappearing from every
// read that answers "who belongs to this workspace" — the member list, the seat
// count, and the admin count the last-admin rules consult.
//
// Additive: subjects are unique per run, and it never truncates.
func TestMachineBindingsAreNotMembers(t *testing.T) {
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
	defer pool.Close()
	st := NewPGStore(pool)

	run := uniqueMachineRun()
	human, second, client := "human-"+run, "second-"+run, "client-"+run

	tenant, err := st.CreateWorkspace(ctx, "machines-"+run, PlanPro, human)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := st.AddMember(ctx, second, tenant.ID, "admin"); err != nil {
		t.Fatalf("add second admin: %v", err)
	}

	membersBefore, err := st.CountTenantMembers(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Bind an API key — the same call CreateAPIKey makes.
	if err := st.BindClient(ctx, client, tenant.ID); err != nil {
		t.Fatalf("bind client: %v", err)
	}

	// 1. The count that charges must not move.
	if got, err := st.CountTenantMembers(ctx, tenant.ID); err != nil || got != membersBefore {
		t.Errorf("seat count = %d (err %v), want %d — a key must not consume a seat", got, err, membersBefore)
	}

	// 2. The key is not a member of the list the Team surface renders.
	list, err := st.ListTenantMembers(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.Subject == client {
			t.Errorf("machine binding listed as a member: %+v", m)
		}
		if m.Kind != MemberKindUser {
			t.Errorf("member list carried a non-user row: %+v", m)
		}
	}
	if len(list) != membersBefore {
		t.Errorf("member list = %d rows, want %d", len(list), membersBefore)
	}

	// 3. But it still authorizes: the binding reads back, marked machine, and
	//    the subject still resolves to this workspace. Hiding it here would
	//    break every API key.
	bound, err := st.GetTenantMember(ctx, tenant.ID, client)
	if err != nil {
		t.Fatalf("bound key's row is unreadable — the key would stop working: %v", err)
	}
	if bound.Kind != MemberKindMachine || bound.Role != "developer" {
		t.Errorf("binding = %+v, want developer/machine", bound)
	}
	if member, err := st.IsMember(ctx, client, tenant.ID); err != nil || !member {
		t.Errorf("IsMember = %v (err %v) for a bound key, want true", member, err)
	}
	if got, err := st.TenantForIdentity(ctx, client); err != nil || got.ID != tenant.ID {
		t.Errorf("TenantForIdentity = %+v (err %v), want %s", got, err, tenant.ID)
	}

	// 4. A key at its creator's admin role is no Admin who stays.
	if remains, err := st.OtherAdminRemains(ctx, tenant.ID, human); err != nil || !remains {
		t.Errorf("another person is an admin: OtherAdminRemains = %v (err %v), want true", remains, err)
	}
	if err := st.RemoveMember(ctx, tenant.ID, second); err != nil {
		t.Fatalf("remove the second admin: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tenant_members SET role = 'admin' WHERE subject = $1`, client); err != nil {
		t.Fatal(err)
	}
	if remains, err := st.OtherAdminRemains(ctx, tenant.ID, human); err != nil || remains {
		t.Errorf("only a key is left: OtherAdminRemains = %v (err %v), want false", remains, err)
	}

	// 5. Unbinding removes it, as before.
	if err := st.UnbindClient(ctx, client); err != nil {
		t.Fatalf("unbind: %v", err)
	}
	if _, err := st.GetTenantMember(ctx, tenant.ID, client); err == nil {
		t.Error("binding survived UnbindClient")
	}
}

// uniqueMachineRun keeps this additive test's subjects distinct per run (the
// trailing xid chars are the counter/pid, so two runs in the same second still
// differ).
func uniqueMachineRun() string {
	full := ids.New(ids.Workspace)
	return full[len(full)-8:]
}
