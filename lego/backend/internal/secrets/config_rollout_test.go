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
	"context"
	"errors"
	"slices"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type recordingDeploys struct {
	rows  []store.Deploy
	prior store.CommitInfo
}

func (r *recordingDeploys) CreateDeploy(_ context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	d := store.Deploy{ID: "dep-test", AppID: appID, Trigger: trigger, Image: image, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, TriggeredBy: triggeredBy}
	r.rows = append(r.rows, d)
	return d, nil
}

func (r *recordingDeploys) LatestDeployCommit(_ context.Context, _ string) (store.CommitInfo, error) {
	return r.prior, nil
}

func managedApp(name string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Labels = map[string]string{
		store.LabelManagedBy:  store.ManagedByValue,
		store.LabelAppID:      "srv-" + name,
		core.LabelServiceName: name,
	}
	return a
}

func trackedService(name string) (*Service, *recordingDeploys) {
	rec := &recordingDeploys{}
	svc := newService(newFakeSecretStore(), managedApp(name))
	svc.Rollout = &rollout.Tracker{Store: rec}
	return svc, rec
}

// TestEnvWritesOpenDeployHistory: materializing a changed env map rewrites the
// projection Secret and bumps spec.restartedAt — release identity, so the
// operator rebuilds and rolls new pods. That rollout is a deploy the user must
// be able to see and roll back, not an invisible restart (w6/m51).
func TestEnvWritesOpenDeployHistory(t *testing.T) {
	ctx := context.Background()
	svc, rec := trackedService("web")

	if _, err := svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "MYVAR", Value: "one"}}); err != nil {
		t.Fatalf("SetEnvVars: %v", err)
	}
	if len(rec.rows) != 1 {
		t.Fatalf("setting env vars opened %d deploy rows, want 1", len(rec.rows))
	}
	if rec.rows[0].Trigger != store.TriggerConfigChange {
		t.Errorf("trigger = %q, want %q", rec.rows[0].Trigger, store.TriggerConfigChange)
	}
	if rec.rows[0].AppID != "srv-web" {
		t.Errorf("appID = %q, want the service's control-plane row id", rec.rows[0].AppID)
	}
	if rec.rows[0].Commit != "" {
		t.Errorf("commit = %q, want empty when no prior release commit (image-backed control)", rec.rows[0].Commit)
	}

	if _, err := svc.SetSecretFile(ctx, "web", "ca.pem", "CERT"); err != nil {
		t.Fatalf("SetSecretFile: %v", err)
	}
	if len(rec.rows) != 2 {
		t.Fatalf("writing a secret file opened %d rows total, want 2", len(rec.rows))
	}
}

// TestSaveOnlyEnvPatchOpensNoDeploy: save_only deliberately stages the changed
// values without rolling, so nothing rebuilt and there is no deploy to show.
// The deploying mode opens exactly one row for the rollout it did request.
func TestSaveOnlyEnvPatchOpensNoDeploy(t *testing.T) {
	ctx := context.Background()
	svc, rec := trackedService("web")

	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "STAGED", Value: "later", ValueSet: true}}, SaveMode: SaveModeOnly,
	}); err != nil {
		t.Fatalf("PatchEnvironment(save_only): %v", err)
	}
	if len(rec.rows) != 0 {
		t.Fatalf("save_only opened %d deploy rows, want none — it rolls nothing", len(rec.rows))
	}

	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "NOW", Value: "applied", ValueSet: true}}, SaveMode: SaveModeDeploy,
	}); err != nil {
		t.Fatalf("PatchEnvironment(deploy): %v", err)
	}
	if len(rec.rows) != 1 {
		t.Fatalf("a deploying env patch opened %d rows, want 1", len(rec.rows))
	}
}

