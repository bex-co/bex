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
	"log"
	"sync"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ProjectionTombstoneRetention is how long a deletion's tombstone is kept
// (w10/m778). Far longer than any delete waits for its prune (a pause during a
// restore, a projector outage): a tombstone dropped while its object still
// exists only turns a delete into a kept orphan, the safe direction.
const ProjectionTombstoneRetention = 30 * 24 * time.Hour

// Tombstone kinds, as migration 0364's trigger writes them.
const (
	tombstoneApp       = "app"
	tombstoneWorkspace = "workspace"
)

// AppDeletionRecorded reports whether the database recorded deleting the apps
// row id: the row trigger of migration 0364 wrote its tombstone, whatever path
// deleted it. An absent row alone proves nothing (ADR003 § Deleting only what
// the database deleted).
func (s *PGStore) AppDeletionRecorded(ctx context.Context, id string) (bool, error) {
	return s.deletionRecorded(ctx, tombstoneApp, id)
}

// TenantDeletionRecorded is AppDeletionRecorded for a workspace's tenants row.
func (s *PGStore) TenantDeletionRecorded(ctx context.Context, id string) (bool, error) {
	return s.deletionRecorded(ctx, tombstoneWorkspace, id)
}

func (s *PGStore) deletionRecorded(ctx context.Context, kind, id string) (bool, error) {
	var recorded bool
	err := s.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM projection_tombstones WHERE kind = $1 AND id = $2)`, kind, id).Scan(&recorded)
	return recorded, err
}

// PruneProjectionTombstones drops the tombstones of deletions made before
// before (ProjectionTombstoneRetention), returning how many it dropped.
func (s *PGStore) PruneProjectionTombstones(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM projection_tombstones WHERE deleted_at < $1`, before.UTC())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// The closed vocabularies of bex_controlplane_prune_refused_total's labels.
const (
	pruneKindApp       = "app"
	pruneKindNamespace = "namespace"

	// pruneRefusedNoTombstone: the row is absent but the database never
	// recorded deleting it.
	pruneRefusedNoTombstone = "no_tombstone"
	// pruneRefusedBreaker: the pass would have deleted in more workspaces than
	// pruneBreakerBound allows.
	pruneRefusedBreaker = "breaker"
	// pruneRefusedPaused: BEX_CP_PRUNE_PAUSED holds every delete.
	pruneRefusedPaused = "paused"
)

// pruneBreakerBound is the most workspaces one prune pass may delete objects
// in: max(3, 10% of the workspaces it owns). It counts workspaces, not
// objects, because one ordinary workspace delete removes all of its Apps and
// both of its namespaces at once.
func pruneBreakerBound(ownedWorkspaces int) int {
	return max(3, ownedWorkspaces/10)
}

// pruneOrphan is an owned object whose row is gone and whose deletion the
// database recorded: what a prune pass may delete.
type pruneOrphan struct {
	obj       client.Object
	workspace string
}

// PruneGuard is what the projector's and the namespace reconciler's
// delete-by-absence passes share (w10/m778, ADR003 § Deleting only what the
// database deleted): the pause switch, the mass-delete breaker, and the count
// and log of every object they keep.
type PruneGuard struct {
	// Paused is BEX_CP_PRUNE_PAUSED: the pass deletes nothing, while creates
	// and updates continue. The first step of a control-plane restore cutover
	// (docs/runbooks/control-plane-restore.md).
	Paused bool
	// Metrics counts each kept object in bex_controlplane_prune_refused_total; nil
	// logs them only.
	Metrics *ReconcilerMetrics

	mu sync.Mutex
	// logged remembers the kept objects already logged, so each is named once
	// per process rather than once per pass.
	logged map[string]bool
}

// refuse counts one kept object and logs it the first time.
func (g *PruneGuard) refuse(kind, reason string, obj client.Object) {
	g.Metrics.pruneRefused(kind, reason)
	key := kind + "/" + reason + "/" + obj.GetNamespace() + "/" + obj.GetName()
	g.mu.Lock()
	first := !g.logged[key]
	if first {
		if g.logged == nil {
			g.logged = map[string]bool{}
		}
		g.logged[key] = true
	}
	g.mu.Unlock()
	if first {
		log.Printf("controlplane: keeping %s %s (%s): %s", kind, client.ObjectKeyFromObject(obj), reason, pruneRefusalHelp[reason])
	}
}

var pruneRefusalHelp = map[string]string{
	pruneRefusedNoTombstone: "its row is absent but the database never recorded deleting it; decide it with docs/runbooks/control-plane-restore.md",
	pruneRefusedBreaker:     "this pass would delete in more workspaces than the breaker allows; deleting none",
	pruneRefusedPaused:      "BEX_CP_PRUNE_PAUSED is set; deleting nothing",
}

// admit returns the orphans this pass may delete: all of them, or none when
// the prune is paused or they span more workspaces than pruneBreakerBound
// allows for ownedWorkspaces. Every orphan it holds back is counted.
func (g *PruneGuard) admit(kind string, orphans []pruneOrphan, ownedWorkspaces int) []pruneOrphan {
	reason := ""
	if g.Paused {
		reason = pruneRefusedPaused
	} else if spanned := distinctWorkspaces(orphans); spanned > pruneBreakerBound(ownedWorkspaces) {
		reason = pruneRefusedBreaker
	}
	if reason == "" {
		return orphans
	}
	for _, o := range orphans {
		g.refuse(kind, reason, o.obj)
	}
	return nil
}

func distinctWorkspaces(orphans []pruneOrphan) int {
	seen := map[string]bool{}
	for _, o := range orphans {
		seen[o.workspace] = true
	}
	return len(seen)
}
