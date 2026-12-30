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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/175: a WAL archive that hangs keeps CNPG's ContinuousArchiving=True, so
// the operator reports the stall itself and postgres_wal_archive_failed fires.

func TestPrometheusWALArchiveStallReaderNeedsWaitingSegmentsAndNoArchival(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		query := req.URL.Query().Get("query")
		if !strings.Contains(query, `namespace="tenant",cnpg_io_cluster="dpg-one"`) {
			t.Errorf("query selector = %q", query)
		}
		// dpg-one-1 has waited the whole window and archived nothing; dpg-one-2
		// is a standby with no waiting segments; dpg-one-3 waits but archives.
		values := `[{"metric":{"pod":"dpg-one-1"},"value":[1,"3"]},{"metric":{"pod":"dpg-one-3"},"value":[1,"7"]}]`
		switch {
		case strings.Contains(query, "seconds_since_last_archival"):
			if !strings.Contains(query, "> 900") {
				t.Errorf("archival threshold = %q", query)
			}
			values = `[{"metric":{"pod":"dpg-one-1"},"value":[1,"1380"]},{"metric":{"pod":"dpg-one-2"},"value":[1,"7200"]}]`
		case !strings.Contains(query, `min_over_time(cnpg_collector_pg_wal_archive_status{`) ||
			!strings.Contains(query, `value="ready"}[15m]`):
			t.Errorf("waiting-segment query = %q", query)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":%s}}`, values)
	}))
	defer ts.Close()

	stall, err := NewPrometheusWALArchiveStallReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one")
	if err != nil {
		t.Fatal(err)
	}
	if stall == nil || stall.Pod != "dpg-one-1" || stall.ReadySegments != 3 || stall.SinceLastArchive != 23*time.Minute {
		t.Fatalf("stall = %+v", stall)
	}
}

func TestPrometheusWALArchiveStallReaderIdleDatabaseIsNotStalled(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// An idle database: hours since the last archival, nothing waiting.
		values := `[]`
		if strings.Contains(req.URL.Query().Get("query"), "seconds_since_last_archival") {
			values = `[{"metric":{"pod":"dpg-one-1"},"value":[1,"7200"]}]`
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":%s}}`, values)
	}))
	defer ts.Close()

	stall, err := NewPrometheusWALArchiveStallReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one")
	if err != nil || stall != nil {
		t.Fatalf("idle database = %+v, %v", stall, err)
	}
}

func TestWALArchiveStallOverridesCNPGTrue(t *testing.T) {
	stalled := func(context.Context, string, string) (*WALArchiveStall, error) {
		return &WALArchiveStall{Pod: "dpg-x-1", ReadySegments: 2, SinceLastArchive: 23 * time.Minute}, nil
	}
	healthy := func(context.Context, string, string) (*WALArchiveStall, error) { return nil, nil }
	unreadable := func(context.Context, string, string) (*WALArchiveStall, error) {
		return nil, errors.New("prometheus: status 503")
	}
	pass := func(db *appv1alpha1.Database, reader WALArchiveStallReader, cnpgStatus string) *metav1.Condition {
		t.Helper()
		(&DatabaseReconciler{WALArchiveStallReader: reader}).stampWALArchiving(context.Background(), db,
			clusterWithArchiving(cnpgStatus, "ContinuousArchiving"+cnpgStatus, ""), true)
		return meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving)
	}

	db := &appv1alpha1.Database{}
	if c := pass(db, stalled, "True"); c == nil || c.Status != metav1.ConditionFalse || c.Reason != reasonWALArchiveStalled ||
		!strings.Contains(c.Message, "waited on dpg-x-1 for over 15m0s") {
		t.Fatalf("stalled archive = %+v", c)
	}
	// A continuing stall keeps its transition time, so it is not rewritten
	// on every pass.
	began := metav1.NewTime(time.Now().Add(-time.Hour))
	meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving).LastTransitionTime = began
	if c := pass(db, stalled, "True"); c == nil || !c.LastTransitionTime.Equal(&began) {
		t.Fatalf("continuing stall = %+v", c)
	}
	// A probe that cannot read keeps the stall rather than flapping to True,
	// which would re-arm and re-send the event on the next good read.
	if c := pass(db, unreadable, "True"); c == nil || c.Reason != reasonWALArchiveStalled {
		t.Fatalf("unreadable probe = %+v", c)
	}
	if c := pass(db, healthy, "True"); c == nil || c.Status != metav1.ConditionTrue {
		t.Fatalf("recovered archive = %+v", c)
	}
	// An unreadable probe never invents a stall.
	if c := pass(db, unreadable, "True"); c == nil || c.Status != metav1.ConditionTrue {
		t.Fatalf("unreadable probe on a healthy archive = %+v", c)
	}
	// CNPG's own failure verdict stands; the probe does not replace it.
	if c := pass(db, stalled, "False"); c == nil || c.Reason != "ContinuousArchivingFalse" {
		t.Fatalf("CNPG failure = %+v", c)
	}
}

