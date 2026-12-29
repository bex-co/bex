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
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func graphqlDoVars(t *testing.T, srv *Server, id core.Identity, query string, vars map[string]any) map[string]any {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(core.WithIdentity(req.Context(), id))
	rec := httptest.NewRecorder()
	srv.graphqlHandler().ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode graphql: %v (%s)", err, rec.Body.String())
	}
	return out
}

func graphqlRequiredGrants(out map[string]any) []string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return nil
	}
	first, _ := errs[0].(map[string]any)
	ext, _ := first["extensions"].(map[string]any)
	raw, _ := ext["required"].([]any)
	outList := make([]string, 0, len(raw))
	for _, r := range raw {
		if s, ok := r.(string); ok {
			outList = append(outList, s)
		}
	}
	slices.Sort(outList)
	return outList
}

func restRequiredGrants(body map[string]any) []string {
	params, _ := body["params"].(map[string]any)
	raw, _ := params["required"].([]any)
	outList := make([]string, 0, len(raw))
	for _, r := range raw {
		if s, ok := r.(string); ok {
			outList = append(outList, s)
		}
	}
	slices.Sort(outList)
	return outList
}

func buildSourceScopeTestServer(t *testing.T) (*Server, *grantStore, string, string) {
	t.Helper()
	bdsID := ids.New(ids.BuildSource)
	srvID := ids.New(ids.Service)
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
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeBuildSource,
			Repo: "https://github.com/acme/mono",
		},
	}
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
			Type:  appv1alpha1.TypeWebService,
			Image: "nginx:1.27",
		},
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	kv := newMemSecretStore()
	deployStore := &conformMCPDeployStore{conformMutableDeployStore: newConformMutableDeployStore()}
	base := &core.Base{
		Client:    fakeClient(carrier, web),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		Secrets:     kv,
		DeployStore: deployStore,
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv, grants, bdsID, srvID
}

