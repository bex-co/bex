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

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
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

// TestDatadogPlanAnnotationsRollNoPod pins w6/m1157 t002: the Pods inherit
// the plan's RAM (not its container's) and CPU, and a running Datadog
// database whose Cluster gains them is not rolled for it: CNPG carries the
// annotations onto its Pods in place, and the reader joins at the next
// restart the database takes anyway.
func TestDatadogPlanAnnotationsRollNoPod(t *testing.T) {
	plan := tiers.PostgresTier{ID: "basic-256mb", CPU: "100m", Memory: "256Mi", ContainerMemory: "512Mi"}
	db := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Datadog: &appv1alpha1.DatabaseDatadog{Site: "US1", APIKeySecretName: "k"}}}
	db.Name = "dpg-x"
	labels, annotations := map[string]any{}, map[string]any{}
	datadogInheritedMetadata(db, db.Name, plan, labels, annotations)
	if annotations[appv1alpha1.AnnotationDatadogPlanMemory] != "256Mi" || annotations[appv1alpha1.AnnotationDatadogPlanCPU] != "100m" {
		t.Fatalf("annotations = %v, want the plan's 256Mi and 100m", annotations)
	}

	resources := map[string]any{
		"requests": map[string]any{"cpu": "100m", "memory": "512Mi"},
		"limits":   map[string]any{"cpu": "100m", "memory": "512Mi"},
	}
	before := maps.Clone(annotations)
	delete(before, appv1alpha1.AnnotationDatadogPlanMemory)
	delete(before, appv1alpha1.AnnotationDatadogPlanCPU)
	live := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"instances": int64(1), "resources": resources,
		"inheritedMetadata": map[string]any{"labels": labels, "annotations": before},
	}}}
	live.SetResourceVersion("7")
	desired := map[string]any{"instances": int64(1), "resources": resources,
		"inheritedMetadata": map[string]any{"labels": labels, "annotations": annotations}}
	if clusterPodsRoll(live, desired, false, "") {
		t.Fatal("adding the plan's annotations rolls a running database")
	}

	none := map[string]any{}
	datadogInheritedMetadata(&appv1alpha1.Database{}, "dpg-y", plan, labels, none)
	if len(none) != 0 {
		t.Fatalf("a database without Datadog is marked %v", none)
	}
}
