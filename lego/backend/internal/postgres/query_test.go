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
	"bytes"
	"context"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type queryAuthzChecker struct {
	allow     bool
	relations []string
}

func (c *queryAuthzChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.relations = append(c.relations, relation)
	return c.allow, nil
}

// TestMapPGError checks the driver-error → sentinel mapping without a database,
// for SQL bex wrote: read-only and timeout get dedicated sentinels;
// schema/syntax classes surface Message (+ Position); every other class stays
// SQLSTATE-only (w4/071).
func TestMapPGError(t *testing.T) {
	if got := mapPGError(nil); got != nil {
		t.Fatalf("nil => %v", got)
	}
	// Caller-fault classes carry their own sentinel and also wrap core.ErrBadRequest
	// so WriteErr maps them to 400 (not the unclassified 500 default).
	ro := &pgconn.PgError{Code: pgerrcode.ReadOnlySQLTransaction, Message: `cannot execute INSERT in a read-only transaction`}
	if got := mapPGError(ro); !errors.Is(got, errQueryReadOnly) || !errors.Is(got, core.ErrBadRequest) {
		t.Errorf("read-only => %v, want errQueryReadOnly wrapping ErrBadRequest", got)
	}
	to := &pgconn.PgError{Code: pgerrcode.QueryCanceled, Message: "canceling statement due to statement timeout"}
	if got := mapPGError(to); !errors.Is(got, errQueryTimeout) || !errors.Is(got, core.ErrBadRequest) {
		t.Errorf("canceled => %v, want errQueryTimeout wrapping ErrBadRequest", got)
	}
	if got := mapPGError(context.DeadlineExceeded); !errors.Is(got, errQueryTimeout) {
		t.Errorf("deadline => %v, want errQueryTimeout", got)
	}
	bodyLen := &pgproto3.ExceededMaxBodyLenErr{MaxExpectedBodyLen: 10, ActualBodyLen: 11}
	if got := mapPGError(bodyLen); !errors.Is(got, errQueryResultTooLarge) || !errors.Is(got, core.ErrBadRequest) {
		t.Errorf("oversized protocol body => %v, want errQueryResultTooLarge wrapping ErrBadRequest", got)
	}
	// Schema/syntax: Message (+ Position) reaches the caller — it only quotes
	// their own SQL / catalog identifiers (w4/071).
	syn := &pgconn.PgError{
		Code:     pgerrcode.SyntaxError,
		Message:  `syntax error at or near "selct"`,
		Position: 1,
	}
	got := mapPGError(syn)
	if !errors.Is(got, core.ErrBadRequest) {
		t.Errorf("syntax => %v, want ErrBadRequest", got)
	}
	if !strings.Contains(got.Error(), `syntax error at or near "selct"`) {
		t.Errorf("syntax mapped error missing Message: %q", got.Error())
	}
	if !strings.Contains(got.Error(), "at character 1") {
		t.Errorf("syntax mapped error missing Position: %q", got.Error())
	}
	undef := &pgconn.PgError{Code: pgerrcode.UndefinedColumn, Message: `column "nosuchcol" does not exist`}
	got = mapPGError(undef)
	if !errors.Is(got, core.ErrBadRequest) || !strings.Contains(got.Error(), `column "nosuchcol" does not exist`) {
		t.Errorf("undefined_column => %v, want Message", got)
	}
	multi := &pgconn.PgError{Code: pgerrcode.SyntaxError, Message: "cannot insert multiple commands into a prepared statement"}
	if got := mapPGError(multi); !errors.Is(got, errQueryMultiStatement) {
		t.Errorf("multi-statement => %v, want errQueryMultiStatement", got)
	}
	// Any other class: the caller did not write the SQL, so the code is enough.
	if got := mapPGError(uniqueViolation).Error(); got != "bad request (SQLSTATE 23505)" {
		t.Errorf("unique => %q, want the SQLSTATE alone", got)
	}
}

// uniqueViolation is one as PostgreSQL sends it: the stored value is in
// DETAIL, a field of its own.
var uniqueViolation = &pgconn.PgError{
	Severity: "ERROR",
	Code:     pgerrcode.UniqueViolation,
	Message:  `duplicate key value violates unique constraint "t_pkey"`,
	Detail:   `Key (id)=(SECRETVALUE) already exists.`,
}

// readOnlyViolation is PostgreSQL's refusal of a write in a read-only
// transaction.
var readOnlyViolation = &pgconn.PgError{
	Severity: "ERROR",
	Code:     pgerrcode.ReadOnlySQLTransaction,
	Message:  "cannot execute DELETE in a read-only transaction",
}

// TestStatementErrorWords pins whose words a failed statement is answered in:
// PostgreSQL's for SQL the caller wrote, Render's around them on MCP, and the
// code alone for bex's own SQL, which the Insights run under limits that do not
// say otherwise. A write and several statements answer bex's sentence on the
// console and Render's words on MCP (w3-routine/297); the timeout, which Render
// does not have, answers bex's on both.
func TestStatementErrorWords(t *testing.T) {
	insight := queryLimits{statementTimeout: queryStatementTimeout, rowCap: queryRowCap}
	grouping := &pgconn.PgError{Severity: "ERROR", Code: pgerrcode.GroupingError, Message: `column "t.a" must appear in the GROUP BY clause`, Position: 8}
	several := &pgconn.PgError{Severity: "ERROR", Code: pgerrcode.SyntaxError, Message: "cannot insert multiple commands into a prepared statement"}
	for _, tc := range []struct {
		name string
		lim  queryLimits
		err  error
		want string
	}{
		{"console", consoleQueryLimits, uniqueViolation, `bad request: duplicate key value violates unique constraint "t_pkey"`},
		{"console with a position", consoleQueryLimits, grouping, `bad request: column "t.a" must appear in the GROUP BY clause (at character 8)`},
		{"console without a message", consoleQueryLimits, &pgconn.PgError{Code: "XX000"}, "bad request (SQLSTATE XX000)"},
		{"console write", consoleQueryLimits, readOnlyViolation, "bad request: read-only transaction; write and DDL statements are not permitted"},
		{"console with several statements", consoleQueryLimits, several, "bad request: only one statement per query"},
		{"mcp", renderQueryLimits, uniqueViolation, `Error reading query results: iterate rows: ERROR: duplicate key value violates unique constraint "t_pkey" (SQLSTATE 23505)`},
		{"mcp with a position", renderQueryLimits, grouping, `Error reading query results: iterate rows: ERROR: column "t.a" must appear in the GROUP BY clause (SQLSTATE 42803)`},
		{"mcp write", renderQueryLimits, readOnlyViolation, "Error reading query results: iterate rows: ERROR: cannot execute DELETE in a read-only transaction (SQLSTATE 25006)"},
		{"mcp with several statements", renderQueryLimits, several, "Error reading query results: iterate rows: ERROR: cannot insert multiple commands into a prepared statement (SQLSTATE 42601)"},
		{"insight", insight, uniqueViolation, "bad request (SQLSTATE 23505)"},
		{"insight write", insight, readOnlyViolation, "bad request: read-only transaction; write and DDL statements are not permitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.lim.statementError(renderReadingQuery, fmt.Errorf("driver: %w", tc.err))
			if got.Error() != tc.want || !errors.Is(got, core.ErrBadRequest) {
				t.Errorf("got %q, want the 400 %q", got, tc.want)
			}
		})
	}
	for _, lim := range []queryLimits{consoleQueryLimits, renderQueryLimits} {
		for err, want := range map[error]error{
			&pgconn.PgError{Code: pgerrcode.QueryCanceled, Message: "canceling statement due to statement timeout"}: errQueryTimeout,
			errors.New("failed to receive message from 10.0.0.1:5432"):                                              errQueryFailed,
		} {
			if got := lim.statementError(renderReadingQuery, err); !errors.Is(got, want) {
				t.Errorf("mcp=%v %v => %v, want %v", lim.renderJSONBytes > 0, err, got, want)
			}
		}
		if got := lim.statementError(renderReadingQuery, nil); got != nil {
			t.Errorf("nil => %v", got)
		}
	}
}

