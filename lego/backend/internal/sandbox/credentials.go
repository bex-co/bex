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

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// CredentialStore is the Postgres metadata & version-history store for sandbox
// group credentials (w2/m532, ADR122). *store.PGStore implements it.
type CredentialStore interface {
	CredentialSecretRefStore
	ListSandboxGroupCredentials(ctx context.Context, workspaceID, groupID string) ([]store.SandboxCredential, error)
	SandboxGroupBrokered(ctx context.Context, workspaceID, groupID string) (bool, error)
	GetSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string) (store.SandboxCredential, error)
	ListSandboxGroupCredentialVersions(ctx context.Context, workspaceID, groupID, credID string) ([]store.SandboxCredentialVersion, error)
	CreateSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, prepare store.SandboxCredentialPrepareCreateFn) (store.SandboxCredential, string, error)
	UpdateSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, prepare store.SandboxCredentialPrepareUpdateFn) (store.SandboxCredential, []string, string, error)
	RestoreSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, targetVersionID int64, updatedBy string, moveSecret error) (store.SandboxCredential, []string, error)
	DeleteSandboxGroupCredential(ctx context.Context, workspaceID, groupID, credID string, onBeforeCommit func(ctx context.Context, secretRefs []string) error) ([]string, bool, error)
}

// GroupCredentialInjection matches Render's injection settings schema.
type GroupCredentialInjection struct {
	Type     string `json:"type" jsonschema:"where the secret goes in a matching request: header, basic (HTTP basic authentication), cookie or query"`
	Name     string `json:"name,omitempty" jsonschema:"the header, cookie or query parameter to set: required for header, cookie and query, refused for basic. A header that controls routing or the connection, such as Host, is refused"`
	Template string `json:"template,omitempty" jsonschema:"the text to send, with ${SECRET} 1 to 5 times where the secret goes (Bearer ${SECRET}); default the secret alone. For basic the result must read username:password"`
}

// GroupCredentialVersion matches Render's credential version metadata schema.
type GroupCredentialVersion struct {
	ID                    int64     `json:"id"`
	UpdatedAt             time.Time `json:"updatedAt"`
	UpdatedBy             string    `json:"updatedBy"`
	Fingerprint           string    `json:"fingerprint"`
	RestoredFromVersionID *int64    `json:"restoredFromVersionId,omitempty"`
}

// GroupCredential matches Render's sandbox group credential response schema.
// Secret values are never present on this type or any read response.
type GroupCredential struct {
	ID        string                   `json:"id"`
	Domain    string                   `json:"domain"`
	Version   GroupCredentialVersion   `json:"version"`
	Enabled   bool                     `json:"enabled"`
	Methods   []string                 `json:"methods"`
	Paths     []string                 `json:"paths"`
	Injection GroupCredentialInjection `json:"injection"`
}

// CreateGroupCredentialRequest is the body of POST /v1/sandbox-groups/{id}/credentials.
type CreateGroupCredentialRequest struct {
	ID        string                    `json:"id" jsonschema:"the id you give the credential, case-sensitive and unique in its group: letters, digits, periods, underscores, tildes and hyphens; not ., .. or a name starting with rnd-"`
	Domain    string                    `json:"domain" jsonschema:"the host whose HTTPS requests get the credential: an exact public DNS hostname, with no scheme, port, path or wildcard"`
	Value     string                    `json:"value" jsonschema:"the secret: at most 5120 bytes of UTF-8; write-only, never returned"`
	Enabled   *bool                     `json:"enabled,omitempty" jsonschema:"whether matching requests get the credential; default true"`
	Methods   []string                  `json:"methods,omitempty" jsonschema:"only requests with these HTTP methods get it: GET, HEAD, POST, PUT, PATCH, DELETE or OPTIONS; omitted or [] matches any method"`
	Paths     []string                  `json:"paths,omitempty" jsonschema:"only requests on these paths get it: patterns that match the whole absolute path, with * for one segment and ** for one or more (/v1/*); omitted or [] matches any path"`
	Injection *GroupCredentialInjection `json:"injection" jsonschema:"how the secret is added to a matching request"`
}

