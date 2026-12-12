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
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// All slots are occupied until the endpoint change commits. A send pass has
// already leased the whole batch, so polling a second time cannot mask a late POST.
func TestWebhookChangesWhileWaitingForASendSlot(t *testing.T) {
	for _, change := range []string{"REST", "GraphQL", "MCP", "delete", "URL", "exhaustion"} {
		t.Run(change, func(t *testing.T) {
			svc, st, tenantID := webhookPGService(t)
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: "session"})
			arrived := make(chan struct{}, senderConcurrency)
			release := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			old, current := &receiver{status: http.StatusOK}, &receiver{status: http.StatusOK}
			if change == "exhaustion" {
				old.status = http.StatusServiceUnavailable
			}
			mux := http.NewServeMux()
			mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
				select {
				case arrived <- struct{}{}:
				case <-release:
				}
				<-release
				old.handler()(w, r)
			})
			mux.HandleFunc("/current", current.handler())
			server := httptest.NewTLSServer(mux)
			defer server.Close()

			ep, err := svc.Create(ctx, CreateRequest{Name: "hold", URL: server.URL + "/old", Enabled: true, EventTypes: []string{TypeDeployStarted}})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC().Truncate(time.Microsecond)
			batch := queueWebhookBatch(t, ctx, st, ep.ID, now, change == "exhaustion")
			worker := &Worker{Store: st, Client: server.Client(), Clock: func() time.Time { return now }}
			var sendErr error
			done := make(chan struct{})
			go func() {
				defer close(done)
				sendErr = worker.send(ctx)
			}()
			defer func() {
				unblock()
				<-done
			}()
			deadline := time.After(10 * time.Second)
			for range senderConcurrency {
				select {
				case <-arrived:
				case <-done:
					t.Fatalf("send finished before all slots filled: %v", sendErr)
				case <-deadline:
					t.Fatal("receiver did not fill all send slots")
				}
			}
			var leased int
			if err := st.Pool.QueryRow(ctx, `
				SELECT count(*) FROM webhook_delivery_attempts WHERE endpoint_id = $1 AND lease_until IS NOT NULL`, ep.ID).Scan(&leased); err != nil || leased != sendBatch {
				t.Fatalf("leased %d attempts before change, want %d, err=%v", leased, sendBatch, err)
			}

			rest := func(method, body string, status int) {
				t.Helper()
				rr := webhookRESTAs(t, ctx, svc, method, "/v1/webhooks/"+ep.ID, body, nil)
				if rr.Code != status {
					t.Fatalf("%s: %d %s", method, rr.Code, rr.Body.String())
				}
			}
			gql := webhookGraphQLAs(t, ctx, svc)
			toggle := func(enabled bool) {
				t.Helper()
				switch change {
				case "REST":
					rest(http.MethodPatch, fmt.Sprintf(`{"enabled":%t}`, enabled), http.StatusOK)
				case "GraphQL":
					gql(fmt.Sprintf(`mutation { setWebhookEndpointEnabled(id:%q, enabled:%t) { enabled } }`, ep.ID, enabled))
				case "MCP":
					client := webhookMCPClient(t, ctx, svc)
					if res, err := client.CallTool(ctx, &mcp.CallToolParams{
						Name: "update_webhook_endpoint", Arguments: map[string]any{"id": ep.ID, "enabled": enabled},
					}); err != nil || res.IsError {
						t.Fatalf("MCP toggle: %v %+v", err, res)
					}
				}
			}
			editURL := func() {
				t.Helper()
				rest(http.MethodPatch, fmt.Sprintf(`{"url":%q}`, server.URL+"/current"), http.StatusOK)
			}
			switch change {
			case "delete":
				rest(http.MethodDelete, "", http.StatusNoContent)
			case "URL":
				editURL()
			case "exhaustion":
				// The first response triggers the change.
			default:
				toggle(false)
			}
			unblock()
			<-done
			if sendErr != nil {
				t.Fatal(sendErr)
			}
			if n := len(old.requests()); n != senderConcurrency {
				t.Fatalf("old URL received %d POSTs, %d started after %s, want 0 late", n, n-senderConcurrency, change)
			}
			if change == "delete" {
				return
			}
			activity := func(want int) {
				t.Helper()
				rows := gql(fmt.Sprintf(`{ webhookDeliveries(endpointId:%q, limit:100) { id status eventId attemptNumber } }`, ep.ID))["webhookDeliveries"].([]any)
				if len(rows) != want {
					t.Fatalf("Activity has %d attempts, want %d", len(rows), want)
				}
			}
			if change != "URL" {
				var pending int
				if err := st.Pool.QueryRow(ctx, `
					SELECT count(*) FROM webhook_delivery_attempts a JOIN webhook_deliveries d ON d.id = a.notification_id
					WHERE a.endpoint_id = $1 AND a.status = 'pending' AND a.lease_until IS NULL
					  AND a.id = d.id AND a.available_at = d.next_attempt_at AND d.attempt_count = 0`, ep.ID).Scan(&pending); err != nil || pending != sendBatch-senderConcurrency {
					t.Fatalf("unspent, unleased reservations: %d, %v", pending, err)
				}
				if change == "exhaustion" {
					activity((1 + len(DefaultBackoff)) * senderConcurrency)
					disabled, err := st.GetWebhookEndpoint(ctx, tenantID, ep.ID)
					if err != nil || disabled.Enabled || disabled.DisabledReason != disabledReason {
						t.Fatalf("automatic disable: enabled=%v reason=%q err=%v", disabled.Enabled, disabled.DisabledReason, err)
					}
					return
				}
				activity(senderConcurrency)
				editURL()
				toggle(true)
				var workers errgroup.Group
				for range 2 {
					replica := &Worker{Store: st, Client: server.Client(), Clock: worker.Clock}
					workers.Go(func() error { return replica.send(ctx) })
				}
				if err := workers.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			activity(sendBatch)
			waiting := make(map[string]string)
			for _, d := range batch[senderConcurrency:] {
				waiting[d.EventID] = d.Payload
			}
			for _, req := range current.requests() {
				if body, ok := waiting[req.id]; !ok || body != string(req.body) {
					t.Fatalf("unexpected, duplicate or changed request %q", req.id)
				}
				delete(waiting, req.id)
			}
			if len(waiting) > 0 {
				t.Fatalf("%d requests missing at the current URL", len(waiting))
			}
		})
	}
}

