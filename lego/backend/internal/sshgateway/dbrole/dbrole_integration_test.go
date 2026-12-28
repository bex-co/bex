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
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/agentattach"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/nativessh"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// dbrole_integration_test.go is w7/m56/t005: the durable proof of the gateway's
// least-privilege database boundary (docs/ADR035-ssh.md §116). It provisions the
// scoped role from the SAME dbrole.sql the production script applies, runs the
// gateway's whole Store surface under it (every operation must succeed), and
// asserts that reads on billing/usage/credential/app tables are refused BY
// POSTGRES (SQLSTATE 42501), not merely unexercised by Go. A future migration or
// store change that silently widens the gateway's needs, or a grant that silently
// widens its reach, fails here.
//
// Gated on BEX_TEST_DB_URI (a superuser connection, used to migrate + create the
// role) — run unconditionally in CI against the ephemeral Postgres.
//
// The role name is fixed, and roles belong to the server rather than to one
// database: no other package creates it, and the test drops it before it ends,
// so the next run, against a database of its own on the same server, can
// create it again (w22/m1209).
const gatewayTestRole = "bex_ssh_gw_test"

// sensitiveTables are control-plane tables the gateway has no business reading;
// a SELECT on each must be refused for the scoped role. Chosen to span the risk
// classes the milestone names: billing + usage (money), credentials, and
// workspace/app data. (There is no api_keys table — OAuth2 clients live in Hydra,
// not this store — so the DoD's "API-key tables" maps to these instead.)
var sensitiveTables = []string{
	"stripe_billing_events", // billing / money
	"usage_hourly",          // metering / money
	"sandbox_meter_states",  // metering cursor / tenant sandbox inventory
	"registry_credentials",  // tenant registry secrets
	"git_connections",       // tenant git credentials
	"apps",                  // workspace resource data
}

