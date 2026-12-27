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

// Package registrycreds is the registry-credentials feature (w2/m14): a
// workspace's stored credentials for a private external image registry
// (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.), so an
// existing-image service can pull from a non-public, non-Zot source —
// closing bex's only-public-or-internal-Zot image-source limitation
// (docs/ADR018/deployment-sources-iac.md, "Registry credentials").
//
// A credential's metadata (host, username, expiry, workspace) lives in the
// control-plane Postgres store (internal/store); the actual secret value
// lives in OpenBao (docs/ADR013-secrets.md — the same split the env-vars/
// secret-files feature uses for exactly this class of tenant credential).
// That split makes "the secret is never returned by a read/list query" a
// structural property, not an adapter's policy choice: the secret simply
// isn't a column any read query ever touches. The Service gates + guards;
// both stores are injected seams. One implementation, three surfaces
// (REST/GraphQL/MCP).
package registrycreds

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// CredentialStore is the Service's seam to the control-plane store — the
// metadata rows. *store.PGStore satisfies it; a fake backs the tests. nil =>
// the control-plane store is off (BEX_CP_DB_URI unset).
type CredentialStore interface {
	CreateRegistryCredential(ctx context.Context, c store.RegistryCredential) (store.RegistryCredential, error)
	CountRegistryCredentials(ctx context.Context, workspaceID string) (int, error)
	ListRegistryCredentials(ctx context.Context, workspaceID string) ([]store.RegistryCredential, error)
	GetRegistryCredential(ctx context.Context, workspaceID, id string) (store.RegistryCredential, error)
	GetRegistryCredentialByID(ctx context.Context, id string) (store.RegistryCredential, error)
	GetRegistryCredentialsByIDs(ctx context.Context, workspaceID string, ids []string) ([]store.RegistryCredential, error)
	UpdateRegistryCredential(ctx context.Context, workspaceID, id string, patch store.RegistryCredentialPatch, write func(context.Context) error) (store.RegistryCredential, error)
	TouchRegistryCredential(ctx context.Context, workspaceID, id string) error
	DeleteRegistryCredential(ctx context.Context, workspaceID, id string) error
}

// Service manages a workspace's registry credentials over the injected
// control-plane store (metadata) and OpenBao-backed secret store (the actual
// password/token). Both seams must be present; either nil => 503.
type Service struct {
	*core.Base
	Store          CredentialStore
	Secret         core.SecretKV
	MaxCredentials int
	// ImageCheck reads an image before a service is created from it
	// (IsDeployableImage, w1/m673); nil checks linux/amd64 through the dial
	// guard.
	ImageCheck *registryread.Checker
	// Emails resolves who created each credential (GraphQL's createdByEmail,
	// w1/m756); nil leaves it null.
	Emails core.EmailLookup
	// RebindService moves one App's saved binding through the source setter.
	RebindService func(ctx context.Context, serviceID, oldID, newID string) error
	// updates orders this process's updates of one credential.
	updates core.Turns
}

const (
	maxCredentialFieldBytes  = 253
	maxCredentialSecretBytes = 64 * 1024
)

// CredentialView is the neutral shape every adapter renders. Secret is never
// populated by List/Get — a credential's secret value is write-only from the
// API's perspective past creation (t001's acceptance bar).
type CredentialView struct {
	ID   string
	Name string
	// Host is the one host the credential serves, "" when it serves every host
	// of its Registry (registryScope).
	Host string
	// Registry is Render's enum (w4/420, w4/m670), "" for a self-hosted
	// registry Render has no value for.
	Registry string
	// OwnerID is the workspace this credential belongs to — Render's
	// `ownerId` scoping field, mirroring AppView/KeyValueView's OwnerID.
	OwnerID   string
	Username  string
	ExpiresAt string // RFC3339, or "" when the credential never expires
	// Status is computed from ExpiresAt vs. the current time (w2/m14/t007):
	// "active" (no expiry, or not yet near it), "expiring_soon" (within the
	// next hour — ECR-style short-lived tokens are the motivating case), or
	// "expired". Never hidden — a stale credential must be visible, not
	// silently let pulls start failing.
	Status    string
	CreatedBy string
	// CreatedByEmail is Render's createdByEmail (w1/m756): CreatedBy's email,
	// filled for a GraphQL read that asks for it (withCreatorEmails), "" for
	// no person.
	CreatedByEmail string
	CreatedAt      string
	UpdatedAt      string
}

// expiringSoonWindow is how far ahead of expiry a credential is flagged
// "expiring_soon" — ECR's 12h token rotation is the motivating case Render's
// own docs call out; a caller checking this field should have time to act.
const expiringSoonWindow = time.Hour

