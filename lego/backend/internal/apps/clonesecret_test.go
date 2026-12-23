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

package apps

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeCloneTokens is a stub CloneTokenSource. calls counts the deploy-path
// CloneToken only; grantCalls counts the read-path RepoGranted separately, so a
// test asserting how many tokens a deploy minted stays honest now that every
// service read also consults the same grant (w6/m99).
type fakeCloneTokens struct {
	token         string
	ok            bool
	noAccess      bool
	err           error
	calls         int
	grantCalls    int
	lastWorkspace string
	lastRepo      string
	validateErr   error
	validateCalls int
	// defaultBranch is the repository default ValidateRepo reports ("" = no
	// opinion, like a non-github.com host).
	defaultBranch string
	// repoID is the GitHub repository id ValidateRepo reports for a granted
	// repository (w10/m490); granted is what GrantedRepo answers.
	repoID  int64
	granted github.Repo
}

func (f *fakeCloneTokens) CloneToken(_ context.Context, workspaceID, repo string) (github.CloneGrant, error) {
	f.calls++
	f.lastWorkspace = workspaceID
	f.lastRepo = repo
	return github.CloneGrant{Token: f.token, Granted: f.ok, NoAccess: f.noAccess}, f.err
}

func (f *fakeCloneTokens) RepoGranted(_ context.Context, _, _ string) (bool, error) {
	f.grantCalls++
	return f.ok, f.err
}

func (f *fakeCloneTokens) ValidateRepo(_ context.Context, workspaceID, repo string) (string, int64, error) {
	f.validateCalls++
	f.lastWorkspace = workspaceID
	f.lastRepo = repo
	if f.validateErr != nil {
		return "", 0, f.validateErr
	}
	return f.defaultBranch, f.repoID, nil
}

func (f *fakeCloneTokens) GrantedRepo(_ context.Context, workspaceID, repo string) (github.Repo, bool, error) {
	f.lastWorkspace = workspaceID
	f.lastRepo = repo
	return f.granted, f.granted.ID != 0, f.err
}

func ghService(gh CloneTokenSource, apps ...*appv1alpha1.App) (*Service, client.Client) {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fakeClient(objs...)
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}, GitHub: gh}, cl
}

func TestCloneSecretRefreshDoesNotReplaceANewerCredential(t *testing.T) {
	ctx := context.Background()
	source := &fakeCloneTokens{token: "first", ok: true}
	svc, cl := ghService(source)
	at := time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	svc.Clock = func() time.Time { return at }
	repo := "https://github.com/bex-co/private-build-fixture"
	bridge := svc.ReconcilerCloneSecreter()
	name, err := bridge.EnsureCloneSecret(ctx, "default", "web", "tea-fixture", repo, 0)
	if err != nil {
		t.Fatal(err)
	}
	var observed corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &observed); err != nil {
		t.Fatal(err)
	}
	if observed.Annotations[store.CloneTokenMintedAtAnnotation] != at.Format(time.RFC3339) {
		t.Fatal("the new token has no mint timestamp")
	}
	at = at.Add(time.Hour)
	source.token = "newer"
	if _, err := bridge.EnsureCloneSecret(ctx, "default", "web", "tea-fixture", repo, 0); err != nil {
		t.Fatal(err)
	}
	source.token = "stale-refresh"
	if err := bridge.RefreshCloneSecret(ctx, &observed, "tea-fixture", repo); !apierrors.IsConflict(err) {
		t.Fatalf("stale refresh = %v, want conflict", err)
	}
	if got, _ := cloneSecretValue(t, cl, name); got != "newer" {
		t.Fatal("stale refresh replaced the newer clone credential")
	}
}

func cloneSecretValue(t *testing.T, cl client.Client, name string) (string, bool) {
	t.Helper()
	return cloneSecretIn(t, cl, "default", name)
}

func cloneSecretIn(t *testing.T, cl client.Client, namespace, name string) (string, bool) {
	t.Helper()
	var sec corev1.Secret
	err := cl.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, &sec)
	if apierrors.IsNotFound(err) {
		return "", false
	}
	if err != nil {
		t.Fatalf("get secret %s: %v", name, err)
	}
	// The fake client surfaces StringData writes as-is (it does not fold them
	// into Data), so read whichever the write populated.
	if v, ok := sec.StringData["token"]; ok {
		return v, true
	}
	return string(sec.Data["token"]), true
}

