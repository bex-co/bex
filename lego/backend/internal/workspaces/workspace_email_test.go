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

package workspaces

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// workspaceEmailFake is billingEmailFake with the workspace's own email.
type workspaceEmailFake struct {
	*billingEmailFake
	own map[string]string
}

func (f *workspaceEmailFake) WorkspaceEmails(_ context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if f.own[id] != "" {
			out[id] = f.own[id]
		}
	}
	return out, nil
}

func (f *workspaceEmailFake) SetWorkspaceEmail(_ context.Context, id, email string) error {
	f.own[id] = email
	return nil
}

func workspaceEmailFixture(t *testing.T, plan string) (*Service, *workspaceEmailFake, string) {
	t.Helper()
	svc, billing, _, ws := billingEmailFixture(t, plan)
	st := &workspaceEmailFake{billingEmailFake: billing, own: map[string]string{}}
	svc.Store = st
	return svc, st, ws
}

// w39/m6: every owner read answers the address an Admin set, on Hobby too; the
// billing email does not move. Setting the owner's account email stores none,
// so the workspace keeps following it.
func TestAWorkspaceEmailAnswersEveryOwnerRead(t *testing.T) {
	svc, st, ws := workspaceEmailFixture(t, "hobby")
	expect := func(email string) {
		t.Helper()
		owners, err := svc.ListOwners(ctxAs("owner"), OwnerFilter{Emails: []string{email}})
		if err != nil || len(owners) != 1 || owners[0].Email != email {
			t.Errorf("owners list by %s = %+v, %v", email, owners, err)
		}
		if got := svc.ResolveResourceOwners(ctxAs("owner"), []string{ws})[ws].Email; got != email {
			t.Errorf("a resource's owner = %q, want %q", got, email)
		}
		if view, err := svc.BillingEmail(ctxAs("owner"), ws); err != nil || view.Email != "Owner@Example.com" {
			t.Errorf("billing email = %+v, %v; want still the owner's account email", view, err)
		}
	}
	expect("Owner@Example.com")
	if w, err := svc.SetEmail(ctxAs("owner"), ws, " Notices@Example.com "); err != nil || *w.Email != "notices@example.com" {
		t.Fatalf("set = %+v, %v", w, err)
	}
	expect("notices@example.com")
	if owners, _ := svc.ListOwners(ctxAs("owner"), OwnerFilter{Emails: []string{"Owner@Example.com"}}); len(owners) != 0 {
		t.Errorf("the filter still finds it by the owner's account email: %+v", owners)
	}
	if w, err := svc.SetEmail(ctxAs("owner"), ws, "owner@example.com"); err != nil || *w.Email != "Owner@Example.com" || st.own[ws] != "" {
		t.Fatalf("back to the owner's = %+v, %v, stored %q; want none stored", w, err, st.own[ws])
	}
	expect("Owner@Example.com")
}

func TestSetWorkspaceEmailRefusals(t *testing.T) {
	svc, st, ws := workspaceEmailFixture(t, "pro")
	for _, bad := range []string{"", "not an address", "a@localhost", "a@example.com, b@example.com", "a@example.com\r\nBcc: b@example.com"} {
		if _, err := svc.SetEmail(ctxAs("owner"), ws, bad); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("set %q = %v, want a 400", bad, err)
		}
	}
	for _, role := range []string{"developer", "billing", "contributor", "viewer"} {
		svc.Base.Authz = roleChecker{"other": role}
		if _, err := svc.SetEmail(ctxAs("other"), ws, "notices@example.com"); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("%s sets it: %v, want forbidden", role, err)
		}
	}
	if len(st.own) != 0 {
		t.Errorf("refused calls stored %v", st.own)
	}
}

// Kratos v26.2.0 finds an account by its email whatever it signs in with
// (checked against the image, 2026-12-23). Only an active account whose own
// email it is, verified, counts, and an unread answer is an error.
func TestAddressVerified(t *testing.T) {
	const verified = `"verifiable_addresses":[{"value":"team@example.com","verified":true}]`
	for name, tc := range map[string]struct {
		status int
		body   string
		want   bool
		fails  bool
	}{
		"verified":        {200, `[{"id":"a","state":"active","traits":{"email":"Team@example.com"},` + verified + `}]`, true, false},
		"unverified":      {200, `[{"id":"a","state":"active","traits":{"email":"team@example.com"},"verifiable_addresses":[{"value":"team@example.com"}]}]`, false, false},
		"disabled":        {200, `[{"id":"a","state":"inactive","traits":{"email":"team@example.com"},` + verified + `}]`, false, false},
		"another's email": {200, `[{"id":"a","state":"active","traits":{"email":"new@example.com"},` + verified + `}]`, false, false},
		"no account":      {200, `[]`, false, false},
		"Kratos is down":  {500, ``, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("credentials_identifier"); r.URL.Path != "/admin/identities" || got != "team@example.com" {
					t.Errorf("asked %s", r.URL)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			got, err := NewKratosIdentities(srv.URL).AddressVerified(t.Context(), "TEAM@example.com")
			if got != tc.want || (err != nil) != tc.fails {
				t.Fatalf("= %v, %v; want %v, error %v", got, err, tc.want, tc.fails)
			}
		})
	}
}
