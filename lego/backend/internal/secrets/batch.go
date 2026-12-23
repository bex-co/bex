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

package secrets

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// SaveMode controls whether a coherent environment patch only updates stored
// and projected configuration, also rolls the service once, or also rebuilds
// it from source. The rebuild is composed by the deploys feature after a
// successful save (Service.RebuildService), so it is recorded as the
// configuration change that caused it rather than a Manual Deploy (w4/347).
type SaveMode string

const (
	SaveModeOnly    SaveMode = "save_only"
	SaveModeDeploy  SaveMode = "deploy"
	SaveModeRebuild SaveMode = "rebuild"
)

// EnvVarPatch is one explicit mutation in a service environment draft. Omitted
// keys are preserved without being read by or returned to the caller.
type EnvVarPatch = core.EnvVarPatch

// SecretFilePatch is one explicit secret-file mutation. Omitted files are
// preserved, and contents never appear in PatchEnvironment's result.
type SecretFilePatch = core.SecretFilePatch

// EnvironmentPatch applies env-var and secret-file changes as one logical save.
type EnvironmentPatch struct {
	EnvVars             []EnvVarPatch     `json:"envVars,omitempty"`
	SecretFiles         []SecretFilePatch `json:"secretFiles,omitempty"`
	SaveMode            SaveMode          `json:"saveMode"`
	ExpectedEnvRevision *string           `json:"expectedEnvRevision,omitempty"`
	// Replace drops every stored variable the patch does not set, inside the
	// same CAS write (Render's replace-all, as SetEnvVars). Not on the wire:
	// only Render's MCP update_environment_variables asks for it.
	Replace bool `json:"-"`
	// clampNonBuildableRebuild is set only by Render's MCP
	// update_environment_variables tool (which exposes deploy: bool, not
	// saveMode): a non-buildable service (image-backed or build-source-linked)
	// deploys its served artifact via SaveModeDeploy instead of failing with
	// 400 or calling RebuildService (which would wipe imageUrl overrides,
	// w36/m835 t002).
	clampNonBuildableRebuild bool
}

// EnvironmentPatchResult contains names and an opaque revision, never secret material.
type EnvironmentPatchResult struct {
	EnvVarKeys      []string `json:"envVarKeys"`
	SecretFileNames []string `json:"secretFileNames"`
	RolledOut       bool     `json:"rolledOut"`
	// RolloutError says why a rebuild save's rebuild did not start (billing,
	// a deleting service, …). The save itself stands and RolledOut is false;
	// the caller retries with an empty rebuild patch.
	RolloutError string `json:"rolloutError,omitempty"`
	// Revision is null for sparse patches, which make no caller-visible CAS promise.
	Revision *string `json:"revision"`
	// DeployID is the deploy the save started, which the dashboard then
	// opens, as Render's Environment page does (w1/208): a deploying save's
	// release (or the deploy it waits as, behind one in flight) or a rebuild
	// save's rebuild. Empty when nothing started.
	DeployID string `json:"deployId,omitempty"`
	// BuildID is the build a build source's rebuild save started (w1/208).
	BuildID string `json:"buildId,omitempty"`
	// Deploy is the Render-shaped deploy a rebuild save opened, when the
	// rebuild hook reports one; Render's MCP tool answers with it.
	Deploy json.RawMessage `json:"-"`
}

// PatchEnvironment applies a mixed, sparse environment patch after validating
// the complete request. It writes both OpenBao maps, projects both Kubernetes
// Secrets, and persists one App patch with either zero or one restartedAt bump.
// If a later write or projection fails, already-written source/projection state
// is restored best-effort and a compensation error is joined to the cause. A
// write a newer one superseded is left to it instead, and the call answers
// ENVIRONMENT_RESTORATION_FAILED, since its change may survive in that write.
//
// The answer lists every variable and secret file the environment holds
// after the save only to a caller that may read those names (namesShown);
// any other learns only the names its patch wrote (w36/006). The variables
// spec.Env holds, a Blueprint's among them, are listed for a caller the env
// reads would list them to (w34-routine/340).
func (s *Service) PatchEnvironment(ctx context.Context, service string, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	result, err := s.saveEnvironment(ctx, service, patch)
	if err != nil || s.namesShown(ctx, service) {
		return result, err
	}
	result.EnvVarKeys, result.SecretFileNames = core.PatchedNamesOnly(result.EnvVarKeys, result.SecretFileNames, patch.EnvVars, patch.SecretFiles)
	return result, nil
}

// namesShown reports whether a caller may learn service's variable and
// secret-file names, which EnvVarKeys and SecretFileNames refuse a scoped API
// key without the values read permission (envValueKeyGrant, w36/m921). A
// grant that cannot be read shows none.
func (s *Service) namesShown(ctx context.Context, service string) bool {
	granted, err := s.KeyGrantAllows(ctx, envValueKeyGrant(service))
	return err == nil && granted
}

// environmentReadable reports whether the caller of a write on a may also read
// a's variables, as the env reads decide: the relation, unaudited, and a scoped
// API key's grant. A write's answer adds what only a read shows (the variables
// spec.Env holds, the revision) for such a caller alone, so a write-only key or
// OAuth token learns nothing more from it. A check that cannot be made is a no.
func (s *Service) environmentReadable(ctx context.Context, a *appv1alpha1.App) bool {
	return s.namesShown(ctx, core.AppPublicID(a)) && s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a) == nil
}

