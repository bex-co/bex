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
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// countConnections relays a listener of its own to the PostgreSQL at uri. It
// returns uri pointed at the listener, and the connections accepted so far.
func countConnections(t *testing.T, uri string) (string, *atomic.Int32) {
	t.Helper()
	target, err := pgx.ParseConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var relays sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		relays.Wait()
	})
	relays.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			relays.Go(func() {
				defer func() { _ = conn.Close() }()
				server, err := net.Dial("tcp", net.JoinHostPort(target.Host, fmt.Sprint(target.Port)))
				if err != nil {
					return
				}
				defer func() { _ = server.Close() }()
				relays.Go(func() {
					_, _ = io.Copy(server, conn)
					_ = server.Close()
				})
				_, _ = io.Copy(conn, server)
			})
		}
	})
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	u.Host = listener.Addr().String()
	return u.String(), &accepted
}

// TestSizesOpensOneConnection (w33/044): the three size statements share a
// connection.
func TestSizesOpensOneConnection(t *testing.T) {
	uri, connections := countConnections(t, testDBURI(t))
	svc, _ := newService()
	seedDatabaseAt(t, svc, "one-session-sizes", uri)

	sizes, err := svc.Sizes(t.Context(), "one-session-sizes")
	if err != nil {
		t.Fatalf("Sizes => %v", err)
	}
	if sizes.Database.SizeBytes <= 0 {
		t.Errorf("database size = %+v, want one", sizes.Database)
	}
	if got := connections.Load(); got != 1 {
		t.Errorf("Sizes opened %d connections, want 1", got)
	}
}

// TestTopQueriesOpensOneConnection (w33/044): a cold read asks EXPLAIN for the
// query id of every Insights statement and then reads the statistics, all over
// one connection. The test database has no pg_stat_statements, so the EXPLAIN of
// Top queries' own statement fails, and the statements after it must still learn
// their ids: they are not in its transaction.
func TestTopQueriesOpensOneConnection(t *testing.T) {
	uri, connections := countConnections(t, testDBURI(t))
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	params := u.Query()
	params.Set("compute_query_id", "on") // as pg_stat_statements turns it on
	u.RawQuery = params.Encode()
	svc, _ := newService()
	seedDatabaseAt(t, svc, "one-session-topq", u.String())
	t.Cleanup(func() { insightQueryIDCache.Delete("/default/one-session-topq") })

	_, err = svc.TopQueries(t.Context(), "one-session-topq")
	learned := len(insightStatements)
	if err != nil {
		if !errors.Is(err, core.ErrUnavailable) || !strings.Contains(err.Error(), "pg_stat_statements") {
			t.Fatalf("TopQueries => %v", err)
		}
		learned--
	}
	if got := connections.Load(); got != 1 {
		t.Errorf("a cold Top queries read opened %d connections, want 1", got)
	}
	cached, ok := insightQueryIDCache.Load("/default/one-session-topq")
	if !ok {
		t.Fatal("the query ids were not kept")
	}
	if ids := cached.(insightQueryIDs).ids; len(ids) != learned {
		t.Errorf("learned %d query ids, want %d of the %d statements", len(ids), learned, len(insightStatements))
	}
}

// A database that cannot be reached is dialed once for the query ids, not once
// for each statement, and once for the statistics. Nothing was learned about
// it, so nothing is kept.
func TestTopQueriesStopsAskingAnUnreachableDatabase(t *testing.T) {
	server := newPlaintextOnlyServer(t)
	svc, _ := newService()
	seedDatabaseAt(t, svc, "unreachable-topq", "postgresql://app:pw@"+server.addr+"/app")

	if _, err := svc.TopQueries(t.Context(), "unreachable-topq"); !errors.Is(err, core.ErrUnavailable) {
		t.Errorf("TopQueries => %v, want ErrUnavailable", err)
	}
	if dials, _, _ := server.seen(); dials != 2 {
		t.Errorf("TopQueries dialed %d times, want 2", dials)
	}
	if _, cached := insightQueryIDCache.Load("/default/unreachable-topq"); cached {
		t.Error("an unreachable database cached an empty set of Insights query ids")
	}
}

// freshCountingChecker allows every cached check and answers fresh to the
// uncached ones, counting them.
type freshCountingChecker struct {
	fresh  bool
	checks int
}

