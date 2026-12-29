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

package rollout

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The history w34-routine/642 was filed from: a service on testRepo deployed
// goodCommit, then badCommit, and was rolled back to the first deploy. The
// second deploy pinned spec.buildCommit, and the rollback left it.
const (
	testRepo   = "https://github.com/bex-co/bex"
	goodCommit = "c563dc3d0000000000000000000000000000000a"
	badCommit  = "039c34770000000000000000000000000000000b"
	goodImage  = "zot.bex-registry.svc:5000/t/web:gen-1@sha256:1111"
	badImage   = "zot.bex-registry.svc:5000/t/web:gen-2@sha256:2222"
	// rebasedImage is goodImage on today's runtime base (w35/m1080).
	rebasedImage = "zot.bex-registry.svc:5000/t/web:gen-4@sha256:3333"
	noCommit     = "none"
)

var (
	goodDeploy = store.Deploy{ID: "dep-good", Status: store.DeployDeactivated, Trigger: store.TriggerCreate, Generation: 1,
		Commit: goodCommit, CommitMessage: "good", ResolvedImage: goodImage, Repo: testRepo, Runtime: "node"}
	badDeploy = store.Deploy{ID: "dep-bad", Status: store.DeployDeactivated, Trigger: store.TriggerManual, Generation: 2,
		Commit: badCommit, CommitMessage: "bad", ResolvedImage: badImage, Repo: testRepo, Runtime: "node"}
	rolledBack = store.Deploy{ID: "dep-rollback", Status: store.DeployLive, Trigger: store.TriggerRollback, Generation: 4,
		Commit: goodCommit, CommitMessage: "good", ResolvedImage: goodImage, RollbackOf: "dep-good"}
)

// as is d changed by edits.
func as(d store.Deploy, edits ...func(*store.Deploy)) store.Deploy {
	for _, edit := range edits {
		edit(&d)
	}
	return d
}

func inStatus(status string) func(*store.Deploy) {
	return func(d *store.Deploy) { d.Status = status }
}

// withoutRuntime is rows as recorded before deploys named their runtime.
func withoutRuntime(rows []store.Deploy) []store.Deploy {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Runtime = ""
	}
	return out
}

// later is a deploy trigger opened at generation 5, after the rollback.
func later(trigger, status, commit string, edits ...func(*store.Deploy)) store.Deploy {
	return as(store.Deploy{ID: "dep-later", Status: status, Trigger: trigger, Generation: 5, Commit: commit, Repo: testRepo}, edits...)
}

// savedSettings is a write of one Settings page row.
var savedSettings = map[string]func(*appv1alpha1.App) error{
	"start command":  func(a *appv1alpha1.App) error { a.Spec.StartCommand = "node ./app.js"; return nil },
	"build command":  func(a *appv1alpha1.App) error { a.Spec.BuildCommand = "npm ci"; return nil },
	"root directory": func(a *appv1alpha1.App) error { a.Spec.RootDir, a.Spec.RestartedAt = "web", "now"; return nil },
	"publish path":   func(a *appv1alpha1.App) error { a.Spec.PublishPath, a.Spec.RestartedAt = "dist", "now"; return nil },
	"shutdown delay": func(a *appv1alpha1.App) error { a.Spec.MaxShutdownDelaySeconds = new(int32(60)); return nil },
	"variable": func(a *appv1alpha1.App) error {
		a.Spec.Env = []appv1alpha1.EnvVar{{Name: "API", Value: "api:8080"}}
		return nil
	},
	"environment": func(a *appv1alpha1.App) error {
		a.Spec.EnvFromSecret, a.Spec.RestartedAt = "web-env", "now"
		SelectReleaseImage(a, goodImage)
		return nil
	},
	"both commands": func(a *appv1alpha1.App) error {
		a.Spec.StartCommand, a.Spec.BuildCommand = "node ./app.js", "npm ci"
		return nil
	},
}

func onPlatform(runtime, builder string) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) { a.Spec.Runtime, a.Spec.Builder = runtime, builder }
}