// UpdateGroupCredentialRequest is the body of PATCH /v1/sandbox-groups/{id}/credentials/{credId}.
// Pointer fields distinguish omitted (keep current) from explicitly set (replace / clear).
type UpdateGroupCredentialRequest struct {
	Value     *string                   `json:"value,omitempty" jsonschema:"a new secret (workspace Admin only): at most 5120 bytes of UTF-8; write-only, never returned. Omit it to keep the current one"`
	Domain    *string                   `json:"domain,omitempty" jsonschema:"a new destination host (workspace Admin only): an exact public DNS hostname, with no scheme, port, path or wildcard. Omit it to keep the current one"`
	Enabled   *bool                     `json:"enabled,omitempty" jsonschema:"whether matching requests get the credential; omit it to keep the current setting"`
	Methods   *[]string                 `json:"methods,omitempty" jsonschema:"replaces the HTTP methods that get it: GET, HEAD, POST, PUT, PATCH, DELETE or OPTIONS; [] matches any method. Omit it to keep the current ones"`
	Paths     *[]string                 `json:"paths,omitempty" jsonschema:"replaces the paths that get it: patterns that match the whole absolute path, with * for one segment and ** for one or more (/v1/*); [] matches any path. Omit it to keep the current ones"`
	Injection *GroupCredentialInjection `json:"injection,omitempty" jsonschema:"replaces the whole of how the secret is added to a matching request; omit it to keep the current settings"`
}

// RestoreGroupCredentialRequest is the body of POST /v1/sandbox-groups/{id}/credentials/{credId}/restore.
type RestoreGroupCredentialRequest struct {
	VersionID int64 `json:"versionId"`
}

var errCredentialNoOp = errors.New("sandbox credential update produced no changes")

func (s *Service) requireCredentials() error {
	if s.Groups == nil || s.Credentials == nil || s.CredentialVault == nil || !s.CredentialVault.enabled() {
		return errCredentialsNotConfigured()
	}
	return nil
}

// credentialGroup scopes the request to the sandbox group's workspace, runs the
// verb's single authorization check, verifies credential storage is configured,
// and loads the group (answering 404 for absent or foreign groups).
func (s *Service) credentialGroup(ctx context.Context, groupID, rel string) (context.Context, store.SandboxGroup, error) {
	ctx, err := s.scopeGroup(ctx, groupID)
	if err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	if err := s.Authorize(ctx, rel); err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	if err := s.requireCredentials(); err != nil {
		return ctx, store.SandboxGroup{}, err
	}
	g, err := s.storedGroup(ctx, groupID)
	return ctx, g, err
}

// credentialNotFound carries no id: a credential's id is a name its creator
// chose, so one that names nothing could be anything the caller pasted
// (ADR006, w22/m1214).
func credentialNotFound() error {
	return core.NewNotFoundError(CodeSandboxCredentialNotFound, "sandbox group credential not found", nil)
}

func credentialVersionNotFound(versionID int64) error {
	return core.NewNotFoundError(CodeSandboxCredentialVersionNotFound, "sandbox group credential version not found", map[string]any{"versionId": versionID})
}