func TestWALArchiveStallProbeRequeuesOnlyBackupEnabledDatabases(t *testing.T) {
	r := &DatabaseReconciler{}
	if got := r.walArchiveStallRequeue(true); got != 0 {
		t.Fatalf("no reader requeue = %s", got)
	}
	r.WALArchiveStallReader = func(context.Context, string, string) (*WALArchiveStall, error) { return nil, nil }
	if got := r.walArchiveStallRequeue(false); got != 0 {
		t.Fatalf("backups off requeue = %s", got)
	}
	if got := r.walArchiveStallRequeue(true); got != walArchiveStallProbeInterval {
		t.Fatalf("backup-enabled requeue = %s", got)
	}
}

func TestDatastoreMetricsReportAStalledArchiveAsNotArchiving(t *testing.T) {
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetNamespace("tea-ws")
	cluster.SetName("dpg-hung")
	_ = unstructured.SetNestedSlice(cluster.Object, []any{
		map[string]any{"type": "ContinuousArchiving", "status": "True"},
	}, "status", "conditions")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-hung", Namespace: "tea-ws"},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, BackupsEnabled: true,
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionWALArchiving, Status: metav1.ConditionFalse, Reason: reasonWALArchiveStalled,
			}},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(newTestScheme(t)).WithObjects(db).WithRuntimeObjects(cluster).Build()

	got := renderMetric(t, NewDatastoreCollector(cl), "bex_datastore_wal_archiving")
	if want := `bex_datastore_wal_archiving{name="dpg-hung",namespace="tea-ws"} 0`; !strings.Contains(got, want) {
		t.Fatalf("missing %q in:\n%s", want, got)
	}
}

func TestPrometheusWALArchiveLastArchivedReader(t *testing.T) {
	t.Run("reads cnpg_pg_stat_archiver_last_archived_time directly", func(t *testing.T) {
		want := time.Date(2026, 12, 13, 9, 45, 0, 0, time.UTC)
		var queries []string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			q := req.URL.Query().Get("query")
			queries = append(queries, q)
			if !strings.Contains(q, `namespace="tenant",cnpg_io_cluster="dpg-one"`) {
				t.Errorf("selector = %q", q)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,"%d"]}]}}`, want.Unix())
		}))
		defer ts.Close()

		got, err := NewPrometheusWALArchiveLastArchivedReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one")
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(want) {
			t.Fatalf("got %s, want %s", got, want)
		}
		if len(queries) != 1 || !strings.Contains(queries[0], "cnpg_pg_stat_archiver_last_archived_time") {
			t.Fatalf("queries = %v, want single direct query", queries)
		}
	})

	t.Run("falls back to seconds_since_last_archival when direct series is empty", func(t *testing.T) {
		want := time.Date(2026, 12, 13, 9, 30, 0, 0, time.UTC)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			q := req.URL.Query().Get("query")
			result := `[]`
			if strings.Contains(q, "cnpg_pg_stat_archiver_seconds_since_last_archival") {
				result = fmt.Sprintf(`[{"metric":{},"value":[1,"%d"]}]`, want.Unix())
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":%s}}`, result)
		}))
		defer ts.Close()

		got, err := NewPrometheusWALArchiveLastArchivedReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one")
		if err != nil {
			t.Fatal(err)
		}
		if !got.Equal(want) {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("empty series returns zero time without error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[]}}`))
		}))
		defer ts.Close()

		got, err := NewPrometheusWALArchiveLastArchivedReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one")
		if err != nil || !got.IsZero() {
			t.Fatalf("got %v, %v; want zero, nil", got, err)
		}
	})

	t.Run("unreadable prometheus returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer ts.Close()

		if _, err := NewPrometheusWALArchiveLastArchivedReader(ts.URL, ts.Client())(context.Background(), "tenant", "dpg-one"); err == nil {
			t.Fatal("expected error on 503")
		}
	})
}