// TestEnvWritesCarryPriorCommit is w4/m100 t005: the secrets single-write and
// batch paths must open config_change rows that inherit the running release's
// commit when LatestDeployCommit returns one.
func TestEnvWritesCarryPriorCommit(t *testing.T) {
	ctx := context.Background()
	prior := store.CommitInfo{Hash: "5ef5e18799fa7edbc6477ca3128c78686833b06b", Message: "update"}

	t.Run("SetEnvVars", func(t *testing.T) {
		rec := &recordingDeploys{prior: prior}
		svc := newService(newFakeSecretStore(), managedApp("web"))
		svc.Rollout = &rollout.Tracker{Store: rec}
		if _, err := svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "MYVAR", Value: "one"}}); err != nil {
			t.Fatalf("SetEnvVars: %v", err)
		}
		if len(rec.rows) != 1 {
			t.Fatalf("rows = %d, want 1", len(rec.rows))
		}
		if rec.rows[0].Commit != prior.Hash || rec.rows[0].CommitMessage != prior.Message {
			t.Fatalf("commit = %q/%q, want prior %q/%q", rec.rows[0].Commit, rec.rows[0].CommitMessage, prior.Hash, prior.Message)
		}
	})

	t.Run("PatchEnvironment deploy", func(t *testing.T) {
		rec := &recordingDeploys{prior: prior}
		svc := newService(newFakeSecretStore(), managedApp("web"))
		svc.Rollout = &rollout.Tracker{Store: rec}
		if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
			EnvVars: []EnvVarPatch{{Key: "NOW", Value: "applied", ValueSet: true}}, SaveMode: SaveModeDeploy,
		}); err != nil {
			t.Fatalf("PatchEnvironment(deploy): %v", err)
		}
		if len(rec.rows) != 1 {
			t.Fatalf("rows = %d, want 1", len(rec.rows))
		}
		if rec.rows[0].Commit != prior.Hash {
			t.Fatalf("batch commit = %q, want %q", rec.rows[0].Commit, prior.Hash)
		}
	})
}

// liveDeploys adds the live-release read a deploying environment save uses to
// reuse the serving artifact (w4/m180).
type liveDeploys struct {
	*recordingDeploys
	live []store.Deploy
}

func (l *liveDeploys) ListDeploys(_ context.Context, _ string, filter store.DeployFilter) ([]store.Deploy, error) {
	return slices.DeleteFunc(slices.Clone(l.live), func(d store.Deploy) bool {
		return len(filter.Statuses) > 0 && !slices.Contains(filter.Statuses, d.Status)
	}), nil
}

func sourceBuiltService(serviceType string, live ...store.Deploy) (*Service, *liveDeploys) {
	a := managedApp("web")
	a.Spec.Image = ""
	a.Spec.Repo = "https://github.com/bex-co/bex"
	a.Spec.Type = serviceType
	a.Generation = 3
	rec := &liveDeploys{recordingDeploys: &recordingDeploys{prior: store.CommitInfo{Hash: "newer-failed-build"}}, live: live}
	svc := newService(newFakeSecretStore(), a)
	svc.Rollout = &rollout.Tracker{Store: rec}
	return svc, rec
}

// w4/m180: "Save and deploy" ran a full source build on a source-built
// service. It must open one release that reruns the serving artifact with the
// newly saved environment, recorded with that artifact's image and commit.
func TestDeployingEnvironmentSaveReusesTheServingArtifact(t *testing.T) {
	ctx := context.Background()
	served := store.Deploy{ID: "dep-live", Status: store.DeployLive,
		ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-2@sha256:4d8c", Commit: "0f312a9", CommitMessage: "served build"}
	svc, rec := sourceBuiltService(appv1alpha1.TypeWebService, served)

	res, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil || !res.RolledOut {
		t.Fatalf("PatchEnvironment(deploy) = %+v, %v", res, err)
	}
	var a appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
		t.Fatal(err)
	}
	want := appv1alpha1.ReleaseConfigReference{Generation: 4, Image: served.ResolvedImage}
	if a.Spec.ReleaseConfig == nil || *a.Spec.ReleaseConfig != want {
		t.Fatalf("releaseConfig = %+v, want image-only selection %+v (sourceGeneration 0 applies the new values)", a.Spec.ReleaseConfig, want)
	}
	if a.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "4" {
		t.Fatalf("release generation annotation = %q, want 4", a.Annotations[appv1alpha1.AnnotationReleaseGeneration])
	}
	if len(rec.rows) != 1 {
		t.Fatalf("rows = %d, want exactly one release", len(rec.rows))
	}
	if row := rec.rows[0]; row.Image != served.ResolvedImage || row.Commit != served.Commit || row.Generation != 4 {
		t.Fatalf("row = image %q commit %q gen %d; want the served artifact %q at %q, gen 4", row.Image, row.Commit, row.Generation, served.ResolvedImage, served.Commit)
	}
	if v, err := svc.GetEnvVar(ctx, "web", "MESSAGE"); err != nil || v.Value != "new" {
		t.Fatalf("saved MESSAGE = %+v, %v", v, err)
	}
}

