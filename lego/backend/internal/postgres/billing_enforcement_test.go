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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type stubBillingGate struct {
	enforced map[string]bool
}

func (g *stubBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	if g.enforced[workspaceID] {
		return core.ErrBillingEnforced
	}
	return nil
}

// TestBillingEnforcementBlocksExportFailoverAndPoolerEnable verifies w36/m842
// t003: delinquent workspaces under billing enforcement receive 409
// BILLING_ENFORCED on CreateExport, Failover, and enabling connectionPool:
// "pgbouncer" across REST, MCP, and GraphQL, while disabling pooling
// ("none") and non-enforced workspaces continue to succeed.
func TestBillingEnforcementBlocksExportFailoverAndPoolerEnable(t *testing.T) {
	const enforcedWS = "tea-delinquent"
	const healthyWS = "tea-healthy"

	makeDB := func(name, ws string, pooler, ha bool) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: ws},
			},
			Spec: appv1alpha1.DatabaseSpec{
				Name:             name,
				Plan:             "1c-2g",
				Pooler:           pooler,
				HighAvailability: ha,
			},
			Status: appv1alpha1.DatabaseStatus{
				Phase:                   appv1alpha1.DBPhaseReady,
				BackupsEnabled:          true,
				HighAvailabilityEnabled: ha,
			},
		}
	}

	dbEnforced := makeDB("dpg-enforced", enforcedWS, false, true)
	dbEnforcedPooled := makeDB("dpg-enforced-pooled", enforcedWS, true, false)
	dbHealthy := makeDB("dpg-healthy", healthyWS, false, true)

	svc, cl := newService(dbEnforced, dbEnforcedPooled, dbHealthy)
	svc.Billing = &stubBillingGate{enforced: map[string]bool{enforcedWS: true}}
	sink := &webhookAuditSink{}
	svc.Audit = sink

	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	assertRESTBillingEnforced := func(t *testing.T, method, path, body string) {
		t.Helper()
		w := serveREST(svc, method, path, body)
		if w.Code != http.StatusConflict {
			t.Fatalf("%s %s => %d, want 409: %s", method, path, w.Code, w.Body.String())
		}
		var out struct{ Code string }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Code != "BILLING_ENFORCED" {
			t.Fatalf("%s %s code = %q (body=%s), want BILLING_ENFORCED", method, path, out.Code, w.Body.String())
		}
	}

	assertMCPBillingEnforced := func(t *testing.T, tool string, args map[string]any) {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s transport err: %v", tool, err)
		}
		if !res.IsError {
			t.Fatalf("MCP %s succeeded, want BILLING_ENFORCED error: %+v", tool, res)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(text, "BILLING_ENFORCED") {
			t.Fatalf("MCP %s error = %q, want BILLING_ENFORCED", tool, text)
		}
	}

	assertGQLBillingEnforced := func(t *testing.T, query string) {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
		if len(res.Errors) != 1 {
			t.Fatalf("GraphQL %s errors = %+v, want 1 BILLING_ENFORCED", query, res.Errors)
		}
		if code, _ := res.Errors[0].Extensions["code"].(string); code != "BILLING_ENFORCED" {
			t.Fatalf("GraphQL %s code = %q, want BILLING_ENFORCED", query, code)
		}
	}

	t.Run("CreateExport blocked under billing enforcement across REST, MCP, GraphQL", func(t *testing.T) {
		if _, err := svc.CreateExport(context.Background(), dbEnforced.Name); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("CreateExport err = %v, want ErrBillingEnforced", err)
		}
		assertRESTBillingEnforced(t, http.MethodPost, "/v1/postgres/dpg-enforced/export", "")
		assertMCPBillingEnforced(t, "create_postgres_export", map[string]any{"postgresId": "dpg-enforced"})
		assertGQLBillingEnforced(t, `mutation { createDatabaseExport(id: "dpg-enforced") { id } }`)
		if got := getDatabase(t, cl, "dpg-enforced"); len(got.Spec.Exports) != 0 {
			t.Fatalf("enforced CreateExport mutated spec.exports: %+v", got.Spec.Exports)
		}
		if len(sink.events) != 0 {
			t.Fatalf("enforced CreateExport emitted events: %+v", sink.events)
		}
	})

	t.Run("Failover blocked under billing enforcement across REST, MCP, GraphQL", func(t *testing.T) {
		if err := svc.Failover(context.Background(), dbEnforced.Name); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("Failover err = %v, want ErrBillingEnforced", err)
		}
		assertRESTBillingEnforced(t, http.MethodPost, "/v1/postgres/dpg-enforced/failover", "")
		assertMCPBillingEnforced(t, "failover_postgres", map[string]any{"postgresId": "dpg-enforced"})
		assertGQLBillingEnforced(t, `mutation { failoverDatabase(id: "dpg-enforced") }`)
		if got := getDatabase(t, cl, "dpg-enforced"); got.Spec.FailoverAt != "" {
			t.Fatalf("enforced Failover stamped spec.failoverAt = %q", got.Spec.FailoverAt)
		}
	})

	t.Run("enabling connectionPool pgbouncer blocked under billing enforcement across REST, MCP, GraphQL", func(t *testing.T) {
		on := true
		if _, err := svc.UpdatePostgres(context.Background(), dbEnforced.Name, PostgresPatch{Pooler: &on}); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("UpdatePostgres(Pooler=true) err = %v, want ErrBillingEnforced", err)
		}
		assertRESTBillingEnforced(t, http.MethodPatch, "/v1/postgres/dpg-enforced", `{"connectionPool":"pgbouncer"}`)
		assertMCPBillingEnforced(t, "update_postgres", map[string]any{"postgresId": "dpg-enforced", "connectionPool": "pgbouncer"})
		assertGQLBillingEnforced(t, `mutation { updateDatabaseConnectionPool(id: "dpg-enforced", connectionPool: "pgbouncer") { id } }`)
		if got := getDatabase(t, cl, "dpg-enforced"); got.Spec.Pooler {
			t.Fatalf("enforced pooler enable flipped spec.pooler to true")
		}
	})

	t.Run("disabling connectionPool none still allowed under billing enforcement", func(t *testing.T) {
		off := false
		if _, err := svc.UpdatePostgres(context.Background(), dbEnforcedPooled.Name, PostgresPatch{Pooler: &off}); err != nil {
			t.Fatalf("disabling pooler under enforcement failed: %v", err)
		}
		if got := getDatabase(t, cl, dbEnforcedPooled.Name); got.Spec.Pooler {
			t.Fatalf("spec.pooler = true, want false")
		}
	})

	// A PATCH that changes nothing answers the current view without the
	// billing gates: the gates hold transitions, not the naming of the
	// state already in effect — the pooler-enable guard already reads
	// that way (enabling an enabled pooler is not held), as Key Value's
	// candidate-diff dunning check and the suspend/resume no-op do.
	// A genuine transition under enforcement stays refused.
	t.Run("no-op patches skip the billing gates", func(t *testing.T) {
		db := makeDB("dpg-noop", enforcedWS, true, false)
		db.Spec.Plan = "basic-1gb"
		db.Spec.StorageGB = 10
		db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "r1"}}
		svcNoop, clNoop := newService(db)
		svcNoop.Billing = &stubBillingGate{enforced: map[string]bool{enforcedWS: true}}
		sinkNoop := &webhookAuditSink{}
		svcNoop.Audit = sinkNoop

		samePlan := "basic-1gb"
		aliasPlan := "0.5c-1g"
		sameDisk := int32(10)
		off := false
		replicas := []ReadReplicaInput{{Name: "r1"}}
		for name, patch := range map[string]PostgresPatch{
			"same plan":          {Plan: &samePlan},
			"same plan by alias": {Plan: &aliasPlan},
			"same disk size":     {DiskSizeGB: &sameDisk},
			"same HA flag":       {EnableHighAvailability: &off},
			"same replicas":      {ReadReplicas: &replicas},
			"pooler already on":  {Pooler: &db.Spec.Pooler},
		} {
			if _, err := svcNoop.UpdatePostgres(context.Background(), db.Name, patch); err != nil {
				t.Errorf("%s: UpdatePostgres under enforcement = %v, want the current view", name, err)
			}
		}
		if got := getDatabase(t, clNoop, db.Name); got.Spec.Plan != "basic-1gb" || !got.Spec.Pooler {
			t.Fatalf("no-op patches mutated spec: %+v", got.Spec)
		}
		if len(sinkNoop.events) != 0 {
			t.Fatalf("no-op patches emitted events: %+v", sinkNoop.events)
		}

		bigger := "pro-4gb"
		if _, err := svcNoop.UpdatePostgres(context.Background(), db.Name, PostgresPatch{Plan: &bigger}); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("plan change under enforcement = %v, want ErrBillingEnforced", err)
		}
		grow := int32(20)
		if _, err := svcNoop.UpdatePostgres(context.Background(), db.Name, PostgresPatch{DiskSizeGB: &grow}); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("disk grow under enforcement = %v, want ErrBillingEnforced", err)
		}
	})

	t.Run("healthy workspace succeeds on CreateExport, Failover, and enabling connectionPool", func(t *testing.T) {
		if _, err := svc.CreateExport(context.Background(), dbHealthy.Name); err != nil {
			t.Fatalf("healthy CreateExport: %v", err)
		}
		if err := svc.Failover(context.Background(), dbHealthy.Name); err != nil {
			t.Fatalf("healthy Failover: %v", err)
		}
		on := true
		if _, err := svc.UpdatePostgres(context.Background(), dbHealthy.Name, PostgresPatch{Pooler: &on}); err != nil {
			t.Fatalf("healthy enable pooler: %v", err)
		}
		got := getDatabase(t, cl, dbHealthy.Name)
		if len(got.Spec.Exports) != 1 || got.Spec.FailoverAt == "" || !got.Spec.Pooler {
			t.Fatalf("healthy mutations did not apply: exports=%d failoverAt=%q pooler=%v", len(got.Spec.Exports), got.Spec.FailoverAt, got.Spec.Pooler)
		}
	})
}
