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

package dbrole

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// step is one store method a program calls, or a statement of its own.
type step struct {
	name string
	run  func() error
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// login gives r's grants to a login of the test's own on a migrated database, and
// returns r under that login's name, a superuser's pool and the login's.
func login(t *testing.T, r Role) (Role, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	uri := testenv.EmptyDatabase(t)
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	name, loginURI := testenv.NewLogin(t, uri)
	r.Name = name
	var pools [2]*pgxpool.Pool
	for i, u := range []string{uri, loginURI} {
		pool, err := pgxpool.New(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		pools[i] = pool
	}
	// As in production, the schema is open to nobody but the roles granted to.
	must(t, pools[0], "REVOKE ALL ON SCHEMA public FROM PUBLIC")
	if _, err := r.GrantMissing(ctx, pools[0]); err != nil {
		t.Fatal(err)
	}
	return r, pools[0], pools[1]
}

func run(steps []step) (failed string, err error) {
	for _, s := range steps {
		if err := s.run(); err != nil {
			return s.name, err
		}
	}
	return "", nil
}

// allowsEachStepAndNeedsEachGrant runs every step as r's login, then takes one
// privilege at a time away and wants a step refused for it: a grant no step needs
// is one the program does not need either.
func allowsEachStepAndNeedsEachGrant(t *testing.T, r Role, admin, scoped *pgxpool.Pool, steps func() []step) {
	t.Helper()
	ctx := context.Background()
	if err := r.check(ctx, scoped); err != nil {
		t.Fatalf("the program's own check: %v", err)
	}
	if name, err := run(steps()); err != nil {
		t.Fatalf("%s under the login: %v", name, err)
	}
	required, err := r.requiredPrivileges()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range required {
		on, what := p.relation, p.privilege
		if p.schema {
			on = "SCHEMA " + on
		}
		if p.column != "" {
			what += " (" + p.column + ")"
		}
		if _, err := admin.Exec(ctx, "REVOKE "+what+" ON "+on+" FROM "+r.Name); err != nil {
			t.Fatalf("revoke %s: %v", p, err)
		}
		if err := r.check(ctx, scoped); err == nil || !strings.Contains(err.Error(), p.String()) {
			t.Errorf("without %s the program's check says %v", p, err)
		}
		// Without the schema Postgres does not even find the tables.
		if name, err := run(steps()); err == nil || !p.schema && !permDenied(err) {
			t.Errorf("without %s every step still runs (%s: %v): the program needs no such grant, or no step here covers what does", p, name, err)
		}
		if _, err := r.GrantMissing(ctx, admin); err != nil {
			t.Fatal(err)
		}
	}
}

// refusesTheRest wants Postgres itself to refuse each statement.
func refusesTheRest(t *testing.T, scoped *pgxpool.Pool, statements ...string) {
	t.Helper()
	for _, sql := range statements {
		if _, err := scoped.Exec(context.Background(), sql); !permDenied(err) {
			t.Errorf("%q was not denied (%v)", sql, err)
		}
	}
}

// coversEveryMethod wants each method of the interfaces a program gets its store
// through to be a step, or named among those the program never calls. A method
// added later fails here until it is one or the other.
func coversEveryMethod(t *testing.T, steps []step, notCalled map[string]bool, surfaces ...reflect.Type) {
	t.Helper()
	stepped := map[string]bool{}
	for _, s := range steps {
		stepped[s.name] = true
	}
	for _, surface := range surfaces {
		for i := range surface.NumMethod() {
			name := surface.Method(i).Name
			if stepped[name] == notCalled[name] {
				t.Errorf("%s.%s: a step here %t, listed as never called %t; want exactly one", surface, name, stepped[name], notCalled[name])
			}
		}
	}
}

func must(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}
