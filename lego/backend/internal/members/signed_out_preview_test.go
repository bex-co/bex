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

package members

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
)

// signed_out_preview_test.go is w10/m1207: a signed-out invitee's sign-up
// page reads what Render's reads from teamInvite(code) and orgInvite(code)
// without a session. The emailed token answers the workspace's name and
// inviter (the org's name), nothing that depends on who asks, and a dead link
// is refused by the codes the signed-in preview answers.

// signedOutREST is the REST handler the api server mounts for a request with
// no credential; ctx carries no identity.
func signedOutREST(t *testing.T, s *Service, token string) (surfaceCall, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/invites/preview", strings.NewReader(fmt.Sprintf(`{"token":%q}`, token)))
	s.SignedOutInvitePreviewHandler().ServeHTTP(rec, req.WithContext(context.Background()))
	out := surfaceCall{status: rec.Code}
	if rec.Code >= 300 {
		var e struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		out.code, out.msg = e.Code, e.Message
		return out, rec.Header()
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out.body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out, rec.Header()
}

// signedOutGraphQL runs req against the signed-out schema with no identity.
func signedOutGraphQL(t *testing.T, s *Service, req string) surfaceCall {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.SignedOutGraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: req, Context: context.Background()})
	if len(result.Errors) > 0 {
		code, _ := result.Errors[0].Extensions["code"].(string)
		return surfaceCall{code: code, msg: result.Errors[0].Message}
	}
	b, _ := json.Marshal(result.Data)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	return surfaceCall{body: body}
}

const (
	signedOutWorkspaceFields    = "inviteId workspaceId workspaceName inviterEmail inviterName"
	signedOutOrganizationFields = "inviteId organizationId organizationName"
)

// signedOutPreviews is the signed-out previews of the fixture's two tokens on
// each surface that answers one: REST and GraphQL for the workspace invite,
// GraphQL for the org's.
func signedOutPreviews(t *testing.T, s *Service, wsToken, orgToken string) map[string]surfaceCall {
	t.Helper()
	unwrap := func(c surfaceCall, key string) surfaceCall {
		if c.code == "" {
			c.body, _ = c.body[key].(map[string]any)
		}
		return c
	}
	rest, _ := signedOutREST(t, s, wsToken)
	return map[string]surfaceCall{
		"REST":        rest,
		"GraphQL":     unwrap(signedOutGraphQL(t, s, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { %s } }`, wsToken, signedOutWorkspaceFields)), "workspaceInvitePreview"),
		"GraphQL org": unwrap(signedOutGraphQL(t, s, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { %s } }`, orgToken, signedOutOrganizationFields)), "organizationInvitePreview"),
	}
}

// TestASignedOutPreviewNamesTheInviteAndNothingElse: without a session, a
// live workspace token answers the workspace and the inviter, and an org
// token the org, as Render's teamInvite and orgInvite do; no role and no
// membership, which belong to a caller there is none of. GraphQL has no such
// field to select, and REST does not send one.
func TestASignedOutPreviewNamesTheInviteAndNothingElse(t *testing.T) {
	st := addresseeFixture()
	s, _, _ := addresseeService(st)
	s.Identities = fakeIdentities{"admin-1": {Email: "admin@example.com", Name: "Ada Admin"}}

	want := map[string]map[string]any{
		"REST":        {"inviteId": "inv-ws", "workspaceId": "tea-1", "workspaceName": "acme", "inviterEmail": "admin@example.com", "inviterName": "Ada Admin"},
		"GraphQL":     {"inviteId": "inv-ws", "workspaceId": "tea-1", "workspaceName": "acme", "inviterEmail": "admin@example.com", "inviterName": "Ada Admin"},
		"GraphQL org": {"inviteId": "inv-org", "organizationId": "org-1", "organizationName": "Acme Org"},
	}
	for surface, c := range signedOutPreviews(t, s, wsInviteToken, orgInviteToken) {
		if c.code != "" {
			t.Fatalf("%s: refused %s %s", surface, c.code, c.msg)
		}
		if !maps.Equal(c.body, want[surface]) {
			t.Errorf("%s: preview = %v, want exactly %v", surface, c.body, want[surface])
		}
	}

	for _, field := range []string{"role", "alreadyMember", "invitee", "email"} {
		if c := signedOutGraphQL(t, s, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { %s } }`, wsInviteToken, field)); c.code != "" || !strings.Contains(c.msg, "Cannot query field") {
			t.Errorf("signed-out workspace preview selects %q: %+v, want a validation error", field, c)
		}
	}
	for _, field := range []string{"role", "alreadyMember", "inviterEmail", "inviterName"} {
		if c := signedOutGraphQL(t, s, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { %s } }`, orgInviteToken, field)); c.code != "" || !strings.Contains(c.msg, "Cannot query field") {
			t.Errorf("signed-out org preview selects %q: %+v, want a validation error", field, c)
		}
	}
	if c := signedOutGraphQL(t, s, `{ viewerWorkspaceInvites { id } }`); !strings.Contains(c.msg, "Cannot query field") {
		t.Errorf("the signed-out schema answers another field: %+v", c)
	}
}

