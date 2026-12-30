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
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A WAL archive that hangs instead of failing (w5/175): with the object store
// silently dropping packets, barman-cloud-wal-archive blocked for over 20
// minutes, pg_stat_archiver.failed_count stayed 0 and CNPG kept
// ContinuousArchiving=True, so postgres_wal_archive_failed never fired while
// the recovery window stopped advancing. The stall is visible only from the
// instance itself: segments waiting in archive_status/*.ready while nothing
// has been archived for as long.
const (
	// reasonWALArchiveStalled is the WALArchiving=False reason for a hang CNPG
	// does not report.
	reasonWALArchiveStalled = "WALArchiveStalled"
	// walArchiveStallAfter is how long segments must wait, with no archival at
	// all, before the archive counts as stalled. A healthy archive ships a
	// segment within seconds, and an idle database has no .ready segments.
	walArchiveStallAfter = 15 * time.Minute
	// walArchiveStallProbeInterval re-probes a Ready backup-enabled database:
	// a stall changes nothing CNPG reports, so no watch event would wake us.
	walArchiveStallProbeInterval = 5 * time.Minute
)

// An archive command that a change of primary refuses (w6/516). PostgreSQL
// archives its new timeline's history file as soon as a standby is promoted,
// and CloudNativePG refuses every archive command until that instance is
// written to status.currentPrimary, a few tenths of a second later. It reports
// the refusal as ContinuousArchiving=False, which read as a failed archive to a
// customer whose failover had succeeded. In three failovers on production
// (2026-12-30) the False began within the second of
// status.currentPrimaryTimestamp, just before it, and ended 1 to 2 s later.
const (
	// walArchiveHandoverGrace is how long such a False is withheld. PostgreSQL
	// runs a failed archive command three times a second apart, and then once
	// more within a minute, so one that still fails after this is a failure.
	walArchiveHandoverGrace = 90 * time.Second
	// walArchiveHandoverLag is how long after the promotion a False still
	// counts as begun with it: the refusal is written by a request of its own,
	// which can arrive after the new primary's.
	walArchiveHandoverLag = 10 * time.Second
)

// WALArchiveStall is one instance whose archive has stalled.
type WALArchiveStall struct {
	Pod              string
	ReadySegments    int64
	SinceLastArchive time.Duration
}

// WALArchiveStallReader reports a stalled WAL archive for one Database, or nil
// when archiving is advancing. Production reads CNPG's already-scraped
// instance metrics from Prometheus; tests inject a deterministic reader.
type WALArchiveStallReader func(ctx context.Context, namespace, database string) (*WALArchiveStall, error)

// WALArchiveLastArchivedReader returns when one Database last archived a WAL
// segment, or zero when never archived or unobserved (w37/m1014). Production
// reads CNPG's pg_stat_archiver series from Prometheus; tests inject a
// deterministic reader.
type WALArchiveLastArchivedReader func(ctx context.Context, namespace, database string) (time.Time, error)

func cnpgClusterPromSelector(namespace, database string) string {
	return fmt.Sprintf(`namespace=%s,cnpg_io_cluster=%s`, strconv.Quote(namespace), strconv.Quote(database))
}

// NewPrometheusWALArchiveLastArchivedReader reads the last successful WAL
// archival time for a CNPG cluster from Prometheus: directly from
// cnpg_pg_stat_archiver_last_archived_time (> 0, since CNPG exports -1 when no
// segment has ever been archived), falling back to the scrape timestamp minus
// cnpg_pg_stat_archiver_seconds_since_last_archival (>= 0) when the direct
// metric has not been scraped yet.
func NewPrometheusWALArchiveLastArchivedReader(base string, hc *http.Client) WALArchiveLastArchivedReader {
	if hc == nil {
		hc = boundedhttp.Shared
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, namespace, database string) (time.Time, error) {
		selector := cnpgClusterPromSelector(namespace, database)
		samples, err := promInstantQuery(ctx, hc, base, fmt.Sprintf(
			`max(cnpg_pg_stat_archiver_last_archived_time{%s} > 0)`, selector))
		if err != nil {
			return time.Time{}, fmt.Errorf("query last archived time: %w", err)
		}
		if at, ok := promEpochTime(samples); ok {
			return at, nil
		}
		samples, err = promInstantQuery(ctx, hc, base, fmt.Sprintf(
			`max((timestamp(cnpg_pg_stat_archiver_seconds_since_last_archival{%[1]s}) - cnpg_pg_stat_archiver_seconds_since_last_archival{%[1]s}) and (cnpg_pg_stat_archiver_seconds_since_last_archival{%[1]s} >= 0))`,
			selector))
		if err != nil {
			return time.Time{}, fmt.Errorf("query seconds since last archival: %w", err)
		}
		at, _ := promEpochTime(samples)
		return at, nil
	}
}

