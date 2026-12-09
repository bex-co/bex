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
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w1/m792 (migration 0373, docs/ADR012-auth.md §9c): migration 0373 turns
// each org's Google login flag into its allowed login methods without
// changing what any org enforces: {google} where the flag was on, {} where it
// was off. The CHECK admits only the four sorted subsets of {google, pwd},
// and the down migration puts the flag back.
func TestOrganizationAllowedLoginMethodsMigrationKeepsEveryOrgsRequirement(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}
	migration := func(name string) {
		t.Helper()
		sql, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := exec(string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// The two tables as 0372 leaves them, as far as 0373 reads them.
	if err := exec(`CREATE SCHEMA migration_0373_login_methods;
		SET LOCAL search_path TO migration_0373_login_methods;
		CREATE TABLE organizations (id text PRIMARY KEY, require_two_factor boolean NOT NULL DEFAULT false,
		  require_google_login boolean NOT NULL DEFAULT false);
		CREATE TABLE audit_events (id text PRIMARY KEY);
		INSERT INTO organizations (id, require_two_factor, require_google_login) VALUES
		  ('org-google', false, true), ('org-none', false, false), ('org-2fa', true, false), ('org-both', true, true);`); err != nil {
		t.Fatal(err)
	}
	migration("0373_organization_allowed_login_methods.up.sql")

	want := map[string][]string{"org-google": {"google"}, "org-none": {}, "org-2fa": {}, "org-both": {"google"}}
	read := func() map[string][]string {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT id, allowed_login_methods FROM organizations`)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][]string{}
		for rows.Next() {
			var id string
			var methods []string
			if err := rows.Scan(&id, &methods); err != nil {
				t.Fatal(err)
			}
			got[id] = methods
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return got
	}
	for id, methods := range read() {
		if !slices.Equal(methods, want[id]) {
			t.Errorf("%s allows %v after the migration, want %v", id, methods, want[id])
		}
	}
	var twoFactor int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE require_two_factor`).Scan(&twoFactor); err != nil || twoFactor != 2 {
		t.Fatalf("orgs requiring 2FA after the migration = %d, %v; want the two as before", twoFactor, err)
	}

	// The CHECK: only the sorted, duplicate-free subsets of {google, pwd}.
	for _, ok := range []string{"{}", "{google}", "{pwd}", "{google,pwd}"} {
		if err := exec(`UPDATE organizations SET allowed_login_methods = $1 WHERE id = 'org-none'`, ok); err != nil {
			t.Fatalf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"{pwd,google}", "{google,google}", "{saml-sso}", "{github}", "{google,pwd,saml-sso}"} {
		if err := exec(`SAVEPOINT bad`); err != nil {
			t.Fatal(err)
		}
		if err := exec(`UPDATE organizations SET allowed_login_methods = $1 WHERE id = 'org-none'`, bad); err == nil {
			t.Errorf("the CHECK admitted %s", bad)
		}
		if err := exec(`ROLLBACK TO SAVEPOINT bad`); err != nil {
			t.Fatal(err)
		}
	}
	if err := exec(`INSERT INTO audit_events (id, login_methods_from, login_methods_to) VALUES ('aud-1', '', 'google,pwd')`); err != nil {
		t.Fatalf("the audit columns: %v", err)
	}

	// Cover all four sets, including changes since the original backfill.
	if err := exec(`UPDATE organizations SET allowed_login_methods = '{pwd}' WHERE id = 'org-none';
		UPDATE organizations SET allowed_login_methods = '{google,pwd}' WHERE id = 'org-2fa';
		UPDATE organizations SET allowed_login_methods = '{}' WHERE id = 'org-both'`); err != nil {
		t.Fatal(err)
	}
	methodsBeforeDrop := read()
	migration("0386_drop_organization_require_google_login.up.sql")
	var oldColumnExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'organizations' AND column_name = 'require_google_login')`).Scan(&oldColumnExists); err != nil || oldColumnExists {
		t.Fatalf("require_google_login exists after 0386 up = %v, err = %v", oldColumnExists, err)
	}
	methodsAfterDrop := read()
	for id, before := range methodsBeforeDrop {
		after, exists := methodsAfterDrop[id]
		if !exists || !slices.Equal(before, after) {
			t.Errorf("%s allows %v after 0386 up, want %v", id, after, before)
		}
	}

	assertLegacyFlags := func(stage string) {
		t.Helper()
		wantFlags := map[string]bool{"org-google": true, "org-none": false, "org-2fa": true, "org-both": false}
		for id, wantFlag := range wantFlags {
			var flag bool
			err := tx.QueryRow(ctx, `SELECT require_google_login FROM organizations WHERE id = $1`, id).Scan(&flag)
			if err != nil || flag != wantFlag {
				t.Errorf("%s require_google_login after %s = %v, err = %v, want %v", id, stage, flag, err, wantFlag)
			}
		}
	}
	migration("0386_drop_organization_require_google_login.down.sql")
	assertLegacyFlags("0386 down")
	if err := exec(`UPDATE organizations SET require_google_login = NOT require_google_login`); err != nil {
		t.Fatal(err)
	}
	migration("0373_organization_allowed_login_methods.down.sql")
	assertLegacyFlags("0373 down")
	var columns int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'migration_0373_login_methods' AND column_name IN ('allowed_login_methods', 'login_methods_from', 'login_methods_to')`).Scan(&columns); err != nil || columns != 0 {
		t.Fatalf("columns left after down = %d, %v", columns, err)
	}
}

