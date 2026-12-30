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
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/email"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// organizations.go is the membership side of Render's organizations (w7/m464,
// docs/ADR115-organizations.md D4): who is in an org and as what (Owner,
// Member, Guest), org invites, removing someone from the whole org, and an
// org member joining a workspace. The Billing cap and the Guest's single
// workspace hook into the workspace verbs (Invite, ChangeRole).

// OrganizationStore is the store slice the org membership verbs use.
// *store.PGStore satisfies it; a MembersStore without it has no orgs.
type OrganizationStore interface {
	OrganizationRole(ctx context.Context, orgID, subject string) (store.Organization, string, error)
	GetOrganizationMember(ctx context.Context, orgID, subject string) (store.OrganizationMember, error)
	ListOrganizationMembers(ctx context.Context, orgID string) ([]store.OrganizationMember, error)
	SubjectOrganizationWorkspaces(ctx context.Context, orgID, subject string) ([]string, error)
	OrganizationMemberWorkspaces(ctx context.Context, orgID string) (map[string][]store.OrganizationMemberWorkspace, error)
	SetOrganizationMemberRole(ctx context.Context, orgID, subject, role string) (string, error)
	OtherOwnerRemains(ctx context.Context, orgID, subject string) (bool, error)
	RemoveOrganizationMember(ctx context.Context, orgID, subject string) error
	GetOrganization(ctx context.Context, id string) (store.Organization, error)
	CreateOrganizationInvite(ctx context.Context, orgID, email, role, token, invitedBy string, expiresAt time.Time) (store.OrganizationInvite, error)
	GetOrganizationInviteByToken(ctx context.Context, token string) (store.OrganizationInvite, error)
	AcceptOrganizationInvite(ctx context.Context, ref store.InviteRef, subject, email string) (store.OrganizationInvite, bool, error)
	PendingOrganizationInvitesForEmail(ctx context.Context, email string) ([]store.OrganizationInvite, error)
	ListOrganizationInvites(ctx context.Context, orgID string) ([]store.OrganizationInvite, error)
	DeleteOrganizationInvite(ctx context.Context, orgID, id string) error
	OrganizationBillingHolders(ctx context.Context, orgID string) (subjects, inviteEmails []string, err error)
	JoinOrganizationWorkspace(ctx context.Context, workspaceID, subject, role string) (bool, error)
}

func (s *Service) organizations() (OrganizationStore, bool) {
	o, ok := s.Store.(OrganizationStore)
	return o, ok
}

// OrganizationMemberView is a person in an org.
type OrganizationMemberView struct {
	// Subject feeds the deprecated GraphQL field only (removed in w9/m1019);
	// REST and MCP name a person by UserID.
	Subject   string `json:"-"`
	UserID    string `json:"userId"`
	Email     string `json:"email,omitempty"`
	Role      string `json:"role"`
	CreatedAt string `json:"createdAt"`
	// Workspaces are the ids of the org workspaces the person belongs to: a
	// Guest's one workspace, and what removing them from the org ends.
	Workspaces []string `json:"workspaces"`
	// WorkspaceRoles are the same workspaces with the person's role in each,
	// which an Owner's View details lists (w1/m657, Render's dialog).
	WorkspaceRoles []OrganizationMemberWorkspaceView `json:"workspaceRoles"`
	IsSelf         bool                              `json:"isSelf"`
}

// OrganizationMemberWorkspaceView is one org workspace a person belongs to,
// with their role in it in the wire form (ADMIN, DEVELOPER, …).
type OrganizationMemberWorkspaceView struct {
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
}

// OrganizationInviteView is a pending org invite.
type OrganizationInviteView struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	ExpiresAt string `json:"expiresAt"`
	CreatedAt string `json:"createdAt"`
}

// OrganizationInvitePreview is what an org invite's link shows before it is
// accepted: the org, the role, who sent it (email and Kratos name), and
// whether the caller is already in the org (their own role then). It carries
// no token and no invitee email.
type OrganizationInvitePreview struct {
	InviteID         string `json:"inviteId"`
	OrganizationID   string `json:"organizationId"`
	OrganizationName string `json:"organizationName"`
	Role             string `json:"role"`
	InviterEmail     string `json:"inviterEmail,omitempty"`
	InviterName      string `json:"inviterName,omitempty"`
	AlreadyMember    bool   `json:"alreadyMember"`
}

// ReceivedOrganizationInviteView is a pending org invite addressed to the
// caller: Render's user.orgInvites, what its org invite dialog reads
// (w10/m1104). It carries no token; the invitee accepts it by id.
type ReceivedOrganizationInviteView struct {
	ID               string `json:"id"`
	OrganizationID   string `json:"organizationId"`
	OrganizationName string `json:"organizationName"`
	Role             string `json:"role"`
	InviterEmail     string `json:"inviterEmail,omitempty"`
	InviterName      string `json:"inviterName,omitempty"`
	ExpiresAt        string `json:"expiresAt"`
	CreatedAt        string `json:"createdAt"`
}

// AcceptedOrganizationInviteView is the org membership an accepted invite
// left: the role held, and whether the caller is new to the org.
type AcceptedOrganizationInviteView struct {
	OrganizationID   string `json:"organizationId"`
	OrganizationName string `json:"organizationName"`
	Role             string `json:"role"`
	Joined           bool   `json:"joined"`
}

// JoinedWorkspaceView is the membership a join created.
type JoinedWorkspaceView struct {
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
	Joined      bool   `json:"joined"`
}

func organizationInviteView(inv store.OrganizationInvite) OrganizationInviteView {
	return OrganizationInviteView{ID: inv.ID, Email: inv.Email, Role: wireRole(inv.Role), ExpiresAt: rfc3339(inv.ExpiresAt), CreatedAt: rfc3339(inv.CreatedAt)}
}

// organizationNotFound is the one answer for an org that does not exist and
// for one the caller is not in.
func organizationNotFound(orgID string, err error) error {
	if core.IsLoginRefusal(err) {
		return err // a member the org's login setting refuses is told why (w7/m466)
	}
	if core.IsInsufficientScope(err) {
		return err // a narrowed token is told its scope is short, never an existence answer
	}
	if err == nil || errors.Is(err, core.ErrForbidden) || errors.Is(err, store.ErrNotFound) {
		return core.NewOrganizationNotFoundError(orgID)
	}
	return err
}

