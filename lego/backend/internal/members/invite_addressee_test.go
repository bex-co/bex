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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// invite_addressee_test.go is w10/m1104: as on Render, an invite joins only
// the person it was sent to, and only when they accept it. Accepting an
// invite signed in as another email is one refusal on every surface, Render's
// sentence by token and an invalid invite by id; the invitee reads their own
// pending invites and accepts one by id.

// Well-formed capabilities built by expression, so no literal looks like a key.
var (
	wsInviteToken  = strings.Repeat("0123456789abcdef", 2)
	orgInviteToken = strings.Repeat("fedcba9876543210", 2)
)

// addresseeFixture is a Scale workspace inside org-1 with one pending
// workspace invite and one pending org invite, both to bob@example.com.
func addresseeFixture() *fakeOrgInviteStore {
	st := newFakeOrgInviteStore()
	st.seedMember("admin-1", "admin")
	st.invites["inv-ws"] = store.Invite{
		ID: "inv-ws", TenantID: "tea-1", Email: "bob@example.com", Role: "developer",
		Token: wsInviteToken, InvitedBy: "admin-1", CreatedAt: time.Unix(10, 0), ExpiresAt: time.Now().Add(time.Hour),
	}
	st.orgInvites["inv-org"] = store.OrganizationInvite{
		ID: "inv-org", OrganizationID: "org-1", Email: "bob@example.com", Role: core.OrgRoleMember,
		Token: orgInviteToken, InvitedBy: "admin-1", CreatedAt: time.Unix(11, 0), ExpiresAt: time.Now().Add(time.Hour),
	}
	return st
}

func addresseeService(st *fakeOrgInviteStore) (*Service, *fakeGranter, *fakeOrgTupleWriter) {
	g := newFakeGranter()
	orgTuples := &fakeOrgTupleWriter{}
	s := svc(st, g, nil, allowAll{})
	s.OrgTuples = orgTuples
	s.Identities = fakeIdentities{"admin-1": {Email: "admin@example.com"}}
	return s, g, orgTuples
}

// surfaceCall is one adapter's answer: the stable code, the message, the
// REST status (0 elsewhere) and the decoded success body.
type surfaceCall struct {
	code, msg string
	status    int
	body      map[string]any
}

func restCall(t *testing.T, s *Service, ctx context.Context, method, path, body string) surfaceCall {
	t.Helper()
	mux := http.NewServeMux()
	s.RegisterREST(mux)
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, reader).WithContext(ctx))
	out := surfaceCall{status: rec.Code}
	if rec.Code >= 300 {
		var e struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		out.code, out.msg = e.Code, e.Message
		return out
	}
	var decoded any
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("REST %s %s decode %s: %v", method, path, rec.Body, err)
	}
	if m, ok := decoded.(map[string]any); ok {
		out.body = m
	} else {
		out.body = map[string]any{"list": decoded}
	}
	return out
}

func gqlCall(t *testing.T, s *Service, ctx context.Context, req string, vars map[string]any) surfaceCall {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: s.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: req, VariableValues: vars, Context: ctx})
	if len(result.Errors) > 0 {
		code, _ := result.Errors[0].Extensions["code"].(string)
		return surfaceCall{code: code, msg: result.Errors[0].Message}
	}
	b, _ := json.Marshal(result.Data)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	return surfaceCall{body: body}
}

func mcpCall(t *testing.T, s *Service, ctx context.Context, tool string, args map[string]any) surfaceCall {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	s.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("MCP %s: %v", tool, err)
	}
	if res.IsError {
		var out strings.Builder
		for _, c := range res.Content {
			if text, ok := c.(*mcp.TextContent); ok {
				out.WriteString(text.Text)
			}
		}
		code, msg, _ := strings.Cut(out.String(), ": ")
		return surfaceCall{code: code, msg: msg}
	}
	b, _ := json.Marshal(res.StructuredContent)
	var body map[string]any
	_ = json.Unmarshal(b, &body)
	return surfaceCall{body: body}
}

