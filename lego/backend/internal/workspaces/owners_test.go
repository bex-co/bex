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
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// owners_test.go covers w6/m2's read verbs: GetWorkspace (own-/tea- resolution),
// ListOwners (filters + email), ListMembers (roles + identity lookup), and the
// Render wire-shape mapping in render.go.

// fakeIdentities is an in-memory IdentityReader keyed on subject.
type fakeIdentities map[string]IdentityAttrs

func (f fakeIdentities) Lookup(_ context.Context, subject string) (IdentityAttrs, bool) {
	a, ok := f[subject]
	return a, ok
}

func (f fakeIdentities) LookupMany(ctx context.Context, subjects []string) map[string]IdentityAttrs {
	return lookupEach(ctx, f, subjects)
}

func (f fakeIdentities) LookupEmails(ctx context.Context, subjects []string) (map[string]string, error) {
	return emailsEach(ctx, f, subjects), nil
}

// MFAEnrolled: a subject in the map is a Kratos identity, enrolled when its
// attributes say MFAEnabled; one absent from it is not human.
func (f fakeIdentities) MFAEnrolled(_ context.Context, subject string) (enrolled, human bool, err error) {
	a, ok := f[subject]
	return a.MFAEnabled, ok, nil
}

// emailsEach is LookupEmails for a fake reader: one Lookup per subject.
func emailsEach(ctx context.Context, r IdentityReader, subjects []string) map[string]string {
	return emailsOf(lookupEach(ctx, r, subjects))
}

// lookupEach is LookupMany for a fake reader: one Lookup per subject.
func lookupEach(ctx context.Context, r IdentityReader, subjects []string) map[string]IdentityAttrs {
	out := map[string]IdentityAttrs{}
	for _, subject := range subjects {
		if attrs, ok := r.Lookup(ctx, subject); ok {
			out[subject] = attrs
		}
	}
	return out
}

// --- GetWorkspace ------------------------------------------------------------

func TestGetWorkspace_OwnPrefixResolvesToCallersOldestWorkspace(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	first, err := svc.Create(ctxAs("user-a"), "first", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "second", "hobby"); err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetWorkspace(ctxAs("user-a"), "own-whatever-suffix")
	if err != nil {
		t.Fatalf("GetWorkspace(own-): %v", err)
	}
	if got.ID != first.ID {
		t.Fatalf("own- resolved to %+v, want the oldest workspace %+v", got, first)
	}
}

func TestGetWorkspace_OwnPrefixNoWorkspacesIsNotFound(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	if _, err := svc.GetWorkspace(ctxAs("user-nobody"), "own-x"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestGetWorkspace_TeaID(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}

	// Authorized (allow-all checker): retrieves the exact workspace.
	got, err := svc.GetWorkspace(ctxAs("user-a"), w.ID)
	if err != nil || got.ID != w.ID || got.Name != "acme" {
		t.Fatalf("GetWorkspace(tea-): %+v %v", got, err)
	}

	// Unknown id (authorized, since nil identity check happens after the gate):
	// not found, not a zero-value workspace.
	if _, err := svc.GetWorkspace(ctxAs("user-a"), "tea-missing"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown id: want ErrNotFound, got %v", err)
	}
}

// A workspace the caller is not in reads exactly as one that does not exist,
// on every verb that reads a workspace by its own id (w8/349): Render's
// retrieve-workspace and list-workspace-members document 404 and no 403.
func TestWorkspaceReadsAnswerAForeignIDAsAnUnknownOne(t *testing.T) {
	st := newFakeStore()
	w, err := allowSvc(st, &fakeGranter{}, nil, nil).Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	// A deny-all checker: OpenFGA holds no tuple for user-b on either id.
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	// An allow-all one whose store has no such row: the unknown id that
	// reaches the store.
	allowed := allowSvc(st, &fakeGranter{}, nil, nil)
	reads := map[string]func(*Service, string) error{
		"GetWorkspace":   func(s *Service, id string) error { _, err := s.GetWorkspace(ctxAs("user-b"), id); return err },
		"ListMembers":    func(s *Service, id string) error { _, err := s.ListMembers(ctxAs("user-b"), id); return err },
		"ResourceLimits": func(s *Service, id string) error { _, err := s.ResourceLimits(ctxAs("user-b"), id); return err },
	}
	for verb, read := range reads {
		foreign := read(denied, w.ID)
		for name, err := range map[string]error{
			"foreign":            foreign,
			"unknown":            read(denied, "tea-zzzzzzzzzzzzzzzzzzzz"),
			"unknown in store":   read(allowed, "tea-zzzzzzzzzzzzzzzzzzzz"),
			"not a workspace id": read(denied, "usr-zzzzzzzzzzzzzzzzzzzz"),
		} {
			if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
				t.Errorf("%s(%s): %v, want not found and not forbidden", verb, name, err)
			} else if err.Error() != foreign.Error() {
				t.Errorf("%s(%s) = %q, want the foreign id's answer %q", verb, name, err, foreign)
			}
		}
	}
}

