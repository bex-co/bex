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

	"github.com/jackc/pgx/v5"
)

// SandboxRegistryObjects names a workspace's objects under the registry's
// snapshot prefix, by kind (ADR130 D1): Rootfs holds the substrate ids of its
// `<id>-sandbox` repositories, Snapshots the ids of `snapshots/<id>`, and Images
// the ids of `images/<id>` (an imported image, a repository environment build
// or an agent turn's retained image).
type SandboxRegistryObjects struct {
	Rootfs, Snapshots, Images []string
}

// SandboxRegistryOwners returns the objects a row still owns, by ADR130 D1:
//
//   - a rootfs image: a storage object naming its ref that is open or queued for
//     the reaper, or an agent session or session sandbox row naming the sandbox;
//   - a snapshot's image: its snapshot row, until the image is reaped;
//   - an image: its sandbox build until deleted, its environment build until
//     its image is deleted, or its retained image until released. A retired
//     environment build's image waits a day for its purge, which owns it
//     meanwhile; one whose purge was tried five times is nobody's, so the
//     sweep reports it.
//
// A sandbox OpenSandbox still lists is an owner too, which the caller asks
// OpenSandbox about. Rows of another workspace own nothing here.
func (s *PGStore) SandboxRegistryOwners(ctx context.Context, workspaceID string, objects SandboxRegistryObjects) (SandboxRegistryObjects, error) {
	var owned SandboxRegistryObjects
	for _, q := range []struct {
		ids  []string
		into *[]string
		sql  string
	}{
		{objects.Rootfs, &owned.Rootfs, `
			SELECT x FROM unnest($2::text[]) x WHERE
			  EXISTS (SELECT 1 FROM sandbox_storage_objects o
			          WHERE o.workspace_id = $1 AND o.kind = 'rootfs' AND o.ref = x
			            AND (o.ended_at IS NULL OR o.reap_pending))
			  OR EXISTS (SELECT 1 FROM agent_sessions a
			             WHERE a.workspace_id = $1 AND (a.sandbox_id = x OR a.editor_sandbox_id = x))
			  OR EXISTS (SELECT 1 FROM agent_session_sandboxes a WHERE a.workspace_id = $1 AND a.sandbox_id = x)`},
		{objects.Snapshots, &owned.Snapshots, `
			SELECT x FROM unnest($2::text[]) x WHERE
			  EXISTS (SELECT 1 FROM sandbox_snapshots p WHERE p.workspace_id = $1 AND p.id = x AND p.reaped_at IS NULL)`},
		{objects.Images, &owned.Images, `
			SELECT x FROM unnest($2::text[]) x WHERE
			  EXISTS (SELECT 1 FROM sandbox_builds b WHERE b.workspace_id = $1 AND b.id = x AND b.deleted_at IS NULL)
			  OR EXISTS (SELECT 1 FROM agent_repo_environment_builds b
			             WHERE b.workspace_id = $1 AND b.id = x
			               AND (b.image_deleted_at IS NULL OR (b.image_digest IS NOT NULL AND b.purge_attempts < 5)))
			  OR EXISTS (SELECT 1 FROM agent_session_retained_images r
			             WHERE r.workspace_id = $1 AND r.id = x AND r.state <> 'released')`},
	} {
		if len(q.ids) == 0 {
			continue
		}
		rows, err := s.Pool.Query(ctx, q.sql, workspaceID, q.ids)
		if err != nil {
			return SandboxRegistryObjects{}, err
		}
		if *q.into, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return SandboxRegistryObjects{}, err
		}
	}
	return owned, nil
}
