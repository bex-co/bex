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
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type listCountingClient struct {
	client.Client
	apps      int
	databases int
	keyValues int
}

func (c *listCountingClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	switch list.(type) {
	case *appv1alpha1.AppList:
		c.apps++
	case *appv1alpha1.DatabaseList:
		c.databases++
	case *appv1alpha1.KeyValueList:
		c.keyValues++
	}
	return c.Client.List(ctx, list, opts...)
}

type scopeCountingFetcher struct {
	contents string
	sha      string
	calls    int
}

func (f *scopeCountingFetcher) ResolveBlueprintCommit(_ context.Context, _, _, _ string) (string, error) {
	f.calls++
	return f.sha, nil
}

func (f *scopeCountingFetcher) FetchBlueprintFileAtCommit(_ context.Context, _, _, _, filePath string) (string, error) {
	f.calls++
	if filePath != "render.yaml" {
		return "", core.ErrNotFound
	}
	return f.contents, nil
}

func assertValidationKeyDenied(t *testing.T, label string, err error, want ...core.KeyAction) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode || !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("%s = %v, want 403 %s", label, err, core.KeyPermissionDeniedCode)
	}
	got, _ := coded.Params["required"].([]string)
	gotSorted := slices.Clone(got)
	slices.Sort(gotSorted)
	wantStr := make([]string, len(want))
	for i, a := range want {
		wantStr[i] = string(a)
	}
	slices.Sort(wantStr)
	if !slices.Equal(gotSorted, wantStr) {
		t.Errorf("%s required = %v, want %v", label, gotSorted, wantStr)
	}
}

