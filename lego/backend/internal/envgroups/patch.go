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

package envgroups

import (
	"context"
	"errors"
	"log"
	"maps"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type SaveMode string

const (
	SaveModeOnly    SaveMode = "save_only"
	SaveModeDeploy  SaveMode = "deploy"
	SaveModeRebuild SaveMode = "rebuild"
)

type EnvVarPatch = core.EnvVarPatch
type SecretFilePatch = core.SecretFilePatch

// EnvironmentPatch is one sparse, opaque-preserving Environment Group draft
// commit. ExpectedRevision is the group-level token returned by list/get.
type EnvironmentPatch struct {
	EnvVars          []EnvVarPatch     `json:"envVars,omitempty"`
	SecretFiles      []SecretFilePatch `json:"secretFiles,omitempty"`
	SaveMode         SaveMode          `json:"saveMode"`
	ExpectedRevision *string           `json:"expectedRevision,omitempty"`
}

// EnvironmentPatchResult never includes values or file contents. A source
// commit remains successful when one or more later service actions fail; those
// ids are explicit so the client can retry an empty patch at Revision.
type EnvironmentPatchResult struct {
	EnvVarKeys         []string `json:"envVarKeys"`
	SecretFileNames    []string `json:"secretFileNames"`
	Revision           string   `json:"revision"`
	AffectedServiceIDs []string `json:"affectedServiceIds"`
	FailedServiceIDs   []string `json:"failedServiceIds"`
	// PendingServiceIDs are linked services the write deliberately did NOT
	// deploy because their Auto-Deploy is off (Render's documented gate). Their
	// copy of the group is current — the group's Secret is shared — but they
	// keep serving their existing release until their owner deploys them. This
	// is a subset of AffectedServiceIDs, and NOT a failure: unlike
	// FailedServiceIDs it must not be retried, so RolledOut stays true.
	PendingServiceIDs []string `json:"pendingServiceIds,omitempty"`
	RolledOut         bool     `json:"rolledOut"`
	// RolloutError says why a deploy or rebuild the save asked for did not
	// start: the first refusal with a public message among FailedServiceIDs,
	// in link order (billing, a deploy in flight, …). Render's group save
	// warns "We weren't able to trigger one or more deploys. <reason>"
	// (w4/801). Empty when every one started, or when no refusal had a
	// public message; an internal failure is logged instead.
	RolloutError string `json:"rolloutError,omitempty"`

	// stored is whether the save wrote a map (never serialized). A save that
	// stored nothing still rolls when it is PatchEnvironment's, the request that
	// retries a failed rollout; the single-item verbs roll only a write that
	// stored something (rollIfStored).
	stored bool
	// vars and files are what the save did to each map, for its audit rows
	// (never serialized).
	vars, files core.EnvVarChanges
}

// groupRollout names the linked services a group write did not deploy, as
// EnvironmentPatchResult does. The verbs that write one item, replace the
// variables or delete the group answer that item or nothing, the shape REST
// (Render's) and GraphQL keep; the MCP tools add this to it.
type groupRollout struct {
	PendingServiceIDs []string `json:"pendingServiceIds,omitempty" jsonschema:"linked services that take the change at their next deploy"`
	FailedServiceIDs  []string `json:"failedServiceIds,omitempty" jsonschema:"linked services whose deploy did not start"`
	RolloutError      string   `json:"rolloutError,omitempty" jsonschema:"why the deploy of a service in failedServiceIds was refused"`
}

type groupRolloutKey struct{}

// withGroupRollout gives ctx a slot that a group write made under it fills. It
// stays empty when every linked service deploys, and when the write changed
// nothing.
func withGroupRollout(ctx context.Context) (context.Context, *groupRollout) {
	rolled := new(groupRollout)
	return context.WithValue(ctx, groupRolloutKey{}, rolled), rolled
}

// groupRolloutOf is withGroupRollout's slot, or one nobody reads.
func groupRolloutOf(ctx context.Context) *groupRollout {
	if rolled, ok := ctx.Value(groupRolloutKey{}).(*groupRollout); ok {
		return rolled
	}
	return new(groupRollout)
}

func envGroupRevisionConflict() error {
	return core.NewConflictError(
		"ENV_GROUP_REVISION_CONFLICT",
		"the environment group changed; refresh it before saving again",
		nil,
	)
}

func envGroupRevisionInvalid() error {
	return core.NewBadRequestError(
		"ENV_GROUP_REVISION_INVALID",
		"expectedRevision is invalid",
		nil,
	)
}

func envGroupUpdateRestored() error {
	return core.NewConflictError(
		"ENV_GROUP_UPDATE_RESTORED",
		"the environment group update failed and its previous state was restored",
		nil,
	)
}

func envGroupRestorationFailed() error {
	return core.NewConflictError(
		core.CodeEnvGroupRestorationFailed,
		"the environment group update failed and could not be safely restored; an operator must repair it",
		nil,
	)
}

// groupPatchTxn is one claimed save: the group as claimed, its operation and
// claim version, and what compensation needs to restore.
type groupPatchTxn struct {
	g            store.EnvGroup
	op           store.EnvGroupOp
	claimVersion int64
	prior        groupContents
	projections  [2]*coreSecret // indexed by contentSlot
}

// coreSecret is the minimal projection snapshot compensation needs. Keeping a
// copy of the Kubernetes object also preserves metadata set outside this feature.
type coreSecret struct{ object *corev1.Secret }

// PatchEnvironment applies one group draft. The group's row serializes the two
// OpenBao maps and their two Kubernetes projections across API replicas: a save
// claims the row's content version busy, writes, and releases it with the next
// generation, so a file-only update takes part in the same revision protocol.
//
// A save that changes nothing still rolls the linked services in deploy and
// rebuild modes: the empty patch is how a failed rollout is retried. The
// single-item verbs roll only a write that changed the group (putEnvironmentAuthorized).
func (s *Service) PatchEnvironment(ctx context.Context, gid string, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	// Refuse a deploying/rebuilding group patch for a scoped API key lacking
	// deploys.run before reading or mutating group contents or rolling linked
	// services (w34-routine/078).
	if patch.SaveMode == SaveModeDeploy || patch.SaveMode == SaveModeRebuild {
		if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
			return EnvironmentPatchResult{}, err
		}
	}
	g, err := s.authorizeGroup(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, gid)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	if err := s.requireValuesAdmin(ctx, g); err != nil {
		return EnvironmentPatchResult{}, err
	}
	result, err := s.commitEnvironment(ctx, g, s.requireValuesAdmin, patch)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	rolled, err := s.rollGroupPatch(ctx, g.ID, patch.SaveMode, result, store.TriggerConfigChange)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	if result.stored {
		s.recordGroupContents(ctx, g, result.vars, result.files)
	} else if len(rolled.AffectedServiceIDs) > 0 {
		// The empty save that retries a rollout: no variable changed, so it
		// keeps bex's own name.
		s.recordGroupWrite(ctx, "envgroups.PatchEnvironment", g)
	}
	// A caller not shown the group's names (one who may set its values but not
	// read them) learns only the names it sent, and no revision (w36/006).
	if !s.namesShown(ctx)(baseView(g)) {
		rolled.EnvVarKeys, rolled.SecretFileNames = core.PatchedNamesOnly(rolled.EnvVarKeys, rolled.SecretFileNames, patch.EnvVars, patch.SecretFiles)
		rolled.Revision = ""
	}
	return rolled, nil
}

