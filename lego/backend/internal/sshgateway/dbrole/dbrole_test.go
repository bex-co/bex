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
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRequiredPrivilegesAreDerivedFromGrantDDL(t *testing.T) {
	privileges, err := requiredPrivileges()
	if err != nil {
		t.Fatal(err)
	}
	grantLines := 0
	for _, line := range strings.Split(roleGrantsSQL, "\n") {
		if strings.HasPrefix(line, "GRANT ") {
			grantLines++
		}
	}
	if matches := grantPattern.FindAllStringSubmatch(roleGrantsSQL, -1); len(matches) != grantLines {
		t.Fatalf("parsed %d of %d embedded GRANT statements", len(matches), grantLines)
	}
	want := map[string]bool{
		"public:USAGE":                      false,
		"public.agent_session_turns:SELECT": false,
		"public.ssh_sessions:UPDATE":        false,
	}
	for _, privilege := range privileges {
		key := privilege.String()
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("embedded grant %s was not parsed", key)
		}
	}
}

// The gateway waits, not Ready, on what bex-api or the server will fix, and
// exits on what they will not: a restart is then the only thing that helps.
func TestWaitCanFix(t *testing.T) {
	answer := func(code string) error { return fmt.Errorf("check: %w", &pgconn.PgError{Code: code}) }
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"a privilege or a table is missing", &MissingError{Privileges: []string{"public.x:SELECT"}}, true},
		{"the server is restarting", answer("57P03"), true},
		{"the server is out of connections", answer("53300"), true},
		{"the connection broke", errors.New("unexpected EOF"), true},
		{"the password is refused", answer("28P01"), false},
		{"the database does not exist", answer("3D000"), false},
		{"the query is wrong", answer("42601"), false},
		{"the embedded grants do not parse", errNoGrants, false},
	} {
		if got := WaitCanFix(tc.err); got != tc.want {
			t.Errorf("%s: WaitCanFix(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}
