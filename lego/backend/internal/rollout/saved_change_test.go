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
	"encoding/json"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// savedOver is a service whose release 4 serves, release 5 was requested after
// it when ahead, and a save at generation 6 waits for the next deploy.
type savedOver struct {
	app     *appv1alpha1.App
	live    appv1alpha1.AppSpec // what release 4 runs
	next    appv1alpha1.AppSpec // what release 5 runs
	built   string              // the build settings of the image release 4 reruns, "" when it built its own
	rows    []store.Deploy
	env     string // the variable as saved, "v" when release 4 took its copy
	ships   string // the variable release 5 took its copy of, "v" when empty
	source  string // the reference release 4's image digest was resolved from
	missing string // a Secret that is gone
	history error  // the deploy history's
}

func (s *savedOver) ahead() {
	s.app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "5"
	s.rows = append(s.rows, store.Deploy{Generation: 5, Status: store.DeployUpdateInProgress})
}

func (s *savedOver) objects(t *testing.T) []client.Object {
	t.Helper()
	secret := func(name string, data map[string][]byte) client.Object {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: s.app.Namespace}, Data: data}
	}
	record := func(generation int64, spec appv1alpha1.AppSpec, built string) client.Object {
		rec := appv1alpha1.ReleaseRecordSpec{Version: 1, SettingsFingerprint: appv1alpha1.ReleaseSettingsFingerprint(spec), EnvFromSecret: spec.EnvFromSecret}
		if built != "" {
			rec.SettingsFingerprint, rec.BuildSettingsFingerprint = appv1alpha1.SelectedSettingsFingerprint(spec, built), built
		}
		if generation == 4 {
			rec.ImageSource = s.source
		}
		data := map[string][]byte{}
		for key, v := range map[string]any{appv1alpha1.ReleaseRecordSpecKey: rec, appv1alpha1.ReleaseRecordAdoptedSpecKey: spec} {
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			data[key] = raw
		}
		return secret(appv1alpha1.ReleaseRecordName(s.app.Name, generation), data)
	}
	var out []client.Object
	for _, o := range []client.Object{
		record(4, s.live, s.built), record(5, s.next, ""),
		secret("web-env", map[string][]byte{"A": []byte(s.env)}),
		secret(appv1alpha1.AppReleaseSnapshotName("web", "web-env", 4), map[string][]byte{"A": []byte("v")}),
		secret(appv1alpha1.AppReleaseSnapshotName("web", "web-env", 5), map[string][]byte{"A": []byte(cmp.Or(s.ships, "v"))}),
	} {
		if o.GetName() != s.missing {
			out = append(out, o)
		}
	}
	return out
}

