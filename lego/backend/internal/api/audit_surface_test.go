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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeAuditStore is a minimal audit.AuditStore returning canned rows —
// t007's parity check: REST and GraphQL must render the same store data
// identically, so the fixture is shared between both requests in one test.
type fakeAuditStore struct {
	rows      []store.AuditRow
	gotFilter store.AuditFilter
}

func (f *fakeAuditStore) ListAuditEvents(_ context.Context, workspaceID string, filter store.AuditFilter) ([]store.AuditRow, error) {
	f.gotFilter = filter
	var out []store.AuditRow
	for _, r := range f.rows {
		if r.WorkspaceID == workspaceID && (filter.Verbs == nil || slices.Contains(filter.Verbs, r.Verb)) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeAuditStore) PurgeAuditEvents(context.Context, time.Time) (int64, error) { return 0, nil }
func (f *fakeAuditStore) PurgeSSHSessions(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeAuditStore) PurgeCLITelemetryEvents(context.Context, time.Time) (int64, error) {
	return 0, nil
}

type auditUserIDs map[string]string

func (f auditUserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := f[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

type auditEmails map[string]string

func (f auditEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if email, ok := f[s]; ok {
			out[s] = email
		}
	}
	return out, nil
}

type fakeOrganizationAuditStore struct{ *fakeAuditStore }

func (fakeOrganizationAuditStore) OrganizationRole(_ context.Context, orgID, _ string) (store.Organization, string, error) {
	return store.Organization{ID: orgID}, core.OrgRoleOwner, nil
}

func TestPolicyAndOrgPaymentMethodAuditSurfaces(t *testing.T) {
	at := time.Now().UTC()
	st := fakeOrganizationAuditStore{&fakeAuditStore{rows: []store.AuditRow{
		{ID: "aud-policy", WorkspaceID: "tea-a", Caller: "user-x", CallerMethod: "session",
			Verb: core.AuditVerbSetOverlappingDeployPolicy, Resource: core.WorkspaceObject("tea-a"),
			Outcome: string(core.AuditAllowed), At: at, OverlappingDeployPolicy: store.OverlapOverride},
		{ID: "aud-payment", WorkspaceID: "org-a", Verb: core.AuditVerbOrgUpdatePaymentMethod,
			Resource: core.OrganizationObject("org-a"), Outcome: string(core.AuditAllowed), At: at},
	}}}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{Audit: &audit.Service{Base: base, Store: st}})
	for _, tc := range []struct {
		path, query, field, event, actor string
	}{
		{"/v1/owners/tea-a/audit-logs", `auditLogs(ownerId: "tea-a")`, "auditLogs", "ChangeWorkspaceDeployHandlingEvent", "user"},
		{"/v1/organizations/org-a/audit-logs", `organizationAuditLogs(organizationId: "org-a")`, "organizationAuditLogs", "UpdateOrgPaymentMethodEvent", "system"},
	} {
		res := do(t, h, "GET", tc.path, testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", tc.path, res.Code, res.Body.String())
		}
		var rows []struct {
			AuditLog struct {
				Event, Status string
				Actor         struct{ Type string }
				Metadata      map[string]string
			}
		}
		if err := json.Unmarshal(res.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].AuditLog.Event != tc.event || rows[0].AuditLog.Actor.Type != tc.actor || rows[0].AuditLog.Status != "success" {
			t.Fatalf("REST %s: %+v", tc.path, rows)
		}
		data := gql(t, h, "{ "+tc.query+" { action status metadata { overlappingDeployPolicy } } }")
		list := data[tc.field].([]any)
		if len(list) != 1 {
			t.Fatalf("GraphQL %s = %v", tc.field, list)
		}
		event := list[0].(map[string]any)
		if event["action"] != tc.event || event["status"] != "success" {
			t.Errorf("GraphQL %s = %v", tc.field, event)
		}
		if tc.field == "auditLogs" {
			if rows[0].AuditLog.Metadata["overlappingDeployPolicy"] != store.OverlapOverride ||
				event["metadata"].(map[string]any)["overlappingDeployPolicy"] != store.OverlapOverride {
				t.Errorf("workspace policy metadata: REST %v, GraphQL %v", rows[0].AuditLog.Metadata, event)
			}
		}
	}
}

// TestAuditListsAnswerRendersEventsUnlessAsked is w22/m903 through the
// composed server, whose OpenAPI gate refuses a query parameter Render's
// operation does not declare and whose responses are validated against the
// pinned schema: both REST lists answer only Render's events,
// includeBexEvents=true adds bex's own rows (read through the unvalidated
// handler, as they are outside Render's enum by design), any other value is a
// 400 naming it, and GraphQL reads every row. A row of an event Render
// documents but its enum lacks is one of the rows the opt-in adds (w22/060):
// UpdateAutoDeployEvent was, and since Render's 2026-12-14 document carries it
// (round 14, w2/m1156) it is in the default.
func TestAuditListsAnswerRendersEventsUnlessAsked(t *testing.T) {
	at := time.Now().UTC()
	st := fakeOrganizationAuditStore{&fakeAuditStore{rows: []store.AuditRow{
		{ID: "aud-create", WorkspaceID: "tea-a", Verb: "apps.Create", Resource: core.WorkspaceObject("tea-a"), Outcome: string(core.AuditAllowed), At: at},
		{ID: "aud-resend", WorkspaceID: "tea-a", Verb: "members.ResendInvite", Resource: core.WorkspaceObject("tea-a"), Outcome: string(core.AuditAllowed), At: at.Add(-time.Second)},
		{ID: "aud-autodeploy", WorkspaceID: "tea-a", Verb: core.AuditVerbSetAutoDeploy, Resource: core.WorkspaceObject("tea-a"), Outcome: string(core.AuditAllowed), At: at.Add(-2 * time.Second)},
		{ID: "aud-org-invite", WorkspaceID: "org-a", Verb: core.AuditVerbOrgInvited, Resource: core.OrganizationObject("org-a"), Outcome: string(core.AuditAllowed), At: at},
		{ID: "aud-org-revoke", WorkspaceID: "org-a", Verb: "members.RevokeOrganizationInvite", Resource: core.OrganizationObject("org-a"), Outcome: string(core.AuditAllowed), At: at.Add(-time.Second)},
	}}}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{Audit: &audit.Service{Base: base, Store: st}})
	plain, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	events := func(h http.Handler, path string) []string {
		t.Helper()
		res := do(t, h, "GET", path, testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, res.Code, res.Body.String())
		}
		var rows []struct{ AuditLog struct{ Event string } }
		if err := json.Unmarshal(res.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, row := range rows {
			out = append(out, row.AuditLog.Event)
		}
		return out
	}
	for _, tc := range []struct {
		path, gqlQuery, gqlField string
		render, withBex          []string
	}{
		{"/v1/owners/tea-a/audit-logs", `{ auditLogs(ownerId: "tea-a") { action } }`, "auditLogs",
			[]string{"CreateServerEvent", "UpdateAutoDeployEvent"}, []string{"CreateServerEvent", "members.ResendInvite", "UpdateAutoDeployEvent"}},
		{"/v1/organizations/org-a/audit-logs", `{ organizationAuditLogs(organizationId: "org-a") { action } }`, "organizationAuditLogs",
			[]string{"InviteToOrgEvent"}, []string{"InviteToOrgEvent", "members.RevokeOrganizationInvite"}},
	} {
		if got := events(h, tc.path); !slices.Equal(got, tc.render) {
			t.Errorf("GET %s = %v, want Render's events %v", tc.path, got, tc.render)
		}
		if got := events(h, tc.path+"?includeBexEvents=false"); !slices.Equal(got, tc.render) {
			t.Errorf("GET %s?includeBexEvents=false = %v, want %v", tc.path, got, tc.render)
		}
		if got := events(plain, tc.path+"?includeBexEvents=true"); !slices.Equal(got, tc.withBex) {
			t.Errorf("GET %s?includeBexEvents=true = %v, want %v", tc.path, got, tc.withBex)
		}
		if res := do(t, h, "GET", tc.path+"?includeBexEvents=yes", testToken, ""); res.Code != http.StatusBadRequest ||
			!strings.Contains(res.Body.String(), "includeBexEvents must be true or false") {
			t.Errorf("GET %s?includeBexEvents=yes = %d %s, want a 400 naming the parameter", tc.path, res.Code, res.Body.String())
		}
		var actions []string
		for _, row := range gql(t, h, tc.gqlQuery)[tc.gqlField].([]any) {
			actions = append(actions, row.(map[string]any)["action"].(string))
		}
		if !slices.Equal(actions, tc.withBex) {
			t.Errorf("GraphQL %s actions = %v, want every row %v", tc.gqlField, actions, tc.withBex)
		}
	}
}