func staticSite(a *appv1alpha1.App) {
	a.Spec.Type, a.Spec.Runtime, a.Spec.BuildCommand, a.Spec.StartCommand = appv1alpha1.TypeStaticSite, "", "npm run build", ""
}

// canceledAt is a with release gen stamped last and canceled.
func canceledAt(gen string) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) {
		a.Annotations[appv1alpha1.AnnotationReleaseGeneration] = gen
		a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = gen
	}
}

// overriding is a, changed by tweak, in a workspace on Render's Override policy.
func overriding(tweak func(*appv1alpha1.App)) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) {
		if tweak != nil {
			tweak(a)
		}
		a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = appv1alpha1.OverlappingDeployPolicyOverride
	}
}

// selecting makes a's release in force select image.
func selecting(image string) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) { a.Spec.ReleaseConfig.Image = image }
}

// tookOver is the history of a save that canceled a rollback in progress and
// ran its build, now in status.
func tookOver(status string) []store.Deploy {
	return []store.Deploy{
		{ID: "dep-save", Status: status, Trigger: store.TriggerConfigChange, Generation: 4, Commit: goodCommit, CommitMessage: "good", Image: goodImage, ResolvedImage: goodImage},
		as(rolledBack, inStatus(store.DeployCanceled), func(d *store.Deploy) { d.Generation, d.CancelReason = 3, "Superseded by dep-save" }),
		as(badDeploy, inStatus(store.DeployLive)), goodDeploy,
	}
}

// holding marks a save held for the next deploy, made by edit.
func holding(edit func(*appv1alpha1.AppSpec)) func(*appv1alpha1.App) {
	return func(a *appv1alpha1.App) {
		a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "5"
		edit(&a.Spec)
	}
}