// TestInviteForAnotherEmailIsRefusedOnEverySurface is DoD 2: an account signed
// in with another email gets INVITE_EMAIL_MISMATCH and Render's sentence by
// token, and by id the INVITE_INVALID of an id that names nothing, for a
// workspace invite on REST, GraphQL and MCP and for an org invite on GraphQL
// and MCP, and nothing is written: no membership, no tuple, the invite still
// pending.
func TestInviteForAnotherEmailIsRefusedOnEverySurface(t *testing.T) {
	carol := ctxAs("carol", "carol@example.com")
	calls := map[string]func(s *Service) surfaceCall{
		"REST accept by token": func(s *Service) surfaceCall {
			return restCall(t, s, carol, http.MethodPost, "/v1/invites/accept", `{"token":"`+wsInviteToken+`"}`)
		},
		"REST accept by id": func(s *Service) surfaceCall {
			return restCall(t, s, carol, http.MethodPost, "/v1/invites/accept", `{"inviteId":"inv-ws"}`)
		},
		"GraphQL acceptWorkspaceInvite": func(s *Service) surfaceCall {
			return gqlCall(t, s, carol, `mutation($t: String!) { acceptWorkspaceInvite(token: $t) { workspaceId } }`, map[string]any{"t": wsInviteToken})
		},
		"GraphQL acceptWorkspaceInvite by id": func(s *Service) surfaceCall {
			return gqlCall(t, s, carol, `mutation { acceptWorkspaceInvite(inviteId: "inv-ws") { workspaceId } }`, nil)
		},
		"MCP accept_workspace_invite": func(s *Service) surfaceCall {
			return mcpCall(t, s, carol, "accept_workspace_invite", map[string]any{"token": wsInviteToken})
		},
		"MCP accept_workspace_invite by id": func(s *Service) surfaceCall {
			return mcpCall(t, s, carol, "accept_workspace_invite", map[string]any{"inviteId": "inv-ws"})
		},
		"GraphQL acceptOrganizationInvite": func(s *Service) surfaceCall {
			return gqlCall(t, s, carol, `mutation($t: String!) { acceptOrganizationInvite(token: $t) { organizationId } }`, map[string]any{"t": orgInviteToken})
		},
		"GraphQL acceptOrganizationInvite by id": func(s *Service) surfaceCall {
			return gqlCall(t, s, carol, `mutation { acceptOrganizationInvite(inviteId: "inv-org") { organizationId } }`, nil)
		},
		"MCP accept_organization_invite": func(s *Service) surfaceCall {
			return mcpCall(t, s, carol, "accept_organization_invite", map[string]any{"token": orgInviteToken})
		},
		"MCP accept_organization_invite by id": func(s *Service) surfaceCall {
			return mcpCall(t, s, carol, "accept_organization_invite", map[string]any{"inviteId": "inv-org"})
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			st := addresseeFixture()
			s, g, orgTuples := addresseeService(st)
			got := call(s)
			want := surfaceCall{code: InviteErrorEmailMismatch, msg: InviteEmailMismatchMessage, status: http.StatusForbidden}
			if strings.HasSuffix(name, "by id") {
				want = surfaceCall{code: InviteErrorInvalid, msg: "invite is invalid", status: http.StatusNotFound}
			}
			if got.code != want.code || got.msg != want.msg {
				t.Errorf("answer = %q %q, want %q %q", got.code, got.msg, want.code, want.msg)
			}
			if strings.HasPrefix(name, "REST") && got.status != want.status {
				t.Errorf("REST status = %d, want %d", got.status, want.status)
			}
			if _, joined := st.members["carol"]; joined {
				t.Error("another email joined the workspace")
			}
			if _, joined := st.orgMembers["carol"]; joined {
				t.Error("another email joined the organization")
			}
			if len(g.granted) != 0 || len(orgTuples.writes) != 0 {
				t.Errorf("tuples written: workspace=%v org=%v", g.granted, orgTuples.writes)
			}
			if st.invites["inv-ws"].AcceptedAt != nil || st.orgInvites["inv-org"].AcceptedAt != nil {
				t.Error("a refused accept spent the invite")
			}
		})
	}
}

// TestInviteeAcceptsWhateverTheCaseOfTheirEmail: addresses compare
// case-insensitively, as the invite itself stores the address lowercased.
func TestInviteeAcceptsWhateverTheCaseOfTheirEmail(t *testing.T) {
	st := addresseeFixture()
	s, _, orgTuples := addresseeService(st)
	bob := ctxAs("bob", "Bob@Example.COM")
	acc, err := s.AcceptInvite(bob, InviteRef{Token: wsInviteToken})
	if err != nil || acc.WorkspaceID != "tea-1" || acc.Role != "DEVELOPER" {
		t.Fatalf("accept = %+v, %v", acc, err)
	}
	if m, ok := st.members["bob"]; !ok || m.Role != "developer" {
		t.Errorf("membership = %+v", st.members["bob"])
	}
	org, err := s.AcceptOrganizationInvite(bob, InviteRef{ID: "inv-org"})
	if err != nil || org.OrganizationID != "org-1" || !org.Joined {
		t.Fatalf("org accept = %+v, %v", org, err)
	}
	if len(orgTuples.writes) != 1 {
		t.Errorf("org tuples = %v, want the new member's", orgTuples.writes)
	}
}

