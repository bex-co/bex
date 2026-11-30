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

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestBlueprintResourceSlugIsStableValidAndKeepsResourceNames(t *testing.T) {
	long1 := "gitpod-openvscode-server-example"
	long2 := "gitpod-openvscode-server-example-two"
	for in, want := range map[string]string{
		"api":       "api",
		"pgAdmin":   "pgadmin",
		"AlphaClaw": "alphaclaw",
		"My App!":   "my-app",
		"Ünï Form!": "uni-form",
		"my--app":   "my-app",
		"a---b--c":  "a-b-c",
	} {
		if got := blueprintResourceSlug(in); got != want {
			t.Errorf("blueprintResourceSlug(%q) = %q, want %q", in, got, want)
		}
	}
	a, b := blueprintResourceSlug(long1), blueprintResourceSlug(long2)
	if !appv1alpha1.ValidResourceName(a) || !appv1alpha1.ValidResourceName(b) || a == b {
		t.Errorf("long names must map to distinct valid resource names: %q, %q", a, b)
	}
	if blueprintResourceSlug(long1) != a {
		t.Error("the mapping must be stable across syncs")
	}
	if label, _ := serviceNameLabel("api"); label != "" {
		t.Error("a resource name keeps no display name")
	}
	if label, _ := serviceNameLabel("pgAdmin"); label != "pgAdmin" {
		t.Error("only a name that is not already a resource name keeps a display name")
	}
}

// Render's pgadmin template names its service "pgAdmin" and a sibling can
// reference it by that name; bex deploys it as the resource "pgadmin" labeled
// "pgAdmin", and a re-sync updates the same service (w5/m150).
func TestDeployStackDeploysFreeFormNamesUnderTheirLabel(t *testing.T) {
	manifest := `
services:
  - name: pgAdmin
    type: web
    runtime: image
    image: {url: dpage/pgadmin4}
    envVars:
      - {key: discovery.type, value: single-node}
  - name: frontend
    type: web
    runtime: image
    image: {url: nginx}
    envVars:
      - {key: ADMIN_HOST, fromService: {name: pgAdmin, type: web, property: host}}
`
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	for range 2 {
		if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
	}
	admin := getTenantApp(t, cl, "tea-a", "pgadmin")
	if admin.Spec.DisplayName != "pgAdmin" {
		t.Errorf("display name = %q, want the Blueprint's pgAdmin", admin.Spec.DisplayName)
	}
	if got := findEnv(t, admin.Spec.Env, "discovery.type").Value; got != "single-node" {
		t.Errorf("dotted key = %q, want single-node", got)
	}
	frontend := getTenantApp(t, cl, "tea-a", "frontend")
	if findEnv(t, frontend.Spec.Env, "ADMIN_HOST").Value == "" {
		t.Error("a reference by the free-form name must resolve")
	}
	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 2 {
		t.Errorf("a re-sync created duplicates: %d Apps, want 2", len(apps.Items))
	}
}

// Two Blueprint names that map onto one resource name are a duplicate, caught
// where every duplicate is, rather than one service applied twice.
func TestBlueprintNamesThatShareAResourceNameAreDuplicates(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	manifest := `services:
  - {name: My API, type: web, runtime: image, image: {url: nginx}}
  - {name: my-api, type: web, runtime: image, image: {url: nginx}}
`
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || v.Errors[0].Code != "BLUEPRINT_DUPLICATE_RESOURCE" {
		t.Fatalf("validation = %+v, want BLUEPRINT_DUPLICATE_RESOURCE", v.Errors)
	}
}

