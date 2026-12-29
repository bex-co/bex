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
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlueprintClaimKind is the kind of resource a claim names. The constants are
// exactly the set blueprint_resource_claims_kind_chk admits (w5/115).
type BlueprintClaimKind string

const (
	BlueprintClaimService  BlueprintClaimKind = "service"
	BlueprintClaimDatabase BlueprintClaimKind = "database"
	BlueprintClaimKeyValue BlueprintClaimKind = "key_value"
	// BlueprintClaimBuildSource is keyed by the build source's name, its
	// identity in the workspace (ADR097 § Blueprints).
	BlueprintClaimBuildSource BlueprintClaimKind = "build_source"
)

// BlueprintClaimKinds is every claim kind. Tests range over it, so a new kind
// cannot ship without its CHECK migration or its manifest kind.
func BlueprintClaimKinds() []BlueprintClaimKind {
	return []BlueprintClaimKind{BlueprintClaimService, BlueprintClaimDatabase, BlueprintClaimKeyValue, BlueprintClaimBuildSource}
}

// BlueprintResourceClaim is the durable owner of one workspace resource name
// (w8/m40). ResourceID is the Postgres or Key Value the claim holds, which
// its declared name stops naming once someone renames it outside the file
// (w33/m959); "" until a sync records it.
type BlueprintResourceClaim struct {
	TenantID    string
	Kind        BlueprintClaimKind
	Name        string
	BlueprintID string
	ResourceID  string
	ClaimedAt   time.Time
}

// Key names the resource the claim is on.
func (c BlueprintResourceClaim) Key() BlueprintResourceKey {
	return BlueprintResourceKey{Kind: c.Kind, Name: c.Name}
}

// claimKeyName is the name a claim's row is keyed by, and the full name the row
// keeps beside a key that is a hash of it ("" beside any other): the primary key
// is an index (indexedNameMaxBytes).
func claimKeyName(name string) (key, fullName string) {
	if len(name) <= indexedNameMaxBytes {
		return name, ""
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(name))), name
}

// claimedName reads a row's name back.
const claimedName = "COALESCE(NULLIF(full_name, ''), name)"

// ErrBlueprintResourceConflict wraps ErrConflict when another Blueprint already
// owns the (tenant, kind, name) claim. Callers map it to BLUEPRINT_RESOURCE_CONFLICT.
var ErrBlueprintResourceConflict = fmt.Errorf("blueprint resource claim conflict: %w", ErrConflict)

// ClaimBlueprintResource inserts or keeps ownership of (tenant, kind, name).
// expectedOwner "" adopts only when the row is absent or already ours;
// non-empty authorizes transfer only while that owner still holds the claim
// (intervening takeover cannot use a stale confirmation). A transfer drops
// the resource id the previous owner recorded; the new owner records its own.
func (s *PGStore) ClaimBlueprintResource(ctx context.Context, tenantID string, kind BlueprintClaimKind, name, blueprintID, expectedOwner string) error {
	if tenantID == "" || kind == "" || name == "" || blueprintID == "" {
		return fmt.Errorf("claim blueprint resource: missing identity")
	}
	key, fullName := claimKeyName(name)
	var got string
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO blueprint_resource_claims (tenant_id, kind, name, blueprint_id, full_name)
		VALUES ($1, $2, $3, $4, $6)
		ON CONFLICT (tenant_id, kind, name) DO UPDATE
		SET blueprint_id = EXCLUDED.blueprint_id, claimed_at = now(),
		    resource_id = CASE WHEN blueprint_resource_claims.blueprint_id = EXCLUDED.blueprint_id
		                       THEN blueprint_resource_claims.resource_id ELSE '' END
		WHERE blueprint_resource_claims.blueprint_id = EXCLUDED.blueprint_id
		   OR ($5 <> '' AND blueprint_resource_claims.blueprint_id = $5)
		RETURNING blueprint_id`,
		tenantID, kind, key, blueprintID, expectedOwner, fullName,
	).Scan(&got)
	if err == nil {
		if got != blueprintID {
			return ErrBlueprintResourceConflict
		}
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBlueprintResourceConflict
	}
	return err
}

// ReleaseBlueprintResourceClaims drops every claim held by blueprintID in the
// workspace (disconnect), its env group claims included. Resources and CR
// labels are cleared separately.
func (s *PGStore) ReleaseBlueprintResourceClaims(ctx context.Context, tenantID, blueprintID string) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM blueprint_resource_claims WHERE tenant_id = $1 AND blueprint_id = $2`,
			tenantID, blueprintID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`DELETE FROM blueprint_env_group_claims WHERE tenant_id = $1 AND blueprint_id = $2`,
			tenantID, blueprintID)
		return err
	})
}

