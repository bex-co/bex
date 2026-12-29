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

package postgres

import (
	"regexp"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/465: a database a create leaves unnamed is named after the instance as
// Render names it (read live 2026-12-28: ` parity-probe ` gives parity_probe,
// 101 `a`s 40 of them, and a space a random name), and its owner is that name
// and _user. A name PostgreSQL keeps for itself takes a random suffix. Whatever
// the instance's name, both are identifiers PostgreSQL and CloudNativePG accept.
func TestGeneratedDatabaseNameIsNamedAfterTheInstance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		want   string
		random bool // `_` and four [a-z0-9] follow want
	}{
		{name: " ", want: "db", random: true},
		{name: " parity-probe ", want: "parity_probe"},
		{name: strings.Repeat("a", 101), want: strings.Repeat("a", 40)},
		{name: "\tline one\nline two\x1b[31m", want: "line_one_line_two_31m"},
		{name: "<b>bold</b> & co", want: "b_bold_b_co"},
		{name: "postgres", want: "postgres", random: true},
		{name: "qa-20261221-pg", want: "qa_20261221_pg"},
		{name: "My App  DB", want: "my_app_db"},
		{name: "--orders--", want: "orders"},
		{name: "2024-reports", want: "db_2024_reports"},
		{name: "Émile's café", want: "mile_s_caf"},
		{name: "数据库", want: "db", random: true},
		{name: "pg-test", want: "pg_test"},
		{name: strings.Repeat("a", 39) + "-b", want: strings.Repeat("a", 39)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(tc.want) + `$`)
			if tc.random {
				pattern = regexp.MustCompile(`^` + regexp.QuoteMeta(tc.want) + `_[a-z0-9]{4}$`)
			}
			databaseName := GeneratedDatabaseName(tc.name)
			if !pattern.MatchString(databaseName) {
				t.Fatalf("GeneratedDatabaseName(%q) = %q; want %s", tc.name, databaseName, pattern)
			}
			if err := ValidateDatabaseIdentifier("databaseName", databaseName); err != nil {
				t.Fatalf("GeneratedDatabaseName(%q) = %q is refused: %v", tc.name, databaseName, err)
			}
			user := DefaultDatabaseUser(databaseName)
			if err := ValidateRoleIdentifier("databaseUser", user); err != nil {
				t.Fatalf("DefaultDatabaseUser(%q) = %q is refused: %v", databaseName, user, err)
			}
			if !strings.HasSuffix(user, "_user") || len(user) > 63 {
				t.Fatalf("DefaultDatabaseUser(%q) = %q; want <database>_user in 63 bytes", databaseName, user)
			}
		})
	}
}

// A name that leaves nothing to derive gets a random database name, drawn per
// create.
func TestGeneratedDatabaseNameOfABlankNameIsDrawnPerCreate(t *testing.T) {
	seen := map[string]bool{}
	for range 20 {
		seen[GeneratedDatabaseName(" ")] = true
	}
	if len(seen) < 2 {
		t.Fatalf("20 generated names for a blank instance name: %v; want a fresh one each", seen)
	}
}

// The owner is its database's name and _user: prefixed when that role is one
// PostgreSQL or CloudNativePG reserves, and cut to 63 bytes for a supplied
// database name that fills them.
func TestDefaultDatabaseUser(t *testing.T) {
	for databaseName, want := range map[string]string{
		"orders":                        "orders_user",
		"_orders":                       "_orders_user",
		"pg_test_ab12":                  "db_pg_test_ab12_user",
		"cnpg_x":                        "db_cnpg_x_user",
		strings.Repeat("a", 63):         strings.Repeat("a", 58) + "_user",
		strings.Repeat("a", 57) + "__b": strings.Repeat("a", 57) + "_user",
	} {
		got := DefaultDatabaseUser(databaseName)
		if got != want {
			t.Errorf("DefaultDatabaseUser(%q) = %q; want %q", databaseName, got, want)
		}
		if err := ValidateRoleIdentifier("databaseUser", got); err != nil {
			t.Errorf("DefaultDatabaseUser(%q) = %q is refused: %v", databaseName, got, err)
		}
	}
}

// NameNewDatabase keeps what a create supplied and fills only what it left
// out.
func TestNameNewDatabaseKeepsSuppliedIdentifiers(t *testing.T) {
	both := appv1alpha1.DatabaseSpec{Name: "orders", DatabaseName: "orders_data", DatabaseUser: "orders_owner"}
	NameNewDatabase(&both)
	if both.DatabaseName != "orders_data" || both.DatabaseUser != "orders_owner" {
		t.Fatalf("supplied pair became %q/%q", both.DatabaseName, both.DatabaseUser)
	}
	onlyUser := appv1alpha1.DatabaseSpec{Name: "orders", DatabaseUser: "reporter"}
	NameNewDatabase(&onlyUser)
	if onlyUser.DatabaseName != "orders" || onlyUser.DatabaseUser != "reporter" {
		t.Fatalf("user-only spec became %q/%q", onlyUser.DatabaseName, onlyUser.DatabaseUser)
	}
}
