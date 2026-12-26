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

package store_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
)

// TestTwoWorkersDeliverEachEventExactlyOnce is w1/m58 t005's two-replica proof,
// done as a reproducible integration test rather than a manual dev-1 pod run: two
// real webhook Workers (= bex-api's two replicas) run concurrently against the
// SAME control-plane Postgres and one HTTP receiver, and every event must be
// POSTed EXACTLY once. It lives in package store_test (external) so it can import
// the webhooks package without an import cycle, and it shares the store test
// binary — so it runs serially with TestPGStore, never racing the claim query
// against another package's concurrently-executing PG test.
//
// Hermetic-by-default: skipped unless BEX_TEST_DB_URI points at a throwaway DB.
func TestTwoWorkersDeliverEachEventExactlyOnce(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	s := store.NewPGStore(pool)

	// Isolation: no other webhook endpoint may be enabled, or a worker's claim
	// (which is workspace-agnostic) could pull an unrelated tenant's deliveries.
	// Safe because this runs serially inside the store test binary.
	for _, tbl := range []string{"webhook_deliveries", "webhook_endpoints"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			t.Fatalf("clean %s: %v", tbl, err)
		}
	}

	ten, err := s.CreateTenant(ctx, "wh-two-replica", store.PlanHobby)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	type received struct {
		count     int
		timestamp string
		signature string
		body      []byte
	}
	var mu sync.Mutex
	seen := map[string]received{} // webhook-id header -> signed delivery evidence
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		id := r.Header.Get("webhook-id")
		entry := seen[id]
		entry.count++
		entry.timestamp = r.Header.Get("webhook-timestamp")
		entry.signature = r.Header.Get("webhook-signature")
		entry.body = append([]byte(nil), body...)
		seen[id] = entry
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("accepted"))
	}))
	defer srv.Close()

	ep, err := s.CreateWebhookEndpoint(ctx, ten.ID, "e2e", srv.URL, "whsec_e2e", []string{webhooks.TypeDeployStarted}, true, "user-1", store.MaxWebhookEndpointsPerWorkspace)
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	// Enqueue N due deliveries, each a distinct event (the webhook-id the receiver
	// dedupes on).
	const n = 30
	now := time.Now().UTC()
	batch := make([]store.WebhookDelivery, 0, n)
	eventIDs := make([]string, 0, n)
	for i := 0; i < n; i++ {
		ev := ids.New(ids.WebhookDelivery) // arbitrary unique per-event token
		eventIDs = append(eventIDs, ev)
		batch = append(batch, store.WebhookDelivery{
			ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID, EventID: ev,
			EventType: webhooks.TypeDeployStarted, ServiceID: "svc", Payload: `{"type":"deploy_started"}`,
			NextAttemptAt: now,
		})
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, batch, now, "e2e", 0); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	// Two workers = two replicas. Each uses the httptest client (the production
	// client's SSRF guard blocks the loopback receiver) and the shared store.
	newWorker := func() *webhooks.Worker {
		return &webhooks.Worker{Store: s, Client: srv.Client(), Clock: func() time.Time { return time.Now().UTC() }}
	}
	workers := []*webhooks.Worker{newWorker(), newWorker()}

	deadline := time.Now().Add(30 * time.Second)
	for {
		var wg sync.WaitGroup
		for _, w := range workers {
			wg.Add(1)
			go func(w *webhooks.Worker) { defer wg.Done(); _ = w.RunOnce(ctx) }(w)
		}
		wg.Wait()
		mu.Lock()
		done := len(seen) >= n
		mu.Unlock()
		if done || time.Now().After(deadline) {
			break
		}
	}

	mu.Lock()
	if len(seen) != n {
		t.Fatalf("delivered %d distinct events, want %d", len(seen), n)
	}
	for _, ev := range eventIDs {
		received := seen[ev]
		if received.count != 1 {
			t.Errorf("event %s delivered %d times, want exactly 1 (two replicas must not double-deliver)", ev, received.count)
		}
		// What a receiver checks: a fresh timestamp, and among the signatures
		// the one Sign makes with the endpoint's create-only secret.
		ts, err := strconv.ParseInt(received.timestamp, 10, 64)
		if err != nil || time.Since(time.Unix(ts, 0)).Abs() > webhooks.VerifyTolerance ||
			!slices.Contains(strings.Fields(received.signature), webhooks.Sign(ep.Secret, ev, time.Unix(ts, 0), received.body)) {
			t.Errorf("event %s signature does not verify against its create-only secret", ev)
		}
	}
	mu.Unlock()

	// The same real rows exposed by REST history retain one stable first-sent
	// instant and the latest bounded HTTP response evidence.
	history, err := s.ListWebhookAttempts(ctx, store.WebhookAttemptFilter{EndpointID: ep.ID, Limit: 100})
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(history) != n {
		t.Fatalf("history rows = %d, want %d", len(history), n)
	}
	for _, delivery := range history {
		if delivery.SentAt == nil || delivery.Status != store.WebhookAttemptDelivered || delivery.StatusCode != http.StatusOK || delivery.ResponseBody != "accepted" {
			t.Errorf("history evidence for %s = sentAt %v state %s status %d body %q", delivery.EventID, delivery.SentAt, delivery.Status, delivery.StatusCode, delivery.ResponseBody)
		}
		mu.Lock()
		received := seen[delivery.EventID]
		mu.Unlock()
		if received.count != 1 {
			t.Errorf("history event %s has no matching receiver record", delivery.EventID)
		}
	}
}

