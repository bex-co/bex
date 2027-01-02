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
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// snapshotBucket is an S3 server with disk snapshots in it, and the private
// key they open with.
type snapshotBucket struct {
	server   *httptest.Server
	identity *age.X25519Identity

	mu      sync.Mutex
	objects map[string][]byte
	// written is when the store says it wrote an object, if it does.
	written map[string]time.Time
	reads   []string
	// allows, when set, is the store's policy: whether accessKey may read key,
	// or list what starts with it.
	allows func(accessKey, key string) bool
	// hidesAbsent is what S3 does for a key that may not list the whole bucket:
	// it refuses the read of an object that is not there.
	hidesAbsent bool
}

var signedAccessKey = regexp.MustCompile(`Credential=([^/]+)/`)

func newSnapshotBucket(tb testing.TB) *snapshotBucket {
	tb.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		tb.Fatal(err)
	}
	b := &snapshotBucket{identity: identity, objects: make(map[string][]byte), written: make(map[string]time.Time)}
	b.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		listing := r.URL.Query().Has("list-type")
		key := strings.TrimPrefix(r.URL.Path, "/snapshots/disks/")
		if listing {
			key = strings.TrimPrefix(r.URL.Query().Get("prefix"), "disks/")
		} else {
			b.reads = append(b.reads, key)
		}
		signed := signedAccessKey.FindStringSubmatch(r.Header.Get("Authorization"))
		body, ok := b.objects[key]
		switch {
		case r.Method != http.MethodGet || len(signed) != 2 || (b.allows != nil && !b.allows(signed[1], key)),
			!listing && !ok && b.hidesAbsent:
			http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
		case listing:
			_, _ = fmt.Fprint(w, "<ListBucketResult>")
			for stored := range b.objects {
				if strings.HasPrefix(stored, key) {
					_, _ = fmt.Fprintf(w, "<Contents><Key>disks/%s</Key></Contents>", stored)
				}
			}
			_, _ = fmt.Fprint(w, "</ListBucketResult>")
		case !ok:
			http.Error(w, "<Error><Code>NoSuchKey</Code></Error>", http.StatusNotFound)
		default:
			if at, ok := b.written[key]; ok {
				w.Header().Set("Last-Modified", at.UTC().Format(http.TimeFormat))
			}
			_, _ = w.Write(body)
		}
	}))
	tb.Cleanup(b.server.Close)
	return b
}

// store is the operator's configuration for the bucket.
func (b *snapshotBucket) store() DiskSnapshotStore {
	return DiskSnapshotStore{
		Endpoint: b.server.URL, Bucket: "snapshots", Prefix: "disks",
		S3Secret: "disk-s3", AgePublicKey: b.identity.Recipient().String(),
		AgeSecret: "disk-age", AgeNamespace: "bex-system",
	}
}

// put stores a snapshot of app's disk and returns its key.
func (b *snapshotBucket) put(tb testing.TB, workspace, app string) string {
	tb.Helper()
	key := disksnapshot.DiskPrefix(workspace, app) + "2026-08-23T02:00:00Z" + disksnapshot.SnapshotSuffix
	b.putAt(tb, key)
	return key
}

func (b *snapshotBucket) putAt(tb testing.TB, key string) {
	tb.Helper()
	var archive bytes.Buffer
	if err := disksnapshot.Backup(tb.TempDir(), &archive, b.identity.Recipient().String(), key); err != nil {
		tb.Fatal(err)
	}
	b.write(key, archive.Bytes(), time.Time{})
}

// putUnbound stores a snapshot that names no object, as all did once, made for
// recipient. The zero time is a store that does not say when it was written.
func (b *snapshotBucket) putUnbound(tb testing.TB, key string, recipient age.Recipient, written time.Time) {
	tb.Helper()
	var archive bytes.Buffer
	encrypted, err := age.Encrypt(&archive, recipient)
	if err != nil {
		tb.Fatal(err)
	}
	if err := encrypted.Close(); err != nil {
		tb.Fatal(err)
	}
	b.write(key, archive.Bytes(), written)
}

func (b *snapshotBucket) write(key string, body []byte, written time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = body
	delete(b.written, key)
	if !written.IsZero() {
		b.written[key] = written
	}
}

func (b *snapshotBucket) remove(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, key)
}

// fileKey is what a restore Job of the snapshot at key has to be given.
func (b *snapshotBucket) fileKey(tb testing.TB, key string) string {
	tb.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	header, err := age.ExtractHeader(bytes.NewReader(b.objects[key]))
	if err != nil {
		tb.Fatal(err)
	}
	opened, err := disksnapshot.OpenHeader(header, b.identity.String(), key)
	if err != nil {
		tb.Fatal(err)
	}
	return disksnapshot.EncodeFileKey(opened.FileKey)
}

// readsOf is how often the object at key was asked for.
func (b *snapshotBucket) readsOf(key string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	count := 0
	for _, read := range b.reads {
		if read == key {
			count++
		}
	}
	return count
}

// install puts the store's credential in namespace and its private key where
// the operator reads it.
func (b *snapshotBucket) install(tb testing.TB, cl client.Client, namespace string) {
	tb.Helper()
	b.installFor(tb, cl, b.store(), namespace)
}

func (b *snapshotBucket) installFor(tb testing.TB, cl client.Client, store DiskSnapshotStore, namespace string) {
	tb.Helper()
	putSecret(tb, cl, namespace, store.S3Secret, map[string][]byte{backupAccessKey: []byte("shared"), backupSecretKey: []byte("shared-secret")})
	putSecret(tb, cl, store.AgeNamespace, store.AgeSecret, map[string][]byte{diskAgePrivateKeyKey: []byte(b.identity.String() + "\n")})
}