// callerOrgRole reads the caller's org role from the source of truth; not
// being in the org is ORGANIZATION_NOT_FOUND whatever OpenFGA answered.
func (s *Service) callerOrgRole(ctx context.Context, orgs OrganizationStore, orgID string) (store.Organization, string, error) {
	id, _ := core.IdentityFrom(ctx)
	o, role, err := orgs.OrganizationRole(ctx, orgID, id.Subject)
	if err != nil {
		return store.Organization{}, "", organizationNotFound(orgID, err)
	}
	return o, role, nil
}

// requireOrgOwner refuses a caller who is not the org's Owner.
func (s *Service) requireOrgOwner(ctx context.Context, orgs OrganizationStore, orgID string) (store.Organization, error) {
	o, role, err := s.callerOrgRole(ctx, orgs, orgID)
	if err != nil {
		return store.Organization{}, err
	}
	if role != core.OrgRoleOwner {
		return store.Organization{}, core.ErrForbidden
	}
	return o, nil
}

// canonicalOrgRole validates an org role argument, either case.
func canonicalOrgRole(role string, allowed ...string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(role))
	if slices.Contains(allowed, r) {
		return r, nil
	}
	wire := make([]string, len(allowed))
	for i, a := range allowed {
		wire[i] = wireRole(a)
	}
	return "", fmt.Errorf("%w: role must be one of %s", core.ErrBadRequest, strings.Join(wire, "|"))
}

// orgInviteRole reads an org invite's optional role. An org invite makes a
// Member, as Render's inviteUsersToOrg(emails, orgId) takes no role; an Owner
// promotes them once they have joined (ChangeOrganizationRole). An explicit
// MEMBER is accepted and anything else refused (ADR115 D4, w10/072).
func orgInviteRole(role string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "", core.OrgRoleMember:
		return core.OrgRoleMember, nil
	}
	return "", fmt.Errorf("%w: role must be MEMBER, since an organization invite makes a Member; an Owner promotes them to OWNER once they join", core.ErrBadRequest)
}

// writeOrgTuples applies org tuple changes, failing on error: every caller
// that removes a grant must not report success over a grant it left.
func (s *Service) writeOrgTuples(ctx context.Context, writes, deletes []core.Tuple) error {
	return core.WriteOrgTuples(ctx, s.OrgTuples, writes, deletes)
}

// ListOrganizationMembers lists an org's people with their org roles and the
// org workspaces each belongs to. Owners and Members see it; a Guest does not
// (they "can't access any org resources except those in the single workspace
// they're invited to").
func (s *Service) ListOrganizationMembers(ctx context.Context, orgID string) ([]OrganizationMemberView, error) {
	if err := s.AuthorizeOn(ctx, core.RelCanView, core.OrganizationObject(orgID)); err != nil {
		return nil, organizationNotFound(orgID, err)
	}
	orgs, ok := s.organizations()
	if !ok {
		return nil, ErrMembersUnavailable
	}
	_, role, err := s.callerOrgRole(ctx, orgs, orgID)
	if err != nil {
		return nil, err
	}
	if role == core.OrgRoleGuest {
		return nil, core.ErrForbidden
	}
	members, err := orgs.ListOrganizationMembers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return s.organizationMemberViews(ctx, orgs, orgID, members)
}

// organizationMemberViews enriches organization membership rows with opaque
// usr- ids, emails, non-nil workspace and workspace-role lists, and IsSelf.
// Shared by ListOrganizationMembers and ChangeOrganizationRole so reads and
// mutations return the same shape (w7/087, w33/030).
func (s *Service) organizationMemberViews(ctx context.Context, orgs OrganizationStore, orgID string, members []store.OrganizationMember) ([]OrganizationMemberView, error) {
	subjects := make([]string, 0, len(members))
	for _, m := range members {
		subjects = append(subjects, m.Subject)
	}
	ownIDs, err := s.Store.OwnerIDsForSubjects(ctx, subjects)
	if err != nil {
		return nil, err
	}
	var emails map[string]string
	if s.Identities != nil {
		emails, _ = s.Identities.LookupEmails(ctx, subjects)
	}
	memberOf, err := orgs.OrganizationMemberWorkspaces(ctx, orgID)
	if err != nil {
		return nil, err
	}
	caller, _ := core.IdentityFrom(ctx)
	out := make([]OrganizationMemberView, 0, len(members))
	for _, m := range members {
		workspaces := []string{}
		roles := []OrganizationMemberWorkspaceView{}
		for _, w := range memberOf[m.Subject] {
			workspaces = append(workspaces, w.WorkspaceID)
			roles = append(roles, OrganizationMemberWorkspaceView{WorkspaceID: w.WorkspaceID, Role: wireRole(w.Role)})
		}
		out = append(out, OrganizationMemberView{
			Subject: m.Subject, UserID: ids.UserPublicID(ownIDs[m.Subject]), Email: emails[m.Subject],
			Role: wireRole(m.Role), CreatedAt: rfc3339(m.CreatedAt), Workspaces: workspaces,
			WorkspaceRoles: roles, IsSelf: caller.Subject != "" && m.Subject == caller.Subject,
		})
	}
	return out, nil
}

// InviteToOrganization invites email to the org as a Member: the
// one-address case of InviteManyToOrganization, answering that address's
// refusal as its error.
func (s *Service) InviteToOrganization(ctx context.Context, orgID, emailAddr, role string) (OrganizationInviteView, error) {
	out, err := s.inviteOrganizationAddresses(ctx, orgID, []string{emailAddr}, role)
	if err != nil {
		return OrganizationInviteView{}, err
	}
	return out[0].view, out[0].err
}

// InviteManyToOrganization invites each of emails to the org as a Member and
// emails them, answering per address as Render's inviteUsersToOrg does
// (w10/m1105).
func (s *Service) InviteManyToOrganization(ctx context.Context, orgID string, emails []string, role string) (OrganizationInviteBatchView, error) {
	out, err := s.inviteOrganizationAddresses(ctx, orgID, emails, role)
	if err != nil {
		return OrganizationInviteBatchView{}, err
	}
	var v OrganizationInviteBatchView
	v.Success, v.Invites, v.Errors = inviteBatch(out)
	return v, nil
}