func TestCreateConnectedRepoWritesCloneSecret(t *testing.T) {
	gh := &fakeCloneTokens{token: "ghs_new", ok: true}
	svc, cl := ghService(gh)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Repo: "https://github.com/octo/app"}); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	if app.Spec.CloneSecret != "web-clone" {
		t.Fatalf("spec.cloneSecret = %q, want web-clone", app.Spec.CloneSecret)
	}
	if v, ok := cloneSecretValue(t, cl, "web-clone"); !ok || v != "ghs_new" {
		t.Fatalf("clone secret token = %q ok=%v", v, ok)
	}
	// Round-11 #1: the clone token is operational — it must carry the shared
	// protected-from-tenant-mount label so the operator's App reconcile refuses
	// any envFrom/secretKeyRef/filesFromSecrets reference to it.
	var sec corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web-clone"}, &sec); err != nil {
		t.Fatalf("get clone secret: %v", err)
	}
	if sec.Labels[appv1alpha1.LabelProtectedFromTenantMount] != appv1alpha1.ProtectedFromTenantMount {
		t.Fatalf("clone secret missing protected-from-tenant-mount label: %+v", sec.Labels)
	}
}

func TestCreatePublicRepoNoCloneSecret(t *testing.T) {
	gh := &fakeCloneTokens{ok: false} // not a connected repo
	svc, cl := ghService(gh)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Repo: "https://github.com/pub/lic"}); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	if app.Spec.CloneSecret != "" {
		t.Errorf("public repo must not set cloneSecret, got %q", app.Spec.CloneSecret)
	}
	if _, ok := cloneSecretValue(t, cl, "web-clone"); ok {
		t.Error("public repo must not write a clone secret")
	}
}

func TestRedeployRefreshesCloneSecret(t *testing.T) {
	// Existing app already has a clone secret; a push redeploy mints a new token.
	existing := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/octo/app", AutoDeploy: true, CloneSecret: "web-clone"},
	}
	stale := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "web-clone", Namespace: "default"},
		StringData: map[string]string{"token": "ghs_stale"},
	}
	gh := &fakeCloneTokens{token: "ghs_fresh", ok: true}
	svc, cl := ghService(gh, existing)
	if err := cl.Create(context.Background(), stale); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{}); err != nil {
		t.Fatal(err)
	}
	if gh.calls != 1 {
		t.Errorf("redeploy called CloneToken %d times, want 1", gh.calls)
	}
	if v, ok := cloneSecretValue(t, cl, "web-clone"); !ok || v != "ghs_fresh" {
		t.Fatalf("secret not refreshed: %q ok=%v", v, ok)
	}
	app := getApp(t, cl, "web")
	if app.Spec.CloneSecret != "web-clone" || app.Spec.RestartedAt == "" {
		t.Errorf("redeploy spec = %+v", app.Spec)
	}
}

