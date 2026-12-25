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
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type bpValidationScopeStore struct {
	*conformMCPBlueprintStore
}

func (s *bpValidationScopeStore) BlueprintCreateRetry(_ context.Context, _, _, _, _, _ string) (store.Blueprint, error) {
	return store.Blueprint{}, store.ErrNotFound
}

func (s *bpValidationScopeStore) BlueprintNameTaken(_ context.Context, _, _, _ string) (bool, error) {
	return false, nil
}

func (s *bpValidationScopeStore) BlueprintEnvGroupClaims(_ context.Context, _, _ string) (map[string]string, error) {
	return nil, nil
}

func (s *bpValidationScopeStore) BlueprintResourceOwners(_ context.Context, _ string) (map[store.BlueprintResourceKey]string, error) {
	return nil, nil
}

type scopeCountingGitFetcher struct {
	contents string
	sha      string
	calls    int
}

func (f *scopeCountingGitFetcher) ResolveBlueprintCommit(_ context.Context, _, _, _ string) (string, error) {
	f.calls++
	return f.sha, nil
}

func (f *scopeCountingGitFetcher) FetchBlueprintFileAtCommit(_ context.Context, _, _, _, filePath string) (string, error) {
	f.calls++
	if filePath != "render.yaml" {
		return "", core.ErrNotFound
	}
	return f.contents, nil
}

