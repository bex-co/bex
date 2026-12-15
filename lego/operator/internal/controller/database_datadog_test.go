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
	"maps"
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestDatadogAgentChecksAreTheMountedFiles: the agent Secret carries a file
// for every check the webhook mounts and no other (w6/m1097), so a check
// added on one side cannot go missing on the other.
func TestDatadogAgentChecksAreTheMountedFiles(t *testing.T) {
	checks := datadogAgentChecks("pw")
	if got := slices.Sorted(maps.Keys(checks)); !slices.Equal(got, slices.Sorted(slices.Values(appv1alpha1.DatadogAgentCheckFiles))) {
		t.Fatalf("check files = %v, want %v", got, appv1alpha1.DatadogAgentCheckFiles)
	}
	if !strings.Contains(checks["postgres.yaml"], `password: "pw"`) || !strings.Contains(checks["postgres.yaml"], "username: datadog") {
		t.Fatalf("postgres check = %q", checks["postgres.yaml"])
	}
}

// TestDatadogRoleIsNeverAnOwnCredential: a database whose owner or added
// user is named datadog keeps that role out of the monitor's hands: no monitor
// role is projected for it, present or absent.
func TestDatadogRoleIsNeverAnOwnCredential(t *testing.T) {
	dd := &appv1alpha1.DatabaseDatadog{Site: "US1", APIKeySecretName: "k"}
	if role := datadogRole("dpg-x", dd, false); role["passwordSecret"] == nil {
		t.Fatalf("monitor role = %v, want its password Secret", role)
	}
	if role := datadogRole("dpg-x", nil, true); role["ensure"] != "absent" {
		t.Fatalf("retired monitor role = %v", role)
	}
	if role := datadogRole("dpg-x", nil, false); role != nil {
		t.Fatalf("a database that never had Datadog projects %v", role)
	}
	owned := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Users: []appv1alpha1.DatabaseUser{{Name: "datadog"}}}}
	if !appv1alpha1.OwnsDatadogRole(owned) {
		t.Fatal("a user named datadog is not seen as the database's own")
	}
}