func TestGatewayScopedRoleAllowsOwnSurfaceDeniesTheRest(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	if dbURI == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	// Registered first, so it runs after every other cleanup: a role left
	// behind keeps its grants on this database, and a later run against
	// another one cannot drop it.
	t.Cleanup(func() {
		conn, err := pgx.Connect(context.Background(), dbURI)
		if err != nil {
			t.Errorf("check the role was dropped: %v", err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		var left bool
		if err := conn.QueryRow(context.Background(), `SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1)`, gatewayTestRole).Scan(&left); err != nil || left {
			t.Errorf("role %s outlived the test (check error: %v)", gatewayTestRole, err)
		}
	})

	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	admin, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	// Closed after the cleanups below, which drop the role and the seeded
	// rows through it: a deferred Close would run before them.
	t.Cleanup(admin.Close)

	// (Re)create the role fresh and apply the shipped grant DDL. DROP OWNED BY
	// clears the prior run's privileges so DROP ROLE cannot fail on a dependency.
	const pw = "gw_test_pw"
	recreate := `DO $$ BEGIN
		IF EXISTS (SELECT FROM pg_roles WHERE rolname = '` + gatewayTestRole + `') THEN
			EXECUTE 'DROP OWNED BY ` + gatewayTestRole + `';
			EXECUTE 'DROP ROLE ` + gatewayTestRole + `';
		END IF;
	END $$;`
	if _, err := admin.Exec(ctx, recreate); err != nil {
		t.Fatalf("drop role: %v", err)
	}
	if _, err := admin.Exec(ctx, `CREATE ROLE `+gatewayTestRole+
		` LOGIN PASSWORD '`+pw+`' NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT`); err != nil {
		t.Fatalf("create role: %v", err)
	}
	if _, err := admin.Exec(ctx, roleGrants(roleGrantsSQL, gatewayTestRole)); err != nil {
		t.Fatalf("apply grants: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DROP OWNED BY `+gatewayTestRole)
		_, _ = admin.Exec(context.Background(), `DROP ROLE IF EXISTS `+gatewayTestRole)
	})

	// Connect AS the scoped role.
	scopedURI, err := swapUserInfo(dbURI, gatewayTestRole, pw)
	if err != nil {
		t.Fatalf("build scoped uri: %v", err)
	}
	scoped, err := pgxpool.New(ctx, scopedURI)
	if err != nil {
		t.Fatalf("scoped pool: %v", err)
	}
	defer scoped.Close()
	st := store.NewPGStore(scoped)
	if err := CheckRequiredPrivileges(ctx, scoped); err != nil {
		t.Fatalf("gateway privilege preflight under scoped role: %v", err)
	}
	if _, err := admin.Exec(ctx, "REVOKE SELECT ON agent_session_turns FROM "+gatewayTestRole); err != nil {
		t.Fatalf("revoke turn privilege: %v", err)
	}
	if err := CheckRequiredPrivileges(ctx, scoped); err == nil || !strings.Contains(err.Error(), "agent_session_turns:SELECT") {
		t.Fatalf("privilege preflight after turn grant revoke = %v, want actionable missing privilege", err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT ON agent_session_turns TO "+gatewayTestRole); err != nil {
		t.Fatalf("restore turn privilege: %v", err)
	}

	// --- ALLOW: the whole gateway surface works under the role ---------------
	exercised := map[string]bool{}

	// SSHKeyByFingerprint (SELECT ssh_keys). A non-existent fingerprint returns
	// ErrNotFound — NOT a permission error, which is all this asserts: the SELECT
	// privilege is present.
	if _, err := st.SSHKeyByFingerprint(ctx, "SHA256:none"); permDenied(err) {
		t.Errorf("SSHKeyByFingerprint denied under scoped role: %v", err)
	}
	exercised["SSHKeyByFingerprint"] = true

	// The creator of the key behind a stream (core.Base.StreamKeyCreators,
	// SELECT tenant_members).
	if _, isKey, err := st.APIKeyCreator(ctx, "key-none"); err != nil || isKey {
		t.Errorf("APIKeyCreator under scoped role = %v, %v, want no key", isKey, err)
	}

	// Unique per run — the CI Postgres is shared and additive across runs, and the
	// scoped role deliberately cannot DELETE ssh_sessions, so a fixed id would
	// collide on re-run. Admin cleans the seeded rows up afterward.
	runID := fmt.Sprintf("%d", time.Now().UnixNano())
	sessID, nonce := "sess-m56-"+runID, "nonce-m56-"+runID
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM ssh_sessions WHERE id = $1`, sessID)
		_, _ = admin.Exec(context.Background(), `DELETE FROM shell_ticket_nonces WHERE nonce = $1`, nonce)
	})

	// StartSSHSession (INSERT ssh_sessions) + EndSSHSession (SELECT+UPDATE).
	sess := store.SSHSessionAudit{
		ID: sessID, Subject: "user:test", WorkspaceID: "tea-test",
		ServiceID: "srv-test", InstanceID: "inst-test", RemoteAddress: "10.0.0.1", StartedAt: time.Now().UTC(),
	}
	if err := st.StartSSHSession(ctx, sess); err != nil {
		t.Errorf("StartSSHSession under scoped role: %v", err)
	}
	exercised["StartSSHSession"] = true
	if err := st.EndSSHSession(ctx, sess.ID, "ok", time.Now().UTC()); err != nil {
		t.Errorf("EndSSHSession under scoped role: %v", err)
	}
	exercised["EndSSHSession"] = true

	// ClaimShellNonce (DELETE expired + INSERT shell_ticket_nonces).
	if claimed, err := st.ClaimShellNonce(ctx, nonce, time.Now().Add(time.Minute)); err != nil {
		t.Errorf("ClaimShellNonce under scoped role: %v", err)
	} else if !claimed {
		t.Errorf("ClaimShellNonce should claim a fresh nonce")
	}
	exercised["ClaimShellNonce"] = true

	// The Audit sink (base.Audit -> PGStore.Record, INSERT audit_events). Not part
	// of the Store interface but part of the gateway's write surface, so the role
	// must permit it.
	auditEv := core.AuditEvent{
		Caller: "user:test", CallerMethod: "session", Verb: "apps.ResolveSSHSession",
		Resource: core.WorkspaceObject("tea-test"), Outcome: core.AuditAllowed, At: time.Now().UTC(),
	}
	if err := st.Record(ctx, auditEv); permDenied(err) {
		t.Errorf("audit Record denied under scoped role: %v", err)
	}
	// A shell session's StartShellEvent row (w9/m451), every column it writes,
	// under its derived id, twice: the retry records nothing and still needs no
	// read privilege (ON CONFLICT names no target).
	shellEv := core.AuditEvent{
		ID: "aud-m451" + runID, Caller: "user:test", CallerMethod: core.MethodSSH, Verb: core.AuditVerbStartShell,
		Resource: core.WorkspaceObject("tea-test"), Target: core.ServiceTarget("srv-test"), Outcome: core.AuditAllowed,
		At: time.Now().UTC(), SourceIP: "10.0.0.1", UserAgent: "Mozilla/5.0", InstanceID: "inst-test",
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DELETE FROM audit_events WHERE id = $1`, shellEv.ID) })
	for range 2 {
		if err := st.Record(ctx, shellEv); err != nil {
			t.Errorf("shell audit Record under scoped role: %v", err)
		}
	}
	// Append-only (ADR035 § Database blast radius): a stolen gateway credential
	// can add a row but cannot read, alter or delete any.
	for _, stmt := range []string{
		`SELECT 1 FROM audit_events LIMIT 1`,
		`UPDATE audit_events SET verb = verb WHERE id = '` + shellEv.ID + `'`,
		`DELETE FROM audit_events WHERE id = '` + shellEv.ID + `'`,
	} {
		if _, err := scoped.Exec(ctx, stmt); !permDenied(err) {
			t.Errorf("%q was NOT denied for the gateway role (err=%v)", stmt, err)
		}
	}

	// The agent-session transcript surface (ADR047 D9, w3/m43): the attach
	// listener SELECTs (replay + max-seq + cumulative bytes) and INSERTs (tee)
	// agent_session_transcripts. All must be permitted for the scoped role, or
	// the stream returns "transcript unavailable" (caught live on prod).
	if _, _, err := st.AgentSessionTranscriptMaxSeq(ctx, "ags-nope000000000000000"); permDenied(err) {
		t.Errorf("transcript SELECT denied under scoped role: %v", err)
	}
	if _, err := st.AgentSessionTranscriptBytes(ctx, "ags-nope000000000000000"); permDenied(err) {
		t.Errorf("transcript bytes SELECT denied under scoped role: %v", err)
	}
	if _, err := st.AgentSessionTranscriptReplay(ctx, "ags-nope000000000000000", store.TranscriptStart, 1<<20, 0); permDenied(err) {
		t.Errorf("transcript replay SELECT denied under scoped role: %v", err)
	}
	exercised["AgentSessionTranscriptReplay"] = true
	exercised["AgentSessionTranscriptMaxSeq"] = true
	exercised["AgentSessionTranscriptBytes"] = true
	if _, _, err := st.AgentSessionTranscriptTurnMaxIndex(ctx, "ags-nope000000000000000", 1); permDenied(err) {
		t.Errorf("transcript turn max-index SELECT denied under scoped role: %v", err)
	}
	exercised["AgentSessionTranscriptTurnMaxIndex"] = true
	if _, err := st.AgentSessionReplayPrompts(ctx, "ags-nope000000000000000", 0); permDenied(err) {
		t.Errorf("durable turns SELECT denied under scoped role: %v", err)
	}
	exercised["AgentSessionReplayPrompts"] = true
	if _, err := st.AgentSessionTranscriptPrefix(ctx, "ags-nope000000000000000", store.TranscriptPosition{Turn: 1, PartIndex: 2}, true); permDenied(err) {
		t.Errorf("transcript prefix SELECT denied under scoped role: %v", err)
	}
	exercised["AgentSessionTranscriptPrefix"] = true
	// A nonexistent parent session may make the append fail its FK check; it must
	// get past PostgreSQL privilege admission first. The part carries a full
	// tool output, so the agent_session_tool_outputs INSERT (and the cap's
	// SELECT), which runs first, is admitted too.
	if err := st.AppendAgentSessionTranscript(ctx, "ags-nope000000000000000", []store.AgentSessionTranscriptPart{{Turn: 1, PartIndex: 0, Part: []byte(`{"type":"text"}`),
		FullOutputs: []agenttranscript.FullOutput{{ToolCallID: "call-1", Field: agenttranscript.FieldOutput, Text: "full"}}}}); permDenied(err) {
		t.Errorf("transcript append INSERT denied under scoped role: %v", err)
	}
	exercised["AppendAgentSessionTranscript"] = true

	// The agent-session row (ADR054 D7): the "Open in Zed" SSH resolver reads it
	// (GetAgentSession) to derive the sandbox pod after authorizing, and the
	// attach transport reads it while it holds a stream for a sandbox that does
	// not serve yet (w3/m406). A missing id returns ErrNotFound — this asserts
	// only that the SELECT privilege is present.
	if _, err := st.GetAgentSession(ctx, "ags-nope000000000000000"); permDenied(err) {
		t.Errorf("agent_sessions SELECT denied under scoped role: %v", err)
	}
	exercised["GetAgentSession"] = true

	// --- DENY: sensitive tables are refused by Postgres ----------------------
	for _, table := range sensitiveTables {
		_, err := scoped.Exec(ctx, "SELECT 1 FROM "+table+" LIMIT 1")
		if !permDenied(err) {
			t.Errorf("SELECT on %s was NOT denied for the gateway role (err=%v) — the role reaches a table it must not", table, err)
		}
	}

	// --- Completeness: the gateway's whole DB surface is exercised above -----
	// nativessh.Store (key lookup + session audit) and sshgateway.NonceStore
	// (the ticketed transports' single-use claim) together are every database
	// dependency the gateway process has.
	for _, surface := range []reflect.Type{
		reflect.TypeOf((*nativessh.Store)(nil)).Elem(),
		reflect.TypeOf((*sshgateway.NonceStore)(nil)).Elem(),
		reflect.TypeOf((*agentattach.Store)(nil)).Elem(),
	} {
		for i := 0; i < surface.NumMethod(); i++ {
			name := surface.Method(i).Name
			if !exercised[name] {
				t.Errorf("%s method %q is not exercised under the scoped role — add it (and any grant it needs to dbrole.sql), "+
					"so a new gateway DB dependency can't silently escape the least-privilege proof", surface.Name(), name)
			}
		}
	}
}

