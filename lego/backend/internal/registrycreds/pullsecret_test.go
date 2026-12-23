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

package registrycreds

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func fakeK8sClient(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

func TestRegistryHost(t *testing.T) {
	cases := map[string]string{
		"ghcr.io/acme/private-app:1.0":     "ghcr.io",
		"docker.io/library/nginx:1.25":     "docker.io",
		"localhost:5000/hello:gen-1":       "localhost:5000",
		"registry.gitlab.com/acme/app:1.0": "registry.gitlab.com",
		"nginx:latest":                     "docker.io", // Docker Hub, no "/" at all
		"acme/private-app:1.0":             "docker.io", // Docker Hub, implicit host
		"library/nginx":                    "docker.io",
		"index.docker.io/library/nginx:1":  "docker.io", // Hub alias folds (w4/149)
		"GHCR.IO/acme/app:1":               "ghcr.io",
	}
	for image, want := range cases {
		if got := registryHost(image); got != want {
			t.Errorf("registryHost(%q) = %q, want %q", image, got, want)
		}
	}
}

func TestMaterializePullSecretNoCredentialIsOkFalseNoError(t *testing.T) {
	s := &Service{
		Base:   &core.Base{Client: fakeK8sClient(), Namespace: "default"},
		Store:  newFakeStore(),
		Secret: newFakeSecretKV(),
	}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}

	name, ok, err := s.materializePullSecret(context.Background(), core.DefaultTenant, app, "ghcr.io/acme/private-app:1.0", nil)
	if err != nil || ok || name != "" {
		t.Fatalf("no credential = name=%q ok=%v err=%v, want ok=false nil-err", name, ok, err)
	}
}

func TestMaterializePullSecretUpsertsDockerConfigJSON(t *testing.T) {
	cl := fakeK8sClient()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}
	s := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: newFakeStore(), Secret: newFakeSecretKV()}
	ctx := context.Background()

	created, err := s.Create(ctx, CreateRequest{Host: "ghcr.io", Username: "alice", Secret: "hunter2"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	credID := created.ID

	name, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private-app:1.0", &credID)
	if err != nil || !ok || name != appv1alpha1.ExternalRegistryPullSecretName("web", credID) {
		t.Fatalf("materializePullSecret = name=%q ok=%v err=%v", name, ok, err)
	}

	var sec corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &sec); err != nil {
		t.Fatalf("secret not created: %v", err)
	}
	if sec.Type != corev1.SecretTypeDockerConfigJson {
		t.Errorf("secret type = %s, want %s", sec.Type, corev1.SecretTypeDockerConfigJson)
	}
	// Round-11 #1: the workspace's external-registry credential is operational
	// — the label makes the operator's App reconcile refuse envFrom/volume/env
	// references to it (imagePullSecret resolution ignores labels).
	if sec.Labels[appv1alpha1.LabelProtectedFromTenantMount] != appv1alpha1.ProtectedFromTenantMount {
		t.Errorf("pull secret missing protected-from-tenant-mount label: %+v", sec.Labels)
	}
	var doc struct {
		Auths map[string]struct {
			Username, Password, Auth string
		} `json:"auths"`
	}
	if err := json.Unmarshal(sec.Data[corev1.DockerConfigJsonKey], &doc); err != nil {
		t.Fatalf("dockerconfigjson not valid JSON: %v", err)
	}
	entry, ok := doc.Auths["ghcr.io"]
	if !ok || entry.Username != "alice" || entry.Password != "hunter2" {
		t.Fatalf("dockerconfigjson auths[ghcr.io] = %+v, want alice/hunter2", entry)
	}
	wantAuth := base64.StdEncoding.EncodeToString([]byte("alice:hunter2"))
	if entry.Auth != wantAuth {
		t.Errorf("auth field = %q, want base64(alice:hunter2) = %q", entry.Auth, wantAuth)
	}

	// Deliberately no owner reference (this can run before the App has a UID,
	// during its own Create call) — apps.Service.Delete cleans it up explicitly
	// by name instead, mirroring the clone-secret Secret's identical constraint.
	if owners := sec.GetOwnerReferences(); len(owners) != 0 {
		t.Errorf("owner references = %+v, want none", owners)
	}

	// A second call with the same credential is idempotent (upsert, not a
	// duplicate object), and re-materializing after a username/secret rotation
	// picks up the new value.
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private-app:1.0", &credID); err != nil {
		t.Fatalf("second materialize: %v", err)
	}
}

