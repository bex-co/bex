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

package store

import "testing"

// TestWithBuildGivesEveryDeployABuildID pins w2/129: Datadog's build: tag is on
// a line of any service, a build source build kept as recorded.
func TestWithBuildGivesEveryDeployABuildID(t *testing.T) {
	for _, c := range []struct{ in, want DeployRefs }{
		{DeployRefs{Deploy: "dep-d1abc2def3ghi4jkl5mn"}, DeployRefs{Deploy: "dep-d1abc2def3ghi4jkl5mn", Build: "bld-d1abc2def3ghi4jkl5mn"}},
		{DeployRefs{Deploy: "dep-d1abc2def3ghi4jkl5mn", Build: "bld-other"}, DeployRefs{Deploy: "dep-d1abc2def3ghi4jkl5mn", Build: "bld-other"}},
		{DeployRefs{}, DeployRefs{}},
		{DeployRefs{Deploy: "dep-not-an-xid"}, DeployRefs{Deploy: "dep-not-an-xid"}},
	} {
		if got := withBuild(c.in); got != c.want {
			t.Errorf("withBuild(%+v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}