// putSecret creates or replaces a Secret, labeled as the platform's own.
func putSecret(tb testing.TB, cl client.Client, namespace, name string, data map[string][]byte) {
	tb.Helper()
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	if _, err := controllerutil.CreateOrUpdate(context.Background(), cl, secret, func() error {
		metav1.SetMetaDataLabel(&secret.ObjectMeta, "app.bex.co/protected-from-tenant-mount", "true")
		secret.Data = data
		return nil
	}); err != nil {
		tb.Fatal(err)
	}
}

// diskKeyFixture is a Running App with a disk in a workspace's namespace, the
// Deployment that serves it, and the snapshot store its operator uses.
type diskKeyFixture struct {
	t      *testing.T
	r      *AppReconciler
	cl     client.Client
	app    *appv1alpha1.App
	bucket *snapshotBucket
	// privateReads counts reads of the age private key.
	privateReads int
}

func newDiskKeyFixture(t *testing.T) *diskKeyFixture {
	t.Helper()
	f := &diskKeyFixture{t: t, bucket: newSnapshotBucket(t)}
	f.app = diskKeyApp("web", backupTestWorkspace)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: f.app.Name, Namespace: f.app.Namespace},
		Spec:       appsv1.DeploymentSpec{Replicas: new(int32(1))},
	}
	store := f.bucket.store()
	store.SourceNamespace = "default"
	f.cl = fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(f.app, deployment).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Secret); ok && key.Name == store.AgeSecret && key.Namespace == store.AgeNamespace {
					f.privateReads++
				}
				return cl.Get(ctx, key, obj, opts...)
			},
		}).Build()
	f.bucket.install(t, f.cl, store.SourceNamespace)
	f.privateReads = 0
	f.r = &AppReconciler{
		Client: f.cl, Scheme: f.cl.Scheme(), Mode: ModeKubernetes,
		BackupHelperImage: "ghcr.io/bex-co/bex:test", DiskSnapshots: store,
	}
	return f
}

func diskKeyApp(name, workspace string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: workspace, UID: types.UID("uid-" + name),
			Labels:      map[string]string{labelWorkspace: workspace},
			Annotations: map[string]string{annotDiskProvisioned: diskProvisionedMarker},
		},
		Spec: appv1alpha1.AppSpec{
			Image: "nginx:1", Tier: "starter", Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1},
		},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
}

// ask requests a restore of object, as bex-api does.
func (f *diskKeyFixture) ask(object, at string) {
	f.t.Helper()
	f.app.Spec.Disk.RestoreSnapshot = object
	metav1.SetMetaDataAnnotation(&f.app.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, at)
	if err := f.cl.Update(f.t.Context(), f.app); err != nil {
		f.t.Fatal(err)
	}
}

// pass is what one reconcile does for the disk, and reports whether the
// restore holds the service.
func (f *diskKeyFixture) pass() bool {
	f.t.Helper()
	if err := f.r.reconcileDiskBackup(f.t.Context(), f.app); err != nil {
		f.t.Fatal(err)
	}
	restoring, err := f.r.reconcileDiskRestore(f.t.Context(), f.app)
	if err != nil {
		f.t.Fatal(err)
	}
	return restoring
}

// passTwice is what a restore takes to start, one pass to stop the service and
// one that finds it stopped, and reports what the second one does.
func (f *diskKeyFixture) passTwice() bool {
	f.t.Helper()
	f.pass()
	return f.pass()
}

// wantRefused is a request that ended with nothing changed: the owner can ask
// again, and the service runs on its disk.
func (f *diskKeyFixture) wantRefused() {
	f.t.Helper()
	if !f.app.DiskRestoreRefused() {
		f.t.Errorf("the request is not recorded as refused: %v", f.app.Annotations)
	}
	if f.restoreJob() != nil || f.exists(&corev1.Secret{}, f.app.Namespace, diskRestoreKeyName(f.app.Name)) {
		f.t.Error("a refused restore has a Job, or left a file key")
	}
	if f.replicas() != 1 {
		f.t.Errorf("a refused restore left %d replicas", f.replicas())
	}
}

// moveTo puts the App, without labels, and its Deployment in namespace.
func (f *diskKeyFixture) moveTo(namespace string) {
	f.t.Helper()
	if namespace == f.app.Namespace {
		return
	}
	f.app = diskKeyApp(f.app.Name, namespace)
	f.app.Labels = nil
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: f.app.Name, Namespace: namespace},
		Spec:       appsv1.DeploymentSpec{Replicas: new(int32(1))},
	}
	for _, obj := range []client.Object{f.app, deployment} {
		if err := f.cl.Create(f.t.Context(), obj); err != nil {
			f.t.Fatal(err)
		}
	}
}

// setAgeSecret is what scripts/disk-snapshot-secret.sh makes of the age Secret:
// its private keys, newest first, and the annotations that say how far a
// rotation is.
func (f *diskKeyFixture) setAgeSecret(private string, annotations map[string]string) {
	f.t.Helper()
	store := f.r.DiskSnapshots
	putSecret(f.t, f.cl, store.AgeNamespace, store.AgeSecret, map[string][]byte{diskAgePrivateKeyKey: []byte(private)})
	var secret corev1.Secret
	if !f.exists(&secret, store.AgeNamespace, store.AgeSecret) {
		f.t.Fatal("no age Secret")
	}
	secret.Annotations = annotations
	if err := f.cl.Update(f.t.Context(), &secret); err != nil {
		f.t.Fatal(err)
	}
}

func (f *diskKeyFixture) wantCondition(reason string) {
	f.t.Helper()
	if disk := meta.FindStatusCondition(f.app.Status.Conditions, appv1alpha1.ConditionDiskReady); disk == nil || disk.Reason != reason {
		f.t.Fatalf("DiskReady = %+v, want reason %s", disk, reason)
	}
}