func mapCredentialStoreErr(err error, credID string, versionID int64) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return credentialNotFound()
	case errors.Is(err, store.ErrSandboxCredentialVersionNotFound):
		return credentialVersionNotFound(versionID)
	case errors.Is(err, store.ErrSandboxCredentialExists):
		return core.NewConflictError(CodeSandboxCredentialExists,
			fmt.Sprintf("credential %q already exists in this sandbox group", credID), map[string]any{"id": credID})
	case errors.Is(err, store.ErrSandboxCredentialLimit):
		return core.NewBadRequestError(CodeSandboxCredentialInvalid,
			fmt.Sprintf("sandbox group is at its limit of %d credentials", store.SandboxCredentialMaxPerGroup),
			map[string]any{"limit": store.SandboxCredentialMaxPerGroup})
	case errors.Is(err, store.ErrSandboxCredentialCurrentSizeLimit):
		return core.NewBadRequestError(CodeSandboxCredentialInvalid,
			fmt.Sprintf("combined serialized size of current credentials in this group exceeds %d bytes", store.SandboxCredentialMaxCurrentBytes),
			map[string]any{"maxBytes": store.SandboxCredentialMaxCurrentBytes})
	case errors.Is(err, store.ErrSandboxCredentialTotalSizeLimit):
		return core.NewBadRequestError(CodeSandboxCredentialInvalid,
			fmt.Sprintf("total credential storage including version history in this group exceeds %d bytes", store.SandboxCredentialMaxTotalBytes),
			map[string]any{"maxBytes": store.SandboxCredentialMaxTotalBytes})
	case errors.Is(err, store.ErrSandboxCredentialBusy):
		return core.NewTooManyRequestsError(CodeSandboxCredentialBusy,
			"another credential update is in progress for this sandbox group; retry shortly",
			map[string]any{"retryAfterSeconds": 1})
	default:
		return store.MapError(err)
	}
}

// credentialActorSubject resolves the subject recorded in
// sandbox_group_credential_versions.updated_by. For an attributed bex API key,
// it resolves the human creator via s.KeyCreator(ctx) so versions attribute
// to that member (matching human-session writes, usr-… public projection, and
// CleanupAccountSubject anonymization; w34-routine/094). Key-registry lookup
// failures fail closed instead of silently storing a raw Hydra client UUID.
func (s *Service) credentialActorSubject(ctx context.Context) (string, error) {
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return "unknown", nil
	}
	if id.IsAPIKey() && s.Base != nil {
		creator, isKey, err := s.KeyCreator(ctx)
		if err != nil {
			return "", err
		}
		if isKey && creator != "" {
			return creator, nil
		}
	}
	return id.Subject, nil
}

func (s *Service) credentialVersionViews(ctx context.Context, versions []store.SandboxCredentialVersion) ([]GroupCredentialVersion, error) {
	subjects := make([]string, 0, len(versions))
	for _, v := range versions {
		subjects = append(subjects, v.UpdatedBy)
	}
	// Legacy rows written before API-key attribution may store a bex API key's
	// Hydra client UUID in updated_by: ActorIDs reads a live key as its creator
	// and never lets an unattributed or revoked key's UUID out.
	actors, err := core.ActorIDs(ctx, s.keyCreators(), s.UserIDs, subjects)
	if err != nil {
		return nil, err
	}
	out := make([]GroupCredentialVersion, len(versions))
	for i, v := range versions {
		updatedBy := v.UpdatedBy
		if v.UpdatedBy != "" {
			if updatedBy = actors[v.UpdatedBy]; updatedBy == "" {
				updatedBy = "unknown"
			}
		}
		out[i] = GroupCredentialVersion{
			ID:                    v.ID,
			UpdatedAt:             v.UpdatedAt.UTC(),
			UpdatedBy:             updatedBy,
			Fingerprint:           v.Fingerprint,
			RestoredFromVersionID: v.RestoredFromVersionID,
		}
	}
	return out, nil
}

func (s *Service) credentialViews(ctx context.Context, rows []store.SandboxCredential) ([]GroupCredential, error) {
	versions := make([]store.SandboxCredentialVersion, len(rows))
	for i, r := range rows {
		versions[i] = r.CurrentVersion
	}
	vViews, err := s.credentialVersionViews(ctx, versions)
	if err != nil {
		return nil, err
	}
	out := make([]GroupCredential, len(rows))
	for i, r := range rows {
		methods := r.Config.Methods
		if methods == nil {
			methods = []string{}
		}
		paths := r.Config.Paths
		if paths == nil {
			paths = []string{}
		}
		out[i] = GroupCredential{
			ID:      r.ID,
			Domain:  r.Config.Domain,
			Version: vViews[i],
			Enabled: r.Config.Enabled,
			Methods: methods,
			Paths:   paths,
			Injection: GroupCredentialInjection{
				Type:     r.Config.Injection.Type,
				Name:     r.Config.Injection.Name,
				Template: r.Config.Injection.Template,
			},
		}
	}
	return out, nil
}

