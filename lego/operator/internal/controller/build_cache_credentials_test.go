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
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	cacheKeyWorkspace = "tea-00000000000000000001"
	cacheKeyOther     = "tea-00000000000000000002"
	cacheKeyPolicy    = "arn:aws:iam::123456789012:policy/bex-build-cache-workspace"
)

// cacheKeyIAM is Wasabi IAM for many users, as the build-cache minter sees it.
type cacheKeyIAM struct {
	t       *testing.T
	now     time.Time
	created int
	users   map[string]*cacheKeyUser
	// failCreateUser refuses CreateUser, as IAM does when it is down.
	failCreateUser bool

	mu      sync.Mutex
	actions []string
}

type cacheKeyUser struct {
	policy bool
	keys   map[string]time.Time
}

func newCacheKeyIAM(t *testing.T) *cacheKeyIAM {
	return &cacheKeyIAM{t: t, users: make(map[string]*cacheKeyUser)}
}

func (s *cacheKeyIAM) served(action string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(s.actions), func(a string) bool { return a != action }))
}

// keys is the IAM keys of cacheKeyWorkspace's build-cache user.
func (s *cacheKeyIAM) keys() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.users["bc-"+cacheKeyWorkspace]; u != nil {
		return u.keys
	}
	return nil
}

func iamError(status int, code string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
		"<ErrorResponse><Error><Type>Sender</Type><Code>" + code + "</Code><Message>" + code + "</Message></Error></ErrorResponse>"))}
}

func (s *cacheKeyIAM) Do(request *http.Request) (*http.Response, error) {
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
	action, name := query.Get("Action"), query.Get("UserName")
	s.actions = append(s.actions, action)
	user := s.users[name]
	if user == nil && action != "CreateUser" && action != "ListUsers" {
		return iamError(http.StatusNotFound, "NoSuchEntity"), nil
	}
	result := ""
	switch action {
	case "CreateUser":
		if s.failCreateUser {
			return iamError(http.StatusServiceUnavailable, "ServiceFailure"), nil
		}
		s.users[name] = &cacheKeyUser{keys: make(map[string]time.Time)}
	case "ListAccessKeys":
		var list strings.Builder
		for id, date := range user.keys {
			fmt.Fprintf(&list, "<member><AccessKeyId>%s</AccessKeyId><Status>Active</Status><CreateDate>%s</CreateDate></member>", id, date.Format(time.RFC3339))
		}
		result = "<AccessKeyMetadata>" + list.String() + "</AccessKeyMetadata>"
	case "ListAttachedUserPolicies":
		if user.policy {
			result = "<AttachedPolicies><member><PolicyArn>" + cacheKeyPolicy + "</PolicyArn></member></AttachedPolicies>"
		}
	case "AttachUserPolicy":
		if query.Get("PolicyArn") != cacheKeyPolicy {
			return nil, fmt.Errorf("unexpected attached policy %q", query.Get("PolicyArn"))
		}
		user.policy = true
	case "CreateAccessKey":
		if len(user.keys) >= 2 {
			return nil, fmt.Errorf("attempted a third IAM access key for %s", name)
		}
		s.created++
		id := fmt.Sprintf("test-key-%d", s.created)
		user.keys[id] = s.now
		result = "<AccessKey><AccessKeyId>" + id + "</AccessKeyId><SecretAccessKey>fixture-secret-" + id +
			"</SecretAccessKey><CreateDate>" + s.now.Format(time.RFC3339) + "</CreateDate></AccessKey>"
	case "DeleteAccessKey":
		delete(user.keys, query.Get("AccessKeyId"))
	case "ListUsers":
		var list strings.Builder
		for name := range s.users {
			fmt.Fprintf(&list, "<member><UserName>%s</UserName></member>", name)
		}
		result = "<Users>" + list.String() + "</Users><IsTruncated>false</IsTruncated>"
	case "DetachUserPolicy":
		user.policy = false
	case "DeleteUser":
		if len(user.keys) != 0 || user.policy {
			return nil, fmt.Errorf("IAM user %s deleted before its keys and policy", name)
		}
		delete(s.users, name)
	default:
		s.t.Errorf("unexpected IAM action %q", action)
		return iamError(http.StatusBadRequest, "InvalidAction"), nil
	}
	xml := "<" + action + "Response><" + action + "Result>" + result + "</" + action + "Result></" + action + "Response>"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(xml))}, nil
}

