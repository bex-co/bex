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
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var recoveryStart = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

// recoveringDatabase is a recovery as bex-api's Recover writes it, on an
// operator with a backup store whose clock reads *now.
func recoveringDatabase(t *testing.T, now *time.Time) (*DatabaseReconciler, client.Client, reconcile.Request) {
	t.Helper()
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-copy", Namespace: "default", UID: "uid-dpg-copy", Finalizers: []string{dbFinalizer}},
		Spec: appv1alpha1.DatabaseSpec{
			Name: "copy", Plan: "basic-256mb",
			Recovery: &appv1alpha1.DatabaseRecovery{
				SourceDatabase: "dpg-source", SourceBackupServerName: "dpg-source", TargetTime: "2026-11-30T11:00:00Z",
			},
		},
	}
	r, cl, req := newDatabaseReconciler(t, db)
	r.Backup = testStore
	serveArchives(t, r)
	r.Now = func() time.Time { return *now }
	return r, cl, req
}

// restoreJob is CloudNativePG 1.30's full-recovery Job for dpg-copy as it
// labels it, made at created.
func restoreJob(created time.Time) *batchv1.Job {
	return &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "dpg-copy-1-full-recovery", Namespace: "default", CreationTimestamp: metav1.NewTime(created),
		Labels: map[string]string{cnpgClusterLabel: "dpg-copy", cnpgJobRoleLabel: cnpgJobRoleFullRecovery},
	}}
}

// restorePod is one attempt of that Job, made at created, in phase.
func restorePod(name string, created time.Time, phase corev1.PodPhase) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "default", CreationTimestamp: metav1.NewTime(created),
			Labels: map[string]string{cnpgClusterLabel: "dpg-copy", cnpgJobRoleLabel: cnpgJobRoleFullRecovery},
		},
		Status: corev1.PodStatus{Phase: phase},
	}
}

func createAll(t *testing.T, cl client.Client, objs ...client.Object) {
	t.Helper()
	for _, o := range objs {
		if err := cl.Create(context.Background(), o); err != nil {
			t.Fatal(err)
		}
	}
}

func updateJobStatus(t *testing.T, cl client.Client, edit func(*batchv1.Job)) {
	t.Helper()
	var job batchv1.Job
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-copy-1-full-recovery"}, &job); err != nil {
		t.Fatal(err)
	}
	edit(&job)
	if err := cl.Status().Update(context.Background(), &job); err != nil {
		t.Fatal(err)
	}
}

func failedJobCondition(job *batchv1.Job) {
	job.Status.Failed = 7
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded",
		Message: "Job has reached the specified backoff limit",
	}}
}

// A recovery reads Recovering while CloudNativePG restores it (before its
// Job exists, and while a restore pod runs), then the ordinary not-yet-Ready
// reason once the Job has succeeded and the instance starts, then Ready
// (w6/m731: Render's Recovery In Progress, Creating, Available).
func TestARecoveryReadsRecoveringThenCreatingThenReady(t *testing.T) {
	now := recoveryStart
	r, cl, req := recoveringDatabase(t, &now)

	got := reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || readyReason(got) != "False/"+appv1alpha1.ReasonRecovering {
		t.Fatalf("before CNPG's Job: phase %q Ready %s, want Provisioning False/Recovering", got.Status.Phase, readyReason(got))
	}

	createAll(t, cl, restoreJob(now), restorePod("dpg-copy-1-full-recovery-a", now, corev1.PodRunning))
	// A restore that runs for hours is slow, not failed.
	now = now.Add(5 * time.Hour)
	if got := reconcileDB(t, r, cl, req); readyReason(got) != "False/"+appv1alpha1.ReasonRecovering {
		t.Fatalf("restore running for 5h: Ready %s, want False/Recovering", readyReason(got))
	}

	updateJobStatus(t, cl, func(job *batchv1.Job) { job.Status.Succeeded = 1 })
	got = reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || readyReason(got) != "False/"+string(appv1alpha1.DBPhaseProvisioning) || got.Status.Provisioned {
		t.Fatalf("restored, instance starting: phase %q Ready %s provisioned %v, want Provisioning False/Provisioning",
			got.Status.Phase, readyReason(got), got.Status.Provisioned)
	}

	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 0)
	got = reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || got.Status.Provisioned {
		t.Fatalf("healthy before Service endpoints: phase %q Ready %s provisioned %v, want Provisioning", got.Status.Phase, readyReason(got), got.Status.Provisioned)
	}
	endpoint := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{
			Name: "dpg-copy-rw-slice", Namespace: req.Namespace,
			Labels: map[string]string{discoveryv1.LabelServiceName: "dpg-copy-rw"},
		},
		AddressType: discoveryv1.AddressTypeIPv4,
		Endpoints: []discoveryv1.Endpoint{{
			Addresses:  []string{"192.0.2.10"},
			Conditions: discoveryv1.EndpointConditions{Ready: new(false)},
		}},
	}
	createAll(t, cl, endpoint)
	got = reconcileDB(t, r, cl, req)
	if got.Status.Provisioned {
		t.Fatalf("an unready Service endpoint provisioned the database: Ready %s", readyReason(got))
	}
	endpoint.Endpoints[0].Conditions.Ready = new(true)
	if err := cl.Update(t.Context(), endpoint); err != nil {
		t.Fatal(err)
	}
	got = reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseReady || !got.Status.Provisioned || readyReason(got) != "True/"+appv1alpha1.ReasonProvisioned {
		t.Fatalf("healthy: phase %q Ready %s provisioned %v, want the first Ready", got.Status.Phase, readyReason(got), got.Status.Provisioned)
	}
}

