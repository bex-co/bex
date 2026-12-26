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
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/graphql-go/graphql/language/visitor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// signed_out_invites_test.go is w10/m1207 through the composed server: with
// no credential, the invite previews answer on REST and GraphQL, behind the
// client-address limiter, and every other route, field and document is
// still the gate's 401.

// Well-formed tokens built by expression, so no literal looks like a key.
var (
	signedOutWSToken  = strings.Repeat("0123456789abcdef", 2)
	signedOutOrgToken = strings.Repeat("fedcba9876543210", 2)
)

// signedOutInviteStore holds one live workspace invite and one live org
// invite; the previews read nothing else of it.
type signedOutInviteStore struct {
	members.MembersStore
	members.OrganizationStore
}

func (signedOutInviteStore) GetInviteByToken(_ context.Context, token string) (store.Invite, error) {
	if token != signedOutWSToken {
		return store.Invite{}, store.ErrNotFound
	}
	return store.Invite{ID: "inv-ws", TenantID: "tea-signedout", Email: "new@example.com", Role: "developer",
		InvitedBy: "ada", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (signedOutInviteStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	return store.Tenant{ID: id, Name: "acme"}, nil
}

func (signedOutInviteStore) GetTenantMember(context.Context, string, string) (store.TenantMember, error) {
	return store.TenantMember{}, store.ErrNotFound
}

func (signedOutInviteStore) GetOrganizationInviteByToken(_ context.Context, token string) (store.OrganizationInvite, error) {
	if token != signedOutOrgToken {
		return store.OrganizationInvite{}, store.ErrNotFound
	}
	return store.OrganizationInvite{ID: "inv-org", OrganizationID: "org-1", Email: "new@example.com", Role: core.OrgRoleMember,
		InvitedBy: "ada", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (signedOutInviteStore) GetOrganization(_ context.Context, id string) (store.Organization, error) {
	return store.Organization{ID: id, Name: "Acme Org"}, nil
}

func (signedOutInviteStore) GetOrganizationMember(context.Context, string, string) (store.OrganizationMember, error) {
	return store.OrganizationMember{}, store.ErrNotFound
}

// signedOutServer is the composed server; rules, when given, stand in for
// graphql-go's validation rules.
func signedOutServer(t *testing.T, limit *RateLimiter, rules ...graphql.ValidationRuleFn) http.Handler {
	t.Helper()
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
	srv := NewServer(base, Deps{MembersStore: signedOutInviteStore{}, Identities: metadataIdentities{}})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.RateLimiter = limit
	srv.gqlValidationRules = rules
	return buildHandler(t, srv)
}

// signedOutGQL is a GraphQL request body: query with variables.
func signedOutGQL(query string, variables map[string]any) string {
	b, _ := json.Marshal(map[string]any{"query": query, "variables": variables})
	return string(b)
}

const signedOutPreviewQuery = `query SignedOutInvites($ws: String!, $org: String!) {
  workspaceInvitePreview(token: $ws) { inviteId workspaceId workspaceName inviterEmail inviterName __typename }
  organizationInvitePreview(token: $org) { inviteId organizationId organizationName __typename }
}`

// TestTheInvitePreviewsAnswerWithoutACredential is DoD 1 and 3's server
// half: a signed-out sign-up page reads the workspace's name and inviter
// (the org's name) on REST and GraphQL, uncached, and a dead token is refused
// by name.
func TestTheInvitePreviewsAnswerWithoutACredential(t *testing.T) {
	h := signedOutServer(t, nil)

	rest := do(t, h, http.MethodPost, "/v1/invites/preview", "", fmt.Sprintf(`{"token":%q}`, signedOutWSToken))
	var restBody map[string]any
	if err := json.Unmarshal(rest.Body.Bytes(), &restBody); rest.Code != http.StatusOK || err != nil {
		t.Fatalf("REST signed out = %d %s", rest.Code, rest.Body)
	}
	if want := map[string]any{"inviteId": "inv-ws", "workspaceId": "tea-signedout", "workspaceName": "acme", "inviterEmail": "ada@example.com"}; !maps.Equal(restBody, want) {
		t.Errorf("REST signed out = %v, want exactly %v", restBody, want)
	}
	if got := rest.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("REST Cache-Control = %q, want no-store", got)
	}

	gql := do(t, h, http.MethodPost, "/graphql", "", signedOutGQL(signedOutPreviewQuery, map[string]any{"ws": signedOutWSToken, "org": signedOutOrgToken}))
	if gql.Code != http.StatusOK {
		t.Fatalf("GraphQL signed out = %d %s", gql.Code, gql.Body)
	}
	if got := gql.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GraphQL Cache-Control = %q, want no-store", got)
	}
	var result struct {
		Data   map[string]map[string]any `json:"data"`
		Errors []any                     `json:"errors"`
	}
	if err := json.Unmarshal(gql.Body.Bytes(), &result); err != nil || len(result.Errors) > 0 {
		t.Fatalf("GraphQL signed out = %s (%v)", gql.Body, err)
	}
	wantWS := map[string]any{"inviteId": "inv-ws", "workspaceId": "tea-signedout", "workspaceName": "acme", "inviterEmail": "ada@example.com", "inviterName": nil, "__typename": "WorkspaceInvitePreview"}
	if got := result.Data["workspaceInvitePreview"]; !maps.Equal(got, wantWS) {
		t.Errorf("workspaceInvitePreview = %v, want %v", got, wantWS)
	}
	wantOrg := map[string]any{"inviteId": "inv-org", "organizationId": "org-1", "organizationName": "Acme Org", "__typename": "OrganizationInvitePreview"}
	if got := result.Data["organizationInvitePreview"]; !maps.Equal(got, wantOrg) {
		t.Errorf("organizationInvitePreview = %v, want %v", got, wantOrg)
	}

	dead := strings.Repeat("ab", 16)
	if rec := do(t, h, http.MethodPost, "/v1/invites/preview", "", fmt.Sprintf(`{"token":%q}`, dead)); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), members.InviteErrorInvalid) {
		t.Errorf("REST dead token = %d %s, want 404 %s", rec.Code, rec.Body, members.InviteErrorInvalid)
	}
	rec := do(t, h, http.MethodPost, "/graphql", "", signedOutGQL(`query($t: String!) { workspaceInvitePreview(token: $t) { workspaceName } }`, map[string]any{"t": dead}))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"`+members.InviteErrorInvalid+`"`) {
		t.Errorf("GraphQL dead token = %d %s, want %s", rec.Code, rec.Body, members.InviteErrorInvalid)
	}
}

// TestOnlyTheInvitePreviewsAnswerWithoutACredential: every other credential-
// less request is the gate's 401 as before: another route, another root
// field beside a preview, a mutation, a fragment, a second operation, a
// batch, more previews than one of each, introspection, and a body past the
// signed-out cap.
func TestOnlyTheInvitePreviewsAnswerWithoutACredential(t *testing.T) {
	h := signedOutServer(t, nil)
	preview := fmt.Sprintf(`workspaceInvitePreview(token: %q) { workspaceName }`, signedOutWSToken)
	documents := map[string]string{
		"another field":            `{ services { id } }`,
		"a preview and another":    `{ ` + preview + ` services { id } }`,
		"a mutation":               fmt.Sprintf(`mutation { acceptWorkspaceInvite(token: %q) { workspaceId } }`, signedOutWSToken),
		"a fragment spread":        `{ ...F } fragment F on Query { ` + preview + ` }`,
		"an inline fragment":       `{ ... on Query { ` + preview + ` } }`,
		"two operations":           `query A { ` + preview + ` } query B { services { id } }`,
		"three previews":           `{ a: ` + preview + ` b: ` + preview + ` c: ` + preview + ` }`,
		"introspection":            `{ __schema { types { name } } }`,
		"no preview":               `{ __typename }`,
		"a subscription":           `subscription { ` + preview + ` }`,
		"an unparsable document":   `{ ` + preview,
		"the viewer's own invites": `{ viewerWorkspaceInvites { id } }`,
	}
	for name, query := range documents {
		if rec := do(t, h, http.MethodPost, "/graphql", "", signedOutGQL(query, nil)); rec.Code != http.StatusUnauthorized {
			t.Errorf("GraphQL %s without a credential = %d %.200s, want 401", name, rec.Code, rec.Body)
		}
	}
	bodies := map[string]string{
		"a batch":        "[" + signedOutGQL(`{ `+preview+` }`, nil) + "]",
		"an empty body":  "",
		"not JSON":       "query { " + preview + " }",
		"past the limit": signedOutGQL(`{ `+preview+` }`, map[string]any{"pad": strings.Repeat("x", signedOutGraphQLBodyLimit)}),
	}
	for name, body := range bodies {
		if rec := do(t, h, http.MethodPost, "/graphql", "", body); rec.Code != http.StatusUnauthorized {
			t.Errorf("GraphQL %s without a credential = %d %.200s, want 401", name, rec.Code, rec.Body)
		}
	}
	for _, route := range [][2]string{
		{http.MethodGet, "/v1/services"},
		{http.MethodPost, "/v1/invites/accept"},
		{http.MethodGet, "/v1/viewer/invites"},
		{http.MethodPost, "/v1/invites/preview/"},
		{http.MethodPut, "/v1/invites/preview"},
		{http.MethodPost, "/mcp"},
	} {
		if rec := do(t, h, route[0], route[1], "", fmt.Sprintf(`{"token":%q}`, signedOutWSToken)); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s without a credential = %d %.200s, want 401", route[0], route[1], rec.Code, rec.Body)
		}
	}
}

// TestInvitePreviewDocumentsKeepToTheQueryBudgets: a document past any query
// budget of graphql_cost.go is no invite preview, so the gate answers it,
// before graphql-go reads it. Each document fills the body limit. The sign-up
// page's own documents, as Apollo sends them, are answered.
func TestInvitePreviewDocumentsKeepToTheQueryBudgets(t *testing.T) {
	validated := false
	h := signedOutServer(t, nil, func(ctx *graphql.ValidationContext) *graphql.ValidationRuleInstance {
		validated = true
		ctx.ReportError(gqlerrors.NewFormattedError("validated"))
		return &graphql.ValidationRuleInstance{VisitorOpts: &visitor.VisitorOptions{}}
	})
	// fill is a document of pre, then open n times, then shut n times, then
	// post, for the largest n whose request body keeps to the limit.
	fill := func(pre string, open func(i int) string, shut, post string) string {
		body, opened := "", ""
		for n := 0; ; n++ {
			opened += open(n)
			next := signedOutGQL(pre+opened+strings.Repeat(shut, n+1)+post, nil)
			if len(next) > signedOutGraphQLBodyLimit {
				return body
			}
			body = next
		}
	}
	same := func(s string) func(int) string { return func(int) string { return s } }
	numbered := func(format string) func(int) string {
		return func(i int) string { return fmt.Sprintf(format, i) }
	}
	const fields, end = "{workspaceInvitePreview(token:1){a ", "}}"
	const token, tokenEnd = "{workspaceInvitePreview(token:", "){workspaceName}}"
	for name, body := range map[string]string{
		"nested inline fragments":             fill(fields, same("...{a "), "}", end),
		"nested inline fragments, arguments":  fill(fields, same("a(b:[[[[1]]]])...{a "), "}", end),
		"nested fields":                       fill(fields, same("a{a "), "}", end),
		"different fields, one response name": fill(fields, numbered("a:f%d "), "", end),
		"one field, different response names": fill(fields, numbered("f%d:a "), "", end),
		"different fields and response names": fill(fields, numbered("a%[1]d:f%[1]d "), "", end),
		"one field repeated":                  fill(fields, same("a "), "", end),
		"__typename repeated":                 fill(fields, same("__typename "), "", end),
		"__typename repeated at the root":     fill("{workspaceInvitePreview(token:1){a}", same(" __typename"), "", "}"),
		"a long token":                        fill(token+`"`, same("x"), "", `"`+tokenEnd),
		"a list":                              fill(token+"[", same("1 "), "", "]"+tokenEnd),
		"a list of nested objects":            fill(token+"[", same("{a:{a:{a:{a:1}}}}"), "", "]"+tokenEnd),
		"a long default value":                fill("query($a:String=[", same("[[[[1]]]]"), "", "]){workspaceInvitePreview(token:$a){workspaceName}}"),
	} {
		if len(body) > signedOutGraphQLBodyLimit || len(body) < signedOutGraphQLBodyLimit*9/10 {
			t.Errorf("%s: the body is %d bytes, want it to fill the limit of %d", name, len(body), signedOutGraphQLBodyLimit)
		}
		validated = false
		start := time.Now()
		rec := do(t, h, http.MethodPost, "/graphql", "", body)
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: answered in %v, want under a second", name, took)
		}
		if rec.Code != http.StatusUnauthorized || validated {
			t.Errorf("%s = %d %.200s (validated: %t), want the gate's 401", name, rec.Code, rec.Body, validated)
		}
	}

	h = signedOutServer(t, nil)
	for _, page := range []struct{ query, token, want string }{
		{`query SignedOutWorkspaceInvite($token: String!) { workspaceInvitePreview(token: $token) { workspaceName __typename } }`, signedOutWSToken, `"workspaceName":"acme"`},
		{`query SignedOutOrganizationInvite($token: String!) { organizationInvitePreview(token: $token) { organizationName __typename } }`, signedOutOrgToken, `"organizationName":"Acme Org"`},
	} {
		rec := do(t, h, http.MethodPost, "/graphql", "", signedOutGQL(page.query, map[string]any{"token": page.token}))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), page.want) {
			t.Errorf("%s = %d %s, want %s", page.query, rec.Code, rec.Body, page.want)
		}
	}
}

// TestACredentialedPreviewGoesThroughTheGate: a request that presents a
// credential is never answered signed out. A bad one is the gate's 401; a
// good one reads the signed-in preview from the whole schema.
func TestACredentialedPreviewGoesThroughTheGate(t *testing.T) {
	h := signedOutServer(t, nil)
	if rec := do(t, h, http.MethodPost, "/v1/invites/preview", "revoked", fmt.Sprintf(`{"token":%q}`, signedOutWSToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("REST with a bad bearer = %d %s, want 401", rec.Code, rec.Body)
	}
	query := signedOutGQL(`query($t: String!) { workspaceInvitePreview(token: $t) { workspaceName } }`, map[string]any{"t": signedOutWSToken})
	if rec := do(t, h, http.MethodPost, "/graphql", "revoked", query); rec.Code != http.StatusUnauthorized {
		t.Errorf("GraphQL with a bad bearer = %d %s, want 401", rec.Code, rec.Body)
	}
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(query))
	req.AddCookie(&http.Cookie{Name: "ory_kratos_session", Value: "stale"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "acme") {
		t.Errorf("GraphQL with a session cookie was answered signed out: %d %s", rec.Code, rec.Body)
	}
	// The signed-in schema has alreadyMember; the signed-out one does not.
	signedIn := do(t, h, http.MethodPost, "/graphql", testToken, signedOutGQL(`query($t: String!) { workspaceInvitePreview(token: $t) { alreadyMember } }`, map[string]any{"t": signedOutWSToken}))
	if signedIn.Code != http.StatusOK || strings.Contains(signedIn.Body.String(), "Cannot query field") {
		t.Errorf("GraphQL with a good bearer = %d %s, want the signed-in schema", signedIn.Code, signedIn.Body)
	}
}

// TestSignedOutPreviewsShareTheClientAddressLimiter is DoD 4's limit: the
// signed-out previews spend the shared limiter's budget of the client
// address, so a run of guessed tokens is shed with 429 before the store.
func TestSignedOutPreviewsShareTheClientAddressLimiter(t *testing.T) {
	h := signedOutServer(t, NewRateLimiter(60, 1))
	rest := fmt.Sprintf(`{"token":%q}`, signedOutWSToken)
	if rec := do(t, h, http.MethodPost, "/v1/invites/preview", "", rest); rec.Code != http.StatusOK {
		t.Fatalf("first signed-out preview = %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, http.MethodPost, "/v1/invites/preview", "", rest); rec.Code != http.StatusTooManyRequests {
		t.Errorf("second REST signed-out preview past a budget of 1 = %d, want 429", rec.Code)
	}
	gql := signedOutGQL(`query($t: String!) { workspaceInvitePreview(token: $t) { workspaceName } }`, map[string]any{"t": signedOutWSToken})
	if rec := do(t, h, http.MethodPost, "/graphql", "", gql); rec.Code != http.StatusTooManyRequests {
		t.Errorf("GraphQL signed-out preview past the same budget = %d, want 429", rec.Code)
	}
}

// TestTheSignedOutSchemaIsTheSignedInOnesSubset: every type and field the
// signed-out schema has, the signed-in one has under the same name with the
// same type, so the dashboard's signed-out document is valid signed in too.
func TestTheSignedOutSchemaIsTheSignedInOnesSubset(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	signedOut, err := srv.newSignedOutSchema()
	if err != nil {
		t.Fatal(err)
	}
	full, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	signedOutRoot, fullRoot := signedOut.QueryType().Fields(), full.QueryType().Fields()
	if len(signedOutRoot) != 2 {
		t.Errorf("the signed-out root has %d fields, want the two previews", len(signedOutRoot))
	}
	for name, field := range signedOutRoot {
		peer, ok := fullRoot[name]
		if !ok || peer.Type.String() != field.Type.String() {
			t.Fatalf("Query.%s: signed out %s, signed in %v", name, field.Type, peer)
		}
		for i, arg := range field.Args {
			if i >= len(peer.Args) || peer.Args[i].Name() != arg.Name() || peer.Args[i].Type.String() != arg.Type.String() {
				t.Errorf("Query.%s(%s: %s) differs signed in", name, arg.Name(), arg.Type)
			}
		}
		object := graphql.GetNamed(field.Type).(*graphql.Object)
		peerObject := graphql.GetNamed(peer.Type).(*graphql.Object)
		for fieldName, f := range object.Fields() {
			pf, ok := peerObject.Fields()[fieldName]
			if !ok || pf.Type.String() != f.Type.String() {
				t.Errorf("%s.%s: signed out %s, signed in %v", object.Name(), fieldName, f.Type, pf)
			}
		}
	}
}
