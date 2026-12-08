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
	"net/http"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type envGroupScopeHarness struct {
	srv      *Server
	grants   *grantStore
	groups   *envgroupstest.Groups
	cli      client.Client
	srvID    string
	envPubID string
	srcID    string
}

func newEnvGroupScopeHarness(t *testing.T) *envGroupScopeHarness {
	t.Helper()
	srvID := ids.New(ids.Service)
	envPubID := ids.New(ids.Environment)
	envStorageID := ids.EnvironmentStorageID(envPubID)

	web := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      srvID,
			Namespace: "default",
			UID:       types.UID("uid-" + srvID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       srvID,
				core.LabelServiceName: "web",
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:       appv1alpha1.TypeWebService,
			Repo:       "https://github.com/acme/web",
			AutoDeploy: false,
		},
	}

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	groups := envgroupstest.New()
	kv := newMemSecretStore()
	cli := fakeClient(web)
	base := &core.Base{
		Client:    cli,
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:        kv,
		EnvGroupsStore: groups,
	})
	srv.EnvGroups.Environments = nil
	srv.EnvGroups.EnvironmentWorkspace = func(_ context.Context, envID string) (string, error) {
		if envID == envStorageID {
			return "tea-a", nil
		}
		return "", core.ErrNotFound
	}
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	// Seed one source env group with a variable and a secret file for clone tests.
	seedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	src, err := srv.EnvGroups.CreateEnvGroup(seedCtx, envgroups.CreateEnvGroupRequest{
		Name:        "source-secrets",
		OwnerID:     "tea-a",
		EnvVars:     []envgroups.CreateEnvVarInput{{Key: "SECRET_KEY", Value: "secret_val", ValueSet: true}},
		SecretFiles: []envgroups.SecretFileView{{Name: "cred.txt", Content: "cred_body", ContentSet: true}},
	})
	if err != nil {
		t.Fatalf("seed source env group: %v", err)
	}

	return &envGroupScopeHarness{
		srv:      srv,
		grants:   grants,
		groups:   groups,
		cli:      cli,
		srvID:    srvID,
		envPubID: envPubID,
		srcID:    src.ID,
	}
}

func (h *envGroupScopeHarness) groupCount(t *testing.T) int {
	t.Helper()
	list, err := h.groups.ListEnvGroups(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func (h *envGroupScopeHarness) assertServiceUnlinked(t *testing.T) {
	t.Helper()
	var app appv1alpha1.App
	if err := h.cli.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: h.srvID}, &app); err != nil {
		t.Fatal(err)
	}
	if len(app.Spec.EnvFromSecrets) != 0 || len(app.Spec.FilesFromSecrets) != 0 || len(app.Annotations) != 0 {
		t.Fatalf("service %s was mutated despite key-grant refusal: envFrom=%v filesFrom=%v annotations=%v",
			h.srvID, app.Spec.EnvFromSecrets, app.Spec.FilesFromSecrets, app.Annotations)
	}
}