// withSpecEnvKeys adds to keys the names of the variables a's spec.Env holds
// and the env reads list, declared by a Blueprint or retained (mergeManifestEnv).
func withSpecEnvKeys(keys []string, a *appv1alpha1.App) []string {
	for _, item := range a.Spec.Env {
		if specEnvVariable(item) {
			keys = append(keys, item.Name)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// saveEnvironment is PatchEnvironment's save, answering every name.
func (s *Service) saveEnvironment(ctx context.Context, service string, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	// The rebuild runs with the caller's context: the scoped one defers
	// allowed-write audits, which would drop the rebuild's own audit row.
	callerCtx := ctx
	rebuild := patch.SaveMode == SaveModeRebuild
	// Refuse a deploying/rebuilding service patch for a scoped API key lacking
	// deploys.run ahead of App lookup and any secret write (w34-routine/078).
	// Build-source callers set BuildSourcesAllowed(ctx) and are checked below
	// once the target kind is known (build sources keep buildAfterSave's own
	// buildsources.build check).
	if !core.BuildSourcesAllowed(callerCtx) && (rebuild || patch.SaveMode == SaveModeDeploy) {
		if err := s.RequireKeyGrant(callerCtx, core.KeyDeploysRun); err != nil {
			return EnvironmentPatchResult{}, err
		}
	}
	a, ctx, service, err := s.scopeForWrite(ctx, core.RelCanCreate, service)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	if patch.SaveMode != SaveModeOnly && patch.SaveMode != SaveModeDeploy && !rebuild {
		return EnvironmentPatchResult{}, fmt.Errorf("%w: saveMode must be %q, %q or %q", core.ErrBadRequest, SaveModeOnly, SaveModeDeploy, SaveModeRebuild)
	}
	// A build source has nothing to deploy. Render's dashboard offers its
	// Environment "Save and rebuild" and "Save only" (VariablesActionButtons
	// `xt` for an ArtifactSource, w1/m700): a rebuild save stages like Save
	// only and then starts one build of the build source, which reaches its
	// linked services as any of its builds does (ADR097).
	buildSource := core.IsBuildSource(a)
	if !buildSource && (rebuild || patch.SaveMode == SaveModeDeploy) {
		if err := s.RequireKeyGrant(callerCtx, core.KeyDeploysRun); err != nil {
			return EnvironmentPatchResult{}, err
		}
	}
	if buildSource {
		if core.IsImageBuildSource(a) {
			if patch.SaveMode != SaveModeOnly || patchWritesEnvironment(patch) {
				return EnvironmentPatchResult{}, core.CheckBuildSourceEnvWrite(a)
			}
		} else if patch.SaveMode == SaveModeDeploy {
			return EnvironmentPatchResult{}, fmt.Errorf("%w: a build source has nothing to deploy; use saveMode %q, or %q to save and start one build", core.ErrBadRequest, SaveModeOnly, SaveModeRebuild)
		}
	} else if rebuild && !isBuildableService(a) {
		if patch.clampNonBuildableRebuild {
			patch.SaveMode, rebuild = SaveModeDeploy, false
		} else {
			return EnvironmentPatchResult{}, fmt.Errorf("%w: only a git-backed service can be rebuilt; use saveMode %q or %q", core.ErrBadRequest, SaveModeDeploy, SaveModeOnly)
		}
	}
	// A suspended service cannot deploy (Trigger and Rollback refuse it), so a
	// deploying save stages like Save only and says why instead of claiming a
	// deploy the reconciler would only cancel; the locked write re-checks the
	// App it actually writes (w4/m234).
	suspended := a.Spec.Suspended && patch.SaveMode != SaveModeOnly
	// A workspace under billing enforcement deploys and builds nothing
	// (ADR040 §7), so its deploying or rebuilding save stages the same way and
	// names the refusal; the rollout tracker refuses one that raced the
	// enforcement (w22/m1211).
	var billingHeld error
	if !suspended && patch.SaveMode != SaveModeOnly {
		billingHeld = s.RequireBillingMutation(ctx, a.Labels[core.LabelTenant])
		if billingHeld != nil && !errors.Is(billingHeld, core.ErrBillingEnforced) {
			return EnvironmentPatchResult{}, billingHeld
		}
	}
	if suspended || billingHeld != nil {
		patch.SaveMode, rebuild = SaveModeOnly, false
	}
	if rebuild {
		if (buildSource && s.BuildBuildSource == nil) || (!buildSource && s.RebuildService == nil) {
			return EnvironmentPatchResult{}, core.ErrDeploysUnavailable
		}
		// The save itself stages like save_only; the rebuild that follows is
		// the one rollout, and it activates what was staged.
		patch.SaveMode = SaveModeOnly
	}
	// Refuse a deploy with nothing to redeploy before anything is written; the
	// locked patch checks again against the App it actually writes.
	if patch.SaveMode == SaveModeDeploy && a.Spec.Image == "" {
		if _, err := s.servedArtifact(ctx, a); err != nil {
			return EnvironmentPatchResult{}, err
		}
	}
	result, err := s.patchEnvironment(ctx, service, a, patch)
	// a is the App as patched: a variable the save moved or deleted has left
	// spec.Env, and what remains there is live beside the store's.
	if err == nil && len(a.Spec.Env) > 0 && s.environmentReadable(ctx, a) {
		result.EnvVarKeys = withSpecEnvKeys(result.EnvVarKeys, a)
	}
	if err == nil && suspended {
		result.RolloutError = suspendedSaveMessage
	}
	if err == nil && billingHeld != nil {
		result.RolloutError = billingHeld.Error()
	}
	if err != nil || !rebuild {
		if err == nil && result.RolledOut && result.DeployID != "" && result.Deploy == nil && s.DeployJSON != nil {
			if deployJSON, jsonErr := s.DeployJSON(callerCtx, core.AppPublicID(a), result.DeployID); jsonErr == nil {
				result.Deploy = deployJSON
			} else {
				log.Printf("secrets: read deploy JSON after environment save for %s (%s): %v", service, result.DeployID, jsonErr)
			}
		}
		return result, err
	}
	// By id: service is now the name label, which a rename can hand to
	// another App.
	var deployID, buildID string
	var deploy json.RawMessage
	if buildSource {
		buildID, err = s.buildAfterSave(callerCtx, core.AppPublicID(a))
	} else {
		deployID, deploy, err = s.RebuildService(callerCtx, core.AppPublicID(a))
	}
	if err != nil {
		// Redacted like any API error (core.IsPublicError): a public refusal
		// keeps its message; an internal failure is logged and left blank for
		// the client's own generic copy. A suspend that landed after the read
		// answers the suspended sentence, not the trigger's raw refusal.
		if errors.Is(err, core.ErrConflict) && s.suspendedNow(ctx, a) {
			result.RolloutError = suspendedSaveMessage
		} else if core.IsPublicError(err) {
			result.RolloutError = err.Error()
		} else {
			log.Printf("secrets: rebuild after the environment save for %s: %v", service, err)
		}
		return result, nil
	}
	result.RolledOut, result.DeployID, result.BuildID, result.Deploy = true, deployID, buildID, deploy
	return result, nil
}

// isBuildableService matches Render's Environment save-choice matrix
// (envgroups.buildable / deploy-choices.ts): only a service that builds its
// own repository (neither image-backed nor build-source-linked) supports
// saveMode "rebuild".
func isBuildableService(a *appv1alpha1.App) bool {
	return a.Spec.Repo != "" && a.Spec.BuildSource == nil
}

// patchWritesEnvironment reports whether patch sets or generates any env var
// or secret file (as opposed to a delete-only cleanup patch).
func patchWritesEnvironment(patch EnvironmentPatch) bool {
	for _, op := range patch.EnvVars {
		if !op.Delete {
			return true
		}
	}
	for _, op := range patch.SecretFiles {
		if !op.Delete {
			return true
		}
	}
	return false
}

// buildAfterSave starts the one build a build source's rebuild save asks
// for, authorized as any build is: the build verb checks the caller may run
// it (can_operate), and an API key needs the build permission its own
// Trigger build route needs, beside the env-write one that let it save. A
// refusal leaves the save standing, as a service's refused rebuild does. It
// answers the build's id.
func (s *Service) buildAfterSave(ctx context.Context, id string) (string, error) {
	if err := s.RequireKeyGrant(ctx, core.KeyBuildSourcesBuild); err != nil {
		return "", err
	}
	return s.BuildBuildSource(ctx, id)
}

// suspendedSaveMessage answers a deploying environment save on a suspended
// service: the save stands, nothing was deployed, and what to do next (w4/m234).
const suspendedSaveMessage = "Saved. This service is suspended, so nothing was deployed. Resume it, then deploy to apply the changes."

func (s *Service) patchEnvironment(ctx context.Context, service string, a *appv1alpha1.App, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	if patch.ExpectedEnvRevision != nil {
		return s.patchEnvironmentCAS(ctx, service, a, patch)
	}
	return s.patchEnvironmentSparse(ctx, service, a, patch)
}

// patchEnvKeys is every variable name the patch's env operations touch, a
// rename's source included, as sent.
func patchEnvKeys(patch EnvironmentPatch) []string {
	keys := make([]string, 0, len(patch.EnvVars)*2)
	for _, v := range patch.EnvVars {
		keys = append(keys, v.Key, v.FromKey)
	}
	return keys
}

// suspendedNow re-reads whether a is suspended, for a refusal that may have
// raced a suspend. A service replaced since the read is not a.
func (s *Service) suspendedNow(ctx context.Context, a *appv1alpha1.App) bool {
	live := a.DeepCopy()
	return core.RereadApp(ctx, s.Client, live) == nil && live.Spec.Suspended
}

// servedArtifact is the image an environment "Save and deploy" reruns
// (rollout.Tracker.ServedArtifact). A source-built service with no live build
// is refused: its deploy has nothing to rerun (w4/m180).
func (s *Service) servedArtifact(ctx context.Context, a *appv1alpha1.App) (string, error) {
	image, err := s.Rollout.ServedArtifact(ctx, a)
	return image, needsLiveRelease(a, err)
}

// needsLiveRelease words rollout.ErrNoLiveBuild as the deploying save's 409.
func needsLiveRelease(a *appv1alpha1.App, err error) error {
	if !errors.Is(err, rollout.ErrNoLiveBuild) {
		return err
	}
	return core.NewConflictError("ENVIRONMENT_DEPLOY_NEEDS_LIVE_RELEASE",
		fmt.Sprintf("service %q has no live build to deploy the new environment with; save only, or save, rebuild, and deploy", storeServiceName(a, a.Name)), nil)
}

// envPatchTxn carries what compensation needs to restore the state a failed
// write already wrote: the App before its projection, each source map's write,
// and — for a revision-aware patch (cas), whose env write always advances the
// revision — the projection it claimed. moved is the spec.Env variables (see
// retained.go) the env write stored, which the App patch removes from spec.Env.
type envPatchTxn struct {
	service       string
	originalApp   *appv1alpha1.App
	env, files    mapWrite
	cas           bool
	casProjection casEnvProjection
	moved         map[string]string
}

// patchEnvironmentCAS is the revision-aware protocol: exactly one ordinary
// env-var value update, compare-and-set against the caller's observed revision,
// and no secret-file operations.
func (s *Service) patchEnvironmentCAS(ctx context.Context, service string, a *appv1alpha1.App, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	casKey, err := validateCASPatch(patch)
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	expected, err := decodeEnvToken(*patch.ExpectedEnvRevision)
	if err != nil {
		return EnvironmentPatchResult{}, core.NewBadRequestError(
			"ENVIRONMENT_REVISION_INVALID",
			"expectedEnvRevision is invalid",
			nil,
		)
	}
	versionedStore, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		return EnvironmentPatchResult{}, fmt.Errorf("%w: environment revisions require a versioned secret store", core.ErrSecretsUnavailable)
	}
	snapshot, err := versionedStore.GetVersioned(ctx, envPath(service))
	if err != nil {
		return EnvironmentPatchResult{}, envSourceUnavailable(err)
	}
	oldEnv := snapshot.Data
	// The revision covers spec.Env as well as the store: a Blueprint sync that
	// changed a variable since the caller listed it refuses the save (w8/425).
	if snapshot.Version != expected.store || specEnvDigest(a) != expected.spec {
		return EnvironmentPatchResult{}, envRevisionConflict()
	}
	// A spec.Env variable (one a Blueprint declares, or one it dropped) lists
	// from spec.Env, at the revision of the store it is not in yet. This write
	// moves it: the store
	// takes it with the patch's value in the one compare-and-set below, checked
	// against the revision the caller listed, and the same App patch removes the
	// literal (finalizeEnvironmentPatch). Moving it in an earlier write would
	// advance the revision under the caller (w21/103).
	moved := movedForPatch(a, patch)
	if err := s.resolveManifestRefs(ctx, a, moved); err != nil {
		return EnvironmentPatchResult{}, err
	}
	if _, exists := oldEnv[casKey]; !exists && len(moved) == 0 {
		return EnvironmentPatchResult{}, core.NewNotFoundError(
			"ENVIRONMENT_VARIABLE_NOT_FOUND",
			"environment variable was not found",
			nil,
		)
	}
	env := core.CloneStringMap(oldEnv)
	if err := applyEnvPatch(env, patch.EnvVars); err != nil {
		return EnvironmentPatchResult{}, err
	}
	// The patch touches no secret file, but the answer lists them as the sparse
	// path's does. Read before the write, so a failed read saves nothing.
	files, err := s.readMap(ctx, filesPath(service))
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	result := environmentPatchResult(env, files, false)
	held := moved
	moved = preserveUnchangedBlueprintEnv(oldEnv, env, held, declaredByBlueprint(a))
	if len(held) != 0 && len(moved) == 0 && maps.Equal(oldEnv, env) {
		result.Revision = new(expected.String())
		return result, nil
	}
	if err := patchWithinQuota(oldEnv, env, envQuota); err != nil {
		return EnvironmentPatchResult{}, err
	}
	// A moved literal is a change even when the store already held its value:
	// the App loses an env entry.
	envChanged := !maps.Equal(oldEnv, env) || len(moved) > 0

	newVersion, putErr := versionedStore.PutCAS(ctx, envPath(service), env, expected.store)
	if putErr != nil {
		if errors.Is(putErr, core.ErrConflict) {
			return EnvironmentPatchResult{}, envRevisionConflict()
		}
		return EnvironmentPatchResult{}, envSourceUnavailable(putErr)
	}
	txn := envPatchTxn{
		service:     service,
		originalApp: a.DeepCopy(),
		env:         mapWrite{prior: oldEnv, version: newVersion, changed: envChanged},
		cas:         true,
		moved:       moved,
	}
	// A compare-and-set of an unchanged stored value still advances the opaque
	// revision, which is what makes two submissions from one observed revision
	// resolve to exactly one success and one conflict. Claim the derived Secret
	// for that new source version as well, but do not persist an App change or
	// roll pods because the effective environment did not change.
	if !envChanged {
		projection, projectionErr := s.projectCASEnv(ctx, service, a, env, newVersion)
		if projectionErr != nil {
			txn.casProjection = projection
			return EnvironmentPatchResult{}, s.compensateEnvironment(ctx, txn, projectionErr)
		}
		// The effective environment did not change: no App write, no roll, and
		// so no event (w4/m122).
		result.Revision = new(envToken{store: newVersion, spec: expected.spec}.String())
		return result, nil
	}
	return s.finalizeEnvironmentPatch(ctx, a, txn, patch.SaveMode, env, nil, result)
}

// patchEnvironmentSparse is the batch protocol: any mix of env-var and
// secret-file operations applied to the current maps with no caller-supplied
// revision check.
//
// codex-security round-19 #7: each map is written through updateMapCAS's
// GetVersioned/PutCAS retry loop instead of a bare readMap+storeMap, so a
// concurrent single-field writer (SetEnvVar, SetSecretFile, ...) between the
// read and this write is never silently discarded — the patch re-applies
// against the latest committed map on every CAS retry. This keeps the sparse
// contract (no ExpectedEnvRevision, no conflict surfaced to the caller) while
// closing the lost-update race; only patchEnvironmentCAS exposes revisions.
func (s *Service) patchEnvironmentSparse(ctx context.Context, service string, a *appv1alpha1.App, patch EnvironmentPatch) (EnvironmentPatchResult, error) {
	var applyErr error
	held := movedForPatch(a, patch)
	if err := s.resolveManifestRefs(ctx, a, held); err != nil {
		return EnvironmentPatchResult{}, err
	}
	declared := declaredByBlueprint(a)
	var moved, effective map[string]string
	// Recompute the patch and quota against the latest map on each CAS retry.
	env, envWrite, err := s.updateMapCAS(ctx, envPath(service), func(current map[string]string) bool {
		before := core.CloneStringMap(current)
		maps.Copy(before, held)
		effective = core.CloneStringMap(before)
		if patch.Replace {
			clear(effective)
		}
		if err := applyEnvPatch(effective, patch.EnvVars); err != nil {
			applyErr = err
			return false
		}
		if err := patchWithinQuota(before, effective, envQuota); err != nil {
			applyErr = err
			return false
		}
		next := core.CloneStringMap(effective)
		moved = preserveUnchangedBlueprintEnv(current, next, held, declared)
		if len(moved) == 0 && maps.Equal(current, next) {
			return false
		}
		clear(current)
		maps.Copy(current, next)
		return true
	})
	if err != nil {
		return EnvironmentPatchResult{}, err
	}
	if applyErr != nil {
		return EnvironmentPatchResult{}, applyErr
	}

	files, filesWrite, err := s.updateMapCAS(ctx, filesPath(service), func(current map[string]string) bool {
		before := core.CloneStringMap(current)
		if err := applyFilePatch(current, patch.SecretFiles); err != nil {
			applyErr = err
			return false
		}
		if err := patchWithinQuota(before, current, filesQuota); err != nil {
			applyErr = err
			return false
		}
		return !maps.Equal(before, current)
	})
	// The files write failed after the env write committed, before anything
	// was projected: put the env map back. A newer write that superseded it
	// keeps this patch's env change, so the call cannot say nothing was saved.
	undoEnv := func(cause error) error {
		if !envWrite.changed {
			return cause
		}
		undoCtx, cancel := compensationContext(ctx)
		defer cancel()
		_, superseded, err := s.restoreMap(undoCtx, envPath(service), envWrite)
		switch {
		case err != nil:
			return errors.Join(cause, err)
		case superseded:
			return envRestorationFailed()
		}
		return cause
	}
	if err != nil {
		return EnvironmentPatchResult{}, undoEnv(err)
	}
	if applyErr != nil {
		return EnvironmentPatchResult{}, undoEnv(applyErr)
	}

	result := environmentPatchResult(effective, files, false)
	if !envWrite.changed && !filesWrite.changed && !(patch.clampNonBuildableRebuild && patch.SaveMode == SaveModeDeploy) {
		return result, nil
	}
	txn := envPatchTxn{service: service, originalApp: a.DeepCopy(), env: envWrite, files: filesWrite, moved: moved}
	return s.finalizeEnvironmentPatch(ctx, a, txn, patch.SaveMode, env, files, result)
}

// finalizeEnvironmentPatch projects the changed maps onto the derived Secrets
// and persists at most one App patch, staging or activating the projection
// references per saveMode. Any failure compensates through txn.
//
// The App patch is locked (w5/m131, through rollApp), so its mutate can run
// again on a re-read App. The env projection therefore runs once, before it:
// its reference is only ever set, and a CAS projection retried after a later
// env write would refuse a save the store already holds. The files projection
// runs with each attempt, because it decides whether the files reference stays.
func (s *Service) finalizeEnvironmentPatch(ctx context.Context, a *appv1alpha1.App, txn envPatchTxn, saveMode SaveMode, env, files map[string]string, result EnvironmentPatchResult) (EnvironmentPatchResult, error) {
	if txn.env.changed {
		var err error
		if txn.cas {
			txn.casProjection, err = s.projectCASEnv(ctx, txn.service, a.DeepCopy(), env, txn.env.version)
		} else {
			err = s.projectEnv(ctx, a.DeepCopy(), env, committedAt(txn.env.version))
		}
		if err != nil {
			return EnvironmentPatchResult{}, s.compensateEnvironment(ctx, txn, err)
		}
	}
	// Behind a deploy in flight, the deploy waits for it and the save stages
	// (w4/667).
	waiting := ""
	if saveMode == SaveModeDeploy && !a.Spec.Suspended {
		var err error
		if waiting, err = s.deferServedBuildDeploy(ctx, a); err != nil {
			return EnvironmentPatchResult{}, s.compensateEnvironment(ctx, txn, err)
		}
	}
	suspendedAtWrite := false
	// A deploying save's release opens its deploy here (rollout.Tracker.Open).
	appCtx, opened := rollout.WithOpenedDeploy(ctx)
	if (saveMode == SaveModeOnly || waiting != "") && len(txn.moved) > 0 {
		// A moved literal leaves the pod template, which rolls a release. Save
		// only keeps it for the next deploy, as every other save-only write
		// that changes the template does (rollout.WithSaveOnly), and so does a
		// save the waiting deploy runs: rolled now, it would open a second
		// deploy that supersedes the waiting one (w34-routine/409).
		appCtx = rollout.WithSaveOnly(appCtx)
	}
	err := s.rollApp(appCtx, a, func(a *appv1alpha1.App) error {
		// A revision-checked save lands only on the spec.Env its caller
		// listed: a Blueprint sync that wrote it since this save read the App
		// takes the save back (w8/425).
		if txn.cas && specEnvDigest(a) != specEnvDigest(txn.originalApp) {
			return envRevisionConflict()
		}
		read := a.DeepCopy()
		dropSpecEnvNames(a, txn.moved)
		if txn.env.changed {
			a.Spec.EnvFromSecret = envSecretName(a.Name)
		}
		if txn.files.changed {
			if err := s.projectFiles(ctx, a, files, committedAt(txn.files.version)); err != nil {
				return err
			}
		}
		// A suspend that landed after PatchEnvironment's read stages too.
		suspendedAtWrite = saveMode == SaveModeDeploy && a.Spec.Suspended
		if saveMode == SaveModeDeploy && !suspendedAtWrite && waiting == "" {
			return s.selectServedBuild(ctx, a)
		}
		stagePendingProjectionReferences(a, read, env, txn.env.changed, txn.files.changed)
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		// Existing references leave spec unchanged, but the saved Secret bytes
		// still need comparison with the serving release. A fresh, value-free
		// notification wakes only the operator's status reconciliation. Do not
		// use a timestamp: consecutive saves can share a clock tick.
		a.Annotations[appv1alpha1.AnnotationSavedConfigRevision] = rand.Text()
		return nil
	})
	if waiting != "" && (err != nil || suspendedAtWrite) {
		s.cancelWaitingDeploy(ctx, waiting)
	}
	if err != nil {
		return EnvironmentPatchResult{}, s.compensateEnvironment(ctx, txn, err)
	}
	s.RecordEnvVarWrite(ctx, a, core.AuditVerbPatchEnvironment, envChanges(txn.env, txn.moved, env), txn.files.changed)
	if txn.cas {
		// The App as patched: a moved variable has left spec.Env.
		result.Revision = new(envToken{store: txn.env.version, spec: specEnvDigest(a)}.String())
	}
	// save_only stages the projection references without touching release
	// identity, so only the deploying mode rolls out (and rollApp opens its
	// deploy row) — exactly the rollout the user just asked for, and nothing for
	// the save they explicitly deferred.
	result.RolledOut = saveMode == SaveModeDeploy && !suspendedAtWrite
	if result.RolledOut {
		// The deploy it started: the one waiting behind a deploy in flight,
		// or else the release it rolled (w1/208).
		result.DeployID = cmp.Or(waiting, opened())
	}
	if suspendedAtWrite {
		result.RolloutError = suspendedSaveMessage
	}
	return result, nil
}

// selectServedBuild makes a's patch an environment "Save and deploy": the
// staged configuration activates, and the release reruns the build serving now
// with it instead of building (rollout.Tracker.SelectServedBuild). "Save,
// rebuild, and deploy" does not come here, so a prebuilt image pulls its saved
// image, as there is nothing to build.
func (s *Service) selectServedBuild(ctx context.Context, a *appv1alpha1.App) error {
	rollout.ActivatePendingProjectionReferences(a)
	s.bumpRestart(a)
	return needsLiveRelease(a, s.Rollout.SelectServedBuild(ctx, a))
}

// deployDeferrer is the deploy store's waiting-deploy capability
// (*store.PGStore); without it a "Save and deploy" deploys at once.
type deployDeferrer interface {
	CreateDeferredDeploy(ctx context.Context, d store.Deploy, req store.DeferredRequest) (store.Deploy, bool, error)
	CancelDeferredDeploy(ctx context.Context, id, reason string, by store.DeployCanceler) (bool, error)
}

func (s *Service) deployDeferrer() deployDeferrer {
	if s.Rollout == nil {
		return nil
	}
	d, _ := s.Rollout.Store.(deployDeferrer)
	return d
}

// deferServedBuildDeploy records an environment "Save and deploy" of a
// service with a live release (Git-backed, or a prebuilt image, w4/m418) as a
// deploy waiting for the one in flight, answering its
// id, or "" when nothing is in flight (or the workspace's policy is Override, w4/653) and
// the save deploys at once. Under Render's Wait the deploy in progress finishes
// first, and the saved environment then runs on the build it leaves serving:
// selecting the build serving at save time would replace the deploy in flight,
// or roll the older build back over it (w4/667). The build is selected when the
// deploy runs (DeployServedBuild), as a waiting Rollback is opened (w4/652).
func (s *Service) deferServedBuildDeploy(ctx context.Context, a *appv1alpha1.App) (string, error) {
	deferrer, appID := s.deployDeferrer(), store.ManagedAppID(a.Labels)
	if deferrer == nil || appID == "" {
		return "", nil
	}
	if image, err := s.servedArtifact(ctx, a); err != nil || image == "" {
		return "", err
	}
	// A waiting deploy the operator already adopted is in flight: this one
	// waits behind it rather than replacing it (w8/396, w8/397).
	d, deferred, err := deferrer.CreateDeferredDeploy(store.WithAdoptedRelease(ctx, a),
		store.Deploy{AppID: appID, Trigger: store.TriggerConfigChange, TriggeredBy: s.ActingSubject(ctx)},
		store.DeferredRequest{})
	if err != nil || !deferred {
		return "", err
	}
	return d.ID, nil
}

// cancelWaitingDeploy closes the waiting deploy of a save that did not deploy,
// even when the save's request has ended (compensationContext).
func (s *Service) cancelWaitingDeploy(ctx context.Context, id string) {
	ctx, cancel := compensationContext(ctx)
	defer cancel()
	if _, err := s.deployDeferrer().CancelDeferredDeploy(ctx, id, "", store.DeployCanceler{}); err != nil {
		log.Printf("secrets: cancel the waiting deploy %s of an environment save: %v", id, err)
	}
}

// DeployServedBuild runs an environment "Save and deploy" that waited for the
// deploy in flight (deferServedBuildDeploy): the saved configuration, on the
// build serving now. ctx names the waiting row (store.WithDeferredDeploy),
// which the release opened here promotes in place.
func (s *Service) DeployServedBuild(ctx context.Context, a *appv1alpha1.App) error {
	return s.rollApp(ctx, a, func(a *appv1alpha1.App) error {
		if a.Spec.Suspended {
			return fmt.Errorf("%w: service %q is suspended", core.ErrConflict, core.DisplayedAppName(a))
		}
		return s.selectServedBuild(ctx, a)
	})
}

// validateCASPatch keeps the revision-aware surface deliberately narrow: one
// ordinary key/value assignment and no file, rename, delete, or generation
// operation. Legacy callers that omit ExpectedEnvRevision retain the complete
// sparse batch contract above. It returns the trimmed target key.
func validateCASPatch(patch EnvironmentPatch) (string, error) {
	if len(patch.EnvVars) != 1 || len(patch.SecretFiles) != 0 {
		return "", core.NewBadRequestError(
			"INVALID_ENVIRONMENT_CAS_PATCH",
			"expectedEnvRevision requires exactly one environment variable update and no secret files",
			nil,
		)
	}
	write := patch.EnvVars[0]
	key := strings.TrimSpace(write.Key)
	if err := core.CheckEnvKey(key); err != nil {
		return "", err
	}
	if strings.TrimSpace(write.FromKey) != "" || write.Delete || write.GenerateValue {
		return "", core.NewBadRequestError(
			"INVALID_ENVIRONMENT_CAS_PATCH",
			"expectedEnvRevision supports only an ordinary environment variable value update",
			nil,
		)
	}
	return key, nil
}

func envRevisionConflict() error {
	return core.NewConflictError(
		"ENVIRONMENT_REVISION_CONFLICT",
		"the service environment changed; refresh it before saving again",
		nil,
	)
}

func envUpdateRestored() error {
	return core.NewConflictError(
		"ENVIRONMENT_UPDATE_RESTORED",
		"the environment update failed and its previous state was restored",
		nil,
	)
}

func envRestorationFailed() error {
	return core.NewConflictError(
		"ENVIRONMENT_RESTORATION_FAILED",
		"the environment update failed and could not be safely restored; refresh before retrying",
		nil,
	)
}

// casEnvProjection records whether the revision-owned projection replaced an
// existing Secret of the App's own or created a new one; replacing a
// predecessor's counts as creating. Compensation uses that distinction only
// after proving that OwnerVersion still owns the current object.
type casEnvProjection struct {
	OwnerVersion  uint64
	ExistedBefore bool
}

// projectCASEnv publishes a version-owned derived Secret. The source version is
// checked immediately before Kubernetes mutation, and the Secret's native
// resourceVersion/UID make a concurrent update or delete lose safely instead of
// overwriting a newer projection.
func (s *Service) projectCASEnv(ctx context.Context, service string, a *appv1alpha1.App, env map[string]string, ownerVersion uint64) (casEnvProjection, error) {
	ownership := casEnvProjection{OwnerVersion: ownerVersion}
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		return ownership, core.ErrSecretsUnavailable
	}
	snapshot, err := versioned.GetVersioned(ctx, envPath(service))
	if err != nil {
		return ownership, safeCASProjectionError(err)
	}
	if snapshot.Version != ownerVersion || !maps.Equal(snapshot.Data, env) {
		return ownership, envRevisionConflict()
	}
	projection, err := s.projectSource(ctx, a, envProjection, env, committedAt(ownerVersion))
	ownership.ExistedBefore = projection.ExistedBefore
	if err != nil {
		return ownership, safeCASProjectionError(err)
	}
	if projection.Superseded {
		return ownership, envRevisionConflict()
	}
	a.Spec.EnvFromSecret = envSecretName(a.Name)
	return ownership, nil
}

func safeCASProjectionError(err error) error {
	// Keep the sentinel, so compensation can tell a replaced service from a
	// revision conflict (w5/156).
	if errors.Is(err, core.ErrServiceReplaced) {
		return core.ErrServiceReplaced
	}
	if apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err) || errors.Is(err, core.ErrConflict) || errors.Is(err, errProjectionConflict) {
		return envRevisionConflict()
	}
	// Kubernetes and transport errors can contain object names or request paths.
	// The revision-aware mobile surface returns a constant public failure instead.
	return errors.New("environment projection is unavailable")
}

