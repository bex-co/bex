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
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// WorkspaceLookup says which workspaces still exist; *store.PGStore satisfies it.
type WorkspaceLookup interface {
	// ExistingWorkspaceIDs returns the given ids that name a workspace whose
	// row exists, whatever stage of deletion it has reached, or that is being
	// created.
	ExistingWorkspaceIDs(ctx context.Context, workspaceIDs []string) (map[string]bool, error)
}

// RegistryOwnerLookup says which of a workspace's registry objects a row still
// owns (ADR130 D1); *store.PGStore satisfies it.
type RegistryOwnerLookup interface {
	SandboxRegistryOwners(ctx context.Context, workspaceID string, objects store.SandboxRegistryObjects) (store.SandboxRegistryObjects, error)
}

// LiveSandboxLister lists, per workspace, the substrate ids of the sandboxes
// OpenSandbox still holds, suspended ones included: each owns its image.
type LiveSandboxLister interface {
	LiveSandboxRefs(ctx context.Context, workspaceIDs []string) (map[string]map[string]bool, error)
}

// TenantSandboxes is the LiveSandboxLister of a deployment: each workspace's
// list through its tenant key, the list the meter polls. A workspace with no
// tenant key has never had a sandbox through bex, so it has none listed.
type TenantSandboxes struct {
	Client *Client
	Keys   interface {
		ListSandboxTenantKeys(context.Context) ([]store.SandboxTenantKey, error)
	}
}

// LiveSandboxRefs implements LiveSandboxLister. Any failed list fails the
// whole answer: a workspace whose list is missing would look as if it had no
// sandbox.
func (t TenantSandboxes) LiveSandboxRefs(ctx context.Context, workspaceIDs []string) (map[string]map[string]bool, error) {
	keys, err := t.Keys.ListSandboxTenantKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tenant keys: %w", err)
	}
	keyOf := map[string]string{}
	for _, k := range keys {
		keyOf[k.WorkspaceID] = k.APIKey
	}
	live := map[string]map[string]bool{}
	for _, workspaceID := range workspaceIDs {
		live[workspaceID] = map[string]bool{}
		key, ok := keyOf[workspaceID]
		if !ok {
			continue
		}
		listed, err := t.Client.List(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("list the sandboxes of %s: %w", workspaceID, err)
		}
		for _, sb := range listed {
			live[workspaceID][sb.ID] = true
		}
	}
	return live, nil
}

// SandboxSweepMode is what a round does with a sandbox's rootfs image that no
// owner claims past the grace, in a workspace that exists (ADR130 D2).
type SandboxSweepMode string

const (
	// SandboxSweepReport counts, logs and exports it, and deletes nothing.
	SandboxSweepReport SandboxSweepMode = "report"
	// SandboxSweepDelete also deletes its tags, as for a deleted workspace.
	SandboxSweepDelete SandboxSweepMode = "delete"
)

// The kinds and owner states of bex_sandbox_registry_bytes (ADR130 D3).
const (
	registryKindRootfs   = "rootfs"
	registryKindSnapshot = "snapshot"
	registryKindImage    = "image"

	ownerStateOwned        = "owned"
	ownerStateUnownedGrace = "unowned_grace"
	ownerStateUnowned      = "unowned"
)

// orphanGrace is how old an unowned repository's newest image must be before a
// round counts it unowned: a sandbox being suspended has its image before its
// owner's row says so.
const orphanGrace = 24 * time.Hour

const (
	// orphanSweepInterval is how often a replica may start a round: the sweep
	// closes a gap that opens only when a workspace is deleted, so a few registry
	// calls every few hours are enough.
	orphanSweepInterval = 3 * time.Hour
	// orphanSweepTick is how often Run asks whether a round is due.
	orphanSweepTick = time.Minute

	// A round reads at most orphanCatalogPages pages of orphanCatalogPage
	// repositories and deletes the images of at most orphanMaxRepositories
	// repositories, within orphanSweepBudget; the rest wait for the next round.
	orphanCatalogPage     = 500
	orphanCatalogPages    = 20
	orphanMaxRepositories = 100
	orphanSweepBudget     = 2 * time.Minute

	// orphanMaxSharedFilesystemWorkspaces bounds the workspaces whose shared
	// filesystem data one round deletes; the rest wait for the next round.
	orphanMaxSharedFilesystemWorkspaces = 20
)

