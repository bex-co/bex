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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/638: a mark covers the restart-free generations in a row that end
// at the datastore's own, so an operator that saw none of them is not a
// restart. One that has yet to see any other generation is.
func TestRestartFreePending(t *testing.T) {
	const free, restarts = true, false
	for name, tc := range map[string]struct {
		writes []bool // from generation 5 on
		seen   int64
		want   bool
	}{
		"one write, not seen":                  {[]bool{free}, 4, true},
		"one write, and one before it":         {[]bool{free}, 3, false},
		"two writes, neither seen":             {[]bool{free, free}, 4, true},
		"two writes, the first seen":           {[]bool{free, free}, 5, true},
		"three writes, none seen":              {[]bool{free, free, free}, 4, true},
		"a restart after a write":              {[]bool{free, restarts}, 4, false},
		"a restart after a write that is seen": {[]bool{free, restarts}, 5, false},
		"a write after a restart, none seen":   {[]bool{restarts, free}, 4, false},
		"a write after a restart that is seen": {[]bool{restarts, free}, 5, true},
		"a restart between two writes":         {[]bool{free, restarts, free}, 5, false},
		"no write is marked":                   {nil, 4, false},
	} {
		for _, datastore := range []client.Object{&appv1alpha1.Database{}, &appv1alpha1.KeyValue{}} {
			datastore.SetGeneration(4)
			for _, restartFree := range tc.writes {
				if restartFree {
					MarkRestartFree(datastore)
				}
				datastore.SetGeneration(datastore.GetGeneration() + 1)
			}
			seen := []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, ObservedGeneration: tc.seen}}
			if got := RestartFreePending(datastore, seen); got != tc.want {
				t.Errorf("%s: %T marked %q at generation %d: pending = %v, want %v", name, datastore,
					datastore.GetAnnotations()[AnnotationRestartFreeGeneration], datastore.GetGeneration(), got, tc.want)
			}
			seen[0].Status = metav1.ConditionFalse
			if RestartFreePending(datastore, seen) {
				t.Errorf("%s: a %T that is not serving reads as if it were", name, datastore)
			}
		}
	}
	app := &appv1alpha1.App{}
	if MarkRestartFree(app); app.Annotations != nil {
		t.Errorf("an App was marked: %v", app.Annotations)
	}
	unreadable := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Generation: 5, Annotations: map[string]string{AnnotationRestartFreeGeneration: "5-"}}}
	if RestartFreePending(unreadable, nil) {
		t.Error("a mark that names no generation was read as one")
	}
}