// TestBuildSourceEnvAndGroupScopedKeyParity pins w36/m835 t003
// (w34-routine/051): MCP and GraphQL env-var, secret-file, and env-group-link
// ops targeting bds-… require buildsources.* grants matching REST, while
// targeting srv-… keeps services.* grants.
func TestBuildSourceEnvAndGroupScopedKeyParity(t *testing.T) {
	srv, grants, bdsID, srvID := buildSourceScopeTestServer(t)

	svcEnvKey := keyOf("key-svc-env")
	grants.set(svcEnvKey.Subject, grantOf("services_env:read_write"))
	bdsEnvKey := keyOf("key-bds-env")
	grants.set(bdsEnvKey.Subject, grantOf("build_source_env:read_write"))
	svcLinkKey := keyOf("key-svc-link")
	grants.set(svcLinkKey.Subject, grantOf("env_groups:read_write", "env_group_values:read", "services:read_write"))
	bdsLinkKey := keyOf("key-bds-link")
	grants.set(bdsLinkKey.Subject, grantOf("env_groups:read_write", "env_group_values:read", "build_sources:read_write"))
	svcUnlinkKey := keyOf("key-svc-unlink")
	grants.set(svcUnlinkKey.Subject, grantOf("env_groups:read_write", "services:read_write"))
	bdsUnlinkKey := keyOf("key-bds-unlink")
	grants.set(bdsUnlinkKey.Subject, grantOf("env_groups:read_write", "build_sources:read_write"))
	bdsReadEnvKey := keyOf("key-bds-read-env")
	grants.set(bdsReadEnvKey.Subject, grantOf("build_sources:read", "build_source_env:read"))
	bdsReadSvcEnvKey := keyOf("key-bds-read-svcenv")
	grants.set(bdsReadSvcEnvKey.Subject, grantOf("build_sources:read", "services_env:read"))

	// 1. services_env:read_write succeeds on srv-… and is denied on bds-… across MCP and GraphQL.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"list_env_vars", map[string]any{"serviceId": bdsID}},
		{"get_env_var", map[string]any{"serviceId": bdsID, "key": "K"}},
		{"set_env_var", map[string]any{"serviceId": bdsID, "key": "K", "value": "1"}},
		{"update_env_vars", map[string]any{"serviceId": bdsID, "envVars": []map[string]any{{"key": "K", "value": "1"}}}},
		{"delete_env_var", map[string]any{"serviceId": bdsID, "key": "K"}},
		{"list_secret_files", map[string]any{"serviceId": bdsID}},
		{"get_secret_file", map[string]any{"serviceId": bdsID, "name": "a.txt"}},
		{"set_secret_file", map[string]any{"serviceId": bdsID, "name": "a.txt", "content": "x"}},
		{"delete_secret_file", map[string]any{"serviceId": bdsID, "name": "a.txt"}},
		{"patch_service_environment", map[string]any{"serviceId": bdsID, "saveMode": "save_only"}},
	} {
		res := mcpCall(t, srv, svcEnvKey, tc.tool, tc.args)
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("services_env key on MCP %s(bds) = isError=%v %q, want %s", tc.tool, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
		}
		resBds := mcpCall(t, srv, bdsEnvKey, tc.tool, tc.args)
		if resBds.IsError && strings.Contains(mcpText(resBds), core.KeyPermissionDeniedCode) {
			t.Errorf("build_source_env key refused on MCP %s(bds): %s", tc.tool, mcpText(resBds))
		}
	}

	// Reverse direction on MCP: build_source_env key is denied on srv-…, while services_env key passes.
	if res := mcpCall(t, srv, bdsEnvKey, "list_env_vars", map[string]any{"serviceId": srvID}); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
		t.Errorf("build_source_env key on MCP list_env_vars(srv) = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
	}
	if res := mcpCall(t, srv, svcEnvKey, "list_env_vars", map[string]any{"serviceId": srvID}); res.IsError && strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
		t.Errorf("services_env key refused on MCP list_env_vars(srv): %s", mcpText(res))
	}

	// 2. GraphQL (both literal and variable serviceId) matches MCP and REST.
	gqlEnvQueries := []struct {
		name  string
		query string
		vars  map[string]any
		want  []string
	}{
		{"envVars literal", `query { envVars(serviceId: "` + bdsID + `") { envVar { key } } }`, nil, []string{"buildsources.env.view"}},
		{"envVars variable", `query($s: String!) { envVars(serviceId: $s) { envVar { key } } }`, map[string]any{"s": bdsID}, []string{"buildsources.env.view"}},
		{"secretFiles variable", `query($s: String!) { secretFiles(serviceId: $s) { secretFile { name } } }`, map[string]any{"s": bdsID}, []string{"buildsources.env.view"}},
		{"setEnvVar variable", `mutation($s: String!) { setEnvVar(serviceId: $s, key: "K", value: "1") }`, map[string]any{"s": bdsID}, []string{"buildsources.env.set"}},
		{"patchServiceEnvironment variable", `mutation($s: String!) { patchServiceEnvironment(serviceId: $s, saveMode: "save_only") { rolledOut } }`, map[string]any{"s": bdsID}, []string{"buildsources.env.set"}},
	}
	for _, tc := range gqlEnvQueries {
		out := graphqlDoVars(t, srv, svcEnvKey, tc.query, tc.vars)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.want) {
			t.Errorf("services_env key on GQL %s = %v (required=%v), want %s %v", tc.name, out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, tc.want)
		}
		outBds := graphqlDoVars(t, srv, bdsEnvKey, tc.query, tc.vars)
		if graphqlCode(outBds) == core.KeyPermissionDeniedCode {
			t.Errorf("build_source_env key refused on GQL %s: %v", tc.name, outBds)
		}
	}
	// Reverse check on GraphQL: build_source_env key denied on srv-…
	outSrv := graphqlDoVars(t, srv, bdsEnvKey, `query($s: String!) { envVars(serviceId: $s) { envVar { key } } }`, map[string]any{"s": srvID})
	if graphqlCode(outSrv) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(outSrv), []string{"services.env.view"}) {
		t.Errorf("build_source_env key on GQL envVars(srv) = %v, want services.env.view denial", outSrv)
	}
	// Nested buildSource { envVar } requires buildsources.env.view, not services.env.view.
	nestedQuery := `query($id: String!) { buildSource(id: $id) { envVar(key: "K") { key value } } }`
	if out := graphqlDoVars(t, srv, bdsReadSvcEnvKey, nestedQuery, map[string]any{"id": bdsID}); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{"buildsources.env.view"}) {
		t.Errorf("services_env key on nested buildSource.envVar = %v, want buildsources.env.view denial", out)
	}
	if out := graphqlDoVars(t, srv, bdsReadEnvKey, nestedQuery, map[string]any{"id": bdsID}); graphqlCode(out) == core.KeyPermissionDeniedCode {
		t.Errorf("build_source_env key refused on nested buildSource.envVar: %v", out)
	}
	// Batched GraphQL query targeting both srv- and bds- requires BOTH grants.
	batchQuery := `query($s: String!, $b: String!) { svc: envVars(serviceId: $s) { envVar { key } } bds: envVars(serviceId: $b) { envVar { key } } }`
	batchVars := map[string]any{"s": srvID, "b": bdsID}
	if out := graphqlDoVars(t, srv, svcEnvKey, batchQuery, batchVars); graphqlCode(out) != core.KeyPermissionDeniedCode {
		t.Errorf("services_env-only key on batched srv+bds envVars = %v, want denial", out)
	}
	if out := graphqlDoVars(t, srv, bdsEnvKey, batchQuery, batchVars); graphqlCode(out) != core.KeyPermissionDeniedCode {
		t.Errorf("build_source_env-only key on batched srv+bds envVars = %v, want denial", out)
	}
	bothEnvKey := keyOf("key-both-env")
	grants.set(bothEnvKey.Subject, grantOf("services_env:read", "build_source_env:read"))
	if out := graphqlDoVars(t, srv, bothEnvKey, batchQuery, batchVars); graphqlCode(out) == core.KeyPermissionDeniedCode {
		t.Errorf("combined services_env+build_source_env key refused on batched srv+bds envVars: %v", out)
	}

	// 3. link_env_group / unlink_env_group on MCP and GraphQL enforce buildsources.manage on bds-… and services.manage on srv-…
	//    (and link additionally enforces envgroups.values.view per w34-routine/083).
	for _, tc := range []struct {
		tool    string
		svcKey  core.Identity
		bdsKey  core.Identity
		wantBDS []string
		wantSvc []string
	}{
		{"link_env_group", svcLinkKey, bdsLinkKey, []string{"buildsources.manage", "envgroups.manage", "envgroups.values.view"}, []string{"envgroups.manage", "envgroups.values.view", "services.manage"}},
		{"unlink_env_group", svcUnlinkKey, bdsUnlinkKey, []string{"buildsources.manage", "envgroups.manage"}, []string{"envgroups.manage", "services.manage"}},
	} {
		if res := mcpCall(t, srv, tc.svcKey, tc.tool, map[string]any{"id": "evg-1", "serviceId": bdsID}); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("svcKey on MCP %s(bds) = isError=%v %q, want denial", tc.tool, res.IsError, mcpText(res))
		}
		if res := mcpCall(t, srv, tc.bdsKey, tc.tool, map[string]any{"id": "evg-1", "serviceId": bdsID}); res.IsError && strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("bdsKey refused on MCP %s(bds): %s", tc.tool, mcpText(res))
		}
		if res := mcpCall(t, srv, tc.bdsKey, tc.tool, map[string]any{"id": "evg-1", "serviceId": srvID}); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("bdsKey on MCP %s(srv) = isError=%v %q, want denial", tc.tool, res.IsError, mcpText(res))
		}
	}
	for _, tc := range []struct {
		field   string
		svcKey  core.Identity
		bdsKey  core.Identity
		wantBDS []string
		wantSvc []string
	}{
		{"linkEnvGroup", svcLinkKey, bdsLinkKey, []string{"buildsources.manage", "envgroups.manage", "envgroups.values.view"}, []string{"envgroups.manage", "envgroups.values.view", "services.manage"}},
		{"unlinkEnvGroup", svcUnlinkKey, bdsUnlinkKey, []string{"buildsources.manage", "envgroups.manage"}, []string{"envgroups.manage", "services.manage"}},
	} {
		q := `mutation($s: String!) { ` + tc.field + `(id: "evg-1", serviceId: $s) { buildId } }`
		if out := graphqlDoVars(t, srv, tc.svcKey, q, map[string]any{"s": bdsID}); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.wantBDS) {
			t.Errorf("svcKey on GQL %s(bds) = %v, want %v denial", tc.field, out, tc.wantBDS)
		}
		if out := graphqlDoVars(t, srv, tc.bdsKey, q, map[string]any{"s": bdsID}); graphqlCode(out) == core.KeyPermissionDeniedCode {
			t.Errorf("bdsKey refused on GQL %s(bds): %v", tc.field, out)
		}
		if out := graphqlDoVars(t, srv, tc.bdsKey, q, map[string]any{"s": srvID}); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.wantSvc) {
			t.Errorf("bdsKey on GQL %s(srv) = %v, want %v denial", tc.field, out, tc.wantSvc)
		}
	}
}

