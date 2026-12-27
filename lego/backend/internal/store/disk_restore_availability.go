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

import (
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A disk snapshot restore stops the service, rewrites its disk and starts it
// again. The owner asked for that downtime, so it is no failed instance:
// Render's server_failed is an application that exits or keeps failing its
// health check (docs/render-artifacts/service-events.md). Before, the start
// that follows a restore read as one, with a failure email and push. What the
// restore does not explain is still an outage: a restore that fails
// (diskRestoreFailure), a crash or a lost machine as the service starts again,
// a service not back within diskRestoreStartBudget, and anything after it was
// back.

// diskRestoreStartBudget is how long a restore explains a service that is not
// running for a reason other than the restore Job: the stop before it, counted
// from the owner's request, and the start after it. It is the time Render and
// bex give a new instance to become healthy.
const diskRestoreStartBudget = deploybudgets.RolloutBudget

// diskRestoreDowntime is what a service that is not ready owes to a disk
// restore. The zero value is a service that owes it nothing.
type diskRestoreDowntime struct {
	restoring bool
	// finishedAt is when the restore finished and the service began to start
	// again; zero before that.
	finishedAt time.Time
	// until is when the restore stops explaining the downtime. Zero while the
	// restore Job runs, which its own deadline ends.
	until time.Time
}

// diskRestoreDowntimeOf reads app's restore for ready, its Ready=False
// condition. The operator keeps Ready False from the stop until an instance is
// ready again, so a transition after the restore finished is a later outage.
func diskRestoreDowntimeOf(app *appv1alpha1.App, ready *metav1.Condition) diskRestoreDowntime {
	request := app.DiskRestoreRequest()
	if request == "" {
		return diskRestoreDowntime{}
	}
	if app.Annotations[appv1alpha1.DiskRestoredAnnotation] == request {
		finished := diskRestoreTime(app, appv1alpha1.DiskRestoreCompletedAtAnnotation)
		if finished.IsZero() || ready.LastTransitionTime.After(finished) {
			return diskRestoreDowntime{}
		}
		return diskRestoreDowntime{restoring: true, finishedAt: finished, until: finished.Add(diskRestoreStartBudget)}
	}
	switch diskNotReadyReason(app) {
	case appv1alpha1.DiskReasonRestoreRunning:
		return diskRestoreDowntime{restoring: true}
	case appv1alpha1.DiskReasonRestorePending:
		requested := diskRestoreTime(app, appv1alpha1.DiskRestoreRequestedAtAnnotation)
		if requested.IsZero() {
			return diskRestoreDowntime{restoring: true}
		}
		return diskRestoreDowntime{restoring: true, until: requested.Add(diskRestoreStartBudget)}
	}
	return diskRestoreDowntime{}
}

// explains reports that the restore accounts for Ready=False with reason at at.
func (d diskRestoreDowntime) explains(reason string, at time.Time) bool {
	return d.restoring && !instanceLost(reason) && (d.until.IsZero() || at.Before(d.until))
}

// outageAt dates an outage the restore does not explain. Ready has been False
// since the restore stopped the service, which is too early for it: a service
// that did not come back failed when its time ran out, and an instance lost as
// it started was lost after the restore finished.
func (d diskRestoreDowntime) outageAt(ready *metav1.Condition) time.Time {
	since := d.until
	if instanceLost(ready.Reason) {
		since = d.finishedAt
	}
	return laterOf(since, ready.LastTransitionTime.Time)
}

// instanceLost reports a Ready reason that names what took an instance down,
// which no restore causes: its container cannot run, or its machine is gone.
func instanceLost(reason string) bool {
	return concreteContainerFailure(reason) || reason == appv1alpha1.ReasonNodeLost || reason == appv1alpha1.ReasonNodeUnreachable
}

// diskRestoreFailure reports that the restore app's owner last asked for failed
// and the operator keeps the service stopped for it, and when it failed (zero
// when unrecorded).
func diskRestoreFailure(app *appv1alpha1.App) (bool, time.Time) {
	request := app.DiskRestoreRequest()
	if request == "" || app.Annotations[appv1alpha1.DiskRestoreFailedAnnotation] != request ||
		diskNotReadyReason(app) != appv1alpha1.DiskReasonRestoreFailed {
		return false, time.Time{}
	}
	return true, diskRestoreTime(app, appv1alpha1.DiskRestoreCompletedAtAnnotation)
}

// diskNotReadyReason is why app's disk is not ready, "" when it is.
func diskNotReadyReason(app *appv1alpha1.App) string {
	if disk := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady); disk != nil && disk.Status == metav1.ConditionFalse {
		return disk.Reason
	}
	return ""
}

// diskRestoreTime is the time app's restore annotation records, zero when it
// records none.
func diskRestoreTime(app *appv1alpha1.App, annotation string) time.Time {
	at, err := time.Parse(time.RFC3339, app.Annotations[annotation])
	if err != nil {
		return time.Time{}
	}
	return at
}
