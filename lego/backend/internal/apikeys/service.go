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

// Package apikeys is the machine-credential feature: OAuth2 clients
// (client_credentials grant) in the platform's Hydra. The Service gates + guards;
// the Hydra admin store is the injected seam. One implementation, three surfaces.
package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

// APIKey is a machine credential: an OAuth2 client in the platform's Hydra
// (docs/ADR012-auth.md). Secret and Key are populated exactly once — on create —
// and never returned by list. CreatedBy/LastUsedAt are hygiene metadata
// (w4/m13): who minted the key, and when a token for it was last introspected.
type APIKey struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Secret string `json:"secret,omitempty"` // only on create; store it — it is not retrievable
	// Key is the bearer form of the credential (BearerKey: the id and secret in
	// one string), sent as `Authorization: Bearer` the way a Render API key is
	// (docs/ADR012-auth.md §8e). Like Secret it exists only on create.
	Key        string `json:"key,omitempty"`
	CreatedAt  string `json:"createdAt"`
	CreatedBy  string `json:"createdBy,omitempty"`  // minting caller's identity subject
	LastUsedAt string `json:"lastUsedAt,omitempty"` // last introspection (RFC 3339); empty => never used
	// CreatedSignIn is how the minting caller was signed in (w7/m465,
	// docs/ADR012-auth.md §9b): the stamp a workspace that requires Google
	// login reads. Unrecorded on keys minted before the stamp existed, which
	// that requirement exempts. Internal: never on the wire.
	CreatedSignIn core.SignIn `json:"-"`
	// Permissions is the key's grant (w9/m496, core.KeyGrant): All, or the
	// Render permissions it was given. Filled by the service from the key's
	// binding, never by the Hydra store.
	Permissions core.KeyGrant `json:"permissions"`
}

// APIKeyStore is the Service's seam to the OAuth2 client registry — Hydra's admin
// API in production (NewHydraAPIKeys), a fake in tests. nil => the api-key verbs
// report core.ErrAPIKeysUnavailable.
type APIKeyStore interface {
	// Create mints a key stamped with its creator's subject and sign-in.
	Create(ctx context.Context, name, createdBy string, signIn core.SignIn) (APIKey, error)
	// List returns every key, or an error: never part of the list. Its cost
	// grows with the whole registry, so a read of known keys uses ReadKeys.
	List(ctx context.Context) ([]APIKey, error)
	// Get reads one key (secret omitted); an unknown client, or one that is
	// not a bex key, is core.ErrNotFound.
	Get(ctx context.Context, id string) (APIKey, error)
	Delete(ctx context.Context, id string) error
	// Touch stamps the key `id` as used at `at`. Best-effort, called off the
	// request path (throttled by the Service); a no-op for non-api-key clients.
	Touch(ctx context.Context, id string, at time.Time) error
	// KeyOwner resolves key `id` to the identity subject that minted it (the
	// bex.co/created-by stamp, w4/m13) — the key→identity binding a machine
	// caller's GET /v1/users resolves its owning human through (w4/m25).
	// ok=false for an unknown/non-API-key client or a key minted before the
	// stamp existed.
	KeyOwner(ctx context.Context, id string) (subject string, ok bool)
}

// readKeysConcurrency bounds ReadKeys' simultaneous registry reads.
const readKeysConcurrency = 8