func TestWALArchiveCoverageEndStatus(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	archivedAt := now.Add(-25 * time.Minute)
	laterArchivedAt := now.Add(-5 * time.Minute)

	t.Run("CNPG failure stamps, retains, and clears on recovery", func(t *testing.T) {
		calls := 0
		r := &DatabaseReconciler{
			Now: func() time.Time { return now },
			WALArchiveLastArchivedReader: func(context.Context, string, string) (time.Time, error) {
				calls++
				if calls == 1 {
					return archivedAt, nil
				}
				return laterArchivedAt, nil
			},
		}
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-cov", Namespace: "tenant"}}
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		if db.Status.WALArchiveCoverageEnd != "" {
			t.Fatalf("healthy coverageEnd = %q, want empty", db.Status.WALArchiveCoverageEnd)
		}

		// Transition into CNPG False records the last archival time.
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("False", "ContinuousArchivingFalse", "s3 denied"), true)
		if db.Status.WALArchiveCoverageEnd != archivedAt.Format(time.RFC3339) {
			t.Fatalf("failing coverageEnd = %q, want %q", db.Status.WALArchiveCoverageEnd, archivedAt.Format(time.RFC3339))
		}
		// Continuing failure keeps the original stamp and does not re-query.
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("False", "ContinuousArchivingFalse", "s3 denied"), true)
		if calls != 1 || db.Status.WALArchiveCoverageEnd != archivedAt.Format(time.RFC3339) {
			t.Fatalf("continuing failure calls=%d coverageEnd=%q", calls, db.Status.WALArchiveCoverageEnd)
		}
		// Recovery clears it.
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		if db.Status.WALArchiveCoverageEnd != "" {
			t.Fatalf("recovered coverageEnd = %q, want empty", db.Status.WALArchiveCoverageEnd)
		}
		// Next episode re-reads the new coverage end.
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("False", "ContinuousArchivingFalse", "timeout"), true)
		if calls != 2 || db.Status.WALArchiveCoverageEnd != laterArchivedAt.Format(time.RFC3339) {
			t.Fatalf("second failure calls=%d coverageEnd=%q, want %q", calls, db.Status.WALArchiveCoverageEnd, laterArchivedAt.Format(time.RFC3339))
		}
	})

	t.Run("CNPG failure with unreadable series leaves coverage end empty", func(t *testing.T) {
		r := &DatabaseReconciler{
			WALArchiveLastArchivedReader: func(context.Context, string, string) (time.Time, error) {
				return time.Time{}, errors.New("prometheus: status 503")
			},
		}
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-cov", Namespace: "tenant"}}
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("False", "ContinuousArchivingFalse", "s3 denied"), true)
		if db.Status.WALArchiveCoverageEnd != "" {
			t.Fatalf("unreadable coverageEnd = %q, want empty", db.Status.WALArchiveCoverageEnd)
		}
	})

	t.Run("stall stamps coverage end and falls back to stall duration when reader is absent", func(t *testing.T) {
		stalled := func(context.Context, string, string) (*WALArchiveStall, error) {
			return &WALArchiveStall{Pod: "dpg-cov-1", ReadySegments: 2, SinceLastArchive: 23 * time.Minute}, nil
		}
		unreadable := func(context.Context, string, string) (*WALArchiveStall, error) {
			return nil, errors.New("prometheus: status 503")
		}
		healthy := func(context.Context, string, string) (*WALArchiveStall, error) { return nil, nil }

		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-cov", Namespace: "tenant"}}
		r := &DatabaseReconciler{
			Now:                   func() time.Time { return now },
			WALArchiveStallReader: stalled,
		}
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		want := now.Add(-23 * time.Minute).Format(time.RFC3339)
		if db.Status.WALArchiveCoverageEnd != want {
			t.Fatalf("stall fallback coverageEnd = %q, want %q", db.Status.WALArchiveCoverageEnd, want)
		}
		// Unreadable stall probe keeps both the stall condition and its coverage end.
		r.WALArchiveStallReader = unreadable
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		if db.Status.WALArchiveCoverageEnd != want {
			t.Fatalf("unreadable stall probe cleared coverageEnd = %q, want %q", db.Status.WALArchiveCoverageEnd, want)
		}
		// Recovery clears it.
		r.WALArchiveStallReader = healthy
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		if db.Status.WALArchiveCoverageEnd != "" {
			t.Fatalf("recovered stall coverageEnd = %q, want empty", db.Status.WALArchiveCoverageEnd)
		}
		// When WALArchiveLastArchivedReader is wired, its exact timestamp wins.
		r.WALArchiveStallReader = stalled
		r.WALArchiveLastArchivedReader = func(context.Context, string, string) (time.Time, error) {
			return archivedAt, nil
		}
		r.stampWALArchiving(context.Background(), db, clusterWithArchiving("True", "ContinuousArchivingTrue", ""), true)
		if db.Status.WALArchiveCoverageEnd != archivedAt.Format(time.RFC3339) {
			t.Fatalf("stall reader coverageEnd = %q, want %q", db.Status.WALArchiveCoverageEnd, archivedAt.Format(time.RFC3339))
		}
	})
}