// w6/m771, w6/224: a service whose github.com repository is uncovered by the
// workspace's GitHub connection (noAccess=true, even with repoID=0) or whose
// recorded installation grant was lost (repoID>0, even after disconnecting
// GitHub) deploys with a clone Secret that holds no token and CloneAccessLost,
// never a stale token. A grant that comes back drops the verdict; a workspace
// with no GitHub connection (and repoID=0) leaves an unmanaged Secret untouched
// and clears a stale CloneAccessLost verdict from a bex-api-managed Secret.
func TestRedeployRecordsALostGrantInTheCloneSecret(t *testing.T) {
	managedLabels := map[string]string{"app.kubernetes.io/managed-by": cloneSecretManagedBy}
	for name, tc := range map[string]struct {
		repoID         int64
		ok             bool
		noAccess       bool
		labels         map[string]string
		before         map[string][]byte
		token, access  string
		accessRecorded bool
	}{
		"lost grant": {repoID: 4242, before: map[string][]byte{"token": []byte("ghs_stale")}, access: appv1alpha1.CloneAccessLost, accessRecorded: true},
		"never connected, uncovered by workspace conn": {noAccess: true, before: map[string][]byte{"token": []byte("ghs_stale")}, access: appv1alpha1.CloneAccessLost, accessRecorded: true},
		"grant back": {repoID: 4242, ok: true, before: map[string][]byte{"token": nil, appv1alpha1.CloneSecretAccessKey: []byte(appv1alpha1.CloneAccessLost)}, token: "ghs_fresh"},
		"never connected, not granted, unmanaged":       {before: map[string][]byte{"token": []byte("ghs_stale")}, token: "ghs_stale"},
		"never connected, workspace disconnected later": {labels: managedLabels, before: map[string][]byte{"token": nil, appv1alpha1.CloneSecretAccessKey: []byte(appv1alpha1.CloneAccessLost)}},
	} {
		t.Run(name, func(t *testing.T) {
			existing := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/octo/app", AutoDeploy: true, CloneSecret: "web-clone"},
			}
			core.SetGitHubRepoID(existing, tc.repoID)
			gh := &fakeCloneTokens{token: "ghs_fresh", ok: tc.ok, noAccess: tc.noAccess}
			if !tc.ok {
				gh.token = ""
			}
			svc, cl := ghService(gh, existing)
			if err := cl.Create(context.Background(), &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "web-clone", Namespace: "default", Labels: tc.labels}, Data: tc.before,
			}); err != nil {
				t.Fatal(err)
			}

			if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{}); err != nil {
				t.Fatal(err)
			}
			if v, _ := cloneSecretValue(t, cl, "web-clone"); v != tc.token {
				t.Errorf("token = %q, want %q", v, tc.token)
			}
			access, recorded := cloneSecretKey(t, cl, "web-clone", appv1alpha1.CloneSecretAccessKey)
			if access != tc.access || recorded != tc.accessRecorded {
				t.Errorf("access = %q (present %v), want %q (present %v)", access, recorded, tc.access, tc.accessRecorded)
			}
			if app := getApp(t, cl, "web"); app.Spec.CloneSecret != "web-clone" {
				t.Errorf("spec.cloneSecret = %q, want web-clone", app.Spec.CloneSecret)
			}
		})
	}
}

// TestCreateUncoveredGitHubRepoWritesLostAccessSecret is w6/224's create-path
// guard across both a build's clone (web service) and a static site's direct
// publish (no build command, w6/223): a workspace with a GitHub connection
// deploying a github.com repository its installations never granted (e.g. Deploy
// to Render on another owner's repository) gets an empty-token clone Secret
// carrying CloneAccessLost, while a granted repository gets its token with no
// notice and a workspace outside the condition gets no clone Secret.
func TestCreateUncoveredGitHubRepoWritesLostAccessSecret(t *testing.T) {
	for _, tc := range []struct {
		name           string
		req            CreateRequest
		gh             *fakeCloneTokens
		wantSecret     string
		wantToken      string
		wantAccess     string
		wantAccessKey  bool
		wantSecretMade bool
	}{
		{
			name:           "web service on uncovered github.com repo under workspace connection",
			req:            CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Repo: "https://github.com/CaviraOSS/OpenMemory"},
			gh:             &fakeCloneTokens{noAccess: true},
			wantSecret:     "web-clone",
			wantAccess:     appv1alpha1.CloneAccessLost,
			wantAccessKey:  true,
			wantSecretMade: true,
		},
		{
			name:           "static site direct publish on uncovered github.com repo under workspace connection",
			req:            CreateRequest{Name: "docs", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/CaviraOSS/OpenMemory", PublishPath: "public"},
			gh:             &fakeCloneTokens{noAccess: true},
			wantSecret:     "docs-clone",
			wantAccess:     appv1alpha1.CloneAccessLost,
			wantAccessKey:  true,
			wantSecretMade: true,
		},
		{
			name:           "granted repository gets token without lost-access verdict",
			req:            CreateRequest{Name: "docs", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/octo/docs", PublishPath: "public"},
			gh:             &fakeCloneTokens{token: "ghs_fresh", ok: true, repoID: 77},
			wantSecret:     "docs-clone",
			wantToken:      "ghs_fresh",
			wantSecretMade: true,
		},
		{
			name: "public github.com repo in workspace with no GitHub connection",
			req:  CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Repo: "https://github.com/documenso/documenso"},
			gh:   &fakeCloneTokens{},
		},
		{
			name: "non-github.com repo gets no clone Secret",
			req:  CreateRequest{Name: "docs", Type: appv1alpha1.TypeStaticSite, Repo: "https://gitlab.com/octo/docs", PublishPath: "public"},
			gh:   &fakeCloneTokens{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := ghService(tc.gh)
			if _, err := svc.Create(context.Background(), tc.req); err != nil {
				t.Fatalf("Create: %v", err)
			}
			app := getApp(t, cl, tc.req.Name)
			if app.Spec.CloneSecret != tc.wantSecret {
				t.Fatalf("spec.cloneSecret = %q, want %q", app.Spec.CloneSecret, tc.wantSecret)
			}
			tok, exists := cloneSecretValue(t, cl, appv1alpha1.CloneSecretName(tc.req.Name))
			if exists != tc.wantSecretMade {
				t.Fatalf("clone secret exists = %v, want %v", exists, tc.wantSecretMade)
			}
			if !tc.wantSecretMade {
				return
			}
			if tok != tc.wantToken {
				t.Errorf("token = %q, want %q", tok, tc.wantToken)
			}
			access, present := cloneSecretKey(t, cl, tc.wantSecret, appv1alpha1.CloneSecretAccessKey)
			if access != tc.wantAccess || present != tc.wantAccessKey {
				t.Errorf("access = %q (present %v), want %q (present %v)", access, present, tc.wantAccess, tc.wantAccessKey)
			}
		})
	}
}