// TestCreateEnvGroupScopedKeyGrantsAcrossSurfaces pins w34-routine/056: an
// env_groups:read_write-only key can still create an empty env group across
// REST, GraphQL, and MCP, but is refused 403 api_key_permission_denied naming
// only the missing actions when supplying envVars, secretFiles, serviceIds, or
// environmentId, and succeeds once granted the matching permissions.
func TestCreateEnvGroupScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	h := newEnvGroupScopeHarness(t)

	evgOnly := keyOf("key-evg-only")
	h.grants.set(evgOnly.Subject, grantOf("env_groups:read_write"))

	t.Run("empty create succeeds with env_groups:read_write only", func(t *testing.T) {
		st, body := restAs(t, h.srv, evgOnly, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"empty-rest"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST empty create = %d %v, want 201", st, body)
		}
		out := graphqlDo(t, h.srv, evgOnly, `mutation { createEnvGroup(ownerId: "tea-a", name: "empty-gql") { id name } }`)
		if out["errors"] != nil {
			t.Fatalf("GQL empty create errors = %v", out)
		}
		res := mcpCall(t, h.srv, evgOnly, "create_env_group", map[string]any{"name": "empty-mcp"})
		if res.IsError {
			t.Fatalf("MCP empty create isError: %s", mcpText(res))
		}
	})

	refusalCases := []struct {
		name     string
		restBody string
		gqlArgs  string
		mcpArgs  map[string]any
		want     []string
	}{
		{
			name:     "envVars requires envgroups.values.set",
			restBody: `{"ownerId":"tea-a","name":"deny-env","envVars":[{"key":"K","value":"v"}]}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-env", envVars: [{key: "K", value: "v"}]`,
			mcpArgs:  map[string]any{"name": "deny-env", "envVars": []map[string]any{{"key": "K", "value": "v"}}},
			want:     []string{"envgroups.values.set"},
		},
		{
			name:     "secretFiles requires envgroups.values.set",
			restBody: `{"ownerId":"tea-a","name":"deny-sf","secretFiles":[{"name":"a.txt","content":"x"}]}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-sf", secretFiles: [{name: "a.txt", content: "x"}]`,
			mcpArgs:  map[string]any{"name": "deny-sf", "secretFiles": []map[string]any{{"name": "a.txt", "content": "x"}}},
			want:     []string{"envgroups.values.set"},
		},
		{
			name:     "serviceIds requires services.manage",
			restBody: `{"ownerId":"tea-a","name":"deny-svc","serviceIds":["` + h.srvID + `"]}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-svc", serviceIds: ["` + h.srvID + `"]`,
			mcpArgs:  map[string]any{"name": "deny-svc", "serviceIds": []string{h.srvID}},
			want:     []string{"services.manage"},
		},
		{
			name:     "environmentId requires projects.move",
			restBody: `{"ownerId":"tea-a","name":"deny-evm","environmentId":"` + h.envPubID + `"}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-evm", environmentId: "` + h.envPubID + `"`,
			mcpArgs:  map[string]any{"name": "deny-evm", "environmentId": h.envPubID},
			want:     []string{"projects.move"},
		},
		{
			name:     "all composite inputs name every missing grant",
			restBody: `{"ownerId":"tea-a","name":"deny-all","envVars":[{"key":"K","value":"v"}],"secretFiles":[{"name":"a.txt","content":"x"}],"serviceIds":["` + h.srvID + `"],"environmentId":"` + h.envPubID + `"}`,
			gqlArgs:  `ownerId: "tea-a", name: "deny-all", envVars: [{key: "K", value: "v"}], secretFiles: [{name: "a.txt", content: "x"}], serviceIds: ["` + h.srvID + `"], environmentId: "` + h.envPubID + `"`,
			mcpArgs: map[string]any{
				"name":          "deny-all",
				"envVars":       []map[string]any{{"key": "K", "value": "v"}},
				"secretFiles":   []map[string]any{{"name": "a.txt", "content": "x"}},
				"serviceIds":    []string{h.srvID},
				"environmentId": h.envPubID,
			},
			want: []string{"envgroups.values.set", "projects.move", "services.manage"},
		},
	}

	for _, tc := range refusalCases {
		t.Run("refused/"+tc.name, func(t *testing.T) {
			before := h.groupCount(t)

			st, b := restAs(t, h.srv, evgOnly, http.MethodPost, "/v1/env-groups", tc.restBody)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), tc.want) {
				t.Errorf("REST POST /v1/env-groups = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), tc.want)
			}
			out := graphqlDo(t, h.srv, evgOnly, `mutation { createEnvGroup(`+tc.gqlArgs+`) { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.want) {
				t.Errorf("GQL createEnvGroup = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, tc.want)
			}
			res := mcpCall(t, h.srv, evgOnly, "create_env_group", tc.mcpArgs)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP create_env_group = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}

			if after := h.groupCount(t); after != before {
				t.Fatalf("group count grew %d -> %d despite refusal", before, after)
			}
			h.assertServiceUnlinked(t)
		})
	}

	t.Run("composite creates succeed when granted the matching permissions", func(t *testing.T) {
		valKey := keyOf("key-evg-valwrite")
		h.grants.set(valKey.Subject, grantOf("env_groups:read_write", "env_group_values:write"))
		svcKey := keyOf("key-evg-svc")
		h.grants.set(svcKey.Subject, grantOf("env_groups:read_write", "services:read_write"))
		projKey := keyOf("key-evg-proj")
		h.grants.set(projKey.Subject, grantOf("env_groups:read_write", "projects:read_write"))
		fullKey := keyOf("key-evg-full")
		h.grants.set(fullKey.Subject, grantOf("env_groups:read_write", "env_group_values:write", "services:read_write", "projects:read_write"))

		// envVars + secretFiles with env_group_values:write
		if st, b := restAs(t, h.srv, valKey, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"ok-val-rest","envVars":[{"key":"K","value":"v"}],"secretFiles":[{"name":"a.txt","content":"x"}]}`); st != http.StatusCreated {
			t.Fatalf("REST valKey = %d %v, want 201", st, b)
		}
		if out := graphqlDo(t, h.srv, valKey, `mutation { createEnvGroup(ownerId: "tea-a", name: "ok-val-gql", envVars: [{key: "K", value: "v"}], secretFiles: [{name: "a.txt", content: "x"}]) { id } }`); out["errors"] != nil {
			t.Fatalf("GQL valKey errors = %v", out)
		}
		if res := mcpCall(t, h.srv, valKey, "create_env_group", map[string]any{"name": "ok-val-mcp", "envVars": []map[string]any{{"key": "K", "value": "v"}}}); res.IsError {
			t.Fatalf("MCP valKey isError: %s", mcpText(res))
		}

		// environmentId with projects:read_write
		if st, b := restAs(t, h.srv, projKey, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"ok-evm-rest","environmentId":"`+h.envPubID+`"}`); st != http.StatusCreated {
			t.Fatalf("REST projKey = %d %v, want 201", st, b)
		}
		if out := graphqlDo(t, h.srv, projKey, `mutation { createEnvGroup(ownerId: "tea-a", name: "ok-evm-gql", environmentId: "`+h.envPubID+`") { id environmentId } }`); out["errors"] != nil {
			t.Fatalf("GQL projKey errors = %v", out)
		}
		if res := mcpCall(t, h.srv, projKey, "create_env_group", map[string]any{"name": "ok-evm-mcp", "environmentId": h.envPubID}); res.IsError {
			t.Fatalf("MCP projKey isError: %s", mcpText(res))
		}

		// serviceIds with services:read_write
		if st, b := restAs(t, h.srv, svcKey, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"ok-svc-rest","serviceIds":["`+h.srvID+`"]}`); st != http.StatusCreated {
			t.Fatalf("REST svcKey = %d %v, want 201", st, b)
		}
		if out := graphqlDo(t, h.srv, svcKey, `mutation { createEnvGroup(ownerId: "tea-a", name: "ok-svc-gql", serviceIds: ["`+h.srvID+`"]) { id serviceLinks } }`); out["errors"] != nil {
			t.Fatalf("GQL svcKey errors = %v", out)
		}
		if res := mcpCall(t, h.srv, svcKey, "create_env_group", map[string]any{"name": "ok-svc-mcp", "serviceIds": []string{h.srvID}}); res.IsError {
			t.Fatalf("MCP svcKey isError: %s", mcpText(res))
		}

		// All four combined (workspace-scoped group linking workspace-scoped service with values, plus environment-scoped group with values)
		if st, b := restAs(t, h.srv, fullKey, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"ok-full-rest","envVars":[{"key":"K","value":"v"}],"secretFiles":[{"name":"a.txt","content":"x"}],"environmentId":"`+h.envPubID+`"}`); st != http.StatusCreated {
			t.Fatalf("REST fullKey = %d %v, want 201", st, b)
		}
		if out := graphqlDo(t, h.srv, fullKey, `mutation { createEnvGroup(ownerId: "tea-a", name: "ok-full-gql", envVars: [{key: "K", value: "v"}], secretFiles: [{name: "a.txt", content: "x"}], serviceIds: ["`+h.srvID+`"]) { id } }`); out["errors"] != nil {
			t.Fatalf("GQL fullKey errors = %v", out)
		}
		if res := mcpCall(t, h.srv, fullKey, "create_env_group", map[string]any{"name": "ok-full-mcp", "envVars": []map[string]any{{"key": "K", "value": "v"}}, "serviceIds": []string{h.srvID}}); res.IsError {
			t.Fatalf("MCP fullKey isError: %s", mcpText(res))
		}
	})
}

// TestCloneEnvGroupScopedKeyGrantsAcrossSurfaces pins w34-routine/056:
// clone_env_group / POST /v1/env-groups/{id}/clone / Mutation.cloneEnvGroup
// statically require {envgroups.manage, envgroups.values.view,
// envgroups.values.set}, and additionally require projects.move when
// environmentId is set.
func TestCloneEnvGroupScopedKeyGrantsAcrossSurfaces(t *testing.T) {
	wantStatic := []core.KeyAction{core.KeyEnvGroupsManage, core.KeyEnvGroupsValues, core.KeyEnvGroupsValuesSet}
	for _, op := range []string{
		"REST POST /v1/env-groups/{id}/clone",
		"GQL Mutation.cloneEnvGroup",
		"MCP clone_env_group",
	} {
		if got := keyPermissionOps[op]; !equalKeyActions(got, wantStatic) {
			t.Errorf("%s: keyPermissionOps = %v, want %v", op, got, wantStatic)
		}
	}

	h := newEnvGroupScopeHarness(t)

	evgOnly := keyOf("key-clone-evg-only")
	h.grants.set(evgOnly.Subject, grantOf("env_groups:read_write"))
	evgReadVal := keyOf("key-clone-evg-readval")
	h.grants.set(evgReadVal.Subject, grantOf("env_groups:read_write", "env_group_values:read"))
	evgWriteVal := keyOf("key-clone-evg-writeval")
	h.grants.set(evgWriteVal.Subject, grantOf("env_groups:read_write", "env_group_values:write"))
	evgRWVal := keyOf("key-clone-evg-rwval")
	h.grants.set(evgRWVal.Subject, grantOf("env_groups:read_write", "env_group_values:read_write"))
	evgRWValProj := keyOf("key-clone-evg-rwval-proj")
	h.grants.set(evgRWValProj.Subject, grantOf("env_groups:read_write", "env_group_values:read_write", "projects:read_write"))
	allKey := keyOf("key-clone-all")
	h.grants.set(allKey.Subject, core.AllKeyGrant())

	wantStaticStrings := []string{"envgroups.manage", "envgroups.values.set", "envgroups.values.view"}

	for _, tc := range []struct {
		name string
		key  core.Identity
	}{
		{"env_groups:read_write only", evgOnly},
		{"missing envgroups.values.set", evgReadVal},
		{"missing envgroups.values.view", evgWriteVal},
	} {
		t.Run("static-refused/"+tc.name, func(t *testing.T) {
			before := h.groupCount(t)

			st, b := restAs(t, h.srv, tc.key, http.MethodPost, "/v1/env-groups/"+h.srcID+"/clone", `{"name":"denied-rest"}`)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantStaticStrings) {
				t.Errorf("REST clone = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), wantStaticStrings)
			}
			out := graphqlDo(t, h.srv, tc.key, `mutation { cloneEnvGroup(id: "`+h.srcID+`", name: "denied-gql") { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantStaticStrings) {
				t.Errorf("GQL cloneEnvGroup = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantStaticStrings)
			}
			res := mcpCall(t, h.srv, tc.key, "clone_env_group", map[string]any{"id": h.srcID, "name": "denied-mcp"})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP clone_env_group = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}

			if after := h.groupCount(t); after != before {
				t.Fatalf("group count grew %d -> %d despite clone refusal", before, after)
			}
		})
	}

	t.Run("clone without environmentId succeeds with env_groups+env_group_values read_write", func(t *testing.T) {
		st, b := restAs(t, h.srv, evgRWVal, http.MethodPost, "/v1/env-groups/"+h.srcID+"/clone", `{"name":"clone-rest"}`)
		if st != http.StatusCreated {
			t.Fatalf("REST clone = %d %v, want 201", st, b)
		}
		clonedID, _ := b["id"].(string)
		if clonedID == "" {
			t.Fatalf("REST clone response missing id: %v", b)
		}
		// Verify secrets were actually copied into the clone.
		allCtx := core.WithIdentity(context.Background(), allKey)
		v, err := h.srv.EnvGroups.GetEnvGroupVar(allCtx, clonedID, "SECRET_KEY")
		if err != nil || v.Value != "secret_val" {
			t.Fatalf("cloned SECRET_KEY = %+v, err=%v; want secret_val", v, err)
		}

		if out := graphqlDo(t, h.srv, evgRWVal, `mutation { cloneEnvGroup(id: "`+h.srcID+`", name: "clone-gql") { id } }`); out["errors"] != nil {
			t.Fatalf("GQL clone errors = %v", out)
		}
		if res := mcpCall(t, h.srv, evgRWVal, "clone_env_group", map[string]any{"id": h.srcID, "name": "clone-mcp"}); res.IsError {
			t.Fatalf("MCP clone isError: %s", mcpText(res))
		}
	})

	t.Run("clone with environmentId refuses key without projects.move before group lookup", func(t *testing.T) {
		wantMove := []string{"projects.move"}
		for _, sourceID := range []string{h.srcID, ids.New(ids.EnvGroup)} {
			before := h.groupCount(t)

			st, b := restAs(t, h.srv, evgRWVal, http.MethodPost, "/v1/env-groups/"+sourceID+"/clone", `{"name":"clone-evm-deny","environmentId":"`+h.envPubID+`"}`)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), wantMove) {
				t.Errorf("REST clone(%s, env) = %d %v (required=%v), want 403 %v", sourceID, st, b, restRequiredGrants(b), wantMove)
			}
			out := graphqlDo(t, h.srv, evgRWVal, `mutation { cloneEnvGroup(id: "`+sourceID+`", name: "clone-evm-deny", environmentId: "`+h.envPubID+`") { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), wantMove) {
				t.Errorf("GQL cloneEnvGroup(%s, env) = %v (required=%v), want %s %v", sourceID, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, wantMove)
			}
			res := mcpCall(t, h.srv, evgRWVal, "clone_env_group", map[string]any{"id": sourceID, "name": "clone-evm-deny", "environmentId": h.envPubID})
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP clone_env_group(%s, env) = isError=%v %q, want %s", sourceID, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}

			if after := h.groupCount(t); after != before {
				t.Fatalf("group count grew %d -> %d despite clone environmentId refusal", before, after)
			}
		}
	})

	t.Run("clone with environmentId succeeds when granted projects:read_write", func(t *testing.T) {
		st, b := restAs(t, h.srv, evgRWValProj, http.MethodPost, "/v1/env-groups/"+h.srcID+"/clone", `{"name":"clone-evm-rest","environmentId":"`+h.envPubID+`"}`)
		if st != http.StatusCreated || b["environmentId"] != h.envPubID {
			t.Fatalf("REST clone with env = %d %v, want 201 in %s", st, b, h.envPubID)
		}
		if out := graphqlDo(t, h.srv, evgRWValProj, `mutation { cloneEnvGroup(id: "`+h.srcID+`", name: "clone-evm-gql", environmentId: "`+h.envPubID+`") { id environmentId } }`); out["errors"] != nil {
			t.Fatalf("GQL clone with env errors = %v", out)
		}
		if res := mcpCall(t, h.srv, evgRWValProj, "clone_env_group", map[string]any{"id": h.srcID, "name": "clone-evm-mcp", "environmentId": h.envPubID}); res.IsError {
			t.Fatalf("MCP clone with env isError: %s", mcpText(res))
		}
	})

	t.Run("All key and human session remain unaffected", func(t *testing.T) {
		human := core.Identity{Subject: "alice-human", Method: core.MethodSession}
		for _, tc := range []struct {
			suffix string
			id     core.Identity
		}{
			{"all", allKey},
			{"human", human},
		} {
			if st, b := restAs(t, h.srv, tc.id, http.MethodPost, "/v1/env-groups", `{"ownerId":"tea-a","name":"create-`+tc.suffix+`","envVars":[{"key":"K","value":"v"}],"environmentId":"`+h.envPubID+`"}`); st != http.StatusCreated {
				t.Fatalf("%s create = %d %v, want 201", tc.suffix, st, b)
			}
			if st, b := restAs(t, h.srv, tc.id, http.MethodPost, "/v1/env-groups/"+h.srcID+"/clone", `{"name":"clone-`+tc.suffix+`","environmentId":"`+h.envPubID+`"}`); st != http.StatusCreated {
				t.Fatalf("%s clone = %d %v, want 201", tc.suffix, st, b)
			}
		}
	})
}
