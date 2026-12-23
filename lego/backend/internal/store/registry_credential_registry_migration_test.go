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
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w27/m1136: migration 0443 stores the registry bex-api derived from each
// credential's host and leaves the host, so no stored token serves a host it
// did not. A self-hosted registry, or a host that only looks like one of
// Render's five, has none.
func TestRegistryCredentialRegistryBackfill(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := t.Context()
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE SCHEMA migration_0443_registry;
 SET LOCAL search_path TO migration_0443_registry;
 CREATE TABLE registry_credentials (id text PRIMARY KEY, host text NOT NULL);`)
	want := map[string]string{
		"docker.io":                "DOCKER",
		"https://index.docker.io/": "DOCKER",
		"ghcr.io":                  "GITHUB",
		"HTTPS://GHCR.io/":         "GITHUB",
		"registry.gitlab.com":      "GITLAB",
		"gcr.io":                   "GOOGLE_ARTIFACT",
		"eu.gcr.io":                "GOOGLE_ARTIFACT",
		"us-docker.pkg.dev":        "GOOGLE_ARTIFACT",
		"123456789012.dkr.ecr.us-east-1.amazonaws.com":             "AWS_ECR",
		"123456789012.dkr-ecr-fips.us-east-1.on.aws":               "AWS_ECR",
		"registry.example.com:5000":                                "",
		"us-docker.pkg.dev.example.com":                            "",
		"123456789012.dkr.ecr.us-east-1.amazonaws.com.example.com": "",
		"dkr.ecr.example.com":                                      "",
	}
	for host := range want {
		exec(`INSERT INTO registry_credentials VALUES ($1, $1)`, host)
	}
	sql, err := migrationsFS.ReadFile("migrations/0443_registry_credential_registry.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(sql))
	for id, registry := range want {
		var host, got string
		if err := tx.QueryRow(ctx, `SELECT host, registry FROM registry_credentials WHERE id = $1`, id).Scan(&host, &got); err != nil {
			t.Fatal(err)
		}
		if host != id || got != registry {
			t.Errorf("%s: host %q, registry %q; want the host kept and registry %q", id, host, got, registry)
		}
	}
	// A replica from before the migration writes a host alone, and a
	// credential may name a registry alone, but never neither.
	exec(`INSERT INTO registry_credentials (id, host) VALUES ('older-replica', 'ghcr.io')`)
	exec(`INSERT INTO registry_credentials (id, host, registry) VALUES ('no-host', '', 'AWS_ECR')`)
	var pgErr *pgconn.PgError
	if _, err := tx.Exec(ctx, `INSERT INTO registry_credentials (id, host) VALUES ('neither', '')`); !errors.As(err, &pgErr) || pgErr.ConstraintName != "registry_credentials_scope_check" {
		t.Errorf("a credential with no registry and no host: %v, want registry_credentials_scope_check", err)
	}
}
