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
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// archiveStore is the backup bucket a DatabaseReconciler lists in tests. It
// answers a listing under a prefix and refuses everything else, a HeadBucket
// and a listing of the whole bucket among them, as a workspace's key is.
type archiveStore struct {
	mu sync.Mutex
	// keys are the objects the bucket holds.
	keys []string
	// refuse answers every request with this S3 error code.
	refuse string
	// listed are the prefixes listed so far, and refused the requests that
	// were not such a listing.
	listed, refused []string
	// signedBy is the access key of the last request.
	signedBy string
	requests int
}

func (s *archiveStore) Do(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	s.signedBy, _, _ = strings.Cut(strings.TrimPrefix(req.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential="), "/")
	answer := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Request: req, Body: io.NopCloser(strings.NewReader(body)),
			Header: http.Header{"Content-Type": {"application/xml"}, "X-Amz-Request-Id": {fmt.Sprint("request-", s.requests)}}}, nil
	}
	query, code := req.URL.Query(), s.refuse
	prefix := query.Get("prefix")
	if req.Method != http.MethodGet || query.Get("list-type") != "2" || prefix == "" {
		s.refused = append(s.refused, req.Method+" "+req.URL.RequestURI())
		code = "AccessDenied"
	}
	if code != "" {
		return answer(http.StatusForbidden, "<Error><Code>"+code+"</Code><Message>refused</Message></Error>")
	}
	s.listed = append(s.listed, req.URL.Path+" "+prefix+" max "+query.Get("max-keys"))
	contents := ""
	for _, key := range s.keys {
		if strings.HasPrefix(key, prefix) {
			contents += "<Contents><Key>" + key + "</Key></Contents>"
		}
	}
	return answer(http.StatusOK, "<ListBucketResult>"+contents+"</ListBucketResult>")
}

// serveArchives gives r a backup bucket holding keys, and the key Secret r
// reads it with where a deployment has it beside the Databases.
func serveArchives(t *testing.T, r *DatabaseReconciler, keys ...string) *archiveStore {
	t.Helper()
	store := &archiveStore{keys: keys}
	r.s3HTTP = store
	if r.BackupSourceNamespace == "" {
		err := r.secretClient().Create(context.Background(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: r.Backup.S3Secret},
			Data:       map[string][]byte{backupAccessKey: []byte("backup-key"), backupSecretKey: []byte("backup-secret")},
		})
		if err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	return store
}

// archivingDatabase is a new paid Database in the shared namespace, and an
// operator whose backup bucket holds keys.
func archivingDatabase(t *testing.T, funcs interceptor.Funcs, keys ...string) (*DatabaseReconciler, client.Client, reconcile.Request, *archiveStore) {
	t.Helper()
	r, cl, req := newDatabaseReconciler(t, &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-new", Namespace: "default", UID: "uid-dpg-new", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Name: "new", Plan: "basic-256mb"},
	}, funcs)
	r.Backup = testStore
	return r, cl, req, serveArchives(t, r, keys...)
}

// liveCluster is the Database's Cluster, nil while it has none.
func liveCluster(t *testing.T, cl client.Client, key client.ObjectKey) *unstructured.Unstructured {
	t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(context.Background(), key, cluster); apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		t.Fatal(err)
	}
	return cluster
}

func editCluster(t *testing.T, cl client.Client, key client.ObjectKey, edit func(*unstructured.Unstructured)) {
	t.Helper()
	cluster := liveCluster(t, cl, key)
	edit(cluster)
	if err := cl.Update(context.Background(), cluster); err != nil {
		t.Fatal(err)
	}
}

func editDatabase(t *testing.T, cl client.Client, key client.ObjectKey, edit func(*appv1alpha1.Database)) {
	t.Helper()
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), key, &db); err != nil {
		t.Fatal(err)
	}
	edit(&db)
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
}

// reconcileForStatus reconciles once and returns the Database and what the
// pass answered.
func reconcileForStatus(t *testing.T, r *DatabaseReconciler, cl client.Client, req reconcile.Request) (appv1alpha1.Database, reconcile.Result, error) {
	t.Helper()
	result, err := r.Reconcile(context.Background(), req)
	var db appv1alpha1.Database
	if getErr := cl.Get(context.Background(), req.NamespacedName, &db); getErr != nil {
		t.Fatal(getErr)
	}
	return db, result, err
}