// restoreJob is the App's restore Job, or nil.
func (f *diskKeyFixture) restoreJob() *batchv1.Job {
	f.t.Helper()
	var job batchv1.Job
	if !f.exists(&job, f.app.Namespace, diskRestoreName(f.app.Name)) {
		return nil
	}
	return &job
}

func (f *diskKeyFixture) endRestoreJob(status batchv1.JobStatus) {
	f.t.Helper()
	job := f.restoreJob()
	if job == nil {
		f.t.Fatal("no restore Job")
	}
	job.Status = status
	if err := f.cl.Status().Update(f.t.Context(), job); err != nil {
		f.t.Fatal(err)
	}
}

func (f *diskKeyFixture) exists(obj client.Object, namespace, name string) bool {
	f.t.Helper()
	err := f.cl.Get(f.t.Context(), client.ObjectKey{Namespace: namespace, Name: name}, obj)
	if client.IgnoreNotFound(err) != nil {
		f.t.Fatal(err)
	}
	return err == nil
}

// scalePods sets how many pods the service's Deployment still has.
func (f *diskKeyFixture) scalePods(count int32) {
	f.t.Helper()
	var deployment appsv1.Deployment
	if !f.exists(&deployment, f.app.Namespace, f.app.Name) {
		f.t.Fatal("no Deployment")
	}
	deployment.Status.Replicas = count
	if err := f.cl.Status().Update(f.t.Context(), &deployment); err != nil {
		f.t.Fatal(err)
	}
}

func (f *diskKeyFixture) replicas() int32 {
	f.t.Helper()
	var deployment appsv1.Deployment
	if !f.exists(&deployment, f.app.Namespace, f.app.Name) {
		f.t.Fatal("no Deployment")
	}
	return *deployment.Spec.Replicas
}

// jobFileKey is the file key the running restore Job reads, or "".
func (f *diskKeyFixture) jobFileKey() string {
	f.t.Helper()
	var secret corev1.Secret
	if !f.exists(&secret, f.app.Namespace, diskRestoreKeyName(f.app.Name)) {
		return ""
	}
	if !metav1.IsControlledBy(&secret, f.restoreJob()) {
		f.t.Fatal("the file key's Secret is not the restore Job's")
	}
	return string(secret.Data[diskFileKeyKey])
}

// A restore Job holds the key of the snapshot it restores, and the App's
// namespace never holds the private key that opens every snapshot.
func TestDiskRestoreJobHoldsTheKeyOfItsSnapshotAlone(t *testing.T) {
	f := newDiskKeyFixture(t)
	snapshot := f.bucket.put(t, f.app.Namespace, f.app.Name)
	f.ask(snapshot, "2026-12-26T03:00:00Z")
	if !f.passTwice() {
		t.Fatal("the restore does not hold the service")
	}
	if got, want := f.jobFileKey(), f.bucket.fileKey(t, snapshot); got != want {
		t.Fatal("the restore Job's key is not its snapshot's")
	}
	job := f.restoreJob()
	if jobReadsSecret(job, f.r.DiskSnapshots.AgeSecret) || !jobReadsSecret(job, diskRestoreKeyName(f.app.Name)) {
		t.Fatalf("the restore Job's environment = %+v", job.Spec.Template.Spec.Containers[0].Env)
	}
	var secrets corev1.SecretList
	if err := f.cl.List(t.Context(), &secrets, client.InNamespace(f.app.Namespace)); err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets.Items {
		for key, value := range secret.Data {
			if strings.Contains(string(value), "AGE-SECRET-KEY-") {
				t.Errorf("Secret %s holds an age private key in %s", secret.Name, key)
			}
		}
	}
	// A finished restore leaves the App as it was before one.
	f.endRestoreJob(batchv1.JobStatus{Succeeded: 1})
	if f.pass() {
		t.Fatal("a finished restore still holds the service")
	}
	if _, left := f.app.Annotations[annotDiskRestoreStarted]; left {
		t.Error("a finished restore still marks the volume as unfinished")
	}
}

// A restore is of the App's own disk: for any other object the operator reads
// neither it nor the private key, and the service keeps running.
func TestDiskRestoreOpensOnlyTheDisksOwnSnapshots(t *testing.T) {
	const other = "tea-00000000000000000002"
	for name, object := range map[string]string{
		"another workspace's":        other + "/web/2026-08-23T02:00:00Z.tar.gz.age",
		"another disk's":             backupTestWorkspace + "/api/2026-08-23T02:00:00Z.tar.gz.age",
		"a path out of the prefix":   backupTestWorkspace + "/web/../api/2026-08-23T02:00:00Z.tar.gz.age",
		"a disk with the same start": backupTestWorkspace + "/web2/2026-08-23T02:00:00Z.tar.gz.age",
		"no snapshot at all":         backupTestWorkspace + "/web/",
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			f.bucket.putAt(t, object)
			f.ask(object, "2026-12-26T03:00:00Z")
			if f.pass() {
				t.Error("the refused restore holds the service")
			}
			if !f.app.DiskRestoreRefused() {
				t.Errorf("the request is not recorded as refused: %v", f.app.Annotations)
			}
			if f.restoreJob() != nil || f.replicas() != 1 {
				t.Errorf("a refused restore left a Job (%v) or stopped the service (%d replicas)", f.restoreJob() != nil, f.replicas())
			}
			if f.privateReads != 0 || f.bucket.readsOf(object) != 0 {
				t.Errorf("the private key was read %d times and the object %d", f.privateReads, f.bucket.readsOf(object))
			}
		})
	}

	for name, tc := range map[string]struct{ namespace, label string }{
		"an App labeled as another workspace's":                    {backupTestWorkspace, labelWorkspace},
		"an App of the apps namespace labeled as a workspace's":    {"default", labelWorkspace},
		"an App of the apps namespace with a tenant's label alone": {"default", appv1alpha1.LabelTenant},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			f.moveTo(tc.namespace)
			f.app.Labels = map[string]string{tc.label: other}
			object := f.bucket.put(t, other, f.app.Name)
			f.ask(object, "2026-12-26T03:00:00Z")
			restoring, err := f.r.reconcileDiskRestore(t.Context(), f.app)
			if err != nil || restoring || f.restoreJob() != nil || f.privateReads != 0 || f.bucket.readsOf(object) != 0 {
				t.Fatalf("the restore was not refused before anything was read: %v", err)
			}
			f.wantRefused()
		})
	}
}

