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

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A scoped API key reads no person's email from the audit log without View
// workspace members (core.KeyWorkspaceMembers), the permission that lists
// the workspace's people and their emails — the same rule a deploy's
// triggerDetails.user and a registry credential's createdByEmail follow
// (w1/m756). The log still reads: actors keep their usr- ids with empty
// emails, never a refusal. The identity read still runs, since it is what
// proves a token's subject a person (w37/m948).

// directory is the identity directory: the subjects that are people (own-
// ids) and their emails.
type directory struct {
	emails     map[string]string
	ownIDs     map[string]string
	emailReads int
}

func (d *directory) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	d.emailReads++
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := d.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

func (d *directory) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := d.ownIDs[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

// keyGrant answers one fixed grant for every API key.
type keyGrant core.KeyGrant

func (g keyGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

func scopedKey(entries ...core.KeyGrantEntry) keyGrant {
	return keyGrant{Grants: entries}
}

// failingGrants is a grant lookup that errors: the read fails closed before
// any attribution, leaking nothing.
type failingGrants struct{}

func (failingGrants) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant{}, errors.New("openfga down")
}

var auditAPIKey = core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}

func TestLogWithholdsEmailsFromScopedKeysWithoutMembersView(t *testing.T) {
	auditLogs := core.KeyGrantEntry{Permission: "audit_logs", Level: core.KeyLevelRead}
	workspaces := core.KeyGrantEntry{Permission: "workspaces", Level: core.KeyLevelRead}
	for name, tc := range map[string]struct {
		grant     core.KeyGrantResolver
		wantCode  int
		wantEmail string
		wantReads int
	}{
		"audit logs only":          {scopedKey(auditLogs), http.StatusOK, "", 1},
		"audit logs and workspace": {scopedKey(auditLogs, workspaces), http.StatusOK, "alice@example.com", 1},
		"all":                      {keyGrant(core.AllKeyGrant()), http.StatusOK, "alice@example.com", 1},
		"unreadable grant":         {failingGrants{}, http.StatusServiceUnavailable, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			fs := &fakeStore{listRows: []store.AuditRow{{
				ID: "aud-1", WorkspaceID: "tea-owner",
				Caller: "kratos-alice", CallerMethod: core.MethodSession,
				Verb: "apps.Suspend", Outcome: string(core.AuditAllowed),
			}}}
			dir := &directory{
				emails: map[string]string{"kratos-alice": "alice@example.com"},
				ownIDs: map[string]string{"kratos-alice": "own-00000000000000000001"},
			}
			svc := &Service{
				Base:   &core.Base{Authz: fakeAllowChecker{}, Plans: auditPlans{plan: "pro"}, KeyGrants: tc.grant},
				Store:  fs,
				Emails: dir, UserIDs: dir,
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/owners/tea-owner/audit-logs?direction=forward", nil)
			mux.ServeHTTP(rec, req.WithContext(core.WithIdentity(context.Background(), auditAPIKey)))
			if rec.Code != tc.wantCode {
				t.Fatalf("GET audit-logs = %d %s, want %d", rec.Code, rec.Body.String(), tc.wantCode)
			}
			if strings.Contains(rec.Body.String(), "alice@example.com") != (tc.wantEmail != "") {
				t.Errorf("body leaks or loses the actor email: %s", rec.Body.String())
			}
			if tc.wantCode != http.StatusOK {
				return
			}
			var page []struct {
				AuditLog struct {
					Actor struct {
						Type  string `json:"type"`
						ID    string `json:"id"`
						Email string `json:"email"`
					} `json:"actor"`
				} `json:"auditLog"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page) != 1 {
				t.Fatalf("page = %s (err %v), want 1 row", rec.Body.String(), err)
			}
			actor := page[0].AuditLog.Actor
			if actor.Type != "user" || actor.ID != "usr-00000000000000000001" {
				t.Errorf("actor = %+v, want user usr-00000000000000000001", actor)
			}
			if actor.Email != tc.wantEmail {
				t.Errorf("actor email = %q, want %q", actor.Email, tc.wantEmail)
			}
			if dir.emailReads != tc.wantReads {
				t.Errorf("email reads = %d, want %d", dir.emailReads, tc.wantReads)
			}
		})
	}
}

// w37/m948 (w34-routine/456, 266): whichever key reads the log, a row a person
// caused names them by their usr- id on REST actor.id and GraphQL actorId and
// actor, through their session or their own OAuth token; only the email
// depends on View workspace members. An API key's row keeps its client id and
// no email, and a deleted person's row their usr- id. No surface answers the
// person's internal identity or a deleted person's marker.
func TestEveryKeyReadsPeopleByTheirUsrID(t *testing.T) {
	const (
		person  = "11111111-1111-4111-8111-111111111111"
		apiKey  = "22222222-2222-4222-8222-222222222222"
		deleted = "deleted:own-00000000000000000009"
		alice   = "usr-00000000000000000001"
		gone    = "usr-00000000000000000009"
	)
	rows := []store.AuditRow{
		{ID: "aud-1", Caller: person, CallerMethod: core.MethodSession},
		{ID: "aud-2", Caller: person, CallerMethod: core.MethodOAuth2, OAuthClientID: "cli-client"},
		{ID: "aud-3", Caller: apiKey, CallerMethod: core.MethodOAuth2},
		{ID: "aud-4", Caller: deleted, CallerMethod: core.MethodOAuth2},
		// A role change's target names the member, who must read as usr- (w9/157).
		{ID: "aud-5", Caller: apiKey, CallerMethod: core.MethodOAuth2, Target: "member:" + person},
	}
	type actor struct{ id, email string }
	for name, tc := range map[string]struct {
		grant core.KeyGrantResolver
		email string
	}{
		"audit logs only": {scopedKey(core.KeyGrantEntry{Permission: "audit_logs", Level: core.KeyLevelRead}), ""},
		"all":             {keyGrant(core.AllKeyGrant()), "alice@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			for i := range rows {
				rows[i].WorkspaceID, rows[i].Verb, rows[i].Outcome = "tea-owner", "apps.Suspend", string(core.AuditAllowed)
			}
			dir := &directory{
				emails: map[string]string{person: "alice@example.com"},
				ownIDs: map[string]string{person: "own-00000000000000000001", deleted: "own-00000000000000000009"},
			}
			svc := &Service{
				Base:   &core.Base{Authz: fakeAllowChecker{}, Plans: auditPlans{plan: "pro"}, KeyGrants: tc.grant},
				Store:  &fakeStore{listRows: rows},
				Emails: dir, UserIDs: dir,
			}
			want := map[string]actor{
				"aud-1": {alice, tc.email},
				"aud-2": {alice, tc.email},
				"aud-3": {apiKey, ""},
				"aud-4": {gone, ""},
				"aud-5": {apiKey, ""},
			}
			ctx := core.WithIdentity(context.Background(), auditAPIKey)

			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/owners/tea-owner/audit-logs?direction=forward", nil).WithContext(ctx))
			coretest.AssertNoIdentityLeak(t, "REST audit-logs", json.RawMessage(rec.Body.Bytes()), person, deleted)
			var page []struct {
				AuditLog struct {
					ID    string `json:"id"`
					Actor struct {
						ID    string `json:"id"`
						Email string `json:"email"`
					} `json:"actor"`
					ActorDeleted bool `json:"actorDeleted"`
				} `json:"auditLog"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page) != len(rows) {
				t.Fatalf("REST = %d %s (err %v), want %d rows", rec.Code, rec.Body.String(), err, len(rows))
			}
			for _, item := range page {
				l := item.AuditLog
				if got := (actor{l.Actor.ID, l.Actor.Email}); got != want[l.ID] || l.ActorDeleted != (l.ID == "aud-4") {
					t.Errorf("REST %s actor = %+v (deleted %v), want %+v", l.ID, got, l.ActorDeleted, want[l.ID])
				}
			}

			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `{ auditLogs(ownerId:"tea-owner", direction:"forward") { id actor actorId actorEmail actorDeleted resource } }`,
				Context:       ctx,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL: %v", res.Errors)
			}
			body, _ := json.Marshal(res.Data)
			coretest.AssertNoIdentityLeak(t, "GraphQL auditLogs", json.RawMessage(body), person, deleted)
			var data struct {
				AuditLogs []struct {
					ID, Actor, ActorID, Resource string
					ActorEmail                   *string
				}
			}
			if err := json.Unmarshal(body, &data); err != nil || len(data.AuditLogs) != len(rows) {
				t.Fatalf("GraphQL = %s (err %v), want %d rows", body, err, len(rows))
			}
			for _, l := range data.AuditLogs {
				email := ""
				if l.ActorEmail != nil {
					email = *l.ActorEmail
				}
				if got := (actor{l.ActorID, email}); got != want[l.ID] || l.Actor != l.ActorID {
					t.Errorf("GraphQL %s actor %q, actorId %q, actorEmail %q, want %+v on both ids", l.ID, l.Actor, l.ActorID, email, want[l.ID])
				}
			}
			for _, l := range data.AuditLogs {
				if l.ID == "aud-5" && l.Resource != "member:"+alice {
					t.Errorf("GraphQL member target = %q, want member:%s", l.Resource, alice)
				}
			}
			if !strings.Contains(rec.Body.String(), `"member":"`+alice+`"`) {
				t.Errorf("REST metadata lacks member %s: %s", alice, rec.Body.String())
			}
			for _, raw := range []string{person, deleted} {
				if strings.Contains(rec.Body.String(), raw) || strings.Contains(string(body), raw) {
					t.Errorf("a surface answers the stored subject %s:\nREST %s\nGraphQL %s", raw, rec.Body.String(), body)
				}
			}
		})
	}
}
