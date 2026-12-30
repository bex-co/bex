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
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"strings"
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

// NewLogin creates a role that may log in and has no privilege, under a name of
// its own on uri's server, and returns the name and uri as that role. When t ends
// it is dropped, with what it was granted in uri's database.
func NewLogin(t testing.TB, uri string) (role, loginURI string) {
	t.Helper()
	ctx := context.Background()
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse the test database's URI: %v", err)
	}
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	stamp := time.Now().UnixNano()
	role = fmt.Sprintf("bex_login_%d_%d", os.Getpid(), stamp)
	password := fmt.Sprintf("%x", stamp)
	name := pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+name+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT PASSWORD '"+password+"'"); err != nil {
		t.Fatalf("create a login: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP OWNED BY "+name+"; DROP ROLE "+name); err != nil {
			t.Errorf("drop the login %s: %v", role, err)
		}
	})
	u.User = url.UserPassword(role, password)
	return role, u.String()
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

// ServerCertificatePEM is the certificate chain the test Postgres at uri
// presents, for a test to seed as the server CA the code under test verifies
// it with. It skips t as Skip does when that server does not serve TLS.
func ServerCertificatePEM(t testing.TB, uri string) []byte {
	t.Helper()
	cfg, err := pgx.ParseConfig(uri)
	if err != nil {
		t.Fatalf("parse the test Postgres's URI: %v", err)
	}
	var chain bytes.Buffer
	cfg.Fallbacks = nil
	cfg.TLSConfig = &tls.Config{
		InsecureSkipVerify: true, // read here, verified by the code under test
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			chain.Reset()
			for _, der := range raw {
				if err := pem.Encode(&chain, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
					return err
				}
			}
			return nil
		},
	}
	conn, err := pgx.ConnectConfig(context.Background(), cfg)
	if err != nil {
		if strings.Contains(err.Error(), "server refused TLS connection") {
			Skip(t, "the test Postgres does not serve TLS (backend-test.yml and scripts/backend-test-deps.sh start it with ssl=on)")
		}
		t.Fatalf("connect to the test Postgres over TLS: %v", err)
	}
	_ = conn.Close(context.Background())
	return chain.Bytes()
}