// Render's create takes a free-form name (w5/m153): bex creates the resource
// under its slug and keeps the name as the label; a dry run shows the label.
func TestCreateMapsAFreeFormNameOntoASlugAndKeepsItAsTheLabel(t *testing.T) {
	svc, cl := newService(nil)
	sink := &captureAuditSink{}
	svc.Audit = sink
	v, err := svc.Create(context.Background(), CreateRequest{Name: "My API", Image: "nginx:1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if v.DisplayName != "My API" {
		t.Errorf("view display name = %q, want My API", v.DisplayName)
	}
	if a := getApp(t, cl, "my-api"); a.Spec.DisplayName != "My API" {
		t.Errorf("spec.displayName = %q, want My API", a.Spec.DisplayName)
	}
	// The label comes with the create, so no rename is recorded (w4/m337):
	// the owner never chose the resource name it maps to.
	if n := sink.countVerb(core.AuditVerbSetDisplayName); n != 0 {
		t.Errorf("a create under a free-form name recorded %d renames, want none", n)
	}
	dry, err := svc.Create(context.Background(), CreateRequest{Name: "Other App", Image: "nginx:1", DryRun: true})
	if err != nil || dry.DisplayName != "Other App" || dry.Name != "other-app" {
		t.Fatalf("dry run = %+v, %v; want other-app labeled Other App", dry, err)
	}
}

// A hyphen run never becomes a platform hostname label (w8/230).
func TestCreateCollapsesAHyphenRunAndKeepsTheTypedName(t *testing.T) {
	svc, cl := newService(nil)
	v, err := svc.Create(context.Background(), CreateRequest{Name: "qa-20261102--3093dh", Image: "nginx:1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if v.Name != "qa-20261102-3093dh" || v.DisplayName != "qa-20261102--3093dh" {
		t.Errorf("view = %q labeled %q, want qa-20261102-3093dh labeled qa-20261102--3093dh", v.Name, v.DisplayName)
	}
	if a := getApp(t, cl, "qa-20261102-3093dh"); a.Spec.DisplayName != "qa-20261102--3093dh" {
		t.Errorf("spec.displayName = %q", a.Spec.DisplayName)
	}
}

// w4/385: a name with nothing in a–z or 0–9 no longer collapses onto one fixed
// resource name, so a workspace can hold several.
func TestBlueprintResourceSlugGivesNonLatinNamesDistinctStableNames(t *testing.T) {
	names := []string{"日本語のみ", "中文名", "🚀🚀", "__"}
	seen := map[string]string{}
	for _, name := range names {
		slug := blueprintResourceSlug(name)
		if !appv1alpha1.ValidResourceName(slug) || !strings.HasPrefix(slug, "resource-") {
			t.Errorf("blueprintResourceSlug(%q) = %q, want a valid resource-<hash> name", name, slug)
		}
		if other, dup := seen[slug]; dup {
			t.Errorf("%q and %q both map to %q", name, other, slug)
		}
		seen[slug] = name
		if blueprintResourceSlug(name) != slug {
			t.Errorf("blueprintResourceSlug(%q) is not stable", name)
		}
	}
	if got := legacyBlueprintResourceSlug("中文名"); got != "resource" {
		t.Errorf("legacy mapping = %q, want resource", got)
	}
}

// A service created before the fix is labelled "resource" with its display
// name; the plan must still find it under the name the manifest now maps to.
func TestSnapshotFindsAServiceCreatedUnderTheLegacyName(t *testing.T) {
	legacy := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{DisplayName: "中文名"}}
	accent := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{DisplayName: "Ünï Form"}}
	other := &appv1alpha1.App{}
	hyphenRun := &appv1alpha1.App{}
	byName := map[string]*appv1alpha1.App{"resource": legacy, "n-form": accent, "api": other, "my--app": hyphenRun}
	aliasLegacyResourceNames(byName)
	if byName[blueprintResourceSlug("中文名")] != legacy || byName[blueprintResourceSlug("Ünï Form")] != accent {
		t.Fatalf("legacy services are not reachable under their new names: %v", byName)
	}
	// An unlabelled service kept as "my--app" before w8/230 is found under the
	// name a Blueprint "my--app" now maps to.
	if byName["my-app"] != hyphenRun || byName["my--app"] != hyphenRun {
		t.Fatalf("hyphen-run service is not reachable under its new name: %v", byName)
	}
	if byName["api"] != other || len(byName) != 7 {
		t.Fatalf("unrelated entries changed: %v", byName)
	}
}

func TestCreateKeepsSeveralNonLatinNamesAndNamesTheTypedNameOnAConflict(t *testing.T) {
	svc, _ := newService(nil)
	ctx := context.Background()
	for _, name := range []string{"日本語のみ", "中文名"} {
		if _, err := svc.Create(ctx, CreateRequest{Name: name, Image: "nginx:1"}); err != nil {
			t.Fatalf("Create(%q): %v", name, err)
		}
	}
	_, err := svc.Create(ctx, CreateRequest{Name: "中文名", Image: "nginx:1"})
	if err == nil || !strings.Contains(err.Error(), `"中文名"`) || !strings.Contains(err.Error(), "maps to resource name") {
		t.Fatalf("duplicate create error = %v, want one naming the typed name and its resource name", err)
	}
}