// A restore that fails, by its Job, by CNPG's unrecoverable phase or by
// making no progress for recoveryStallBound, is a failed recovery with its
// reason; one still inside the bound keeps reading Recovering, with a requeue
// no later than the bound.
func TestAFailedRestoreIsAFailedRecovery(t *testing.T) {
	for _, tc := range []struct {
		name        string
		setup       func(t *testing.T, cl client.Client, req reconcile.Request)
		elapsed     time.Duration
		wantFailed  bool
		wantMessage string
	}{
		{
			name: "the Job exhausted its backoff limit",
			setup: func(t *testing.T, cl client.Client, _ reconcile.Request) {
				createAll(t, cl, restoreJob(recoveryStart))
				updateJobStatus(t, cl, failedJobCondition)
			},
			elapsed: 12 * time.Minute, wantFailed: true, wantMessage: "the restore Job failed: BackoffLimitExceeded: Job has reached the specified backoff limit",
		},
		{
			name: "CNPG calls the cluster unrecoverable",
			setup: func(t *testing.T, cl client.Client, req reconcile.Request) {
				createAll(t, cl, restoreJob(recoveryStart))
				setClusterStatus(t, cl, req, "Cluster is unrecoverable and needs manual intervention", 0, 0)
			},
			elapsed: time.Minute, wantFailed: true,
		},
		{
			name: "the restore pod never started",
			setup: func(t *testing.T, cl client.Client, _ reconcile.Request) {
				createAll(t, cl, restoreJob(recoveryStart), restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodPending))
			},
			elapsed: recoveryStallBound, wantFailed: true, wantMessage: "no restore pod has run for 30m0s",
		},
		{
			name: "an attempt failed and the next never started",
			setup: func(t *testing.T, cl client.Client, _ reconcile.Request) {
				failed := restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodFailed)
				failed.Status.ContainerStatuses = []corev1.ContainerStatus{{State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, FinishedAt: metav1.NewTime(recoveryStart.Add(time.Minute))},
				}}}
				createAll(t, cl, restoreJob(recoveryStart), failed,
					restorePod("dpg-copy-1-full-recovery-b", recoveryStart.Add(2*time.Minute), corev1.PodPending))
			},
			elapsed: 2*time.Minute + recoveryStallBound, wantFailed: true,
		},
		{
			name: "a pending pod inside the bound",
			setup: func(t *testing.T, cl client.Client, _ reconcile.Request) {
				createAll(t, cl, restoreJob(recoveryStart), restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodPending))
			},
			elapsed: recoveryStallBound - 4*time.Second,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := recoveryStart
			r, cl, req := recoveringDatabase(t, &now)
			reconcileDB(t, r, cl, req)
			tc.setup(t, cl, req)
			now = recoveryStart.Add(tc.elapsed)
			result, err := r.Reconcile(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			var got appv1alpha1.Database
			if err := cl.Get(context.Background(), req.NamespacedName, &got); err != nil {
				t.Fatal(err)
			}
			if !tc.wantFailed {
				if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || readyReason(got) != "False/"+appv1alpha1.ReasonRecovering {
					t.Fatalf("phase %q Ready %s, want still Recovering", got.Status.Phase, readyReason(got))
				}
				if result.RequeueAfter <= 0 || result.RequeueAfter > 4*time.Second {
					t.Fatalf("requeue %v, want at the bound (4s away)", result.RequeueAfter)
				}
				return
			}
			if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed || got.Status.Provisioned {
				t.Fatalf("phase %q Ready %s provisioned %v, want Failed False/RecoveryFailed", got.Status.Phase, readyReason(got), got.Status.Provisioned)
			}
			if message := readyMessage(got); !strings.Contains(message, tc.wantMessage) || message == "" {
				t.Fatalf("Ready message %q, want it to say %q", message, tc.wantMessage)
			}
		})
	}
}