func TestQueryFrontendRejectsOversizedMessageBeforeBodyRead(t *testing.T) {
	// A PostgreSQL message starts with its type byte and a uint32 length that
	// includes the four length bytes. Supply only that header: an allocation-safe
	// frontend rejects the declared oversized body without trying to read it.
	header := make([]byte, 5)
	header[0] = 'D' // DataRow
	binary.BigEndian.PutUint32(header[1:], uint32(queryWireMessageBodyCap+5))
	_, err := queryFrontend(queryWireMessageBodyCap)(bytes.NewReader(header), io.Discard).Receive()
	var tooLarge *pgproto3.ExceededMaxBodyLenErr
	if !errors.As(err, &tooLarge) {
		t.Fatalf("Receive oversized DataRow = %v, want ExceededMaxBodyLenErr", err)
	}
}

// TestQueryInputGuards covers the paths that don't need a live DB: empty SQL
// and an unknown database — all resolved before any dial. Query's shared fetch
// (w6/m17's AuthorizeDatabase) now authorizes-and-fetches before any other
// check, so the empty-SQL case needs a database that actually exists — an
// unknown name would report ErrNotFound first, exactly like the second case,
// and never exercise the SQL guard at all.
func TestQueryInputGuards(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "any", "postgres://unused/placeholder")
	ctx := context.Background()

	if _, err := svc.Query(ctx, "any", "   "); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("empty sql => %v, want ErrBadRequest", err)
	}
	if _, err := svc.Query(ctx, "no-such-db", "SELECT 1"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown db => %v, want ErrNotFound", err)
	}
}

// advertisedQueryTool is query_render_postgres as svc's MCP server lists it.
func advertisedQueryTool(t *testing.T, svc *Service) *mcp.Tool {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	for _, tool := range res.Tools {
		if tool.Name == "query_render_postgres" {
			return tool
		}
	}
	t.Fatal("query_render_postgres not advertised")
	return nil
}

// TestMCPQueryToolAdvertised asserts the tool is exposed under Render's exact
// name with the postgresId + sql arguments — the drop-in-compat contract.
func TestMCPQueryToolAdvertised(t *testing.T) {
	svc, _ := newService()
	tool := advertisedQueryTool(t, svc)
	// Render's argument names must be present in the input schema.
	schema, _ := json.Marshal(tool.InputSchema)
	for _, want := range []string{"postgresId", "sql"} {
		if !strings.Contains(string(schema), want) {
			t.Errorf("input schema missing %q: %s", want, schema)
		}
	}
}

func TestExecuteQueryAuthorization(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "auth-db", "postgres://resolved/uri")
	called := false
	svc.queryExecutor = func(_ context.Context, uri, sql string, lim queryLimits, readOnly bool) (QueryResult, error) {
		called = true
		if uri != "postgres://resolved/uri" || sql != "SELECT 1" {
			t.Fatalf("executor args uri=%q sql=%q", uri, sql)
		}
		if lim.statementTimeout != queryStatementTimeout || lim.rowCap != queryRowCap {
			t.Fatalf("executor limits = %+v", lim)
		}
		return QueryResult{Columns: []string{"one"}, Rows: [][]any{{1}}, RowCount: 1}, nil
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})

	deny := &queryAuthzChecker{allow: false}
	svc.Authz = deny
	if _, err := svc.ExecuteQuery(ctx, "auth-db", "SELECT 1", false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied read => %v, want ErrForbidden", err)
	}
	if called {
		t.Fatal("executor ran after denied authorization")
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/postgres/auth-db/query", strings.NewReader(`{"sql":"SELECT 1"}`)).WithContext(ctx)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("denied REST query => %d, want 403", rec.Code)
	}

	allow := &queryAuthzChecker{allow: true}
	svc.Authz = allow
	if _, err := svc.ExecuteQuery(ctx, "auth-db", "SELECT 1", false); err != nil {
		t.Fatalf("allowed read: %v", err)
	}
	if _, err := svc.ExecuteQuery(ctx, "auth-db", "SELECT 1", true); err != nil {
		t.Fatalf("allowed write: %v", err)
	}
	// round-9 #7: each mode re-asserts its relation uncached at the sink, so a
	// plain Checker (no FreshChecker — already authoritative) records the read
	// mode twice (admission + reassertion). Round 18: the write mode checks
	// can_create at admission (audited), then re-asserts BOTH can_create and
	// can_view_sensitive uncached at the sink (audit-silent Fresh seam).
	want := core.RelCanViewSensitive + "," + core.RelCanViewSensitive + "," +
		core.RelCanCreate + "," +
		core.RelCanCreate + "," + core.RelCanViewSensitive
	if got := strings.Join(allow.relations, ","); got != want {
		t.Fatalf("relations = %q, want %q", got, want)
	}
}

// codex round 18: a writable query can still return rows (SELECT in a
// read-write transaction, DML ... RETURNING), so allowWrites=true must require
// BOTH capabilities the two relations map to — bex.write (can_create) AND
// bex.sensitive (can_view_sensitive). The service-layer union composes because
// checkCapability runs per relation inside the Authorize seams, so a scoped
// third-party OAuth token holding only one half is refused even when OpenFGA
// allows the membership. Read-only mode must stay can_view_sensitive-only.
func TestExecuteQueryWriteRequiresBothCapabilities(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "union-db", "postgres://resolved/uri")
	svc.Authz = &queryAuthzChecker{allow: true}
	executed := false
	svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
		executed = true
		return QueryResult{Columns: []string{"one"}, Rows: [][]any{{1}}, RowCount: 1}, nil
	}
	oauth := func(scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "user-1", Method: "oauth2", Human: true, CanonicalScopes: scopes,
		})
	}
	assertInsufficientScope := func(t *testing.T, err error) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.InsufficientScopeCode {
			t.Fatalf("err = %v, want insufficient_token_scope", err)
		}
	}

	// A bex.write-only token passes can_create but is refused at the added
	// can_view_sensitive half; a bex.sensitive-only token is refused at the
	// can_create admission. Neither may reach the executor.
	for name, scopes := range map[string]string{
		"write-only":     core.ScopeWrite,
		"sensitive-only": core.ScopeSensitive,
	} {
		t.Run(name, func(t *testing.T) {
			executed = false
			_, err := svc.ExecuteQuery(oauth(scopes), "union-db", "SELECT 1", true)
			assertInsufficientScope(t, err)
			if executed {
				t.Fatal("executor ran under a single-capability token")
			}
		})
	}

	// A token carrying both capabilities — and a scope-exempt session identity —
	// pass the union and reach the executor.
	if _, err := svc.ExecuteQuery(oauth(core.ScopeSensitive+" "+core.ScopeWrite), "union-db", "SELECT 1", true); err != nil {
		t.Fatalf("write with both capabilities: %v", err)
	}
	if _, err := svc.ExecuteQuery(ctxAs("user-1"), "union-db", "SELECT 1", true); err != nil {
		t.Fatalf("write with scope-exempt session: %v", err)
	}

	// Read-only mode is unchanged: can_view_sensitive-only, so a bex.sensitive
	// token reads fine while a bex.write-only token is refused exactly as before.
	if _, err := svc.ExecuteQuery(oauth(core.ScopeSensitive), "union-db", "SELECT 1", false); err != nil {
		t.Fatalf("read with bex.sensitive: %v", err)
	}
	executed = false
	_, err := svc.ExecuteQuery(oauth(core.ScopeWrite), "union-db", "SELECT 1", false)
	assertInsufficientScope(t, err)
	if executed {
		t.Fatal("read-only executor ran under a bex.write-only token")
	}
}