// With no live build there is nothing to redeploy: the save is refused before
// anything is written instead of silently rebuilding. Save only still works.
func TestDeployingEnvironmentSaveWithoutALiveBuildIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, rec := sourceBuiltService(appv1alpha1.TypeWebService)

	_, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "ENVIRONMENT_DEPLOY_NEEDS_LIVE_RELEASE" {
		t.Fatalf("err = %v, want 409 ENVIRONMENT_DEPLOY_NEEDS_LIVE_RELEASE", err)
	}
	if vars, _ := svc.ListEnvVars(ctx, "web"); len(vars) != 0 || len(rec.rows) != 0 {
		t.Fatalf("refused save wrote vars %v / rows %d", vars, len(rec.rows))
	}
	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "staged", ValueSet: true}}, SaveMode: SaveModeOnly,
	}); err != nil {
		t.Fatalf("save only without a live build: %v", err)
	}
}

// A static site's environment exists only at build time, so deploying it is a
// rebuild; it neither selects an artifact nor needs a live one.
func TestDeployingStaticSiteEnvironmentStillRebuilds(t *testing.T) {
	ctx := context.Background()
	svc, rec := sourceBuiltService(appv1alpha1.TypeStaticSite)
	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	}); err != nil {
		t.Fatalf("PatchEnvironment(deploy, static): %v", err)
	}
	var a appv1alpha1.App
	_ = svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a)
	if a.Spec.ReleaseConfig != nil || len(rec.rows) != 1 || rec.rows[0].Image != "" {
		t.Fatalf("static deploy selected %+v, rows %+v; want a plain rebuild", a.Spec.ReleaseConfig, rec.rows)
	}
}

// deferringDeploys adds the waiting-deploy capability of the deploy store:
// inFlight says whether a deploy is in flight.
type deferringDeploys struct {
	*liveDeploys
	inFlight bool
	waiting  []store.Deploy
	canceled []string
	// adopted is each CreateDeferredDeploy's store.AdoptedRelease.
	adopted []int64
}

func (d *deferringDeploys) CreateDeferredDeploy(ctx context.Context, row store.Deploy, _ store.DeferredRequest) (store.Deploy, bool, error) {
	d.adopted = append(d.adopted, store.AdoptedRelease(ctx))
	if !d.inFlight {
		return store.Deploy{}, false, nil
	}
	row.ID, row.Status, row.Deferred = "dep-waiting", store.DeployQueued, true
	d.waiting = append(d.waiting, row)
	return row, true, nil
}

func (d *deferringDeploys) WaitingRequest(context.Context, string) (store.DeferredRequest, error) {
	return store.DeferredRequest{}, nil
}

func (d *deferringDeploys) CancelDeferredDeploy(_ context.Context, id, _ string, _ store.DeployCanceler) (bool, error) {
	d.canceled = append(d.canceled, id)
	return true, nil
}