func (s *Service) credentialView(ctx context.Context, row store.SandboxCredential) (GroupCredential, error) {
	views, err := s.credentialViews(ctx, []store.SandboxCredential{row})
	if err != nil {
		return GroupCredential{}, err
	}
	return views[0], nil
}

func credentialConfigsEqual(a, b store.SandboxCredentialConfig) bool {
	ca := store.CanonicalSandboxCredentialConfig(a)
	cb := store.CanonicalSandboxCredentialConfig(b)
	return ca.Domain == cb.Domain &&
		ca.Enabled == cb.Enabled &&
		slices.Equal(ca.Methods, cb.Methods) &&
		slices.Equal(ca.Paths, cb.Paths) &&
		ca.Injection.Type == cb.Injection.Type &&
		ca.Injection.Name == cb.Injection.Name &&
		store.CanonicalSandboxCredentialTemplate(ca.Injection.Template) == store.CanonicalSandboxCredentialTemplate(cb.Injection.Template)
}

// ListGroupCredentials lists all credentials of a sandbox group, sorted
// lexicographically by ID, without secret values. Requires Viewer (`can_view`).
func (s *Service) ListGroupCredentials(ctx context.Context, groupID string) ([]GroupCredential, error) {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanView)
	if err != nil {
		return nil, err
	}
	rows, err := s.Credentials.ListSandboxGroupCredentials(ctx, group.WorkspaceID, group.ID)
	if err != nil {
		return nil, store.MapError(err)
	}
	return s.credentialViews(ctx, rows)
}

// GetGroupCredential returns one credential's metadata and settings (no secret
// value). Requires Viewer (`can_view`).
func (s *Service) GetGroupCredential(ctx context.Context, groupID, credID string) (GroupCredential, error) {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanView)
	if err != nil {
		return GroupCredential{}, err
	}
	if err := ValidateCredentialID(credID); err != nil {
		return GroupCredential{}, err
	}
	row, err := s.Credentials.GetSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, credID)
	if err != nil {
		return GroupCredential{}, mapCredentialStoreErr(err, credID, 0)
	}
	return s.credentialView(ctx, row)
}

