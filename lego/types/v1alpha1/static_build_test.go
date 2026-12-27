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

package v1alpha1

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// siteSecrets is what a static site's releases left on the cluster.
type siteSecrets map[string]map[string][]byte

func (s siteSecrets) read(name string) (map[string][]byte, error) { return s[name], nil }

// release records generation of site "web": a build that read value from
// web-env, or a copy of the publication at prefix, whose own copy of web-env
// holds value all the same.
func (s siteSecrets) release(t *testing.T, generation int64, value, prefix string) {
	t.Helper()
	adopted := AppSpec{Type: TypeStaticSite, EnvFromSecret: "web-env"}
	if prefix != "" {
		adopted.ReleaseConfig = &ReleaseConfigReference{Generation: generation, StaticPrefix: prefix}
	}
	data := map[string][]byte{}
	for key, v := range map[string]any{ReleaseRecordAdoptedSpecKey: adopted, ReleaseRecordSpecKey: ReleaseRecordSpec{Version: 1, EnvFromSecret: "web-env"}} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		data[key] = raw
	}
	s[ReleaseRecordName("web", generation)] = data
	s[AppReleaseSnapshotName("web", "web-env", generation)] = map[string][]byte{"A": []byte(value)}
}

// StaticBuildGeneration follows a copy only to the earlier release its prefix names; one
// that names no earlier release has no build. A site restarted more often than
// the operator's window is deep still has the build it serves (w34-routine/654).
func TestStaticBuildGenerationFollowsEveryCopyToItsBuild(t *testing.T) {
	secrets := siteSecrets{}
	secrets.release(t, 1, "v", "")
	for gen := int64(2); gen <= 40; gen++ {
		secrets.release(t, gen, "v", fmt.Sprintf("web/rev-%d/", gen-1))
	}
	secrets.release(t, 50, "v", "web/rev-50/")
	secrets.release(t, 51, "v", "web/latest/")
	app := &App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	for gen, want := range map[int64]int64{40: 1, 1: 1, 50: 0, 51: 0, 60: 60, 0: 0} {
		if got, err := app.StaticBuildGeneration(gen, secrets.read); err != nil || got != want {
			t.Errorf("release %d serves the build of (%d, %v), want %d", gen, got, err, want)
		}
	}
}

// w34-routine/662: which release's build a static site's saved values are
// compared with. Release 1 was built with "one", 3 with "three", and 4 copies
// release 1's files.
func TestStaticValuesWait(t *testing.T) {
	type site struct {
		served, adopted, requested, canceled int64
		phase                                AppPhase
		override, ended                      bool
		selects                              string // the publication spec.releaseConfig names for the requested release
	}
	for _, tc := range []struct {
		name string
		site site
		// saved is the value nothing waits for; "" when nothing is claimed of any.
		saved string
	}{
		{"a build that serves", site{served: 3, adopted: 3, requested: 3, ended: true}, "three"},
		{"a copy that serves", site{served: 4, adopted: 4, requested: 4, ended: true}, "one"},
		{"a deploy that builds", site{served: 1, adopted: 3, requested: 3}, "three"},
		{"a deploy that ended without publishing", site{served: 1, adopted: 3, requested: 3, ended: true}, "one"},
		{"a deploy canceled before it was adopted", site{served: 3, adopted: 3, requested: 5, canceled: 5, ended: true}, "three"},
		{"a deploy canceled behind one that still builds", site{served: 1, adopted: 3, requested: 5, canceled: 5}, "three"},
		{"a copy in progress", site{served: 3, adopted: 4, requested: 4}, "one"},
		{"a copy just requested", site{served: 3, adopted: 3, requested: 5, selects: "web/rev-4/"}, "one"},
		{"a deploy just requested, which reads what is saved", site{served: 3, adopted: 3, requested: 5}, ""},
		{"a release with no record", site{served: 2, adopted: 2, requested: 2, ended: true}, ""},

		{"a first build", site{adopted: 3, requested: 3, phase: PhaseBuilding}, "three"},
		{"a first build that a newer deploy may replace", site{adopted: 3, requested: 3, phase: PhaseBuilding, override: true}, "three"},
		{"a first build with a deploy behind it, which reads what is saved", site{adopted: 3, requested: 5, phase: PhaseBuilding}, ""},
		{"a first build that failed", site{adopted: 3, requested: 3, phase: PhaseFailed, ended: true}, "three"},
		{"a first build that was canceled", site{requested: 3, canceled: 3, phase: PhaseCanceled, ended: true}, "three"},
		{"a first deploy not yet adopted", site{requested: 3}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secrets := siteSecrets{}
			secrets.release(t, 1, "one", "")
			secrets.release(t, 3, "three", "")
			secrets.release(t, 4, "saved when the copy was requested", "web/rev-1/")
			app := &App{ObjectMeta: metav1.ObjectMeta{Name: "web", Annotations: map[string]string{}, Labels: map[string]string{}},
				Spec:   AppSpec{Type: TypeStaticSite, EnvFromSecret: "web-env"},
				Status: AppStatus{ReleaseGeneration: tc.site.adopted, Phase: tc.site.phase}}
			if tc.site.served > 0 {
				app.Status.ActiveRevision = fmt.Sprintf("rev-%d", tc.site.served)
			}
			for key, gen := range map[string]int64{AnnotationReleaseGeneration: tc.site.requested, AnnotationCanceledReleaseGeneration: tc.site.canceled} {
				if gen > 0 {
					app.Annotations[key] = fmt.Sprint(gen)
				}
			}
			if tc.site.override {
				app.Labels[LabelOverlappingDeployPolicy] = OverlappingDeployPolicyOverride
			}
			if tc.site.selects != "" {
				app.Spec.ReleaseConfig = &ReleaseConfigReference{Generation: tc.site.requested, StaticPrefix: tc.site.selects}
			}
			for _, value := range []string{"one", "three", "saved when the copy was requested", "new"} {
				secrets["web-env"] = map[string][]byte{"A": []byte(value)}
				want := tc.saved != "" && value != tc.saved
				if got, err := app.StaticValuesWait(tc.site.ended, secrets.read); err != nil || got != want {
					t.Errorf("%q saved: waits %v (%v), want %v", value, got, err, want)
				}
			}
		})
	}
}

