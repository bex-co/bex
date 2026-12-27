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
	"reflect"
	"strconv"
	"testing"
)

// bex-api writes the record and the operator reads it back (w22/m787): the
// spec round-trips whole, and a record that does not parse, or names no
// release, reads as an error rather than as a release to run.
func TestRequestedReleaseRoundTripsAndRefusesARecordItCannotRead(t *testing.T) {
	a := &App{}
	if rec, err := RequestedReleaseOf(a); rec != nil || err != nil {
		t.Fatalf("no annotation read as %+v, %v; want none", rec, err)
	}
	spec := AppSpec{Repo: "https://github.com/render-examples/express-hello-world", Branch: "main", Runtime: "node", StartCommand: "node app.js"}
	if err := SetRequestedRelease(a, 4, spec); err != nil {
		t.Fatal(err)
	}
	rec, err := RequestedReleaseOf(a)
	if err != nil || rec == nil || rec.Generation != 4 || !reflect.DeepEqual(rec.Spec, spec) {
		t.Fatalf("read back %+v, %v; want release 4 with %+v", rec, err, spec)
	}
	for name, raw := range map[string]string{
		"not JSON":      "{",
		"no generation": `{"spec":{"repo":"x"}}`,
		"zero":          `{"generation":0,"spec":{}}`,
	} {
		a.Annotations[AnnotationRequestedRelease] = raw
		if rec, err := RequestedReleaseOf(a); rec != nil || err == nil {
			t.Errorf("%s: read as %+v, %v; want an error", name, rec, err)
		}
	}
}

// w34-routine/660: before a service has served, a save held for the next deploy
// is compared with the release it missed. It misses none while the first release
// still takes it up.
func TestUnservedReleaseIsTheOneAHeldSaveMissed(t *testing.T) {
	const override = OverlappingDeployPolicyOverride
	for _, tc := range []struct {
		name                       string
		phase                      AppPhase
		adopted, stamped, canceled int64
		serving, policy, image     string
		want                       int64
	}{
		{name: "no deploy requested"},
		{name: "a first deploy the operator has not adopted", stamped: 1},
		{name: "a first release building", phase: PhaseBuilding, adopted: 1, stamped: 1, want: 1},
		{name: "a first release rolling out", phase: PhaseDeploying, adopted: 1, stamped: 1, want: 1},
		{name: "a deploy queued behind the first build", phase: PhaseBuilding, adopted: 1, stamped: 3, want: 1},
		{name: "a canceled deploy queued behind the first build", phase: PhaseBuilding, adopted: 1, stamped: 3, canceled: 3, want: 1},
		{name: "a first build that a newer release replaces", phase: PhaseBuilding, adopted: 1, stamped: 1, policy: override},
		{name: "a canceled first build under the same policy", phase: PhaseBuilding, adopted: 1, stamped: 1, canceled: 1, policy: override, want: 1},
		{name: "a first rollout under the same policy", phase: PhaseDeploying, adopted: 1, stamped: 1, policy: override, want: 1},
		{name: "a failed first release", phase: PhaseFailed, adopted: 1, stamped: 1, want: 1},
		{name: "a deploy requested after a failed first release", phase: PhaseFailed, adopted: 1, stamped: 3, want: 3},
		{name: "a canceled first release", phase: PhaseCanceled, stamped: 1, canceled: 1, want: 1},
		{name: "a failed first release and a canceled deploy after it", phase: PhaseFailed, adopted: 1, stamped: 3, canceled: 3, want: 1},
		{name: "a deploy requested over a canceled first build", phase: PhaseBuilding, adopted: 1, stamped: 3, canceled: 1},
		{name: "a deploy requested over a canceled first rollout", phase: PhaseDeploying, adopted: 1, stamped: 3, canceled: 1, want: 3},
		{name: "a deploy requested after a canceled first release", phase: PhaseCanceled, stamped: 3, canceled: 1},
		{name: "a deploy requested after a first release canceled as it rolled out", phase: PhaseCanceled, stamped: 3, canceled: 1, image: "app:1", want: 3},
		{name: "a service that has served", phase: PhaseBuilding, adopted: 3, stamped: 3, serving: "rev-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{Status: AppStatus{Phase: tc.phase, ReleaseGeneration: tc.adopted, ActiveRevision: tc.serving, Image: tc.image}}
			a.Labels = map[string]string{LabelOverlappingDeployPolicy: tc.policy}
			a.Annotations = map[string]string{AnnotationReleaseGeneration: strconv.FormatInt(tc.stamped, 10),
				AnnotationCanceledReleaseGeneration: strconv.FormatInt(tc.canceled, 10)}
			if got := a.UnservedRelease(); got != tc.want {
				t.Errorf("release %d, want %d", got, tc.want)
			}
		})
	}
}