// CreateGroupCredential creates a credential in a sandbox group. Requires
// Developer (`can_create`), as Render's create has since 2026-12-22 (its
// OpenAPI and CLI v2.46.1 dropped "Requires an admin", w6/332): a create never
// replaces a stored credential (an existing id answers 409), so replacing a
// secret or a domain stays Admin's through update and restore. Secret values
// are written to OpenBao before Postgres commits; a failed commit cleans up the
// newly written OpenBao entry.
func (s *Service) CreateGroupCredential(ctx context.Context, groupID string, req CreateGroupCredentialRequest) (GroupCredential, error) {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanCreate)
	if err != nil {
		return GroupCredential{}, err
	}
	if err := ValidateCredentialID(req.ID); err != nil {
		return GroupCredential{}, err
	}
	domain, err := NormalizeCredentialDomain(req.Domain)
	if err != nil {
		return GroupCredential{}, err
	}
	if err := ValidateCredentialValue(req.Value); err != nil {
		return GroupCredential{}, err
	}
	methods, err := NormalizeCredentialMethods(req.Methods)
	if err != nil {
		return GroupCredential{}, err
	}
	paths, err := NormalizeCredentialPaths(req.Paths)
	if err != nil {
		return GroupCredential{}, err
	}
	inj, err := ValidateCredentialInjection(req.Injection, req.Value)
	if err != nil {
		return GroupCredential{}, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	cfg := store.SandboxCredentialConfig{
		Domain:    domain,
		Enabled:   enabled,
		Methods:   methods,
		Paths:     paths,
		Injection: inj,
	}
	actor, err := s.credentialActorSubject(ctx)
	if err != nil {
		return GroupCredential{}, err
	}

	created, wroteRef, err := s.Credentials.CreateSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, req.ID,
		func(_ context.Context, salt []byte) (store.SandboxCredentialPreparedWrite, error) {
			fp := store.SandboxCredentialFingerprint(salt, cfg, req.Value)
			secretRef := store.SandboxCredentialSecretRef(salt, req.Value)
			return store.SandboxCredentialPreparedWrite{
				Config:      cfg,
				UpdatedBy:   actor,
				Fingerprint: fp,
				SecretRef:   secretRef,
				SecretBytes: len(req.Value),
				OnBeforeCommit: func(txCtx context.Context, ref string, _ bool) error {
					return s.CredentialVault.Put(txCtx, group.WorkspaceID, group.ID, req.ID, ref, req.Value)
				},
			}, nil
		})
	if err != nil {
		if wroteRef != "" {
			if cleanErr := s.CredentialVault.Delete(context.WithoutCancel(ctx), group.WorkspaceID, group.ID, req.ID, wroteRef); cleanErr != nil {
				log.Printf("sandbox credentials: rollback cleanup failed for group=%s: %v", group.ID, cleanErr)
			}
		}
		if core.IsPublicError(err) {
			return GroupCredential{}, err
		}
		return GroupCredential{}, mapCredentialStoreErr(err, req.ID, 0)
	}
	return s.credentialView(ctx, created)
}

// authorizeStoredSecretMove decides whether the caller may send a credential's
// stored secret to another domain, by an update that names one without a value
// or by a restore. It takes the export class (ADR012 §7, w33/m975), as
// repointing a webhook does, and asks an OAuth token for bex.sensitive, as
// revealing a secret does. Render's keys may manage sandbox credentials, so
// an attributed key passes; a delegated third-party client does not.
func (s *Service) authorizeStoredSecretMove(ctx context.Context) error {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	return s.RequireVerbCapability(ctx, core.RelCanViewSensitive)
}