// inviteOrganizationAddresses runs one org invite request. Every invitee
// joins as a Member, as Render's inviteUsersToOrg makes them (orgInviteRole).
// bex has no SSO, so this and a workspace invite are how people enter an org
// (ADR115 D4). The gates and the role answer for the whole request; each
// address is then refused on its own (an invalid one, someone already in the
// org, an outstanding invite) or invited. The invitee joins by accepting it
// signed in with that email, from the emailed link or their pending invites
// (AcceptOrganizationInvite, w10/m1104).
func (s *Service) inviteOrganizationAddresses(ctx context.Context, orgID string, emails []string, role string) ([]inviteOutcome[OrganizationInviteView], error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// An invite is a redeemable membership that outlives the inviter's
	// credential, as a workspace invite is (round 24, H-1).
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return nil, err
	}
	object := core.OrganizationObject(orgID)
	if err := s.AuthorizeOn(ctx, core.RelCanManage, object); err != nil {
		return nil, err
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, object); err != nil {
		return nil, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return nil, ErrMembersUnavailable
	}
	role, err := orgInviteRole(role)
	if err != nil {
		return nil, err
	}
	out, err := parseInviteAddresses[OrganizationInviteView](emails)
	if err != nil {
		return nil, err
	}
	o, err := s.requireOrgOwner(ctx, orgs, orgID)
	if err != nil {
		return nil, err
	}
	people, err := s.orgMembersByEmail(ctx, orgs, orgID)
	if err != nil {
		return nil, err
	}
	inviter, _ := core.IdentityFrom(ctx)
	var mails []func(context.Context)
	for i := range pendingAddresses(out) {
		emailAddr := out[i].email
		if _, member := people[emailAddr]; member {
			out[i].err = core.NewConflictError(core.CodeOrganizationAlreadyMember,
				fmt.Sprintf("%s is already in this organization; change their org role instead", emailAddr),
				map[string]any{"email": emailAddr})
			continue
		}
		token, err := s.newInviteToken()
		if err != nil {
			out[i].err = err
			continue
		}
		inv, err := orgs.CreateOrganizationInvite(ctx, orgID, emailAddr, role, token, inviter.Subject, s.Now().Add(s.inviteTTL()))
		if err != nil {
			out[i].err = createInviteErr(emailAddr, "organization", err)
			continue
		}
		s.RecordOrganizationEvent(ctx, core.AuditVerbOrgInvited, orgID, core.OrganizationAudit{
			Target: core.InviteTarget(inv.ID), TargetName: inv.Email, RoleTo: inv.Role,
		})
		mails = append(mails, func(ctx context.Context) { s.sendOrganizationInvite(ctx, inv, o) })
		out[i].view, out[i].invited = organizationInviteView(inv), true
	}
	deliverInvites(ctx, mails)
	return out, nil
}

// orgMembersByEmail maps the email of each of the org's people, lowercased,
// to their membership; nil without an identity reader to tell.
func (s *Service) orgMembersByEmail(ctx context.Context, orgs OrganizationStore, orgID string) (map[string]store.OrganizationMember, error) {
	if s.Identities == nil {
		return nil, nil
	}
	members, err := orgs.ListOrganizationMembers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	subjects := make([]string, 0, len(members))
	bySubject := make(map[string]store.OrganizationMember, len(members))
	for _, m := range members {
		subjects = append(subjects, m.Subject)
		bySubject[m.Subject] = m
	}
	out := make(map[string]store.OrganizationMember, len(members))
	for email, subject := range s.subjectsByEmail(ctx, subjects) {
		out[email] = bySubject[subject]
	}
	return out, nil
}

func (s *Service) sendOrganizationInvite(ctx context.Context, inv store.OrganizationInvite, o store.Organization) {
	if s.Mailer == nil {
		return
	}
	m := s.organizationInviteMessage(inv, o)
	if err := s.Mailer.Send(ctx, inv.Email, fmt.Sprintf("You've been invited to the %q organization on bex", o.Name), m.Text(), m.HTML()); err != nil {
		log.Printf("members: sending organization invite %s to %s: %v", inv.ID, inv.Email, err)
	}
}

// organizationInviteMessage is the org invite mail. Its link carries the token
// in the path, as a workspace invite's does (inviteMessage), so it joins
// the org for whoever opens it signed in, under any email (w7/083); signing in
// with the invited email redeems it without the link.
func (s *Service) organizationInviteMessage(inv store.OrganizationInvite, o store.Organization) email.Message {
	m := email.Message{
		Title: "Organization invitation",
		Paragraphs: []string{
			fmt.Sprintf("You've been invited to join the %q organization on bex as %s.", o.Name, strings.ToLower(wireRole(inv.Role))),
		},
		Footer: []string{fmt.Sprintf("This invitation expires on %s.", inv.ExpiresAt.UTC().Format("2006-01-02 15:04 UTC"))},
	}
	if base := strings.TrimSuffix(s.InviteBaseURL, "/"); base != "" {
		m.CTA = &email.CTA{
			Lead:  fmt.Sprintf("Sign up or log in with %s to accept", inv.Email),
			Label: "Accept invitation",
			URL:   fmt.Sprintf("%s/org-invite/%s", base, inv.Token),
		}
	} else {
		m.Paragraphs = append(m.Paragraphs, fmt.Sprintf("Sign up or log in with %s to accept the invitation.", inv.Email))
	}
	return m
}