func TestExecuteQueryRESTAndGraphQL(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "surface-db", "postgres://resolved/uri")
	var modes []bool
	svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, readOnly bool) (QueryResult, error) {
		modes = append(modes, readOnly)
		return QueryResult{
			Columns:   []string{"id", "note"},
			Rows:      [][]any{{int64(7), nil}},
			RowCount:  1,
			Truncated: true,
		}, nil
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/surface-db/query", strings.NewReader(`{"sql":"SELECT 7"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST query => %d: %s", rec.Code, rec.Body)
	}
	var restResult QueryResult
	if err := json.Unmarshal(rec.Body.Bytes(), &restResult); err != nil {
		t.Fatalf("decode REST result: %v", err)
	}
	if restResult.RowCount != 1 || !restResult.Truncated || len(restResult.Rows) != 1 {
		t.Fatalf("REST result = %+v", restResult)
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	gqlResult := graphql.Do(graphql.Params{
		Schema: schema,
		RequestString: `mutation {
          executeDatabaseQuery(id:"surface-db", sql:"DELETE FROM things", allowWrites:true) {
            columns rows { values } rowCount truncated
          }
        }`,
		Context: context.Background(),
	})
	if len(gqlResult.Errors) > 0 {
		t.Fatalf("GraphQL query: %v", gqlResult.Errors)
	}
	result := gqlResult.Data.(map[string]any)["executeDatabaseQuery"].(map[string]any)
	if result["rowCount"] != 1 || result["truncated"] != true {
		t.Fatalf("GraphQL result = %+v", result)
	}
	rows := result["rows"].([]any)
	values := rows[0].(map[string]any)["values"].([]any)
	if values[0] != "7" || values[1] != nil {
		t.Fatalf("GraphQL values = %#v", values)
	}
	if got, want := fmt.Sprint(modes), "[true false]"; got != want {
		t.Fatalf("read-only modes = %s, want %s", got, want)
	}
}

// queryRefusals is one statement's refusal on each surface, word for word.
type queryRefusals struct{ rest, graphQL, mcp string }

// consoleAndMCP is a refusal that REST and GraphQL, the console's two
// surfaces, word alike.
func consoleAndMCP(console, mcp string) queryRefusals {
	return queryRefusals{rest: console, graphQL: console, mcp: mcp}
}

// refuseQuery sends sql to database id on the three surfaces and returns their
// refusals, each asserted to be the caller's error. MCP has no write mode, so
// it runs the statement read-only whatever writes says.
func refuseQuery(t *testing.T, svc *Service, id, sql string, writes bool) queryRefusals {
	t.Helper()
	body, err := json.Marshal(map[string]any{"sql": sql, "allowWrites": writes})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/"+id+"/query", bytes.NewReader(body)))
	var rest struct{ ID, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("decode REST %s: %v", rec.Body, err)
	}
	if rec.Code != http.StatusBadRequest || rest.ID != "bad_request" {
		t.Errorf("REST => %d %s, want a 400 bad_request", rec.Code, rec.Body)
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{
		Schema:         schema,
		Context:        t.Context(),
		RequestString:  `mutation($id: String!, $s: String!, $w: Boolean) { executeDatabaseQuery(id: $id, sql: $s, allowWrites: $w) { rowCount } }`,
		VariableValues: map[string]any{"id": id, "s": sql, "w": writes},
	})
	if len(gql.Errors) != 1 {
		t.Fatalf("GraphQL errors = %v, want one", gql.Errors)
	}

	args, err := json.Marshal(map[string]string{"postgresId": id, "sql": sql})
	if err != nil {
		t.Fatal(err)
	}
	res := mcpQueryWire(t, svc, string(args))
	if string(res["isError"]) != "true" {
		t.Errorf("MCP isError = %s, want true", res["isError"])
	}
	return queryRefusals{rest: rest.Message, graphQL: gql.Errors[0].Message, mcp: mcpQueryText(t, res)}
}

// TestQueryErrorSurfaces pins, without a database, that each surface runs the
// caller's SQL under limits that answer a mistake in PostgreSQL's words
// (w3-routine/293), and that the words reach the wire unchanged.
func TestQueryErrorSurfaces(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "err-db", "postgres://resolved/uri")
	svc.queryExecutor = func(_ context.Context, _, _ string, lim queryLimits, _ bool) (QueryResult, error) {
		return QueryResult{}, lim.statementError(renderExecutingQuery, &pgconn.PgError{
			Severity: "ERROR",
			Code:     pgerrcode.AmbiguousColumn,
			Message:  `column reference "id" is ambiguous`,
			Position: 8,
		})
	}
	console := `bad request: column reference "id" is ambiguous (at character 8)`
	want := consoleAndMCP(console, `Error executing query: ERROR: column reference "id" is ambiguous (SQLSTATE 42702)`)
	if got := refuseQuery(t, svc, "err-db", "SELECT id FROM a JOIN b ON true", false); got != want {
		t.Fatalf("refusals\n got %+v\nwant %+v", got, want)
	}
}

func TestExecuteQueryUnavailableWhenDatabaseRefusesConnection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	svc, _ := newService()
	seedDatabaseAt(t, svc, "starting-db", "postgres://test@"+addr+"/postgres")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/starting-db/query", strings.NewReader(`{"sql":"SELECT 1"}`)))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "database connection was refused; retry the query") {
		t.Fatalf("REST query => %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), addr) {
		t.Fatalf("REST returned an internal address: %s", rec.Body)
	}
}

func TestQueryConnectErrorsClassifyOnlyKnownCauses(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"socket refused", &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, core.ErrUnavailable},
		{"postgres starting", &pgconn.PgError{Code: pgerrcode.CannotConnectNow, Message: "internal detail"}, core.ErrUnavailable},
		{"no free connection", &pgconn.PgError{Code: pgerrcode.TooManyConnections, Message: "internal detail"}, core.ErrUnavailable},
		{"password rejected", &pgconn.PgError{Code: pgerrcode.InvalidPassword, Message: "internal detail"}, core.ErrUnavailable},
		{"login refused", &pgconn.PgError{Code: pgerrcode.InvalidAuthorizationSpecification, Message: "internal detail"}, core.ErrUnavailable},
		{"any other refusal", &pgconn.PgError{Code: pgerrcode.InsufficientPrivilege, Message: "internal detail"}, errQueryConnClose},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := mapQueryConnectError(fmt.Errorf("driver: %w", tc.err), consoleQueryLimits)
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "internal detail") {
				t.Fatalf("unexpected query error: %v", err)
			}
		})
	}
}

// A host can resolve to an address nothing listens on beside the server's, as
// localhost does where only 127.0.0.1 is published. pgx joins both errors, and
// the server's answer is the one the caller can act on, in either order.
func TestQueryConnectErrorReadsTheServersAnswerBeforeARefusedSocket(t *testing.T) {
	refused := &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
	for _, tc := range []struct {
		answered error
		want     string
	}{
		{&pgconn.PgError{Code: pgerrcode.CannotConnectNow}, "starting up"},
		{&pgconn.PgError{Code: pgerrcode.TooManyConnections}, "no free connection"},
		{&pgconn.PgError{Code: pgerrcode.InvalidAuthorizationSpecification}, "no longer signs in"},
		{&serverCertificateError{"dpg-x", errors.New("internal detail")}, "could not be verified"},
	} {
		for _, err := range []error{errors.Join(refused, tc.answered), errors.Join(tc.answered, refused)} {
			if got := mapQueryConnectError(err, consoleQueryLimits); !errors.Is(got, core.ErrUnavailable) || !strings.Contains(got.Error(), tc.want) {
				t.Errorf("%v joined with a refused socket = %v, want %q", tc.answered, got, tc.want)
			}
		}
	}
}

// --- Live-Postgres integration (hermetic-by-default) ---------------------------