// TestBuildSourceSecretsInAChangesAnswer: a scoped key that may change a build
// source and view its environment reads a value in the answer to the change, as
// it does in a query. A key that may not view it is refused before the change.
func TestBuildSourceSecretsInAChangesAnswer(t *testing.T) {
	srv, grants, bdsID, srvID := buildSourceScopeTestServer(t)
	for path, body := range map[string]string{
		"/env-vars/K":         `{"value":"held-value"}`,
		"/secret-files/a.txt": `{"content":"held-value"}`,
	} {
		if status, got := restAs(t, srv, sessionOf("member"), http.MethodPut, "/v1/build-sources/"+bdsID+path, body); status >= 300 {
			t.Fatalf("PUT %s = %d %v", path, status, got)
		}
	}
	holding, lacking, both := keyOf("key-build-source-env"), keyOf("key-services-env"), keyOf("key-both-env")
	grants.set(holding.Subject, grantOf("build_sources:read_write", "build_source_env:read"))
	grants.set(lacking.Subject, grantOf("build_sources:read_write", "services:read_write", "services_env:read"))
	grants.set(both.Subject, grantOf("build_sources:read_write", "build_source_env:read", "services:read_write", "services_env:read"))
	// saved is every service and build source with its name.
	saved := func() string {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := srv.Apps.Client.List(t.Context(), &apps); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, a := range apps.Items {
			out = append(out, a.Name+"="+a.Spec.DisplayName)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}

	n := 0
	for _, secret := range []string{`envVar(key: "K") { value }`, `secretFile(name: "a.txt") { content }`} {
		update := `updateBuildSource(id: "` + bdsID + `", name: "%s")`
		for name, tc := range map[string]struct {
			doc    string
			reveal bool // the target holds the secret
		}{
			"update":                 {`mutation { ` + update + ` { id ` + secret + ` } }`, true},
			"update, named fragment": {`mutation { ` + update + ` { ...S } } fragment S on BuildSource { ` + secret + ` }`, true},
			"create":                 {`mutation { createBuildSource(ownerId: "tea-a", name: "%s", git: {repoUrl: "https://github.com/acme/repo", runtime: "docker"}) { id ` + secret + ` } }`, false},
		} {
			t.Run(name+" "+secret, func(t *testing.T) {
				n++
				doc := fmt.Sprintf(tc.doc, fmt.Sprintf("name-%d", n))
				before := saved()
				out := graphqlDo(t, srv, lacking, doc)
				if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyBuildSourcesEnv)}) {
					t.Errorf("key without build_source_env: %v, want a refusal naming %s", out, core.KeyBuildSourcesEnv)
				}
				if after := saved(); out["data"] != nil || after != before {
					t.Errorf("refused document answered %v and left %q, want %q", out["data"], after, before)
				}
				out = graphqlDo(t, srv, holding, doc)
				if graphqlCode(out) == core.KeyPermissionDeniedCode || saved() == before {
					t.Errorf("key with build_source_env: %v, want the change made", out)
				}
				if held := strings.Contains(fmt.Sprint(out["data"]), "held-value"); held != tc.reveal {
					t.Errorf("key with build_source_env: %v holds the value = %v, want %v", out, held, tc.reveal)
				}
			})
		}
	}

	// A document with a secret of each kind needs both permissions.
	doc := `mutation { updateBuildSource(id: "` + bdsID + `", name: "mixed") { envVar(key: "K") { value } } suspendService(id: "` + srvID + `") { envVar(key: "K") { value } } }`
	if out := graphqlDo(t, srv, lacking, doc); !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyBuildSourcesEnv)}) {
		t.Errorf("services_env key on both kinds = %v, want a refusal naming %s", out, core.KeyBuildSourcesEnv)
	}
	if out := graphqlDo(t, srv, both, doc); graphqlCode(out) == core.KeyPermissionDeniedCode {
		t.Errorf("key with both permissions on both kinds: %v", out)
	}
}

