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

package deploys

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// targetReleaseConfig selects immutable runtime inputs without writing any saved
// configuration: the target's record, the port, shutdown delay and pre-deploy
// command it recorded, and the registry credential it pulled with.
//
// A rollback to a target with no such record is refused (settingsNotStored,
// w34-routine/653). It used to run the target's image with the settings saved
// now, which are often what it was meant to undo, and read as any other
// rollback. A Restart of a release that has none, from before records, still
// selects its image alone.
func (s *Service) targetReleaseConfig(ctx context.Context, a *appv1alpha1.App, target store.Deploy, restart bool) (*appv1alpha1.ReleaseConfigReference, error) {
	image := target.ResolvedImage
	if !restart {
		image = rollbackImage(target)
		if registryImage(target) && !strings.Contains(image, "@") {
			log.Printf("deploys: rollback of %s to %s pulls the target's tag %s again: the target deploy recorded no image digest", a.Name, target.ID, image)
		}
	}
	selected := &appv1alpha1.ReleaseConfigReference{Image: image, PreserveGroupValues: restart}
	if target.Generation <= 0 {
		if !restart {
			return nil, settingsNotStored(a, target)
		}
		return selected, nil
	}
	note := func(what string) {
		log.Printf("deploys: release of %s to %s (generation %d) %s", a.Name, target.ID, target.Generation, what)
	}
	rec := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: appv1alpha1.ReleaseRecordName(a.Name, target.Generation)}, rec)
	if apierrors.IsNotFound(err) {
		if !restart {
			return nil, settingsNotStored(a, target)
		}
		note("selects image only: target configuration record is unavailable")
		return selected, nil
	}
	if err != nil {
		return nil, err
	}
	var spec appv1alpha1.ReleaseRecordSpec
	if raw := rec.Data[appv1alpha1.ReleaseRecordSpecKey]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, fmt.Errorf("decode release record for generation %d: %w", target.Generation, err)
		}
	}
	selected.SourceGeneration = target.Generation
	// The record's port, shutdown delay and pre-deploy command, as Render's
	// Restart keeps the running configuration (w4/m433). A Restart of a record
	// written before them leaves those to the saved spec.
	selected.Runtime = spec.Runtime
	if spec.Runtime == nil {
		if !restart {
			return nil, settingsNotStored(a, target)
		}
		note("runs the saved port, shutdown delay and pre-deploy command: target record predates them")
	}
	selected.Registry = recordedRegistryBinding(a, spec, rec)
	if selected.Registry == nil {
		note("pulls with the saved registry credential: target record predates its binding")
	}
	return selected, nil
}

// settingsNotStored refuses a rollback to target, whose release left no record
// of the settings it ran with: it predates the records, or the operator let it
// go (release_snapshot_retention.go). Render answers a target it cannot restore
// with "a 400-level error" (render.com/docs/rollbacks, read 2026-12-26); it is
// a 409 like every other refused target (restoreRefusal).
func settingsNotStored(a *appv1alpha1.App, target store.Deploy) error {
	return fmt.Errorf("%w: the settings deploy %q ran with (its commands, environment variables and secret files) are no longer stored, so a rollback cannot bring them back. %s instead, with the service's current settings",
		core.ErrConflict, target.ID, redeployHint(a, target, true))
}

// releaseRecords is which of a's releases still have the record a rollback to
// them runs, by generation. It reads one list of metadata, which carries no
// value. nil, which refuses nothing, when no row is a target or the type keeps
// no such record: a static site restores a publication (staticPublicationGone).
func (s *Service) releaseRecords(ctx context.Context, a *appv1alpha1.App, rows ...store.Deploy) (map[int64]bool, error) {
	if a.Spec.Type == appv1alpha1.TypeStaticSite || s.Client == nil ||
		!slices.ContainsFunc(rows, func(d store.Deploy) bool { return RollbackEligible(a, d) }) {
		return nil, nil
	}
	var list metav1.PartialObjectMetadataList
	list.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("SecretList"))
	if err := s.Client.List(ctx, &list, client.InNamespace(a.Namespace),
		client.MatchingLabels{appv1alpha1.ReleaseSnapshotOfLabel: appv1alpha1.ReleaseRecordOf(a.Name)}); err != nil {
		return nil, err
	}
	records := make(map[int64]bool, len(list.Items))
	for _, rec := range list.Items {
		if generation, err := strconv.ParseInt(rec.Labels[appv1alpha1.ReleaseSnapshotGenerationLabel], 10, 64); err == nil {
			records[generation] = true
		}
	}
	return records, nil
}

