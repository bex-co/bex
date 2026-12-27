/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License. You may obtain
a copy of the License at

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
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestServiceCreatesAuthorizeBeforeJudgingArguments pins the create
// transports' guard order: the workspace can_create check (and the scoped-key
// grants a composite create composes) run before any MCP/REST/GraphQL
// argument validation, so an unauthorized caller reads the authz refusal —
// with its denied audit row — never the argument's 400. An authorized caller
// still reads each surface's 400 byte-identical. This is the apps slice of
// the ordering the postgres MCP create head (#466) left deferred here.
func TestServiceCreatesAuthorizeBeforeJudgingArguments(t *testing.T) {
	deniedAudit := func(t *testing.T, sink *captureAuditSink, label string) {
		t.Helper()
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditDenied {
				return
			}
		}
		t.Errorf("%s: expected a denied audit row, got %+v", label, sink.events)
	}
	newCreateSvc := func(authz core.Checker) (*Service, *captureAuditSink) {
		svc, _ := newService(nil)
		sink := &captureAuditSink{}
		svc.Audit = sink
		if authz != nil {
			svc.Authz = authz
		}
		return svc, sink
	}

	t.Run("MCP creates: authz beats handler argument refusals", func(t *testing.T) {
		ctx := listAuthzIdentityCtx()
		// Each cell's bad argument reaches the handler's own validation
		// (the SDK's schema validation runs first and is transport, not
		// the handler's judgment).
		cells := []struct {
			tool string
			args map[string]any
			want string // the authorized call's argument refusal
		}{
			{"create_web_service", map[string]any{"name": "x", "image": "nginx:1", "runtime": "image", "replicas": 0}, "replicas must be 1-100"},
			{"create_cron_job", map[string]any{"name": "x", "image": "nginx:1", "runtime": "image", "schedule": "0 * * * *", "envVars": []map[string]any{{"key": "A"}}}, "ENVIRONMENT_VALUE_INPUT_INVALID"},
			{"create_static_site", map[string]any{"name": "x", "repo": "https://github.com/acme/x", "buildCommand": "npm run build", "ipAllowList": []string{"1.2.3.4/32"}, "ipAllowListEntries": []map[string]any{{"cidrBlock": "5.6.7.8/32", "description": "d"}}}, "ipAllowList and ipAllowListEntries are set to conflicting values"},
		}
		denySvc, sinkDeny := newCreateSvc(denyAllAppsLists{})
		csDeny := listAuthzMCPSession(t, ctx, denySvc)
		for _, tc := range cells {
			sinkDeny.events = nil
			res, err := csDeny.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			msg := mcpAppsCallText(res, err)
			if !strings.Contains(msg, "FORBIDDEN") || strings.Contains(msg, tc.want) {
				t.Errorf("unauthorized %s %v => %q, want FORBIDDEN (not %q)", tc.tool, tc.args, msg, tc.want)
			}
			deniedAudit(t, sinkDeny, "unauthorized MCP "+tc.tool)
		}

		allowSvc, _ := newCreateSvc(nil)
		csAllow := listAuthzMCPSession(t, ctx, allowSvc)
		for _, tc := range cells {
			res, err := csAllow.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if msg := mcpAppsCallText(res, err); !strings.Contains(msg, tc.want) {
				t.Errorf("authorized %s %v => %q, want %q", tc.tool, tc.args, msg, tc.want)
			}
		}
	})

	t.Run("MCP create_web_service: scoped-key grant beats replicas refusal", func(t *testing.T) {
		// A key holding services:read_write (manage) but not the env-set
		// grant a create naming envVars composes: the grant refusal must
		// arrive before the replicas 400, as Create's head orders them.
		svc, _ := newCreateSvc(nil)
		svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read_write"})}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-create", Method: core.MethodOAuth2})
		cs := listAuthzMCPSession(t, ctx, svc)
		args := map[string]any{
			"name": "x", "image": "nginx:1", "runtime": "image", "replicas": 0,
			"envVars": []map[string]any{{"key": "A", "value": "1"}},
		}
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_web_service", Arguments: args})
		msg := mcpAppsCallText(res, err)
		if !strings.Contains(msg, "not granted the permission") || strings.Contains(msg, "replicas must be") {
			t.Errorf("under-scoped create_web_service => %q, want the key-grant refusal, not the replicas 400", msg)
		}
	})

	t.Run("REST POST /v1/services: authz beats unsupported previews and numInstances", func(t *testing.T) {
		ctx := listAuthzIdentityCtx()
		bodies := []string{
			`{"name":"x","type":"web_service","image":{"imagePath":"nginx"},"serviceDetails":{"pullRequestPreviewsEnabled":true}}`,
			`{"name":"x","type":"web_service","image":{"imagePath":"nginx"},"serviceDetails":{"numInstances":-1}}`,
		}
		denySvc, sinkDeny := newCreateSvc(denyAllAppsLists{})
		muxDeny := http.NewServeMux()
		denySvc.RegisterREST(muxDeny)
		for _, body := range bodies {
			sinkDeny.events = nil
			rec := httptest.NewRecorder()
			muxDeny.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body)).WithContext(ctx))
			if rec.Code != http.StatusForbidden {
				t.Errorf("unauthorized REST create %s => %d %s, want 403", body, rec.Code, rec.Body.String())
			}
			deniedAudit(t, sinkDeny, "unauthorized REST create")
		}

		allowSvc, _ := newCreateSvc(nil)
		muxAllow := http.NewServeMux()
		allowSvc.RegisterREST(muxAllow)
		wants := []string{"is not supported by this platform", "numInstances is not positive: -1"}
		for i, body := range bodies {
			rec := httptest.NewRecorder()
			muxAllow.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body)).WithContext(ctx))
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), wants[i]) {
				t.Errorf("authorized REST create %s => %d %s, want 400 %q", body, rec.Code, rec.Body.String(), wants[i])
			}
		}
	})

	t.Run("GraphQL createService: authz beats autoDeployTrigger refusal", func(t *testing.T) {
		ctx := listAuthzIdentityCtx()
		const mutation = `mutation { createService(name: "x", image: "nginx:1", runtime: "image", autoDeployTrigger: "bogus") { id } }`
		denySvc, sinkDeny := newCreateSvc(denyAllAppsLists{})
		schemaDeny := blueprintSchema(t, denySvc)
		res := graphql.Do(graphql.Params{Schema: schemaDeny, Context: ctx, RequestString: mutation})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || !strings.Contains(string(raw), "FORBIDDEN") {
			t.Fatalf("unauthorized createService => %s, want FORBIDDEN", raw)
		}
		if strings.Contains(string(raw), "autoDeployTrigger must be") {
			t.Fatalf("unauthorized createService read the argument refusal: %s", raw)
		}
		deniedAudit(t, sinkDeny, "unauthorized GraphQL createService")

		allowSvc, _ := newCreateSvc(nil)
		schemaAllow := blueprintSchema(t, allowSvc)
		res = graphql.Do(graphql.Params{Schema: schemaAllow, Context: ctx, RequestString: mutation})
		raw, _ = json.Marshal(res.Errors)
		if len(res.Errors) == 0 || !strings.Contains(string(raw), "autoDeployTrigger must be") {
			t.Fatalf("authorized createService => %s, want the autoDeployTrigger 400", raw)
		}
	})
}

