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
	"net/http"
	"strings"
	"testing"
)

// create_update_authz_order_test.go pins the write-verb half of the authz
// invariant deliveries_authz_order_test.go pins for the delivery lists: the
// REST create and PATCH routes authorize before judging the surface-required
// fields (enabled, ownerId, eventFilter presence and shape), the way the log
// stream writes do. An unauthorized caller with a bad body reads the authz
// refusal, never the field's 400 — while an authorized caller still reads
// each field's 400, so the reorder changes nothing past authorization.

// deniedWriteService refuses every relation: the unauthorized caller for
// these cells. Authz is attached after seeding so the seed itself succeeds.
func deniedWriteService(t *testing.T) (*Service, string) {
	t.Helper()
	svc, _ := newTestService()
	created, err := svc.Create(context.Background(), CreateRequest{
		Name: "primary", URL: "https://events.example/h",
		EventTypes: []string{TypeDeployEnded}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.Base.Authz = denyAllWebhooks{}
	return svc, created.ID
}

func TestWriteVerbsAuthorizeBeforeJudgingRequiredFields(t *testing.T) {
	svc, id := deniedWriteService(t)

	// Every body below is one the adapter refuses with a 400 today; a caller
	// the service would refuse must read that refusal instead.
	for _, tc := range []struct {
		name, method, target, body string
	}{
		{"create empty body", http.MethodPost, "/v1/webhooks", `{}`},
		{"create missing enabled", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","eventFilter":[]}`},
		{"create missing owner", http.MethodPost, "/v1/webhooks",
			`{"name":"x","url":"https://events.example/x","enabled":true,"eventFilter":[]}`},
		{"create missing filter", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","enabled":true}`},
		{"create malformed filter", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","enabled":true,"eventFilter":"deploy_ended"}`},
		{"patch malformed filter", http.MethodPatch, "/v1/webhooks/" + id, `{"eventFilter":"deploy_ended"}`},
	} {
		if rec := webhookREST(t, svc, tc.method, tc.target, tc.body); rec.Code == http.StatusBadRequest {
			t.Errorf("denied %s = 400 %s, want the authz refusal, not the field's", tc.name, rec.Body.String())
		}
	}

	// Control: the same caller with a valid body is still refused.
	if rec := webhookREST(t, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"default","name":"x","url":"https://events.example/x","enabled":true,"eventFilter":[]}`); rec.Code < 400 {
		t.Errorf("denied valid REST create = %d, want a refusal", rec.Code)
	}
	if rec := webhookREST(t, svc, http.MethodPatch, "/v1/webhooks/"+id, `{"name":"renamed"}`); rec.Code < 400 {
		t.Errorf("denied valid REST patch = %d, want a refusal", rec.Code)
	}

	// Control: an authorized caller still reads each field's 400 — the
	// reorder changes nothing past authorization.
	allowed, allowedID := allowedDeliveriesService(t)
	for _, tc := range []struct {
		name, method, target, body, want string
	}{
		{"missing enabled", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","eventFilter":[]}`, "WEBHOOK_ENABLED_REQUIRED"},
		{"missing owner", http.MethodPost, "/v1/webhooks",
			`{"name":"x","url":"https://events.example/x","enabled":true,"eventFilter":[]}`, "WEBHOOK_OWNER_REQUIRED"},
		{"missing filter", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","enabled":true}`, "WEBHOOK_EVENT_FILTER_REQUIRED"},
		{"malformed filter", http.MethodPost, "/v1/webhooks",
			`{"ownerId":"default","name":"x","url":"https://events.example/x","enabled":true,"eventFilter":"deploy_ended"}`, "eventFilter"},
		{"patch malformed filter", http.MethodPatch, "/v1/webhooks/" + allowedID, `{"eventFilter":"deploy_ended"}`, "eventFilter"},
	} {
		rec := webhookREST(t, allowed, tc.method, tc.target, tc.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("authorized %s = %d %s, want 400 %s", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}
}