// settingsGone reports whether d is a deploy a rollback could target but for
// its settings, by the records releaseRecords read.
func settingsGone(a *appv1alpha1.App, d store.Deploy, records map[int64]bool) bool {
	return records != nil && RollbackEligible(a, d) && !records[d.Generation]
}

// recordedRegistryBinding is the registry credential a release pulled its image
// with (w8/m529), named by that credential's own pull Secret: its record's
// binding, else the one in the spec it was adopted with, which records hold
// since w8/m121 (an unreadable one shows none). nil when it shows neither, or
// names a Secret no credential stands behind (a host-matched credential from
// before w4/m301): the release then pulls with the saved binding. A release
// that went live before per-credential Secrets moves off the shared one,
// which a later switch may have rewritten.
func recordedRegistryBinding(a *appv1alpha1.App, spec appv1alpha1.ReleaseRecordSpec, rec *corev1.Secret) *appv1alpha1.ReleaseRegistryBinding {
	binding := spec.Registry
	if raw := rec.Data[appv1alpha1.ReleaseRecordAdoptedSpecKey]; binding == nil && len(raw) > 0 {
		var adopted appv1alpha1.AppSpec
		if json.Unmarshal(raw, &adopted) == nil {
			binding = adopted.RegistryBinding()
		}
	}
	switch {
	case binding == nil || binding.PullSecret == "":
		return binding
	case binding.CredentialID == "":
		return nil
	}
	return &appv1alpha1.ReleaseRegistryBinding{CredentialID: binding.CredentialID,
		PullSecret: appv1alpha1.ExternalRegistryPullSecretName(a.Name, binding.CredentialID)}
}

// refreshedCredentials remembers, for one Restart or rollback, the pull Secret
// each credential was refreshed into for an image and the credential that
// Secret holds (neither when it is gone). The image is part of the key because
// it names the host of a credential that has none (w27/m1136).
type refreshedCredentials map[refreshedCredential]appv1alpha1.ReleaseRegistryBinding

type refreshedCredential struct{ id, image string }

// credential is the id of the credential selected pulls with, "" for an
// anonymous pull: its binding's, or the one that replaced it, whose login the
// refresh wrote into the binding's own Secret (w27/007).
func (r refreshedCredentials) credential(selected *appv1alpha1.ReleaseConfigReference) string {
	id := selected.Registry.CredentialID
	return cmp.Or(r[refreshedCredential{id, selected.Image}].CredentialID, id)
}

// refreshRegistryBinding refreshes the credential selected pulls with from its
// stored token before its release opens, so a rotated token is used, as a new
// pull on Render would. A credential deleted since leaves nothing to pull
// with, and the release pulls anonymously. It reads OpenBao and writes a
// Secret, so callers run it outside the trigger lock; done lets a selection
// made again under the lock reuse that refresh.
func (s *Service) refreshRegistryBinding(ctx context.Context, a *appv1alpha1.App, selected *appv1alpha1.ReleaseConfigReference, done refreshedCredentials) error {
	binding := selected.Registry
	if binding == nil || binding.CredentialID == "" || s.PullSecrets == nil {
		return nil
	}
	key := refreshedCredential{binding.CredentialID, selected.Image}
	refreshed, ok := done[key]
	if !ok {
		var err error
		if refreshed, err = s.PullSecrets.EnsureCredentialPullSecret(ctx, a, selected.Image, binding.CredentialID); err != nil {
			return fmt.Errorf("refresh registry credential %q for the selected release: %w", binding.CredentialID, err)
		}
		done[key] = refreshed
	}
	if refreshed.PullSecret == "" {
		selected.Registry = &appv1alpha1.ReleaseRegistryBinding{}
	}
	return nil
}