// w6/516: CloudNativePG refuses to archive from a primary it has not recorded
// yet, so every failover puts ContinuousArchiving at False for a second or two.

// failoverPromotedAt is one failover of the disposable database that production
// ran on 2026-12-30, and the clusters below are that Cluster's own status.
var failoverPromotedAt = time.Date(2026, 12, 30, 15, 44, 41, 848_822_000, time.UTC)

const (
	failoverRefusedMessage = "switchover in progress, refusing archiving"
	// A manual failover leaves CloudNativePG's targetPrimaryTimestamp where the
	// Cluster's creation put it.
	failoverTargetTimestamp = "2026-12-30T15:41:28.957457Z"
)

// failoverCluster is the Cluster of dpg-ha with its archiving verdict since
// the given time: before the promotion of dpg-ha-2 is recorded, or after it.
func failoverCluster(promoted bool, status, message string, since time.Time) *unstructured.Unstructured {
	cluster := clusterWithArchiving(status, map[string]string{
		"True": "ContinuousArchivingSuccess", "False": "ContinuousArchivingFailing",
	}[status], message)
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetNamespace("tenant")
	cluster.SetName("dpg-ha")
	fields := cluster.Object["status"].(map[string]any)
	for _, condition := range fields["conditions"].([]any) {
		condition.(map[string]any)["lastTransitionTime"] = since.UTC().Format(time.RFC3339)
	}
	fields["readyInstances"], fields["targetPrimary"], fields["targetPrimaryTimestamp"] = int64(2), "dpg-ha-2", failoverTargetTimestamp
	fields["currentPrimary"], fields["currentPrimaryTimestamp"] = "dpg-ha-1", "2026-12-30T15:42:47.118121Z"
	if promoted {
		fields["currentPrimary"], fields["currentPrimaryTimestamp"] = "dpg-ha-2", failoverPromotedAt.Format(time.RFC3339Nano)
	}
	return cluster
}

// failoverDatabase is dpg-ha, whose archive has worked since its creation.
func failoverDatabase() *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-ha", Namespace: "tenant"},
		Status: appv1alpha1.DatabaseStatus{Conditions: []metav1.Condition{{
			Type: appv1alpha1.ConditionWALArchiving, Status: metav1.ConditionTrue, Reason: "ContinuousArchivingSuccess",
			LastTransitionTime: metav1.NewTime(time.Date(2026, 12, 30, 15, 42, 49, 0, time.UTC)),
		}}},
	}
}

// stampAt is one pass of an operator that remembers no earlier one, as after a
// restart.
func stampAt(db *appv1alpha1.Database, at time.Time, cluster *unstructured.Unstructured) (left time.Duration, archiving *metav1.Condition) {
	r := &DatabaseReconciler{
		Now: func() time.Time { return at },
		WALArchiveLastArchivedReader: func(context.Context, string, string) (time.Time, error) {
			return failoverPromotedAt.Add(-time.Minute), nil
		},
	}
	left = r.stampWALArchiving(context.Background(), db, cluster, true)
	return left, meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving)
}

