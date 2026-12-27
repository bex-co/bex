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
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// A disk restore stops the service, and Ready says so until an instance is
// ready again: bex-api tells the start that follows a restore from an instance
// that failed by Ready having been False since before the restore finished, and
// a failed restore leaves the service stopped, not ready.
func TestDiskRestoreKeepsReadyFalseUntilTheServiceIsBack(t *testing.T) {
	app := activeApp("tea-restore")
	app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 1}
	r, cl, nn := lifecycleFixture(t, app)
	r.DiskSnapshots = DiskSnapshotStore{Endpoint: "https://s3.example.invalid", Bucket: "snapshots", S3Secret: "s3", AgePublicKey: "age1test", AgeSecret: "age"}
	r.BackupHelperImage = "ghcr.io/bex-co/bex:test"
	ctx := t.Context()

	request := func(at string, generation int64) {
		t.Helper()
		live := liveApp(t, cl, nn)
		live.Spec.Disk.RestoreSnapshot = "snap-1"
		metav1.SetMetaDataAnnotation(&live.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, at)
		live.Generation = generation
		if err := cl.Update(ctx, &live); err != nil {
			t.Fatal(err)
		}
	}
	jobKey := types.NamespacedName{Namespace: nn.Namespace, Name: diskRestoreName(nn.Name)}
	finishJob := func(status batchv1.JobStatus) {
		t.Helper()
		var job batchv1.Job
		if err := cl.Get(ctx, jobKey, &job); err != nil {
			t.Fatalf("restore Job: %v", err)
		}
		job.Status = status
		if err := cl.Status().Update(ctx, &job); err != nil {
			t.Fatal(err)
		}
	}
	// wantDown asserts the service reads as down for reason and is not parked or
	// failed, and returns Ready's transition.
	wantDown := func(stage, reason string) time.Time {
		t.Helper()
		live := liveApp(t, cl, nn)
		ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
		if ready == nil || ready.Status != metav1.ConditionFalse || ready.Reason != reason {
			t.Fatalf("%s: Ready = %+v, want False/%s", stage, ready, reason)
		}
		if live.Status.Phase != appv1alpha1.PhaseRunning {
			t.Fatalf("%s: phase = %q, want Running", stage, live.Status.Phase)
		}
		if meta.IsStatusConditionTrue(live.Status.Conditions, appv1alpha1.ConditionServing) {
			t.Fatalf("%s: Serving is True with no instance running", stage)
		}
		return ready.LastTransitionTime.Time
	}

	serveReleaseOne(t, r, cl, nn)

	request("2026-12-26T03:46:12Z", 2)
	reconcileOnce(t, r, nn)
	stoppedAt := wantDown("stopping the service", appv1alpha1.DiskReasonRestoreRunning)
	setDeploymentStatus(t, cl, nn, statusDrained)
	reconcileTwice(t, r, nn)
	wantDown("restoring", appv1alpha1.DiskReasonRestoreRunning)

	// The namespace's quota refused the restore's pod until the deadline: the
	// Job failed without one failed pod.
	finishJob(batchv1.JobStatus{Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "DeadlineExceeded"}}})
	reconcileTwice(t, r, nn)
	if at := wantDown("a failed restore", appv1alpha1.DiskReasonRestoreFailed); !at.Equal(stoppedAt) {
		t.Fatalf("a failed restore moved Ready's transition from %s to %s", stoppedAt, at)
	}
	if got := deploymentReplicas(t, cl, nn); got != 0 {
		t.Fatalf("replicas after a failed restore = %d, want 0", got)
	}

	// The owner asks again; the failed Job is cleared and a new one restores.
	request("2026-12-26T04:00:00Z", 2)
	reconcileTwice(t, r, nn)
	wantDown("the second restore", appv1alpha1.DiskReasonRestoreRunning)
	finishJob(batchv1.JobStatus{Succeeded: 1})
	reconcileOnce(t, r, nn)
	if at := wantDown("starting on the restored disk", reasonRolloutProgressing); !at.Equal(stoppedAt) {
		t.Fatalf("the start after the restore moved Ready's transition from %s to %s", stoppedAt, at)
	}
	if got := deploymentReplicas(t, cl, nn); got != 1 {
		t.Fatalf("replicas after the restore = %d, want 1", got)
	}

	setDeploymentStatus(t, cl, nn, statusRolledOut)
	reconcileTwice(t, r, nn)
	if live := liveApp(t, cl, nn); !meta.IsStatusConditionTrue(live.Status.Conditions, appv1alpha1.ConditionReady) {
		t.Fatalf("conditions once the service is back = %+v, want Ready", live.Status.Conditions)
	}
}

// A service that is parked, or whose release is still building or rolling out,
// already says why it is not ready: its restore leaves Ready alone.
func TestDiskRestoreDowntimeLeavesAnotherPhasesReadyAlone(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{appv1alpha1.PhaseHibernated, appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying, appv1alpha1.PhaseFailed} {
		app := activeApp("tea-restore")
		app.Status.Phase = phase
		stampNotReadyCondition(app, "Before", "before")
		stampDiskRestoreDowntime(app)
		if ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady); ready.Reason != "Before" {
			t.Errorf("%s: Ready = %+v, want it unchanged", phase, ready)
		}
	}
}