// A free-form service name is held to the label rule, never the resource-name
// rule it is mapped onto: an over-long or control-character name gets the
// label's own refusal, and an empty or blank one a missing-name refusal
// (w4/417).
func TestCreateRefusesAServiceNameWithTheLabelRule(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, code string
	}{
		{strings.Repeat("é", 100), ""},
		{strings.Repeat("x ", 50), ""},
		{"café ☕ api", ""},
		{strings.Repeat("é", 101), "DISPLAY_NAME_TOO_LONG"},
		{strings.Repeat("x ", 51), "DISPLAY_NAME_TOO_LONG"},
		{"line1\nline2", "DISPLAY_NAME_CONTROL_CHARACTER"},
		{"", "RESOURCE_NAME_INVALID"},
		{" ", "RESOURCE_NAME_INVALID"},
	} {
		svc, _ := newService(nil)
		v, err := svc.Create(ctx, CreateRequest{Name: tc.name, Image: "nginx:1", DryRun: true})
		var coded *core.CodedError
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("Create(%q) = %v, want accepted", tc.name, err)
		case tc.code != "" && (!errors.As(err, &coded) || coded.Code != tc.code):
			t.Errorf("Create(%q) = %v, want %s", tc.name, err, tc.code)
		case tc.code != "" && strings.Contains(err.Error(), "at most 30"):
			t.Errorf("Create(%q) refused with the resource-name rule: %v", tc.name, err)
		}
		if tc.name == "café ☕ api" && v.Name != "cafe-api" {
			t.Errorf("Create(café ☕ api) name = %q, want the slug cafe-api", v.Name)
		}
	}
}

// A Blueprint service name passes the same label rule.
func TestBlueprintRefusesAnOverlongServiceNameWithTheLabelRule(t *testing.T) {
	svc, _ := newService(nil)
	manifest := "services:\n  - name: " + strings.Repeat("a", 101) + "\n    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n"
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || validation.Valid || len(validation.Errors) != 1 || !strings.Contains(validation.Errors[0].Error, "at most 100") {
		t.Fatalf("validation = %+v, %v; want the label rule's refusal", validation, err)
	}
}

