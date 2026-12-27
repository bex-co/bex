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
	"strconv"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestHealthModeIsReleaseIdentity pins w4/m191: an empty health path (TCP
// check) and "/" (HTTP GET /) project different probes, so a switch between
// them must be a release of its own — in the operator's fingerprint and in
// the backend's deploy-history gate alike — while the artifact stays the same.
// The identity before w4/m191 folded empty into "/", so the TCP <-> "/" rows of
// this table failed against it.
func TestHealthModeIsReleaseIdentity(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		rolls    bool
	}{
		{"", "/", true},
		{"/", "", true},
		{"", "/healthz", true},
		{"/healthz", "/", true},
		{"/healthz", "", true},
		{"", "", false},
		{"/", "/", false},
		{"/healthz", "/healthz", false},
	} {
		t.Run(strconv.Quote(tc.from)+"->"+strconv.Quote(tc.to), func(t *testing.T) {
			before := appv1alpha1.AppSpec{Image: "example:v1", Port: 3000, HealthCheckPath: tc.from}
			after := before
			after.HealthCheckPath = tc.to
			was, now := desiredAppReleaseIdentity(before), desiredAppReleaseIdentity(after)
			if was.artifact != now.artifact {
				t.Fatal("a health-mode change must reuse the artifact")
			}
			if operatorRolls := was.release != now.release; operatorRolls != tc.rolls {
				t.Fatalf("operator rolls = %v, want %v", operatorRolls, tc.rolls)
			}
			if backendRolls := appv1alpha1.SpecRollsRelease(before, after); backendRolls != tc.rolls {
				t.Fatalf("SpecRollsRelease = %v, want %v", backendRolls, tc.rolls)
			}
			if releaseSettingsFingerprint(before) != releaseSettingsFingerprint(after) != tc.rolls {
				t.Fatal("the settings fingerprint must follow the release identity")
			}
		})
	}
}

// TestHealthModeSwitchAdvancesToTheOwedGeneration drives the decision for the
// observed journey: a served TCP release, then a Settings save of "/" that
// bex-api stamped as release generation 4 (after an operational scale moved
// metadata.generation past it). The switch must adopt generation 4, keep the
// served artifact image, and do the same for the reverse switch.
func TestHealthModeSwitchAdvancesToTheOwedGeneration(t *testing.T) {
	for _, tc := range []struct{ from, to string }{{"", "/"}, {"/", ""}} {
		t.Run(strconv.Quote(tc.from)+"->"+strconv.Quote(tc.to), func(t *testing.T) {
			served := appv1alpha1.AppSpec{Image: "example:v1", Port: 3000, HealthCheckPath: tc.from}
			identity := desiredAppReleaseIdentity(served)
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Generation: 4,
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"}},
				Spec: served,
				Status: appv1alpha1.AppStatus{
					Phase: appv1alpha1.PhaseRunning, Image: "example:v1", ArtifactImage: "example:v1",
					ArtifactFingerprint: identity.artifact, ReleaseFingerprint: identity.release,
					ReleaseArtifactFingerprint: identity.artifact,
					ReleaseGeneration:          2, ActiveRevision: "rev-2", ObservedGeneration: 3,
				},
			}
			app.Spec.HealthCheckPath = tc.to

			decision := prepareAppReleaseDecision(app, nil)
			if !decision.releaseChanged || decision.artifactChanged {
				t.Fatalf("decision = %+v, want a release change on the same artifact", decision)
			}
			if app.Status.ReleaseGeneration != 4 || releaseRevision(app) != "rev-4" {
				t.Fatalf("release generation = %d, want the stamped generation 4", app.Status.ReleaseGeneration)
			}
			if image, ok := reusableArtifactImage(app, decision); !ok || image != "example:v1" {
				t.Fatalf("reusable artifact = %q (%v), want the served image", image, ok)
			}
			// The next pass is a no-op: the generation is now adopted.
			if again := prepareAppReleaseDecision(app, nil); again.releaseChanged || app.Status.ReleaseGeneration != 4 {
				t.Fatalf("second pass = %+v gen %d, want a settled release", again, app.Status.ReleaseGeneration)
			}
		})
	}
}

