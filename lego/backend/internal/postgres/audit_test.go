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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func newAuthPostgresMCPClient(t *testing.T, svc *Service, ctx context.Context) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func doReqWithCtx(t *testing.T, h http.Handler, ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func allowedAuditEvents(evs []core.AuditEvent) []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range evs {
		if ev.Outcome == core.AuditAllowed {
			out = append(out, ev)
		}
	}
	return out
}

func assertNoAllowedAudit(t *testing.T, sink *webhookAuditSink, label string) {
	t.Helper()
	if got := allowedAuditEvents(sink.events); len(got) != 0 {
		t.Fatalf("%s: emitted %d unexpected AuditAllowed row(s): %+v", label, len(got), got)
	}
}

func assertOneAllowedAudit(t *testing.T, sink *webhookAuditSink, verb, relation, target string) core.AuditEvent {
	t.Helper()
	got := allowedAuditEvents(sink.events)
	if len(got) != 1 {
		t.Fatalf("got %d AuditAllowed rows (%+v), want 1 (%s)", len(got), got, verb)
	}
	ev := got[0]
	if ev.Verb != verb {
		t.Errorf("audit verb = %q, want %q", ev.Verb, verb)
	}
	if relation != "" && ev.Relation != relation {
		t.Errorf("audit relation = %q, want %q", ev.Relation, relation)
	}
	if target != "" && ev.Target != target {
		t.Errorf("audit target = %q, want %q", ev.Target, target)
	}
	return ev
}