// putEnvironmentAuthorized is the save of the single-item verbs (a variable or
// a file written or deleted), with its audit rows. Unlike PatchEnvironment it
// rolls the linked services only when the write stored something new (w21/111):
// Render's trigger is a change to the group, and a write of what the group
// already holds is none. The retry of a failed rollout is PatchEnvironment's
// empty patch.
func (s *Service) putEnvironmentAuthorized(ctx context.Context, g store.EnvGroup, patch EnvironmentPatch) error {
	result, err := s.commitEnvironment(ctx, g, s.authorizeItemWrite, patch)
	if err != nil {
		return err
	}
	if err := s.rollIfStored(ctx, g.ID, patch.SaveMode, result); err != nil {
		return err
	}
	s.recordGroupContents(ctx, g, result.vars.Replaced(), result.files.Replaced())
	return nil
}

// rollIfStored rolls the linked services of a write that owes a rollout only
// when it changed the group: a save that stored nothing opens no deploy on any
// of them. It fills withGroupRollout's slot.
func (s *Service) rollIfStored(ctx context.Context, gid string, mode SaveMode, result EnvironmentPatchResult) error {
	if !result.stored {
		return nil
	}
	rolled, err := s.rollGroupPatch(ctx, gid, mode, result, store.TriggerConfigChange)
	*groupRolloutOf(ctx) = groupRollout{
		PendingServiceIDs: rolled.PendingServiceIDs, FailedServiceIDs: rolled.FailedServiceIDs, RolloutError: rolled.RolloutError,
	}
	return err
}