// ReadKeys reads the named keys from the registry, in the order of ids. A key
// the registry no longer holds is left out; any other failed read fails the
// whole call, so the result is never silently short.
func ReadKeys(ctx context.Context, registry APIKeyStore, ids []string) ([]APIKey, error) {
	read := make([]APIKey, len(ids))
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(readKeysConcurrency)
	for i, id := range ids {
		g.Go(func() error {
			key, err := registry.Get(ctx, id)
			if errors.Is(err, core.ErrNotFound) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("read API key %s: %w", id, err)
			}
			read[i] = key
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(read, func(k APIKey) bool { return k.ID == "" }), nil
}

// workspaceKeyLister lists the client ids of every key bound to a workspace:
// where its key list, quota and teardowns start.
type workspaceKeyLister interface {
	WorkspaceKeys(ctx context.Context, tenantID string) ([]string, error)
}

// KeyBinder ties a minted API key to its tenant: the mapping row that lets a
// machine caller resolve to workspace:tea-<id>, plus the OpenFGA membership that
// lets it authorize there (replacing the legacy workspace:default). nil Binding
// (the store off) => keys mint unbound, as before tenant onboarding (w1/m9).
type KeyBinder interface {
	workspaceKeyLister
	// BindKey seats the key at createdBy's current role in tenantID (w9/m481),
	// so it acts with its creator's role; "" binds it as a Developer.
	BindKey(ctx context.Context, clientID, tenantID, createdBy string) error
	UnbindKey(ctx context.Context, clientID string) error
	// TenantForKey resolves the workspace a bound key belongs to (ok=false for
	// an unbound/unknown key) — the read side of BindKey, used to scope
	// RevokeAPIKey to one workspace's own keys (w6/m18).
	TenantForKey(ctx context.Context, clientID string) (tenantID string, ok bool)
}

// KeyGrantBinder records and reads a bound key's grant (w9/m496, migration
// 0300). *tenancy.Service implements it; a binder without it scopes no key, so
// every key it binds acts with All and a mint naming permissions is refused.
type KeyGrantBinder interface {
	SetKeyGrant(ctx context.Context, clientID string, g core.KeyGrant) error
	// APIKeyGrantsOfTenant is every key bound to tenantID with its grant; a
	// key it does not name acts with All.
	APIKeyGrantsOfTenant(ctx context.Context, tenantID string) (map[string]core.KeyGrant, error)
}

// errCannotScope refuses a grant other than All where none can be recorded
// (the store-off mode, or a binder that records no grants).
var errCannotScope = fmt.Errorf("%w: permissions: this deployment cannot scope an API key", core.ErrBadRequest)

// KeyQuotaLocker serializes one workspace's count→Hydra-create→bind sequence
// across bex-api replicas. The Postgres-backed tenant service implements it
// with a transaction-scoped advisory lock; non-Postgres test/legacy binders may
// omit it and retain the process-local lock.
type KeyQuotaLocker interface {
	WithTenantAdvisoryLock(ctx context.Context, tenantID string, fn func() error) error
}

// AccountDeletionReader lets credential issuance close the race with account
// deletion. Production's tenant binding implements it from the same Postgres
// tombstone used by onboarding; legacy/in-memory binders may omit it.
type AccountDeletionReader interface {
	AccountDeletionTombstoned(context.Context, string) (bool, error)
}

type accountKeyBinding interface {
	UnbindKey(context.Context, string) error
	// workspaceKeyLister scopes the membership-exit teardown to one workspace's
	// keys (w2/m163). The account-deletion path does not need it — that one is
	// deliberately global by subject — but both share this adapter.
	workspaceKeyLister
}

// AccountTeardown is the trusted account-worker adapter for machine
// credentials. It preserves the same fail-closed unbind-before-delete order as
// the public revoke verb without pretending the worker is a workspace admin.
type AccountTeardown struct {
	Store   APIKeyStore
	Binding accountKeyBinding
}

func (a AccountTeardown) List(ctx context.Context) ([]APIKey, error) {
	if a.Store == nil {
		return nil, core.ErrAPIKeysUnavailable
	}
	return a.Store.List(ctx)
}

func (a AccountTeardown) CleanupSubject(ctx context.Context, subject string) error {
	_, err := a.cleanup(ctx, subject, "")
	return err
}

// CleanupSubjectInWorkspace is CleanupSubject narrowed to ONE workspace: it
// revokes the keys `subject` created that are bound to `workspaceID`, and
// returns their ids so the caller can audit what it just killed.
//
// This is the membership-exit disposition (w2/m163, decided in that milestone's
// t001): an API key is a delegation of one subject's authority, so when the
// authorizing membership ends the credential has no basis left. It is the same
// rule ADR086 already applies to account deletion — the difference is only
// scope, because leaving one workspace says nothing about the subject's keys
// elsewhere.
//
// It is deliberately the SAME code path as the account-deletion cleanup rather
// than a second implementation, so the fail-closed unbind-before-delete order
// (codex round-16 #13) cannot drift between them.
func (a AccountTeardown) CleanupSubjectInWorkspace(ctx context.Context, subject, workspaceID string) ([]string, error) {
	if workspaceID == "" {
		// Guard, not a convenience: an empty workspace would silently widen a
		// per-workspace removal into the global account-deletion teardown.
		return nil, fmt.Errorf("%w: workspace is required to scope key teardown", core.ErrBadRequest)
	}
	return a.cleanup(ctx, subject, workspaceID)
}

// cleanup is the one teardown body. workspaceID == "" means every key the
// subject created (account deletion); otherwise only those bound to it.
func (a AccountTeardown) cleanup(ctx context.Context, subject, workspaceID string) ([]string, error) {
	if a.Store == nil || a.Binding == nil {
		return nil, core.ErrAPIKeysUnavailable
	}
	keys, err := a.candidates(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var revoked []string
	for _, key := range keys {
		if key.CreatedBy != subject {
			continue
		}
		// SECURITY (codex round-16 #13): unbind BEFORE the Hydra delete, and
		// never discard the unbind error. The binding + FGA tuple are what still
		// authorize an already-minted token, so reporting success after a failed
		// unbind would leave residual authority behind a completed-looking
		// revocation. This order leaves a retryable unbound-but-live client
		// instead.
		if err := a.Binding.UnbindKey(ctx, key.ID); err != nil {
			return revoked, fmt.Errorf("unbind API key %s: %w", key.ID, err)
		}
		if err := a.Store.Delete(ctx, key.ID); err != nil && !errors.Is(err, core.ErrNotFound) {
			return revoked, fmt.Errorf("delete API key %s: %w", key.ID, err)
		}
		revoked = append(revoked, key.ID)
	}
	return revoked, nil
}

// candidates reads the keys a teardown chooses from. One workspace's are the
// keys bound to it: an unbound key authorizes nothing there, and leaving one
// workspace must never reach into the subject's keys in another. An account's
// are the whole registry, because a key with no binding has no other record.
func (a AccountTeardown) candidates(ctx context.Context, workspaceID string) ([]APIKey, error) {
	if workspaceID == "" {
		return a.Store.List(ctx)
	}
	return boundKeys(ctx, a.Store, a.Binding, workspaceID)
}

// boundKeys reads every key bound to workspaceID, from its bindings.
func boundKeys(ctx context.Context, registry APIKeyStore, binding workspaceKeyLister, workspaceID string) ([]APIKey, error) {
	ids, err := binding.WorkspaceKeys(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list the workspace's API keys: %w", err)
	}
	return ReadKeys(ctx, registry, ids)
}

// WorkspaceKeyBinding is the binding side of a deleted workspace's key
// teardown; *tenancy.Service implements it.
type WorkspaceKeyBinding interface {
	workspaceKeyLister
	// RevokeWorkspaceKey ends the key's authority in tenantID but keeps its
	// binding row, which is how a retried delete finds the key again.
	RevokeWorkspaceKey(ctx context.Context, tenantID, clientID string) error
}

// WorkspacePurger revokes every API key bound to a workspace being deleted,
// whoever minted it (w9/120): a key acts in exactly the workspace it is bound
// to, so with that workspace gone it has no basis left. It is a pre-cascade
// purger. ListTenantMembers, which the delete revokes, lists people only, and
// the cascade then drops the binding that RevokeAPIKey needs to find the key.
//
// Each key loses its tuples and is refused on every replica first, then its
// Hydra client is deleted, and the tenant cascade drops its row. A failure at
// any step leaves the row, so the retried delete finds the key and finishes.
// A Hydra client that is already gone, or is not a bex key, counts as deleted.
type WorkspacePurger struct {
	Store   APIKeyStore
	Binding WorkspaceKeyBinding
}

func (p WorkspacePurger) PurgeWorkspace(ctx context.Context, tenantID string) error {
	keys, err := p.Binding.WorkspaceKeys(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("list API keys: %w", err)
	}
	for _, id := range keys {
		if err := p.Binding.RevokeWorkspaceKey(ctx, tenantID, id); err != nil {
			return fmt.Errorf("revoke API key %s: %w", id, err)
		}
		if err := p.Store.Delete(ctx, id); err != nil && !errors.Is(err, core.ErrNotFound) {
			return fmt.Errorf("delete API key %s: %w", id, err)
		}
	}
	return nil
}

// Service manages machine credentials over the injected APIKeyStore.
type Service struct {
	*core.Base
	APIKeys APIKeyStore
	// AccountWorkspaces supplies the account inventory's own memberships.
	AccountWorkspaces AccountWorkspaceStore
	// Binding, when set (the control-plane store is on), ties each minted key to
	// the caller's tenant. nil => legacy unbound mint (store off).
	Binding KeyBinder
	// MaxActiveKeys is the per-workspace credential quota (zero => secure
	// default). CreationLimiter bounds credential churn independently of the
	// ordinary request limiter; the composition root wires the production value.
	MaxActiveKeys   int
	CreationLimiter *core.KeyedRateLimiter[string]
	// Organizations, when set (the store is on), holds an org's audit-log
	// keys (organizations.go, w1/m657). nil => org keys are unavailable.
	Organizations OrganizationKeyStore
	// UserIDs names a key's creator by usr- id on every read (w9/m1017); the
	// stored subject stays the input to the service's own checks.
	UserIDs  core.UserIDLookup
	createMu sync.Mutex
	// touch throttle: earliest next last-used write per key id. Guards against a
	// chatty caller turning every introspection into a Hydra write (w4/m13).
	touchMu   sync.Mutex
	nextTouch map[string]time.Time
}

const defaultMaxActiveKeys = 20

// NewCreationRateLimiter returns the production per-workspace issuance budget:
// a small burst for setup/rotation, followed by steady bounded churn.
func NewCreationRateLimiter() *core.KeyedRateLimiter[string] {
	return core.NewKeyedRateLimiter[string](20, 5, 24*time.Hour, time.Hour)
}

func (s *Service) activeKeyQuota() int {
	if s.MaxActiveKeys > 0 {
		return s.MaxActiveKeys
	}
	return defaultMaxActiveKeys
}

// relOwnKeys is the relation over a member's own API keys (w9/m514,
// docs/ADR024-members.md § Every member mints and manages their own API
// keys): every member role holds it, as it holds the same relation over their
// own SSH keys, because on Render each person creates, edits and revokes
// their keys on their own Account Settings. Minting, the permission catalog
// and listing, editing or revoking the keys one minted gate on it; another
// member's key, and the workspace-wide list, are an Admin's alone
// (core.RelCanManage, w9/m539, I14). What a key may do is unchanged: its
// creator's current role, and its grant (I9).
const relOwnKeys = core.RelCanManageSSHKeys

// CreateAPIKey mints a new machine credential. The returned Secret, and the Key
// that carries it as one bearer string, are shown once, and the caller's
// identity (IdentityFrom) is stamped as the key's created-by.
// permissions is the key's grant (w9/m496): nil is All, every permission the
// creator's role allows, as Render's "All" preset and every key minted before
// scoped keys; anything else must name catalog permissions the caller's
// current role allows (403 otherwise), checked at a write's freshness.
// With the store on, the key is bound to ownerID's tenant (Render's `ownerId`,
// w6/m18; "" => the caller's default workspace, membership-checked via
// core.WithWorkspace like every other explicit-target verb) — a mapping row +
// the FGA membership that lets it authorize against workspace:tea-<id>. A
// session-less machine caller with no tenant is refused rather than minting an
// orphaned, tuple-less key. A bind failure rolls the Hydra client back so no
// half-bound credential lingers.
func (s *Service) CreateAPIKey(ctx context.Context, ownerID, name string, permissions *core.KeyGrant) (key APIKey, err error) {
	defer func() { key, err = s.namedKey(ctx, key, err) }()
	// codex round-7 F3: minting a durable credential is reserved for direct
	// human callers (AuthorizeMintClass) — a machine token must not
	// self-replicate, and a consented third-party client must not persist past
	// its consent.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return APIKey{}, err
	}
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, relOwnKeys); err != nil {
		return APIKey{}, err
	}
	// round-5 finding 4: minting a bound API key issues a durable credential with
	// its own lifetime, so re-assert membership against the source of truth
	// (uncached). A caller whose membership was revoked within the last
	// PositiveTTL must not ride a stale cached positive to mint a key.
	if err := s.AuthorizeFresh(ctx, relOwnKeys); err != nil {
		return APIKey{}, err
	}
	if s.APIKeys == nil {
		return APIKey{}, core.ErrAPIKeysUnavailable
	}
	// The one free-form label rule (no control characters, at most 100 code
	// points), applied before any credential is minted so a refused name
	// creates no OAuth client (w21/023).
	name, err = core.TrimmedLabel(name)
	if err != nil {
		return APIKey{}, err
	}
	if name == "" {
		return APIKey{}, fmt.Errorf("%w: name: must not be blank", core.ErrBadRequest)
	}
	grant := core.AllKeyGrant()
	if permissions != nil {
		if grant, err = core.ValidateKeyGrant(*permissions); err != nil {
			return APIKey{}, err
		}
	}
	createdBy := ""
	if id, ok := core.IdentityFrom(ctx); ok {
		createdBy = id.Subject
	}
	if s.Binding == nil {
		if !grant.All {
			return APIKey{}, errCannotScope
		}
		key, err := s.APIKeys.Create(ctx, name, createdBy, core.KeySignInStamp(ctx)) // store off — unbound, as before
		if err != nil {
			return APIKey{}, err
		}
		key.Permissions = grant
		return withBearerKey(key), nil
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok {
		return APIKey{}, fmt.Errorf("%w: caller has no tenant to bind the key to", core.ErrBadRequest)
	}
	grants, scopable := s.Binding.(KeyGrantBinder)
	if !grant.All && !scopable {
		return APIKey{}, errCannotScope
	}
	// Render: "Your member role in the selected workspace determines which
	// permissions you can grant an API key." Checked before any credential
	// exists, uncached, as a write is.
	if err := s.RequireGrantableKeyGrant(ctx, createdBy, tenantID, grant); err != nil {
		return APIKey{}, err
	}
	// The mutex is a local fast path. Production's Postgres-backed Binding also
	// takes a workspace advisory lock below, closing the count→create→bind race
	// across bex-api replicas.
	s.createMu.Lock()
	defer s.createMu.Unlock()
	if s.CreationLimiter != nil && !s.CreationLimiter.Bucket(tenantID).Allow() {
		return APIKey{}, core.NewConflictError(
			"API_KEY_CREATION_RATE_LIMIT",
			"API key creation rate exceeded for this workspace",
			map[string]any{"ownerId": tenantID},
		)
	}
	create := func() error {
		var err error
		if key, err = s.createBoundAPIKey(ctx, tenantID, name, createdBy); err != nil {
			return err
		}
		// The secret has not left this function yet, so nobody holds the key
		// while its row still says All; a failed write takes the key back.
		if !grant.All {
			if err := grants.SetKeyGrant(ctx, key.ID, grant); err != nil {
				s.discardKey(ctx, key.ID)
				return fmt.Errorf("record api key permissions: %w", err)
			}
		}
		key.Permissions = grant
		return nil
	}
	if locker, ok := s.Binding.(KeyQuotaLocker); ok {
		if err := locker.WithTenantAdvisoryLock(ctx, tenantID, create); err != nil {
			return APIKey{}, err
		}
	} else if err := create(); err != nil {
		return APIKey{}, err
	}
	return withBearerKey(key), nil
}

// nameCreators shows each key's creator as the person's usr- id, in place;
// one that names no person reads empty, never a Kratos subject or a client
// UUID. It runs at the read boundary, after the checks that match CreatedBy
// against the caller's subject.
func (s *Service) nameCreators(ctx context.Context, keys []APIKey) error {
	subjects := make([]string, 0, len(keys))
	for _, k := range keys {
		if k.CreatedBy != "" {
			subjects = append(subjects, k.CreatedBy)
		}
	}
	if len(subjects) == 0 {
		return nil
	}
	named, err := core.PersonUserIDs(ctx, s.KeyCreators, s.UserIDs, subjects)
	if err != nil {
		return err
	}
	for i := range keys {
		keys[i].CreatedBy = named[keys[i].CreatedBy]
	}
	return nil
}

// namedKey is nameCreators for the one key a write answers, passing a failed
// write's error through.
func (s *Service) namedKey(ctx context.Context, key APIKey, err error) (APIKey, error) {
	if err != nil {
		return APIKey{}, err
	}
	keys := []APIKey{key}
	err = s.nameCreators(ctx, keys)
	return keys[0], err
}

// withBearerKey adds the bearer form to a freshly minted key. Only
// CreateAPIKey calls it: a key read back from the store has no secret, and so
// no bearer form to show.
func withBearerKey(key APIKey) APIKey {
	key.Key = BearerKey(key.ID, key.Secret)
	return key
}

func (s *Service) createBoundAPIKey(ctx context.Context, tenantID, name, createdBy string) (APIKey, error) {
	if err := s.refuseDeletingCreator(ctx, createdBy); err != nil {
		return APIKey{}, err
	}
	full, err := s.atActiveKeyQuota(ctx, tenantID)
	if err != nil {
		return APIKey{}, err
	}
	if full {
		return APIKey{}, core.NewConflictError(
			"API_KEY_ACTIVE_LIMIT",
			"workspace has the maximum number of active API keys",
			map[string]any{"ownerId": tenantID, "limit": s.activeKeyQuota()},
		)
	}
	key, err := s.APIKeys.Create(ctx, name, createdBy, core.KeySignInStamp(ctx))
	if err != nil {
		return APIKey{}, err
	}
	if err := s.Binding.BindKey(ctx, key.ID, tenantID, createdBy); err != nil {
		// No orphaned credentials: the Hydra client is live but unbound — delete
		// it so a half-minted key can't authenticate (its tuple was never written).
		_ = s.APIKeys.Delete(ctx, key.ID)
		return APIKey{}, fmt.Errorf("bind api key to tenant: %w", err)
	}
	// Recheck after the external Hydra create and local binding. If deletion
	// committed while issuance was in flight, roll both halves back. If it
	// commits after this check, the deletion worker's later Hydra inventory sees
	// this completed key, so every ordering converges without an orphan.
	if err := s.refuseDeletingCreator(ctx, createdBy); err != nil {
		s.discardKey(ctx, key.ID)
		return APIKey{}, err
	}
	return key, nil
}

// atActiveKeyQuota reports whether tenantID already holds its quota of keys.
// The registry is asked only when the bindings alone reach the quota, since a
// binding whose client is gone is no active key.
func (s *Service) atActiveKeyQuota(ctx context.Context, tenantID string) (bool, error) {
	ids, err := s.Binding.WorkspaceKeys(ctx, tenantID)
	if err != nil {
		return false, fmt.Errorf("count the workspace's API keys: %w", err)
	}
	if len(ids) < s.activeKeyQuota() {
		return false, nil
	}
	active, err := ReadKeys(ctx, s.APIKeys, ids)
	return len(active) >= s.activeKeyQuota(), err
}

// discardKey takes back a key whose mint did not finish: its binding, then
// its client. Best effort, as a mint's own rollback has always been.
func (s *Service) discardKey(ctx context.Context, id string) {
	_ = s.Binding.UnbindKey(ctx, id)
	_ = s.APIKeys.Delete(ctx, id)
}

func (s *Service) refuseDeletingCreator(ctx context.Context, subject string) error {
	reader, ok := s.Binding.(AccountDeletionReader)
	if !ok || subject == "" {
		return nil
	}
	pending, err := reader.AccountDeletionTombstoned(ctx, subject)
	if err != nil {
		return err
	}
	if pending {
		return core.NewAccountDeletionPendingError()
	}
	return nil
}

// touchThrottle is the minimum interval between last-used writes for one key.
const touchThrottle = time.Minute

// TouchAPIKey records that key `id` was just used — the auth gate calls it after
// a successful API-key introspection. It is deliberately NOT a Core verb: no
// Authorize (the platform is recording its own telemetry, not a caller action),
// no ctx/error return (fire-and-forget). It throttles to one store write per key
// per touchThrottle and runs the write on a background goroutine, so a request is
// never blocked on — nor charged for — a Hydra write. A non-api-key client id is
// filtered out by the store (isAPIKey) before any write.
func (s *Service) TouchAPIKey(id string) {
	if s.APIKeys == nil || id == "" {
		return
	}
	now := s.Now()
	s.touchMu.Lock()
	if next, ok := s.nextTouch[id]; ok && now.Before(next) {
		s.touchMu.Unlock()
		return
	}
	if s.nextTouch == nil {
		s.nextTouch = map[string]time.Time{}
	}
	// Drop entries whose window has elapsed so the map stays bounded by keys used
	// within the last touchThrottle, not by every client_id ever introspected
	// (dynamic client registration can mint unbounded distinct client_ids). This
	// runs only on the dispatch path (≤ once per key per window), so it's cheap.
	for k, next := range s.nextTouch {
		if !now.Before(next) {
			delete(s.nextTouch, k)
		}
	}
	s.nextTouch[id] = now.Add(touchThrottle)
	s.touchMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = s.APIKeys.Touch(ctx, id, now)
	}()
}

// ListAPIKeys returns ownerID's machine credentials (secrets omitted); ""
// means the caller's default workspace (w6/m18). By default every caller,
// whatever their role, sees only the keys they minted there, as each person
// does on Render's Account Settings (w9/m539, I10); a machine caller owns
// nothing, so a key's own list is empty. allMembers asks for every key bound
// to the workspace, which only an Admin may (I14): its one Authorize is
// can_manage instead of the own-keys relation, so a demoted member's keys and
// keys with no recorded creator stay reachable for revoke. With the store off
// (Binding nil), keys mint unbound and the list is not scoped to a workspace
// — the legacy single-tenant mode. With the store on, a caller who resolves
// to no tenant sees an empty list rather than every workspace's keys (the
// same pattern apps.List uses).
func (s *Service) ListAPIKeys(ctx context.Context, ownerID string, allMembers bool) (keys []APIKey, err error) {
	defer func() {
		if err == nil {
			err = s.nameCreators(ctx, keys)
		}
	}()
	ctx = core.WithWorkspace(ctx, ownerID)
	relation := relOwnKeys
	if allMembers {
		relation = core.RelCanManage
	}
	if err := s.Authorize(ctx, relation); err != nil {
		return nil, err
	}
	if s.APIKeys == nil {
		return nil, core.ErrAPIKeysUnavailable
	}
	tenantID, scoped := s.boundTenant(ctx)
	switch {
	case !scoped:
		keys, err = s.APIKeys.List(ctx)
	case tenantID == "":
		return []APIKey{}, nil
	default:
		keys, err = boundKeys(ctx, s.APIKeys, s.Binding, tenantID)
	}
	if err != nil {
		return nil, err
	}
	if !allMembers {
		keys = slices.DeleteFunc(keys, func(k APIKey) bool { return !mintedByCaller(ctx, k) })
	}
	for i := range keys {
		keys[i].Permissions = core.AllKeyGrant()
	}
	if binder, ok := s.Binding.(KeyGrantBinder); ok {
		grants, err := binder.APIKeyGrantsOfTenant(ctx, tenantID)
		if err != nil {
			return nil, fmt.Errorf("read api key permissions: %w", err)
		}
		for i := range keys {
			if g, ok := grants[keys[i].ID]; ok {
				keys[i].Permissions = g
			}
		}
	}
	return keys, nil
}

// boundTenant resolves the workspace ListAPIKeys/RevokeAPIKey scope their key
// binding to. scoped=false means the store is off (Binding nil) — keys mint
// unbound, so there is no one workspace to scope to (List stays unfiltered,
// Revoke skips the ownership check); scoped=true with an empty tenantID means
// the caller has no resolvable tenant — scoped to nothing.
func (s *Service) boundTenant(ctx context.Context) (tenantID string, scoped bool) {
	if s.Binding == nil {
		return "", false
	}
	tenantID, _ = s.Tenant(ctx)
	return tenantID, true
}

// RevokeAPIKey deletes the credential; tokens already minted with it stop
// introspecting active, and the shared revocation marker (UnbindKey) makes every
// bex-api replica refuse them at once rather than after its introspection
// cache window (docs/ADR012-auth.md §8d). ownerID
// ("" => the key's own bound workspace, w4/194; see revokeScope) must be the
// key's OWN bound workspace — a caller who can manage keys in their own workspace may not
// revoke another workspace's (the same cross-workspace gate w6/m14 gave
// Apps/Databases/KeyValues, applied here since a key has no AuthorizeApp-style
// CRD to fetch through). With the store on it also drops the tenant binding +
// FGA tuple. Its minter revokes it whatever their role; anyone else's key, or
// one with no recorded creator, needs a workspace Admin (keyRelation, w9/m539).
// It takes the mint class, as minting and editing a key do: a connected app or
// another API key revokes none. A key still revokes itself, which is the CLI's
// logout with a key (w34-routine/258).
//
// SECURITY (codex round-16 #13): unbind BEFORE Hydra delete, and never discard
// UnbindKey errors. Binding + FGA are what still authorize an already-minted
// token; reporting success after a failed unbind leaves residual tenant
// authority while the caller believes revocation completed. Order is
// fail-closed: a Hydra delete failure after a successful unbind is retryable
// (idempotent Delete), while the reverse stranded authority.
func (s *Service) RevokeAPIKey(ctx context.Context, ownerID, id string) error {
	if !isCallerKey(ctx, id) {
		if err := s.AuthorizeMintClass(ctx); err != nil {
			return err
		}
	}
	ctx, err := s.revokeScope(ctx, ownerID, id)
	if err != nil {
		return err
	}
	relation, _, err := s.keyRelation(ctx, id)
	if err != nil {
		return err
	}
	if err := s.Authorize(ctx, relation); err != nil {
		return err
	}
	if s.APIKeys == nil {
		return core.ErrAPIKeysUnavailable
	}
	if tenantID, scoped := s.boundTenant(ctx); scoped {
		if err := s.requireKeyIn(ctx, tenantID, id); err != nil {
			return err
		}
	}
	if s.Binding != nil {
		if err := s.Binding.UnbindKey(ctx, id); err != nil {
			return fmt.Errorf("unbind API key from workspace: %w", err)
		}
	}
	if err := s.APIKeys.Delete(ctx, id); err != nil {
		return err
	}
	return nil
}

// keyRelation reads key id and names the relation a verb on it is decided
// with: relOwnKeys for the person who minted it, which every member role
// holds (w9/m514, I10), and core.RelCanManage (Admin) for anyone else's key,
// a key with no recorded creator and an unknown key (w9/m539, I14), so a
// Developer reaches no key but their own, as on Render. A key acting on
// itself (the CLI's logout with a key, cliauth) is decided as before, with
// core.RelCanManageKeys: a machine caller owns no key, and this change
// narrows only what a member reaches of someone else's. It only picks the
// relation: the verb's one Authorize decides it and writes the audit row, and
// requireKeyIn still holds the key to the workspace the request acts in. key
// is the registry's copy (secret omitted), zero when unknown.
func (s *Service) keyRelation(ctx context.Context, id string) (relation string, key APIKey, err error) {
	if s.APIKeys == nil {
		return core.RelCanManage, APIKey{}, nil
	}
	key, err = s.boundKey(ctx, id)
	switch {
	case errors.Is(err, core.ErrNotFound):
		return core.RelCanManage, APIKey{}, nil
	case err != nil:
		return "", APIKey{}, err
	case mintedByCaller(ctx, key):
		return relOwnKeys, key, nil
	case isCallerKey(ctx, id):
		return core.RelCanManageKeys, key, nil
	}
	return core.RelCanManage, key, nil
}

// isCallerKey reports whether the caller is API key id itself.
func isCallerKey(ctx context.Context, id string) bool {
	caller, ok := core.IdentityFrom(ctx)
	return ok && caller.IsAPIKey() && caller.KeyClientID() == id
}

// mintedByCaller reports whether the caller is the person who minted key. A
// key with no recorded creator is no one's own, and nothing is a machine
// caller's own: a key's subject is its client id, and a key minted by a key
// (possible only before codex round-7 F3) is never a person's.
func mintedByCaller(ctx context.Context, key APIKey) bool {
	caller, ok := core.IdentityFrom(ctx)
	return ok && !caller.IsAPIKey() && key.CreatedBy != "" && key.CreatedBy == caller.Subject
}

// errKeyNotFound is the answer to a key id that names no API key.
var errKeyNotFound = core.NotFound("API key")

// requireKeyIn refuses a key that is not bound to tenantID, the workspace a
// request acts in.
func (s *Service) requireKeyIn(ctx context.Context, tenantID, id string) error {
	if tenantID == "" {
		return core.ErrForbidden
	}
	owner, bound := s.Binding.TenantForKey(ctx, id)
	if !bound {
		// An unbound/unknown key belongs to no workspace (w1/m53): the old
		// fall-through let a can_manage_keys caller in ANY workspace delete an
		// orphaned key. It isn't in the caller's workspace, so report not-found.
		return errKeyNotFound
	}
	if owner != tenantID {
		// The key lives in another workspace than the one this request
		// acts in: not found in it (w5/086).
		return core.NotInNamedWorkspace("API key")
	}
	return nil
}

// authorizeUpdateAPIKeyPermissions is UpdateAPIKeyPermissions' head for the
// REST adapter, which must judge the body's permissions presence before
// calling the verb: it runs the verb's own checks in its own order (mint
// class, workspace scope, key relation) so an unauthorized caller reads the
// authz refusal, never a 400 naming the missing field. The deferred audit
// keeps an allowed head silent — the verb's Authorize records the one row —
// while a denial is written at once under the verb's own name.
func (s *Service) authorizeUpdateAPIKeyPermissions(ctx context.Context, ownerID, id string) (context.Context, error) {
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return ctx, err
	}
	ctx, err := s.revokeScope(ctx, ownerID, id)
	if err != nil {
		return ctx, err
	}
	relation, _, err := s.keyRelation(ctx, id)
	if err != nil {
		return ctx, err
	}
	if err := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "apikeys.UpdateAPIKeyPermissions", relation); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// UpdateAPIKeyPermissions changes a key's grant (w9/m496): Render's gear icon,