// PreviewOrganizationInvite reads an org invite's link without accepting it:
// the org, the role, the inviter, and whether the caller is already in the
// org. A used or lapsed link is refused by name whoever asks, so it opens no
// dialog (w10/m1115); AlreadyMember marks a still-pending invite to someone
// already in the org, whose Join Render dismisses.
func (s *Service) PreviewOrganizationInvite(ctx context.Context, token string) (OrganizationInvitePreview, error) {
	// Previewing an org invite evaluates caller-specific membership and stays on
	// the same human/platform-client boundary as AcceptOrganizationInvite
	// (w34-routine/044).
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return OrganizationInvitePreview{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return OrganizationInvitePreview{}, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return OrganizationInvitePreview{}, ErrMembersUnavailable
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return OrganizationInvitePreview{}, core.ErrForbidden
	}
	inv, open, err := s.openOrganizationInvite(ctx, orgs, token)
	if err != nil {
		return OrganizationInvitePreview{}, err
	}
	view := OrganizationInvitePreview{InviteID: open.InviteID, OrganizationID: open.OrganizationID,
		OrganizationName: open.OrganizationName, Role: wireRole(inv.Role)}
	member, err := orgs.GetOrganizationMember(ctx, open.OrganizationID, id.Subject)
	switch {
	case err == nil:
		view.AlreadyMember, view.Role = true, wireRole(member.Role)
	case !errors.Is(err, store.ErrNotFound):
		return OrganizationInvitePreview{}, err
	}
	inviter := s.inviters(ctx, []string{inv.InvitedBy})[inv.InvitedBy]
	view.InviterEmail, view.InviterName = inviter.Email, inviter.Name
	return view, nil
}

// SignedOutOrganizationInvitePreview is what an org invite's link answers a
// caller with no session (w10/m1207): the sign-up page reads "Sign up to join
// <organization>" from it, as Render's reads orgInvite(code), which answers
// the org's id and name and nothing else.
type SignedOutOrganizationInvitePreview struct {
	InviteID         string `json:"inviteId"`
	OrganizationID   string `json:"organizationId"`
	OrganizationName string `json:"organizationName"`
}

// PreviewOrganizationInviteSignedOut is PreviewOrganizationInvite for a caller
// with no session, refusing a dead link by the same codes.
func (s *Service) PreviewOrganizationInviteSignedOut(ctx context.Context, token string) (SignedOutOrganizationInvitePreview, error) {
	orgs, ok := s.organizations()
	if !ok {
		return SignedOutOrganizationInvitePreview{}, ErrMembersUnavailable
	}
	_, view, err := s.openOrganizationInvite(ctx, orgs, token)
	return view, err
}

// openOrganizationInvite is openInvite for an org invite: the live invite a
// well-formed token names, and its org.
func (s *Service) openOrganizationInvite(ctx context.Context, orgs OrganizationStore, token string) (store.OrganizationInvite, SignedOutOrganizationInvitePreview, error) {
	if !wellFormedInviteToken(token) {
		return store.OrganizationInvite{}, SignedOutOrganizationInvitePreview{}, mapAcceptInviteErr(store.ErrNotFound)
	}
	inv, err := orgs.GetOrganizationInviteByToken(ctx, token)
	if err != nil {
		return store.OrganizationInvite{}, SignedOutOrganizationInvitePreview{}, mapAcceptInviteErr(err)
	}
	if err := inviteStillOpen(inv.AcceptedAt, inv.ExpiresAt, s.Now()); err != nil {
		return store.OrganizationInvite{}, SignedOutOrganizationInvitePreview{}, err
	}
	o, err := orgs.GetOrganization(ctx, inv.OrganizationID)
	if err != nil {
		return store.OrganizationInvite{}, SignedOutOrganizationInvitePreview{}, mapAcceptInviteErr(err)
	}
	return inv, SignedOutOrganizationInvitePreview{InviteID: inv.ID, OrganizationID: o.ID, OrganizationName: o.Name}, nil
}

// ListReceivedOrganizationInvites lists the pending org invites addressed to
// the caller's email, oldest first, as Render's dialog reads user.orgInvites
// (w10/m1104). Reading them joins nothing.
func (s *Service) ListReceivedOrganizationInvites(ctx context.Context) ([]ReceivedOrganizationInviteView, error) {
	_, email, err := s.receivedInvitesCaller(ctx)
	if err != nil {
		return nil, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return nil, ErrMembersUnavailable
	}
	if email == "" {
		return []ReceivedOrganizationInviteView{}, nil
	}
	invs, err := orgs.PendingOrganizationInvitesForEmail(ctx, email)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	inviters := make([]string, 0, len(invs))
	for _, inv := range invs {
		inviters = append(inviters, inv.InvitedBy)
	}
	found := s.inviters(ctx, inviters)
	out := make([]ReceivedOrganizationInviteView, 0, len(invs))
	for _, inv := range invs {
		o, err := orgs.GetOrganization(ctx, inv.OrganizationID)
		if errors.Is(err, store.ErrNotFound) {
			continue // dissolved since the read
		}
		if err != nil {
			return nil, mapStoreErr(err)
		}
		inviter := found[inv.InvitedBy]
		out = append(out, ReceivedOrganizationInviteView{
			ID: inv.ID, OrganizationID: o.ID, OrganizationName: o.Name, Role: wireRole(inv.Role),
			InviterEmail: inviter.Email, InviterName: inviter.Name, ExpiresAt: rfc3339(inv.ExpiresAt), CreatedAt: rfc3339(inv.CreatedAt),
		})
	}
	return out, nil
}

