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
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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

type countingBillingGate struct {
	enforced map[string]bool
	calls    int
}

func (g *countingBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls++
	if g.enforced[workspaceID] {
		return core.ErrBillingEnforced
	}
	return nil
}

// TestInvalidPostgresPatchMeetsNoBillingGate: pure patch admission — the
// storage step and 6-hour wait, and the plan-capacity rules admission
// judges a patch against (disk autoscaling, read replicas stranded by a
// plan change) — answers before the dunning and plan-billing gates, so an
// invalid billed PATCH is its own refusal on its merits under enforcement,
// never the 409 billing refusal, and never consults the gate for a request
// that could never write. A valid billed PATCH still meets the gate exactly
// once. The stateful checks that need a lookup (the one-free rule, name
// availability) stay behind the gates, as the domain claim checks do.
func TestInvalidPostgresPatchMeetsNoBillingGate(t *testing.T) {
	const enforcedWS = "tea-delinquent"

	int32p := func(v int32) *int32 { return &v }
	boolp := func(v bool) *bool { return &v }
	strp := func(v string) *string { return &v }

	makeDB := func(name string, spec appv1alpha1.DatabaseSpec) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: enforcedWS},
			},
			Spec:   spec,
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
		}
	}

	invalid := []struct {
		name     string
		db       *appv1alpha1.Database
		patch    PostgresPatch
		wantCode string
	}{
		{
			name:     "off-step disk increase",
			db:       makeDB("dpg-step", appv1alpha1.DatabaseSpec{Name: "dpg-step", Plan: "basic-256mb", StorageGB: 10}),
			patch:    PostgresPatch{DiskSizeGB: int32p(12)},
			wantCode: "POSTGRES_STORAGE_STEP_INVALID",
		},
		{
			name: "disk increase inside the 6-hour wait",
			db: func() *appv1alpha1.Database {
				db := makeDB("dpg-soon", appv1alpha1.DatabaseSpec{Name: "dpg-soon", Plan: "basic-256mb", StorageGB: 10})
				db.Annotations = map[string]string{
					appv1alpha1.AnnotationStorageIncreasedAt: storageRulesNow.Add(-time.Hour).Format(time.RFC3339),
				}
				return db
			}(),
			patch:    PostgresPatch{DiskSizeGB: int32p(15)},
			wantCode: "POSTGRES_STORAGE_INCREASE_TOO_SOON",
		},
		{
			name:     "disk autoscaling on the free plan",
			db:       makeDB("dpg-free", appv1alpha1.DatabaseSpec{Name: "dpg-free", Plan: "free", StorageGB: 1}),
			patch:    PostgresPatch{EnableDiskAutoscaling: boolp(true)},
			wantCode: "POSTGRES_DISK_AUTOSCALING_PLAN_UNSUPPORTED",
		},
		{
			name: "plan change stranding read replicas",
			db: makeDB("dpg-replicas", appv1alpha1.DatabaseSpec{
				Name: "dpg-replicas", Plan: "1c-2g", StorageGB: 10,
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "r1"}},
			}),
			patch:    PostgresPatch{Plan: strp("basic-256mb")},
			wantCode: "POSTGRES_READ_REPLICA_PLAN_UNSUPPORTED",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(tc.db)
			svc.Clock = func() time.Time { return storageRulesNow }
			gate := &countingBillingGate{enforced: map[string]bool{enforcedWS: true}}
			svc.Billing = gate
			_, err := svc.UpdatePostgres(context.Background(), tc.db.Name, tc.patch)
			if err == nil {
				t.Fatalf("invalid patch under enforcement succeeded, want %s", tc.wantCode)
			}
			if errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("%s under enforcement = %v, want the admission refusal %s", tc.name, err, tc.wantCode)
			}
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != tc.wantCode {
				t.Fatalf("%s under enforcement = %v, want coded %s", tc.name, err, tc.wantCode)
			}
			if gate.calls != 0 {
				t.Fatalf("%s consulted the billing gate %d times, want 0", tc.name, gate.calls)
			}
		})
	}

	t.Run("valid billed patches still meet the gate exactly once", func(t *testing.T) {
		for name, tc := range map[string]struct {
			db    *appv1alpha1.Database
			patch PostgresPatch
		}{
			"disk grow": {
				db:    makeDB("dpg-grow", appv1alpha1.DatabaseSpec{Name: "dpg-grow", Plan: "basic-256mb", StorageGB: 10}),
				patch: PostgresPatch{DiskSizeGB: int32p(15)},
			},
			"plan change": {
				db:    makeDB("dpg-plan", appv1alpha1.DatabaseSpec{Name: "dpg-plan", Plan: "1c-2g", StorageGB: 10}),
				patch: PostgresPatch{Plan: strp("pro-4gb")},
			},
		} {
			svc, _ := newService(tc.db)
			svc.Clock = func() time.Time { return storageRulesNow }
			gate := &countingBillingGate{enforced: map[string]bool{enforcedWS: true}}
			svc.Billing = gate
			if _, err := svc.UpdatePostgres(context.Background(), tc.db.Name, tc.patch); !errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("%s under enforcement = %v, want ErrBillingEnforced", name, err)
			}
			if gate.calls != 1 {
				t.Fatalf("%s consulted the billing gate %d times, want 1", name, gate.calls)
			}
		}
	})
}

