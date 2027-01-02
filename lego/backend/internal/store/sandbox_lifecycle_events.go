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
	"time"
)

// SandboxLifecycleEventRetention is how long a lifecycle event is kept: past
// an ended sandbox's record (SandboxRecordRetention), so its timeline never
// outlives the sandbox's own read.
const SandboxLifecycleEventRetention = 35 * 24 * time.Hour

// SandboxLifecycleEvent is one transition of a sandbox's lifecycle (w1/m658,
// migration 0350): the transition, what made it (its trigger), the surface
// of the request that made it (its source, migration 0454; "" for none and
// for a row written before it), and any recorded attribution. A
// completion's TransitionStartedAt (migration 0388) is its request's time:
// since w8-routine/m994 the drawer reads a Duration from the two events'
// timestamps, as Render's does, so it stays only a record of the pairing.
type SandboxLifecycleEvent struct {
	ID                  string
	WorkspaceID         string
	SandboxID           string
	LifecycleType       string
	Trigger             string
	Source              string
	UserEmail           string
	ActorSubject        string
	APIKeyID            string
	TransitionStartedAt *time.Time
	Resumed             bool
	At                  time.Time
}

// RecordSandboxLifecycleEvent writes one event; writing an id again is a no-op.
func (s *PGStore) RecordSandboxLifecycleEvent(ctx context.Context, e SandboxLifecycleEvent) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO sandbox_lifecycle_events (id, workspace_id, sandbox_id, lifecycle_type, trigger, user_email, at,
		                                     actor_subject, api_key_id, transition_started_at, resumed, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), $10, $11, NULLIF($12, '')) ON CONFLICT (id) DO NOTHING`,
		e.ID, e.WorkspaceID, e.SandboxID, e.LifecycleType, e.Trigger, e.UserEmail, e.At.UTC(), e.ActorSubject, e.APIKeyID, e.TransitionStartedAt, e.Resumed, e.Source)
	return classify("sandbox lifecycle event", err)
}

const sandboxLifecycleEventColumns = `id, workspace_id, sandbox_id, lifecycle_type, trigger, user_email, at,
                                      COALESCE(actor_subject, ''), COALESCE(api_key_id, ''), transition_started_at, resumed,
                                      COALESCE(source, '')`

// SandboxLifecycleEvents are one sandbox's lifecycle events, newest first.
func (s *PGStore) SandboxLifecycleEvents(ctx context.Context, workspaceID, sandboxID string) ([]SandboxLifecycleEvent, error) {
	return s.sandboxLifecycleEvents(ctx, `
		SELECT `+sandboxLifecycleEventColumns+`
		FROM sandbox_lifecycle_events
		WHERE workspace_id = $1 AND sandbox_id = $2
		ORDER BY at DESC, id DESC`, workspaceID, sandboxID)
}

// SandboxLatestLifecycleEvents returns the newest instant's events, including
// phase changes that share that instant.
func (s *PGStore) SandboxLatestLifecycleEvents(ctx context.Context, workspaceID, sandboxID string) ([]SandboxLifecycleEvent, error) {
	return s.sandboxLifecycleEvents(ctx, `
		SELECT `+sandboxLifecycleEventColumns+`
		FROM sandbox_lifecycle_events
		WHERE workspace_id = $1 AND sandbox_id = $2 AND at = (
		    SELECT at FROM sandbox_lifecycle_events
		    WHERE workspace_id = $1 AND sandbox_id = $2 ORDER BY at DESC LIMIT 1
		)
		ORDER BY id DESC`, workspaceID, sandboxID)
}

// SandboxStartEvents are the created and ready events of the given sandboxes,
// oldest first: who started each one, and when it first ran.
func (s *PGStore) SandboxStartEvents(ctx context.Context, workspaceID string, sandboxIDs []string) ([]SandboxLifecycleEvent, error) {
	if len(sandboxIDs) == 0 {
		return nil, nil
	}
	return s.sandboxLifecycleEvents(ctx, `
		SELECT `+sandboxLifecycleEventColumns+`
		FROM sandbox_lifecycle_events
		WHERE workspace_id = $1 AND sandbox_id = ANY($2::text[]) AND lifecycle_type IN ('CREATED', 'READY') AND NOT resumed
		ORDER BY at, id`, workspaceID, sandboxIDs)
}

func (s *PGStore) sandboxLifecycleEvents(ctx context.Context, query string, args ...any) ([]SandboxLifecycleEvent, error) {
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SandboxLifecycleEvent
	for rows.Next() {
		var e SandboxLifecycleEvent
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.SandboxID, &e.LifecycleType, &e.Trigger, &e.UserEmail, &e.At,
			&e.ActorSubject, &e.APIKeyID, &e.TransitionStartedAt, &e.Resumed, &e.Source); err != nil {
			return nil, err
		}
		e.UserEmail = LiveEmail(e.UserEmail)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ExpireSandboxLifecycleEvents deletes the events older than their retention.
func (s *PGStore) ExpireSandboxLifecycleEvents(ctx context.Context, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sandbox_lifecycle_events WHERE at < $1`, now.Add(-SandboxLifecycleEventRetention))
	return err
}