// BEX_TEST_DB_URI points at a throwaway database that serves TLS, as
// CloudNativePG does: every dial of the code under test requires it
// (requireVerifiedTLS), whatever sslmode the URI names. scripts/backend-test-deps.sh
// starts one, or
// `docker run --rm -e POSTGRES_PASSWORD=pw -p 5433:5432 postgres:17 -c ssl=on
// -c ssl_cert_file=/etc/ssl/certs/ssl-cert-snakeoil.pem
// -c ssl_key_file=/etc/ssl/private/ssl-cert-snakeoil.key`
// → postgres://postgres:pw@localhost:5433/postgres?sslmode=disable
func testDBURI(t *testing.T) string {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if !testDBServesTLS() {
		testenv.Skip(t, "the test PostgreSQL does not serve TLS (backend-test.yml and scripts/backend-test-deps.sh start it with ssl=on)")
	}
	return uri
}

// testDBServesTLS asks the test PostgreSQL, once. One that cannot be asked
// counts as serving it, so the test reports the connection failure itself.
var testDBServesTLS = sync.OnceValue(func() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, os.Getenv("BEX_TEST_DB_URI"))
	if err != nil {
		return true
	}
	defer func() { _ = conn.Close(ctx) }()
	var ssl string
	return conn.QueryRow(ctx, "SHOW ssl").Scan(&ssl) != nil || ssl == "on"
})

// testDBTrust is the serverTrustSource of the test PostgreSQL: its self-signed
// certificate, read once.
func testDBTrust(t *testing.T) serverTrustSource {
	t.Helper()
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(testenv.ServerCertificatePEM(t, os.Getenv("BEX_TEST_DB_URI"))) {
		t.Fatal("the test PostgreSQL's certificate does not parse")
	}
	return fixedTrust(databaseServerTrust{database: "the test PostgreSQL", privateRoots: roots})
}

func fixedTrust(trust databaseServerTrust) serverTrustSource {
	return func(context.Context) (databaseServerTrust, error) { return trust, nil }
}

// runReadOnlyQuery runs one statement on the test PostgreSQL as
// query_render_postgres and the Insights do, in the read-only envelope.
func runReadOnlyQuery(t *testing.T, connString, sql string, lim queryLimits) (QueryResult, error) {
	t.Helper()
	session := querySession{connString: connString, trust: testDBTrust(t), lim: lim, readOnly: true}
	defer session.close(t.Context())
	return session.run(t.Context(), sql)
}

// seedDatabaseAt seeds a Ready Database whose "<name>-app" Secret uri points at
// the given target, so svc.Query exercises the full secret→dial→execute stack.
// Its server CA is the test PostgreSQL's certificate, or one that signed
// nothing where there is no such server.
// It is public with no saved rules, as a new database is (CreateExposure), so
// its served allowlist (0.0.0.0/0, ::/0) admits query_render_postgres.
func seedDatabaseAt(t *testing.T, svc *Service, name, uri string) {
	t.Helper()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free", Public: true},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, SecretName: name + "-app"},
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name + "-app", Namespace: "default"},
		Data:       map[string][]byte{"uri": []byte(uri)},
	}
	ctx := context.Background()
	if err := svc.Client.Create(ctx, db); err != nil {
		t.Fatalf("seed db: %v", err)
	}
	if err := svc.Client.Create(ctx, sec); err != nil {
		t.Fatalf("seed secret: %v", err)
	}
	if err := svc.Client.Create(ctx, testDBCASecret(t, name)); err != nil {
		t.Fatalf("seed server CA: %v", err)
	}
}

// testDBCASecret is the "<name>-ca" Secret of a Database on the test PostgreSQL.
func testDBCASecret(t *testing.T, name string) *corev1.Secret {
	t.Helper()
	if os.Getenv("BEX_TEST_DB_URI") == "" || !testDBServesTLS() {
		return caSecret(name+databasePrivateCASuffix, newTestCA(t, name+databasePrivateCASuffix, nil))
	}
	return caSecret(name+databasePrivateCASuffix, &testCA{pem: testenv.ServerCertificatePEM(t, os.Getenv("BEX_TEST_DB_URI"))})
}

func TestQueryIntegration(t *testing.T) {
	uri := testDBURI(t)
	ctx := context.Background()

	// Set up a real table outside the read-only path.
	admin, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `DROP TABLE IF EXISTS q_test; CREATE TABLE q_test(id int); INSERT INTO q_test VALUES (1),(2),(3)`); err != nil {
		t.Fatalf("setup table: %v", err)
	}

	svc, _ := newService()
	seedDatabaseAt(t, svc, "live-db", uri)

	// SELECT returns columns + rows.
	res, err := svc.Query(ctx, "live-db", "SELECT id FROM q_test ORDER BY id")
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if len(res.Columns) != 1 || res.Columns[0] != "id" || res.RowCount != 3 || res.Truncated {
		t.Fatalf("select result = %+v", res)
	}

	// Statement timeout fires (short limit via the helper so the test stays fast).
	_, err = runReadOnlyQuery(t, uri, "SELECT pg_sleep(3)", queryLimits{statementTimeout: 500 * time.Millisecond, rowCap: 500})
	if !errors.Is(err, errQueryTimeout) {
		t.Errorf("pg_sleep => %v, want errQueryTimeout", err)
	}

	// Row cap truncates and flags.
	capped, err := runReadOnlyQuery(t, uri, "SELECT g FROM generate_series(1, 50) g", queryLimits{statementTimeout: queryStatementTimeout, rowCap: 10})
	if err != nil {
		t.Fatalf("generate_series: %v", err)
	}
	if capped.RowCount != 10 || !capped.Truncated {
		t.Fatalf("cap result = %+v, want 10 rows truncated", capped)
	}

	// A single oversized value is rejected before it can be retained. A still
	// larger DataRow is rejected by pgproto3 before allocating its message body.
	for name, size := range map[string]int{
		"decoded cell": queryCellByteCap + 1,
		"wire message": queryWireMessageBodyCap + 1,
	} {
		t.Run(name, func(t *testing.T) {
			query := fmt.Sprintf("SELECT repeat('x', %d)", size)
			if _, err := runReadOnlyQuery(t, uri, query, queryLimits{statementTimeout: queryStatementTimeout, rowCap: queryRowCap}); !errors.Is(err, errQueryResultTooLarge) {
				t.Fatalf("oversized result => %v, want errQueryResultTooLarge", err)
			}
		})
	}

	// The dashboard's explicitly confirmed write mode commits one transaction,
	// reports affected rows for a command without RETURNING, and is then visible
	// through the unchanged MCP/read-only path.
	written, err := svc.ExecuteQuery(ctx, "live-db", "INSERT INTO q_test VALUES (4)", true)
	if err != nil {
		t.Fatalf("confirmed insert: %v", err)
	}
	if written.RowCount != 1 || len(written.Columns) != 0 {
		t.Fatalf("confirmed insert result = %+v, want one affected row", written)
	}
	verify, err := svc.Query(ctx, "live-db", "SELECT count(*) FROM q_test WHERE id = 4")
	if err != nil {
		t.Fatalf("verify committed insert: %v", err)
	}
	if verify.RowCount != 1 || fmt.Sprint(verify.Rows[0][0]) != "1" {
		t.Fatalf("committed insert verification = %+v", verify)
	}
}

