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

// query.go is the shared SQL execution path behind Render-compatible MCP reads
// and the dashboard SQL console. The safety rails are enforced by the database
// session, not by parsing the caller's SQL: every statement has a server-side
// timeout and bounded result set (the console's row and byte caps; for MCP,
// Render's 5 MB of encoded JSON, query_render.go). MCP and ordinary dashboard
// reads additionally run inside an explicit read-only transaction; the
// dashboard can explicitly opt into a write transaction after its
// confirmation step. A mistake in the caller's SQL answers PostgreSQL's own
// message for every error class, never its DETAIL, which is where stored
// values are (w3-routine/293). SQL text, that message and result values never
// reach logs or audit events (the env-var-values rule; w4/071).
package postgres

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Shared query safety rails. A statement that runs longer than the timeout is
// cancelled server-side; a result set larger than the row cap is truncated and
// flagged rather than streamed unbounded into an agent or browser.
const (
	queryStatementTimeout = 10 * time.Second
	// queryNetworkSlack is what a dial and its round trips may take beyond the
	// statement itself, and what saying goodbye to the server may take.
	queryNetworkSlack     = 5 * time.Second
	queryRowCap           = 500
	queryColumnCap        = 256
	queryColumnNameCap    = 64 << 10
	queryCellByteCap      = 256 << 10
	queryRowByteCap       = 1 << 20
	queryRawResultByteCap = 4 << 20
	queryJSONResultCap    = 8 << 20

	// The frontend checks this limit before allocating a PostgreSQL protocol
	// message body. It is the first line of defense against one giant DataRow;
	// the tighter decoded cell/row/result budgets below then bound retained data.
	queryWireMessageBodyCap = queryRowByteCap + queryWireMessageSlack
	// queryWireMessageSlack is what a protocol message may carry beyond its
	// row's data: the field lengths and the message header.
	queryWireMessageSlack = 64 << 10
)

// The fixed sentences the query path answers for its own rails; a mistake
// PostgreSQL found in the caller's SQL is answered in its words instead
// (statementError). MCP answers a write and several statements in Render's
// words, which quote PostgreSQL's too (w3-routine/297). None of these embed the
// SQL or a row value. The caller-fault ones wrap core.ErrBadRequest so they
// flow through the shared WriteErr mapping as 400 on any surface, like every
// other feature's verbs; the two internal-fault classes stay unclassified
// (500).
var (
	errQueryReadOnly       = fmt.Errorf("%w: read-only transaction; write and DDL statements are not permitted", core.ErrBadRequest)
	errQueryTimeout        = fmt.Errorf("%w: query exceeded the statement timeout", core.ErrBadRequest)
	errQueryMultiStatement = fmt.Errorf("%w: only one statement per query", core.ErrBadRequest)
	errQueryResultTooLarge = fmt.Errorf("%w: query result exceeds the size limit", core.ErrBadRequest)
	errQueryConnClose      = core.Err("could not connect to the database")
	errQueryFailed         = core.Err("query failed")
)

// QueryResult is the columns/rows shape the SQL console serializes, and the
// rows query_render_postgres renders. Rows carry pgx's decoded Go values,
// encoded once by encoding/json on REST and GraphQL, and as Render's row
// objects on MCP (query_render.go); Truncated signals a cap was hit and more
// rows exist.
type QueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	RowCount  int      `json:"rowCount"`
	Truncated bool     `json:"truncated"`
}

// queryLimits parameterizes the rails so tests can exercise the timeout and cap
// quickly; Query and ExecuteQuery use the package defaults above.
type queryLimits struct {
	statementTimeout time.Duration
	rowCap           int
	// renderJSONBytes > 0 selects query_render_postgres' Render limits
	// (w4/m378) in place of the console's: no row cap and no per-cell, per-row
	// or raw-total refusal. Reading stops, and the result is marked truncated,
	// before the rows' Render JSON (renderQueryRows) would pass this many
	// bytes, or at a DataRow larger than the wire cap sized to it, which no
	// budget could hold. The column cap, statement timeout and read-only
	// envelope stay.
	renderJSONBytes int
	// serverSettings dials without the session startup rails, for the one
	// fixed pg_settings read: pinned as client parameters they are what that
	// session's pg_settings reports (statement_timeout 10000 ms, source
	// client), masking the server's own values (w4/185). BEGIN READ ONLY and
	// the request deadline still bound it.
	serverSettings bool
	// callerSQL marks a statement the caller wrote, whose mistakes are
	// answered in PostgreSQL's words (statementError). The Insights'
	// statements are bex's own and leave it unset.
	callerSQL bool
}

