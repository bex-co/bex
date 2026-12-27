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

package controller

import (
	"context"
	"maps"
	"slices"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w10/m866 fixtures: a cron job served from its own build, with a variable, a
// secret file and an env group value, each read from its release's snapshot.
const (
	m866Edited = "node edited.js"
	m866Group  = "evg-m866-env"
)

// m866Cron is a cron job whose artifact is already built (status names it),
// so a reconcile adopts its first release without dispatching a build.
func m866Cron(t *testing.T, runtime string) (*AppReconciler, client.Client, types.NamespacedName) {
	t.Helper()
	app := activeApp("tea-m866")
	app.UID = "m866-uid"
	app.Spec = appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *", Repo: w350Repo, Runtime: runtime,
		BuildCommand: "npm ci", StartCommand: w350Start,
		EnvFromSecret: "web-env", EnvFromSecrets: []string{m866Group}, FilesFromSecrets: []string{"web-files"},
	}
	if runtime == "docker" {
		app.Spec.BuildCommand, app.Spec.StartCommand, app.Spec.Command = "", "", w350Command
	}
	app.Generation = 1
	app.Status.ArtifactFingerprint = desiredAppReleaseIdentity(app.Spec).artifact
	app.Status.ArtifactImage = w350Native
	secret := func(name, key, value string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace},
			Data: map[string][]byte{key: []byte(value)}}
	}
	scheme := wakeScheme()
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(app, secret("web-env", "FOO", "one"), secret(m866Group, "GROUP", "one"), secret("web-files", "token.txt", "one")).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	r := wakeReconciler(cl, scheme)
	r.Registry = "zot.test:5000"
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	reconcileTwice(t, r, nn)
	live := m866App(t, cl, nn)
	if live.Status.ReleaseGeneration != 1 || live.Status.ConfigSnapshotGeneration != 1 || live.Status.ActiveRevision == "" {
		t.Fatalf("first release not served: %+v", live.Status)
	}
	return r, cl, nn
}

func m866App(t *testing.T, cl client.Client, nn types.NamespacedName) *appv1alpha1.App {
	t.Helper()
	app := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), nn, app); err != nil {
		t.Fatal(err)
	}
	return app
}

func m866Container(t *testing.T, cl client.Client, nn types.NamespacedName) corev1.Container {
	t.Helper()
	var cj batchv1.CronJob
	if err := cl.Get(context.Background(), nn, &cj); err != nil {
		t.Fatal(err)
	}
	for _, c := range cj.Spec.JobTemplate.Spec.Template.Spec.Containers {
		if c.Name == appContainerName {
			return c
		}
	}
	t.Fatal("cron template has no app container")
	return corev1.Container{}
}

