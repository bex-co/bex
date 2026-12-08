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

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type generateScopeStore struct {
	IntentStore
	apps         map[string]store.App
	projects     map[string]store.Project
	projectReads int
}

func (g *generateScopeStore) GetApp(_ context.Context, id string) (store.App, error) {
	if row, ok := g.apps[id]; ok {
		return row, nil
	}
	return store.App{}, core.ErrNotFound
}

func (g *generateScopeStore) GetProject(_ context.Context, id string) (store.Project, error) {
	g.projectReads++
	if p, ok := g.projects[id]; ok {
		return p, nil
	}
	return store.Project{}, core.ErrNotFound
}

type countingEnvGroupExport struct {
	inner fakeEnvGroupExport
	calls int
}

func (c *countingEnvGroupExport) ExportEnvGroup(ctx context.Context, gid string) (string, []string, error) {
	c.calls++
	return c.inner.ExportEnvGroup(ctx, gid)
}

func assertGenerateKeyDenied(t *testing.T, label string, err error, want ...core.KeyAction) {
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

// TestGenerateBlueprintEnforcesScopedKeyGrants pins w34-routine/064 at the
// apps.Service layer: GenerateBlueprint enforces resource-family view grants
// (services.view + services.env.view, postgres.view, keyvalue.view,
// envgroups.view) ahead of resource lookups, and enforces buildsources.view +
// buildsources.env.view, projects.view, and envgroups.view before reading
// linked build sources, project-scoped build-source names, and unselected
// linked env groups.
func TestGenerateBlueprintEnforcesScopedKeyGrants(t *testing.T) {
	plainSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "srv-plain",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "srv-plain",
				core.LabelServiceName: "plain-web",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeWebService,
			Image: "traefik/whoami:v1.10",
			Tier:  "free",
			Env:   []appv1alpha1.EnvVar{{Name: "PORT", Value: "80"}},
		},
	}
	linkedGroupSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "srv-grouped",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "srv-grouped",
				core.LabelServiceName: "grouped-web",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:           appv1alpha1.TypeWebService,
			Image:          "traefik/whoami:v1.10",
			Tier:           "free",
			EnvFromSecrets: []string{"evg-linked-env"},
		},
	}
	unscopedCarrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "bds-unscoped",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "bds-unscoped",
				core.LabelServiceName: "mono-src",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:    appv1alpha1.TypeBuildSource,
			Repo:    "https://github.com/acme/mono",
			Branch:  "main",
			Runtime: "docker",
			Env:     []appv1alpha1.EnvVar{{Name: "BUILD_TOKEN", Value: "secret"}},
		},
	}
	linkedUnscopedSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "srv-bds-unscoped",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "srv-bds-unscoped",
				core.LabelServiceName: "api-unscoped",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:        appv1alpha1.TypeWebService,
			Tier:        "free",
			BuildSource: core.BuildSourceLinkTo(unscopedCarrier),
		},
	}
	scopedCarrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "bds-scoped",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "bds-scoped",
				core.LabelServiceName: "proj-src",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:           appv1alpha1.TypeBuildSource,
			Repo:           "https://github.com/acme/proj",
			Branch:         "main",
			Runtime:        "docker",
			EnvFromSecrets: []string{"evg-carrier-env"},
		},
	}
	linkedScopedSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "srv-bds-scoped",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       "srv-bds-scoped",
				core.LabelServiceName: "api-scoped",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:        appv1alpha1.TypeWebService,
			Tier:        "free",
			BuildSource: core.BuildSourceLinkTo(scopedCarrier),
		},
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "dpg-one",
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "orders", Plan: "free", Version: "18"},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "red-one",
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "free", MaxmemoryPolicy: "noeviction"},
	}

	evgExport := &countingEnvGroupExport{
		inner: fakeEnvGroupExport{
			groups: map[string]struct {
				name string
				keys []string
			}{
				"evg-one":     {name: "shared-one", keys: []string{"GRP_A"}},
				"evg-linked":  {name: "linked-svc-grp", keys: []string{"LINKED_A"}},
				"evg-carrier": {name: "linked-bds-grp", keys: []string{"CARRIER_A"}},
			},
		},
	}
	scopeStore := &generateScopeStore{
		apps: map[string]store.App{
			"bds-unscoped": {ID: "bds-unscoped", TenantID: "tea-a"},
			"bds-scoped":   {ID: "bds-scoped", TenantID: "tea-a", ScopeProjectID: "prj-a"},
		},
		projects: map[string]store.Project{
			"prj-a": {ID: "prj-a", TenantID: "tea-a", Name: "alpha"},
		},
	}

	svc := &Service{
		Base: &core.Base{
			Client:    fakeClient(plainSvc, linkedGroupSvc, unscopedCarrier, linkedUnscopedSvc, scopedCarrier, linkedScopedSvc, db, kv),
			Namespace: "default",
		},
		Store:          scopeStore,
		EnvNames:       fakeEnvNames{names: map[string][]string{"srv-plain": {"SECRET_KEY"}}},
		EnvGroupExport: evgExport,
	}

	keyCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-gen", Method: core.MethodOAuth2}),
		"tea-a",
	)
	humanCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: core.MethodSession}),
		"tea-a",
	)

	setGrants := func(entries ...string) {
		svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries(entries)}
	}

	t.Run("direct call enforces blueprints.view even on empty selection", func(t *testing.T) {
		setGrants("services:read")
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{})
		assertGenerateKeyDenied(t, "empty selection without blueprints.view", err, core.KeyBlueprintsView)
	})

	t.Run("blueprints:read + services_env:read refused for each resource family and nonexistent IDs", func(t *testing.T) {
		setGrants("blueprints:read", "services_env:read")
		cases := []struct {
			name string
			req  GenerateBlueprintRequest
			want []core.KeyAction
		}{
			{"service", GenerateBlueprintRequest{ServiceIDs: []string{"srv-plain"}}, []core.KeyAction{core.KeyServicesView}},
			{"postgres", GenerateBlueprintRequest{PostgresIDs: []string{"dpg-one"}}, []core.KeyAction{core.KeyPostgresView}},
			{"keyvalue", GenerateBlueprintRequest{KeyValueIDs: []string{"red-one"}}, []core.KeyAction{core.KeyKeyValueView}},
			{"envgroup", GenerateBlueprintRequest{EnvGroupIDs: []string{"evg-one"}}, []core.KeyAction{core.KeyEnvGroupsView}},
			{
				"all four families",
				GenerateBlueprintRequest{
					ServiceIDs:  []string{"srv-plain"},
					PostgresIDs: []string{"dpg-one"},
					KeyValueIDs: []string{"red-one"},
					EnvGroupIDs: []string{"evg-one"},
				},
				[]core.KeyAction{core.KeyServicesView, core.KeyPostgresView, core.KeyKeyValueView, core.KeyEnvGroupsView},
			},
			{
				"nonexistent IDs refused before lookup",
				GenerateBlueprintRequest{
					ServiceIDs:  []string{"srv-does-not-exist"},
					PostgresIDs: []string{"dpg-does-not-exist"},
					KeyValueIDs: []string{"red-does-not-exist"},
					EnvGroupIDs: []string{"evg-does-not-exist"},
				},
				[]core.KeyAction{core.KeyServicesView, core.KeyPostgresView, core.KeyKeyValueView, core.KeyEnvGroupsView},
			},
		}
		for _, tc := range cases {
			beforeEvg := evgExport.calls
			_, err := svc.GenerateBlueprint(keyCtx, tc.req)
			assertGenerateKeyDenied(t, tc.name, err, tc.want...)
			if evgExport.calls != beforeEvg {
				t.Errorf("%s: ExportEnvGroup called %d times on refused request", tc.name, evgExport.calls-beforeEvg)
			}
		}
	})

	t.Run("serviceIds without services_env:read refused on direct call", func(t *testing.T) {
		setGrants("blueprints:read", "services:read")
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-plain"}})
		assertGenerateKeyDenied(t, "service without services.env.view", err, core.KeyServicesEnv)
	})

	t.Run("unselected linked env group on service requires envgroups.view", func(t *testing.T) {
		setGrants("blueprints:read", "services:read", "services_env:read")
		beforeEvg := evgExport.calls
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-grouped"}})
		assertGenerateKeyDenied(t, "service with linked env group", err, core.KeyEnvGroupsView)
		if evgExport.calls != beforeEvg {
			t.Fatalf("ExportEnvGroup called %d times despite missing envgroups.view", evgExport.calls-beforeEvg)
		}

		setGrants("blueprints:read", "services:read", "services_env:read", "env_groups:read")
		out, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-grouped"}})
		if err != nil {
			t.Fatalf("with env_groups:read: %v", err)
		}
		if !strings.Contains(out.Manifest, "LINKED_A") {
			t.Fatalf("manifest missing expanded linked env group key:\n%s", out.Manifest)
		}
	})

	t.Run("linked build source enforces buildsources.view and buildsources.env.view", func(t *testing.T) {
		setGrants("blueprints:read", "services:read", "services_env:read")
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-unscoped"}})
		assertGenerateKeyDenied(t, "linked build source without build_sources grants", err, core.KeyBuildSourcesView, core.KeyBuildSourcesEnv)

		setGrants("blueprints:read", "services:read", "services_env:read", "build_sources:read")
		_, err = svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-unscoped"}})
		assertGenerateKeyDenied(t, "linked build source without build_source_env:read", err, core.KeyBuildSourcesEnv)

		setGrants("blueprints:read", "services:read", "services_env:read", "build_source_env:read")
		_, err = svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-unscoped"}})
		assertGenerateKeyDenied(t, "linked build source without build_sources:read", err, core.KeyBuildSourcesView)

		// Unscoped build source succeeds without projects:read.
		setGrants("blueprints:read", "services:read", "services_env:read", "build_sources:read", "build_source_env:read")
		out, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-unscoped"}})
		if err != nil {
			t.Fatalf("unscoped build source with both grants: %v", err)
		}
		if !strings.Contains(out.Manifest, "mono-src") || !strings.Contains(out.Manifest, "BUILD_TOKEN") {
			t.Fatalf("manifest missing unscoped build source:\n%s", out.Manifest)
		}
	})

	t.Run("project-scoped build source with linked env group enforces envgroups.view and projects.view", func(t *testing.T) {
		// Carrier links evg-carrier (unselected) and is scoped to prj-a.
		setGrants("blueprints:read", "services:read", "services_env:read", "build_sources:read", "build_source_env:read")
		beforeEvg := evgExport.calls
		beforeProj := scopeStore.projectReads
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-scoped"}})
		assertGenerateKeyDenied(t, "carrier linked env group without env_groups:read", err, core.KeyEnvGroupsView)
		if evgExport.calls != beforeEvg {
			t.Fatalf("ExportEnvGroup called %d times on refused carrier", evgExport.calls-beforeEvg)
		}
		if scopeStore.projectReads != beforeProj {
			t.Fatalf("GetProject called %d times on refused carrier", scopeStore.projectReads-beforeProj)
		}

		// Add env_groups:read, still missing projects:read.
		setGrants("blueprints:read", "services:read", "services_env:read", "build_sources:read", "build_source_env:read", "env_groups:read")
		beforeProj = scopeStore.projectReads
		_, err = svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-scoped"}})
		assertGenerateKeyDenied(t, "project-scoped build source without projects:read", err, core.KeyProjectsView)
		if scopeStore.projectReads != beforeProj {
			t.Fatalf("GetProject called %d times despite missing projects.view", scopeStore.projectReads-beforeProj)
		}

		// Add projects:read: export succeeds and places the build source under projects[].
		setGrants("blueprints:read", "services:read", "services_env:read", "build_sources:read", "build_source_env:read", "env_groups:read", "projects:read")
		out, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-bds-scoped"}})
		if err != nil {
			t.Fatalf("project-scoped build source with full grants: %v", err)
		}
		if !strings.Contains(out.Manifest, "name: alpha") || !strings.Contains(out.Manifest, "CARRIER_A") {
			t.Fatalf("manifest missing project-scoped build source:\n%s", out.Manifest)
		}
	})

	t.Run("All API key and human session succeed", func(t *testing.T) {
		svc.KeyGrants = staticKeyGrants{grant: core.AllKeyGrant()}
		req := GenerateBlueprintRequest{
			ServiceIDs:  []string{"srv-plain", "srv-bds-scoped"},
			PostgresIDs: []string{"dpg-one"},
			KeyValueIDs: []string{"red-one"},
			EnvGroupIDs: []string{"evg-one"},
		}
		if _, err := svc.GenerateBlueprint(keyCtx, req); err != nil {
			t.Fatalf("All API key: %v", err)
		}
		if _, err := svc.GenerateBlueprint(humanCtx, req); err != nil {
			t.Fatalf("human session: %v", err)
		}
	})

	t.Run("grant store outage fails closed with ErrAuthzUnavailable", func(t *testing.T) {
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrant{}, errors.New("grant store down")
		})
		_, err := svc.GenerateBlueprint(keyCtx, GenerateBlueprintRequest{ServiceIDs: []string{"srv-plain"}})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("outage err = %v, want ErrAuthzUnavailable", err)
		}
	})
}