// OrphanSweeper deletes the images a deleted workspace left in the registry
// (w22/017): the repositories under `<prefix>/<ws>-sandbox/` of a workspace with
// no row in the tenants table. The workspace purge deletes a workspace's
// suspended sandboxes' images before the tenant row goes, but whatever it could
// not reach (an image committed after the purge, a workspace deleted before the
// purge existed, a delete that ended in the cascade) has no row naming it, so the
// registry's catalog is the only record. The sweep reads the catalog, takes the
// repositories under a workspace's sandbox namespace, asks which of those
// workspaces exist, and deletes the controller's and importer's tags of the rest
// with the reaper's credential.
//
// It deletes only inside the snapshot prefix and only under a namespace that
// parses as a workspace's; it never deletes for a workspace that exists, however
// far its own delete has got, or that is being created; and a failed catalog or
// workspace read ends the round with nothing deleted, because a lookup that
// fails would make every workspace look gone. It is bounded per round and
// paces itself per replica; replicas may sweep at the same time, a tag the
// other deleted first being success.
//
// It belongs to the control plane that owns the registry: with several control
// planes on one registry each would see the others' workspaces as gone, so the
// composition root runs it for the default identity only (ADR043 D9).
//
// A second, separate step does the same for the shared filesystem store
// (w6/m888 t006): it lists the workspaces the store holds data of and deletes
// the data of each that has no row, under the same rules: a failed list or
// workspace read deletes nothing, a workspace that exists or is being created
// is never touched, and a round deletes at most
// orphanMaxSharedFilesystemWorkspaces. Either step runs without the other.
// With Filesystems set, it also deletes, in a workspace that exists, the
// directory of each filesystem whose row a delete removed and whose purge did
// not finish (w8-routine/m986): the store lists the directories first and the
// rows are read after, and a row is always written before its directory, so a
// directory with no row is one a delete left. That deletion counts toward the
// same bound.
//
// With Owners and Live set, a round also attributes every repository under the
// snapshot namespace of a workspace that exists (ADR130 D2, w9/m1170): owned
// by a row or a listed sandbox, unowned within orphanGrace, or unowned. It
// exports the bytes of each (ADR130 D3) and names each unowned repository in
// its log. Only an unowned `<id>-sandbox` repository is ever deleted, and only
// in SandboxSweepDelete mode. A failed OpenSandbox, database or registry read
// ends that step with nothing exported and nothing deleted.
type OrphanSweeper struct {
	Reaper *RegistryReaper
	// SharedFilesystems is the shared filesystem store's agent; nil skips that
	// step.
	SharedFilesystems *SharedFilesystemAgent
	Workspaces        WorkspaceLookup
	// Filesystems lists a workspace's shared filesystem rows; nil leaves the
	// directories of existing workspaces alone. *store.PGStore satisfies it.
	Filesystems interface {
		SharedFilesystems(ctx context.Context, workspaceID string) ([]store.SharedFilesystem, error)
	}
	// Metrics, when set, counts the repositories reaped and the failures.
	Metrics *StorageMetrics
	// Owners and Live, both set, turn on the attribution of existing
	// workspaces' repositories; Sandboxes is what it does with an unowned
	// rootfs image (default SandboxSweepReport).
	Owners    RegistryOwnerLookup
	Live      LiveSandboxLister
	Sandboxes SandboxSweepMode
	// Interval is the pause between rounds on this replica (default
	// orphanSweepInterval).
	Interval time.Duration
	// Now is the clock (default time.Now).
	Now func() time.Time

	// The bounds, and the pace of Run's check, with the constants as defaults:
	// fields so the tests can shrink them.
	pageSize, maxPages, maxRepositories, maxSharedFilesystemWorkspaces int
	tick                                                               time.Duration

	mu   sync.Mutex
	last time.Time // when the last round started
}

func (s *OrphanSweeper) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *OrphanSweeper) interval() time.Duration {
	return cmp.Or(s.Interval, orphanSweepInterval)
}