// A failed recovery never turns available by itself: CloudNativePG getting a
// pod running, or the instance even turning healthy afterwards, leaves it
// failed until its owner deletes it (w6/m731 t007).
func TestAFailedRecoveryNeverTurnsAvailableByItself(t *testing.T) {
	now := recoveryStart
	r, cl, req := recoveringDatabase(t, &now)
	reconcileDB(t, r, cl, req)
	createAll(t, cl, restoreJob(recoveryStart), restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodPending))
	now = now.Add(recoveryStallBound)
	if got := reconcileDB(t, r, cl, req); readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("stalled restore: Ready %s, want RecoveryFailed", readyReason(got))
	}

	pod := &corev1.Pod{}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-copy-1-full-recovery-a"}, pod); err != nil {
		t.Fatal(err)
	}
	pod.Status.Phase = corev1.PodRunning
	if err := cl.Status().Update(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("pod running after the failure: phase %q Ready %s, want still failed", got.Status.Phase, readyReason(got))
	}
	updateJobStatus(t, cl, func(job *batchv1.Job) { job.Status.Succeeded = 1 })
	if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseFailed {
		t.Fatalf("Job succeeded after the failure: phase %q, want still Failed", got.Status.Phase)
	}
	// The restore then genuinely completes: CNPG reports a ready instance.
	// The recorded failure is still kept until the database is deleted
	// (ADR009 § Recovery statuses), never flipped back to Available.
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 18)
	if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseFailed ||
		readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed || got.Status.Provisioned {
		t.Fatalf("instance healthy after the failure: phase %q Ready %s provisioned %v, want still Failed False/RecoveryFailed",
			got.Status.Phase, readyReason(got), got.Status.Provisioned)
	}
}

// The state lives in the Database's status and in CNPG's objects, never in
// the reconciler: a new operator process (a restart mid-recovery) reads the
// same Recovering, then the same failure, and the failure's stall clock runs
// from the cluster's objects, not from when the new process started.
func TestAnOperatorRestartKeepsTheRecoveryState(t *testing.T) {
	now := recoveryStart
	r, cl, req := recoveringDatabase(t, &now)
	reconcileDB(t, r, cl, req)
	createAll(t, cl, restoreJob(recoveryStart), restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodPending))

	restarted := func() *DatabaseReconciler {
		return &DatabaseReconciler{Client: cl, Scheme: r.Scheme, Backup: testStore, Now: func() time.Time { return now }}
	}
	now = recoveryStart.Add(10 * time.Minute)
	if got := reconcileDB(t, restarted(), cl, req); readyReason(got) != "False/"+appv1alpha1.ReasonRecovering {
		t.Fatalf("after a restart mid-recovery: Ready %s, want Recovering", readyReason(got))
	}
	now = recoveryStart.Add(recoveryStallBound)
	if got := reconcileDB(t, restarted(), cl, req); readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("after another restart at the bound: Ready %s, want RecoveryFailed", readyReason(got))
	}
	if got := reconcileDB(t, restarted(), cl, req); got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("failed recovery after a restart: phase %q Ready %s", got.Status.Phase, readyReason(got))
	}
}

// A recovery deleted while it restores goes the ordinary way: its Cluster is
// deleted at once (stopping the restore), the finalizer is released, and the
// backup purge covers the copy's own archive, never the source's it was
// restoring from.
func TestARecoveryDeletedWhileRecoveringIsDeleted(t *testing.T) {
	ctx := context.Background()
	now := recoveryStart
	r, cl, req := recoveringDatabase(t, &now)
	createAll(t, cl, restoreJob(recoveryStart), restorePod("dpg-copy-1-full-recovery-a", recoveryStart, corev1.PodRunning))
	got := reconcileDB(t, r, cl, req)
	if readyReason(got) != "False/"+appv1alpha1.ReasonRecovering {
		t.Fatalf("Ready %s, want Recovering", readyReason(got))
	}
	if prefixes := databaseArchivePrefixes(&got); !slices.Contains(prefixes, "dpg-copy") ||
		slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(p, "dpg-source") }) {
		t.Fatalf("the copy's purge prefixes are %v: want its own archive and never the source's", prefixes)
	}

	if err := cl.Delete(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); !apierrors.IsNotFound(err) {
		t.Fatalf("the restoring Cluster was not deleted: %v", err)
	}
}

