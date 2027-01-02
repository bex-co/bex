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
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/prometheus/client_golang/prometheus/testutil"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	backupTestWorkspace = "tea-00000000000000000001"
	backupTestPolicy    = "arn:aws:iam::123456789012:policy/bex-tenant-backup"
	backupTestJobsUser  = "ea-00000000000000000001"
	backupTestJobs      = "arn:aws:iam::123456789012:policy/bex-tenant-backup-jobs"
)

// backupTestIAM is one IAM user, by default the workspace's Postgres one.
type backupTestIAM struct {
	t       *testing.T
	arn     string // the one policy it may hold; "" is backupTestPolicy
	keyName string // what its key ids begin with; "" is test-key
	now     time.Time
	user    bool
	created int
	policy  bool
	keys    map[string]time.Time
	// The minter's own goroutine calls Do in TestMinterKickMintsImmediately.
	mu      sync.Mutex
	actions []string
}

// backupTestAccount is every IAM user of a workspace, by name.
type backupTestAccount map[string]*backupTestIAM

func (a backupTestAccount) Do(request *http.Request) (*http.Response, error) {
	data, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	query, err := url.ParseQuery(string(data))
	if err != nil {
		return nil, err
	}
	if query.Get("Action") == "ListUsers" {
		var list strings.Builder
		for name, user := range a {
			if user.user {
				fmt.Fprintf(&list, "<member><UserName>%s</UserName></member>", name)
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
			"<ListUsersResponse><ListUsersResult><Users>" + list.String() + "</Users></ListUsersResult></ListUsersResponse>"))}, nil
	}
	user := a[query.Get("UserName")]
	if user == nil {
		return nil, fmt.Errorf("%s of an unexpected IAM user %q", query.Get("Action"), query.Get("UserName"))
	}
	request.Body = io.NopCloser(bytes.NewReader(data))
	return user.Do(request)
}

// called reports how many requests for action IAM has served.
func (s *backupTestIAM) called(action string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, served := range s.actions {
		if served == action {
			count++
		}
	}
	return count
}

func (s *backupTestIAM) Do(request *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	query, err := url.ParseQuery(string(data))
	if err != nil {
		return nil, err
	}
	arn, keyName := cmp.Or(s.arn, backupTestPolicy), cmp.Or(s.keyName, "test-key")
	action := query.Get("Action")
	s.actions = append(s.actions, action)
	result, status := "", http.StatusOK
	switch action {
	case "ListAccessKeys":
		if !s.user {
			return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader("<ErrorResponse><Error><Type>Sender</Type><Code>NoSuchEntity</Code><Message>missing user</Message></Error></ErrorResponse>"))}, nil
		}
		var list strings.Builder
		for id, date := range s.keys {
			fmt.Fprintf(&list, "<member><AccessKeyId>%s</AccessKeyId><Status>Active</Status><CreateDate>%s</CreateDate></member>", id, date.Format(time.RFC3339))
		}
		result = "<AccessKeyMetadata>" + list.String() + "</AccessKeyMetadata>"
	case "CreateUser":
		s.user = true
	case "ListAttachedUserPolicies":
		if s.policy {
			result = "<AttachedPolicies><member><PolicyArn>" + arn + "</PolicyArn></member></AttachedPolicies>"
		}
	case "AttachUserPolicy":
		if query.Get("PolicyArn") != arn {
			return nil, fmt.Errorf("unexpected attached policy %q", query.Get("PolicyArn"))
		}
		s.policy = true
	case "CreateAccessKey":
		if len(s.keys) >= 2 {
			return nil, fmt.Errorf("attempted a third IAM access key")
		}
		s.created++
		id := fmt.Sprintf("%s-%d", keyName, s.created)
		s.keys[id] = s.now
		result = "<AccessKey><AccessKeyId>" + id + "</AccessKeyId><SecretAccessKey>fixture-secret-" + id + "</SecretAccessKey></AccessKey>"
	case "DeleteAccessKey":
		delete(s.keys, query.Get("AccessKeyId"))
	case "ListUsers":
		if s.user {
			result = "<Users><member><UserName>" + backupTestWorkspace + "</UserName></member></Users>"
		}
	case "DetachUserPolicy":
		s.policy = false
	case "DeleteUser":
		if len(s.keys) != 0 || s.policy {
			return nil, fmt.Errorf("IAM user deleted before its keys and policy")
		}
		s.user = false
	default:
		s.t.Errorf("unexpected IAM action %q", action)
		status = http.StatusBadRequest
	}
	xml := "<" + action + "Response><" + action + "Result>" + result + "</" + action + "Result></" + action + "Response>"
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(xml))}, nil
}