func cacheKeyMinterSecret() *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "bex-system", Name: buildCacheMinterName}, Data: map[string][]byte{
		"IAM_ENDPOINT": []byte("https://iam.wasabisys.com"), "POLICY_ARN": []byte(cacheKeyPolicy),
		backupAccessKey: []byte("minter"), backupSecretKey: []byte("fixture"),
	}}
}

func cacheKeyApp(name, workspace, repo string) *appv1alpha1.App {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cmp.Or(workspace, "default"), UID: types.UID("uid-" + name)}}
	if workspace != "" {
		app.Labels = map[string]string{labelWorkspace: workspace}
	}
	app.Spec.Repo = repo
	return app
}

func cacheKeyMinter(t *testing.T, objects ...client.Object) (*BuildCacheCredentials, client.Client, *cacheKeyIAM) {
	t.Helper()
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(objects...).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	store := newCacheKeyIAM(t)
	return &BuildCacheCredentials{Apps: cl, Client: cl, Namespace: cacheTestBuildNamespace, iamHTTP: store}, cl, store
}

func cacheKeySecret(t *testing.T, cl client.Client, workspace string) *corev1.Secret {
	t.Helper()
	var secret corev1.Secret
	err := cl.Get(context.Background(), client.ObjectKey{Namespace: cacheTestBuildNamespace, Name: BuildCacheSecretName(workspace)}, &secret)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return &secret
}

// Every workspace with a source-built App gets a key of its own user, and
// only such a workspace: an image-backed App's workspace, and an App with no
// workspace, never build from source here. A key is rotated after 90 days,
// the one it replaces outlives any build that may hold it, and a workspace
// with no source-built App left loses its key, user and Secret.
func TestBuildCacheMinterMintsRotatesAndRetires(t *testing.T) {
	ctx := context.Background()
	source := cacheKeyApp("web", cacheKeyWorkspace, "https://github.com/bex-co/hello")
	image := cacheKeyApp("nginx", cacheKeyOther, "")
	unlabeled := cacheKeyApp("legacy", "", "https://github.com/bex-co/hello")
	minter, cl, store := cacheKeyMinter(t, cacheKeyMinterSecret(), source, image, unlabeled)
	start := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	pass := func(when time.Time, verify bool) {
		t.Helper()
		store.now = when
		if err := minter.reconcile(ctx, when, verify, nil); err != nil {
			t.Fatal(err)
		}
	}
	user := "bc-" + cacheKeyWorkspace

	pass(start, true)
	secret := cacheKeySecret(t, cl, cacheKeyWorkspace)
	if secret == nil || string(secret.Data[backupAccessKey]) != "test-key-1" || string(secret.Data[backupSecretKey]) != "fixture-secret-test-key-1" {
		t.Fatalf("workspace key Secret = %+v, want test-key-1", secret)
	}
	if secret.Labels[execution.LabelProtectedFromTenantMount] != execution.ProtectedFromTenantMount || secret.Labels[labelWorkspace] != cacheKeyWorkspace {
		t.Errorf("workspace key Secret labels = %v", secret.Labels)
	}
	if u := store.users[user]; u == nil || !u.policy {
		t.Fatalf("IAM user %s missing or without the workspace policy", user)
	}
	if len(store.users) != 1 || cacheKeySecret(t, cl, cacheKeyOther) != nil {
		t.Errorf("keys minted for workspaces with no source-built App: users %v", store.users)
	}

	// The minute's pass asks IAM nothing about a current key.
	before := store.served("ListAccessKeys")
	pass(start.Add(time.Minute), false)
	if store.served("ListAccessKeys") != before || store.served("CreateAccessKey") != 1 {
		t.Error("a pass over a current key called IAM")
	}

	// Rotation: a new key goes into the Secret, and the old stays valid for
	// longer than a build runs.
	rotation := start.Add(workspaceKeyRotation)
	pass(rotation, false)
	if got := string(cacheKeySecret(t, cl, cacheKeyWorkspace).Data[backupAccessKey]); got != "test-key-2" || len(store.keys()) != 2 {
		t.Fatalf("after rotation the Secret holds %s with %d IAM keys, want test-key-2 beside its predecessor", got, len(store.keys()))
	}
	pass(rotation.Add(workspaceKeyOverlap-time.Minute), true)
	if len(store.keys()) != 2 {
		t.Fatal("the replaced key was deleted while a build may still hold it")
	}
	pass(rotation.Add(workspaceKeyOverlap), true)
	if keys := store.keys(); len(keys) != 1 || keys["test-key-2"].IsZero() {
		t.Fatalf("after the overlap IAM holds %v, want test-key-2 alone", keys)
	}

	// The last source-built App leaves: key, user and Secret go.
	if err := cl.Delete(ctx, source); err != nil {
		t.Fatal(err)
	}
	pass(rotation.Add(2*workspaceKeyOverlap), true)
	if _, ok := store.users[user]; ok || cacheKeySecret(t, cl, cacheKeyWorkspace) != nil {
		t.Errorf("a workspace with no source-built App kept its build-cache key (user kept: %v)", ok)
	}
}