// TestAFailedRecoveryShortCircuitsSuspendAndBillableSubresources (w36/m840):
// once a recovery fails, Reconcile short-circuits before settleSuspended and
// before creating Poolers, read replicas, or export Jobs, so spec mutations
// cannot erase ReasonRecoveryFailed or provision billable resources.
func TestAFailedRecoveryShortCircuitsSuspendAndBillableSubresources(t *testing.T) {
	ctx := context.Background()
	now := recoveryStart
	r, cl, req := recoveringDatabase(t, &now)
	reconcileDB(t, r, cl, req)
	createAll(t, cl, restoreJob(recoveryStart))
	updateJobStatus(t, cl, failedJobCondition)
	got := reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("initial failure: phase %q Ready %s, want Failed False/RecoveryFailed", got.Status.Phase, readyReason(got))
	}

	// Mutate the failed recovery with suspend + billable sub-resources.
	got.Spec.Suspended = true
	got.Spec.Pooler = true
	got.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "rr-1"}}
	got.Spec.Exports = []appv1alpha1.DatabaseExportRequest{{ID: "exp-1", RequestedAt: now.Format(time.RFC3339)}}
	if err := cl.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}

	got = reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed || got.Status.Provisioned {
		t.Fatalf("suspended failed recovery: phase %q Ready %s provisioned %v, want Failed False/RecoveryFailed",
			got.Status.Phase, readyReason(got), got.Status.Provisioned)
	}

	// Verify no Pooler, no read-replica Cluster, and no export Job were created.
	poolers := &unstructured.UnstructuredList{}
	poolers.SetGroupVersionKind(cnpgPoolerGVK)
	if err := cl.List(ctx, poolers, client.InNamespace(got.Namespace)); err != nil {
		t.Fatal(err)
	}
	if len(poolers.Items) != 0 {
		t.Fatalf("expected 0 Poolers on failed recovery, got %d", len(poolers.Items))
	}
	clusters := &unstructured.UnstructuredList{}
	clusters.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.List(ctx, clusters, client.InNamespace(got.Namespace)); err != nil {
		t.Fatal(err)
	}
	if len(clusters.Items) != 1 || clusters.Items[0].GetName() != got.Name {
		t.Fatalf("expected only primary Cluster %q (no read-replica clusters), got %d", got.Name, len(clusters.Items))
	}
	var exportJobs batchv1.JobList
	if err := cl.List(ctx, &exportJobs, client.InNamespace(got.Namespace), client.MatchingLabels{logicalExportDBLabel: got.Name}); err != nil {
		t.Fatal(err)
	}
	if len(exportJobs.Items) != 0 {
		t.Fatalf("expected 0 export Jobs on failed recovery, got %d", len(exportJobs.Items))
	}

	// Flipping spec.suspended back to false still keeps ReasonRecoveryFailed.
	got.Spec.Suspended = false
	if err := cl.Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	got = reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(got) != "False/"+appv1alpha1.ReasonRecoveryFailed {
		t.Fatalf("unsuspended failed recovery: phase %q Ready %s, want Failed False/RecoveryFailed",
			got.Status.Phase, readyReason(got))
	}
}

func readyMessage(db appv1alpha1.Database) string {
	for _, c := range db.Status.Conditions {
		if c.Type == appv1alpha1.ConditionReady {
			return c.Message
		}
	}
	return ""
}