// "Change your key's permissions, then click Save changes"
// (render.com/docs/api-keys). It is a human verb, like minting (I8: a key
// never widens its own grant or another's), scoped as RevokeAPIKey is to the
// key's own workspace, and open only to the key's creator, whatever their
// role (w9/m514), as Render's gear is on its creator's own Account Settings
// (w9/m539): another member's key is refused 403 by keyRelation's Authorize
// below an Admin and with KeyEditorForbiddenCode for an Admin, who revokes it
// instead. The grant is validated against the creator's current role,
// uncached. The dispatch gate reads the grant uncached, so the change applies
// on the key's next request.
func (s *Service) UpdateAPIKeyPermissions(ctx context.Context, ownerID, id string, permissions core.KeyGrant) (key APIKey, err error) {
	defer func() { key, err = s.namedKey(ctx, key, err) }()
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return APIKey{}, err
	}
	ctx, err = s.revokeScope(ctx, ownerID, id)
	if err != nil {
		return APIKey{}, err
	}
	relation, key, err := s.keyRelation(ctx, id)
	if err != nil {
		return APIKey{}, err
	}
	if err := s.Authorize(ctx, relation); err != nil {
		return APIKey{}, err
	}
	if s.APIKeys == nil {
		return APIKey{}, core.ErrAPIKeysUnavailable
	}
	tenantID, scoped := s.boundTenant(ctx)
	grants, scopable := s.Binding.(KeyGrantBinder)
	if !scoped || !scopable {
		return APIKey{}, errCannotScope
	}
	// The key is found before the grant is judged: a missing one is 404
	// whatever else is wrong (w34-routine/233).
	if err := s.requireKeyIn(ctx, tenantID, id); err != nil {
		return APIKey{}, err
	}
	if key.ID == "" {
		return APIKey{}, errKeyNotFound // bound, but gone from the registry
	}
	grant, err := core.ValidateKeyGrant(permissions)
	if err != nil {
		return APIKey{}, err
	}
	if key.CreatedBy == "" && !grant.All {
		return APIKey{}, fmt.Errorf("%w: permissions: this key records no creator, so its permissions cannot be chosen; create a new key", core.ErrBadRequest)
	}
	if !mintedByCaller(ctx, key) {
		return APIKey{}, core.NewForbiddenError(KeyEditorForbiddenCode,
			"only the key's creator may change its permissions; a workspace Admin may revoke it", nil)
	}
	if err := s.RequireGrantableKeyGrant(ctx, key.CreatedBy, tenantID, grant); err != nil {
		return APIKey{}, err
	}
	if err := grants.SetKeyGrant(ctx, id, grant); err != nil {
		return APIKey{}, fmt.Errorf("record api key permissions: %w", err)
	}
	key.Permissions = grant
	return key, nil
}