func queueWebhookBatch(t *testing.T, ctx context.Context, st *store.PGStore, endpointID string, now time.Time, exhausted bool) []store.WebhookDelivery {
	t.Helper()
	batch := make([]store.WebhookDelivery, sendBatch)
	for i := range batch {
		eventID := ids.New(ids.Event)
		batch[i] = store.WebhookDelivery{
			ID: ids.New(ids.WebhookDelivery), EndpointID: endpointID, EventID: eventID, EventType: TypeDeployStarted,
			Payload:       fmt.Sprintf(`{"type":"deploy_started","data":{"id":%q}}`, eventID),
			NextAttemptAt: now.Add(time.Duration(i-sendBatch) * time.Millisecond),
		}
	}
	if got, err := st.EnqueueWebhookDeliveries(ctx, batch, now, "hold", 0); err != nil || got.Admitted != sendBatch {
		t.Fatalf("enqueue = %+v, %v", got, err)
	}
	if exhausted {
		// Whichever slot frees first, its eighth failure disables the endpoint.
		for _, d := range batch[:senderConcurrency] {
			id := d.ID
			for i := range DefaultBackoff {
				nextID := ids.New(ids.WebhookDelivery)
				at := d.NextAttemptAt.Add(-time.Duration(len(DefaultBackoff)-i) * time.Minute)
				if ok, err := st.CompleteWebhookAttempt(ctx, store.WebhookAttemptCompletion{
					AttemptID: id, StatusCode: 503, CompletedAt: at,
					NextAttemptID: nextID, NextAttemptAt: at.Add(time.Minute),
				}); err != nil || !ok {
					t.Fatalf("schedule retry = %t, %v", ok, err)
				}
				id = nextID
			}
		}
	}

	return batch
}