// cloneSecretKey reads key from the clone Secret as the last write left it:
// the fake client keeps a StringData write as-is beside the Data it updated.
func cloneSecretKey(t *testing.T, cl client.Client, name, key string) (string, bool) {
	t.Helper()
	var sec corev1.Secret
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &sec); err != nil {
		t.Fatalf("get secret %s: %v", name, err)
	}
	if v, ok := sec.StringData[key]; ok {
		return v, true
	}
	v, ok := sec.Data[key]
	return string(v), ok
}

func TestDeployMintFailureSurfaces(t *testing.T) {
	// A GitHub failure on a connected repo must fail the deploy, never silently
	// fall back to a public clone.
	gh := &fakeCloneTokens{err: errors.New("github down")}
	svc, cl := ghService(gh)
	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Repo: "https://github.com/octo/app"}); err == nil {
		t.Fatal("mint failure must surface as a create error")
	}
	// And nothing half-written: no App CR created.
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); !apierrors.IsNotFound(err) {
		t.Errorf("app should not be created on mint failure, got err=%v", err)
	}
}

func TestRedeployResolvesWorkspaceFromAppTenantLabel(t *testing.T) {
	// The push webhook redeploys with NO caller identity; the clone-token
	// workspace must come from the App's own tenant label, not the default
	// workspace (Gap B) — else a tenant-owned private repo can't refresh its token.
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{core.LabelTenant: "tea-xyz"}},
		Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/octo/app", AutoDeploy: true, CloneSecret: "web-clone"},
	}
	gh := &fakeCloneTokens{token: "ghs_fresh", ok: true}
	svc, cl := ghService(gh, app)

	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{}); err != nil {
		t.Fatal(err)
	}
	if gh.lastWorkspace != "tea-xyz" {
		t.Errorf("clone token resolved workspace %q, want the App's tenant tea-xyz", gh.lastWorkspace)
	}
}

func TestSourceSwapDefersCloneSecretUntilNextDeploy(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "web",
			Namespace: "default",
			Labels:    map[string]string{core.LabelTenant: "tea-acme"},
		},
		Spec: appv1alpha1.AppSpec{
			Repo:        "https://github.com/old/app",
			Branch:      "main",
			AutoDeploy:  true,
			CloneSecret: "web-clone",
		},
	}
	stale := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "web-clone", Namespace: "default"},
		StringData: map[string]string{"token": "ghs_old"},
	}
	gh := &fakeCloneTokens{token: "ghs_new", ok: true}
	svc, cl := ghService(gh, app)
	if err := cl.Create(context.Background(), stale); err != nil {
		t.Fatal(err)
	}

	repo := "https://github.com/acme/new"
	if _, err := svc.SetSourceAndRegistryCredential(context.Background(), "web", sourcePatch{Repo: &repo}); err != nil {
		t.Fatal(err)
	}
	if gh.calls != 0 {
		t.Fatalf("source edit minted %d clone tokens before a deploy", gh.calls)
	}
	if _, ok := cloneSecretValue(t, cl, "web-clone"); ok {
		t.Fatal("source edit retained the old repository's clone secret")
	}

	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{}); err != nil {
		t.Fatal(err)
	}
	if gh.calls != 1 || gh.lastWorkspace != "tea-acme" || gh.lastRepo != repo {
		t.Fatalf("next deploy clone lookup: calls=%d workspace=%q repo=%q", gh.calls, gh.lastWorkspace, gh.lastRepo)
	}
	if token, ok := cloneSecretValue(t, cl, "web-clone"); !ok || token != "ghs_new" {
		t.Fatalf("next deploy clone secret = %q ok=%v", token, ok)
	}
}