// A self-hosted App of the apps namespace has no workspace but that namespace,
// and its snapshots restore.
func TestDiskRestoreInTheAppsNamespace(t *testing.T) {
	f := newDiskKeyFixture(t)
	f.moveTo("default")
	snapshot := f.bucket.put(t, "default", f.app.Name)
	f.ask(snapshot, "2026-12-26T03:00:00Z")
	if !f.passTwice() || f.jobFileKey() != f.bucket.fileKey(t, snapshot) {
		t.Fatal("the restore did not start with its snapshot's key")
	}
}

// A snapshot restores where it was written and nowhere else. Anything else that
// lies under the disk's prefix is refused for good, before the service stops.
func TestDiskRestoreOpensASnapshotWhereItWasWrittenAlone(t *testing.T) {
	const night = "2026-08-23T02:00:00Z" + disksnapshot.SnapshotSuffix
	own := disksnapshot.DiskPrefix(backupTestWorkspace, "web") + night
	for name, tc := range map[string]struct {
		from   string
		rename bool // the header's name is changed to own afterwards
	}{
		"written for another workspace":           {from: "tea-00000000000000000002/web/" + night},
		"written for another disk":                {from: backupTestWorkspace + "/api/" + night},
		"written for another disk, named as this": {from: backupTestWorkspace + "/api/" + night, rename: true},
		"written as another of this disk's":       {from: backupTestWorkspace + "/web/2026-08-22T02:00:00Z" + disksnapshot.SnapshotSuffix},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			f.bucket.putAt(t, tc.from)
			body := f.bucket.objects[tc.from]
			if tc.rename {
				body = bytes.Replace(body, []byte(tc.from), []byte(own), 1)
			}
			f.bucket.write(own, body, time.Time{})
			f.ask(own, time.Now().UTC().Format(time.RFC3339))
			if f.pass() {
				t.Error("the refused restore holds the service")
			}
			f.wantRefused()

			// What was written there still restores.
			f.bucket.putAt(t, own)
			f.ask(own, time.Now().Add(time.Second).UTC().Format(time.RFC3339))
			if !f.passTwice() || f.jobFileKey() != f.bucket.fileKey(t, own) {
				t.Error("the disk's own snapshot does not restore")
			}
		})
	}
}

// A snapshot from before snapshots named their disk restores until the age key
// is rotated. While a rotation is open it has to be from before it: made for the
// older key, and written no later than a day after the newer one took over. Once
// one has finished it restores no more. One that names its disk always does.
func TestDiskRestoreOfASnapshotThatNamesNoDisk(t *testing.T) {
	rotated := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	before, settled := rotated.Add(-time.Hour), rotated.Add(24*time.Hour)
	open := map[string]string{annotDiskAgeRotatedAt: rotated.Format(time.RFC3339)}
	finished := map[string]string{annotDiskSnapshotBinding: "required"}
	again := map[string]string{annotDiskSnapshotBinding: "required", annotDiskAgeRotatedAt: rotated.Format(time.RFC3339)}
	for name, tc := range map[string]struct {
		annotations map[string]string
		oneKey      bool // the Secret holds the newest key alone
		newest      bool // the snapshot was made for the newest key
		written     time.Time
		restores    bool
	}{
		"never rotated":                                 {oneKey: true, newest: true, written: before, restores: true},
		"never rotated, no time from the store":         {oneKey: true, newest: true, restores: true},
		"a rotation that stopped halfway, older key":    {written: settled, restores: true},
		"a rotation that stopped halfway, newest key":   {newest: true, written: settled, restores: true},
		"an open rotation, from before it":              {annotations: open, written: before, restores: true},
		"an open rotation, a Job's that had started":    {annotations: open, written: settled.Add(-time.Second), restores: true},
		"an open rotation, written a day after it":      {annotations: open, written: settled},
		"an open rotation, written later":               {annotations: open, written: settled.Add(72 * time.Hour)},
		"an open rotation, no time from the store":      {annotations: open},
		"an open rotation, newest key":                  {annotations: open, newest: true, written: before},
		"an open rotation whose time cannot be read":    {annotations: map[string]string{annotDiskAgeRotatedAt: "yesterday"}, written: before},
		"a finished rotation":                           {annotations: finished, oneKey: true, newest: true, written: before},
		"a second rotation, from before it":             {annotations: again, written: before},
		"a second rotation that stopped, its older key": {annotations: finished, written: before},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			older, err := age.GenerateX25519Identity()
			if err != nil {
				t.Fatal(err)
			}
			private := f.bucket.identity.String() + "\n"
			if !tc.oneKey {
				private += older.String() + "\n"
			}
			f.setAgeSecret(private, tc.annotations)
			madeFor := older
			if tc.newest {
				madeFor = f.bucket.identity
			}
			key := disksnapshot.DiskPrefix(f.app.Namespace, f.app.Name) + "2026-08-23T02:00:00Z" + disksnapshot.SnapshotSuffix
			f.bucket.putUnbound(t, key, madeFor.Recipient(), tc.written)
			f.ask(key, time.Now().UTC().Format(time.RFC3339))
			restoring := f.passTwice()
			if tc.restores {
				if !restoring || f.jobFileKey() == "" {
					t.Fatal("the restore did not start")
				}
				return
			}
			if restoring {
				t.Error("the refused restore holds the service")
			}
			f.wantRefused()

			f.bucket.putAt(t, key)
			f.ask(key, time.Now().Add(time.Second).UTC().Format(time.RFC3339))
			if !f.passTwice() || f.jobFileKey() != f.bucket.fileKey(t, key) {
				t.Error("a snapshot that names its disk does not restore")
			}
		})
	}
}