// TestInvalidVersionPatchMeetsNoBillingGate: the I/O-free version-target
// prefix checkVersionUpgradeTarget — unknown-target rules aside (patch
// validation already refuses an unknown major), a downgrade, a suspended
// database, a retarget during a running upgrade, an unobserved current
// version, and a target outside the in-place floor/ceiling — is a pure
// function of the fetched database and the patch, like the patch admission
// above. It answers before the billing gates on both the PATCH and the
// SetVersion surfaces (SetVersion delegates to checkUpdate), so an invalid
// version change is its own refusal under enforcement, never the 409
// billing refusal, and never consults the gate. The version checks that
// need a lookup (the upgrade-backup requirement, extensions, logical
// slots) stay behind the gates with validateVersionUpgrade. A valid
// upgrade still meets the gate exactly once.
func TestInvalidVersionPatchMeetsNoBillingGate(t *testing.T) {
	const enforcedWS = "tea-delinquent"

	strp := func(v string) *string { return &v }

	makeDB := func(name, specVersion, currentVersion string, mutate func(*appv1alpha1.Database)) *appv1alpha1.Database {
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "default",
				Labels:    map[string]string{core.LabelTenant: enforcedWS},
			},
			Spec:   appv1alpha1.DatabaseSpec{Name: name, Plan: "basic-256mb", Version: specVersion},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: currentVersion},
		}
		if mutate != nil {
			mutate(db)
		}
		return db
	}

	invalid := []struct {
		name     string
		db       *appv1alpha1.Database
		patch    PostgresPatch
		viaSet   bool
		target   string
		wantCode string
	}{
		{
			name:     "downgrade",
			db:       makeDB("dpg-ver-down", "16", "16", nil),
			patch:    PostgresPatch{Version: strp("15")},
			wantCode: "POSTGRES_VERSION_NOT_NEWER",
		},
		{
			name:     "below the in-place floor",
			db:       makeDB("dpg-ver-floor", "14", "14", nil),
			patch:    PostgresPatch{Version: strp("15")},
			wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED",
		},
		{
			name:     "above the in-place ceiling",
			db:       makeDB("dpg-ver-ceil", "18", "18", nil),
			patch:    PostgresPatch{Version: strp("19")},
			wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED",
		},
		{
			name: "suspended database",
			db: makeDB("dpg-ver-susp", "16", "16", func(db *appv1alpha1.Database) {
				db.Spec.Suspended = true
			}),
			patch:    PostgresPatch{Version: strp("17")},
			wantCode: "POSTGRES_SUSPENDED",
		},
		{
			name:     "retarget during a running upgrade",
			db:       makeDB("dpg-ver-pend", "17", "16", nil),
			patch:    PostgresPatch{Version: strp("18")},
			wantCode: "POSTGRES_UPGRADE_IN_PROGRESS",
		},
		{
			name:     "unobserved current version",
			db:       makeDB("dpg-ver-unobs", "16", "", nil),
			patch:    PostgresPatch{Version: strp("17")},
			wantCode: "POSTGRES_VERSION_NOT_OBSERVED",
		},
		{
			name:     "downgrade via SetVersion",
			db:       makeDB("dpg-ver-set", "16", "16", nil),
			viaSet:   true,
			target:   "15",
			wantCode: "POSTGRES_VERSION_NOT_NEWER",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(tc.db)
			gate := &countingBillingGate{enforced: map[string]bool{enforcedWS: true}}
			svc.Billing = gate
			var err error
			if tc.viaSet {
				_, err = svc.SetVersion(context.Background(), tc.db.Name, tc.target)
			} else {
				_, err = svc.UpdatePostgres(context.Background(), tc.db.Name, tc.patch)
			}
			if err == nil {
				t.Fatalf("%s under enforcement succeeded, want %s", tc.name, tc.wantCode)
			}
			if errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("%s under enforcement = %v, want the version refusal %s", tc.name, err, tc.wantCode)
			}
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != tc.wantCode {
				t.Fatalf("%s under enforcement = %v, want coded %s", tc.name, err, tc.wantCode)
			}
			if gate.calls != 0 {
				t.Fatalf("%s consulted the billing gate %d times, want 0", tc.name, gate.calls)
			}
		})
	}

	t.Run("valid version patches still meet the gate exactly once", func(t *testing.T) {
		for name, tc := range map[string]struct {
			db     *appv1alpha1.Database
			patch  PostgresPatch
			viaSet bool
			target string
		}{
			"upgrade via PATCH": {
				db:    makeDB("dpg-ver-ok", "16", "16", nil),
				patch: PostgresPatch{Version: strp("17")},
			},
			"upgrade via SetVersion": {
				db:     makeDB("dpg-ver-okset", "16", "16", nil),
				viaSet: true,
				target: "17",
			},
		} {
			svc, _ := newService(tc.db)
			gate := &countingBillingGate{enforced: map[string]bool{enforcedWS: true}}
			svc.Billing = gate
			var err error
			if tc.viaSet {
				_, err = svc.SetVersion(context.Background(), tc.db.Name, tc.target)
			} else {
				_, err = svc.UpdatePostgres(context.Background(), tc.db.Name, tc.patch)
			}
			if !errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("%s under enforcement = %v, want ErrBillingEnforced", name, err)
			}
			if gate.calls != 1 {
				t.Fatalf("%s consulted the billing gate %d times, want 1", name, gate.calls)
			}
		}
	})
}

