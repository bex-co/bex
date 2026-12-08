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
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type bpGenProjectStore struct {
	apps.IntentStore
	apps     map[string]store.App
	projects map[string]store.Project
}

func (s *bpGenProjectStore) GetApp(_ context.Context, id string) (store.App, error) {
	if row, ok := s.apps[id]; ok {
		return row, nil
	}
	return store.App{}, core.ErrNotFound
}

func (s *bpGenProjectStore) GetProject(_ context.Context, id string) (store.Project, error) {
	if p, ok := s.projects[id]; ok {
		return p, nil
	}
	return store.Project{}, core.ErrNotFound
}

type blueprintGenerateScopeHarness struct {
	srv                *Server
	grants             *grantStore
	plainSrvID         string
	linkedGroupSrvID   string
	linkedUnscopedID   string
	linkedScopedID     string
	postgresID         string
	keyValueID         string
	envGroupID         string
	unselectedGroupKey string
}

func newBlueprintGenerateScopeHarness(t *testing.T) *blueprintGenerateScopeHarness {
	t.Helper()

	plainSrvID := ids.New(ids.Service)
	linkedGroupSrvID := ids.New(ids.Service)
	linkedUnscopedID := ids.New(ids.Service)
	linkedScopedID := ids.New(ids.Service)
	unscopedBdsID := ids.New(ids.BuildSource)
	scopedBdsID := ids.New(ids.BuildSource)
	dbID := ids.New(ids.Postgres)
	kvID := ids.New(ids.KeyValue)

	unscopedCarrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      unscopedBdsID,
			Namespace: "default",
			UID:       types.UID("uid-" + unscopedBdsID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       unscopedBdsID,
				core.LabelServiceName: "mono-build",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:    appv1alpha1.TypeBuildSource,
			Repo:    "https://github.com/acme/mono",
			Branch:  "main",
			Runtime: "docker",
			Env:     []appv1alpha1.EnvVar{{Name: "BDS_ENV", Value: "1"}},
		},
	}
	scopedCarrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      scopedBdsID,
			Namespace: "default",
			UID:       types.UID("uid-" + scopedBdsID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       scopedBdsID,
				core.LabelServiceName: "scoped-build",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:    appv1alpha1.TypeBuildSource,
			Repo:    "https://github.com/acme/scoped",
			Branch:  "main",
			Runtime: "docker",
			Env:     []appv1alpha1.EnvVar{{Name: "SCOPED_ENV", Value: "1"}},
		},
	}
	plainSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      plainSrvID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       plainSrvID,
				core.LabelServiceName: "qa-web",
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
	linkedUnscopedSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      linkedUnscopedID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       linkedUnscopedID,
				core.LabelServiceName: "linked-unscoped-web",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:        appv1alpha1.TypeWebService,
			Tier:        "free",
			BuildSource: core.BuildSourceLinkTo(unscopedCarrier),
		},
	}
	linkedScopedSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      linkedScopedID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       linkedScopedID,
				core.LabelServiceName: "linked-scoped-web",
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
			Name:        dbID,
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "qa-db", Plan: "free", Version: "18"},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:        kvID,
			Namespace:   "default",
			Labels:      map[string]string{core.LabelTenant: "tea-a"},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.KeyValueSpec{Name: "qa-kv", Plan: "free", MaxmemoryPolicy: "noeviction"},
	}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	evgStore := envgroupstest.New()
	secretStore := newMemSecretStore()
	cli := fakeClient(unscopedCarrier, scopedCarrier, plainSvc, linkedUnscopedSvc, linkedScopedSvc, db, kv)

	base := &core.Base{
		Client:    cli,
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:        secretStore,
		EnvGroupsStore: evgStore,
	})
	srv.Apps.Store = &bpGenProjectStore{
		apps: map[string]store.App{
			unscopedBdsID: {ID: unscopedBdsID, TenantID: "tea-a"},
			scopedBdsID:   {ID: scopedBdsID, TenantID: "tea-a", ScopeProjectID: "prj-a"},
		},
		projects: map[string]store.Project{
			"prj-a": {ID: "prj-a", TenantID: "tea-a", Name: "alpha"},
		},
	}
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	evg, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "qa-grp",
		OwnerID: "tea-a",
		EnvVars: []envgroups.CreateEnvVarInput{{Key: "GRP_A", Value: "val-a"}},
	})
	if err != nil {
		t.Fatalf("seed env group: %v", err)
	}
	linkedEvg, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "linked-grp",
		OwnerID: "tea-a",
		EnvVars: []envgroups.CreateEnvVarInput{{Key: "LINKED_KEY", Value: "val-linked"}},
	})
	if err != nil {
		t.Fatalf("seed linked env group: %v", err)
	}
	linkedGroupSvc := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      linkedGroupSrvID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       linkedGroupSrvID,
				core.LabelServiceName: "linked-grp-web",
			},
			Annotations: map[string]string{resourcemeta.AnnotRegion: resourcemeta.DefaultRegion},
		},
		Spec: appv1alpha1.AppSpec{
			Type:           appv1alpha1.TypeWebService,
			Image:          "traefik/whoami:v1.10",
			Tier:           "free",
			EnvFromSecrets: []string{linkedEvg.ID + "-env"},
		},
	}
	if err := cli.Create(context.Background(), linkedGroupSvc); err != nil {
		t.Fatalf("seed linked-group service: %v", err)
	}

	return &blueprintGenerateScopeHarness{
		srv:                srv,
		grants:             grants,
		plainSrvID:         plainSrvID,
		linkedGroupSrvID:   linkedGroupSrvID,
		linkedUnscopedID:   linkedUnscopedID,
		linkedScopedID:     linkedScopedID,
		postgresID:         dbID,
		keyValueID:         kvID,
		envGroupID:         evg.ID,
		unselectedGroupKey: "LINKED_KEY",
	}
}