// A snapshot that cannot be opened costs the owner that attempt alone: the
// service keeps running on its disk, a deploy is not held, and the next ask
// starts afresh.
func TestARefusedRestoreChangesNothingAndCanBeAskedAgain(t *testing.T) {
	f := newDiskKeyFixture(t)
	snapshot := disksnapshot.DiskPrefix(f.app.Namespace, f.app.Name) + "2026-08-23T02:00:00Z" + disksnapshot.SnapshotSuffix
	f.ask(snapshot, "2026-12-26T03:00:00Z")
	for range 2 {
		if f.pass() {
			t.Fatal("the refused restore holds the service")
		}
		if disk := meta.FindStatusCondition(f.app.Status.Conditions, appv1alpha1.ConditionDiskReady); disk != nil {
			t.Fatalf("a refused restore says of the unchanged disk: %+v", disk)
		}
	}
	if got := f.bucket.readsOf(snapshot); got != 1 {
		t.Errorf("one ask read the snapshot %d times, want 1", got)
	}
	if f.replicas() != 1 || !f.app.DiskRestoreRefused() {
		t.Errorf("replicas = %d, refused = %v; want a running service", f.replicas(), f.app.DiskRestoreRefused())
	}

	f.bucket.putAt(t, snapshot)
	f.ask(snapshot, "2026-12-26T04:00:00Z")
	if !f.passTwice() || f.restoreJob() == nil {
		t.Fatal("asking again did not start the restore")
	}
	if f.replicas() != 0 || f.app.DiskRestoreRefused() {
		t.Error("the started restore left the service running, or reads as refused")
	}
}

// Once a restore has written to the volume, only a restore that succeeds
// brings the service back: one refused after it keeps the service stopped.
func TestARefusedRestoreKeepsAnUnfinishedVolumeOutOfService(t *testing.T) {
	f := newDiskKeyFixture(t)
	snapshot := f.bucket.put(t, f.app.Namespace, f.app.Name)
	f.ask(snapshot, "2026-12-26T03:00:00Z")
	f.passTwice()
	f.endRestoreJob(batchv1.JobStatus{Failed: 1})
	if !f.pass() {
		t.Fatal("a failed restore does not hold the service")
	}
	f.wantCondition(appv1alpha1.DiskReasonRestoreFailed)

	f.ask(disksnapshot.DiskPrefix(f.app.Namespace, f.app.Name)+"2020-01-01T02:00:00Z"+disksnapshot.SnapshotSuffix, "2026-12-26T04:00:00Z")
	for range 3 { // clears the failed Job, then finds the snapshot missing
		if !f.pass() {
			t.Fatal("the service would start on a volume that may hold part of a snapshot")
		}
	}
	f.wantCondition(appv1alpha1.DiskReasonRestoreFailed)
	if f.restoreJob() != nil {
		t.Fatal("the refused restore has a Job")
	}

	f.ask(snapshot, "2026-12-26T05:00:00Z")
	f.pass()
	f.endRestoreJob(batchv1.JobStatus{Succeeded: 1})
	if f.pass() {
		t.Fatal("a restore that succeeded still holds the service")
	}
}

// While the stopped service's pods go, no pass opens the snapshot: only the
// one before the stop and the one that creates the Job do.
func TestDiskRestoreOpensNothingWhileTheServiceStops(t *testing.T) {
	f := newDiskKeyFixture(t)
	key := f.bucket.put(t, backupTestWorkspace, "web")
	f.scalePods(1)
	f.ask(key, "2026-08-24T10:00:00Z")
	for range 4 {
		if !f.pass() || f.restoreJob() != nil || f.replicas() != 0 {
			t.Fatalf("restore Job %v and %d replicas with the service's pod still there", f.restoreJob() != nil, f.replicas())
		}
	}
	if reads := f.bucket.readsOf(key); reads != 1 {
		t.Fatalf("the snapshot was read %d times before the volume was free, want 1", reads)
	}
	f.scalePods(0)
	if !f.pass() || f.jobFileKey() != f.bucket.fileKey(t, key) {
		t.Fatal("the restore did not start once the volume was free")
	}
	if reads := f.bucket.readsOf(key); reads != 2 {
		t.Fatalf("the snapshot was read %d times, want 2", reads)
	}
}