type queryExecutor func(context.Context, string, string, queryLimits, bool) (QueryResult, error)

// SetQueryExecutorForTest replaces the SQL transport seam for cross-package
// tests (such as internal/api conformance checks) that exercise Insights
// without dialing a live Postgres server.
func (s *Service) SetQueryExecutorForTest(fn func(ctx context.Context, uri, sql string, readOnly bool) (QueryResult, error)) {
	if fn == nil {
		s.queryExecutor = nil
		return
	}
	s.queryExecutor = func(ctx context.Context, uri, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
		return fn(ctx, uri, sql, readOnly)
	}
}

// Query runs a single read-only SQL statement against a managed database and
// returns its columns and rows, under Render's limits (query_render_postgres,
// its one caller). It connects over CNPG's internal URI (bex-api runs
// in-cluster next to the databases) inside a hard read-only envelope; writes, DDL,
// multi-statement escapes and over-long queries are rejected by Postgres itself.
// The IP allowlists of the database, its environment and its workspace still
// apply, as they do to Render's server, which queries over the external URL:
// they are read right after the database, as Render's server reads its list
// before the connection info (w37/m944).
func (s *Service) Query(ctx context.Context, dbID, sql string) (QueryResult, error) {
	// A read replica id resolves to its primary for authorization, as the
	// insights do, and the query dials the replica itself (never the
	// primary's rows under the replica's name).
	target, err := s.resolveLiveTarget(ctx, core.RelCanViewSensitive, dbID)
	if err != nil {
		return QueryResult{}, err // core.ErrNotFound for an unknown/unprovisioned db
	}
	db := target.db
	if err := s.mcpAllowlistError(db); err != nil {
		return QueryResult{}, err
	}
	return s.executeAuthorizedQuery(ctx, db, target.replica, sql, true, renderQueryLimits)
}

// ExecuteQuery powers the dashboard/REST SQL console. Reads use the exact
// can_view_sensitive + read-only contract as Query (and therefore the MCP tool).
// allowWrites is an explicit opt-in used only after the dashboard confirmation;
// it runs one read-write transaction and requires BOTH developer-level
// can_create AND can_view_sensitive: a writable statement can still return
// rows (SELECT in a read-write transaction, DML ... RETURNING), so the write
// capability alone must never unlock the sensitive-read half (codex round 18).
// On a scoped third-party OAuth token this composes to bex.write AND
// bex.sensitive; a token holding only one is refused. Both modes share the
// same timeout, row cap, secret resolution, and error map.
func (s *Service) ExecuteQuery(ctx context.Context, dbID, sql string, allowWrites bool) (QueryResult, error) {
	if allowWrites {
		// The route-level gate maps /query and executeDatabaseQuery to
		// KeyPostgresCredentials so read-only queries work with
		// postgres_credentials:read. Writable transactions additionally need
		// postgres.manage, checked before database lookup so a read-only key
		// cannot probe database existence (w34-routine/098).
		if err := s.RequireKeyGrant(ctx, core.KeyPostgresManage); err != nil {
			return QueryResult{}, err
		}
	}
	relation := core.RelCanViewSensitive
	authCtx := ctx
	if allowWrites {
		relation = core.RelCanCreate
		authCtx = core.WithDeferredAllowedWriteAudit(ctx)
	}
	target, err := s.resolveLiveTarget(authCtx, relation, dbID)
	if err != nil {
		return QueryResult{}, err
	}
	db := target.db
	if allowWrites && target.isReplica() {
		// A replica is a standby: a writable transaction can never land on
		// it, so it refuses as the other primary-only mutations do, after
		// authorization, instead of dialing a host that rejects every write.
		return QueryResult{}, ReplicaPrimaryOnlyError(db.Name, dbID)
	}
	res, err := s.executeAuthorizedQuery(ctx, db, target.replica, sql, !allowWrites, consoleQueryLimits)
	if err != nil {
		return QueryResult{}, err
	}
	if allowWrites {
		s.recordDatabaseAllowedWrite(ctx, "postgres.ExecuteQuery", core.RelCanCreate, db)
	}
	return res, nil
}

