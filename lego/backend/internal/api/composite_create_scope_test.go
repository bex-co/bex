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
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type compositeEnvResolver struct {
	envs map[string]core.EnvironmentAssignment
}

func (r compositeEnvResolver) ResolveForCreate(_ context.Context, environmentID, workspaceID string) (core.EnvironmentAssignment, error) {
	storageID := ids.EnvironmentStorageID(environmentID)
	if a, ok := r.envs[storageID]; ok && a.WorkspaceID == workspaceID {
		return a, nil
	}
	if a, ok := r.envs[environmentID]; ok && a.WorkspaceID == workspaceID {
		return a, nil
	}
	return core.EnvironmentAssignment{}, core.ErrNotFound
}

type memSandboxGroupStore struct {
	sandbox.GroupStore
	mu     sync.Mutex
	groups []store.SandboxGroup
}

func (m *memSandboxGroupStore) CreateSandboxGroup(_ context.Context, workspaceID, name, region, environmentID string, concurrencyLimit, _ int) (store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	g := store.SandboxGroup{
		ID:               ids.New(ids.SandboxGroup),
		WorkspaceID:      workspaceID,
		Name:             name,
		Region:           region,
		EnvironmentID:    environmentID,
		IsDefault:        len(m.groups) == 0,
		ConcurrencyLimit: concurrencyLimit,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.groups = append(m.groups, g)
	return g, nil
}

func (m *memSandboxGroupStore) SandboxGroups(_ context.Context, workspaceID string) ([]store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.SandboxGroup, 0, len(m.groups))
	for _, g := range m.groups {
		if g.WorkspaceID == workspaceID {
			out = append(out, g)
		}
	}
	return out, nil
}

func (m *memSandboxGroupStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.groups)
}

type compositeCreateHarness struct {
	srv         *Server
	grants      *grantStore
	cli         client.Client
	groups      *memSandboxGroupStore
	envPubID    string
	bdsID       string
	evgID       string
	adminAppDB  string
	initialApps int
}

func newCompositeCreateHarness(t *testing.T) *compositeCreateHarness {
	t.Helper()
	bdsID := ids.New(ids.BuildSource)
	envPubID := ids.New(ids.Environment)
	envStorageID := ids.EnvironmentStorageID(envPubID)
	dbID := ids.New(ids.Postgres)

	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      bdsID,
			Namespace: "default",
			UID:       types.UID("uid-" + bdsID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       bdsID,
				core.LabelServiceName: bdsID,
			},
			Annotations: map[string]string{
				resourcemeta.AnnotRegion: resourcemeta.DefaultRegion,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeBuildSource,
			Image: "traefik/whoami:v1.10",
		},
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dbID,
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelProject:     "prj-a",
				core.LabelEnvironment: envStorageID,
			},
			Annotations: map[string]string{
				resourcemeta.AnnotRegion: resourcemeta.DefaultRegion,
			},
		},
		Spec:   appv1alpha1.DatabaseSpec{Name: "orders", Plan: "free"},
		Status: appv1alpha1.DatabaseStatus{Host: dbID + "-rw.default.svc"},
	}
	dbSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      db.CurrentConnectionSecretName(),
			Namespace: "default",
		},
		Data: map[string][]byte{
			"username": []byte("orders_user"),
			"password": []byte("orders_pass"),
			"dbname":   []byte("orders_db"),
		},
	}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	evgStore := envgroupstest.New()
	sbgStore := &memSandboxGroupStore{}
	secretStore := newMemSecretStore()
	cli := fakeClient(carrier, db, dbSecret)
	envResolver := compositeEnvResolver{
		envs: map[string]core.EnvironmentAssignment{
			envStorageID: {
				ID:          envStorageID,
				ProjectID:   "prj-a",
				WorkspaceID: "tea-a",
			},
		},
	}

	base := &core.Base{
		Client:    cli,
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:        secretStore,
		EnvGroupsStore: evgStore,
		SandboxClient:  sandbox.NewClient("http://127.0.0.1:1"),
		SandboxGroups:  sbgStore,
	})
	srv.Apps.Environments = envResolver
	srv.KeyValue.Environments = envResolver
	srv.Sandbox.Environments = envResolver
	srv.EnvGroups.Environments = envResolver
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	evg, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:    "shared-group",
		OwnerID: "tea-a",
	})
	if err != nil {
		t.Fatalf("seed env group: %v", err)
	}

	return &compositeCreateHarness{
		srv:         srv,
		grants:      grants,
		cli:         cli,
		groups:      sbgStore,
		envPubID:    envPubID,
		bdsID:       bdsID,
		evgID:       evg.ID,
		adminAppDB:  dbID,
		initialApps: 1, // build source carrier
	}
}

