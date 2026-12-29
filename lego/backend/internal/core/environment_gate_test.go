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

package core

import "testing"

// Every pair of access settings an environment can go between (w6/m1175). An
// Admin is asked for exactly the changes that touch a protected environment or
// turn network isolation on or off; the credential class for any other that
// touches a restriction; nothing for the rest.
func TestWhatAChangeOfAnEnvironmentsAccessSettingsAsks(t *testing.T) {
	var all []EnvironmentAccess
	for _, status := range []string{"", ProtectedStatusUnprotected, ProtectedStatusProtected} {
		for _, isolated := range []bool{false, true} {
			for _, list := range [][]IPAllowListEntry{DefaultEnvironmentAllowList(), {{CIDRBlock: "10.0.0.0/8"}}, {}} {
				all = append(all, EnvironmentAccess{status, isolated, list})
			}
		}
	}
	restricts := func(a EnvironmentAccess) bool {
		return a.NetworkIsolationEnabled || len(a.IPAllowList) == 0 || a.IPAllowList[0].CIDRBlock == "10.0.0.0/8"
	}
	protected := func(a EnvironmentAccess) bool { return a.ProtectedStatus == ProtectedStatusProtected }
	for _, a := range all {
		want := EnvironmentGateNone
		if protected(a) {
			want = EnvironmentGateAdmin
		} else if restricts(a) {
			want = EnvironmentGateClass
		}
		if got := a.Gate(); got != want {
			t.Errorf("%+v: a move or a delete asks %v, want %v", a, got, want)
		}
		if got := EnvironmentAdminManaged(a.ProtectedStatus); got != protected(a) {
			t.Errorf("%+v: admin-managed %v, want %v", a, got, protected(a))
		}
		for _, next := range all {
			want := EnvironmentGateNone
			if protected(a) || protected(next) || a.NetworkIsolationEnabled != next.NetworkIsolationEnabled {
				want = EnvironmentGateAdmin
			} else if restricts(a) || restricts(next) {
				want = EnvironmentGateClass
			}
			if got := a.ChangeGate(next); got != want {
				t.Errorf("%+v to %+v asks %v, want %v", a, next, got, want)
			}
		}
		if got, want := EnvironmentCreateGate(a), (EnvironmentAccess{IPAllowList: DefaultEnvironmentAllowList()}).ChangeGate(a); got != want {
			t.Errorf("creating %+v asks %v, want %v, what changing a new environment to it does", a, got, want)
		}
	}
	// A create that names no list keeps the seeded rules; an empty one denies
	// everyone.
	if got := EnvironmentCreateGate(EnvironmentAccess{}); got != EnvironmentGateNone {
		t.Errorf("a bare create asks %v, want nothing", got)
	}
	for gate, want := range map[EnvironmentGate]string{EnvironmentGateNone: RelCanCreate, EnvironmentGateClass: RelCanCreate, EnvironmentGateAdmin: RelCanManage} {
		if got := gate.Relation(); got != want {
			t.Errorf("gate %v records %s, want %s", gate, got, want)
		}
	}
}
