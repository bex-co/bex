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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestDatabaseReadClusterStatusStampsLastOOMKilledAt(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	clusterObj := func() *unstructured.Unstructured {
		c := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": cnpgClusterGVK.GroupVersion().String(),
			"kind":       cnpgClusterGVK.Kind,
			"metadata":   map[string]any{"name": "dpg-oom", "namespace": "tenant"},
			"status":     map[string]any{"readyInstances": int64(0), "phase": "Setting up primary"},
		}}
		return c
	}
	instancePod := func(name, cluster, role string, statuses ...corev1.ContainerStatus) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "tenant",
				Labels:    map[string]string{cnpgClusterLabel: cluster, cnpgPodRoleLabel: role},
			},
			Status: corev1.PodStatus{ContainerStatuses: statuses},
		}
	}

	firstOOM := time.Date(2026, 12, 13, 10, 0, 5, 500_000_000, time.UTC)
	secondOOM := time.Date(2026, 12, 13, 10, 15, 20, 0, time.UTC)
	otherOOM := time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC)

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		clusterObj(),
		// Non-OOM exit and sidecar OOM on this cluster must both be ignored.
		instancePod("dpg-oom-1", "dpg-oom", cnpgPodRoleInstance,
			corev1.ContainerStatus{
				Name: "postgres",
				LastTerminationState: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{Reason: "Error", FinishedAt: metav1.NewTime(otherOOM)},
				},
			},
			corev1.ContainerStatus{
				Name: "plugin-barman-cloud",
				LastTerminationState: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(otherOOM)},
				},
			},
		),
		// Another cluster's instance and a non-instance pod must be ignored.
		instancePod("dpg-other-1", "dpg-other", cnpgPodRoleInstance,
			corev1.ContainerStatus{
				Name: "postgres",
				State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(otherOOM)},
				},
			},
		),
		instancePod("dpg-oom-job", "dpg-oom", "job",
			corev1.ContainerStatus{
				Name: "postgres",
				State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(otherOOM)},
				},
			},
		),
	).Build()

	r := &DatabaseReconciler{Client: cl}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-oom", Namespace: "tenant"}}
	r.readClusterStatus(context.Background(), db, clusterObj(), false)
	if db.Status.LastOOMKilledAt != "" {
		t.Fatalf("LastOOMKilledAt = %q with no postgres OOM, want empty", db.Status.LastOOMKilledAt)
	}

	// Instance terminated by OOM (LastTerminationState after kubelet restart).
	pod1 := instancePod("dpg-oom-2", "dpg-oom", cnpgPodRoleInstance, corev1.ContainerStatus{
		Name: "postgres",
		LastTerminationState: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(firstOOM)},
		},
	})
	if err := cl.Create(context.Background(), pod1); err != nil {
		t.Fatal(err)
	}
	r.readClusterStatus(context.Background(), db, clusterObj(), false)
	if want := "2026-12-13T10:00:05Z"; db.Status.LastOOMKilledAt != want {
		t.Fatalf("LastOOMKilledAt = %q, want %q", db.Status.LastOOMKilledAt, want)
	}

	// Deleting the pod must not erase the recorded OOM time (debounce durability).
	if err := cl.Delete(context.Background(), pod1); err != nil {
		t.Fatal(err)
	}
	r.readClusterStatus(context.Background(), db, clusterObj(), false)
	if want := "2026-12-13T10:00:05Z"; db.Status.LastOOMKilledAt != want {
		t.Fatalf("LastOOMKilledAt after pod deletion = %q, want %q", db.Status.LastOOMKilledAt, want)
	}

	// A newer OOM kill in State.Terminated (before restart) advances the stamp,
	// while an older one on another pod does not regress it.
	olderPod := instancePod("dpg-oom-3", "dpg-oom", cnpgPodRoleInstance, corev1.ContainerStatus{
		Name: "postgres",
		LastTerminationState: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(firstOOM.Add(-time.Minute))},
		},
	})
	newerPod := instancePod("dpg-oom-4", "dpg-oom", cnpgPodRoleInstance, corev1.ContainerStatus{
		Name: "postgres",
		State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{Reason: containerReasonOOMKilled, FinishedAt: metav1.NewTime(secondOOM)},
		},
	})
	for _, obj := range []client.Object{olderPod, newerPod} {
		if err := cl.Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
	r.readClusterStatus(context.Background(), db, clusterObj(), false)
	if want := secondOOM.Format(time.RFC3339); db.Status.LastOOMKilledAt != want {
		t.Fatalf("LastOOMKilledAt after newer OOM = %q, want %q", db.Status.LastOOMKilledAt, want)
	}

	// Deleting newerPod leaves only olderPod; monotonic stamp must hold.
	if err := cl.Delete(context.Background(), newerPod); err != nil {
		t.Fatal(err)
	}
	r.readClusterStatus(context.Background(), db, clusterObj(), false)
	if want := secondOOM.Format(time.RFC3339); db.Status.LastOOMKilledAt != want {
		t.Fatalf("LastOOMKilledAt regressed to %q, want %q", db.Status.LastOOMKilledAt, want)
	}
}