// BlueprintEnvGroupClaims maps each env group blueprintID's syncs applied, by
// the name its file declares it as, to the group's id (w8/382). A group
// renamed outside the file keeps its row; a deleted one has none.
func (s *PGStore) BlueprintEnvGroupClaims(ctx context.Context, tenantID, blueprintID string) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT name, env_group_id FROM blueprint_env_group_claims
		WHERE tenant_id = $1 AND blueprint_id = $2`, tenantID, blueprintID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, groupID string
		if err := rows.Scan(&name, &groupID); err != nil {
			return nil, err
		}
		out[name] = groupID
	}
	return out, rows.Err()
}

// RecordBlueprintEnvGroupClaims makes groups (declared name → env group id)
// the whole of blueprintID's env group claims: a name its file stopped
// declaring is dropped, as ReleaseBlueprintResourceClaim drops a claim. Only
// groups of the same workspace that still exist are recorded. The claims are
// not exclusive: another Blueprint may record the same group.
func (s *PGStore) RecordBlueprintEnvGroupClaims(ctx context.Context, tenantID, blueprintID string, groups map[string]string) error {
	if tenantID == "" || blueprintID == "" {
		return fmt.Errorf("record blueprint env group claims: missing identity")
	}
	names := make([]string, 0, len(groups))
	groupIDs := make([]string, 0, len(groups))
	for name, groupID := range groups {
		names = append(names, name)
		groupIDs = append(groupIDs, groupID)
	}
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			DELETE FROM blueprint_env_group_claims
			WHERE tenant_id = $1 AND blueprint_id = $2 AND NOT (name = ANY($3::text[]))`,
			tenantID, blueprintID, names); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO blueprint_env_group_claims (tenant_id, blueprint_id, name, env_group_id)
			SELECT $1, $2, t.name, t.env_group_id
			FROM unnest($3::text[], $4::text[]) AS t (name, env_group_id)
			JOIN env_groups g ON g.id = t.env_group_id AND g.tenant_id = $1
			ON CONFLICT (blueprint_id, name) DO UPDATE
			SET env_group_id = EXCLUDED.env_group_id, claimed_at = now()
			WHERE blueprint_env_group_claims.env_group_id <> EXCLUDED.env_group_id`,
			tenantID, blueprintID, names, groupIDs)
		return err
	})
}

// RecordBlueprintResourceID records resourceID as the resource blueprintID's
// claim on (kind, name) holds, while blueprintID still holds it, so a later
// sync finds the resource by id after a rename outside the file (w33/m959).
func (s *PGStore) RecordBlueprintResourceID(ctx context.Context, tenantID string, kind BlueprintClaimKind, name, blueprintID, resourceID string) error {
	if tenantID == "" || kind == "" || name == "" || blueprintID == "" || resourceID == "" {
		return fmt.Errorf("record blueprint resource id: missing identity")
	}
	key, _ := claimKeyName(name)
	_, err := s.Pool.Exec(ctx, `
		UPDATE blueprint_resource_claims SET resource_id = $5
		WHERE tenant_id = $1 AND kind = $2 AND name = $3 AND blueprint_id = $4 AND resource_id <> $5`,
		tenantID, kind, key, blueprintID, resourceID)
	return err
}

// ListBlueprintResourceClaims returns claims owned by blueprintID.
func (s *PGStore) ListBlueprintResourceClaims(ctx context.Context, tenantID, blueprintID string) ([]BlueprintResourceClaim, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT tenant_id, kind, `+claimedName+`, blueprint_id, resource_id, claimed_at
		FROM blueprint_resource_claims
		WHERE tenant_id = $1 AND blueprint_id = $2
		ORDER BY kind, name`, tenantID, blueprintID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BlueprintResourceClaim
	for rows.Next() {
		var c BlueprintResourceClaim
		if err := rows.Scan(&c.TenantID, &c.Kind, &c.Name, &c.BlueprintID, &c.ResourceID, &c.ClaimedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// BlueprintResourceKey names one claimable resource in a workspace.
type BlueprintResourceKey struct {
	Kind BlueprintClaimKind
	Name string
}

// BlueprintResourceOwners maps every claimed resource in the workspace to its
// owning blueprint id, so an ownership check over a whole manifest costs one
// query rather than one per declared resource (w5/114).
func (s *PGStore) BlueprintResourceOwners(ctx context.Context, tenantID string) (map[BlueprintResourceKey]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT kind, `+claimedName+`, blueprint_id FROM blueprint_resource_claims WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := map[BlueprintResourceKey]string{}
	for rows.Next() {
		var key BlueprintResourceKey
		var owner string
		if err := rows.Scan(&key.Kind, &key.Name, &owner); err != nil {
			return nil, err
		}
		owners[key] = owner
	}
	return owners, rows.Err()
}

// GetBlueprintResourceOwner returns the owning blueprint id, or "" if unclaimed.
func (s *PGStore) GetBlueprintResourceOwner(ctx context.Context, tenantID string, kind BlueprintClaimKind, name string) (string, error) {
	key, _ := claimKeyName(name)
	var owner string
	err := s.Pool.QueryRow(ctx,
		`SELECT blueprint_id FROM blueprint_resource_claims WHERE tenant_id = $1 AND kind = $2 AND name = $3`,
		tenantID, kind, key,
	).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return owner, err
}

// ReleaseBlueprintResourceClaim drops one blueprint's claim on one resource —
// what a sync does for a resource its manifest stopped declaring (w4/m125).
//
// The blueprint_id predicate is the whole point: between the list and this
// delete another blueprint may have taken the resource over with an explicit
// confirmation, and a release that ignored the current owner would silently
// undo that takeover. A row already owned by someone else is a no-op, which is
// the correct outcome — this blueprint no longer manages it either way.
func (s *PGStore) ReleaseBlueprintResourceClaim(ctx context.Context, tenantID string, kind BlueprintClaimKind, name, blueprintID string) error {
	key, _ := claimKeyName(name)
	_, err := s.Pool.Exec(ctx,
		`DELETE FROM blueprint_resource_claims
		 WHERE tenant_id = $1 AND kind = $2 AND name = $3 AND blueprint_id = $4`,
		tenantID, kind, key, blueprintID)
	return err
}