// w34-routine/642: which build a change saved in Settings runs, on a service
// built from its repository. After a rollback a saved start command reruns the
// live build, and a setting that has to build builds the commit that build was
// made from, never the one the rollback undid, which spec.buildCommit still
// names. The deploy row names the commit its release runs.
func TestASavedSettingBuildsTheCommitTheServiceRuns(t *testing.T) {
	rollbackHistory := []store.Deploy{rolledBack, badDeploy, goodDeploy}
	badLive := as(badDeploy, inStatus(store.DeployLive))
	secondRollback := []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress), func(d *store.Deploy) { d.Commit, d.RollbackOf = badCommit, "dep-bad" }),
		as(rolledBack, func(d *store.Deploy) { d.ID, d.Generation, d.ResolvedImage = "dep-served", 3, rebasedImage }), badDeploy, goodDeploy}
	for _, tc := range []struct {
		name    string
		rows    []store.Deploy
		tweak   func(*appv1alpha1.App)
		ctx     func(context.Context) context.Context
		trigger string // settings_change when empty
		save    string // the savedSettings row
		reruns  string // the image the release selects; "" selects none
		pin     string // spec.buildCommit after the write
		row     string // the commit the deploy row names, or noCommit; "" opens no row
	}{
		{name: "start command after a rollback", rows: rollbackHistory, save: "start command", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "build command after a rollback", rows: rollbackHistory, save: "build command", pin: goodCommit, row: goodCommit},
		{name: "both commands after a rollback", rows: rollbackHistory, save: "both commands", pin: goodCommit, row: goodCommit},
		{name: "a setting that builds nothing after a rollback", rows: rollbackHistory, save: "shutdown delay", pin: badCommit, row: goodCommit},
		{name: "a static site's build command after a rollback", rows: rollbackHistory, tweak: staticSite, save: "build command", pin: goodCommit, row: goodCommit},
		{name: "a no-build static site's publish path after a rollback", rows: rollbackHistory, tweak: func(a *appv1alpha1.App) {
			staticSite(a)
			a.Spec.BuildCommand = ""
		}, save: "publish path", pin: goodCommit, row: goodCommit},
		{name: "a Dockerfile service's root directory after a rollback", rows: rollbackHistory, tweak: onPlatform("docker", ""), save: "root directory", pin: goodCommit, row: goodCommit},
		{name: "a Dockerfile service's Docker Command after a rollback", rows: rollbackHistory, tweak: onPlatform("docker", ""), save: "start command", pin: badCommit, row: goodCommit},
		{name: "a buildpack service's start command after a rollback", rows: withoutRuntime(rollbackHistory), tweak: onPlatform("", "buildpack"), save: "start command", pin: goodCommit, row: goodCommit},
		{name: "an environment save that reruns the live build after a rollback", rows: rollbackHistory, trigger: store.TriggerConfigChange, save: "environment", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "a static site's environment after a rollback", rows: rollbackHistory, tweak: staticSite, trigger: store.TriggerConfigChange, save: "root directory", pin: goodCommit, row: goodCommit},

		// The rollback stands until a standard deploy.
		{name: "after a rollback and a settings change", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerSettingsChange, store.DeployLive, goodCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "after a rollback and a Restart", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerRestart, store.DeployLive, goodCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "after a rollback and a canceled deploy of the other commit", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), rolledBack, badDeploy, goodDeploy}},
		{name: "while an environment save waits behind the rollback", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerConfigChange, store.DeployQueued, "", func(d *store.Deploy) { d.Generation = 0 }),
				as(rolledBack, inStatus(store.DeployUpdateInProgress)), badLive, goodDeploy}},
		{name: "while the rollback rolls out", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress)), badLive, goodDeploy}},
		{name: "a start command while the rollback rolls out", save: "start command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress)), badLive, goodDeploy}},
		{name: "while the rollback waits", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployQueued), func(d *store.Deploy) { d.Generation, d.Commit = 0, "" }), badLive, goodDeploy}},
		{name: "a rollback to a rollback", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, func(d *store.Deploy) { d.ID, d.RollbackOf, d.Generation = "dep-again", "dep-rollback", 6 }),
				later(store.TriggerManual, store.DeployDeactivated, badCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "a rollback of a deploy that pinned no commit", save: "build command", pin: goodCommit, row: goodCommit,
			rows:  []store.Deploy{rolledBack, as(badDeploy, func(d *store.Deploy) { d.Commit = "" }), goodDeploy},
			tweak: func(a *appv1alpha1.App) { a.Spec.BuildCommit = "" }},

		// A rollback that ended without going live is not kept (w34-routine/647):
		// the operator still holds its build, so the release selects the live one.
		{name: "a setting that builds nothing after a canceled rollback", save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled)), badLive, goodDeploy}},
		{name: "a setting that builds nothing after a failed rollback", save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateFailed)), badLive, goodDeploy}},
		{name: "a Dockerfile service's Docker Command after a failed rollback", tweak: onPlatform("docker", ""), save: "start command", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateFailed)), badLive, goodDeploy}},
		{name: "an address rewritten in a Dockerfile service after a failed rollback", tweak: onPlatform("docker", ""), trigger: store.TriggerConfigChange, save: "variable", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateFailed)), badLive, goodDeploy}},
		{name: "after a canceled rollback, over a live deploy no commit was resolved for", save: "shutdown delay", reruns: badImage, pin: badCommit, row: noCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled)), as(badLive, func(d *store.Deploy) { d.Commit = "" }), goodDeploy}},
		{name: "after a canceled rollback over a live one", save: "shutdown delay", reruns: rebasedImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled), func(d *store.Deploy) { d.Commit, d.RollbackOf = badCommit, "dep-bad" }),
				as(rolledBack, func(d *store.Deploy) { d.ID, d.Generation, d.ResolvedImage = "dep-served", 3, rebasedImage }), badDeploy, goodDeploy}},
		{name: "a save held over a canceled rollback, which builds", save: "shutdown delay", pin: badCommit, row: badCommit,
			rows:  []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled)), badLive, goodDeploy},
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/up" })},
		{name: "a setting that builds nothing while the rollback rolls out", save: "shutdown delay", pin: badCommit, row: goodCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress)), badLive, goodDeploy}},
		{name: "a setting that builds nothing after a newer build failed too", save: "shutdown delay", pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployBuildFailed, badCommit), as(rolledBack, inStatus(store.DeployCanceled)), badLive, goodDeploy},
			tweak: func(a *appv1alpha1.App) {
				a.Annotations[appv1alpha1.AnnotationReleaseGeneration], a.Status.ReleaseGeneration = "5", 5
			}},

		// Under Override the release cancels the rollback in progress and runs
		// the build it was bringing back (w7/127).
		{name: "Override, a start command while the rollback rolls out", tweak: overriding(nil), rows: rollingBack, save: "start command", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "Override, a setting that builds nothing while the rollback rolls out", tweak: overriding(nil), rows: rollingBack, save: "shutdown delay", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "Override, a build command while the rollback rolls out", tweak: overriding(nil), rows: rollingBack, save: "build command", pin: goodCommit, row: goodCommit},
		{name: "Override, a setting that builds nothing before the operator takes the rollback up", rows: rollingBack, save: "shutdown delay", reruns: goodImage, pin: badCommit, row: goodCommit,
			tweak: overriding(func(a *appv1alpha1.App) { a.Status.ReleaseGeneration, a.Status.SelectedReleaseGeneration = 3, 0 })},
		{name: "Override, a save held over the rollback, which builds", rows: rollingBack, save: "shutdown delay", pin: goodCommit, row: goodCommit,
			tweak: overriding(holding(func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/up" }))},
		{name: "Override, a start command over a held runtime change, which the rollback's build cannot run", rows: rollingBack, save: "start command", pin: goodCommit, row: goodCommit,
			tweak: overriding(holding(func(s *appv1alpha1.AppSpec) { s.Runtime = "python" }))},
		{name: "Override, a static site's build command while the rollback rolls out", tweak: overriding(staticSite), rows: rollingBack, save: "build command", pin: goodCommit, row: goodCommit},
		{name: "Override, a static site's environment while the rollback rolls out", tweak: overriding(staticSite), rows: rollingBack, trigger: store.TriggerConfigChange, save: "root directory", pin: goodCommit, row: goodCommit},
		{name: "Override, a setting that builds nothing while a second rollback rolls out", tweak: overriding(selecting(badImage)), rows: secondRollback, save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit},
		{name: "Override, a build command while a second rollback rolls out", tweak: overriding(selecting(badImage)), rows: secondRollback, save: "build command", pin: badCommit, row: badCommit},

		// So does a save that cancels the one that took the rollback over, and
		// one made once that save is live.
		{name: "Override, a setting that builds nothing over a save that took the rollback over", tweak: overriding(nil), rows: tookOver(store.DeployUpdateInProgress), save: "shutdown delay", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "Override, a start command over a save that took the rollback over", tweak: overriding(nil), rows: tookOver(store.DeployUpdateInProgress), save: "start command", reruns: goodImage, pin: badCommit, row: goodCommit},
		{name: "Override, a build command over a save that took the rollback over", tweak: overriding(nil), rows: tookOver(store.DeployUpdateInProgress), save: "build command", pin: goodCommit, row: goodCommit},
		{name: "Override, a build command after a save that took the rollback over", tweak: overriding(nil), rows: tookOver(store.DeployLive), save: "build command", pin: goodCommit, row: goodCommit},

		// A rollback the customer canceled is not kept, nor is one whose save
		// failed or was canceled, nor one a Restart of the live build ended.
		{name: "Override, a setting that builds nothing after a canceled rollback", tweak: overriding(nil), save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled)), badLive, goodDeploy}},
		{name: "Override, a build command after a canceled rollback", tweak: overriding(nil), save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployCanceled)), badLive, goodDeploy}},
		{name: "Override, a build command after a save that took the rollback over failed", tweak: overriding(nil), rows: tookOver(store.DeployUpdateFailed), save: "build command", pin: badCommit, row: badCommit},
		{name: "Override, a build command after a save that took the rollback over was canceled", tweak: overriding(nil), rows: tookOver(store.DeployCanceled), save: "build command", pin: badCommit, row: badCommit},
		{name: "Override, a setting that builds nothing after a save that took the rollback over was canceled", tweak: overriding(nil), rows: tookOver(store.DeployCanceled), save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit},
		{name: "Override, a setting that builds nothing behind a Restart that ended the rollback", tweak: overriding(selecting(badImage)), save: "shutdown delay", reruns: badImage, pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateInProgress), func(d *store.Deploy) {
				d.ID, d.Trigger, d.RollbackOf, d.Commit = "dep-restart", store.TriggerRestart, "", badCommit
			}), as(rolledBack, inStatus(store.DeployCanceled), func(d *store.Deploy) {
				d.Generation, d.CancelReason = 3, "Canceled by restart dep-restart, which runs the live build"
			}), badLive, goodDeploy}},
		{name: "Override, a start command behind a standard deploy, whose code ships", tweak: overriding(nil), save: "start command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployBuildInProgress, badCommit), as(goodDeploy, inStatus(store.DeployLive))}},

		// A standard deploy ends it, whatever became of that deploy.
		{name: "after a standard deploy", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployLive, badCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "after a standard deploy that failed", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployBuildFailed, badCommit), rolledBack, badDeploy, goodDeploy}},

		{name: "after a standard deploy of a ref no commit was resolved for", save: "build command", pin: "v2", row: noCommit,
			rows:  []store.Deploy{later(store.TriggerAPI, store.DeployLive, ""), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy},
			tweak: func(a *appv1alpha1.App) { a.Spec.BuildCommit = "v2" }},
		{name: "after a settings change that built another branch's head", save: "build command", pin: "", row: noCommit,
			rows:  []store.Deploy{later(store.TriggerSettingsChange, store.DeployLive, ""), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy},
			tweak: func(a *appv1alpha1.App) { a.Spec.BuildCommit = "" }},

		{name: "after a standard deploy, on a service whose App never pinned a commit", save: "build command", pin: badCommit, row: badCommit,
			rows:  []store.Deploy{later(store.TriggerManual, store.DeployLive, badCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy},
			tweak: func(a *appv1alpha1.App) { a.Spec.BuildCommit = "" }},
		{name: "after a Save, rebuild, and deploy", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerConfigChange, store.DeployLive, badCommit), as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "after a rollback and a deploy of the stored build", save: "build command", pin: goodCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerAPI, store.DeployLive, goodCommit, func(d *store.Deploy) { d.Image, d.Repo = goodImage, "" }),
				as(rolledBack, inStatus(store.DeployDeactivated)), badDeploy, goodDeploy}},
		{name: "a deploy of the stored build after a failed deploy", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerAPI, store.DeployLive, goodCommit, func(d *store.Deploy) { d.Image, d.Repo = goodImage, "" }),
				as(badDeploy, inStatus(store.DeployBuildFailed)), goodDeploy}},
		{name: "a deploy of a canceled deploy's stored build over a live rollback", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerAPI, store.DeployLive, badCommit, func(d *store.Deploy) { d.Image, d.Repo = badImage, "" }),
				later(store.TriggerManual, store.DeployCanceled, badCommit), as(rolledBack, inStatus(store.DeployDeactivated)), goodDeploy}},
		{name: "a Restart after a failed deploy", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerRestart, store.DeployLive, goodCommit), as(badDeploy, inStatus(store.DeployBuildFailed)), goodDeploy}},
		{name: "after a canceled deploy with no rollback", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(badDeploy, inStatus(store.DeployCanceled)), as(goodDeploy, inStatus(store.DeployLive))}},

		// A standard deploy that was canceled never served (w6/m1170): a
		// release that builds nothing runs the live build, and names it. The
		// operator would otherwise build its pinned commit, or rerun its
		// artifact. A rollback live under it is that build.
		{name: "a setting that builds nothing after a canceled deploy", save: "shutdown delay", tweak: canceledAt("5"), reruns: goodImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "a setting that builds nothing after a rollback and a canceled deploy", save: "shutdown delay", tweak: canceledAt("5"), reruns: goodImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), rolledBack, badDeploy, goodDeploy}},
		{name: "a start command after a canceled deploy", save: "start command", tweak: canceledAt("5"), reruns: goodImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "a start command after a rollback and a canceled deploy", save: "start command", tweak: canceledAt("5"), reruns: goodImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), rolledBack, badDeploy, goodDeploy}},
		// LatestDeployCommit answers goodCommit here.
		{name: "a setting that builds nothing after a canceled deploy, behind one still in flight", save: "shutdown delay", tweak: canceledAt("5"), pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), as(badDeploy, inStatus(store.DeployUpdateInProgress)), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "a save held over a canceled deploy, which builds", save: "shutdown delay", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerManual, store.DeployCanceled, badCommit), as(goodDeploy, inStatus(store.DeployLive))},
			tweak: func(a *appv1alpha1.App) {
				canceledAt("5")(a)
				a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] = "6"
				a.Spec.HealthCheckPath = "/up"
			}},

		// With no rollback in force the last deploy's commit is built, as before.
		{name: "a build command with no rollback", rows: []store.Deploy{badLive, goodDeploy}, save: "build command", pin: badCommit, row: badCommit},
		{name: "a build command that corrects a failed build", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(badDeploy, inStatus(store.DeployBuildFailed)), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "after an environment save on the live build under that failed deploy", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{later(store.TriggerConfigChange, store.DeployLive, goodCommit), as(badDeploy, inStatus(store.DeployBuildFailed)), goodDeploy}},
		{name: "a rollback that failed", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, inStatus(store.DeployUpdateFailed)), badLive, goodDeploy}},

		// A saved start command builds when there is no live build of its own to rerun.
		{name: "a start command with no rollback", rows: []store.Deploy{badLive, goodDeploy}, save: "start command", reruns: badImage, pin: badCommit, row: badCommit},
		{name: "a start command corrected after a rerun failed on it", save: "start command", reruns: goodImage, pin: badCommit, row: goodCommit,
			rows: []store.Deploy{later(store.TriggerSettingsChange, store.DeployUpdateFailed, goodCommit, func(d *store.Deploy) { d.Image = goodImage }), rolledBack, badDeploy, goodDeploy}},
		{name: "a start command the failed deploy's code needs", save: "start command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(badDeploy, inStatus(store.DeployUpdateFailed)), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "a start command behind a deploy in flight", save: "start command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(badDeploy, inStatus(store.DeployBuildInProgress)), as(goodDeploy, inStatus(store.DeployLive))}},
		{name: "a start command before anything is live", rows: []store.Deploy{as(badDeploy, inStatus(store.DeployBuildFailed))}, save: "start command", pin: badCommit, row: badCommit},

		// Held saves (w8/m135, w32/060).
		{name: "a start command over a held build command, which keeps waiting", rows: rollbackHistory, save: "start command", reruns: goodImage, pin: badCommit, row: goodCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.BuildCommand = "npm run build" })},
		{name: "a start command over a held save, on a rollback's rebased image", save: "start command", reruns: rebasedImage, pin: badCommit, row: goodCommit,
			rows:  []store.Deploy{as(rolledBack, func(d *store.Deploy) { d.ResolvedImage = rebasedImage }), badDeploy, goodDeploy},
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/up" })},
		{name: "a start command over a held runtime change", rows: rollbackHistory, save: "start command", pin: goodCommit, row: goodCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.Runtime = "python" })},
		{name: "a start command over a held save, on a build of a runtime nothing recorded", save: "start command", pin: badCommit, row: badCommit,
			rows:  []store.Deploy{as(badLive, func(d *store.Deploy) { d.Runtime = "" })},
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/up" })},
		{name: "a build command over a held branch change", rows: rollbackHistory, save: "build command", pin: "", row: noCommit,
			tweak: holding(func(s *appv1alpha1.AppSpec) { s.Branch, s.BuildCommit = "next", "" })},

		// Commits that are not this repository's.
		{name: "a rollback to a deploy of the service's former repository", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{rolledBack, badDeploy, as(goodDeploy, func(d *store.Deploy) { d.Repo = "https://github.com/bex-co/old" })}},
		{name: "a rollback in a repository renamed since", rows: rollbackHistory, save: "build command", pin: goodCommit, row: goodCommit,
			tweak: func(a *appv1alpha1.App) { a.Spec.Repo = "https://github.com/bex-co/renamed" }},
		{name: "a rollback to a build source's build", save: "build command", pin: badCommit, row: badCommit,
			rows: []store.Deploy{as(rolledBack, func(d *store.Deploy) { d.BuildID = "bld-1" }), badDeploy, goodDeploy}},

		{name: "a save-only write", rows: rollbackHistory, ctx: WithSaveOnly, save: "build command", pin: badCommit},
		{name: "a suspended service", rows: rollbackHistory, tweak: func(a *appv1alpha1.App) { a.Spec.Suspended = true }, save: "start command", pin: badCommit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl, a := rolledBackService(t, tc.tweak)
			// LatestDeployCommit answers the newest row's commit.
			ds := &liveStore{live: tc.rows, fakeDeployStore: fakeDeployStore{prior: store.CommitInfo{Hash: goodCommit}}}
			ctx, trigger := context.Background(), store.TriggerSettingsChange
			if tc.ctx != nil {
				ctx = tc.ctx(ctx)
			}
			if tc.trigger != "" {
				trigger = tc.trigger
			}
			if err := (&Tracker{Store: ds, AdoptionWait: -1}).PatchLocked(ctx, cl, a, trigger, savedSettings[tc.save]); err != nil {
				t.Fatal(err)
			}
			stored := &appv1alpha1.App{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(a), stored); err != nil {
				t.Fatal(err)
			}
			selected := ""
			if ref := stored.Spec.ReleaseConfig; ref != nil && ref.Generation == 6 {
				selected = ref.Image
			}
			if selected != tc.reruns || stored.Spec.BuildCommit != tc.pin {
				t.Errorf("the release selects %q and pins %q, want %q and %q", selected, stored.Spec.BuildCommit, tc.reruns, tc.pin)
			}
			if tc.row == "" {
				if len(ds.created) != 0 {
					t.Errorf("deploy rows %+v, want none", ds.created)
				}
				return
			}
			if len(ds.created) != 1 || cmp.Or(ds.created[0].Commit, noCommit) != tc.row || ds.created[0].Image != tc.reruns {
				t.Errorf("deploy rows %+v, want one naming commit %s and image %q", ds.created, tc.row, tc.reruns)
			}
		})
	}
}

// rolledBackService is a native web service on the API server at generation 5,
// running release 4, a rollback, while spec.buildCommit names badCommit.
func rolledBackService(t *testing.T, tweak func(*appv1alpha1.App)) (client.Client, *appv1alpha1.App) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 5,
			Labels:      map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: testRepo, Branch: "main", BuildCommit: badCommit,
			Runtime: "node", BuildCommand: "npm install", StartCommand: "npm start",
			ReleaseConfig: &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: goodImage}},
		Status: appv1alpha1.AppStatus{ReleaseGeneration: 4, SelectedReleaseGeneration: 4, ActiveRevision: "rev-4"},
	}
	if tweak != nil {
		tweak(a)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(a).Build()
	read := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), read); err != nil {
		t.Fatal(err)
	}
	return cl, read
}

// A failed history read fails the save rather than building a commit on a
// guess.
func TestASavedSettingReportsAFailedHistoryRead(t *testing.T) {
	cl, a := rolledBackService(t, nil)
	boom := errors.New("db down")
	tr := &Tracker{Store: &liveStore{err: boom}, AdoptionWait: -1}
	if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, savedSettings["build command"]); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}