// A Job never starts on the pass that stops the service, whose pods may have
// started since it looked, nor on a status from before the stop.
func TestDiskRestoreStartsOnceTheServiceIsSeenStopped(t *testing.T) {
	f := newDiskKeyFixture(t)
	f.ask(f.bucket.put(t, backupTestWorkspace, "web"), "2026-12-26T03:00:00Z")
	if !f.pass() || f.restoreJob() != nil || f.replicas() != 0 {
		t.Fatal("the pass that stops the service also started the restore")
	}
	var deployment appsv1.Deployment
	f.exists(&deployment, f.app.Namespace, f.app.Name)
	deployment.Generation = 2
	if err := f.cl.Update(t.Context(), &deployment); err != nil {
		t.Fatal(err)
	}
	if !f.pass() || f.restoreJob() != nil {
		t.Fatal("the restore started on the status of an earlier spec")
	}
	deployment.Status.ObservedGeneration = 2
	if err := f.cl.Status().Update(t.Context(), &deployment); err != nil {
		t.Fatal(err)
	}
	if !f.pass() || f.restoreJob() == nil {
		t.Fatal("the restore did not start once the service was stopped")
	}
}

// A store that does not answer, or does not know the key yet, is asked again
// for a while; the service runs on if it was running. Then the owner is told.
func TestDiskRestoreAsksTheStoreAgain(t *testing.T) {
	recently := time.Now().UTC().Format(time.RFC3339)
	f := newDiskKeyFixture(t)
	answers := false
	f.bucket.allows = func(string, string) bool { return answers }
	key := f.bucket.put(t, backupTestWorkspace, "web")
	f.ask(key, recently)
	if f.passTwice() || f.replicas() != 1 || f.app.Annotations[annotDiskRestoreFailed] != "" {
		t.Fatal("a store that did not answer stopped the service or ended the request")
	}
	answers = true
	f.pass() // stops the service
	answers = false
	if !f.passTwice() || f.restoreJob() != nil || f.app.Annotations[annotDiskRestoreFailed] != "" {
		t.Fatal("the stopped service was started again, or the request ended")
	}
	f.wantCondition(appv1alpha1.DiskReasonRestorePending)
	answers = true
	if !f.pass() || f.jobFileKey() != f.bucket.fileKey(t, key) {
		t.Fatal("the restore did not start once the store answered")
	}

	f = newDiskKeyFixture(t)
	f.bucket.allows = func(string, string) bool { return false }
	f.ask(key, time.Now().Add(-2*diskSnapshotOpenPatience).UTC().Format(time.RFC3339))
	if f.pass() || !f.app.DiskRestoreRefused() || f.replicas() != 1 {
		t.Fatal("a store that never answers does not end the request")
	}
	f.ask(disksnapshot.DiskPrefix(backupTestWorkspace, "web")+"2020-01-01T02:00:00Z"+disksnapshot.SnapshotSuffix, recently)
	f.bucket.allows = nil
	if f.pass() || !f.app.DiskRestoreRefused() {
		t.Fatal("a snapshot that is not there is asked for again")
	}
}

// A workspace's own key is not told that an object is gone, only refused it. A
// snapshot that retention took is still refused at once, whether it went before
// the service was stopped or after.
func TestDiskRestoreOfAPrunedSnapshotIsNotRetried(t *testing.T) {
	for name, stopped := range map[string]bool{"before the stop": false, "after the stop": true} {
		t.Run(name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			f.bucket.hidesAbsent = true
			key := f.bucket.put(t, backupTestWorkspace, "web")
			f.ask(key, time.Now().UTC().Format(time.RFC3339))
			if stopped && (!f.pass() || f.replicas() != 0) {
				t.Fatal("the restore did not stop the service")
			}
			f.bucket.remove(key)
			if f.pass() || !f.app.DiskRestoreRefused() || f.restoreJob() != nil {
				t.Fatalf("a snapshot that is gone was not refused at once: %v", f.app.Annotations)
			}
		})
	}
}

// An operator that stops between creating the Job and its Secret writes the
// Secret on a later pass, and a key left by an earlier restore is replaced.
func TestDiskRestoreJobGetsItsKeyOnALaterPass(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(f *diskKeyFixture, secret *corev1.Secret) error
	}{
		{"missing", func(f *diskKeyFixture, secret *corev1.Secret) error { return f.cl.Delete(f.t.Context(), secret) }},
		{"an earlier Job's", func(f *diskKeyFixture, secret *corev1.Secret) error {
			secret.OwnerReferences[0].UID = "an-earlier-job"
			secret.Data[diskFileKeyKey] = []byte("stale")
			return f.cl.Update(f.t.Context(), secret)
		}},
		{"empty", func(f *diskKeyFixture, secret *corev1.Secret) error {
			secret.Data = nil
			return f.cl.Update(f.t.Context(), secret)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDiskKeyFixture(t)
			snapshot := f.bucket.put(t, f.app.Namespace, f.app.Name)
			f.ask(snapshot, "2026-12-26T03:00:00Z")
			f.passTwice()
			var secret corev1.Secret
			if !f.exists(&secret, f.app.Namespace, diskRestoreKeyName(f.app.Name)) {
				t.Fatal("the restore Job has no key")
			}
			if err := tc.spoil(f, &secret); err != nil {
				t.Fatal(err)
			}
			if !f.pass() {
				t.Fatal("the running restore does not hold the service")
			}
			if got, want := f.jobFileKey(), f.bucket.fileKey(t, snapshot); got != want {
				t.Fatal("the restore Job was not given its snapshot's key again")
			}
			reads := f.bucket.readsOf(snapshot)
			f.pass()
			if f.bucket.readsOf(snapshot) != reads {
				t.Error("a Job that has its key had its snapshot opened again")
			}
		})
	}

	t.Run("a new Job never starts with an earlier restore's", func(t *testing.T) {
		f := newDiskKeyFixture(t)
		putSecret(t, f.cl, f.app.Namespace, diskRestoreKeyName(f.app.Name), map[string][]byte{diskFileKeyKey: []byte("stale")})
		snapshot := f.bucket.put(t, f.app.Namespace, f.app.Name)
		f.ask(snapshot, "2026-12-26T03:00:00Z")
		f.passTwice()
		if got, want := f.jobFileKey(), f.bucket.fileKey(t, snapshot); got != want {
			t.Fatal("the restore Job reads an earlier restore's key")
		}
	})
}