// Run checks for a due round every orphanSweepTick until ctx ends, so the first
// round follows a minute after start and then one starts per interval.
func (s *OrphanSweeper) Run(ctx context.Context) {
	if s == nil {
		return
	}
	ticker := time.NewTicker(cmp.Or(s.tick, orphanSweepTick))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Sweep(ctx)
		}
	}
}

// due starts a round unless one started less than an interval ago. A round that
// fails counts as started: a registry that is down is not asked again at once.
func (s *OrphanSweeper) due() bool {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.last.IsZero() && now.Sub(s.last) < s.interval() {
		return false
	}
	s.last = now
	return true
}

// Sweep runs one round if one is due: the registry step, then the shared
// filesystem step, each on its own.
func (s *OrphanSweeper) Sweep(ctx context.Context) {
	if s == nil || s.Workspaces == nil || (s.Reaper == nil && s.SharedFilesystems == nil) || !s.due() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, orphanSweepBudget)
	defer cancel()
	if s.Reaper != nil {
		reaped, err := s.round(ctx)
		if err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: round skipped, nothing deleted: %v", err)
		}
		if reaped > 0 {
			log.Printf("sandbox orphan sweep: deleted the images of %d repositories of deleted workspaces", reaped)
		}
	}
	if s.SharedFilesystems != nil {
		deleted, err := s.sweepSharedFilesystems(ctx)
		if err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: shared filesystem step skipped, nothing deleted: %v", err)
		}
		if deleted > 0 {
			log.Printf("sandbox orphan sweep: deleted the shared filesystem data of %d deleted workspaces or filesystems", deleted)
		}
	}
}

// sweepSharedFilesystems deletes the store's data of every workspace it holds
// that has no row, the store's agent's list being the only record of data a
// deleted workspace left (a purge that failed before the cascade, a workspace
// deleted before the purge deleted it). An id that is not a workspace's is
// not this sweep's.
func (s *OrphanSweeper) sweepSharedFilesystems(ctx context.Context) (int, error) {
	listed, err := s.SharedFilesystems.ListWorkspaces(ctx)
	if err != nil {
		return 0, fmt.Errorf("list the store's workspaces: %w", err)
	}
	candidates := slices.DeleteFunc(listed, func(id string) bool { return !ids.Is(ids.Workspace, id) })
	if len(candidates) == 0 {
		return 0, nil
	}
	slices.Sort(candidates)
	candidates = slices.Compact(candidates)
	exist, err := s.Workspaces.ExistingWorkspaceIDs(ctx, candidates)
	if err != nil {
		return 0, fmt.Errorf("look up the workspaces: %w", err)
	}
	limit := cmp.Or(s.maxSharedFilesystemWorkspaces, orphanMaxSharedFilesystemWorkspaces)
	deleted, consecutive := 0, 0
	// done counts one deletion's outcome and reports whether the round ends:
	// at the bound, or after storageRegistryFailures failures in a row.
	done := func(err error, what string) bool {
		if err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: delete %s: %v", what, err)
			consecutive++
			return consecutive >= storageRegistryFailures
		}
		consecutive = 0
		deleted++
		log.Printf("sandbox orphan sweep: deleted %s", what)
		return deleted >= limit
	}
	for _, workspaceID := range candidates {
		if exist[workspaceID] {
			if s.Filesystems == nil {
				continue
			}
			orphans, err := s.deletedFilesystems(ctx, workspaceID)
			if err != nil {
				s.Metrics.orphanSweepFailed()
				log.Printf("sandbox orphan sweep: shared filesystems of %s skipped, nothing deleted: %v", workspaceID, err)
				continue
			}
			for _, id := range orphans {
				if done(s.SharedFilesystems.Delete(ctx, workspaceID, id), "the data of deleted shared filesystem "+id+" of "+workspaceID) {
					return deleted, nil
				}
			}
			continue
		}
		if done(s.SharedFilesystems.DeleteWorkspace(ctx, workspaceID), "the shared filesystems of "+workspaceID+" (the workspace no longer exists)") {
			return deleted, nil
		}
	}
	return deleted, nil
}