// w34-routine/658: the App a save left says what the operator is about to
// record of it, whatever its status said before the save.
func TestSettleSavedChange(t *testing.T) {
	const (
		saved      = appv1alpha1.UndeployedReasonSaved
		historical = appv1alpha1.UndeployedReasonHistoricalRelease
		override   = appv1alpha1.UndeployedReasonImageOverride
	)
	type status struct {
		reason   string // "" when nothing waits
		applying bool
	}
	image := func(s *savedOver) {
		for _, spec := range []*appv1alpha1.AppSpec{&s.app.Spec, &s.live, &s.next} {
			spec.Repo, spec.Branch, spec.Runtime, spec.BuildCommand, spec.Image = "", "", "", "", savedTag
		}
	}
	static := func(s *savedOver) {
		s.app.Spec.Type, s.live.Type, s.next.Type = appv1alpha1.TypeStaticSite, appv1alpha1.TypeStaticSite, appv1alpha1.TypeStaticSite
		s.app.Status.ServedSettingsFingerprint = appv1alpha1.ReleaseSettingsFingerprint(s.live)
		s.app.Status.ReleaseSettingsFingerprint = s.app.Status.ServedSettingsFingerprint
	}
	// first makes release 4 a service's first one, which has not served.
	first := func(s *savedOver, phase appv1alpha1.AppPhase) {
		s.app.Status.ActiveRevision, s.app.Status.ServedSettingsFingerprint, s.app.Status.Phase = "", "", phase
	}
	canceled := func(s *savedOver) {
		first(s, appv1alpha1.PhaseCanceled)
		s.app.Status.ReleaseGeneration = 0
		s.app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "4"
	}
	for _, tc := range []struct {
		name  string
		setup func(*savedOver)
		want  status
	}{
		{"a setting", func(s *savedOver) { s.app.Spec.BuildCommand = "make" }, status{reason: saved}},
		{"a plan", func(s *savedOver) { s.app.Spec.Tier = "pro" }, status{reason: saved}},
		{"the live settings put back", func(s *savedOver) { s.app.Spec.RestartedAt = "2026-12-26T00:00:00Z" }, status{}},
		{"the live settings put back over a saved variable", func(s *savedOver) { s.env = "new" }, status{reason: saved}},
		{"the live settings put back over a staged group link", func(s *savedOver) {
			s.app.Annotations[appv1alpha1.AnnotationPendingGroupLinks] = `{"env":{"add":["evg-x"]}}`
		}, status{reason: saved}},
		{"a live release with no copy of the variables", func(s *savedOver) { s.missing = appv1alpha1.AppReleaseSnapshotName("web", "web-env", 4) }, status{reason: saved}},
		{"a live release with no record", func(s *savedOver) { s.missing = appv1alpha1.ReleaseRecordName("web", 4) }, status{reason: saved}},

		{"a setting, while a deploy runs the live settings again", func(s *savedOver) { s.ahead(); s.app.Spec.BuildCommand = "make" }, status{reason: saved}},
		{"a setting, over one a deploy in progress applies", func(s *savedOver) {
			s.ahead()
			s.next.BuildCommand, s.app.Spec.BuildCommand, s.app.Spec.Tier = "make", "make", "pro"
		}, status{reason: saved}},
		{"the setting a deploy in progress applies, put back", func(s *savedOver) { s.ahead(); s.next.BuildCommand, s.app.Spec.BuildCommand = "make", "make" }, status{saved, true}},
		{"the same once that deploy ended", func(s *savedOver) {
			s.ahead()
			s.next.BuildCommand, s.app.Spec.BuildCommand, s.rows[0].Status = "make", "make", store.DeployBuildFailed
		}, status{reason: saved}},
		{"the same before the operator took that deploy up", func(s *savedOver) {
			s.ahead()
			s.next.BuildCommand, s.app.Spec.BuildCommand, s.missing = "make", "make", appv1alpha1.ReleaseRecordName("web", 5)
		}, status{reason: saved}},
		{"a Restart in progress, which applies nothing", func(s *savedOver) {
			s.ahead()
			s.next.BuildCommand, s.app.Spec.BuildCommand = "make", "make"
			s.next.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 5, SourceGeneration: 4, Image: goodImage}
		}, status{reason: saved}},

		{"a setting over a rollback", func(s *savedOver) {
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: goodImage}
			s.app.Spec.StartCommand = "make run"
		}, status{reason: historical}},
		{"the settings of a rollback put back", func(s *savedOver) {
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: goodImage}
			s.built = appv1alpha1.BuildSettingsFingerprint(s.live)
		}, status{}},
		{"the same over a target recorded before build settings, which does not tell", func(s *savedOver) {
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 1, Image: goodImage}
		}, status{reason: historical}},
		{"the live settings put back over an environment save that left a build setting", func(s *savedOver) {
			s.built = appv1alpha1.BuildSettingsFingerprint(s.live) // built before "make" was saved
			s.live.BuildCommand, s.app.Spec.BuildCommand = "make", "make"
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: goodImage}
		}, status{reason: saved}},
		{"that build setting put back too", func(s *savedOver) {
			s.built = appv1alpha1.BuildSettingsFingerprint(s.live)
			s.live.BuildCommand = "make"
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: goodImage}
		}, status{}},

		{"an image service's settings put back", image, status{}},
		{"an image service's settings put back while one deploy's image runs", func(s *savedOver) {
			image(s)
			s.app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideTag}
		}, status{reason: override}},
		{"the same, told by the deploy history", func(s *savedOver) {
			image(s)
			s.live.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, Image: overrideTag}
			s.rows = []store.Deploy{{Generation: 4, Status: store.DeployLive, Image: overrideTag}}
		}, status{reason: override}},

		{"the same, which the deploy history cannot tell", func(s *savedOver) {
			image(s)
			s.app.Annotations[appv1alpha1.AnnotationReleaseGeneration], s.history = "5", errors.New("db down")
		}, status{reason: saved}},
		{"an image service's settings put back over a Restart of the saved tag's digest", func(s *savedOver) {
			image(s)
			s.built, s.source = appv1alpha1.BuildSettingsFingerprint(s.live), savedTag
			s.app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 4, SourceGeneration: 3, Image: savedDigest}
		}, status{}},

		// w34-routine/660: before anything has served, release 4 is the one being
		// built, or the last one tried.
		{"a setting while the first release builds", func(s *savedOver) { first(s, appv1alpha1.PhaseBuilding); s.app.Spec.StartCommand = "make run" }, status{reason: saved}},
		{"a setting while the first release rolls out", func(s *savedOver) { first(s, appv1alpha1.PhaseDeploying); s.app.Spec.Tier = "pro" }, status{reason: saved}},
		{"the first release's settings put back while it builds", func(s *savedOver) { first(s, appv1alpha1.PhaseBuilding) }, status{}},
		{"the same over a saved variable", func(s *savedOver) { first(s, appv1alpha1.PhaseBuilding); s.env = "new" }, status{reason: saved}},
		{"a setting after the first release failed", func(s *savedOver) { first(s, appv1alpha1.PhaseFailed); s.app.Spec.StartCommand = "make run" }, status{reason: saved}},
		{"the first release's settings put back after it failed", func(s *savedOver) { first(s, appv1alpha1.PhaseFailed) }, status{}},
		{"a setting after the first release was canceled", func(s *savedOver) { canceled(s); s.app.Spec.StartCommand = "make run" }, status{reason: saved}},
		{"the first release's settings put back after it was canceled", canceled, status{}},
		{"a setting after a first deploy that was canceled before the operator took it up", func(s *savedOver) {
			canceled(s)
			s.missing = appv1alpha1.ReleaseRecordName("web", 4)
		}, status{reason: saved}},
		{"a setting behind the first build and a deploy queued behind it", func(s *savedOver) {
			first(s, appv1alpha1.PhaseBuilding)
			s.ahead()
			s.app.Spec.StartCommand, s.missing = "make run", appv1alpha1.ReleaseRecordName("web", 5)
		}, status{reason: saved}},
		{"a setting over a deploy just requested after the first release failed", func(s *savedOver) {
			first(s, appv1alpha1.PhaseFailed)
			s.ahead()
			s.missing = appv1alpha1.ReleaseRecordName("web", 5)
		}, status{reason: saved}},
		{"an image service's settings put back while its first release rolls out", func(s *savedOver) { image(s); first(s, appv1alpha1.PhaseDeploying) }, status{}},
		{"a static site's setting while its first release builds", func(s *savedOver) {
			static(s)
			first(s, appv1alpha1.PhaseBuilding)
			s.app.Spec.PublishPath = "out"
		}, status{reason: saved}},
		{"a static site's first settings put back while it builds", func(s *savedOver) { static(s); first(s, appv1alpha1.PhaseBuilding) }, status{}},
		{"a static site's first settings put back after it was canceled", func(s *savedOver) { static(s); canceled(s) }, status{}},
		{"a static site's setting over a deploy just requested after its first release failed", func(s *savedOver) {
			static(s)
			first(s, appv1alpha1.PhaseFailed)
			s.ahead()
		}, status{reason: saved}},

		{"a static site's setting", func(s *savedOver) { static(s); s.app.Spec.PublishPath = "out" }, status{reason: saved}},
		{"a static site's live settings put back", static, status{}},
		{"a static site's live settings put back over a staged group link", func(s *savedOver) {
			static(s)
			s.app.Annotations[appv1alpha1.AnnotationPendingGroupLinks] = `{"env":{"add":["evg-x"]}}`
		}, status{reason: saved}},
		// w34-routine/662: a variable that waits keeps the field.
		{"a static site's live settings put back over a saved variable", func(s *savedOver) { static(s); s.env = "new" }, status{reason: saved}},
		{"the same with no copy of the variables", func(s *savedOver) {
			static(s)
			s.env, s.missing = "new", appv1alpha1.AppReleaseSnapshotName("web", "web-env", 4)
		}, status{}},
		{"the same while a deploy builds that variable", func(s *savedOver) {
			static(s)
			s.ahead()
			s.app.Status.ReleaseGeneration, s.env, s.ships = 5, "new", "new"
		}, status{}},
		{"the same once that deploy failed", func(s *savedOver) {
			static(s)
			s.ahead()
			s.app.Status.ReleaseGeneration, s.env, s.ships, s.rows[0].Status = 5, "new", "new", store.DeployBuildFailed
		}, status{reason: saved}},
		{"the same while it builds and a deploy behind it was canceled", func(s *savedOver) {
			static(s)
			s.ahead()
			s.app.Status.ReleaseGeneration, s.env, s.ships = 5, "new", "new"
			for key, generation := range map[string]string{appv1alpha1.AnnotationReleaseGeneration: "6", appv1alpha1.AnnotationCanceledReleaseGeneration: "6",
				appv1alpha1.AnnotationSurvivingReleaseGeneration: "5", appv1alpha1.AnnotationPendingSourceGeneration: "7"} {
				s.app.Annotations[key] = generation
			}
		}, status{}},
		{"a static site's first settings put back over a variable saved while it builds", func(s *savedOver) {
			static(s)
			first(s, appv1alpha1.PhaseBuilding)
			s.env = "new"
		}, status{reason: saved}},
		{"a static site's live settings put back while a deploy publishes others", func(s *savedOver) {
			static(s)
			s.ahead()
			s.next.PublishPath = "out"
			s.app.Status.ReleaseSettingsFingerprint = appv1alpha1.ReleaseSettingsFingerprint(s.next)
		}, status{reason: saved}},
		{"the same once that deploy failed", func(s *savedOver) {
			static(s)
			s.ahead()
			s.next.PublishPath, s.rows[0].Status = "out", store.DeployBuildFailed
			s.app.Status.ReleaseSettingsFingerprint = appv1alpha1.ReleaseSettingsFingerprint(s.next)
		}, status{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each status the operator may have recorded before the save.
			for _, before := range []status{{}, {reason: saved}, {saved, true}} {
				spec := appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: testRepo, Branch: "main", Runtime: "node",
					BuildCommand: "npm install", StartCommand: "npm start", EnvFromSecret: "web-env"}
				s := &savedOver{live: spec, next: spec, env: "v", app: &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 6,
						Labels: map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"},
						Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4",
							appv1alpha1.AnnotationPendingSourceGeneration: "6"}},
					Spec: spec, Status: appv1alpha1.AppStatus{ReleaseGeneration: 4, ActiveRevision: "rev-4"}}}
				tc.setup(s)
				st := &s.app.Status
				st.UndeployedChanges, st.UndeployedChangesReason, st.UndeployedChangesApplying = before.reason != "", before.reason, before.applying
				tr := &Tracker{Store: &runningStore{liveStore{live: s.rows, err: s.history}}}
				tr.SettleSavedChange(t.Context(), fake.NewClientBuilder().WithScheme(savedChangeScheme(t)).WithObjects(s.objects(t)...).Build(), s.app)
				if got := (status{st.UndeployedChangesReason, st.UndeployedChangesApplying}); got != tc.want || st.UndeployedChanges != (tc.want.reason != "") {
					t.Errorf("over %+v: undeployed %v, %+v; want %+v", before, st.UndeployedChanges, got, tc.want)
				}
			}
		})
	}
}

func savedChangeScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{appv1alpha1.AddToScheme, corev1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	return scheme
}

// A status the operator does not rewrite for the save stands: nothing is held
// for a deploy, or the first release still takes the save up. A save whose evidence cannot be read
// has landed all the same, and waits.
func TestSettleSavedChangeKeepsOrFallsBack(t *testing.T) {
	boom := errors.New("etcd down")
	unread := fake.NewClientBuilder().WithScheme(savedChangeScheme(t)).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return boom
		}}).Build()
	app := func(stamped, pending, revision string) *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"},
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: stamped, appv1alpha1.AnnotationPendingSourceGeneration: pending}},
			Status: appv1alpha1.AppStatus{ActiveRevision: revision}}
	}
	building := func(policy string) *appv1alpha1.App {
		a := app("1", "2", "")
		a.Labels[appv1alpha1.LabelOverlappingDeployPolicy] = policy
		a.Status.ReleaseGeneration, a.Status.Phase = 1, appv1alpha1.PhaseBuilding
		return a
	}
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		want string // the reason, "" when nothing waits
	}{
		{"nothing held", app("6", "5", "rev-4"), ""},
		{"a first release not taken up yet", app("1", "2", ""), ""},
		{"a first build that the Override policy replaces", building(appv1alpha1.OverlappingDeployPolicyOverride), ""},
		{"a first build whose record cannot be read", building(""), appv1alpha1.UndeployedReasonSaved},
		{"the release record cannot be read", app("4", "5", "rev-4"), appv1alpha1.UndeployedReasonSaved},
	} {
		(&Tracker{Store: &liveStore{}}).SettleSavedChange(t.Context(), unread, tc.app)
		if st := tc.app.Status; st.UndeployedChanges != (tc.want != "") || st.UndeployedChangesReason != tc.want || st.UndeployedChangesApplying {
			t.Errorf("%s: %v %q applying %v, want %q", tc.name, st.UndeployedChanges, st.UndeployedChangesReason, st.UndeployedChangesApplying, tc.want)
		}
	}
	// CR-only mode has no deploy history, and no Tracker.
	for command, want := range map[string]string{"npm start": "", "make run": appv1alpha1.UndeployedReasonSaved} {
		a := app("4", "5", "rev-4")
		a.Spec.StartCommand = "npm start"
		s := &savedOver{app: a, live: a.Spec, next: a.Spec}
		cl := fake.NewClientBuilder().WithScheme(savedChangeScheme(t)).WithObjects(s.objects(t)...).Build()
		a.Spec.StartCommand = command
		(*Tracker)(nil).SettleSavedChange(t.Context(), cl, a)
		if got := a.Status.UndeployedChangesReason; got != want {
			t.Errorf("without a deploy history a saved %q reads %q, want %q", command, got, want)
		}
	}
}