// TestQueryRefusesParameterPlaceholders is the w34-routine/554 regression: a
// statement copied out of application code with its $n placeholders is the
// caller's to fix, so every surface refuses it as a bad request that counts
// them, instead of answering "internal error": REST and GraphQL in bex's words,
// MCP in Render's, which quote pgx (w3-routine/297). A $1 that is not a
// parameter still runs.
func TestQueryRefusesParameterPlaceholders(t *testing.T) {
	uri := testDBURI(t)
	ctx := context.Background()
	execAs(t, uri, `DROP TABLE IF EXISTS q_placeholder`, `CREATE TABLE q_placeholder(id int, note text)`)
	t.Cleanup(func() { execAs(t, uri, `DROP TABLE IF EXISTS q_placeholder`) })

	svc, _ := newService()
	seedDatabaseAt(t, svc, "placeholder-db", uri)

	one := consoleAndMCP("bad request: the SQL has 1 parameter placeholder ($1) and this call sends no values; write the value into the SQL",
		"Error executing query: expected 1 arguments, got 0")
	two := consoleAndMCP("bad request: the SQL has 2 parameter placeholders ($1 to $2) and this call sends no values; write the values into the SQL",
		"Error executing query: expected 2 arguments, got 0")
	for _, tc := range []struct {
		name, sql string
		writes    bool
		want      queryRefusals
	}{
		{name: "one", sql: "select $1::int", want: one},
		{name: "one untyped", sql: "select $1", want: one},
		{name: "one used twice", sql: "select 1 where 1 = $1 or 2 = $1", want: one},
		{name: "two", sql: "select 1 where 1 = $1 and 2 = $2", want: two},
		{name: "confirmed write with one", sql: "insert into q_placeholder(id) values ($1)", writes: true, want: one},
		{name: "confirmed write with two", sql: "insert into q_placeholder values ($1, $2)", writes: true, want: two},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := refuseQuery(t, svc, "placeholder-db", tc.sql, tc.writes); got != tc.want {
				t.Errorf("refusals\n got %+v\nwant %+v", got, tc.want)
			}
		})
	}

	// Only PostgreSQL knows which $1 is a parameter: one inside a literal runs.
	written, err := svc.ExecuteQuery(ctx, "placeholder-db", "insert into q_placeholder values (1, 'costs $1')", true)
	if err != nil || written.RowCount != 1 {
		t.Fatalf("write of a literal $1 = %+v, %v, want one affected row", written, err)
	}
	// The refused writes left nothing behind.
	rows, err := svc.Query(ctx, "placeholder-db", "select note, '$1' from q_placeholder")
	if err != nil || rows.RowCount != 1 || rows.Rows[0][0] != "costs $1" || rows.Rows[0][1] != "$1" {
		t.Fatalf("rows after the writes = %+v, %v, want only the literal", rows, err)
	}
}

// TestQueryMistakesAnswerInPostgresWords is the w3-routine/293 regression: a
// mistake in the caller's SQL answers PostgreSQL's own sentence for every error
// class, on every surface, where most classes answered a bare SQLSTATE. What
// PostgreSQL puts in DETAIL, the values a row holds, is in no answer and the
// sentence is in no log line. The role is an ordinary owner, as a customer's
// default user is.
func TestQueryMistakesAnswerInPostgresWords(t *testing.T) {
	adminURI := testDBURI(t)
	const (
		role = "w3_293_app"
		// onlyInDetail is stored in every row below. No statement writes it
		// out and no message quotes it, so an answer that holds it took it
		// from DETAIL.
		onlyInDetail = "ONLYINDETAIL"
	)
	drop := []string{"DROP SCHEMA IF EXISTS " + role + " CASCADE", "DROP ROLE IF EXISTS " + role}
	execAs(t, adminURI, append(drop,
		"CREATE ROLE "+role+" LOGIN PASSWORD 'pw'",
		"CREATE SCHEMA "+role+" AUTHORIZATION "+role)...)
	t.Cleanup(func() { execAs(t, adminURI, drop...) })
	parsed, err := url.Parse(adminURI)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword(role, "pw")
	uri := parsed.String()
	// The role's own schema comes first in its search_path.
	execAs(t, uri,
		`CREATE TABLE customers(id text PRIMARY KEY, name text NOT NULL, age int CHECK (age > 0), seat int UNIQUE DEFERRABLE INITIALLY DEFERRED)`,
		`CREATE TABLE orders(id int, customer text REFERENCES customers)`,
		`INSERT INTO customers VALUES ('`+onlyInDetail+`', 'Ada', 36, 1)`,
		`INSERT INTO orders VALUES (1, '`+onlyInDetail+`')`)

	svc, _ := newService()
	seedDatabaseAt(t, svc, "mistake-db", uri)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	const (
		executing = "Error executing query: ERROR: "
		reading   = "Error reading query results: iterate rows: ERROR: "
	)
	for _, tc := range []struct {
		code, sql string
		writes    bool
		message   string // PostgreSQL's sentence
		position  int
		stage     string // Render's words for where it failed
		command   string // the write MCP, which has no write mode, refuses instead
	}{
		{code: "42601", sql: "selec 1", message: `syntax error at or near "selec"`, position: 1, stage: executing},
		{code: "42803", sql: "select customer, count(*) from orders", stage: executing, position: 8,
			message: `column "orders.customer" must appear in the GROUP BY clause or be used in an aggregate function`},
		{code: "42702", sql: "select id from orders join customers on customers.id = customer", stage: executing, position: 8,
			message: `column reference "id" is ambiguous`},
		{code: "42P07", sql: "create table orders(a int)", writes: true, message: `relation "orders" already exists`, command: "CREATE TABLE"},
		{code: "42501", sql: "select * from pg_authid", message: "permission denied for table pg_authid", stage: reading},
		{code: "22012", sql: "select 1/0", message: "division by zero", stage: reading},
		{code: "22P02", sql: "select 'abc'::int", message: `invalid input syntax for type integer: "abc"`, position: 8, stage: executing},
		// A cast over a column quotes the value, which this caller can select.
		{code: "22P02", sql: "select name::int from customers", message: `invalid input syntax for type integer: "Ada"`, stage: reading},
		{code: "25001", sql: "vacuum orders", message: "VACUUM cannot run inside a transaction block", stage: reading},
		{code: "P0001", sql: "do $$ begin raise exception 'no seat' using detail = (select min(id) from customers), hint = (select min(id) from customers); end $$",
			message: "no seat", stage: reading},
		{code: "23505", sql: "insert into customers select id, name from customers", writes: true, command: "INSERT",
			message: `duplicate key value violates unique constraint "customers_pkey"`},
		{code: "23505", sql: "insert into customers select 'new', name, age, seat from customers", writes: true, command: "INSERT", // at COMMIT
			message: `duplicate key value violates unique constraint "customers_seat_key"`},
		{code: "23503", sql: "delete from customers", writes: true, command: "DELETE",
			message: `update or delete on table "customers" violates foreign key constraint "orders_customer_fkey" on table "orders"`},
		{code: "23502", sql: "update customers set name = null", writes: true, command: "UPDATE",
			message: `null value in column "name" of relation "customers" violates not-null constraint`},
		{code: "23514", sql: "update customers set age = 0", writes: true, command: "UPDATE",
			message: `new row for relation "customers" violates check constraint "customers_age_check"`},
	} {
		t.Run(tc.code+" "+tc.sql, func(t *testing.T) {
			console := "bad request: " + tc.message
			if tc.position > 0 {
				console += fmt.Sprintf(" (at character %d)", tc.position)
			}
			want := consoleAndMCP(console, tc.stage+tc.message+" (SQLSTATE "+tc.code+")")
			if tc.command != "" {
				want.mcp = reading + "cannot execute " + tc.command + " in a read-only transaction (SQLSTATE 25006)"
			}
			got := refuseQuery(t, svc, "mistake-db", tc.sql, tc.writes)
			if got != want {
				t.Errorf("refusals\n got %+v\nwant %+v", got, want)
			}
			if strings.Contains(fmt.Sprint(got), onlyInDetail) {
				t.Errorf("an answer holds what only DETAIL has: %+v", got)
			}
			if strings.Contains(logged.String(), tc.message) {
				t.Errorf("the message reached a log line: %s", logged.String())
			}
		})
	}

	// The Insights run bex's own SQL through the same path, and keep the code.
	if _, err := svc.runInsightAt(t.Context(), storedDatabase(t, svc.Client, "mistake-db"), uri, "SELECT 1/0", false); err == nil || err.Error() != "bad request (SQLSTATE 22012)" {
		t.Errorf("an Insights statement => %v, want the SQLSTATE alone", err)
	}
}

