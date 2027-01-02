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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

// The operator writes these names and bex-api reads them; both sides call this
// package, so the contract is pinned once, here.
func TestReleaseSnapshotNamesAgreeWithTheirPredicate(t *testing.T) {
	for _, name := range []string{
		ReleaseSnapshotName("api-env", 3),
		ReleaseSnapshotName("evg-shared-files", 120),
		ReleaseRecordName("api", 7),
	} {
		if !IsReleaseSnapshotName(name) {
			t.Errorf("%q is a snapshot name the predicate does not recognize", name)
		}
	}
	if got := ReleaseRecordName("api", 7); got != "api-podtemplate-r7" {
		t.Errorf("ReleaseRecordName = %q, want api-podtemplate-r7 — changing it orphans every recorded release", got)
	}
}

func TestIsReleaseSnapshotNameRejectsLookalikes(t *testing.T) {
	for name, want := range map[string]bool{
		"api-env-r3":        true,
		"evg-x-files-r120":  true,
		"api-env":           false,
		"api-env-r":         false,
		"my-rr-env":         false,
		"api-env-rollback":  false,
		"-r3":               false, // no source before the suffix
		"api-env-r3-backup": false,
	} {
		if got := IsReleaseSnapshotName(name); got != want {
			t.Errorf("IsReleaseSnapshotName(%q) = %v, want %v", name, got, want)
		}
	}
}

// A shared source must not name the same snapshot for two services: generations
// are per App, so `evg-x-env-r3` would be both services' generation 3 (t004).
func TestAppReleaseSnapshotNameScopesSharedSources(t *testing.T) {
	a := AppReleaseSnapshotName("srv-a", "evg-x-env", 3)
	b := AppReleaseSnapshotName("srv-b", "evg-x-env", 3)
	if a == b {
		t.Fatalf("two services share the group snapshot %q", a)
	}
	if a != "srv-a-evg-x-env-r3" || !IsReleaseSnapshotName(a) {
		t.Errorf("shared snapshot = %q", a)
	}
	// The App's own sources keep their names — the backend rollback and every
	// snapshot already on a cluster read them.
	if got := AppReleaseSnapshotName("srv-a", "srv-a-env", 3); got != ReleaseSnapshotName("srv-a-env", 3) {
		t.Errorf("own snapshot = %q", got)
	}
}

// No two Apps share a copy, whatever they are called: an App may be called like
// another one and the group that one reads.
func TestNoTwoAppsShareAReleaseSnapshot(t *testing.T) {
	const group, other = "evg-d98210cbbpdc73dcrkvg", "evg-d98210cbbpdc73dcrl00"
	owner := map[string]string{}
	for _, app := range []string{"web", "web-" + group, "web-" + group + "-" + other, "web-evg-shared", "web-env", "web-" + group + "-env"} {
		for _, source := range []string{app + "-env", app + "-files", group + "-env", group + "-files", other + "-env"} {
			name := AppReleaseSnapshotName(app, source, 3)
			if !IsReleaseSnapshotName(name) || len(validation.IsDNS1123Subdomain(name)) != 0 {
				t.Errorf("AppReleaseSnapshotName(%q, %q) = %q is no snapshot name", app, source, name)
			}
			if first, dup := owner[name]; dup {
				t.Errorf("%s and %s share the copy %q", first, app, name)
			}
			owner[name] = app + "'s copy of " + source
		}
	}
	// Only a name that ends in a minted id has the dot.
	for app, want := range map[string]string{
		"web-" + group:        "web-" + group + ".env-r3",
		"web-" + group + "-a": "web-" + group + "-a-env-r3",
		"web-evg-shared":      "web-evg-shared-env-r3",
		group:                 group + "-env-r3",
	} {
		if got := AppReleaseSnapshotName(app, app+"-env", 3); got != want {
			t.Errorf("%s's own copy = %q, want %q", app, got, want)
		}
	}
}

// GenerationAnnotation is the one validity rule the backend's stamp writers
// and the operator's stamp readers share: a stamp that is absent, unparsable,
// or not positive reads as absent on both sides, so a cancel one side records
// settles the same way on the other.
func TestGenerationAnnotationRejectsNonPositive(t *testing.T) {
	for _, key := range []string{
		AnnotationReleaseGeneration,
		AnnotationCanceledReleaseGeneration,
		AnnotationSurvivingReleaseGeneration,
		AnnotationPendingSourceGeneration,
	} {
		for _, raw := range []string{"", "not-a-generation", "0", "-2", NoSurvivingRelease} {
			app := &App{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{key: raw}}}
			if generation, ok := GenerationAnnotation(app, key); ok {
				t.Fatalf("%s %q = (%d, true), want ok=false", key, raw, generation)
			}
		}
		bare := &App{}
		if generation, ok := GenerationAnnotation(bare, key); ok {
			t.Fatalf("%s absent = (%d, true), want ok=false", key, generation)
		}
		app := &App{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{key: "7"}}}
		if generation, ok := GenerationAnnotation(app, key); !ok || generation != 7 {
			t.Fatalf("%s \"7\" = (%d, %v), want (7, true)", key, generation, ok)
		}
	}
}

// A recorded binding that names no credential runs the release anonymously.
// The record cannot spell the saved explicit empty binding (the dashboard's
// registryCredentialId "") apart from none, so applying it keeps that binding
// rather than reading it back as nil, which fingerprints apart from it
// (w3-routine/256). A saved credential the release did not pull with is still
// dropped, and a recorded one still wins.
func TestApplyToKeepsTheSavedExplicitEmptyCredential(t *testing.T) {
	for _, tc := range []struct {
		name     string
		recorded *ReleaseRegistryBinding
		saved    *string
		want     *string
	}{
		{"none over none", &ReleaseRegistryBinding{}, nil, nil},
		{"none over the explicit empty binding", &ReleaseRegistryBinding{}, new(""), new("")},
		{"none over a saved credential", &ReleaseRegistryBinding{}, new("rgc-saved"), nil},
		{"recorded over the explicit empty binding", &ReleaseRegistryBinding{CredentialID: "rgc-ran"}, new(""), new("rgc-ran")},
		{"recorded over a saved credential", &ReleaseRegistryBinding{CredentialID: "rgc-ran"}, new("rgc-saved"), new("rgc-ran")},
		{"no record keeps the saved", nil, new("rgc-saved"), new("rgc-saved")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := AppSpec{RegistryCredentialID: tc.saved, ExternalRegistryPullSecret: "saved-pull"}
			tc.recorded.ApplyTo(&spec)
			if got := spec.RegistryCredentialID; (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("RegistryCredentialID = %v, want %v", deref(got), deref(tc.want))
			}
			if tc.recorded != nil && spec.ExternalRegistryPullSecret != tc.recorded.PullSecret {
				t.Fatalf("pull Secret = %q, want the recorded %q", spec.ExternalRegistryPullSecret, tc.recorded.PullSecret)
			}
			// What the release pulls with round-trips through its record.
			if tc.recorded != nil && *spec.RegistryBinding() != *tc.recorded {
				t.Fatalf("RegistryBinding = %+v, want the recorded %+v", *spec.RegistryBinding(), *tc.recorded)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return `"` + *s + `"`
}
