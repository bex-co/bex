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
	"context"
	"encoding/json"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/298: the readiness timeout is in every instance Pod's spec, so an
// existing Cluster takes it only when its Pods roll anyway; the strategy
// changes in place at once.
func TestReconcileClusterHoldsTheReadinessTimeoutUntilTheClusterRolls(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free"},
	}
	cl, reconcile := clusterReconcileHarness(t, db)
	plan, gb := resolvePlan(db.Spec)
	params := clusterParams{plan: plan, storageGB: gb, namespace: db.Namespace}
	readiness := func(u *unstructured.Unstructured) map[string]any {
		got, _, _ := unstructured.NestedMap(u.Object, "spec", "probes", "readiness")
		return got
	}

	if got := readiness(reconcile(params)); got["type"] != cnpgProbeQuery || got["timeoutSeconds"] != singleInstanceReadinessTimeoutSeconds {
		t.Fatalf("a new Cluster's readiness = %v", got)
	}

	// A Cluster created before w8/298: neither its spec nor its projection
	// has probes.
	live := reconcile(params)
	unstructured.RemoveNestedField(live.Object, "spec", "probes")
	var projected map[string]any
	if err := json.Unmarshal([]byte(live.GetAnnotations()[annotationProjectedSpec]), &projected); err != nil {
		t.Fatal(err)
	}
	delete(projected, "probes")
	encoded, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	annotations := live.GetAnnotations()
	annotations[annotationProjectedSpec] = string(encoded)
	live.SetAnnotations(annotations)
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	got := readiness(reconcile(params))
	if _, has := got["timeoutSeconds"]; has {
		t.Fatalf("an unchanged Cluster was given the timeout (restarting its instance): %v", got)
	}
	if got["type"] != cnpgProbeQuery {
		t.Errorf("the strategy, which restarts nothing, was held: %v", got)
	}

	// A restart rolls the instance anyway; the timeout rides along and stays.
	db.Spec.RestartedAt = "2026-11-12T23:00:00Z"
	for range 2 {
		if got := readiness(reconcile(params)); got["timeoutSeconds"] != singleInstanceReadinessTimeoutSeconds {
			t.Fatalf("a restarting Cluster's readiness = %v", got)
		}
	}

	// A standby rolls the instances too, and the Cluster returns to CNPG's
	// readiness defaults.
	params.highAvailability = true
	if got := readiness(reconcile(params)); got != nil {
		t.Errorf("a Cluster gaining a standby keeps readiness %v, want CNPG's defaults", got)
	}
}

// w6/m1094: the liveness timing of a Cluster with a standby is in every
// instance Pod's spec too, so it reaches and leaves a live Cluster only when
// its Pods roll anyway.
func TestReconcileClusterHoldsTheLivenessTimingUntilTheClusterRolls(t *testing.T) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: "tea-a", UID: "db-uid"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-4gb", HighAvailability: true},
	}
	cl, reconcile := clusterReconcileHarness(t, db)
	plan, gb := resolvePlan(db.Spec)
	params := clusterParams{plan: plan, storageGB: gb, namespace: db.Namespace, highAvailability: true}
	// CNPG's webhook writes its isolation check beside the timing.
	isolationCheck := map[string]any{"enabled": true, "requestTimeout": int64(1000), "connectionTimeout": int64(1000)}
	expect := func(when string, u *unstructured.Unstructured, want map[string]any) {
		t.Helper()
		got, _, _ := unstructured.NestedMap(u.Object, "spec", "probes", "liveness")
		delete(got, "isolationCheck")
		if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: liveness timing = %v, want %v", when, got, want)
		}
	}
	defaulted := func(u *unstructured.Unstructured) {
		t.Helper()
		if err := unstructured.SetNestedMap(u.Object, isolationCheck, "spec", "probes", "liveness", "isolationCheck"); err != nil {
			t.Fatal(err)
		}
		if err := cl.Update(context.Background(), u); err != nil {
			t.Fatal(err)
		}
	}
	expect("a new Cluster", reconcile(params), standbyLiveness())

	// An HA Cluster from before the timing: neither its spec nor its
	// projection has it.
	live := reconcile(params)
	withdrawn := cnpgClusterSpec(params)
	delete(withdrawn, "probes")
	unstructured.RemoveNestedField(live.Object, "spec", "probes")
	encoded, err := json.Marshal(withdrawn)
	if err != nil {
		t.Fatal(err)
	}
	annotations := live.GetAnnotations()
	annotations[annotationProjectedSpec] = string(encoded)
	live.SetAnnotations(annotations)
	defaulted(live)
	held := reconcile(params)
	expect("an unchanged Cluster", held, nil)
	if again := reconcile(params); again.GetResourceVersion() != held.GetResourceVersion() {
		t.Fatal("a second pass over an unchanged Cluster wrote it again")
	}

	// A restart rolls the instances anyway: the timing rides along and stays.
	db.Spec.RestartedAt = "2026-12-28T23:00:00Z"
	for range 2 {
		expect("a restarted Cluster", reconcile(params), standbyLiveness())
	}
	if got, _, _ := unstructured.NestedMap(reconcile(params).Object, "spec", "probes", "liveness", "isolationCheck"); !reflect.DeepEqual(got, isolationCheck) {
		t.Errorf("isolation check = %v, want CNPG's %v", got, isolationCheck)
	}

	// Turning HA off removes the standby and rolls no Pod, so the timing waits
	// for the next roll here too.
	params.highAvailability = false
	expect("a Cluster losing its standby", reconcile(params), standbyLiveness())
	db.Spec.RestartedAt = "2026-12-29T01:00:00Z"
	expect("a restarted single instance", reconcile(params), nil)

	// A standby rolls the instances, so it brings the timing back.
	params.highAvailability = true
	expect("a Cluster gaining a standby", reconcile(params), standbyLiveness())
}