func (h *compositeCreateHarness) appCount(t *testing.T) int {
	t.Helper()
	var list appv1alpha1.AppList
	if err := h.cli.List(context.Background(), &list, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

func (h *compositeCreateHarness) kvCount(t *testing.T) int {
	t.Helper()
	var list appv1alpha1.KeyValueList
	if err := h.cli.List(context.Background(), &list, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

func assertKeyDeniedError(t *testing.T, label string, err error, want ...core.KeyAction) {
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

// TestCompositeCreateServiceScopedKeyGrantsAcrossSurfaces pins w34-routine/061
// (apps slice): a services:read_write-only key can create plain services across
// REST, GraphQL, and MCP, but is refused 403 api_key_permission_denied naming
// only the missing cross-area actions when supplying envVars, secretFiles,
// buildSourceId, envGroups, or environmentId (live and dryRun), and succeeds
// once granted those permissions. DeployPostgresAdminApp inherits the database's
// environment and still works without projects.move.
func TestCompositeCreateServiceScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	h := newCompositeCreateHarness(t)

	svcOnly := keyOf("key-svc-only")
	h.grants.set(svcOnly.Subject, grantOf("services:read_write"))

	t.Run("plain creates succeed with services:read_write only", func(t *testing.T) {
		st, b := restAs(t, h.srv, svcOnly, http.MethodPost, "/v1/services",
			`{"type":"web_service","name":"plain-rest","ownerId":"tea-a","image":{"ownerId":"tea-a","imagePath":"traefik/whoami:v1.10"},"serviceDetails":{"plan":"free","runtime":"image"}}`)
		if st != http.StatusCreated {
			t.Fatalf("REST plain service = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, svcOnly,
			`mutation { createService(ownerId: "tea-a", name: "plain-gql", type: "web_service", image: "traefik/whoami:v1.10", plan: "free") { id name } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL plain service errors = %v", out)
		}
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"create_web_service", map[string]any{"name": "plain-mcp-web", "plan": "free", "runtime": "image", "image": "traefik/whoami:v1.10"}},
			{"create_static_site", map[string]any{"name": "plain-mcp-static", "repo": "https://github.com/acme/site", "buildCommand": "", "publishPath": "dist"}},
			{"create_cron_job", map[string]any{"name": "plain-mcp-cron", "plan": "starter", "runtime": "image", "image": "traefik/whoami:v1.10", "schedule": "0 * * * *", "command": "echo hi"}},
		} {
			res := mcpCall(t, h.srv, svcOnly, tc.tool, tc.args)
			if res.IsError {
				t.Fatalf("MCP %s plain isError: %s", tc.tool, mcpText(res))
			}
		}
	})

	refusalCases := []struct {
		name     string
		restBody string
		gqlArgs  string
		mcpTool  string
		mcpArgs  map[string]any
		want     []string
	}{
		{
			name:     "envVars requires services.env.set",
			restBody: `{"type":"web_service","name":"deny-env","ownerId":"tea-a","image":{"ownerId":"tea-a","imagePath":"traefik/whoami:v1.10"},"envVars":[{"key":"SECRET","value":"val"}],"serviceDetails":{"plan":"free","runtime":"image"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-env", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", envVars: [{key: "SECRET", value: "val"}]`,
			mcpTool:  "create_web_service",
			mcpArgs:  map[string]any{"name": "deny-env", "plan": "free", "runtime": "image", "image": "traefik/whoami:v1.10", "envVars": []map[string]any{{"key": "SECRET", "value": "val"}}},
			want:     []string{"services.env.set"},
		},
		{
			name:     "secretFiles requires services.env.set",
			restBody: `{"type":"web_service","name":"deny-sf","ownerId":"tea-a","image":{"ownerId":"tea-a","imagePath":"traefik/whoami:v1.10"},"secretFiles":[{"name":"byp.txt","content":"val"}],"serviceDetails":{"plan":"free","runtime":"image"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-sf", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", secretFiles: [{name: "byp.txt", content: "val"}]`,
			mcpTool:  "create_web_service",
			mcpArgs:  map[string]any{"name": "deny-sf", "plan": "free", "runtime": "image", "image": "traefik/whoami:v1.10", "secretFiles": []map[string]any{{"name": "byp.txt", "content": "val"}}},
			want:     []string{"services.env.set"},
		},
		{
			name:     "buildSourceId requires buildsources.manage",
			restBody: `{"type":"web_service","name":"deny-bds","ownerId":"tea-a","serviceDetails":{"plan":"free","buildSourceId":"` + h.bdsID + `"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-bds", type: "web_service", plan: "free", buildSourceId: "` + h.bdsID + `"`,
			mcpTool:  "create_web_service",
			mcpArgs:  map[string]any{"name": "deny-bds", "plan": "free", "buildSourceId": h.bdsID},
			want:     []string{"buildsources.manage"},
		},
		{
			name:     "environmentId requires projects.move",
			restBody: `{"type":"web_service","name":"deny-evm","ownerId":"tea-a","environmentId":"` + h.envPubID + `","image":{"ownerId":"tea-a","imagePath":"traefik/whoami:v1.10"},"serviceDetails":{"plan":"free","runtime":"image"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-evm", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", environmentId: "` + h.envPubID + `"`,
			mcpTool:  "create_web_service",
			mcpArgs:  map[string]any{"name": "deny-evm", "plan": "free", "runtime": "image", "image": "traefik/whoami:v1.10", "environmentId": h.envPubID},
			want:     []string{"projects.move"},
		},
		{
			name:     "static site envVars + environmentId refused",
			restBody: `{"type":"static_site","name":"deny-static","ownerId":"tea-a","repo":"https://github.com/acme/site","environmentId":"` + h.envPubID + `","envVars":[{"key":"API","value":"1"}],"serviceDetails":{"publishPath":"dist"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-static", type: "static_site", repo: "https://github.com/acme/site", publishPath: "dist", environmentId: "` + h.envPubID + `", envVars: [{key: "API", value: "1"}]`,
			mcpTool:  "create_static_site",
			mcpArgs:  map[string]any{"name": "deny-static", "repo": "https://github.com/acme/site", "buildCommand": "", "publishPath": "dist", "environmentId": h.envPubID, "envVars": []map[string]any{{"key": "API", "value": "1"}}},
			want:     []string{"projects.move", "services.env.set"},
		},
		{
			name:     "cron job buildSourceId + envVars + environmentId refused",
			restBody: `{"type":"cron_job","name":"deny-cron","ownerId":"tea-a","environmentId":"` + h.envPubID + `","envVars":[{"key":"K","value":"1"}],"serviceDetails":{"plan":"starter","schedule":"0 * * * *","startCommand":"echo hi","buildSourceId":"` + h.bdsID + `"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-cron", type: "cron_job", plan: "starter", schedule: "0 * * * *", command: "echo hi", buildSourceId: "` + h.bdsID + `", environmentId: "` + h.envPubID + `", envVars: [{key: "K", value: "1"}]`,
			mcpTool:  "create_cron_job",
			mcpArgs:  map[string]any{"name": "deny-cron", "plan": "starter", "schedule": "0 * * * *", "command": "echo hi", "buildSourceId": h.bdsID, "environmentId": h.envPubID, "envVars": []map[string]any{{"key": "K", "value": "1"}}},
			want:     []string{"buildsources.manage", "projects.move", "services.env.set"},
		},
		{
			name:     "all three composite inputs name every missing grant",
			restBody: `{"type":"web_service","name":"deny-all","ownerId":"tea-a","environmentId":"` + h.envPubID + `","envVars":[{"key":"K","value":"v"}],"secretFiles":[{"name":"a.txt","content":"x"}],"serviceDetails":{"plan":"free","buildSourceId":"` + h.bdsID + `"}}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-all", type: "web_service", plan: "free", buildSourceId: "` + h.bdsID + `", environmentId: "` + h.envPubID + `", envVars: [{key: "K", value: "v"}], secretFiles: [{name: "a.txt", content: "x"}]`,
			mcpTool:  "create_web_service",
			mcpArgs: map[string]any{
				"name":          "deny-all",
				"plan":          "free",
				"buildSourceId": h.bdsID,
				"environmentId": h.envPubID,
				"envVars":       []map[string]any{{"key": "K", "value": "v"}},
				"secretFiles":   []map[string]any{{"name": "a.txt", "content": "x"}},
			},
			want: []string{"buildsources.manage", "projects.move", "services.env.set"},
		},
	}

	for _, tc := range refusalCases {
		t.Run("refused/"+tc.name, func(t *testing.T) {
			before := h.appCount(t)

			// Live + dryRun REST
			for _, path := range []string{"/v1/services", "/v1/services?dryRun=true"} {
				st, b := restAs(t, h.srv, svcOnly, http.MethodPost, path, tc.restBody)
				if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), tc.want) {
					t.Errorf("REST POST %s = %d %v (required=%v), want 403 %v", path, st, b, restRequiredGrants(b), tc.want)
				}
			}

			// Live + dryRun GraphQL
			for _, suffix := range []string{"", ", dryRun: true"} {
				out := graphqlDo(t, h.srv, svcOnly, `mutation { createService(`+tc.gqlArgs+suffix+`) { id } }`)
				if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.want) {
					t.Errorf("GQL createService(%s) = %v (required=%v), want %s %v", suffix, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, tc.want)
				}
			}

			// Live + dryRun MCP
			for _, dry := range []bool{false, true} {
				args := make(map[string]any, len(tc.mcpArgs)+1)
				for k, v := range tc.mcpArgs {
					args[k] = v
				}
				if dry {
					args["dryRun"] = true
				}
				res := mcpCall(t, h.srv, svcOnly, tc.mcpTool, args)
				if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
					t.Errorf("MCP %s (dryRun=%v) = isError=%v %q, want %s", tc.mcpTool, dry, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
				}
			}

			if after := h.appCount(t); after != before {
				t.Fatalf("app count grew %d -> %d despite refusal", before, after)
			}
		})
	}

	t.Run("refused/GraphQL envGroups requires envgroups.manage and envgroups.values.view", func(t *testing.T) {
		before := h.appCount(t)
		want := []string{"envgroups.manage", "envgroups.values.view"}
		for _, suffix := range []string{"", ", dryRun: true"} {
			out := graphqlDo(t, h.srv, svcOnly,
				`mutation { createService(ownerId: "tea-a", name: "deny-evg", type: "web_service", image: "traefik/whoami:v1.10", plan: "free", envGroups: ["`+h.evgID+`"]`+suffix+`) { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
				t.Errorf("GQL createService(envGroups%s) = %v (required=%v), want %s %v",
					suffix, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, want)
			}
		}
		if after := h.appCount(t); after != before {
			t.Fatalf("app count grew %d -> %d despite refusal", before, after)
		}
	})

	t.Run("composite creates succeed when granted matching permissions", func(t *testing.T) {
		fullKey := keyOf("key-svc-full")
		h.grants.set(fullKey.Subject, grantOf(
			"services:read_write",
			"services_env:write",
			"build_sources:read_write",
			"env_groups:read_write",
			"env_group_values:read",
			"projects:read_write",
		))

		st, b := restAs(t, h.srv, fullKey, http.MethodPost, "/v1/services",
			`{"type":"web_service","name":"ok-svc-rest","ownerId":"tea-a","environmentId":"`+h.envPubID+`","envVars":[{"key":"K","value":"v"}],"secretFiles":[{"name":"a.txt","content":"x"}],"serviceDetails":{"plan":"free","buildSourceId":"`+h.bdsID+`"}}`)
		if st != http.StatusCreated {
			t.Fatalf("REST fullKey = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, fullKey,
			`mutation { createService(ownerId: "tea-a", name: "ok-svc-gql", type: "web_service", plan: "free", buildSourceId: "`+h.bdsID+`", environmentId: "`+h.envPubID+`", envVars: [{key: "K", value: "v"}], secretFiles: [{name: "a.txt", content: "x"}], envGroups: ["`+h.evgID+`"]) { id environmentId buildSourceId } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL fullKey errors = %v", out)
		}
		res := mcpCall(t, h.srv, fullKey, "create_web_service", map[string]any{
			"name":          "ok-svc-mcp",
			"plan":          "free",
			"buildSourceId": h.bdsID,
			"environmentId": h.envPubID,
			"envVars":       []map[string]any{{"key": "K", "value": "v"}},
			"secretFiles":   []map[string]any{{"name": "a.txt", "content": "x"}},
		})
		if res.IsError {
			t.Fatalf("MCP fullKey isError: %s", mcpText(res))
		}
	})

	t.Run("deployPostgresAdminApp inherits database environment without projects.move", func(t *testing.T) {
		adminAppKey := keyOf("key-admin-app")
		h.grants.set(adminAppKey.Subject, grantOf("services:read_write", "services_env:write", "postgres_credentials:read"))
		out := graphqlDo(t, h.srv, adminAppKey,
			`mutation { deployPostgresAdminApp(databaseId: "`+h.adminAppDB+`", app: "pghero", username: "hero", password: "hero-password") { id environmentId } }`)
		if out["errors"] != nil {
			t.Fatalf("deployPostgresAdminApp with declared grants (no projects.move) failed: %v", out)
		}
	})

	t.Run("direct service create fails closed on missing primary grant and grant-store outage", func(t *testing.T) {
		readOnly := keyOf("key-svc-ro")
		h.grants.set(readOnly.Subject, grantOf("services:read"))
		_, err := h.srv.Apps.Create(core.WithIdentity(context.Background(), readOnly), apps.CreateRequest{
			OwnerID: "tea-a", Name: "direct-deny", Image: "traefik/whoami:v1.10", Plan: "free",
		})
		assertKeyDeniedError(t, "direct Create with services:read", err, core.KeyServicesManage)

		h.grants.err = errors.New("grant store down")
		defer func() { h.grants.err = nil }()
		_, err = h.srv.Apps.Create(core.WithIdentity(context.Background(), svcOnly), apps.CreateRequest{
			OwnerID: "tea-a", Name: "direct-outage", Image: "traefik/whoami:v1.10", Plan: "free",
		})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("direct Create during grant-store outage = %v, want ErrAuthzUnavailable", err)
		}
	})
}

// TestCompositeCreateSandboxGroupScopedKeyGrantsAcrossSurfaces pins
// w34-routine/061 (sandbox slice): a sandboxes:read_write-only key can create
// an ungrouped sandbox group across REST, GraphQL, and MCP, is refused 403
// api_key_permission_denied requiring projects.move when supplying
// environmentId, and succeeds once granted projects:read_write.
func TestCompositeCreateSandboxGroupScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	h := newCompositeCreateHarness(t)

	sbgOnly := keyOf("key-sbg-only")
	h.grants.set(sbgOnly.Subject, grantOf("sandboxes:read_write"))
	sbgProj := keyOf("key-sbg-proj")
	h.grants.set(sbgProj.Subject, grantOf("sandboxes:read_write", "projects:read_write"))

	t.Run("plain creates succeed with sandboxes:read_write only", func(t *testing.T) {
		st, b := restAs(t, h.srv, sbgOnly, http.MethodPost, "/v1/sandbox-groups", `{"ownerId":"tea-a","name":"plain-sbg-rest"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST plain sandbox group = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, sbgOnly, `mutation { createSandboxGroup(ownerId: "tea-a", name: "plain-sbg-gql") { id name } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL plain sandbox group errors = %v", out)
		}
		res := mcpCall(t, h.srv, sbgOnly, "create_sandbox_group", map[string]any{"name": "plain-sbg-mcp"})
		if res.IsError {
			t.Fatalf("MCP plain sandbox group isError: %s", mcpText(res))
		}
	})

	t.Run("environmentId refused without projects.move", func(t *testing.T) {
		before := h.groups.count()
		want := []string{"projects.move"}

		st, b := restAs(t, h.srv, sbgOnly, http.MethodPost, "/v1/sandbox-groups",
			`{"ownerId":"tea-a","name":"deny-sbg-rest","environmentId":"`+h.envPubID+`"}`)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
			t.Errorf("REST POST /v1/sandbox-groups = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), want)
		}
		out := graphqlDo(t, h.srv, sbgOnly,
			`mutation { createSandboxGroup(ownerId: "tea-a", name: "deny-sbg-gql", environmentId: "`+h.envPubID+`") { id } }`)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
			t.Errorf("GQL createSandboxGroup = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, want)
		}
		res := mcpCall(t, h.srv, sbgOnly, "create_sandbox_group", map[string]any{"name": "deny-sbg-mcp", "environmentId": h.envPubID})
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("MCP create_sandbox_group = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
		}
		if after := h.groups.count(); after != before {
			t.Fatalf("sandbox group count grew %d -> %d despite refusal", before, after)
		}
	})

	t.Run("environmentId succeeds with projects:read_write", func(t *testing.T) {
		st, b := restAs(t, h.srv, sbgProj, http.MethodPost, "/v1/sandbox-groups",
			`{"ownerId":"tea-a","name":"ok-sbg-rest","environmentId":"`+h.envPubID+`"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST sbgProj = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, sbgProj,
			`mutation { createSandboxGroup(ownerId: "tea-a", name: "ok-sbg-gql", environmentId: "`+h.envPubID+`") { id environmentId } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL sbgProj errors = %v", out)
		}
		res := mcpCall(t, h.srv, sbgProj, "create_sandbox_group", map[string]any{"name": "ok-sbg-mcp", "environmentId": h.envPubID})
		if res.IsError {
			t.Fatalf("MCP sbgProj isError: %s", mcpText(res))
		}
	})

	t.Run("direct CreateGroup fails closed on missing primary grant and grant-store outage", func(t *testing.T) {
		readOnly := keyOf("key-sbg-ro")
		h.grants.set(readOnly.Subject, grantOf("sandboxes:read"))
		_, err := h.srv.Sandbox.CreateGroup(core.WithIdentity(context.Background(), readOnly), sandbox.CreateGroupRequest{
			OwnerID: "tea-a", Name: "direct-deny",
		})
		assertKeyDeniedError(t, "direct CreateGroup with sandboxes:read", err, core.KeySandboxesGroups)

		h.grants.err = errors.New("grant store down")
		defer func() { h.grants.err = nil }()
		_, err = h.srv.Sandbox.CreateGroup(core.WithIdentity(context.Background(), sbgOnly), sandbox.CreateGroupRequest{
			OwnerID: "tea-a", Name: "direct-outage",
		})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("direct CreateGroup during grant-store outage = %v, want ErrAuthzUnavailable", err)
		}
	})
}

// TestCompositeCreateKeyValueScopedKeyGrantsAcrossSurfaces pins w34-routine/061
// (keyvalue slice): a key_value:read_write-only key can create an ungrouped
// Key Value store across REST (/v1/key-value and /v1/redis), GraphQL, and MCP,
// is refused 403 api_key_permission_denied requiring projects.move when
// supplying environmentId (live and dryRun), and succeeds once granted
// projects:read_write.
func TestCompositeCreateKeyValueScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	h := newCompositeCreateHarness(t)

	kvOnly := keyOf("key-kv-only")
	h.grants.set(kvOnly.Subject, grantOf("key_value:read_write"))
	kvProj := keyOf("key-kv-proj")
	h.grants.set(kvProj.Subject, grantOf("key_value:read_write", "projects:read_write"))

	t.Run("plain creates succeed with key_value:read_write only", func(t *testing.T) {
		st, b := restAs(t, h.srv, kvOnly, http.MethodPost, "/v1/key-value", `{"ownerId":"tea-a","name":"plain-kv-rest","plan":"starter"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST POST /v1/key-value = %d %v, want 201", st, b)
		}
		st, b = restAs(t, h.srv, kvOnly, http.MethodPost, "/v1/redis", `{"ownerId":"tea-a","name":"plain-redis-rest","plan":"starter"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST POST /v1/redis = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, kvOnly, `mutation { createKeyValue(ownerId: "tea-a", name: "plain-kv-gql", plan: "starter") { id name } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL plain key value errors = %v", out)
		}
		res := mcpCall(t, h.srv, kvOnly, "create_key_value", map[string]any{"name": "plain-kv-mcp", "plan": "starter"})
		if res.IsError {
			t.Fatalf("MCP plain key value isError: %s", mcpText(res))
		}
	})

	t.Run("environmentId refused without projects.move", func(t *testing.T) {
		before := h.kvCount(t)
		want := []string{"projects.move"}
		restBody := `{"ownerId":"tea-a","name":"deny-kv-rest","plan":"starter","environmentId":"` + h.envPubID + `"}`

		for _, path := range []string{"/v1/key-value", "/v1/key-value?dryRun=true", "/v1/redis", "/v1/redis?dryRun=true"} {
			st, b := restAs(t, h.srv, kvOnly, http.MethodPost, path, restBody)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
				t.Errorf("REST POST %s = %d %v (required=%v), want 403 %v", path, st, b, restRequiredGrants(b), want)
			}
		}
		for _, suffix := range []string{"", ", dryRun: true"} {
			out := graphqlDo(t, h.srv, kvOnly,
				`mutation { createKeyValue(ownerId: "tea-a", name: "deny-kv-gql", plan: "starter", environmentId: "`+h.envPubID+`"`+suffix+`) { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
				t.Errorf("GQL createKeyValue(%s) = %v (required=%v), want %s %v", suffix, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, want)
			}
		}
		for _, dry := range []bool{false, true} {
			args := map[string]any{"name": "deny-kv-mcp", "plan": "starter", "environmentId": h.envPubID}
			if dry {
				args["dryRun"] = true
			}
			res := mcpCall(t, h.srv, kvOnly, "create_key_value", args)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP create_key_value (dryRun=%v) = isError=%v %q, want %s", dry, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
		}
		if after := h.kvCount(t); after != before {
			t.Fatalf("key value count grew %d -> %d despite refusal", before, after)
		}
	})

	t.Run("environmentId succeeds with projects:read_write", func(t *testing.T) {
		st, b := restAs(t, h.srv, kvProj, http.MethodPost, "/v1/key-value",
			`{"ownerId":"tea-a","name":"ok-kv-rest","plan":"starter","environmentId":"`+h.envPubID+`"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST /v1/key-value kvProj = %d %v, want 201", st, b)
		}
		st, b = restAs(t, h.srv, kvProj, http.MethodPost, "/v1/redis",
			`{"ownerId":"tea-a","name":"ok-redis-rest","plan":"starter","environmentId":"`+h.envPubID+`"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST /v1/redis kvProj = %d %v, want 201", st, b)
		}
		out := graphqlDo(t, h.srv, kvProj,
			`mutation { createKeyValue(ownerId: "tea-a", name: "ok-kv-gql", plan: "starter", environmentId: "`+h.envPubID+`") { id environmentId } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL kvProj errors = %v", out)
		}
		res := mcpCall(t, h.srv, kvProj, "create_key_value", map[string]any{
			"name": "ok-kv-mcp", "plan": "starter", "environmentId": h.envPubID,
		})
		if res.IsError {
			t.Fatalf("MCP kvProj isError: %s", mcpText(res))
		}
	})

	t.Run("direct CreateKeyValue fails closed on missing primary grant and grant-store outage", func(t *testing.T) {
		readOnly := keyOf("key-kv-ro")
		h.grants.set(readOnly.Subject, grantOf("key_value:read"))
		_, err := h.srv.KeyValue.CreateKeyValue(core.WithIdentity(context.Background(), readOnly), keyvalue.CreateKeyValueRequest{
			OwnerID: "tea-a", Name: "direct-deny", Plan: "starter",
		})
		assertKeyDeniedError(t, "direct CreateKeyValue with key_value:read", err, core.KeyKeyValueManage)

		h.grants.err = errors.New("grant store down")
		defer func() { h.grants.err = nil }()
		_, err = h.srv.KeyValue.CreateKeyValue(core.WithIdentity(context.Background(), kvOnly), keyvalue.CreateKeyValueRequest{
			OwnerID: "tea-a", Name: "direct-outage", Plan: "starter",
		})
		if !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("direct CreateKeyValue during grant-store outage = %v, want ErrAuthzUnavailable", err)
		}
	})
}