// The private key's copy that earlier operators put in an App's namespace goes,
// but not from under a restore Job of theirs that still reads it, and not from
// the namespace such an operator copies it from.
func TestDiskPrivateKeyCopyIsDeletedOnceNoJobReadsIt(t *testing.T) {
	f := newDiskKeyFixture(t)
	ctx, name := t.Context(), f.r.DiskSnapshots.AgeSecret
	for _, namespace := range []string{f.app.Namespace, "default"} {
		putSecret(t, f.cl, namespace, name, map[string][]byte{diskAgePrivateKeyKey: []byte("fixture")})
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "dskrst-api", Namespace: f.app.Namespace}}
	job.Spec.Template.Spec.Containers = []corev1.Container{{Name: "snapshot", Env: []corev1.EnvVar{{
		Name: "AGE_PRIVATE_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: name}, Key: diskAgePrivateKeyKey,
		}},
	}}}}
	if err := f.cl.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := f.r.retireDiskPrivateKeyCopy(ctx, f.app); err != nil {
		t.Fatal(err)
	}
	if !f.exists(&corev1.Secret{}, f.app.Namespace, name) {
		t.Fatal("the copy went while a restore Job still reads it")
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := f.cl.Status().Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := f.r.retireDiskPrivateKeyCopy(ctx, f.app); err != nil {
		t.Fatal(err)
	}
	if f.exists(&corev1.Secret{}, f.app.Namespace, name) {
		t.Fatal("the copy is still in the App's namespace")
	}
	f.app.Namespace = "default"
	if err := f.r.retireDiskPrivateKeyCopy(ctx, f.app); err != nil {
		t.Fatal(err)
	}
	if !f.exists(&corev1.Secret{}, "default", name) || !f.exists(&corev1.Secret{}, f.r.DiskSnapshots.AgeNamespace, name) {
		t.Fatal("the source namespace's own private key was deleted")
	}
}

// requireDiskKeys turns BEX_DISK_SNAPSHOT_KEYS=workspace on.
func (f *diskKeyFixture) requireDiskKeys() *TenantBackupCredentials {
	f.r.DiskSnapshotKeys = &TenantBackupCredentials{Client: f.cl, Apps: f.cl, DiskSecret: f.r.DiskSnapshots.S3Secret}
	return f.r.DiskSnapshotKeys
}

// mint gives the App's workspace a snapshot key of its own, as the minter does
// into the Secret the projection left for it.
func (f *diskKeyFixture) mint() {
	f.t.Helper()
	secrets, err := f.r.DiskSnapshotKeys.projectedSecrets(f.t.Context(), f.app.Namespace, []string{f.r.DiskSnapshots.S3Secret})
	if err != nil || len(secrets) != 1 {
		f.t.Fatalf("the minter finds %d Secrets to mint into (%v), want 1", len(secrets), err)
	}
	if err := f.r.DiskSnapshotKeys.projectKey(f.t.Context(), backupIAMUser{name: backupJobsUser(f.app.Namespace), secrets: secrets}, "own", "own-secret", "", false); err != nil {
		f.t.Fatal(err)
	}
}

// s3Key is the key id in namespace's snapshot Secret, or "".
func (f *diskKeyFixture) s3Key(namespace string) string {
	f.t.Helper()
	var secret corev1.Secret
	f.exists(&secret, namespace, f.r.DiskSnapshots.S3Secret)
	return string(secret.Data[backupAccessKey])
}

// With workspace keys required, a disk's snapshots wait for the workspace's own
// key: the shared one is copied nowhere, and the wait is said, asked about and
// come back to.
func TestDiskBackupWaitsForTheWorkspacesOwnKey(t *testing.T) {
	f := newDiskKeyFixture(t)
	minter := f.requireDiskKeys()
	cronKey := diskBackupName(f.app.Name)
	f.pass()
	f.wantCondition(appv1alpha1.DiskReasonSnapshotCredentialUnavailable)
	if f.exists(&batchv1.CronJob{}, f.app.Namespace, cronKey) {
		t.Fatal("snapshots are scheduled with no key to sign them")
	}
	if got := f.s3Key(f.app.Namespace); got != "" {
		t.Fatalf("the workspace's Secret holds %q before its key is minted", got)
	}
	select {
	case workspace := <-minter.kickQueue():
		if workspace != f.app.Namespace {
			t.Fatalf("the minter was asked for %s's key", workspace)
		}
	default:
		t.Fatal("the minter was not asked for the key")
	}
	if f.r.diskKeyWait(f.app) == 0 {
		t.Error("nothing brings a parked App back for its key")
	}

	f.mint()
	f.app.Status.Conditions = nil
	f.pass()
	if !f.exists(&batchv1.CronJob{}, f.app.Namespace, cronKey) {
		t.Fatal("no snapshots are scheduled with the workspace's own key")
	}
	if got := f.s3Key(f.app.Namespace); got != "own" {
		t.Fatalf("the workspace's Secret holds %q, want its own key", got)
	}
	if f.r.diskKeyWait(f.app) != 0 {
		t.Error("an App whose disk has its key is still polled for it")
	}

	// Back to the shared credential: nothing maintains the workspace's own now.
	f.r.DiskSnapshotKeys = nil
	f.pass()
	var secret corev1.Secret
	f.exists(&secret, f.app.Namespace, f.r.DiskSnapshots.S3Secret)
	if string(secret.Data[backupAccessKey]) != "shared" || secret.Annotations[tenantBackupOwner] != "" {
		t.Fatalf("with the switch off the Secret holds %q for %q", secret.Data[backupAccessKey], secret.Annotations[tenantBackupOwner])
	}
}

