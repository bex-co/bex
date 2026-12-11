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

package apps

// blueprint_generate_repeat_test.go covers w36/007: a selection that names a
// resource twice exports it once, a build-source service whose Auto-Deploy is
// off exports autoDeployTrigger: off, and a self-check failure names the
// database or env group it came from.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The services[] entries of a generated manifest, by name, with how often
// each name appears.
func generatedServicesByName(t *testing.T, manifest string) (map[string]map[string]any, map[string]int) {
	t.Helper()
	var doc struct {
		Services []map[string]any `json:"services"`
	}
	if err := yaml.Unmarshal([]byte(manifest), &doc); err != nil {
		t.Fatalf("parse generated manifest: %v\n%s", err, manifest)
	}
	byName, counts := map[string]map[string]any{}, map[string]int{}
	for _, s := range doc.Services {
		name, _ := s["name"].(string)
		byName[name] = s
		counts[name]++
	}
	return byName, counts
}

// A service named twice by its id and once more by its name, beside a
// build-source service named twice whose Auto-Deploy is off: every surface
// answers the same file, which declares each service once, keeps Auto-Deploy
// off, plans no change against the services it came from, and creates the
// off service with Auto-Deploy off in a fresh workspace.
func TestGenerateBlueprintRepeatedSelectionAndBuildSourceAutoDeployOff(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceBlueprint}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAutoDeploy(ctx, "api", false); err != nil {
		t.Fatalf("SetAutoDeploy(api, false): %v", err)
	}
	siteID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", "site"))
	if !strings.HasPrefix(siteID, "srv-") {
		t.Fatalf("site's id = %q, want a srv- id", siteID)
	}
	selection := []string{siteID, "api", siteID, "site", "api"}

	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: selection})
	if err != nil {
		t.Fatalf("GenerateBlueprint(%v): %v", selection, err)
	}
	byName, counts := generatedServicesByName(t, out.Manifest)
	if len(counts) != 2 || counts["site"] != 1 || counts["api"] != 1 {
		t.Fatalf("services by name = %v, want site and api once each:\n%s", counts, out.Manifest)
	}
	if strings.Count(out.Manifest, "name: mono") != 1 {
		t.Errorf("the build source is declared more than once:\n%s", out.Manifest)
	}
	if got := byName["api"]["autoDeployTrigger"]; got != "off" {
		t.Errorf("api's autoDeployTrigger = %v, want off:\n%s", got, out.Manifest)
	}
	if got, ok := byName["site"]["autoDeployTrigger"]; ok {
		t.Errorf("site's Auto-Deploy is on, yet it exports autoDeployTrigger %v:\n%s", got, out.Manifest)
	}

	v, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate export = %+v, %v\n%s", v, err, out.Manifest)
	}
	for _, a := range v.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			t.Errorf("export re-plans %s %s as %s %v", a.Kind, a.Name, a.Operation, fieldPaths(a.ChangedFields))
		}
	}

	// REST, GraphQL and MCP answer the same file.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]any{"ownerId": "tea-a", "serviceIds": selection})
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/generate", strings.NewReader(string(body))).WithContext(ctx))
	var restOut GenerateBlueprintResult
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &restOut) != nil || restOut.Manifest != out.Manifest {
		t.Fatalf("REST generate = %d %s, want 200 with the same manifest", rec.Code, rec.Body.String())
	}
	res := graphql.Do(graphql.Params{
		Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString:  `query($ids: [String]) { generateBlueprint(ownerId: "tea-a", serviceIds: $ids) { manifest } }`,
		VariableValues: map[string]any{"ids": []any{siteID, "api", siteID, "site", "api"}},
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL generateBlueprint: %v", res.Errors)
	}
	if got := res.Data.(map[string]any)["generateBlueprint"].(map[string]any)["manifest"]; got != out.Manifest {
		t.Fatalf("GraphQL manifest differs:\n%v", got)
	}
	mcpRes, err := blueprintMCPSession(t, svc, ctx).CallTool(ctx, &mcp.CallToolParams{
		Name: "generate_blueprint", Arguments: map[string]any{"serviceIds": selection},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP generate_blueprint = %v (text %q)", err, mcpResultText(mcpRes))
	}
	raw, _ := json.Marshal(mcpRes.StructuredContent)
	var mcpOut GenerateBlueprintResult
	if json.Unmarshal(raw, &mcpOut) != nil || mcpOut.Manifest != out.Manifest {
		t.Fatalf("MCP manifest differs: %s", raw)
	}

	// Synced into a workspace that has none of it, the file keeps api's
	// Auto-Deploy off and leaves site's on.
	fresh, _, freshCtx := newBuildSourceService(t)
	freshCtx = core.WithWorkspace(freshCtx, "tea-a")
	if _, err := fresh.DeployStack(freshCtx, DeployRequest{OwnerID: "tea-a", Manifest: out.Manifest}); err != nil {
		t.Fatalf("apply export to a fresh workspace: %v", err)
	}
	if api := getTenantApp(t, fresh.Client, "tea-a", "api"); api.Spec.BuildSource == nil || api.Spec.AutoDeploy {
		t.Errorf("fresh api: buildSource %+v, autoDeploy %v; want linked with Auto-Deploy off", api.Spec.BuildSource, api.Spec.AutoDeploy)
	}
	if site := getTenantApp(t, fresh.Client, "tea-a", "site"); !site.Spec.AutoDeploy {
		t.Error("fresh site: Auto-Deploy off, want Render's default on")
	}
}

// Every resource family named twice exports once, in the order it was first
// named, and the file still validates.
func TestGenerateBlueprintRepeatedDatastoresAndEnvGroupsExportOnce(t *testing.T) {
	svc := generateFixtureService()
	svc.EnvGroupExport = fakeEnvGroupExport{groups: map[string]struct {
		name string
		keys []string
	}{
		"evg-shared": {name: "shared-config", keys: []string{"API_TOKEN"}},
		"evg-extra":  {name: "extra-config", keys: []string{"FLAG"}},
	}}
	out, err := svc.GenerateBlueprint(context.Background(), GenerateBlueprintRequest{
		ServiceIDs:  []string{"web", "web"},
		PostgresIDs: []string{"dpg-abc123", "dpg-abc123"},
		KeyValueIDs: []string{"red-xyz789", "red-xyz789"},
		EnvGroupIDs: []string{"evg-shared", "evg-extra", "evg-shared"},
	})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	for _, name := range []string{"web", "app-db", "app-cache", "shared-config", "extra-config"} {
		if n := strings.Count(out.Manifest, "name: "+name+"\n"); n != 1 {
			t.Errorf("%s is declared %d times, want once:\n%s", name, n, out.Manifest)
		}
	}
	if strings.Index(out.Manifest, "name: shared-config") > strings.Index(out.Manifest, "name: extra-config") {
		t.Errorf("env groups lost their first-named order:\n%s", out.Manifest)
	}
	if v, err := svc.ValidateBlueprint(context.Background(), "", out.Manifest, ""); err != nil || !v.Valid {
		t.Fatalf("generated manifest must self-validate: %+v err=%v\n%s", v, err, out.Manifest)
	}
}

// A self-check failure on a database or an env group names that resource, as
// one on a service already did (w4/193). Neither shape is one a create
// accepts: the fake client stores what the CRD and the env group service
// would refuse.
func TestGenerateBlueprintSelfCheckFailureNamesTheDatabaseOrEnvGroup(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-bad-plan", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "app-db", Plan: "cobol", Version: "16"},
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(db), Namespace: "default"}}
	svc.EnvGroupExport = fakeEnvGroupExport{groups: map[string]struct {
		name string
		keys []string
	}{
		"evg-ok":  {name: "ok-config", keys: []string{"A"}},
		"evg-bad": {name: "", keys: []string{"B"}},
	}}
	for _, tc := range []struct {
		name string
		req  GenerateBlueprintRequest
		want string
	}{
		{"database", GenerateBlueprintRequest{PostgresIDs: []string{"dpg-bad-plan", "dpg-bad-plan"}}, "dpg-bad-plan"},
		{"env group", GenerateBlueprintRequest{EnvGroupIDs: []string{"evg-ok", "evg-ok", "evg-bad"}}, "evg-bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.GenerateBlueprint(context.Background(), tc.req)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_GENERATE_FAILED" || coded.Params["resourceId"] != tc.want {
				t.Fatalf("self-check failure = %v, want BLUEPRINT_GENERATE_FAILED naming %s", err, tc.want)
			}
		})
	}
}