// m866SaveOnly changes the three sources the way a Save-only write does: their
// values move, the App spec does not.
func m866SaveOnly(t *testing.T, cl client.Client, nn types.NamespacedName) {
	t.Helper()
	for name, key := range map[string]string{"web-env": "FOO", m866Group: "GROUP", "web-files": "token.txt"} {
		s := &corev1.Secret{}
		if err := cl.Get(context.Background(), types.NamespacedName{Namespace: nn.Namespace, Name: name}, s); err != nil {
			t.Fatal(err)
		}
		s.Data[key] = []byte("two")
		if err := cl.Update(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
}

// m866EditCommand saves a new command as the dashboard and the API do: a spec
// write that moves metadata.generation and stamps no release.
func m866EditCommand(t *testing.T, cl client.Client, nn types.NamespacedName, command string) {
	t.Helper()
	live := m866App(t, cl, nn)
	live.Spec.Command = command
	live.Generation++
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
}

// m866Values reads, from the Secrets the run's template names, the three
// values a run would see.
func m866Values(t *testing.T, cl client.Client, nn types.NamespacedName, c corev1.Container) map[string]string {
	t.Helper()
	read := func(name string) map[string][]byte {
		s := &corev1.Secret{}
		if err := cl.Get(context.Background(), types.NamespacedName{Namespace: nn.Namespace, Name: name}, s); err != nil {
			t.Fatal(err)
		}
		return s.Data
	}
	got := map[string]string{}
	for _, from := range c.EnvFrom {
		if from.SecretRef != nil {
			for k, v := range read(from.SecretRef.Name) {
				got[k] = string(v)
			}
		}
	}
	var cj batchv1.CronJob
	if err := cl.Get(context.Background(), nn, &cj); err != nil {
		t.Fatal(err)
	}
	for _, v := range cj.Spec.JobTemplate.Spec.Template.Spec.Volumes {
		if v.Projected == nil {
			continue
		}
		for _, src := range v.Projected.Sources {
			if src.Secret != nil {
				for k, val := range read(src.Secret.Name) {
					got[k] = string(val)
				}
			}
		}
	}
	return got
}

// TestNativeCronCommandEditReachesTheNextRunOnTheServedRelease is w10/m866's
// operator half. Render's dashboard saves a native cron's Command without a
// build (updateCronJobCommand), and since 2026-12-07 every run uses the
// values of the cron's last successful deploy. bex's command was release
// identity, so an edit opened a release whose config snapshot copied every
// Save-only variable, secret file and env group value into the runs after it.
// Now the edit reaches the next run on the release that serves: same release
// generation, same snapshot, the new command.
func TestNativeCronCommandEditReachesTheNextRunOnTheServedRelease(t *testing.T) {
	r, cl, nn := m866Cron(t, "node")
	before := m866Container(t, cl, nn)
	if want := map[string]string{"FOO": "one", "GROUP": "one", "token.txt": "one"}; !maps.Equal(m866Values(t, cl, nn, before), want) {
		t.Fatalf("first release reads %v, want %v", m866Values(t, cl, nn, before), want)
	}

	m866SaveOnly(t, cl, nn)
	m866EditCommand(t, cl, nn, m866Edited)
	reconcileTwice(t, r, nn)

	live := m866App(t, cl, nn)
	if live.Status.ReleaseGeneration != 1 || live.Status.ConfigSnapshotGeneration != 1 {
		t.Fatalf("command edit opened release %d (snapshot %d), want the served release 1",
			live.Status.ReleaseGeneration, live.Status.ConfigSnapshotGeneration)
	}
	if live.Status.Phase != appv1alpha1.PhaseRunning || live.Status.ObservedGeneration != live.Generation {
		t.Fatalf("phase %s observed %d of %d, want Running and caught up", live.Status.Phase, live.Status.ObservedGeneration, live.Generation)
	}
	after := m866Container(t, cl, nn)
	if len(after.Command) != 0 || !slices.Equal(after.Args, nativeStartArgs(m866Edited)) {
		t.Fatalf("run command %q args %q, want the edited command under the native entrypoint", after.Command, after.Args)
	}
	if after.Image != before.Image || !slices.EqualFunc(after.EnvFrom, before.EnvFrom, func(a, b corev1.EnvFromSource) bool {
		return a.SecretRef != nil && b.SecretRef != nil && a.SecretRef.Name == b.SecretRef.Name
	}) {
		t.Fatalf("run image/env moved: %s %+v, want %s %+v", after.Image, after.EnvFrom, before.Image, before.EnvFrom)
	}
	if got, want := m866Values(t, cl, nn, after), map[string]string{"FOO": "one", "GROUP": "one", "token.txt": "one"}; !maps.Equal(got, want) {
		t.Fatalf("after the command edit the run reads %v, want the deployed %v", got, want)
	}
	// The release record names the command the runs execute, so the saved
	// configuration reads as live.
	rec, err := r.readRuntimeConfigRecord(context.Background(), live, 1)
	if err != nil {
		t.Fatal(err)
	}
	if rec.spec.Command == nil || *rec.spec.Command != m866Edited {
		t.Fatalf("release record command = %v, want %q", rec.spec.Command, m866Edited)
	}
}

// A Docker cron's Docker Command starts a build and a deploy on Render
// (updateCronJobDockerCommand returns build { id }), so its command stays a
// release, and that release reads the values saved for it, as Render's deploy
// does.
func TestDockerCronCommandEditStaysARelease(t *testing.T) {
	r, cl, nn := m866Cron(t, "docker")
	m866SaveOnly(t, cl, nn)
	m866EditCommand(t, cl, nn, m866Edited)
	reconcileTwice(t, r, nn)

	live := m866App(t, cl, nn)
	if live.Status.ReleaseGeneration != 2 || live.Status.ConfigSnapshotGeneration != 2 {
		t.Fatalf("docker command edit release %d (snapshot %d), want release 2", live.Status.ReleaseGeneration, live.Status.ConfigSnapshotGeneration)
	}
	c := m866Container(t, cl, nn)
	if !slices.Equal(c.Command, shellCommand(m866Edited)) {
		t.Fatalf("docker cron command %q, want the edited command through the shell", c.Command)
	}
	if got, want := m866Values(t, cl, nn, c), map[string]string{"FOO": "two", "GROUP": "two", "token.txt": "two"}; !maps.Equal(got, want) {
		t.Fatalf("docker command release reads %v, want the values its deploy carried %v", got, want)
	}
}

// The two planes agree on a cron's command: bex-api's deploy-history gate
// (SpecRollsRelease) opens no deploy for an edit the operator's fingerprint
// does not roll, and a deploy for one it does. A native cron's start command
// is still a build input (w8/m69), and a runtime switch still rolls.
func TestCronCommandIdentityFollowsTheBuild(t *testing.T) {
	native := w350Cron(nil).Spec
	cases := []struct {
		name  string
		base  appv1alpha1.AppSpec
		edit  func(*appv1alpha1.AppSpec)
		rolls bool
	}{
		{"native command", native, func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, false},
		{"native command cleared", native, func(s *appv1alpha1.AppSpec) { s.Command = "" }, false},
		{"native builder without a runtime", w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime, s.Builder = "", "native" }).Spec,
			func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, false},
		{"native start command", native, func(s *appv1alpha1.AppSpec) { s.StartCommand = m866Edited }, true},
		{"native command with a runtime switch", native, func(s *appv1alpha1.AppSpec) { s.Command, s.Runtime = m866Edited, "docker" }, true},
		{"docker command", w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime = "docker" }).Spec,
			func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, true},
		{"buildpack command", w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime, s.Builder = "", "buildpack" }).Spec,
			func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, true},
		{"prebuilt image command", w350Cron(func(s *appv1alpha1.AppSpec) { s.Repo, s.Image, s.Runtime = "", w350Docker, "image" }).Spec,
			func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, true},
		{"linked native command", w350Cron(func(s *appv1alpha1.AppSpec) {
			s.Repo, s.Runtime, s.Builder, s.BuildCommand = "", "", "", ""
			s.BuildSource = &appv1alpha1.BuildSourceLink{Name: "carrier", Image: "img:1"}
		}).Spec, func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			changed := tc.base
			tc.edit(&changed)
			operator := desiredAppReleaseIdentity(changed).release != desiredAppReleaseIdentity(tc.base).release
			backend := appv1alpha1.SpecRollsRelease(tc.base, changed)
			if operator != tc.rolls || backend != tc.rolls {
				t.Fatalf("operator rolls=%v, SpecRollsRelease=%v, want %v", operator, backend, tc.rolls)
			}
		})
	}
	// appv1alpha1 cannot import the operator, so it repeats effectiveBuilder's
	// native runtimes; the two must name the same crons.
	for _, runtime := range []string{"", "docker", "image", "elixir", "go", "node", "python", "ruby", "rust", "unknown"} {
		for _, builder := range []string{"", "auto", "buildpack", "dockerfile", "native"} {
			spec := w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime, s.Builder = runtime, builder }).Spec
			if got, want := appv1alpha1.CronCommandOperational(spec), effectiveBuilder(spec) == build.BuilderNative; got != want {
				t.Errorf("runtime %q builder %q: CronCommandOperational=%v, operator native=%v", runtime, builder, got, want)
			}
		}
	}
	// release-v1 fingerprints keep the command, as the operators that stored
	// them computed them, so legacy adoption still recognizes them.
	edited := native
	edited.Command = m866Edited
	if legacyReleaseFingerprint(native) == legacyReleaseFingerprint(edited) {
		t.Fatal("release-v1 fingerprint dropped a native cron's command")
	}
}