// TestAuditSurfaceParity is w4/m10's t007: REST's GET
// /v1/owners/{ownerId}/audit-logs and GraphQL's auditLogs(ownerId: …) both
// delegate to audit.Service.List, so the same store data must render
// identically on both — this asserts that rather than assuming it from the
// shared-verb architecture.
func TestAuditSurfaceParity(t *testing.T) {
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	maintenanceDisabled := false
	fakeStore := &fakeAuditStore{rows: []store.AuditRow{
		{ID: "aud-1", WorkspaceID: "tea-a", Caller: "user-x", CallerMethod: "session", Verb: "apps.SetMaintenanceMode", Resource: "workspace:tea-a", Outcome: string(core.AuditAllowed), At: at, MaintenanceModeTo: &maintenanceDisabled,
			SourceIP: "198.51.100.23", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0"},
		{ID: "aud-2", WorkspaceID: "tea-a", Caller: "user-y", CallerMethod: "oauth2", Verb: "workspaces.Delete", Resource: "workspace:tea-other", Outcome: string(core.AuditDenied), At: at.Add(-time.Minute)},
		// The person of aud-1 through their own OAuth token (bex login, w9/130).
		{ID: "aud-3", WorkspaceID: "tea-a", Caller: "user-x", CallerMethod: "oauth2", Verb: core.AuditVerbLogout, Resource: "workspace:tea-a", Outcome: string(core.AuditAllowed), At: at.Add(-2 * time.Minute)},
	}}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
	auditSvc := &audit.Service{Base: base, Store: fakeStore,
		UserIDs: auditUserIDs{"user-x": "own-00000000000000000007"},
		Emails:  auditEmails{"user-x": "ada@example.com", "user-y": "never@example.com"}}
	h, _ := serverWith(t, base, Deps{Audit: auditSvc})

	restBody := do(t, h, "GET", "/v1/owners/tea-a/audit-logs", testToken, "")
	if restBody.Code != 200 {
		t.Fatalf("REST audit-logs: %d %s", restBody.Code, restBody.Body.String())
	}
	// REST speaks Render's captured auditLog schema (w4/m26): event (not
	// action), actor an object, metadata a required string map, status the
	// closed success|error enum. GraphQL keeps bex's own dialect (flat actor,
	// action, denied) — the parity assertion below is the documented mapping,
	// not field-for-field equality.
	var restList []struct {
		AuditLog struct {
			ID        string `json:"id"`
			Timestamp string `json:"timestamp"`
			Event     string `json:"event"`
			Status    string `json:"status"`
			Actor     struct {
				Type  string `json:"type"`
				ID    string `json:"id"`
				Email string `json:"email"`
			} `json:"actor"`
			Metadata     map[string]string `json:"metadata"`
			Resource     string            `json:"resource"`
			ActorDeleted bool              `json:"actorDeleted"`
		} `json:"auditLog"`
		Cursor string `json:"cursor"`
	}
	if err := json.Unmarshal(restBody.Body.Bytes(), &restList); err != nil {
		t.Fatalf("decode REST: %v", err)
	}
	if len(restList) != 3 {
		t.Fatalf("REST list = %d events, want 3", len(restList))
	}

	gqlData := gql(t, h, `{ auditLogs(ownerId: "tea-a") { id timestamp actor actorMethod actorId actorEmail actorDeleted sourceIp userAgent action status resource metadata { to } } }`)
	gqlList, ok := gqlData["auditLogs"].([]any)
	if !ok || len(gqlList) != 3 {
		t.Fatalf("GraphQL auditLogs = %v, want 3 events", gqlData["auditLogs"])
	}

	wantActorType := map[string]string{"session": "user", "oauth2": "rest_api"}
	wantRESTStatus := map[string]string{"success": "success", "denied": "error"}
	for i, rest := range restList {
		g := gqlList[i].(map[string]any)
		if rest.AuditLog.ID != g["id"] || rest.AuditLog.Timestamp != g["timestamp"] ||
			rest.AuditLog.Event != g["action"] ||
			rest.AuditLog.Resource != g["resource"] {
			t.Errorf("event %d diverges: REST=%+v GraphQL=%+v", i, rest.AuditLog, g)
		}
		if rest.AuditLog.Actor.ID != g["actorId"] || rest.AuditLog.Actor.Type != wantActorType[g["actorMethod"].(string)] {
			t.Errorf("event %d actor mapping: REST=%+v GraphQL actorId=%v method=%v", i, rest.AuditLog.Actor, g["actorId"], g["actorMethod"])
		}
		if rest.AuditLog.ActorDeleted != g["actorDeleted"] {
			t.Errorf("event %d actorDeleted: REST=%v GraphQL=%v", i, rest.AuditLog.ActorDeleted, g["actorDeleted"])
		}
		// Who and from where agree (w9/m450): GraphQL's null is REST's absent key.
		for _, pair := range []struct {
			rendered string
			graph    any
		}{
			{rest.AuditLog.Actor.Email, g["actorEmail"]},
			{rest.AuditLog.Metadata["source_ip"], g["sourceIp"]},
			{rest.AuditLog.Metadata["user_agent"], g["userAgent"]},
		} {
			if want, _ := pair.graph.(string); pair.rendered != want {
				t.Errorf("event %d: REST %q, GraphQL %v", i, pair.rendered, pair.graph)
			}
		}
		if rest.AuditLog.Status != wantRESTStatus[g["status"].(string)] {
			t.Errorf("event %d status mapping: REST=%q GraphQL=%q", i, rest.AuditLog.Status, g["status"])
		}
	}
	if restList[0].AuditLog.Metadata["to"] != "false" ||
		gqlList[0].(map[string]any)["metadata"].(map[string]any)["to"] != false {
		t.Fatalf("maintenance metadata.to=false diverges: REST=%+v GraphQL=%+v", restList[0].AuditLog.Metadata, gqlList[0])
	}
	// A person answers their usr- id and email and the request's origin; an
	// API key's row (a denial with no origin here) has its subject and no email.
	if a := restList[0].AuditLog; a.Actor.ID != "usr-00000000000000000007" || a.Actor.Email != "ada@example.com" ||
		a.Metadata["source_ip"] != "198.51.100.23" || a.Metadata["user_agent"] != "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0" {
		t.Errorf("session row = %+v, want usr- id, email, source_ip and user_agent", a)
	}
	if a := restList[1].AuditLog; a.Actor.ID != "user-y" || a.Actor.Email != "" || a.Metadata["source_ip"] != "" || a.Metadata["user_agent"] != "" {
		t.Errorf("API-key row = %+v, want its subject and nothing else", a)
	}
	// A person's own OAuth token names them as their session does (w9/130).
	if a := restList[2].AuditLog.Actor; a.Type != "rest_api" || a.ID != "usr-00000000000000000007" || a.Email != "ada@example.com" {
		t.Errorf("person's token row = %+v, want rest_api with the usr- id and email", a)
	}
	// GraphQL's actor answers what actorId does, never a person's stored
	// subject (w37/m948).
	for i, g := range gqlList {
		if g := g.(map[string]any); g["actor"] != g["actorId"] {
			t.Errorf("event %d GraphQL actor = %v, want actorId %v", i, g["actor"], g["actorId"])
		}
	}
	if restList[0].AuditLog.Event != "MaintenanceModeEnabledEvent" {
		t.Fatalf("maintenance audit event = %q, want Render event name", restList[0].AuditLog.Event)
	}
	if restList[1].AuditLog.Metadata == nil {
		t.Fatalf("REST metadata is required by Render's schema — must be {} not null: %+v", restList[1].AuditLog)
	}
	// Newest first on both surfaces.
	if restList[0].AuditLog.ID != "aud-1" || restList[1].AuditLog.ID != "aud-2" || restList[2].AuditLog.ID != "aud-3" {
		t.Errorf("REST not newest-first: %+v", restList)
	}
	// A denial is Render's "error" on REST, with the denial preserved in
	// metadata; GraphQL keeps bex's richer "denied" (asserted in the loop).
	if restList[1].AuditLog.Status != "error" || restList[1].AuditLog.Metadata["outcome"] != "denied" {
		t.Errorf("denied event = status %q metadata %v, want error + outcome:denied", restList[1].AuditLog.Status, restList[1].AuditLog.Metadata)
	}
	if restList[1].AuditLog.Event != "DeleteWorkspaceEvent" {
		t.Errorf("workspaces.Delete = %q, want DeleteWorkspaceEvent", restList[1].AuditLog.Event)
	}
	// Cross-workspace: tea-a's data must never answer for another owner.
	otherWorkspace := do(t, h, "GET", "/v1/owners/tea-other/audit-logs", testToken, "")
	var otherList []any
	if err := json.Unmarshal(otherWorkspace.Body.Bytes(), &otherList); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(otherList) != 0 {
		t.Errorf("tea-other's list = %d events, want 0 (tea-a's rows must not leak)", len(otherList))
	}
}

// TestAuditDirectionSurface is w4/013: Render's direction param is honored,
// not silently ignored — forward reaches the store as oldest-first on both
// surfaces, and an unknown value is a named 400 on REST / a named GraphQL
// error, per w3/m8's "nothing accepted is ignored" principle.
func TestAuditDirectionSurface(t *testing.T) {
	fakeStore := &fakeAuditStore{}
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{Audit: &audit.Service{Base: base, Store: fakeStore}})

	// REST: forward => the store's oldest-first flag.
	if code := do(t, h, "GET", "/v1/owners/tea-a/audit-logs?direction=forward", testToken, "").Code; code != 200 {
		t.Fatalf("REST direction=forward: %d", code)
	}
	if !fakeStore.gotFilter.OldestFirst {
		t.Errorf("REST direction=forward did not reach the store as OldestFirst")
	}

	// REST: backward (and unset — covered by every other test here) stays newest-first.
	if code := do(t, h, "GET", "/v1/owners/tea-a/audit-logs?direction=backward", testToken, "").Code; code != 200 {
		t.Fatalf("REST direction=backward: %d", code)
	}
	if fakeStore.gotFilter.OldestFirst {
		t.Errorf("REST direction=backward must stay newest-first")
	}

	// REST: unknown value is a named 400.
	bad := do(t, h, "GET", "/v1/owners/tea-a/audit-logs?direction=sideways", testToken, "")
	if bad.Code != 400 {
		t.Fatalf("REST direction=sideways: %d, want 400 — an accepted param must never be ignored", bad.Code)
	}
	if !strings.Contains(bad.Body.String(), "direction") || strings.Contains(bad.Body.String(), "sideways") {
		t.Errorf("400 body %q should name the parameter without echoing its value", bad.Body.String())
	}

	// GraphQL: same verb, same behavior on both sides of the enum.
	fakeStore.gotFilter = store.AuditFilter{}
	gql(t, h, `{ auditLogs(ownerId: "tea-a", direction: "forward") { id } }`)
	if !fakeStore.gotFilter.OldestFirst {
		t.Errorf("GraphQL direction=forward did not reach the store as OldestFirst")
	}
	body, _ := json.Marshal(map[string]string{"query": `{ auditLogs(ownerId: "tea-a", direction: "sideways") { id } }`})
	w := do(t, h, "POST", "/graphql", testToken, string(body))
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Errors) == 0 || !strings.Contains(out.Errors[0].Message, "direction must be one of forward|backward") {
		t.Errorf("GraphQL direction=sideways: errors = %+v, want REST's direction sentence", out.Errors)
	}
}