func setContinuousArchiving(t *testing.T, cluster *unstructured.Unstructured, status metav1.ConditionStatus) {
	t.Helper()
	if err := unstructured.SetNestedSlice(cluster.Object, []any{
		map[string]any{"type": "ContinuousArchiving", "status": string(status), "reason": "Reported"},
	}, "status", "conditions"); err != nil {
		t.Fatal(err)
	}
}

const testWAL = "/wals/0000000100000000/000000010000000000000001.gz"

// TestANewArchiveIsTestedBeforeItsCluster: a new Database lists its archive,
// one key under its own prefix, with the key it will archive with, and its
// Cluster then says Barman need not test it again.
func TestANewArchiveIsTestedBeforeItsCluster(t *testing.T) {
	r, cl, req, store := archivingDatabase(t, interceptor.Funcs{}, "postgres/dpg-new-pg17"+testWAL, "postgres/dpg-new/base/a/backup.info")
	reconcileDB(t, r, cl, req)
	cluster := liveCluster(t, cl, req.NamespacedName)
	if cluster == nil || clusterArchive(cluster) != "dpg-new" {
		t.Fatalf("no Cluster archives to dpg-new: %v", cluster)
	}
	if got := cluster.GetAnnotations(); got[annotationSkipArchiveCheck] != "enabled" || got[annotationBackupArchives] != "dpg-new" {
		t.Errorf("annotations = %v, want Barman's test off and dpg-new recorded", got)
	}
	if want := []string{"/bex-tfstate postgres/dpg-new/wals/ max 1"}; !slices.Equal(store.listed, want) || len(store.refused) != 0 {
		t.Errorf("listed %q and asked %q, want only %q", store.listed, store.refused, want)
	}
	if store.signedBy != "backup-key" {
		t.Errorf("the listing was signed with %q, want the Database's own backup key", store.signedBy)
	}
	reconcileDB(t, r, cl, req)
	if len(store.listed) != 1 {
		t.Errorf("a second pass listed again: %q", store.listed)
	}
}

// TestAnOccupiedArchiveIsNeverStartedOn: with WAL already in the archive, a
// new Database, a restore into a new one and one turning paid start nothing
// there and say why, and start once it is empty.
func TestAnOccupiedArchiveIsNeverStartedOn(t *testing.T) {
	turnPaid := func(t *testing.T, r *DatabaseReconciler, cl client.Client, req reconcile.Request) {
		editDatabase(t, cl, req.NamespacedName, func(db *appv1alpha1.Database) { db.Spec.Plan = "free" })
		reconcileDB(t, r, cl, req)
		cluster := liveCluster(t, cl, req.NamespacedName)
		if clusterArchive(cluster) != "" || cluster.GetAnnotations()[annotationSkipArchiveCheck] != "enabled" {
			t.Fatalf("a Free Cluster archives to %q with annotations %v", clusterArchive(cluster), cluster.GetAnnotations())
		}
		editDatabase(t, cl, req.NamespacedName, func(db *appv1alpha1.Database) { db.Spec.Plan = "basic-256mb" })
	}
	for _, tc := range []struct {
		name    string
		prepare func(*testing.T, *DatabaseReconciler, client.Client, reconcile.Request)
	}{
		{"a new database", func(*testing.T, *DatabaseReconciler, client.Client, reconcile.Request) {}},
		{"a restore into a new database", func(t *testing.T, _ *DatabaseReconciler, cl client.Client, req reconcile.Request) {
			editDatabase(t, cl, req.NamespacedName, func(db *appv1alpha1.Database) {
				db.Spec.Recovery = &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"}
			})
		}},
		{"a database turning paid", turnPaid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, req, store := archivingDatabase(t, interceptor.Funcs{}, "postgres/dpg-new"+testWAL, "postgres/dpg-source"+testWAL)
			tc.prepare(t, r, cl, req)
			db, _, err := reconcileForStatus(t, r, cl, req)
			if err == nil {
				t.Fatal("the pass succeeded, so nothing tries again")
			}
			if cluster := liveCluster(t, cl, req.NamespacedName); cluster != nil && clusterArchive(cluster) != "" {
				t.Fatalf("a Cluster archives to %s, which holds WAL", clusterArchive(cluster))
			}
			for _, conditionType := range []string{appv1alpha1.ConditionReady, conditionBackupStore} {
				c := meta.FindStatusCondition(db.Status.Conditions, conditionType)
				if c == nil || c.Status != metav1.ConditionFalse || c.Reason != appv1alpha1.ReasonBackupStoreUnavailable ||
					!strings.Contains(c.Message, "the backup archive dpg-new already holds WAL") {
					t.Errorf("condition %s = %+v, want it to name the archive that holds WAL", conditionType, c)
				}
			}
			if db.Status.Phase != appv1alpha1.DBPhaseFailed {
				t.Errorf("phase %q, want Failed", db.Status.Phase)
			}

			store.keys = nil
			db = reconcileDB(t, r, cl, req)
			if cluster := liveCluster(t, cl, req.NamespacedName); cluster == nil || clusterArchive(cluster) != "dpg-new" {
				t.Fatal("no Cluster archives to dpg-new once it is empty")
			}
			if c := meta.FindStatusCondition(db.Status.Conditions, conditionBackupStore); c != nil {
				t.Errorf("the condition outlived its cause: %+v", c)
			}
		})
	}
}