// TestInviteeReadsOnlyTheirOwnInvitesOnEverySurface is t002: the invitee lists
// their pending workspace invites on REST, GraphQL and MCP and their org
// invites on GraphQL and MCP, with the same ids and no token; another caller
// lists none of them; reading joins nothing.
func TestInviteeReadsOnlyTheirOwnInvitesOnEverySurface(t *testing.T) {
	st := addresseeFixture()
	s, _, _ := addresseeService(st)
	bob := ctxAs("bob", "bob@example.com")
	carol := ctxAs("carol", "carol@example.com")

	listed := func(ctx context.Context) map[string][]any {
		return map[string][]any{
			"REST":        asList(restCall(t, s, ctx, http.MethodGet, "/v1/viewer/invites", "").body["list"]),
			"GraphQL":     asList(gqlCall(t, s, ctx, `{ viewerWorkspaceInvites { id workspaceId workspaceName role inviterEmail expiresAt } }`, nil).body["viewerWorkspaceInvites"]),
			"MCP":         asList(mcpCall(t, s, ctx, "list_viewer_workspace_invites", nil).body["invites"]),
			"GraphQL org": asList(gqlCall(t, s, ctx, `{ viewerOrganizationInvites { id organizationId organizationName role inviterEmail } }`, nil).body["viewerOrganizationInvites"]),
			"MCP org":     asList(mcpCall(t, s, ctx, "list_viewer_organization_invites", nil).body["invites"]),
		}
	}
	for surface, invites := range listed(bob) {
		if len(invites) != 1 {
			t.Fatalf("%s: bob's invites = %v, want one", surface, invites)
		}
		inv := invites[0].(map[string]any)
		wantID, wantName := "inv-ws", "acme"
		if strings.HasSuffix(surface, "org") {
			wantID, wantName = "inv-org", "Acme Org"
			if inv["organizationName"] != wantName || inv["role"] != "MEMBER" {
				t.Errorf("%s: invite = %v", surface, inv)
			}
		} else if inv["workspaceName"] != wantName || inv["workspaceId"] != "tea-1" || inv["role"] != "DEVELOPER" {
			t.Errorf("%s: invite = %v", surface, inv)
		}
		if inv["id"] != wantID || inv["inviterEmail"] != "admin@example.com" {
			t.Errorf("%s: invite = %v, want id %s from admin@example.com", surface, inv, wantID)
		}
		if _, leaked := inv["token"]; leaked {
			t.Errorf("%s: a received invite carries its token", surface)
		}
	}
	for surface, invites := range listed(carol) {
		if len(invites) != 0 {
			t.Errorf("%s: carol reads bob's invites: %v", surface, invites)
		}
	}
	// An empty answer is an empty array, never null.
	mux := http.NewServeMux()
	s.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/viewer/invites", nil).WithContext(carol))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != "[]" {
		t.Errorf("carol's REST invites = %d %s, want 200 []", rec.Code, got)
	}
	if len(st.members) != 1 || len(st.orgMembers) != 0 {
		t.Errorf("reading invites joined someone: members=%v org=%v", st.members, st.orgMembers)
	}
}

func asList(v any) []any {
	list, _ := v.([]any)
	return list
}

