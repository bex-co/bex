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