func envBytes(env map[string]string) map[string][]byte {
	out := make(map[string][]byte, len(env))
	for key, value := range env {
		out[key] = []byte(value)
	}
	return out
}

func equalSecretData(data map[string][]byte, env map[string]string) bool {
	return maps.EqualFunc(data, env, func(stored []byte, value string) bool {
		return string(stored) == value
	})
}

// stagePendingProjectionReferences keeps a save-only write metadata-only when
// the App has never consumed its conventional service-local Secret. The
// status controller observes its notification, while the runtime controller
// consumes the pending name only on the next release. Existing references stay
// untouched, so updating a projected Secret never changes the pod template.
func stagePendingProjectionReferences(a, original *appv1alpha1.App, env map[string]string, envChanged, filesChanged bool) {
	// projectFiles decided the mount from what the Secret holds, which a late
	// write's own map does not tell (w5/106).
	mountFiles := slices.Contains(a.Spec.FilesFromSecrets, filesSecretName(a.Name))
	a.Spec.EnvFromSecret = original.Spec.EnvFromSecret
	a.Spec.FilesFromSecrets = append([]string(nil), original.Spec.FilesFromSecrets...)
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	if envChanged {
		if original.Spec.EnvFromSecret == "" && len(env) > 0 {
			a.Annotations[appv1alpha1.PendingEnvSecretAnnotation] = envSecretName(a.Name)
		} else {
			delete(a.Annotations, appv1alpha1.PendingEnvSecretAnnotation)
		}
	}
	if filesChanged {
		name := filesSecretName(a.Name)
		if !slices.Contains(original.Spec.FilesFromSecrets, name) && mountFiles {
			a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] = name
		} else {
			delete(a.Annotations, appv1alpha1.PendingFilesSecretAnnotation)
		}
	}
	if len(a.Annotations) == 0 {
		a.Annotations = nil
	}
}

