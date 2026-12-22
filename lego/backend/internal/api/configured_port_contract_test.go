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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m1203: Render's API has no port field, so REST, GraphQL and MCP refuse one
// with the same code and message on create, update and dry run. An update still
// takes the port the service has, and 0, which clears a stored one.
func TestConfiguredPortContractAcrossSurfaces(t *testing.T) {
	const repo = "https://github.com/acme/web"
	const workspace = "tea-cli"
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelServiceName: "web", core.LabelTenant: workspace}
	app.Spec = appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeWebService, Repo: repo, Branch: "main", Runtime: "node",
		BuildCommand: "true", StartCommand: "true", Tier: "free", Port: 18012, Replicas: 1,
	}
	cl := fakeClient(app)
	h, srv := serverWith(t, &core.Base{
		Client: cl, Namespace: "default", Workspace: fakeWorkspace{"client-1": workspace},
	}, Deps{})
	c := &contractHarness{t: t, h: h, mcp: mcpSessionAs(t, srv, "client-1")}
	appID := core.AppPublicID(app)
	patchPath := "/v1/services/" + appID
	state := func() appv1alpha1.App {
		t.Helper()
		var got appv1alpha1.App
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	export := func() []contractOutcome {
		return []contractOutcome{
			c.rest(http.MethodPost, "/v1/blueprints/generate", map[string]any{"serviceIds": []string{appID}}),
			c.gql(fmt.Sprintf(`query { generateBlueprint(serviceIds:[%q]) { manifest } }`, appID), nil),
			c.tool("generate_blueprint", map[string]any{"serviceIds": []string{appID}}),
		}
	}

	// Creates: REST's two spellings, GraphQL and MCP, dry run or not.
	restCreate := func(name string, dryRun bool, top, nested any) contractOutcome {
		details := map[string]any{"runtime": "node", "plan": "free",
			"envSpecificDetails": map[string]any{"buildCommand": "true", "startCommand": "true"}}
		body := map[string]any{"type": "web_service", "name": name, "ownerId": workspace, "repo": repo, "branch": "main",
			"dryRun": dryRun, "serviceDetails": details}
		if top != nil {
			body["port"] = top
		}
		if nested != nil {
			details["port"] = nested
		}
		return c.rest(http.MethodPost, "/v1/services", body)
	}
	creates := func(name string, dryRun bool, port int32) map[string]contractOutcome {
		return map[string]contractOutcome{
			"REST port":                restCreate(name, dryRun, port, nil),
			"REST serviceDetails.port": restCreate(name, dryRun, nil, port),
			"GraphQL": c.gql(fmt.Sprintf(`mutation { createService(ownerId:%q, name:%q, type:"web_service", repo:%q, branch:"main",
				runtime:"node", plan:"free", buildCommand:"true", startCommand:"true", port:%d, dryRun:%t) { id } }`,
				workspace, name, repo, port, dryRun), nil),
			"MCP": c.tool("create_web_service", map[string]any{
				"name": name, "runtime": "node", "plan": "free", "repo": repo, "branch": "main",
				"buildCommand": "true", "startCommand": "true", "port": port, "dryRun": dryRun,
			}),
		}
	}
	updates := func(port int32) map[string]contractOutcome {
		nested := map[string]any{"serviceDetails": map[string]any{"port": port}}
		return map[string]contractOutcome{
			"REST PATCH dry run":            c.rest(http.MethodPatch, patchPath+"?dryRun=true", nested),
			"REST PATCH serviceDetails":     c.rest(http.MethodPatch, patchPath, nested),
			"REST PATCH top level":          c.rest(http.MethodPatch, patchPath, map[string]any{"port": port}),
			"GraphQL setPort":               c.gql(fmt.Sprintf(`mutation { setPort(id:%q, port:%d) { id } }`, appID, port), nil),
			"MCP update_service":            c.tool("update_service", map[string]any{"serviceId": appID, "port": port}),
			"MCP update_service as dry run": c.tool("update_service", map[string]any{"serviceId": appID, "port": port, "dryRun": true}),
		}
	}
	const message = "a service has no port setting, as on Render: set its PORT environment variable to the port it listens on"
	reject := func(outcomes map[string]contractOutcome) {
		t.Helper()
		for name, got := range outcomes {
			// REST carries no code of bex's own on Render's operations
			// (core.FilterErrorCodes, w8/411); MCP puts it in the text.
			coded := strings.HasPrefix(name, "REST") || strings.Contains(got.code+got.detail, "SERVICE_PORT_UNSUPPORTED")
			if !got.refused || !coded || !strings.Contains(got.detail, message) {
				t.Errorf("%s = %+v, want the port refusal", name, got)
			}
		}
	}
	unwritten := func(before appv1alpha1.App) {
		t.Helper()
		var services appv1alpha1.AppList
		if err := cl.List(t.Context(), &services); err != nil {
			t.Fatal(err)
		}
		if after := state(); len(services.Items) != 1 || after.ResourceVersion != before.ResourceVersion {
			t.Fatal("a refused, echoed or dry-run port request changed persisted services")
		}
	}

	before := state()
	for _, port := range []int32{18013, 8080, 80} {
		reject(creates(fmt.Sprintf("new-web-%d", port), true, port))
		reject(creates(fmt.Sprintf("new-web-%d", port), false, port))
		reject(updates(port))
	}
	// The default is refused too, except where a read sent back as a create
	// carries it.
	reject(map[string]contractOutcome{"REST create, top-level default": restCreate("new-web", true, appv1alpha1.DefaultPort, nil)})
	c.mustWrite("a read's serviceDetails.port in a create", restCreate("new-web", true, nil, appv1alpha1.DefaultPort))
	for name, got := range updates(18012) {
		c.mustWrite(name+" of the current port", got)
	}
	unwritten(before)

	// The stored reserved port blocks an export until PORT names another.
	for _, got := range export() {
		if !got.refused || !strings.Contains(got.detail, "web") || !strings.Contains(got.detail, "has configured port 18012") ||
			!strings.Contains(got.detail, "set its PORT environment variable") {
			t.Fatalf("export = %+v, want a refusal naming the service and PORT", got)
		}
	}
	withPort := state()
	withPort.Spec.Env = []appv1alpha1.EnvVar{{Name: "PORT", Value: "8080"}}
	if err := cl.Update(t.Context(), &withPort); err != nil {
		t.Fatal(err)
	}
	for _, got := range export() {
		c.mustWrite("Blueprint export once PORT is set", got)
	}

	c.mustWrite("clear", c.gql(fmt.Sprintf(`mutation { setPort(id:%q, port:0) { id } }`, appID), nil))
	if got := state().Spec.Port; got != appv1alpha1.DefaultPort {
		t.Fatalf("cleared port = %d, want the default", got)
	}
}