// Only the plain refusal reads as not found: a narrowed token keeps its
// insufficient-scope 403 whether or not the workspace exists, and a read that
// names no workspace resolves the caller's own, whose refusal stays a 403.
func TestWorkspaceReadsKeepNamedRefusals(t *testing.T) {
	st := newFakeStore()
	w, _ := allowSvc(st, &fakeGranter{}, nil, nil).Create(ctxAs("user-a"), "acme", "hobby")
	narrowed := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2", Human: true})
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	for _, id := range []string{w.ID, "tea-zzzzzzzzzzzzzzzzzzzz"} {
		_, err := svc.GetWorkspace(narrowed, id)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.InsufficientScopeCode {
			t.Errorf("narrowed token GetWorkspace(%s): %v, want %s", id, err, core.InsufficientScopeCode)
		}
	}
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	if _, err := denied.ListMembers(ctxAs("user-b"), ""); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("ListMembers with no id: %v, want ErrForbidden", err)
	}
}

// --- ListOwners ----------------------------------------------------------------

func TestListOwners_NameAndEmailFilters(t *testing.T) {
	st := newFakeStore()
	ids := fakeIdentities{"user-a": {Email: "a@example.com"}}
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}}, Store: st, Identities: ids}
	if _, err := svc.Create(ctxAs("user-a"), "acme", "hobby"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "beta", "hobby"); err != nil {
		t.Fatal(err)
	}

	all, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{})
	if err != nil || len(all) != 2 {
		t.Fatalf("unfiltered: %+v %v", all, err)
	}
	if all[0].Email != "a@example.com" {
		t.Fatalf("email not resolved via Identities: %+v", all[0])
	}

	byName, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Names: []string{"beta"}})
	if err != nil || len(byName) != 1 || byName[0].Name != "beta" {
		t.Fatalf("name filter: %+v %v", byName, err)
	}

	byEmail, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Emails: []string{"a@example.com"}})
	if err != nil || len(byEmail) != 2 {
		t.Fatalf("email filter (matches both, same admin): %+v %v", byEmail, err)
	}

	none, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Emails: []string{"nobody@example.com"}})
	if err != nil || len(none) != 0 {
		t.Fatalf("non-matching email filter: %+v %v", none, err)
	}
}

func TestListOwners_NoIdentitiesOmitsEmail(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil) // Identities left nil
	if _, err := svc.Create(ctxAs("user-a"), "acme", "hobby"); err != nil {
		t.Fatal(err)
	}
	out, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{})
	if err != nil || len(out) != 1 || out[0].Email != "" {
		t.Fatalf("want empty email with no Identities wired: %+v %v", out, err)
	}
}

// --- ListMembers -----------------------------------------------------------

func TestListMembers_RolesAndIdentities(t *testing.T) {
	st := newFakeStore()
	ids := fakeIdentities{"user-a": {Email: "a@example.com", Name: "Ada Lovelace", MFAEnabled: true}}
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}}, Store: st, Identities: ids}
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}

	members, err := svc.ListMembers(ctxAs("user-a"), w.ID)
	if err != nil || len(members) != 1 {
		t.Fatalf("ListMembers: %+v %v", members, err)
	}
	m := members[0]
	if m.Subject != "user-a" || m.Role != "admin" || m.Email != "a@example.com" ||
		m.Name != "Ada Lovelace" || !m.MFAEnabled {
		t.Fatalf("member = %+v", m)
	}
}