func TestTenantBackupIAMMintRotateAndRetire(t *testing.T) {
	ctx := context.Background()
	scheme := datastoreSecretScheme(t)
	backupListGVK := cnpgBackupGVK.GroupVersion().WithKind("BackupList")
	scheme.AddKnownTypeWithName(backupListGVK, &unstructured.UnstructuredList{})
	scheme.AddKnownTypeWithName(cnpgBackupGVK, &unstructured.Unstructured{})
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: backupTestWorkspace}}
	names := []string{"postgres-backups", "keyvalue-backups"}
	objects := make([]client.Object, 0, 1+len(names))
	objects = append(objects, namespace)
	for _, name := range names {
		objects = append(objects, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Namespace: backupTestWorkspace, Name: name,
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
		}, Data: map[string][]byte{backupAccessKey: []byte("fallback"), backupSecretKey: []byte("fixture")}})
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	manager := &TenantBackupCredentials{Client: cl, PostgresSecret: names[0], KeyValueSecret: names[1]}
	start := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	store := &backupTestIAM{t: t, keys: make(map[string]time.Time)}
	identity := iam.New(iam.Options{Region: "us-east-1", BaseEndpoint: aws.String("https://iam.example.test"),
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", ""), HTTPClient: store})
	reconcile := func(when time.Time) {
		t.Helper()
		store.now = when
		if err := manager.reconcileWorkspace(ctx, identity, tenantBackupPolicies{postgres: backupTestPolicy}, backupTestWorkspace, names, when); err != nil {
			t.Fatal(err)
		}
	}
	assertKeys := func(wantID string, count int) {
		t.Helper()
		if len(store.keys) != count {
			t.Fatalf("IAM has %d keys, want %d", len(store.keys), count)
		}
		for _, name := range names {
			var target corev1.Secret
			if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: name}, &target); err != nil {
				t.Fatal(err)
			}
			if string(target.Data[backupAccessKey]) != wantID ||
				target.Annotations[tenantBackupOwner] != backupTestWorkspace {
				t.Fatalf("projected backup identity did not converge on %s", name)
			}
		}
	}

	reconcile(start)
	assertKeys("test-key-1", 1)
	reconcile(start.Add(time.Minute))
	assertKeys("test-key-1", 1)
	rotation := start.Add(tenantBackupRotation)
	reconcile(rotation)
	assertKeys("test-key-2", 2)
	reconcile(rotation.Add(30 * time.Minute))
	assertKeys("test-key-2", 2)

	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	backup.SetNamespace(backupTestWorkspace)
	backup.SetName("running-backup")
	if err := unstructured.SetNestedField(backup.Object, "running", "status", "phase"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(ctx, backup); err != nil {
		t.Fatal(err)
	}
	reconcile(rotation.Add(tenantBackupOverlap))
	assertKeys("test-key-2", 2)
	if err := cl.Delete(ctx, backup); err != nil {
		t.Fatal(err)
	}
	reconcile(rotation.Add(2 * tenantBackupOverlap))
	assertKeys("test-key-2", 1)

	nextRotation := rotation.Add(tenantBackupRotation)
	reconcile(nextRotation)
	assertKeys("test-key-3", 2)
	if err := cl.Get(ctx, client.ObjectKeyFromObject(namespace), namespace); err != nil {
		t.Fatal(err)
	}
	namespace.Annotations = map[string]string{tenantBackupRotate: "fixture-request"}
	if err := cl.Update(ctx, namespace); err != nil {
		t.Fatal(err)
	}
	reconcile(nextRotation.Add(time.Minute))
	assertKeys("test-key-4", 1)
	if err := manager.removeOrphanUsers(ctx, identity, tenantBackupPolicies{postgres: backupTestPolicy}, nil); err != nil {
		t.Fatal(err)
	}
	assertKeys("test-key-4", 1)
	for _, object := range objects[1:] {
		if err := cl.Delete(ctx, object); err != nil {
			t.Fatal(err)
		}
	}
	if err := manager.removeOrphanUsers(ctx, identity, tenantBackupPolicies{postgres: backupTestPolicy}, nil); err != nil {
		t.Fatal(err)
	}
	if store.user || len(store.keys) != 0 {
		t.Fatal("orphan workspace IAM identity still exists after its backup projections are gone")
	}
}

