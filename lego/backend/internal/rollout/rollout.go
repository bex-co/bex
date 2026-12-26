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

// Package rollout records the deploy-history row a spec patch owes the user.
//
// bex has no way to change a service's release without rolling it: any App CR
// spec change that moves the operator's artifact or release identity re-enters
// the build/deploy path (docs/ADR060, the operator's release_identity.go). Until
// w6/m51, only the explicit deploy verbs (deploys.Trigger, Rollback, the git
// webhook, create) opened a deploys row for that — so a Settings-page edit, an
// env var write, or an env-group link rebuilt the service invisibly: nothing in
// the Deploys tab or Events feed, nothing to retry or roll back, and a failed
// one left the service reporting Building with no visible next step.
//
// This package is the shared seam every remaining App-spec writer patches
// through. It answers one question — does this patch roll a new release? — from
// the same classification the operator fingerprints with
// (appv1alpha1.SpecRollsRelease), so the two planes cannot drift. A rolling
// patch on a suspended service, or one made under WithSaveOnly (Render's
// Update Service, w8/m135), is held for the next deploy instead: the operator
// keeps serving the release it runs until a deploy verb stamps a newer one. A
// rolling patch in a workspace under billing enforcement stamps no release
// either: it is refused, or held like a suspended service's under
// WithBillingHold (ADR040 §7, w22/m1211).
package rollout

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DeployStore is the store seam this package needs: looking up a prior commit
// and opening the row. *store.PGStore satisfies it, as does apps.IntentStore's
// own superset.
type DeployStore interface {
	CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error)
	// LatestDeployCommit returns the newest non-empty commit for the app, or
	// zero CommitInfo.
	LatestDeployCommit(ctx context.Context, appID string) (store.CommitInfo, error)
}

// ErrNoDeployHistory reports that this Tracker cannot read deploy history
// (CR-only mode, a hand-applied App), so the live release is unknown.
var ErrNoDeployHistory = errors.New("rollout: no deploy history")

// ServedRelease returns the App's live deploy when it carries the resolved
// image the operator served — the immutable artifact a no-build release reuses.
// nil means the App has no live build.
func (t *Tracker) ServedRelease(ctx context.Context, a *appv1alpha1.App) (*store.Deploy, error) {
	lister, appID := t.history(a)
	if lister == nil {
		return nil, ErrNoDeployHistory
	}
	rows, err := lister.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive}, Limit: 1})
	if err != nil || len(rows) == 0 || rows[0].ResolvedImage == "" {
		return nil, err
	}
	return &rows[0], nil
}

// history is the reader of a's deploy history and its row id, or nil when
// this Tracker cannot read it.
func (t *Tracker) history(a *appv1alpha1.App) (DeployLister, string) {
	if t == nil || a == nil {
		return nil, ""
	}
	lister, _ := t.Store.(DeployLister)
	appID := store.ManagedAppID(a.Labels)
	if lister == nil || appID == "" {
		return nil, ""
	}
	return lister, appID
}

// Tracker opens deploy-history rows for spec patches that roll a release. A nil
// Tracker (or one with no Store) is the honest degrade for CR-only mode and for
// tests with no control-plane database: patches still apply, they are simply
// not recorded — the pre-w6/m51 behavior.
type Tracker struct {
	Store DeployStore
	// CloneSecrets refreshes a repo-backed App's private-repo clone credential
	// before a write that rolls a release which may build (w32/047). A GitHub
	// installation token lives an hour, so a release whose build runs on the
	// last deploy trigger's token fails at checkout. nil: no refresh (GitHub
	// off, or a Tracker built for a test).
	CloneSecrets CloneCredential
	// AdoptionWait bounds how long a write that rolls a release waits for the
	// operator to adopt the deploy ahead of it (AwaitAdoption, w8/390): zero
	// is DefaultAdoptionWait, negative no wait.
	AdoptionWait time.Duration
	// KeyCreators names who minted a bex API key (core.Base.KeyCreators), so
	// a deploy an API key's write opens names the key's creator
	// (core.ActingSubject, w1/m805). nil names the key's own client.
	KeyCreators core.KeyCreatorResolver
	// RequireBillingMutation is the dunning gate (core.Base's): a write that
	// would roll a release in a workspace under billing enforcement stamps no
	// release and opens no deploy row (ADR040 §7). It is refused with the
	// gate's error, or held for the next deploy under WithBillingHold. nil
	// gates nothing (CR-only mode, a Tracker built for a test).
	RequireBillingMutation func(ctx context.Context, workspaceID string) error
}