func promEpochTime(samples []promInstantSample) (time.Time, bool) {
	if len(samples) == 0 {
		return time.Time{}, false
	}
	v := samples[0].value
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return time.Time{}, false
	}
	return time.Unix(int64(math.Round(v)), 0).UTC(), true
}

// NewPrometheusWALArchiveStallReader returns a reader over CNPG's
// cnpg_collector_pg_wal_archive_status and pg_stat_archiver series, scraped by
// the cnpg-tenant-db job. A segment count that never dropped to zero across
// the window, together with no archival in the same window, is a stall; a
// busy database keeps .ready segments too, but keeps archiving them.
func NewPrometheusWALArchiveStallReader(base string, hc *http.Client) WALArchiveStallReader {
	if hc == nil {
		hc = boundedhttp.Shared
	}
	base = strings.TrimRight(base, "/")
	window := fmt.Sprintf("%dm", int(walArchiveStallAfter/time.Minute))
	threshold := fmt.Sprintf("%d", int(walArchiveStallAfter/time.Second))
	return func(ctx context.Context, namespace, database string) (*WALArchiveStall, error) {
		selector := cnpgClusterPromSelector(namespace, database)
		ready, err := promInstantQuery(ctx, hc, base, fmt.Sprintf(
			`min by (pod) (min_over_time(cnpg_collector_pg_wal_archive_status{%s,value="ready"}[%s])) > 0`, selector, window))
		if err != nil {
			return nil, fmt.Errorf("query waiting segments: %w", err)
		}
		since, err := promInstantQuery(ctx, hc, base, fmt.Sprintf(
			`max by (pod) (cnpg_pg_stat_archiver_seconds_since_last_archival{%s}) > %s`, selector, threshold))
		if err != nil {
			return nil, fmt.Errorf("query last archival: %w", err)
		}
		sinceByPod := make(map[string]float64, len(since))
		for _, sample := range since {
			sinceByPod[sample.labels["pod"]] = sample.value
		}
		var stall *WALArchiveStall
		for _, sample := range ready {
			pod := sample.labels["pod"]
			seconds, ok := sinceByPod[pod]
			if pod == "" || !ok {
				continue
			}
			if stall == nil || pod < stall.Pod {
				stall = &WALArchiveStall{Pod: pod, ReadySegments: int64(sample.value), SinceLastArchive: time.Duration(seconds) * time.Second}
			}
		}
		return stall, nil
	}
}

// walArchiveStallRequeue keeps a backup-enabled database probed while a reader
// is configured; zero otherwise.
func (r *DatabaseReconciler) walArchiveStallRequeue(backupEnabled bool) time.Duration {
	if !backupEnabled || r.WALArchiveStallReader == nil {
		return 0
	}
	return walArchiveStallProbeInterval
}

// walArchiveHandover returns how much longer to withhold the Cluster's
// ContinuousArchiving=False as one that a change of primary caused, or 0 when it
// is to be reported. It goes by when the False began and never by its message,
// which is CloudNativePG's to reword. It keeps no state of its own, so a
// restarted operator reports a lasting failure at the same time.
//
// status.targetPrimaryTimestamp is no help here: CloudNativePG leaves it alone
// when bex names the target primary (patchTargetPrimary).
func walArchiveHandover(cluster *unstructured.Unstructured, now time.Time) time.Duration {
	condition := continuousArchiving(cluster)
	if condition["status"] != string(metav1.ConditionFalse) {
		return 0
	}
	since, _ := condition["lastTransitionTime"].(string)
	began, err := time.Parse(time.RFC3339, since)
	age := now.Sub(began)
	// The instance's clock wrote it. One far ahead must not extend the grace.
	if err != nil || age.Abs() >= walArchiveHandoverGrace {
		return 0
	}
	current, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
	target, _, _ := unstructured.NestedString(cluster.Object, "status", "targetPrimary")
	if current == target {
		at, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimaryTimestamp")
		promoted, err := time.Parse(time.RFC3339, at)
		if err != nil || began.After(promoted.Add(walArchiveHandoverLag)) {
			return 0
		}
	}
	return walArchiveHandoverGrace - age
}

