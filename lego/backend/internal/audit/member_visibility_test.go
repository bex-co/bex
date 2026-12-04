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

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A scoped API key reads no person's email from the audit log without View
// workspace members (core.KeyWorkspaceMembers), the permission that lists
// the workspace's people and their emails — the same rule a deploy's
// triggerDetails.user and a registry credential's createdByEmail follow
// (w1/m756). The log still reads: actors keep their usr- ids with empty
// emails, the nil-Emails shape, never a refusal. REST and GraphQL resolve
// through the same resolveActors, so the REST read covers both surfaces.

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
		"audit logs only":          {scopedKey(auditLogs), http.StatusOK, "", 0},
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