// rollbackImage is the image reference a rollback to target runs. Render
// (render.com/docs/rollbacks § Registry-hosted Docker image, read 2026-12-21):
// "Render pulls the exact same image digest that was pulled for the target
// deploy. This is true even if the target deploy specified its image with a
// tag. The rollback fails if the image pull fails for any reason." So a
// registry image rolls back to its repository at the digest its target
// recorded (w41/006), which the operator pulls with the target's credential;
// a registry that no longer serves it fails the rollback while the live
// release keeps serving. A target recorded before bex kept its digest names
// only its tag, which the operator resolves again (w4/m432). A build bex made
// from source is bex's own retained artifact: it runs the exact image the
// target ran (ResolvedImage), as Restart does.
func rollbackImage(target store.Deploy) string {
	if !registryImage(target) {
		return target.ResolvedImage
	}
	return store.PinDigest(target.Image, target.PulledDigest())
}

// registryImage reports whether d deployed a prebuilt image from a registry,
// not a build bex made and retains in its own.
func registryImage(d store.Deploy) bool {
	return d.Image != "" && !store.PlatformImage(d.Image)
}

// rollbackRowImage is the image a rollback's deploy row names (Render's
// image.ref): a registry image's reference as its target deployed it, tag
// included, while the release runs selected, the digest the target pulled,
// which the row records as its image.sha once live (w41/006). Any other
// target's row names the image its release runs.
func rollbackRowImage(target store.Deploy, selected string) string {
	if registryImage(target) {
		return target.Image
	}
	return selected
}

// staticReleaseSelection selects a static_site target's retained publication
// (w4/m197): the object-store prefix the operator recorded when that release
// published (appv1alpha1.StaticPublicationRecordName). The copy restores the
// exact published files, so the saved publish directory, root directory and
// build command are irrelevant to it and stay as saved. Image is carried only
// as the row's provenance; a direct (no-build) target has none.
func (s *Service) staticReleaseSelection(ctx context.Context, a *appv1alpha1.App, target store.Deploy) (*appv1alpha1.ReleaseConfigReference, error) {
	prefix, err := s.retainedStaticPublication(ctx, a, target)
	if err != nil {
		return nil, err
	}
	if prefix == "" {
		return nil, fmt.Errorf("%w: deploy %q has no retained static publication to restore: it was published before bex recorded static publications, "+
			"or is older than the retained history; deploy its commit instead", core.ErrConflict, target.ID)
	}
	return &appv1alpha1.ReleaseConfigReference{Image: target.ResolvedImage, StaticPrefix: prefix}, nil
}

// retainedStaticPublication returns target's recorded publication prefix, or
// "" when none is recorded for this App. The record must be controlled by this
// exact App, so a same-name predecessor's leftover can never be selected.
func (s *Service) retainedStaticPublication(ctx context.Context, a *appv1alpha1.App, target store.Deploy) (string, error) {
	if target.Generation <= 0 {
		return "", nil
	}
	rec := &corev1.Secret{}
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: appv1alpha1.StaticPublicationRecordName(a.Name, target.Generation)}, rec)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	prefix := string(rec.Data[appv1alpha1.StaticPublicationPrefixKey])
	if !metav1.IsControlledBy(rec, a) || !appv1alpha1.ValidStaticPublicationPrefix(prefix) {
		return "", nil
	}
	return prefix, nil
}

// releaseSelector chooses the target row and its immutable runtime selection
// from the App as re-read under the trigger lock. openRelease runs it again on
// every optimistic-conflict re-read, so a selection is never frozen from an App
// state that has since moved on.
type releaseSelector func(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error)

