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

package notifications

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

func TestDeviceSubscriptionRESTAndGraphQLStaySecretFree(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession, Human: true})
	newService := func() *Service {
		return newTestService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil, nil)
	}

	restSvc := newService()
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/notification-device-subscriptions", strings.NewReader(`{
		"deviceId":"phone", "sessionId":"session-rest", "provider":"expo", "platform":"ios",
		"token":"ExponentPushToken[rest-secret]"
	}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("REST register = %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "rest-secret") || strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("REST response leaked token: %s", rec.Body)
	}

	gqlSvc := newService()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `mutation {
			registerNotificationDeviceSubscription(
				deviceId:"phone", sessionId:"session-graphql", provider:"expo", platform:"android",
				token:"ExponentPushToken[graphql-secret]"
			) { deviceId provider platform preferenceRef createdAt updatedAt lastRegisteredAt }
		}`,
	})
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL register errors: %v", result.Errors)
	}
	raw, _ := json.Marshal(result.Data)
	if strings.Contains(string(raw), "graphql-secret") || strings.Contains(string(raw), `"token"`) {
		t.Fatalf("GraphQL response leaked token: %s", raw)
	}

	// The output type has no token field at all, not merely a redacted value.
	probe := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `{ notificationDeviceSubscriptions { deviceId token } }`,
	})
	if len(probe.Errors) == 0 {
		t.Fatal("GraphQL unexpectedly exposed a token field")
	}
}

// REST and GraphQL revoke a login session's registrations alike: the same
// count, and the same refusal of a malformed id.
func TestRevokeDeviceSessionRESTAndGraphQLAgree(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession, Human: true})
	svc := newTestService(newFakeStore(), coretest.Members{"alice": {"tea-a", "tea-b"}}, nil, nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	seed := func() {
		t.Helper()
		for _, workspace := range []string{"tea-a", "tea-b"} {
			if _, err := svc.RegisterDeviceSubscription(core.WithWorkspace(ctx, workspace), RegisterDeviceInput{
				DeviceID: "phone", SessionID: "session", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[" + workspace + "]",
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	rest := func(session string) (int, string) {
		req := httptest.NewRequest(http.MethodDelete, "/v1/notification-device-subscriptions/phone/sessions/"+session, nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	gql := func(session string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString:  `mutation ($s: String!) { revokeNotificationDeviceSession(deviceId: "phone", sessionId: $s) }`,
			VariableValues: map[string]any{"s": session}})
	}
	seed()
	if code, body := rest("session"); code != http.StatusOK || body != `{"revoked":2}` {
		t.Fatalf("REST = %d %s", code, body)
	}
	seed()
	if res := gql("session"); len(res.Errors) > 0 || res.Data.(map[string]any)["revokeNotificationDeviceSession"] != 2 {
		t.Fatalf("GraphQL = %+v", res)
	}
	const refusal = "sessionId must be a safe opaque identifier"
	if code, body := rest("bad%20id"); code != http.StatusBadRequest || !strings.Contains(body, refusal) {
		t.Errorf("REST malformed = %d %s", code, body)
	}
	if res := gql("bad id"); len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, refusal) {
		t.Errorf("GraphQL malformed = %+v", res.Errors)
	}
}

func TestWebPushSubscriptionRESTAndGraphQLStaySecretFree(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession, Human: true})
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p256dh := base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())
	auth := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{5}, 16))
	endpoint := "https://fcm.googleapis.com/fcm/send/webpush-secret"

	newService := func() *Service {
		return newTestService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil, nil)
	}
	restSvc := newService()
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	body := `{"browserId":"wp-one","endpoint":"` + endpoint + `","p256dh":"` + p256dh + `","auth":"` + auth + `"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/notification-webpush-subscriptions", strings.NewReader(body)).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("REST register = %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "webpush-secret") || strings.Contains(rec.Body.String(), `"endpoint"`) || strings.Contains(rec.Body.String(), `"p256dh"`) {
		t.Fatalf("REST response leaked capability: %s", rec.Body)
	}

	gqlSvc := newService()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `mutation {
			registerNotificationWebPushSubscription(
				browserId:"wp-one", endpoint:"` + endpoint + `", p256dh:"` + p256dh + `", auth:"` + auth + `"
			) { browserId createdAt updatedAt lastRegisteredAt }
		}`,
	})
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL register errors: %v", result.Errors)
	}
	raw, _ := json.Marshal(result.Data)
	if strings.Contains(string(raw), "webpush-secret") || strings.Contains(string(raw), `"endpoint"`) {
		t.Fatalf("GraphQL response leaked capability: %s", raw)
	}
	probe := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `{ notificationWebPushSubscriptions { browserId endpoint p256dh auth } }`,
	})
	if len(probe.Errors) == 0 {
		t.Fatal("GraphQL unexpectedly exposed webpush secrets")
	}
}