// permDenied reports whether err is a Postgres insufficient_privilege (42501).
func permDenied(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42501"
}

// swapUserInfo returns dbURI with its userinfo replaced by user:password — the
// scoped-role connection string derived from the admin one.
func swapUserInfo(dbURI, user, password string) (string, error) {
	u, err := url.Parse(dbURI)
	if err != nil {
		return "", err
	}
	u.User = url.UserPassword(user, password)
	return u.String(), nil
}

// grantTestRole is for the tests of GrantMissing, apart from gatewayTestRole.
const grantTestRole = "bex_ssh_gw_grant_test"

// grantRole returns a superuser pool on a migrated database of the test's own,
// on whose server grantTestRole does not exist yet. The database is dropped
// before the role, whose grants it holds: t's cleanups run in reverse.
func grantRole(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	server := os.Getenv("BEX_TEST_DB_URI")
	if server == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	conn, err := pgxpool.New(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	if _, err := conn.Exec(ctx, "DROP ROLE IF EXISTS "+grantTestRole); err != nil {
		t.Fatalf("drop the role an earlier run left: %v", err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP ROLE IF EXISTS "+grantTestRole); err != nil {
			t.Errorf("drop the role: %v", err)
		}
	})
	dbURI := testenv.EmptyDatabase(t)
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func createGrantRole(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	if _, err := db.Exec(context.Background(), "CREATE ROLE "+grantTestRole+" NOLOGIN"); err != nil {
		t.Fatalf("create role: %v", err)
	}
}

func roleLacks(t *testing.T, db *pgxpool.Pool) []string {
	t.Helper()
	required, err := requiredPrivileges()
	if err != nil {
		t.Fatal(err)
	}
	var missing *MissingError
	if err := checkPrivileges(context.Background(), db, grantTestRole, required); errors.As(err, &missing) {
		return missing.Privileges
	} else if err != nil {
		t.Fatal(err)
	}
	return nil
}

func TestGrantMissingGrantsAReleaseOnceAndNothingWithoutTheRole(t *testing.T) {
	ctx := context.Background()
	db := grantRole(t)
	if granted, err := GrantMissing(ctx, db, grantTestRole); !errors.Is(err, ErrNoRole) || granted != nil {
		t.Fatalf("GrantMissing without the role = %v, %v, want ErrNoRole", granted, err)
	}
	createGrantRole(t, db)

	// Several pods may start at once; one grants and the rest find nothing to do.
	type result struct {
		granted []string
		err     error
	}
	results := make(chan result, 4)
	for range cap(results) {
		go func() {
			granted, err := GrantMissing(ctx, db, grantTestRole)
			results <- result{granted, err}
		}()
	}
	granting := 0
	for range cap(results) {
		r := <-results
		if r.err != nil {
			t.Errorf("a concurrent GrantMissing: %v", r.err)
		}
		if len(r.granted) > 0 {
			granting++
		}
	}
	if granting != 1 {
		t.Errorf("%d of %d concurrent calls granted, want 1", granting, cap(results))
	}
	if lacks := roleLacks(t, db); lacks != nil {
		t.Errorf("after GrantMissing the role still lacks %v", lacks)
	}

	// A release's new grant alone is named, for the log.
	if _, err := db.Exec(ctx, "REVOKE SELECT ON agent_session_turns FROM "+grantTestRole); err != nil {
		t.Fatal(err)
	}
	if granted, err := GrantMissing(ctx, db, grantTestRole); err != nil || !reflect.DeepEqual(granted, []string{"public.agent_session_turns:SELECT"}) {
		t.Errorf("GrantMissing of one new grant = %v, %v", granted, err)
	}
	if lacks := roleLacks(t, db); lacks != nil {
		t.Errorf("after the new grant the role still lacks %v", lacks)
	}
}

// A bex-api pod of the older release can restart after the newer one granted.
// It knows fewer grants, and takes none back.
func TestAnOlderReleaseNeverTakesBackAGrant(t *testing.T) {
	ctx := context.Background()
	db := grantRole(t)
	createGrantRole(t, db)
	const added = "GRANT SELECT ON agent_session_turns TO __ROLE__;\n"
	older := strings.Replace(roleGrantsSQL, added, "", 1)
	if older == roleGrantsSQL {
		t.Fatalf("dbrole.sql no longer holds %q", added)
	}

	if _, err := grantMissing(ctx, db, grantTestRole, older); err != nil {
		t.Fatalf("the older release's grants: %v", err)
	}
	if lacks := roleLacks(t, db); !reflect.DeepEqual(lacks, []string{"public.agent_session_turns:SELECT"}) {
		t.Fatalf("after the older release the role lacks %v, want the newer grant alone", lacks)
	}
	if _, err := GrantMissing(ctx, db, grantTestRole); err != nil {
		t.Fatalf("the newer release's grants: %v", err)
	}
	// The older pod restarts, first with nothing to do, then with a grant of
	// its own to restore, when it runs its whole DDL.
	for _, revoke := range []string{"", "REVOKE SELECT ON ssh_keys FROM " + grantTestRole} {
		if _, err := db.Exec(ctx, revoke); err != nil {
			t.Fatal(err)
		}
		if _, err := grantMissing(ctx, db, grantTestRole, older); err != nil {
			t.Fatalf("the older release's pod after the newer one: %v", err)
		}
		if lacks := roleLacks(t, db); lacks != nil {
			t.Errorf("the older release's pod took back %v", lacks)
		}
	}
}