// TestASignedOutPreviewOfAnUnnamedInviterCarriesTheEmailAlone: as signed in,
// an inviter with no Kratos name is named by email (REST omits the name,
// GraphQL answers null), as Render's sign-up page then has invitedByEmail.
func TestASignedOutPreviewOfAnUnnamedInviterCarriesTheEmailAlone(t *testing.T) {
	s, _, _ := addresseeService(addresseeFixture())
	rest, header := signedOutREST(t, s, wsInviteToken)
	if _, ok := rest.body["inviterName"]; ok || rest.body["inviterEmail"] != "admin@example.com" {
		t.Errorf("REST preview = %v, want the inviter's email and no name", rest.body)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store: the preview is a bearer's", got)
	}
	gql := signedOutGraphQL(t, s, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { inviterEmail inviterName } }`, wsInviteToken))
	preview, _ := gql.body["workspaceInvitePreview"].(map[string]any)
	if name, ok := preview["inviterName"]; !ok || name != nil || preview["inviterEmail"] != "admin@example.com" {
		t.Errorf("GraphQL preview = %v, want inviterName null beside the email", gql.body)
	}
}

// TestASignedOutPreviewRefusesADeadLinkAsTheSignedInOneDoes: an unknown,
// malformed, revoked, used or lapsed token answers the code the signed-in
// preview answers, on every signed-out surface, so the sign-up page tells a
// live link from a dead one as the dashboard home does. A malformed token is
// refused before the store is read.
func TestASignedOutPreviewRefusesADeadLinkAsTheSignedInOneDoes(t *testing.T) {
	bob := ctxAs("bob", "bob@example.com")
	unknown := strings.Repeat("ab", 16)
	for _, tc := range []struct {
		name             string
		wsToken, orgTok  string
		mutate           func(t *testing.T, s *Service, st *fakeOrgInviteStore)
		want             string
		wantNoStoreReads bool
	}{
		{name: "unknown", wsToken: unknown, orgTok: unknown, want: InviteErrorInvalid},
		{name: "malformed", wsToken: strings.ToUpper(wsInviteToken), orgTok: orgInviteToken + "00", want: InviteErrorInvalid, wantNoStoreReads: true},
		{name: "revoked", wsToken: wsInviteToken, orgTok: orgInviteToken, want: InviteErrorInvalid, mutate: func(_ *testing.T, _ *Service, st *fakeOrgInviteStore) {
			delete(st.invites, "inv-ws")
			delete(st.orgInvites, "inv-org")
		}},
		{name: "used", wsToken: wsInviteToken, orgTok: orgInviteToken, want: InviteErrorAlreadyAccepted, mutate: func(t *testing.T, s *Service, _ *fakeOrgInviteStore) {
			if _, err := s.AcceptInvite(bob, InviteRef{Token: wsInviteToken}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.AcceptOrganizationInvite(bob, InviteRef{Token: orgInviteToken}); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "lapsed", wsToken: wsInviteToken, orgTok: orgInviteToken, want: InviteErrorExpired, mutate: func(_ *testing.T, _ *Service, st *fakeOrgInviteStore) {
			inv := st.invites["inv-ws"]
			inv.ExpiresAt = time.Now().Add(-time.Minute)
			st.invites["inv-ws"] = inv
			org := st.orgInvites["inv-org"]
			org.ExpiresAt = time.Now().Add(-time.Minute)
			st.orgInvites["inv-org"] = org
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := addresseeFixture()
			s, _, _ := addresseeService(st)
			if tc.mutate != nil {
				tc.mutate(t, s, st)
			}
			st.storeCalls = 0
			signedOut := signedOutPreviews(t, s, tc.wsToken, tc.orgTok)
			if tc.wantNoStoreReads && st.storeCalls != 0 {
				t.Errorf("a malformed token cost %d store reads, want none", st.storeCalls)
			}
			for surface, c := range signedOut {
				if c.code != tc.want {
					t.Errorf("signed out, %s: %q %v, want %s", surface, c.code, c.body, tc.want)
				}
			}
			rest, _ := signedOutREST(t, s, tc.wsToken)
			signedIn := restCall(t, s, bob, http.MethodPost, "/v1/invites/preview", fmt.Sprintf(`{"token":%q}`, tc.wsToken))
			if rest.status != signedIn.status || rest.code != signedIn.code || rest.msg != signedIn.msg {
				t.Errorf("REST signed out answers %d %s %q, signed in %d %s %q: want the same refusal",
					rest.status, rest.code, rest.msg, signedIn.status, signedIn.code, signedIn.msg)
			}
		})
	}
}

// TestTheSignedInPreviewsAnswerEverySignedOutField: MCP, which is always
// signed in, and the signed-in REST and GraphQL previews answer each field
// the signed-out preview shares with them, with the same value, so a client
// reads the name and the inviter the same way whichever it calls.
func TestTheSignedInPreviewsAnswerEverySignedOutField(t *testing.T) {
	st := addresseeFixture()
	s, _, _ := addresseeService(st)
	s.Identities = fakeIdentities{"admin-1": {Email: "admin@example.com", Name: "Ada Admin"}}
	bob := ctxAs("bob", "bob@example.com")

	signedOut := signedOutPreviews(t, s, wsInviteToken, orgInviteToken)
	unwrap := func(c surfaceCall, key string) surfaceCall {
		if c.code == "" {
			c.body, _ = c.body[key].(map[string]any)
		}
		return c
	}
	signedIn := map[string]struct {
		call surfaceCall
		like string
	}{
		"REST":        {restCall(t, s, bob, http.MethodPost, "/v1/invites/preview", fmt.Sprintf(`{"token":%q}`, wsInviteToken)), "REST"},
		"GraphQL":     {unwrap(gqlCall(t, s, bob, fmt.Sprintf(`{ workspaceInvitePreview(token: %q) { %s } }`, wsInviteToken, signedOutWorkspaceFields), nil), "workspaceInvitePreview"), "GraphQL"},
		"MCP":         {mcpCall(t, s, bob, "preview_workspace_invite", map[string]any{"token": wsInviteToken}), "REST"},
		"GraphQL org": {unwrap(gqlCall(t, s, bob, fmt.Sprintf(`{ organizationInvitePreview(token: %q) { %s } }`, orgInviteToken, signedOutOrganizationFields), nil), "organizationInvitePreview"), "GraphQL org"},
		"MCP org":     {mcpCall(t, s, bob, "preview_organization_invite", map[string]any{"token": orgInviteToken}), "GraphQL org"},
	}
	for surface, got := range signedIn {
		if got.call.code != "" {
			t.Fatalf("signed in, %s: refused %s %s", surface, got.call.code, got.call.msg)
		}
		want := signedOut[got.like].body
		for _, field := range slices.Sorted(maps.Keys(want)) {
			if got.call.body[field] != want[field] {
				t.Errorf("signed in, %s: %s = %v, the signed-out preview answers %v", surface, field, got.call.body[field], want[field])
			}
		}
	}
}
