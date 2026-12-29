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
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

// plaintextOnlyServer is a PostgreSQL that does not serve TLS: it answers an
// SSLRequest with 'N', and asks a client that starts a session in plaintext
// for its password, as pg_hba's "password" method would. It records what the
// clients sent.
type plaintextOnlyServer struct {
	addr string

	mu          sync.Mutex
	sslRequests int
	startups    int
	passwords   []string
}

func newPlaintextOnlyServer(t *testing.T) *plaintextOnlyServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &plaintextOnlyServer{addr: listener.Addr().String()}
	var serving sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		serving.Wait()
	})
	serving.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serving.Go(func() { s.serve(conn) })
		}
	})
	return s
}

func (s *plaintextOnlyServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	backend := pgproto3.NewBackend(conn, conn)
	for {
		message, err := backend.ReceiveStartupMessage()
		if err != nil {
			return
		}
		switch message.(type) {
		case *pgproto3.SSLRequest:
			s.record(func() { s.sslRequests++ })
			if _, err := conn.Write([]byte{'N'}); err != nil {
				return
			}
		case *pgproto3.StartupMessage:
			s.record(func() { s.startups++ })
			backend.Send(&pgproto3.AuthenticationCleartextPassword{})
			if backend.Flush() != nil || backend.SetAuthType(pgproto3.AuthTypeCleartextPassword) != nil {
				return
			}
			if reply, err := backend.Receive(); err == nil {
				if password, ok := reply.(*pgproto3.PasswordMessage); ok {
					s.record(func() { s.passwords = append(s.passwords, password.Password) })
				}
			}
			return
		default:
			return
		}
	}
}

func (s *plaintextOnlyServer) record(write func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	write()
}

// seen is what the clients sent so far: SSLRequests, plaintext session
// starts, and the passwords that followed them.
func (s *plaintextOnlyServer) seen() (sslRequests, startups int, passwords []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sslRequests, s.startups, append([]string(nil), s.passwords...)
}

// TestSQLDialsNeverFallBackToPlaintext (w3/178, render-mcp-server #280): a
// server that refuses TLS gets one SSLRequest from each dial and nothing
// else, whatever sslmode the connection string or PGSSLMODE names, and the
// caller reads the connection error. Before, the application Secret's uri (no
// sslmode, so libpq's prefer) was dialed again in plaintext and the database
// password followed.
func TestSQLDialsNeverFallBackToPlaintext(t *testing.T) {
	for _, tc := range []struct {
		name, sslmode, env string
	}{
		{name: "the application Secret's uri, no sslmode"},
		{name: "prefer", sslmode: "prefer"},
		{name: "allow", sslmode: "allow"},
		{name: "disable", sslmode: "disable"},
		{name: "PGSSLMODE=disable", env: "disable"},
		{name: "PGSSLMODE=allow", env: "allow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PGSSLMODE", tc.env)
			server := newPlaintextOnlyServer(t)
			uri := "postgresql://app:s3cret-pw@" + server.addr + "/app"
			if tc.sslmode != "" {
				uri += "?sslmode=" + tc.sslmode
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()

			// query_render_postgres and the SQL console, through the Service.
			svc, _ := newService()
			seedDatabaseAt(t, svc, "plain-db", uri)
			if _, err := svc.Query(ctx, "plain-db", "SELECT 1"); !errors.Is(err, errQueryConnClose) {
				t.Errorf("Query = %v, want errQueryConnClose", err)
			}
			if _, err := svc.ExecuteQuery(ctx, "plain-db", "SELECT 1", true); !errors.Is(err, errQueryConnClose) {
				t.Errorf("ExecuteQuery with writes = %v, want errQueryConnClose", err)
			}
			// Insights.
			if _, err := svc.ParameterOverrides(ctx, "plain-db"); !errors.Is(err, errQueryConnClose) {
				t.Errorf("ParameterOverrides = %v, want errQueryConnClose", err)
			}
			// The logical-replication verb.
			trust := fixedTrust(databaseServerTrust{privateRoots: x509.NewCertPool()})
			if conn, err := connectForLogicalReplication(ctx, uri, trust); !errors.Is(err, errQueryConnClose) {
				if conn != nil {
					_ = conn.Close(ctx)
				}
				t.Errorf("connectForLogicalReplication = %v, want errQueryConnClose", err)
			}

			sslRequests, startups, passwords := server.seen()
			if sslRequests != 4 || startups != 0 || len(passwords) != 0 {
				t.Fatalf("the server saw %d SSLRequests, %d plaintext session starts and passwords %q; want 4 SSLRequests and nothing in plaintext",
					sslRequests, startups, passwords)
			}
		})
	}
}