// Each credential materializes into its own Secret (w8/m529): a switch to B,
// failed or merely deployed, never rewrites the A that a serving release, its
// Restart and a rollback to it pull with. Before, both shared
// "<app>-registry-pull", so a failed switch to a bad credential made every
// re-pull of the serving release fail with the registry's 401. A rotated token
// on A still reaches A's Secret at its next materialization.
func TestMaterializePullSecretKeepsEachCredentialsOwnSecret(t *testing.T) {
	ctx := context.Background()
	cl := fakeK8sClient()
	s := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: newFakeStore(), Secret: newFakeSecretKV()}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}
	a, err := s.Create(ctx, CreateRequest{Name: "A", Host: "docker.io", Username: "alice", Secret: "token-a"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, CreateRequest{Name: "B", Host: "docker.io", Username: "bob", Secret: "token-b"})
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) corev1.Secret {
		t.Helper()
		var sec corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &sec); err != nil {
			t.Fatal(err)
		}
		return sec
	}
	nameA, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "docker.io/acme/app:1", &a.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := read(nameA)
	// The operator accepts only names it recognizes as the App's own: a
	// minted credential id must keep fitting its pattern.
	if !appv1alpha1.IsExternalRegistryPullSecretName("web", nameA) {
		t.Fatalf("the operator would refuse %q, minted for credential %s, as another App's Secret", nameA, a.ID)
	}
	if before.Labels[appv1alpha1.LabelRegistryPullApp] != "web" || before.Labels[appv1alpha1.LabelRegistryPullCredential] != a.ID {
		t.Fatalf("A's Secret labels = %v, want its App and credential for reaping", before.Labels)
	}

	nameB, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "docker.io/acme/private:2", &b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if nameB == nameA {
		t.Fatalf("credentials A and B share the Secret %q", nameA)
	}
	if after := read(nameA); after.ResourceVersion != before.ResourceVersion || string(after.Data[corev1.DockerConfigJsonKey]) != string(before.Data[corev1.DockerConfigJsonKey]) {
		t.Fatalf("materializing B rewrote A's Secret: %s", after.Data[corev1.DockerConfigJsonKey])
	}

	rotated := "token-a2"
	if _, err := s.Update(ctx, a.ID, UpdateRequest{Secret: &rotated}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "", &a.ID); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Auths map[string]struct{ Password string } `json:"auths"`
	}
	if err := json.Unmarshal(read(nameA).Data[corev1.DockerConfigJsonKey], &doc); err != nil || doc.Auths["docker.io"].Password != rotated {
		t.Fatalf("A's Secret after rotation = %+v (%v), want the rotated token", doc, err)
	}
	// BuildKit finds Docker Hub's login only under `docker login`'s key.
	if doc.Auths["https://index.docker.io/v1/"] != doc.Auths["docker.io"] || len(doc.Auths) != 2 {
		t.Errorf("a Docker Hub login is stored for %v, want docker.io and docker login's key", doc.Auths)
	}

	// No App binds B any more: its delete reaps B's copy and leaves A's.
	if err := s.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: nameB}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("deleted credential's pull Secret survives: %v", err)
	}
	read(nameA)
}