// TestPooledRecoveryFailureTransitionsToRecoveryFailedWithoutAppSecret (w5/m1057 t002):
// when a pooled PITR recovery is missing its <db>-app Secret, reconcilePooler
// reports poolerRequeue=true, which previously returned early before
// reconcileDatabaseReadiness and wedged failed recoveries forever in
// recovery_in_progress. Both failure detection and normal pooled readiness must
// advance cleanly.
func TestPooledRecoveryFailureTransitionsToRecoveryFailedWithoutAppSecret(t *testing.T) {
	ctx := context.Background()

	t.Run("failed pooled recovery reaches RecoveryFailed without <db>-app Secret", func(t *testing.T) {
		now := recoveryStart
		r, cl, req := recoveringDatabase(t, &now)
		// Enable Pooler on the recovering Database.
		var db appv1alpha1.Database
		if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.Pooler = true
		if err := cl.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		// Reconcile once so the Cluster exists, then remove <db>-app to model a
		// recovery whose credential Secret has not been created by CNPG yet.
		reconcileDB(t, r, cl, req)
		appSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ApplicationSecretName(db.Name), Namespace: db.Namespace}}
		if err := cl.Delete(ctx, appSecret); err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
		poolerSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: db.CurrentPoolerSecretName(), Namespace: db.Namespace}}
		if err := cl.Delete(ctx, poolerSecret); err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}

		// While the restore Job runs with <db>-app absent, status still records Recovering.
		createAll(t, cl, restoreJob(now), restorePod("dpg-copy-1-full-recovery-a", now, corev1.PodRunning))
		running := reconcileDB(t, r, cl, req)
		if running.Status.Phase != appv1alpha1.DBPhaseProvisioning || readyReason(running) != "False/"+appv1alpha1.ReasonRecovering {
			t.Fatalf("pooled recovery running without -app: phase=%q Ready=%s, want Provisioning False/Recovering",
				running.Status.Phase, readyReason(running))
		}

		// Once the restore Job fails while <db>-app is still absent, status must
		// transition cleanly to Failed / RecoveryFailed instead of wedging.
		updateJobStatus(t, cl, failedJobCondition)
		failed := reconcileDB(t, r, cl, req)
		if failed.Status.Phase != appv1alpha1.DBPhaseFailed || readyReason(failed) != "False/"+appv1alpha1.ReasonRecoveryFailed || failed.Status.Provisioned {
			t.Fatalf("pooled recovery failed without -app: phase=%q Ready=%s provisioned=%v, want Failed False/RecoveryFailed",
				failed.Status.Phase, readyReason(failed), failed.Status.Provisioned)
		}
	})

	t.Run("healthy pooled recovery waits for <db>-app before Ready then converges", func(t *testing.T) {
		now := recoveryStart
		r, cl, req := recoveringDatabase(t, &now)
		var db appv1alpha1.Database
		if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.Pooler = true
		if err := cl.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		reconcileDB(t, r, cl, req)
		// Remove -app and -pooler-app so poolerRequeue stays true.
		_ = cl.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ApplicationSecretName(db.Name), Namespace: db.Namespace}})
		_ = cl.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: db.CurrentPoolerSecretName(), Namespace: db.Namespace}})

		createAll(t, cl, restoreJob(now))
		updateJobStatus(t, cl, func(job *batchv1.Job) { job.Status.Succeeded = 1 })
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 18)
		createAll(t, cl, &discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{
				Name: "dpg-copy-rw-slice", Namespace: req.Namespace,
				Labels: map[string]string{discoveryv1.LabelServiceName: "dpg-copy-rw"},
			},
			AddressType: discoveryv1.AddressTypeIPv4,
			Endpoints: []discoveryv1.Endpoint{{
				Addresses:  []string{"192.0.2.10"},
				Conditions: discoveryv1.EndpointConditions{Ready: new(true)},
			}},
		})

		// Even with primary healthy + endpoint ready, missing -app holds Ready at Provisioning.
		res, err := r.Reconcile(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if res.RequeueAfter != settleRequeue {
			t.Fatalf("requeue while pooler secret pending = %v, want %v", res.RequeueAfter, settleRequeue)
		}
		if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		if db.Status.Phase != appv1alpha1.DBPhaseProvisioning || db.Status.Provisioned {
			t.Fatalf("without -app secret: phase=%q provisioned=%v, want Provisioning/false", db.Status.Phase, db.Status.Provisioned)
		}

		// Once -app arrives, pooler secret is projected and Database transitions to Ready.
		createAll(t, cl, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ApplicationSecretName(db.Name), Namespace: db.Namespace},
			Data:       map[string][]byte{"username": []byte("u"), "password": []byte("p"), "dbname": []byte("d")},
		})
		ready := reconcileDB(t, r, cl, req)
		if ready.Status.Phase != appv1alpha1.DBPhaseReady || !ready.Status.Provisioned {
			t.Fatalf("after -app secret arrived: phase=%q provisioned=%v, want Ready/true", ready.Status.Phase, ready.Status.Provisioned)
		}
		var projected corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: ready.CurrentPoolerSecretName()}, &projected); err != nil {
			t.Fatalf("pooler secret not projected: %v", err)
		}
	})
}