func (*freshCountingChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (c *freshCountingChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	c.checks++
	return c.fresh, nil
}

// TestSizesAuthorizesOnceBeforeItsOneSecretRead (w33/044; codex round-15 #4):
// one uncached check covers the read and comes before the connection Secret, so
// a refused caller costs no Secret read and no statement.
func TestSizesAuthorizesOnceBeforeItsOneSecretRead(t *testing.T) {
	for _, tc := range []struct {
		name       string
		allowed    bool
		secrets    int
		statements []string
	}{
		{"allowed", true, 1, []string{tagInsight(sqlDatabaseSize), tagInsight(sqlTableSizes), tagInsight(sqlIndexSizes)}},
		{"refused", false, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService()
			seedDatabaseAt(t, svc, "fresh-sizes", "postgresql://app:pw@db.invalid/app")
			checker := &freshCountingChecker{fresh: tc.allowed}
			svc.Authz = checker
			secrets := 0
			svc.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
				Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
					if _, ok := obj.(*corev1.Secret); ok {
						secrets++
						if checker.checks == 0 {
							t.Error("the connection Secret was read before the fresh check")
						}
					}
					return c.Get(ctx, key, obj, opts...)
				},
			})
			var statements []string
			svc.queryExecutor = func(_ context.Context, _, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
				if !readOnly {
					t.Errorf("statement %q is not read-only", sql)
				}
				statements = append(statements, sql)
				return QueryResult{}, nil
			}

			_, err := svc.Sizes(ctxAs("user-a"), "fresh-sizes")
			if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, core.ErrForbidden) {
				t.Errorf("Sizes => %v", err)
			}
			if checker.checks != 1 || secrets != tc.secrets {
				t.Errorf("%d fresh checks and %d Secret reads, want 1 and %d", checker.checks, secrets, tc.secrets)
			}
			if !slices.Equal(statements, tc.statements) {
				t.Errorf("statements = %q, want %q", statements, tc.statements)
			}
		})
	}
}

// A size statement that fails after another answered fails the read with its
// own error, and the ones after it do not run.
func TestSizesAnswersALaterStatementsFailure(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "failing-sizes", "postgresql://app:pw@db.invalid/app")
	ran := 0
	svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
		if ran++; ran == 2 {
			return QueryResult{}, errQueryTimeout
		}
		return QueryResult{Rows: [][]any{{"app", int64(1), "1 bytes"}}}, nil
	}
	got, err := svc.Sizes(t.Context(), "failing-sizes")
	if !errors.Is(err, errQueryTimeout) || ran != 2 {
		t.Errorf("Sizes => %v after %d statements, want the second one's timeout", err, ran)
	}
	if got.Database.Name != "" {
		t.Errorf("a failed read answered %+v", got)
	}
}

// TestQuerySessionStatements (w33/044) runs statements of every ending through
// one session: each has a read-only transaction of its own, a failed or timed
// out one leaves the connection to the next, and one cut at its cap, which
// drops the connection, is followed by a new one.
func TestQuerySessionStatements(t *testing.T) {
	session := querySession{
		connString: testDBURI(t),
		trust:      testDBTrust(t),
		lim:        queryLimits{statementTimeout: 500 * time.Millisecond, rowCap: 10},
		readOnly:   true,
	}
	defer session.close(t.Context())
	// where is the server process and the start of the transaction it answered in.
	where := func() (pid, started string) {
		t.Helper()
		res, err := session.run(t.Context(), "SELECT pg_backend_pid()::text, now()::text, current_setting('transaction_read_only')")
		if err != nil || len(res.Rows) != 1 {
			t.Fatalf("a statement of the session => %+v, %v", res, err)
		}
		if res.Rows[0][2] != "on" {
			t.Error("the transaction is not read-only")
		}
		return strVal(res.Rows[0][0]), strVal(res.Rows[0][1])
	}
	pid, started := where()
	for _, tc := range []struct{ name, sql, want string }{
		{"an error", "SELECT 1/0", "bad request (SQLSTATE 22012)"},
		{"a timeout", "SELECT pg_sleep(3)", errQueryTimeout.Error()},
		{"a write", "CREATE TABLE w33_044(id int)", errQueryReadOnly.Error()},
	} {
		if _, err := session.run(t.Context(), tc.sql); err == nil || err.Error() != tc.want {
			t.Errorf("%s => %v, want %q", tc.name, err, tc.want)
		}
		gotPID, gotStarted := where()
		if gotPID != pid {
			t.Errorf("after %s the session is on server process %s, want %s still", tc.name, gotPID, pid)
		}
		if gotStarted == started {
			t.Errorf("after %s the statement shares the transaction of an earlier one", tc.name)
		}
		started = gotStarted
	}

	capped, err := session.run(t.Context(), "SELECT repeat('x', 1000) FROM generate_series(1, 100000)")
	if err != nil || len(capped.Rows) != 10 || !capped.Truncated {
		t.Fatalf("a result past its cap => %d rows, truncated %v, %v", len(capped.Rows), capped.Truncated, err)
	}
	if got, _ := where(); got == pid {
		t.Error("the session kept the connection a cut result canceled")
	}
}
