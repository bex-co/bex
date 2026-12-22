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

import (
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A datastore takes the isolation of the environment it is created in or moved
// to, and keeps none of the one it left.
func TestApplyGroupingCarriesTheEnvironmentsIsolation(t *testing.T) {
	isolated := EnvironmentAssignment{ID: "env-isolated", ProjectID: "prj-1", NetworkIsolationEnabled: true}
	open := EnvironmentAssignment{ID: "env-open", ProjectID: "prj-1"}
	kv := &appv1alpha1.KeyValue{}
	for _, step := range []struct {
		name string
		to   EnvironmentAssignment
		want string
	}{
		{"created in an isolated environment", isolated, isolated.ID},
		{"moved to an open one", open, ""},
		{"moved back", isolated, isolated.ID},
		{"ungrouped", EnvironmentAssignment{}, ""},
	} {
		ApplyGrouping(kv, step.to)
		if got, present := kv.Labels[LabelNetworkIsolation]; got != step.want || present != (step.want != "") {
			t.Errorf("%s: isolation label = %q (present %v), want %q", step.name, got, present, step.want)
		}
		if got := kv.Labels[LabelEnvironment]; got != step.to.ID {
			t.Errorf("%s: environment label = %q, want %q", step.name, got, step.to.ID)
		}
	}
}