// commitEnvironment writes one patch under the group's content lock, before any
// service is rolled. recheck is the check the caller passed on g.
func (s *Service) commitEnvironment(ctx context.Context, g store.EnvGroup, recheck groupCheck, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	var result EnvironmentPatchResult
	err := s.withGroupContent(ctx, g.ID, recheck, func(ctx context.Context, fresh store.EnvGroup) error {
		var err error
		result, err = s.patchContents(ctx, fresh, patch)
		return err
	})
	return result, err
}

// patchContents runs with the group's session lock held; unrelated rollout SQL
// happens after releasing it, so a one-connection pool cannot deadlock.
func (s *Service) patchContents(ctx context.Context, g store.EnvGroup, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	if patch.SaveMode != SaveModeOnly && patch.SaveMode != SaveModeDeploy && patch.SaveMode != SaveModeRebuild {
		return EnvironmentPatchResult{}, core.NewBadRequestError(
			"ENV_GROUP_SAVE_MODE_INVALID",
			"saveMode must be save_only, deploy, or rebuild",
			nil,
		)
	}
	if patch.ExpectedRevision != nil {
		expected, decodeErr := decodeEnvGroupRevision(*patch.ExpectedRevision)
		if decodeErr != nil {
			return EnvironmentPatchResult{}, envGroupRevisionInvalid()
		}
		if expected != g.Content.Generation {
			return EnvironmentPatchResult{}, envGroupRevisionConflict()
		}
	}
	// Preflight the complete merged maps before claiming the revision, so quota
	// failures never leave a busy group behind and are independent of which
	// patch form was used.
	prior, err := s.readGroupContents(ctx, g)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	return s.patchContentsFromSnapshot(ctx, g, prior, patch)
}

// All content decisions use the one snapshot loaded under the session lock.
func (s *Service) patchContentsFromSnapshot(ctx context.Context, g store.EnvGroup, prior groupContents, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	gid, generation := g.ID, g.Content.Generation
	next := groupContents{env: core.CloneStringMap(prior.env), files: core.CloneStringMap(prior.files)}
	if err := core.ApplyEnvVarPatch(next.env, patch.EnvVars); err != nil {
		return EnvironmentPatchResult{}, err
	}
	if err := core.ApplySecretFilePatch(next.files, patch.SecretFiles); err != nil {
		return EnvironmentPatchResult{}, err
	}
	// Same rule the service batch patch got in w1/m147: a group already over the
	// cap can shrink but not grow. Checking the patched map alone refused the
	// delete-only patch that is the only way back under the cap.
	if err := secrets.ValidatePatchEnvMapQuota(prior.env, next.env); err != nil {
		return EnvironmentPatchResult{}, err
	}
	if err := secrets.ValidatePatchFilesMapQuota(prior.files, next.files); err != nil {
		return EnvironmentPatchResult{}, err
	}
	op := store.EnvGroupOp{Kind: opKindPatch, EnvChanged: !maps.Equal(prior.env, next.env), FilesChanged: !maps.Equal(prior.files, next.files)}
	if op.EnvChanged || op.FilesChanged {
		// A save that changes nothing (the empty patch that retries a rollout
		// included) has nothing to serialize and goes straight to the rollout.
		var err error
		if generation, err = s.saveContents(ctx, g, op, prior, next); err != nil {
			return EnvironmentPatchResult{}, err
		}
	}

	// The links to roll are the ones the group holds now.
	if current, err := s.readGroup(ctx, gid); err == nil {
		g = current
	}
	// An empty list is a JSON array, never null.
	result := EnvironmentPatchResult{
		EnvVarKeys:         core.SortedKeys(next.env),
		SecretFileNames:    core.SortedKeys(next.files),
		Revision:           encodeEnvGroupRevision(generation),
		AffectedServiceIDs: append([]string{}, g.ServiceLinks...),
		FailedServiceIDs:   []string{},
		stored:             op.EnvChanged || op.FilesChanged,
		vars:               core.DiffEnvVars(prior.env, next.env),
		files:              core.DiffEnvVars(prior.files, next.files),
	}
	return result, nil
}

