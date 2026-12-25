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
	"time"

	"github.com/jackc/pgx/v5"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// RegistryCredential is a row of `registry_credentials` (w2/m14): the metadata
// for a workspace's stored credential to a private external image registry.
// The secret value is never a field here — it lives in OpenBao, resolved
// separately by the registrycreds feature (docs/ADR013-secrets.md, the same
// split the env-vars/secret-files feature uses).
type RegistryCredential struct {
	ID          string
	WorkspaceID string
	// Name is a human display label (Render's registryCredential.name).
	Name string
	// Registry is Render's registry enum, "" for a self-hosted registry it has
	// no value for and for a row a replica from before the column wrote.
	Registry string
	// Host is the one registry host the credential serves, "" when it serves
	// every host of Registry.
	Host      string
	Username  string
	ExpiresAt *time.Time
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

const registryCredentialColumns = `id, workspace_id, name, registry, host, username, expires_at, created_by, created_at, updated_at`

func scanRegistryCredential(row pgx.Row) (RegistryCredential, error) {
	var c RegistryCredential
	err := row.Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.Registry, &c.Host, &c.Username, &c.ExpiresAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

// CreateRegistryCredential inserts c under a new id (id.RegistryCredential).
// The caller writes the secret to OpenBao itself — this method only ever
// touches metadata.
func (s *PGStore) CreateRegistryCredential(ctx context.Context, c RegistryCredential) (RegistryCredential, error) {
	c.ID = ids.New(ids.RegistryCredential)
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO registry_credentials (id, workspace_id, name, registry, host, username, expires_at, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING created_at, updated_at`,
		c.ID, c.WorkspaceID, c.Name, c.Registry, c.Host, c.Username, c.ExpiresAt, c.CreatedBy,
	).Scan(&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return RegistryCredential{}, classify("registry credential", err)
	}
	return c, nil
}

// ListRegistryCredentials returns a workspace's stored credentials, newest first.
func (s *PGStore) ListRegistryCredentials(ctx context.Context, workspaceID string) ([]RegistryCredential, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+registryCredentialColumns+` FROM registry_credentials WHERE workspace_id = $1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegistryCredential
	for rows.Next() {
		c, err := scanRegistryCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountRegistryCredentials returns how many stored registry credentials the
// workspace owns. It backs the feature's per-workspace admission quota.
func (s *PGStore) CountRegistryCredentials(ctx context.Context, workspaceID string) (int, error) {
	var count int
	if err := s.Pool.QueryRow(ctx,
		`SELECT count(*) FROM registry_credentials WHERE workspace_id = $1`, workspaceID,
	).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// GetRegistryCredential returns one credential, scoped to workspaceID so a
// caller can never fetch another workspace's row by guessing its id.
func (s *PGStore) GetRegistryCredential(ctx context.Context, workspaceID, id string) (RegistryCredential, error) {
	if !textBindable(id) {
		return RegistryCredential{}, classify("registry credential", pgx.ErrNoRows)
	}
	c, err := scanRegistryCredential(s.Pool.QueryRow(ctx,
		`SELECT `+registryCredentialColumns+` FROM registry_credentials WHERE id = $1 AND workspace_id = $2`, id, workspaceID))
	if err != nil {
		return RegistryCredential{}, classify("registry credential", err)
	}
	return c, nil
}

// GetRegistryCredentialByID returns one credential without pre-scoping it to a
// workspace. It exists only for scopeCredential's ScopeByID workspace-routing
// read on by-id credential verbs (ADR072); resource-binding resolvers and
// public credential reads use workspace-scoped GetRegistryCredential so
// nonexistent and foreign-workspace ids answer identically (w34-routine/175).
func (s *PGStore) GetRegistryCredentialByID(ctx context.Context, id string) (RegistryCredential, error) {
	if !textBindable(id) {
		return RegistryCredential{}, classify("registry credential", pgx.ErrNoRows)
	}
	c, err := scanRegistryCredential(s.Pool.QueryRow(ctx,
		`SELECT `+registryCredentialColumns+` FROM registry_credentials WHERE id = $1`, id))
	if err != nil {
		return RegistryCredential{}, classify("registry credential", err)
	}
	return c, nil
}

// GetRegistryCredentialsByIDs returns the credentials matching any id in ids
// that belong to workspaceID. Batch display enrichment (name resolution) only:
// the workspace filter keeps the lookup within the caller's tenant so a foreign
// id can never resolve even to its non-secret name. Unknown or foreign ids are
// silently omitted.
func (s *PGStore) GetRegistryCredentialsByIDs(ctx context.Context, workspaceID string, ids []string) ([]RegistryCredential, error) {
	if workspaceID == "" || len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT `+registryCredentialColumns+` FROM registry_credentials WHERE id = ANY($1) AND workspace_id = $2`, ids, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegistryCredential
	for rows.Next() {
		c, err := scanRegistryCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// RegistryCredentialPatch names what an update changes; a nil field, and an
// expiry without SetExpiresAt, keeps its stored value.
type RegistryCredentialPatch struct {
	Name     *string
	Username *string
	// SetExpiresAt writes ExpiresAt, whose nil clears the expiry.
	SetExpiresAt bool
	ExpiresAt    *time.Time
}

// Apply is c with the fields p names.
func (p RegistryCredentialPatch) Apply(c RegistryCredential) RegistryCredential {
	if p.Name != nil {
		c.Name = *p.Name
	}
	if p.Username != nil {
		c.Username = *p.Username
	}
	if p.SetExpiresAt {
		c.ExpiresAt = p.ExpiresAt
	}
	return c
}

// UpdateRegistryCredential changes what patch names in place, and no other
// column: two calls at once that each change one keep both (w34-routine/632).
// This method never touches secret material: a rotated secret is the caller's
// own OpenBao write, passed as write and run while the updated row is locked
// and uncommitted. write's error rolls the row back, so the new username and
// expiry commit only once the secret they pair with is stored, and concurrent
// updates of one credential serialize on the row lock (the
// UpsertAgentEnvironmentLocked pattern). A nil write commits the metadata
// alone.
func (s *PGStore) UpdateRegistryCredential(ctx context.Context, workspaceID, id string, patch RegistryCredentialPatch, write func(context.Context) error) (RegistryCredential, error) {
	if !textBindable(id) {
		return RegistryCredential{}, classify("registry credential", pgx.ErrNoRows)
	}
	var c RegistryCredential
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var err error
		c, err = scanRegistryCredential(tx.QueryRow(ctx,
			`UPDATE registry_credentials SET
			   name = COALESCE($3, name),
			   username = COALESCE($4, username),
			   expires_at = CASE WHEN $5 THEN $6 ELSE expires_at END,
			   updated_at = now()
			 WHERE id = $1 AND workspace_id = $2
			 RETURNING `+registryCredentialColumns,
			id, workspaceID, patch.Name, patch.Username, patch.SetExpiresAt, patch.ExpiresAt,
		))
		if err != nil {
			return classify("registry credential", err)
		}
		if write == nil {
			return nil
		}
		return write(ctx)
	})
	if err != nil {
		return RegistryCredential{}, err
	}
	return c, nil
}

// TouchRegistryCredential bumps updated_at with no other column change — used
// when only the OpenBao-held secret was rotated, so the metadata row still
// reflects when the credential last changed.
func (s *PGStore) TouchRegistryCredential(ctx context.Context, workspaceID, id string) error {
	if !textBindable(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE registry_credentials SET updated_at = now() WHERE id = $1 AND workspace_id = $2`, id, workspaceID)
	if err != nil {
		return classify("registry credential", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteRegistryCredential removes the row, scoped to workspaceID. Not-found
// (including a cross-workspace id) is ErrNotFound.
func (s *PGStore) DeleteRegistryCredential(ctx context.Context, workspaceID, id string) error {
	if !textBindable(id) {
		return ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM registry_credentials WHERE id = $1 AND workspace_id = $2`, id, workspaceID)
	if err != nil {
		return classify("registry credential", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// registryCredentialName is the name of the registry credential id in the
// workspace of the service appID, which a deploy row records as its release
// opens (Deploy.RegistryCredentialName): "" for no id, and for a credential
// deleted since or another workspace's.
func registryCredentialName(ctx context.Context, tx pgx.Tx, appID, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	var name string
	err := tx.QueryRow(ctx,
		`SELECT c.name FROM apps a JOIN registry_credentials c ON c.workspace_id = a.tenant_id WHERE a.id = $1 AND c.id = $2`,
		appID, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}