// A Blueprint create or deploy authorizes before it judges its arguments: a
// caller with no access reads FORBIDDEN, with a denied audit row naming the
// verb, and an authorized one keeps the argument's 400 (w34-routine/204).
func TestBlueprintCreateAndDeployAuthorizeBeforeJudgingArguments(t *testing.T) {
	ctx := listAuthzIdentityCtx()
	rest := func(t *testing.T, svc *Service) string {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/deploy", strings.NewReader(`{"bexYaml":" "}`)).WithContext(ctx))
		return rec.Body.String()
	}
	mcpDeploy := func(t *testing.T, svc *Service) string {
		res, err := listAuthzMCPSession(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "deploy", Arguments: map[string]any{"bexYaml": " "}})
		return mcpAppsCallText(res, err)
	}
	gql := func(entries string) func(*testing.T, *Service) string {
		return func(t *testing.T, svc *Service) string {
			res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
				RequestString: `mutation { createBlueprint(repo: "https://github.com/a/app", envVarValues: [` + entries + `]) { id } }`})
			raw, err := json.Marshal(res.Errors)
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		}
	}
	for _, tc := range []struct {
		name, verb, want string
		call             func(*testing.T, *Service) string
	}{
		{"REST deploy, blank bexYaml", "apps.DeployStack", "bexYaml: must not be blank", rest},
		{"MCP deploy, blank bexYaml", "apps.DeployStack", "bexYaml: must not be blank", mcpDeploy},
		{"GraphQL createBlueprint, empty key", "apps.CreateBlueprint", "envVarValues key is required", gql(`{key: "", value: "x"}`)},
		{"GraphQL createBlueprint, repeated key", "apps.CreateBlueprint", "envVarValues contains duplicate key", gql(`{key: "A", value: "x"}, {key: "A", value: "y"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			denied, _ := newService(nil)
			sink := &captureAuditSink{}
			denied.Audit, denied.Authz = sink, denyAllAppsLists{}
			if got := tc.call(t, denied); !strings.Contains(got, "FORBIDDEN") || strings.Contains(got, tc.want) {
				t.Errorf("unauthorized => %s, want FORBIDDEN", got)
			}
			if len(sink.events) != 1 || sink.events[0].Verb != tc.verb || sink.events[0].Outcome != core.AuditDenied {
				t.Errorf("unauthorized recorded %+v, want one denied %s", sink.events, tc.verb)
			}

			allowed, _ := newService(nil)
			if got := tc.call(t, allowed); !strings.Contains(got, tc.want) {
				t.Errorf("authorized => %s, want %q", got, tc.want)
			}
		})
	}
}

// PATCH /v1/services/{id} authorizes before it judges its body: a caller with
// no access reads 403, with one denied audit row naming the verb, a service
// that does not exist is 404, and an authorized caller keeps the 400, which
// records no allowed row and writes nothing (w34-routine/206).
func TestPatchServiceAuthorizesBeforeJudgingItsBody(t *testing.T) {
	const patchVerb, dryRunVerb = "apps.ApplyServicePatch", "apps.ApplyServicePatchDryRun"
	patch := func(svc *Service, ctx context.Context, path, body string) (int, string) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/"+path, strings.NewReader(body)).WithContext(ctx))
		return rec.Code, rec.Body.String()
	}
	newPatchSvc := func(authz core.Checker) (*Service, *captureAuditSink) {
		svc, _ := newService(nil, sampleApp("web"))
		sink := &captureAuditSink{}
		svc.Audit = sink
		if authz != nil {
			svc.Authz = authz
		}
		return svc, sink
	}
	ctx := listAuthzIdentityCtx()
	for _, tc := range []struct{ name, verb, query, body, want string }{
		{"autoDeploy with autoDeployTrigger", patchVerb, "", `{"autoDeploy":"yes","autoDeployTrigger":"commit"}`, "autoDeployTrigger"},
		{"unsupported previews", patchVerb, "", `{"serviceDetails":{"previews":{"generation":"automatic"}}}`, "previews is not supported"},
		{"incomplete maintenanceMode", patchVerb, "", `{"serviceDetails":{"maintenanceMode":{"enabled":true}}}`, "maintenanceMode requires enabled and uri"},
		{"null ipAllowList", patchVerb, "", `{"serviceDetails":{"ipAllowList":null}}`, "ipAllowList must be an array"},
		{"dry-run in the query", dryRunVerb, "?dryRun=true", `{"autoDeploy":"yes","autoDeployTrigger":"commit"}`, "autoDeployTrigger"},
		{"dry-run in the body", dryRunVerb, "", `{"dryRun":true,"serviceDetails":{"previews":{"generation":"automatic"}}}`, "previews is not supported"},
		{"buildSourceId with another field", core.AuditVerbLinkBuildSource, "", `{"buildSourceId":"bds-1","name":"extra"}`, "name cannot be combined with buildSourceId"},
		{"buildSourceId with another detail", core.AuditVerbLinkBuildSource, "", `{"buildSourceId":"bds-1","serviceDetails":{"plan":"starter"}}`, "serviceDetails.plan cannot be combined with buildSourceId"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			denied, sink := newPatchSvc(denyAllAppsLists{})
			if code, got := patch(denied, ctx, "web"+tc.query, tc.body); code != http.StatusForbidden || strings.Contains(got, tc.want) {
				t.Errorf("unauthorized => %d %s, want 403", code, got)
			}
			if len(sink.events) != 1 || sink.events[0].Verb != tc.verb || sink.events[0].Outcome != core.AuditDenied {
				t.Errorf("unauthorized recorded %+v, want one denied %s", sink.events, tc.verb)
			}

			// Only a dry-run is a viewer's to make.
			viewer, _ := newPatchSvc(&relationChecker{allow: map[string]bool{core.RelCanView: true}})
			wantViewer := http.StatusForbidden
			if tc.verb == dryRunVerb {
				wantViewer = http.StatusBadRequest
			}
			if code, got := patch(viewer, ctx, "web"+tc.query, tc.body); code != wantViewer {
				t.Errorf("viewer => %d %s, want %d", code, got, wantViewer)
			}

			allowed, sink := newPatchSvc(nil)
			before := getApp(t, allowed.Client, "web").Spec
			if code, got := patch(allowed, ctx, "srv-00000000000000000000"+tc.query, tc.body); code != http.StatusNotFound {
				t.Errorf("missing service => %d %s, want 404", code, got)
			}
			if code, got := patch(allowed, ctx, "web"+tc.query, tc.body); code != http.StatusBadRequest || !strings.Contains(got, tc.want) {
				t.Errorf("authorized => %d %s, want 400 %q", code, got, tc.want)
			}
			for _, ev := range sink.events {
				if ev.Outcome == core.AuditAllowed {
					t.Errorf("a refused patch recorded an allowed row: %+v", ev)
				}
			}
			if !reflect.DeepEqual(before, getApp(t, allowed.Client, "web").Spec) {
				t.Error("a refused patch changed the service")
			}
		})
	}

	t.Run("a key that may not link reads its grant refusal", func(t *testing.T) {
		svc, _ := newPatchSvc(nil)
		svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read_write"})}
		keyCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-link", Method: core.MethodOAuth2})
		code, got := patch(svc, keyCtx, "web", `{"buildSourceId":"bds-1","name":"extra"}`)
		if code != http.StatusForbidden || !strings.Contains(got, "not granted the permission") {
			t.Errorf("under-scoped link => %d %s, want the key-grant refusal", code, got)
		}
	})
}

// setRepo authorizes before it refuses startCommand beside command: a caller
// with no access reads FORBIDDEN, with one denied audit row, a service that
// does not exist is NOT_FOUND, and an authorized caller keeps the 400, which
// records no allowed row (w34-routine/208).
func TestSetRepoAuthorizesBeforeJudgingItsCommands(t *testing.T) {
	const refusal = "cannot set both startCommand and command"
	setRepo := func(t *testing.T, authz core.Checker, id string) (string, []core.AuditEvent) {
		t.Helper()
		svc, _ := newService(nil, sampleApp("web"))
		sink := &captureAuditSink{}
		svc.Audit = sink
		if authz != nil {
			svc.Authz = authz
		}
		res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: listAuthzIdentityCtx(),
			RequestString: `mutation { setRepo(id: "` + id + `", repo: "https://github.com/acme/a", startCommand: "a", command: "b") { id } }`})
		raw, err := json.Marshal(res.Errors)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw), sink.events
	}

	got, events := setRepo(t, denyAllAppsLists{}, "web")
	if !strings.Contains(got, "FORBIDDEN") || strings.Contains(got, refusal) {
		t.Errorf("unauthorized => %s, want FORBIDDEN", got)
	}
	if len(events) != 1 || events[0].Verb != "apps.ApplyServicePatch" || events[0].Outcome != core.AuditDenied {
		t.Errorf("unauthorized recorded %+v, want one denied apps.ApplyServicePatch", events)
	}
	if got, _ := setRepo(t, nil, "srv-00000000000000000000"); !strings.Contains(got, "NOT_FOUND") {
		t.Errorf("missing service => %s, want NOT_FOUND", got)
	}
	got, events = setRepo(t, nil, "web")
	if !strings.Contains(got, refusal) {
		t.Errorf("authorized => %s, want %q", got, refusal)
	}
	if len(events) != 0 {
		t.Errorf("a refused setRepo recorded %+v, want no row", events)
	}
}