// w6/190: a Blueprint lists every managed service by its displayed name —
// matching GET /v1/services/{id} — rather than its normalized or shortened
// resource slug, across REST, GraphQL and MCP (and after a rename or
// create_new suffixing).
func TestBlueprintResourcesReportServiceDisplayNamesAcrossSurfaces(t *testing.T) {
	const longName = "wrapped-for-linkedin-screenshots"
	const mixedName = "pgAdmin"
	const plainName = "web"
	manifest := `services:
  - name: ` + longName + `
    type: web
    runtime: image
    image: {url: nginx:alpine}
  - name: ` + mixedName + `
    type: web
    runtime: image
    image: {url: dpage/pgadmin4}
  - name: ` + plainName + `
    type: web
    runtime: image
    image: {url: nginx:alpine}
`
	svc, _, ctx := newOnboardingService(t, manifest)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil).WithContext(ctx))
		return rec
	}
	schema := blueprintSchema(t, svc)
	server := mcp.NewServer(&mcp.Implementation{Name: "w6-190", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "w6-190", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	assertResources := func(t *testing.T, bpID string, want []string) map[string]string {
		t.Helper()
		wantSorted := slices.Clone(want)
		slices.Sort(wantSorted)
		checkNames := func(surface string, got []BlueprintResource) map[string]string {
			t.Helper()
			names := make([]string, 0, len(got))
			byName := make(map[string]string, len(got))
			for i, r := range got {
				if r.ID == "" {
					t.Errorf("%s resources[%d].id is empty", surface, i)
				}
				names = append(names, r.Name)
				byName[r.Name] = r.ID
			}
			slices.Sort(names)
			if !slices.Equal(names, wantSorted) {
				t.Fatalf("%s resource names = %q, want %q", surface, names, wantSorted)
			}
			return byName
		}

		// REST GET /v1/blueprints/{id}
		rec := rest(http.MethodGet, "/v1/blueprints/"+bpID+"?ownerId=tea-a")
		if rec.Code != http.StatusOK {
			t.Fatalf("REST GET blueprint = %d %s", rec.Code, rec.Body)
		}
		var restDetail struct {
			Resources []BlueprintResource `json:"resources"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &restDetail); err != nil {
			t.Fatalf("decode REST blueprint: %v", err)
		}
		byName := checkNames("REST", restDetail.Resources)

		// GraphQL blueprint(id) { resources { id name type } }
		out := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: fmt.Sprintf(
				`{ blueprint(id:%q, ownerId:"tea-a") { resources { id name type } } }`,
				bpID,
			),
		})
		if len(out.Errors) > 0 {
			t.Fatalf("GraphQL blueprint: %v", out.Errors)
		}
		rawGQL, err := json.Marshal(out.Data)
		if err != nil {
			t.Fatal(err)
		}
		var gqlResp struct {
			Blueprint struct {
				Resources []BlueprintResource `json:"resources"`
			} `json:"blueprint"`
		}
		if err := json.Unmarshal(rawGQL, &gqlResp); err != nil {
			t.Fatalf("decode GraphQL blueprint: %v", err)
		}
		checkNames("GraphQL", gqlResp.Blueprint.Resources)

		// MCP get_blueprint
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_blueprint",
			Arguments: map[string]any{"blueprintId": bpID},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP get_blueprint = %+v, %v", res, err)
		}
		rawMCP, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		var mcpDetail struct {
			Resources []BlueprintResource `json:"resources"`
		}
		if err := json.Unmarshal(rawMCP, &mcpDetail); err != nil {
			t.Fatalf("decode MCP get_blueprint: %v", err)
		}
		checkNames("MCP", mcpDetail.Resources)

		// Every listed service agrees with GET /v1/services/{id}.
		for _, r := range restDetail.Resources {
			svcRec := rest(http.MethodGet, "/v1/services/"+r.ID)
			if svcRec.Code != http.StatusOK {
				t.Fatalf("REST GET service %s = %d %s", r.ID, svcRec.Code, svcRec.Body)
			}
			var svcBody struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(svcRec.Body.Bytes(), &svcBody); err != nil {
				t.Fatalf("decode REST service %s: %v", r.ID, err)
			}
			if svcBody.Name != r.Name {
				t.Errorf("service %s GET name = %q, blueprint resource name = %q", r.ID, svcBody.Name, r.Name)
			}
		}
		return byName
	}

	// 1. One-step CreateBlueprint returns full display names immediately, and
	// REST / GraphQL / MCP agree with GET /v1/services/{id}.
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
		Repo:   "https://github.com/a/app",
		Branch: "main",
		Name:   "long-names",
	})
	if err != nil {
		t.Fatalf("CreateBlueprint: %v", err)
	}
	wantInitial := []string{mixedName, plainName, longName}
	gotCreateNames := make([]string, len(bp.Resources))
	for i, r := range bp.Resources {
		gotCreateNames[i] = r.Name
	}
	slices.Sort(gotCreateNames)
	wantCreateSorted := slices.Clone(wantInitial)
	slices.Sort(wantCreateSorted)
	if !slices.Equal(gotCreateNames, wantCreateSorted) {
		t.Fatalf("CreateBlueprint resource names = %q, want %q", gotCreateNames, wantCreateSorted)
	}
	byName := assertResources(t, bp.ID, wantInitial)

	// 2. Renaming a managed service updates the name listed in blueprint.resources.
	if _, err := svc.SetDisplayName(ctx, byName[plainName], "Renamed Web Service"); err != nil {
		t.Fatalf("SetDisplayName: %v", err)
	}
	assertResources(t, bp.ID, []string{longName, mixedName, "Renamed Web Service"})

	// 3. A create_new Blueprint whose suffixed names exceed 30 characters also
	// lists the full suffixed names across every surface.
	bpCopy, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
		Repo:              "https://github.com/a/app",
		Branch:            "main",
		Name:              "long-names-copy",
		ExistingResources: store.BlueprintExistingCreateNew,
		ResourceSuffix:    "ab12",
	})
	if err != nil {
		t.Fatalf("CreateBlueprint(create_new): %v", err)
	}
	assertResources(t, bpCopy.ID, []string{longName + "-ab12", mixedName + "-ab12", plainName + "-ab12"})
}

// w6/190: detaching a service with a long or free-form name reports its
// displayed name rather than its shortened resource slug.
func TestBlueprintDetachmentsReportServiceDisplayName(t *testing.T) {
	const longName = "wrapped-for-linkedin-screenshots"
	initial := `services:
  - name: ` + longName + `
    type: web
    runtime: image
    image: {url: nginx:alpine}
  - name: keeper
    type: web
    runtime: image
    image: {url: nginx:alpine}
`
	reduced := `services:
  - name: keeper
    type: web
    runtime: image
    image: {url: nginx:alpine}
`
	svc, fs, ctx := newOnboardingService(t, initial)
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{
		Repo:   "https://github.com/a/app",
		Branch: "main",
		Name:   "detach-long",
	})
	if err != nil {
		t.Fatalf("CreateBlueprint: %v", err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: reduced, sha: testCommitSHA}
	res, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil)
	if err != nil {
		t.Fatalf("SyncBlueprint: %v", err)
	}
	if len(res.DetachedResources) != 1 || res.DetachedResources[0].Name != longName {
		t.Fatalf("DetachedResources = %+v, want one item named %q", res.DetachedResources, longName)
	}
	var sawNote bool
	for _, run := range fs.syncs {
		if strings.Contains(run.Note, fmt.Sprintf("web_service %q", longName)) {
			sawNote = true
		}
		if strings.Contains(run.Note, fmt.Sprintf("%q", blueprintResourceSlug(longName))) {
			t.Errorf("sync note leaked shortened slug: %q", run.Note)
		}
	}
	if !sawNote {
		t.Errorf("sync note did not record detached service display name %q", longName)
	}
}
