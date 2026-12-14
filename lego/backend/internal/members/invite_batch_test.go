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
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// recipientsMailer records every address mailed; a request sends its mails
// concurrently, so tests compare them sorted.
type recipientsMailer struct {
	mu sync.Mutex
	to []string
}

func (m *recipientsMailer) Send(_ context.Context, to, _, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.to = append(m.to, to)
	return nil
}

func (m *recipientsMailer) sent() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Sorted(slices.Values(m.to))
}

func errorCodes(errs []InviteEmailError) map[string]string {
	out := map[string]string{}
	for _, e := range errs {
		out[e.Email] = e.Code
	}
	return out
}

// w10/m1105 t003: one request invites every address it can and answers per
// address, in request order, as Render's inviteUsersToTeam does: a member and
// an unparsable address are refused on their own, a repeat is dropped, and
// only the invited addresses get a row and a mail.
func TestInviteManyAnswersPerAddress(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("dev-1", "developer")
	m := &recipientsMailer{}
	s := svc(st, newFakeGranter(), m, nil)
	s.Identities = fakeIdentities{"admin-1": {Email: "boss@example.com"}, "dev-1": {Email: "Dev1@Example.com"}}

	got, err := s.InviteMany(ctxWith("admin-1"), "tea-1",
		[]string{"a@example.com", "dev1@example.com", "not-an-email", "B@Example.com", "A@example.com"}, "DEVELOPER")
	if err != nil {
		t.Fatalf("invite many: %v", err)
	}
	if !slices.Equal(got.Success, []string{"a@example.com", "b@example.com"}) {
		t.Errorf("success = %v, want the two non-members, normalized, the repeat dropped", got.Success)
	}
	if len(got.Invites) != 2 || got.Invites[0].Email != "a@example.com" || got.Invites[1].Role != "DEVELOPER" || got.Invites[0].ID == "" {
		t.Errorf("invites = %+v", got.Invites)
	}
	if want := []InviteEmailError{
		{Email: "dev1@example.com", Code: InviteErrorAlreadyMember},
		{Email: "not-an-email", Code: InviteErrorInvalidEmail},
	}; len(got.Errors) != len(want) || got.Errors[0].Email != want[0].Email || got.Errors[0].Code != want[0].Code ||
		got.Errors[1].Email != want[1].Email || got.Errors[1].Code != want[1].Code || got.Errors[0].Error == "" {
		t.Errorf("errors = %+v, want %+v in request order, each with its sentence", got.Errors, want)
	}
	if len(st.invites) != 2 || !slices.Equal(m.sent(), []string{"a@example.com", "b@example.com"}) {
		t.Errorf("rows = %d, mails = %v; want one of each per invited address", len(st.invites), m.sent())
	}
}

// The seat cap counts every address about to be invited, before anything is
// written: a request the seats left cannot take whole invites nobody, while
// the same seats take one address.
func TestInviteManySeatCapCountsEveryAddress(t *testing.T) {
	st := newFakeStore(store.PlanHobby) // one seat, none used yet
	m := &recipientsMailer{}
	s := svc(st, newFakeGranter(), m, nil)

	_, err := s.InviteMany(ctxWith("admin-1"), "tea-1", []string{"a@example.com", "b@example.com"}, "ADMIN")
	var ce *core.CodedError
	if !errors.As(err, &ce) || ce.Code != core.PlanLimitCode || ce.Params["limit"] != 1 {
		t.Fatalf("two addresses for one seat = %v, want PLAN_LIMIT with limit 1", err)
	}
	if len(st.invites) != 0 || len(m.sent()) != 0 {
		t.Fatalf("a refused request wrote %d invite(s) and %d mail(s), want none", len(st.invites), len(m.sent()))
	}
	got, err := s.InviteMany(ctxWith("admin-1"), "tea-1", []string{"a@example.com"}, "ADMIN")
	if err != nil || !slices.Equal(got.Success, []string{"a@example.com"}) {
		t.Fatalf("one address for one seat = %+v %v, want it invited", got, err)
	}
	// Refused addresses take no seat: with the seat now taken, a request whose
	// only other address is already a member is not a plan refusal.
	s.Identities = fakeIdentities{"admin-1": {Email: "boss@example.com"}}
	st.seedMember("admin-1", "admin")
	if got, err := s.InviteMany(ctxWith("admin-1"), "tea-1", []string{"boss@example.com"}, "ADMIN"); err != nil ||
		errorCodes(got.Errors)["boss@example.com"] != InviteErrorAlreadyMember {
		t.Fatalf("a member's address on a full plan = %+v %v, want MEMBER_ALREADY_EXISTS", got, err)
	}
}