// rollGroupPatch rolls the services a content save affected, recording each
// deploy with trigger.
func (s *Service) rollGroupPatch(ctx context.Context, gid string, mode SaveMode, result EnvironmentPatchResult, trigger string) (EnvironmentPatchResult, error) {
	if mode == SaveModeOnly || len(result.AffectedServiceIDs) == 0 {
		return result, nil
	}
	// Roll (or rebuild) every currently-linked service. A service that no longer
	// exists (core.ErrNotFound from rollLink's GetApp or RebuildService's own
	// AuthorizeApp) is NOT a rollout failure: it can never be retried into
	// existence, so counting it against FailedServiceIDs would pin a permanent,
	// un-retryable failure on the group and make RolledOut false forever —
	// breaking ADR006's "rollout-only failures are retryable" guarantee. It is
	// dropped from both the reported affected set and the group's persisted links
	// (self-heal below), leaving only real, still-existing services — a genuine
	// failure on one of those stays in FailedServiceIDs and retryable, unchanged.
	affected := make([]string, 0, len(result.AffectedServiceIDs))
	var stale []string
	for _, serviceID := range result.AffectedServiceIDs {
		skipped, actionErr := s.rollLink(ctx, gid, serviceID, mode, trigger)
		if errors.Is(actionErr, core.ErrServiceReplaced) || apierrors.IsNotFound(actionErr) {
			// Deleted, or deleted and recreated, since its read: judge the
			// link again against the App now at serviceID (w5/158).
			skipped, actionErr = s.rollLink(ctx, gid, serviceID, mode, trigger)
		}
		if errors.Is(actionErr, core.ErrNotFound) {
			stale = append(stale, serviceID)
			continue
		}
		affected = append(affected, serviceID)
		if skipped {
			result.PendingServiceIDs = append(result.PendingServiceIDs, serviceID)
		}
		if actionErr != nil {
			result.FailedServiceIDs = append(result.FailedServiceIDs, serviceID)
			// Redacted like any API error (core.IsPublicError), as a service's
			// own rebuild save is (w4/801).
			if !core.IsPublicError(actionErr) {
				log.Printf("envgroups: roll %s after a save of group %s: %v", serviceID, gid, actionErr)
			} else if result.RolloutError == "" {
				result.RolloutError = actionErr.Error()
			}
		}
	}
	result.AffectedServiceIDs = affected
	result.RolledOut = len(result.FailedServiceIDs) == 0
	s.pruneStaleLinks(ctx, gid, stale)
	return result, nil
}

// saveContents is the claimed part of a save that changes content: record the
// operation, claim the group, write each changed map and its projection, and
// release at the next generation. It returns that generation.
func (s *Service) saveContents(ctx context.Context, g store.EnvGroup, op store.EnvGroupOp, prior, next groupContents) (uint64, error) {
	gid, workspace := g.ID, g.TenantID
	opID, err := newGroupOpID()
	if err != nil {
		return 0, core.ErrSecretsUnavailable
	}
	op.ID = opID
	claimVersion, err := s.claimContent(ctx, g, op)
	if err != nil {
		return 0, err
	}
	txn := groupPatchTxn{g: g, op: op, claimVersion: claimVersion, prior: prior}
	if err := s.preparePatchOperation(ctx, op, workspace, gid, prior, next); err != nil {
		return 0, s.abortGroupPatch(ctx, txn, false)
	}
	sides := []struct {
		changed bool
		slot    contentSlot
		data    map[string]string
		phase   string
	}{
		{op.EnvChanged, envSlot, next.env, opPhaseEnvWritten},
		{op.FilesChanged, filesSlot, next.files, opPhaseFilesWritten},
	}
	// Snapshot every projection this save replaces before writing any, so a
	// failure at any later step can restore all of them.
	for _, side := range sides {
		if !side.changed {
			continue
		}
		if txn.projections[side.slot], err = s.snapshotGroupSecret(ctx, workspace, side.slot.secret(gid)); err != nil {
			return 0, s.abortGroupPatch(ctx, txn, false)
		}
	}
	for _, side := range sides {
		if !side.changed {
			continue
		}
		if err := s.advanceOpPhase(ctx, gid, opID, side.phase); err != nil {
			return 0, s.abortGroupPatch(ctx, txn, true)
		}
		if err := s.writeSlot(ctx, workspace, gid, side.slot, side.data); err != nil {
			return 0, s.abortGroupPatch(ctx, txn, true)
		}
	}
	if !op.FilesChanged {
		// Past env, files_written is the phase recovery finalizes from.
		if err := s.advanceOpPhase(ctx, gid, opID, opPhaseFilesWritten); err != nil {
			return 0, s.abortGroupPatch(ctx, txn, true)
		}
	}
	release := s.commit(next)
	release.RetainOperation = true
	ctx, cancel := groupCleanupContext(ctx)
	defer cancel()
	if err := s.releaseContent(ctx, gid, claimVersion, release); err != nil {
		return 0, envGroupRestorationFailed()
	}
	s.tryOperationCleanup(ctx, gid)
	return g.Content.Generation + 1, nil
}