// A user that no longer serves a workspace stays while a Secret still holds its
// key: another user's that could not be minted must not end the backups.
func TestMinterKeepsAUserWhoseKeyASecretHolds(t *testing.T) {
	ctx := t.Context()
	minter, cl, _ := diskMinter(t, diskMinterNamespace(), diskKeyApp("web", backupTestWorkspace))
	postgres := &backupTestIAM{t: t, now: time.Now(), keys: make(map[string]time.Time)}
	account := backupTestAccount{backupTestWorkspace: postgres} // it refuses every jobs user
	minter.iamHTTP = account
	if err := minter.reconcile(ctx, time.Now(), true, nil); err != nil {
		t.Fatal(err)
	}
	identity, policies, err := minter.minterIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	policies.jobs = backupTestJobs
	desired := map[string][]string{backupTestWorkspace: {minter.DiskSecret}}
	if err := minter.removeOrphanUsers(ctx, identity, policies, desired); err != nil {
		t.Fatal(err)
	}
	if !postgres.user || len(postgres.keys) != 1 {
		t.Fatal("the key a Secret still holds was deleted")
	}
	var secret corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: minter.DiskSecret}, &secret); err != nil {
		t.Fatal(err)
	}
	secret.Annotations[tenantBackupUser] = backupTestJobsUser + "/jobs-1"
	if err := cl.Update(ctx, &secret); err != nil {
		t.Fatal(err)
	}
	if err := minter.removeOrphanUsers(ctx, identity, policies, desired); err != nil {
		t.Fatal(err)
	}
	if postgres.user {
		t.Fatal("a user that serves nothing and whose key nothing holds is still there")
	}
}