func applyEnvPatch(env map[string]string, writes []EnvVarPatch) error {
	return core.ApplyEnvVarPatch(env, writes)
}

func applyFilePatch(files map[string]string, writes []SecretFilePatch) error {
	return core.ApplySecretFilePatch(files, writes)
}

// compensateEnvironment undoes a write whose projection or App patch failed:
// the batch patch's and each single-map setter's (w5/m119). A changed map goes
// back to what the write replaced only while the write is still the store's
// latest (restoreMap), and its Secret then goes back with it, at the revision
// the restore committed (w5/m127). A map a newer committed write superseded is
// left to that write, and the call answers ENVIRONMENT_RESTORATION_FAILED: its
// own change may survive there. A write whose service was replaced still takes
// back a change its store write merged into the namesake's map while it is
// the latest, but projects nothing: the Secrets at its name are the
// namesake's, and the answer is the replacement (w5/157).
//
// The undo outlives the request (compensationContext): a save cut off by its
// deadline or a client gone is the one that most needs it (w34-routine/416).
func (s *Service) compensateEnvironment(ctx context.Context, txn envPatchTxn, cause error) error {
	cutOff := ctx.Err() != nil || errors.Is(cause, context.DeadlineExceeded) || errors.Is(cause, context.Canceled)
	ctx, cancel := compensationContext(ctx)
	defer cancel()
	app := txn.originalApp
	replaced := errors.Is(cause, core.ErrServiceReplaced)
	if cutOff && !replaced {
		switch left, err := s.specEnvLeft(ctx, app); {
		case err != nil:
			return envRestorationFailed()
		case left:
			return cause
		}
	}
	if txn.cas && replaced {
		return s.takeBackReplacedCASWrite(ctx, txn.service, txn.env.prior, txn.env.version)
	}
	if txn.cas {
		return s.compensateCASEnvironment(ctx, txn.service, app, txn.env.prior, txn.env.version, txn.casProjection)
	}
	var compensation []error
	superseded := false
	for _, m := range []struct {
		write mapWrite
		path  string
		kind  projectionKind
		label string
	}{
		{write: txn.env, path: envPath(txn.service), kind: envProjection, label: "environment"},
		{write: txn.files, path: filesPath(txn.service), kind: filesProjection, label: "secret-file"},
	} {
		if !m.write.changed {
			continue
		}
		restored, gone, err := s.restoreMap(ctx, m.path, m.write)
		if err != nil {
			compensation = append(compensation, fmt.Errorf("restore secret store: %w", err))
			continue
		}
		if gone {
			superseded = true
			continue
		}
		if replaced {
			continue
		}
		// The restored map goes back at the revision its restore committed, so
		// it cannot overwrite a projection a newer write landed since. An empty
		// one keeps its Secret, emptied, as the record a late projection loses
		// to (w5/106).
		// A restore for an App since replaced is not ours to project: the new
		// service's own writes project its map.
		if _, err := s.projectSource(ctx, app, m.kind, m.write.prior, committedAt(restored)); err != nil && !errors.Is(err, core.ErrServiceReplaced) {
			compensation = append(compensation, fmt.Errorf("restore %s projection: %w", m.label, err))
		}
	}
	switch {
	case len(compensation) > 0:
		return errors.Join(append([]error{cause}, compensation...)...)
	case replaced:
		return cause
	case superseded:
		return envRestorationFailed()
	case errors.Is(cause, errProjectionConflict):
		return secretChanged()
	}
	return refusedProjection(cause, app.Name)
}