// TestBillingEnforcementAllowsAddOnSheddingAndFreeDowngrade (w5/m1058): a
// workspace under billing enforcement can still shed what it pays for —
// turn high availability, disk autoscaling or the pooler off, remove some or
// all read replicas, re-send its disk size, and move a database onto free —
// on REST, GraphQL and MCP, while every change that adds to the bill stays
// 409 BILLING_ENFORCED and writes nothing. The free plan's one-instance rule
// and the all-plans payment rule still hold for a move onto free.
func TestBillingEnforcementAllowsAddOnSheddingAndFreeDowngrade(t *testing.T) {
	const enforcedWS = "tea-delinquent"
	makeDB := func(name string, mutate func(*appv1alpha1.DatabaseSpec)) *appv1alpha1.Database {
		spec := appv1alpha1.DatabaseSpec{Name: name, Plan: "1c-2g", StorageGB: 10, Version: "16"}
		mutate(&spec)
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{core.LabelTenant: enforcedWS}},
			Spec:       spec,
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16",
				HighAvailabilityEnabled: spec.HighAvailability},
		}
	}
	replicas := func(names ...string) []appv1alpha1.DatabaseReadReplica {
		out := make([]appv1alpha1.DatabaseReadReplica, len(names))
		for i, name := range names {
			out[i].Name = name
		}
		return out
	}
	loaded := makeDB("dpg-loaded", func(s *appv1alpha1.DatabaseSpec) {
		s.HighAvailability, s.DiskAutoscaling, s.Pooler, s.ReadReplicas = true, true, true, replicas("a", "b", "c")
	})
	lean := makeDB("dpg-lean", func(s *appv1alpha1.DatabaseSpec) { s.ReadReplicas = replicas("a") })
	smallREST := makeDB("dpg-small-rest", func(s *appv1alpha1.DatabaseSpec) {
		s.Plan, s.StorageGB, s.DiskAutoscaling, s.Pooler = "basic-256mb", 1, true, true
	})
	smallGQL := makeDB("dpg-small-gql", func(s *appv1alpha1.DatabaseSpec) { s.Plan, s.StorageGB = "basic-256mb", 1 })
	smallUpgrade := makeDB("dpg-small-upgrade", func(s *appv1alpha1.DatabaseSpec) { s.Plan, s.StorageGB = "basic-256mb", 1 })
	svc, cl := newService(loaded, lean, smallREST, smallGQL, smallUpgrade)
	svc.Billing = &stubBillingGate{enforced: map[string]bool{enforcedWS: true}}
	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	rest := func(t *testing.T, id, body string) (int, string) {
		t.Helper()
		w := serveREST(svc, http.MethodPatch, "/v1/postgres/"+id, body)
		var out struct{ Code string }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out.Code
	}
	mcpCall := func(t *testing.T, args map[string]any) string {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_postgres", Arguments: args})
		if err != nil {
			t.Fatalf("MCP update_postgres %v: %v", args, err)
		}
		if !res.IsError {
			return ""
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	gql := func(t *testing.T, query string) string {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
		if len(res.Errors) == 0 {
			return ""
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return code
	}

	t.Run("each paid add-on sheds", func(t *testing.T) {
		// Re-sending HA on, as a full-form client does, changes nothing.
		if code, _ := rest(t, loaded.Name, `{"enableHighAvailability":true}`); code != http.StatusOK || !getDatabase(t, cl, loaded.Name).Spec.HighAvailability {
			t.Fatalf("REST HA on echoed => %d, want 200 and HA still on", code)
		}
		if code, _ := rest(t, loaded.Name, `{"enableHighAvailability":false}`); code != http.StatusOK {
			t.Fatalf("REST HA off => %d, want 200", code)
		}
		if msg := mcpCall(t, map[string]any{"postgresId": loaded.Name, "enableDiskAutoscaling": false}); msg != "" {
			t.Fatalf("MCP disk autoscaling off => %s", msg)
		}
		if code := gql(t, `mutation { setDatabaseReadReplicas(id: "dpg-loaded", readReplicas: [{name: "c"}, {name: "a"}]) { id } }`); code != "" {
			t.Fatalf("GraphQL replica subset => %s", code)
		}
		if got := getDatabase(t, cl, loaded.Name).Spec.ReadReplicas; !slices.Equal(replicaNames(got), []string{"c", "a"}) {
			t.Fatalf("replicas after the subset = %v, want [c a]", got)
		}
		if code, _ := rest(t, loaded.Name, `{"readReplicas":[]}`); code != http.StatusOK {
			t.Fatalf("REST remove every replica => %d, want 200", code)
		}
		if msg := mcpCall(t, map[string]any{"postgresId": loaded.Name, "connectionPool": "none"}); msg != "" {
			t.Fatalf("MCP pooler off => %s", msg)
		}
		// A full-form client re-sends what it read, the disk size included.
		if code, _ := rest(t, loaded.Name, `{"diskSizeGB":10,"enableHighAvailability":false,"enableDiskAutoscaling":false,"connectionPool":"none","readReplicas":[]}`); code != http.StatusOK {
			t.Fatalf("REST full-form echo => %d, want 200", code)
		}
		got := getDatabase(t, cl, loaded.Name).Spec
		if got.HighAvailability || got.DiskAutoscaling || got.Pooler || len(got.ReadReplicas) != 0 || got.StorageGB != 10 || got.Plan != "1c-2g" {
			t.Fatalf("spec after shedding = %+v, want every add-on off on the same plan and disk", got)
		}
	})

	t.Run("every addition stays refused", func(t *testing.T) {
		before := getDatabase(t, cl, lean.Name).Spec
		for name, body := range map[string]string{
			"HA on":            `{"enableHighAvailability":true}`,
			"replica renamed":  `{"readReplicas":[{"name":"z"}]}`,
			"replica added":    `{"readReplicas":[{"name":"a"},{"name":"b"}]}`,
			"disk grown":       `{"diskSizeGB":15}`,
			"pooler on":        `{"connectionPool":"pgbouncer"}`,
			"autoscaling on":   `{"enableDiskAutoscaling":true}`,
			"shed and add one": `{"enableHighAvailability":false,"readReplicas":[{"name":"b"}]}`,
		} {
			if code, coded := rest(t, lean.Name, body); code != http.StatusConflict || coded != "BILLING_ENFORCED" {
				t.Errorf("REST %s => %d %s, want 409 BILLING_ENFORCED", name, code, coded)
			}
		}
		if msg := mcpCall(t, map[string]any{"postgresId": lean.Name, "enableHighAvailability": true}); !strings.Contains(msg, "BILLING_ENFORCED") {
			t.Errorf("MCP HA on => %q, want BILLING_ENFORCED", msg)
		}
		if msg := mcpCall(t, map[string]any{"postgresId": lean.Name, "readReplicas": []map[string]any{{"name": "a"}, {"name": "b"}}}); !strings.Contains(msg, "BILLING_ENFORCED") {
			t.Errorf("MCP replica added => %q, want BILLING_ENFORCED", msg)
		}
		if code := gql(t, `mutation { setDatabaseReadReplicas(id: "dpg-lean", readReplicas: [{name: "z"}]) { id } }`); code != "BILLING_ENFORCED" {
			t.Errorf("GraphQL replica renamed => %q, want BILLING_ENFORCED", code)
		}
		if code := gql(t, `mutation { updateDatabaseDiskAutoscaling(id: "dpg-lean", enabled: true) { id } }`); code != "BILLING_ENFORCED" {
			t.Errorf("GraphQL autoscaling on => %q, want BILLING_ENFORCED", code)
		}
		if code := gql(t, `mutation { updateDatabasePlan(id: "dpg-lean", plan: "pro-4gb") { id } }`); code != "BILLING_ENFORCED" {
			t.Errorf("GraphQL paid plan change => %q, want BILLING_ENFORCED", code)
		}
		// Onto free, but with a major upgrade: the addition holds it.
		if code, coded := rest(t, smallUpgrade.Name, `{"plan":"free","version":"17"}`); code != http.StatusConflict || coded != "BILLING_ENFORCED" {
			t.Errorf("REST free plus an upgrade => %d %s, want 409 BILLING_ENFORCED", code, coded)
		}
		if after := getDatabase(t, cl, lean.Name).Spec; !reflect.DeepEqual(before, after) {
			t.Fatalf("refused additions wrote the spec: %+v, want %+v", after, before)
		}
		if got := getDatabase(t, cl, smallUpgrade.Name).Spec; got.Plan != "basic-256mb" || got.Version != "16" {
			t.Fatalf("refused free-plus-upgrade wrote plan %q version %q", got.Plan, got.Version)
		}
	})

	t.Run("a paid database moves onto free in one PATCH", func(t *testing.T) {
		if code, _ := rest(t, smallREST.Name, `{"plan":"free","enableDiskAutoscaling":false,"connectionPool":"none","diskSizeGB":1}`); code != http.StatusOK {
			t.Fatalf("REST downgrade to free => %d, want 200", code)
		}
		if got := getDatabase(t, cl, smallREST.Name).Spec; got.Plan != "free" || got.DiskAutoscaling || got.Pooler {
			t.Fatalf("spec after the downgrade = %+v, want free with no add-ons", got)
		}
		// The workspace holds its one free database now.
		if code := gql(t, `mutation { updateDatabasePlan(id: "dpg-small-gql", plan: "free") { id } }`); code != core.FreeInstanceLimitCode {
			t.Fatalf("GraphQL second free => %q, want %s", code, core.FreeInstanceLimitCode)
		}
	})

	t.Run("updateDatabasePlan moves onto free, under the all-plans payment rule", func(t *testing.T) {
		db := makeDB("dpg-solo", func(s *appv1alpha1.DatabaseSpec) { s.Plan, s.StorageGB = "basic-256mb", 1 })
		solo, soloCl := newService(db)
		solo.Billing = &stubBillingGate{enforced: map[string]bool{enforcedWS: true}}
		gate := &switchablePaymentGate{}
		solo.Payment, solo.PaymentAllPlans = gate, true
		if _, err := solo.SetPlan(context.Background(), db.Name, "free"); errorCode(err) != "PAYMENT_REQUIRED" {
			t.Fatalf("SetPlan free with no payment method => %v, want PAYMENT_REQUIRED", err)
		}
		gate.bound = true
		if _, err := solo.SetPlan(context.Background(), db.Name, "free"); err != nil {
			t.Fatalf("SetPlan free under enforcement => %v, want admitted", err)
		}
		if got := getDatabase(t, soloCl, db.Name).Spec.Plan; got != "free" {
			t.Fatalf("plan after SetPlan = %q, want free", got)
		}
	})
}

// TestRepeatedReplicaNameIsRefused: a replica set naming one replica twice is
// written as asked, so admission refuses it, rather than read as the current
// set and answered as a no-op.
func TestRepeatedReplicaNameIsRefused(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-dup", Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-healthy"}},
		Spec: appv1alpha1.DatabaseSpec{Name: "dpg-dup", Plan: "1c-2g", StorageGB: 10,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
		Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	svc, cl := newService(db)
	repeated := []ReadReplicaInput{{Name: "a"}, {Name: "a"}}
	if _, err := svc.UpdatePostgres(context.Background(), db.Name, PostgresPatch{ReadReplicas: &repeated}); errorCode(err) != "POSTGRES_READ_REPLICA_NAME_DUPLICATE" {
		t.Fatalf("repeated replica name => %v, want POSTGRES_READ_REPLICA_NAME_DUPLICATE", err)
	}
	if got := getDatabase(t, cl, db.Name).Spec.ReadReplicas; len(got) != 2 {
		t.Fatalf("refused replica set wrote %v", got)
	}
}

// TestDunningHolds pins the rule a Blueprint sync judges each database it
// changes with under enforcement (w5/229), the one checkUpdateFields gates a
// PATCH with: what adds to the bill holds, what sheds or keeps it passes.
func TestDunningHolds(t *testing.T) {
	live := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{
		Plan: "pro-4gb", Version: "16", StorageGB: 20, HighAvailability: true,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east"}, {Name: "west"}},
	}}
	for _, tc := range []struct {
		name   string
		change func(*appv1alpha1.DatabaseSpec)
		holds  bool
	}{
		{"unchanged", func(*appv1alpha1.DatabaseSpec) {}, false},
		{"high availability off", func(s *appv1alpha1.DatabaseSpec) { s.HighAvailability = false }, false},
		{"a replica dropped", func(s *appv1alpha1.DatabaseSpec) { s.ReadReplicas = s.ReadReplicas[1:] }, false},
		{"every replica dropped", func(s *appv1alpha1.DatabaseSpec) { s.ReadReplicas = nil }, false},
		{"onto free, shedding the rest", func(s *appv1alpha1.DatabaseSpec) {
			s.Plan, s.HighAvailability, s.ReadReplicas = "free", false, nil
		}, false},
		{"its own plan under Render's flexible id", func(s *appv1alpha1.DatabaseSpec) { s.Plan = "1c-4g" }, false},
		{"onto a smaller paid plan", func(s *appv1alpha1.DatabaseSpec) { s.Plan = "basic-1gb" }, true},
		{"onto free with an added replica", func(s *appv1alpha1.DatabaseSpec) {
			s.Plan, s.ReadReplicas = "free", append(s.ReadReplicas, appv1alpha1.DatabaseReadReplica{Name: "north"})
		}, true},
		{"a replica added", func(s *appv1alpha1.DatabaseSpec) {
			s.ReadReplicas = append(s.ReadReplicas, appv1alpha1.DatabaseReadReplica{Name: "north"})
		}, true},
		{"a replica renamed", func(s *appv1alpha1.DatabaseSpec) { s.ReadReplicas[0].Name = "north" }, true},
		{"storage grown", func(s *appv1alpha1.DatabaseSpec) { s.StorageGB = 30 }, true},
		{"autoscaling on", func(s *appv1alpha1.DatabaseSpec) { s.DiskAutoscaling = true }, true},
		{"the pooler on", func(s *appv1alpha1.DatabaseSpec) { s.Pooler = true }, true},
		{"a version change", func(s *appv1alpha1.DatabaseSpec) { s.Version = "17" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := live.DeepCopy()
			next.Spec.ReadReplicas = slices.Clone(live.Spec.ReadReplicas)
			tc.change(&next.Spec)
			if got := DunningHolds(live, next.Spec); got != tc.holds {
				t.Fatalf("DunningHolds = %v, want %v", got, tc.holds)
			}
		})
	}
}