// TestMinterKeepsThePostgresKeyOutOfTheJobsSecrets: once the minter Secret
// names the jobs policy, only the Postgres Secret holds the key of the
// workspace's Postgres user. Until then one key serves every Secret, and
// without the policy again one does once more.
func TestMinterKeepsThePostgresKeyOutOfTheJobsSecrets(t *testing.T) {
	ctx := t.Context()
	app := diskKeyApp("web", backupTestWorkspace)
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: backupTestWorkspace}}
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-a", Namespace: backupTestWorkspace}}
	namespace := diskMinterNamespace()
	projected := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: backupTestWorkspace, Name: name,
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount}}}
	}
	minter, cl, _ := diskMinter(t, namespace, app, db, kv, projected("postgres-s3"), projected("keyvalue-s3"), projected(TenantExportSecretName))
	minter.PostgresSecret, minter.KeyValueSecret = "postgres-s3", "keyvalue-s3"
	postgres := &backupTestIAM{t: t, keyName: "postgres", keys: make(map[string]time.Time)}
	jobs := &backupTestIAM{t: t, keyName: "jobs", arn: backupTestJobs, keys: make(map[string]time.Time)}
	minter.iamHTTP = backupTestAccount{backupTestWorkspace: postgres, backupTestJobsUser: jobs}

	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	pass := func(after time.Duration, postgresKey, jobsUser, jobsKey string) {
		t.Helper()
		now = now.Add(after)
		postgres.now, jobs.now = now, now
		if err := minter.reconcile(ctx, now, true, nil); err != nil {
			t.Fatal(err)
		}
		for _, name := range minter.secretNames() {
			user, key := jobsUser, jobsKey
			if name == minter.PostgresSecret {
				user, key = backupTestWorkspace, postgresKey
			}
			var secret corev1.Secret
			if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: name}, &secret); err != nil {
				t.Fatal(err)
			}
			if got := string(secret.Data[backupAccessKey]); got != key || secret.Annotations[tenantBackupUser] != user+"/"+key ||
				secret.Annotations[tenantBackupOwner] != backupTestWorkspace {
				t.Errorf("%s holds %s of %q, want %s of %q", name, got, secret.Annotations[tenantBackupUser], key, user)
			}
		}
	}
	setJobsPolicy := func(arn string) {
		t.Helper()
		var secret corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "bex-system", Name: tenantBackupMinterName}, &secret); err != nil {
			t.Fatal(err)
		}
		if secret.Data[minterJobsPolicyKey] = []byte(arn); arn == "" {
			delete(secret.Data, minterJobsPolicyKey)
		}
		if err := cl.Update(ctx, &secret); err != nil {
			t.Fatal(err)
		}
	}
	keyCounts := func(wantPostgres, wantJobs int) {
		t.Helper()
		if len(postgres.keys) != wantPostgres || len(jobs.keys) != wantJobs {
			t.Errorf("IAM has %d Postgres and %d jobs keys, want %d and %d", len(postgres.keys), len(jobs.keys), wantPostgres, wantJobs)
		}
	}

	pass(0, "postgres-1", backupTestWorkspace, "postgres-1")
	setJobsPolicy(backupTestJobs)
	pass(time.Minute, "postgres-1", backupTestJobsUser, "jobs-1")
	keyCounts(1, 1)

	// Each user's key is rotated, and its predecessor deleted, on its own.
	pass(tenantBackupRotation, "postgres-2", backupTestJobsUser, "jobs-2")
	keyCounts(2, 2)
	pass(tenantBackupOverlap, "postgres-2", backupTestJobsUser, "jobs-2")
	keyCounts(1, 1)
	if err := cl.Get(ctx, client.ObjectKeyFromObject(namespace), namespace); err != nil {
		t.Fatal(err)
	}
	namespace.Annotations = map[string]string{tenantBackupRotate: "fixture-request"}
	if err := cl.Update(ctx, namespace); err != nil {
		t.Fatal(err)
	}
	pass(time.Minute, "postgres-3", backupTestJobsUser, "jobs-3")
	keyCounts(1, 1)

	// The way back: one key for all, and a user the minter may no longer
	// touch is left for the next split.
	setJobsPolicy("")
	pass(time.Minute, "postgres-3", backupTestWorkspace, "postgres-3")
	setJobsPolicy(backupTestJobs)
	pass(time.Minute, "postgres-3", backupTestJobsUser, "jobs-4")
	keyCounts(1, 1)

	// A user goes with the last thing it serves, the Postgres one while the
	// workspace still has a Key Value and a disk.
	retire := func(wantPostgres, wantJobs bool, objects ...client.Object) {
		t.Helper()
		for _, object := range objects {
			if err := cl.Delete(ctx, object); err != nil {
				t.Fatal(err)
			}
		}
		if err := minter.reconcile(ctx, now, true, nil); err != nil {
			t.Fatal(err)
		}
		if postgres.user != wantPostgres || jobs.user != wantJobs {
			t.Errorf("the Postgres user is there: %t, want %t; the jobs user: %t, want %t", postgres.user, wantPostgres, jobs.user, wantJobs)
		}
	}
	retire(false, true, db, projected("postgres-s3"), projected(TenantExportSecretName))
	retire(false, false, app, kv, projected("disk-s3"), projected("keyvalue-s3"))
}