// selectedOpening is how openSelectedRelease opens its release: the deploy
// row's trigger (a rollback's release write also turns auto-deploy off).
type selectedOpening struct {
	rowTrigger string
	// triggeredBy stamps a deploy_only row (rowTrigger api, manual or
	// deploy_hook), which names no earlier deploy as its origin.
	triggeredBy string
	// liftSuspension lifts a Free-plan suspension a saved paid plan waits to
	// end (core.DeployLiftsFreePlanSuspension), as a standard deploy does: the
	// selected release runs the saved spec, paid plan included (w6/m609).
	liftSuspension bool
	// applySavedSettings activates staged env-group links and save-only
	// env/secret-file projection references for a deploy_only release on a
	// runtime service (w35/m1087). Rollback, Restart and static-site
	// deploy_only leave it false: Rollback/Restart keep the selected release's
	// recorded config, and a static site's deploy_only restores its retained
	// publication without rebuilding its build-time environment.
	applySavedSettings bool
	// refreshed holds what refreshRegistryBinding found for the selection's
	// recorded credential, for the deploy row to name.
	refreshed refreshedCredentials
}

// openSelectedRelease is shared by rollback and snapshot-backed Restart. The
// selection rides the same optimistic, serialized patch as its release id;
// saved image, commands, environment and source configuration remain
// untouched.
func (s *Service) openSelectedRelease(ctx context.Context, a *appv1alpha1.App, selectRelease releaseSelector, o selectedOpening) (store.Deploy, error) {
	appID := appStoreID(a)
	var target store.Deploy
	var selected *appv1alpha1.ReleaseConfigReference
	// Decided once, like triggerFetched's lift: the store write below may
	// reach the App before the release write re-reads it.
	lift := o.liftSuspension && core.DeployLiftsFreePlanSuspension(a)
	var rowWrite func(context.Context) error
	if lift {
		rowWrite = func(ctx context.Context) error {
			return s.Store.SetAppSuspended(ctx, appID, false)
		}
	}
	// The trigger auto-deploy was on with, read under the lock from the App
	// the release write changes; "" when this write leaves auto-deploy alone.
	// A rollback turns it off in the same write that pins its release, so a
	// later failure of the rollback deploy leaves it off (Rollback, w41/004).
	disabledTrigger := ""
	d, err := s.openRelease(ctx, a, appID, rowWrite, func(ctx context.Context, a *appv1alpha1.App, release int64) error {
		var err error
		if target, selected, err = selectRelease(ctx, a); err != nil {
			return err
		}
		if lift {
			a.LiftSuspension(core.FreePlanHolds()...)
		}
		resourcemeta.StampRelease(a, release, s.Now())
		if o.applySavedSettings {
			rollout.PrepareGroupRefsForRelease(a)
			rollout.ActivatePendingProjectionReferences(a)
		}
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339Nano)
		selection := *selected
		selection.Generation = release
		if o.rowTrigger == store.TriggerRollback && a.Spec.Type != appv1alpha1.TypeStaticSite && selection.Image != "" {
			selection.RebaseNativeBase = true
		}
		a.Spec.ReleaseConfig = &selection
		disabledTrigger = ""
		if o.rowTrigger == store.TriggerRollback {
			disabledTrigger = disableAutoDeployWithReason(a, core.AutoDeployReasonRollback)
		}
		return nil
	}, func(ctx context.Context, release int64) (store.Deploy, error) {
		// A selection with a recorded binding pulls with it, not with the
		// saved credential (App.ReleasePullSecret).
		if selected.Registry != nil {
			ctx = store.WithReleaseCredential(ctx, o.refreshed.credential(selected))
		}
		// The restored release's build source build travels with its commit.
		commit := target.CommitInfo()
		commit.BuildID = target.BuildID
		switch o.rowTrigger {
		case store.TriggerRollback:
			return s.Store.CreateRollbackDeploy(ctx, appID, rollbackRowImage(target, selected.Image), selected.Image, target.ID, release, commit, s.ActingSubject(ctx))
		case store.TriggerRestart:
			return s.Store.CreateRestartDeploy(ctx, appID, selected.Image, release, commit, s.ActingSubject(ctx))
		case store.TriggerAPI, store.TriggerManual, store.TriggerDeployHook:
			return s.Store.CreateDeploy(ctx, appID, o.rowTrigger, selected.Image, release, commit, o.triggeredBy)
		default:
			return store.Deploy{}, fmt.Errorf("a selected release opens no %q deploy", o.rowTrigger)
		}
	})
	if err != nil {
		return store.Deploy{}, err
	}
	if disabledTrigger != "" {
		s.recordAutoDeployDisabled(ctx, a, disabledTrigger, core.AutoDeployReasonRollback)
	}
	if lift {
		// The billing suspender the deploy lifted (w5/m776).
		store.RecordPlatformSuspenders(ctx, s.Store, appID, []string{core.SuspenderBilling}, core.AppSuspenders(a), s.Now())
	}
	return d, nil
}