// executeAuthorizedQuery resolves the connection credential and runs one
// statement. The caller's AuthorizeDatabase already ran (and audited); codex
// round-9 #7 adds an uncached reassertion here — arbitrary SQL is a
// sensitive/destructive sink, so a membership revoked inside PositiveTTL must
// not ride a cached positive to one last query against the Database. The
// writable mode re-asserts BOTH can_create and can_view_sensitive uncached
// (codex round 18): a read-write transaction can return rows, so both halves
// of the capability union are re-checked at the sink.
func (s *Service) executeAuthorizedQuery(ctx context.Context, db *appv1alpha1.Database, replica *appv1alpha1.DatabaseReadReplica, sql string, readOnly bool, lim queryLimits) (QueryResult, error) {
	relation := core.RelCanViewSensitive
	if !readOnly {
		relation = core.RelCanCreate
	}
	if err := s.AuthorizeDatabaseFresh(ctx, relation, db); err != nil {
		return QueryResult{}, err
	}
	if !readOnly {
		if err := s.AuthorizeDatabaseFresh(ctx, core.RelCanViewSensitive, db); err != nil {
			return QueryResult{}, err
		}
	}
	// Both read and write SQL execute via the database's owner connection
	// Secret; a protected environment restricts that credential (and data-plane
	// access through it) to workspace Admins (w4/m594, w34-routine/217).
	if err := s.requireUnprotected(ctx, db, core.VerbViewCredentials); err != nil {
		return QueryResult{}, err
	}
	if strings.TrimSpace(sql) == "" {
		return QueryResult{}, fmt.Errorf("%w: sql is required", core.ErrBadRequest)
	}
	if err := requireQueryable(db); err != nil {
		return QueryResult{}, err
	}
	// The URI an insight dials: db's own, or a replica's at its
	// InternalHost with db's credentials (unavailable until provisioned).
	uri, err := s.insightURI(ctx, db, replica)
	if err != nil {
		return QueryResult{}, err
	}
	return s.sqlExecutor()(ctx, uri, sql, lim, readOnly)
}

// dialURI is a connection Secret's uri as bex-api dials it. The Secret names
// the database's private host bare, as Render's `dpg-<id>-a` (w22/072),
// which resolves only inside the workspace's namespace, through a pod's DNS
// search path. bex-api runs outside it, so that host is qualified with the
// database's namespace; any other host is dialed as written.
func dialURI(db *appv1alpha1.Database, uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Hostname() != appv1alpha1.DatabasePrivateHost(db.Name) {
		return uri
	}
	return withHost(uri, u.Hostname()+"."+db.Namespace+".svc")
}

// withHost is uri dialing host instead, on the same port.
func withHost(uri, host string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	if port := u.Port(); port != "" {
		host = net.JoinHostPort(host, port)
	}
	u.Host = host
	return u.String()
}

// sqlExecutor is the SQL transport: the test seam when set, else pgx.
func (s *Service) sqlExecutor() queryExecutor {
	if s.queryExecutor != nil {
		return s.queryExecutor
	}
	return runSQLQuery
}

// The two limit sets executeAuthorizedQuery runs under: the console's (REST,
// GraphQL) and Render's for query_render_postgres.
var (
	consoleQueryLimits = queryLimits{statementTimeout: queryStatementTimeout, rowCap: queryRowCap, callerSQL: true}
	renderQueryLimits  = queryLimits{statementTimeout: queryStatementTimeout, renderJSONBytes: renderQueryResultBytes, callerSQL: true}
)

// databaseSecret resolves a previously-authorized Database's CNPG application
// Secret without performing a second, potentially drifting authorization check.
func (s *Service) databaseSecret(ctx context.Context, db *appv1alpha1.Database) (*corev1.Secret, error) {
	return ConnectionSecret(ctx, s.Client, db)
}

