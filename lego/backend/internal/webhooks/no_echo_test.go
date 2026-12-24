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
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// noEchoMarker stands for a secret pasted into the wrong field.
const noEchoMarker = "SECRET-MARKER-7f3a"

// assertNoEcho checks a coded refusal keeps its code and class and repeats the
// marker in neither its message nor its params (GraphQL extensions, REST
// params).
func assertNoEcho(t *testing.T, name string, err error, code string, class error) *core.CodedError {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != code || !errors.Is(err, class) {
		t.Fatalf("%s = %#v, want %s wrapping %v", name, err, code, class)
	}
	if strings.Contains(err.Error(), noEchoMarker) || strings.Contains(fmt.Sprint(coded.Extensions()), noEchoMarker) {
		t.Errorf("%s repeats the value: %q, extensions %v", name, err.Error(), coded.Extensions())
	}
	return coded
}

// An event type outside the vocabulary is named by its index in eventTypes,
// never by its value (w34-routine/433), on the verb, REST, GraphQL and MCP.
func TestUnknownEventTypeNamesItsIndexNotItsValue(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	_, err := svc.Create(ctx, CreateRequest{Name: "hook", URL: "https://example.com/hook",
		EventTypes: []string{TypeDeployStarted, noEchoMarker}, Enabled: true})
	coded := assertNoEcho(t, "Create", err, WebhookEventFilterInvalidCode, core.ErrBadRequest)
	if !strings.Contains(err.Error(), "eventTypes[1]") || coded.Params["field"] != "eventTypes" {
		t.Errorf("Create = %q params %v, want it to name eventTypes[1]", err.Error(), coded.Params)
	}

	created, err := svc.Create(ctx, CreateRequest{Name: "hook", URL: "https://example.com/hook", EventTypes: []string{}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	types := []string{noEchoMarker}
	_, err = svc.Update(ctx, "", created.ID, UpdateRequest{EventTypes: &types})
	assertNoEcho(t, "Update", err, WebhookEventFilterInvalidCode, core.ErrBadRequest)

	rec := webhookREST(t, svc, http.MethodPost, "/v1/webhooks",
		`{"ownerId":"default","name":"hook","url":"https://example.com/hook","enabled":true,"eventFilter":["`+noEchoMarker+`"]}`)
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), noEchoMarker) || !strings.Contains(rec.Body.String(), WebhookEventFilterInvalidCode) {
		t.Errorf("REST create = %d %s, want the 400 without the value", rec.Code, rec.Body)
	}

	schema := webhookGraphQLSchema(t, svc)
	for name, query := range map[string]string{
		"GraphQL create": `mutation { createWebhookEndpoint(name:"hook", url:"https://example.com/hook", eventTypes:["` + noEchoMarker + `"], enabled:true) { id } }`,
		"GraphQL update": `mutation { updateWebhookEndpoint(id:"` + created.ID + `", eventTypes:["` + noEchoMarker + `"]) { id } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || strings.Contains(string(raw), noEchoMarker) || !strings.Contains(string(raw), WebhookEventFilterInvalidCode) {
			t.Errorf("%s errors = %s, want the coded refusal without the value", name, raw)
		}
	}

	client := webhookMCPClient(t, ctx, svc)
	for name, call := range map[string]*mcp.CallToolParams{
		"MCP create": {Name: "create_webhook_endpoint", Arguments: map[string]any{
			"name": "hook", "url": "https://example.com/hook", "eventTypes": []string{noEchoMarker}, "enabled": true}},
		"MCP update": {Name: "update_webhook_endpoint", Arguments: map[string]any{
			"id": created.ID, "eventTypes": []string{noEchoMarker}}},
	} {
		res, err := client.CallTool(ctx, call)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.Content)
		if !res.IsError || strings.Contains(string(raw), noEchoMarker) {
			t.Errorf("%s = %s, want an error without the value", name, raw)
		}
	}
}

// A resend naming an endpoint or a delivery that does not exist answers its
// 404 code with no id in params or extensions (w34-routine/469).
func TestResendNotFoundCarriesNoCallerID(t *testing.T) {
	svc, st := newTestService()
	ctx := context.Background()
	created, err := svc.Create(ctx, CreateRequest{Name: "hook", URL: "https://example.com/hook", EventTypes: []string{}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	st.deliveries[created.ID] = []store.WebhookAttempt{{
		ID: "whd-source", NotificationID: "whd-parent", EndpointID: created.ID, EventID: "evt-1",
		EventType: TypeDeployEnded, AttemptNumber: 1, Status: store.WebhookAttemptFailed, Payload: `{}`, SentAt: &sent, CreatedAt: sent,
	}}

	_, err = svc.Resend(ctx, "", noEchoMarker, "whd-source", "no-echo-endpoint-0001")
	assertNoEcho(t, "Resend endpoint", err, WebhookEndpointNotFoundCode, core.ErrNotFound)
	_, err = svc.Resend(ctx, "", created.ID, noEchoMarker, "no-echo-delivery-0001")
	assertNoEcho(t, "Resend delivery", err, WebhookDeliveryNotFoundCode, core.ErrNotFound)

	for name, tc := range map[string]struct{ endpoint, attempt, code string }{
		"endpoint": {noEchoMarker, "whd-source", WebhookEndpointNotFoundCode},
		"delivery": {created.ID, noEchoMarker, WebhookDeliveryNotFoundCode},
	} {
		rec := webhookRESTWithHeaders(t, svc, http.MethodPost, "/v1/webhooks/"+tc.endpoint+"/events/"+tc.attempt+"/resend", "",
			map[string]string{"Idempotency-Key": "no-echo-rest-" + name})
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), noEchoMarker) || !strings.Contains(rec.Body.String(), tc.code) {
			t.Errorf("REST resend %s = %d %s, want the 404 without the id", name, rec.Code, rec.Body)
		}
		res := graphql.Do(graphql.Params{Schema: webhookGraphQLSchema(t, svc), Context: ctx, RequestString: fmt.Sprintf(
			`mutation { resendWebhookDelivery(endpointId:%q, attemptId:%q, idempotencyKey:"no-echo-gql-%s") { id } }`, tc.endpoint, tc.attempt, name)})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || strings.Contains(string(raw), noEchoMarker) || !strings.Contains(string(raw), tc.code) {
			t.Errorf("GraphQL resend %s errors = %s, want the 404 without the id", name, raw)
		}
	}
}

// A resend whose idempotency key the pattern refuses names the key as its
// surface takes it, and every rule it breaks: the length, the characters and
// the first one (w34-routine/569).
func TestResendNamesTheIdempotencyKeyAsItsSurfaceTakesIt(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	created, err := svc.Create(ctx, CreateRequest{Name: "hook", URL: "https://example.com/hook", EventTypes: []string{}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// Long enough and of accepted characters, but it starts with a hyphen.
	const key = "-starts-with-a-hyphen"
	const rule = " must be 8 to 128 letters, digits, dots, underscores, colons, or hyphens, and start with a letter or digit"

	rec := webhookRESTWithHeaders(t, svc, http.MethodPost, "/v1/webhooks/"+created.ID+"/events/whd-source/resend", "",
		map[string]string{"Idempotency-Key": key})
	gql := graphql.Do(graphql.Params{Schema: webhookGraphQLSchema(t, svc), Context: ctx, RequestString: fmt.Sprintf(
		`mutation { resendWebhookDelivery(endpointId:%q, attemptId:"whd-source", idempotencyKey:%q) { id } }`, created.ID, key)})
	gqlRaw, _ := json.Marshal(gql.Errors)
	res, err := webhookMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "resend_webhook_delivery", Arguments: map[string]any{
		"endpointId": created.ID, "attemptId": "whd-source", "idempotencyKey": key}})
	if err != nil {
		t.Fatal(err)
	}
	mcpRaw, _ := json.Marshal(res.Content)

	for _, tc := range []struct{ surface, name, got string }{
		{"REST", "Idempotency-Key", rec.Body.String()},
		{"GraphQL", "idempotencyKey", string(gqlRaw)},
		{"MCP", "idempotencyKey", string(mcpRaw)},
	} {
		if !strings.Contains(tc.got, tc.name+rule) || !strings.Contains(tc.got, WebhookResendIdempotencyKeyInvalidCode) || strings.Contains(tc.got, key) {
			t.Errorf("%s = %s, want the coded refusal of %s without its value", tc.surface, tc.got, tc.name)
		}
	}
}