// w4/667: under Render's Wait, an environment "Save and deploy" behind a
// deploy in progress waits for it, then runs the saved environment on the build
// that deploy left serving. Selecting the build serving at save time replaced
// the deploy in flight, or would roll the older build back over it. Behind
// nothing it deploys at once.
func TestDeployingEnvironmentSaveWaitsForTheDeployInFlight(t *testing.T) {
	ctx := context.Background()
	served := store.Deploy{ID: "dep-live", Status: store.DeployLive, ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-2@sha256:4d8c", Commit: "0f312a9"}
	svc, live := sourceBuiltService(appv1alpha1.TypeWebService, served)
	deploys := &deferringDeploys{liveDeploys: live, inFlight: true}
	svc.Rollout = &rollout.Tracker{Store: deploys}
	getApp := func() *appv1alpha1.App {
		t.Helper()
		var a appv1alpha1.App
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
			t.Fatal(err)
		}
		return &a
	}
	before := getApp()
	// The operator has adopted release 3 (w8/397).
	before.Status.ReleaseGeneration = 3
	if err := svc.Client.Update(ctx, before); err != nil {
		t.Fatal(err)
	}

	res, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil || !res.RolledOut {
		t.Fatalf("PatchEnvironment(deploy) = %+v, %v", res, err)
	}
	a := getApp()
	if len(deploys.waiting) != 1 || deploys.waiting[0].Trigger != store.TriggerConfigChange || len(live.rows) != 0 {
		t.Fatalf("waiting %+v, opened %+v; want one waiting configuration deploy and no release", deploys.waiting, live.rows)
	}
	// It waits behind a waiting deploy the operator adopted rather than
	// replacing it (w8/396, w8/397).
	if len(deploys.adopted) != 1 || deploys.adopted[0] != 3 {
		t.Fatalf("waiting deploy opened under adopted releases %v, want [3]", deploys.adopted)
	}
	if a.Spec.ReleaseConfig != nil || a.Spec.RestartedAt != before.Spec.RestartedAt ||
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] != before.Annotations[appv1alpha1.AnnotationReleaseGeneration] {
		t.Fatalf("the save rolled a release while a deploy is in flight: releaseConfig %+v", a.Spec.ReleaseConfig)
	}
	if v, err := svc.GetEnvVar(ctx, "web", "MESSAGE"); err != nil || v.Value != "new" {
		t.Fatalf("saved MESSAGE = %+v, %v", v, err)
	}

	// The deploy ahead goes live with a newer build; the waiting deploy runs it.
	newer := store.Deploy{ID: "dep-newer", Status: store.DeployLive, ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-3@sha256:9e1f", Commit: "a1b2c3d"}
	live.live, deploys.inFlight = []store.Deploy{newer}, false
	if err := svc.Rollout.DeploySavedChange(ctx, svc.Client, a, store.TriggerConfigChange, store.DeferredRequest{ServedBuild: true}); err != nil {
		t.Fatalf("DeploySavedChange: %v", err)
	}
	a = getApp()
	if ref := a.Spec.ReleaseConfig; ref == nil || ref.Image != newer.ResolvedImage {
		t.Fatalf("releaseConfig = %+v, want the build serving when the deploy runs (%s)", ref, newer.ResolvedImage)
	}
	if len(live.rows) != 1 || live.rows[0].Image != newer.ResolvedImage || live.rows[0].Commit != newer.Commit {
		t.Fatalf("rows = %+v, want one release of the newer build", live.rows)
	}

	// Behind nothing, a save deploys at once.
	svc, live = sourceBuiltService(appv1alpha1.TypeWebService, served)
	deploys = &deferringDeploys{liveDeploys: live}
	svc.Rollout = &rollout.Tracker{Store: deploys}
	if _, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	}); err != nil {
		t.Fatal(err)
	}
	if len(deploys.waiting) != 0 || len(live.rows) != 1 || live.rows[0].Image != served.ResolvedImage {
		t.Fatalf("waiting %+v, opened %+v; want the save deployed at once on the served build", deploys.waiting, live.rows)
	}
}