// AcceptOrganizationInvite joins the caller to the org an invite names, by
// the token its email carried or by its id from their pending invites, when
// it was sent to the caller's verified email, as AcceptInvite does a
// workspace invite (w10/m1104): another account is refused
// INVITE_EMAIL_MISMATCH with Render's sentence, or INVITE_INVALID by id. A used
// link answers INVITE_ALREADY_ACCEPTED and a lapsed one INVITE_EXPIRED. Someone
// already in the org keeps their role. The redemption is the org's
// AcceptOrgInviteEvent.
func (s *Service) AcceptOrganizationInvite(ctx context.Context, ref InviteRef) (AcceptedOrganizationInviteView, error) {
	// Redeeming an org invite establishes a durable organization membership that
	// outlives the caller's credential; a workspace-bound API key or a
	// delegated third-party OAuth token may not join an organization
	// (w34-routine/044, round 24 H-1).
	id, email, err := s.receivedInvitesCaller(ctx)
	if err != nil {
		return AcceptedOrganizationInviteView{}, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return AcceptedOrganizationInviteView{}, ErrMembersUnavailable
	}
	if ref, err = inviteRef(ref); err != nil {
		return AcceptedOrganizationInviteView{}, err
	}
	inv, joined, err := orgs.AcceptOrganizationInvite(ctx, ref, id.Subject, email)
	if err != nil {
		if errors.Is(err, store.ErrWorkspaceDeleting) {
			return AcceptedOrganizationInviteView{}, core.NewNotFoundError(InviteErrorInvalid, "the organization this invite is for is being deleted", nil)
		}
		return AcceptedOrganizationInviteView{}, mapAcceptInviteErr(err)
	}
	if joined {
		// The row is the source of truth and the reconcile rewrites the tuple,
		// so a failed write here only delays access.
		if err := s.writeOrgTuples(ctx, []core.Tuple{core.OrgRoleTuple(inv.OrganizationID, id.Subject, inv.Role)}, nil); err != nil {
			log.Printf("members: writing %s's membership of organization %s: %v", id.Subject, inv.OrganizationID, err)
		}
	}
	s.RecordOrganizationEvent(ctx, core.AuditVerbOrgInviteAccepted, inv.OrganizationID, core.OrganizationAudit{
		Target: core.InviteTarget(inv.ID), TargetName: inv.Email, RoleTo: inv.Role,
	})
	view := AcceptedOrganizationInviteView{OrganizationID: inv.OrganizationID, Role: wireRole(inv.Role), Joined: joined}
	if o, err := orgs.GetOrganization(ctx, inv.OrganizationID); err == nil {
		view.OrganizationName = o.Name
	}
	return view, nil
}

// ListOrganizationInvites lists an org's invites not yet accepted, lapsed
// ones included with their expiry (w10/m1105). Owner only.
func (s *Service) ListOrganizationInvites(ctx context.Context, orgID string) ([]OrganizationInviteView, error) {
	if err := s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID)); err != nil {
		return nil, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return nil, ErrMembersUnavailable
	}
	if _, err := s.requireOrgOwner(ctx, orgs, orgID); err != nil {
		return nil, err
	}
	invs, err := orgs.ListOrganizationInvites(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]OrganizationInviteView, 0, len(invs))
	for _, inv := range invs {
		out = append(out, organizationInviteView(inv))
	}
	return out, nil
}

// RevokeOrganizationInvite revokes a pending org invite, lapsed or not.
// Owner only, never through a connected app; no key reaches an org.
func (s *Service) RevokeOrganizationInvite(ctx context.Context, orgID, inviteID string) error {
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return err
	}
	if err := s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID)); err != nil {
		return err
	}
	orgs, ok := s.organizations()
	if !ok {
		return ErrMembersUnavailable
	}
	if _, err := s.requireOrgOwner(ctx, orgs, orgID); err != nil {
		return err
	}
	return mapStoreErr(orgs.DeleteOrganizationInvite(ctx, orgID, inviteID))
}

// authorizeChangeOrganizationRole is ChangeOrganizationRole's head for
// adapters that must judge a raw argument (the GraphQL/MCP userId's
// presence) before calling it; see authorizeChangeRole. The checks run in
// the verb's own order after its member resolution, which an empty member
// passes through unchanged.
func (s *Service) authorizeChangeOrganizationRole(ctx context.Context, orgID, member string) error {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return err
	}
	return s.AuthorizeOnTargetAs(ctx, core.AuditVerbOrgRoleChanged, core.RelCanManage, core.OrganizationObject(orgID), core.MemberTarget(member))
}

// authorizeRemoveFromOrganization is RemoveFromOrganization's head, for the
// same adapters and reason; see authorizeChangeRole.
func (s *Service) authorizeRemoveFromOrganization(ctx context.Context, orgID, member string) error {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return err
	}
	return s.AuthorizeOnTargetAs(ctx, core.AuditVerbOrgMemberRemoved, core.RelCanManage, core.OrganizationObject(orgID), core.MemberTarget(member))
}

// ErrorCannotChangeOwnOrgRole refuses an Owner's change of their own org
// role. Render's org Members menu offers Promote to owner and Demote from
// owner on every row but your own (the Members bundle chunk), unlike a
// workspace's role select, which takes your own row (w10/m1106).
const ErrorCannotChangeOwnOrgRole = "CANNOT_CHANGE_OWN_ROLE"

// ChangeOrganizationRole sets a person's org role: Owner, Member or Guest.
// Owner only, never their own (ErrorCannotChangeOwnOrgRole). The last Owner
// cannot be demoted, and a Guest belongs to at most one org workspace.
func (s *Service) ChangeOrganizationRole(ctx context.Context, orgID, member, role string) (OrganizationMemberView, error) {
	subject, rerr := s.resolveMember(ctx, member)
	if rerr != nil {
		return OrganizationMemberView{}, rerr
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return OrganizationMemberView{}, err
	}
	object := core.OrganizationObject(orgID)
	if err := s.AuthorizeOnTarget(ctx, core.RelCanManage, object, core.MemberTarget(subject)); err != nil {
		return OrganizationMemberView{}, err
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, object); err != nil {
		return OrganizationMemberView{}, err
	}
	if err := guardSelf(ctx, subject, ErrorCannotChangeOwnOrgRole, "you cannot change your own org role; ask another Owner to change it"); err != nil {
		return OrganizationMemberView{}, err
	}
	orgs, ok := s.organizations()
	if !ok {
		return OrganizationMemberView{}, ErrMembersUnavailable
	}
	role, err := canonicalOrgRole(role, store.OrgRoles...)
	if err != nil {
		return OrganizationMemberView{}, err
	}
	if _, err := s.requireOrgOwner(ctx, orgs, orgID); err != nil {
		return OrganizationMemberView{}, err
	}
	m, err := orgs.GetOrganizationMember(ctx, orgID, subject)
	if err != nil {
		return OrganizationMemberView{}, mapStoreErr(err)
	}
	if m.Role != role {
		// Revoke first, as a workspace role change does (round-19 #3): a
		// failed grant leaves the person with less, never with both roles.
		if err := s.writeOrgTuples(ctx, nil, []core.Tuple{core.OrgRoleTuple(orgID, subject, m.Role)}); err != nil {
			return OrganizationMemberView{}, fmt.Errorf("organization %s: revoking %s's %s role: %w", orgID, subject, m.Role, err)
		}
		if _, err := orgs.SetOrganizationMemberRole(ctx, orgID, subject, role); err != nil {
			_ = s.writeOrgTuples(ctx, []core.Tuple{core.OrgRoleTuple(orgID, subject, m.Role)}, nil)
			return OrganizationMemberView{}, mapOrganizationErr(err, orgID, subject)
		}
		if err := s.writeOrgTuples(ctx, []core.Tuple{core.OrgRoleTuple(orgID, subject, role)}, nil); err != nil {
			return OrganizationMemberView{}, fmt.Errorf("organization %s: granting %s the %s role: %w", orgID, subject, role, err)
		}
		s.RecordOrganizationEvent(ctx, core.AuditVerbOrgRoleChanged, orgID, core.OrganizationAudit{
			Target: core.MemberTarget(subject), RoleFrom: m.Role, RoleTo: role,
		})
	}
	// The member reads back as ListOrganizationMembers lists them (w7/087, w33/030).
	m.Subject = subject
	m.Role = role
	views, err := s.organizationMemberViews(ctx, orgs, orgID, []store.OrganizationMember{m})
	if err != nil {
		return OrganizationMemberView{}, err
	}
	return views[0], nil
}