// KeyEditorForbiddenCode refuses a grant edit by anyone but the key's
// creator, a workspace Admin included (w9/m539).
const KeyEditorForbiddenCode = "api_key_permissions_editor_forbidden"

// boundKey reads one key back from the registry (secret omitted).
func (s *Service) boundKey(ctx context.Context, id string) (APIKey, error) {
	if !validHydraClientID(id) {
		return APIKey{}, errKeyNotFound
	}
	return s.APIKeys.Get(ctx, id)
}

// PermissionArea is one area of the permission picker: Render's catalog
// (core.KeyPermissionCatalog) with, per level, whether the caller's current
// role lets them grant it. The dashboard builds its picker from it and holds
// no copy of the catalog.
type PermissionArea struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Bex         bool             `json:"bex"`
	Permissions []PermissionInfo `json:"permissions"`
}

// PermissionInfo is one permission of an area.
type PermissionInfo struct {
	ID     string                `json:"id"`
	Name   string                `json:"name"`
	Levels []PermissionLevelInfo `json:"levels"`
}

// PermissionLevelInfo is one level a permission offers.
type PermissionLevelInfo struct {
	Level   core.KeyLevel        `json:"level"`
	Name    string               `json:"name"`
	Actions []core.KeyActionInfo `json:"actions"`
	// Grantable is whether the caller's current role allows it;
	// RequiredRole is the lowest member role that does.
	Grantable    bool   `json:"grantable"`
	RequiredRole string `json:"requiredRole"`
}