// ConnectionSecret reads the Secret carrying db's default credential (CNPG's
// "<stable-id>-app", or the default-user Secret once a rotation applied), or
// core.ErrNotFound before CNPG has generated it. Unauthorized: the caller has
// already authorized a sensitive read of db.
func ConnectionSecret(ctx context.Context, c client.Reader, db *appv1alpha1.Database) (*corev1.Secret, error) {
	// A recovered rotated database retires its create-time owner and serves a
	// newly minted spec.defaultUser instead (w5/m1056). Before the operator
	// projects that credential's Secret onto status.secretName, do not fall back
	// to the retired "<id>-app" owner Secret.
	if db.Spec.Recovery != nil && !db.Status.Provisioned && db.Spec.DefaultUser != "" && db.Status.SecretName == "" {
		return nil, core.ErrNotFound
	}
	var sec corev1.Secret
	// The connection Secret is created by CNPG beside its Cluster, so it lives
	// in the Database CR's own namespace (ADR043 D8), not the shared one.
	if err := c.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: db.CurrentConnectionSecretName()}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, core.ErrNotFound
		}
		return nil, err
	}
	return &sec, nil
}

// budget accumulates one of the result-size dimensions runSQLQuery meters
// (column names, row bytes, raw total, encoded JSON total) and refuses the
// whole query once its cap is passed — every dimension answers the same
// errQueryResultTooLarge, so the check belongs in one place.
type budget struct{ used, cap int }

func (b *budget) add(n int) error {
	b.used += n
	if b.used > b.cap {
		return errQueryResultTooLarge
	}
	return nil
}

// collectQueryRows streams the result set into out, enforcing the per-cell,
// per-row, whole-result and encoded-size budgets as it goes. Reading stops at
// the row cap (marking the result truncated) so an unbounded result set is never
// materialized. Each row passes through the shared value policy
// (query_values.go) after its raw budget and before the encoded one, so the
// encoded cap measures exactly what the surfaces will emit.
func collectQueryRows(rows pgx.Rows, lim queryLimits, out *QueryResult) error {
	if lim.renderJSONBytes > 0 {
		return collectRenderRows(rows, lim, out)
	}
	rawResult := budget{cap: queryRawResultByteCap}
	jsonResult := budget{cap: queryJSONResultCap}
	typeMap := rows.Conn().TypeMap()
	fields := rows.FieldDescriptions()
	arrays := queryArrayColumns(typeMap, fields)
	for rows.Next() {
		if len(out.Rows) >= lim.rowCap {
			out.Truncated = true // a row beyond the cap exists; stop reading
			break
		}
		row := budget{cap: queryRowByteCap}
		for _, cell := range rows.RawValues() {
			if len(cell) > queryCellByteCap {
				return errQueryResultTooLarge
			}
			if err := row.add(len(cell)); err != nil {
				return err
			}
		}
		if err := rawResult.add(row.used); err != nil {
			return err
		}
		vals, err := queryRowValues(rows, typeMap, fields, arrays)
		if err != nil {
			return err
		}
		out.Rows = append(out.Rows, vals)
	}
	// rows.Err surfaces read-only violations / timeouts that fire mid-stream.
	if err := rows.Err(); err != nil {
		return lim.statementError(renderReadingQuery, err)
	}
	// One encoding for the whole result, not one per row thrown away for its
	// length: rawResult already bounded the loop, so this is bounded work.
	encoded, err := json.Marshal(out.Rows)
	if err != nil {
		return errQueryFailed
	}
	return jsonResult.add(len(encoded))
}

// queryRowValues decodes the current row through the shared value policy
// (query_values.go).
func queryRowValues(rows pgx.Rows, typeMap *pgtype.Map, fields []pgconn.FieldDescription, arrays []bool) ([]any, error) {
	vals, err := rows.Values()
	if err != nil {
		return nil, mapPGError(err)
	}
	for i, raw := range rows.RawValues() {
		if arrays[i] && raw != nil {
			// Values flattened this array; decode it again from the raw
			// bytes, keeping its dimensions.
			if vals[i], err = decodeQueryArray(typeMap, fields[i], raw); err != nil {
				return nil, err
			}
		}
		if vals[i], err = normalizeQueryValue(vals[i]); err != nil {
			return nil, err
		}
	}
	return vals, nil
}

