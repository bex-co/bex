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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// TestDeployCallsRefuseWhatTheRESTGateRefuses is w37/m978 through the composed
// stack: each deploy list or trigger input Render's OpenAPI refuses, which
// REST's request gate answers with a 400, GraphQL and MCP refuse too, all
// three in the same sentence, and no surface opens a deploy or a build.
// list_deploys relays a limit's, `received response code 400: …`, as Render's
// tool does (w6/476).
func TestDeployCallsRefuseWhatTheRESTGateRefuses(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web"}
	ds := &mcpBehaviorDeployStore{}
	h, srv := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{DeployStore: ds})
	cs := mcpSessionAs(t, srv, "user-1")

	// sentence is a refusal without the "bad request: " some surfaces lead with.
	sentence := func(message string) string { return strings.TrimPrefix(message, "bad request: ") }
	rest := func(t *testing.T, method, path, body string) string {
		t.Helper()
		rec := do(t, h, method, path, testToken, body)
		var refusal struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != http.StatusBadRequest || refusal.ID != "bad_request" {
			t.Fatalf("%s %s %s = %d %s, want a 400 bad_request", method, path, body, rec.Code, rec.Body)
		}
		return sentence(refusal.Message)
	}
	graphQL := func(t *testing.T, query string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"query": query})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		var out struct {
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Errors) != 1 {
			t.Fatalf("%s = %d %s, want one error", query, rec.Code, rec.Body)
		}
		return sentence(out.Errors[0].Message)
	}
	callMCP := func(t *testing.T, tool string, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || !res.IsError {
			t.Fatalf("%s(%v) = %v, err %v, want a refusal", tool, args, res, err)
		}
		return sentence(rendertest.MCPText(t, res))
	}

	// Render's sentences for a limit outside 0 to 100 (read live 2026-12-23,
	// w6/361); a zero is the first 1000 deploys (w6/m1164).
	const (
		negative   = "invalid limit: negative"
		tooLarge   = "invalid limit: too large"
		deployMode = "deployMode must be one of deploy_only|build_and_deploy"
		clearCache = "clearCache must be one of clear|do_not_clear"
	)
	for _, tc := range []struct {
		name, method, path, body, query, tool string
		args                                  map[string]any
		want                                  string
	}{
		{"limit -1", http.MethodGet, "/v1/services/srv-web/deploys?limit=-1", "", `{ deploys(serviceId: "web", limit: -1) { id } }`,
			"list_deploys", map[string]any{"serviceId": "web", "limit": -1}, negative},
		{"limit 200", http.MethodGet, "/v1/services/srv-web/deploys?limit=200", "", `{ deploys(serviceId: "web", limit: 200) { id } }`,
			"list_deploys", map[string]any{"serviceId": "web", "limit": 200}, tooLarge},
		{"status running", http.MethodGet, "/v1/services/srv-web/deploys?status=running", "", `{ deploys(serviceId: "web", status: ["running"]) { id } }`,
			"list_deploys", map[string]any{"serviceId": "web", "status": []string{"running"}},
			"invalid deploy status: running. valid statuses are [created build_in_progress update_in_progress live deactivated build_failed update_failed canceled pre_deploy_in_progress pre_deploy_failed queued]"},
		{"deployMode typo", http.MethodPost, "/v1/services/srv-web/deploys", `{"deployMode":"deploy-only"}`, `mutation { triggerDeploy(serviceId: "web", deployMode: "deploy-only") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "deployMode": "deploy-only"}, deployMode},
		{"empty deployMode", http.MethodPost, "/v1/services/srv-web/deploys", `{"deployMode":""}`, `mutation { triggerDeploy(serviceId: "web", deployMode: "") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "deployMode": ""}, deployMode},
		{"empty clearCache", http.MethodPost, "/v1/services/srv-web/deploys", `{"clearCache":""}`, `mutation { triggerDeploy(serviceId: "web", clearCache: "") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "clearCache": ""}, clearCache},
		// Render's OpenAPI admits a blank one of these three, so each surface's
		// own check refuses it, not the gate (w34-routine/581).
		{"empty commitId", http.MethodPost, "/v1/services/srv-web/deploys", `{"commitId":""}`, `mutation { triggerDeploy(serviceId: "web", commitId: "") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "commitId": ""},
			"commitId must name the commit to deploy; leave it out to deploy the newest commit on the service's branch"},
		{"blank imageUrl", http.MethodPost, "/v1/services/srv-web/deploys", `{"imageUrl":"  "}`, `mutation { triggerDeploy(serviceId: "web", imageUrl: "  ") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "imageUrl": "  "},
			"imageUrl must name the image to deploy; leave it out to deploy the service's saved image"},
		{"empty buildId", http.MethodPost, "/v1/services/srv-web/deploys", `{"buildId":""}`, `mutation { triggerDeploy(serviceId: "web", buildId: "") { id } }`,
			"trigger_deploy", map[string]any{"serviceId": "web", "buildId": ""},
			"buildId must name the build to deploy; leave it out to deploy the build source's current build"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rest(t, tc.method, tc.path, tc.body); got != tc.want {
				t.Errorf("REST = %q, want %q", got, tc.want)
			}
			if got := graphQL(t, tc.query); got != tc.want {
				t.Errorf("GraphQL = %q, want %q", got, tc.want)
			}
			want := tc.want
			if _, limited := tc.args["limit"]; limited {
				want = "received response code 400: " + want
			}
			if got := callMCP(t, tc.tool, tc.args); got != want {
				t.Errorf("MCP = %q, want %q", got, want)
			}
		})
	}
	// A build source's build refuses the same clearCache before its handler.
	if got := rest(t, http.MethodPost, "/v1/build-sources/bsr-00000000000000000000/builds", `{"clearCache":""}`); got != clearCache {
		t.Errorf("REST build = %q, want %q", got, clearCache)
	}
	if ds.deploys != 0 {
		t.Fatalf("refused calls opened %d deploys", ds.deploys)
	}
}
