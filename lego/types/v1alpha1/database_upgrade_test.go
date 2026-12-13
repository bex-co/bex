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

import "testing"

func TestDatabaseMajorUpgradePredicates(t *testing.T) {
	for _, tc := range []struct {
		desired, observed string
		want              bool
	}{
		{"17", "16", true},
		{"18", "13", true},
		{"16", "16", false},
		{"15", "16", false},
		{"", "16", false},
		{"17", "", false},
		{"17", "0", false},
		{"bad", "16", false},
	} {
		if got := MajorUpgradePending(tc.desired, tc.observed); got != tc.want {
			t.Errorf("MajorUpgradePending(%q, %q) = %v, want %v", tc.desired, tc.observed, got, tc.want)
		}
	}

	var nilDB *Database
	if nilDB.IsUpgrading() {
		t.Fatal("nil Database.IsUpgrading() = true, want false")
	}
	for _, tc := range []struct {
		name string
		db   Database
		want bool
	}{
		{"phase upgrading", Database{Status: DatabaseStatus{Phase: DBPhaseUpgrading}}, true},
		{"pre-observation pending upgrade", Database{Spec: DatabaseSpec{Version: "17"}, Status: DatabaseStatus{Phase: DBPhaseReady, CurrentVersion: "16"}}, true},
		{"ready same version", Database{Spec: DatabaseSpec{Version: "16"}, Status: DatabaseStatus{Phase: DBPhaseReady, CurrentVersion: "16"}}, false},
		{"provisioning unobserved", Database{Spec: DatabaseSpec{Version: "18"}, Status: DatabaseStatus{Phase: DBPhaseProvisioning}}, false},
	} {
		if got := tc.db.IsUpgrading(); got != tc.want {
			t.Errorf("%s: IsUpgrading() = %v, want %v", tc.name, got, tc.want)
		}
	}
}