// w34-routine/409: a deploying save that moves a Blueprint-declared variable
// off spec.Env, behind a deploy in flight, stages that move for the waiting
// deploy like the rest of the save. Rolled at once, it opened a second deploy
// that superseded the waiting one and rebuilt instead of running the served
// build. A save-only edit of the same variable keeps holding it.
func TestDeployingSaveOfADeclaredVariableWaitsForTheDeployInFlight(t *testing.T) {
	ctx := context.Background()
	served := store.Deploy{ID: "dep-live", Status: store.DeployLive, ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-2@sha256:4d8c", Commit: "0f312a9"}
	for _, mode := range []SaveMode{SaveModeDeploy, SaveModeOnly} {
		t.Run(string(mode), func(t *testing.T) {
			svc, live := sourceBuiltService(appv1alpha1.TypeWebService, served)
			deploys := &deferringDeploys{liveDeploys: live, inFlight: true}
			svc.Rollout = &rollout.Tracker{Store: deploys}
			before := readWeb(t, svc)
			before.Spec.Env = []appv1alpha1.EnvVar{{Name: "EXTRA", Value: "old"}}
			before.Status.ReleaseGeneration = 3
			if err := svc.Client.Update(ctx, before); err != nil {
				t.Fatal(err)
			}
			before = readWeb(t, svc)

			res, err := svc.PatchEnvironment(ctx, "web", EnvironmentPatch{
				EnvVars: []EnvVarPatch{{Key: "EXTRA", Value: "new", ValueSet: true}}, SaveMode: mode,
			})
			if err != nil {
				t.Fatalf("PatchEnvironment(%s) = %v", mode, err)
			}
			a := readWeb(t, svc)
			if _, still := specEnvNames(a)["EXTRA"]; still {
				t.Fatalf("spec.Env still carries EXTRA, which would shadow the saved value")
			}
			if v, err := svc.GetEnvVar(ctx, "web", "EXTRA"); err != nil || v.Value != "new" {
				t.Fatalf("saved EXTRA = %+v, %v", v, err)
			}
			if len(live.rows) != 0 || len(deploys.canceled) != 0 {
				t.Fatalf("opened %+v, canceled %v; want no release and no superseded deploy", live.rows, deploys.canceled)
			}
			if a.Annotations[appv1alpha1.AnnotationReleaseGeneration] != before.Annotations[appv1alpha1.AnnotationReleaseGeneration] ||
				a.Spec.RestartedAt != before.Spec.RestartedAt || a.Spec.ReleaseConfig != nil {
				t.Fatalf("the save stamped a release while a deploy is in flight: annotations %v", a.Annotations)
			}
			if mode == SaveModeOnly {
				if len(deploys.waiting) != 0 || res.RolledOut {
					t.Fatalf("save only = %+v, waiting %+v; want it held with no deploy", res, deploys.waiting)
				}
				return
			}
			if len(deploys.waiting) != 1 || !res.RolledOut || res.DeployID != deploys.waiting[0].ID {
				t.Fatalf("PatchEnvironment = %+v, waiting %+v; want the one waiting deploy", res, deploys.waiting)
			}

			// The deploy ahead goes live with a newer build; the waiting deploy
			// runs it once, with the saved variable.
			newer := store.Deploy{ID: "dep-newer", Status: store.DeployLive, ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-3@sha256:9e1f", Commit: "a1b2c3d"}
			live.live, deploys.inFlight = []store.Deploy{newer}, false
			if err := svc.Rollout.DeploySavedChange(ctx, svc.Client, a, store.TriggerConfigChange, store.DeferredRequest{ServedBuild: true}); err != nil {
				t.Fatalf("DeploySavedChange: %v", err)
			}
			a = readWeb(t, svc)
			if ref := a.Spec.ReleaseConfig; ref == nil || ref.Image != newer.ResolvedImage {
				t.Fatalf("releaseConfig = %+v, want the build serving when the deploy runs (%s)", ref, newer.ResolvedImage)
			}
			if len(live.rows) != 1 || live.rows[0].Image != newer.ResolvedImage || len(deploys.canceled) != 0 {
				t.Fatalf("rows = %+v, canceled %v; want one release of the newer build", live.rows, deploys.canceled)
			}
			if _, still := specEnvNames(a)["EXTRA"]; still || a.Spec.EnvFromSecret == "" {
				t.Fatalf("released spec.Env %+v, envFrom %q; want EXTRA from the store", a.Spec.Env, a.Spec.EnvFromSecret)
			}
		})
	}
}

// imageService is a prebuilt-image web service saved on busybox:1.36 whose
// deploy history answers live.
func imageService(live ...store.Deploy) (*Service, *deferringDeploys) {
	a := managedApp("web")
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Image = "docker.io/library/busybox:1.36"
	a.Generation = 3
	deploys := &deferringDeploys{liveDeploys: &liveDeploys{recordingDeploys: &recordingDeploys{}, live: live}}
	svc := newService(newFakeSecretStore(), a)
	svc.Rollout = &rollout.Tracker{Store: deploys}
	return svc, deploys
}

func saveAndDeploy(t *testing.T, svc *Service) EnvironmentPatchResult {
	t.Helper()
	res, err := svc.PatchEnvironment(context.Background(), "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "QA", Value: "x", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil || !res.RolledOut {
		t.Fatalf("PatchEnvironment(deploy) = %+v, %v", res, err)
	}
	return res
}

func readWeb(t *testing.T, svc *Service) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil {
		t.Fatal(err)
	}
	return &a
}

var (
	overrideServed = store.Deploy{ID: "dep-override", Status: store.DeployLive,
		Image: "docker.io/library/busybox:1.37", ResolvedImage: "docker.io/library/busybox@sha256:a7dbc319"}
	savedServed = store.Deploy{ID: "dep-saved", Status: store.DeployLive,
		Image: "docker.io/library/busybox:1.36", ResolvedImage: "docker.io/library/busybox@sha256:73aaf090"}
)

// w4/m418 (round 399): after an imageUrl deploy of busybox:1.37 on a service
// saved on 1.36, "Save and deploy" rolled the service back to 1.36. It must
// rerun the image serving, recorded with that image.
func TestDeployingEnvironmentSaveOnAnImageServiceRerunsTheServedOverride(t *testing.T) {
	svc, deploys := imageService(overrideServed)
	saveAndDeploy(t, svc)
	a := readWeb(t, svc)
	want := appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideServed.ResolvedImage}
	if a.Spec.ReleaseConfig == nil || *a.Spec.ReleaseConfig != want {
		t.Fatalf("releaseConfig = %+v, want %+v", a.Spec.ReleaseConfig, want)
	}
	if a.Spec.Image != "docker.io/library/busybox:1.36" {
		t.Fatalf("saved image = %q, want it untouched", a.Spec.Image)
	}
	if rows := deploys.rows; len(rows) != 1 || rows[0].Image != overrideServed.ResolvedImage || rows[0].Generation != 4 {
		t.Fatalf("rows = %+v, want one release of the served override", rows)
	}
}