// TestRefusedStatementsChangeNothing holds the read path's two rails on a real
// PostgreSQL, whatever words refuse a statement: a write and a second statement
// never run. REST and GraphQL answer bex's sentence and MCP Render's words
// (w3-routine/297), which are what Render's own tool (render-mcp-server at
// 45c981a) answered to the same SQL. After each refusal the database holds
// exactly what it held before.
func TestRefusedStatementsChangeNothing(t *testing.T) {
	uri := testDBURI(t)
	drop := []string{"DROP TABLE IF EXISTS q_refused, q_refused_new", "DROP SEQUENCE IF EXISTS q_refused_seq"}
	execAs(t, uri, append(drop,
		"CREATE TABLE q_refused(id int, customer text)",
		"INSERT INTO q_refused VALUES (1, 'Ada'), (2, 'Grace')",
		"CREATE SEQUENCE q_refused_seq")...)
	t.Cleanup(func() { execAs(t, uri, drop...) })
	conn, err := pgx.Connect(t.Context(), uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	contents := func() (state string) {
		t.Helper()
		if err := conn.QueryRow(t.Context(), `SELECT concat_ws(' ',
			(SELECT string_agg(q::text, '' ORDER BY id) FROM q_refused q),
			(SELECT string_agg(relname, ',' ORDER BY relname) FROM pg_class WHERE relname LIKE 'q\_refused%'),
			(SELECT is_called FROM q_refused_seq))`).Scan(&state); err != nil {
			t.Fatalf("read the database: %v", err)
		}
		return state
	}
	before := contents()
	if want := "(1,Ada)(2,Grace) q_refused,q_refused_seq f"; before != want {
		t.Fatalf("the database starts as %q, want %q", before, want)
	}

	svc, _ := newService()
	seedDatabaseAt(t, svc, "refused-db", uri)
	write := func(command string) queryRefusals {
		return consoleAndMCP("bad request: read-only transaction; write and DDL statements are not permitted",
			"Error reading query results: iterate rows: ERROR: cannot execute "+command+" in a read-only transaction (SQLSTATE 25006)")
	}
	several := consoleAndMCP("bad request: only one statement per query",
		"Error executing query: ERROR: cannot insert multiple commands into a prepared statement (SQLSTATE 42601)")
	for _, tc := range []struct {
		sql    string
		writes bool // the console's confirmed write mode, which MCP lacks
		want   queryRefusals
	}{
		{sql: "INSERT INTO q_refused VALUES (9)", want: write("INSERT")},
		{sql: "UPDATE q_refused SET id = 9", want: write("UPDATE")},
		{sql: "DELETE FROM q_refused", want: write("DELETE")},
		{sql: "WITH gone AS (DELETE FROM q_refused RETURNING id) SELECT * FROM gone", want: write("SELECT")},
		{sql: "EXPLAIN ANALYZE DELETE FROM q_refused", want: write("DELETE")},
		{sql: "TRUNCATE q_refused", want: write("TRUNCATE TABLE")},
		{sql: "CREATE TABLE q_refused_new(id int)", want: write("CREATE TABLE")},
		{sql: "DROP TABLE q_refused", want: write("DROP TABLE")},
		// A sequence keeps its step when the transaction rolls back.
		{sql: "SELECT nextval('q_refused_seq')", want: write("nextval()")},
		{sql: "SELECT 1; SELECT 2", want: several},
		{sql: "SELECT 1; INSERT INTO q_refused VALUES (9)", want: several},
		{sql: "SET transaction_read_only = off; INSERT INTO q_refused VALUES (9)", want: several},
		{sql: "COMMIT; DELETE FROM q_refused", want: several},
		{sql: "DELETE FROM q_refused; COMMIT", writes: true, want: several},
	} {
		t.Run(tc.sql, func(t *testing.T) {
			// Deferred, so it also reads the database when a statement was
			// not refused and refuseQuery ends the test.
			defer func() {
				if after := contents(); after != before {
					t.Errorf("the statement left the database as %q, want %q", after, before)
				}
			}()
			if got := refuseQuery(t, svc, "refused-db", tc.sql, tc.writes); got != tc.want {
				t.Errorf("refusals\n got %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// TestRefusedConnectionNamesItsCause is the w34-routine/614 regression: a
// database that is up but refuses the connection for a cause its owner can
// clear answers that cause on every surface, in fixed words, instead of
// "internal error". Each case holds one session of the role the Service dials
// as, which proves the credential, and then changes the role.
func TestRefusedConnectionNamesItsCause(t *testing.T) {
	adminURI := testDBURI(t)
	ctx := context.Background()
	const (
		role       = "w34_614_app"
		noFree     = "the database has no free connection: all of its connection slots are in use; close some and try again"
		credential = "the stored credential no longer signs in to the database: its password or login was changed outside bex; change it back or create a new default credential"
	)
	for _, tc := range []struct{ name, id, alter, want string }{
		{"no free connection", "full-db", "CONNECTION LIMIT 1", noFree},
		{"password changed", "changed-db", "PASSWORD 'changed'", credential},
		{"login turned off", "nologin-db", "NOLOGIN", credential},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execAs(t, adminURI, "DROP ROLE IF EXISTS "+role, "CREATE ROLE "+role+" LOGIN PASSWORD 'pw'")
			t.Cleanup(func() { execAs(t, adminURI, "DROP ROLE IF EXISTS "+role) })
			parsed, err := url.Parse(adminURI)
			if err != nil {
				t.Fatal(err)
			}
			parsed.User = url.UserPassword(role, "pw")
			held, err := pgx.Connect(ctx, parsed.String())
			if err != nil {
				t.Fatalf("the credential must sign in before the change: %v", err)
			}
			t.Cleanup(func() { _ = held.Close(ctx) })
			execAs(t, adminURI, "ALTER ROLE "+role+" "+tc.alter)

			svc, _ := newService()
			seedDatabaseAt(t, svc, tc.id, parsed.String())

			cs, closeMCP := pgMCPSession(t, svc)
			defer closeMCP()
			for _, tool := range []string{
				"query_render_postgres", "list_postgres_processes", "list_postgres_top_queries",
				"get_postgres_sizes", "list_postgres_table_scans", "list_postgres_parameter_overrides",
			} {
				args := map[string]any{"postgresId": tc.id}
				if tool == "query_render_postgres" {
					args["sql"] = "SELECT 1"
				}
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil {
					t.Fatalf("%s: %v", tool, err)
				}
				if text, ok := res.Content[0].(*mcp.TextContent); !res.IsError || !ok || text.Text != tc.want {
					t.Errorf("%s = isError %v %+v, want %q", tool, res.IsError, res.Content[0], tc.want)
				}
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			for _, req := range []*http.Request{
				httptest.NewRequest(http.MethodPost, "/v1/postgres/"+tc.id+"/query", strings.NewReader(`{"sql":"SELECT 1"}`)),
				httptest.NewRequest(http.MethodGet, "/v1/postgres/"+tc.id+"/processes", nil),
				httptest.NewRequest(http.MethodGet, "/v1/postgres/"+tc.id+"/top-queries", nil),
			} {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				var body struct{ ID, Message string }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode %s: %v", rec.Body, err)
				}
				if rec.Code != http.StatusServiceUnavailable || body.ID != "unavailable" || body.Message != tc.want {
					t.Errorf("%s %s => %d %s\nwant 503 %q", req.Method, req.URL.Path, rec.Code, rec.Body, tc.want)
				}
			}

			schema, err := pgGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			for _, request := range []string{
				`mutation { executeDatabaseQuery(id: "` + tc.id + `", sql: "SELECT 1") { rowCount } }`,
				`{ databaseProcesses(id: "` + tc.id + `") { pid } }`,
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: request})
				if len(res.Errors) != 1 || res.Errors[0].Message != tc.want {
					t.Errorf("GraphQL %s errors = %v, want %q", request, res.Errors, tc.want)
				}
			}

			// Nothing was learned about the database, so the next Top queries
			// read asks again which statements are Insights' own.
			if _, cached := insightQueryIDCache.Load("/default/" + tc.id); cached {
				t.Error("a refused connection cached an empty set of Insights query ids")
			}
		})
	}
}

// w4/177: a suspended database refuses SQL with the lifecycle reason (503
// unavailable), not a redacted dial failure, on every entry point and in both
// modes — after authorization, before any credential is read or SQL runs.
func TestExecuteQueryOnSuspendedDatabaseIsUnavailable(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "sleepy-db", "postgres://resolved/uri")
	ctx := context.Background()
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "sleepy-db"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Suspended = true
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
		t.Fatal("SQL ran against a suspended database")
		return QueryResult{}, nil
	}

	for _, writable := range []bool{false, true} {
		if _, err := svc.ExecuteQuery(ctx, "sleepy-db", "SELECT 29 AS marker", writable); !errors.Is(err, core.ErrUnavailable) || !strings.Contains(err.Error(), "database is suspended") {
			t.Fatalf("ExecuteQuery(allowWrites=%v) = %v, want unavailable: database is suspended", writable, err)
		}
	}
	if _, err := svc.Query(ctx, "sleepy-db", "SELECT 29 AS marker"); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("Query (MCP query_render_postgres) = %v, want unavailable", err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/sleepy-db/query", strings.NewReader(`{"sql":"SELECT 29 AS marker"}`)).WithContext(ctx))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "database is suspended") || !strings.Contains(rec.Body.String(), `"id":"unavailable"`) {
		t.Fatalf("REST suspended query => %d %s", rec.Code, rec.Body)
	}
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `mutation { executeDatabaseQuery(id:"sleepy-db", sql:"SELECT 29 AS marker", allowWrites:true) { rowCount } }`})
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, "database is suspended") {
		t.Fatalf("GraphQL suspended query errors = %v", res.Errors)
	}

	// Authorization still answers first: a denied caller learns nothing about
	// the lifecycle state.
	svc.Authz = &queryAuthzChecker{allow: false}
	idCtx := core.WithIdentity(ctx, core.Identity{Subject: "user-1", Method: "session"})
	if _, err := svc.ExecuteQuery(idCtx, "sleepy-db", "SELECT 1", false); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied suspended query = %v, want ErrForbidden", err)
	}
}