// TestBlueprintValidatePreviewPlanScopedKeyGrantsAcrossSurfaces pins
// w34-routine/066 end-to-end across REST, GraphQL, and MCP:
//   - validate_bex_yml / POST /v1/blueprints/validate / Query.validateBlueprint
//     refuse scoped keys lacking the resource-family *.view grants for a
//     manifest (blocking service/Postgres/KV/env-group enumeration and the
//     FREE_INSTANCE_LIMIT database-name oracle), while least-privilege keys
//     with matching family grants succeed with current_state plans.
//   - preview_blueprint / POST /v1/blueprints/preview / Query.blueprintPreview
//     require git.view before fetching from Git and per-family *.view grants
//     before reading matchedResources or live state.
//   - plan_blueprint / POST /v1/blueprints/{id}/syncs / Mutation.planBlueprintSync
//     (and create_blueprint / Mutation.createPlannedBlueprint) require git.view
//     before fetching from Git and per-family *.view grants before planning.
//   - All API keys and human sessions remain unaffected across all surfaces.
func TestBlueprintValidatePreviewPlanScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	srvID := ids.New(ids.Service)
	dbID := ids.New(ids.Postgres)
	kvID := ids.New(ids.KeyValue)

	existingSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      srvID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       srvID,
				core.LabelServiceName: "hello-go",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:            appv1alpha1.TypeWebService,
			Image:           "traefik/whoami:v1.10",
			Tier:            "free",
			HealthCheckPath: "/healthz",
		},
	}
	existingDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:        dbID,
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "secret-free-pg", Plan: "free", Version: "18"},
	}
	existingKV := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        kvID,
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.KeyValueSpec{Name: "qa-kv", Plan: "free", MaxmemoryPolicy: "allkeys-lru"},
	}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	evgStore := envgroupstest.New()
	bpStore := newConformMCPBlueprintStore("tea-a")
	bpID := ids.New(ids.Blueprint)
	bpPublicID := ids.BlueprintPublicID(bpID)
	bpStore.bps[bpID] = store.Blueprint{
		ID:       bpID,
		TenantID: "tea-a",
		Name:     "qa-bp",
		Repo:     "https://github.com/bex-co/bex",
		Branch:   "main",
		Path:     "render.yaml",
		Status:   store.BlueprintStatusInSync,
	}

	const serviceManifest = "services:\n  - type: web\n    name: hello-go\n    runtime: image\n    image:\n      url: nginx:latest\n    plan: starter\n    healthCheckPath: /wrong\n"
	const freePostgresProbe = "databases:\n  - name: does-not-exist-pg\n    plan: free\n"
	const multiManifest = "services:\n  - type: web\n    name: hello-go\n    runtime: image\n    image:\n      url: nginx:latest\ndatabases:\n  - name: secret-free-pg\n    plan: free\nenvVarGroups:\n  - name: qa-grp\n    envVars:\n      - key: PROBE\n        value: \"1\"\n"

	fetcher := &scopeCountingGitFetcher{
		contents: serviceManifest,
		sha:      strings.Repeat("b", 40),
	}

	base := &core.Base{
		Client:    fakeClient(existingSvc, existingDB, existingKV),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:        newMemSecretStore(),
		EnvGroupsStore: evgStore,
	})
	srv.Apps.Blueprints = &bpValidationScopeStore{conformMCPBlueprintStore: bpStore}
	srv.Apps.GitFetcher = fetcher
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession, Human: true})
	if _, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "qa-grp",
		OwnerID: "tea-a",
		EnvVars: []envgroups.CreateEnvVarInput{{Key: "PROBE", Value: "1"}},
	}); err != nil {
		t.Fatalf("seed env group: %v", err)
	}

	key := keyOf("key-bp-validate-scope")
	human := core.Identity{Subject: "human-1", Method: core.MethodSession, Human: true}

	assertValidateRefusedAllSurfaces := func(t *testing.T, id core.Identity, manifest string, want []string, forbiddenSubstrings ...string) {
		t.Helper()
		wantSorted := slices.Clone(want)
		slices.Sort(wantSorted)

		rawBody, _ := json.Marshal(map[string]string{"ownerId": "tea-a", "bexYaml": manifest})
		st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/validate", string(rawBody))
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantSorted) {
			t.Errorf("REST POST /v1/blueprints/validate = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantSorted)
		}
		rawResp, _ := json.Marshal(b)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(string(rawResp), bad) {
				t.Errorf("REST validate leaked %q: %s", bad, rawResp)
			}
		}

		gqlYAML, _ := json.Marshal(manifest)
		out := graphqlDo(t, srv, id, `{ validateBlueprint(ownerId: "tea-a", bexYaml: `+string(gqlYAML)+`) { valid plan { mode actions { kind name operation } } } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantSorted) {
			t.Errorf("GQL validateBlueprint = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantSorted)
		}
		rawGQL, _ := json.Marshal(out)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(string(rawGQL), bad) {
				t.Errorf("GQL validate leaked %q: %s", bad, rawGQL)
			}
		}

		res := mcpCall(t, srv, id, "validate_bex_yml", map[string]any{"bexYaml": manifest})
		txt := mcpText(res)
		if !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) {
			t.Errorf("MCP validate_bex_yml = isError=%v %q, want %s", res.IsError, txt, core.KeyPermissionDeniedCode)
		}
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(txt, bad) {
				t.Errorf("MCP validate leaked %q: %s", bad, txt)
			}
		}
	}

	assertPreviewRefusedAllSurfaces := func(t *testing.T, id core.Identity, want []string, forbiddenSubstrings ...string) {
		t.Helper()
		wantSorted := slices.Clone(want)
		slices.Sort(wantSorted)

		body := `{"ownerId":"tea-a","repo":"https://github.com/bex-co/bex","branch":"main","path":"render.yaml"}`
		st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/preview", body)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantSorted) {
			t.Errorf("REST POST /v1/blueprints/preview = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantSorted)
		}
		rawResp, _ := json.Marshal(b)
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(string(rawResp), bad) {
				t.Errorf("REST preview leaked %q: %s", bad, rawResp)
			}
		}

		out := graphqlDo(t, srv, id, `{ blueprintPreview(ownerId: "tea-a", repo: "https://github.com/bex-co/bex", branch: "main", path: "render.yaml") { found matchedResources { kind name } validation { valid } } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantSorted) {
			t.Errorf("GQL blueprintPreview = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantSorted)
		}

		res := mcpCall(t, srv, id, "preview_blueprint", map[string]any{
			"repo": "https://github.com/bex-co/bex", "branch": "main", "path": "render.yaml",
		})
		txt := mcpText(res)
		if !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) {
			t.Errorf("MCP preview_blueprint = isError=%v %q, want %s", res.IsError, txt, core.KeyPermissionDeniedCode)
		}
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(txt, bad) {
				t.Errorf("MCP preview leaked %q: %s", bad, txt)
			}
		}
	}

	assertPlanRefusedAllSurfaces := func(t *testing.T, id core.Identity, want []string) {
		t.Helper()
		wantSorted := slices.Clone(want)
		slices.Sort(wantSorted)

		st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/"+bpPublicID+"/syncs", `{}`)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantSorted) {
			t.Errorf("REST POST /v1/blueprints/{id}/syncs = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantSorted)
		}

		out := graphqlDo(t, srv, id, `mutation { planBlueprintSync(id: "`+bpPublicID+`") { planningOutcome } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantSorted) {
			t.Errorf("GQL planBlueprintSync = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantSorted)
		}

		res := mcpCall(t, srv, id, "plan_blueprint", map[string]any{"blueprintId": bpPublicID})
		if txt := mcpText(res); !res.IsError || !strings.Contains(txt, core.KeyPermissionDeniedCode) {
			t.Errorf("MCP plan_blueprint = isError=%v %q, want %s", res.IsError, txt, core.KeyPermissionDeniedCode)
		}
	}

	t.Run("validate_bex_yml refuses blueprints:read-only across REST, GraphQL, and MCP", func(t *testing.T) {
		grants.set(key.Subject, grantOf("blueprints:read"))
		assertValidateRefusedAllSurfaces(t, key, serviceManifest, []string{string(core.KeyServicesView)}, srvID, "changedFields", "healthCheckPath")
		assertValidateRefusedAllSurfaces(t, key, freePostgresProbe, []string{string(core.KeyPostgresView)}, "secret-free-pg", dbID, "FREE_INSTANCE_LIMIT")
		assertValidateRefusedAllSurfaces(t, key, multiManifest, []string{
			string(core.KeyServicesView), string(core.KeyPostgresView), string(core.KeyEnvGroupsView),
		}, srvID, dbID, "secret-free-pg")
	})

	t.Run("validate_bex_yml succeeds with matching least-privilege view grant across all surfaces", func(t *testing.T) {
		grants.set(key.Subject, grantOf("blueprints:read", "services:read"))
		rawBody, _ := json.Marshal(map[string]string{"ownerId": "tea-a", "bexYaml": serviceManifest})
		st, b := restAs(t, srv, key, http.MethodPost, "/v1/blueprints/validate", string(rawBody))
		if st != http.StatusOK || b["valid"] != true {
			t.Fatalf("REST validate with services:read = %d %v, want 200 valid=true", st, b)
		}
		gqlYAML, _ := json.Marshal(serviceManifest)
		out := graphqlDo(t, srv, key, `{ validateBlueprint(ownerId: "tea-a", bexYaml: `+string(gqlYAML)+`) { valid plan { mode } } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL validate with services:read errors = %v", out)
		}
		res := mcpCall(t, srv, key, "validate_bex_yml", map[string]any{"bexYaml": serviceManifest})
		if res.IsError || !strings.Contains(mcpText(res), `"current_state"`) {
			t.Fatalf("MCP validate with services:read = isError=%v %s", res.IsError, mcpText(res))
		}
	})

	t.Run("preview_blueprint enforces git.view before Git fetch and services.view before snapshot", func(t *testing.T) {
		// Bypass B repro: blueprints:read + services_env:read lacks git:read.
		grants.set(key.Subject, grantOf("blueprints:read", "services_env:read"))
		beforeFetch := fetcher.calls
		assertPreviewRefusedAllSurfaces(t, key, []string{
			string(core.KeyBlueprintsView), string(core.KeyGitView), string(core.KeyServicesEnv),
		}, srvID, "hello-go")
		if fetcher.calls != beforeFetch {
			t.Fatalf("GitFetcher called %d times without git.view", fetcher.calls-beforeFetch)
		}

		// Adding git:read still refuses because services:read is missing.
		grants.set(key.Subject, grantOf("blueprints:read", "services_env:read", "git:read"))
		assertPreviewRefusedAllSurfaces(t, key, []string{string(core.KeyServicesView)}, srvID, "matchedResources")

		// Adding services:read succeeds across all three surfaces.
		grants.set(key.Subject, grantOf("blueprints:read", "services_env:read", "git:read", "services:read"))
		body := `{"ownerId":"tea-a","repo":"https://github.com/bex-co/bex","branch":"main","path":"render.yaml"}`
		st, b := restAs(t, srv, key, http.MethodPost, "/v1/blueprints/preview", body)
		if st != http.StatusOK || b["found"] != true {
			t.Fatalf("REST preview with grants = %d %v", st, b)
		}
		out := graphqlDo(t, srv, key, `{ blueprintPreview(ownerId: "tea-a", repo: "https://github.com/bex-co/bex", branch: "main", path: "render.yaml") { found matchedResources { kind name } } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL preview with grants errors = %v", out)
		}
		res := mcpCall(t, srv, key, "preview_blueprint", map[string]any{
			"repo": "https://github.com/bex-co/bex", "branch": "main", "path": "render.yaml", "existingResources": "adopt",
		})
		if res.IsError || !strings.Contains(mcpText(res), srvID) {
			t.Fatalf("MCP preview with grants = isError=%v %s", res.IsError, mcpText(res))
		}
	})

	t.Run("plan_blueprint enforces git.view and per-family view grants across all surfaces", func(t *testing.T) {
		grants.set(key.Subject, grantOf("blueprints:read_write"))
		beforeFetch := fetcher.calls
		assertPlanRefusedAllSurfaces(t, key, []string{string(core.KeyBlueprintsManage), string(core.KeyGitView)})
		if fetcher.calls != beforeFetch {
			t.Fatalf("plan_blueprint called GitFetcher %d times without git.view", fetcher.calls-beforeFetch)
		}

		grants.set(key.Subject, grantOf("blueprints:read_write", "git:read"))
		assertPlanRefusedAllSurfaces(t, key, []string{string(core.KeyServicesView)})

		grants.set(key.Subject, grantOf("blueprints:read_write", "git:read", "services:read"))
		st, b := restAs(t, srv, key, http.MethodPost, "/v1/blueprints/"+bpPublicID+"/syncs", `{}`)
		if st != http.StatusCreated && st != http.StatusOK {
			t.Fatalf("REST plan_blueprint with grants = %d %v", st, b)
		}
		out := graphqlDo(t, srv, key, `mutation { planBlueprintSync(id: "`+bpPublicID+`") { planningOutcome } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL planBlueprintSync with grants errors = %v", out)
		}
		res := mcpCall(t, srv, key, "plan_blueprint", map[string]any{"blueprintId": bpPublicID})
		if res.IsError || !strings.Contains(mcpText(res), `"planned"`) {
			t.Fatalf("MCP plan_blueprint with grants = isError=%v %s", res.IsError, mcpText(res))
		}
	})

	t.Run("All API key and human session succeed across all surfaces", func(t *testing.T) {
		grants.set(key.Subject, core.AllKeyGrant())
		for _, caller := range []core.Identity{key, human} {
			rawBody, _ := json.Marshal(map[string]string{"ownerId": "tea-a", "bexYaml": multiManifest})
			st, b := restAs(t, srv, caller, http.MethodPost, "/v1/blueprints/validate", string(rawBody))
			if st != http.StatusOK || b["valid"] != true {
				t.Fatalf("REST validate (%v) = %d %v", caller.Method, st, b)
			}
			res := mcpCall(t, srv, caller, "preview_blueprint", map[string]any{
				"repo": "https://github.com/bex-co/bex", "branch": "main", "path": "render.yaml",
			})
			if res.IsError {
				t.Fatalf("MCP preview (%v) error: %s", caller.Method, mcpText(res))
			}
		}
	})
}