// UpdateGroupCredential updates a credential with split RBAC (ADR122 D4):
// Developers (`can_create`) may update `injection`, `methods`, `paths`, and
// `enabled`; changing `domain` or `value` requires an Admin (`can_manage`).
//
// Moving a credential to another domain without resending its value moves the
// stored secret: that branch alone asks authorizeStoredSecretMove.
func (s *Service) UpdateGroupCredential(ctx context.Context, groupID, credID string, req UpdateGroupCredentialRequest) (GroupCredential, error) {
	rel := core.RelCanCreate
	if req.Domain != nil || req.Value != nil {
		rel = core.RelCanManage
	}
	ctx, group, err := s.credentialGroup(ctx, groupID, rel)
	if err != nil {
		return GroupCredential{}, err
	}
	// The class and the scope are asked here, outside the store's transaction,
	// and applied inside it once the stored domain is known to differ.
	var moveSecret error
	if req.Domain != nil && req.Value == nil {
		moveSecret = s.authorizeStoredSecretMove(ctx)
	}
	if err := ValidateCredentialID(credID); err != nil {
		return GroupCredential{}, err
	}
	actor, err := s.credentialActorSubject(ctx)
	if err != nil {
		return GroupCredential{}, err
	}
	var unchangedCurrent store.SandboxCredential

	updated, evictedRefs, wroteNewRef, err := s.Credentials.UpdateSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, credID,
		func(txCtx context.Context, salt []byte, cur store.SandboxCredential) (store.SandboxCredentialPreparedWrite, error) {
			merged := cur.Config
			if req.Domain != nil {
				newDomain, err := NormalizeCredentialDomain(*req.Domain)
				if err != nil {
					return store.SandboxCredentialPreparedWrite{}, err
				}
				if moveSecret != nil && newDomain != cur.Config.Domain {
					return store.SandboxCredentialPreparedWrite{}, moveSecret
				}
				merged.Domain = newDomain
			}
			if req.Value != nil {
				if err := ValidateCredentialValue(*req.Value); err != nil {
					return store.SandboxCredentialPreparedWrite{}, err
				}
			}
			if req.Enabled != nil {
				merged.Enabled = *req.Enabled
			}
			if req.Methods != nil {
				newMethods, err := NormalizeCredentialMethods(*req.Methods)
				if err != nil {
					return store.SandboxCredentialPreparedWrite{}, err
				}
				merged.Methods = newMethods
			}
			if req.Paths != nil {
				newPaths, err := NormalizeCredentialPaths(*req.Paths)
				if err != nil {
					return store.SandboxCredentialPreparedWrite{}, err
				}
				merged.Paths = newPaths
			}
			if req.Injection != nil {
				// Render PATCH semantics: providing injection replaces the
				// entire object; template defaults to ${SECRET} when omitted.
				merged.Injection = store.SandboxCredentialInjection{
					Type:     req.Injection.Type,
					Name:     req.Injection.Name,
					Template: req.Injection.Template,
				}
			}

			var secretVal string
			if req.Value != nil {
				secretVal = *req.Value
			} else {
				// Short-circuit before hitting OpenBao when nothing changed
				// (including toggling omitted template "" <-> "${SECRET}").
				if credentialConfigsEqual(merged, cur.Config) {
					unchangedCurrent = cur
					return store.SandboxCredentialPreparedWrite{}, errCredentialNoOp
				}
				val, found, getErr := s.CredentialVault.Get(txCtx, group.WorkspaceID, group.ID, credID, cur.CurrentSecretRef)
				if getErr != nil {
					return store.SandboxCredentialPreparedWrite{}, getErr
				}
				if !found {
					return store.SandboxCredentialPreparedWrite{}, errCredentialsVaultFailed("get-missing", errors.New("stored credential secret missing"))
				}
				secretVal = val
			}

			injInput := req.Injection
			if injInput == nil {
				injInput = &GroupCredentialInjection{
					Type:     cur.Config.Injection.Type,
					Name:     cur.Config.Injection.Name,
					Template: cur.Config.Injection.Template,
				}
			}
			validatedInj, valErr := ValidateCredentialInjection(injInput, secretVal)
			if valErr != nil {
				return store.SandboxCredentialPreparedWrite{}, valErr
			}
			merged.Injection = validatedInj

			fp := store.SandboxCredentialFingerprint(salt, merged, secretVal)
			secretRef := store.SandboxCredentialSecretRef(salt, secretVal)
			var beforeCommit store.SandboxCredentialCommitSecretFn
			if req.Value != nil {
				beforeCommit = func(cbCtx context.Context, ref string, alreadyRetained bool) error {
					if alreadyRetained {
						return nil
					}
					return s.CredentialVault.Put(cbCtx, group.WorkspaceID, group.ID, credID, ref, secretVal)
				}
			}
			return store.SandboxCredentialPreparedWrite{
				Config:         merged,
				UpdatedBy:      actor,
				Fingerprint:    fp,
				SecretRef:      secretRef,
				SecretBytes:    len(secretVal),
				OnBeforeCommit: beforeCommit,
			}, nil
		})
	if errors.Is(err, errCredentialNoOp) {
		return s.credentialView(ctx, unchangedCurrent)
	}
	if err != nil {
		if wroteNewRef != "" {
			if cleanErr := s.CredentialVault.Delete(context.WithoutCancel(ctx), group.WorkspaceID, group.ID, credID, wroteNewRef); cleanErr != nil {
				log.Printf("sandbox credentials: rollback cleanup failed for group=%s: %v", group.ID, cleanErr)
			}
		}
		if core.IsPublicError(err) {
			return GroupCredential{}, err
		}
		return GroupCredential{}, mapCredentialStoreErr(err, credID, 0)
	}
	s.purgeEvictedSecretRefs(ctx, group.WorkspaceID, group.ID, credID, evictedRefs)
	return s.credentialView(ctx, updated)
}