// within polls done every few milliseconds until it holds or timeout passes.
func within(t *testing.T, timeout time.Duration, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not within %s: %s", timeout, what)
		}
	}
}

// TestMinterKickMintsImmediately: a datastore waiting for its workspace's key
// gets it from the kick its projection sends, seconds after asking, not from
// the minter's next pass a minute later.
func TestMinterKickMintsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const src, name = "default", "postgres-backups"
	cl := fake.NewClientBuilder().WithScheme(datastoreSecretScheme(t)).WithObjects(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: backupTestWorkspace}},
		&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-kick", Namespace: backupTestWorkspace}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "bex-system", Name: tenantBackupMinterName}, Data: map[string][]byte{
			"IAM_ENDPOINT": []byte("https://iam.wasabisys.com"), "POLICY_ARN": []byte(backupTestPolicy),
			backupAccessKey: []byte("minter"), backupSecretKey: []byte("fixture"),
		}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: src, Name: name}, Data: map[string][]byte{
			backupAccessKey: []byte("shared"), backupSecretKey: []byte("shared-secret"),
		}},
	).Build()
	store := &backupTestIAM{t: t, now: time.Now(), keys: make(map[string]time.Time)}
	minter := &TenantBackupCredentials{Client: cl, PostgresSecret: name, KeyValueSecret: "keyvalue-backups", iamHTTP: store}
	stopped := make(chan error, 1)
	go func() { stopped <- minter.Start(ctx) }()
	// The startup pass ends with its orphan sweep. Nothing is projected yet,
	// so it mints nothing, and the next pass is a minute away.
	within(t, 5*time.Second, "the startup pass", func() bool { return store.called("ListUsers") == 1 })
	if store.called("CreateAccessKey") != 0 {
		t.Fatal("the startup pass minted a key with nothing projected")
	}

	key, err := projectBackupCredentialScope(ctx, cl, src, backupTestWorkspace, name, minter)
	if err != nil || key != backupKeyPending {
		t.Fatalf("a new projection = %v, %v; want it pending", key, err)
	}
	var projected corev1.Secret
	within(t, 5*time.Second, "the kicked pass mints the workspace key", func() bool {
		if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: name}, &projected); err != nil {
			t.Fatal(err)
		}
		return string(projected.Data[backupAccessKey]) == "test-key-1"
	})
	if projected.Annotations[tenantBackupOwner] != backupTestWorkspace {
		t.Fatalf("minted key is not marked as %s's", backupTestWorkspace)
	}
	if key, err := projectBackupCredentialScope(ctx, cl, src, backupTestWorkspace, name, minter); err != nil || key != backupKeyWorkspace {
		t.Fatalf("after the kick the projection = %v, %v; want the workspace key", key, err)
	}
	if store.called("ListUsers") != 1 {
		t.Fatal("the key came from a full pass, not the kick")
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

// diskMinter is a minter of disk snapshot keys over objects, and the IAM it
// mints in.
func diskMinter(t *testing.T, objects ...client.Object) (*TenantBackupCredentials, client.Client, *backupTestIAM) {
	t.Helper()
	scheme := datastoreSecretScheme(t)
	scheme.AddKnownTypeWithName(cnpgBackupGVK.GroupVersion().WithKind("BackupList"), &unstructured.UnstructuredList{})
	scheme.AddKnownTypeWithName(cnpgBackupGVK, &unstructured.Unstructured{})
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append([]client.Object{
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "bex-system", Name: tenantBackupMinterName}, Data: map[string][]byte{
			"IAM_ENDPOINT": []byte("https://iam.wasabisys.com"), "POLICY_ARN": []byte(backupTestPolicy),
			backupAccessKey: []byte("minter"), backupSecretKey: []byte("fixture"),
		}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Namespace: backupTestWorkspace, Name: "disk-s3",
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
		}},
	}, objects...)...).WithStatusSubresource(&batchv1.Job{}).Build()
	store := &backupTestIAM{t: t, keys: make(map[string]time.Time)}
	return &TenantBackupCredentials{Client: cl, Apps: cl, DiskSecret: "disk-s3", iamHTTP: store}, cl, store
}