// An operator before w10/m866 fingerprinted a native cron's command. Its
// status fingerprint is rebased, from the saved spec or from the spec a held
// release was adopted with, so the upgrade opens no release: a new release
// would snapshot every saved-only value into the runs.
func TestNativeCronCommandFingerprintIsAdopted(t *testing.T) {
	ctx := context.Background()
	t.Run("saved spec", func(t *testing.T) {
		app := w350Cron(nil)
		app.Generation, app.Status.ReleaseGeneration = 4, 3
		app.Status.ArtifactFingerprint = desiredAppReleaseIdentity(app.Spec).artifact
		app.Status.ReleaseFingerprint = commandReleaseFingerprint(app.Spec, "")
		if app.Status.ReleaseFingerprint == desiredAppReleaseIdentity(app.Spec).release {
			t.Fatal("fixture: the pre-m866 fingerprint equals today's")
		}
		r := m202Reconciler(t, app, 0, nil)
		if err := r.adoptOlderReleaseIdentity(ctx, app); err != nil {
			t.Fatal(err)
		}
		if app.Status.ReleaseFingerprint != desiredAppReleaseIdentity(app.Spec).release {
			t.Fatal("pre-m866 fingerprint of the saved spec not adopted")
		}
		if d := prepareAppReleaseDecision(app, nil); d.releaseChanged || d.artifactChanged || app.Status.ReleaseGeneration != 3 {
			t.Fatalf("upgrade opened a release: %+v, generation %d", d, app.Status.ReleaseGeneration)
		}
	})
	t.Run("held release", func(t *testing.T) {
		adopted := w350Cron(nil)
		app := w350Cron(func(s *appv1alpha1.AppSpec) { s.BuildCommand = "npm ci --omit=dev" })
		app.Generation, app.Status.ReleaseGeneration = 5, 3
		app.Status.ReleaseFingerprint = commandReleaseFingerprint(adopted.Spec, "")
		r := m202Reconciler(t, app, 3, &runtimeConfigRecord{spec: releaseRecordSpec(adopted), adopted: &adopted.Spec})
		if err := r.adoptOlderReleaseIdentity(ctx, app); err != nil {
			t.Fatal(err)
		}
		if app.Status.ReleaseFingerprint != desiredAppReleaseIdentity(adopted.Spec).release {
			t.Fatal("pre-m866 fingerprint of the held release's spec not adopted")
		}
	})
	t.Run("another change is not adopted", func(t *testing.T) {
		app := w350Cron(nil)
		other := app.Spec
		other.BuildCommand = "npm ci --omit=dev"
		app.Status.ReleaseGeneration = 3
		app.Status.ReleaseFingerprint = commandReleaseFingerprint(other, "")
		r := m202Reconciler(t, app, 0, nil)
		if err := r.adoptOlderReleaseIdentity(ctx, app); err != nil {
			t.Fatal(err)
		}
		if app.Status.ReleaseFingerprint != commandReleaseFingerprint(other, "") {
			t.Fatal("a fingerprint of other settings was rebased")
		}
	})
	t.Run("a record's settings fingerprint", func(t *testing.T) {
		app := w350Cron(nil)
		settings := appv1alpha1.SettingsIdentitySpec(app.Spec)
		for _, fp := range []string{commandReleaseFingerprint(settings, ""), commandReleaseFingerprint(settings, buildSettingsFingerprint(app.Spec))} {
			if !recordedSettingsMatch(appv1alpha1.ReleaseRecordSpec{SettingsFingerprint: fp}, app.Spec) {
				t.Fatal("a pre-m866 record of the saved settings reads as an undeployed change")
			}
		}
	})
}