func TestDeleteRemovesCloneSecret(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/octo/app", CloneSecret: "web-clone"},
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "web-clone", Namespace: "default"}, StringData: map[string]string{"token": "x"}}
	svc, cl := ghService(&fakeCloneTokens{}, app)
	if err := cl.Create(context.Background(), sec); err != nil {
		t.Fatal(err)
	}

	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cloneSecretValue(t, cl, "web-clone"); ok {
		t.Error("delete must remove the clone secret")
	}
}

// TestCreateRefusesAnInaccessibleRepository is w4/105. `ValidateRepo`'s only
// production caller was the source-EDIT path, so editing a service's repo to an
// inaccessible URL failed fast with an actionable 400 while creating one with
// the same URL returned 201 — and the problem surfaced minutes later as the
// clone step's `fatal: could not read Username for 'https://github.com'`, which
// reads as a platform auth fault rather than a bad URL, and repeated
// identically on every manual redeploy. Live 2026-09-20, 2/2.
//
// REST, GraphQL and MCP creates share this verb, so one gate covers all three.
func TestCreateRefusesAnInaccessibleRepository(t *testing.T) {
	refusal := fmt.Errorf("%w: repository is not accessible", core.ErrBadRequest)
	gh := &fakeCloneTokens{validateErr: refusal}
	svc, cl := ghService(gh)

	_, err := svc.create(context.Background(), CreateRequest{
		Name: "web", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/render-oss/render-examples-go-gin",
	})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("create with an inaccessible repo = %v, want the ValidateRepo refusal", err)
	}
	if gh.validateCalls != 1 {
		t.Errorf("ValidateRepo called %d times, want exactly once", gh.validateCalls)
	}
	// A refused create must leave nothing behind — the whole point of failing
	// before the write rather than during the build.
	var made appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &made); !apierrors.IsNotFound(err) {
		t.Errorf("a refused create left an App behind: %v", err)
	}
}

// TestCreateStillAcceptsSourcesValidateRepoHasNoOpinionAbout is the regression
// target. ValidateRepo is a no-op for a non-github.com host and when GitHub is
// unconfigured, so the gate must not refuse a repo it cannot judge — and an
// image-backed service must never reach it at all.
func TestCreateStillAcceptsSourcesValidateRepoHasNoOpinionAbout(t *testing.T) {
	t.Run("accessible repo", func(t *testing.T) {
		gh := &fakeCloneTokens{}
		svc, _ := ghService(gh)
		if _, err := svc.create(context.Background(), CreateRequest{
			Name: "web", Type: appv1alpha1.TypeWebService,
			Repo: "https://github.com/render-examples/go-gin-web-server",
		}); err != nil {
			t.Fatalf("create with an accessible repo: %v", err)
		}
		if gh.validateCalls != 1 {
			t.Errorf("ValidateRepo called %d times, want exactly once", gh.validateCalls)
		}
	})

	t.Run("image-backed service never consults GitHub", func(t *testing.T) {
		gh := &fakeCloneTokens{validateErr: fmt.Errorf("%w: should not be asked", core.ErrBadRequest)}
		svc, _ := ghService(gh)
		if _, err := svc.create(context.Background(), CreateRequest{
			Name: "img", Type: appv1alpha1.TypeWebService, Image: "nginx:alpine",
		}); err != nil {
			t.Fatalf("image create: %v", err)
		}
		if gh.validateCalls != 0 {
			t.Errorf("an image-backed create consulted GitHub %d times", gh.validateCalls)
		}
	})

	t.Run("GitHub unconfigured", func(t *testing.T) {
		svc, _ := newService(nil)
		if _, err := svc.create(context.Background(), CreateRequest{
			Name: "web", Type: appv1alpha1.TypeWebService,
			Repo: "https://gitlab.example.com/acme/web",
		}); err != nil {
			t.Fatalf("create with GitHub unwired: %v", err)
		}
	})
}