type bpGenSelector struct {
	serviceIDs  []string
	postgresIDs []string
	keyValueIDs []string
	envGroupIDs []string
}

func (sel bpGenSelector) restBody() string {
	body := map[string]any{"ownerId": "tea-a"}
	if len(sel.serviceIDs) > 0 {
		body["serviceIds"] = sel.serviceIDs
	}
	if len(sel.postgresIDs) > 0 {
		body["postgresIds"] = sel.postgresIDs
	}
	if len(sel.keyValueIDs) > 0 {
		body["keyValueIds"] = sel.keyValueIDs
	}
	if len(sel.envGroupIDs) > 0 {
		body["envGroupIds"] = sel.envGroupIDs
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

func gqlStringList(ids []string) string {
	quoted := make([]string, len(ids))
	for i, id := range ids {
		b, _ := json.Marshal(id)
		quoted[i] = string(b)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func (sel bpGenSelector) gqlQuery() string {
	args := []string{`ownerId: "tea-a"`}
	if len(sel.serviceIDs) > 0 {
		args = append(args, "serviceIds: "+gqlStringList(sel.serviceIDs))
	}
	if len(sel.postgresIDs) > 0 {
		args = append(args, "postgresIds: "+gqlStringList(sel.postgresIDs))
	}
	if len(sel.keyValueIDs) > 0 {
		args = append(args, "keyValueIds: "+gqlStringList(sel.keyValueIDs))
	}
	if len(sel.envGroupIDs) > 0 {
		args = append(args, "envGroupIds: "+gqlStringList(sel.envGroupIDs))
	}
	return `{ generateBlueprint(` + strings.Join(args, ", ") + `) { filename manifest } }`
}

func (sel bpGenSelector) mcpArgs() map[string]any {
	args := map[string]any{}
	if len(sel.serviceIDs) > 0 {
		args["serviceIds"] = sel.serviceIDs
	}
	if len(sel.postgresIDs) > 0 {
		args["postgresIds"] = sel.postgresIDs
	}
	if len(sel.keyValueIDs) > 0 {
		args["keyValueIds"] = sel.keyValueIDs
	}
	if len(sel.envGroupIDs) > 0 {
		args["envGroupIds"] = sel.envGroupIDs
	}
	return args
}

func assertGenerateRefusedAllSurfaces(t *testing.T, srv *Server, id core.Identity, sel bpGenSelector, want []string) {
	t.Helper()
	wantSorted := slices.Clone(want)
	slices.Sort(wantSorted)

	st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/generate", sel.restBody())
	if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantSorted) {
		t.Errorf("REST POST /v1/blueprints/generate = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantSorted)
	}

	out := graphqlDo(t, srv, id, sel.gqlQuery())
	if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantSorted) {
		t.Errorf("GQL generateBlueprint = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantSorted)
	}

	res := mcpCall(t, srv, id, "generate_blueprint", sel.mcpArgs())
	if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
		t.Errorf("MCP generate_blueprint = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
	}
}

func assertGenerateAllowedAllSurfaces(t *testing.T, srv *Server, id core.Identity, sel bpGenSelector, wantSubstrings ...string) {
	t.Helper()

	st, b := restAs(t, srv, id, http.MethodPost, "/v1/blueprints/generate", sel.restBody())
	if st != http.StatusOK {
		t.Fatalf("REST POST /v1/blueprints/generate = %d %v, want 200", st, b)
	}
	restManifest, _ := b["manifest"].(string)

	out := graphqlDo(t, srv, id, sel.gqlQuery())
	if out["errors"] != nil {
		t.Fatalf("GQL generateBlueprint errors = %v", out)
	}
	data, _ := out["data"].(map[string]any)
	gb, _ := data["generateBlueprint"].(map[string]any)
	gqlManifest, _ := gb["manifest"].(string)

	res := mcpCall(t, srv, id, "generate_blueprint", sel.mcpArgs())
	if res.IsError {
		t.Fatalf("MCP generate_blueprint isError: %s", mcpText(res))
	}
	var mcpPayload struct {
		Manifest string `json:"manifest"`
	}
	if err := json.Unmarshal([]byte(mcpText(res)), &mcpPayload); err != nil {
		t.Fatalf("MCP decode: %v (%s)", err, mcpText(res))
	}

	for _, sub := range wantSubstrings {
		if !strings.Contains(restManifest, sub) {
			t.Errorf("REST manifest missing %q:\n%s", sub, restManifest)
		}
		if !strings.Contains(gqlManifest, sub) {
			t.Errorf("GQL manifest missing %q:\n%s", sub, gqlManifest)
		}
		if !strings.Contains(mcpPayload.Manifest, sub) {
			t.Errorf("MCP manifest missing %q:\n%s", sub, mcpPayload.Manifest)
		}
	}
}

// TestGenerateBlueprintScopedKeyGrantsAcrossSurfaces pins w34-routine/064
// across REST POST /v1/blueprints/generate, GraphQL Query.generateBlueprint,
// and MCP generate_blueprint: a scoped blueprints:read + services_env:read key
// is refused 403 api_key_permission_denied for every resource kind whose view
// grant it lacks (services, Postgres, Key Value, env groups, linked env groups,
// linked build sources, and project-scoped build sources), and succeeds once
// granted the matching permissions.
func TestGenerateBlueprintScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	h := newBlueprintGenerateScopeHarness(t)

	bpEnvKey := keyOf("key-bp-env")
	h.grants.set(bpEnvKey.Subject, grantOf("blueprints:read", "services_env:read"))

	t.Run("controls: direct reads refused for blueprints:read + services_env:read", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"get_service", map[string]any{"serviceId": h.plainSrvID}},
			{"get_postgres", map[string]any{"postgresId": h.postgresID}},
			{"get_key_value", map[string]any{"keyValueId": h.keyValueID}},
			{"get_env_group", map[string]any{"envGroupId": h.envGroupID}},
		} {
			res := mcpCall(t, h.srv, bpEnvKey, tc.tool, tc.args)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("control MCP %s = isError=%v %q, want %s", tc.tool, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
		}
	})

	t.Run("blueprints:read + services_env:read refused per resource family and combined", func(t *testing.T) {
		cases := []struct {
			name string
			sel  bpGenSelector
			want []string
		}{
			{"serviceIds", bpGenSelector{serviceIDs: []string{h.plainSrvID}}, []string{"services.view"}},
			{"postgresIds", bpGenSelector{postgresIDs: []string{h.postgresID}}, []string{"postgres.view"}},
			{"keyValueIds", bpGenSelector{keyValueIDs: []string{h.keyValueID}}, []string{"keyvalue.view"}},
			{"envGroupIds", bpGenSelector{envGroupIDs: []string{h.envGroupID}}, []string{"envgroups.view"}},
			{
				"all four families",
				bpGenSelector{
					serviceIDs:  []string{h.plainSrvID},
					postgresIDs: []string{h.postgresID},
					keyValueIDs: []string{h.keyValueID},
					envGroupIDs: []string{h.envGroupID},
				},
				[]string{"services.view", "postgres.view", "keyvalue.view", "envgroups.view"},
			},
			{
				"nonexistent resource IDs refused before lookup",
				bpGenSelector{
					serviceIDs:  []string{"srv-nonexistent"},
					postgresIDs: []string{"dpg-nonexistent"},
				},
				[]string{"services.view", "postgres.view"},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				assertGenerateRefusedAllSurfaces(t, h.srv, bpEnvKey, tc.sel, tc.want)
			})
		}
	})

	t.Run("progressive grants allow selected kinds and gate linked env groups, build sources, and projects", func(t *testing.T) {
		svcKey := keyOf("key-bp-svc")
		h.grants.set(svcKey.Subject, grantOf("blueprints:read", "services_env:read", "services:read"))

		// Plain service succeeds; Postgres/KV/env group/linked-group/linked-build-source still refused.
		assertGenerateAllowedAllSurfaces(t, h.srv, svcKey, bpGenSelector{serviceIDs: []string{h.plainSrvID}}, "qa-web")
		assertGenerateRefusedAllSurfaces(t, h.srv, svcKey, bpGenSelector{postgresIDs: []string{h.postgresID}}, []string{"postgres.view"})
		assertGenerateRefusedAllSurfaces(t, h.srv, svcKey, bpGenSelector{keyValueIDs: []string{h.keyValueID}}, []string{"keyvalue.view"})
		assertGenerateRefusedAllSurfaces(t, h.srv, svcKey, bpGenSelector{envGroupIDs: []string{h.envGroupID}}, []string{"envgroups.view"})
		assertGenerateRefusedAllSurfaces(t, h.srv, svcKey, bpGenSelector{serviceIDs: []string{h.linkedGroupSrvID}}, []string{"envgroups.view"})
		assertGenerateRefusedAllSurfaces(t, h.srv, svcKey, bpGenSelector{serviceIDs: []string{h.linkedUnscopedID}}, []string{"buildsources.view", "buildsources.env.view"})

		// Adding env_groups:read unlocks the service with an unselected linked env group.
		svcEvgKey := keyOf("key-bp-svc-evg")
		h.grants.set(svcEvgKey.Subject, grantOf("blueprints:read", "services_env:read", "services:read", "env_groups:read"))
		assertGenerateAllowedAllSurfaces(t, h.srv, svcEvgKey, bpGenSelector{serviceIDs: []string{h.linkedGroupSrvID}}, "linked-grp-web", h.unselectedGroupKey)

		// Adding build_sources:read alone still requires buildsources.env.view.
		svcBdsOnly := keyOf("key-bp-svc-bds-only")
		h.grants.set(svcBdsOnly.Subject, grantOf("blueprints:read", "services_env:read", "services:read", "build_sources:read"))
		assertGenerateRefusedAllSurfaces(t, h.srv, svcBdsOnly, bpGenSelector{serviceIDs: []string{h.linkedUnscopedID}}, []string{"buildsources.env.view"})

		// Adding build_source_env:read unlocks the unscoped build source, while a project-scoped one still needs projects.view.
		svcBdsFull := keyOf("key-bp-svc-bds-full")
		h.grants.set(svcBdsFull.Subject, grantOf("blueprints:read", "services_env:read", "services:read", "build_sources:read", "build_source_env:read"))
		assertGenerateAllowedAllSurfaces(t, h.srv, svcBdsFull, bpGenSelector{serviceIDs: []string{h.linkedUnscopedID}}, "mono-build", "BDS_ENV")
		assertGenerateRefusedAllSurfaces(t, h.srv, svcBdsFull, bpGenSelector{serviceIDs: []string{h.linkedScopedID}}, []string{"projects.view"})

		// Adding projects:read unlocks the project-scoped build source.
		svcBdsProj := keyOf("key-bp-svc-bds-proj")
		h.grants.set(svcBdsProj.Subject, grantOf("blueprints:read", "services_env:read", "services:read", "build_sources:read", "build_source_env:read", "projects:read"))
		assertGenerateAllowedAllSurfaces(t, h.srv, svcBdsProj, bpGenSelector{serviceIDs: []string{h.linkedScopedID}}, "name: alpha", "scoped-build", "SCOPED_ENV")

		// Full four-family read key exports all 4 resources identically across REST, GraphQL, and MCP.
		allReadKey := keyOf("key-bp-all-read")
		h.grants.set(allReadKey.Subject, grantOf("blueprints:read", "services_env:read", "services:read", "postgres:read", "key_value:read", "env_groups:read"))
		assertGenerateAllowedAllSurfaces(t, h.srv, allReadKey, bpGenSelector{
			serviceIDs:  []string{h.plainSrvID},
			postgresIDs: []string{h.postgresID},
			keyValueIDs: []string{h.keyValueID},
			envGroupIDs: []string{h.envGroupID},
		}, "qa-web", "qa-db", "qa-kv", "qa-grp", "GRP_A")
	})

	t.Run("All API key and human session remain unaffected", func(t *testing.T) {
		allKey := keyOf("key-bp-all")
		h.grants.set(allKey.Subject, core.AllKeyGrant())
		human := core.Identity{Subject: "user-a", Method: core.MethodSession}
		sel := bpGenSelector{
			serviceIDs:  []string{h.plainSrvID, h.linkedScopedID},
			postgresIDs: []string{h.postgresID},
			keyValueIDs: []string{h.keyValueID},
			envGroupIDs: []string{h.envGroupID},
		}
		assertGenerateAllowedAllSurfaces(t, h.srv, allKey, sel, "qa-web", "qa-db", "qa-kv", "qa-grp", "name: alpha")
		assertGenerateAllowedAllSurfaces(t, h.srv, human, sel, "qa-web", "qa-db", "qa-kv", "qa-grp", "name: alpha")
	})

	t.Run("grant store outage fails closed across REST, GraphQL, and MCP", func(t *testing.T) {
		h.grants.err = errors.New("grant store unavailable")
		defer func() { h.grants.err = nil }()

		sel := bpGenSelector{serviceIDs: []string{h.plainSrvID}}
		st, _ := restAs(t, h.srv, bpEnvKey, http.MethodPost, "/v1/blueprints/generate", sel.restBody())
		if st != http.StatusServiceUnavailable {
			t.Errorf("REST outage status = %d, want 503", st)
		}
		out := graphqlDo(t, h.srv, bpEnvKey, sel.gqlQuery())
		if out["errors"] == nil {
			t.Errorf("GQL outage succeeded: %v", out)
		}
		res := mcpCall(t, h.srv, bpEnvKey, "generate_blueprint", sel.mcpArgs())
		if !res.IsError {
			t.Errorf("MCP outage succeeded: %s", mcpText(res))
		}
	})
}