// PermissionCatalog is the picker's catalog for ownerID ("" => the caller's
// default workspace), each level marked with whether the caller may grant it.
func (s *Service) PermissionCatalog(ctx context.Context, ownerID string) ([]PermissionArea, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, relOwnKeys); err != nil {
		return nil, err
	}
	tenantID, _ := s.Tenant(ctx)
	caps := s.KeyGrantCap(core.SubjectFrom(ctx), tenantID)
	out := make([]PermissionArea, 0, len(core.KeyPermissionCatalog))
	for _, area := range core.KeyPermissionCatalog {
		av := PermissionArea{ID: area.ID, Name: area.Name, Bex: area.Bex, Permissions: make([]PermissionInfo, 0, len(area.Permissions))}
		for _, p := range area.Permissions {
			pv := PermissionInfo{ID: p.ID, Name: p.Name, Levels: make([]PermissionLevelInfo, 0, len(p.Levels))}
			for _, l := range p.Levels {
				grantable, err := caps.Grantable(ctx, l)
				if err != nil {
					return nil, err
				}
				lv := PermissionLevelInfo{Level: l.Level, Name: core.KeyLevelName(l.Level), Grantable: grantable,
					RequiredRole: core.KeyLevelRequiredRole(l), Actions: make([]core.KeyActionInfo, 0, len(l.Actions))}
				for _, a := range l.Actions {
					lv.Actions = append(lv.Actions, core.KeyActionNamed(a))
				}
				pv.Levels = append(pv.Levels, lv)
			}
			av.Permissions = append(av.Permissions, pv)
		}
		out = append(out, av)
	}
	return out, nil
}