// restartSelectedRelease restarts the artifact and configuration serving now:
// a runtime release's image and configuration record, or a static site's
// retained publication (w32/049). A release neither selects (an old record
// without a resolved image, a static release with no retained publication)
// retains the established commit-pinned fallback (nil, nil). Refusals name
// service, the caller's selector, as Trigger's do; a.Name is the internal
// tenant-prefixed CR name (w8/128).
func (s *Service) restartSelectedRelease(ctx context.Context, service string, a *appv1alpha1.App) (*DeployView, error) {
	if s.Store == nil || appStoreID(a) == "" {
		return nil, nil
	}
	if err := s.validateTrigger(service, a, TriggerParams{restart: true}); err != nil {
		return nil, err
	}
	refreshed, ok, err := s.selectServing(ctx, service, a)
	if !ok || err != nil {
		return nil, err
	}
	return s.openServing(ctx, service, a, refreshed)
}

// selectServing is the unlocked read of the release serving now: false when
// it cannot be selected (Restart then keeps the legacy commit-pinned
// fallback), else the serving release's registry credential refreshed before
// the trigger lock, which openServing's locked selection refreshes again only
// if it moved on.
func (s *Service) selectServing(ctx context.Context, service string, a *appv1alpha1.App) (refreshedCredentials, bool, error) {
	if selectable, err := s.restartSelectable(ctx, service, a); !selectable || err != nil {
		return nil, false, err
	}
	refreshed := refreshedCredentials{}
	if _, selected, err := s.restartSelection(ctx, service, a); err == nil && selected != nil {
		if err := s.refreshRegistryBinding(ctx, a, selected, refreshed); err != nil {
			return nil, false, err
		}
	}
	return refreshed, true, nil
}

// openServing opens a new release of the artifact and configuration serving
// now, selected again under the trigger lock, recorded as a restart.
func (s *Service) openServing(ctx context.Context, service string, a *appv1alpha1.App, refreshed refreshedCredentials) (*DeployView, error) {
	d, err := s.openSelectedRelease(ctx, a, func(ctx context.Context, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
		target, selected, err := s.restartSelection(ctx, service, a)
		if err == nil && selected == nil {
			err = fmt.Errorf("%w: service %q changed its running release during the restart; retry", core.ErrConflict, service)
		}
		if err == nil {
			err = s.refreshRegistryBinding(ctx, a, selected, refreshed)
		}
		return target, selected, err
	}, selectedOpening{rowTrigger: store.TriggerRestart, refreshed: refreshed})
	if err != nil {
		return nil, err
	}
	result := view(a, d)
	return &result, nil
}

// restartSelectable reports whether Restart can select the release serving
// now; false keeps the legacy commit-pinned fallback.
func (s *Service) restartSelectable(ctx context.Context, service string, a *appv1alpha1.App) (bool, error) {
	if a.Spec.Type != appv1alpha1.TypeStaticSite {
		target, err := s.servingDeploy(ctx, service, a)
		return err == nil && target.ResolvedImage != "", err
	}
	target, selected, err := s.staticRestartSelection(ctx, service, a)
	if err == nil && selected == nil && target.ID != "" {
		log.Printf("deploys: static restart of %s rebuilds the live commit of %s (generation %d) with the saved settings: the serving release has no retained publication", a.Name, target.ID, target.Generation)
	}
	return selected != nil, err
}