// TestAuditReadSurfaceAuthMatrix is t006's read-surface authorization matrix:
// admin 200, non-admin 403, store-less 503 — the three states the DoD names.
func TestAuditReadSurfaceAuthMatrix(t *testing.T) {
	fakeStore := &fakeAuditStore{}

	t.Run("admin sees 200", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{Audit: &audit.Service{Base: base, Store: fakeStore}})
		if code := do(t, h, "GET", "/v1/owners/tea-a/audit-logs", testToken, "").Code; code != 200 {
			t.Errorf("admin => 200, got %d", code)
		}
	})

	t.Run("non-admin sees 403", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: false}}
		h, _ := serverWith(t, base, Deps{Audit: &audit.Service{Base: base, Store: fakeStore}})
		if code := do(t, h, "GET", "/v1/owners/tea-a/audit-logs", testToken, "").Code; code != 403 {
			t.Errorf("non-admin => 403, got %d", code)
		}
	})

	t.Run("store-less sees 503", func(t *testing.T) {
		base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: true}}
		h, _ := serverWith(t, base, Deps{}) // mounted store-less by NewServer (w5/113)
		if code := do(t, h, "GET", "/v1/owners/tea-a/audit-logs", testToken, "").Code; code != 503 {
			t.Errorf("store-less => 503, got %d", code)
		}
	})
}
func (f *fakeAuditStore) PurgeProductAnalytics(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeAuditStore) PruneProjectionTombstones(context.Context, time.Time) (int64, error) {
	return 0, nil
}