// A lost Secret is replaced with a fresh key, never by a third one, and the
// key it held stays valid for a build that may hold it.
func TestBuildCacheMinterReplacesALostSecret(t *testing.T) {
	ctx := context.Background()
	minter, cl, store := cacheKeyMinter(t, cacheKeyMinterSecret(), cacheKeyApp("web", cacheKeyWorkspace, "https://github.com/bex-co/hello"))
	start := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	for i, when := range []time.Time{start, start.Add(time.Hour), start.Add(2 * time.Hour)} {
		store.now = when
		if err := minter.reconcile(ctx, when, true, nil); err != nil {
			t.Fatal(err)
		}
		secret := cacheKeySecret(t, cl, cacheKeyWorkspace)
		if want := fmt.Sprintf("test-key-%d", i+1); string(secret.Data[backupAccessKey]) != want {
			t.Fatalf("pass %d: the Secret holds %s, want %s", i, secret.Data[backupAccessKey], want)
		}
		if err := cl.Delete(ctx, secret); err != nil {
			t.Fatal(err)
		}
	}
	if keys := store.keys(); len(keys) != 2 || !keys["test-key-1"].IsZero() {
		t.Errorf("IAM keys after three lost Secrets = %v, want the two newest", keys)
	}
}

// The sweep retires only workspace build-cache users: never a workspace's
// backup user, the provisioning script's probe users, or anything else.
func TestBuildCacheMinterSweepsOnlyItsOwnUsers(t *testing.T) {
	ctx := context.Background()
	minter, _, store := cacheKeyMinter(t, cacheKeyMinterSecret())
	for _, name := range []string{cacheKeyWorkspace, "bc-tea-zprobe-fixture", "bex-build-cache", "bex-build-cache-minter", "bc-" + cacheKeyOther} {
		store.users[name] = &cacheKeyUser{policy: name == "bc-"+cacheKeyOther, keys: map[string]time.Time{}}
	}
	store.users["bc-"+cacheKeyOther].keys["orphan"] = time.Now()
	if err := minter.reconcile(ctx, time.Now(), true, nil); err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{cacheKeyWorkspace, "bc-tea-zprobe-fixture", "bex-build-cache", "bex-build-cache-minter"} {
		if _, ok := store.users[kept]; !ok {
			t.Errorf("the sweep deleted %s, which is not a workspace build-cache user", kept)
		}
	}
	if _, ok := store.users["bc-"+cacheKeyOther]; ok {
		t.Error("the sweep kept a build-cache user whose workspace has no source-built App")
	}
}

