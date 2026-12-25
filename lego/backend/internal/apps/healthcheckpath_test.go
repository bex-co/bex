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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// healthcheckpath_test.go covers spec.healthCheckPath (Render's health check
// path → ReadinessProbe gating) settable+readable identically across REST,
// GraphQL, and MCP — mirrors rootdir_test.go depth.

func TestRESTCreateThreadsHealthCheckPathAndReadsItBack(t *testing.T) {
	svc, cl := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := `{"type":"web_service","name":"web","image":{"imagePath":"nginx:v1"},"serviceDetails":{"healthCheckPath":"/healthz"}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create => 201, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/healthz" {
		t.Fatalf("spec.healthCheckPath = %q, want /healthz", got)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		HealthCheckPath string `json:"healthCheckPath"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.HealthCheckPath != "/healthz" {
		t.Errorf("GET healthCheckPath = %q, want /healthz", out.HealthCheckPath)
	}
}

// --- REST PATCH ---

func TestRESTPatchServiceHealthCheckPath(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// healthCheckPath is a top-level PATCH field (not nested in serviceDetails).
	body := strings.NewReader(`{"healthCheckPath":"/ready"}`)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH healthCheckPath => 200, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/ready" {
		t.Errorf("spec.healthCheckPath = %q, want /ready", got)
	}
	var out struct {
		HealthCheckPath string `json:"healthCheckPath"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.HealthCheckPath != "/ready" {
		t.Errorf("response healthCheckPath = %q, want /ready", out.HealthCheckPath)
	}
}

func TestRESTPatchServiceHealthCheckPathEmpty(t *testing.T) {
	app := sampleApp("web")
	app.Spec.HealthCheckPath = "/healthz"
	svc, cl := newService(nil, app)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Explicit "" clears the field, selecting the TCP probe (w7/m80). The REST
	// surface has to be able to express this or the mode is unreachable: a
	// pointer field distinguishes absent (leave alone) from explicit "" (clear),
	// and the service verb must not undo that by coercing back to "/".
	body := strings.NewReader(`{"healthCheckPath":""}`)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH healthCheckPath='' => 200, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "" {
		t.Errorf("spec.healthCheckPath = %q, want empty (TCP probe)", got)
	}
}

// --- SetHealthCheckPath service method ---

func TestSetHealthCheckPathSetsSpec(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	v, err := svc.SetHealthCheckPath(context.Background(), "web", "/ready")
	if err != nil {
		t.Fatalf("SetHealthCheckPath: %v", err)
	}
	if v.HealthCheckPath != "/ready" {
		t.Errorf("view HealthCheckPath = %q, want /ready", v.HealthCheckPath)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/ready" {
		t.Errorf("spec.healthCheckPath = %q, want /ready", got)
	}
}

// TestSetHealthCheckPathEmptyClearsToTCPMode pins the reverse of what this
// used to assert. An empty path must CLEAR the field, not reset it to "/".
//
// The old coercion made the field one-way: once any path was set, no surface
// could ever express "unset" again, so no caller could reach the TCP probe that
// w7/m80 made the platform default and that Render defaults to. Clearing is
// also the documented migration for a service created before m80, whose spec
// still carries the "/" the CRD default persisted at write time — without this,
// that service could never be moved off the strict HTTP check.
func TestSetHealthCheckPathEmptyClearsToTCPMode(t *testing.T) {
	app := sampleApp("web")
	app.Spec.HealthCheckPath = "/healthz"
	svc, cl := newService(nil, app)

	if _, err := svc.SetHealthCheckPath(context.Background(), "web", ""); err != nil {
		t.Fatalf("SetHealthCheckPath(''): %v", err)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "" {
		t.Errorf("spec.healthCheckPath = %q, want empty (selects the TCP probe)", got)
	}
}

// Whitespace is still a clear, not a validation error — " " trims to empty.
func TestSetHealthCheckPathWhitespaceClears(t *testing.T) {
	app := sampleApp("web")
	app.Spec.HealthCheckPath = "/healthz"
	svc, cl := newService(nil, app)

	if _, err := svc.SetHealthCheckPath(context.Background(), "web", "   "); err != nil {
		t.Fatalf("SetHealthCheckPath('   '): %v", err)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "" {
		t.Errorf("spec.healthCheckPath = %q, want empty", got)
	}
}

func TestSetHealthCheckPathRejectsNonSlashPrefix(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))

	if _, err := svc.SetHealthCheckPath(context.Background(), "web", "healthz"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("SetHealthCheckPath('healthz') should be ErrBadRequest, got %v", err)
	}
}

// --- GraphQL ---

func TestGraphQLCreateServiceThreadsHealthCheckPath(t *testing.T) {
	svc, cl := newService(nil)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { createService(name: "web", image: "nginx:v1", healthCheckPath: "/healthz") { healthCheckPath } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("createService: %v", res.Errors)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/healthz" {
		t.Errorf("createService did not thread healthCheckPath onto the spec: got %q", got)
	}
	srv := res.Data.(map[string]any)["createService"].(map[string]any)
	if srv["healthCheckPath"] != "/healthz" {
		t.Errorf("createService response healthCheckPath = %v, want /healthz", srv["healthCheckPath"])
	}
}

func TestGraphQLSetHealthCheckPath(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { setHealthCheckPath(id: "web", path: "/ready") { healthCheckPath } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["setHealthCheckPath"].(map[string]any)
	if got["healthCheckPath"] != "/ready" {
		t.Errorf("healthCheckPath = %v, want /ready", got["healthCheckPath"])
	}
}

func TestGraphQLServerQueryReturnsHealthCheckPath(t *testing.T) {
	app := sampleApp("web")
	app.Spec.HealthCheckPath = "/healthz"
	svc, _ := newService(nil, app)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ server(id: "web") { healthCheckPath } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("server query: %v", res.Errors)
	}
	srv := res.Data.(map[string]any)["server"].(map[string]any)
	if srv["healthCheckPath"] != "/healthz" {
		t.Errorf("server.healthCheckPath = %v, want /healthz", srv["healthCheckPath"])
	}
}

// --- MCP ---

func TestMCPCreateWebServiceThreadsHealthCheckPath(t *testing.T) {
	req := createWebServiceArgs{Name: "w", Image: "nginx:v1", HealthCheckPath: strPtr("/healthz")}.toCreateRequest()
	if req.HealthCheckPath != "/healthz" {
		t.Errorf("create_web_service healthCheckPath not threaded: %+v", req)
	}
}

func TestMCPSetHealthCheckPathUpdatesSpec(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	v, err := svc.SetHealthCheckPath(context.Background(), "web", "/ready")
	if err != nil {
		t.Fatalf("SetHealthCheckPath: %v", err)
	}
	out := toRenderService(v)
	if out.HealthCheckPath != "/ready" {
		t.Errorf("update_service healthCheckPath = %q, want /ready", out.HealthCheckPath)
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/ready" {
		t.Errorf("spec.healthCheckPath = %q, want /ready", got)
	}
}

// Create used to copy the raw path into the spec, so a Blueprint validated a
// value update refuses and a create persisted it (w2/041).
func TestCreateRejectsNonSlashHealthCheckPathBeforePersisting(t *testing.T) {
	svc, cl := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := `{"type":"web_service","name":"web","image":{"imagePath":"nginx:v1"},"serviceDetails":{"healthCheckPath":"missing-slash"}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "healthCheckPath must start with /") {
		t.Fatalf("create => 400 naming the path rule, got %d: %s", rec.Code, rec.Body)
	}
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 0 {
		t.Fatalf("refused create persisted %d App(s)", len(apps.Items))
	}

	for _, tc := range []struct{ in, want string }{{"/health", "/health"}, {"  /health  ", "/health"}, {"   ", ""}, {"", ""}} {
		spec, err := specFromCreate(CreateRequest{Name: "web", Image: "nginx:v1", HealthCheckPath: tc.in})
		if err != nil {
			t.Fatalf("specFromCreate(%q): %v", tc.in, err)
		}
		if spec.HealthCheckPath != tc.want {
			t.Errorf("specFromCreate(%q).HealthCheckPath = %q, want %q", tc.in, spec.HealthCheckPath, tc.want)
		}
	}
}

func TestValidateBlueprintLocatesNonSlashHealthCheckPath(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", `services:
  - type: web
    name: qa-validation-only
    runtime: image
    image:
      url: docker.io/mendhak/http-https-echo:35
    plan: free
    healthCheckPath: missing-slash
`, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) != 1 {
		t.Fatalf("want one error, got %+v", v)
	}
	e := v.Errors[0]
	if e.Path == nil || *e.Path != "services[0].healthCheckPath" {
		t.Errorf("path = %v, want services[0].healthCheckPath", e.Path)
	}
	if e.Line == nil || *e.Line != 8 || e.Column == nil || *e.Column != 22 {
		t.Errorf("location = %v:%v, want 8:22", e.Line, e.Column)
	}
	if !strings.Contains(e.Error, "healthCheckPath must start with /") || strings.Contains(e.Error, "bad request") {
		t.Errorf("error = %q", e.Error)
	}
}
