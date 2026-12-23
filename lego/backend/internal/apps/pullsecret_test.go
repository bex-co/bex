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

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakePullSecrets is a stub PullSecretSource.
type fakePullSecrets struct {
	name           string
	ok             bool
	err            error
	calls          int
	validateCalls  int
	lastImage      string
	lastWorkspace  string
	lastID         *string
	credentialName string
	// credNames, when non-nil, backs ResolveCredentialNames batch lookups.
	credNames map[string]string
	// resolveCalls counts ResolveCredentialNames invocations.
	resolveCalls int
	// lastResolveWorkspace records the workspace ResolveCredentialNames was
	// scoped to (proves render enrichment stays within the App's own tenant).
	lastResolveWorkspace string
	credentialIDsByName  map[string]string
	// ambiguousNames are names more than one credential shares.
	ambiguousNames map[string]bool
}

func (f *fakePullSecrets) ValidatePullSecret(_ context.Context, workspaceID, image string, credentialID *string) error {
	f.validateCalls++
	f.lastWorkspace = workspaceID
	f.lastImage = image
	f.lastID = clonePtr(credentialID)
	return f.err
}

func (f *fakePullSecrets) FindCredentialIDByName(_ context.Context, _, name string) (string, bool, error) {
	if f.ambiguousNames[name] {
		return "", false, fmt.Errorf("%w: registry credential name %q is ambiguous", core.ErrBadRequest, name)
	}
	if f.credentialIDsByName == nil {
		return "", false, nil
	}
	id, ok := f.credentialIDsByName[name]
	return id, ok, nil
}

func (f *fakePullSecrets) ResolveCredentialNames(_ context.Context, workspaceID string, ids []string) map[string]string {
	f.resolveCalls++
	f.lastResolveWorkspace = workspaceID
	out := make(map[string]string)
	for _, id := range ids {
		if f.credNames != nil {
			if name, ok := f.credNames[id]; ok {
				out[id] = name
			}
		} else if f.credentialName != "" {
			// backward-compat fallback: old tests set credentialName, not credNames.
			out[id] = f.credentialName
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (f *fakePullSecrets) MaterializePullSecret(_ context.Context, workspaceID string, _ *appv1alpha1.App, image string, credentialID *string) (string, bool, error) {
	f.calls++
	f.lastWorkspace = workspaceID
	f.lastImage = image
	f.lastID = clonePtr(credentialID)
	return f.name, f.ok, f.err
}

func (f *fakePullSecrets) RefreshHistoricalPullSecret(ctx context.Context, workspaceID string, a *appv1alpha1.App, image, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error) {
	name, _, err := f.MaterializePullSecret(ctx, workspaceID, a, image, &credentialID)
	return appv1alpha1.ReleaseRegistryBinding{CredentialID: credentialID, PullSecret: name}, err
}

func rcService(rc PullSecretSource, apps ...*appv1alpha1.App) (*Service, client.Client) {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	cl := fakeClient(objs...)
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}, RegistryCreds: rc}, cl
}

func TestCreateImageWithMatchingCredentialSetsExternalRegistryPullSecret(t *testing.T) {
	rc := &fakePullSecrets{name: "web-registry-pull", ok: true}
	svc, cl := rcService(rc)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Image: "ghcr.io/acme/private:1.0"}); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	if app.Spec.ExternalRegistryPullSecret != "web-registry-pull" {
		t.Errorf("spec.externalRegistryPullSecret = %q, want web-registry-pull", app.Spec.ExternalRegistryPullSecret)
	}
	if rc.lastImage != "ghcr.io/acme/private:1.0" {
		t.Errorf("materialize called with image %q", rc.lastImage)
	}
}

func TestCreateImageWithNoMatchingCredentialLeavesFieldEmpty(t *testing.T) {
	rc := &fakePullSecrets{ok: false} // no stored credential for this host
	svc, cl := rcService(rc)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Image: "docker.io/library/nginx:1.25"}); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	if app.Spec.ExternalRegistryPullSecret != "" {
		t.Errorf("no credential should leave the field empty, got %q", app.Spec.ExternalRegistryPullSecret)
	}
}

func TestCreateRepoBackedAppWithoutCredentialNeverCallsMaterialize(t *testing.T) {
	// A build-from-git App without an explicit credential has no external host
	// to infer from its source, so it must not auto-match an unrelated registry.
	rc := &fakePullSecrets{name: "should-not-be-set", ok: true}
	svc, cl := rcService(rc)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Repo: "https://github.com/octo/app"}); err != nil {
		t.Fatal(err)
	}
	if rc.calls != 0 {
		t.Errorf("MaterializePullSecret called %d times for a repo-backed create, want 0", rc.calls)
	}
	app := getApp(t, cl, "web")
	if app.Spec.ExternalRegistryPullSecret != "" {
		t.Errorf("repo-backed App must not get an external pull secret, got %q", app.Spec.ExternalRegistryPullSecret)
	}
}