// deletedFilesystems are the filesystems of an existing workspace that the
// store holds a directory of and that have no row: the store is read first,
// the rows after.
func (s *OrphanSweeper) deletedFilesystems(ctx context.Context, workspaceID string) ([]string, error) {
	held, err := s.SharedFilesystems.Filesystems(ctx, workspaceID)
	if err != nil || len(held) == 0 {
		return nil, err
	}
	rows, err := s.Filesystems.SharedFilesystems(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list the shared filesystems of %s: %w", workspaceID, err)
	}
	return slices.DeleteFunc(held, func(id string) bool {
		return !ids.Is(ids.SharedFilesystem, id) || slices.ContainsFunc(rows, func(fs store.SharedFilesystem) bool { return fs.ID == id })
	}), nil
}

// orphanRepository is a repository under a workspace's sandbox namespace.
type orphanRepository struct{ repo, workspaceID string }

func (s *OrphanSweeper) round(ctx context.Context) (int, error) {
	catalog, err := s.readCatalog(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the catalog: %w", err)
	}
	candidates := s.Reaper.sandboxRepositories(catalog)
	if len(candidates) == 0 {
		if s.attributes() {
			s.Metrics.setRegistryBytes(nil) // nothing under the prefix holds a byte
		}
		return 0, nil
	}
	var workspaceIDs []string
	for _, c := range candidates {
		workspaceIDs = append(workspaceIDs, c.workspaceID)
	}
	slices.Sort(workspaceIDs)
	exist, err := s.Workspaces.ExistingWorkspaceIDs(ctx, slices.Compact(workspaceIDs))
	if err != nil {
		return 0, fmt.Errorf("look up the workspaces: %w", err)
	}
	reaped := s.reapGone(ctx, candidates, exist)
	if s.attributes() {
		if err := s.attribute(ctx, candidates, exist); err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: existing workspaces' repositories not attributed, nothing reported or deleted: %v", err)
		}
	}
	return reaped, nil
}

// reapGone deletes the images of the repositories of workspaces that are gone,
// within the round's bounds, and reports how many repositories it emptied.
func (s *OrphanSweeper) reapGone(ctx context.Context, candidates []orphanRepository, exist map[string]bool) int {
	reaped, consecutive := 0, 0
	for _, c := range candidates {
		if exist[c.workspaceID] {
			continue
		}
		deleted, err := s.Reaper.deleteTags(ctx, c.repo, ownsOrphanTag)
		if err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: delete the images of %s (workspace %s is gone): %v", c.repo, c.workspaceID, err)
			if consecutive++; consecutive >= storageRegistryFailures {
				return reaped
			}
			continue
		}
		consecutive = 0
		if deleted == 0 {
			continue // emptied already: the catalog may still list it
		}
		reaped++
		s.Metrics.orphanRepositoryReaped()
		log.Printf("sandbox orphan sweep: deleted %d image tags of %s (workspace %s no longer exists)", deleted, c.repo, c.workspaceID)
		if reaped >= cmp.Or(s.maxRepositories, orphanMaxRepositories) {
			return reaped
		}
	}
	return reaped
}

// attributes reports whether a round also attributes existing workspaces'
// repositories.
func (s *OrphanSweeper) attributes() bool { return s.Owners != nil && s.Live != nil }

// attributedRepository is a repository of a workspace that exists, by its kind
// and the id its owner's row would name.
type attributedRepository struct {
	orphanRepository
	kind, id string
	bytes    int64
	newest   time.Time // the newest image's creation; zero when unknown
}

