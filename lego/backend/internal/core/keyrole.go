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

package core

import (
	"context"
	"errors"
	"log"
	"strings"
)

// An API key acts with its creator's current member role in the workspace it
// was minted in (w9/m481, docs/ADR024-members.md § An API key acts with its
// creator's role). Render: "Your key's access adjusts to match your new member
// role" (render.com/docs/api-keys). Two mechanisms hold it:
//
//   - the key's own role tuple mirrors its creator's role in that workspace,
//     seated at mint and re-seated by every role change through the durable
//     role outbox (internal/tenancy, internal/store, internal/members);
//   - the request-time ceiling below: a key is allowed a relation on an object
//     only when its creator is allowed the same relation on the same object at
//     the same moment, through the same cache or the same uncached check.
//
// The tuple keeps a key in its own workspace (it has none anywhere else, and
// the ceiling refuses a workspace other than the one it is bound to); the
// ceiling makes a lagging or failed tuple write unable to lift a key above its
// creator. Neither alone is enough: a tuple can lag, and the creator's own
// tuples reach every workspace they belong to.

// KeyCreatorResolver names who minted a bex API key. isKey=false means the
// client is not a bex API key at all (an operator-provisioned client, decided
// by its own tuples); isKey with an empty creator is a key minted before the
// created-by stamp existed. An error means the registry could not answer.
// twofactor.Gate implements it over its cached Hydra lookup, *store.PGStore
// over the creator recorded on the key's membership row.
type KeyCreatorResolver interface {
	APIKeyCreator(ctx context.Context, clientID string) (creator string, isKey bool, err error)
}

// maxKeyChain bounds the creator walk. A key minted by another key (possible
// only before codex round-7 F3 made minting human-only) is capped by that
// key's own decision in turn; nothing legitimate is deeper than that.
const maxKeyChain = 3

// unattributedKeyRelations is everything a key with no recorded creator may
// still do: the relations a Developer holds in deploy/gitops/authz/model.fga,
// its binding before w9/m481. Such a key never gains more (invariant I3),
// whatever tuple it holds. TestUnattributedKeyCeilingIsTheModelsDeveloper
// holds the list to the model: a relation given to Developers there belongs
// here too (w22/043).
var unattributedKeyRelations = map[string]bool{
	RelCanView:          true,
	RelCanViewActivity:  true,
	RelCanViewLogs:      true,
	RelCanOperate:       true,
	RelCanCreate:        true,
	RelCanViewSensitive: true,
	RelCanManageKeys:    true,
	RelCanManageSSHKeys: true,
	RelCanViewBilling:   true,
}

// checkFunc is one OpenFGA decision for an explicit subject: the cached
// Checker.Check or the uncached FreshChecker.CheckFresh.
type checkFunc func(ctx context.Context, subject, relation, object string) (bool, error)

// keyCeiling is the request-time half of the rule above, called by checkAuthz
// and checkAuthzFresh after the caller's own positive decision, with the same
// check function that decision used. A stream a key opened is held to it as the
// key's own requests are, through StreamKeyCreators, because its identity names
// the key only by its Subject (Identity.MayBeAPIKey). Anything that is not an
// API key, or a deployment without the lookup, passes untouched.
func (b *Base) keyCeiling(ctx context.Context, id Identity, relation, object string, check checkFunc) error {
	keys, stream := b.KeyCreators, id.MayBeAPIKey()
	if stream {
		keys = b.StreamKeyCreators
	}
	if keys == nil || !stream && !id.IsAPIKey() {
		return nil
	}
	if !stream && b.outsideKeyWorkspace(ctx, id, object) {
		return ErrForbidden
	}
	clientID := id.KeyClientID()
	for depth := range maxKeyChain {
		creator, isKey, err := keys.APIKeyCreator(ctx, clientID)
		switch {
		case err != nil:
			return creatorLookupUnavailable(err)
		case !isKey:
			// clientID is a person, or an operator-provisioned client: the
			// decision already made for it stands.
			return nil
		case stream && depth == 0 && b.outsideKeyWorkspace(ctx, id, object):
			// Asked only now: a person's stream may be in any of their
			// workspaces.
			return ErrForbidden
		case creator == "":
			if !unattributedKeyRelations[relation] {
				return ErrForbidden
			}
			return nil
		}
		allowed, err := check(ctx, "user:"+creator, relation, object)
		if err != nil {
			return authzUnavailable(ctx, err)
		}
		if !allowed {
			return ErrForbidden
		}
		clientID = creator
	}
	return ErrForbidden
}

