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
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A recovery reads Render's statuses (w6/m731): "the recovery instance's
// status will advance from Recovery In Progress to Creating and then to
// Available" (render.com/docs/postgresql-backups). CloudNativePG restores a
// recovery in one Job before the first instance exists: barman-cloud fetches
// the base backup, then PostgreSQL replays WAL to the target time and stops
// (pkg/specs/jobs.go, CNPG 1.30.1). That Job running is Recovery In Progress;
// once it succeeds the instance starts, which is Creating.
const (
	cnpgJobRoleLabel        = "cnpg.io/jobRole"
	cnpgJobRoleFullRecovery = "full-recovery"

	// recoveryStallBound is how long a restore may go with no restore pod
	// running before the recovery is failed: a pod that cannot be scheduled
	// or pull its image never fails, so its Job never does. A running
	// restore is never timed out, since a large base backup and its WAL
	// replay can take hours, and Render does not say when it gives up.
	// ADR009 § Recovery statuses records it as a recommendation.
	recoveryStallBound = 30 * time.Minute
)

type restoreState int

const (
	// restoreSettled: not a recovery, a recovery that has served, or one
	// whose restore finished. Readiness decides as for any database.
	restoreSettled restoreState = iota
	restoreRunning
	restoreFailed
)

// restoreProgress is how far a recovery's restore has got. message is the
// Ready condition's (operator text; bex-api publishes a fixed sentence), and
// requeue is when to look again at a running restore.
type restoreProgress struct {
	state   restoreState
	message string
	requeue time.Duration
}

// recordedRecoveryFailure reports a sticky terminal recovery failure already
// recorded on db.Status. Once a recovery that never provisioned has failed,
// Reconcile short-circuits before provisioning PVCs, Poolers, read replicas,
// exports, or settleSuspended so mutations cannot erase ReasonRecoveryFailed
// or spin up billable sub-resources on a dead restore (w36/m840).
func recordedRecoveryFailure(db *appv1alpha1.Database) (restoreProgress, bool) {
	if db.Spec.Recovery == nil || db.Status.Provisioned {
		return restoreProgress{}, false
	}
	ready := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Reason != appv1alpha1.ReasonRecoveryFailed {
		return restoreProgress{}, false
	}
	return restoreProgress{state: restoreFailed, message: ready.Message}, true
}

// recoveryRestore reads a recovery's restore from CloudNativePG's Job and its
// pods. It fails when the Job does (the default backoff limit, six retries
// over about ten minutes) or CNPG calls the cluster unrecoverable, and when
// no restore pod has run for recoveryStallBound. A recorded failure is kept:
// a failed recovery never turns available by itself, even if CNPG later
// gets a pod running.
func (r *DatabaseReconciler) recoveryRestore(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, state cnpgClusterState) restoreProgress {
	if db.Spec.Recovery == nil || db.Status.Provisioned {
		return restoreProgress{}
	}
	// A recorded failure is kept until the database is deleted (ADR009
	// § Recovery statuses): it outranks even a cluster that later reports
	// ready instances, so a failed recovery never turns available by itself.
	if restore, failed := recordedRecoveryFailure(db); failed {
		return restore
	}
	if state.ready > 0 {
		return restoreProgress{}
	}
	running := restoreProgress{state: restoreRunning, message: "restoring the backup of " + db.Spec.Recovery.SourceDatabase, requeue: 10 * time.Second}
	labels := client.MatchingLabels{cnpgClusterLabel: db.Name, cnpgJobRoleLabel: cnpgJobRoleFullRecovery}
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(db.Namespace), labels); err != nil {
		return running
	}
	// The restore could first run once the Cluster existed; every Job,
	// attempt and failed attempt since moves the stall clock forward.
	since := cluster.GetCreationTimestamp().Time
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if job.Status.Succeeded > 0 {
			return restoreProgress{}
		}
		if execution.JobHasCondition(job, batchv1.JobFailed) {
			return restoreProgress{state: restoreFailed, message: "the restore Job failed: " + execution.JobFailureMessage(job, "")}
		}
		since = later(since, job.CreationTimestamp.Time)
	}
	if strings.Contains(strings.ToLower(state.phase), "unrecoverable") {
		return restoreProgress{state: restoreFailed, message: state.message}
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(db.Namespace), labels); err != nil {
		return running
	}
	for _, pod := range pods.Items {
		if pod.Status.Phase == corev1.PodRunning {
			return running
		}
		since = later(since, pod.CreationTimestamp.Time)
		for _, c := range pod.Status.ContainerStatuses {
			if c.State.Terminated != nil {
				since = later(since, c.State.Terminated.FinishedAt.Time)
			}
		}
	}
	if since.IsZero() {
		return running
	}
	left := since.Add(recoveryStallBound).Sub(r.databaseNow())
	if left <= 0 {
		return restoreProgress{state: restoreFailed, message: fmt.Sprintf(
			"no restore pod has run for %s (the restore could not be scheduled or start)", recoveryStallBound)}
	}
	running.requeue = soonerRequeue(running.requeue, left)
	return running
}

// settleRecoveryRestore writes a restore that has not settled: Provisioning
// and Recovering while it runs, Failed and RecoveryFailed (with one Warning
// Event, on the transition) once it has failed.
func (r *DatabaseReconciler) settleRecoveryRestore(ctx context.Context, db *appv1alpha1.Database, restore restoreProgress, exportRequeue time.Duration) (ctrl.Result, error) {
	phase, reason, requeue := appv1alpha1.DBPhaseProvisioning, appv1alpha1.ReasonRecovering, soonerRequeue(restore.requeue, exportRequeue)
	if restore.state == restoreFailed {
		phase, reason, requeue = appv1alpha1.DBPhaseFailed, appv1alpha1.ReasonRecoveryFailed, exportRequeue
	}
	previous := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionReady)
	failedNow := restore.state == restoreFailed && (previous == nil || previous.Reason != reason)
	db.Status.Phase = phase
	meta.SetStatusCondition(&db.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: restore.message, ObservedGeneration: db.Generation,
	})
	if err := updateStatusIfChanged(ctx, r.Client, db); err != nil {
		return ctrl.Result{}, err
	}
	if failedNow && r.Recorder != nil {
		r.Recorder.Eventf(db, "Warning", appv1alpha1.ReasonRecoveryFailed, "%s", restore.message)
	}
	return ctrl.Result{RequeueAfter: requeue}, nil
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