type billingHoldKey struct{}

// WithBillingHold marks ctx so a write through Patch or PatchLocked that would
// roll a release in a workspace under billing enforcement is saved and held
// for the next deploy, as on a suspended service, instead of refused. The
// reader answers the refusal that held the write, nil when none did. Only a
// caller whose answer can say the change waits takes it (ADR040 §7): an
// environment save's rolloutError, or an env-group link or unlink that must
// still stand. A ctx already marked keeps its slot, so a caller and the
// helper it writes through read the same refusal.
func WithBillingHold(ctx context.Context) (context.Context, func() error) {
	held, marked := ctx.Value(billingHoldKey{}).(*error)
	if !marked {
		held = new(error)
		ctx = context.WithValue(ctx, billingHoldKey{}, held)
	}
	return ctx, func() error { return *held }
}

// enforceBilling decides a write that would roll a release in a workspace
// under billing enforcement: refused with the gate's error, or held for the
// next deploy (before.held) under WithBillingHold. A write that rolls nothing,
// or one already held (a suspended service, a save-only write), is not asked.
// It runs after mutate and before Stamp, on every attempt of a locked patch.
func (t *Tracker) enforceBilling(ctx context.Context, before *Snapshot, a *appv1alpha1.App) error {
	slot, holds := ctx.Value(billingHoldKey{}).(*error)
	if holds {
		*slot = nil
	}
	if t == nil || t.RequireBillingMutation == nil || before.appID == "" || a.Spec.Suspended || before.saveOnly || before.heldOnEmptyRepo(a) ||
		!appv1alpha1.SpecRollsRelease(before.spec, a.Spec) {
		return nil
	}
	err := t.RequireBillingMutation(ctx, a.Labels[core.LabelTenant])
	if err == nil || !holds || !errors.Is(err, core.ErrBillingEnforced) {
		return err
	}
	*slot, before.held = err, true
	return nil
}

// awaitAdoption holds a write through this Tracker that rolls a release, as
// Stamp decided it, behind a deploy the operator has not adopted
// (AwaitAdoption). A write that holds its change for the next deploy answers
// at once: it records the spec of the deploy ahead instead
// (core.HoldForNextDeploy, w22/m787).
//
// waited is how long the write has waited already, on its earlier attempts:
// AdoptionWait bounds the write, not each attempt, so a locked patch that
// retries cannot outlast its request (w34-routine/416).
func (t *Tracker) awaitAdoption(ctx context.Context, cl client.Reader, a *appv1alpha1.App, before *Snapshot, waited *time.Duration) error {
	if t == nil || !before.rolls {
		return nil
	}
	left := cmp.Or(t.AdoptionWait, DefaultAdoptionWait) - *waited
	if left <= 0 {
		return ctx.Err()
	}
	lister, _ := t.Store.(DeployLister)
	start := time.Now()
	err := AwaitAdoption(ctx, cl, lister, a, left)
	*waited += time.Since(start)
	return err
}

// CloneCredential is the clone-credential mint every deploy trigger uses
// (apps.Service's bridge, wired in the composition root).
type CloneCredential interface {
	// EnsureAppCloneSecret writes a fresh installation token into a's clone
	// Secret and answers its name, or "" when no GitHub connection grants
	// a's repo (a public repo, or GitHub off). An error is a GitHub failure a
	// write must not swallow into a stale or absent credential.
	EnsureAppCloneSecret(ctx context.Context, a *appv1alpha1.App) (string, error)
}

// cloneRefresh mints a write's clone credential once, even when a locked
// patch runs its mutation again after losing a race. It mints again only
// when the retry found another repo.
type cloneRefresh struct {
	repo, secret string
}

