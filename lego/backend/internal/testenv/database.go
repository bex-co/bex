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

package testenv

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FreshRole makes sure the test Postgres has no role of that name, now and when
// t ends. Roles belong to the server, not to one database, and one with grants
// left cannot be dropped: create its database (EmptyDatabase) after this, so
// that it is dropped first. It skips t as EmptyDatabase does.
func FreshRole(t testing.TB, name string) {
	t.Helper()
	admin, err := pgxpool.New(context.Background(), serverURI(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	drop := func() error {
		_, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS "+pgx.Identifier{name}.Sanitize())
		return err
	}
	if err := drop(); err != nil {
		t.Fatalf("drop the role %s an earlier run left: %v", name, err)
	}
	t.Cleanup(func() {
		if err := drop(); err != nil {
			t.Errorf("drop the role %s: %v", name, err)
		}
	})
}

func serverURI(t testing.TB) string {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		Skip(t, "BEX_TEST_DB_URI not set")
	}
	return uri
}

// EmptyDatabase creates a database with no schema beside the test Postgres's
// (BEX_TEST_DB_URI), drops it when t ends, and returns its URI. It skips t as
// Skip does when there is no test Postgres. The schema only moves forward, so a
// test that needs an older one builds it here.
func EmptyDatabase(t testing.TB) string {
	t.Helper()
	uri := serverURI(t)
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse BEX_TEST_DB_URI: %v", err)
	}
	admin, err := pgxpool.New(context.Background(), uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	raw := fmt.Sprintf("bex_empty_%d_%d", os.Getpid(), time.Now().UnixNano())
	name := pgx.Identifier{raw}.Sanitize()
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create an empty database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop the empty database: %v", err)
		}
	})
	u.Path = "/" + raw
	return u.String()
}