// stampWALArchiving mirrors CNPG's ContinuousArchiving onto WALArchiving, then
// turns a True into False with reasonWALArchiveStalled when the reader sees a
// hang. A probe that cannot read keeps a stall already reported rather than
// flapping it back to True, which would re-arm and re-send
// postgres_wal_archive_failed on the next good read. A continuing stall keeps
// its transition time and message, so it costs no status write per pass.
//
// On entering WALArchiving=False (from CNPG or a stall), status.walArchiveCoverageEnd
// records the last successful WAL archival time; it is kept while the failure
// persists and cleared once archiving recovers or backups turn off (w37/m1014).
//
// A False that a change of primary caused leaves both as they were, and the
// result is then the time after which to look again (walArchiveHandover). A
// database with no verdict yet has none to keep, and reports it at once.
func (r *DatabaseReconciler) stampWALArchiving(ctx context.Context, db *appv1alpha1.Database, cluster *unstructured.Unstructured, backupEnabled bool) time.Duration {
	var previous *metav1.Condition
	if cond := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving); cond != nil {
		previous = cond.DeepCopy()
	}
	if previous != nil && backupEnabled {
		if left := walArchiveHandover(cluster, r.databaseNow()); left > 0 {
			return left
		}
	}
	stampWALArchivingCondition(db, cluster, backupEnabled)
	var stall *WALArchiveStall
	current := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving)
	if r.WALArchiveStallReader != nil && current != nil && current.Status == metav1.ConditionTrue {
		wasStalled := previous != nil && previous.Reason == reasonWALArchiveStalled
		found, err := r.WALArchiveStallReader(ctx, db.Namespace, db.Name)
		if err != nil {
			logf.FromContext(ctx).Info("WAL archive stall probe unavailable", "name", db.Name, "reason", err)
			if wasStalled {
				meta.SetStatusCondition(&db.Status.Conditions, *previous)
			}
		} else if found != nil {
			stall = found
			stalled := metav1.Condition{
				Type: appv1alpha1.ConditionWALArchiving, Status: metav1.ConditionFalse, Reason: reasonWALArchiveStalled,
				Message: fmt.Sprintf("WAL archiving has stalled: segments have waited on %s for over %s with nothing archived",
					stall.Pod, walArchiveStallAfter),
				ObservedGeneration: db.Generation,
			}
			if wasStalled {
				stalled.LastTransitionTime = previous.LastTransitionTime
			}
			meta.SetStatusCondition(&db.Status.Conditions, stalled)
		}
	}
	r.stampWALArchiveCoverageEnd(ctx, db, previous, stall)
	return 0
}

func (r *DatabaseReconciler) stampWALArchiveCoverageEnd(ctx context.Context, db *appv1alpha1.Database, previous *metav1.Condition, stall *WALArchiveStall) {
	current := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving)
	if current == nil || current.Status != metav1.ConditionFalse {
		db.Status.WALArchiveCoverageEnd = ""
		return
	}
	if previous != nil && previous.Status == metav1.ConditionFalse {
		return
	}
	var at time.Time
	if r.WALArchiveLastArchivedReader != nil {
		read, err := r.WALArchiveLastArchivedReader(ctx, db.Namespace, db.Name)
		if err != nil {
			logf.FromContext(ctx).Info("WAL archive coverage-end lookup unavailable", "name", db.Name, "reason", err)
		} else {
			at = read
		}
	}
	if at.IsZero() && stall != nil && stall.SinceLastArchive > 0 {
		at = r.databaseNow().UTC().Add(-stall.SinceLastArchive).Truncate(time.Second)
	}
	if at.IsZero() {
		db.Status.WALArchiveCoverageEnd = ""
		return
	}
	db.Status.WALArchiveCoverageEnd = at.UTC().Truncate(time.Second).Format(time.RFC3339)
}
