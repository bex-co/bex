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
	"maps"
	"slices"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A full database is suspended (w6/m730). Render: "If your database exceeds
// its storage limit, it becomes unhealthy. Render automatically suspends the
// database to prevent data loss or other unexpected behavior." Its owner
// resumes it and adds storage, and "If you wait too long after resuming,
// Render will suspend your database again." Render publishes none of the
// numbers below; ADR009 § A full database is suspended records them as
// recommendations.
const (
	// storageFullFreeBytes is the space left below which a volume is full:
	// two of PostgreSQL's 16 MiB WAL segments. PostgreSQL stops when it
	// cannot write its next segment, so a volume with less takes no more
	// writes.
	storageFullFreeBytes = 32 << 20
	// storageFullFilledShare is how much of the database's size its
	// filesystem must reach before it can be full. A filesystem still
	// smaller is waiting for a storage increase to reach it. ext4's own
	// metadata takes about 5% of a 1 GiB bounded filesystem.
	storageFullFilledShare = 0.9
	// storageFullConfirm is how long a database stays full before it is
	// suspended, so space a checkpoint or a failed statement gives back (WAL
	// written ahead of a checkpoint, a sort's temporary files) suspends
	// nothing.
	storageFullConfirm = 5 * time.Minute
	// storageFullResumeGrace is how long a resumed database may stay full
	// before it is suspended again: Render's "if you wait too long after
	// resuming".
	storageFullResumeGrace = appv1alpha1.StorageFullResumeGrace
	// storageFullWatchShare is the share of its filesystem a database without
	// autoscaling fills before it is sampled every minute rather than every
	// storageFullIdleInterval.
	storageFullWatchShare   = 0.8
	storageFullIdleInterval = 5 * time.Minute
)

// cnpgPhaseNotEnoughDiskSpace is the Cluster phase CloudNativePG 1.30.1
// registers while an instance's PostgreSQL container is down after its
// instance manager refused to start it for lack of WAL space, exit code 4
// (ensureNoFailoverOnFullDisk, internal/controller/cluster_controller.go;
// isWALSpaceAvailableOnPod, cluster_status.go). It registers it again every
// 10 seconds until the instance starts.
const cnpgPhaseNotEnoughDiskSpace = "Not enough disk space"

// full reports a volume PostgreSQL can no longer write to: less than
// storageFullFreeBytes available on a filesystem that has reached the size
// of a database of sizeGB. It reads the kubelet's available bytes, not
// capacity less used, so blocks ext4 reserves for root count as gone.
func (u DatabaseDiskUsage) full(sizeGB int32) bool {
	return u.HasAvailable && u.AvailableBytes < storageFullFreeBytes &&
		float64(u.CapacityBytes) >= storageFullFilledShare*float64(int64(sizeGB)<<30)
}

// waitingForGrowth reports a volume that stays full while its requested size
// has not reached it yet: less than storageFullFreeBytes available on a
// filesystem smaller than a database of sizeGB. The increase is still
// landing, so the sample is neither room nor a full one at the new size.
func (u DatabaseDiskUsage) waitingForGrowth(sizeGB int32) bool {
	return u.HasAvailable && u.AvailableBytes < storageFullFreeBytes &&
		float64(u.CapacityBytes) < storageFullFilledShare*float64(int64(sizeGB)<<30)
}

// syncStorageFullRecord brings a running database's record up to date before
// it is sampled. A database the operator suspended that runs again was
// resumed, whichever path resumed it, and one whose size grew past the size
// it was full at has had storage added: either way a grace window starts now.
// An increase ends the record once the grown filesystem gives the database
// room (applyStorageFull), however long the node takes to grow it within the
// window; one that adds no room, on a whole-volume claim larger than the new
// size, leaves the database full.
func (r *DatabaseReconciler) syncStorageFullRecord(ctx context.Context, db *appv1alpha1.Database, sizeGB int32) error {
	fullGB, err := strconv.ParseInt(db.Annotations[appv1alpha1.AnnotationStorageFullGB], 10, 32)
	increased := err == nil && int64(sizeGB) > fullGB
	if !increased && db.Annotations[appv1alpha1.AnnotationStorageFullSuspended] == "" {
		return nil
	}
	now := r.databaseNow().Format(time.RFC3339)
	return r.patchStorageFull(ctx, db, func(d *appv1alpha1.Database) {
		delete(d.Annotations, appv1alpha1.AnnotationStorageFullSuspended)
		d.Annotations[appv1alpha1.AnnotationStorageFullResumed] = now
		d.Annotations[appv1alpha1.AnnotationStorageFullGB] = strconv.FormatInt(max(int64(sizeGB), fullGB), 10)
	})
}

// applyStorageFull suspends a database whose volume has stayed full for
// storageFullConfirm, unless its owner resumed it less than
// storageFullResumeGrace ago. The suspension goes through spec.suspended, so
// CloudNativePG hibernates the cluster with its data kept, and the marker
// tells bex-api why. A database that has never served, or is mid-upgrade, is
// left to its own failure: neither is a database that filled up.
func (r *DatabaseReconciler) applyStorageFull(ctx context.Context, db *appv1alpha1.Database, sizeGB int32, usage DatabaseDiskUsage) error {
	if !usage.full(sizeGB) {
		if !hasStorageFullRecord(db) {
			return nil
		}
		if !usage.waitingForGrowth(sizeGB) {
			// Room again, from added storage or deleted data: the record
			// ends, and a resume's grace window with it.
			return r.patchStorageFull(ctx, db, clearStorageFull)
		}
		// The requested size has not reached the volume yet: the increase
		// is still landing, so the sample ends nothing. The wait below
		// still bounds it, so a growth that never lands suspends again
		// once the window ends instead of escaping the record.
	}
	return r.confirmStorageFull(ctx, db, sizeGB,
		fmt.Sprintf("PVC %s had %d bytes free of %d GB", usage.PVC, usage.AvailableBytes, sizeGB))
}