// TestRequireVerifiedTLSLeavesOnlyVerifiedAttempts reads the connection attempts
// buildQueryConnConfig leaves: one per host, each encrypted and checking the
// server's certificate, whatever mode the connection string or PGSSLMODE asks
// for.
func TestRequireVerifiedTLSLeavesOnlyVerifiedAttempts(t *testing.T) {
	type attempt struct{ host, serverName string }
	one := []attempt{{"db.example", "db.example"}}
	two := []attempt{{"one.example", "one.example"}, {"two.example", "two.example"}}
	for _, tc := range []struct {
		name, connString, env string
		want                  []attempt
	}{
		{name: "CloudNativePG's uri", connString: "postgresql://app:pw@dpg-x-rw.tea-y:5432/app", want: []attempt{{"dpg-x-rw.tea-y", "dpg-x-rw.tea-y"}}},
		{name: "prefer", connString: "postgresql://app:pw@db.example/app?sslmode=prefer", want: one},
		{name: "allow", connString: "postgresql://app:pw@db.example/app?sslmode=allow", want: one},
		{name: "disable", connString: "postgresql://app:pw@db.example/app?sslmode=disable", want: one},
		{name: "disable to an address sends no SNI", connString: "postgresql://app:pw@10.0.0.7:5432/app?sslmode=disable", want: []attempt{{"10.0.0.7", ""}}},
		{name: "disable in keyword form", connString: "host=db.example user=app password=pw dbname=app sslmode=disable", want: one},
		{name: "PGSSLMODE=disable", connString: "postgresql://app:pw@db.example/app", env: "disable", want: one},
		{name: "two hosts", connString: "postgresql://app:pw@one.example,two.example/app", want: two},
		{name: "two hosts, allow", connString: "postgresql://app:pw@one.example,two.example/app?sslmode=allow", want: two},
		{name: "two hosts, disable", connString: "postgresql://app:pw@one.example,two.example/app?sslmode=disable", want: two},
		{name: "verify-ca", connString: "postgresql://app:pw@db.example/app?sslmode=verify-ca", want: one},
		{name: "verify-full", connString: "postgresql://app:pw@db.example/app?sslmode=verify-full", want: one},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PGSSLMODE", tc.env)
			cfg, err := buildQueryConnConfig(tc.connString, databaseServerTrust{}, consoleQueryLimits, true)
			if err != nil {
				t.Fatalf("buildQueryConnConfig: %v", err)
			}
			var got []attempt
			for _, a := range append([]*pgconn.FallbackConfig{{Host: cfg.Host, TLSConfig: cfg.TLSConfig}}, cfg.Fallbacks...) {
				if a.TLSConfig == nil || a.TLSConfig.VerifyPeerCertificate == nil || a.TLSConfig.MinVersion < tls.VersionTLS12 {
					t.Fatalf("the attempt on %s is not encrypted and verified: %+v", a.Host, a.TLSConfig)
				}
				got = append(got, attempt{a.Host, a.TLSConfig.ServerName})
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("attempts = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestSQLSessionsAreEncrypted runs each dial against the test PostgreSQL,
// whose URI says sslmode=disable, and reads the session's own pg_stat_ssl row.
func TestSQLSessionsAreEncrypted(t *testing.T) {
	uri := testDBURI(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	const encrypted = `SELECT ssl FROM pg_catalog.pg_stat_ssl WHERE pid = pg_catalog.pg_backend_pid()`

	svc, _ := newService()
	seedDatabaseAt(t, svc, "tls-db", uri)
	for name, run := range map[string]func() (QueryResult, error){
		"query_render_postgres": func() (QueryResult, error) { return svc.Query(ctx, "tls-db", encrypted) },
		"the console's write mode": func() (QueryResult, error) {
			return svc.ExecuteQuery(ctx, "tls-db", encrypted, true)
		},
		"an insight's pg_settings read": func() (QueryResult, error) {
			return runReadOnlyQuery(t, uri, encrypted, queryLimits{statementTimeout: queryStatementTimeout, rowCap: queryRowCap, serverSettings: true})
		},
	} {
		res, err := run()
		if err != nil || len(res.Rows) != 1 || len(res.Rows[0]) != 1 || res.Rows[0][0] != true {
			t.Errorf("%s: ssl = %+v, %v; want one row, true", name, res.Rows, err)
		}
	}

	conn, err := connectForLogicalReplication(ctx, uri, testDBTrust(t))
	if err != nil {
		t.Fatalf("connectForLogicalReplication: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var ssl bool
	if err := conn.QueryRow(ctx, encrypted).Scan(&ssl); err != nil || !ssl {
		t.Fatalf("the logical-replication session: ssl = %v, %v; want true", ssl, err)
	}
}
