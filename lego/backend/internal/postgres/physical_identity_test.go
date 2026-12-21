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

// w8-routine/475: a database a create leaves unnamed is named after the
// instance, as Render's Blueprint spec defaults databaseName and user to a
// "generated value based on name", with a four-character [a-z0-9] suffix, and
// its owner is that name and _user. Whatever the instance's name, both are
// identifiers PostgreSQL and CloudNativePG accept.
func TestGeneratedDatabaseNameIsNamedAfterTheInstance(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	for _, tc := range []struct {
		name string
		want string // the name's stem: the generated name is it, `_` and four [a-z0-9]
	}{
		{name: "qa-20261221-pg", want: "qa_20261221_pg"},
		{name: "My App  DB", want: "my_app_db"},
		{name: "--orders--", want: "orders"},
		{name: "2024-reports", want: "db_2024_reports"},
		{name: "Émile's café", want: "mile_s_caf"},
		{name: "数据库", want: "db"},
		{name: "pg-test", want: "pg_test"},
		{name: long, want: long[:53]},
		{name: strings.Repeat("a", 52) + "-b", want: strings.Repeat("a", 52)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(tc.want) + `_[a-z0-9]{4}$`)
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

// The suffix is drawn per create: two creates of one name do not share a
// database name, as Render's generated names differ.
func TestGeneratedDatabaseNameSuffixIsDrawnPerCreate(t *testing.T) {
	seen := map[string]bool{}
	for range 20 {
		seen[GeneratedDatabaseName("orders")] = true
	}
	if len(seen) < 2 {
		t.Fatalf("20 generated names for one instance name: %v; want a fresh suffix each", seen)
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
	if !regexp.MustCompile(`^orders_[a-z0-9]{4}$`).MatchString(onlyUser.DatabaseName) || onlyUser.DatabaseUser != "reporter" {
		t.Fatalf("user-only spec became %q/%q", onlyUser.DatabaseName, onlyUser.DatabaseUser)
	}
}