// w3/060: a database being recovered, created, upgraded or restarted refuses SQL and
// insight reads with its lifecycle reason (503 unavailable) on every entry
// point, as the dashboard console does (w4/177), instead of a redacted 500
// "internal error" from a dial that cannot succeed.
func TestExecuteQueryOnANotReadyDatabaseIsUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name        string
		phase       appv1alpha1.DatabasePhase
		provisioned bool
		recovery    bool
		suspended   bool
		condReason  string
		annotations map[string]string
		reason      string
	}{
		{name: "creating", phase: appv1alpha1.DBPhaseProvisioning, reason: "database is still being created"},
		// w6/m731: a recovery restoring its backup.
		{name: "recovering", recovery: true, reason: "database is still being recovered"},
		{name: "restarting", phase: appv1alpha1.DBPhaseProvisioning, provisioned: true, reason: "database is restarting"},
		{name: "upgrading", phase: appv1alpha1.DBPhaseUpgrading, provisioned: true, reason: "database is upgrading"},
		// w6/m731: a recovery whose restore failed never serves: its SQL
		// refusal must name the failure, not fall through to a dial 500.
		{name: "recovery_failed", phase: appv1alpha1.DBPhaseFailed, recovery: true, condReason: appv1alpha1.ReasonRecoveryFailed, reason: "database recovery failed"},
		// w36/m840: a legacy suspended recovery_failed DB still reports the
		// failed recovery, not "database is suspended; resume it".
		{name: "recovery_failed_suspended", phase: appv1alpha1.DBPhaseFailed, recovery: true, suspended: true, condReason: appv1alpha1.ReasonRecoveryFailed, reason: "database recovery failed"},
		// w36/m840: a never-provisioned DBPhaseFailed DB never had a running
		// instance and must return 503 unavailable instead of falling through.
		{name: "never_provisioned_failed", phase: appv1alpha1.DBPhaseFailed, condReason: appv1alpha1.ReasonClusterFailed, reason: "database failed to provision"},
		// w6/m730 t005: a running database the operator found full that is
		// down serves unavailable with the storage-full reason; its SQL
		// refusal must name storage, not a restart that never completes.
		{name: "storage_full_down", phase: appv1alpha1.DBPhaseProvisioning, provisioned: true, annotations: map[string]string{
			appv1alpha1.AnnotationStorageFullSince: "2026-12-01T15:10:30Z",
			appv1alpha1.AnnotationStorageFullGB:    "1",
		}, reason: "database ran out of storage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService()
			seedDatabaseAt(t, svc, "busy-db", "postgres://resolved/uri")
			ctx := context.Background()
			var db appv1alpha1.Database
			if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "busy-db"}, &db); err != nil {
				t.Fatal(err)
			}
			db.Status.Phase, db.Status.Provisioned = tc.phase, tc.provisioned
			db.Spec.Suspended = tc.suspended
			if tc.recovery {
				db.Spec.Recovery = &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"}
			}
			if tc.condReason != "" {
				db.Status.Conditions = []metav1.Condition{{
					Type:   appv1alpha1.ConditionReady,
					Status: metav1.ConditionFalse,
					Reason: tc.condReason,
				}}
			}
			if tc.annotations != nil {
				if db.Annotations == nil {
					db.Annotations = map[string]string{}
				}
				for k, v := range tc.annotations {
					db.Annotations[k] = v
				}
			}
			if err := svc.Client.Update(ctx, &db); err != nil {
				t.Fatal(err)
			}
			svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
				t.Fatalf("SQL ran against a %s database", tc.name)
				return QueryResult{}, nil
			}

			if _, err := svc.ExecuteQuery(ctx, "busy-db", "SELECT 1", false); !errors.Is(err, core.ErrUnavailable) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("ExecuteQuery = %v, want unavailable: %s", err, tc.reason)
			}
			if _, err := svc.Query(ctx, "busy-db", "SELECT 1"); !errors.Is(err, core.ErrUnavailable) {
				t.Fatalf("Query (MCP query_render_postgres) = %v, want unavailable", err)
			}
			if _, err := svc.TopQueries(ctx, "busy-db"); !errors.Is(err, core.ErrUnavailable) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("TopQueries = %v, want unavailable: %s", err, tc.reason)
			}
			if _, err := svc.DatabaseExtensions(ctx, "busy-db"); !errors.Is(err, core.ErrUnavailable) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("DatabaseExtensions = %v, want unavailable: %s", err, tc.reason)
			}

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/postgres/busy-db/query", strings.NewReader(`{"sql":"SELECT 1"}`)).WithContext(ctx))
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), tc.reason) {
				t.Fatalf("REST query => %d %s, want 503 naming %q", rec.Code, rec.Body, tc.reason)
			}
			schema, err := pgGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `mutation { executeDatabaseQuery(id:"busy-db", sql:"SELECT 1") { rowCount } }`})
			if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, tc.reason) {
				t.Fatalf("GraphQL query errors = %v, want %q", res.Errors, tc.reason)
			}
		})
	}

	// Positive control (w36/m840): an already-provisioned database in
	// DBPhaseFailed due to a secondary failure (e.g. scheduled backup failed)
	// remains queryable so callers can inspect or fix the live primary.
	t.Run("provisioned_secondary_failure_remains_queryable", func(t *testing.T) {
		svc, _ := newService()
		seedDatabaseAt(t, svc, "degraded-db", "postgres://resolved/uri")
		ctx := context.Background()
		var db appv1alpha1.Database
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "degraded-db"}, &db); err != nil {
			t.Fatal(err)
		}
		db.Status.Phase = appv1alpha1.DBPhaseFailed
		db.Status.Provisioned = true
		db.Status.Conditions = []metav1.Condition{{
			Type:   appv1alpha1.ConditionReady,
			Status: metav1.ConditionFalse,
			Reason: appv1alpha1.ReasonScheduledBackupFailed,
		}}
		if err := svc.Client.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, _ bool) (QueryResult, error) {
			return QueryResult{Columns: []string{"ok"}, Rows: [][]any{{1}}, RowCount: 1}, nil
		}
		if _, err := svc.ExecuteQuery(ctx, "degraded-db", "SELECT 1", false); err != nil {
			t.Fatalf("provisioned DB with secondary failure should remain queryable, got %v", err)
		}
	})
}

