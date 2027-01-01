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
	"slices"
	"testing"
)

func TestBuildNamespaces(t *testing.T) {
	for name, tc := range map[string]struct{ configured, want []string }{
		"none configured":               {nil, []string{"app"}},
		"both unset":                    {[]string{"", ""}, []string{"app"}},
		"no namespace of kpack's own":   {[]string{"bex-build", ""}, []string{"bex-build"}},
		"kpack's beside the Jobs":       {[]string{"bex-build", "bex-build"}, []string{"bex-build"}},
		"one each, the Jobs' first":     {[]string{"bex-build", "bex-build-kpack"}, []string{"bex-build", "bex-build-kpack"}},
		"Jobs in the App's own, kpacks": {[]string{"", "bex-build-kpack"}, []string{"app", "bex-build-kpack"}},
	} {
		if got := BuildNamespaces("app", tc.configured...); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