// refresh mints a's clone credential, before the patch that bumps its
// generation, when the write rolls a release that may build: a repo-backed App
// whose release does not rerun an existing artifact (SelectReleaseImage). A
// settings_change, a config_change with no live build to rerun and an
// env-group release are each a deploy, and each builds with the token in
// a.Spec.CloneSecret, exactly as a deploy trigger's build does.
func (t *Tracker) refresh(ctx context.Context, c *cloneRefresh, before Snapshot, a *appv1alpha1.App) error {
	if t == nil || t.CloneSecrets == nil || !before.rolls || a.Spec.Repo == "" || rerunsArtifact(before, a) {
		return nil
	}
	if c.repo != a.Spec.Repo {
		secret, err := t.CloneSecrets.EnsureAppCloneSecret(ctx, a)
		if err != nil {
			return err
		}
		c.repo, c.secret = a.Spec.Repo, secret
	}
	if c.secret != "" {
		a.Spec.CloneSecret = c.secret
	}
	return nil
}

// rerunsArtifact reports whether the release a's patch opens reruns an
// existing artifact rather than building: an environment "Save and deploy"
// selects the build serving now (SelectServedBuild), so no checkout runs.
func rerunsArtifact(before Snapshot, a *appv1alpha1.App) bool {
	ref := a.Spec.ReleaseConfig
	return ref != nil && ref.Generation == before.generation+1 && ref.Image != ""
}

// Snapshot is an App CR's identity taken immediately BEFORE a spec mutation:
// what the spec was, which metadata.generation it carried, and which
// control-plane row it belongs to. Compare it against the mutated App to learn
// whether the pending patch is a rollout.
type Snapshot struct {
	appID      string
	generation int64
	spec       appv1alpha1.AppSpec
	// selected is the selection of the release in force (selectionInForce),
	// nil when that one runs what the spec names. Stamp's new release ends it.
	selected *appv1alpha1.ReleaseConfigReference
	// canceled is whether the release stamped last was canceled, so it never
	// served (lastReleaseCanceled). Stamp moves the stamp on.
	canceled bool
	// rolls is Stamp's verdict: the write stamped a release, so Open files
	// its row. A change held on a suspended App, or saved only, does not roll.
	rolls bool
	// saveOnly holds a rolling change for the next deploy instead of
	// stamping one (WithSaveOnly).
	saveOnly bool
	// held holds a rolling change billing enforcement stopped
	// (enforceBilling under WithBillingHold), or whose deploy waits (waits).
	held bool
	// waits is what the change's deploy runs once the deploy in progress has
	// ended (waitsForOutcome), nil when the change releases at once.
	waits *store.DeferredRequest
	// runs is set on the release of a change that waited (DeploySavedChange).
	runs *store.DeferredRequest
	// builds is chooseBuild's verdict: the release builds the service's
	// repository. commit is the commit it runs, zero when it is not known, and
	// nil when chooseBuild did not say (releaseSource does then).
	builds bool
	commit *store.CommitInfo
	// ran is the deploy whose image keepSelectedImage kept, nil when it kept
	// none.
	ran *store.Deploy
}

type saveOnlyKey struct{}

// WithSaveOnly marks ctx so a rolling write through Patch or PatchLocked is
// saved and held for the next deploy rather than deployed: Render's Update
// Service contract, "Changes will not be deployed automatically. Instead you
// must call the deploy API" (w8/m135). Every REST PATCH /v1/services/{id} and
// MCP update_service row runs under it, a plan change included (w6/m609); the
// dashboard's GraphQL Settings saves do not, so they keep saving and
// deploying.
func WithSaveOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, saveOnlyKey{}, true)
}

// SaveOnly reports whether ctx is WithSaveOnly's: a write a verb makes under
// it waits for the next deploy, so the verb's own effects of a change that
// applies at once wait too (apps.SetPlan, w6/m609).
func SaveOnly(ctx context.Context) bool {
	held, _ := ctx.Value(saveOnlyKey{}).(bool)
	return held
}

type openedDeployKey struct{}

// WithOpenedDeploy gives ctx a slot that Open fills with the id of the deploy
// row it opens, and DeferServedBuild with the one it leaves waiting, and
// returns ctx with a reader for it: "" when no row opened (a held or
// non-rolling write, or a failed insert). A verb whose dashboard caller then
// opens that deploy runs its write under it, as a cron job's plan page opens
// the new build on Render (apps.SetPlan, w3/105).
func WithOpenedDeploy(ctx context.Context) (context.Context, func() string) {
	opened := new(string)
	return context.WithValue(ctx, openedDeployKey{}, opened), func() string { return *opened }
}