// TestAMajorUpgradeNeverMovesOntoAnOccupiedArchive: an upgrade whose archive
// holds WAL this database never wrote fails before CloudNativePG hears of it,
// and the database stays on its version and its archive.
func TestAMajorUpgradeNeverMovesOntoAnOccupiedArchive(t *testing.T) {
	r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state")
	serveArchives(t, r, "postgres/upgrade-db"+testWAL, "postgres/upgrade-db-pg17"+testWAL)
	before := liveCluster(t, cl, req.NamespacedName)
	db := reconcileDB(t, r, cl, req)
	ready := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionReady)
	if db.Spec.Version != "16" || db.Status.CurrentVersion != "16" || ready == nil || ready.Reason != appv1alpha1.ReasonMajorVersionUpgradeFailed ||
		!strings.Contains(ready.Message, "the backup archive upgrade-db-pg17 already holds WAL") {
		t.Fatalf("version %q running %q, Ready %+v; want the upgrade failed for its archive and 16 kept", db.Spec.Version, db.Status.CurrentVersion, ready)
	}
	if after := liveCluster(t, cl, req.NamespacedName); !reflect.DeepEqual(before.Object, after.Object) {
		t.Fatalf("the refused upgrade changed the Cluster:\n%v\n%v", before.Object, after.Object)
	}
	reconcileDB(t, r, cl, req)
	if archive := clusterArchive(liveCluster(t, cl, req.NamespacedName)); archive != "upgrade-db" {
		t.Fatalf("after the refusal the Cluster archives to %q, want its own upgrade-db", archive)
	}
}

// TestAFailedUpgradeCanBeTriedAgain: the old primary archives its last WAL
// under the upgrade's name as it shuts down, so a second try finds WAL there.
// It is this database's own, and the second try is not refused for it.
func TestAFailedUpgradeCanBeTriedAgain(t *testing.T) {
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version", majorUpgradeJob(true))
	store := serveArchives(t, r)
	if db := reconcileDB(t, r, cl, req); db.Spec.Version != "16" {
		t.Fatalf("the failed upgrade left spec.version %q, want 16", db.Spec.Version)
	}
	store.keys = []string{"postgres/upgrade-db" + testWAL, "postgres/upgrade-db-pg17" + testWAL}
	if err := cl.Delete(context.Background(), majorUpgradeJob(true)); err != nil {
		t.Fatal(err)
	}
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 16)
	reconcileDB(t, r, cl, req)
	if archive := clusterArchive(liveCluster(t, cl, req.NamespacedName)); archive != "upgrade-db" {
		t.Fatalf("after the failed upgrade the Cluster archives to %q, want upgrade-db", archive)
	}

	editDatabase(t, cl, req.NamespacedName, func(db *appv1alpha1.Database) { db.Spec.Version = "17" })
	if db := reconcileDB(t, r, cl, req); db.Spec.Version != "17" || db.Status.Phase != appv1alpha1.DBPhaseUpgrading {
		t.Fatalf("the second try: version %q phase %q, want 17 Upgrading", db.Spec.Version, db.Status.Phase)
	}
	if archive := clusterArchive(liveCluster(t, cl, req.NamespacedName)); archive != "upgrade-db-pg17" {
		t.Fatalf("the second try archives to %q, want upgrade-db-pg17", archive)
	}
	if want := []string{"/bex-tfstate postgres/upgrade-db-pg17/wals/ max 1"}; !slices.Equal(store.listed, want) {
		t.Errorf("listed %q, want only the first try's %q", store.listed, want)
	}
}

