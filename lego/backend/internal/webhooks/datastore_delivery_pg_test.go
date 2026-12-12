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

package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Keep the datastore pass isolated from any apps other tests left in the shared database.
type datastoreOnlyStore struct{ store.Store }

func (datastoreOnlyStore) ListDesiredApps(context.Context) ([]store.DesiredApp, error) {
	return nil, nil
}

func TestDatastoreAlertNamesSurviveRenameAndDeletion(t *testing.T) {
	svc, st, workspace := webhookPGService(t)
	_, _, other := webhookPGService(t)
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	rc := &receiver{status: http.StatusServiceUnavailable}
	server := httptest.NewTLSServer(rc.handler())
	defer server.Close()
	ep, err := svc.Create(ctx, CreateRequest{Name: "alerts", URL: server.URL, Enabled: true, EventTypes: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"datastore_event_facts", "datastore_observed_checkpoints"} {
			_, _ = st.Pool.Exec(context.Background(), "DELETE FROM "+table+" WHERE workspace_id = $1", workspace)
		}
	})

	db, kv := &appv1alpha1.Database{}, &appv1alpha1.KeyValue{}
	db.Name, db.Spec.Name, db.Status.Phase = ids.New(ids.Postgres), "orders", appv1alpha1.DBPhaseReady
	kv.Name, kv.Spec.Name, kv.Status.Phase = ids.New(ids.KeyValue), "sessions", appv1alpha1.KVPhaseReady
	db.Labels, kv.Labels = core.TenantLabels(workspace), core.TenantLabels(workspace)
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	rec := &store.Reconciler{Store: datastoreOnlyStore{st}}
	observe := func(status metav1.ConditionStatus, reason string) {
		t.Helper()
		db.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: status, Reason: reason}}
		kv.Status.Conditions = db.Status.Conditions
		rec.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, kv).Build()
		for range 2 { // confirm an outage through the debounce and replay each healthy observation
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	observe(metav1.ConditionTrue, appv1alpha1.ReasonProvisioned)
	observe(metav1.ConditionFalse, appv1alpha1.ReasonProvisioning)
	db.Spec.Name, kv.Spec.Name = "orders-new", "sessions-new"
	observe(metav1.ConditionFalse, appv1alpha1.ReasonProvisioning) // rename alone emits nothing
	db.Status.Exports = []appv1alpha1.DatabaseExportStatus{{
		ID: ids.New(ids.Export), Phase: appv1alpha1.DatabaseExportFailed, CompletedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}}
	observe(metav1.ConditionTrue, appv1alpha1.ReasonProvisioned)

	// An old writer omits the display name entirely.
	legacy := ids.New(ids.Postgres)
	if _, err := st.Pool.Exec(ctx, `INSERT INTO datastore_event_facts
		(source_key, workspace_id, datastore_id, kind, fact_type, at)
		VALUES ($1, $2, $1, 'postgres', 'postgres_restore_failed', now())`, legacy, workspace); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ id, name string }{
		TypePostgresUnavailable:   {db.Name, "orders"},
		TypeKeyValueUnhealthy:     {kv.Name, "sessions"},
		TypePostgresAvailable:     {db.Name, "orders-new"},
		TypeKeyValueAvailable:     {kv.Name, "sessions-new"},
		TypePostgresBackupFailed:  {db.Name, "orders-new"},
		TypePostgresRestoreFailed: {legacy, legacy},
	}

	now := time.Now().UTC().Add(time.Minute).Truncate(time.Microsecond)
	worker := &Worker{Store: st, Client: server.Client(), Clock: func() time.Time { return now }}
	rows, err := st.ListWebhookEvents(ctx, time.Time{}, "", now, nil, []string{workspace}, 100)
	if err != nil || len(rows) != len(want) {
		t.Fatalf("feed has %d events, want %d: %v", len(rows), len(want), err)
	}
	batch, err := worker.fanOutPage(ctx, rows, map[string][]store.WebhookEndpoint{
		workspace: {{ID: ep.ID, Eligibility: []store.WebhookEligibility{{}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnqueueWebhookDeliveries(ctx, batch, now, "", 0); err != nil {
		t.Fatal(err)
	}
	if err := worker.send(ctx); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&events.Service{Base: svc.Base, Store: st}).RegisterREST(mux)
	original := map[string]DeliveryView{}
	for _, r := range rc.requests() {
		var body struct {
			Type string      `json:"type"`
			Data payloadData `json:"data"`
		}
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatal(err)
		}
		target, ok := want[body.Type]
		if !ok || body.Data.ServiceID != target.id || body.Data.ServiceName != target.name {
			t.Errorf("%s delivered %+v, want %+v", body.Type, body.Data, target)
		}
		delete(want, body.Type)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/events/"+body.Data.ID+"?ownerId="+workspace, nil))
		event := decodeObject(t, rr)
		if rr.Code != http.StatusOK || r.id != body.Data.ID || event["id"] != r.id || event["serviceId"] != target.id || event["type"] != body.Type {
			t.Fatalf("event %s does not resolve to %s on %s: %v", r.id, body.Type, target.id, event)
		}
		if _, err := st.GetServiceEvent(ctx, other, r.id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("foreign event lookup: %v", err)
		}
		original[r.id] = DeliveryView{ServiceID: body.Data.ServiceID, ServiceName: body.Data.ServiceName, RequestBody: string(r.body)}
	}
	if len(want) != 0 {
		t.Fatalf("undelivered events: %v", want)
	}
	if err := rec.Client.Delete(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := rec.Client.Delete(ctx, kv); err != nil {
		t.Fatal(err)
	}
	rc.mu.Lock()
	rc.status = http.StatusOK
	rc.mu.Unlock()
	now = now.Add(DefaultBackoff[0])
	if err := worker.send(ctx); err != nil {
		t.Fatal(err)
	}
	if len(rc.requests()) != 2*len(original) {
		t.Fatal("expected each notification to retry once")
	}
	if _, err := svc.Resend(ctx, workspace, ep.ID, batch[0].ID, "datastore-resend"); err != nil {
		t.Fatal(err)
	}
	if err := worker.send(ctx); err != nil {
		t.Fatal(err)
	}
	requests := rc.requests()
	if len(requests) != 2*len(original)+1 || requests[len(requests)-1].id != batch[0].EventID {
		t.Fatal("expected one manual resend of the first delivery")
	}
	for _, r := range requests {
		if !verifyAt(now, ep.Secret, r.id, r.timestamp, r.body, r.signature) || string(r.body) != original[r.id].RequestBody {
			t.Errorf("changed payload or invalid signature for %s", r.id)
		}
	}
	checkWebhookHistory(t, ctx, svc, ep.ID, original, len(requests))
}

func checkWebhookHistory(t *testing.T, ctx context.Context, svc *Service, endpointID string, original map[string]DeliveryView, count int) {
	t.Helper()
	rr := webhookRESTAs(t, ctx, svc, http.MethodGet, "/v1/webhooks/"+endpointID+"/events", "", nil)
	var rest []webhookEventWithCursor
	if err := json.Unmarshal(rr.Body.Bytes(), &rest); err != nil || len(rest) != count {
		t.Fatalf("REST history: %d attempts, %v", len(rest), err)
	}
	gql := webhookGraphQLAs(t, ctx, svc)
	rows := gql(fmt.Sprintf(`{ deliveries: webhookDeliveries(endpointId:%q) { id eventId serviceId serviceName requestBody responseBody statusCode status } }`, endpointID))
	client := webhookMCPClient(t, ctx, svc)
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_webhook_deliveries", Arguments: map[string]any{"id": endpointID}})
	if err != nil || res.IsError {
		t.Fatalf("MCP history: %v, %+v", err, res)
	}
	for surface, result := range map[string]any{"GraphQL": rows, "MCP": res.StructuredContent} {
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var history listDeliveriesResult
		if err := json.Unmarshal(raw, &history); err != nil || len(history.Deliveries) != count {
			t.Fatalf("%s history: %d attempts, %v", surface, len(history.Deliveries), err)
		}
		for i, row := range history.Deliveries {
			event := rest[i].WebhookEvent
			want := original[event.EventID]
			status := DeliveryFailed
			if event.StatusCode >= 200 && event.StatusCode < 300 {
				status = DeliveryDelivered
			}
			if row.ID != event.ID || row.EventID != event.EventID || row.RequestBody != want.RequestBody || row.Status != status ||
				row.ResponseBody != want.ResponseBody || event.ResponseBody != want.ResponseBody || row.StatusCode != event.StatusCode ||
				row.ServiceID != want.ServiceID || row.ServiceName != want.ServiceName || event.ServiceName != want.ServiceName {
				t.Errorf("REST or %s history differs from exchange for %s", surface, event.ID)
			}
		}
	}
}
