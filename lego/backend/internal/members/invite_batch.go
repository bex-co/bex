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
	"iter"
	"log"
	"net/mail"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// invite_batch.go is inviting several people in one request (w10/m1105):
// Render's inviteUsersToTeam(teamId, emails, role) and inviteUsersToOrg,
// which answer with the addresses invited and, for each one that was not,
// why. A single-email invite is the one-address case of the same path.

// MaxInviteEmails caps the addresses one invite request may carry: each one is
// a row and a mail, and a request beyond it is refused whole.
const MaxInviteEmails = 100

// inviteMailLimit bounds the invite mails one request sends at once: each is
// an SMTP session of its own, so a hundred sent one after another would
// outlast the request.
const inviteMailLimit = 8

// deliverInvites sends a request's invite mails once every invite is written,
// inviteMailLimit at a time. Delivery is best-effort, as for one invite: a
// failed send is logged and does not unwind its invite, which an admin can
// resend, and a client that gives up on the request does not stop the mail.
func deliverInvites(ctx context.Context, mails []func(context.Context)) {
	ctx = context.WithoutCancel(ctx)
	var g errgroup.Group
	g.SetLimit(inviteMailLimit)
	for _, send := range mails {
		g.Go(func() error { send(ctx); return nil })
	}
	_ = g.Wait()
}

// Stable codes of the addresses an invite request refuses one by one, beside
// MEMBER_ALREADY_EXISTS, ORGANIZATION_ALREADY_MEMBER and the org's Billing and
// Guest refusals.
const (
	// InviteErrorInvalidEmail is an address that does not parse.
	InviteErrorInvalidEmail = "INVALID_EMAIL"
	// InviteErrorAlreadyInvited is an address with an outstanding invite:
	// Render's "cannot invite user that is already invited to the team",
	// which its dialog counts as sent. Resend is how that invite is renewed.
	InviteErrorAlreadyInvited = "INVITE_ALREADY_PENDING"
)

// InviteEmailError is one address an invite request did not invite: Render's
// {email, error}, with bex's stable code beside the sentence.
type InviteEmailError struct {
	Email string `json:"email"`
	Error string `json:"error"`
	Code  string `json:"code"`
}

// InviteBatchView answers a workspace invite of several emails: Render's
// inviteUsersToTeam result. Success lists the addresses invited, Invites
// their invites, and Errors each address that was not, in request order.
type InviteBatchView struct {
	Success []string           `json:"success"`
	Invites []InviteView       `json:"invites"`
	Errors  []InviteEmailError `json:"errors"`
}

// OrganizationInviteBatchView answers an organization invite of several
// emails: Render's inviteUsersToOrg result.
type OrganizationInviteBatchView struct {
	Success []string                 `json:"success"`
	Invites []OrganizationInviteView `json:"invites"`
	Errors  []InviteEmailError       `json:"errors"`
}

// inviteOutcome is one address of an invite request and what became of it:
// refused (err, as the single-email verb answers it), invited (view), or
// still pending while the request runs.
type inviteOutcome[V any] struct {
	email   string
	view    V
	invited bool
	err     error
}

func (o inviteOutcome[V]) pending() bool { return o.err == nil && !o.invited }

// parseInviteAddresses reads an invite request's addresses in order. Each is
// normalized to its lowercased address, one that does not parse is refused on
// its own, and a repeat of an earlier one is dropped. No address at all, or
// more than MaxInviteEmails, refuses the whole request.
func parseInviteAddresses[V any](raw []string) ([]inviteOutcome[V], error) {
	if len(raw) == 0 {
		return nil, core.BadRequestSentence("emails: give at least one email address")
	}
	if len(raw) > MaxInviteEmails {
		return nil, core.BadRequestSentence(fmt.Sprintf("emails: an invite request takes at most %d email addresses", MaxInviteEmails))
	}
	out := make([]inviteOutcome[V], 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, r := range raw {
		o := inviteOutcome[V]{email: strings.TrimSpace(r)}
		if addr, err := mail.ParseAddress(r); err != nil {
			o.err = core.NewBadRequestError(InviteErrorInvalidEmail, "invalid email address", map[string]any{"email": o.email})
		} else {
			o.email = strings.ToLower(addr.Address)
		}
		if seen[o.email] {
			continue
		}
		seen[o.email] = true
		out = append(out, o)
	}
	return out, nil
}

// pendingAddresses yields the index of each address not yet refused or
// invited, judged as the loop reaches it.
func pendingAddresses[V any](out []inviteOutcome[V]) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := range out {
			if out[i].pending() && !yield(i) {
				return
			}
		}
	}
}

func countPending[V any](out []inviteOutcome[V]) int {
	n := 0
	for range pendingAddresses(out) {
		n++
	}
	return n
}

func hasPending[V any](out []inviteOutcome[V]) bool { return countPending(out) > 0 }

// refusal sorts a per-address guard's error: a coded refusal is that address's
// own answer, anything else (a failed read) fails the whole request before it
// writes.
func refusal(err error) (addressErr, requestErr error) {
	var coded *core.CodedError
	if err == nil || errors.As(err, &coded) {
		return err, nil
	}
	return nil, err
}

// createInviteErr is an address's refusal when its invite cannot be written:
// an outstanding invite to it holds the slot, or the store failed.
func createInviteErr(email, scope string, err error) error {
	if errors.Is(err, store.ErrConflict) {
		return core.NewBadRequestError(InviteErrorAlreadyInvited,
			fmt.Sprintf("%s already has a pending invite to this %s; resend it instead", email, scope),
			map[string]any{"email": email})
	}
	return mapStoreErr(err)
}

// inviteBatch splits a request's outcomes into Render's answer: the addresses
// invited, their invites, and each refused address with its code and
// sentence. A failure that is not public (a store error) is logged and
// answered without its text, as REST and GraphQL answer one.
func inviteBatch[V any](out []inviteOutcome[V]) (success []string, invites []V, errs []InviteEmailError) {
	success, invites, errs = []string{}, []V{}, []InviteEmailError{}
	for _, o := range out {
		if o.invited {
			success = append(success, o.email)
			invites = append(invites, o.view)
			continue
		}
		_, message, code := core.ErrorReply(o.err)
		switch {
		case code != "":
		case core.IsPublicError(o.err):
			code = "BAD_REQUEST"
		default:
			log.Printf("bex-api: invite %s: %v", o.email, o.err)
			code = core.CodeInternal
		}
		errs = append(errs, InviteEmailError{Email: o.email, Error: message, Code: code})
	}
	return success, invites, errs
}