// outsideKeyWorkspace is I2 in depth: a key's tuples exist only in the
// workspace it is bound to, and a workspace decision is refused anywhere else
// even if a stray tuple (a hand-written grant) says otherwise. The resolution
// is the cached one every request already makes.
func (b *Base) outsideKeyWorkspace(ctx context.Context, id Identity, object string) bool {
	workspaceID, isWorkspace := strings.CutPrefix(object, WorkspaceObjectPrefix)
	if !isWorkspace || b.Workspace == nil {
		return false
	}
	home, bound := b.Workspace.Tenant(ctx, id)
	return !bound || home != workspaceID
}

// creatorLookupUnavailable fails a key decision closed: a creator that cannot
// be read is never an allow.
func creatorLookupUnavailable(err error) error {
	log.Printf("core: API key creator lookup unavailable: %v", err)
	return ErrAuthzUnavailable
}

// KeyCreator names who minted the caller when it is a bex API key. isKey is
// false for every other caller (a person, a delegated OAuth token, an
// operator-provisioned client, a deployment with no key registry); creator is
// "" for a key minted before the created-by stamp existed. An error means the
// key registry could not answer.
func (b *Base) KeyCreator(ctx context.Context) (creator string, isKey bool, err error) {
	id, ok := IdentityFrom(ctx)
	if !ok || !id.IsAPIKey() || b.KeyCreators == nil {
		return "", false, nil
	}
	creator, isKey, err = b.KeyCreators.APIKeyCreator(ctx, id.KeyClientID())
	if err != nil {
		return "", false, creatorLookupUnavailable(err)
	}
	return creator, isKey, nil
}

// StoredIdentity is the Identity a decision is made as for a subject kept from
// an earlier request (an automation's created_by, a queued message's author, an
// avatar upload URL's maker) when no credential of theirs is present. A person
// or an operator-provisioned client is MethodSession (ADR101 D4). A bex API
// key's client id is MethodOAuth2, so keyCeiling and twofactor.Gate still hold
// the key to its creator's current role, its workspace and its login
// requirements instead of passing it as a person. A key registry that cannot
// answer is ErrAuthzUnavailable.
func (b *Base) StoredIdentity(ctx context.Context, subject string) (Identity, error) {
	if b.KeyCreators != nil && subject != "" {
		_, isKey, err := b.KeyCreators.APIKeyCreator(ctx, subject)
		if err != nil {
			return Identity{}, creatorLookupUnavailable(err)
		}
		if isKey {
			return Identity{Subject: subject, ClientID: subject, Method: MethodOAuth2}, nil
		}
	}
	return Identity{Subject: subject, Method: MethodSession}, nil
}

// ActingSubject is the person behind the request in ctx, as a deploy or a
// cancel records who asked (deploys.triggered_by and canceled_by, w1/m805 D1
// and D2): the subject of a session or a delegated OAuth token, the creator of
// a bex API key with a recorded creator, and the caller's own subject
// otherwise (a key with no recorded creator, an operator-provisioned client).
// keys is the cached creator lookup the key ceiling already read for this
// request (Base.KeyCreators); nil leaves a key its own subject. A lookup that
// cannot answer is logged and leaves the key its own subject: naming the
// person is never worth failing the write. "" for a request with no identity.
func ActingSubject(ctx context.Context, keys KeyCreatorResolver) string {
	id, ok := IdentityFrom(ctx)
	if !ok || !id.IsAPIKey() || keys == nil {
		return id.Subject
	}
	creator, isKey, err := keys.APIKeyCreator(ctx, id.KeyClientID())
	if err != nil {
		log.Printf("core: API key creator lookup unavailable, attributing the request to the key: %v", err)
		return id.Subject
	}
	if isKey && creator != "" {
		return creator
	}
	return id.Subject
}