// TestDeferredAllowedWriteAuditFailoverAndSuspend pins w36/m843 t001 (w34-routine/114):
// refused Failover, Suspend, and Resume calls never emit AuditAllowed rows across
// service, REST, GraphQL, and MCP; idempotent no-ops emit none; real writes emit one.
func TestDeferredAllowedWriteAuditFailoverAndSuspend(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	t.Run("refused Failover emits zero allowed rows across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, cl := newService()
		seedLifecycleHADB(t, cl, "dpg-susp-ha", true)
		seedLifecycleDB(t, cl, "dpg-non-ha", false)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}
		svc.Clock = func() time.Time { return now }

		// Service: non-HA (400) and suspended (409).
		if err := svc.Failover(ctxAsCaller(), "dpg-non-ha"); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Failover non-HA = %v, want 400", err)
		}
		if err := svc.Failover(ctxAsCaller(), "dpg-susp-ha"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("Failover suspended = %v, want 409", err)
		}

		// REST: suspended HA returns 409 and zero allowed rows.
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := doReqWithCtx(t, mux, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-susp-ha/failover", "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("REST failover suspended = %d (%s), want 409", rec.Code, rec.Body.String())
		}

		// GraphQL: suspended HA fails and writes zero allowed rows.
		schema := newPostgresMutationSchema(t, svc)
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `mutation { failoverDatabase(id: "dpg-susp-ha") }`,
		})
		if len(res.Errors) == 0 {
			t.Fatal("GraphQL failoverDatabase suspended succeeded, want error")
		}

		// MCP: suspended HA fails with 409 conflict and writes zero allowed rows.
		cs := newAuthPostgresMCPClient(t, svc, ctxAsCaller())
		mcpRes, err := cs.CallTool(ctxAsCaller(), &mcp.CallToolParams{
			Name:      "failover_postgres",
			Arguments: map[string]any{"postgresId": "dpg-susp-ha"},
		})
		if err != nil {
			t.Fatalf("MCP transport error: %v", err)
		}
		if !mcpRes.IsError || !strings.Contains(mcpRes.Content[0].(*mcp.TextContent).Text, "suspended") {
			t.Fatalf("MCP failover_postgres suspended = %+v, want suspended conflict error", mcpRes.Content)
		}

		assertNoAllowedAudit(t, sink, "refused Failover across all surfaces")
	})

	t.Run("successful Failover emits one postgres.Failover allowed row", func(t *testing.T) {
		svc, cl := newService()
		seedLifecycleHADB(t, cl, "dpg-live-ha", false)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}
		svc.Clock = func() time.Time { return now }

		if err := svc.Failover(ctxAsCaller(), "dpg-live-ha"); err != nil {
			t.Fatalf("Failover live HA: %v", err)
		}
		ev := assertOneAllowedAudit(t, sink, "postgres.Failover", core.RelCanOperate, core.DatabaseTarget("dpg-live-ha"))
		if ev.TargetName != "orders" {
			t.Errorf("TargetName = %q, want orders", ev.TargetName)
		}
	})

	t.Run("refused and no-op Suspend/Resume emit zero allowed rows; real transitions emit one", func(t *testing.T) {
		prot := databaseForProtection("dpg-prot", "prot-db", true)
		prot.Labels[core.LabelTenant] = "tea-a"
		svc, _, _ := protectedPostgresService(prot)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = denyWorkspaceManage{}

		// Protected-env refusal (403) must not emit AuditAllowed.
		if _, err := svc.Suspend(ctxAsCaller(), "dpg-prot"); !adminOnlyRefusal(err) {
			t.Fatalf("Suspend protected by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		if _, err := svc.Resume(ctxAsCaller(), "dpg-prot"); !adminOnlyRefusal(err) {
			t.Fatalf("Resume protected by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		assertNoAllowedAudit(t, sink, "protected Suspend/Resume refusal")

		// Admin idempotent no-op (resume running DB) emits zero rows.
		svc.Authz = allowAllRelations{}
		if _, err := svc.Resume(ctxAsCaller(), "dpg-prot"); err != nil {
			t.Fatalf("Resume already-running: %v", err)
		}
		assertNoAllowedAudit(t, sink, "idempotent Resume no-op")

		// Real Suspend emits one postgres.Suspend row.
		if _, err := svc.Suspend(ctxAsCaller(), "dpg-prot"); err != nil {
			t.Fatalf("Suspend: %v", err)
		}
		assertOneAllowedAudit(t, sink, "postgres.Suspend", core.RelCanOperate, core.DatabaseTarget("dpg-prot"))

		// Idempotent Suspend no-op emits zero additional rows.
		sink.events = nil
		if _, err := svc.Suspend(ctxAsCaller(), "dpg-prot"); err != nil {
			t.Fatalf("Suspend already-suspended: %v", err)
		}
		assertNoAllowedAudit(t, sink, "idempotent Suspend no-op")

		// Real Resume emits one postgres.Resume row.
		if _, err := svc.Resume(ctxAsCaller(), "dpg-prot"); err != nil {
			t.Fatalf("Resume: %v", err)
		}
		assertOneAllowedAudit(t, sink, "postgres.Resume", core.RelCanOperate, core.DatabaseTarget("dpg-prot"))
	})
}

// TestDeferredAllowedWriteAuditRecoverAndDelete pins w36/m843 t001 (w34-routine/128):
// refused Recover and DeletePostgres calls never emit AuditAllowed rows across
// service, REST, GraphQL, and MCP; successful calls emit one canonical row.
func TestDeferredAllowedWriteAuditRecoverAndDelete(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	t.Run("refused Recover emits zero allowed rows across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, cl := newService()
		seedLifecycleDB(t, cl, "dpg-rec-src", false)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}
		svc.Clock = func() time.Time { return now }

		// Blank name (400) via service, REST, GraphQL, and MCP.
		if _, err := svc.Recover(ctxAsCaller(), "dpg-rec-src", RecoverRequest{Name: ""}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Recover blank name = %v, want 400", err)
		}
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := doReqWithCtx(t, mux, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-rec-src/recover", `{"name":""}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("REST recover blank name = %d, want 400", rec.Code)
		}
		schema := newPostgresMutationSchema(t, svc)
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `mutation { recoverDatabase(id: "dpg-rec-src", name: "") { id } }`,
		})
		if len(res.Errors) == 0 {
			t.Fatal("GraphQL recoverDatabase blank name succeeded, want error")
		}
		cs := newAuthPostgresMCPClient(t, svc, ctxAsCaller())
		mcpRes, err := cs.CallTool(ctxAsCaller(), &mcp.CallToolParams{
			Name:      "recover_postgres",
			Arguments: map[string]any{"postgresId": "dpg-rec-src", "name": ""},
		})
		if err != nil {
			t.Fatalf("MCP transport error: %v", err)
		}
		if !mcpRes.IsError || !strings.Contains(mcpRes.Content[0].(*mcp.TextContent).Text, "name (the new instance) is required") {
			t.Fatalf("MCP recover_postgres blank name = %+v, want blank-name bad request", mcpRes.Content)
		}

		assertNoAllowedAudit(t, sink, "refused Recover across all surfaces")
	})

	t.Run("successful Recover emits one DatabaseCreated allowed row and no duplicate Recover row", func(t *testing.T) {
		svc, cl := newService()
		src := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "dpg-rec-ok",
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: "tea-a", core.LabelWorkspace: "tea-a"},
			},
			Spec:   appv1alpha1.DatabaseSpec{Name: "rec-ok-src", Plan: "basic-256mb", Version: "16"},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16", BackupsEnabled: true},
		}
		if err := cl.Create(context.Background(), src); err != nil {
			t.Fatal(err)
		}
		objStore := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "barmancloud.cnpg.io/v1",
				"kind":       "ObjectStore",
				"metadata":   map[string]any{"name": tenantBackupObjectStoreName, "namespace": "default"},
				"status": map[string]any{
					"serverRecoveryWindow": map[string]any{
						"dpg-rec-ok": map[string]any{
							"firstRecoverabilityPoint": now.Add(-2 * time.Hour).Format(time.RFC3339),
							"lastSuccessfulBackupTime": now.Add(-time.Hour).Format(time.RFC3339),
						},
					},
				},
			},
		}
		if err := cl.Create(context.Background(), objStore); err != nil {
			t.Fatal(err)
		}
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}
		svc.Clock = func() time.Time { return now }

		recovered, err := svc.Recover(ctxAsCaller(), "dpg-rec-ok", RecoverRequest{
			Name:       "rec-ok-copy",
			TargetTime: new(now.Add(-30 * time.Minute).Format(time.RFC3339)),
		})
		if err != nil {
			t.Fatalf("Recover success case: %v", err)
		}
		assertOneAllowedAudit(t, sink, core.AuditVerbPostgresCreated, "", core.DatabaseTarget(recovered.ID))
	})

	t.Run("refused DeletePostgres emits zero allowed rows; successful delete emits one", func(t *testing.T) {
		prot := databaseForProtection("dpg-del", "del-db", true)
		prot.Labels[core.LabelTenant] = "tea-a"
		svc, _, _ := protectedPostgresService(prot)
		sink := &webhookAuditSink{}
		svc.Audit = sink

		// 1. Protected env non-admin refusal (403).
		svc.Authz = denyWorkspaceManage{}
		if err := svc.DeletePostgres(ctxAsCaller(), "dpg-del"); !adminOnlyRefusal(err) {
			t.Fatalf("DeletePostgres non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		assertNoAllowedAudit(t, sink, "DeletePostgres protected refusal")

		// 2. Stale positive rejected by AuthorizeDatabaseFresh (403).
		svc.Authz = staleAllowChecker{}
		if err := svc.DeletePostgres(ctxAsCaller(), "dpg-del"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("DeletePostgres stale positive = %v, want 403", err)
		}
		assertNoAllowedAudit(t, sink, "DeletePostgres fresh authz refusal")

		// 3. Successful delete emits one postgres.DeletePostgres allowed row.
		svc.Authz = allowAllRelations{}
		if err := svc.DeletePostgres(ctxAsCaller(), "dpg-del"); err != nil {
			t.Fatalf("DeletePostgres admin: %v", err)
		}
		ev := assertOneAllowedAudit(t, sink, "postgres.DeletePostgres", core.RelCanCreate, core.DatabaseTarget("dpg-del"))
		if ev.TargetName != "del-db" {
			t.Errorf("TargetName = %q, want del-db", ev.TargetName)
		}
	})
}

// TestDeferredAllowedWriteAuditAcknowledgeUpgradeAndExecuteQuery pins w36/m843 t001
// (w34-routine/176): refused AcknowledgeUpgrade and ExecuteQuery(allowWrites: true)
// emit zero AuditAllowed rows; successful calls emit one (without SQL text).
func TestDeferredAllowedWriteAuditAcknowledgeUpgradeAndExecuteQuery(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	t.Run("AcknowledgeUpgrade: refused and idempotent emit zero allowed rows; real ack emits one", func(t *testing.T) {
		runRecord, _ := json.Marshal(upgradeRunRecord{
			RunID:       "upgr-finished-1",
			FromVersion: "16",
			ToVersion:   "18",
			StartedAt:   now.Add(-time.Hour).Format(time.RFC3339),
		})
		inProgRecord, _ := json.Marshal(upgradeRunRecord{
			RunID:       "upgr-running-1",
			FromVersion: "16",
			ToVersion:   "18",
			StartedAt:   now.Add(-time.Minute).Format(time.RFC3339),
		})
		dbFinished := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "dpg-ack-done",
				Namespace:   "default",
				Labels:      map[string]string{core.LabelTenant: "tea-a"},
				Annotations: map[string]string{annotationUpgradeRun: string(runRecord)},
			},
			Spec:   appv1alpha1.DatabaseSpec{Name: "ack-done", Plan: "free", Version: "18"},
			Status: appv1alpha1.DatabaseStatus{CurrentVersion: "18"},
		}
		dbRunning := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "dpg-ack-run",
				Namespace:   "default",
				Labels:      map[string]string{core.LabelTenant: "tea-a"},
				Annotations: map[string]string{annotationUpgradeRun: string(inProgRecord)},
			},
			Spec:   appv1alpha1.DatabaseSpec{Name: "ack-run", Plan: "free", Version: "18"},
			Status: appv1alpha1.DatabaseStatus{CurrentVersion: "16"},
		}
		svc, _ := newService(dbFinished, dbRunning)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}

		// 404 unknown runId via GraphQL and service.
		schema := newPostgresMutationSchema(t, svc)
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `mutation { acknowledgeDatabaseUpgrade(id: "dpg-ack-done", runId: "upgr-nonexistent") { id } }`,
		})
		if len(res.Errors) == 0 {
			t.Fatal("acknowledgeDatabaseUpgrade unknown runId succeeded, want 404")
		}
		// 409 in-progress run.
		if _, err := svc.AcknowledgeUpgrade(ctxAsCaller(), "dpg-ack-run", "upgr-running-1"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("AcknowledgeUpgrade in-progress = %v, want 409", err)
		}
		assertNoAllowedAudit(t, sink, "refused AcknowledgeUpgrade")

		// Real acknowledge emits one postgres.AcknowledgeUpgrade row.
		if _, err := svc.AcknowledgeUpgrade(ctxAsCaller(), "dpg-ack-done", "upgr-finished-1"); err != nil {
			t.Fatalf("AcknowledgeUpgrade finished: %v", err)
		}
		assertOneAllowedAudit(t, sink, "postgres.AcknowledgeUpgrade", core.RelCanCreate, core.DatabaseTarget("dpg-ack-done"))

		// Idempotent second acknowledge emits zero additional rows.
		sink.events = nil
		if _, err := svc.AcknowledgeUpgrade(ctxAsCaller(), "dpg-ack-done", "upgr-finished-1"); err != nil {
			t.Fatalf("AcknowledgeUpgrade idempotent: %v", err)
		}
		assertNoAllowedAudit(t, sink, "idempotent AcknowledgeUpgrade")
	})

	t.Run("ExecuteQuery(allowWrites: true): refusals emit zero allowed rows; success emits one without SQL text", func(t *testing.T) {
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "dpg-sql",
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: "tea-a", core.LabelEnvironment: "env-production"},
			},
			Spec:   appv1alpha1.DatabaseSpec{Name: "sql-db", Plan: "free"},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
		}
		sec := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-sql-app", Namespace: "default"},
			Data:       map[string][]byte{"uri": []byte("postgres://u:p@host:5432/db")},
		}
		svc, _, _ := protectedPostgresService(db, sec)
		sink := &webhookAuditSink{}
		svc.Audit = sink

		// 1. Protected env non-admin refusal (403).
		svc.Authz = denyWorkspaceManage{}
		if _, err := svc.ExecuteQuery(ctxAsCaller(), "dpg-sql", "DELETE FROM t", true); !adminOnlyRefusal(err) {
			t.Fatalf("ExecuteQuery(allowWrites) non-admin on protected env = %v, want 403", err)
		}
		assertNoAllowedAudit(t, sink, "ExecuteQuery protected refusal")

		// 2. Empty SQL (400) via REST and service.
		svc.Authz = allowAllRelations{}
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := doReqWithCtx(t, mux, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-sql/query", `{"sql":"","allowWrites":true}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("REST empty SQL = %d, want 400", rec.Code)
		}
		assertNoAllowedAudit(t, sink, "ExecuteQuery empty SQL")

		// 3. SQL execution error (400).
		svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
			return QueryResult{}, fmt.Errorf("%w: syntax error", core.ErrBadRequest)
		}
		if _, err := svc.ExecuteQuery(ctxAsCaller(), "dpg-sql", "BROKEN SQL", true); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("ExecuteQuery syntax error = %v, want 400", err)
		}
		assertNoAllowedAudit(t, sink, "ExecuteQuery SQL error")

		// 4. Successful write query emits one postgres.ExecuteQuery row with no SQL text.
		const secretSQL = "UPDATE accounts SET pin = 'SECRET_SQL_TOKEN_999' WHERE id = 1"
		svc.queryExecutor = func(_ context.Context, _, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
			if readOnly {
				t.Error("expected readOnly=false for allowWrites=true")
			}
			return QueryResult{Columns: []string{"ok"}, Rows: [][]any{{1}}}, nil
		}
		if _, err := svc.ExecuteQuery(ctxAsCaller(), "dpg-sql", secretSQL, true); err != nil {
			t.Fatalf("ExecuteQuery write success: %v", err)
		}
		ev := assertOneAllowedAudit(t, sink, "postgres.ExecuteQuery", core.RelCanCreate, core.DatabaseTarget("dpg-sql"))
		raw, _ := json.Marshal(ev)
		if strings.Contains(string(raw), "SECRET_SQL_TOKEN_999") {
			t.Fatalf("audit row must never contain SQL text: %s", raw)
		}
	})
}