// buildQueryConnConfig pins the session's safety rails onto the connection
// itself — the read-only default and the server-side statement timeout — so they
// apply from the first statement rather than depending on a later SET. Every
// connection bex-api opens to a managed database is built here, and every one
// is encrypted (requireTLS).
func buildQueryConnConfig(connString string, lim queryLimits, readOnly bool) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig(connString)
	if err != nil {
		return nil, errQueryConnClose
	}
	requireTLS(cfg)
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	if !lim.serverSettings {
		if readOnly {
			cfg.RuntimeParams["default_transaction_read_only"] = "on"
		}
		cfg.RuntimeParams["statement_timeout"] = strconv.FormatInt(lim.statementTimeout.Milliseconds(), 10)
	}
	wireCap := queryWireMessageBodyCap
	if lim.renderJSONBytes > 0 {
		wireCap = lim.renderJSONBytes + queryWireMessageSlack
	}
	cfg.BuildFrontend = queryFrontend(wireCap)
	return cfg, nil
}

// requireTLS leaves cfg with encrypted connection attempts only, as Render's
// MCP server dials query_render_postgres (render-oss/render-mcp-server #280).
// CloudNativePG's application Secret carries a uri with no sslmode, which pgx
// reads as libpq's prefer: TLS first, then the same host again in plaintext,
// password included, when the handshake fails. The attempts that carry a TLS
// config are kept as parsed, so a mode that verifies the server (verify-ca,
// verify-full) still does, and the plaintext ones are dropped. A string with
// no encrypted attempt at all (sslmode=disable, written or from PGSSLMODE) is
// dialed as sslmode=require would.
func requireTLS(cfg *pgx.ConnConfig) {
	attempts := append([]*pgconn.FallbackConfig{{Host: cfg.Host, Port: cfg.Port, TLSConfig: cfg.TLSConfig}}, cfg.Fallbacks...)
	encrypted := func(a *pgconn.FallbackConfig) bool { return a.TLSConfig != nil }
	if !slices.ContainsFunc(attempts, encrypted) {
		for _, a := range attempts {
			a.TLSConfig = requireModeTLS(a.Host)
		}
	}
	attempts = slices.DeleteFunc(attempts, func(a *pgconn.FallbackConfig) bool { return !encrypted(a) })
	cfg.Host, cfg.Port, cfg.TLSConfig, cfg.Fallbacks = attempts[0].Host, attempts[0].Port, attempts[0].TLSConfig, attempts[1:]
}

// requireModeTLS is the TLS config pgx builds for sslmode=require: the session
// is encrypted and the server's certificate is not verified.
func requireModeTLS(host string) *tls.Config {
	cfg := &tls.Config{InsecureSkipVerify: true}
	if net.ParseIP(host) == nil {
		cfg.ServerName = host // SNI is for names only (RFC 6066)
	}
	return cfg
}

// queryFrontend builds the protocol reader that refuses any message body over
// maxBodyLen before allocating it.
func queryFrontend(maxBodyLen int) pgconn.BuildFrontendFunc {
	return func(r io.Reader, w io.Writer) *pgproto3.Frontend {
		frontend := pgproto3.NewFrontend(r, w)
		frontend.SetMaxBodyLen(maxBodyLen)
		return frontend
	}
}

// mapQueryConnectError answers in fixed words the causes the caller can wait
// out or clear, and redacts the rest, since a driver error can carry
// connection details. These failures happened before any SQL ran.
//
// pgx tries every address the host resolves to and joins their errors, so what
// PostgreSQL answered on one is read before another's refused socket.
func mapQueryConnectError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgerrcode.CannotConnectNow:
			return core.Unavailable("database is starting up; retry the query")
		case pgerrcode.TooManyConnections:
			return core.Unavailable("the database has no free connection: all of its connection slots are in use; close some and try again")
		// The operator serves a credential only once PostgreSQL accepts it, so
		// one refused here was changed with the customer's own SQL: a new
		// password (28P01) or NOLOGIN (28000).
		case pgerrcode.InvalidPassword, pgerrcode.InvalidAuthorizationSpecification:
			return core.Unavailable("the stored credential no longer signs in to the database: its password or login was changed outside bex; change it back or create a new default credential")
		}
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return core.Unavailable("database connection was refused; retry the query")
	}
	return errQueryConnClose
}