// rollLink rolls (or rebuilds) the service one link names. A service that is
// gone, or no longer mounts the group, answers core.ErrNotFound.
func (s *Service) rollLink(ctx context.Context, gid, serviceID string, saveMode SaveMode, trigger string) (skipped bool, err error) {
	// The id comes from the group's own link set, which may name a build
	// source (w2/m254).
	a, err := s.GetApp(core.WithBuildSources(ctx), core.RelCanCreate, serviceID)
	if err != nil {
		return false, err
	}
	if !mountsGroup(a, gid) {
		return false, core.ErrNotFound
	}
	// A build source reads the group at its next build, which is triggered
	// separately: a group save (rebuild included) never builds it (Render).
	if core.IsBuildSource(a) {
		return true, nil
	}
	// A suspended service deploys nothing, so a deploying group save leaves it
	// pending for its next deploy, like an Auto-Deploy-off service, instead of
	// filing a deploy the reconciler would cancel (w4/m234).
	if a.Spec.Suspended {
		return true, nil
	}
	// Render: "If you make changes to an environment group (including
	// deleting it), Render kicks off a new deploy for every linked service
	// that has autodeploys enabled". That holds for "Save, rebuild, and
	// deploy" too: a service whose owner turned Auto-Deploy off takes the
	// group's values at its next deploy (w4/m740).
	if autoDeployGated(a) {
		return true, nil
	}
	if saveMode == SaveModeRebuild && buildable(a) {
		_, err := s.rebuildLinked(ctx, a)
		return false, err
	}
	return s.rollOne(ctx, a, s.now(), trigger)
}

// pruneStaleLinks removes stale links from the group's persisted link set:
// since-deleted services, and entries answering for a service that does not
// mount the group (both surfaced as core.ErrNotFound while rolling). It runs
// after the content commit has already succeeded and the revision was
// released, so it is best-effort self-heal: a failure to persist the pruned
// set must never turn a successful rollout into an error response — the write
// error is swallowed and the next patch re-discovers and re-prunes. Removals
// apply to the *current* link set so a concurrently added valid link is
// preserved (w4/m97).
func (s *Service) pruneStaleLinks(ctx context.Context, gid string, stale []string) {
	if len(stale) == 0 {
		return
	}
	_ = s.dropLinks(context.WithoutCancel(ctx), gid, stale...)
}

func (s *Service) snapshotGroupSecret(ctx context.Context, workspace, name string) (*coreSecret, error) {
	secret := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: s.envGroupNamespace(workspace), Name: name}, secret)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &coreSecret{object: secret.DeepCopy()}, nil
}

func (s *Service) restoreGroupSecret(ctx context.Context, workspace, name string, backup *coreSecret) error {
	if backup == nil {
		return s.deleteSecret(ctx, workspace, name)
	}
	secret := backup.object.DeepCopy()
	current := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKeyFromObject(secret), current)
	if apierrors.IsNotFound(err) {
		secret.ResourceVersion = ""
		return s.Client.Create(ctx, secret)
	}
	if err != nil {
		return err
	}
	secret.ResourceVersion = current.ResourceVersion
	return s.Client.Update(ctx, secret)
}

// abortGroupPatch undoes a save that failed after its claim. Only the content
// maps and projections are this save's to restore: a concurrent rename, link
// or move committed on the row meanwhile survives (w4/m97). A failed restore
// leaves the group repair_required with its operation, which recovery retries.
func (s *Service) abortGroupPatch(ctx context.Context, txn groupPatchTxn, restore bool) error {
	ctx, cancel := groupCleanupContext(ctx)
	defer cancel()
	workspace, gid := txn.g.TenantID, txn.g.ID
	var restoreErr error
	if restore {
		var restoreErrors []error
		for slot, changed := range [2]bool{txn.op.EnvChanged, txn.op.FilesChanged} {
			if !changed {
				continue
			}
			slot := contentSlot(slot)
			prior := txn.prior.env
			if slot == filesSlot {
				prior = txn.prior.files
			}
			restoreErrors = append(restoreErrors,
				s.storeMap(ctx, workspace, slot.path(gid), prior),
				s.restoreGroupSecret(ctx, workspace, slot.secret(gid), txn.projections[slot]),
			)
		}
		restoreErr = errors.Join(restoreErrors...)
	}
	releaseErr := s.releaseContent(ctx, gid, txn.claimVersion, store.EnvGroupRelease{RepairRequired: restoreErr != nil, RetainOperation: restoreErr == nil})
	if restoreErr != nil || releaseErr != nil {
		return envGroupRestorationFailed()
	}
	s.tryOperationCleanup(ctx, gid)
	return envGroupUpdateRestored()
}