// An address with an outstanding invite is refused on its own with
// INVITE_ALREADY_PENDING (Render's "already invited to the team", which its
// dialog counts as sent); the single-email verb answers the same code.
func TestInviteManyRefusesAnOutstandingInvitePerAddress(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "pending@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	got, err := s.InviteMany(ctxWith("admin-1"), "tea-1", []string{"pending@example.com", "new@example.com"}, "developer")
	if err != nil || !slices.Equal(got.Success, []string{"new@example.com"}) ||
		errorCodes(got.Errors)["pending@example.com"] != InviteErrorAlreadyInvited {
		t.Fatalf("invite many = %+v %v, want new invited and pending refused INVITE_ALREADY_PENDING", got, err)
	}
	_, err = s.Invite(ctxWith("admin-1"), "tea-1", "pending@example.com", "developer")
	if !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != InviteErrorAlreadyInvited {
		t.Fatalf("single invite of a pending address = %v, want 400 %s", err, InviteErrorAlreadyInvited)
	}
}

// The request-wide refusals write nothing: no address, more than
// MaxInviteEmails, a bad role or a role the plan does not offer.
func TestInviteManyRequestRefusals(t *testing.T) {
	many := make([]string, MaxInviteEmails+1)
	for i := range many {
		many[i] = fmt.Sprintf("p%d@example.com", i)
	}
	for _, tc := range []struct {
		name   string
		emails []string
		role   string
	}{
		{"no address", nil, "developer"},
		{"too many addresses", many, "developer"},
		{"bad role", []string{"a@example.com"}, "superuser"},
		{"role the plan does not offer", []string{"a@example.com"}, "viewer"},
	} {
		st := newFakeStore(store.PlanPro)
		st.seedMember("admin-1", "admin")
		if _, err := svc(st, newFakeGranter(), nil, nil).InviteMany(ctxWith("admin-1"), "tea-1", tc.emails, tc.role); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: %v, want ErrBadRequest", tc.name, err)
		}
		if len(st.invites) != 0 {
			t.Errorf("%s: wrote %d invite(s)", tc.name, len(st.invites))
		}
	}
	// MaxInviteEmails addresses are one request.
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	if got, err := svc(st, newFakeGranter(), nil, nil).InviteMany(ctxWith("admin-1"), "tea-1", many[:MaxInviteEmails], "developer"); err != nil || len(got.Success) != MaxInviteEmails {
		t.Fatalf("%d addresses: %d invited, %v", MaxInviteEmails, len(got.Success), err)
	}
}

// A store failure on one address is that address's answer, without the
// store's text, and the addresses already invited stay invited.
func TestInviteManyHidesAStoreFailure(t *testing.T) {
	st := &failingCreateStore{fakeStore: newFakeStore(store.PlanPro), fail: "broken@example.com"}
	st.seedMember("admin-1", "admin")
	got, err := svc(st, newFakeGranter(), nil, nil).InviteMany(ctxWith("admin-1"), "tea-1", []string{"ok@example.com", "broken@example.com"}, "developer")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Success, []string{"ok@example.com"}) || len(got.Errors) != 1 ||
		got.Errors[0] != (InviteEmailError{Email: "broken@example.com", Error: "internal error", Code: core.CodeInternal}) {
		t.Fatalf("answer = %+v, want ok invited and broken answered as an internal error", got)
	}
}

type failingCreateStore struct {
	*fakeStore
	fail string
}

func (f *failingCreateStore) CreateInvite(ctx context.Context, tenantID, email, role, token, invitedBy string, expiresAt time.Time) (store.Invite, error) {
	if email == f.fail {
		return store.Invite{}, errors.New("pq: connection reset by 10.0.0.5")
	}
	return f.fakeStore.CreateInvite(ctx, tenantID, email, role, token, invitedBy, expiresAt)
}
