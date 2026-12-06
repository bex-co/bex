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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// organization_login_methods_e2e_test.go walks Render's org login operations
// (w1/m792, docs/ADR012-auth.md §9c) as Render's dashboard sends them, word
// for word, over real Postgres, real OpenFGA and the real twofactor.Gate.

// Render's operation texts, as its dashboard's user chunk holds them
// (dashboard.render.com, read 2026-12-06 through the entry page's import map).
const (
	renderUpdateOrgAllowedLoginMethods = `
  mutation updateOrgAllowedLoginMethods(
    $loginMethods: [String!]
    $orgId: String!
  ) {
    updateOrgAllowedLoginMethods(loginMethods: $loginMethods, orgId: $orgId) {
      id
    }
  }
`
	renderUpdateIs2FARequiredForOrg = `
  mutation updateIs2FARequiredForOrg($enable: Boolean!, $orgId: String!) {
    updateIs2FARequiredForOrg(enable: $enable, orgId: $orgId) {
      id
    }
  }
`
	renderEnforcedLoginCheck = `
  query enforcedLoginCheck(
    $organizationId: String!
    $loginTypes: [LoginType!]!
  ) {
    enforcedLoginCheck(
      organizationId: $organizationId
      loginTypes: $loginTypes
    ) {
      usersToReauth {
        email
        id
        role
        avatarDownload {
          url
        }
      }
      usersToDowngrade {
        email
        id
        role
        avatarDownload {
          url
        }
      }
      disabledApiTokens {
        lastUsed
        ownerEmail
        id
      }
    }
  }
`
)

// methodIdentities is Kratos for the login methods: everyone is enrolled;
// google holds who linked the Google account of their email, password who
// set a password.
type methodIdentities struct {
	metadataIdentities
	google, password map[string]bool
}

func (i methodIdentities) GoogleAccountMatches(_ context.Context, subject string) (bool, bool, error) {
	return i.google[subject], true, nil
}

func (i methodIdentities) HasPassword(_ context.Context, subject string) (bool, bool, error) {
	return i.password[subject], true, nil
}

// hydraCreators answers the gate's key question from the Hydra stand-in.
type hydraCreators struct{ keys *fakeKeyStore }

func (h hydraCreators) KeyCreator(_ context.Context, clientID string) (string, core.SignIn, bool, error) {
	h.keys.mu.Lock()
	defer h.keys.mu.Unlock()
	k, ok := h.keys.keys[clientID]
	return k.CreatedBy, k.CreatedSignIn, ok, nil
}

// graphqlVars is graphqlDo with variables, as Render's dashboard sends them.
func graphqlVars(t *testing.T, srv *Server, id core.Identity, query string, vars map[string]any) map[string]any {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{"query": query, "variables": vars})
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(payload)).WithContext(core.WithIdentity(context.Background(), id))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.graphqlHandler().ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("graphql answer %q: %v", rec.Body.String(), err)
	}
	return out
}

type enforcedLoginAnswer struct {
	UsersToReauth []struct {
		Email          string `json:"email"`
		ID             string `json:"id"`
		Role           string `json:"role"`
		AvatarDownload any    `json:"avatarDownload"`
	} `json:"usersToReauth"`
	UsersToDowngrade  []any `json:"usersToDowngrade"`
	DisabledAPITokens []struct {
		LastUsed   *string `json:"lastUsed"`
		OwnerEmail string  `json:"ownerEmail"`
		ID         string  `json:"id"`
	} `json:"disabledApiTokens"`
}

