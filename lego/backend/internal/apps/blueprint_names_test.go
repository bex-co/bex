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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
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
	// The label is the name as typed, edge spaces included (w6/465).
	for _, name := range []string{" My API ", " api ", " "} {
		if label, err := serviceNameLabel(name); label != name || err != nil {
			t.Errorf("serviceNameLabel(%q) = %q, %v; want the name as typed", name, label, err)
		}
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

// A label another service is shown as, by the time of the create's plan or only
// by its row, leaves the new service showing its resource name; the apply still
// succeeds and answers the deploy it opened (w34-routine/602).
func TestDeployStackKeepsTheResourceNameWhenTheLabelIsTaken(t *testing.T) {
	const manifest = `services:
  - {name: My API, type: web, runtime: image, image: {url: nginx}, envVars: [{key: PORT, value: "8085"}]}
`
	taken := map[string]bool{"My API": true}
	for when, rec := range map[string]*recordingStore{
		"at the plan": {takenDisplayNames: taken}, "at the row": {takenMeanwhile: taken},
	} {
		t.Run(when, func(t *testing.T) {
			svc, cl, _, ctx := managedStackService(t, rec)
			res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
			if err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			if label := getTenantApp(t, cl, "tea-a", "my-api").Spec.DisplayName; label != "" {
				t.Errorf("App labelled %q, want none", label)
			}
			if len(rec.appCreates) != 1 || rec.appCreates[0].DisplayName != "" {
				t.Errorf("rows = %+v, want one with no label", rec.appCreates)
			}
			if got := res.Services[0]; got.Port != 8085 || got.LatestDeployID == "" {
				t.Errorf("the apply answers port %d and latestDeployId %q, want 8085 and the first deploy", got.Port, got.LatestDeployID)
			}
		})
	}
}

// Two names that map onto one slug are two services, as on Render, where a
// resource is its name (w6/518). One name twice is the duplicate, which says the
// name as typed.
func TestBlueprintNamesThatShareASlugAreNotDuplicates(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	validate := func(names ...string) BlueprintValidation {
		t.Helper()
		manifest := "services:\n"
		for _, name := range names {
			manifest += fmt.Sprintf("  - {name: %q, type: web, runtime: image, image: {url: nginx}}\n", name)
		}
		v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil {
			t.Fatalf("ValidateBlueprint: %v", err)
		}
		return v
	}
	v := validate("My API", "my-api", " my-api ")
	if !v.Valid || !slices.Equal(v.Plan.Services, []string{"My API", "my-api", " my-api "}) {
		t.Fatalf("validation = %+v, want three services by the names typed", v)
	}
	v = validate("my-api", "My API", "My API")
	if v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != "BLUEPRINT_DUPLICATE_RESOURCE" || !strings.Contains(v.Errors[0].Error, `duplicate name "My API"`) {
		t.Fatalf("validation = %+v, want My API refused as a duplicate", v.Errors)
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

// A name with nothing in a–z or 0–9 maps onto ten characters drawn from it, as
// Render gives such a name a random slug of ten (read live 2026-12-28, w6/465),
// so a workspace can hold several (w4/385) and a Blueprint finds its own again.
func TestBlueprintResourceSlugGivesNonLatinNamesDistinctStableNames(t *testing.T) {
	names := []string{"日本語のみ", "中文名", "🚀🚀", "__", " ", "\t", strings.Repeat(" ", 300)}
	seen := map[string]string{}
	for _, name := range names {
		slug := blueprintResourceSlug(name)
		if !appv1alpha1.ValidResourceName(slug) || len(slug) != 10 {
			t.Errorf("blueprintResourceSlug(%q) = %q, want a valid name of ten characters", name, slug)
		}
		if other, dup := seen[slug]; dup {
			t.Errorf("%q and %q both map to %q", name, other, slug)
		}
		seen[slug] = name
		if blueprintResourceSlug(name) != slug {
			t.Errorf("blueprintResourceSlug(%q) is not stable", name)
		}
	}
	// The dashboard's preview derives the same (resource-slug.test.ts).
	for name, want := range map[string]string{" ": "czpzvtwdfh", "日本語のみ": "y2u9b78g9b", "🚀🚀": "zi8m4jtfk8"} {
		if slug := blueprintResourceSlug(name); slug != want {
			t.Errorf("blueprintResourceSlug(%q) = %q, want %q", name, slug, want)
		}
	}
	if got := legacyBlueprintResourceSlugs("中文名"); len(got) != 2 || got[0] != "resource" || !strings.HasPrefix(got[1], "resource-") {
		t.Errorf("legacy mappings = %q, want resource and resource-<hash>", got)
	}
}

// A service created before a change of the name mapping keeps the resource name
// it was given; a claim or a reference by the slug its name maps to now still
// finds it, and never displaces a service that has the slug.
func TestLegacyServiceNamesFindServicesOfEarlierMappings(t *testing.T) {
	services := map[string]*appv1alpha1.App{
		"resource":  {Spec: appv1alpha1.AppSpec{DisplayName: "中文名"}},
		"n-form":    {Spec: appv1alpha1.AppSpec{DisplayName: "Ünï Form"}},
		"my--app":   {}, // unlabelled, kept as typed before w8/230
		"cafe":      {},
		"caf":       {Spec: appv1alpha1.AppSpec{DisplayName: "café"}}, // its slug is another's name
		"api":       {},
		"renamed":   {Spec: appv1alpha1.AppSpec{DisplayName: "Front End"}},
		"suffix-a1": {Spec: appv1alpha1.AppSpec{DisplayName: "suffix"}},
	}
	want := map[string]string{blueprintResourceSlug("中文名"): "resource", "uni-form": "n-form", "my-app": "my--app"}
	if got := legacyServiceNames(services); !maps.Equal(got, want) {
		t.Fatalf("legacyServiceNames = %v, want %v", got, want)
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
	if err == nil || err.Error() != errServiceNameInUse("中文名").Error() {
		t.Fatalf("duplicate create error = %v, want one naming the typed name", err)
	}
}

// A service is created under any name but an empty one, kept as typed beside a
// resource name derived from it (w4/417, w6/465).
func TestCreateKeepsAnyNameButAnEmptyOne(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, resource string // resource "" is any valid resource name
	}{
		{"café ☕ api", "cafe-api"},
		{" parity-probe ", "parity-probe"},
		{"line1\nline2", "line1-line2"},
		{"\x1b[31mred\tapi", "31mred-api"},
		{"<img src=x>", "img-src-x"},
		{" ", ""},
		{strings.Repeat("a", 101), ""},
		{strings.Repeat("x ", 150), ""},
	} {
		svc, _ := newService(nil)
		v, err := svc.Create(ctx, CreateRequest{Name: tc.name, Image: "nginx:1", DryRun: true})
		if err != nil || renderServiceName(v) != tc.name || !appv1alpha1.ValidResourceName(v.Name) || (tc.resource != "" && v.Name != tc.resource) {
			t.Errorf("Create(%q) = %q under resource name %q, %v; want the name as typed under %q", tc.name, renderServiceName(v), v.Name, err, tc.resource)
		}
	}
	svc, _ := newService(nil)
	var coded *core.CodedError
	if _, err := svc.Create(ctx, CreateRequest{Image: "nginx:1", DryRun: true}); !errors.As(err, &coded) || coded.Code != "RESOURCE_NAME_INVALID" {
		t.Errorf("Create with an empty name = %v, want RESOURCE_NAME_INVALID", err)
	}
}

// A Blueprint takes the same names, for all three kinds, and a second sync finds
// what the first made (w6/465).
func TestBlueprintKeepsNamesAsTyped(t *testing.T) {
	long := strings.Repeat("a", 101)
	manifest := `services:
  - {name: " ", type: web, runtime: image, image: {url: nginx:alpine}}
  - {name: " web ", type: web, runtime: image, image: {url: nginx:alpine}}
  - {name: "tab\there", type: web, runtime: image, image: {url: nginx:alpine}}
  - {name: ` + long + `, type: web, runtime: image, image: {url: nginx:alpine}}
  - {name: " ", type: keyvalue, ipAllowList: []}
  - {name: " cache ", type: keyvalue, ipAllowList: []}
databases:
  - {name: " "}
  - {name: " orders "}
`
	svc, _ := newService(nil)
	ctx := context.Background()
	first, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	names := func(res StackResult) (services, databases, keyValues []string) {
		for _, v := range res.Services {
			services = append(services, renderServiceName(v))
		}
		for _, d := range res.Databases {
			databases = append(databases, d.Name+"="+d.ID)
		}
		for _, kv := range res.KeyValues {
			keyValues = append(keyValues, kv.Name+"="+kv.ID)
		}
		slices.Sort(services)
		return services, databases, keyValues
	}
	services, databases, keyValues := names(first)
	if want := []string{" ", " web ", long, "tab\there"}; !slices.Equal(services, want) {
		t.Fatalf("services = %q, want %q", services, want)
	}
	if len(databases) != 2 || len(keyValues) != 2 || !strings.HasPrefix(databases[0], " =dpg-") || !strings.HasPrefix(databases[1], " orders =dpg-") ||
		!strings.HasPrefix(keyValues[0], " =red-") || !strings.HasPrefix(keyValues[1], " cache =red-") {
		t.Fatalf("datastores = %q, %q; want the names as typed", databases, keyValues)
	}
	second, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
	if err != nil {
		t.Fatalf("second DeployStack: %v", err)
	}
	s2, d2, k2 := names(second)
	if !slices.Equal(s2, services) || !slices.Equal(d2, databases) || !slices.Equal(k2, keyValues) {
		t.Fatalf("a second sync answers %q %q %q, want %q %q %q", s2, d2, k2, services, databases, keyValues)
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

// w6/193: requiredManualEnvVars names each created service by its declared
// render.yaml name (including mixed-case, >30-character, and create_new
// suffixed names) across REST, GraphQL and MCP; approval accepts that declared
// name and seeds the created services with the supplied values.
func TestBlueprintManualEnvVarsUseDeclaredServiceNamesAcrossSurfaces(t *testing.T) {
	const mixedName = "pgAdmin"
	const longName = "wrapped-for-linkedin-screenshots"
	manifest := `services:
  - name: ` + mixedName + `
    type: web
    runtime: image
    image: {url: dpage/pgadmin4}
    envVars:
      - {key: PGADMIN_DEFAULT_EMAIL, sync: false}
      - {key: PGADMIN_DEFAULT_PASSWORD, sync: false}
  - name: ` + longName + `
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars:
      - {key: API_TOKEN, sync: false}
`
	wantFor := func(suffix string) []ManualEnvVar {
		m, l := mixedName, longName
		if suffix != "" {
			m += "-" + suffix
			l += "-" + suffix
		}
		return []ManualEnvVar{
			{ServiceType: "web", ServiceName: m, Key: "PGADMIN_DEFAULT_EMAIL"},
			{ServiceType: "web", ServiceName: m, Key: "PGADMIN_DEFAULT_PASSWORD"},
			{ServiceType: "web", ServiceName: l, Key: "API_TOKEN"},
		}
	}
	assertRequired := func(t *testing.T, label string, got, want []ManualEnvVar) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("%s requiredManualEnvVars = %+v, want %+v", label, got, want)
		}
	}
	assertSeeded := func(t *testing.T, svc *Service, seeder *fakeSeeder, suffix string) {
		t.Helper()
		mApp := getTenantApp(t, svc.Client, "tea-a", blueprintResourceSlug(mixedName+suffix))
		lApp := getTenantApp(t, svc.Client, "tea-a", blueprintResourceSlug(longName+suffix))
		if mApp.Spec.DisplayName != mixedName+suffix {
			t.Errorf("pgAdmin DisplayName = %q, want %q", mApp.Spec.DisplayName, mixedName+suffix)
		}
		if lApp.Spec.DisplayName != longName+suffix {
			t.Errorf("long service DisplayName = %q, want %q", lApp.Spec.DisplayName, longName+suffix)
		}
		seeded := map[string]map[string]string{}
		for _, call := range seeder.seeds {
			if seeded[call.service] == nil {
				seeded[call.service] = map[string]string{}
			}
			for k, v := range call.literals {
				seeded[call.service][k] = v
			}
		}
		mID, lID := core.AppPublicID(mApp), core.AppPublicID(lApp)
		if got := seeded[mID]; got["PGADMIN_DEFAULT_EMAIL"] != "admin@example.com" || got["PGADMIN_DEFAULT_PASSWORD"] != "pw-secret" {
			t.Fatalf("seeded[%s (%q)] = %v, want PGADMIN_DEFAULT_EMAIL + PGADMIN_DEFAULT_PASSWORD (all: %+v)", mID, mixedName+suffix, got, seeder.seeds)
		}
		if got := seeded[lID]; got["API_TOKEN"] != "tok-secret" {
			t.Fatalf("seeded[%s (%q)] = %v, want API_TOKEN (all: %+v)", lID, longName+suffix, got, seeder.seeds)
		}
	}

	t.Run("REST", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		seeder := svc.EnvSeeder.(*fakeSeeder)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
			var r *bytes.Reader
			if body != nil {
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				r = bytes.NewReader(raw)
			} else {
				r = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(method, path, r).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec
		}

		want := wantFor("")
		rec := doJSON(http.MethodPost, "/v1/blueprints", map[string]any{
			"name": "rest-bp", "ownerId": "tea-a",
			"source": map[string]any{"repo": "https://github.com/a/app", "branch": "main"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /v1/blueprints = %d %s", rec.Code, rec.Body)
		}
		var created struct {
			Blueprint struct {
				ID string `json:"id"`
			} `json:"blueprint"`
			Sync struct {
				ID                    string         `json:"id"`
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"sync"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		assertRequired(t, "REST create", created.Sync.RequiredManualEnvVars, want)

		// Re-plan emits the same declared names.
		planRec := doJSON(http.MethodPost, "/v1/blueprints/"+created.Blueprint.ID+"/syncs?ownerId=tea-a", nil)
		if planRec.Code != http.StatusCreated {
			t.Fatalf("POST /v1/blueprints/{id}/syncs = %d %s", planRec.Code, planRec.Body)
		}
		var replanned struct {
			Sync struct {
				ID                    string         `json:"id"`
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"sync"`
		}
		if err := json.Unmarshal(planRec.Body.Bytes(), &replanned); err != nil {
			t.Fatal(err)
		}
		assertRequired(t, "REST plan", replanned.Sync.RequiredManualEnvVars, want)

		// Supplying the lowercased slug instead of the declared name is refused.
		badRec := doJSON(http.MethodPost, "/v1/blueprints/"+created.Blueprint.ID+"/approve?ownerId=tea-a", map[string]any{
			"syncId": replanned.Sync.ID,
			"manualEnvVars": []map[string]any{
				{"serviceType": "web", "serviceName": "pgadmin", "key": "PGADMIN_DEFAULT_EMAIL", "value": "admin@example.com"},
				{"serviceType": "web", "serviceName": "pgadmin", "key": "PGADMIN_DEFAULT_PASSWORD", "value": "pw-secret"},
				{"serviceType": "web", "serviceName": blueprintResourceSlug(longName), "key": "API_TOKEN", "value": "tok-secret"},
			},
		})
		if badRec.Code != http.StatusBadRequest || !strings.Contains(badRec.Body.String(), "BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN") {
			t.Fatalf("approve with slugs = %d %s, want 400 BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN", badRec.Code, badRec.Body)
		}

		// Supplying the declared names approves and seeds both services.
		okRec := doJSON(http.MethodPost, "/v1/blueprints/"+created.Blueprint.ID+"/approve?ownerId=tea-a", map[string]any{
			"syncId": replanned.Sync.ID,
			"manualEnvVars": []map[string]any{
				{"serviceType": "web", "serviceName": mixedName, "key": "PGADMIN_DEFAULT_EMAIL", "value": "admin@example.com"},
				{"serviceType": "web", "serviceName": mixedName, "key": "PGADMIN_DEFAULT_PASSWORD", "value": "pw-secret"},
				{"serviceType": "web", "serviceName": longName, "key": "API_TOKEN", "value": "tok-secret"},
			},
		})
		if okRec.Code != http.StatusOK {
			t.Fatalf("POST /v1/blueprints/{id}/approve = %d %s", okRec.Code, okRec.Body)
		}
		assertSeeded(t, svc, seeder, "")
	})

	t.Run("GraphQL", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		seeder := svc.EnvSeeder.(*fakeSeeder)
		schema := blueprintSchema(t, svc)
		doGQL := func(query string, dst any) {
			t.Helper()
			out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
			if len(out.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", out.Errors)
			}
			raw, err := json.Marshal(out.Data)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, dst); err != nil {
				t.Fatal(err)
			}
		}

		want := wantFor("")
		var created struct {
			CreatePlannedBlueprint struct {
				Blueprint struct {
					ID string `json:"id"`
				} `json:"blueprint"`
				Sync struct {
					ID                    string         `json:"id"`
					RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
				} `json:"sync"`
			} `json:"createPlannedBlueprint"`
		}
		doGQL(`mutation { createPlannedBlueprint(name:"gql-bp", repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a") {
			blueprint { id }
			sync { id requiredManualEnvVars { serviceType serviceName key } }
		} }`, &created)
		assertRequired(t, "GraphQL createPlannedBlueprint", created.CreatePlannedBlueprint.Sync.RequiredManualEnvVars, want)

		bpID := created.CreatePlannedBlueprint.Blueprint.ID
		syncID := created.CreatePlannedBlueprint.Sync.ID

		// Both blueprintPlannedSync and blueprintSync (the dashboard's approval form query) return the declared names.
		var read struct {
			BlueprintPlannedSync struct {
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"blueprintPlannedSync"`
			BlueprintSync struct {
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"blueprintSync"`
		}
		doGQL(fmt.Sprintf(`{
			blueprintPlannedSync(id:%q, ownerId:"tea-a") { requiredManualEnvVars { serviceType serviceName key } }
			blueprintSync(id:%q, syncId:%q, ownerId:"tea-a") { requiredManualEnvVars { serviceType serviceName key } }
		}`, bpID, bpID, syncID), &read)
		assertRequired(t, "GraphQL blueprintPlannedSync", read.BlueprintPlannedSync.RequiredManualEnvVars, want)
		assertRequired(t, "GraphQL blueprintSync", read.BlueprintSync.RequiredManualEnvVars, want)

		var approved struct {
			ApproveBlueprint struct {
				State string `json:"state"`
			} `json:"approveBlueprint"`
		}
		doGQL(fmt.Sprintf(`mutation { approveBlueprint(id:%q, ownerId:"tea-a", syncId:%q, manualEnvVars:[
			{serviceType:"web", serviceName:%q, key:"PGADMIN_DEFAULT_EMAIL", value:"admin@example.com"},
			{serviceType:"web", serviceName:%q, key:"PGADMIN_DEFAULT_PASSWORD", value:"pw-secret"},
			{serviceType:"web", serviceName:%q, key:"API_TOKEN", value:"tok-secret"}
		]) { state } }`, bpID, syncID, mixedName, mixedName, longName), &approved)
		if approved.ApproveBlueprint.State != store.BlueprintSyncStateSuccess {
			t.Fatalf("GraphQL approveBlueprint state = %q, want success", approved.ApproveBlueprint.State)
		}
		assertSeeded(t, svc, seeder, "")
	})

	t.Run("MCP", func(t *testing.T) {
		svc, st, ctx := newOnboardingService(t, manifest)
		seeder := svc.EnvSeeder.(*fakeSeeder)
		server := mcp.NewServer(&mcp.Implementation{Name: "w6-193", Version: "0"}, nil)
		svc.RegisterMCP(server)
		a, b := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "w6-193", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		call := func(name string, args map[string]any, dst any) {
			t.Helper()
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP %s failed: res=%+v err=%v", name, res, err)
			}
			raw, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, dst); err != nil {
				t.Fatal(err)
			}
		}

		// MCP create_blueprint defaults to existingResources=create_new, which
		// appends a suffix; requiredManualEnvVars must still preserve the
		// declared casing and full length alongside that suffix.
		var created struct {
			Blueprint struct {
				ID string `json:"id"`
			} `json:"blueprint"`
			Sync struct {
				ID                    string         `json:"id"`
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"sync"`
		}
		call("create_blueprint", map[string]any{
			"repoUrl": "https://github.com/a/app", "branch": "main", "name": "mcp-bp",
		}, &created)
		bpID := created.Blueprint.ID
		suffix := st.blueprints[ids.BlueprintStorageID(bpID)].ResourceSuffix
		if suffix == "" {
			t.Fatal("expected MCP create_blueprint default create_new to assign a resource suffix")
		}
		want := wantFor(suffix)
		assertRequired(t, "MCP create_blueprint", created.Sync.RequiredManualEnvVars, want)

		var replanned struct {
			Sync struct {
				ID                    string         `json:"id"`
				RequiredManualEnvVars []ManualEnvVar `json:"requiredManualEnvVars"`
			} `json:"sync"`
		}
		call("plan_blueprint", map[string]any{"blueprintId": bpID}, &replanned)
		assertRequired(t, "MCP plan_blueprint", replanned.Sync.RequiredManualEnvVars, want)

		var approved struct {
			State string `json:"state"`
		}
		call("approve_blueprint", map[string]any{
			"blueprintId": bpID,
			"syncId":      replanned.Sync.ID,
			"manualEnvVars": []map[string]any{
				{"serviceType": "web", "serviceName": mixedName + "-" + suffix, "key": "PGADMIN_DEFAULT_EMAIL", "value": "admin@example.com"},
				{"serviceType": "web", "serviceName": mixedName + "-" + suffix, "key": "PGADMIN_DEFAULT_PASSWORD", "value": "pw-secret"},
				{"serviceType": "web", "serviceName": longName + "-" + suffix, "key": "API_TOKEN", "value": "tok-secret"},
			},
		}, &approved)
		if approved.State != store.BlueprintSyncStateSuccess {
			t.Fatalf("MCP approve_blueprint state = %q, want success", approved.State)
		}
		assertSeeded(t, svc, seeder, "-"+suffix)
	})
}

// w6/193: an in-flight plan recorded before the fix stored the normalized
// resource slug in requiredManualEnvVars; approving it with those stored slugs
// must still succeed and seed the created services.
func TestBlueprintApproveAcceptsPreFixPlanWithSlugManualEnvVars(t *testing.T) {
	const mixedName = "pgAdmin"
	const longName = "wrapped-for-linkedin-screenshots"
	manifest := `services:
  - name: ` + mixedName + `
    type: web
    runtime: image
    image: {url: dpage/pgadmin4}
    envVars:
      - {key: PGADMIN_DEFAULT_EMAIL, sync: false}
  - name: ` + longName + `
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars:
      - {key: API_TOKEN, sync: false}
`
	svc, st, ctx := newOnboardingService(t, manifest)
	seeder := svc.EnvSeeder.(*fakeSeeder)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name: "legacy-plan", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rewrite the stored plan's requiredManualEnvVars to the pre-fix slug form.
	mixedSlug := blueprintResourceSlug(mixedName)
	longSlug := blueprintResourceSlug(longName)
	preFixRequired, err := json.Marshal([]ManualEnvVar{
		{ServiceType: "web", ServiceName: mixedSlug, Key: "PGADMIN_DEFAULT_EMAIL"},
		{ServiceType: "web", ServiceName: longSlug, Key: "API_TOKEN"},
	})
	if err != nil {
		t.Fatal(err)
	}
	storageSyncID := ids.BlueprintSyncStorageID(res.Sync.ID)
	stored := st.planned[storageSyncID]
	stored.RequiredManualEnvVars = preFixRequired
	st.planned[storageSyncID] = stored

	email, token := "admin@example.com", "tok-secret"
	approved, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", res.Sync.ID, []ManualEnvVar{
		{ServiceType: "web", ServiceName: mixedSlug, Key: "PGADMIN_DEFAULT_EMAIL", Value: &email},
		{ServiceType: "web", ServiceName: longSlug, Key: "API_TOKEN", Value: &token},
	})
	if err != nil || approved.State != store.BlueprintSyncStateSuccess {
		t.Fatalf("ApproveBlueprint(pre-fix slugs) = %+v, %v; want success", approved, err)
	}
	seeded := map[string]map[string]string{}
	for _, call := range seeder.seeds {
		seeded[call.service] = call.literals
	}
	mID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", mixedSlug))
	lID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", longSlug))
	if seeded[mID]["PGADMIN_DEFAULT_EMAIL"] != email {
		t.Errorf("seeded[%s (%q)] = %v, want PGADMIN_DEFAULT_EMAIL=%q", mID, mixedSlug, seeded[mID], email)
	}
	if seeded[lID]["API_TOKEN"] != token {
		t.Errorf("seeded[%s (%q)] = %v, want API_TOKEN=%q", lID, longSlug, seeded[lID], token)
	}
}

// w6/195: blueprintPreview exposes per-service requiredManualEnvVars (using
// declared render.yaml service names, only for created services in state-aware
// mode, while keeping syncFalseVars additive), and GraphQL createBlueprint
// accepts service-qualified envVarValues so services sharing a sync:false key
// receive distinct values.
func TestBlueprintPreviewAndCreatePerServiceManualEnvVars(t *testing.T) {
	const manifest = `services:
  - name: ccg-demo-neo4j
    type: pserv
    runtime: image
    image: {url: neo4j:5}
    envVars:
      - {key: NEO4J_AUTH, sync: false}
  - name: ccg-demo-backend
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars:
      - {key: NEO4J_PASSWORD, sync: false}
      - {key: ANTHROPIC_API_KEY, sync: false}
  - name: ccg-demo-seed
    type: worker
    runtime: image
    image: {url: busybox:latest}
    envVars:
      - {key: NEO4J_PASSWORD, sync: false}
      - {key: ANTHROPIC_API_KEY, sync: false}
`
	t.Run("multi-service shared keys preview and distinct create", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		seeder := svc.EnvSeeder.(*fakeSeeder)
		schema := blueprintSchema(t, svc)

		previewQuery := `query {
			blueprintPreview(repo: "https://github.com/a/app", branch: "main", ownerId: "tea-a") {
				found
				validation {
					valid
					plan {
						mode
						syncFalseVars
						requiredManualEnvVars { serviceType serviceName key }
						actions { operation kind name displayName }
					}
				}
			}
		}`
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: previewQuery, Context: ctx})
		if len(res.Errors) > 0 {
			t.Fatalf("graphql blueprintPreview errors: %v", res.Errors)
		}
		plan := res.Data.(map[string]any)["blueprintPreview"].(map[string]any)["validation"].(map[string]any)["plan"].(map[string]any)
		rawReq, _ := json.Marshal(plan["requiredManualEnvVars"])
		var gotReq []ManualEnvVar
		if err := json.Unmarshal(rawReq, &gotReq); err != nil {
			t.Fatal(err)
		}
		wantReq := []ManualEnvVar{
			{ServiceType: "pserv", ServiceName: "ccg-demo-neo4j", Key: "NEO4J_AUTH"},
			{ServiceType: "web", ServiceName: "ccg-demo-backend", Key: "NEO4J_PASSWORD"},
			{ServiceType: "web", ServiceName: "ccg-demo-backend", Key: "ANTHROPIC_API_KEY"},
			{ServiceType: "worker", ServiceName: "ccg-demo-seed", Key: "NEO4J_PASSWORD"},
			{ServiceType: "worker", ServiceName: "ccg-demo-seed", Key: "ANTHROPIC_API_KEY"},
		}
		if !slices.Equal(gotReq, wantReq) {
			t.Fatalf("requiredManualEnvVars = %+v, want %+v", gotReq, wantReq)
		}
		rawFlat, _ := json.Marshal(plan["syncFalseVars"])
		var gotFlat []string
		if err := json.Unmarshal(rawFlat, &gotFlat); err != nil {
			t.Fatal(err)
		}
		if wantFlat := []string{"NEO4J_PASSWORD", "ANTHROPIC_API_KEY", "NEO4J_AUTH"}; !slices.Equal(gotFlat, wantFlat) {
			t.Fatalf("syncFalseVars = %v, want %v (backward compatibility)", gotFlat, wantFlat)
		}

		// Create with distinct values per service for the shared keys.
		createRes := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `mutation($values: [BlueprintEnvVarValueInput]) {
				createBlueprint(
					repo: "https://github.com/a/app",
					branch: "main",
					name: "ccg",
					ownerId: "tea-a",
					envVarValues: $values
				) { id name }
			}`,
			VariableValues: map[string]any{
				"values": []any{
					map[string]any{"serviceName": "ccg-demo-neo4j", "key": "NEO4J_AUTH", "value": "neo4j/auth-val"},
					map[string]any{"serviceName": "ccg-demo-backend", "key": "NEO4J_PASSWORD", "value": "backend-pw"},
					map[string]any{"serviceName": "ccg-demo-backend", "key": "ANTHROPIC_API_KEY", "value": "backend-key"},
					map[string]any{"serviceName": "ccg-demo-seed", "key": "NEO4J_PASSWORD", "value": "seed-pw"},
					map[string]any{"serviceName": "ccg-demo-seed", "key": "ANTHROPIC_API_KEY", "value": "seed-key"},
				},
			},
			Context: ctx,
		})
		if len(createRes.Errors) > 0 {
			t.Fatalf("graphql createBlueprint errors: %v", createRes.Errors)
		}
		seeded := map[string]map[string]string{}
		for _, call := range seeder.seeds {
			if seeded[call.service] == nil {
				seeded[call.service] = map[string]string{}
			}
			for k, v := range call.literals {
				seeded[call.service][k] = v
			}
		}
		neoID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", "ccg-demo-neo4j"))
		backendID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", "ccg-demo-backend"))
		seedID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", "ccg-demo-seed"))
		if seeded[neoID]["NEO4J_AUTH"] != "neo4j/auth-val" {
			t.Errorf("neo4j seeded = %v, want NEO4J_AUTH=neo4j/auth-val", seeded[neoID])
		}
		if seeded[backendID]["NEO4J_PASSWORD"] != "backend-pw" || seeded[backendID]["ANTHROPIC_API_KEY"] != "backend-key" {
			t.Errorf("backend seeded = %v, want backend-pw / backend-key", seeded[backendID])
		}
		if seeded[seedID]["NEO4J_PASSWORD"] != "seed-pw" || seeded[seedID]["ANTHROPIC_API_KEY"] != "seed-key" {
			t.Errorf("seed seeded = %v, want seed-pw / seed-key", seeded[seedID])
		}

		// Re-preview for that Blueprint after create: existing services need no new manual env vars.
		bpID := createRes.Data.(map[string]any)["createBlueprint"].(map[string]any)["id"].(string)
		repreview := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `query($id: String) {
				blueprintPreview(repo: "https://github.com/a/app", branch: "main", ownerId: "tea-a", blueprintId: $id) {
					validation {
						valid
						plan { requiredManualEnvVars { serviceType serviceName key } }
					}
				}
			}`,
			VariableValues: map[string]any{"id": bpID},
			Context:        ctx,
		})
		if len(repreview.Errors) > 0 {
			t.Fatalf("re-preview errors: %v", repreview.Errors)
		}
		replan := repreview.Data.(map[string]any)["blueprintPreview"].(map[string]any)["validation"].(map[string]any)["plan"].(map[string]any)
		rawAfter, _ := json.Marshal(replan["requiredManualEnvVars"])
		var gotAfter []ManualEnvVar
		if err := json.Unmarshal(rawAfter, &gotAfter); err != nil {
			t.Fatal(err)
		}
		if len(gotAfter) != 0 {
			t.Errorf("re-preview requiredManualEnvVars for existing services = %+v, want empty", gotAfter)
		}
	})

	t.Run("declared display names and create_new suffix", func(t *testing.T) {
		const namedManifest = `services:
  - name: pgAdmin
    type: web
    runtime: image
    image: {url: dpage/pgadmin4}
    envVars:
      - {key: SHARED_SECRET, sync: false}
  - name: wrapped-for-linkedin-screenshots
    type: web
    runtime: image
    image: {url: nginx:alpine}
    envVars:
      - {key: SHARED_SECRET, sync: false}
`
		svc, _, ctx := newOnboardingService(t, namedManifest)
		seeder := svc.EnvSeeder.(*fakeSeeder)
		schema := blueprintSchema(t, svc)

		res := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `query {
				blueprintPreview(repo: "https://github.com/a/app", branch: "main", ownerId: "tea-a", existingResources: "create_new") {
					resourceSuffix
					validation {
						valid
						plan {
							requiredManualEnvVars { serviceType serviceName key }
							actions { operation kind name displayName }
						}
					}
				}
			}`,
			Context: ctx,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("preview errors: %v", res.Errors)
		}
		preview := res.Data.(map[string]any)["blueprintPreview"].(map[string]any)
		suffix := preview["resourceSuffix"].(string)
		if suffix == "" {
			t.Fatal("expected non-empty resourceSuffix")
		}
		plan := preview["validation"].(map[string]any)["plan"].(map[string]any)
		rawReq, _ := json.Marshal(plan["requiredManualEnvVars"])
		var gotReq []ManualEnvVar
		if err := json.Unmarshal(rawReq, &gotReq); err != nil {
			t.Fatal(err)
		}
		wantPG := "pgAdmin-" + suffix
		wantLong := "wrapped-for-linkedin-screenshots-" + suffix
		wantReq := []ManualEnvVar{
			{ServiceType: "web", ServiceName: wantPG, Key: "SHARED_SECRET"},
			{ServiceType: "web", ServiceName: wantLong, Key: "SHARED_SECRET"},
		}
		if !slices.Equal(gotReq, wantReq) {
			t.Fatalf("create_new requiredManualEnvVars = %+v, want %+v", gotReq, wantReq)
		}
		rawActions, _ := json.Marshal(plan["actions"])
		var gotActions []BlueprintPlanAction
		if err := json.Unmarshal(rawActions, &gotActions); err != nil {
			t.Fatal(err)
		}
		displayNames := map[string]string{}
		for _, a := range gotActions {
			displayNames[a.Name] = a.DisplayName
		}
		if displayNames[blueprintResourceSlug(wantPG)] != wantPG || displayNames[blueprintResourceSlug(wantLong)] != wantLong {
			t.Fatalf("action displayNames = %+v, want %q and %q", displayNames, wantPG, wantLong)
		}

		createRes := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `mutation($suffix: String, $values: [BlueprintEnvVarValueInput]) {
				createBlueprint(
					repo: "https://github.com/a/app",
					branch: "main",
					name: "named-bp",
					ownerId: "tea-a",
					existingResources: "create_new",
					resourceSuffix: $suffix,
					envVarValues: $values
				) { id }
			}`,
			VariableValues: map[string]any{
				"suffix": suffix,
				"values": []any{
					map[string]any{"serviceName": wantPG, "key": "SHARED_SECRET", "value": "pg-secret"},
					map[string]any{"serviceType": "web", "serviceName": wantLong, "key": "SHARED_SECRET", "value": "long-secret"},
				},
			},
			Context: ctx,
		})
		if len(createRes.Errors) > 0 {
			t.Fatalf("createBlueprint(create_new) errors: %v", createRes.Errors)
		}
		seeded := map[string]map[string]string{}
		for _, call := range seeder.seeds {
			seeded[call.service] = call.literals
		}
		pgID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", blueprintResourceSlug(wantPG)))
		longID := core.AppPublicID(getTenantApp(t, svc.Client, "tea-a", blueprintResourceSlug(wantLong)))
		if seeded[pgID]["SHARED_SECRET"] != "pg-secret" || seeded[longID]["SHARED_SECRET"] != "long-secret" {
			t.Fatalf("seeded pg=%v long=%v, want distinct pg-secret / long-secret", seeded[pgID], seeded[longID])
		}
	})

	t.Run("duplicate per-service key refused and legacy bare key stays supported", func(t *testing.T) {
		if _, err := blueprintEnvVarValues([]any{
			map[string]any{"serviceName": "ccg-demo-backend", "key": "NEO4J_PASSWORD", "value": "a"},
			map[string]any{"serviceName": "ccg-demo-backend", "key": "NEO4J_PASSWORD", "value": "b"},
		}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("duplicate per-service key err = %v, want ErrBadRequest", err)
		}
		vals, err := blueprintEnvVarValues([]any{
			map[string]any{"key": "NEO4J_PASSWORD", "value": "shared"},
		})
		if err != nil || vals["NEO4J_PASSWORD"] != "shared" {
			t.Fatalf("legacy bare key = %v, %v; want NEO4J_PASSWORD=shared", vals, err)
		}

		// Unknown serviceName is refused before creating anything.
		svc, _, ctx := newOnboardingService(t, manifest)
		schema := blueprintSchema(t, svc)
		badRes := graphql.Do(graphql.Params{
			Schema: schema,
			RequestString: `mutation($values: [BlueprintEnvVarValueInput]) {
				createBlueprint(
					repo: "https://github.com/a/app",
					branch: "main",
					name: "bad-svc",
					ownerId: "tea-a",
					envVarValues: $values
				) { id }
			}`,
			VariableValues: map[string]any{
				"values": []any{
					map[string]any{"serviceName": "no-such-service", "key": "NEO4J_PASSWORD", "value": "x"},
				},
			},
			Context: ctx,
		})
		if len(badRes.Errors) == 0 || !strings.Contains(badRes.Errors[0].Message, "no-such-service/NEO4J_PASSWORD") {
			t.Fatalf("unknown serviceName errors = %v, want refusal naming no-such-service/NEO4J_PASSWORD", badRes.Errors)
		}
	})
}