// mapOrganizationErr names the store's org refusals.
func mapOrganizationErr(err error, orgID, subject string) error {
	switch {
	case errors.Is(err, store.ErrLastOwner):
		return core.NewConflictError(core.CodeOrganizationLastOwner,
			"an organization needs at least one Owner; make someone else an Owner first", map[string]any{"organizationId": orgID})
	case errors.Is(err, store.ErrGuestSingleWorkspace):
		return core.NewConflictError(core.CodeOrganizationGuestSingleWorkspace,
			"a Guest belongs to one workspace of the organization; make them a Member to give them more",
			map[string]any{"organizationId": orgID, "subject": subject})
	default:
		return mapStoreErr(err)
	}
}

// RemoveFromOrganization removes a person from the org and from every org
// workspace they belong to, through the same teardown a workspace removal
// runs (API keys, agent sessions, tuples). Owner only, never themselves. The
// last Owner cannot be removed, nor the last admin of an org workspace.
func (s *Service) RemoveFromOrganization(ctx context.Context, orgID, member string) error {
	subject, rerr := s.resolveMember(ctx, member)
	if rerr != nil {
		return rerr
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// Removing an org member ends their membership in every org workspace —
	// durable authority destroyed past the caller's consent — so it takes
	// ChangeOrganizationRole's credential-class gate (round 24, H-1): only a
	// direct session or a platform client may end an org membership.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return err
	}
	object := core.OrganizationObject(orgID)
	if err := s.AuthorizeOnTarget(ctx, core.RelCanManage, object, core.MemberTarget(subject)); err != nil {
		return err
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, object); err != nil {
		return err
	}
	if err := guardSelf(ctx, subject, ErrorCannotRemoveSelf, "you cannot remove yourself from an organization; ask another Owner"); err != nil {
		return err
	}
	orgs, ok := s.organizations()
	if !ok {
		return ErrMembersUnavailable
	}
	if _, err := s.requireOrgOwner(ctx, orgs, orgID); err != nil {
		return err
	}
	m, err := orgs.GetOrganizationMember(ctx, orgID, subject)
	if err != nil {
		return mapStoreErr(err)
	}
	if m.Role == core.OrgRoleOwner {
		remains, err := orgs.OtherOwnerRemains(ctx, orgID, subject)
		if err != nil {
			return err
		}
		if !remains {
			return mapOrganizationErr(store.ErrLastOwner, orgID, subject)
		}
	}
	workspaces, err := orgs.SubjectOrganizationWorkspaces(ctx, orgID, subject)
	if err != nil {
		return err
	}
	// Every refusal is decided before anything is torn down.
	memberships := make([]store.TenantMember, 0, len(workspaces))
	for _, ws := range workspaces {
		wm, err := s.Store.GetTenantMember(ctx, ws, subject)
		if err != nil {
			return mapStoreErr(err)
		}
		if err := s.guardLastAdmin(ctx, ws, subject, wm.Role, "", lastAdminRemove); err != nil {
			return core.NewConflictError(core.CodeOrganizationMemberLastAdmin,
				"they are the last admin of an organization workspace; make someone else its admin first",
				map[string]any{"organizationId": orgID, "workspaceId": ws})
		}
		memberships = append(memberships, wm)
	}
	for _, wm := range memberships {
		revokedKeys, err := s.endMembership(ctx, wm.TenantID, subject, wm.Role, lastAdminRemove)
		if err != nil {
			return err
		}
		s.RecordMemberRemoved(ctx, wm.TenantID, subject, revokedKeys)
	}
	if err := s.writeOrgTuples(ctx, nil, []core.Tuple{core.OrgRoleTuple(orgID, subject, m.Role)}); err != nil {
		return fmt.Errorf("organization %s: revoking %s's org role: %w", orgID, subject, err)
	}
	if err := orgs.RemoveOrganizationMember(ctx, orgID, subject); err != nil {
		_ = s.writeOrgTuples(ctx, []core.Tuple{core.OrgRoleTuple(orgID, subject, m.Role)}, nil)
		return mapOrganizationErr(err, orgID, subject)
	}
	s.RecordOrganizationEvent(ctx, core.AuditVerbOrgMemberRemoved, orgID, core.OrganizationAudit{Target: core.MemberTarget(subject), RoleFrom: m.Role})
	return nil
}

// JoinWorkspace adds the caller to a Public workspace of their org as a
// Developer (audit-logs, JoinTeamEvent: "Other org members can add themselves
// to public workspaces only (they receive the Developer role)").
func (s *Service) JoinWorkspace(ctx context.Context, workspaceID string) (JoinedWorkspaceView, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// A join writes a durable membership that outlives the caller's consent,
	// so it takes the membership-issuance credential-class gate (round 24,
	// H-1), as Invite does: a delegated third-party token may not seat even
	// its own subject.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return JoinedWorkspaceView{}, err
	}
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanJoin, workspaceID)
	if err != nil {
		return JoinedWorkspaceView{}, err
	}
	return s.join(ctx, workspaceID, "developer", core.AuditVerbJoinWorkspace, func(t store.Tenant, role string) bool {
		return t.Privacy == core.PrivacyPublic && (role == core.OrgRoleMember || role == core.OrgRoleOwner)
	})
}

