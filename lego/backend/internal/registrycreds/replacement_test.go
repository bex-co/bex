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
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/registryread/registrytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRegistryCredentialReplacementResumesAndKeepsHistoricalPulls(t *testing.T) {
	s, registry, _ := imageCheckService(t)
	ctx := t.Context()
	registry.Push("private/service:1", registryread.DefaultPlatform)
	img := registrytest.Ref("private/service:1")
	candidate := CreateRequest{Host: registrytest.Host, Username: registrytest.Username, Secret: registrytest.Password}
	oldRequest := candidate
	oldRequest.Secret = "superseded-token"
	old, err := s.Create(ctx, oldRequest)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: img, RegistryCredentialID: &old.ID},
		}
		if err := s.Client.Create(ctx, app); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, img, &old.ID); err != nil || !ok {
			t.Fatalf("materialize serving pull Secret: ok %v, err %v", ok, err)
		}
	}
	bindings, err := s.ServicesForRegistryCredential(ctx, old.ID)
	if err != nil || len(bindings) != 2 {
		t.Fatalf("bindings: %v, %v", bindings, err)
	}
	bad := candidate
	bad.Secret = "wrong-for-the-registry"
	result, err := s.ValidateRegistryCredentialUpdate(ctx, old.ID, "", &bad)
	if err != nil || result.Valid || len(result.InvalidServices) != 2 {
		t.Fatalf("invalid candidate: %+v, %v", result, err)
	}
	result, err = s.ValidateRegistryCredentialUpdate(ctx, old.ID, "", &candidate)
	if err != nil || !result.Valid {
		t.Fatalf("valid candidate: %+v, %v", result, err)
	}
	if count, err := s.Store.CountRegistryCredentials(ctx, core.DefaultTenant); err != nil || count != 1 {
		t.Fatalf("preflight wrote credential: count=%d, %v", count, err)
	}
	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "build-source", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Image: img, RegistryCredentialID: &old.ID},
	}
	if err := s.Client.Create(ctx, carrier); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ServicesForRegistryCredential(ctx, old.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("a build-source binding needs its own editor before service replacement: %v", err)
	}
	if err := s.Client.Delete(ctx, carrier); err != nil {
		t.Fatal(err)
	}
	replacement, err := s.Create(ctx, candidate)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.Store.CreateRegistryCredential(ctx, store.RegistryCredential{WorkspaceID: "other-workspace", Name: "foreign", Host: candidate.Host, Username: candidate.Username})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ValidateRegistryCredentialUpdate(ctx, old.ID, foreign.ID, nil); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign replacement: %v", err)
	}

	interrupted := errors.New("interrupted source write")
	calls := 0
	s.Client = &interruptedAliasWrite{Client: s.Client, oldID: old.ID, newID: replacement.ID, remaining: 2, failure: interrupted}
	s.RebindService = func(ctx context.Context, name, oldID, newID string) error {
		calls++
		var app appv1alpha1.App
		if err := s.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &app); err != nil {
			return err
		}
		if app.Spec.RegistryCredentialID == nil || *app.Spec.RegistryCredentialID != oldID {
			t.Fatal("rotation retried an already-completed binding")
		}
		app.Spec.RegistryCredentialID = &newID
		return s.Client.Update(ctx, &app)
	}
	if err := s.UpdateRegistryCredentialOnServices(ctx, old.ID, replacement.ID); !errors.Is(err, interrupted) {
		t.Fatalf("first update: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected both saved bindings to move before the failure, got %d", calls)
	}
	if err := s.Delete(ctx, old.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("delete while one service is attached: %v", err)
	}
	if err := s.UpdateRegistryCredentialOnServices(ctx, old.ID, replacement.ID); err != nil || calls != 2 {
		t.Fatalf("retry: calls=%d err=%v", calls, err)
	}
	if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant,
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "one", Namespace: "default"}}, img, &old.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("a stale pull refresh should not overwrite the replacement: %v", err)
	}
	if err := s.Delete(ctx, old.ID); err != nil {
		t.Fatalf("delete after moving both bindings: %v", err)
	}
	if _, err := s.Get(ctx, old.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("old credential remains available: %v", err)
	}

	pulls := s.DeployPullSecretSource()
	for _, name := range []string{"one", "two"} {
		app := &appv1alpha1.App{}
		if err := s.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, app); err != nil {
			t.Fatal(err)
		}
		if app.Spec.Image != img || app.Spec.RegistryCredentialID == nil || *app.Spec.RegistryCredentialID != replacement.ID {
			t.Fatalf("unexpected source or binding for %s", name)
		}
		historical, err := pulls.RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, img, old.ID)
		if err != nil || historical != (appv1alpha1.ReleaseRegistryBinding{CredentialID: replacement.ID, PullSecret: appv1alpha1.ExternalRegistryPullSecretName(name, old.ID)}) {
			t.Fatalf("refresh historical pull for %s: %+v, %v", name, historical, err)
		}
		var secret corev1.Secret
		if err := s.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: historical.PullSecret}, &secret); err != nil {
			t.Fatal(err)
		}
		want := dockerConfigJSON([]string{candidate.Host}, registryread.Credential{Username: candidate.Username, Password: candidate.Secret})
		if string(secret.Data[corev1.DockerConfigJsonKey]) != string(want) ||
			secret.Labels[appv1alpha1.LabelRegistryPullCredential] != replacement.ID {
			t.Fatalf("historical Secret for %s did not switch to the replacement", name)
		}
	}
}