// Without its Secret the minter touches nothing, and while IAM fails a
// workspace's wait for its key is measured until the key arrives.
func TestBuildCacheMinterWaitsAndMeasuresTheWait(t *testing.T) {
	ctx := context.Background()
	app := cacheKeyApp("web", cacheKeyWorkspace, "https://github.com/bex-co/hello")
	minter, cl, store := cacheKeyMinter(t, app)
	start := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	if err := minter.reconcile(ctx, start, true, nil); err != nil || len(store.actions) != 0 {
		t.Fatalf("a minter with no Secret: err %v, IAM calls %v", err, store.actions)
	}
	if err := cl.Create(ctx, cacheKeyMinterSecret()); err != nil {
		t.Fatal(err)
	}
	store.failCreateUser = true
	for _, after := range []time.Duration{0, 10 * time.Minute} {
		if err := minter.reconcile(ctx, start.Add(after), false, nil); err == nil {
			t.Fatal("a failing IAM reported no error")
		}
	}
	if got := minter.waits.longest(start.Add(10 * time.Minute)); got != 10*time.Minute {
		t.Errorf("pending = %s, want 10m since the first pass that found no key", got)
	}
	store.failCreateUser = false
	if err := minter.reconcile(ctx, start.Add(11*time.Minute), false, nil); err != nil {
		t.Fatal(err)
	}
	if got := minter.waits.longest(start.Add(11 * time.Minute)); got != 0 {
		t.Errorf("pending after the key arrived = %s, want 0", got)
	}
}

// A build that finds no key gets one minted at once, from the kick, not at
// the minter's next pass a minute later.
func TestBuildCacheMinterKickMintsImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	minter, cl, store := cacheKeyMinter(t, cacheKeyMinterSecret())
	store.now = time.Now()
	done := make(chan error, 1)
	go func() { done <- minter.Start(ctx) }()
	// The first pass, over no workspace, has run once it listed IAM users.
	deadline := time.Now().Add(10 * time.Second)
	for store.served("ListUsers") == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := cl.Create(ctx, cacheKeyApp("web", cacheKeyWorkspace, "https://github.com/bex-co/hello")); err != nil {
		t.Fatal(err)
	}
	minter.Kick(cacheKeyWorkspace)
	for cacheKeySecret(t, cl, cacheKeyWorkspace) == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if cacheKeySecret(t, cl, cacheKeyWorkspace) == nil {
		t.Fatal("a kicked workspace got no key within seconds")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestBuildCacheCredentialScopedToWorkspace: where workspaces hold their own
// keys, a build holds its own workspace's key and never the bucket-wide one;
// a workspace whose key is not minted yet builds uncached and asks for it;
// and App deletion's purge holds the workspace's key and names only the
// root that key reaches.
func TestBuildCacheCredentialScopedToWorkspace(t *testing.T) {
	ctx := context.Background()
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cacheTestBuildNamespace, Name: BuildCacheSecretName(cacheKeyWorkspace)},
		Data: map[string][]byte{backupAccessKey: []byte("ws-access"), backupSecretKey: []byte("ws-secret")}}
	deleting := cacheDeletionApp("cached")
	deleting.Labels[labelWorkspace] = cacheKeyWorkspace
	deleting.Namespace = cacheKeyWorkspace
	r, cl := cacheDeletionReconciler(t, deleting, key, cacheCredential())
	r.BuildCacheKeys = &BuildCacheCredentials{}

	store := r.buildCacheStore(ctx, cacheKeyApp("web", cacheKeyWorkspace, "https://github.com/bex-co/hello"), cl, cacheTestBuildNamespace)
	if store.Secret != BuildCacheSecretName(cacheKeyWorkspace) {
		t.Errorf("a build in %s holds %q, want its workspace's key", cacheKeyWorkspace, store.Secret)
	}
	for _, app := range []*appv1alpha1.App{
		cacheKeyApp("web", cacheKeyOther, "https://github.com/bex-co/hello"),
		cacheKeyApp("legacy", "", "https://github.com/bex-co/hello"),
	} {
		if store := r.buildCacheStore(ctx, app, cl, cacheTestBuildNamespace); store.Secret != "" || !store.Configured() {
			t.Errorf("a build in workspace %q holds %q, want none (uncached)", app.Labels[labelWorkspace], store.Secret)
		}
	}
	select {
	case kicked := <-r.BuildCacheKeys.kickQueue():
		if kicked != cacheKeyOther {
			t.Errorf("kicked %q, want the keyless workspace %q", kicked, cacheKeyOther)
		}
	default:
		t.Error("a build that found no key did not ask the minter for one")
	}

	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(deleting)}); err != nil {
		t.Fatal(err)
	}
	var job batchv1.Job
	if err := cl.Get(ctx, cachePurgeJobKey(deleting), &job); err != nil {
		t.Fatalf("purge Job not created: %v", err)
	}
	purge := job.Spec.Template.Spec.Containers[0]
	if ref := purge.EnvFrom[0].SecretRef; ref.Name != BuildCacheSecretName(cacheKeyWorkspace) {
		t.Errorf("purge holds %q, want the workspace's key", ref.Name)
	}
	if got := envValue(purge.Env, "BEX_CACHE_URI"); got != "s3://bex-build-cache/bc-"+cacheKeyWorkspace+"/uid-cached/" {
		t.Errorf("purge targets %q", got)
	}
	if got := envValue(purge.Env, "BEX_LEGACY_CACHE_URI"); got != "" {
		t.Errorf("a workspace-keyed purge names %q, which its key cannot reach", got)
	}
}

