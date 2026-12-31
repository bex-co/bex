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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Two independent semantic errors of the same kind (w8/019): past the schema
// stage, validation used to stop at the first service, drop its location, and
// leak "bad request:" mid-message.
const twoFreePrivateServices = `services:
  - type: pserv
    name: qa5-priv
    runtime: image
    image:
      url: docker.io/library/busybox:1.36
    plan: free
  - type: pserv
    name: qa5-priv2
    runtime: image
    image:
      url: docker.io/library/busybox:1.36
    plan: free
`

func TestValidateBlueprintAggregatesPerServiceErrorsWithLocations(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", twoFreePrivateServices, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) != 2 {
		t.Fatalf("want two errors, got %+v", v)
	}
	for i, want := range []struct {
		path string
		line int
	}{{"services[0].plan", 7}, {"services[1].plan", 13}} {
		e := v.Errors[i]
		if e.Path == nil || *e.Path != want.path {
			t.Errorf("error %d path = %v, want %s", i, e.Path, want.path)
		}
		if e.Line == nil || *e.Line != want.line {
			t.Errorf("error %d line = %v, want %d", i, e.Line, want.line)
		}
		if e.Column == nil || *e.Column <= 0 {
			t.Errorf("error %d column = %v, want set", i, e.Column)
		}
		if strings.Contains(e.Error, "bad request") {
			t.Errorf("error %d leaks the sentinel: %q", i, e.Error)
		}
		if !strings.Contains(e.Error, "requires a paid plan") {
			t.Errorf("error %d = %q, want the paid-plan refusal", i, e.Error)
		}
	}

	// Every surface returns the same two entries.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(fmt.Sprintf(`{"bexYaml":%q}`, twoFreePrivateServices))))
	var rest BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("REST unmarshal: %v (%s)", err, rec.Body.String())
	}
	if len(rest.Errors) != 2 || *rest.Errors[1].Path != "services[1].plan" || *rest.Errors[1].Line != 13 {
		t.Errorf("REST errors = %+v", rest.Errors)
	}
	res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(),
		RequestString: fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { valid errorDetails { path line } } }`, twoFreePrivateServices)})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	details, _ := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)["errorDetails"].([]any)
	if len(details) != 2 || details[1].(map[string]any)["path"] != "services[1].plan" {
		t.Errorf("GraphQL errorDetails = %+v", details)
	}
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpErrors, _ := call("validate_bex_yml", map[string]any{"bexYaml": twoFreePrivateServices})["errors"].([]any)
	if len(mcpErrors) != 2 || mcpErrors[1].(map[string]any)["path"] != "services[1].plan" {
		t.Errorf("MCP errors = %+v", mcpErrors)
	}
}

// w8/365: two unknown keys in one service are two errors, each at its key,
// on every surface (the w8/365 QA file).
func TestValidateBlueprintReportsEachUnknownKeyOnEverySurface(t *testing.T) {
	const manifest = `services:
  - type: web
    name: qa-web
    runtime: node
    plan: free
    repo: https://github.com/render-examples/express-hello-world
    buildCommand: yarn
    startCommand: node app.js
    bogusField: 1
    healthCheck: /healthz
topLevelBogus: true
`
	want := []struct {
		path, error  string
		line, column float64
	}{
		{"services[0].bogusField", "at '/services/0': additional properties 'bogusField' not allowed", 9, 5},
		{"services[0].healthCheck", "at '/services/0': additional properties 'healthCheck' not allowed", 10, 5},
		{"topLevelBogus", "at '': additional properties 'topLevelBogus' not allowed", 11, 1},
	}
	check := func(surface string, got []any) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s errors = %+v, want %d", surface, got, len(want))
		}
		for i, w := range want {
			e, _ := got[i].(map[string]any)
			if e["path"] != w.path || e["error"] != w.error || e["line"] != w.line || e["column"] != w.column {
				t.Errorf("%s error %d = %+v, want %s %q at %v:%v", surface, i, e, w.path, w.error, w.line, w.column)
			}
		}
	}

	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(fmt.Sprintf(`{"bexYaml":%q}`, manifest))))
	var rest struct {
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("REST unmarshal: %v (%s)", err, rec.Body.String())
	}
	check("REST", rest.Errors)

	res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(),
		RequestString: fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { errorDetails { path error line column } } }`, manifest)})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	details, _ := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)["errorDetails"].([]any)
	// graphql-go hands Int fields back as int.
	for _, d := range details {
		e := d.(map[string]any)
		e["line"], e["column"] = float64(e["line"].(int)), float64(e["column"].(int))
	}
	check("GraphQL", details)

	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpErrors, _ := call("validate_bex_yml", map[string]any{"bexYaml": manifest})["errors"].([]any)
	check("MCP", mcpErrors)
}

