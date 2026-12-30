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
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func names(t *testing.T, r Role) []string {
	t.Helper()
	privileges, err := r.requiredPrivileges()
	if err != nil {
		t.Fatalf("%s: %v", r.Program, err)
	}
	var out []string
	for _, p := range privileges {
		out = append(out, p.String())
	}
	return out
}

func TestRequiredPrivilegesAreDerivedFromThegrantDDL(t *testing.T) {
	for _, tc := range []struct {
		role Role
		want []string
	}{
		{SSHGateway, []string{"public:USAGE", "public.agent_session_turns:SELECT", "public.ssh_sessions:UPDATE"}},
		{S3Gateway, []string{"public:USAGE", "public.object_access_keys:SELECT", "public.object_access_keys.broken:UPDATE", "public.usage_hourly:INSERT", "public.usage_hourly.quantity:UPDATE"}},
		{LogForwarder, []string{"public:USAGE", "public.deploys.build_id:SELECT", "public.metrics_stream_code_totals:INSERT"}},
	} {
		got := names(t, tc.role)
		for _, want := range tc.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s: %s was not read from its grants: %v", tc.role.Program, want, got)
			}
		}
	}
	got := names(t, Role{grants: "-- why\nGRANT SELECT (a, b), INSERT, UPDATE (c) ON x TO __ROLE__;\n"})
	if want := []string{"public.x.a:SELECT", "public.x.b:SELECT", "public.x:INSERT", "public.x.c:UPDATE"}; !slices.Equal(got, want) {
		t.Errorf("privileges = %v, want %v", got, want)
	}
}

// A line the check cannot read is a grant nobody would miss: refuse the file.
func TestAGrantFileTheCheckCannotReadIsRefused(t *testing.T) {
	for _, ddl := range []string{
		"", "-- nothing\n",
		"GRANT SELECT ON a TO __ROLE__;\nGRANT SELECT ON a, b TO __ROLE__;\n",
		"GRANT SELECT ON a TO __ROLE__;\nGRANT SELECT\n  ON b TO __ROLE__;\n",
		"GRANT SELECT ON a TO __ROLE__;\nALTER ROLE __ROLE__ SUPERUSER;\n",
		"GRANT SELECT (a ON b TO __ROLE__;\n",
		"GRANT bex TO __ROLE__;\n",
	} {
		if got, err := (Role{grants: ddl}).requiredPrivileges(); !errors.Is(err, errBadGrants) {
			t.Errorf("%q = %v, %v, want a refusal", ddl, got, err)
		}
	}
}

// A program waits, not Ready, on what bex-api or the server will fix, and exits
// on what they will not: a restart is then the only thing that helps.
func TestWaitCanFix(t *testing.T) {
	answer := func(code string) error { return fmt.Errorf("check: %w", &pgconn.PgError{Code: code}) }
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"a privilege or a table is missing", &missingError{Privileges: []string{"public.x:SELECT"}}, true},
		{"the server is restarting", answer("57P03"), true},
		{"the server is out of connections", answer("53300"), true},
		{"the connection broke", errors.New("unexpected EOF"), true},
		{"the password is refused", answer("28P01"), false},
		{"the database does not exist", answer("3D000"), false},
		{"the query is wrong", answer("42601"), false},
		{"the embedded grants do not parse", fmt.Errorf("%w: x", errBadGrants), false},
	} {
		if got := waitCanFix(tc.err); got != tc.want {
			t.Errorf("%s: waitCanFix(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}

// Waiting helps neither a refused password nor another answer it cannot read as
// "not yet": the program gets it, and exits with it.
func TestWaitReturnsWhatWaitingCannotFix(t *testing.T) {
	calls := 0
	refused := &pgconn.PgError{Code: "28P01"}
	err := SSHGateway.wait(context.Background(), func(context.Context) error {
		if calls++; calls < 3 {
			return &missingError{Privileges: []string{"public.x:SELECT"}}
		}
		return refused
	}, time.Millisecond)
	if !errors.Is(err, refused) || calls != 3 {
		t.Errorf("wait = %v after %d checks, want %v at the third", err, calls, refused)
	}
}

// The script takes a program's name and spells its role itself: it runs where
// there is no Go.
func TestTheScriptKnowsEveryRole(t *testing.T) {
	script := readFile(t, "../../../../scripts/ops/control-plane-db-role.sh")
	for _, r := range Roles() {
		if want := r.Program + ") role=" + r.Name + " "; !strings.Contains(script, want) {
			t.Errorf("scripts/ops/control-plane-db-role.sh has no %q", want)
		}
		if ddl := readFile(t, r.Program+".sql"); ddl != r.grants {
			t.Errorf("%s's grants are not %s.sql, which the script applies", r.Name, r.Program)
		}
	}
}
