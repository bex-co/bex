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
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func graphqlJoinHint(out map[string]any) string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	first, _ := errs[0].(map[string]any)
	ext, _ := first["extensions"].(map[string]any)
	hint, _ := ext["joinHint"].(map[string]any)
	wsID, _ := hint["workspaceId"].(string)
	return wsID
}

// TestJoinHintGraphQLAndRESTE2E proves w3/158 end-to-end against real Postgres
// and OpenFGA:
//   - a refused by-id GraphQL read of a resource in a public or invite-only
//     workspace of the caller's org carries extensions.joinHint.workspaceId,
//     while REST keeps Render's bare 403 body with no joinHint/params;
//   - an org Guest, an outsider, a standalone workspace, and an existing member
//     denied by role (Viewer reading logs) receive no joinHint.
func TestJoinHintGraphQLAndRESTE2E(t *testing.T) {
	e := newOrgE2E(t)
	ctx := context.Background()
	alice := e.person("alice")
	bob := e.person("bob")
	guest := e.person("guest")
	outsider := e.person("outsider")

	// alice creates a Pro workspace with bob (developer) and guest (viewer),
	// then upgrades to Scale to form an organization.
	acme, err := e.st.CreateWorkspace(ctx, "acme-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct {
		id   core.Identity
		role string
	}{
		{bob, "developer"},
		{guest, "viewer"},
	} {
		if _, err := e.st.Pool.Exec(ctx, `INSERT INTO tenant_members (tenant_id, subject, role) VALUES ($1, $2, $3)`, acme.ID, m.id.Subject, m.role); err != nil {
			t.Fatal(err)
		}
		if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+m.id.Subject, m.role); err != nil {
			t.Fatal(err)
		}
	}

	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { id } }`, acme.ID))
	orgs := e.ok(alice, `{ organizations { id } }`)["organizations"].([]any)
	orgID := orgs[0].(map[string]any)["id"].(string)

	// Demote guest to org GUEST (belongs only to acme).
	e.ok(alice, fmt.Sprintf(`mutation { changeOrganizationMemberRole(organizationId: %q, subject: %q, role: "GUEST") { role } }`, orgID, guest.Subject))

	// alice creates one public and one invite-only org workspace (bob is in neither).
	pubID := e.ok(alice, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "pub-%s", privacy: "public") { id } }`, orgID, e.stamp))["createOrganizationWorkspace"].(map[string]any)["id"].(string)
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), pubID) })
	privID := e.ok(alice, fmt.Sprintf(`mutation { createOrganizationWorkspace(organizationId: %q, name: "priv-%s", privacy: "invite_only") { id } }`, orgID, e.stamp))["createOrganizationWorkspace"].(map[string]any)["id"].(string)
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), privID) })

	// Create a standalone (non-org) workspace for alice.
	solo, err := e.st.CreateWorkspace(ctx, "solo-"+e.stamp, store.PlanHobby, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), solo.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, solo.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}

	// Seed one App CR in each workspace: public org, private org, primary org (acme), standalone.
	seedApp := func(wsID, appID, name string) {
		t.Helper()
		a := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      wsID + "-" + name,
				Namespace: wsID,
				Labels: map[string]string{
					core.LabelTenant:      wsID,
					core.LabelAppID:       appID,
					core.LabelServiceName: name,
				},
			},
			Spec: appv1alpha1.AppSpec{Image: "nginx:alpine", Port: 80},
		}
		if err := e.srv.Apps.Client.Create(ctx, a); err != nil {
			t.Fatalf("seed app %s: %v", appID, err)
		}
	}
	seedApp(pubID, "srv-pub-"+e.stamp, "pub-api")
	seedApp(privID, "srv-priv-"+e.stamp, "priv-api")
	seedApp(acme.ID, "srv-acme-"+e.stamp, "acme-api")
	seedApp(solo.ID, "srv-solo-"+e.stamp, "solo-api")

	// 1. Org Member (bob) reading resources in public and private org workspaces
	// gets FORBIDDEN with extensions.joinHint.workspaceId.
	pubOut := e.gql(bob, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-pub-"+e.stamp))
	if graphqlCode(pubOut) != "FORBIDDEN" || graphqlJoinHint(pubOut) != pubID {
		t.Fatalf("bob GraphQL server(pub) = %v, want FORBIDDEN + joinHint=%q", pubOut, pubID)
	}
	privOut := e.gql(bob, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-priv-"+e.stamp))
	if graphqlCode(privOut) != "FORBIDDEN" || graphqlJoinHint(privOut) != privID {
		t.Fatalf("bob GraphQL server(priv) = %v, want FORBIDDEN + joinHint=%q", privOut, privID)
	}

	// 2. REST keeps Render's 403 body with no joinHint and no params.
	req := httptest.NewRequest(http.MethodGet, "/v1/services/srv-pub-"+e.stamp, nil)
	req = req.WithContext(core.WithIdentity(req.Context(), bob))
	rec := httptest.NewRecorder()
	e.srv.restHandler(revokeRegistrar{}).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bob REST GET /v1/services/pub = %d (%s), want 403", rec.Code, rec.Body.String())
	}
	var restBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
		t.Fatalf("decode REST 403: %v", err)
	}
	if _, hasParams := restBody["params"]; hasParams {
		t.Errorf("REST 403 leaked params: %#v", restBody)
	}
	if _, hasHint := restBody["joinHint"]; hasHint {
		t.Errorf("REST 403 leaked joinHint: %#v", restBody)
	}

	// 3. Org Guest cannot see other org workspaces -> FORBIDDEN, no joinHint.
	guestOut := e.gql(guest, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-pub-"+e.stamp))
	if graphqlCode(guestOut) != "FORBIDDEN" || graphqlJoinHint(guestOut) != "" {
		t.Errorf("guest GraphQL server(pub) = %v, want FORBIDDEN with no joinHint", guestOut)
	}

	// 4. Outsider (not in the org) -> FORBIDDEN, no joinHint.
	outOut := e.gql(outsider, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-pub-"+e.stamp))
	if graphqlCode(outOut) != "FORBIDDEN" || graphqlJoinHint(outOut) != "" {
		t.Errorf("outsider GraphQL server(pub) = %v, want FORBIDDEN with no joinHint", outOut)
	}

	// 5. Resource in a standalone workspace -> FORBIDDEN, no joinHint.
	soloOut := e.gql(bob, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-solo-"+e.stamp))
	if graphqlCode(soloOut) != "FORBIDDEN" || graphqlJoinHint(soloOut) != "" {
		t.Errorf("bob GraphQL server(solo) = %v, want FORBIDDEN with no joinHint", soloOut)
	}

	// 6. Existing member of acme denied by role (Viewer reading logs) ->
	// FORBIDDEN, no joinHint.
	roleOut := e.gql(guest, fmt.Sprintf(`{ logs(resource: %q) { logs { message } } }`, "srv-acme-"+e.stamp))
	if graphqlCode(roleOut) != "FORBIDDEN" || graphqlJoinHint(roleOut) != "" {
		t.Errorf("acme viewer GraphQL logs = %v, want FORBIDDEN with no joinHint", roleOut)
	}

	// 7. After bob joins the public workspace, the same read succeeds.
	e.ok(bob, fmt.Sprintf(`mutation { joinWorkspace(workspaceId: %q) { joined } }`, pubID))
	e.ok(bob, fmt.Sprintf(`{ server(id: %q) { id } }`, "srv-pub-"+e.stamp))
}