func (s *Service) configured() bool { return s.Store != nil && s.Secret != nil }

// workspaceID is the store key for the caller's credentials: the caller's
// tenant when resolvable, else the single-workspace default (mirrors
// github.Service.workspaceID).
// secretPath is a credential's location in OpenBao, workspace-scoped within
// bex's own logical-path space (docs/ADR013-secrets.md §4 layout, minus the
// mount/tenant prefix the store prepends) — defense in depth alongside the
// Postgres row's own workspace_id scoping.
func secretPath(workspaceID, id string) string {
	return "registry-credentials/" + workspaceID + "/" + id
}

func toView(c store.RegistryCredential, now time.Time) CredentialView {
	v := CredentialView{
		ID:        c.ID,
		Name:      c.Name,
		Host:      c.Host,
		Registry:  scopeOf(c).registry,
		OwnerID:   c.WorkspaceID,
		Username:  c.Username,
		CreatedBy: c.CreatedBy,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
		Status:    "active",
	}
	if c.ExpiresAt != nil {
		v.ExpiresAt = c.ExpiresAt.UTC().Format(time.RFC3339)
		switch {
		case !now.Before(*c.ExpiresAt):
			v.Status = "expired"
		case c.ExpiresAt.Sub(now) <= expiringSoonWindow:
			v.Status = "expiring_soon"
		}
	}
	return v
}

// List returns the workspace's stored credentials (secrets omitted; Render's
// GET /registrycredentials shape). ownerID optionally names a specific
// workspace to list (Render's `ownerId` filter) — empty means the caller's
// own resolved default workspace, mirroring apps.Service.List/
// keyvalue.Service.CreateKeyValue's core.WithWorkspace override. Member read.
func (s *Service) List(ctx context.Context, ownerID string) ([]CredentialView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, core.ErrRegistryCredentialsUnavailable
	}
	rows, err := s.Store.ListRegistryCredentials(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, err
	}
	now := s.Now()
	out := make([]CredentialView, 0, len(rows))
	for _, c := range rows {
		out = append(out, toView(c, now))
	}
	return out, nil
}

// scopeCredential resolves the workspace a by-id credential verb acts in: the
// one the adapter named from `ownerId`, else the credential's own (w4/m172), so
// a credential in a non-default workspace is reachable by id alone. A caller
// outside it gets the verb's own 403 (ADR072's by-id matrix).
func (s *Service) scopeCredential(ctx context.Context, id string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.Store != nil {
		owner = func(ctx context.Context) ([]string, error) {
			c, err := s.Store.GetRegistryCredentialByID(ctx, id)
			return store.OwnerWorkspaces(c.WorkspaceID, err)
		}
	}
	return s.ScopeByID(ctx, "", owner)
}