// attribute classifies every repository under the namespace of a workspace that
// exists by ADR130 D1's owners, exports the bytes by kind and owner state, logs
// each unowned one, and in SandboxSweepDelete mode deletes the tags of each
// unowned rootfs image. Every read comes first: a failed one returns before
// anything is exported or deleted.
func (s *OrphanSweeper) attribute(ctx context.Context, candidates []orphanRepository, exist map[string]bool) error {
	byWorkspace := map[string][]*attributedRepository{}
	var workspaceIDs []string
	for _, c := range candidates {
		if !exist[c.workspaceID] {
			continue
		}
		kind, id, ok := s.Reaper.registryObject(c.repo, c.workspaceID)
		if !ok {
			continue // not a shape bex writes: never this sweep's
		}
		if byWorkspace[c.workspaceID] == nil {
			workspaceIDs = append(workspaceIDs, c.workspaceID)
		}
		byWorkspace[c.workspaceID] = append(byWorkspace[c.workspaceID], &attributedRepository{orphanRepository: c, kind: kind, id: id})
	}
	live, err := s.Live.LiveSandboxRefs(ctx, workspaceIDs)
	if err != nil {
		return fmt.Errorf("list live sandboxes: %w", err)
	}
	bytes := map[string]map[string]int64{}
	counts := map[string]int{}
	var unowned []*attributedRepository
	var unownedBytes int64
	for _, workspaceID := range workspaceIDs {
		repos := byWorkspace[workspaceID]
		var objects store.SandboxRegistryObjects
		for _, r := range repos {
			switch r.kind {
			case registryKindRootfs:
				objects.Rootfs = append(objects.Rootfs, r.id)
			case registryKindSnapshot:
				objects.Snapshots = append(objects.Snapshots, r.id)
			case registryKindImage:
				objects.Images = append(objects.Images, r.id)
			}
		}
		owned, err := s.Owners.SandboxRegistryOwners(ctx, workspaceID, objects)
		if err != nil {
			return fmt.Errorf("look up the owners in %s: %w", workspaceID, err)
		}
		claimed := map[string]bool{}
		for kind, ids := range map[string][]string{registryKindRootfs: owned.Rootfs, registryKindSnapshot: owned.Snapshots, registryKindImage: owned.Images} {
			for _, id := range ids {
				claimed[kind+"/"+id] = true
			}
		}
		for _, r := range repos {
			var tagged bool
			r.bytes, r.newest, tagged, err = s.Reaper.repositoryUsage(ctx, r.repo)
			if err != nil {
				return fmt.Errorf("read %s: %w", r.repo, err)
			}
			if !tagged {
				continue // emptied: Zot lists it until its GC, and it holds nothing
			}
			state := ownerStateUnowned
			switch {
			case claimed[r.kind+"/"+r.id] || (r.kind == registryKindRootfs && live[workspaceID][r.id]):
				state = ownerStateOwned
			case r.newest.IsZero() || s.now().Sub(r.newest) <= orphanGrace:
				state = ownerStateUnownedGrace
			}
			if bytes[r.kind] == nil {
				bytes[r.kind] = map[string]int64{}
			}
			bytes[r.kind][state] += r.bytes
			counts[state]++
			if state == ownerStateUnowned {
				unowned = append(unowned, r)
				unownedBytes += r.bytes
			}
		}
	}
	s.Metrics.setRegistryBytes(bytes)
	log.Printf("sandbox orphan sweep: existing workspaces' repositories: %d owned, %d unowned within the grace, %d unowned (%d bytes)",
		counts[ownerStateOwned], counts[ownerStateUnownedGrace], counts[ownerStateUnowned], unownedBytes)
	deleting := s.Sandboxes == SandboxSweepDelete
	reaped, consecutive := 0, 0
	for _, r := range unowned {
		if !deleting || r.kind != registryKindRootfs || reaped >= cmp.Or(s.maxRepositories, orphanMaxRepositories) {
			log.Printf("sandbox orphan sweep: %s has no owner (%s, %d bytes, newest image %s): reported", r.repo, r.kind, r.bytes, r.newest.Format(time.RFC3339))
			continue
		}
		deleted, err := s.Reaper.deleteTags(ctx, r.repo, ownsOrphanTag)
		if err != nil {
			s.Metrics.orphanSweepFailed()
			log.Printf("sandbox orphan sweep: delete the images of %s (no owner): %v", r.repo, err)
			if consecutive++; consecutive >= storageRegistryFailures {
				return nil
			}
			continue
		}
		consecutive = 0
		if deleted > 0 {
			reaped++
			s.Metrics.orphanRepositoryReaped()
			log.Printf("sandbox orphan sweep: deleted %d image tags of %s (no owner, %d bytes)", deleted, r.repo, r.bytes)
		}
	}
	return nil
}