// Whatever release serves, a native cron's runs read its saved command: a
// Restart or rollback (a record-rendered release) and a release held behind a
// save bring back their build and environment, not an older command. A Docker
// cron's command is release identity and stays the release's.
func TestNativeCronRunsReadTheSavedCommand(t *testing.T) {
	recorded := &runtimeConfigRecord{spec: appv1alpha1.ReleaseRecordSpec{Version: 1, StartCommand: w350Start, Command: new("node old.js")}}
	native := w350Cron(func(s *appv1alpha1.AppSpec) { s.Command = m866Edited })
	if got := recorded.projectRuntimeApp(native).Spec.Command; got != m866Edited {
		t.Errorf("native cron selected release runs %q, want the saved %q", got, m866Edited)
	}
	docker := w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime, s.Command = "docker", m866Edited })
	if got := recorded.projectRuntimeApp(docker).Spec.Command; got != "node old.js" {
		t.Errorf("docker cron selected release runs %q, want its recorded command", got)
	}

	adopted := w350Cron(nil).Spec
	if got := releaseView(native.Spec, adopted).Command; got != m866Edited {
		t.Errorf("native cron held release view runs %q, want the saved %q", got, m866Edited)
	}
	if got := releaseView(docker.Spec, w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime = "docker" }).Spec).Command; got != w350Command {
		t.Errorf("docker cron held release view runs %q, want the adopted %q", got, w350Command)
	}
}