// ActingSubject is ActingSubject through b's creator lookup.
func (b *Base) ActingSubject(ctx context.Context) string {
	return ActingSubject(ctx, b.KeyCreators)
}

// KeyCreatorSubjects is ActingSubject at read time, for a row that stored a
// key's own client id (a deploy before w1/m805, an audit row, w37/m948): it
// maps each subject that names a bex API key with a recorded creator to that
// creator's subject, one lookup per distinct subject through keys, which
// caches them (twofactor.Gate). A subject that is no live key, a key with no
// recorded creator and everything after a lookup that cannot answer are
// absent; the first failure is logged and ends the walk, so a registry outage
// costs one lookup, not one per key. nil keys resolve nothing.
func KeyCreatorSubjects(ctx context.Context, keys KeyCreatorResolver, subjects []string) map[string]string {
	out := map[string]string{}
	if keys == nil {
		return out
	}
	asked := map[string]bool{}
	for _, subject := range subjects {
		if subject == "" || asked[subject] {
			continue
		}
		asked[subject] = true
		creator, isKey, err := keys.APIKeyCreator(ctx, subject)
		if err != nil {
			log.Printf("core: API key creator lookup unavailable, naming no person for the key: %v", err)
			return out
		}
		if isKey && creator != "" {
			out[subject] = creator
		}
	}
	return out
}

// AttributedAPIKey reports whether the caller is a bex API key with a recorded
// creator: a first-party credential a person minted through the mint-class
// gate, revoked with that person's membership. An error means the key registry
// could not answer. It is false for every other caller, including any other
// client_credentials client.
func (b *Base) AttributedAPIKey(ctx context.Context) (bool, error) {
	creator, isKey, err := b.KeyCreator(ctx)
	return isKey && creator != "", err
}

// AuthorizeExportClass gates a verb that exports the workspace's activity under
// a durable secret (a webhook endpoint's create and repoint), that changes a
// member's role (w9/116), removes one or revokes an invite, or that issues a
// Postgres login and returns its password (w9/117), on the credential class:
// AuthorizeMintClass's callers plus a bex API key with a recorded creator,
// which Render's keys are (its permissions include "Create, update, and delete
// webhooks", "Update member roles and remove members" and "Create and delete
// database credentials"). A delegated third-party OAuth token and any other
// machine client stay refused (w4/079, round 24 H-1). Like AuthorizeMintClass
// it decides no role: the verb's relation check does, and for a key that check
// is already capped by its creator.
func (b *Base) AuthorizeExportClass(ctx context.Context) error {
	if id, ok := IdentityFrom(ctx); ok && id.IsAPIKey() {
		if err := revalidateBearer(ctx); err != nil {
			return err
		}
		attributed, err := b.AttributedAPIKey(ctx)
		if err != nil {
			return err
		}
		if !attributed {
			return errUnattributedKey
		}
		return nil
	}
	return b.AuthorizeMintClass(ctx)
}

// HoldsFresh reports, audit-silent and uncached, whether the caller holds
// relation on object: the form a field-level projection uses (who sees a
// webhook's secret, a workspace's billing figures, every sandbox) instead of
// asking the checker directly, so an API key's answer is capped by its creator
// there too. A refusal, the OAuth capability's included, is (false, nil); a
// check that could not answer is ErrAuthzUnavailable. The caller decides what
// a nil checker means before asking.
func (b *Base) HoldsFresh(ctx context.Context, relation, object string) (bool, error) {
	err := b.checkAuthzFresh(ctx, relation, object)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrAuthzUnavailable):
		return false, err
	default:
		return false, nil
	}
}
