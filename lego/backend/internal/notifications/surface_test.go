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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestUpdateSettingsThreeSurfaceParity pins deployFailed as the writable field
// on REST, GraphQL, and MCP, with deployStarted and deploySucceeded optional
// and always false (w6/238, w6/277). Each adapter drives the same service method and
// returns the identical three-field settings view.
func TestUpdateSettingsThreeSurfaceParity(t *testing.T) {
	want := SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: false}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice"})

	newService := func() *Service {
		return newTestService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil, nil)
	}

	// REST.
	restSvc := newService()
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(`{"deployStarted":false,"deploySucceeded":false,"deployFailed":false}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST status = %d: %s", rec.Code, rec.Body)
	}
	var rest SettingsView
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("REST decode: %v", err)
	}

	// GraphQL (deploySucceeded omitted).
	gqlSvc := newService()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("GraphQL schema: %v", err)
	}
	result := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateNotificationSettings(deployFailed: false) { deployStarted deploySucceeded deployFailed } }`,
		Context:       ctx,
	})
	if len(result.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", result.Errors)
	}
	rawGQL, _ := json.Marshal(result.Data)
	var gql struct {
		Settings SettingsView `json:"updateNotificationSettings"`
	}
	if err := json.Unmarshal(rawGQL, &gql); err != nil {
		t.Fatalf("GraphQL decode: %v", err)
	}

	// MCP (deploySucceeded omitted).
	mcpSvc := newService()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	mcpSvc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("MCP server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("MCP client connect: %v", err)
	}
	defer cs.Close()
	mcpResult, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_notification_settings",
		Arguments: map[string]any{
			"deployFailed": false,
		},
	})
	if err != nil || mcpResult.IsError {
		t.Fatalf("MCP update: err=%v result=%+v", err, mcpResult)
	}
	rawMCP, _ := json.Marshal(mcpResult.StructuredContent)
	var mcpSettings SettingsView
	if err := json.Unmarshal(rawMCP, &mcpSettings); err != nil {
		t.Fatalf("MCP decode: %v", err)
	}

	if rest != want || gql.Settings != want || mcpSettings != want {
		t.Fatalf("settings drift: REST=%+v GraphQL=%+v MCP=%+v want=%+v", rest, gql.Settings, mcpSettings, want)
	}
}

// TestUnemailedEventTrueRefusedAcrossSurfaces pins w6/238 and w6/277: enabling
// deploySucceeded or deployStarted is refused by name on REST, GraphQL, and
// MCP without mutating stored preferences.
func TestUnemailedEventTrueRefusedAcrossSurfaces(t *testing.T) {
	for _, field := range []string{"deploySucceeded", "deployStarted"} {
		t.Run(field, func(t *testing.T) { testUnemailedEventTrueRefused(t, field) })
	}
}

func testUnemailedEventTrueRefused(t *testing.T, field string) {
	code := map[string]string{"deploySucceeded": "NOTIFICATION_DEPLOY_SUCCEEDED_UNSUPPORTED", "deployStarted": "NOTIFICATION_DEPLOY_STARTED_UNSUPPORTED"}[field]
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice"})

	// REST.
	restStore := newFakeStore()
	restSvc := newTestService(restStore, fakeWorkspace{"alice": "tea-a"}, nil, nil)
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(`{"`+field+`":true}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), code) || !strings.Contains(rec.Body.String(), `"`+field+`"`) {
		t.Fatalf("REST status=%d body=%s, want 400 %s naming %s", rec.Code, rec.Body, code, field)
	}
	if len(restStore.rows) != 0 {
		t.Fatalf("REST refusal mutated store: %+v", restStore.rows)
	}

	// GraphQL.
	gqlStore := newFakeStore()
	gqlSvc := newTestService(gqlStore, fakeWorkspace{"alice": "tea-a"}, nil, nil)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("GraphQL schema: %v", err)
	}
	result := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateNotificationSettings(` + field + `: true, deployFailed: true) { deployStarted deploySucceeded deployFailed } }`,
		Context:       ctx,
	})
	if len(result.Errors) == 0 || !strings.Contains(result.Errors[0].Message, field) {
		t.Fatalf("GraphQL errors = %+v, want refusal naming %s", result.Errors, field)
	}
	if len(gqlStore.rows) != 0 {
		t.Fatalf("GraphQL refusal mutated store: %+v", gqlStore.rows)
	}

	// MCP.
	mcpStore := newFakeStore()
	mcpSvc := newTestService(mcpStore, fakeWorkspace{"alice": "tea-a"}, nil, nil)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	mcpSvc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("MCP server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("MCP client connect: %v", err)
	}
	defer cs.Close()
	mcpResult, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_notification_settings",
		Arguments: map[string]any{
			field: true, "deployFailed": true,
		},
	})
	if err == nil && (mcpResult == nil || !mcpResult.IsError) {
		t.Fatalf("MCP expected error for %s:true, got %+v", field, mcpResult)
	}
	if len(mcpStore.rows) != 0 {
		t.Fatalf("MCP refusal mutated store: %+v", mcpStore.rows)
	}
}

// TestRESTPatchNotificationSettingsIsPartial is w4/478: a field the body
// omits keeps its stored value, a body that names no choice the member has is a
// read, and an unknown field is a 400 that changes nothing.
func TestRESTPatchNotificationSettingsIsPartial(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice"})
	st := newFakeStore()
	svc := newTestService(st, fakeWorkspace{"alice": "tea-a"}, nil, nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	patch := func(body string) (int, SettingsView) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/v1/notification-settings", strings.NewReader(body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var got SettingsView
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return rec.Code, got
	}
	// Neither could undo a change of deployFailed made at the same moment.
	for _, body := range []string{`{}`, `{"deployStarted":false,"deploySucceeded":false}`} {
		if code, got := patch(body); code != 200 || got != defaultSettings || len(st.rows) != 0 {
			t.Errorf("PATCH %s = %d %+v and wrote %d rows, want the settings and no write", body, code, got, len(st.rows))
		}
	}
	for _, c := range []struct {
		body string
		code int
		want SettingsView
	}{
		{`{"deployStarted":false}`, 200, SettingsView{DeployFailed: true}},
		{`{"deployFailed":false}`, 200, SettingsView{}},
		{`{"deploySucceeded":false}`, 200, SettingsView{}},
		{`{"deployStarted":true}`, 400, SettingsView{}},
		{`{"deploySucceeded":true}`, 400, SettingsView{}},
		{`{"notificationsToSend":"bogus"}`, 400, SettingsView{}},
		{`{"deployFailed":"yes"}`, 400, SettingsView{}},
		{`{}`, 200, SettingsView{}},
	} {
		code, got := patch(c.body)
		if code != c.code || (code == 200 && got != c.want) {
			t.Errorf("PATCH %s = %d %+v, want %d %+v", c.body, code, got, c.code, c.want)
		}
	}
}