// A service's create and restart reach a subscribed receiver from the rows they
// write, signed, and each delivery's id reads back the event the service's own
// feed lists. The deploys, the audit row, the feed, the queue and the HTTP
// exchange are real.
func TestServiceEventsReachTheirReceiverAndHydrate(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	s := store.NewPGStore(pool)
	// Serial inside the store binary: no other endpoint, delivery or watermark
	// may steer this worker.
	for _, tbl := range []string{"webhook_deliveries", "webhook_endpoints", "webhook_watermark"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tbl); err != nil {
			t.Fatalf("clean %s: %v", tbl, err)
		}
	}
	ten, err := s.CreateTenant(ctx, fmt.Sprintf("wh-events-%d", time.Now().UnixNano()%1e12), store.PlanHobby)
	if err != nil {
		t.Fatalf("tenant: %v", err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), ten.ID) })

	type request struct {
		id, timestamp, signature string
		body                     []byte
	}
	var mu sync.Mutex
	var requests []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, request{r.Header.Get("webhook-id"), r.Header.Get("webhook-timestamp"), r.Header.Get("webhook-signature"), body})
	}))
	defer srv.Close()
	secret, err := webhooks.NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	subscribe := []string{webhooks.TypeDeployStarted, webhooks.TypeDeployEnded, webhooks.TypeServerRestarted}
	if _, err := s.CreateWebhookEndpoint(ctx, ten.ID, "events", srv.URL, secret, subscribe, true, "user-1", store.MaxWebhookEndpointsPerWorkspace); err != nil {
		t.Fatalf("endpoint: %v", err)
	}
	var offset time.Duration
	worker := &webhooks.Worker{Store: s, Client: srv.Client(), Clock: func() time.Time { return time.Now().UTC().Add(offset) }}
	if err := worker.RunOnce(ctx); err != nil { // seeds the watermark before any event
		t.Fatalf("seed pass: %v", err)
	}

	app, err := s.CreateApp(ctx, store.App{TenantID: ten.ID, Name: "web", Image: "img", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatalf("app: %v", err)
	}
	deploys, err := s.ListDeploys(ctx, app.ID, store.DeployFilter{})
	if err != nil || len(deploys) != 1 {
		t.Fatalf("deploys = %+v, %v", deploys, err)
	}
	if _, err := s.TransitionDeploy(ctx, deploys[0].ID, store.DeployLive, store.RanImage{}, "", "", "", nil); err != nil {
		t.Fatalf("close the deploy: %v", err)
	}
	// What deploys.Restart records for a restart it accepted, at the
	// database's time: the endpoint's eligibility began on Postgres's clock,
	// and a Docker VM's clock can run ahead of the host's by more than the
	// milliseconds since, which made a host time.Now() read as before it.
	var restartedAt time.Time
	if err := pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&restartedAt); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, core.AuditEvent{
		Caller: "user-1", Verb: core.AuditVerbDeploysRestart, Resource: core.WorkspaceObject(ten.ID),
		Target: core.ServiceTarget(app.ID), Outcome: core.AuditAllowed, At: restartedAt.UTC(),
	}); err != nil {
		t.Fatalf("record the restart: %v", err)
	}
	offset = 2 * store.FeedCommitLag
	for range 2 { // the second pass has nothing left to send
		if err := worker.RunOnce(ctx); err != nil {
			t.Fatalf("pass: %v", err)
		}
	}

	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cr := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: core.CRName(ten.ID, app.Name), Namespace: "default",
		Labels: map[string]string{store.LabelAppID: app.ID, core.LabelTenant: ten.ID, core.LabelServiceName: app.Name},
	}}
	mux := http.NewServeMux()
	(&events.Service{Base: &core.Base{
		Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(cr).Build(), Namespace: "default", Workspace: coretest.Workspaces{ten.ID},
	}, Store: s}).RegisterREST(mux)
	read := func(path string, into any) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		if err := json.Unmarshal(rec.Body.Bytes(), into); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET %s = %d %s (%v)", path, rec.Code, rec.Body, err)
		}
	}
	var feed []struct {
		Event map[string]any `json:"event"`
	}
	read("/v1/services/"+app.ID+"/events", &feed)
	listed := map[any]map[string]any{}
	for _, row := range feed {
		listed[row.Event["id"]] = row.Event
	}

	mu.Lock()
	defer mu.Unlock()
	status := map[string]string{} // delivered type -> data.status
	for _, r := range requests {
		var body struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Data      struct {
				ID        string `json:"id"`
				ServiceID string `json:"serviceId"`
				Status    string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatalf("body %s: %v", r.body, err)
		}
		status[body.Type] = body.Data.Status
		ts, err := strconv.ParseInt(r.timestamp, 10, 64)
		if err != nil || !slices.Contains(strings.Fields(r.signature), webhooks.Sign(secret, r.id, time.Unix(ts, 0), r.body)) {
			t.Errorf("%s: signature %q does not verify", body.Type, r.signature)
		}
		if r.id != body.Data.ID || body.Data.ServiceID != app.ID {
			t.Errorf("%s: webhook-id %q carries %+v, want the same id and service %s", body.Type, r.id, body.Data, app.ID)
		}
		var event map[string]any
		read("/v1/events/"+r.id+"?ownerId="+ten.ID, &event)
		if event["type"] != body.Type || event["timestamp"] != body.Timestamp || event["serviceId"] != app.ID {
			t.Errorf("%s hydrates to %v, delivered %s", body.Type, event, r.body)
		}
		if !reflect.DeepEqual(event, listed[r.id]) {
			t.Errorf("%s hydrates to %v, the service lists %v", body.Type, event, listed[r.id])
		}
	}
	want := map[string]string{webhooks.TypeDeployStarted: "", webhooks.TypeDeployEnded: "succeeded", webhooks.TypeServerRestarted: ""}
	if len(requests) != len(want) || !reflect.DeepEqual(status, want) {
		t.Errorf("receiver got %d requests, types and statuses %v, want one each of %v", len(requests), status, want)
	}
}