// A parse-stage refusal (a malformed env key) and a later service's own check
// (free worker) are independent: both are reported.
func TestValidateBlueprintReportsParseAndServiceErrorsTogether(t *testing.T) {
	const manifest = `services:
  - type: web
    name: qa5-web
    runtime: image
    image:
      url: nginx:1
    envVars:
      - key: "BAD KEY"
        value: "8080"
  - type: worker
    name: qa5-wrk
    runtime: image
    image:
      url: docker.io/library/busybox:1.36
    plan: free
`
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) != 2 {
		t.Fatalf("want the env key and the plan errors, got %+v", v.Errors)
	}
	if e := v.Errors[0]; !strings.Contains(e.Error, "BAD KEY") || e.Path == nil || *e.Path != "services[0].envVars[0]" || e.Line == nil || *e.Line != 8 {
		t.Errorf("env key entry = %q path=%v line=%v", e.Error, ptrValue(e.Path), ptrValue(e.Line))
	}
	if e := v.Errors[1]; e.Path == nil || *e.Path != "services[1].plan" || e.Line == nil || *e.Line != 15 {
		t.Errorf("plan entry = %+v", e)
	}
}

// A dangling workspace reference points at the envVars entry that made it,
// not at nothing (w8/019 sweep 8).
func TestValidateBlueprintLocatesDanglingWorkspaceReference(t *testing.T) {
	svc, _ := connectionService(t)
	v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, m118DanglingDatabase, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if len(v.Errors) != 1 {
		t.Fatalf("errors = %+v", v.Errors)
	}
	e := v.Errors[0]
	if e.Path == nil || !strings.Contains(*e.Path, ".envVars[") || e.Line == nil || *e.Line <= 0 {
		t.Errorf("dangling reference entry = %+v, want an envVars[i] path with a line", e)
	}
}