// Get returns one credential (secret omitted). Member read. The workspace comes
// from the context, which every adapter binds from its own optional `ownerId`
// selector (GraphQL arg, REST query param, MCP middleware) before calling —
// omitted means the credential's own workspace (scopeCredential, w4/m172). Binding it is what makes
// a credential created with `ownerId: B` reachable in B rather than listable but
// unreadable, unupdatable and undeletable (w4/128).
func (s *Service) Get(ctx context.Context, id string) (CredentialView, error) {
	ctx, err := s.scopeCredential(ctx, id)
	if err != nil {
		return CredentialView{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return CredentialView{}, err
	}
	if s.Store == nil {
		return CredentialView{}, core.ErrRegistryCredentialsUnavailable
	}
	c, err := s.Store.GetRegistryCredential(ctx, s.WorkspaceOrDefault(ctx), id)
	if err != nil {
		return CredentialView{}, mapStoreErr(err)
	}
	return toView(c, s.Now()), nil
}

// CreateRequest is Create's input. Render's Registry enum or bex's Host
// (createScope), Username, and Secret are required; Name is a human display
// label (Render's registryCredential.name) and defaults to the host, or to the
// registry's label without one, when blank. Every surface takes Secret as
// authToken, the name a refusal gives it.
// OwnerID is the workspace to create in — Render's `ownerId` (mirrors
// keyvalue.CreateKeyValueRequest.OwnerID); empty means the caller's own
// resolved default workspace. ExpiresAtRaw carries an unparsed wire RFC3339
// timestamp so adapters defer parsing until after authorization; direct Go
// callers may pass ExpiresAt directly.
type CreateRequest struct {
	OwnerID      string
	Name         string
	Registry     string
	Host         string
	Username     string
	Secret       string
	ExpiresAt    *time.Time
	ExpiresAtRaw string
	// registrySent is GraphQL's: the call named a registry, so a blank one is
	// refused once the caller is authorized, as MCP's enum refuses it,
	// rather than read from host (w7/m1092).
	registrySent bool
}

// Create stores a new credential: the metadata row in Postgres, the secret in
// OpenBao. Admin-only (RelCanManage) — a registry credential is workspace
// infrastructure, the same bar github.Service's Connect holds. A missing
// required field is rejected before either store is touched, so a bad request
// never partially writes.
func (s *Service) Create(ctx context.Context, req CreateRequest) (CredentialView, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return CredentialView{}, err
	}
	if !s.configured() {
		return CredentialView{}, core.ErrRegistryCredentialsUnavailable
	}
	if req.registrySent && strings.TrimSpace(req.Registry) == "" {
		return CredentialView{}, checkRenderRegistry("registry", "")
	}
	req, err := normalizeCreateCredential(req)
	if err != nil {
		return CredentialView{}, err
	}
	createdBy := ""
	if id, ok := core.IdentityFrom(ctx); ok {
		createdBy = id.Subject
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	if s.MaxCredentials > 0 {
		count, err := s.Store.CountRegistryCredentials(ctx, workspaceID)
		if err != nil {
			return CredentialView{}, err
		}
		if count >= s.MaxCredentials {
			return CredentialView{}, core.NewConflictError(
				"REGISTRY_CREDENTIAL_LIMIT",
				fmt.Sprintf("workspace already owns %d registry credentials (limit %d); delete unused credentials or raise the limit", count, s.MaxCredentials),
				map[string]any{"count": count, "limit": s.MaxCredentials},
			)
		}
	}
	c, err := s.Store.CreateRegistryCredential(ctx, store.RegistryCredential{
		WorkspaceID: workspaceID, Name: req.Name, Registry: req.Registry, Host: req.Host, Username: req.Username,
		ExpiresAt: req.ExpiresAt, CreatedBy: createdBy,
	})
	if err != nil {
		return CredentialView{}, err
	}
	if err := s.Secret.Put(ctx, secretPath(workspaceID, c.ID), map[string]string{"password": req.Secret}); err != nil {
		// No orphaned metadata: the row exists but its secret failed to write —
		// delete it rather than leave a credential that can never materialize a
		// pull secret (mirrors apikeys.CreateAPIKey's bind-failure rollback).
		_ = s.Store.DeleteRegistryCredential(ctx, workspaceID, c.ID)
		return CredentialView{}, fmt.Errorf("store registry credential secret: %w", err)
	}
	return toView(c, s.Now()), nil
}

// parseExpiresAt parses an RFC3339 timestamp, "" => nil (no expiry). The nil
// is why this wraps core.ParseTime rather than being replaced by it: here
// "absent" has to stay distinguishable from the zero time, because a nil means
// "never expires" while a zero time would mean "expired at the epoch".
func parseExpiresAt(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := core.ParseTime("expiresAt", s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func normalizeCreateCredential(req CreateRequest) (CreateRequest, error) {
	scope, err := createScope(req.Registry, req.Host)
	if err != nil {
		return CreateRequest{}, err
	}
	req.Registry, req.Host = scope.registry, scope.host
	if req.ExpiresAtRaw != "" {
		expiresAt, err := parseExpiresAt(req.ExpiresAtRaw)
		if err != nil {
			return CreateRequest{}, err
		}
		req.ExpiresAt = expiresAt
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Name = strings.TrimSpace(req.Name)
	if scope == (registryScope{}) || req.Username == "" || req.Secret == "" {
		return CreateRequest{}, fmt.Errorf("%w: registry or host, username, and authToken are required", core.ErrBadRequest)
	}
	if req.Name == "" {
		req.Name = scope.name()
	} else if req.Name, err = core.CheckLabel("name", req.Name); err != nil { // a supplied name only; the fallback is not capped (w4/483)
		return CreateRequest{}, err
	}
	if err := validateCredentialFields(req.Host, req.Username, req.Secret); err != nil {
		return CreateRequest{}, err
	}
	return req, nil
}

// UpdateRequest is Update's input. Name/Username/ExpiresAt follow the
// SetCronJob convention (nil pointer = leave unchanged); Secret nil means
// "don't rotate" — a non-nil, non-empty Secret writes a new OpenBao value.
// Registry, when non-nil, must name the stored credential's registry (neither
// it nor the host ever changes). ExpiresAtRaw carries an unparsed wire
// three-state expiry (nil = unchanged, "" = clear, RFC3339 = set) so adapters
// defer parsing until after authorization and credential lookup; direct Go
// callers may still pass ExpiresAtSet + ExpiresAt.
type UpdateRequest struct {
	Registry     *string
	Name         *string
	Username     *string
	Secret       *string
	ExpiresAtSet bool
	ExpiresAt    *time.Time
	ExpiresAtRaw *string
}

// Update changes a credential's name/username/expiry and/or rotates its
// secret. Admin-only, matching Create. Workspace-scoped like Get — see its
// note on the adapter-bound `ownerId`.
func (s *Service) Update(ctx context.Context, id string, req UpdateRequest) (CredentialView, error) {
	ctx, err := s.scopeCredential(ctx, id)
	if err != nil {
		return CredentialView{}, err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return CredentialView{}, err
	}
	if !s.configured() {
		return CredentialView{}, core.ErrRegistryCredentialsUnavailable
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	existing, err := s.Store.GetRegistryCredential(ctx, workspaceID, id)
	if err != nil {
		return CredentialView{}, mapStoreErr(err)
	}
	if req.Registry != nil {
		if err := checkRenderRegistry("registry", *req.Registry); err != nil {
			return CredentialView{}, err
		}
		if scope := scopeOf(existing); scope.registry != *req.Registry {
			return CredentialView{}, fmt.Errorf("%w: registry %s does not match this credential, which is for %s; create a new credential for another registry", core.ErrBadRequest, *req.Registry, scope.name())
		}
	}
	// Only what the request names is written: another call may have changed the
	// rest since existing was read.
	patch := store.RegistryCredentialPatch{SetExpiresAt: req.ExpiresAtSet, ExpiresAt: req.ExpiresAt}
	if req.ExpiresAtRaw != nil {
		parsed, err := parseExpiresAt(*req.ExpiresAtRaw)
		if err != nil {
			return CredentialView{}, err
		}
		patch.SetExpiresAt, patch.ExpiresAt = true, parsed
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return CredentialView{}, fmt.Errorf("%w: name cannot be empty", core.ErrBadRequest)
		}
		name, err := core.CheckLabel("name", name)
		if err != nil {
			return CredentialView{}, err
		}
		patch.Name = &name
	}
	if req.Username != nil {
		username := strings.TrimSpace(*req.Username)
		if username == "" {
			return CredentialView{}, fmt.Errorf("%w: username cannot be empty", core.ErrBadRequest)
		}
		if len(username) > maxCredentialFieldBytes {
			return CredentialView{}, fmt.Errorf("%w: username must be at most %d bytes", core.ErrBadRequest, maxCredentialFieldBytes)
		}
		if hasControlCharacter(username) {
			return CredentialView{}, fmt.Errorf("%w: username must not contain control characters", core.ErrBadRequest)
		}
		patch.Username = &username
	}
	// Validate the whole request before any persistence: a rejected update
	// must leave name, username, expiry, updatedAt, and the stored token
	// exactly as they were, so a private-image deploy keeps using the last
	// accepted credential (w7/044). An explicitly empty secret is refused
	// here, ahead of the metadata write; a nil secret still means "keep".
	if req.Secret != nil {
		if *req.Secret == "" {
			return CredentialView{}, fmt.Errorf("%w: authToken cannot be set to empty", core.ErrBadRequest)
		}
		if len(*req.Secret) > maxCredentialSecretBytes {
			return CredentialView{}, fmt.Errorf("%w: authToken must be at most %d bytes", core.ErrBadRequest, maxCredentialSecretBytes)
		}
	}
	next := patch.Apply(existing)
	if req.Secret == nil && next.Name == existing.Name && next.Username == existing.Username && timePtrEqual(next.ExpiresAt, existing.ExpiresAt) {
		return toView(existing, s.Now()), nil
	}
	// The token is written inside the metadata update, before it commits: a
	// failed OpenBao write rolls the row back, so the error never hides a
	// saved username or expiry paired with the old token.
	var rotate func(context.Context) error
	if req.Secret != nil {
		rotate = func(ctx context.Context) error {
			if err := s.Secret.Put(ctx, secretPath(workspaceID, id), map[string]string{"password": *req.Secret}); err != nil {
				return fmt.Errorf("rotate registry credential secret: %w", err)
			}
			return nil
		}
	}
	// Another update of this credential holds its row while it stores a token.
	// Waiting here, not on the row, keeps a connection free.
	leave, err := s.updates.Enter(ctx, id)
	if err != nil {
		return CredentialView{}, err
	}
	defer leave()
	updated, err := s.Store.UpdateRegistryCredential(ctx, workspaceID, id, patch, rotate)
	if err != nil {
		return CredentialView{}, mapStoreErr(err)
	}
	return toView(updated, s.Now()), nil
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// Delete removes a credential's OpenBao secret before its Postgres row. Secret
// deletion is fail-closed: retaining the row makes an OpenBao outage retryable
// and prevents a supposedly deleted credential from leaving secret material
// behind. Admin-only, matching Create/Update. Workspace-scoped like Get — the
// REGISTRY_CREDENTIAL_LIMIT error tells the caller to "delete unused
// credentials", so this verb must be able to reach the workspace whose quota is
// full, not only the caller's default one (w4/128).
func (s *Service) Delete(ctx context.Context, id string) error {
	ctx, err := s.scopeCredential(ctx, id)
	if err != nil {
		return err
	}
	if err := s.Authorize(ctx, core.RelCanManage); err != nil {
		return err
	}
	if !s.configured() {
		return core.ErrRegistryCredentialsUnavailable
	}
	workspaceID := s.WorkspaceOrDefault(ctx)
	return core.WithTenantAdvisoryLock(ctx, s.Workspace, workspaceID, func(ctx context.Context) error {
		return s.deleteCredential(ctx, workspaceID, id)
	})
}

func (s *Service) deleteCredential(ctx context.Context, workspaceID, id string) error {
	row, err := s.Store.GetRegistryCredential(ctx, workspaceID, id)
	if err != nil {
		return mapStoreErr(err)
	}
	bindings, err := s.replacementBindings(ctx, row)
	if err != nil {
		return fmt.Errorf("checking registry credential %q for App bindings: %w", id, err)
	}
	if len(bindings) > 0 {
		app := &bindings[0].app
		if !usesRegistryCredential(app, id) {
			return core.NewConflictError("REGISTRY_CREDENTIAL_REPLACEMENT_PENDING", "finish moving the services before removing this credential", nil)
		}
		// Named as the dashboard shows the service, not by its object name.
		name, serviceID := core.DisplayedAppName(app), core.AppPublicID(app)
		return core.NewConflictError("REGISTRY_CREDENTIAL_IN_USE",
			fmt.Sprintf("registry credential %q is still used by service %q (%s); remove it from the service first", id, name, serviceID),
			map[string]any{"serviceId": serviceID, "serviceName": name})
	}
	if err := s.reapCredentialPullSecrets(ctx, workspaceID, id); err != nil {
		return fmt.Errorf("delete registry credential %q pull Secrets: %w", id, err)
	}
	if err := s.Secret.Delete(ctx, secretPath(workspaceID, id)); err != nil {
		return fmt.Errorf("delete registry credential secret: %w", err)
	}
	return mapStoreErr(s.Store.DeleteRegistryCredential(ctx, workspaceID, id))
}

// validateCredentialFields bounds the byte-sized fields. The name is not one of
// them: it is a label held to core.CheckLabel's 100 code points, so a CJK name
// is not cut short by a byte count (w21/035); a host-derived default name is
// already bounded by the host check.
func validateCredentialFields(host, username, secret string) error {
	if hasControlCharacter(username) {
		return fmt.Errorf("%w: username must not contain control characters", core.ErrBadRequest)
	}
	switch {
	case len(host) > maxCredentialFieldBytes:
		return fmt.Errorf("%w: host must be at most %d bytes", core.ErrBadRequest, maxCredentialFieldBytes)
	case len(username) > maxCredentialFieldBytes:
		return fmt.Errorf("%w: username must be at most %d bytes", core.ErrBadRequest, maxCredentialFieldBytes)
	case len(secret) > maxCredentialSecretBytes:
		return fmt.Errorf("%w: authToken must be at most %d bytes", core.ErrBadRequest, maxCredentialSecretBytes)
	default:
		return nil
	}
}

// mapStoreErr maps the store's ErrNotFound (a bare sentinel, wrapped with a
// "registry credential: " prefix by store.classify) onto core's not-found so
// the REST/GraphQL/MCP adapters' shared error mapping applies. Any other
// error passes through unchanged.
func mapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrNotFound) {
		return core.NotFound("registry credential")
	}
	// A value the database refused as malformed (a SQLSTATE 22 data exception
	// store.classify maps to ErrInvalid) is the caller's error, not a 500 (w4/504).
	if errors.Is(err, store.ErrInvalid) {
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	return err
}

// hasControlCharacter reports a control character (NUL included: PostgreSQL
// text cannot store it, which used to surface as a 500, w4/483).
func hasControlCharacter(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}