// reportOpened fills WithOpenedDeploy's slot with d.
func reportOpened(ctx context.Context, d store.Deploy) {
	if opened, ok := ctx.Value(openedDeployKey{}).(*string); ok {
		*opened = d.ID
	}
}

// beforeIn captures a for a write made under ctx, which may be save-only.
// Callers take it before mutating, exactly where they take the merge-patch
// base.
func beforeIn(ctx context.Context, a *appv1alpha1.App) Snapshot {
	if a == nil {
		return Snapshot{saveOnly: SaveOnly(ctx)}
	}
	return Snapshot{
		appID:      store.ManagedAppID(a.Labels),
		generation: a.Generation,
		spec:       *a.Spec.DeepCopy(),
		selected:   selectionInForce(a).DeepCopy(),
		canceled:   lastReleaseCanceled(a),
		saveOnly:   SaveOnly(ctx),
	}
}

// lastReleaseCanceled reports whether the release stamped last on a was
// canceled, by its user or by a suspend: the cancel stamp names it, and the
// operator has adopted nothing newer, as its own reader of the stamp
// (latestRequestCanceled) and deploys.Service.rollbackChangesRelease require.
func lastReleaseCanceled(a *appv1alpha1.App) bool {
	stamped, ok := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	canceled, marked := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationCanceledReleaseGeneration)
	return ok && marked && canceled == stamped && a.Status.ReleaseGeneration <= canceled
}

// heldOnEmptyRepo reports that a still waits for its repository's first commit
// (AnnotationRepoEmpty, w4/m995) and the write left its source alone. The
// operator builds nothing while a waits, so a deploy row the write opened would
// never settle, and the first push would wait behind it.
func (s *Snapshot) heldOnEmptyRepo(a *appv1alpha1.App) bool {
	_, waiting := a.Annotations[appv1alpha1.AnnotationRepoEmpty]
	return waiting && a.Spec.Repo == s.spec.Repo && a.Spec.Image == "" && a.Spec.BuildSource == nil
}

// Stamp reports whether the mutation a now carries rolls a new release, and
// when it does stamps the release-generation annotation so the deploy row
// created after the patch lands names the same release the operator will
// reconcile — the same guard deploys.triggerFetched uses against an operational
// mutation racing in between (see requestedReleaseGeneration in the operator).
//
// It must be called after the mutation and before the Patch, so the annotation
// rides the same write. A hand-applied App (no control-plane row) has no deploy
// history to keep, so it is left alone. On a suspended App, for a save-only
// write (WithSaveOnly), for one billing enforcement held (WithBillingHold),
// and for one whose deploy waits for the deploy in progress (Snapshot.waits),
// a rolling change is held for the next deploy instead (the pending-source
// annotation), and Stamp reports false: nothing deploys while the service is
// suspended, or until the caller deploys. A service still waiting for its
// repository's first commit (heldOnEmptyRepo) holds the change too. A
// held change behind a deploy the operator has not adopted yet records that
// deploy's spec (core.HoldForNextDeploy), so the deploy still runs it. A
// release stamped over a held change restarts (restampHeldSaveRelease), and so
// does one stamped while a release is still in flight ahead of it
// (restampRacingRelease).
func (s *Snapshot) Stamp(ctx context.Context, a *appv1alpha1.App, lister DeployLister) (bool, error) {
	if s == nil || a == nil || s.appID == "" {
		return false, nil
	}
	s.rolls = appv1alpha1.SpecRollsRelease(s.spec, a.Spec)
	if !s.rolls {
		return false, nil
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	if a.Spec.Suspended || s.saveOnly || s.held || s.heldOnEmptyRepo(a) {
		// A suspended service deploys nothing (Trigger and Rollback refuse it),
		// so a write that would roll a release is held for the next deploy
		// instead: no release stamp and no deploy row, which the reconciler
		// would only close as canceled. The operator keeps the prior release
		// serving through Resume, and the next deploy rolls the saved change —
		// the annotation the source-update hold (apps.markSourcePending) writes.
		s.rolls = false
		return false, core.HoldForNextDeploy(a, s.spec)
	}
	// Not held on an empty repository: the write gave the service another source.
	delete(a.Annotations, appv1alpha1.AnnotationRepoEmpty)
	// The release this write mints carries the env-group links staged while the
	// service had Auto-Deploy off (w4/m239), its group refs in creation order
	// (w4/m355), and any save-only environment or secret-file projections.
	PrepareGroupRefsForRelease(a)
	restampHeldSaveRelease(a, s.spec)
	restampRacingRelease(ctx, lister, a, s.spec)
	resourcemeta.StampRelease(a, s.generation+1, time.Now())
	ActivatePendingProjectionReferences(a)
	return true, nil
}

// restampHeldSaveRelease gives the release a write stamps over a held save
// (AnnotationPendingSourceGeneration newer than the release stamped last) a
// restart stamp of its own, as the deploy verbs do. Stamp decides the write
// rolls against the saved spec, the held save included, but the operator
// compares the release with the one it runs: a write that puts a held save
// back to the running value (Starter saved through Update Service, then the
// dashboard's move back to Free) stamped a release the operator never adopted,
// so its deploy row waited out the deploy gate and held every deploy behind it
// (w5/215). This release is the deploy that consumes the held saves, and on
// Render it runs whatever they add up to, the running configuration included.
// A write that stamps its own restart keeps it.
func restampHeldSaveRelease(a *appv1alpha1.App, before appv1alpha1.AppSpec) {
	if holdsSave(a, nil) && a.Spec.RestartedAt == before.RestartedAt {
		a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
}

// holdsSave reports whether a carries a save held for the next deploy, besides
// the one the waiting deploy own holds itself.
func holdsSave(a *appv1alpha1.App, own *store.DeferredRequest) bool {
	pending, held := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationPendingSourceGeneration)
	stamped, _ := appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationReleaseGeneration)
	return held && pending > stamped && (own == nil || pending != own.HeldAt)
}