// While the next release builds, the served CronJob keeps its template, and a
// native cron's command edit still reaches the next run (and manual runs)
// through it, launched as the served native image launches.
func TestNativeCronCommandEditReachesRunsDuringABuild(t *testing.T) {
	ctx := context.Background()
	served := w350Cron(nil)
	tmplOf := func(app *appv1alpha1.App, launch launchMode) corev1.PodTemplateSpec {
		return (&AppReconciler{}).cronPodSpec(app, w350Native, 0, nil, launch, "")
	}
	for name, tc := range map[string]struct {
		app  *appv1alpha1.App
		want []string // the app container's args after the carry; nil = unchanged
	}{
		"native":         {w350Cron(func(s *appv1alpha1.AppSpec) { s.Command = m866Edited }), nativeStartArgs(m866Edited)},
		"command unset":  {w350Cron(func(s *appv1alpha1.AppSpec) { s.Command = "" }), nil},
		"docker command": {w350Cron(func(s *appv1alpha1.AppSpec) { s.Runtime, s.Command = "docker", m866Edited }), nil},
	} {
		t.Run(name, func(t *testing.T) {
			app := tc.app.DeepCopy()
			app.Status.ActiveRevision, app.Status.ReleaseGeneration = "rev-1", 2
			tmpl := tmplOf(served, launchUnknown)
			tmpl.Spec.Containers[0].Name = appContainerName
			r := m202Reconciler(t, app, 1, &runtimeConfigRecord{spec: releaseRecordSpec(served), template: tmpl})
			held := *tmpl.DeepCopy()
			if err := r.carrySavedCronCommand(ctx, app, &held); err != nil {
				t.Fatal(err)
			}
			want := tmpl.Spec.Containers[0].Args
			if tc.want != nil {
				want = tc.want
			}
			if c := held.Spec.Containers[0]; len(c.Command) != 0 || !slices.Equal(c.Args, want) {
				t.Fatalf("held template command %q args %q, want args %q", c.Command, c.Args, want)
			}
		})
	}
}