// TestBlueprintValidatePreviewPlanEnforcesScopedKeyGrants pins w34-routine/066
// at the apps.Service layer across ValidateBlueprint, PreviewBlueprint,
// PlanBlueprint, CreatePlannedBlueprint, and UpdateBlueprint:
//   - ValidateBlueprint refuses scoped keys lacking per-family *.view grants
//     for every resource kind declared or referenced by the manifest (and any
//     omitted claimed kind of an existing Blueprint), never leaking internal
//     resource IDs, changedFields, or existing free-tier database names.
//   - Least-privilege keys holding only blueprints:read plus one family's
//     *.view succeed on manifests for that family without reading other kinds.
//   - PreviewBlueprint, PlanBlueprint, CreatePlannedBlueprint, and
//     branch/path-changing UpdateBlueprint enforce git.view before touching
//     GitFetcher, and Preview/Plan/CreatePlanned also enforce per-family
//     *.view grants before consulting live workspace state or creating rows.
func TestBlueprintValidatePreviewPlanEnforcesScopedKeyGrants(t *testing.T) {
	existingSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "srv-hello",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "srv-hello",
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
	existingBds := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "bds-mono",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "bds-mono",
				core.LabelServiceName: "mono-src",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:    appv1alpha1.TypeBuildSource,
			Repo:    "https://github.com/acme/mono",
			Branch:  "main",
			Runtime: "docker",
		},
	}
	existingDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "dpg-free",
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "secret-free-pg", Plan: "free", Version: "18"},
	}
	existingKV := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "red-cache",
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.KeyValueSpec{Name: "qa-kv", Plan: "free", MaxmemoryPolicy: "allkeys-lru"},
	}

	bp := store.Blueprint{
		ID:       "blp-existing",
		TenantID: "tea-a",
		Name:     "existing-bp",
		Repo:     "https://github.com/acme/app",
		Branch:   "main",
		Path:     "render.yaml",
		Status:   store.BlueprintStatusInSync,
	}
	svc, bpStore := ownershipService(t, bp)
	bpStore.claims[claimKey("tea-a", store.BlueprintClaimService, "hello-go")] = bp.ID
	bpStore.claims[claimKey("tea-a", store.BlueprintClaimDatabase, "secret-free-pg")] = bp.ID
	countingCli := &listCountingClient{Client: fakeClient(existingSvc, existingBds, existingDB, existingKV)}
	svc.Client = countingCli
	svc.EnvGroups = &fakeEnvGroups{
		preexisting: []string{"qa-grp"},
	}
	svc.BlueprintGroups = &blueprintGroupingTestStore{
		projects:     []store.Project{{ID: "prj-1", TenantID: "tea-a", Name: "alpha"}},
		environments: []store.Environment{{ID: "env-1", ProjectID: "prj-1", Name: "production"}},
	}
	svc.RegistryCreds = &fakePullSecrets{
		credentialIDsByName: map[string]string{"ghcr-cred": "rcr-1"},
	}
	fetcher := &scopeCountingFetcher{
		contents: `services:
  - type: web
    name: hello-go
    runtime: image
    image:
      url: nginx:latest
    plan: starter
    healthCheckPath: /wrong
`,
		sha: strings.Repeat("a", 40),
	}
	svc.GitFetcher = fetcher

	setGrants := func(entries ...string) {
		svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries(entries)}
	}
	keyCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-scope", Method: core.MethodOAuth2}),
		"tea-a",
	)
	humanCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: core.MethodSession, Human: true}),
		"tea-a",
	)

	const (
		serviceYAML = `services:
  - type: web
    name: hello-go
    runtime: image
    image:
      url: nginx:latest
    plan: starter
    healthCheckPath: /wrong
`
		freePostgresProbeYAML = `databases:
  - name: does-not-exist-pg
    plan: free
`
		kvYAML = `services:
  - type: keyvalue
    name: qa-kv
    plan: free
    ipAllowList: []
`
		envGroupYAML = `envVarGroups:
  - name: qa-grp
    envVars:
      - key: PROBE
        value: "1"
`
		buildSourceYAML = `buildSources:
  - name: mono-src
    image:
      url: nginx:latest
`
		linkBuildSourceYAML = `services:
  - type: web
    name: web-linked
    buildSource: mono-src
`
		crossRefsYAML = `services:
  - type: web
    name: ref-web
    runtime: image
    image:
      url: ghcr.io/acme/app:v1
      creds:
        fromRegistryCreds:
          name: ghcr-cred
    envVars:
      - key: DATABASE_URL
        fromDatabase:
          name: secret-free-pg
          property: connectionString
      - key: REDIS_URL
        fromService:
          type: redis
          name: qa-kv
          property: connectionString
      - fromGroup: qa-grp
`
		projectYAML = `projects:
  - name: alpha
    environments:
      - name: production
        services:
          - type: web
            name: hello-go
            runtime: image
            image:
              url: traefik/whoami:v1.10
`
		multiYAML = `services:
  - type: web
    name: hello-go
    runtime: image
    image:
      url: nginx:latest
databases:
  - name: secret-free-pg
    plan: free
envVarGroups:
  - name: qa-grp
    envVars:
      - key: PROBE
        value: "1"
`
	)

	t.Run("ValidateBlueprint refuses missing per-family grants ahead of workspace reads", func(t *testing.T) {
		setGrants("blueprints:read")
		beforeApps, beforeDBs, beforeKVs := countingCli.apps, countingCli.databases, countingCli.keyValues

		cases := []struct {
			name string
			yaml string
			want []core.KeyAction
		}{
			{"service probe", serviceYAML, []core.KeyAction{core.KeyServicesView}},
			{"free Postgres oracle", freePostgresProbeYAML, []core.KeyAction{core.KeyPostgresView}},
			{"Key Value", kvYAML, []core.KeyAction{core.KeyKeyValueView}},
			{"env group", envGroupYAML, []core.KeyAction{core.KeyEnvGroupsView}},
			{"build source", buildSourceYAML, []core.KeyAction{core.KeyBuildSourcesView}},
			{"linked build source", linkBuildSourceYAML, []core.KeyAction{core.KeyServicesView, core.KeyBuildSourcesView}},
			{"cross-area refs and registry cred", crossRefsYAML, []core.KeyAction{
				core.KeyServicesView, core.KeyPostgresView, core.KeyKeyValueView, core.KeyEnvGroupsView, core.KeyWorkspaceRegistry,
			}},
			{"project environment", projectYAML, []core.KeyAction{core.KeyServicesView, core.KeyProjectsView}},
			{"multi-family", multiYAML, []core.KeyAction{core.KeyServicesView, core.KeyPostgresView, core.KeyEnvGroupsView}},
		}
		for _, tc := range cases {
			_, err := svc.ValidateBlueprint(keyCtx, "tea-a", tc.yaml, "")
			assertValidationKeyDenied(t, tc.name, err, tc.want...)
		}
		if countingCli.apps != beforeApps || countingCli.databases != beforeDBs || countingCli.keyValues != beforeKVs {
			t.Fatalf("refused validations read cluster state: apps=%d dbs=%d kvs=%d",
				countingCli.apps-beforeApps, countingCli.databases-beforeDBs, countingCli.keyValues-beforeKVs)
		}

		// Partial grants report only the still-missing actions.
		setGrants("blueprints:read", "services:read")
		_, err := svc.ValidateBlueprint(keyCtx, "tea-a", multiYAML, "")
		assertValidationKeyDenied(t, "multi with services:read only", err, core.KeyPostgresView, core.KeyEnvGroupsView)

		// Existing blueprint detaching an omitted Postgres claim also requires postgres.view.
		_, err = svc.ValidateBlueprint(keyCtx, "tea-a", serviceYAML, bp.ID)
		assertValidationKeyDenied(t, "detach omitted postgres claim", err, core.KeyPostgresView)
	})

	t.Run("ValidateBlueprint least-privilege reads only the granted family", func(t *testing.T) {
		setGrants("blueprints:read", "services:read")
		beforeDBs, beforeKVs := countingCli.databases, countingCli.keyValues
		v, err := svc.ValidateBlueprint(keyCtx, "tea-a", serviceYAML, "")
		if err != nil {
			t.Fatalf("ValidateBlueprint(service-only with services:read): %v", err)
		}
		if !v.Valid || v.Plan == nil || v.Plan.Mode != "current_state" {
			t.Fatalf("ValidateBlueprint(service-only) = %+v, want valid current_state plan", v)
		}
		if countingCli.databases != beforeDBs || countingCli.keyValues != beforeKVs {
			t.Fatalf("service-only validate read unrelated kinds: dbs=%d kvs=%d",
				countingCli.databases-beforeDBs, countingCli.keyValues-beforeKVs)
		}

		setGrants("blueprints:read", "postgres:read")
		beforeApps, beforeKVs := countingCli.apps, countingCli.keyValues
		v, err = svc.ValidateBlueprint(keyCtx, "tea-a", freePostgresProbeYAML, "")
		if err != nil {
			t.Fatalf("ValidateBlueprint(postgres-only with postgres:read): %v", err)
		}
		if v.Valid || len(v.Errors) == 0 || !strings.Contains(v.Errors[0].Error, "secret-free-pg") {
			t.Fatalf("ValidateBlueprint(postgres-only) = %+v, want FREE_INSTANCE_LIMIT naming existing free db", v)
		}
		if countingCli.apps != beforeApps || countingCli.keyValues != beforeKVs {
			t.Fatalf("postgres-only validate read unrelated kinds: apps=%d kvs=%d",
				countingCli.apps-beforeApps, countingCli.keyValues-beforeKVs)
		}
	})

	t.Run("PreviewBlueprint enforces git.view before Git fetch and resource view grants before snapshot", func(t *testing.T) {
		setGrants("blueprints:read", "services_env:read")
		beforeFetch := fetcher.calls
		_, err := svc.PreviewBlueprint(keyCtx, "tea-a", bp.Repo, "main", "render.yaml", "")
		assertValidationKeyDenied(t, "preview without git:read", err, core.KeyGitView)
		if fetcher.calls != beforeFetch {
			t.Fatalf("GitFetcher called %d times without git.view", fetcher.calls-beforeFetch)
		}

		setGrants("blueprints:read", "services_env:read", "git:read")
		beforeApps := countingCli.apps
		_, err = svc.PreviewBlueprint(keyCtx, "tea-a", bp.Repo, "main", "render.yaml", "")
		assertValidationKeyDenied(t, "preview without services:read", err, core.KeyServicesView)
		if countingCli.apps != beforeApps {
			t.Fatalf("preview read Apps (%d) without services.view", countingCli.apps-beforeApps)
		}

		setGrants("blueprints:read", "services_env:read", "git:read", "services:read")
		preview, err := svc.PreviewBlueprint(keyCtx, "tea-a", bp.Repo, "main", "render.yaml", "")
		if err != nil {
			t.Fatalf("preview with full grants: %v", err)
		}
		if !preview.Found || len(preview.MatchedResources) != 1 || preview.MatchedResources[0].Name != "hello-go" {
			t.Fatalf("preview = %+v, want matched hello-go", preview)
		}
	})

	t.Run("PlanBlueprint and CreatePlannedBlueprint enforce git.view and per-family view grants", func(t *testing.T) {
		setGrants("blueprints:read_write")
		beforeFetch := fetcher.calls
		_, err := svc.PlanBlueprint(keyCtx, bp.ID, "tea-a")
		assertValidationKeyDenied(t, "PlanBlueprint without git:read", err, core.KeyGitView)
		if fetcher.calls != beforeFetch {
			t.Fatalf("PlanBlueprint called GitFetcher without git.view")
		}

		branch := "main"
		_, err = svc.CreatePlannedBlueprint(keyCtx, RenderCreateBlueprintRequest{
			OwnerID: "tea-a",
			Name:    "new-planned-bp",
			Source:  RenderBlueprintSource{Repo: bp.Repo, Branch: &branch},
		})
		assertValidationKeyDenied(t, "CreatePlannedBlueprint without git:read", err, core.KeyGitView)
		if fetcher.calls != beforeFetch {
			t.Fatalf("CreatePlannedBlueprint called GitFetcher without git.view")
		}

		// With git:read but without services:read / postgres:read: PlanBlueprint refuses
		// without recording an error sync, and CreatePlannedBlueprint refuses without
		// persisting a Blueprint row.
		setGrants("blueprints:read_write", "git:read")
		syncCountBefore := len(bpStore.syncs)
		_, err = svc.PlanBlueprint(keyCtx, bp.ID, "tea-a")
		assertValidationKeyDenied(t, "PlanBlueprint missing services+postgres view", err, core.KeyServicesView, core.KeyPostgresView)
		if len(bpStore.syncs) != syncCountBefore {
			t.Fatalf("refused PlanBlueprint recorded a sync")
		}

		bpCountBefore := len(bpStore.blueprints)
		_, err = svc.CreatePlannedBlueprint(keyCtx, RenderCreateBlueprintRequest{
			OwnerID: "tea-a",
			Name:    "new-planned-bp",
			Source:  RenderBlueprintSource{Repo: bp.Repo, Branch: &branch},
		})
		assertValidationKeyDenied(t, "CreatePlannedBlueprint missing services:read", err, core.KeyServicesView)
		if len(bpStore.blueprints) != bpCountBefore {
			t.Fatalf("refused CreatePlannedBlueprint persisted a blueprint row")
		}

		// With matching view grants, both succeed.
		setGrants("blueprints:read_write", "git:read", "services:read", "postgres:read")
		res, err := svc.PlanBlueprint(keyCtx, bp.ID, "tea-a")
		if err != nil || res.PlanningOutcome != PlanningPlanned {
			t.Fatalf("PlanBlueprint with grants = %+v, %v", res, err)
		}
		createNew := store.BlueprintExistingCreateNew
		created, err := svc.CreatePlannedBlueprint(keyCtx, RenderCreateBlueprintRequest{
			OwnerID:           "tea-a",
			Name:              "new-planned-bp",
			Source:            RenderBlueprintSource{Repo: bp.Repo, Branch: &branch},
			ExistingResources: &createNew,
		})
		if err != nil || created.Blueprint == nil || created.PlanningOutcome != PlanningPlanned {
			t.Fatalf("CreatePlannedBlueprint with grants = %+v, %v", created, err)
		}
	})

	t.Run("UpdateBlueprint requires git.view only when branch or path changes", func(t *testing.T) {
		setGrants("blueprints:read_write")
		renamed := "renamed-bp"
		if _, err := svc.UpdateBlueprint(keyCtx, bp.ID, "tea-a", UpdateBlueprintRequest{Name: &renamed}); err != nil {
			t.Fatalf("UpdateBlueprint(name only) without git:read: %v", err)
		}
		beforeFetch := fetcher.calls
		nextBranch := "release"
		_, err := svc.UpdateBlueprint(keyCtx, bp.ID, "tea-a", UpdateBlueprintRequest{Branch: &nextBranch})
		assertValidationKeyDenied(t, "UpdateBlueprint(branch) without git:read", err, core.KeyGitView)
		if fetcher.calls != beforeFetch {
			t.Fatalf("UpdateBlueprint(branch) called GitFetcher without git.view")
		}
		setGrants("blueprints:read_write", "git:read")
		if _, err := svc.UpdateBlueprint(keyCtx, bp.ID, "tea-a", UpdateBlueprintRequest{Branch: &nextBranch}); err != nil {
			t.Fatalf("UpdateBlueprint(branch) with git:read: %v", err)
		}
	})

	t.Run("All key and human session succeed; grant-store outage fails closed", func(t *testing.T) {
		svc.KeyGrants = staticKeyGrants{grant: core.AllKeyGrant()}
		if v, err := svc.ValidateBlueprint(keyCtx, "tea-a", multiYAML, ""); err != nil || !v.Valid {
			t.Fatalf("All key ValidateBlueprint = %+v, %v", v, err)
		}
		if v, err := svc.ValidateBlueprint(humanCtx, "tea-a", multiYAML, ""); err != nil || !v.Valid {
			t.Fatalf("human ValidateBlueprint = %+v, %v", v, err)
		}
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrant{}, errors.New("grant store down")
		})
		if _, err := svc.ValidateBlueprint(keyCtx, "tea-a", serviceYAML, ""); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("outage err = %v, want ErrAuthzUnavailable", err)
		}
	})
}
