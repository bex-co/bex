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
	"fmt"
	"net/http"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// credentialCalls are Render's three credential calls on database id, on REST,
// GraphQL and MCP. Each answers what the caller reads: the status and message
// over REST, "<code>: <message>" over GraphQL and the tool's text over MCP, or
// "ok" for a call that went through.
func credentialCalls(t *testing.T, srv *Server, id string) map[string]func(core.Identity) string {
	t.Helper()
	rest := func(method, path, body string) func(core.Identity) string {
		return func(caller core.Identity) string {
			status, out := restAs(t, srv, caller, method, "/v1/postgres/"+id+path, body)
			if status < http.StatusBadRequest {
				return "ok"
			}
			return fmt.Sprintf("%d %v", status, out["message"])
		}
	}
	gql := func(query string) func(core.Identity) string {
		return func(caller core.Identity) string {
			out := graphqlDo(t, srv, caller, query)
			errs, _ := out["errors"].([]any)
			if len(errs) == 0 {
				return "ok"
			}
			return fmt.Sprintf("%s: %v", graphqlCode(out), errs[0].(map[string]any)["message"])
		}
	}
	tool := func(name string, args map[string]any) func(core.Identity) string {
		return func(caller core.Identity) string {
			args["postgresId"] = id
			if res := mcpCall(t, srv, caller, name, args); res.IsError {
				return mcpText(res)
			}
			return "ok"
		}
	}
	return map[string]func(core.Identity) string{
		"REST create":    rest(http.MethodPost, "/credentials", `{"username":"fresh_rest"}`),
		"REST list":      rest(http.MethodGet, "/credentials", ""),
		"REST delete":    rest(http.MethodDelete, "/credentials/old_rest", ""),
		"GraphQL create": gql(fmt.Sprintf(`mutation{createDatabaseCredential(id:%q,username:"fresh_gql"){username}}`, id)),
		"GraphQL list":   gql(fmt.Sprintf(`{databaseCredentials(id:%q){username openConnections}}`, id)),
		"GraphQL delete": gql(fmt.Sprintf(`mutation{deleteDatabaseCredential(id:%q,username:"old_gql"){username}}`, id)),
		"MCP create":     tool("create_postgres_credential", map[string]any{"username": "fresh_mcp"}),
		"MCP list":       tool("list_postgres_credentials", map[string]any{}),
		"MCP delete":     tool("delete_postgres_credential", map[string]any{"username": "old_mcp"}),
	}
}

// w6/472: Render's API answers a bare 404 `not found` to creating, listing and
// deleting a credential while the database is suspended, and `connection-info`
// still answers (read live 2026-12-28). bex answers the same on every surface
// and writes nothing. The 404 comes after authorization: whoever may not make
// the call reads the refusal they read while the database runs.
func TestASuspendedPostgresAnswersNotFoundToItsCredentialCalls(t *testing.T) {
	member := map[string]bool{core.RelCanView: true}
	developer := map[string]bool{core.RelCanView: true, core.RelCanOperate: true, core.RelCanCreate: true, core.RelCanViewSensitive: true}
	admin := map[string]bool{core.RelCanView: true, core.RelCanOperate: true, core.RelCanCreate: true, core.RelCanViewSensitive: true, core.RelCanManage: true}
	id := ids.New(ids.Postgres)
	writes := 0
	serve := func(suspended bool) *Server {
		db := ownedDB(id, "tea-a")
		db.Labels[core.LabelEnvironment] = "env-1"
		db.Spec = appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Suspended: suspended, Users: []appv1alpha1.DatabaseUser{
			{Name: "old_rest"}, {Name: "old_gql"}, {Name: "old_mcp"}, {Name: "leaked"},
		}}
		db.Status = appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, Provisioned: true, SecretName: db.Name + "-app"}
		cl := interceptor.NewClient(fakeClient(db, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: db.Name + "-app", Namespace: "default"},
			Data:       map[string][]byte{"username": []byte("app_user"), "password": []byte("s3cret")},
		}).(client.WithWatch), interceptor.Funcs{
			Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				writes++
				return cl.Create(ctx, obj, opts...)
			},
			Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				writes++
				return cl.Patch(ctx, obj, patch, opts...)
			},
			Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				writes++
				return cl.Delete(ctx, obj, opts...)
			},
		})
		_, srv := serverWith(t, &core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolver{},
			Authz: &roleMapChecker{ws: "tea-a", allowed: map[string]map[string]bool{
				"user:viewer": member, "user:developer": developer, "user:admin": admin,
			}},
		}, Deps{DeployStore: &conformDeployStore{}, Store: protectedLifecycleStore{status: core.ProtectedStatusProtected}})
		return srv
	}
	notFound := map[string]string{"REST": "404 not found", "GraphQL": "NOT_FOUND: not found", "MCP": "NOT_FOUND: not found"}
	surfaceOf := func(call string) string { return strings.Fields(call)[0] }

	srv := serve(true)
	calls := credentialCalls(t, srv, id)
	for name, call := range calls {
		if got, want := call(sessionOf("admin")), notFound[surfaceOf(name)]; got != want {
			t.Errorf("%s by an Admin while suspended = %q, want %q", name, got, want)
		}
	}
	if writes != 0 {
		t.Errorf("the refused calls wrote to the cluster %d times", writes)
	}
	if status, info := restAs(t, srv, sessionOf("admin"), http.MethodGet, "/v1/postgres/"+id+"/connection-info", ""); status != http.StatusOK || info["password"] != "s3cret" {
		t.Errorf("connection-info while suspended = %d, want 200 with the default's password", status)
	}

	// Whoever may not make a call learns nothing from the suspension.
	control := credentialCalls(t, serve(false), id)
	for _, caller := range []string{"outsider", "viewer", "developer"} {
		for name, call := range calls {
			want := control[name](sessionOf(caller))
			if want == "ok" { // the list, for a member
				want = notFound[surfaceOf(name)]
			} else if want == notFound[surfaceOf(name)] {
				t.Fatalf("%s by the %s while running = %q: the control must tell the two apart", name, caller, want)
			}
			if got := call(sessionOf(caller)); got != want {
				t.Errorf("%s by the %s while suspended = %q, want %q", name, caller, got, want)
			}
		}
	}

	// A leaked login does not wait for the resume: bex's own users verb ends it.
	if status, out := restAs(t, srv, sessionOf("admin"), http.MethodDelete, "/v1/postgres/"+id+"/users/leaked", ""); status != http.StatusNoContent {
		t.Errorf("DELETE users/leaked while suspended = %d %v, want 204", status, out)
	}

	if status, out := restAs(t, srv, sessionOf("admin"), http.MethodPost, "/v1/postgres/"+id+"/resume", ""); status != http.StatusAccepted {
		t.Fatalf("resume = %d %v", status, out)
	}
	for name, call := range calls {
		if got := call(sessionOf("admin")); got != "ok" {
			t.Errorf("%s by an Admin after the resume = %q, want ok", name, got)
		}
	}
}