// restampRacingRelease gives the release a write stamps while the operator has
// not adopted the release ahead of it a restart stamp of its own, as
// restampHeldSaveRelease does over a held save. A write that lands while a
// release is still in flight cannot tell whether its change will still differ
// from the running release once the flight settles: reverting the in-flight
// change back to the running values stamps a release identical to the one
// running, which the operator never adopts, so its deploy row waits out the
// deploy gate and holds every deploy behind it. The stamp costs nothing when
// the release differs anyway: it rolls once either way, and the stamp is only
// release identity, never an extra restart. A write that stamps its own
// restart keeps it. A list failure degrades to no stamp, like AwaitAdoption's
// write-through, so a read outage cannot wedge saves.
func restampRacingRelease(ctx context.Context, lister DeployLister, a *appv1alpha1.App, before appv1alpha1.AppSpec) {
	if a.Spec.RestartedAt != before.RestartedAt {
		return
	}
	if ahead, err := DeployAheadUnadopted(ctx, lister, a); err == nil && ahead {
		a.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
}

// ActivatePendingProjectionReferences folds prior save-only environment and
// secret-file projection references into the spec patch that opens a release,
// clearing both pending annotations so they do not linger across later deploys.
func ActivatePendingProjectionReferences(a *appv1alpha1.App) {
	if a == nil {
		return
	}
	if name := a.Annotations[appv1alpha1.PendingEnvSecretAnnotation]; a.Spec.EnvFromSecret == "" && name != "" {
		a.Spec.EnvFromSecret = name
	}
	if name := a.Annotations[appv1alpha1.PendingFilesSecretAnnotation]; name != "" {
		a.Spec.FilesFromSecrets = core.AddString(a.Spec.FilesFromSecrets, name)
	}
	delete(a.Annotations, appv1alpha1.PendingEnvSecretAnnotation)
	delete(a.Annotations, appv1alpha1.PendingFilesSecretAnnotation)
	if len(a.Annotations) == 0 {
		a.Annotations = nil
	}
}

// Patch is the whole dance in one call: snapshot a, apply mutate, stamp the
// release generation if the result rolls, merge-patch through cl, and open the
// deploy row the rollout owes. Every App-spec writer outside the deploy verbs
// goes through it, so none of them can quietly become a rollout nothing
// recorded — the bug w6/m51 was filed for.
//
// A rolling patch of a repo-backed App refreshes its clone credential first
// (refresh); a mint failure fails the write before anything is patched. A
// settings_change of a prebuilt image or a build source's build keeps the image
// its release in force selected (keepSelectedImage), and a change that reaches
// the build of a service's own repository keeps the code the service runs
// (chooseBuild). Which code that is can depend on a deploy in progress: the
// change is then saved, and its deploy waits for that one (waitsForOutcome).
//
// A rolling patch in a workspace under billing enforcement is refused before
// anything is patched, or held under WithBillingHold (enforceBilling).
//
// A nil Tracker still applies the patch; it just records nothing.
func (t *Tracker) Patch(ctx context.Context, cl client.Client, a *appv1alpha1.App, trigger string, mutate func(*appv1alpha1.App) error) error {
	before := beforeIn(ctx, a)
	base := client.MergeFrom(a.DeepCopy())
	if err := mutate(a); err != nil {
		return err
	}
	if err := t.settle(ctx, cl, a, trigger, &before, &cloneRefresh{}, new(time.Duration)); err != nil {
		return err
	}
	if err := cl.Patch(ctx, a, base); err != nil {
		return err
	}
	return t.openOrWait(ctx, cl, before, a, trigger)
}

// settle completes the change a now carries for the write that follows: it
// stamps the release the change rolls and chooses what that release runs, or
// holds the change for the next deploy (Snapshot.Stamp).
func (t *Tracker) settle(ctx context.Context, cl client.Reader, a *appv1alpha1.App, trigger string, before *Snapshot, clone *cloneRefresh, waited *time.Duration) error {
	if err := t.enforceBilling(ctx, before, a); err != nil {
		return err
	}
	if err := t.waitsForOutcome(ctx, trigger, before, a); err != nil {
		return err
	}
	if err := t.keepSelectedImage(ctx, trigger, before, a); err != nil {
		return err
	}
	held := holdsSave(a, before.runs)
	lister, _ := t.history(a)
	if _, err := before.Stamp(ctx, a, lister); err != nil {
		return err
	}
	if before.waits != nil {
		before.waits.HeldAt, _ = appv1alpha1.GenerationAnnotation(a, appv1alpha1.AnnotationPendingSourceGeneration)
	}
	if err := t.chooseBuild(ctx, trigger, held, before, a); err != nil {
		return err
	}
	if err := t.refresh(ctx, clone, *before, a); err != nil {
		return err
	}
	return t.awaitAdoption(ctx, cl, a, before, waited)
}

// PatchLocked is Patch under an optimistic lock (w5/m131), through
// PatchAppLocked: a write that loses the App race decides again from what the
// winner left rather than overwriting it. The deploy row is opened once, for
// the patch that lands.
func (t *Tracker) PatchLocked(ctx context.Context, cl client.Client, a *appv1alpha1.App, trigger string, mutate func(*appv1alpha1.App) error) error {
	return t.patchLocked(ctx, cl, a, trigger, nil, mutate)
}

// patchLocked is PatchLocked's body. runs is what a change that waited runs
// (DeploySavedChange), nil for a write of its own.
func (t *Tracker) patchLocked(ctx context.Context, cl client.Client, a *appv1alpha1.App, trigger string, runs *store.DeferredRequest, mutate func(*appv1alpha1.App) error) error {
	var before Snapshot
	var clone cloneRefresh
	var waited time.Duration
	if err := PatchAppLocked(ctx, cl, a, func(a *appv1alpha1.App) error {
		before = beforeIn(ctx, a)
		before.runs = runs
		if err := mutate(a); err != nil {
			return err
		}
		// A wait that ends on the operator's adoption loses this patch's
		// resourceVersion race, so the mutation runs again on the adopted App.
		return t.settle(ctx, cl, a, trigger, &before, &clone, &waited)
	}); err != nil {
		return err
	}
	return t.openOrWait(ctx, cl, before, a, trigger)
}

// PatchAppLocked applies mutate to a and merge-patches it with the
// resourceVersion a was read at (w5/m131). On a conflict it re-reads a and runs
// mutate again, as core.Contention paces it, so mutate must be safe to run more
// than once. A write that keeps losing answers core.ErrConflict. A re-read that
// finds another App at a's name answers core.ErrServiceReplaced without running
// mutate again, leaving a with the mutation that never landed (w5/157).
func PatchAppLocked(ctx context.Context, cl client.Client, a *appv1alpha1.App, mutate func(*appv1alpha1.App) error) error {
	var tries core.Contention
	for {
		base := client.MergeFromWithOptions(a.DeepCopy(), client.MergeFromWithOptimisticLock{})
		if err := mutate(a); err != nil {
			return err
		}
		err := cl.Patch(ctx, a, base)
		if !apierrors.IsConflict(err) {
			return err
		}
		if err := tries.Wait(ctx, fmt.Errorf("%w: too many concurrent updates to service %q; retry", core.ErrConflict, core.DisplayedAppName(a))); err != nil {
			return err
		}
		if err := core.RereadApp(ctx, cl, a); err != nil {
			return err
		}
	}
}

// Open records the deploy row for a stamped patch that has been applied. a must
// be the App as the API server returned it, so its bumped metadata.generation
// is the one the row is filed under. Callers that own their own merge-patch
// (because they need a different patch base, or a view of the result) use it
// directly; everyone else uses Patch.
//
// Failure is logged, never returned: the spec patch already succeeded and the
// rebuild is already rolling, so refusing the caller's verb would report a
// failure that did not happen. The reconciler's superseded-row handling is the
// backstop for the row this one would have replaced — the same trade-off the
// git-webhook redeploy path makes.
func (t *Tracker) Open(ctx context.Context, snapshot Snapshot, a *appv1alpha1.App, trigger string) {
	if t == nil || t.Store == nil || a == nil || !snapshot.rolls || snapshot.appID == "" {
		return
	}
	// max(after, before+1): a real API server has already incremented
	// metadata.generation on the patch; the fake client used off-cluster and in
	// tests has not (deploys.patchedGeneration, the same monotonic fallback).
	generation := max(a.Generation, snapshot.generation+1)
	// A release selecting an existing artifact (w4/m180) records that image, so
	// history shows no build.
	image, selected := a.Spec.Image, ""
	if ref := a.Spec.ReleaseConfig; ref != nil && ref.Generation == generation && ref.Image != "" {
		image, selected = ref.Image, ref.Image
	}
	var commit store.CommitInfo
	if snapshot.commit != nil {
		commit = *snapshot.commit
	} else {
		commit = t.releaseSource(ctx, snapshot, a, selected)
	}
	if snapshot.builds {
		ctx = store.WithDeployRuntime(ctx, core.EffectiveRuntime(a.Spec, a.Spec.Type))
	}
	// The plan the release runs, and whether it moves the service off the
	// paid plan its instances ran: the deploy page's "Updated to a free
	// compute plan" (w1/m659, w5/m930).
	ctx = store.WithReleasePlan(ctx, a)
	ctx = withUpdatedProperty(ctx, trigger, snapshot, a)
	// A waiting deploy the patched App reports adopted is in flight, so this
	// release waits behind it rather than replacing it (w8/396).
	d, err := t.Store.CreateDeploy(store.WithAdoptedRelease(ctx, a), snapshot.appID, trigger, image, generation, commit, core.ActingSubject(ctx, t.KeyCreators), false)
	if err != nil {
		log.Printf("rollout: record %s deploy for %s: %v", trigger, a.Name, err)
		return
	}
	reportOpened(ctx, d)
}

// releaseSource is what the release a's patch opens was built from, so history
// still answers "what code is live?": its commit, and for a service linked to a
// build source the build it ships. selected is the existing artifact the
// release reruns, "" for the image a's spec names. Open reads it, not
// CreateDeploy, so callers that pass an empty commit intentionally keep "none".
//
// An artifact of an earlier deploy, the one it was kept from (Snapshot.ran) or
// the live one, was built from what that deploy names, if anything. A linked
// service
// otherwise ships the build whose image its spec names, which is neither always
// the source's current build nor, after a rollback, the newest deploy's
// (w34-routine/640). Any other release carries the newest commit; an
// image-backed App with none stays empty, never synthesized.
func (t *Tracker) releaseSource(ctx context.Context, before Snapshot, a *appv1alpha1.App, selected string) store.CommitInfo {
	link, ran := a.Spec.BuildSource, before.ran
	var commit store.CommitInfo
	if selected != "" {
		if ran == nil {
			if live, err := t.ServedRelease(ctx, a); err == nil && live != nil && live.ResolvedImage == selected {
				ran = live
			}
		}
		if ran != nil {
			commit = ran.CommitInfo()
			commit.BuildID = ran.BuildID
		}
		if commit.BuildID != "" || (ran != nil && link == nil) {
			return commit
		}
	}
	if link != nil {
		if build := LinkedBuild(ctx, t.Store, before.appID, a, cmp.Or(selected, link.Image)); build.BuildID != "" {
			return build
		}
		return commit
	}
	prior, err := t.Store.LatestDeployCommit(ctx, before.appID)
	if err != nil {
		log.Printf("rollout: prior commit for %s: %v", a.Name, err)
	}
	return prior
}

// LinkedBuild is the build source build, with its commit, that a release of
// linked service a running image ships, for its deploy row to name. st is the
// control-plane store. The zero CommitInfo when no build recorded image, or st
// keeps none; a failed read is logged, since a row that names no build is
// better than no row.
func LinkedBuild(ctx context.Context, st any, appID string, a *appv1alpha1.App, image string) store.CommitInfo {
	builds, ok := st.(interface {
		LinkedBuild(ctx context.Context, appID, carrierID, image string) (store.CommitInfo, error)
	})
	if !ok {
		return store.CommitInfo{}
	}
	build, err := builds.LinkedBuild(ctx, appID, core.BuildSourceIDOf(a), image)
	if err != nil {
		log.Printf("rollout: build source build of %s: %v", a.Name, err)
	}
	return build
}

// withUpdatedProperty names, for the deploy a settings_change opens under ctx,
// the setting it changed.
func withUpdatedProperty(ctx context.Context, trigger string, before Snapshot, a *appv1alpha1.App) context.Context {
	if trigger != store.TriggerSettingsChange || before.runs != nil {
		return ctx // a change that waited was named when it was saved
	}
	return store.WithDeployUpdatedProperty(ctx, updatedProperty(before.spec, a.Spec))
}

// updatedProperty compares only the user-facing settings that can open this
// rollout. Internal release stamps and clone credentials are never labels.
func updatedProperty(before, after appv1alpha1.AppSpec) string {
	// A runtime switch can also clear commands and Dockerfile settings that
	// the new runtime does not use. They are effects of the runtime change.
	if before.Runtime != after.Runtime || before.Builder != after.Builder {
		return "Runtime"
	}
	// Downgrading to Free drops an unsupported pre-deploy command as part
	// of the plan change.
	if core.PaidPlan(before.Tier) && !core.PaidPlan(after.Tier) && after.PreDeployCommand == "" {
		before.PreDeployCommand = ""
	}
	startCommand := "Start Command"
	switch {
	case after.Image != "" || after.Runtime == "docker" || after.Builder == "dockerfile":
		startCommand = "Docker Command"
	case after.Type == appv1alpha1.TypeCronJob:
		startCommand = "Command"
	}
	settings := []struct {
		name    string
		changed bool
	}{
		{"Plan", before.Tier != after.Tier},
		{"Root Directory", before.RootDir != after.RootDir},
		{"Dockerfile Path", before.DockerfilePath != after.DockerfilePath},
		// Changing the root rebases the stored context without changing
		// the context the user chose relative to that root.
		{"Docker Build Context Directory", before.RootDir == after.RootDir && before.DockerContext != after.DockerContext},
		{"Build Command", before.BuildCommand != after.BuildCommand},
		{startCommand, before.StartCommand != after.StartCommand ||
			(before.Command != after.Command && !appv1alpha1.CronCommandOperational(after))},
		{"Pre-Deploy Command", before.PreDeployCommand != after.PreDeployCommand},
		{"Publish Directory", before.PublishPath != after.PublishPath},
		{"Port", before.Port != after.Port || before.PortMode != after.PortMode},
		{"Health Check Path", before.HealthCheckPath != after.HealthCheckPath},
		{"Max shutdown delay", !ptr.Equal(before.MaxShutdownDelaySeconds, after.MaxShutdownDelaySeconds)},
		{"Disk", appv1alpha1.DiskRollsRelease(before.Disk, after.Disk)},
	}
	var property string
	for _, setting := range settings {
		if !setting.changed {
			continue
		}
		if property != "" {
			return "Settings"
		}
		property = setting.name
	}
	return property
}