// specEnvLeft reports whether a variable original held in spec.Env has left the
// live App. A request cut off while its App patch was in flight cannot tell
// whether the patch landed. If it did, the store holds the only copy of the
// variables the patch moved there, so the save stands. An App deleted or
// replaced since holds nothing to lose.
func (s *Service) specEnvLeft(ctx context.Context, original *appv1alpha1.App) (bool, error) {
	if len(original.Spec.Env) == 0 {
		return false, nil
	}
	live := original.DeepCopy()
	if err := core.RereadApp(ctx, s.Client, live); err != nil {
		if apierrors.IsNotFound(err) || errors.Is(err, core.ErrServiceReplaced) {
			return false, nil
		}
		return false, err
	}
	return slices.ContainsFunc(original.Spec.Env, func(held appv1alpha1.EnvVar) bool {
		return !slices.ContainsFunc(live.Spec.Env, func(v appv1alpha1.EnvVar) bool { return v.Name == held.Name })
	}), nil
}

// compensateCASEnvironment restores source first, then rolls the projection
// back only while the failed write's exact revision still owns it. Once the
// source write was accepted, a failed rollback is a restoration failure, never
// a revision refusal: the submitted value may still be stored. Return only the
// coded error so store/Kubernetes details do not cross the API.
func (s *Service) compensateCASEnvironment(ctx context.Context, service string, originalApp *appv1alpha1.App, oldEnv map[string]string, casWriteVersion uint64, projection casEnvProjection) error {
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		return envRestorationFailed()
	}
	restoredVersion, err := versioned.PutCAS(ctx, envPath(service), oldEnv, casWriteVersion)
	if err != nil {
		return envRestorationFailed()
	}
	if err := s.rollbackCASEnvProjection(ctx, originalApp, oldEnv, restoredVersion, projection); err != nil {
		return envRestorationFailed()
	}
	return envUpdateRestored()
}