// w1/m792 and w1/258: read and write each valid set on the fully migrated
// schema. Writing the current set is a no-op, and only Google alone counts
// for the email and Google-unlink guard.
func TestPGOrganizationLoginMethods(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()
	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	owner := "olm-owner-" + stamp
	primary, err := st.CreateTenantWithMember(ctx, owner, PlanScale)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), primary.ID) })
	_, org, _, err := st.UpgradeToOrganization(ctx, primary.ID, PlanScale, []string{owner}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if org.LoginMethods != 0 || org.RequireGoogleLogin() {
		t.Fatalf("a new org allows %v", org.LoginMethods.Strings())
	}
	for _, methods := range []core.LoginMethods{
		core.LoginMethodPassword, core.LoginMethodGoogle, core.LoginMethodPassword | core.LoginMethodGoogle, 0,
	} {
		if changed, err := st.SetOrganizationLoginMethods(ctx, org.ID, methods); err != nil || !changed {
			t.Fatalf("set %v = (changed=%v, %v)", methods.Strings(), changed, err)
		}
		if changed, err := st.SetOrganizationLoginMethods(ctx, org.ID, methods); err != nil || changed {
			t.Fatalf("set %v again = (changed=%v, %v), want no change", methods.Strings(), changed, err)
		}
		o, err := st.GetOrganization(ctx, org.ID)
		if err != nil || o.LoginMethods != methods {
			t.Fatalf("GetOrganization after %v = (%v, %v)", methods.Strings(), o.LoginMethods.Strings(), err)
		}
		if ms, err := st.ListOrganizationsForSubject(ctx, owner); err != nil || len(ms) != 1 || ms[0].LoginMethods != methods {
			t.Fatalf("ListOrganizationsForSubject after %v = (%+v, %v)", methods.Strings(), ms, err)
		}
		r, err := st.LoginRequirements(ctx, primary.ID)
		if err != nil || r.Organization.LoginMethods != methods || r.GoogleLogin || r.Any() != (methods != 0) {
			t.Fatalf("LoginRequirements after %v = (%+v, %v)", methods.Strings(), r, err)
		}
		if r, err := st.OrganizationLoginRequirements(ctx, org.ID); err != nil || r.Organization.LoginMethods != methods {
			t.Fatalf("OrganizationLoginRequirements after %v = (%+v, %v)", methods.Strings(), r, err)
		}
		names, err := st.GoogleLoginWorkspaces(ctx, owner)
		if err != nil || (len(names) == 1) != methods.GoogleOnly() {
			t.Fatalf("GoogleLoginWorkspaces after %v = (%v, %v), want the workspace for Google alone only", methods.Strings(), names, err)
		}
	}
}