// Validate is the apply's preview: when a service's rotation already selected
// another credential, the preview refuses exactly as the apply does instead
// of reporting Valid and letting the apply fail after the user acted on it.
func TestRegistryCredentialReplacementPreviewRefusesPendingRotation(t *testing.T) {
	s, registry, _ := imageCheckService(t)
	ctx := t.Context()
	registry.Push("private/service:1", registryread.DefaultPlatform)
	img := registrytest.Ref("private/service:1")
	mk := func(secret string) CreateRequest {
		return CreateRequest{Host: registrytest.Host, Username: registrytest.Username, Secret: secret}
	}
	old, err := s.Create(ctx, mk("old-token"))
	if err != nil {
		t.Fatal(err)
	}
	selected, err := s.Create(ctx, mk(registrytest.Password))
	if err != nil {
		t.Fatal(err)
	}
	divergent, err := s.Create(ctx, mk(registrytest.Password))
	if err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "one", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: img, RegistryCredentialID: &old.ID},
	}
	if err := s.Client.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	// An interrupted rotation toward `selected` left its marker behind: the
	// pull Secret for the replacement carries rotation-from=old.
	marker := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      appv1alpha1.ExternalRegistryPullSecretName("one", selected.ID),
			Namespace: "default",
			Labels: map[string]string{
				rotationFromLabel:                       old.ID,
				appv1alpha1.LabelRegistryPullApp:        "one",
				appv1alpha1.LabelRegistryPullCredential: selected.ID,
			},
		},
		Type: corev1.SecretTypeDockerConfigJson,
	}
	if err := s.Client.Create(ctx, marker); err != nil {
		t.Fatal(err)
	}
	pendingCode := func(err error) string {
		var coded *core.CodedError
		if errors.As(err, &coded) {
			return coded.Code
		}
		return ""
	}
	if result, err := s.ValidateRegistryCredentialUpdate(ctx, old.ID, divergent.ID, nil); err == nil {
		t.Fatalf("validate toward a credential the pending rotation did not select: Valid=%v, want the REGISTRY_CREDENTIAL_REPLACEMENT_PENDING refusal", result.Valid)
	} else if got := pendingCode(err); got != "REGISTRY_CREDENTIAL_REPLACEMENT_PENDING" {
		t.Fatalf("validate error code = %q, want REGISTRY_CREDENTIAL_REPLACEMENT_PENDING (%v)", got, err)
	}
	s.RebindService = func(ctx context.Context, name, oldID, newID string) error {
		t.Fatal("refused replacement must not rebind a service")
		return nil
	}
	if err := s.UpdateRegistryCredentialOnServices(ctx, old.ID, divergent.ID); pendingCode(err) != "REGISTRY_CREDENTIAL_REPLACEMENT_PENDING" {
		t.Fatalf("apply error code = %q, want REGISTRY_CREDENTIAL_REPLACEMENT_PENDING (%v)", pendingCode(err), err)
	}
	// The rotation the marker selected still validates: preview and apply agree.
	if result, err := s.ValidateRegistryCredentialUpdate(ctx, old.ID, selected.ID, nil); err != nil || !result.Valid {
		t.Fatalf("validate toward the selected credential: %+v, %v", result, err)
	}
}

type interruptedAliasWrite struct {
	client.Client
	oldID, newID string
	remaining    int
	failure      error
}

func (c *interruptedAliasWrite) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	if c.failure != nil {
		if sec, ok := obj.(*corev1.Secret); ok &&
			sec.Labels[appv1alpha1.LabelRegistryPullCredential] == c.newID &&
			sec.Name == appv1alpha1.ExternalRegistryPullSecretName(sec.Labels[appv1alpha1.LabelRegistryPullApp], c.oldID) {
			c.remaining--
			if c.remaining == 0 {
				err := c.failure
				c.failure = nil
				return err
			}
		}
	}
	return c.Client.Update(ctx, obj, opts...)
}