func TestMaterializePullSecretMissingOpenBaoValueErrors(t *testing.T) {
	st := newFakeStore()
	kv := newFakeSecretKV()
	s := &Service{Base: &core.Base{Client: fakeK8sClient(), Namespace: "default"}, Store: st, Secret: kv}
	ctx := context.Background()

	// A metadata row with no corresponding OpenBao secret (e.g. deleted
	// out-of-band) must refuse rather than materialize an empty-password Secret.
	seeded, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: core.DefaultTenant, Host: "ghcr.io", Username: "alice"})
	if err != nil {
		t.Fatalf("seed row: %v", err)
	}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}

	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private-app:1.0", &seeded.ID); err == nil {
		t.Fatal("want an error when the credential's OpenBao secret is missing")
	}
}

func TestValidatePullSecretDoesNotWriteKubernetesSecret(t *testing.T) {
	ctx := context.Background()
	cl := fakeK8sClient()
	s := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: newFakeStore(), Secret: newFakeSecretKV()}
	if _, err := s.Create(ctx, CreateRequest{Host: "ghcr.io", Username: "alice", Secret: "hunter2"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.DeployPullSecretSource().ValidatePullSecret(ctx, core.DefaultTenant, "ghcr.io/acme/private:1", nil); err != nil {
		t.Fatalf("ValidatePullSecret: %v", err)
	}
	var sec corev1.Secret
	err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web-registry-pull"}, &sec)
	if !apierrors.IsNotFound(err) {
		t.Fatalf("validation wrote a Kubernetes Secret: err=%v secret=%+v", err, sec)
	}
}

func TestMaterializePullSecretUnconfiguredIsOkFalseNoError(t *testing.T) {
	s := &Service{Base: &core.Base{Client: fakeK8sClient(), Namespace: "default"}} // Store/Secret nil
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}

	name, ok, err := s.materializePullSecret(context.Background(), core.DefaultTenant, app, "ghcr.io/acme/private-app:1.0", nil)
	if err != nil || ok || name != "" {
		t.Fatalf("unconfigured = name=%q ok=%v err=%v, want ok=false nil-err", name, ok, err)
	}
}

func TestMaterializePullSecretExplicitIDClassifiesAndValidates(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	kv := newFakeSecretKV()
	s := &Service{Base: &core.Base{Client: fakeK8sClient(), Namespace: "default"}, Store: st, Secret: kv}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}

	valid, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: core.DefaultTenant, Host: "ghcr.io", Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Put(ctx, secretPath(core.DefaultTenant, valid.ID), map[string]string{"password": "hunter2"}); err != nil {
		t.Fatal(err)
	}
	if name, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private:1", &valid.ID); err != nil || !ok || name == "" {
		t.Fatalf("valid explicit id = name %q ok %v err %v", name, ok, err)
	}
	if name, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "", &valid.ID); err != nil || !ok || name == "" {
		t.Fatalf("Docker-build explicit id = name %q ok %v err %v", name, ok, err)
	}

	foreign, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: "tea-other", Host: "ghcr.io", Username: "mallory"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private:1", &foreign.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign id error = %v, want not found", err)
	}
	missing := "rgc-missing"
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private:1", &missing); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing id error = %v, want not found", err)
	}
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "docker.io/library/nginx:1", &valid.ID); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("host mismatch error = %v, want bad request", err)
	}
	empty := ""
	if name, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, "ghcr.io/acme/private:1", &empty); err != nil || ok || name != "" {
		t.Fatalf("explicit clear = name %q ok %v err %v", name, ok, err)
	}
}

