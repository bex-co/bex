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
	"fmt"
	"time"
)

// BeginPaymentMethodRemoval takes the lease of a removal of workspaceID's card
// through until: PaymentEligibility reads Removing while it holds, so nothing
// paid starts. It reports false when another removal holds it, or the
// workspace has no billing account. One conditional update decides, so two
// removals never both charge.
func (s *PGStore) BeginPaymentMethodRemoval(ctx context.Context, workspaceID string, until time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE billing_provider_mappings
		SET payment_method_removing_until = $2, updated_at = now()
		WHERE workspace_id = $1
		  AND (payment_method_removing_until IS NULL OR payment_method_removing_until <= now())`,
		workspaceID, until.UTC())
	return tag.RowsAffected() == 1, err
}

// EndPaymentMethodRemoval gives up the lease taken through until, leaving paid
// intent as it was before. A lease another removal took since is left alone.
func (s *PGStore) EndPaymentMethodRemoval(ctx context.Context, workspaceID string, until time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE billing_provider_mappings
		SET payment_method_removing_until = NULL, updated_at = now()
		WHERE workspace_id = $1 AND payment_method_removing_until = $2`, workspaceID, until.UTC())
	return err
}

// RecordPaymentMethodRemoval records that the customer removed the workspace's
// card at at and can add another from lockedUntil, and ends the removal's
// lease. Until a card binds again the workspace's usage is withheld from the
// Stripe export (selectPendingUsage) and it cannot pay for usage above its
// plan's allowances (monthUsageQuery).
func (s *PGStore) RecordPaymentMethodRemoval(ctx context.Context, workspaceID string, at, lockedUntil time.Time) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE billing_provider_mappings
		SET payment_method_removed_at = COALESCE(payment_method_removed_at, $2),
		    payment_method_locked_until = $3,
		    payment_method_removing_until = NULL,
		    updated_at = now()
		WHERE workspace_id = $1`, workspaceID, at.UTC(), lockedUntil.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// BilledSandboxKind is what a BilledSandbox bills for.
type BilledSandboxKind string

const (
	// BilledSandboxRunning is a sandbox that is running or about to.
	BilledSandboxRunning BilledSandboxKind = "sandbox"
	// BilledSandboxStorage is a retained suspend image or a snapshot.
	BilledSandboxStorage BilledSandboxKind = "sandbox_snapshot"
	// BilledAgentSession is an agent session whose turn is active.
	BilledAgentSession BilledSandboxKind = "agent_session"
)

// BilledSandbox is one sandbox, stored image or agent session of a workspace
// that bills now.
type BilledSandbox struct {
	Kind BilledSandboxKind
	ID   string
}

// BilledSandboxes lists what of workspaceID's sandboxes and agent sessions
// bills now, by the cursors the sandbox meter bills from.
func (s *PGStore) BilledSandboxes(ctx context.Context, workspaceID string) ([]BilledSandbox, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT $2::text, sandbox_id FROM sandbox_meter_states
		WHERE workspace_id = $1 AND phase NOT IN ('terminated', 'errored', 'suspended')
		UNION ALL
		SELECT $3::text, object_id FROM sandbox_storage_objects
		WHERE workspace_id = $1 AND ended_at IS NULL
		UNION ALL
		SELECT $4::text, id::text FROM agent_sessions
		WHERE workspace_id = $1 AND `+activeAgentSessionPhasesSQL+`
		ORDER BY 1, 2`, workspaceID,
		string(BilledSandboxRunning), string(BilledSandboxStorage), string(BilledAgentSession))
	if err != nil {
		return nil, fmt.Errorf("list billed sandboxes: %w", err)
	}
	defer rows.Close()
	var out []BilledSandbox
	for rows.Next() {
		var b BilledSandbox
		if err := rows.Scan(&b.Kind, &b.ID); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