func TestAFailoverThatSucceedsReportsNoArchiveFailure(t *testing.T) {
	refused, archived := failoverPromotedAt.Truncate(time.Second), failoverPromotedAt.Add(1200*time.Millisecond)
	db := failoverDatabase()
	before := *meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving)

	for _, pass := range []struct {
		name    string
		at      time.Time
		cluster *unstructured.Unstructured
	}{
		{"refused, before the new primary is recorded", failoverPromotedAt.Add(-100 * time.Millisecond), failoverCluster(false, "False", failoverRefusedMessage, refused)},
		{"refused, once it is", failoverPromotedAt.Add(100 * time.Millisecond), failoverCluster(true, "False", failoverRefusedMessage, refused)},
		// The refusal and the promotion are two requests, so it can land second.
		{"refused, written after it", failoverPromotedAt.Add(time.Second), failoverCluster(true, "False", failoverRefusedMessage, failoverPromotedAt.Add(time.Second))},
		// CloudNativePG may word it otherwise after an upgrade.
		{"refused in other words", failoverPromotedAt.Add(time.Second), failoverCluster(true, "False", "not the primary yet", refused)},
	} {
		left, archiving := stampAt(db, pass.at, pass.cluster)
		if left <= 0 || left > walArchiveHandoverGrace || archiving == nil || *archiving != before || db.Status.WALArchiveCoverageEnd != "" {
			t.Fatalf("%s: look again in %s, WALArchiving = %+v, coverage end %q; want the condition as before the failover",
				pass.name, left, archiving, db.Status.WALArchiveCoverageEnd)
		}
	}
	if left, archiving := stampAt(db, archived, failoverCluster(true, "True", "Continuous archiving is working", archived)); left != 0 || archiving.Status != metav1.ConditionTrue {
		t.Fatalf("archived again: look again in %s, WALArchiving = %+v", left, archiving)
	}
}

// A failure that starts with the failover is the first refusal's False with
// another message: CloudNativePG moves the transition time only when the status
// changes.
func TestAnArchiveFailureThatOutlastsAFailoverIsReported(t *testing.T) {
	const denied = "unexpected failure invoking barman-cloud-wal-archive: exit status 4"
	refused := failoverPromotedAt.Truncate(time.Second)
	failing := failoverCluster(true, "False", denied, refused)
	reported := func(t *testing.T, db *appv1alpha1.Database, at time.Time) {
		t.Helper()
		left, archiving := stampAt(db, at, failing)
		if left != 0 || archiving == nil || archiving.Status != metav1.ConditionFalse || archiving.Message != denied {
			t.Fatalf("%s after the first refusal: look again in %s, WALArchiving = %+v, want the failure", at.Sub(refused), left, archiving)
		}
		if want := failoverPromotedAt.Add(-time.Minute).Format(time.RFC3339); db.Status.WALArchiveCoverageEnd != want {
			t.Fatalf("coverage end = %q, want %q", db.Status.WALArchiveCoverageEnd, want)
		}
	}

	db := failoverDatabase()
	for _, after := range []time.Duration{time.Second, 30 * time.Second, walArchiveHandoverGrace - time.Second} {
		left, archiving := stampAt(db, refused.Add(after), failing)
		if left != walArchiveHandoverGrace-after || archiving.Status != metav1.ConditionTrue {
			t.Fatalf("%s after the first refusal: look again in %s, WALArchiving = %+v, want %s and True",
				after, left, archiving, walArchiveHandoverGrace-after)
		}
	}
	reported(t, db, refused.Add(walArchiveHandoverGrace))

	t.Run("no operator ran during the grace", func(t *testing.T) {
		reported(t, failoverDatabase(), refused.Add(time.Hour))
	})
	t.Run("the failover never completes", func(t *testing.T) {
		stuck := failoverCluster(false, "False", failoverRefusedMessage, refused)
		if _, archiving := stampAt(failoverDatabase(), refused.Add(walArchiveHandoverGrace), stuck); archiving.Status != metav1.ConditionFalse {
			t.Fatalf("WALArchiving = %+v, want the failure", archiving)
		}
	})
}

