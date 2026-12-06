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
	"reflect"
	"sort"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/m787: a deploy stamped before a save held for the next deploy is
// adopted on the spec bex-api recorded it was requested with. That agreement
// is field-agnostic — the view takes every release and artifact field from
// the record and every operational field from the saved spec — so this matrix
// covers every AppSpec field the identity contract names, not just the branch
// and shutdown delay the first tests pinned. Disk is the one exception the
// matrix pins the other way: it follows the saved spec, as a held release's
// view does (w8/m121), because the disk lifecycle (attach, detach, PVC
// cleanup) must never follow an older release — and the recorded spec is
// older than the save by construction. A field that gains its own view rule
// later must declare itself here.
func TestARequestedReleaseViewCarriesTheRecordAcrossEveryField(t *testing.T) {
	fields := make([]string, 0, len(appSpecIdentityClasses))
	for field := range appSpecIdentityClasses {
		// A suspended service deploys nothing, so its record is dropped and
		// never adopted; TestARequestedReleaseYieldsToACancelASuspendAndAFirstRelease
		// pins that cell.
		if field == "Suspended" {
			continue
		}
		fields = append(fields, field)
	}
	sort.Strings(fields)
	ran := 0
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			c := newRequestedReleaseCase()
			saved := *c.requested.DeepCopy()
			mutateIdentityTestField(reflect.ValueOf(&saved).Elem().FieldByName(field))
			a := c.app(c.record(t, 3))
			a.Spec = saved
			decision := prepareAppReleaseDecision(a, nil)
			if decision.requested == nil || !decision.releaseChanged || a.Status.ReleaseGeneration != 3 {
				t.Fatalf("decision = %+v, release %d; want release 3 adopted on its requested spec", decision, a.Status.ReleaseGeneration)
			}
			got := reflect.ValueOf(decision.requested).Elem().FieldByName(field).Interface()
			var want any
			if field == "Disk" || appSpecIdentityClasses[field] == appv1alpha1.IdentityOperational {
				want = reflect.ValueOf(&saved).Elem().FieldByName(field).Interface()
			} else {
				want = reflect.ValueOf(&c.requested).Elem().FieldByName(field).Interface()
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("requested view %s = %#v; want %#v", field, got, want)
			}
			ran++
		})
	}
	if ran != len(appSpecIdentityClasses)-1 {
		t.Fatalf("ran %d field cells; want every identity field but Suspended (%d)", ran, len(appSpecIdentityClasses)-1)
	}
}