func diskMinterNamespace() *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: backupTestWorkspace}}
}

// A workspace whose only paid resource is a disk gets a key, and keeps it for
// as long as a snapshot of its disks is left to delete.
func TestMinterKeepsADiskWorkspacesKeyUntilItsSnapshotsAreGone(t *testing.T) {
	ctx := t.Context()
	app := diskKeyApp("web", backupTestWorkspace)
	app.Annotations[annotDiskSnapshots] = string(app.UID)
	minter, cl, store := diskMinter(t, diskMinterNamespace(), app)
	store.now = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	sweep := func() {
		t.Helper()
		if err := minter.reconcile(ctx, store.now, true, nil); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	var secret corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: "disk-s3"}, &secret); err != nil {
		t.Fatal(err)
	}
	if string(secret.Data[backupAccessKey]) != "test-key-1" || secret.Annotations[tenantBackupOwner] != backupTestWorkspace {
		t.Fatalf("the disk Secret holds %q for %q", secret.Data[backupAccessKey], secret.Annotations[tenantBackupOwner])
	}

	// The disk is detached and its credential deleted; its purge has not ended.
	app.Spec.Disk = nil
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, &secret); err != nil {
		t.Fatal(err)
	}
	sweep()
	if err := minter.removeOrphanUser(ctx, nil, backupTestWorkspace, backupIAMUser{name: backupTestWorkspace, policy: backupTestPolicy}); err != nil {
		t.Fatal(err)
	}
	if !store.user || len(store.keys) != 1 {
		t.Fatal("the key went before the disk's snapshots")
	}

	delete(app.Annotations, annotDiskSnapshots)
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	sweep()
	if store.user || len(store.keys) != 0 {
		t.Fatal("the workspace's IAM user outlived its last snapshot")
	}
}

// The key a rotation replaces stays valid for a disk Job that started with it.
func TestMinterRotationWaitsForARunningDiskJob(t *testing.T) {
	for _, component := range []string{diskBackupComponent, diskPurgeComponent} {
		t.Run(component, func(t *testing.T) {
			ctx := t.Context()
			job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
				Namespace: backupTestWorkspace, Name: "running", Labels: map[string]string{execution.LabelComponent: component},
			}}
			minter, cl, store := diskMinter(t, diskMinterNamespace(), diskKeyApp("web", backupTestWorkspace), job)
			start := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
			pass := func(now time.Time, keys int) {
				t.Helper()
				store.now = now
				if err := minter.reconcile(ctx, now, false, nil); err != nil {
					t.Fatal(err)
				}
				if len(store.keys) != keys {
					t.Fatalf("%s after the start: %d keys, want %d", now.Sub(start), len(store.keys), keys)
				}
			}
			pass(start, 1)
			rotation := start.Add(tenantBackupRotation)
			pass(rotation, 2)
			pass(rotation.Add(tenantBackupOverlap), 2)
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			if err := cl.Status().Update(ctx, job); err != nil {
				t.Fatal(err)
			}
			pass(rotation.Add(tenantBackupOverlap+time.Minute), 1)
		})
	}
}