func TestAnArchiveFailureNoFailoverCausedIsReportedAtOnce(t *testing.T) {
	const denied = "s3 denied"
	later := failoverPromotedAt.Add(walArchiveHandoverLag + time.Second)
	unrecorded := failoverCluster(true, "False", denied, failoverPromotedAt)
	unstructured.RemoveNestedField(unrecorded.Object, "status", "currentPrimaryTimestamp")
	undated := failoverCluster(true, "False", denied, failoverPromotedAt)
	for _, condition := range undated.Object["status"].(map[string]any)["conditions"].([]any) {
		delete(condition.(map[string]any), "lastTransitionTime")
	}
	fresh := failoverDatabase()
	fresh.Status.Conditions = nil

	for _, tc := range []struct {
		name    string
		db      *appv1alpha1.Database
		at      time.Time
		cluster *unstructured.Unstructured
	}{
		{"began after the failover was over", failoverDatabase(), later, failoverCluster(true, "False", denied, later)},
		{"no promotion time", failoverDatabase(), failoverPromotedAt, unrecorded},
		{"no transition time", failoverDatabase(), failoverPromotedAt, undated},
		{"an instance clock an hour ahead", failoverDatabase(), failoverPromotedAt.Add(-time.Hour), failoverCluster(true, "False", denied, failoverPromotedAt)},
		// A new database's first archive command comes seconds after its first
		// primary, which is no failover (w7/040: an archive that is not empty).
		{"a new database", fresh, failoverPromotedAt.Add(time.Second), failoverCluster(true, "False", denied, failoverPromotedAt)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, archiving := stampAt(tc.db, tc.at, tc.cluster)
			if left != 0 || archiving == nil || archiving.Status != metav1.ConditionFalse || archiving.Message != denied {
				t.Fatalf("look again in %s, WALArchiving = %+v, want the failure", left, archiving)
			}
		})
	}

	// A failure reported just before the failover stays reported, as it was.
	db, since := failoverDatabase(), failoverPromotedAt.Add(-30*time.Second)
	serving := failoverCluster(false, "False", denied, since)
	if err := unstructured.SetNestedField(serving.Object, "dpg-ha-1", "status", "targetPrimary"); err != nil {
		t.Fatal(err)
	}
	stampAt(db, since, serving)
	before, end := *meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionWALArchiving), db.Status.WALArchiveCoverageEnd
	if before.Status != metav1.ConditionFalse || end == "" {
		t.Fatalf("before the failover: WALArchiving = %+v, coverage end %q, want the failure", before, end)
	}
	_, archiving := stampAt(db, failoverPromotedAt, failoverCluster(true, "False", failoverRefusedMessage, since))
	if *archiving != before || db.Status.WALArchiveCoverageEnd != end {
		t.Fatalf("WALArchiving = %+v, coverage end %q; want %+v, %q", archiving, db.Status.WALArchiveCoverageEnd, before, end)
	}
}

// Nothing on a Cluster changes when the grace ends, so the pass that withholds
// a failure has to ask for the one that reports it.
func TestAWithheldArchiveFailureWakesTheReconciler(t *testing.T) {
	refused := failoverPromotedAt.Truncate(time.Second)
	cluster := failoverCluster(true, "False", "s3 denied", refused)
	scheme := newTestScheme(t)
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	db := failoverDatabase()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(db).WithObjects(db).WithRuntimeObjects(cluster).Build()
	now := refused.Add(20 * time.Second)
	r := &DatabaseReconciler{Client: cl, Now: func() time.Time { return now }}
	pass := func() (time.Duration, metav1.ConditionStatus) {
		t.Helper()
		var live appv1alpha1.Database
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(db), &live); err != nil {
			t.Fatal(err)
		}
		result, err := r.reconcileDatabaseReadiness(context.Background(), &live, cluster.DeepCopy(), 2, true, false,
			databaseBackupIntent{enabled: true}, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(db), &live); err != nil {
			t.Fatal(err)
		}
		return result.RequeueAfter, meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionWALArchiving).Status
	}

	after, archiving := pass()
	if after != walArchiveHandoverGrace-20*time.Second || archiving != metav1.ConditionTrue {
		t.Fatalf("withheld: requeue after %s, WALArchiving %s; want %s and True", after, archiving, walArchiveHandoverGrace-20*time.Second)
	}
	now = now.Add(after)
	if after, archiving = pass(); after != 5*time.Minute || archiving != metav1.ConditionFalse {
		t.Fatalf("due: requeue after %s, WALArchiving %s; want 5m0s and False", after, archiving)
	}
}
