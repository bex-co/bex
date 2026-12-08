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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countingWriteClient wraps a client.Client to count Patch and Update calls
// and simulate Kubernetes bumping metadata.generation when spec changes.
type countingWriteClient struct {
	client.Client
	patches int
	updates int
}

func (c *countingWriteClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	c.patches++
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func (c *countingWriteClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	c.updates++
	return c.Client.Update(ctx, obj, opts...)
}

func availableDefaultDatabase(name, plan string, storageGB, allocatedGB int32, updatedAt time.Time) *appv1alpha1.Database {
	d := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:       name,
			Namespace:  "default",
			Generation: 3,
			Labels:     map[string]string{core.LabelTenant: "tea-noop"},
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name:      "orders",
			Plan:      plan,
			StorageGB: storageGB,
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:              appv1alpha1.DBPhaseReady,
			Provisioned:        true,
			AllocatedStorageGB: allocatedGB,
			Conditions: []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionTrue,
				Reason:             appv1alpha1.ReasonProvisioned,
				ObservedGeneration: 3,
			}},
		},
	}
	resourcemeta.Touch(d, updatedAt)
	return d
}

// TestUpdatePostgresDefaultDiskEchoAndNoOpShortCircuit verifies w36/m842 t001:
// echoing read-back default/autoscaled diskSizeGB or sending empty/unchanged
// updates performs zero CR patches, keeps status "available" and updatedAt
// unchanged, and emits zero postgres_disk_size_changed events across REST,
// MCP, and GraphQL.
func TestUpdatePostgresDefaultDiskEchoAndNoOpShortCircuit(t *testing.T) {
	initialTime := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	laterTime := initialTime.Add(5 * time.Minute)
	wantUpdatedAt := initialTime.Format(time.RFC3339Nano)

	t.Run("default free diskSizeGB=1 echo and empty patches across REST, MCP, and GraphQL", func(t *testing.T) {
		db := availableDefaultDatabase("dpg-free-echo", "free", 0, 0, initialTime)
		svc, baseCl := newService(db)
		counted := &countingWriteClient{Client: baseCl}
		svc.Client = counted
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		// 1. REST PATCH echoing read-back diskSizeGB: 1
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/postgres/dpg-free-echo", strings.NewReader(`{"diskSizeGB":1}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST echo diskSizeGB=1: %d %s", rec.Code, rec.Body)
		}
		var restView PostgresView
		if err := json.Unmarshal(rec.Body.Bytes(), &restView); err != nil {
			t.Fatalf("decode REST view: %v", err)
		}
		if restView.DiskSizeGB != 1 || restView.Status != core.DatastoreAvailable || restView.UpdatedAt != wantUpdatedAt {
			t.Fatalf("REST echo view = %+v, want diskSizeGB=1 status=available updatedAt=%s", restView, wantUpdatedAt)
		}

		// 2. REST empty {} PATCH
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/postgres/dpg-free-echo", strings.NewReader(`{}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST empty PATCH: %d %s", rec.Code, rec.Body)
		}
		var emptyView PostgresView
		if err := json.Unmarshal(rec.Body.Bytes(), &emptyView); err != nil {
			t.Fatalf("decode REST empty view: %v", err)
		}
		if emptyView.UpdatedAt != wantUpdatedAt {
			t.Fatalf("REST empty PATCH bumped updatedAt to %q, want %q", emptyView.UpdatedAt, wantUpdatedAt)
		}

		// 3. MCP update_postgres echoing diskSizeGB: 1 and empty {}
		ctx := context.Background()
		session, cleanup := pgMCPSession(t, svc)
		defer cleanup()

		for _, args := range []map[string]any{
			{"postgresId": "dpg-free-echo", "diskSizeGB": 1},
			{"postgresId": "dpg-free-echo"},
			{"postgresId": "dpg-free-echo", "name": "orders"},
		} {
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_postgres", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP update_postgres %v: err=%v res=%+v", args, err, res)
			}
			var got PostgresView
			if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &got); err != nil {
				t.Fatalf("decode MCP view: %v", err)
			}
			if got.Status != core.DatastoreAvailable || got.UpdatedAt != wantUpdatedAt || got.DiskSizeGB != 1 {
				t.Fatalf("MCP %v: view = %+v, want available diskSizeGB=1 updatedAt=%s", args, got, wantUpdatedAt)
			}
		}

		// 4. GraphQL updateDatabaseDiskSize echoing 1
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `mutation { updateDatabaseDiskSize(id: "dpg-free-echo", diskSizeGB: 1) { id diskSizeGB status updatedAt } }`,
			Context:       ctx,
		})
		if len(gqlRes.Errors) > 0 {
			t.Fatalf("GraphQL echo errors: %v", gqlRes.Errors)
		}
		data := gqlRes.Data.(map[string]any)["updateDatabaseDiskSize"].(map[string]any)
		if data["status"] != core.DatastoreAvailable || data["updatedAt"] != wantUpdatedAt || data["diskSizeGB"] != 1 {
			t.Fatalf("GraphQL echo data = %+v", data)
		}

		if counted.patches != 0 || counted.updates != 0 {
			t.Fatalf("no-op echoes wrote to k8s: patches=%d updates=%d, want 0", counted.patches, counted.updates)
		}
		if len(sink.events) != 0 {
			t.Fatalf("no-op echoes emitted audit events: %+v, want none", sink.events)
		}
		stored := getDatabase(t, baseCl, "dpg-free-echo")
		if stored.Spec.StorageGB != 0 {
			t.Fatalf("stored Spec.StorageGB = %d, want 0", stored.Spec.StorageGB)
		}
	})

	t.Run("autoscaled high-water echo is a no-op", func(t *testing.T) {
		db := availableDefaultDatabase("dpg-auto", "basic-1gb", 10, 20, initialTime)
		svc, baseCl := newService(db)
		counted := &countingWriteClient{Client: baseCl}
		svc.Client = counted
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		gb := int32(20)
		view, err := svc.UpdatePostgres(context.Background(), db.Name, PostgresPatch{DiskSizeGB: &gb})
		if err != nil {
			t.Fatalf("UpdatePostgres: %v", err)
		}
		if view.DiskSizeGB != 20 || view.Status != core.DatastoreAvailable || view.UpdatedAt != wantUpdatedAt {
			t.Fatalf("view = %+v", view)
		}
		if counted.patches != 0 || len(sink.events) != 0 {
			t.Fatalf("autoscaled echo patched=%d events=%+v, want 0", counted.patches, sink.events)
		}
		if stored := getDatabase(t, baseCl, db.Name); stored.Spec.StorageGB != 10 {
			t.Fatalf("stored Spec.StorageGB = %d, want 10", stored.Spec.StorageGB)
		}
	})

	t.Run("combined plan and floor-matching diskSizeGB emits only plan_changed; exceeding floor emits both", func(t *testing.T) {
		dbFloor := availableDefaultDatabase("dpg-floor", "free", 0, 0, initialTime)
		dbGrow := availableDefaultDatabase("dpg-grow", "free", 0, 0, initialTime)
		svc, baseCl := newService(dbFloor, dbGrow)
		svc.Clock = func() time.Time { return laterTime }
		sink := &webhookAuditSink{}
		svc.Audit = sink

		plan := "1c-2g" // 10 GB floor
		floorGB := int32(10)
		if _, err := svc.UpdatePostgres(context.Background(), dbFloor.Name, PostgresPatch{Plan: &plan, DiskSizeGB: &floorGB}); err != nil {
			t.Fatalf("floor upgrade: %v", err)
		}
		gotVerbs := make([]string, 0, len(sink.events))
		for _, e := range sink.events {
			gotVerbs = append(gotVerbs, e.Verb)
		}
		if !slices.Equal(gotVerbs, []string{core.AuditVerbPostgresPlanChanged}) {
			t.Fatalf("floor upgrade verbs = %v, want [%s]", gotVerbs, core.AuditVerbPostgresPlanChanged)
		}
		storedFloor := getDatabase(t, baseCl, dbFloor.Name)
		if storedFloor.Spec.StorageGB != 0 || storedFloor.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] != "" {
			t.Fatalf("floor upgrade mutated storage=%d or stamped %q", storedFloor.Spec.StorageGB, storedFloor.Annotations[appv1alpha1.AnnotationStorageIncreasedAt])
		}

		// Exceeding the new floor (20 GB > 10 GB) mutates StorageGB, stamps, and emits both events.
		sink.events = nil
		growGB := int32(20)
		if _, err := svc.UpdatePostgres(context.Background(), dbGrow.Name, PostgresPatch{Plan: &plan, DiskSizeGB: &growGB}); err != nil {
			t.Fatalf("grow upgrade: %v", err)
		}
		gotVerbs = nil
		var diskEvent core.AuditEvent
		for _, e := range sink.events {
			gotVerbs = append(gotVerbs, e.Verb)
			if e.Verb == core.AuditVerbPostgresDiskSizeChanged {
				diskEvent = e
			}
		}
		if !slices.Equal(gotVerbs, []string{core.AuditVerbPostgresPlanChanged, core.AuditVerbPostgresDiskSizeChanged}) {
			t.Fatalf("grow upgrade verbs = %v, want plan+disk", gotVerbs)
		}
		if diskEvent.DiskSizeFromGB == nil || *diskEvent.DiskSizeFromGB != 1 || diskEvent.DiskSizeGB == nil || *diskEvent.DiskSizeGB != 20 {
			t.Fatalf("disk event = %+v, want 1 -> 20", diskEvent)
		}
		storedGrow := getDatabase(t, baseCl, dbGrow.Name)
		if storedGrow.Spec.StorageGB != 20 || storedGrow.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] != laterTime.Format(time.RFC3339) {
			t.Fatalf("grow upgrade storage=%d stamp=%q", storedGrow.Spec.StorageGB, storedGrow.Annotations[appv1alpha1.AnnotationStorageIncreasedAt])
		}
	})
}