// Until workspaces hold their own keys, App deletion's purge holds the
// bucket-wide key and also removes the App's root from before them.
func TestBuildCachePurgeWithTheBucketWideKeyRemovesBothRoots(t *testing.T) {
	app := cacheDeletionApp("cached")
	r, cl := cacheDeletionReconciler(t, app, cacheCredential())
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(app)}); err != nil {
		t.Fatal(err)
	}
	var job batchv1.Job
	if err := cl.Get(context.Background(), cachePurgeJobKey(app), &job); err != nil {
		t.Fatal(err)
	}
	c := job.Spec.Template.Spec.Containers[0]
	if got := envValue(c.Env, "BEX_LEGACY_CACHE_URI"); got != "s3://bex-build-cache/tea-w1/uid-cached/" {
		t.Errorf("legacy purge URI = %q", got)
	}
	if c.EnvFrom[0].SecretRef.Name != cacheTestStore.Secret {
		t.Errorf("purge holds %q, want the bucket-wide key", c.EnvFrom[0].SecretRef.Name)
	}
}

// A workspace-keyed App deletion whose workspace has no key yet waits and
// asks for it, and one with no workspace is done at once: no workspace key
// ever cached it.
func TestWorkspaceKeyedPurgeWaitsForItsKey(t *testing.T) {
	ctx := context.Background()
	app := cacheDeletionApp("cached")
	app.Labels[labelWorkspace] = cacheKeyWorkspace
	app.Namespace = cacheKeyWorkspace
	r, cl := cacheDeletionReconciler(t, app, cacheCredential())
	r.BuildCacheKeys = &BuildCacheCredentials{}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(app)}); err == nil || !strings.Contains(err.Error(), "build cache") {
		t.Fatalf("deletion without the workspace key = %v, want a build-cache error", err)
	}
	if err := cl.Get(ctx, cachePurgeJobKey(app), &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("a purge Job was dispatched with no workspace key: %v", err)
	}
	if len(r.BuildCacheKeys.kickQueue()) != 1 {
		t.Error("the waiting deletion did not ask the minter for its key")
	}

	unlabeled := cacheDeletionApp("unlabeled")
	unlabeled.Labels = nil
	r, cl = cacheDeletionReconciler(t, unlabeled, cacheCredential())
	r.BuildCacheKeys = &BuildCacheCredentials{}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(unlabeled)}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(unlabeled), &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Errorf("an App no workspace key cached waited on a purge: %v", err)
	}
}