// DeleteGroupCredential deletes one credential and purges its OpenBao secrets
// idempotently. Requires Admin (`can_manage`). Repeated deletes of an absent
// credential in an existing group succeed without error.
func (s *Service) DeleteGroupCredential(ctx context.Context, groupID, credID string) error {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanManage)
	if err != nil {
		return err
	}
	if err := ValidateCredentialID(credID); err != nil {
		return err
	}
	_, _, err = s.Credentials.DeleteSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, credID,
		func(txCtx context.Context, refs []string) error {
			return s.CredentialVault.DeleteCredentialPrefix(txCtx, group.WorkspaceID, group.ID, credID, refs)
		})
	if err != nil {
		if core.IsPublicError(err) {
			return err
		}
		return mapCredentialStoreErr(err, credID, 0)
	}
	return nil
}

// ListGroupCredentialVersions returns retained versions of one credential,
// newest version ID first. Requires Viewer (`can_view`).
func (s *Service) ListGroupCredentialVersions(ctx context.Context, groupID, credID string) ([]GroupCredentialVersion, error) {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanView)
	if err != nil {
		return nil, err
	}
	if err := ValidateCredentialID(credID); err != nil {
		return nil, err
	}
	rows, err := s.Credentials.ListSandboxGroupCredentialVersions(ctx, group.WorkspaceID, group.ID, credID)
	if err != nil {
		return nil, mapCredentialStoreErr(err, credID, 0)
	}
	return s.credentialVersionViews(ctx, rows)
}

// RestoreGroupCredential restores a retained credential version as a new
// current version with a higher monotonic ID and `restoredFromVersionId` set.
// Requires Admin (`can_manage`), and authorizeStoredSecretMove when the version
// sends its secret to another domain, as the same move by an update does.
func (s *Service) RestoreGroupCredential(ctx context.Context, groupID, credID string, versionID int64) (GroupCredential, error) {
	ctx, group, err := s.credentialGroup(ctx, groupID, core.RelCanManage)
	if err != nil {
		return GroupCredential{}, err
	}
	if err := ValidateCredentialID(credID); err != nil {
		return GroupCredential{}, err
	}
	if versionID < 1 {
		if _, err := s.Credentials.GetSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, credID); err != nil {
			return GroupCredential{}, mapCredentialStoreErr(err, credID, versionID)
		}
		return GroupCredential{}, credBadRequest("versionId", "versionId must be at least 1")
	}
	actor, err := s.credentialActorSubject(ctx)
	if err != nil {
		return GroupCredential{}, err
	}
	// Asked here, outside the store's transaction, and applied inside it once
	// the restore is known to move the secret.
	moveSecret := s.authorizeStoredSecretMove(ctx)
	restored, evictedRefs, err := s.Credentials.RestoreSandboxGroupCredential(ctx, group.WorkspaceID, group.ID, credID, versionID, actor, moveSecret)
	if err != nil {
		if core.IsPublicError(err) {
			return GroupCredential{}, err
		}
		return GroupCredential{}, mapCredentialStoreErr(err, credID, versionID)
	}
	s.purgeEvictedSecretRefs(ctx, group.WorkspaceID, group.ID, credID, evictedRefs)
	return s.credentialView(ctx, restored)
}

func (s *Service) purgeEvictedSecretRefs(ctx context.Context, workspaceID, groupID, credID string, evictedRefs []string) {
	if len(evictedRefs) == 0 || s.CredentialVault == nil {
		return
	}
	cleanCtx := context.WithoutCancel(ctx)
	for _, ref := range evictedRefs {
		if err := s.CredentialVault.Delete(cleanCtx, workspaceID, groupID, credID, ref); err != nil {
			log.Printf("sandbox credentials: post-commit evicted secret purge failed for group=%s: %v", groupID, err)
		}
	}
}