func TestListMembers_UnknownWorkspaceNotFound(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	if _, err := svc.ListMembers(ctxAs("user-a"), "tea-missing"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// --- Render wire shapes ------------------------------------------------------

func TestRenderOwner_ShapeAndType(t *testing.T) {
	o := toRenderOwner(OwnerView{WorkspaceView: WorkspaceView{ID: "tea-1", Name: "acme"}, Email: "a@example.com"})
	if o.ID != "tea-1" || o.Name != "acme" || o.Email != "a@example.com" || o.Type != "team" {
		t.Fatalf("renderOwner = %+v", o)
	}
}

func TestToOwnerList_CursorIsSiblingNotWrapper(t *testing.T) {
	list := toOwnerList([]OwnerView{{WorkspaceView: WorkspaceView{ID: "tea-1", Name: "acme"}}})
	if len(list) != 1 || list[0].Cursor != "tea-1" || list[0].Owner.ID != "tea-1" {
		t.Fatalf("ownerWithCursor = %+v", list)
	}
}

func TestRenderTeamMemberRole_UppercaseMapping(t *testing.T) {
	cases := map[string]string{
		"admin":       "ADMIN",
		"developer":   "DEVELOPER",
		"contributor": "WORKSPACE_CONTRIBUTOR",
		"billing":     "WORKSPACE_BILLING",
		"viewer":      "WORKSPACE_VIEWER",
		"custom":      "CUSTOM",
	}
	for in, want := range cases {
		if got := renderTeamMemberRole(in); got != want {
			t.Errorf("renderTeamMemberRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToRenderTeamMember_NoNameHonestOmission(t *testing.T) {
	// userId is the opaque own- id (w6/m7), NOT the raw subject. An identity
	// that never set the optional name trait renders name: "" (required key,
	// honest empty value).
	m := toRenderTeamMember(MemberView{
		Subject: "user-a", OwnerID: "own-00000000000000000001",
		Role: "admin", Email: "a@example.com", MFAEnabled: true,
	})
	if m.UserID != "usr-00000000000000000001" || m.Name != "" || m.Email != "a@example.com" ||
		m.Status != "active" || m.Role != "ADMIN" || !m.MFAEnabled {
		t.Fatalf("renderTeamMember = %+v", m)
	}
}

func TestToRenderTeamMember_NameTraitThreadsThrough(t *testing.T) {
	// The name trait (w4/m25) lands in Render's required teamMember.name.
	m := toRenderTeamMember(MemberView{
		Subject: "user-a", OwnerID: "own-00000000000000000001",
		Role: "admin", Email: "a@example.com", Name: "Ada Lovelace",
	})
	if m.Name != "Ada Lovelace" {
		t.Fatalf("renderTeamMember = %+v", m)
	}
}

// ownIDPrefix sanity: the constant must match the pinned spec's literal prefix.
func TestOwnIDPrefix(t *testing.T) {
	if ownIDPrefix != "own-" || !strings.HasPrefix("own-abc", ownIDPrefix) {
		t.Fatalf("ownIDPrefix = %q", ownIDPrefix)
	}
}

// --- Render member mutations (w5/m267) ----------------------------------------

// fakeMembers is the members service over st's rows: like members.ChangeRole
// and Remove, it answers a subject that is no member of the workspace "member
// not found".
type fakeMembers struct {
	st      *fakeStore
	roles   map[string]string
	removed []string
	err     error
}

func (f *fakeMembers) member(workspaceID, subject string) error {
	if f.err != nil {
		return f.err
	}
	rows, _ := f.st.ListTenantMembers(context.Background(), workspaceID)
	for _, row := range rows {
		if row.Subject == subject {
			return nil
		}
	}
	return core.NotFound("member")
}

func (f *fakeMembers) ChangeRole(_ context.Context, workspaceID, subject, role string) error {
	if err := f.member(workspaceID, subject); err != nil {
		return err
	}
	f.roles[subject] = role
	return nil
}

func (f *fakeMembers) Remove(_ context.Context, workspaceID, subject string) error {
	if err := f.member(workspaceID, subject); err != nil {
		return err
	}
	f.removed = append(f.removed, subject)
	return nil
}

// The userId the members list answers is what the mutations accept; Render's
// role enum maps onto bex's roles; the members service's refusals pass
// through unchanged.
func TestRenderMemberMutationsResolveTheListedUserID(t *testing.T) {
	st := newFakeStore()
	members := &fakeMembers{st: st, roles: map[string]string{}}
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}}, Store: st, Members: members}
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListMembers(ctxAs("user-a"), w.ID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: %+v %v", listed, err)
	}
	// The members list answers usr- (w5/m277); the own- ids handed out before
	// still resolve.
	userID := ids.UserPublicID(listed[0].OwnerID)
	if _, err := svc.UpdateMember(ctxAs("user-a"), w.ID, listed[0].OwnerID, "ADMIN"); err != nil {
		t.Fatalf("legacy own- userId: %v", err)
	}

	for render, bex := range map[string]string{
		"ADMIN": "admin", "DEVELOPER": "developer", "WORKSPACE_CONTRIBUTOR": "contributor",
		"WORKSPACE_BILLING": "billing", "WORKSPACE_VIEWER": "viewer",
	} {
		m, err := svc.UpdateMember(ctxAs("user-a"), w.ID, userID, render)
		if err != nil || members.roles["user-a"] != bex || renderTeamMemberRole(m.Role) != render ||
			toRenderTeamMember(m).UserID != userID {
			t.Fatalf("%s: member %+v err %v changed %q", render, m, err, members.roles["user-a"])
		}
	}
	if _, err := svc.UpdateMember(ctxAs("user-a"), w.ID, userID, "admin"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("lowercase role: %v, want ErrBadRequest", err)
	}
	if _, err := svc.UpdateMember(ctxAs("user-a"), w.ID, "own-00000000000000000099", "ADMIN"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown userId: %v, want ErrNotFound", err)
	}
	// A raw subject is not a userId.
	if err := svc.RemoveMember(ctxAs("user-a"), w.ID, "user-a"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("subject as userId: %v, want ErrNotFound", err)
	}

	members.err = core.ErrForbidden
	if err := svc.RemoveMember(ctxAs("user-a"), w.ID, userID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("members refusal: %v, want it passed through", err)
	}
	members.err = nil
	if err := svc.RemoveMember(ctxAs("user-a"), w.ID, userID); err != nil || len(members.removed) != 1 || members.removed[0] != "user-a" {
		t.Fatalf("remove: %v %v", err, members.removed)
	}
}

// Render's member mutations answer a person of another workspace exactly as
// they answer a userId that names nobody, whatever the role sent and whoever
// asks, and change nothing for either.
func TestRenderMemberMutationsAnswerEveryNonMemberAlike(t *testing.T) {
	st := newFakeStore()
	members := &fakeMembers{st: st, roles: map[string]string{}}
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}}, Store: st, Members: members}
	own, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Create(ctxAs("user-b"), "globex", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListMembers(ctxAs("user-b"), other.ID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: %+v %v", listed, err)
	}
	elsewhere, nobody := ids.UserPublicID(listed[0].OwnerID), ids.UserPublicID(ids.New(ids.Owner))
	answer := func(err error) string {
		if err == nil {
			return "no refusal"
		}
		rec := httptest.NewRecorder()
		core.WriteErr(rec, err)
		return fmt.Sprintf("%d %s", rec.Code, rec.Body)
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		role string
		// refusal is the members verb's own refusal of the caller, such as its
		// uncached re-check of a caller demoted a moment ago.
		refusal error
	}{
		{name: "an invalid role", ctx: ctxAs("user-a"), role: "NOPE"},
		{name: "a valid role", ctx: ctxAs("user-a"), role: "DEVELOPER"},
		{name: "a connected app", ctx: ctxAsOAuthUser("user-a"), role: "DEVELOPER"},
		{name: "a caller the members verb refuses", ctx: ctxAs("user-a"), role: "DEVELOPER", refusal: core.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			members.err = tc.refusal
			_, errElsewhere := svc.UpdateMember(tc.ctx, own.ID, elsewhere, tc.role)
			_, errNobody := svc.UpdateMember(tc.ctx, own.ID, nobody, tc.role)
			if errElsewhere == nil || answer(errElsewhere) != answer(errNobody) {
				t.Errorf("update: another workspace's member = %s, an id of nobody = %s; want one refusal", answer(errElsewhere), answer(errNobody))
			}
			errElsewhere = svc.RemoveMember(tc.ctx, own.ID, elsewhere)
			errNobody = svc.RemoveMember(tc.ctx, own.ID, nobody)
			if errElsewhere == nil || answer(errElsewhere) != answer(errNobody) {
				t.Errorf("remove: another workspace's member = %s, an id of nobody = %s; want one refusal", answer(errElsewhere), answer(errNobody))
			}
		})
	}
	if len(members.roles) != 0 || len(members.removed) != 0 {
		t.Fatalf("changed roles %v, removed %v; want nothing", members.roles, members.removed)
	}
}