// A refused resume of a Postgres the platform suspended, an expired free one
// or one under a billing lock, records no postgres.Resume row, so no
// suspender_removed event reads a resumption that never happened (w37/m1013).
func TestRefusedResumeOfAPlatformSuspensionRecordsNoEvent(t *testing.T) {
	expiresAt := FreeExpiryRollout.Add(FreeLifetime)
	for _, c := range []struct {
		name    string
		billing bool
	}{{"free-plan expiry", false}, {"billing lock", true}} {
		t.Run(c.name, func(t *testing.T) {
			db := databaseForProtection("dpg-refused", "refused", false)
			db.CreationTimestamp = metav1.NewTime(FreeExpiryRollout)
			db.Labels[core.LabelTenant] = "tea-a"
			db.Spec.Suspended = true
			db.Annotations = map[string]string{
				annotationFreeExpiry:          "expired@" + expiresAt.Format(time.RFC3339),
				annotationFreeExpirySuspended: "true",
			}
			svc, _, _ := protectedPostgresService(db)
			sink := &webhookAuditSink{}
			svc.Audit = sink
			svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
			if c.billing {
				svc.Billing = &refusingBillingGate{}
			}
			if _, err := svc.Resume(ctxAs("user-a"), db.Name); err == nil {
				t.Fatal("the resume was not refused")
			}
			assertNoAllowedAudit(t, sink, "refused resume")
		})
	}
}