// TestAnArchivingDatabaseIsNotTestedAgain: the Cluster of a Database that has
// archived for a while, made before the operator tested archives, gains the
// two annotations and nothing else, without a listing. One that has not
// archived yet keeps Barman's test until it has.
func TestAnArchivingDatabaseIsNotTestedAgain(t *testing.T) {
	r, cl, req, store := archivingDatabase(t, interceptor.Funcs{})
	reconcileDB(t, r, cl, req)
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 18)
	reconcileDB(t, r, cl, req)
	store.keys, store.listed = []string{"postgres/dpg-new" + testWAL}, nil
	unmarked := func(archiving metav1.ConditionStatus) *unstructured.Unstructured {
		editCluster(t, cl, req.NamespacedName, func(cluster *unstructured.Unstructured) {
			annotations := cluster.GetAnnotations()
			delete(annotations, annotationSkipArchiveCheck)
			delete(annotations, annotationBackupArchives)
			cluster.SetAnnotations(annotations)
			setContinuousArchiving(t, cluster, archiving)
		})
		return liveCluster(t, cl, req.NamespacedName)
	}

	before := unmarked(metav1.ConditionFalse)
	reconcileDB(t, r, cl, req)
	if after := liveCluster(t, cl, req.NamespacedName); !reflect.DeepEqual(before.Object, after.Object) {
		t.Errorf("a Cluster that has not archived yet lost Barman's test: annotations %v", after.GetAnnotations())
	}

	before = unmarked(metav1.ConditionTrue)
	reconcileDB(t, r, cl, req)
	after := liveCluster(t, cl, req.NamespacedName)
	want := maps.Clone(before.GetAnnotations())
	want[annotationSkipArchiveCheck], want[annotationBackupArchives] = "enabled", "dpg-new"
	if !maps.Equal(after.GetAnnotations(), want) {
		t.Errorf("annotations = %v, want %v", after.GetAnnotations(), want)
	}
	if !reflect.DeepEqual(before.Object["spec"], after.Object["spec"]) {
		t.Error("marking the Cluster changed its spec")
	}
	reconcileDB(t, r, cl, req)
	if again := liveCluster(t, cl, req.NamespacedName); again.GetResourceVersion() != after.GetResourceVersion() {
		t.Error("a settled Cluster was written again")
	}
	if len(store.listed) != 0 {
		t.Errorf("a Database that archives was listed: %q", store.listed)
	}
}

// TestAnUpgradeUnderWayIsNotTestedAgain: an operator that takes over in the
// middle of an upgrade finds the Cluster already archiving to the target,
// which the Database's status does not name yet.
func TestAnUpgradeUnderWayIsNotTestedAgain(t *testing.T) {
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version")
	store := serveArchives(t, r)
	reconcileDB(t, r, cl, req)
	store.keys, store.listed = []string{"postgres/upgrade-db-pg17" + testWAL}, nil
	editCluster(t, cl, req.NamespacedName, func(cluster *unstructured.Unstructured) {
		annotations := cluster.GetAnnotations()
		delete(annotations, annotationBackupArchives)
		cluster.SetAnnotations(annotations)
	})
	if db := reconcileDB(t, r, cl, req); db.Spec.Version != "17" || db.Status.Phase != appv1alpha1.DBPhaseUpgrading {
		t.Fatalf("version %q phase %q, want the upgrade to go on", db.Spec.Version, db.Status.Phase)
	}
	if len(store.listed) != 0 {
		t.Errorf("the target of an upgrade under way was listed: %q", store.listed)
	}
}