// registryObject is the kind of a repository of the namespace of workspaceID,
// and the id its owner's row names: `<id>-<container>` is a sandbox's rootfs,
// `snapshots/<id>` a snapshot's image and `images/<id>` an image. Anything else
// is not a shape bex writes.
func (r *RegistryConfig) registryObject(repo, workspaceID string) (kind, id string, ok bool) {
	name, found := strings.CutPrefix(repo, r.namespacePath(workspaceID)+"/")
	if !found {
		return "", "", false
	}
	if id, found := strings.CutPrefix(name, strings.TrimPrefix(snapshotsSegment, "/")); found && !strings.Contains(id, "/") && id != "" {
		return registryKindSnapshot, id, true
	}
	if id, found := strings.CutPrefix(name, strings.TrimPrefix(imagesSegment, "/")); found && !strings.Contains(id, "/") && id != "" {
		return registryKindImage, id, true
	}
	if ref, found := strings.CutSuffix(name, "-"+r.container()); found && registryRef.MatchString(ref) {
		return registryKindRootfs, ref, true
	}
	return "", "", false
}

// readCatalog reads the registry's repositories page by page, all of them before
// any is deleted so that no page boundary is a repository this sweep has just
// emptied.
func (s *OrphanSweeper) readCatalog(ctx context.Context) ([]string, error) {
	pageSize := cmp.Or(s.pageSize, orphanCatalogPage)
	var all []string
	last := ""
	for range cmp.Or(s.maxPages, orphanCatalogPages) {
		page, err := s.Reaper.catalog(ctx, last, pageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < pageSize {
			return all, nil
		}
		last = page[len(page)-1]
	}
	log.Printf("sandbox orphan sweep: the catalog holds more than %d repositories; those past them are not swept", len(all))
	return all, nil
}

// ownsOrphanTag is the tags the sweep deletes: the controller's snapshot tags
// (a suspend's and a snapshot capture's, pending or not), the importer's two
// image tags, a sandbox snapshot's and a repository snapshot re-based onto a newer
// agent image's (ADR111 D4), everything bex writes under a namespace.
func ownsOrphanTag(tag string) bool {
	saved := strings.TrimPrefix(tag, pendingTagPrefix)
	return snapshotTag.MatchString(saved) || publicCommitTag.MatchString(saved) || tag == imageTag || tag == rootImageTag || tag == snapshotImageTag ||
		rebasedTagPattern.MatchString(tag)
}

// sandboxRepositories picks, in catalog order and without repeats, the
// repositories of the form `<prefix>/<ws>-sandbox/<name>` whose `<ws>` is a
// workspace id; anything else is not this sweep's to delete.
func (r *RegistryConfig) sandboxRepositories(catalog []string) []orphanRepository {
	prefix := r.Prefix
	if prefix == "" {
		prefix = DefaultSnapshotRepoPrefix
	}
	var out []orphanRepository
	seen := map[string]bool{}
	for _, repo := range catalog {
		rest, ok := strings.CutPrefix(repo, prefix+"/")
		if !ok || seen[repo] {
			continue
		}
		namespace, name, ok := strings.Cut(rest, "/")
		if !ok || name == "" {
			continue
		}
		workspaceID, ok := store.WorkspaceOfSandboxNamespace(namespace)
		if !ok {
			continue
		}
		seen[repo] = true
		out = append(out, orphanRepository{repo: repo, workspaceID: workspaceID})
	}
	return out
}

// catalog lists up to n repositories that follow last in the registry's order
// (last "" starts at the first): the distribution API's `_catalog`, which Zot
// limits to the repositories the credential may read.
func (r *RegistryConfig) catalog(ctx context.Context, last string, n int) ([]string, error) {
	query := url.Values{"n": {strconv.Itoa(n)}}
	if last != "" {
		query.Set("last", last)
	}
	body, _, err := r.get(ctx, "/v2/_catalog?"+query.Encode(), "")
	if err != nil {
		return nil, err
	}
	var page struct {
		Repositories []string `json:"repositories"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("registry catalog: bad response")
	}
	return page.Repositories, nil
}
