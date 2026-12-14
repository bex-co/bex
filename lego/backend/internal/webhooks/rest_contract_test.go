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
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func webhookREST(t *testing.T, svc *Service, method, target, body string) *httptest.ResponseRecorder {
	return webhookRESTWithHeaders(t, svc, method, target, body, nil)
}

func webhookRESTWithHeaders(t *testing.T, svc *Service, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	return webhookRESTAs(t, context.Background(), svc, method, target, body, headers)
}

// webhookRESTAs serves one request carrying ctx (an identity, for a Service
// with a workspace resolver).
func webhookRESTAs(t *testing.T, ctx context.Context, svc *Service, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func decodeObject(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response %d %q: %v", rr.Code, rr.Body.String(), err)
	}
	return got
}

// w3/m282: Render's webhook object carries `secret` on create, list, get and
// patch; a workspace manager reads back the secret create minted.
func TestRenderRESTCreateReadPatchDeleteReturnTheSecret(t *testing.T) {
	svc, _ := newTestService()
	svc.Authz = manageChecker{admin: "id-admin"}
	adminCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-admin", Method: "session"})
	// Every response is checked against the pinned Render schema, which
	// requires `secret` on the webhook object.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := rendertest.Wrap(t, mux, rendertest.Load(t).MuxMatcher(mux))
	webhookREST := func(t *testing.T, _ *Service, method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(adminCtx, method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}
	missingOwner := webhookREST(t, svc, http.MethodPost, "/v1/webhooks",
		`{"name":"missing-owner","url":"https://hooks.example.com/missing","enabled":true,"eventFilter":[]}`)
	if missingOwner.Code != http.StatusBadRequest || !strings.Contains(missingOwner.Body.String(), "WEBHOOK_OWNER_REQUIRED") {
		t.Fatalf("missing ownerId = %d %s", missingOwner.Code, missingOwner.Body.String())
	}
	createdRR := webhookREST(t, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"default","name":"deploys","url":"https://hooks.example.com/deploys","enabled":false,"eventFilter":[]}`)
	if createdRR.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", createdRR.Code, createdRR.Body.String())
	}
	created := decodeObject(t, createdRR)
	for _, key := range []string{"id", "name", "url", "enabled", "eventFilter", "secret"} {
		if _, ok := created[key]; !ok {
			t.Errorf("create response missing %q: %v", key, created)
		}
	}
	if len(created) != 6 || created["enabled"] != false || created["secret"] == "" {
		t.Fatalf("create response = %v, want exact Render fields + secret", created)
	}
	id := created["id"].(string)

	getRR := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+id, "")
	if getRR.Code != http.StatusOK {
		t.Fatalf("get = %d %s", getRR.Code, getRR.Body.String())
	}
	got := decodeObject(t, getRR)
	if got["secret"] != created["secret"] || len(got) != 6 {
		t.Fatalf("get response = %v, want the created secret", got)
	}
	listRR := webhookREST(t, svc, http.MethodGet, "/v1/webhooks?ownerId=default", "")
	var list []struct {
		Webhook map[string]any `json:"webhook"`
	}
	if err := json.Unmarshal(listRR.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Webhook["secret"] != created["secret"] {
		t.Fatalf("list = %d %s, want the created secret", listRR.Code, listRR.Body.String())
	}

	patchRR := webhookREST(t, svc, http.MethodPatch, "/v1/webhooks/"+id,
		`{"name":"deploys-renamed","enabled":true,"eventFilter":[]}`)
	if patchRR.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", patchRR.Code, patchRR.Body.String())
	}
	patched := decodeObject(t, patchRR)
	if patched["name"] != "deploys-renamed" || patched["enabled"] != true || patched["secret"] != created["secret"] || len(patched) != 6 {
		t.Fatalf("patch response = %v", patched)
	}

	deleteRR := webhookREST(t, svc, http.MethodDelete, "/v1/webhooks/"+id, "")
	if deleteRR.Code != http.StatusNoContent || deleteRR.Body.Len() != 0 {
		t.Fatalf("delete = %d %q", deleteRR.Code, deleteRR.Body.String())
	}
}

func TestRenderRESTWebhookListEnvelopeMultiOwnerAndCursor(t *testing.T) {
	svc, st := newTestService()
	base := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	for i, endpoint := range []store.WebhookEndpoint{
		{ID: "whk-a", TenantID: "tea-a", Name: "a", URL: "https://a.example/h", EventTypes: []string{}, Enabled: true},
		{ID: "whk-b", TenantID: "tea-b", Name: "b", URL: "https://b.example/h", EventTypes: []string{TypeDeployStarted}, Enabled: true},
		{ID: "whk-c", TenantID: "tea-a", Name: "c", URL: "https://c.example/h", EventTypes: []string{}, Enabled: false},
	} {
		endpoint.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		endpoint.UpdatedAt = endpoint.CreatedAt
		st.rows[endpoint.ID] = endpoint
	}

	first := webhookREST(t, svc, http.MethodGet, "/v1/webhooks?ownerId=tea-a,tea-b&ownerId[]=tea-a&limit=2", "")
	if first.Code != http.StatusOK {
		t.Fatalf("first page = %d %s", first.Code, first.Body.String())
	}
	var page1 []struct {
		Webhook map[string]any `json:"webhook"`
		Cursor  string         `json:"cursor"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &page1); err != nil || len(page1) != 2 {
		t.Fatalf("page1 = %+v, err %v", page1, err)
	}
	for _, item := range page1 {
		if item.Cursor == "" || item.Webhook["id"] == nil || item.Webhook["secret"] != "" {
			t.Fatalf("list item = %+v", item)
		}
	}

	secondTarget := "/v1/webhooks?ownerId=tea-a,tea-b&ownerId[]=tea-a&limit=2&cursor=" + url.QueryEscape(page1[1].Cursor)
	second := webhookREST(t, svc, http.MethodGet, secondTarget, "")
	var page2 []struct {
		Webhook map[string]any `json:"webhook"`
		Cursor  string         `json:"cursor"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &page2); err != nil || len(page2) != 1 {
		t.Fatalf("page2 = %+v (%d %s), err %v", page2, second.Code, second.Body.String(), err)
	}
	if page2[0].Webhook["id"] == page1[0].Webhook["id"] || page2[0].Webhook["id"] == page1[1].Webhook["id"] {
		t.Fatalf("cursor duplicated an endpoint: page1=%+v page2=%+v", page1, page2)
	}
}

// w22/094: a caller who may not manage webhooks reads `secret` as "" on list,
// get and patch. Render's schema requires the string, and Render's Python SDK
// raised KeyError on the webhook object while bex left it out.
func TestRenderRESTWebhookSecretIsEmptyForACallerWhoMayNotManage(t *testing.T) {
	svc, _ := newTestService() // authz off: nobody is distinguished as a manager
	created, err := svc.Create(t.Context(), CreateRequest{Name: "member-read", URL: "https://hooks.example.com/x?token=t", EventTypes: []string{}, Enabled: true})
	if err != nil || created.Secret == "" {
		t.Fatalf("Create = %+v, %v", created, err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := rendertest.Wrap(t, mux, rendertest.Load(t).MuxMatcher(mux))
	serve := func(method, target, body string, into any) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if err := json.Unmarshal(rr.Body.Bytes(), into); rr.Code != http.StatusOK || err != nil {
			t.Fatalf("%s %s = %d %s (%v)", method, target, rr.Code, rr.Body.String(), err)
		}
	}
	var listed []struct {
		Webhook map[string]any `json:"webhook"`
	}
	var got, patched map[string]any
	serve(http.MethodGet, "/v1/webhooks?ownerId=default", "", &listed)
	serve(http.MethodGet, "/v1/webhooks/"+created.ID, "", &got)
	serve(http.MethodPatch, "/v1/webhooks/"+created.ID, `{"name":"member-renamed"}`, &patched)
	if len(listed) != 1 {
		t.Fatalf("list = %v, want the one endpoint", listed)
	}
	for name, webhook := range map[string]map[string]any{"list": listed[0].Webhook, "get": got, "patch": patched} {
		if secret, ok := webhook["secret"]; !ok || secret != "" {
			t.Errorf("%s secret = %v (present %t), want \"\"", name, secret, ok)
		}
		if webhook["url"] != RedactedURL(created.URL) {
			t.Errorf("%s url = %v, want the redacted origin", name, webhook["url"])
		}
	}
}

func TestRenderRESTWebhookEventEnvelopeTimeFiltersAndEvidence(t *testing.T) {
	svc, st := newTestService()
	created, err := svc.Create(t.Context(), CreateRequest{
		Name: "events", URL: "https://events.example/h", EventTypes: []string{}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	for i := range 3 {
		sent := base.Add(time.Duration(i) * time.Hour)
		st.deliveries[created.ID] = append(st.deliveries[created.ID], store.WebhookAttempt{
			ID: "whd-" + string(rune('a'+i)), EndpointID: created.ID,
			NotificationID: "whd-parent", EventID: "evt-stable", EventType: TypeDeployEnded,
			Status: store.WebhookAttemptFailed, AttemptNumber: i + 1,
			StatusCode: 502, TransportError: "endpoint answered 502", ResponseBody: "upstream unavailable",
			SentAt: &sent, CreatedAt: sent,
		})
	}
	target := "/v1/webhooks/" + created.ID + "/events?sentAfter=" +
		url.QueryEscape(base.Add(30*time.Minute).Format(time.RFC3339)) + "&sentBefore=" +
		url.QueryEscape(base.Add(90*time.Minute).Format(time.RFC3339))
	rr := webhookREST(t, svc, http.MethodGet, target, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("events = %d %s", rr.Code, rr.Body.String())
	}
	var page []struct {
		WebhookEvent map[string]any `json:"webhookEvent"`
		Cursor       string         `json:"cursor"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &page); err != nil || len(page) != 1 {
		t.Fatalf("events page = %+v, err %v", page, err)
	}
	event := page[0].WebhookEvent
	for _, key := range []string{"id", "eventId", "eventType", "sentAt", "statusCode", "responseBody"} {
		if _, ok := event[key]; !ok {
			t.Errorf("webhookEvent missing %q: %v", key, event)
		}
	}
	if _, hasError := event["error"]; hasError {
		t.Fatalf("HTTP response must not also expose transport error: %v", event)
	}

	bad := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+created.ID+"/events?sentAfter=not-a-time", "")
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad sentAfter = %d %s", bad.Code, bad.Body.String())
	}

	filtered := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+created.ID+"/events?status=failed", "")
	if filtered.Code != http.StatusOK || !strings.Contains(filtered.Body.String(), `"eventId":"evt-stable"`) {
		t.Fatalf("failed filter = %d %s", filtered.Code, filtered.Body.String())
	}
}