// TestAnUnreadableArchiveWaits: a listing that fails, and a key that is not
// there, start nothing and fail nothing. The Database waits, says why once, and
// starts when the archive can be read.
func TestAnUnreadableArchiveWaits(t *testing.T) {
	setKey := func(t *testing.T, r *DatabaseReconciler, data map[string][]byte) {
		t.Helper()
		var key corev1.Secret
		if err := r.secretClient().Get(context.Background(), client.ObjectKey{Namespace: "default", Name: testStore.S3Secret}, &key); err != nil {
			t.Fatal(err)
		}
		key.Data = data
		if err := r.secretClient().Update(context.Background(), &key); err != nil {
			t.Fatal(err)
		}
	}
	whole := map[string][]byte{backupAccessKey: []byte("backup-key"), backupSecretKey: []byte("backup-secret")}
	for _, tc := range []struct {
		name, says   string
		breaks, mend func(*testing.T, *DatabaseReconciler, *archiveStore)
		requests     bool
	}{
		{"a listing the store refuses", "AccessDenied",
			func(_ *testing.T, _ *DatabaseReconciler, store *archiveStore) { store.refuse = "AccessDenied" },
			func(_ *testing.T, _ *DatabaseReconciler, store *archiveStore) { store.refuse = "" }, true},
		{"a key the store does not know yet", "InvalidAccessKeyId",
			func(_ *testing.T, _ *DatabaseReconciler, store *archiveStore) { store.refuse = "InvalidAccessKeyId" },
			func(_ *testing.T, _ *DatabaseReconciler, store *archiveStore) { store.refuse = "" }, true},
		{"a Secret with no key", "holds no key",
			func(t *testing.T, r *DatabaseReconciler, _ *archiveStore) { setKey(t, r, nil) },
			func(t *testing.T, r *DatabaseReconciler, _ *archiveStore) { setKey(t, r, whole) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, cl, req, store := archivingDatabase(t, interceptor.Funcs{})
			tc.breaks(t, r, store)
			first, result, err := reconcileForStatus(t, r, cl, req)
			if err != nil || result.RequeueAfter != backupKeyRequeue {
				t.Fatalf("the pass answered %v and %v, want another try in %v", result, err, backupKeyRequeue)
			}
			if liveCluster(t, cl, req.NamespacedName) != nil {
				t.Fatal("a Cluster was created on an archive nobody could read")
			}
			if first.Status.Phase == appv1alpha1.DBPhaseFailed {
				t.Error("waiting failed the Database")
			}
			c := meta.FindStatusCondition(first.Status.Conditions, conditionBackupStore)
			if c == nil || c.Status != metav1.ConditionFalse || !strings.Contains(c.Message, tc.says) || !strings.Contains(c.Message, "dpg-new") {
				t.Errorf("condition = %+v, want it to say %q of dpg-new", c, tc.says)
			}
			if (store.requests > 0) != tc.requests {
				t.Errorf("%d requests reached the store, want some: %v", store.requests, tc.requests)
			}
			second, _, err := reconcileForStatus(t, r, cl, req)
			if err != nil || second.ResourceVersion != first.ResourceVersion {
				t.Errorf("a second wait (%v) wrote the status again: %v", err, second.Status.Conditions)
			}

			tc.mend(t, r, store)
			reconcileDB(t, r, cl, req)
			if liveCluster(t, cl, req.NamespacedName) == nil {
				t.Fatal("no Cluster once the archive could be read")
			}
		})
	}
}

// TestAServingDatabaseIsNotFailedForAnUnreadableArchive: an upgrade whose
// archive cannot be listed waits with its Cluster untouched, and the database
// it serves stays available.
func TestAServingDatabaseIsNotFailedForAnUnreadableArchive(t *testing.T) {
	r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state")
	serveArchives(t, r).refuse = "AccessDenied"
	before := liveCluster(t, cl, req.NamespacedName)
	db, result, err := reconcileForStatus(t, r, cl, req)
	if err != nil || result.RequeueAfter != backupKeyRequeue || db.Status.Phase != appv1alpha1.DBPhaseReady || db.Spec.Version != "17" {
		t.Fatalf("the pass answered %v and %v with phase %q version %q, want a wait, Ready and 17 still asked for", result, err, db.Status.Phase, db.Spec.Version)
	}
	if after := liveCluster(t, cl, req.NamespacedName); !reflect.DeepEqual(before.Object, after.Object) {
		t.Error("the waiting upgrade changed the Cluster")
	}
}