func TestCreateDockerRepoWithCredentialMaterializesBuildConfig(t *testing.T) {
	id := "rgc-private-base"
	rc := &fakePullSecrets{name: "web-registry-pull", ok: true}
	svc, cl := rcService(rc)

	created, err := svc.Create(context.Background(), CreateRequest{
		Name: "web", Repo: "https://github.com/octo/app", Runtime: "docker", RegistryCredentialID: &id,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rc.calls != 1 || rc.lastImage != "" || rc.lastID == nil || *rc.lastID != id {
		t.Fatalf("materialize calls=%d image=%q id=%v", rc.calls, rc.lastImage, rc.lastID)
	}
	if created.RegistryCredentialID == nil || *created.RegistryCredentialID != id {
		t.Fatalf("created binding = %#v", created.RegistryCredentialID)
	}
	if got := getApp(t, cl, "web"); got.Spec.ExternalRegistryPullSecret != "web-registry-pull" {
		t.Fatalf("Docker-build Secret = %q", got.Spec.ExternalRegistryPullSecret)
	}
}

func TestCreateStaticRepoWithCredentialRejectsNonDockerBuild(t *testing.T) {
	id := "rgc-private-base"
	rc := &fakePullSecrets{name: "should-not-materialize", ok: true}
	svc, _ := rcService(rc)

	_, err := svc.Create(context.Background(), CreateRequest{
		Name: "site", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/octo/site", RegistryCredentialID: &id,
	})
	if !errors.Is(err, core.ErrBadRequest) || rc.calls != 0 {
		t.Fatalf("static-site credential = err %v materialize calls %d; want named rejection", err, rc.calls)
	}
}

func TestMaterializeFailureSurfacesAsCreateError(t *testing.T) {
	// A credential DID match but materializing it failed — must fail the
	// create, never silently deploy without the pull secret it needs.
	rc := &fakePullSecrets{err: errors.New("openbao down")}
	svc, cl := rcService(rc)

	if _, err := svc.Create(context.Background(), CreateRequest{Name: "web", Image: "ghcr.io/acme/private:1.0"}); err == nil {
		t.Fatal("materialize failure must surface as a create error")
	}
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); err == nil {
		t.Error("app should not be created on materialize failure")
	}
}

func TestRedeployReResolvesExternalRegistryPullSecret(t *testing.T) {
	// A redeploy of an existing image-backed App re-checks for a matching
	// credential — picking up one stored after create, or dropping one whose
	// credential has since been deleted.
	existing := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: "ghcr.io/acme/private:1.0", AutoDeploy: true, ExternalRegistryPullSecret: "stale-secret"},
	}
	rc := &fakePullSecrets{ok: false} // credential since deleted
	svc, cl := rcService(rc, existing)

	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{}); err != nil {
		t.Fatal(err)
	}
	if rc.calls != 1 {
		t.Errorf("redeploy called MaterializePullSecret %d times, want 1", rc.calls)
	}
}

func TestDeleteRemovesExternalRegistryPullSecret(t *testing.T) {
	// The registry-pull Secret carries no ownerRef (it can be materialized
	// before the App has a UID, during the App's own Create call) — Delete
	// must clean it up explicitly, mirroring the clone-secret Secret.
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: "ghcr.io/acme/private:1.0", ExternalRegistryPullSecret: "web-registry-pull"},
	}
	// One per credential it pulled with since w8/m529, and the legacy one a
	// release from before still names; another App's copy stays.
	pullCopy := func(app, credential string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ExternalRegistryPullSecretName(app, credential), Namespace: "default",
			Labels: map[string]string{appv1alpha1.LabelRegistryPullApp: app, appv1alpha1.LabelRegistryPullCredential: credential}}}
	}
	owned := []*corev1.Secret{
		{ObjectMeta: metav1.ObjectMeta{Name: "web-registry-pull", Namespace: "default"}},
		pullCopy("web", "rgc-a"), pullCopy("web", "rgc-b"),
	}
	foreign := pullCopy("api", "rgc-a")
	svc, cl := rcService(&fakePullSecrets{}, app)
	for _, sec := range append(owned, foreign) {
		if err := cl.Create(context.Background(), sec); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	for _, sec := range owned {
		var got corev1.Secret
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(sec), &got); err == nil {
			t.Errorf("delete left the registry-pull secret %s behind", sec.Name)
		}
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(foreign), &corev1.Secret{}); err != nil {
		t.Errorf("delete removed another App's registry-pull secret: %v", err)
	}
}

func TestDeleteWithNoRegistryPullSecretIsANoOp(t *testing.T) {
	// A public-image (or repo-backed) App never had a registry-pull secret to
	// begin with — delete must not error just because there's nothing to clean up.
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}
	svc, _ := rcService(&fakePullSecrets{}, app)

	if err := svc.Delete(context.Background(), "web"); err != nil {
		t.Fatalf("delete with no registry-pull secret: %v", err)
	}
}

// A Restart or rollback refreshes the credential its release recorded for the
// image that release runs, which names the host of a credential that has none
// (w27/m1136). A credential that is gone leaves an anonymous pull; any other
// failure stops the release.
func TestEnsureCredentialPullSecretRefreshesForTheReleasesImage(t *testing.T) {
	const image = "210987654321.dkr.ecr.eu-west-1.amazonaws.com/app:1"
	pulls := appv1alpha1.ReleaseRegistryBinding{CredentialID: "rgc-a", PullSecret: "web-pull"}
	for _, tc := range []struct {
		err     error
		want    appv1alpha1.ReleaseRegistryBinding
		refused bool
	}{{want: pulls}, {err: core.NotFound("registry credential")}, {err: errors.New("openbao down"), refused: true}} {
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: appv1alpha1.AppSpec{Image: "ghcr.io/acme/next:2"}}
		rc := &fakePullSecrets{name: tc.want.PullSecret, ok: true, err: tc.err}
		svc, _ := rcService(rc, app)
		got, err := svc.DeployPullSecretPreparer().EnsureCredentialPullSecret(t.Context(), app, image, "rgc-a")
		if (err != nil) != tc.refused || (err == nil && got != tc.want) {
			t.Errorf("refresh failing with %v = %+v, %v", tc.err, got, err)
		}
		if rc.lastImage != image || rc.lastID == nil || *rc.lastID != "rgc-a" {
			t.Errorf("refreshed credential %v for %q, want rgc-a for the release's image", rc.lastID, rc.lastImage)
		}
	}
}