// TestInviteeAcceptsByIDOnEverySurface: the id from the invitee's list joins
// them on each surface.
func TestInviteeAcceptsByIDOnEverySurface(t *testing.T) {
	bob := ctxAs("bob", "bob@example.com")
	for name, accept := range map[string]func(s *Service) surfaceCall{
		"REST": func(s *Service) surfaceCall {
			return restCall(t, s, bob, http.MethodPost, "/v1/invites/accept", `{"inviteId":"inv-ws"}`)
		},
		"GraphQL": func(s *Service) surfaceCall {
			return gqlCall(t, s, bob, `mutation { acceptWorkspaceInvite(inviteId: "inv-ws") { workspaceId role } }`, nil)
		},
		"MCP": func(s *Service) surfaceCall {
			return mcpCall(t, s, bob, "accept_workspace_invite", map[string]any{"inviteId": "inv-ws"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			st := addresseeFixture()
			s, _, _ := addresseeService(st)
			if got := accept(s); got.code != "" {
				t.Fatalf("accept refused: %q %q", got.code, got.msg)
			}
			if m, ok := st.members["bob"]; !ok || m.Role != "developer" {
				t.Errorf("membership = %+v", st.members)
			}
		})
	}
	for name, accept := range map[string]func(s *Service) surfaceCall{
		"GraphQL org": func(s *Service) surfaceCall {
			return gqlCall(t, s, bob, `mutation { acceptOrganizationInvite(inviteId: "inv-org") { organizationId joined } }`, nil)
		},
		"MCP org": func(s *Service) surfaceCall {
			return mcpCall(t, s, bob, "accept_organization_invite", map[string]any{"inviteId": "inv-org"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			st := addresseeFixture()
			s, _, _ := addresseeService(st)
			if got := accept(s); got.code != "" {
				t.Fatalf("accept refused: %q %q", got.code, got.msg)
			}
			if m, ok := st.orgMembers["bob"]; !ok || m.Role != core.OrgRoleMember {
				t.Errorf("org membership = %+v", st.orgMembers)
			}
		})
	}
}

// TestAcceptNamesOneInvite: an accept naming neither a token nor an id is
// refused before the store.
func TestAcceptNamesOneInvite(t *testing.T) {
	st := addresseeFixture()
	s, _, _ := addresseeService(st)
	bob := ctxAs("bob", "bob@example.com")
	if _, err := s.AcceptInvite(bob, InviteRef{Token: " ", ID: " "}); !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != InviteErrorInvalid {
		t.Errorf("workspace: %v, want %s", err, InviteErrorInvalid)
	}
	if _, err := s.AcceptOrganizationInvite(bob, InviteRef{}); !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != InviteErrorInvalid {
		t.Errorf("org: %v, want %s", err, InviteErrorInvalid)
	}
	if st.storeCalls != 0 {
		t.Errorf("store reached %d time(s)", st.storeCalls)
	}
}

// TestInvitesNeedAVerifiedEmail: with BEX_REQUIRE_VERIFIED_INVITE_EMAIL an
// address Kratos has not verified neither reads nor accepts the invites sent
// to it, so registering a not-yet-signed-up invitee's address claims nothing.
// A human OAuth token, which carries no email, is judged by the identity
// provider's record.
func TestInvitesNeedAVerifiedEmail(t *testing.T) {
	st := addresseeFixture()
	s, _, _ := addresseeService(st)
	s.RequireVerifiedInviteEmail = true
	unverified := core.WithIdentity(context.Background(), core.Identity{Subject: "squatter", Method: "session", Human: true, Email: "bob@example.com"})
	if _, err := s.AcceptInvite(unverified, InviteRef{Token: wsInviteToken}); codedErrorCode(err) != core.CodeEmailVerificationRequired {
		t.Errorf("accept: %v, want %s", err, core.CodeEmailVerificationRequired)
	}
	if _, err := s.ListReceivedInvites(unverified); codedErrorCode(err) != core.CodeEmailVerificationRequired {
		t.Errorf("list: %v, want %s", err, core.CodeEmailVerificationRequired)
	}
	if _, joined := st.members["squatter"]; joined {
		t.Fatal("an unverified address joined")
	}

	s.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	oauth := core.WithIdentity(context.Background(), core.Identity{
		Subject: "bob", Method: core.MethodOAuth2, ClientID: "bex-cli", Human: true, PlatformClient: true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
	s.Identities = fakeIdentities{"bob": {Email: "bob@example.com", EmailVerified: false}}
	if _, err := s.AcceptInvite(oauth, InviteRef{Token: wsInviteToken}); codedErrorCode(err) != core.CodeEmailVerificationRequired {
		t.Errorf("unverified OAuth accept: %v, want %s", err, core.CodeEmailVerificationRequired)
	}
	s.Identities = fakeIdentities{"bob": {Email: "bob@example.com", EmailVerified: true}}
	if acc, err := s.AcceptInvite(oauth, InviteRef{Token: wsInviteToken}); err != nil || acc.WorkspaceID != "tea-1" {
		t.Errorf("verified OAuth accept = %+v, %v", acc, err)
	}
}