// TestAnArchiveIsTestedAgainAfterARestart: the test counts only for the
// Cluster made right after it. An operator that stops in between tests again.
func TestAnArchiveIsTestedAgainAfterARestart(t *testing.T) {
	stopped := true
	r, cl, req, store := archivingDatabase(t, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if stopped && obj.GetObjectKind().GroupVersionKind() == cnpgClusterGVK {
				return errors.New("the operator stopped")
			}
			return c.Create(ctx, obj, opts...)
		},
	})
	if _, _, err := reconcileForStatus(t, r, cl, req); err == nil || len(store.listed) != 1 {
		t.Fatalf("the first pass answered %v after listing %q, want one listing and no Cluster", err, store.listed)
	}
	stopped = false
	restarted := &DatabaseReconciler{Client: cl, Scheme: r.Scheme, Backup: testStore, s3HTTP: store}
	store.keys = []string{"postgres/dpg-new" + testWAL}
	if _, _, err := reconcileForStatus(t, restarted, cl, req); err == nil || liveCluster(t, cl, req.NamespacedName) != nil {
		t.Fatalf("the restarted operator (%v) relied on the earlier test", err)
	}
	store.keys = nil
	reconcileDB(t, restarted, cl, req)
	if liveCluster(t, cl, req.NamespacedName) == nil || len(store.listed) != 3 {
		t.Fatalf("listed %q, want one listing for each pass and then a Cluster", store.listed)
	}
}

// TestARecreatedClusterDoesNotOwnItsPredecessorsArchive: the Database's status
// still names the archive when its Cluster is gone, but the WAL there is
// another PostgreSQL cluster's.
func TestARecreatedClusterDoesNotOwnItsPredecessorsArchive(t *testing.T) {
	r, cl, req, store := archivingDatabase(t, interceptor.Funcs{})
	if db := reconcileDB(t, r, cl, req); db.Status.BackupServerName != "dpg-new" {
		t.Fatalf("status names the archive %q, want dpg-new", db.Status.BackupServerName)
	}
	store.keys = []string{"postgres/dpg-new" + testWAL}
	if err := cl.Delete(context.Background(), liveCluster(t, cl, req.NamespacedName)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reconcileForStatus(t, r, cl, req); err == nil || liveCluster(t, cl, req.NamespacedName) != nil {
		t.Fatalf("a new Cluster (%v) was made on its predecessor's archive", err)
	}
}

// TestAPlanChangeKeepsTheDatabasesArchive: a Database that went Free and back
// archives to its own archive again, without a test its own WAL would fail.
func TestAPlanChangeKeepsTheDatabasesArchive(t *testing.T) {
	r, cl, req, store := archivingDatabase(t, interceptor.Funcs{})
	reconcileDB(t, r, cl, req)
	store.keys, store.listed = []string{"postgres/dpg-new" + testWAL}, nil
	// An operator from before the record left none.
	editCluster(t, cl, req.NamespacedName, func(cluster *unstructured.Unstructured) {
		annotations := cluster.GetAnnotations()
		delete(annotations, annotationBackupArchives)
		cluster.SetAnnotations(annotations)
	})
	for _, step := range []struct{ plan, archive string }{{"free", ""}, {"basic-256mb", "dpg-new"}} {
		editDatabase(t, cl, req.NamespacedName, func(db *appv1alpha1.Database) { db.Spec.Plan = step.plan })
		reconcileDB(t, r, cl, req)
		if archive := clusterArchive(liveCluster(t, cl, req.NamespacedName)); archive != step.archive {
			t.Fatalf("on %s the Cluster archives to %q, want %q", step.plan, archive, step.archive)
		}
	}
	if len(store.listed) != 0 {
		t.Errorf("the Database's own archive was listed: %q", store.listed)
	}
}

// TestTheArchiveListingIsBounded: a store that does not answer holds a pass no
// longer than archiveListTimeout.
func TestTheArchiveListingIsBounded(t *testing.T) {
	r, _, req, _ := archivingDatabase(t, interceptor.Funcs{})
	r.s3HTTP = &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		deadline, ok := request.Context().Deadline()
		if !ok || time.Until(deadline) > archiveListTimeout {
			t.Errorf("the listing's deadline is %v (%v), want one within %v", deadline, ok, archiveListTimeout)
		}
		return nil, context.DeadlineExceeded
	})}
	if occupied, err := r.archiveHoldsWAL(context.Background(), req.Namespace, "dpg-new"); err == nil || occupied {
		t.Fatalf("an unanswered listing = %v, %v; want an error", occupied, err)
	}
}