// w37/m947 (w34-routine/198): Render's member mutations record one row, the
// members service's ChangeMemberRoleEvent or RemoveMemberEvent, once the change
// lands. The workspaces wrapper's own authorization adds no allowed row on
// success or on a refusal; a caller it denies still leaves the denied row.
func TestMemberMutationsRecordOnlyTheMembersRow(t *testing.T) {
	st := newFakeStore()
	members := &fakeMembers{st: st, roles: map[string]string{}}
	sink := &orgAuditSink{}
	authz := &fakeChecker{allow: true}
	svc := &Service{Base: &core.Base{Authz: authz, Audit: sink}, Store: st, Members: members}
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListMembers(ctxAs("user-a"), w.ID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: %+v %v", listed, err)
	}
	userID := ids.UserPublicID(listed[0].OwnerID)
	sink.events = nil

	if _, err := svc.UpdateMember(ctxAs("user-a"), w.ID, userID, "DEVELOPER"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMember(ctxAs("user-a"), w.ID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMember(ctxAs("user-a"), w.ID, "own-00000000000000000099", "ADMIN"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown userId: %v, want ErrNotFound", err)
	}
	if len(sink.events) != 0 {
		t.Fatalf("the wrapper recorded %+v, want no row of its own", sink.events)
	}

	authz.allow = false
	if err := svc.RemoveMember(ctxAs("user-a"), w.ID, userID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied remove: %v, want ErrForbidden", err)
	}
	if len(sink.events) != 1 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != "workspaces.RemoveMember" {
		t.Fatalf("denied remove recorded %+v, want its denied row", sink.events)
	}
}
