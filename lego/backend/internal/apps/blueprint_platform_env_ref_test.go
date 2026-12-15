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
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// Render's templates copy a sibling's platform variables with
// fromService.envVarKey (a frontend reading its API's RENDER_EXTERNAL_URL).
// bex now resolves them from the sibling's App (w5/m148).
func TestDeployStackCopiesASiblingsRenderPlatformVariables(t *testing.T) {
	manifest := `
services:
  - name: frontend
    type: web
    runtime: image
    image: {url: nginx}
    envVars:
      - {key: API_URL, fromService: {name: api, type: web, envVarKey: RENDER_EXTERNAL_URL}}
      - {key: API_NAME, fromService: {name: api, type: web, envVarKey: RENDER_SERVICE_NAME}}
      - {key: API_DISCOVERY, fromService: {name: api, type: web, envVarKey: RENDER_DISCOVERY_SERVICE}}
      - {key: API_OWN, fromService: {name: api, type: web, envVarKey: RENDER_CUSTOM}}
  - name: api
    type: web
    runtime: image
    image: {url: nginx}
    envVars:
      - {key: RENDER_CUSTOM, value: declared}
`
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	svc.BaseDomain = "onbex.test"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	var apiSlug string
	for _, v := range res.Services {
		if v.Name == "api" {
			apiSlug = v.Slug
		}
	}
	frontend := getTenantApp(t, cl, "tea-a", "frontend")
	for key, want := range map[string]string{
		"API_URL":       "https://" + apiSlug + ".onbex.test",
		"API_NAME":      apiSlug,
		"API_DISCOVERY": apiSlug + "-discovery",
		"API_OWN":       "declared",
	} {
		if got := findEnv(t, frontend.Spec.Env, key).Value; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// excludedRefManifest declares caller and api; caller's second entry copies
// key from target (caller itself or api) on line 8.
func excludedRefManifest(target, key, apiEnv string) string {
	return `services:
  - name: caller
    type: web
    runtime: image
    image: {url: "nginx:1"}
    envVars:
      - {key: PLAIN, value: ok}
      - {key: COPIED, fromService: {name: ` + target + `, type: web, envVarKey: ` + key + `}}
  - {name: api, type: web, runtime: image, image: {url: "nginx:1"}` + apiEnv + `}
`
}

// Render's Blueprint spec: "A service can self-reference most default
// environment variables ... except for the following: RENDER_CPU_COUNT,
// RENDER_GIT_COMMIT, RENDER_INSTANCE_ID, RENDER_WEB_CONCURRENCY,
// WEB_CONCURRENCY" (render.com/docs/blueprint-spec § Self-referencing
// environment variables, read 2026-12-01). bex refuses a copy of each, from
// the service itself and from a sibling, at validate, plan, sync and a direct
// deploy, located at the copying entry (w6/212).
func TestBlueprintRefusesCopyingTheDefaultVariablesRenderExcludes(t *testing.T) {
	for _, key := range []string{"RENDER_CPU_COUNT", "RENDER_GIT_COMMIT", "RENDER_INSTANCE_ID", "RENDER_WEB_CONCURRENCY", "WEB_CONCURRENCY"} {
		for _, target := range []string{"caller", "api"} {
			t.Run(key+"/"+target, func(t *testing.T) {
				const path = "services[0].envVars[1]"
				want := "copies " + target + "'s " + key + ", which Render's Blueprint spec excludes from references"
				svc, _ := ownershipService(t)
				ctx := ownershipCtx()
				svc.GitFetcher = fakeBlueprintFetcher{contents: excludedRefManifest("api", "PLAIN", ", envVars: [{key: PLAIN, value: ok}]")}
				bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/excluded-refs", Branch: "main"})
				if err != nil {
					t.Fatalf("create: %v", err)
				}
				manifest := excludedRefManifest(target, key, "")
				svc.GitFetcher = fakeBlueprintFetcher{contents: manifest}

				v, err := svc.ValidateBlueprint(ctx, "", manifest, bp.ID)
				if err != nil || v.Valid || len(v.Errors) != 1 {
					t.Fatalf("validate = %+v, %v; want one refusal", v, err)
				}
				if e := v.Errors[0]; ptrValue(e.Path) != path || ptrValue(e.Line) != 8 || !strings.Contains(e.Error, want) {
					t.Fatalf("validate refusal at %v line %v: %s; want %q at %s line 8", ptrValue(e.Path), ptrValue(e.Line), e.Error, want, path)
				}

				planned, err := svc.PlanBlueprint(ctx, bp.ID, "tea-a")
				if err != nil || planned.PlanningOutcome != PlanningFailed || len(planned.Notices) != 1 {
					t.Fatalf("plan = %+v, %v; want failed with one notice", planned, err)
				}
				if n := planned.Notices[0]; ptrValue(n.Path) != path || !strings.Contains(n.Message, want) {
					t.Fatalf("plan notice at %v: %s; want %q at %s", ptrValue(n.Path), n.Message, want, path)
				}

				_, err = svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil)
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), `envVars["COPIED"]`) || !strings.Contains(err.Error(), want) {
					t.Fatalf("sync = %v; want %q naming envVars[\"COPIED\"]", err, want)
				}

				_, err = svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), want) {
					t.Fatalf("deploy = %v; want %q", err, want)
				}
			})
		}
	}
}