// TestRecordedSettingsMatchTellsTheHealthModes keeps w4/m165's cancel answer
// apart for the two health modes: a record of identical settings is identical,
// one of the other mode is not, and one without a fingerprint, or with one of
// an identity version this operator does not compute, proves nothing.
func TestRecordedSettingsMatchTellsTheHealthModes(t *testing.T) {
	tcp := appv1alpha1.AppSpec{Image: "example:v1", Port: 3000, RestartedAt: "2026-10-10T00:00:00Z"}
	root := tcp
	root.HealthCheckPath = "/"
	for _, tc := range []struct {
		name string
		rec  appv1alpha1.ReleaseRecordSpec
		spec appv1alpha1.AppSpec
		want bool
	}{
		{"same mode", appv1alpha1.ReleaseRecordSpec{SettingsFingerprint: releaseSettingsFingerprint(tcp)}, tcp, true},
		{"other mode", appv1alpha1.ReleaseRecordSpec{SettingsFingerprint: releaseSettingsFingerprint(tcp)}, root, false},
		{"no fingerprint", appv1alpha1.ReleaseRecordSpec{HealthCheckPath: new("")}, tcp, false},
		{"a release-v1 fingerprint", appv1alpha1.ReleaseRecordSpec{SettingsFingerprint: "release-v1:" + strings.Repeat("0", 64), HealthCheckPath: new("")}, tcp, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettingsMatch(tc.rec, tc.spec); got != tc.want {
				t.Fatalf("recordedSettingsMatch = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRecordedSettingsMatchReadsAnEarlierRerunOfTheExplicitEmptyCredential:
// an operator before w3-routine/256 projected a dashboard-created Docker
// service's explicit empty registry credential as none when it recorded a
// "Save and deploy" that reran the served build, so the record's settings
// fingerprint names nil where the saved spec holds "". Both pull anonymously:
// the record still names the saved settings, and the service reads nothing
// pending without another deploy. A record of other settings still differs.
func TestRecordedSettingsMatchReadsAnEarlierRerunOfTheExplicitEmptyCredential(t *testing.T) {
	saved := appv1alpha1.AppSpec{Repo: "https://github.com/bex-co/bex", Branch: "main", RootDir: "examples/hello-go",
		Runtime: runtimeDocker, RegistryCredentialID: new(""), Port: 10000, Tier: "free", EnvFromSecret: "web-env"}
	built := buildSettingsFingerprint(saved)
	projected := func(mutate func(*appv1alpha1.AppSpec)) string {
		spec := saved
		spec.RegistryCredentialID = nil // how the earlier operator projected the record's binding
		mutate(&spec)
		return selectedSettingsFingerprint(spec, built)
	}
	credentialed := saved
	credentialed.RegistryCredentialID = new("rgc-saved")
	for _, tc := range []struct {
		name string
		fp   string
		spec appv1alpha1.AppSpec
		want bool
	}{
		{"this operator's rerun record", selectedSettingsFingerprint(saved, built), saved, true},
		{"an earlier operator's rerun record", projected(func(*appv1alpha1.AppSpec) {}), saved, true},
		{"an earlier record of another start command", projected(func(s *appv1alpha1.AppSpec) { s.StartCommand = "./other" }), saved, false},
		{"a saved credential is not the empty binding", projected(func(*appv1alpha1.AppSpec) {}), credentialed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettingsMatch(appv1alpha1.ReleaseRecordSpec{SettingsFingerprint: tc.fp}, tc.spec); got != tc.want {
				t.Fatalf("recordedSettingsMatch = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestProbedHealthCheckPathInvertsTheProjection keeps the evidence reader and
// healthCheckHandler in step for both modes and for a probe-less worker.
func TestProbedHealthCheckPathInvertsTheProjection(t *testing.T) {
	for _, path := range []string{"", "/", "/healthz"} {
		c := corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: healthCheckHandler(path, 3000, "api.example")}}
		if got := probedHealthCheckPath(c); got == nil || *got != path {
			t.Fatalf("probedHealthCheckPath(%q) = %v", path, got)
		}
	}
	if got := probedHealthCheckPath(corev1.Container{}); got != nil {
		t.Fatalf("a container without a probe has no applied path, got %q", *got)
	}
}