// w34-routine/098: postgres_credentials:read allows read-only SQL console
// queries (allowWrites:false) but must be refused api_key_permission_denied
// (requiring postgres.manage) on allowWrites:true — even for an unknown DB ID.
func TestExecuteQueryWriteRequiresPostgresManageKeyGrant(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "dpg-rw-gate")
	executed := 0
	svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, _ bool) (QueryResult, error) {
		executed++
		return QueryResult{Columns: []string{"ok"}, Rows: [][]any{{1}}, RowCount: 1}, nil
	}
	svc.KeyGrants = coretest.KeyGrants{
		"key-cred-ro":   core.KeyGrantFromEntries([]string{"postgres_credentials:read"}),
		"key-cred-pg":   core.KeyGrantFromEntries([]string{"postgres_credentials:read", "postgres:read_write"}),
		"key-all-grant": core.AllKeyGrant(),
	}
	keyCtx := func(id string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}

	// Read-only query succeeds on postgres_credentials:read.
	if _, err := svc.ExecuteQuery(keyCtx("key-cred-ro"), "dpg-rw-gate", "SELECT 1", false); err != nil {
		t.Fatalf("allowWrites=false on postgres_credentials:read: %v", err)
	}
	if executed != 1 {
		t.Fatalf("executed = %d, want 1", executed)
	}

	// allowWrites=true fails with api_key_permission_denied (postgres.manage) on
	// both existing and unknown DB IDs without invoking the query executor.
	for _, dbID := range []string{"dpg-rw-gate", "dpg-does-not-exist"} {
		_, err := svc.ExecuteQuery(keyCtx("key-cred-ro"), dbID, "CREATE TABLE x (id int)", true)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("allowWrites=true (%s) on postgres_credentials:read = %v, want %s", dbID, err, core.KeyPermissionDeniedCode)
		}
		if req, _ := coded.Params["required"].([]string); len(req) != 1 || req[0] != string(core.KeyPostgresManage) {
			t.Errorf("allowWrites=true (%s) required = %v, want [%s]", dbID, coded.Params["required"], core.KeyPostgresManage)
		}
	}
	if executed != 1 {
		t.Fatalf("refused allowWrites=true executed SQL (%d calls)", executed)
	}

	// Key holding postgres_credentials:read + postgres:read_write (and All key) succeeds.
	for _, id := range []string{"key-cred-pg", "key-all-grant"} {
		if _, err := svc.ExecuteQuery(keyCtx(id), "dpg-rw-gate", "CREATE TABLE x (id int)", true); err != nil {
			t.Fatalf("allowWrites=true on %s: %v", id, err)
		}
	}
	if executed != 3 {
		t.Fatalf("executed = %d, want 3", executed)
	}
}

// TestReplicaQueryDialsTheReplica pins the replica-id agreement for the SQL
// query verbs, as TestReplicaInsightsDialTheReplica does for the insights: a
// read replica's id (<primary>-ro-<key>) is its own Postgres row — its
// connection info and insights answer for it — so a read-only Query (the MCP
// tool) and a read-only ExecuteQuery (the console) must dial the replica
// instance itself, never 404 and never the primary's rows under the
// replica's name. A writable ExecuteQuery is a primary-only mutation and
// refuses a replica id with POSTGRES_REPLICA_PRIMARY_ONLY, as the other
// primary-only verbs do. An unknown replica 404s before any dial; a declared
// but unprovisioned replica answers unavailable.
func TestReplicaQueryDialsTheReplica(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	ctx := ctxAs("user-a")
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: primaryID + "-app", Namespace: "default"},
		Data: map[string][]byte{
			"username": []byte("orders_user"),
			"password": []byte("s3cretpw"),
			"dbname":   []byte("orders_db"),
			"uri":      []byte("postgresql://orders_user:s3cretpw@" + primaryID + "-rw.default:5432/orders_db"),
		},
	}
	if err := svc.Client.Create(ctx, sec); err != nil {
		t.Fatalf("seed secret: %v", err)
	}
	var dialed []string
	svc.queryExecutor = func(_ context.Context, uri, _ string, _ queryLimits, _ bool) (QueryResult, error) {
		dialed = append(dialed, uri)
		return QueryResult{}, nil
	}
	replicaHost := primaryID + "-ro-east.default.svc"
	reads := []struct {
		name string
		run  func() error
	}{
		{"Query", func() error { _, err := svc.Query(ctx, eastID, "SELECT 1"); return err }},
		{"ExecuteQuery read-only", func() error { _, err := svc.ExecuteQuery(ctx, eastID, "SELECT 1", false); return err }},
	}
	for _, read := range reads {
		dialed = nil
		if err := read.run(); err != nil {
			t.Errorf("%s on a replica id => %v, want the replica dialed", read.name, err)
			continue
		}
		if len(dialed) != 1 {
			t.Errorf("%s on a replica id dialed %d URIs, want 1", read.name, len(dialed))
			continue
		}
		u, err := url.Parse(dialed[0])
		if err != nil || u.Host != replicaHost+":5432" {
			t.Errorf("%s dialed %q, want host %s", read.name, dialed[0], replicaHost)
		}
	}
	// The primary still dials itself.
	dialed = nil
	if _, err := svc.Query(ctx, primaryID, "SELECT 1"); err != nil {
		t.Fatalf("Query on the primary => %v", err)
	}
	if len(dialed) != 1 || strings.Contains(dialed[0], "-ro-") {
		t.Errorf("Query on the primary dialed %v, want its own URI", dialed)
	}
	// A writable console query is primary-only: named refusal, no dial.
	dialed = nil
	_, err := svc.ExecuteQuery(ctx, eastID, "DELETE FROM t", true)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != PostgresReplicaPrimaryOnlyCode {
		t.Errorf("ExecuteQuery allowWrites on a replica id => %v, want %s", err, PostgresReplicaPrimaryOnlyCode)
	}
	if len(dialed) != 0 {
		t.Errorf("ExecuteQuery allowWrites on a replica id dialed %v, want nothing", dialed)
	}
	// An unknown replica 404s before any dial.
	dialed = nil
	if _, err := svc.Query(ctx, core.ReadReplicaID(primaryID, "nope"), "SELECT 1"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Query on an unknown replica => %v, want ErrNotFound", err)
	}
	if len(dialed) != 0 {
		t.Errorf("Query on an unknown replica dialed %v, want nothing", dialed)
	}
	// A declared replica with no InternalHost yet is unavailable, never the
	// primary dialed under its name.
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: primaryID}, &db); err != nil {
		t.Fatalf("get primary: %v", err)
	}
	for i := range db.Status.ReadReplicaStatuses {
		if db.Status.ReadReplicaStatuses[i].Name == "east" {
			db.Status.ReadReplicaStatuses[i].InternalHost = ""
		}
	}
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatalf("blank east InternalHost: %v", err)
	}
	dialed = nil
	if _, err := svc.Query(ctx, eastID, "SELECT 1"); !errors.Is(err, core.ErrUnavailable) {
		t.Errorf("Query on an unprovisioned replica => %v, want ErrUnavailable", err)
	}
	if len(dialed) != 0 {
		t.Errorf("Query on an unprovisioned replica dialed %v, want nothing", dialed)
	}
}