// WEB_CONCURRENCY is not a platform name: a target that sets it itself, as a
// literal, a generated value or a sync:false answer, copies that value like any
// declared variable (w6/212).
func TestBlueprintCopiesAWebConcurrencyTheTargetSetsItself(t *testing.T) {
	for _, tc := range []struct{ name, target, apiEnv, callerEnv string }{
		{"sibling literal", "api", ", envVars: [{key: WEB_CONCURRENCY, value: \"4\"}]", ""},
		{"sibling generated", "api", ", envVars: [{key: WEB_CONCURRENCY, generateValue: true}]", ""},
		{"sibling sync:false", "api", ", envVars: [{key: WEB_CONCURRENCY, sync: false}]", ""},
		{"self literal", "caller", "", "\n      - {key: WEB_CONCURRENCY, value: \"4\"}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := strings.Replace(excludedRefManifest(tc.target, "WEB_CONCURRENCY", tc.apiEnv), "value: ok}", "value: ok}"+tc.callerEnv, 1)
			svc, _ := newService(nil)
			if v, err := svc.ValidateBlueprint(context.Background(), "", manifest, ""); err != nil || !v.Valid {
				t.Fatalf("validate = %+v, %v; want valid", v, err)
			}
		})
	}
	svc, cl := newService(nil)
	manifest := excludedRefManifest("api", "WEB_CONCURRENCY", ", envVars: [{key: WEB_CONCURRENCY, value: \"4\"}]")
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if got := findEnv(t, getApp(t, cl, "caller").Spec.Env, "COPIED").Value; got != "4" {
		t.Fatalf("COPIED = %q, want api's own WEB_CONCURRENCY 4", got)
	}
}

func TestDeployStackRefusesCopyingAVariableTheSiblingsTypeLacks(t *testing.T) {
	manifest := `
services:
  - name: frontend
    type: web
    runtime: image
    image: {url: nginx}
    envVars:
      - {key: API_URL, fromService: {name: api, type: pserv, envVarKey: RENDER_EXTERNAL_URL}}
  - {name: api, type: pserv, runtime: image, image: {url: nginx}}
`
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	_, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	if err == nil || !strings.Contains(err.Error(), "does not have") {
		t.Fatalf("DeployStack error = %v, want a named refusal: a private service has no external URL", err)
	}
}

// w6/m720 (t004, t006): RENDER_API_URL is an operator-injected default that
// yields to a service's own value. A Blueprint that sets RENDER_API_URL writes
// it to spec.Env (so it wins over the operator default) and exports it; a
// Blueprint that omits it writes nothing, exports nothing, and re-plans with
// no changes.
func TestBlueprintSyncAndExportRespectRenderAPIURL(t *testing.T) {
	manifest := `
services:
  - name: default-svc
    type: web
    runtime: image
    image: {url: nginx}
  - name: custom-svc
    type: web
    runtime: image
    image: {url: nginx}
    envVars:
      - {key: RENDER_API_URL, value: https://custom.example/v1}
`
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	svc.BaseDomain = "onbex.test"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	defaultApp := getTenantApp(t, cl, "tea-a", "default-svc")
	for _, e := range defaultApp.Spec.Env {
		if e.Name == "RENDER_API_URL" {
			t.Fatalf("default-svc spec.Env unexpectedly carries RENDER_API_URL: %+v", defaultApp.Spec.Env)
		}
	}
	customApp := getTenantApp(t, cl, "tea-a", "custom-svc")
	if got := findEnv(t, customApp.Spec.Env, "RENDER_API_URL").Value; got != "https://custom.example/v1" {
		t.Fatalf("custom-svc RENDER_API_URL = %q, want https://custom.example/v1", got)
	}

	var defaultID, customID string
	for _, s := range res.Services {
		switch s.Name {
		case "default-svc":
			defaultID = s.ID
		case "custom-svc":
			customID = s.ID
		}
	}
	outDefault, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{defaultID}})
	if err != nil {
		t.Fatalf("GenerateBlueprint(default-svc): %v", err)
	}
	if strings.Contains(outDefault.Manifest, "RENDER_API_URL") {
		t.Fatalf("default-svc export must omit operator-default RENDER_API_URL:\n%s", outDefault.Manifest)
	}
	outCustom, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{customID}})
	if err != nil {
		t.Fatalf("GenerateBlueprint(custom-svc): %v", err)
	}
	// Named with no value, as every generated variable (w4/m741).
	if !strings.Contains(outCustom.Manifest, "key: RENDER_API_URL") || strings.Contains(outCustom.Manifest, "https://custom.example/v1") {
		t.Fatalf("custom-svc export must name user-set RENDER_API_URL without its value:\n%s", outCustom.Manifest)
	}
}

// A stored override is readable as a self-reference, too. Its presence
// must not bypass the sensitive-value check on the live copy.
func TestBlueprintLiveWebConcurrencySelfReference(t *testing.T) {
	svc, sec := newCopyEnvService()
	ctx := context.Background()
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: recreateManifest}); err != nil {
		t.Fatal(err)
	}
	if _, err := sec.SetEnvVar(ctx, "api", "WEB_CONCURRENCY", secrets.EnvVarWrite{Value: "4", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	req := DeployRequest{Manifest: recreateManifest + `    envVars:
      - {key: COPIED, fromService: {name: api, type: web, envVarKey: WEB_CONCURRENCY}}
`}
	svc.Authz = denySensitiveAuthz{}
	if _, err := svc.DeployStack(ctx, req); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("restricted copy: %v", err)
	}
	svc.Authz = nil
	if _, err := sec.GetEnvVar(ctx, "api", "COPIED"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("copy after refusal: %v", err)
	}
	if _, err := svc.DeployStack(ctx, req); err != nil {
		t.Fatal(err)
	}
	if got := storeValue(t, sec, "api", "COPIED"); got != "4" {
		t.Fatalf("self-reference = %q", got)
	}
}
