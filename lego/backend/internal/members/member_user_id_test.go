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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w9/m1016: a member is named by the usr- id the members list hands out. The
// own- id and the raw subject still resolve, the self refusal still fires on
// the resolved person, and REST and MCP reads carry no subject.

func memberSpellings(t *testing.T, st *fakeStore, subject string) map[string]string {
	t.Helper()
	own, err := st.OwnerIDsForSubjects(ctxWith(subject), []string{subject})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"usr": ids.UserPublicID(own[subject]), "own": own[subject], "subject": subject}
}

func TestMemberMutationsTakeUsrOwnAndRawSubjectOnREST(t *testing.T) {
	for name := range map[string]bool{"usr": true, "own": true, "subject": true} {
		t.Run(name, func(t *testing.T) {
			st := ownerWorkspace(t, "owner-1", "admin-2")
			st.seedMember("dev-3", "developer")
			id := memberSpellings(t, st, "dev-3")[name]
			mux := http.NewServeMux()
			svc(st, newFakeGranter(), nil, nil).RegisterREST(mux)

			req := httptest.NewRequest(http.MethodPatch, "/v1/workspaces/tea-1/members/"+id, strings.NewReader(`{"role":"ADMIN"}`))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req.WithContext(ctxWith("admin-2")))
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH %s = %d %s", id, rec.Code, rec.Body)
			}
			if st.members["dev-3"].Role != "admin" {
				t.Fatalf("role = %q, want admin", st.members["dev-3"].Role)
			}
			if strings.Contains(rec.Body.String(), "dev-3") {
				t.Fatalf("PATCH body carries the raw subject: %s", rec.Body)
			}
			var changed struct {
				UserID string `json:"userId"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &changed); err != nil || changed.UserID != memberSpellings(t, st, "dev-3")["usr"] {
				t.Fatalf("PATCH answers userId %q (%v), want the member's usr- id: %s", changed.UserID, err, rec.Body)
			}

			req = httptest.NewRequest(http.MethodDelete, "/v1/workspaces/tea-1/members/"+id, nil)
			rec = httptest.NewRecorder()
			mux.ServeHTTP(rec, req.WithContext(ctxWith("admin-2")))
			if rec.Code != http.StatusNoContent {
				t.Fatalf("DELETE %s = %d %s", id, rec.Code, rec.Body)
			}
			if _, ok := st.members["dev-3"]; ok {
				t.Fatal("member still present after DELETE")
			}
		})
	}
}

func TestSelfRefusalHoldsForEveryMemberSpelling(t *testing.T) {
	for _, name := range []string{"usr", "own", "subject"} {
		t.Run(name, func(t *testing.T) {
			st := ownerWorkspace(t, "owner-1", "admin-2")
			id := memberSpellings(t, st, "admin-2")[name]
			s := svc(st, newFakeGranter(), nil, nil)
			code, status, _ := refusalOverREST(t, s, ctxWith("admin-2"), "remove", id, "")
			if status != http.StatusConflict || code != ErrorCannotRemoveSelf {
				t.Fatalf("remove self by %s = %d %q, want 409 %s", name, status, code, ErrorCannotRemoveSelf)
			}
			gqlCode, _ := refusalOverGraphQLByUserID(t, s, ctxWith("admin-2"), id)
			if gqlCode != ErrorCannotRemoveSelf {
				t.Fatalf("GraphQL userId %s code = %q, want %s", name, gqlCode, ErrorCannotRemoveSelf)
			}
		})
	}
}

func TestUnknownUsrIDIsAnUnknownMemberNotALeak(t *testing.T) {
	st := ownerWorkspace(t, "owner-1", "admin-2")
	mux := http.NewServeMux()
	svc(st, newFakeGranter(), nil, nil).RegisterREST(mux)
	req := httptest.NewRequest(http.MethodDelete, "/v1/workspaces/tea-1/members/usr-0000000000000000zzzz", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctxWith("admin-2")))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown usr- id = %d %s, want 404", rec.Code, rec.Body)
	}
}

func TestMemberReadsCarryNoSubject(t *testing.T) {
	st := ownerWorkspace(t, "owner-1", "admin-2")
	mux := http.NewServeMux()
	svc(st, newFakeGranter(), nil, nil).RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/tea-1/members", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(ctxWith("admin-2")))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET members = %d %s", rec.Code, rec.Body)
	}
	var got struct {
		Members []map[string]any `json:"members"`
	}
	raw := rec.Body.Bytes()
	if err := json.Unmarshal(raw, &got); err != nil {
		var list []map[string]any
		if err2 := json.Unmarshal(raw, &list); err2 != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
		got.Members = list
	}
	if len(got.Members) != 2 {
		t.Fatalf("members = %s", raw)
	}
	for _, m := range got.Members {
		if _, has := m["subject"]; has {
			t.Fatalf("member carries subject: %v", m)
		}
		if id, _ := m["userId"].(string); !strings.HasPrefix(id, "usr-") {
			t.Fatalf("userId = %q, want usr-", id)
		}
	}
	if strings.Contains(string(raw), "owner-1") || strings.Contains(string(raw), "admin-2") {
		t.Fatalf("body leaks a raw subject: %s", raw)
	}
}

func TestMemberMutationNeedsAUserID(t *testing.T) {
	if _, err := memberArg(map[string]any{"workspaceId": "tea-1"}); err == nil {
		t.Fatal("memberArg with neither userId nor subject = nil error, want a bad request")
	}
	if got, err := memberArg(map[string]any{"userId": "usr-a", "subject": "kratos-a"}); err != nil || got != "usr-a" {
		t.Fatalf("memberArg = %q, %v; userId wins over the deprecated subject", got, err)
	}
}