// A save that opened its deploy waits for that deploy alone, whatever the
// operator had recorded before it (w7/m1098).
func TestSettleOpenedChange(t *testing.T) {
	const saved, historical, override = appv1alpha1.UndeployedReasonSaved, appv1alpha1.UndeployedReasonHistoricalRelease, appv1alpha1.UndeployedReasonImageOverride
	first := func(s *savedOver) { s.app.Status.ActiveRevision, s.app.Status.ServedTier = "", "" }
	for _, tc := range []struct {
		name   string
		setup  func(*savedOver)
		before string // the reason recorded before the save
		want   string // "" when nothing waits
	}{
		{name: "a setting", want: saved},
		{name: "a setting over one that waited", before: saved, want: saved},
		{name: "behind a release that runs an earlier configuration", before: historical, want: historical},
		{name: "a first release, which carries it", setup: first},
		{name: "a static site", setup: func(s *savedOver) { s.app.Spec.Type = appv1alpha1.TypeStaticSite }},
		{name: "the settings that already run", setup: func(s *savedOver) { s.app.Spec.BuildCommand = s.live.BuildCommand }},
		{name: "behind an image override", before: override, want: saved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: testRepo, Branch: "main", Runtime: "node",
				BuildCommand: "npm install", StartCommand: "npm start", EnvFromSecret: "web-env"}
			s := &savedOver{live: spec, next: spec, env: "v", app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Generation: 6,
					Labels:      map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web"},
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "6"}},
				Spec: spec, Status: appv1alpha1.AppStatus{ReleaseGeneration: 4, ActiveRevision: "rev-4", ServedTier: "free",
					UndeployedChanges: tc.before != "", UndeployedChangesReason: tc.before}}}
			s.app.Spec.BuildCommand = "make"
			if tc.setup != nil {
				tc.setup(s)
			}
			tr := &Tracker{Store: &runningStore{liveStore{}}}
			tr.SettleOpenedChange(t.Context(), fake.NewClientBuilder().WithScheme(savedChangeScheme(t)).WithObjects(s.objects(t)...).Build(), s.app)
			st := s.app.Status
			if st.UndeployedChanges != (tc.want != "") || st.UndeployedChangesReason != tc.want || st.UndeployedChangesApplying != (tc.want != "") {
				t.Errorf("undeployed %v %q applying %v, want %q applying %v", st.UndeployedChanges, st.UndeployedChangesReason, st.UndeployedChangesApplying, tc.want, tc.want != "")
			}
		})
	}
}