// TestARollingSettingsChangeRefreshesTheCloneSecret is w32/047. On production
// the container policy migration rolled a private-repo service whose newest
// commit had no built image, and its settings_change build failed at checkout
// with `Invalid username or token`: it cloned with the token the last deploy
// trigger had minted three days earlier. A Settings save that changes the
// release shared the same write. Both now mint a fresh token at the write.
func TestARollingSettingsChangeRefreshesTheCloneSecret(t *testing.T) {
	staleSecret := func(namespace, name string) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			StringData: map[string]string{"token": "ghs_stale"},
		}
	}
	t.Run("container policy migration", func(t *testing.T) {
		rec := &recordingStore{}
		svc, cl := newTenantStoreService(fakeWorkspace{}, rec, nativeApp("legacy", "", func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = "legacy-clone"
		}))
		gh := &fakeCloneTokens{token: "ghs_fresh", ok: true}
		svc.GitHub = gh
		if err := cl.Create(t.Context(), staleSecret("tea-qa", "legacy-clone")); err != nil {
			t.Fatal(err)
		}
		plan, err := svc.MigrateContainerPolicy(t.Context(), "srv-legacy", true)
		if err != nil || !plan.Applied || !plan.Rollout {
			t.Fatalf("apply = %+v, %v; want a rolling migration", plan, err)
		}
		if gh.calls != 1 || gh.lastWorkspace != "tea-qa" || gh.lastRepo != "https://github.com/example/app" {
			t.Fatalf("clone tokens minted %d (workspace %q, repo %q), want one for the service's own repo and workspace", gh.calls, gh.lastWorkspace, gh.lastRepo)
		}
		if token, ok := cloneSecretIn(t, cl, "tea-qa", "legacy-clone"); !ok || token != "ghs_fresh" {
			t.Fatalf("clone secret token = %q (found %v), want the fresh one", token, ok)
		}
		if len(rec.deployCalls) != 1 || rec.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploys %+v, want one settings_change", rec.deployCalls)
		}
	})
	t.Run("settings save", func(t *testing.T) {
		rec := &recordingStore{}
		svc, cl := newService(rec, managedRepoApp("web"))
		gh := &fakeCloneTokens{token: "ghs_fresh", ok: true}
		svc.GitHub = gh
		if err := cl.Create(t.Context(), staleSecret("default", "web-clone")); err != nil {
			t.Fatal(err)
		}
		build := "go build -tags prod -o app ."
		if _, err := svc.SetCommands(t.Context(), "web", &build, nil); err != nil {
			t.Fatal(err)
		}
		if gh.calls != 1 {
			t.Fatalf("clone tokens minted %d, want one at the save", gh.calls)
		}
		if token, ok := cloneSecretValue(t, cl, "web-clone"); !ok || token != "ghs_fresh" {
			t.Fatalf("clone secret token = %q (found %v), want the fresh one", token, ok)
		}
		if a := getApp(t, cl, "web"); a.Spec.CloneSecret != "web-clone" || a.Spec.BuildCommand != build {
			t.Fatalf("spec cloneSecret %q buildCommand %q, want the minted Secret beside the saved command", a.Spec.CloneSecret, a.Spec.BuildCommand)
		}
		if len(rec.deployCalls) != 1 || rec.deployCalls[0].Trigger != store.TriggerSettingsChange {
			t.Fatalf("deploys %+v, want one settings_change", rec.deployCalls)
		}
	})
}

// A mint failure fails the migration loudly and leaves the service as it was,
// its saved policy restored, as a failed deploy trigger leaves it.
func TestAContainerPolicyMigrationFailsWhenTheCloneTokenCannotBeMinted(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newTenantStoreService(fakeWorkspace{}, rec, nativeApp("legacy", ""))
	svc.GitHub = &fakeCloneTokens{err: errors.New("github down")}
	if _, err := svc.MigrateContainerPolicy(t.Context(), "srv-legacy", true); err == nil {
		t.Fatal("a migration whose clone token could not be minted reported success")
	}
	if got := policyOfApp(t, cl, "legacy"); got != "" {
		t.Fatalf("CR policy = %q, want it unchanged", got)
	}
	if len(rec.policyCalls) != 2 || rec.policyCalls[1] != "srv-legacy=" || len(rec.deployCalls) != 0 {
		t.Fatalf("row writes %v, deploys %+v; want the policy restored and no deploy", rec.policyCalls, rec.deployCalls)
	}
}
