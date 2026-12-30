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

package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// An invite named by its id is judged only for the person it was sent to: to
// anyone else, whatever its state, the id names nothing, on a workspace's
// invites and an organization's alike. The emailed token still tells its
// holder which refusal it is, and the addressee is told by id too.
func TestInviteIDAnswersOnlyItsAddresseePG(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()
	f := newOrgFixture(t, ctx, st, "inviteid")
	stranger, strangerEmail := "stranger-"+f.owner, "stranger@example.test"
	hour, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	type invite struct{ id, token, email string }
	kinds := map[string]struct {
		create func(t *testing.T, email string, expiresAt time.Time) invite
		accept func(ctx context.Context, ref InviteRef, subject, email string) error
	}{
		"workspace": {
			create: func(t *testing.T, email string, expiresAt time.Time) invite {
				inv, err := st.CreateInvite(ctx, f.primary.ID, email, "developer", "tok-"+email+f.owner, f.owner, expiresAt)
				if err != nil {
					t.Fatal(err)
				}
				return invite{inv.ID, inv.Token, email}
			},
			accept: func(ctx context.Context, ref InviteRef, subject, email string) error {
				_, err := st.AcceptInvite(ctx, ref, subject, email)
				return err
			},
		},
		"organization": {
			create: func(t *testing.T, email string, expiresAt time.Time) invite {
				inv, err := st.CreateOrganizationInvite(ctx, f.org.ID, email, OrgRoleMember, "otok-"+email+f.owner, f.owner, expiresAt)
				if err != nil {
					t.Fatal(err)
				}
				return invite{inv.ID, inv.Token, email}
			},
			accept: func(ctx context.Context, ref InviteRef, subject, email string) error {
				_, _, err := st.AcceptOrganizationInvite(ctx, ref, subject, email)
				return err
			},
		},
	}
	for kind, k := range kinds {
		t.Run(kind, func(t *testing.T) {
			pending := k.create(t, kind+"-pending@example.test", hour)
			expired := k.create(t, kind+"-expired@example.test", past)
			accepted := k.create(t, kind+"-accepted@example.test", hour)
			acceptedBy := kind + "-accepted-" + f.owner
			if err := k.accept(ctx, InviteRef{ID: accepted.id}, acceptedBy, accepted.email); err != nil {
				t.Fatalf("the addressee accepts by id: %v", err)
			}

			missing := k.accept(ctx, InviteRef{ID: "inv-nosuch"}, stranger, strangerEmail)
			if !errors.Is(missing, ErrNotFound) {
				t.Fatalf("an id that names nothing = %v, want ErrNotFound", missing)
			}
			for _, c := range []struct {
				state             string
				inv               invite
				byToken, toItsOwn error
			}{
				{"pending", pending, ErrInviteEmailMismatch, nil},
				{"accepted", accepted, ErrInviteAlreadyAccepted, ErrInviteAlreadyAccepted},
				{"expired", expired, ErrInviteExpired, ErrInviteExpired},
			} {
				// An account with no address is nobody's addressee either.
				for _, email := range []string{strangerEmail, ""} {
					if err := k.accept(ctx, InviteRef{ID: c.inv.id}, stranger, email); fmt.Sprint(err) != fmt.Sprint(missing) || !errors.Is(err, ErrNotFound) {
						t.Errorf("%s invite by id as %q = %v, want what a missing one answers: %v", c.state, email, err, missing)
					}
				}
				if err := k.accept(ctx, InviteRef{Token: c.inv.token}, stranger, strangerEmail); !errors.Is(err, c.byToken) {
					t.Errorf("%s invite by another person's token = %v, want %v", c.state, err, c.byToken)
				}
				if err := k.accept(ctx, InviteRef{ID: c.inv.id}, kind+"-"+c.state+"-"+f.owner, c.inv.email); !errors.Is(err, c.toItsOwn) {
					t.Errorf("%s invite by id as its addressee = %v, want %v", c.state, err, c.toItsOwn)
				}
			}
		})
	}
}

// Whoever an organization's invite was not sent to is refused without waiting
// for the organization, as for a workspace's: only the addressee takes its lock.
func TestOrganizationInviteRefusesOthersWithoutItsLockPG(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()
	f := newOrgFixture(t, ctx, st, "invitelock")
	inv, err := st.CreateOrganizationInvite(ctx, f.org.ID, "invitee@example.test", OrgRoleMember, "otok-"+f.owner, f.owner, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := lockOrganization(ctx, tx, f.org.ID); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		ref  InviteRef
		want error
	}{
		"by id":    {InviteRef{ID: inv.ID}, ErrNotFound},
		"by token": {InviteRef{Token: inv.Token}, ErrInviteEmailMismatch},
	} {
		waited, cancel := context.WithTimeout(ctx, 5*time.Second)
		if _, _, err := st.AcceptOrganizationInvite(waited, c.ref, "stranger-"+f.owner, "stranger@example.test"); !errors.Is(err, c.want) {
			t.Errorf("%s while the organization is locked = %v, want %v", name, err, c.want)
		}
		cancel()
	}
}