// TestNestedSecretsAskTheirOwnersPermission walks the schema: wherever a root
// field's answer can reach a nested secret, a scoped key needs the permission of
// the type that holds it.
func TestNestedSecretsAskTheirOwnersPermission(t *testing.T) {
	srv, _, _, _ := buildSourceScopeTestServer(t)
	// The envelopes are charged by the root field's serviceId instead.
	wantByOwner := map[string][]core.KeyAction{
		"Service":              {core.KeyServicesEnv},
		"BuildSource":          {core.KeyBuildSourcesEnv},
		"EnvVarWithCursor":     nil,
		"SecretFileWithCursor": nil,
	}
	seen := map[string]bool{}
	for kind, root := range map[string]*graphql.Object{"query": srv.schema.QueryType(), "mutation": srv.schema.MutationType()} {
		for name, field := range root.Fields() {
			for path, owner := range nestedSecretPaths(field.Type) {
				seen[kind+" "+owner] = true
				want, known := wantByOwner[owner]
				if !known {
					t.Errorf("%s %s reaches %s in type %s: say here which permission reads it", kind, name, path, owner)
					continue
				}
				doc := kind + " { " + name + " { " + strings.ReplaceAll(path, ".", " { ") + " { id }" + strings.Repeat(" }", strings.Count(path, ".")+2)
				fragments, ops, ok := parseGraphQLDocument(doc)
				if !ok {
					t.Fatalf("parse %s", doc)
				}
				var got []core.KeyAction
				for _, c := range graphqlKeyGrantChecksFrom(&srv.schema, fragments, ops, "", nil) {
					if c.op == graphQLSensitiveNestedOp || c.op == graphQLBuildSourceSensitiveNestedOp {
						got = append(got, c.action.key...)
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s asks a scoped key for %v, want %v of type %s", doc, got, want, owner)
				}
			}
		}
	}
	for _, want := range []string{"query Service", "mutation Service", "query BuildSource", "mutation BuildSource", "query EnvVarWithCursor", "query SecretFileWithCursor"} {
		if !seen[want] {
			t.Errorf("the walk found no nested secret for %q", want)
		}
	}
}

// nestedSecretPaths maps a dotted path to each graphQLSensitiveNestedFields
// field of each object type reachable from t, the shortest one, to that type.
func nestedSecretPaths(t graphql.Type) map[string]string {
	type step struct {
		t    graphql.Type
		path string
	}
	out, read := map[string]string{}, map[string]bool{}
	for queue := []step{{t, ""}}; len(queue) > 0; queue = queue[1:] {
		object, ok := graphql.GetNamed(queue[0].t).(*graphql.Object)
		if !ok || read[object.Name()] {
			continue
		}
		read[object.Name()] = true
		for name, field := range object.Fields() {
			path := strings.TrimPrefix(queue[0].path+"."+name, ".")
			if _, secret := graphQLSensitiveNestedFields[name]; secret {
				out[path] = object.Name()
			}
			queue = append(queue, step{field.Type, path})
		}
	}
	return out
}

// TestKeyGrantCheckReadsAServiceIDAsItsResolverDoes: the dispatch gate asks for
// a build source's permissions exactly when core.Base.ScopeBuildSourceID would
// resolve the same argument as a build source, and for a service's otherwise.
func TestKeyGrantCheckReadsAServiceIDAsItsResolverDoes(t *testing.T) {
	bds := ids.New(ids.BuildSource)
	checked := 0
	for op, action := range actionsByOp {
		if action.buildSourceKey == nil {
			continue
		}
		checked++
		if got := newKeyGrantCheck(op, bds).action.key; !slices.Equal(got, action.buildSourceKey) {
			t.Errorf("%s on %q asks %v, want %v", op, bds, got, action.buildSourceKey)
		}
		for _, service := range []string{"", ids.New(ids.Service), "web", "bds-api", "bds-x", " " + bds, bds + " "} {
			if got := newKeyGrantCheck(op, service).action.key; !slices.Equal(got, action.key) {
				t.Errorf("%s on %q asks %v, want %v", op, service, got, action.key)
			}
		}
	}
	if checked < 20 {
		t.Fatalf("checked %d operations, want every GraphQL and MCP one that takes either target", checked)
	}
}

// TestServiceEnvironmentNeedsServicePermissionsWhateverItIsCalled: on GraphQL and
// MCP a scoped API key's build-source permissions cover build sources alone, and
// its service permissions every service, however the call names it. The refusal
// is REST's: api_key_permission_denied naming what the service's action needs.
func TestServiceEnvironmentNeedsServicePermissionsWhateverItIsCalled(t *testing.T) {
	idShaped := ids.New(ids.BuildSource)
	namespace := (&core.Base{Namespace: "default"}).AppNamespace("tea-a")
	service := func(name, displayName string) *appv1alpha1.App {
		id := ids.New(ids.Service)
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: id, Namespace: namespace, UID: types.UID("uid-" + id),
				Labels: map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: id, core.LabelServiceName: name},
			},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1.27", DisplayName: displayName},
		}
	}
	apps := []*appv1alpha1.App{service("bds-api", ""), service("payments", "bds-x"), service(idShaped, "")}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	held := newMemSecretStore()
	base := &core.Base{Client: fakeClient(apps[0], apps[1], apps[2]), Namespace: "default", Workspace: twoWorkspaceResolver{}, KeyGrants: grants}
	srv := NewServer(base, Deps{
		Secrets: held, EnvGroupsStore: envgroupstest.New(),
		DeployStore: &conformMCPDeployStore{conformMutableDeployStore: newConformMutableDeployStore()},
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seed := core.WithIdentity(t.Context(), core.Identity{Subject: "seed-human", Method: core.MethodSession})
	for _, a := range apps {
		if _, err := srv.Secrets.SetEnvVar(seed, a.Name, "HELD", secrets.EnvVarWrite{Value: "held-value"}); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Secrets.SetSecretFile(seed, a.Name, "held.pem", "held-value"); err != nil {
			t.Fatal(err)
		}
	}
	group, err := srv.EnvGroups.CreateEnvGroup(seed, envgroups.CreateEnvGroupRequest{Name: "shared", OwnerID: "tea-a"})
	if err != nil {
		t.Fatal(err)
	}

	common := []string{"env_groups:read_write", "env_group_values:read", "deploys_run:run"}
	buildSources := keyOf("key-build-sources")
	grants.set(buildSources.Subject, grantOf(append([]string{"build_sources:read_write", "build_source_env:read_write"}, common...)...))
	services := keyOf("key-services")
	grants.set(services.Subject, grantOf(append([]string{"services:read_write", "services_env:read_write"}, common...)...))

	view, set, manage := string(core.KeyServicesEnv), string(core.KeyServicesEnvSet), string(core.KeyServicesManage)
	calls := []struct {
		tool, field string
		args        map[string]any // the tool's, beside serviceId
		needs       string
	}{
		{"list_env_vars", `query($s: String!) { envVars(serviceId: $s) { envVar { key value } } }`, nil, view},
		{"get_env_var", "", map[string]any{"key": "HELD"}, view},
		{"list_secret_files", `query($s: String!) { secretFiles(serviceId: $s) { secretFile { name } } }`, nil, view},
		{"get_secret_file", "", map[string]any{"name": "held.pem"}, view},
		{"patch_service_environment", `mutation($s: String!) { patchServiceEnvironment(serviceId: $s, saveMode: "save_only", envVars: [{key: "NEW", value: "1"}]) { rolledOut } }`,
			map[string]any{"saveMode": "save_only", "envVars": []map[string]any{{"key": "NEW", "value": "1"}}}, set},
		{"set_env_var", `mutation($s: String!) { setEnvVar(serviceId: $s, key: "NEW", value: "1") }`, map[string]any{"key": "NEW", "value": "1"}, set},
		{"update_env_vars", `mutation($s: String!) { setEnvVars(serviceId: $s, envVars: [{key: "HELD", value: "1"}]) }`,
			map[string]any{"envVars": []map[string]any{{"key": "HELD", "value": "1"}}}, set},
		{"set_secret_file", `mutation($s: String!) { setSecretFile(serviceId: $s, name: "new.pem", content: "1") }`, map[string]any{"name": "new.pem", "content": "1"}, set},
		{"link_env_group", `mutation($s: String!) { linkEnvGroup(id: "` + group.ID + `", serviceId: $s, deployMode: "NO_DEPLOY") { deployId } }`,
			map[string]any{"id": group.ID, "deployMode": "NO_DEPLOY"}, manage},
		{"unlink_env_group", `mutation($s: String!) { unlinkEnvGroup(id: "` + group.ID + `", serviceId: $s, deployMode: "NO_DEPLOY") { deployId } }`,
			map[string]any{"id": group.ID, "deployMode": "NO_DEPLOY"}, manage},
		{"delete_secret_file", `mutation($s: String!) { deleteSecretFile(serviceId: $s, name: "held.pem") }`, map[string]any{"name": "held.pem"}, set},
		{"delete_env_var", `mutation($s: String!) { deleteEnvVar(serviceId: $s, key: "HELD") }`, map[string]any{"key": "HELD"}, set},
	}
	storeBefore := fmt.Sprint(held.m)
	for _, target := range []string{"bds-api", "bds-x"} {
		for _, tc := range calls {
			args := map[string]any{"serviceId": target}
			maps.Copy(args, tc.args)
			if res := mcpCall(t, srv, buildSources, tc.tool, args); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || strings.Contains(mcpText(res), "held-value") {
				t.Errorf("MCP %s(%s) with build-source permissions = isError=%v %q, want %s", tc.tool, target, res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
			if tc.field == "" {
				continue
			}
			out := graphqlDoVars(t, srv, buildSources, tc.field, map[string]any{"s": target})
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Contains(graphqlRequiredGrants(out), tc.needs) {
				t.Errorf("GraphQL %s(%s) with build-source permissions = %v, want %s naming %s", tc.tool, target, out, core.KeyPermissionDeniedCode, tc.needs)
			}
		}
	}
	// A name shaped like a build source's id reaches no service here, and a
	// service's nested key names ask the service's permission under any name.
	if res := mcpCall(t, srv, buildSources, "list_env_vars", map[string]any{"serviceId": idShaped}); !res.IsError || strings.Contains(mcpText(res), "held-value") {
		t.Errorf("MCP list_env_vars(%s) = isError=%v %q, want no service", idShaped, res.IsError, mcpText(res))
	}
	named := keyOf("key-named")
	grants.set(named.Subject, grantOf("services:read", "build_source_env:read"))
	for _, field := range []string{"envVarKeys { key }", "secretFileNames { name }"} {
		out := graphqlDoVars(t, srv, named, `query($s: String!) { service(id: $s) { `+field+` } }`, map[string]any{"s": apps[2].Name})
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{view}) {
			t.Errorf("GraphQL service { %s } = %v, want %s naming %s", field, out, core.KeyPermissionDeniedCode, view)
		}
	}
	if after := fmt.Sprint(held.m); after != storeBefore {
		t.Errorf("refused calls changed the store: %s, want %s", after, storeBefore)
	}

	for _, target := range []string{"bds-api", "bds-x"} {
		for _, tc := range calls {
			args := map[string]any{"serviceId": target}
			maps.Copy(args, tc.args)
			if res := mcpCall(t, srv, services, tc.tool, args); res.IsError {
				t.Errorf("MCP %s(%s) with service permissions: %s", tc.tool, target, mcpText(res))
			}
		}
	}
}

// TestCreateBuildSourceCompositeScopedKeyGrants pins w36/m835 t003
// (w34-routine/060): a build_sources:read_write-only key is refused 403
// api_key_permission_denied naming only the missing grants when passing
// envVars/secretFiles, envGroupIds, or serviceIds across REST, GraphQL, and
// MCP, while a plain CreateBuildSource passes the grant gate.
func TestCreateBuildSourceCompositeScopedKeyGrants(t *testing.T) {
	srv, grants, _, srvID := buildSourceScopeTestServer(t)

	bdsOnly := keyOf("key-bds-only")
	grants.set(bdsOnly.Subject, grantOf("build_sources:read_write"))

	// Plain create without composite fields passes the key-grant gate.
	status, body := restAs(t, srv, bdsOnly, http.MethodPost, "/v1/build-sources", `{"ownerId":"tea-a","name":"plain-src","image":{"imageUrl":"nginx:1.27"}}`)
	if grantRefused(status, body) {
		t.Fatalf("plain CreateBuildSource refused build_sources:read_write key: %d %v", status, body)
	}

	// Composite fields refused on REST, GraphQL, and MCP naming only the missing grants.
	cases := []struct {
		name     string
		restBody string
		gqlArgs  string
		mcpArgs  map[string]any
		want     []string
	}{
		{
			name:     "envVars requires buildsources.env.set",
			restBody: `{"ownerId":"tea-a","name":"src-env","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"envVars":[{"key":"K","value":"1"}]}`,
			gqlArgs:  `ownerId:"tea-a", name:"src-env", git:{repoUrl:"https://github.com/acme/repo", runtime:"docker"}, envVars:[{key:"K", value:"1"}]`,
			mcpArgs:  map[string]any{"name": "src-env", "git": map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"}, "envVars": []map[string]any{{"key": "K", "value": "1"}}},
			want:     []string{"buildsources.env.set"},
		},
		{
			name:     "secretFiles requires buildsources.env.set",
			restBody: `{"ownerId":"tea-a","name":"src-sf","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"secretFiles":[{"name":"a.txt","content":"x"}]}`,
			gqlArgs:  `ownerId:"tea-a", name:"src-sf", git:{repoUrl:"https://github.com/acme/repo", runtime:"docker"}, secretFiles:[{name:"a.txt", content:"x"}]`,
			mcpArgs:  map[string]any{"name": "src-sf", "git": map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"}, "secretFiles": []map[string]any{{"name": "a.txt", "content": "x"}}},
			want:     []string{"buildsources.env.set"},
		},
		{
			name:     "envGroupIds requires envgroups.manage and envgroups.values.view",
			restBody: `{"ownerId":"tea-a","name":"src-eg","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"envGroupIds":["evg-1"]}`,
			gqlArgs:  `ownerId:"tea-a", name:"src-eg", git:{repoUrl:"https://github.com/acme/repo", runtime:"docker"}, envGroupIds:["evg-1"]`,
			mcpArgs:  map[string]any{"name": "src-eg", "git": map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"}, "envGroupIds": []string{"evg-1"}},
			want:     []string{"envgroups.manage", "envgroups.values.view"},
		},
		{
			name:     "serviceIds requires services.manage",
			restBody: `{"ownerId":"tea-a","name":"src-svc","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"serviceIds":["` + srvID + `"]}`,
			gqlArgs:  `ownerId:"tea-a", name:"src-svc", git:{repoUrl:"https://github.com/acme/repo", runtime:"docker"}, serviceIds:["` + srvID + `"]`,
			mcpArgs:  map[string]any{"name": "src-svc", "git": map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"}, "serviceIds": []string{srvID}},
			want:     []string{"services.manage"},
		},
		{
			name:     "all three name all missing grants",
			restBody: `{"ownerId":"tea-a","name":"src-all","git":{"repoUrl":"https://github.com/acme/repo","runtime":"docker"},"envVars":[{"key":"K","value":"1"}],"envGroupIds":["evg-1"],"serviceIds":["` + srvID + `"]}`,
			gqlArgs:  `ownerId:"tea-a", name:"src-all", git:{repoUrl:"https://github.com/acme/repo", runtime:"docker"}, envVars:[{key:"K", value:"1"}], envGroupIds:["evg-1"], serviceIds:["` + srvID + `"]`,
			mcpArgs:  map[string]any{"name": "src-all", "git": map[string]any{"repoUrl": "https://github.com/acme/repo", "runtime": "docker"}, "envVars": []map[string]any{{"key": "K", "value": "1"}}, "envGroupIds": []string{"evg-1"}, "serviceIds": []string{srvID}},
			want:     []string{"buildsources.env.set", "envgroups.manage", "envgroups.values.view", "services.manage"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, b := restAs(t, srv, bdsOnly, http.MethodPost, "/v1/build-sources", tc.restBody)
			if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), tc.want) {
				t.Errorf("REST CreateBuildSource = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), tc.want)
			}
			out := graphqlDo(t, srv, bdsOnly, `mutation { createBuildSource(`+tc.gqlArgs+`) { id } }`)
			if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), tc.want) {
				t.Errorf("GQL createBuildSource = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, tc.want)
			}
			res := mcpCall(t, srv, bdsOnly, "create_build_source", tc.mcpArgs)
			if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
				t.Errorf("MCP create_build_source = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
			}
		})
	}
}

// TestLinkBuildSourceAndTriggerBuildScopedKeyGrants pins w36/m835 t003
// (w34-routine/076 and w34-routine/071): REST PATCH /v1/services/{id} with
// buildSourceId requires buildsources.manage, GQL linkBuildSource(deploy:true)
// requires deploys.run, and TriggerBuild with serviceScope != "none" requires
// deploys.run while serviceScope == "none" passes with build_sources alone.
func TestLinkBuildSourceAndTriggerBuildScopedKeyGrants(t *testing.T) {
	srv, grants, bdsID, srvID := buildSourceScopeTestServer(t)

	svcOnly := keyOf("key-svc-only")
	grants.set(svcOnly.Subject, grantOf("services:read_write"))
	bdsAndSvc := keyOf("key-bds-svc")
	grants.set(bdsAndSvc.Subject, grantOf("build_sources:read_write", "services:read_write"))
	bdsOnly := keyOf("key-bds-only")
	grants.set(bdsOnly.Subject, grantOf("build_sources:read_write"))
	bdsAndDeploy := keyOf("key-bds-deploy")
	grants.set(bdsAndDeploy.Subject, grantOf("build_sources:read_write", "deploys_run:run"))

	// 1. REST PATCH /v1/services/{id} with buildSourceId refuses services:read_write-only key (dryRun and live).
	for _, path := range []string{"/v1/services/" + srvID + "?dryRun=true", "/v1/services/" + srvID} {
		st, b := restAs(t, srv, svcOnly, http.MethodPatch, path, `{"buildSourceId":"`+bdsID+`"}`)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), []string{"buildsources.manage"}) {
			t.Errorf("services-only PATCH %s = %d %v (required=%v), want 403 buildsources.manage", path, st, b, restRequiredGrants(b))
		}
	}
	// Ordinary PATCH without buildSourceId still passes the grant gate for services:read_write-only key.
	if st, b := restAs(t, srv, svcOnly, http.MethodPatch, "/v1/services/"+srvID, `{"name":"web-renamed"}`); grantRefused(st, b) {
		t.Errorf("ordinary PATCH /v1/services/{id} refused services-only key: %d %v", st, b)
	}
	// With both services + build_sources, PATCH buildSourceId passes the grant gate.
	if st, b := restAs(t, srv, bdsAndSvc, http.MethodPatch, "/v1/services/"+srvID+"?dryRun=true", `{"buildSourceId":"`+bdsID+`"}`); grantRefused(st, b) {
		t.Errorf("services+build_sources PATCH buildSourceId refused: %d %v", st, b)
	}

	// 2. GraphQL linkBuildSource(deploy: true) requires deploys.run before linking.
	gqlLinkDeploy := `mutation { linkBuildSource(serviceId: "` + srvID + `", buildSourceId: "` + bdsID + `", deploy: true) { id } }`
	if out := graphqlDo(t, srv, bdsAndSvc, gqlLinkDeploy); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{"deploys.run"}) {
		t.Errorf("bds+svc key on linkBuildSource(deploy:true) = %v, want deploys.run denial", out)
	}
	gqlLinkNoDeploy := `mutation { linkBuildSource(serviceId: "` + srvID + `", buildSourceId: "` + bdsID + `", deploy: false, dryRun: true) { id } }`
	if out := graphqlDo(t, srv, bdsAndSvc, gqlLinkNoDeploy); graphqlCode(out) == core.KeyPermissionDeniedCode {
		t.Errorf("bds+svc key refused on linkBuildSource(deploy:false): %v", out)
	}

	// 3. TriggerBuild with serviceScope == "none" succeeds with build_sources:read_write alone,
	//    while serviceScope == "autodeploy_only" (or omitted) and "custom" require deploys.run.
	if st, b := restAs(t, srv, bdsOnly, http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", `{"deploy":{"serviceScope":"none"}}`); grantRefused(st, b) {
		t.Errorf("bds-only key refused TriggerBuild(none): %d %v", st, b)
	}
	for _, body := range []string{`{}`, `{"deploy":{"serviceScope":"autodeploy_only"}}`, `{"deploy":{"serviceScope":"custom","serviceIds":["` + srvID + `"]}}`} {
		st, b := restAs(t, srv, bdsOnly, http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", body)
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), []string{"deploys.run"}) {
			t.Errorf("bds-only key REST TriggerBuild(%s) = %d %v, want 403 deploys.run", body, st, b)
		}
	}
	if out := graphqlDo(t, srv, bdsOnly, `mutation { triggerBuild(buildSourceId: "`+bdsID+`", deploy: {serviceScope: "custom", serviceIds: ["`+srvID+`"]}) { id } }`); graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), []string{"deploys.run"}) {
		t.Errorf("bds-only key GQL triggerBuild(custom) = %v, want deploys.run denial", out)
	}
	if res := mcpCall(t, srv, bdsOnly, "trigger_build_source_build", map[string]any{"buildSourceId": bdsID, "deploy": map[string]any{"serviceScope": "custom", "serviceIds": []string{srvID}}}); !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
		t.Errorf("bds-only key MCP trigger_build_source_build(custom) = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
	}
	// Adding deploys_run:run allows TriggerBuild with autodeploy_only.
	if st, b := restAs(t, srv, bdsAndDeploy, http.MethodPost, "/v1/build-sources/"+bdsID+"/builds", `{}`); grantRefused(st, b) {
		t.Errorf("bds+deploy key refused TriggerBuild(default): %d %v", st, b)
	}
}

// TestBuildSourceEnvGroupLinkIsSensitiveOpClass pins w36/m835 t003
// (w34-routine/177): REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}
// is OpClassSensitive like its sibling env-group link routes, so a bex.write-only
// OAuth token is refused at the scope gate with insufficient_scope.
func TestBuildSourceEnvGroupLinkIsSensitiveOpClass(t *testing.T) {
	const op = "REST POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}"
	if got := actionsByOp[op].class; got != core.OpClassSensitive {
		t.Fatalf("class of %q = %q, want %q", op, got, core.OpClassSensitive)
	}
	srv, _, bdsID, _ := buildSourceScopeTestServer(t)
	writeOnly := core.Identity{
		Subject:         "user-oauth",
		Method:          core.MethodOAuth2,
		Human:           true,
		CanonicalScopes: core.ScopeWrite,
	}
	st, body := restAs(t, srv, writeOnly, http.MethodPost, "/v1/build-sources/"+bdsID+"/env-groups/evg-1", `{}`)
	if st != http.StatusForbidden || body["code"] != core.InsufficientScopeCode {
		t.Fatalf("write-only OAuth token on %s = %d %v, want 403 %s", op, st, body, core.InsufficientScopeCode)
	}
}
