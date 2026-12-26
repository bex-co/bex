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
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// The operator holds a release for these services, and bex-api writes a
// first-port rewrite into that release only for a service it waits for
// (w6/189, w22/m1225): both read the one list.
func TestWaitForServicesListsEachOtherServiceOnce(t *testing.T) {
	for _, tc := range []struct {
		annotation string
		want       []string
	}{
		{"", nil},
		{"tea-x-surrealdb", []string{"tea-x-surrealdb"}},
		{" tea-x-search ,, tea-x-surrealdb,tea-x-search", []string{"tea-x-search", "tea-x-surrealdb"}},
		{"tea-x-notebook,tea-x-surrealdb", []string{"tea-x-surrealdb"}},
	} {
		a := &App{ObjectMeta: metav1.ObjectMeta{Name: "tea-x-notebook",
			Annotations: map[string]string{AnnotationWaitForServices: tc.annotation}}}
		if got := a.WaitForServices(); !slices.Equal(got, tc.want) {
			t.Errorf("WaitForServices(%q) = %q, want %q", tc.annotation, got, tc.want)
		}
	}
}
