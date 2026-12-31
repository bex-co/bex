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

package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// The gateway decides who may open a shell itself, so it asks its own store
// which role OpenFGA has not taken yet: while a member's change to Viewer is
// queued, no door opens, whatever OpenFGA says: a Viewer may open none.
func TestNoGatewayDoorOpensOnARoleThatWasLowered(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const member = "enrolled" // of the fixture's enforcing workspace
	forget := func() {
		_, err := pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, twoFactorOn)
		must(err)
	}
	forget()
	_, err = pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'queued role')`, twoFactorOn)
	must(err)
	t.Cleanup(forget)
	must(st.AddMember(ctx, "another-admin", twoFactorOn, "admin"))
	must(st.AddMember(ctx, member, twoFactorOn, "admin"))

	f := newGatewayFixture(t)
	f.base.QueuedRole = newBase(nil, allowEverything{}, st).QueuedRole
	expect := func(when string, admitted bool) {
		t.Helper()
		for door, open := range f.doors() {
			switch err := open(member); {
			case admitted && err != nil:
				t.Errorf("%s: %s = %v, want it open", when, door, err)
			case !admitted && (!errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), "your workspace role change is still being applied")):
				t.Errorf("%s: %s = %v, want a 403 that says the role change is still being applied", when, door, err)
			}
		}
	}
	expect("an Admin", true)
	must(st.UpdateMemberRole(ctx, twoFactorOn, member, "viewer"))
	expect("queued as viewer", false)
	must(st.UpdateMemberRole(ctx, twoFactorOn, member, "developer"))
	expect("queued as developer", true)
	must(st.CompleteRoleReconciliation(ctx, twoFactorOn, member, "developer"))
	expect("nothing queued", true)
}