// restartSelection selects the serving release's row and immutable runtime
// inputs, or a nil selection for the legacy commit-pinned fallback.
func (s *Service) restartSelection(ctx context.Context, service string, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		return s.staticRestartSelection(ctx, service, a)
	}
	target, err := s.servingDeploy(ctx, service, a)
	if err != nil || target.ResolvedImage == "" {
		return target, nil, err
	}
	selected, err := s.targetReleaseConfig(ctx, a, target, true)
	if err == nil && selected.SourceGeneration == 0 && target.Status != store.DeployLive {
		// Image-only would run the saved configuration, not the serving one.
		err = unresolvedServing(service, a, "its configuration record is unavailable", retryShortly)
	}
	return target, selected, err
}

// staticRestartSelection selects a static site's serving release and its
// retained publication, the selection Rollback makes for a target
// (staticReleaseSelection, w4/m197). Render's Restart keeps "the exact same Git
// commit and configuration as the running instance", so the copy re-serves
// what is live: nothing builds, and the saved build command, root directory and
// publish directory wait for the next deploy (w32/049). A nil selection (a
// release published before w4/m197, or past the retained window) keeps the
// commit-pinned fallback.
func (s *Service) staticRestartSelection(ctx context.Context, service string, a *appv1alpha1.App) (store.Deploy, *appv1alpha1.ReleaseConfigReference, error) {
	target, err := s.servingDeploy(ctx, service, a)
	if err != nil || target.ID == "" {
		return target, nil, err
	}
	prefix, err := s.retainedStaticPublication(ctx, a, target)
	if err != nil || prefix == "" {
		return target, nil, err
	}
	return target, &appv1alpha1.ReleaseConfigReference{Image: target.ResolvedImage, StaticPrefix: prefix}, nil
}

// servingDeploy is the deploy row of the release serving traffic, named by
// status.activeRevision ("rev-N", N the generation the row is filed under) as
// soon as it serves — before history projects that row Live (w4/m201).
//
// A row still awaiting its Live projection has no resolved image yet; the
// active status image is that release's own only while status still names it
// the current release. When the serving row or image cannot be established the
// restart is refused retryably rather than falling back to an older Live row.
// Without a release generation or a parseable active revision (legacy status),
// the newest Live row is the only serving evidence there is.
func (s *Service) servingDeploy(ctx context.Context, service string, a *appv1alpha1.App) (store.Deploy, error) {
	appID := appStoreID(a)
	generation, ok := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision)
	if !ok || a.Status.ReleaseGeneration <= 0 {
		live, err := s.Store.ListDeploys(ctx, appID, store.DeployFilter{Statuses: []string{store.DeployLive}, Limit: 1})
		if err != nil || len(live) == 0 {
			return store.Deploy{}, err
		}
		return live[0], nil
	}
	id, err := s.Store.DeployIDByGeneration(ctx, appID, generation)
	if err != nil {
		return store.Deploy{}, err
	}
	if id == "" {
		// Not necessarily transient: a gated env-group link/unlink converges a
		// new revision without opening a deploy row (w2/m94), so waiting alone
		// may never resolve it (w4/264).
		return store.Deploy{}, unresolvedServing(service, a, "no deploy records that release, so Restart cannot preserve it", untrackedRelease)
	}
	d, err := s.Store.GetDeploy(ctx, appID, id)
	if err != nil {
		return store.Deploy{}, err
	}
	if d.Status == store.DeployLive {
		return d, nil
	}
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		// A static release restarts from its publication record, named by its
		// generation alone: a direct (no-build) publish has no image, and a
		// built one's is only the restart row's provenance (w32/049).
		if a.Status.ReleaseGeneration == generation {
			d.ResolvedImage = a.Status.Image
		}
		return d, nil
	}
	if a.Status.ReleaseGeneration != generation || a.Status.Image == "" {
		return store.Deploy{}, unresolvedServing(service, a, "its image is not recorded yet", retryShortly)
	}
	d.ResolvedImage = a.Status.Image
	return d, nil
}

// Recovery steps for unresolvedServing.
const (
	retryShortly     = "retry shortly"
	untrackedRelease = "if this persists, run a standard deploy to establish a tracked release (it applies the saved configuration and current source)"
)

func unresolvedServing(service string, a *appv1alpha1.App, why, next string) error {
	return fmt.Errorf("%w: service %q is serving %s but %s; %s", core.ErrConflict, service, a.Status.ActiveRevision, why, next)
}