// The schedule from before the switch goes on with the credential it has until
// the minter replaces it.
func TestDiskBackupKeepsItsScheduleUntilTheKeyIsReplaced(t *testing.T) {
	f := newDiskKeyFixture(t)
	f.pass()
	if got := f.s3Key(f.app.Namespace); got != "shared" {
		t.Fatalf("with the switch off the Secret holds %q", got)
	}
	f.requireDiskKeys()
	f.pass()
	if !f.exists(&batchv1.CronJob{}, f.app.Namespace, diskBackupName(f.app.Name)) {
		t.Fatal("turning the switch on dropped the nightly schedule")
	}
	f.mint()
	f.pass()
	if got := f.s3Key(f.app.Namespace); got != "own" {
		t.Fatalf("the Secret holds %q, want the workspace's own key", got)
	}
}

// The minter makes keys for workspaces' namespaces alone. In any other, a disk
// takes no snapshots and is not given the shared key instead.
func TestDiskWithoutAWorkspaceNamespaceGetsNoSharedKey(t *testing.T) {
	f := newDiskKeyFixture(t)
	f.requireDiskKeys()
	f.app = diskKeyApp("web", "team-apps")
	if err := f.cl.Create(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	f.pass()
	f.wantCondition(appv1alpha1.DiskReasonSnapshotCredentialUnavailable)
	if f.exists(&corev1.Secret{}, "team-apps", f.r.DiskSnapshots.S3Secret) || f.exists(&batchv1.CronJob{}, "team-apps", diskBackupName("web")) {
		t.Fatal("a namespace no key can be minted for was given a credential or a schedule")
	}
	if _, err := f.r.prepareDiskSnapshotPurge(t.Context(), f.app); err == nil {
		t.Fatal("its purge reports no error")
	}
	putSecret(t, f.cl, "team-apps", f.r.DiskSnapshots.S3Secret, map[string][]byte{backupAccessKey: []byte("shared"), backupSecretKey: []byte("shared-secret")})
	if ready, err := f.r.prepareDiskSnapshotPurge(t.Context(), f.app); err != nil || !ready {
		t.Fatalf("its purge does not use the credential it still has: %v, %v", ready, err)
	}
}

// A restore asked for before the workspace has its key waits for it with the
// service running, and is not counted as failed.
func TestDiskRestoreWaitsForTheWorkspacesOwnKey(t *testing.T) {
	f := newDiskKeyFixture(t)
	f.requireDiskKeys()
	f.bucket.allows = func(accessKey, _ string) bool { return accessKey == "own" }
	snapshot := f.bucket.put(t, f.app.Namespace, f.app.Name)
	f.ask(snapshot, "2026-12-26T03:00:00Z")
	if f.pass() || f.app.Annotations[annotDiskRestoreFailed] != "" || f.replicas() != 1 {
		t.Fatal("a restore waiting for its key stopped the service or was recorded as failed")
	}
	f.wantCondition(appv1alpha1.DiskReasonSnapshotCredentialUnavailable)
	f.mint()
	if !f.passTwice() || f.restoreJob() == nil {
		t.Fatal("the restore did not start with the workspace's own key")
	}
}

// The Job that deletes a disk's snapshots signs with the workspace's own key
// too. The key goes with the workspace's last disk, and not before.
func TestDiskPurgeUsesAndReleasesTheWorkspacesOwnKey(t *testing.T) {
	f := newDiskKeyFixture(t)
	ctx := t.Context()
	f.requireDiskKeys()
	other := diskKeyApp("api", f.app.Namespace)
	if err := f.cl.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	purge := func(app *appv1alpha1.App) {
		t.Helper()
		app.Spec.Disk = nil
		if err := f.cl.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		job := &batchv1.Job{}
		for range 5 {
			done, err := f.r.reconcileDiskSnapshotCleanup(ctx, app)
			if err != nil {
				t.Fatal(err)
			}
			if done {
				if err := f.r.patchAppMeta(ctx, app, clearDiskSnapshotMarkers); err != nil {
					t.Fatal(err)
				}
				return
			}
			if !f.exists(job, app.Namespace, diskPurgeName(app)) {
				if disk := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady); disk != nil &&
					disk.Reason == appv1alpha1.DiskReasonSnapshotCredentialUnavailable {
					f.mint()
				}
				continue
			}
			if f.s3Key(app.Namespace) != "own" {
				t.Fatalf("the purge Job started with %q", f.s3Key(app.Namespace))
			}
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			job.Status.Succeeded = 1
			if err := f.cl.Status().Update(ctx, job); err != nil && !apierrors.IsNotFound(err) {
				t.Fatal(err)
			}
		}
		t.Fatal("the purge never finished")
	}
	purge(f.app)
	if f.s3Key(f.app.Namespace) != "own" {
		t.Fatal("the key went with a disk while the workspace has another")
	}
	// A disk that is purged at the same moment has not cleared its marks yet.
	going := diskKeyApp("cache", f.app.Namespace)
	going.Spec.Disk = nil
	going.Annotations[annotDiskSnapshots], going.Annotations[annotDiskPurgeComplete] = string(going.UID), string(going.UID)
	if err := f.cl.Create(ctx, going); err != nil {
		t.Fatal(err)
	}
	purge(other)
	if f.exists(&corev1.Secret{}, f.app.Namespace, f.r.DiskSnapshots.S3Secret) {
		t.Fatal("the key outlived the workspace's last disk")
	}
	if f.s3Key("default") != "shared" {
		t.Fatal("the shared credential's source is gone")
	}
}