// What a build left no copy of is not claimed to differ, a source it did not
// have differs once it holds something, and evidence that cannot be read is an
// error, not an answer.
func TestStaticValuesWaitClaimsOnlyWhatTheCopiesTell(t *testing.T) {
	secrets := siteSecrets{}
	secrets.release(t, 1, "v", "")
	secrets["web-env"] = map[string][]byte{"A": []byte("v")}
	app := &App{ObjectMeta: metav1.ObjectMeta{Name: "web"},
		Spec:   AppSpec{Type: TypeStaticSite, EnvFromSecret: "web-env"},
		Status: AppStatus{ReleaseGeneration: 1, ActiveRevision: "rev-1"}}
	expect := func(when string, want bool) {
		t.Helper()
		if got, err := app.StaticValuesWait(true, secrets.read); err != nil || got != want {
			t.Errorf("%s: waits %v (%v), want %v", when, got, err, want)
		}
	}
	expect("nothing saved", false)

	app.Annotations = map[string]string{PendingFilesSecretAnnotation: "web-files"}
	expect("a first secret file that is not there", false)
	secrets["web-files"] = map[string][]byte{}
	expect("a first secret file removed again", false)
	secrets["web-files"]["robots.txt"] = []byte("x")
	expect("a first secret file", true)
	// A queued deploy takes a pending source up as the operator adopts it.
	record := secrets[ReleaseRecordName("web", 1)]
	taken := record[ReleaseRecordSpecKey]
	record[ReleaseRecordSpecKey] = []byte(`{"version":1,"envFromSecret":"web-env","filesFromSecrets":["web-files"]}`)
	secrets[AppReleaseSnapshotName("web", "web-files", 1)] = map[string][]byte{"robots.txt": []byte("x")}
	expect("a first secret file that a queued deploy took up", false)
	app.Annotations = nil
	expect("that file removed since", true)
	record[ReleaseRecordSpecKey] = taken

	app.Annotations = nil
	delete(secrets, "web-env")
	expect("every variable gone", true)
	secrets["web-env"] = map[string][]byte{"A": []byte("new")}
	expect("a variable", true)
	delete(secrets, AppReleaseSnapshotName("web", "web-env", 1))
	expect("a variable whose copy was let go", false)

	down := errors.New("etcd down")
	for _, unread := range []string{ReleaseRecordName("web", 1), AppReleaseSnapshotName("web", "web-env", 1), "web-env"} {
		secrets.release(t, 1, "v", "")
		if _, err := app.StaticValuesWait(true, func(name string) (map[string][]byte, error) {
			if name == unread {
				return nil, down
			}
			return secrets.read(name)
		}); !errors.Is(err, down) {
			t.Errorf("%s unread: %v, want the read's error", unread, err)
		}
	}
	secrets[ReleaseRecordName("web", 1)][ReleaseRecordSpecKey] = []byte("{")
	if _, err := app.StaticValuesWait(true, secrets.read); err == nil {
		t.Error("a record that does not decode answered")
	}
}