// runSQLQuery dials connString and executes one statement (querySession). In
// read-only mode the guarantee is layered: default_transaction_read_only=on at
// session startup and BEGIN READ ONLY block SET transaction_read_write escapes.
// Writable mode still gets the same statement_timeout, request deadline,
// single-statement extended protocol, and row cap, but commits the transaction
// on success.
func runSQLQuery(ctx context.Context, connString, sql string, lim queryLimits, readOnly bool) (QueryResult, error) {
	session := querySession{connString: connString, lim: lim, readOnly: readOnly}
	defer session.close(ctx)
	return session.run(ctx, sql)
}

// querySession runs one statement after another at connString over one
// connection. It dials for the first statement, and again only after one that
// ended the connection, as a read cut at its cap does. Every statement keeps
// rails of its own (transaction, statement timeout, deadline, result caps), so
// one that fails or runs long takes nothing from the next. The caller closes
// it. It is not safe for concurrent use.
type querySession struct {
	connString string
	lim        queryLimits
	readOnly   bool
	executor   queryExecutor // Service.queryExecutor, the test seam; nil dials
	conn       *pgx.Conn     // nil until the first statement
}

// connect returns the session's connection, dialing when it has none open.
func (q *querySession) connect(ctx context.Context) (*pgx.Conn, error) {
	if q.conn != nil && !q.conn.IsClosed() {
		return q.conn, nil
	}
	cfg, err := buildQueryConnConfig(q.connString, q.lim, q.readOnly)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, mapQueryConnectError(err)
	}
	registerQueryCodecs(conn.TypeMap())
	q.conn = conn
	return conn, nil
}

// close ends the session's connection, if it opened one.
func (q *querySession) close(ctx context.Context) {
	if q.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, queryNetworkSlack)
	defer cancel()
	_ = q.conn.Close(ctx)
}