// How long a disk's workspace waits for its key is measured from the first
// census that found it without one until the key is there.
func TestMinterMeasuresADisksWaitForItsKey(t *testing.T) {
	ctx := t.Context()
	minter, cl, store := diskMinter(t, diskKeyApp("web", backupTestWorkspace)) // no Namespace yet, so no key can be minted
	start := time.Now()
	store.now = start
	for _, after := range []time.Duration{0, 10 * time.Minute} {
		if err := minter.reconcile(ctx, start.Add(after), false, nil); err == nil {
			t.Fatal("a workspace that cannot be given a key reported no error")
		}
	}
	if got := minter.diskWaits.longest(start.Add(10 * time.Minute)); got != 10*time.Minute {
		t.Errorf("waited %s, want 10m", got)
	}
	if err := cl.Create(ctx, diskMinterNamespace()); err != nil {
		t.Fatal(err)
	}
	if err := minter.reconcile(ctx, start.Add(11*time.Minute), false, nil); err != nil {
		t.Fatal(err)
	}
	if got := minter.diskWaits.longest(start.Add(12 * time.Minute)); got != 0 {
		t.Errorf("waited %s once the key was there, want 0", got)
	}
	// Until the first pass over a disk has made its Secret, no Job needs the key.
	var secret corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: backupTestWorkspace, Name: minter.DiskSecret}, &secret); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, &secret); err != nil {
		t.Fatal(err)
	}
	for _, after := range []time.Duration{13 * time.Minute, 30 * time.Minute} {
		if err := minter.recordDiskWaits(ctx, map[string][]string{backupTestWorkspace: {minter.DiskSecret}}, start.Add(after)); err != nil {
			t.Fatal(err)
		}
	}
	if got := minter.diskWaits.longest(start.Add(30 * time.Minute)); got != 0 {
		t.Errorf("a disk that is not made yet waited %s, want 0", got)
	}
	if problems, err := testutil.CollectAndLint(tenantBackupMinterCollector{minter: minter}); err != nil || len(problems) != 0 {
		t.Errorf("metrics: %v, %v", problems, err)
	}
	if got := testutil.CollectAndCount(tenantBackupMinterCollector{minter: minter}); got != 2 {
		t.Errorf("a minter of disk keys exports %d metrics, want its readiness and the longest wait", got)
	}
}

// Without BEX_DISK_SNAPSHOT_KEYS the minter leaves disk Secrets alone.
func TestMinterLeavesDiskSecretsAloneByDefault(t *testing.T) {
	minter, _, store := diskMinter(t, diskMinterNamespace(), diskKeyApp("web", backupTestWorkspace))
	minter.DiskSecret, minter.Apps = "", nil
	for _, kicked := range []map[string]bool{nil, {backupTestWorkspace: true}} {
		if err := minter.reconcile(t.Context(), time.Now(), false, kicked); err != nil {
			t.Fatal(err)
		}
	}
	if store.created != 0 {
		t.Fatalf("the minter made %d keys for a disk", store.created)
	}
}

// TestTenantBackupMinterReadiness: the gauge behind TenantBackupMinterNotReady
// reads 1 only for a minter Secret that can mint.
func TestTenantBackupMinterReadiness(t *testing.T) {
	complete := map[string][]byte{
		"IAM_ENDPOINT": []byte("https://iam.wasabisys.com"), "POLICY_ARN": []byte(backupTestPolicy),
		backupAccessKey: []byte("minter"), backupSecretKey: []byte("fixture"),
	}
	for _, tc := range []struct {
		name string
		data map[string][]byte
		want float64
	}{
		{"missing", nil, 0},
		{"complete", complete, 1},
		{"no secret key", map[string][]byte{
			"IAM_ENDPOINT": complete["IAM_ENDPOINT"], "POLICY_ARN": complete["POLICY_ARN"], backupAccessKey: complete[backupAccessKey],
		}, 0},
		{"another IAM endpoint", map[string][]byte{
			"IAM_ENDPOINT": []byte("https://iam.example.test"), "POLICY_ARN": complete["POLICY_ARN"],
			backupAccessKey: complete[backupAccessKey], backupSecretKey: complete[backupSecretKey],
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			builder := fake.NewClientBuilder().WithScheme(datastoreSecretScheme(t))
			if tc.data != nil {
				builder = builder.WithObjects(&corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{Namespace: "bex-system", Name: tenantBackupMinterName}, Data: tc.data,
				})
			}
			collector := tenantBackupMinterCollector{minter: &TenantBackupCredentials{Client: builder.Build()}}
			if got := testutil.ToFloat64(collector); got != tc.want {
				t.Fatalf("bex_tenant_backup_minter_ready = %v, want %v", got, tc.want)
			}
		})
	}
}