// revokeScope picks the workspace RevokeAPIKey authorizes in (w4/194) through
// core.Base.ScopeByID (ADR072's by-id matrix): a named workspace (ownerId or
// the request's own) decides; otherwise a bound key resolves its OWN workspace
// — not the caller's default — so a multi-workspace member revokes a key
// without naming where it lives. It only routes: RevokeAPIKey's one Authorize
// then answers a caller outside that workspace, or one who may not manage keys
// there, with 403, audited once (w5/m115). A Hydra client id is a random UUID,
// as unguessable as a typed bex id, so the 403 confirms nothing a caller could
// probe for; an unbound or unknown key stays a 404.
func (s *Service) revokeScope(ctx context.Context, ownerID, id string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.Binding != nil {
		owner = func(ctx context.Context) ([]string, error) {
			if workspace, ok := s.Binding.TenantForKey(ctx, id); ok {
				return []string{workspace}, nil
			}
			return nil, nil
		}
	}
	return s.ScopeByID(ctx, ownerID, owner)
}

// hydraAPIKeys implements APIKeyStore over Hydra's admin API, and
// twofactor.KeyCreators: cmd/api wires the gate through a runtime assertion on
// the store, so dropping or hiding KeyCreator must not compile quietly.
type hydraAPIKeys struct {
	adminURL string
	client   *http.Client
}

var _ twofactor.KeyCreators = (*hydraAPIKeys)(nil)