// JoinWorkspaceAsAdmin adds the caller, an Owner of the workspace's org, to it
// as admin ("Add themselves to any workspace as an admin"). An Owner already
// in the workspace at another role becomes its admin.
func (s *Service) JoinWorkspaceAsAdmin(ctx context.Context, workspaceID string) (JoinedWorkspaceView, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// Joining as Admin writes a durable administrator membership, so it
	// takes the membership-issuance credential-class gate (round 24, H-1):
	// a delegated third-party token must not promote its subject to Admin
	// past the consent that issued it.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return JoinedWorkspaceView{}, err
	}
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanJoinAsAdmin, workspaceID)
	if err != nil {
		return JoinedWorkspaceView{}, err
	}
	return s.join(ctx, workspaceID, "admin", core.AuditVerbJoinWorkspaceAsAdmin, func(_ store.Tenant, role string) bool {
		return role == core.OrgRoleOwner
	})
}

func (s *Service) join(ctx context.Context, workspaceID, role, verb string, allowed func(store.Tenant, string) bool) (JoinedWorkspaceView, error) {
	orgs, ok := s.organizations()
	if !ok {
		return JoinedWorkspaceView{}, ErrMembersUnavailable
	}
	t, err := s.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return JoinedWorkspaceView{}, mapStoreErr(err)
	}
	if t.OrganizationID == "" {
		return JoinedWorkspaceView{}, core.NewOrganizationWorkspaceRequiredError(workspaceID)
	}
	_, orgRole, err := s.callerOrgRole(ctx, orgs, t.OrganizationID)
	if err != nil {
		return JoinedWorkspaceView{}, err
	}
	if !allowed(t, orgRole) {
		return JoinedWorkspaceView{}, core.ErrForbidden
	}
	id, _ := core.IdentityFrom(ctx)
	view := JoinedWorkspaceView{WorkspaceID: workspaceID, Role: wireRole(role)}
	current, err := s.Store.GetTenantMember(ctx, workspaceID, id.Subject)
	switch {
	case err == nil && (current.Role == role || role != "admin"):
		view.Role = wireRole(current.Role)
		return view, nil
	case err == nil:
		// An Owner already in the workspace takes its admin role; the
		// reconcile below converges OpenFGA onto exactly that role.
		if err := s.Store.UpdateMemberRole(ctx, workspaceID, id.Subject, role); err != nil {
			return JoinedWorkspaceView{}, mapStoreErr(err)
		}
	case errors.Is(err, store.ErrNotFound):
		if _, err := orgs.JoinOrganizationWorkspace(ctx, workspaceID, id.Subject, role); err != nil {
			return JoinedWorkspaceView{}, mapStoreErr(err)
		}
	default:
		return JoinedWorkspaceView{}, err
	}
	if _, err := s.reconcileQueuedRole(ctx, workspaceID, id.Subject, role); err != nil {
		log.Printf("members: reconciling %s's %s role on %s: %v", id.Subject, role, workspaceID, err)
	}
	s.invalidateResolution(id.Subject, workspaceID)
	view.Joined = true
	s.RecordOrganizationEvent(ctx, verb, t.OrganizationID, core.OrganizationAudit{
		Target: core.WorkspaceObject(workspaceID), TargetName: t.Label(), RoleTo: role,
	})
	return view, nil
}

// guardOrganizationBilling refuses giving subject the Billing role when it
// would make a third person with it in the org's workspaces: "Each org
// supports up to two total members with the Billing role"
// (render.com/docs/organizations). Someone who already holds it anywhere in
// the org takes no new place.
func (s *Service) guardOrganizationBilling(ctx context.Context, t store.Tenant, subject string) error {
	orgs, ok := s.organizations()
	if !ok || t.OrganizationID == "" {
		return nil
	}
	people, email, held, err := s.organizationBillingPeople(ctx, orgs, t.OrganizationID, subject)
	if err != nil || held {
		return err
	}
	return billingRoom(people, email, t.OrganizationID)
}

// organizationBillingPeople is who holds the Billing role in the org's
// workspaces: its Billing members, by email when the identity provider knows
// it ("email:<address>", else "subject:<subject>"), and the addresses of its
// outstanding Billing invites. held says subject is one of them, and
// subjectEmail is subject's address.
func (s *Service) organizationBillingPeople(ctx context.Context, orgs OrganizationStore, orgID, subject string) (people map[string]bool, subjectEmail string, held bool, err error) {
	subjects, inviteEmails, err := orgs.OrganizationBillingHolders(ctx, orgID)
	if err != nil {
		return nil, "", false, err
	}
	if subject != "" && slices.Contains(subjects, subject) {
		return nil, "", true, nil
	}
	people = map[string]bool{}
	for _, e := range inviteEmails {
		people["email:"+strings.ToLower(e)] = true
	}
	var emails map[string]string
	if s.Identities != nil {
		lookup := subjects
		if subject != "" {
			lookup = append(slices.Clone(subjects), subject)
		}
		emails, _ = s.Identities.LookupEmails(ctx, lookup)
	}
	for _, sub := range subjects {
		if e := emails[sub]; e != "" {
			people["email:"+strings.ToLower(e)] = true
		} else {
			people["subject:"+sub] = true
		}
	}
	return people, emails[subject], false, nil
}

// billingRoom refuses a new person with the Billing role once people holds
// core.OrganizationBillingLimit; emailAddr already among them takes no new
// place.
func billingRoom(people map[string]bool, emailAddr, orgID string) error {
	if emailAddr != "" && people["email:"+strings.ToLower(emailAddr)] {
		return nil
	}
	if len(people) >= core.OrganizationBillingLimit {
		return core.NewConflictError(core.CodeOrganizationBillingLimit,
			fmt.Sprintf("an organization supports up to %d members with the Billing role", core.OrganizationBillingLimit),
			map[string]any{"limit": core.OrganizationBillingLimit, "organizationId": orgID})
	}
	return nil
}