// applyStorageFullDown counts a database as full when no sample can be read
// and CloudNativePG reports that its PostgreSQL cannot start for lack of WAL
// space (w6/205, w6/234). The kubelet can stop reporting the volume of a pod
// whose PostgreSQL crashed full, both mid-confirmation and after a write burst
// between two samples before any record exists. Autoscaling still runs first
// when the database can grow; otherwise the phase starts or continues the
// full-storage record through the same confirmation and grace window. A
// missing sample with any other Cluster phase changes nothing.
func (r *DatabaseReconciler) applyStorageFullDown(ctx context.Context, db *appv1alpha1.Database, plan tiers.PostgresTier, autoscale bool, sizeGB int32) error {
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(ctx, client.ObjectKeyFromObject(db), cluster); client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("read cluster for full storage: %w", err)
	}
	if phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase"); phase != cnpgPhaseNotEnoughDiskSpace {
		return nil
	}
	if autoscale {
		if mayGrow, err := r.growDisk(ctx, db, plan, sizeGB, nil); err != nil || mayGrow {
			return err
		}
	}
	return r.confirmStorageFull(ctx, db, sizeGB,
		fmt.Sprintf("PostgreSQL could not start without WAL space on %d GB", sizeGB))
}

// confirmStorageFull counts one more full reading of a database: the first
// starts its run, and one storageFullConfirm after the run started suspends
// it, outside a resume's grace window. detail says what was full, for the
// suspension's Event.
func (r *DatabaseReconciler) confirmStorageFull(ctx context.Context, db *appv1alpha1.Database, sizeGB int32, detail string) error {
	now := r.databaseNow()
	since, err := time.Parse(time.RFC3339, db.Annotations[appv1alpha1.AnnotationStorageFullSince])
	if err != nil {
		return r.patchStorageFull(ctx, db, func(d *appv1alpha1.Database) {
			d.Annotations[appv1alpha1.AnnotationStorageFullSince] = now.Format(time.RFC3339)
			// The size the run started at: a storage increase past it
			// starts a new window (syncStorageFullRecord), even one made
			// before the run confirms.
			d.Annotations[appv1alpha1.AnnotationStorageFullGB] = strconv.FormatInt(int64(sizeGB), 10)
		})
	}
	if now.Sub(since) < storageFullConfirm || !db.Status.Provisioned || db.Status.Phase == appv1alpha1.DBPhaseUpgrading {
		return nil
	}
	if resumed, err := time.Parse(time.RFC3339, db.Annotations[appv1alpha1.AnnotationStorageFullResumed]); err == nil && now.Sub(resumed) < storageFullResumeGrace {
		return nil
	}
	if lastIncrease := db.LastStorageIncrease(); !lastIncrease.IsZero() && now.Sub(lastIncrease) < storageFullResumeGrace {
		return nil
	}
	if err := r.patchStorageFull(ctx, db, func(d *appv1alpha1.Database) {
		clearStorageFull(d)
		d.Spec.Suspended = true
		d.Annotations[appv1alpha1.AnnotationStorageFullSuspended] = now.Format(time.RFC3339)
		d.Annotations[appv1alpha1.AnnotationStorageFullGB] = strconv.FormatInt(int64(sizeGB), 10)
	}); err != nil {
		return err
	}
	if r.Recorder != nil {
		r.Recorder.Eventf(db, "Warning", "StorageFullSuspended",
			"suspended Postgres: %s for %s; resume it and increase its storage within %s, or it is suspended again",
			detail, now.Sub(since).Round(time.Second), storageFullResumeGrace)
	}
	logf.FromContext(ctx).Info("database suspended: storage full", "name", db.Name, "detail", detail,
		"sizeGB", sizeGB, "fullSince", since)
	return nil
}

// storageFullAnnotations are a database's full-storage record.
var storageFullAnnotations = []string{
	appv1alpha1.AnnotationStorageFullSuspended,
	appv1alpha1.AnnotationStorageFullResumed,
	appv1alpha1.AnnotationStorageFullGB,
	appv1alpha1.AnnotationStorageFullSince,
}

func hasStorageFullRecord(db *appv1alpha1.Database) bool {
	return slices.ContainsFunc(storageFullAnnotations, func(k string) bool {
		_, ok := db.Annotations[k]
		return ok
	})
}

// clearStorageFull ends a database's full-storage record.
func clearStorageFull(d *appv1alpha1.Database) {
	for _, k := range storageFullAnnotations {
		delete(d.Annotations, k)
	}
}

// patchStorageFull applies edit to the database and patches it only when its
// annotations or suspension changed, so a database with nothing to record is
// never written. edit always finds an annotation map.
func (r *DatabaseReconciler) patchStorageFull(ctx context.Context, db *appv1alpha1.Database, edit func(*appv1alpha1.Database)) error {
	before := db.DeepCopy()
	if db.Annotations == nil {
		db.Annotations = map[string]string{}
	}
	edit(db)
	if maps.Equal(before.Annotations, db.Annotations) && before.Spec.Suspended == db.Spec.Suspended {
		return nil
	}
	if err := r.Patch(ctx, db, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("record full storage: %w", err)
	}
	return nil
}