func TestRESTWebhookResendRequiresKeyAndIsIdempotent(t *testing.T) {
	svc, st := newTestService()
	created, err := svc.Create(t.Context(), CreateRequest{
		Name: "resend", URL: "https://events.example/h", EventTypes: []string{}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	st.deliveries[created.ID] = []store.WebhookAttempt{{
		ID: "whd-source", NotificationID: "whd-parent", EndpointID: created.ID,
		EventID: "evt-stable", EventType: TypeDeployEnded, ServiceID: "srv-1",
		Status: store.WebhookAttemptFailed, AttemptNumber: 1, StatusCode: http.StatusBadGateway,
		Payload: `{"type":"deploy_ended"}`, SentAt: &sent, CreatedAt: sent,
	}}
	path := "/v1/webhooks/" + created.ID + "/events/whd-source/resend"

	missing := webhookREST(t, svc, http.MethodPost, path, "")
	if missing.Code != http.StatusBadRequest || !strings.Contains(missing.Body.String(), WebhookResendIdempotencyKeyInvalidCode) {
		t.Fatalf("missing key = %d %s", missing.Code, missing.Body.String())
	}

	headers := map[string]string{"Idempotency-Key": "resend-key-0001"}
	first := webhookRESTWithHeaders(t, svc, http.MethodPost, path, "", headers)
	second := webhookRESTWithHeaders(t, svc, http.MethodPost, path, "", headers)
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("resend statuses = %d/%d: %s / %s", first.Code, second.Code, first.Body.String(), second.Body.String())
	}
	one, two := decodeObject(t, first), decodeObject(t, second)
	if one["id"] == "" || one["id"] != two["id"] || one["status"] != DeliveryPending || one["eventId"] != "evt-stable" {
		t.Fatalf("idempotent resend = first %v second %v", one, two)
	}
	if one["requestBody"] != `{"type":"deploy_ended"}` || one["attemptNumber"] != float64(2) {
		t.Fatalf("resend evidence = %v", one)
	}
}

// Render's Terraform provider creates a render_webhook with no event_filter
// as "eventFilter": null, which Render answers 201 and stores as the
// all-events subscription (w9/m472 t002, the provider's
// webhook/resource/testdata/webhooks_resource_cassette.yaml). bex stores it as
// the same empty filter [] gives, which the worker delivers every event to,
// and reads it back as []: the provider maps [] and null alike to an unset
// event_filter, so the next plan is clean. An omitted filter keeps its 400.
func TestRenderRESTCreateWithNullEventFilterSubscribesToEveryEvent(t *testing.T) {
	svc, st := newTestService()
	svc.Authz = manageChecker{admin: "id-admin"}
	adminCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-admin", Method: "session"})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := rendertest.Wrap(t, mux, rendertest.Load(t).MuxMatcher(mux))
	create := func(name, filter string) *httptest.ResponseRecorder {
		t.Helper()
		body := `{"enabled":true,` + filter + `"name":"` + name + `","ownerId":"default","url":"https://hooks.example.com/` + name + `"}`
		req := httptest.NewRequestWithContext(core.WithStrictJSONDecoding(adminCtx), http.MethodPost, "/v1/webhooks", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	byName := map[string]store.WebhookEndpoint{}
	for _, tc := range []struct{ name, filter string }{
		{"terraform", `"eventFilter":null,`},
		{"explicit", `"eventFilter":[],`},
	} {
		rr := create(tc.name, tc.filter)
		if rr.Code != http.StatusCreated {
			t.Fatalf("create %s = %d %s", tc.filter, rr.Code, rr.Body.String())
		}
		created := decodeObject(t, rr)
		if filter, ok := created["eventFilter"].([]any); !ok || len(filter) != 0 {
			t.Fatalf("create %s eventFilter = %#v, want []", tc.filter, created["eventFilter"])
		}
		byName[tc.name] = st.rows[created["id"].(string)]
	}
	if got := byName["terraform"].EventTypes; got == nil || len(got) != 0 {
		t.Errorf("null eventFilter stored %#v, want the empty all-events filter", got)
	}
	if !slices.Equal(byName["terraform"].EventTypes, byName["explicit"].EventTypes) {
		t.Errorf("null stored %v, [] stored %v: want the same subscription", byName["terraform"].EventTypes, byName["explicit"].EventTypes)
	}

	for _, tc := range []struct{ filter, want string }{
		{``, "WEBHOOK_EVENT_FILTER_REQUIRED"},
		{`"eventFilter":"deploy_ended",`, "bad request"},
	} {
		if rr := create("refused", tc.filter); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), tc.want) {
			t.Errorf("create %q = %d %s, want 400 %s", tc.filter, rr.Code, rr.Body.String(), tc.want)
		}
	}
}

// Render's Terraform provider sends every update of a render_webhook as
// "eventFilter": null when its configuration has no event_filter or an empty
// one (webhookUpdate always sends a pointer to the list), then stores the
// response as its state. No recording shows Render's answer, so bex reads null
// as every event, the provider's own meaning: dropping event_filter from a
// filtered webhook converges, and a rename of an all-events webhook stays one
// (w9/103). An omitted filter keeps the current one, as Render's PATCH does.
func TestRenderRESTPatchWithNullEventFilterSubscribesToEveryEvent(t *testing.T) {
	svc, st := newTestService()
	svc.Authz = manageChecker{admin: "id-admin"}
	adminCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-admin", Method: "session"})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := rendertest.Wrap(t, mux, rendertest.Load(t).MuxMatcher(mux))
	send := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(core.WithStrictJSONDecoding(adminCtx), method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}
	createdRR := send(http.MethodPost, "/v1/webhooks",
		`{"enabled":true,"eventFilter":["deploy_ended"],"name":"filtered","ownerId":"default","url":"https://hooks.example.com/filtered"}`)
	if createdRR.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", createdRR.Code, createdRR.Body.String())
	}
	id := decodeObject(t, createdRR)["id"].(string)
	patch := func(body string, wantName string, wantFilter []string) {
		t.Helper()
		rr := send(http.MethodPatch, "/v1/webhooks/"+id, body)
		if rr.Code != http.StatusOK {
			t.Fatalf("patch %s = %d %s", body, rr.Code, rr.Body.String())
		}
		patched := decodeObject(t, rr)
		filter, ok := patched["eventFilter"].([]any)
		if !ok || patched["name"] != wantName || len(filter) != len(wantFilter) {
			t.Fatalf("patch %s = %v, want name %q and eventFilter %v", body, patched, wantName, wantFilter)
		}
		for i, want := range wantFilter {
			if filter[i] != want {
				t.Fatalf("patch %s eventFilter = %v, want %v", body, filter, wantFilter)
			}
		}
		if stored := st.rows[id].EventTypes; stored == nil || !slices.Equal(stored, wantFilter) {
			t.Fatalf("patch %s stored %#v, want %v", body, stored, wantFilter)
		}
	}

	patch(`{"name":"kept"}`, "kept", []string{"deploy_ended"})
	patch(`{"enabled":true,"eventFilter":null,"name":"renamed","url":"https://hooks.example.com/filtered"}`, "renamed", []string{})
	patch(`{"eventFilter":["deploy_started"]}`, "renamed", []string{"deploy_started"})
	patch(`{"name":"renamed-again","eventFilter":null}`, "renamed-again", []string{})

	if rr := send(http.MethodPatch, "/v1/webhooks/"+id, `{"eventFilter":"deploy_ended"}`); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "eventFilter") {
		t.Errorf("patch with a string eventFilter = %d %s, want 400 naming eventFilter", rr.Code, rr.Body.String())
	}
}