// orgInviteGuard returns the org rules a workspace invite answers per address
// (w7/m464, ADR115 D4): a Guest belongs to one workspace of the org, and the
// org holds two people with the Billing role, counting the addresses the same
// request already admitted. It reads the org's people and its Billing holders
// once per request; a workspace in no org has no such rule.
func (s *Service) orgInviteGuard(ctx context.Context, t store.Tenant, role string) (func(ctx context.Context, emailAddr string) error, error) {
	orgs, ok := s.organizations()
	if !ok || t.OrganizationID == "" {
		return func(context.Context, string) error { return nil }, nil
	}
	people, err := s.orgMembersByEmail(ctx, orgs, t.OrganizationID)
	if err != nil {
		return nil, err
	}
	var billing map[string]bool
	if role == "billing" {
		if billing, _, _, err = s.organizationBillingPeople(ctx, orgs, t.OrganizationID, ""); err != nil {
			return nil, err
		}
	}
	return func(ctx context.Context, emailAddr string) error {
		if m, ok := people[emailAddr]; ok && m.Role == core.OrgRoleGuest {
			workspaces, err := orgs.SubjectOrganizationWorkspaces(ctx, t.OrganizationID, m.Subject)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(workspaces, func(ws string) bool { return ws != t.ID }) {
				return mapOrganizationErr(store.ErrGuestSingleWorkspace, t.OrganizationID, m.Subject)
			}
		}
		if billing == nil {
			return nil
		}
		if err := billingRoom(billing, emailAddr, t.OrganizationID); err != nil {
			return err
		}
		billing["email:"+emailAddr] = true
		return nil
	}, nil
}

// joinedOrganization finishes a workspace invite that made the caller a new
// Member of the workspace's org.
func (s *Service) joinedOrganization(ctx context.Context, inv store.Invite, id core.Identity) {
	if inv.JoinedOrganizationID == "" || s.Base == nil {
		return
	}
	core.JoinedOrganization(ctx, s.OrgTuples, s.Base.Audit, s.Now(), inv.JoinedOrganizationID, id.Subject, id.CallerMethod())
}

// LoginStatusReader reads what a person's account holds to sign in with
// (w1/m657); *workspaces.KratosIdentities implements it. human=false is a
// subject the identity provider does not know.
type LoginStatusReader interface {
	LoginStatus(ctx context.Context, subject string) (status core.LoginStatus, human bool, err error)
}

// loginMethodGitHub is Render's orgUserAuthStatus name for GitHub sign-in,
// beside core's "pwd" and "google". bex offers these three: no SAML
// (.pm/DO_NOT_DO.md), GitLab or Bitbucket login.
const loginMethodGitHub = "github"

// LoginMethodStatus is one login method and whether the member has signed in
// with it: the account holds that credential (a password set, the provider
// linked), which signing in with it the first time creates.
type LoginMethodStatus struct {
	Method   string `json:"method"`
	SignedIn bool   `json:"signedIn"`
}

// OrgUserAuthStatusView is Render's orgUserAuthStatus: every login method bex
// offers, whether or not the org's login requirements allow it, and whether
// the member has a second factor.
type OrgUserAuthStatusView struct {
	LoginMethodStatuses []LoginMethodStatus `json:"loginMethodStatuses"`
	Is2FAEnabled        bool                `json:"is2FAEnabled"`
}

// OrgUserAuthStatus answers an Org Owner's View details on a member (Render's
// orgUserAuthStatus, gated by its viewOrgUserAuthStatus permission, which bex
// gives the org's Owners as it gives them every other org setting). userID is
// the member's userId (usr-…, Render's user.id) or their subject. A caller
// outside the org is told the org was not found; a Member or Guest asking, and
// an Owner asking about someone the org does not hold, get the same 403, so
// the answer says nothing about people outside the org. A status the identity
// provider cannot read is an error, never a member who reads as signed in
// with nothing.
func (s *Service) OrgUserAuthStatus(ctx context.Context, userID, orgID string) (OrgUserAuthStatusView, error) {
	if err := s.AuthorizeOn(ctx, core.RelCanView, core.OrganizationObject(orgID)); err != nil {
		return OrgUserAuthStatusView{}, organizationNotFound(orgID, err)
	}
	orgs, ok := s.organizations()
	if !ok || s.LoginStatuses == nil {
		return OrgUserAuthStatusView{}, ErrMembersUnavailable
	}
	if _, err := s.requireOrgOwner(ctx, orgs, orgID); err != nil {
		return OrgUserAuthStatusView{}, err
	}
	subject, err := s.organizationMemberSubject(ctx, orgs, orgID, userID)
	if err != nil {
		return OrgUserAuthStatusView{}, err
	}
	status, human, err := s.LoginStatuses.LoginStatus(ctx, subject)
	if err != nil || !human {
		if err != nil {
			log.Printf("members: login status of %s: %v", subject, err)
		}
		return OrgUserAuthStatusView{}, core.ErrIdentityLookupFailed
	}
	return OrgUserAuthStatusView{
		LoginMethodStatuses: []LoginMethodStatus{
			{Method: core.LoginMethodNamePassword, SignedIn: status.Password},
			{Method: core.LoginMethodNameGoogle, SignedIn: status.Google},
			{Method: loginMethodGitHub, SignedIn: status.GitHub},
		},
		Is2FAEnabled: status.TwoFactor,
	}, nil
}

// organizationMemberSubject resolves userID, a member's subject or their
// usr- id, to the subject of a person orgID holds; anyone else, and an id
// this store cannot resolve, is ErrForbidden.
func (s *Service) organizationMemberSubject(ctx context.Context, orgs OrganizationStore, orgID, userID string) (string, error) {
	owners, _ := s.Store.(store.OwnerSubjects)
	subject, known, err := store.PersonSubject(ctx, owners, userID)
	switch {
	case err != nil:
		return "", err
	case !known:
		return "", core.ErrForbidden
	}
	if _, err := orgs.GetOrganizationMember(ctx, orgID, subject); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", core.ErrForbidden
		}
		return "", err
	}
	return subject, nil
}
