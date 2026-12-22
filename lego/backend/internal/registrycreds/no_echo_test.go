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

package registrycreds

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// noEchoMarker stands for a token pasted into the wrong field. It is a valid
// registry host once lowercased, so it also reaches the registry/host match.
const noEchoMarker = "SECRET-MARKER-7f3a"

func echoesMarker(s string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(noEchoMarker))
}

// A registry or host refusal names the field and what it accepts, never the
// value the caller sent, on the verb, REST, GraphQL and MCP (w34-routine/430).
func TestRegistryAndHostRefusalsNeverEchoTheValue(t *testing.T) {
	s, _, _ := newTestService()
	ctx := context.Background()

	for name, req := range map[string]CreateRequest{
		"registry":          {Registry: noEchoMarker, Username: "u", Secret: "t"},
		"host":              {Host: "https://" + noEchoMarker + "/bad/path", Username: "u", Secret: "t"},
		"registry and host": {Registry: "GITHUB", Host: noEchoMarker, Username: "u", Secret: "t"},
	} {
		_, err := s.Create(ctx, req)
		if !errors.Is(err, core.ErrBadRequest) || echoesMarker(err.Error()) {
			t.Errorf("Create(%s) = %v, want a 400 that does not repeat the value", name, err)
		}
	}
	if err := createHostErr("GITHUB", noEchoMarker); !strings.Contains(err, "GITHUB takes ghcr.io") {
		t.Errorf("mismatch = %q, want it to name the host GITHUB takes", err)
	}

	_, mux := testMux()
	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	created := do(http.MethodPost, "/v1/registrycredentials", `{"name":"h","registry":"GITHUB","username":"u","authToken":"t"}`)
	var row credentialWire
	if err := json.Unmarshal(created.Body.Bytes(), &row); err != nil || row.ID == "" {
		t.Fatalf("create fixture = %d %s", created.Code, created.Body)
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"REST create registry": do(http.MethodPost, "/v1/registrycredentials", `{"registry":"`+noEchoMarker+`","username":"u","authToken":"t"}`),
		"REST create host":     do(http.MethodPost, "/v1/registrycredentials", `{"host":"https://`+noEchoMarker+`/bad/path","username":"u","authToken":"t"}`),
		"REST create mismatch": do(http.MethodPost, "/v1/registrycredentials", `{"registry":"GITHUB","host":"`+noEchoMarker+`","username":"u","authToken":"t"}`),
		"REST list type":       do(http.MethodGet, "/v1/registrycredentials?type="+noEchoMarker, ""),
		"REST patch registry":  do(http.MethodPatch, "/v1/registrycredentials/"+row.ID, `{"registry":"`+noEchoMarker+`"}`),
	} {
		if rec.Code != http.StatusBadRequest || echoesMarker(rec.Body.String()) {
			t.Errorf("%s = %d %s, want a 400 that does not repeat the value", name, rec.Code, rec.Body)
		}
	}

	schema := testSchema(s)
	for name, args := range map[string]string{
		"GraphQL create registry": `registry: "` + noEchoMarker + `"`,
		"GraphQL create host":     `host: "https://` + noEchoMarker + `/bad/path"`,
		"GraphQL create mismatch": `registry: "GITHUB", host: "` + noEchoMarker + `"`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `mutation { createRegistryCredential(` + args + `, username: "u", authToken: "t") { id } }`})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || echoesMarker(string(raw)) {
			t.Errorf("%s errors = %s, want one that does not repeat the value", name, raw)
		}
	}

	// MCP: the schema carries the enum, so the SDK refuses a bad registry
	// before the tool runs (the server redacts that refusal, internal/api);
	// the verb's own refusals reach the tool error and repeat nothing.
	server := mcp.NewServer(&mcp.Implementation{Name: "registry-no-echo", Version: "0"}, nil)
	s.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	tools, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var enum []any
	for _, tool := range tools.Tools {
		if tool.Name == "create_registry_credential" {
			raw, _ := json.Marshal(tool.InputSchema)
			var schema struct {
				Properties map[string]struct {
					Enum []any `json:"enum"`
				} `json:"properties"`
			}
			_ = json.Unmarshal(raw, &schema)
			enum = schema.Properties["registry"].Enum
		}
	}
	if want := []any{"GITHUB", "GITLAB", "DOCKER", "GOOGLE_ARTIFACT", "AWS_ECR"}; !slices.Equal(enum, want) {
		t.Errorf("create_registry_credential registry enum = %v, want %v", enum, want)
	}
	for name, args := range map[string]map[string]any{
		"MCP create host":     {"host": "https://" + noEchoMarker + "/bad/path", "username": "u", "authToken": "t"},
		"MCP create mismatch": {"registry": "GITHUB", "host": noEchoMarker, "username": "u", "authToken": "t"},
	} {
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "create_registry_credential", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res.Content)
		if !res.IsError || echoesMarker(string(raw)) {
			t.Errorf("%s = %s, want an error that does not repeat the value", name, raw)
		}
	}
}

func createHostErr(registry, host string) string {
	_, err := createHost(registry, host)
	if err == nil {
		return ""
	}
	return err.Error()
}