// w41/014: a service serving its saved tag reruns the digest that tag
// resolved to, as Render's "Save and deploy" deploys the existing build, so an
// image pushed to the tag since waits for a standard deploy. The saved tag
// stays as saved.
func TestDeployingEnvironmentSaveOnAnImageServiceServingItsSavedTagRerunsItsDigest(t *testing.T) {
	svc, deploys := imageService(savedServed)
	saveAndDeploy(t, svc)
	a := readWeb(t, svc)
	want := appv1alpha1.ReleaseConfigReference{Generation: 4, Image: savedServed.ResolvedImage}
	if a.Spec.ReleaseConfig == nil || *a.Spec.ReleaseConfig != want {
		t.Fatalf("releaseConfig = %+v, want %+v", a.Spec.ReleaseConfig, want)
	}
	if a.Spec.Image != "docker.io/library/busybox:1.36" {
		t.Fatalf("saved image = %q, want it untouched", a.Spec.Image)
	}
	if rows := deploys.rows; len(rows) != 1 || rows[0].Image != savedServed.ResolvedImage {
		t.Fatalf("rows = %+v, want one release of the served digest", rows)
	}
}

// An image service with no live release deploys its saved image: never m180's
// 409 ENVIRONMENT_DEPLOY_NEEDS_LIVE_RELEASE.
func TestDeployingEnvironmentSaveOnAnImageServiceWithoutALiveReleaseDeploysTheSavedImage(t *testing.T) {
	svc, deploys := imageService()
	saveAndDeploy(t, svc)
	if a := readWeb(t, svc); a.Spec.ReleaseConfig != nil {
		t.Fatalf("releaseConfig = %+v, want no selection", a.Spec.ReleaseConfig)
	}
	if len(deploys.rows) != 1 || len(deploys.waiting) != 0 {
		t.Fatalf("rows %+v waiting %+v, want one release at once", deploys.rows, deploys.waiting)
	}
}

