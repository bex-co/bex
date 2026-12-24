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

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/api"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/notifications"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/backend/internal/webhooks"
)

// bex-api sends the webhook deliveries that are due, with the client that
// refuses a private address, and retries on BEX_WEBHOOK_BACKOFF. Without the
// worker every endpoint is saved and nothing is ever sent.
func TestBexAPIRunsTheWebhookWorker(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := t.Context() // canceled before the cleanups, so the workers stop first
	pool := openControlPlaneDB(ctx, uri)
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ten, err := st.CreateTenant(ctx, fmt.Sprintf("wh-wiring-%d", time.Now().UnixNano()%1e12), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ten.ID) })
	ep, err := st.CreateWebhookEndpoint(ctx, ten.ID, "wiring", "https://127.0.0.1:9/hook", "whsec_wiring", []string{webhooks.TypeDeployStarted}, true, "user-1", store.MaxWebhookEndpointsPerWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	due := store.WebhookDelivery{
		ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID, EventID: ids.New(ids.Event), EventType: webhooks.TypeDeployStarted,
		Payload: `{"type":"deploy_started"}`, NextAttemptAt: now,
	}
	if _, err := st.EnqueueWebhookDeliveries(ctx, []store.WebhookDelivery{due}, now, "", 0); err != nil {
		t.Fatal(err)
	}

	cfg, _, err := loadFor(t, cpEnv(map[string]string{"BEX_WEBHOOK_BACKOFF": "7h"}))
	if err != nil {
		t.Fatal(err)
	}
	startDeliveryWorkers(ctx, cfg, &api.Server{Notifications: &notifications.Service{}}, st, nil, nil, nil, nil, webhooks.NewMetrics(prometheus.NewRegistry()))

	var attempts []store.WebhookAttempt
	for deadline := time.Now().Add(30 * time.Second); len(attempts) == 0 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if attempts, err = st.ListWebhookAttempts(ctx, store.WebhookAttemptFilter{EndpointID: ep.ID, Status: store.WebhookAttemptFailed, Limit: 10}); err != nil {
			t.Fatal(err)
		}
	}
	if len(attempts) != 1 {
		t.Fatalf("bex-api made %d attempts at a due delivery, want 1", len(attempts))
	}
	got := attempts[0]
	if !strings.Contains(got.TransportError, "blocked address") {
		t.Errorf("transport error = %q, want the private address refused", got.TransportError)
	}
	if got.SentAt == nil || got.NextAttemptAt == nil || got.NextAttemptAt.Sub(*got.SentAt).Round(time.Minute) != 7*time.Hour {
		t.Errorf("sent %v, retry %v, want 7h apart", got.SentAt, got.NextAttemptAt)
	}
}