// An unknown explicit id, a stale id or a credential's name typed as one,
// answers a 404 that names a registry credential as what is missing: a bare
// "not found" read as a missing image once the apps layer named the image
// (w8/354). It does not repeat the id (w22/m1215).
func TestResolvePullCredentialUnknownIDNamesTheCredential(t *testing.T) {
	ctx := context.Background()
	s := &Service{Base: &core.Base{Client: fakeK8sClient(), Namespace: "default"}, Store: newFakeStore(), Secret: newFakeSecretKV()}
	for _, id := range []string{"rgc-aaaaaaaaaaaaaaaaaaaa", " qa-private-ghcr "} {
		err := s.DeployPullSecretSource().ValidatePullSecret(ctx, core.DefaultTenant, "docker.io/library/nginx:1.27-alpine", &id)
		const want = "registry credential not found"
		var coded *core.CodedError
		if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &coded) || coded.Code != core.NotFoundCode || err.Error() != want {
			t.Fatalf("ValidatePullSecret(%q) = %v, want NOT_FOUND %q", id, err, want)
		}
	}
}

type unscopedReadForbiddingStore struct {
	*fakeStore
}

func (u unscopedReadForbiddingStore) GetRegistryCredentialByID(context.Context, string) (store.RegistryCredential, error) {
	return store.RegistryCredential{}, errors.New("unexpected unscoped GetRegistryCredentialByID call")
}

// Foreign-workspace registry credentials must be indistinguishable from
// nonexistent ids in resolvePullCredential — same 404 NOT_FOUND, same message
// shape, no unscoped lookup, and no host-mismatch or secret-presence leak
// (w34-routine/175).
func TestResolvePullCredentialConcealsForeignWorkspaceAsNotFound(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	kv := newFakeSecretKV()
	s := &Service{
		Base:   &core.Base{Client: fakeK8sClient(), Namespace: "default"},
		Store:  unscopedReadForbiddingStore{fakeStore: st},
		Secret: kv,
	}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}

	own, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: "tea-a", Name: "own-ghcr", Host: "ghcr.io", Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Put(ctx, secretPath("tea-a", own.ID), map[string]string{"password": "own-secret"}); err != nil {
		t.Fatal(err)
	}
	foreignSameHost, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: "tea-b", Name: "foreign-ghcr", Host: "ghcr.io", Username: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if err := kv.Put(ctx, secretPath("tea-b", foreignSameHost.ID), map[string]string{"password": "foreign-secret"}); err != nil {
		t.Fatal(err)
	}
	foreignOtherHost, err := st.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: "tea-b", Name: "foreign-docker", Host: "docker.io", Username: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately omit OpenBao secret for foreignOtherHost too: neither host
	// mismatch nor missing secret may leak for another workspace's credential.

	assertNotFound := func(label, id string, err error) {
		t.Helper()
		const want = "registry credential not found"
		var coded *core.CodedError
		if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.NotFoundCode || err.Error() != want {
			t.Fatalf("%s(%q) = %v, want 404 NOT_FOUND %q", label, id, err, want)
		}
	}

	pulls := s.DeployPullSecretSource()
	missingID := "rgc-00000000000000000000"
	for _, tc := range []struct {
		label string
		ws    string
		image string
		id    string
	}{
		{"missing image", "tea-a", "ghcr.io/acme/app:1", missingID},
		{"foreign same host", "tea-a", "ghcr.io/acme/app:1", foreignSameHost.ID},
		{"foreign mismatched host without secret", "tea-a", "ghcr.io/acme/app:1", foreignOtherHost.ID},
		{"foreign docker build", "tea-a", "", foreignSameHost.ID},
		{"empty target workspace", "", "ghcr.io/acme/app:1", own.ID},
	} {
		id := tc.id
		assertNotFound("ValidatePullSecret/"+tc.label, id, pulls.ValidatePullSecret(ctx, tc.ws, tc.image, &id))
		_, _, matErr := pulls.MaterializePullSecret(ctx, tc.ws, app, tc.image, &id)
		assertNotFound("MaterializePullSecret/"+tc.label, id, matErr)
	}

	// Positive control: tea-a's own credential resolves through the scoped lookup.
	if err := pulls.ValidatePullSecret(ctx, "tea-a", "ghcr.io/acme/app:1", &own.ID); err != nil {
		t.Fatalf("own credential ValidatePullSecret = %v", err)
	}
}