// Under Render's Wait a "Save and deploy" of an image service behind a deploy
// in flight waits for it, then reruns what that deploy leaves serving (here an
// override that went live meanwhile). Under Override (w4/653, the deferrer
// declines) it deploys at once on the image serving at save time.
func TestDeployingEnvironmentSaveOnAnImageServiceWaitsUnderWaitAndDeploysUnderOverride(t *testing.T) {
	svc, deploys := imageService(savedServed)
	deploys.inFlight = true
	saveAndDeploy(t, svc)
	a := readWeb(t, svc)
	if len(deploys.waiting) != 1 || len(deploys.rows) != 0 || a.Spec.ReleaseConfig != nil {
		t.Fatalf("waiting %+v rows %+v releaseConfig %+v; want one waiting deploy and no release", deploys.waiting, deploys.rows, a.Spec.ReleaseConfig)
	}
	deploys.live, deploys.inFlight = []store.Deploy{overrideServed}, false
	if err := svc.Rollout.DeploySavedChange(context.Background(), svc.Client, a, store.TriggerConfigChange, store.DeferredRequest{ServedBuild: true}); err != nil {
		t.Fatalf("DeploySavedChange: %v", err)
	}
	if ref := readWeb(t, svc).Spec.ReleaseConfig; ref == nil || ref.Image != overrideServed.ResolvedImage {
		t.Fatalf("releaseConfig = %+v, want the override the deploy ahead left serving", ref)
	}

	svc, deploys = imageService(overrideServed)
	saveAndDeploy(t, svc)
	if ref := readWeb(t, svc).Spec.ReleaseConfig; len(deploys.waiting) != 0 || ref == nil || ref.Image != overrideServed.ResolvedImage {
		t.Fatalf("waiting %+v releaseConfig %+v; want the save deployed at once on the served override", deploys.waiting, ref)
	}
}

// A suspended image service's "Save and deploy" stages like Save only (w4/m234)
// and selects nothing: no release is stamped for a selection to bind to.
func TestDeployingEnvironmentSaveOnASuspendedImageServiceSelectsNothing(t *testing.T) {
	svc, deploys := imageService(overrideServed)
	a := readWeb(t, svc)
	a.Spec.Suspended = true
	if err := svc.Client.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	res, err := svc.PatchEnvironment(context.Background(), "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "QA", Value: "x", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil || res.RolledOut || res.RolloutError != suspendedSaveMessage {
		t.Fatalf("PatchEnvironment(deploy, suspended) = %+v, %v", res, err)
	}
	if ref := readWeb(t, svc).Spec.ReleaseConfig; ref != nil || len(deploys.rows) != 0 || len(deploys.waiting) != 0 {
		t.Fatalf("releaseConfig %+v rows %+v waiting %+v; want nothing deployed or selected", ref, deploys.rows, deploys.waiting)
	}
}

// w1/m805: an environment change an API key saves opens its deploy as the
// key's creator, whether it rolls now (the Tracker) or waits behind the
// deploy in flight (a deferred configuration deploy).
func TestEnvWriteByAnAPIKeyRecordsTheKeysCreator(t *testing.T) {
	creators := coretest.KeyCreators{"key-client": "kratos-alice"}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2})

	svc, rec := trackedService("web")
	svc.Rollout.KeyCreators = creators
	if _, err := svc.SetEnvVars(ctx, "web", []EnvVarView{{Key: "MYVAR", Value: "one"}}); err != nil {
		t.Fatalf("SetEnvVars: %v", err)
	}
	if len(rec.rows) != 1 || rec.rows[0].TriggeredBy != "kratos-alice" {
		t.Fatalf("rows = %+v, want one triggered by kratos-alice", rec.rows)
	}

	served := store.Deploy{ID: "dep-live", Status: store.DeployLive, ResolvedImage: "zot.bex-registry.svc:5000/t/web:gen-2@sha256:4d8c", Commit: "0f312a9"}
	waiting, live := sourceBuiltService(appv1alpha1.TypeWebService, served)
	waiting.KeyCreators = creators
	deploys := &deferringDeploys{liveDeploys: live, inFlight: true}
	waiting.Rollout = &rollout.Tracker{Store: deploys, KeyCreators: creators}
	if _, err := waiting.PatchEnvironment(ctx, "web", EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "MESSAGE", Value: "new", ValueSet: true}}, SaveMode: SaveModeDeploy,
	}); err != nil {
		t.Fatalf("PatchEnvironment(deploy): %v", err)
	}
	if len(deploys.waiting) != 1 || deploys.waiting[0].TriggeredBy != "kratos-alice" {
		t.Fatalf("waiting = %+v, want one configuration deploy triggered by kratos-alice", deploys.waiting)
	}
}