// NewHydraAPIKeys returns the production APIKeyStore talking to Hydra's
// cluster-internal admin API.
func NewHydraAPIKeys(adminURL string) APIKeyStore {
	return &hydraAPIKeys{
		adminURL: strings.TrimSuffix(adminURL, "/"),
		client:   &http.Client{Timeout: 10 * time.Second, Transport: core.OryTransport},
	}
}

// hydraClient is the subset of Hydra's OAuth2 client object bex reads/writes.
type hydraClient struct {
	ClientID     string   `json:"client_id,omitempty"`
	ClientName   string   `json:"client_name,omitempty"`
	ClientSecret string   `json:"client_secret,omitempty"`
	GrantTypes   []string `json:"grant_types,omitempty"`
	AuthMethod   string   `json:"token_endpoint_auth_method,omitempty"`
	// Scope is the space-separated allowlist Hydra accepts on token exchange.
	//
	// Minted keys carry NONE (w4/112). w4/m105 set it to core.AdvertisedScopes
	// so a discovery-driven caller requesting bex.read was not refused — but a
	// machine key is CapabilityExempt, so that grant was inert: the exchange
	// answered {"scope":"bex.read"} and the very same token then performed a
	// persisted write (verified live, a service's maxShutdownDelaySeconds moved
	// 137 → 61). A credential must never claim a restriction the platform does
	// not enforce, and a machine key cannot enforce one: its authority IS the
	// workspace binding, by the design recorded in core.Identity.CanonicalScopes
	// and ADR012 — capability scopes are a HUMAN-delegation concept.
	//
	// m105's own definition of done offered both branches ("requesting the
	// advertised scopes succeeds, OR discovery stops advertising them to this
	// client class"); it took the first before anyone knew the grant was inert.
	// This is the second. A caller that asks is now refused by Hydra naming the
	// scope, instead of being told it holds a read-only credential and handed
	// full workspace authority.
	Scope     string         `json:"scope,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	CreatedAt time.Time      `json:"created_at,omitzero"`
}

// Hydra client `metadata` keys bex owns. apiKeyMarker stamps the Hydra clients
// bex minted: "API key" means exactly this subset — List hides and Delete/Touch
// refuse everything else, so platform clients (bex-bootstrap, OIDC apps) can't be
// listed away, revoked, or stamped here. createdByKey/lastUsedKey are the w4/m13
// hygiene fields.
const (
	apiKeyMarker     = "bex.co/api-key"
	createdByKey     = "bex.co/created-by"
	lastUsedKey      = "bex.co/last-used"
	createdSignInKey = "bex.co/created-sign-in"
)

func isAPIKey(c hydraClient) bool {
	v, ok := c.Metadata[apiKeyMarker].(bool)
	return ok && v
}

func apiKeyFromHydra(c hydraClient) APIKey {
	k := APIKey{ID: c.ClientID, Name: c.ClientName, Secret: c.ClientSecret}
	if !c.CreatedAt.IsZero() {
		k.CreatedAt = c.CreatedAt.UTC().Format(time.RFC3339)
	}
	if v, ok := c.Metadata[createdByKey].(string); ok {
		k.CreatedBy = v
	}
	if v, ok := c.Metadata[lastUsedKey].(string); ok {
		k.LastUsedAt = v
	}
	if v, ok := c.Metadata[createdSignInKey].(string); ok {
		k.CreatedSignIn = core.ParseSignIn(v)
	}
	return k
}

func (h *hydraAPIKeys) Create(ctx context.Context, name, createdBy string, signIn core.SignIn) (APIKey, error) {
	meta := map[string]any{apiKeyMarker: true}
	if createdBy != "" {
		meta[createdByKey] = createdBy
	}
	if signIn != core.SignInUnrecorded {
		meta[createdSignInKey] = string(signIn)
	}
	body, _ := json.Marshal(hydraClient{
		ClientName: name,
		GrantTypes: []string{"client_credentials"},
		AuthMethod: "client_secret_post",
		// No Scope allowlist — see the field's comment (w4/112).
		Metadata: meta,
	})
	var out hydraClient
	if err := h.do(ctx, http.MethodPost, "/admin/clients", body, http.StatusCreated, &out); err != nil {
		return APIKey{}, err
	}
	return apiKeyFromHydra(out), nil
}

// hydraClientPageSize is the largest page Hydra v26.2.0 serves. Its parameter
// is page_size; without it a page holds 100 clients.
const hydraClientPageSize = 500

// hydraClientMaxPages bounds the pagination loop (500k clients). Hydra encrypts
// each cursor afresh, so a loop on its side need not repeat one, and the bound
// is what stops it.
const hydraClientMaxPages = 1000

// errIncompleteKeyList refuses a listing that did not reach its last page.
var errIncompleteKeyList = errors.New("the API key list could not be read to its end")

// List enumerates every Hydra OAuth2 client, following Hydra's cursor (the
// Link header, rel="next") page by page to the last one. A listing that stops
// earlier is an error, never a short list: callers count, show and revoke keys
// by it. A server that returns no Link header has one page.
func (h *hydraAPIKeys) List(ctx context.Context) ([]APIKey, error) {
	// Empty-but-non-nil: the unbound-store branch of Service.ListAPIKeys hands
	// this slice straight to its callers, and MCP's list_api_keys nests it under
	// a declared `apiKeys` array where core.WriteJSON's nil-slice guard cannot
	// reach it (w4/m116/t006).
	keys := []APIKey{}
	next := fmt.Sprintf("/admin/clients?page_size=%d", hydraClientPageSize)
	seen := map[string]bool{}
	for range hydraClientMaxPages {
		seen[next] = true
		var clients []hydraClient
		link, err := h.doList(ctx, next, &clients)
		if err != nil {
			return nil, err
		}
		for _, c := range clients {
			if !isAPIKey(c) {
				continue // platform clients (bootstrap, OIDC apps) are not API keys
			}
			c.ClientSecret = "" // never surface secrets from list (Hydra omits them anyway)
			keys = append(keys, apiKeyFromHydra(c))
		}
		// The Link header is the only termination signal: a short page may
		// still carry a cursor.
		if link == "" {
			return keys, nil
		}
		if seen[link] {
			return nil, fmt.Errorf("%w: Hydra repeated a page cursor", errIncompleteKeyList)
		}
		next = link
	}
	return nil, fmt.Errorf("%w: more than %d pages", errIncompleteKeyList, hydraClientMaxPages)
}

// doList runs one Hydra admin GET and returns the decoded body plus the
// rel="next" cursor from the Link header ("" when absent). Only the
// path?query of the advertised URL is kept, so the loop stays pinned to this
// admin endpoint even if Hydra advertises absolute URLs.
func (h *hydraAPIKeys) doList(ctx context.Context, path string, out any) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.adminURL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return "", err
	}
	defer core.DrainClose(resp)
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return "", core.ErrNotFound
		}
		return "", &core.HTTPStatusError{Code: resp.StatusCode,
			Summary: "GET " + h.adminURL + path + " returned " + resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return "", err
	}
	return nextLink(resp.Header.Values("Link"))
}

// nextLink extracts the rel="next" target from RFC 8288 Link header values,
// reduced to its path?query form; "" when there is none. A next link that
// cannot be followed is an error, not the end of the list.
func nextLink(values []string) (string, error) {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			fields := strings.Split(part, ";")
			if len(fields) < 2 {
				continue
			}
			target := strings.TrimSpace(fields[0])
			if !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				continue
			}
			for _, param := range fields[1:] {
				if strings.Contains(strings.TrimSpace(param), `rel="next"`) {
					u, err := url.Parse(strings.Trim(target, "<>"))
					if err != nil || u.Path == "" {
						return "", fmt.Errorf("%w: Hydra sent an unusable next link", errIncompleteKeyList)
					}
					return u.Path + "?" + u.RawQuery, nil
				}
			}
		}
	}
	return "", nil
}

// validHydraClientID rejects empty and dot path segments ("", ".", "..") that
// url.PathEscape leaves unescaped and would otherwise address Hydra's
// collection (/admin/clients) or parent (/admin) endpoints instead of a single
// client resource.
func validHydraClientID(id string) bool {
	return id != "" && id != "." && id != ".."
}

// hydraClientPath builds the Hydra admin path for one client id. The id is
// caller-supplied (path value / GraphQL input / MCP tool arg), so it MUST be
// path-escaped: a raw "/admin/clients/"+id concatenation lets '/', '?', and
// '#' in the id change WHICH admin resource is addressed rather than encode a
// literal segment (codex-security 2026-08 F9 — the same construction in
// oryAuth.platformClientFresh already escapes, so this makes the two agree).
func hydraClientPath(id string) string { return "/admin/clients/" + url.PathEscape(id) }

// getAPIKey fetches one Hydra client and gates on the bex API-key marker — the
// shared preamble of every verb that reads or acts on an existing key. A
// non-API-key client (platform/OIDC) is errKeyNotFound, indistinguishable
// from an absent one, so no verb can list away, revoke, stamp, or resolve a
// client bex didn't mint.
func (h *hydraAPIKeys) getAPIKey(ctx context.Context, id string) (hydraClient, error) {
	if !validHydraClientID(id) {
		return hydraClient{}, errKeyNotFound
	}
	var c hydraClient
	if err := h.do(ctx, http.MethodGet, hydraClientPath(id), nil, http.StatusOK, &c); err != nil {
		return hydraClient{}, err
	}
	if !isAPIKey(c) {
		return hydraClient{}, errKeyNotFound
	}
	return c, nil
}

func (h *hydraAPIKeys) Delete(ctx context.Context, id string) error {
	if !validHydraClientID(id) {
		return errKeyNotFound
	}
	// Only bex-minted keys are revocable here — deleting a platform client (e.g.
	// bex-bootstrap) through this endpoint would brick its owner.
	if _, err := h.getAPIKey(ctx, id); err != nil {
		return err
	}
	return h.do(ctx, http.MethodDelete, hydraClientPath(id), nil, http.StatusNoContent, nil)
}

// Touch stamps the key's last-used metadata. It first reads the client to confirm
// it is a bex API key (an unknown/revoked client or a platform/OIDC client is a
// silent no-op — the auth gate calls this for every introspected token, not only
// bex keys). The write is a JSON Patch (RFC 6902) `add`, which replaces the value
// when the pointer already exists; the key holds a slash, escaped per JSON Pointer
// (RFC 6901: "/" => "~1"). Best-effort by contract — the caller throttles + runs
// it off the request path, so a failed stamp only means a slightly stale last-used.
func (h *hydraAPIKeys) Touch(ctx context.Context, id string, at time.Time) error {
	if _, err := h.getAPIKey(ctx, id); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return nil // unknown/revoked or platform/OIDC client — nothing to stamp
		}
		return err
	}
	patch, _ := json.Marshal([]map[string]any{{
		"op":    "add",
		"path":  "/metadata/" + jsonPointerEscape(lastUsedKey),
		"value": at.UTC().Format(time.RFC3339),
	}})
	return h.do(ctx, http.MethodPatch, hydraClientPath(id), patch, http.StatusOK, nil)
}

// Get reads one bex API key (secret omitted) with one admin GET; a client
// that is not a bex key is ErrNotFound.
func (h *hydraAPIKeys) Get(ctx context.Context, id string) (APIKey, error) {
	c, err := h.getAPIKey(ctx, id)
	if err != nil {
		return APIKey{}, err
	}
	c.ClientSecret = ""
	return apiKeyFromHydra(c), nil
}

// KeyOwner reads back the client's created-by stamp. Any failure (unknown
// client, not a bex API key, no stamp, Hydra unreachable) is ok=false — the
// honest-omit contract workspaces.KeyOwnerReader documents; the caller then
// degrades to its earliest-admin-email fallback rather than failing the request.
func (h *hydraAPIKeys) KeyOwner(ctx context.Context, id string) (string, bool) {
	c, err := h.getAPIKey(ctx, id)
	if err != nil {
		return "", false
	}
	k := apiKeyFromHydra(c)
	return k.CreatedBy, k.CreatedBy != ""
}

// KeyCreator is KeyOwner for the workspace login-requirements gate
// (docs/ADR012-auth.md §9a, §9b), which must tell three cases apart that
// KeyOwner flattens into ok=false: a client that is not a bex API key (a
// platform client: isKey=false, exempt), a bex key with no created-by stamp
// (minted before it existed: isKey with an empty creator, refused where 2FA is
// required) and Hydra being unable to answer (an error, which the gate fails
// closed on). signIn is the key's sign-in stamp, unrecorded on a key minted
// before it existed. One uncached admin GET, cached by the gate.
func (h *hydraAPIKeys) KeyCreator(ctx context.Context, id string) (creator string, signIn core.SignIn, isKey bool, err error) {
	c, err := h.getAPIKey(ctx, id)
	if errors.Is(err, core.ErrNotFound) {
		return "", core.SignInUnrecorded, false, nil
	}
	if err != nil {
		return "", core.SignInUnrecorded, false, err
	}
	k := apiKeyFromHydra(c)
	return k.CreatedBy, k.CreatedSignIn, true, nil
}

// jsonPointerEscape escapes a metadata key for use as a JSON Pointer path segment
// (RFC 6901): "~" => "~0" first, then "/" => "~1".
func jsonPointerEscape(s string) string {
	s = strings.ReplaceAll(s, "~", "~0")
	return strings.ReplaceAll(s, "/", "~1")
}

// do runs one Hydra admin call (shared core.DoJSON mechanics), mapping 404 to
// errKeyNotFound.
func (h *hydraAPIKeys) do(ctx context.Context, method, path string, body []byte, want int, out any) error {
	err := core.DoJSON(ctx, h.client, method, h.adminURL+path, "", body, want, out)
	var se *core.HTTPStatusError
	if errors.As(err, &se) && se.Code == http.StatusNotFound {
		return errKeyNotFound
	}
	return err
}