// run executes one statement and returns its result.
func (q *querySession) run(ctx context.Context, sql string) (QueryResult, error) {
	lim, readOnly := q.lim, q.readOnly
	if q.executor != nil {
		return q.executor(ctx, q.connString, sql, lim, readOnly)
	}

	// Bound the whole round-trip a little past the server-side timeout so a hung
	// dial or a server that ignores statement_timeout can't wedge the request.
	ctx, cancel := context.WithTimeout(ctx, lim.statementTimeout+queryNetworkSlack)
	defer cancel()

	conn, err := q.connect(ctx)
	if err != nil {
		return QueryResult{}, err
	}

	txOptions := pgx.TxOptions{}
	if readOnly {
		txOptions.AccessMode = pgx.ReadOnly
	}
	tx, err := conn.BeginTx(ctx, txOptions)
	if err != nil {
		return QueryResult{}, mapPGError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Query runs this same prepared statement (pgx keys it by its SQL), so
	// reading its parameters first costs no extra round trip.
	stmt, err := tx.Prepare(ctx, sql, sql)
	if err != nil {
		return QueryResult{}, lim.statementError(renderExecutingQuery, err)
	}
	if n := len(stmt.ParamOIDs); n > 0 {
		return QueryResult{}, lim.placeholderError(n)
	}
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return QueryResult{}, lim.statementError(renderExecutingQuery, err)
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	if len(fields) > queryColumnCap {
		return QueryResult{}, errQueryResultTooLarge
	}
	cols := make([]string, len(fields))
	columnNames := budget{cap: queryColumnNameCap}
	for i, f := range fields {
		if err := columnNames.add(len(f.Name)); err != nil {
			return QueryResult{}, err
		}
		cols[i] = f.Name
	}
	out := QueryResult{Columns: cols, Rows: [][]any{}}
	if err := collectQueryRows(rows, lim, &out); err != nil {
		return QueryResult{}, err
	}
	if out.Truncated && readOnly {
		// Rows past the cut are never read: canceling drops the connection
		// instead of draining the rest of the result, as Render's tool does.
		// The session dials again if another statement follows.
		cancel()
	}
	rows.Close()
	out.RowCount = len(out.Rows)
	if !readOnly && len(cols) == 0 {
		out.RowCount = int(rows.CommandTag().RowsAffected())
	}
	if !readOnly {
		// A deferred constraint is checked here, so this too can be the
		// caller's mistake.
		if err := tx.Commit(ctx); err != nil {
			return QueryResult{}, lim.statementError(renderExecutingQuery, err)
		}
	}
	return out, nil
}

// placeholderError refuses a statement with n parameters: the query calls
// carry SQL and no values, so it can never run as written. pgx would refuse it
// too, but with a plain error that mapStatementError can only call bex's own
// failure (w34-routine/554).
func (lim queryLimits) placeholderError(n int) error {
	if lim.renderJSONBytes > 0 {
		return renderPlaceholderError(n)
	}
	if n == 1 {
		return fmt.Errorf("%w: the SQL has 1 parameter placeholder ($1) and this call sends no values; write the value into the SQL", core.ErrBadRequest)
	}
	return fmt.Errorf("%w: the SQL has %d parameter placeholders ($1 to $%d) and this call sends no values; write the values into the SQL", core.ErrBadRequest, n, n)
}

// statementError answers a statement that failed at stage (Render's words for
// it, query_render.go). SQL the caller wrote gets PostgreSQL's message for
// every error class (w3-routine/293): it names their own SQL and catalog, or,
// for a cast over a column, a value they can select. bex's own SQL keeps
// mapPGError's answers.
func (lim queryLimits) statementError(stage string, err error) error {
	if !lim.callerSQL {
		return mapPGError(err)
	}
	words := pgMessageError
	if lim.renderJSONBytes > 0 {
		words = func(pgErr *pgconn.PgError) error { return renderStatementError(stage, pgErr) }
	}
	return mapStatementError(err, words)
}

// mapPGError maps the failure of SQL bex wrote itself (logical replication,
// slots, subscriptions, the Insights) onto a caller-facing error. The caller
// has no SQL to correct, so only the schema and syntax classes carry
// PostgreSQL's message (w4/071) and every other one its SQLSTATE alone.
func mapPGError(err error) error {
	return mapStatementError(err, func(pgErr *pgconn.PgError) error {
		switch pgErr.Code {
		case pgerrcode.SyntaxError,
			pgerrcode.UndefinedColumn,
			pgerrcode.UndefinedTable,
			pgerrcode.UndefinedFunction,
			pgerrcode.UndefinedParameter,
			pgerrcode.InvalidCatalogName,
			pgerrcode.InvalidSchemaName,
			pgerrcode.ReadOnlySQLTransaction: // bex's own sentence
			return pgMessageError(pgErr)
		}
		return pgCodeError(pgErr)
	})
}

// pgMessageError is PostgreSQL's message, and the position in the SQL it
// points at when it has one. DETAIL is left out: a constraint violation's
// quotes the row's stored values there. Never write the message to logs,
// metrics or events. A write in a read-only transaction and several statements
// at once, which the session's rails refuse, keep bex's own sentences here.
func pgMessageError(pgErr *pgconn.PgError) error {
	msg := strings.TrimSpace(pgErr.Message)
	switch {
	case pgErr.Code == pgerrcode.ReadOnlySQLTransaction:
		return errQueryReadOnly
	case pgErr.Code == pgerrcode.SyntaxError && strings.Contains(strings.ToLower(msg), "multiple commands"):
		// The extended protocol refuses several statements with 42601 and one
		// fixed message, which speaks of a prepared statement nobody asked for.
		return errQueryMultiStatement
	case msg == "":
		return pgCodeError(pgErr)
	}
	if pgErr.Position > 0 {
		return fmt.Errorf("%w: %s (at character %d)", core.ErrBadRequest, msg, pgErr.Position)
	}
	return fmt.Errorf("%w: %s", core.ErrBadRequest, msg)
}

func pgCodeError(pgErr *pgconn.PgError) error {
	return fmt.Errorf("%w (SQLSTATE %s)", core.ErrBadRequest, pgErr.Code)
}

// mapStatementError maps a Postgres/driver error onto a caller-facing one:
// fixed sentences for bex's timeout and size limits, words for any other error
// PostgreSQL answered, and errQueryFailed for the rest, whose text can carry
// connection details.
func mapStatementError(err error, words func(*pgconn.PgError) error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == pgerrcode.QueryCanceled { // statement_timeout fired
			return errQueryTimeout
		}
		return words(pgErr)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errQueryTimeout
	}
	var bodyLenErr *pgproto3.ExceededMaxBodyLenErr
	if errors.As(err, &bodyLenErr) {
		return errQueryResultTooLarge
	}
	return errQueryFailed
}