func TestRendersOrganizationLoginOperationsE2E(t *testing.T) {
	identities := methodIdentities{google: map[string]bool{}, password: map[string]bool{}}
	hydra := newFakeKeyStore()
	var gate *twofactor.Gate
	e := newOrgE2E(t, func(base *core.Base, d *Deps) {
		gate = twofactor.New(twofactor.Config{
			Settings: d.WorkspaceStore.(*store.PGStore), Enrollment: identities, Google: identities, Passwords: identities,
			Keys: hydraCreators{hydra},
		})
		base.TwoFactor = gate
		d.Identities = identities
		d.APIKeys = hydra
		d.LoginAssessor = gate
		d.GoogleLogin = gate
		d.TwoFactorChanged = gate.Invalidate
	})
	ctx := context.Background()
	alice, bob, carol := e.person("alice"), e.person("bob"), e.person("carol")
	alice.SignIn = core.SignInPassword
	// alice, the Owner, holds both; bob a password only; carol Google only.
	identities.password[alice.Subject], identities.google[alice.Subject] = true, true
	identities.password[bob.Subject] = true
	identities.google[carol.Subject] = true
	email := func(id core.Identity) string { return id.Subject + "@example.com" }

	acme, err := e.st.CreateWorkspace(ctx, "methods-"+e.stamp, store.PlanPro, alice.Subject)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), acme.ID) })
	if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, acme.ID, "user:"+alice.Subject); err != nil {
		t.Fatal(err)
	}
	for _, who := range []core.Identity{bob, carol} {
		if err := e.st.AddMember(ctx, who.Subject, acme.ID, "developer"); err != nil {
			t.Fatal(err)
		}
		if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, acme.ID, "user:"+who.Subject, "developer"); err != nil {
			t.Fatal(err)
		}
	}
	bindKey := func(name, creator string, signIn core.SignIn, lastUsed string) string {
		t.Helper()
		id := "client-" + name + "-" + e.stamp
		if err := e.st.BindClient(ctx, id, acme.ID); err != nil {
			t.Fatal(err)
		}
		hydra.keys[id] = apikeys.APIKey{ID: id, Name: name, CreatedBy: creator, CreatedSignIn: signIn, LastUsedAt: lastUsed}
		return id
	}
	bobKey := bindKey("bob-ci", bob.Subject, core.SignInPassword, "2026-12-01T10:00:00Z")
	carolKey := bindKey("carol-ci", carol.Subject, core.SignInGoogle, "")
	bindKey("legacy", bob.Subject, core.SignInUnrecorded, "") // predates the stamp: exempt
	aliceKey := bindKey("alice-ci", alice.Subject, core.SignInPassword, "")

	e.ok(alice, fmt.Sprintf(`mutation { changeWorkspacePlan(id: %q, plan: "scale") { id } }`, acme.ID))
	orgID := e.ok(alice, `{ organizations { id } }`)["organizations"].([]any)[0].(map[string]any)["id"].(string)
	guest := e.person("guest") // holds both, so no check lists them
	identities.password[guest.Subject], identities.google[guest.Subject] = true, true
	if _, err := e.st.Pool.Exec(ctx, `INSERT INTO organization_members (organization_id, subject, role) VALUES ($1, $2, 'guest')`, orgID, guest.Subject); err != nil {
		t.Fatal(err)
	}

	send := func(who core.Identity, query string, vars map[string]any) map[string]any {
		t.Helper()
		return graphqlVars(t, e.srv, who, query, vars)
	}
	ok := func(who core.Identity, query string, vars map[string]any) map[string]any {
		t.Helper()
		out := send(who, query, vars)
		if errs, _ := out["errors"].([]any); len(errs) > 0 {
			t.Fatalf("%s as %s: %v", strings.Fields(query)[1], who.Subject, errs)
		}
		return out["data"].(map[string]any)
	}
	readBack := func() (methods []any, twoFactor bool) {
		t.Helper()
		o := e.ok(carol, fmt.Sprintf(`{ organization(organizationId: %q) { allowedLoginMethods is2FARequired requireTwoFactor ssoEnabled ssoRequired } }`, orgID))["organization"].(map[string]any)
		if o["is2FARequired"] != o["requireTwoFactor"] || o["ssoEnabled"] != false || o["ssoRequired"] != false {
			t.Fatalf("the org read = %v", o)
		}
		return o["allowedLoginMethods"].([]any), o["is2FARequired"].(bool)
	}
	if methods, twoFactor := readBack(); len(methods) != 0 || twoFactor {
		t.Fatalf("a new org = %v %v", methods, twoFactor)
	}

	// enforcedLoginCheck, Render's text: PASSWORD alone would send carol (no
	// password) to sign in again and stop her Google-made key; GOOGLE alone
	// bob and his password-made key; both, nobody. The unstamped key is
	// never listed; nobody is ever downgraded.
	check := func(types ...string) enforcedLoginAnswer {
		t.Helper()
		data := ok(alice, renderEnforcedLoginCheck, map[string]any{"organizationId": orgID, "loginTypes": types})
		raw, _ := json.Marshal(data["enforcedLoginCheck"])
		var out enforcedLoginAnswer
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if out.UsersToDowngrade == nil || len(out.UsersToDowngrade) != 0 {
			t.Fatalf("usersToDowngrade = %v, want []", out.UsersToDowngrade)
		}
		return out
	}
	userID := func(who core.Identity) string {
		t.Helper()
		own, err := e.st.OwnerIDForSubject(ctx, who.Subject)
		if err != nil {
			t.Fatal(err)
		}
		return ids.UserPublicID(own)
	}
	pwd := check("PASSWORD")
	if len(pwd.UsersToReauth) != 1 || pwd.UsersToReauth[0].Email != email(carol) || pwd.UsersToReauth[0].Role != "MEMBER" ||
		pwd.UsersToReauth[0].ID != userID(carol) || !strings.HasPrefix(pwd.UsersToReauth[0].ID, "usr-") {
		t.Fatalf("PASSWORD reauth = %+v, want carol, a Member, by her usr- id", pwd.UsersToReauth)
	}
	if len(pwd.DisabledAPITokens) != 1 || pwd.DisabledAPITokens[0].ID != carolKey || pwd.DisabledAPITokens[0].OwnerEmail != email(carol) || pwd.DisabledAPITokens[0].LastUsed != nil {
		t.Fatalf("PASSWORD keys = %+v, want carol's, never used", pwd.DisabledAPITokens)
	}
	google := check("GOOGLE")
	if len(google.UsersToReauth) != 1 || google.UsersToReauth[0].Email != email(bob) {
		t.Fatalf("GOOGLE reauth = %+v, want bob", google.UsersToReauth)
	}
	var googleKeys []string
	for _, k := range google.DisabledAPITokens {
		googleKeys = append(googleKeys, k.ID)
		if k.ID == bobKey && (k.LastUsed == nil || *k.LastUsed != "2026-12-01T10:00:00Z" || k.OwnerEmail != email(bob)) {
			t.Fatalf("bob's key = %+v", k)
		}
	}
	slices.Sort(googleKeys)
	if want := []string{aliceKey, bobKey}; !slices.Equal(googleKeys, slices.Sorted(slices.Values(want))) {
		t.Fatalf("GOOGLE keys = %v, want %v (alice keeps access by her Google account, not her password-made key)", googleKeys, want)
	}
	if both := check("GOOGLE", "PASSWORD"); len(both.UsersToReauth) != 0 || len(both.DisabledAPITokens) != 0 {
		t.Fatalf("GOOGLE+PASSWORD = %+v, want nobody", both)
	}
	if code := graphqlCode(send(alice, renderEnforcedLoginCheck, map[string]any{"organizationId": orgID, "loginTypes": []string{"SAML"}})); code != core.CodeInvalidLoginMethod {
		t.Fatalf("SAML = %q, want %s", code, core.CodeInvalidLoginMethod)
	}
	for _, who := range []core.Identity{bob, guest} {
		if code := graphqlCode(send(who, renderEnforcedLoginCheck, map[string]any{"organizationId": orgID, "loginTypes": []string{"PASSWORD"}})); code != "FORBIDDEN" {
			t.Fatalf("enforcedLoginCheck as %s = %q, want FORBIDDEN", who.Subject, code)
		}
	}

	// updateOrgAllowedLoginMethods, Render's text: only the Owner writes it,
	// and it answers { id }.
	keyID := core.Identity{Subject: aliceKey, ClientID: aliceKey, Method: core.MethodOAuth2}
	for _, who := range []core.Identity{bob, guest, keyID} {
		if errs, _ := send(who, renderUpdateOrgAllowedLoginMethods, map[string]any{"loginMethods": []string{"pwd"}, "orgId": orgID})["errors"].([]any); len(errs) == 0 {
			t.Fatalf("updateOrgAllowedLoginMethods as %s was not refused", who.Subject)
		}
	}
	if code := graphqlCode(send(alice, renderUpdateOrgAllowedLoginMethods, map[string]any{"loginMethods": []string{"saml-sso"}, "orgId": orgID})); code != core.CodeInvalidLoginMethod {
		t.Fatalf("saml-sso = %q", code)
	}
	// alice is signed in with a password: Google alone would lock her out.
	if code := graphqlCode(send(alice, renderUpdateOrgAllowedLoginMethods, map[string]any{"loginMethods": []string{"google"}, "orgId": orgID})); code != core.CodeWorkspaceGoogleLoginAdminNotSignedIn {
		t.Fatalf("google as a password sign-in = %q", code)
	}
	for _, step := range []struct {
		send []string
		want []any
	}{
		{[]string{"pwd"}, []any{"pwd"}},
		{[]string{"pwd", "google"}, []any{"google", "pwd"}},
		{nil, []any{}},
	} {
		data := ok(alice, renderUpdateOrgAllowedLoginMethods, map[string]any{"loginMethods": step.send, "orgId": orgID})
		if got := data["updateOrgAllowedLoginMethods"]; fmt.Sprint(got) != fmt.Sprint(map[string]any{"id": orgID}) {
			t.Fatalf("updateOrgAllowedLoginMethods(%v) = %v, want { id }", step.send, got)
		}
		if methods, _ := readBack(); fmt.Sprint(methods) != fmt.Sprint(step.want) {
			t.Fatalf("after %v the org allows %v, want %v", step.send, methods, step.want)
		}
	}

	// Under ["pwd"] carol, signed in with Google, is refused in the org's
	// workspace and on its own pages with the code that names the methods;
	// her exempt org read still shows why; MCP's org read carries the set.
	ok(alice, renderUpdateOrgAllowedLoginMethods, map[string]any{"loginMethods": []string{"pwd"}, "orgId": orgID})
	carolGoogle := carol
	carolGoogle.SignIn = core.SignInGoogle
	status, body := restDo(t, e.srv, carolGoogle, http.MethodGet, "/v1/services?ownerId="+acme.ID)
	params, _ := body["params"].(map[string]any)
	if status != http.StatusForbidden || body["code"] != core.CodeWorkspaceLoginMethodRequired || params["organizationId"] != orgID ||
		fmt.Sprint(params["allowedLoginMethods"]) != "[pwd]" {
		t.Fatalf("carol on REST = %d %v, want 403 %s naming the org and [pwd]", status, body, core.CodeWorkspaceLoginMethodRequired)
	}
	e.refused(carolGoogle, fmt.Sprintf(`{ organizationMembers(organizationId: %q) { subject } }`, orgID), core.CodeWorkspaceLoginMethodRequired)
	if o := e.ok(carolGoogle, `{ organizations { allowedLoginMethods } }`)["organizations"].([]any); fmt.Sprint(o) != "[map[allowedLoginMethods:[pwd]]]" {
		t.Fatalf("carol's exempt org list = %v", o)
	}
	var mcpOrg workspaces.OrganizationView
	raw, _ := json.Marshal(mcpCall(t, e.srv, alice, "get_organization", map[string]any{"organizationId": orgID}).StructuredContent)
	if err := json.Unmarshal(raw, &mcpOrg); err != nil || !slices.Equal(mcpOrg.AllowedLoginMethods, []string{"pwd"}) {
		t.Fatalf("MCP get_organization = %s %v", raw, err)
	}
	ws := e.ok(alice, fmt.Sprintf(`{ workspace(id: %q) { organization { allowedLoginMethods requireGoogleLogin } } }`, acme.ID))["workspace"].(map[string]any)["organization"].(map[string]any)
	if fmt.Sprint(ws["allowedLoginMethods"]) != "[pwd]" || ws["requireGoogleLogin"] != false {
		t.Fatalf("the workspace's org = %v", ws)
	}

	// updateIs2FARequiredForOrg, Render's text: the Owner's write, read back
	// as is2FARequired; a Member is refused.
	if errs, _ := send(bob, renderUpdateIs2FARequiredForOrg, map[string]any{"enable": true, "orgId": orgID})["errors"].([]any); len(errs) == 0 {
		t.Fatal("updateIs2FARequiredForOrg as a Member was not refused")
	}
	for _, enable := range []bool{true, false} {
		data := ok(alice, renderUpdateIs2FARequiredForOrg, map[string]any{"enable": enable, "orgId": orgID})
		if got := data["updateIs2FARequiredForOrg"]; fmt.Sprint(got) != fmt.Sprint(map[string]any{"id": orgID}) {
			t.Fatalf("updateIs2FARequiredForOrg(%v) = %v", enable, got)
		}
		if _, twoFactor := readBack(); twoFactor != enable {
			t.Fatalf("after %v is2FARequired = %v", enable, twoFactor)
		}
	}

	// The org log: one ChangeOrgAllowedLoginMethodsEvent per change, with
	// Render's names before and after.
	status, rawLog := restRaw(t, e.srv, alice, http.MethodGet, "/v1/organizations/"+orgID+"/audit-logs?limit=100")
	if status != http.StatusOK {
		t.Fatalf("org audit log = %d %s", status, rawLog)
	}
	var rows []struct {
		AuditLog struct {
			Event    string            `json:"event"`
			Metadata map[string]string `json:"metadata"`
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(rawLog, &rows); err != nil {
		t.Fatal(err)
	}
	var changes []string
	for _, r := range rows {
		if r.AuditLog.Event == "ChangeOrgAllowedLoginMethodsEvent" && r.AuditLog.Metadata["outcome"] != "denied" {
			changes = append(changes, r.AuditLog.Metadata["from"]+">"+r.AuditLog.Metadata["to"])
		}
	}
	slices.Sort(changes)
	if want := []string{">pwd", ">pwd", "google,pwd>", "pwd>google,pwd"}; !slices.Equal(changes, want) {
		t.Fatalf("org log login-method rows = %v, want %v", changes, want)
	}
}