// takeBackReplacedCASWrite compensates a revision-checked save whose service
// was replaced: it takes back the source change while that change is the
// latest, as compensateEnvironment does, and rolls back no projection, since
// the Secret at the name is the namesake's. It answers the revision conflict
// (w5/156).
func (s *Service) takeBackReplacedCASWrite(ctx context.Context, service string, oldEnv map[string]string, casWriteVersion uint64) error {
	versioned, ok := s.Store.(core.VersionedSecretKV)
	if !ok {
		return envRestorationFailed()
	}
	if _, err := versioned.PutCAS(ctx, envPath(service), oldEnv, casWriteVersion); err != nil && !errors.Is(err, core.ErrConflict) {
		return envRestorationFailed()
	}
	return envRevisionConflict()
}

func (s *Service) rollbackCASEnvProjection(ctx context.Context, originalApp *appv1alpha1.App, oldEnv map[string]string, restoredVersion uint64, projection casEnvProjection) error {
	name := envSecretName(originalApp.Name)
	sec := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: originalApp.Namespace, Name: name}, sec)
	if apierrors.IsNotFound(err) {
		if projection.ExistedBefore {
			return envRevisionConflict()
		}
		return nil
	}
	if err != nil {
		return safeCASProjectionError(err)
	}
	// Only this write's own committed revision is its to roll back: a delete's
	// provisional projection of that version is the delete's.
	if current, known := projectedRevision(sec, envProjection); !known || current != committedAt(projection.OwnerVersion) {
		return envRevisionConflict()
	}
	if !projection.ExistedBefore {
		uid, resourceVersion := sec.UID, sec.ResourceVersion
		// UID prevents deleting a same-name replacement; resourceVersion prevents
		// deleting an object a newer writer updated after the ownership check.
		if err := s.Client.Delete(ctx, sec, client.Preconditions{UID: &uid, ResourceVersion: &resourceVersion}); err != nil {
			return safeCASProjectionError(err)
		}
		return nil
	}
	if err := s.stampProjection(originalApp, sec, envProjection, oldEnv, committedAt(restoredVersion)); err != nil {
		return safeCASProjectionError(err)
	}
	// Update is conditional on the exact UID/resourceVersion returned by Get.
	if err := s.Client.Update(ctx, sec); err != nil {
		return safeCASProjectionError(err)
	}
	return nil
}

// patchWithinQuota is the quota rule for a batch patch (w1/m147): the map it
// produces must fit, unless the map was already over quota and the patch does
// not grow it. Deleting or shrinking entries frees room and stays possible
// (ADR066 #6); adding an entry or bytes to an over-quota map does not. Before
// w1/m147 the batch patch ran no check at all, so the dashboard's Environment
// editor stored and deployed a 614,400-byte secret file past the 512 KiB cap.
func patchWithinQuota(before, after map[string]string, q mapQuota) error {
	err := q.check(after)
	if err == nil || (len(after) <= len(before) && q.size(after) <= q.size(before)) {
		return nil
	}
	return err
}

// environmentPatchResult lists the names env and files hold. An empty list is
// a JSON array, never null.
func environmentPatchResult(env, files map[string]string, rolledOut bool) EnvironmentPatchResult {
	return EnvironmentPatchResult{
		EnvVarKeys:      core.SortedKeys(env),
		SecretFileNames: core.SortedKeys(files),
		RolledOut:       rolledOut,
	}
}