func ptrValue[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestValidateBlueprintAggregatesAcrossResourceKinds(t *testing.T) {
	const manifest = `services:
  - type: web
    name: bad-service
    runtime: image
    image:
      url: nginx:1
    envVars:
      - key: "BAD KEY"
        value: bad
  - type: keyvalue
    name: bad-kv
    ipAllowList:
      - source: not-a-cidr
databases:
  - name: bad-db
    databaseName: BadName
envVarGroups:
  - name: bad-group
    envVars:
      - key: "BAD KEY"
        value: bad
`
	// Apply still sees the first refusal in parse order (groups precede
	// databases and services), even though validate presents source order.
	_, applyErr := parseStack(DeployRequest{Manifest: manifest})
	if !errors.Is(applyErr, core.ErrBadRequest) || !strings.Contains(applyErr.Error(), "BAD KEY") {
		t.Fatalf("apply error = %v, want the first env-group refusal", applyErr)
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Valid || len(v.Errors) != 4 {
		t.Fatalf("want all four resource refusals, got %+v", v)
	}
	for i, want := range []struct {
		path string
		line int
	}{
		{"services[0].envVars[0]", 8},
		{"services[1].ipAllowList", 13},
		{"databases[0].databaseName", 16},
		{"envVarGroups[0].envVars[0]", 20},
	} {
		e := v.Errors[i]
		if e.Path == nil || *e.Path != want.path || e.Line == nil || *e.Line != want.line || e.Column == nil || *e.Column <= 0 {
			t.Errorf("error %d: path=%v line=%v column=%v, want %s line %d: %s", i, ptrValue(e.Path), ptrValue(e.Line), ptrValue(e.Column), want.path, want.line, e.Error)
		}
	}
}

func TestValidateBlueprintRefusedGroupDoesNotCascade(t *testing.T) {
	const manifest = `envVarGroups:
  - name: bad-group
    envVars:
      - key: "BAD KEY"
        value: bad
services:
  - type: web
    name: web
    runtime: image
    image:
      url: nginx:1
    envVars:
      - fromGroup: bad-group
      - key: OTHER
        fromService:
          type: web
          name: absent
          property: host
`
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Valid || len(v.Errors) != 1 {
		t.Fatalf("want only the group refusal, got %+v", v)
	}
	if e := v.Errors[0]; e.Path == nil || *e.Path != "envVarGroups[0].envVars[0]" || !strings.Contains(e.Error, "BAD KEY") {
		t.Fatalf("want located group refusal, got %+v", e)
	}
}

// w8/051: every dangling workspace reference gets its own located entry —
// grouped by sorted target name, each in document order — identically on every run — the resolver used to stop at the
// first name drawn from a Go map. Apply's single message is the sorted first.
func TestValidateBlueprintReportsEveryDanglingWorkspaceReference(t *testing.T) {
	const manifest = `services:
  - type: web
    name: qa-bp4-web
    runtime: image
    image: { url: docker.io/mendhak/http-https-echo:35 }
    plan: free
    envVars:
      - key: B_URL
        fromDatabase: { name: qa-bp4-missing-b, property: connectionString }
      - key: A_URL
        fromDatabase: { name: qa-bp4-missing-a, property: connectionString }
      - key: KV_URL
        fromService: { type: keyvalue, name: qa-bp4-missing-kv, property: connectionString }
  - type: web
    name: qa-bp4-web2
    runtime: image
    image: { url: docker.io/mendhak/http-https-echo:35 }
    plan: free
    envVars:
      - key: C_URL
        fromDatabase: { name: qa-bp4-missing-c, property: host }
      - key: A_HOST
        fromDatabase: { name: qa-bp4-missing-a, property: host }
      - key: PEER
        fromService: { type: web, name: qa-bp4-missing-svc, property: host }
`
	want := []string{
		"services[0].envVars[1] " + `fromDatabase references unknown database "qa-bp4-missing-a" in this workspace`,
		"services[1].envVars[1] " + `fromDatabase references unknown database "qa-bp4-missing-a" in this workspace`,
		"services[0].envVars[0] " + `fromDatabase references unknown database "qa-bp4-missing-b" in this workspace`,
		"services[1].envVars[0] " + `fromDatabase references unknown database "qa-bp4-missing-c" in this workspace`,
		"services[0].envVars[2] " + `fromService references unknown Key Value "qa-bp4-missing-kv" in this workspace`,
		"services[1].envVars[2] " + `service "qa-bp4-web2": fromService references unknown service "qa-bp4-missing-svc" (declare it under services: or create it in this workspace first)`,
	}
	svc, _ := connectionService(t)
	for run := 0; run < 10; run++ {
		v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, manifest, "")
		if err != nil {
			t.Fatalf("ValidateBlueprint: %v", err)
		}
		got := make([]string, 0, len(v.Errors))
		for _, e := range v.Errors {
			if e.Line == nil || *e.Line <= 0 {
				t.Errorf("entry %q has no line", e.Error)
			}
			got = append(got, fmt.Sprint(ptrValue(e.Path))+" "+e.Error)
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("run %d errors =\n%s\nwant\n%s", run, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	st, err := parseStack(DeployRequest{Manifest: manifest})
	if err != nil {
		t.Fatalf("parseStack: %v", err)
	}
	for run := 0; run < 10; run++ {
		_, _, err := svc.resolveExistingBlueprintReferences(ownershipCtx(), st, svc.newWorkspaceSnapshot(ownershipCtx()))
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), `"qa-bp4-missing-a"`) {
			t.Fatalf("apply resolver run %d = %v, want the sorted-first missing database", run, err)
		}
	}
}

// w36/m952 t004 (w34-routine/445): the current-state plan stopped at the
// first resource it refused, so a file with two such refusals answered one
// and was fixed one round trip at a time. Render's validation answers "a list
// of validation errors", and its sync page lists each under "There were a few
// problems". Each free database and Key Value past the workspace's one free
// slot is refused by its own resource's plan.
const twoFreeSlotRefusals = `databases:
  - name: db1
    plan: free
  - name: db2
    plan: free
services:
  - type: keyvalue
    name: kv1
    plan: free
    ipAllowList: []
  - type: keyvalue
    name: kv2
    plan: free
    ipAllowList: []
`

func TestValidateBlueprintReportsEveryResourcesPlanRefusal(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	want := []string{"databases[1].plan", "services[1].plan"}
	paths := func(surface string, got []string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s error paths = %v, want %v", surface, got, want)
		}
	}
	v, err := svc.ValidateBlueprint(context.Background(), "", twoFreeSlotRefusals, "")
	if err != nil || v.Valid {
		t.Fatalf("ValidateBlueprint = %+v, %v; want invalid", v, err)
	}
	var got []string
	for _, e := range v.Errors {
		if e.Path == nil || e.Line == nil || !strings.Contains(e.Error, "already has a free") {
			t.Errorf("error = %+v, want a located free-slot refusal", e)
			continue
		}
		got = append(got, *e.Path)
	}
	paths("ValidateBlueprint", got)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(fmt.Sprintf(`{"bexYaml":%q}`, twoFreeSlotRefusals))))
	var rest BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("REST unmarshal: %v (%s)", err, rec.Body.String())
	}
	got = nil
	for _, e := range rest.Errors {
		got = append(got, *e.Path)
	}
	paths("REST", got)

	res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: context.Background(),
		RequestString: fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { valid errorDetails { path line } } }`, twoFreeSlotRefusals)})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	details, _ := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)["errorDetails"].([]any)
	got = nil
	for _, d := range details {
		got = append(got, d.(map[string]any)["path"].(string))
	}
	paths("GraphQL", got)

	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpErrors, _ := call("validate_bex_yml", map[string]any{"bexYaml": twoFreeSlotRefusals})["errors"].([]any)
	got = nil
	for _, e := range mcpErrors {
		got = append(got, e.(map[string]any)["path"].(string))
	}
	paths("MCP", got)

	// A sync planned from the file fails with both, each a notice.
	onboarding, _, ctx := newOnboardingService(t, twoFreeSlotRefusals)
	failed, err := onboarding.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || failed.PlanningOutcome != PlanningFailed {
		t.Fatalf("plan = %+v, %v; want failed", failed, err)
	}
	got = nil
	for _, n := range failed.Notices {
		if n.Path != nil {
			got = append(got, *n.Path)
		}
	}
	paths("the failed plan's notices", got)
}

// A refusal list whose first entry is a conflict is located like any other:
// it used to escape validation as the conflict alone (an HTTP 409).
func TestBlueprintRefusalValidationLocatesAConflictFirst(t *testing.T) {
	source, ir, problems := CompileBlueprintIR(twoFreeSlotRefusals)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	refused := blueprintResourceErrors{
		{kind: BlueprintResourcePostgres, name: "db1", err: fmt.Errorf("%w: database %q is taken", core.ErrConflict, "db1")},
		{kind: BlueprintResourceKeyValue, name: "kv2", err: fmt.Errorf("%w: key value %q is refused", core.ErrBadRequest, "kv2")},
	}
	v, err := blueprintRefusalValidation(source, ir, fmt.Errorf("plan postgres %q: %w", "db1", refused))
	if err != nil || v.Valid || len(v.Errors) != 2 {
		t.Fatalf("validation = %+v, %v; want both refusals as entries", v, err)
	}
	for i, want := range []string{"databases[0]", "services[1]"} {
		if p := v.Errors[i].Path; p == nil || *p != want || v.Errors[i].Line == nil {
			t.Errorf("entry %d = %+v, want located at %s", i, v.Errors[i], want)
		}
	}
}
