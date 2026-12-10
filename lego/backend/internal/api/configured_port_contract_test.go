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
		var got appv1alpha1.App
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(app), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	reject := func(got contractOutcome, want string) {
		t.Helper()
		if !got.refused || !strings.Contains(got.detail, want) {
			t.Fatalf("response %+v, want refusal containing %q", got, want)
		}
	}
	export := func() []contractOutcome {
		return []contractOutcome{
			c.rest(http.MethodPost, "/v1/blueprints/generate", map[string]any{"serviceIds": []string{appID}}),
			c.gql(fmt.Sprintf(`query { generateBlueprint(serviceIds:[%q]) { manifest } }`, appID), nil),
			c.tool("generate_blueprint", map[string]any{"serviceIds": []string{appID}}),
		}
	}
	for _, got := range export() {
		reject(got, "has configured port 18012")
		if !strings.Contains(got.detail, "web") || !strings.Contains(got.detail, "change the service port") {
			t.Fatalf("export refusal does not identify what to fix: %s", got.detail)
		}
	}
	before := state()
	for _, port := range []int32{18012, 18013, 19099, 8080} {
		name := fmt.Sprintf("new-web-%d", port)
		createOutcomes := []contractOutcome{
			c.rest(http.MethodPost, "/v1/services?dryRun=true", map[string]any{
				"type": "web_service", "name": name, "ownerId": workspace, "repo": repo, "branch": "main", "port": port,
				"serviceDetails": map[string]any{"runtime": "node", "plan": "free",
					"envSpecificDetails": map[string]any{"buildCommand": "true", "startCommand": "true"}},
			}),
			c.gql(fmt.Sprintf(`mutation { createService(ownerId:%q, name:%q, type:"web_service", repo:%q, branch:"main",
				runtime:"node", plan:"free", buildCommand:"true", startCommand:"true", port:%d, dryRun:true) { id } }`,
				workspace, name, repo, port), nil),
			c.tool("create_web_service", map[string]any{
				"name": name, "runtime": "node", "plan": "free", "repo": repo, "branch": "main",
				"buildCommand": "true", "startCommand": "true", "port": port, "dryRun": true,
			}),
		}
		patch := map[string]any{"serviceDetails": map[string]any{"port": port}}
		dryRuns := []contractOutcome{
			c.rest(http.MethodPatch, patchPath+"?dryRun=true", patch),
			c.tool("update_service", map[string]any{"serviceId": appID, "port": port, "dryRun": true}),
		}
		if port == 8080 {
			for _, got := range append(createOutcomes, dryRuns...) {
				c.mustWrite("usable port dry run", got)
			}
			continue
		}
		updates := []contractOutcome{
			c.rest(http.MethodPatch, patchPath, patch),
			c.gql(fmt.Sprintf(`mutation { setPort(id:%q, port:%d) { id } }`, appID, port), nil),
			c.tool("update_service", map[string]any{"serviceId": appID, "port": port}),
		}
		for _, got := range append(append(createOutcomes, dryRuns...), updates...) {
			reject(got, fmt.Sprintf("port %d is reserved", port))
		}
	}
	var services appv1alpha1.AppList
	if err := cl.List(t.Context(), &services); err != nil {
		t.Fatal(err)
	}
	after := state()
	if len(services.Items) != 1 || after.ResourceVersion != before.ResourceVersion || after.Spec.Port != before.Spec.Port {
		t.Fatal("a refused or dry-run port request changed persisted services")
	}
	c.mustWrite("dashboard port correction", c.gql(fmt.Sprintf(`mutation { setPort(id:%q, port:8080) { id } }`, appID), nil))
	if got := state().Spec.Port; got != 8080 {
		t.Fatalf("saved port = %d, want 8080", got)
	}
	for _, got := range export() {
		c.mustWrite("Blueprint export after correction", got)
	}
}
