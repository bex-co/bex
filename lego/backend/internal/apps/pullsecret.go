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
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// PullSecretSource resolves a workspace's stored external-registry credential
// into a materialized docker-config Secret for an App's runtime image or
// Dockerfile build (registrycreds.Service satisfies it — w2/m14, w6/m34). nil
// on the apps Service => registry credentials are off, unchanged.
type PullSecretSource interface {
	// ValidatePullSecret resolves the same workspace/host binding and stored
	// password as MaterializePullSecret without writing a Kubernetes Secret.
	// Update Source uses this read-only path so saving future source intent cannot
	// alter credentials used by the active release.
	ValidatePullSecret(ctx context.Context, workspaceID, image string, credentialID *string) error
	// MaterializePullSecret upserts (and returns the name of) a dockerconfigjson
	// Secret in a's namespace for the credential credentialID names, Render's
	// explicit binding. An image on a registry it does not serve is refused; a
	// Dockerfile build passes an empty image, whose private bases only the build
	// knows. ok=false (nil err) means a selected none (nil or empty) and pulls
	// anonymously. A non-nil err means the credential could not be
	// materialized, which the caller must surface.
	MaterializePullSecret(ctx context.Context, workspaceID string, a *appv1alpha1.App, image string, credentialID *string) (secretName string, ok bool, err error)
	// RefreshHistoricalPullSecret rewrites the pull Secret of a release that ran
	// image and pulled with credentialID, from the stored token of that
	// credential or of the one that replaced it, and returns the Secret and the
	// credential it holds.
	RefreshHistoricalPullSecret(ctx context.Context, workspaceID string, a *appv1alpha1.App, image, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error)
	// ResolveCredentialNames batch-resolves names for a slice of credential ids
	// owned by workspaceID (one query for the page). Foreign/unknown ids are
	// silently omitted — the workspace filter keeps enrichment within the tenant.
	ResolveCredentialNames(ctx context.Context, workspaceID string, ids []string) map[string]string
	// FindCredentialIDByName resolves a workspace credential by its display
	// name — the reference form render.yaml's registryCredential/image.creds
	// use (fromRegistryCreds: {name}). found=false (nil err) means no such
	// name; an ambiguous name (two credentials sharing it) is an error.
	FindCredentialIDByName(ctx context.Context, workspaceID, name string) (id string, found bool, err error)
}

// validateExternalRegistryCredential performs the same applicability checks as
// ensureExternalRegistryPullSecret, but leaves the active release's deterministic
// pull Secret untouched. The next deploy materializes the validated binding.
func (s *Service) validateExternalRegistryCredential(ctx context.Context, a *appv1alpha1.App) error {
	if resolve, err := s.registryCredentialApplies(a); !resolve || err != nil {
		return err
	}
	return pullSecretErr("validating", a.Spec.Image, s.RegistryCreds.ValidatePullSecret(ctx, s.AppWorkspace(ctx, a), a.Spec.Image, a.Spec.RegistryCredentialID))
}

// pullSecretErr answers a public refusal with its own message, which names the
// registry credential at fault: wrapped in "…registry pull secret for <image>",
// an unknown credential id read as a missing image (w8/354). Only an internal
// failure, whose text never reaches the caller, keeps the image for the log.
func pullSecretErr(verb, image string, err error) error {
	if err == nil || core.IsPublicError(err) {
		return err
	}
	return fmt.Errorf("%s registry pull secret for %s: %w", verb, image, err)
}

// registryCredentialApplies is the applicability check validation and
// materialization share: whether a has a registry credential to resolve, and
// the refusal when it binds one it cannot use or the platform cannot resolve.
func (s *Service) registryCredentialApplies(a *appv1alpha1.App) (bool, error) {
	credentialSet := a.Spec.RegistryCredentialID != nil && strings.TrimSpace(*a.Spec.RegistryCredentialID) != ""
	if a.Spec.Image == "" && !credentialSet {
		return false, nil
	}
	if a.Spec.Image == "" && !core.IsDockerfileBuild(a.Spec) {
		return false, fmt.Errorf("%w: registryCredentialId only applies to an image-backed or Dockerfile-built service", core.ErrBadRequest)
	}
	if s.RegistryCreds == nil {
		if credentialSet {
			return false, core.ErrRegistryCredentialsUnavailable
		}
		return false, nil
	}
	return true, nil
}

// ensureExternalRegistryPullSecret resolves and materializes the docker-config
// Secret for an App's runtime image or Dockerfile build, returning the name to
// set as spec.externalRegistryPullSecret.
// Mirrors ensureCloneSecret's shape: the caller sets the spec field itself
// (as part of its own patch/create diff), this only materializes the Secret
// and resolves the name.
//
// Only an explicitly bound credential is materialized. A repo-backed
// Dockerfile build has no image reference to name its private FROM registries,
// so the operator hands the credential to BuildKit alone, which asks for it
// per host. Native and buildpack runtimes reject an explicit binding by name
// rather than accepting authentication they cannot use.
func (s *Service) ensureExternalRegistryPullSecret(ctx context.Context, a *appv1alpha1.App) (string, error) {
	if resolve, err := s.registryCredentialApplies(a); !resolve || err != nil {
		return "", err
	}
	name, ok, err := s.RegistryCreds.MaterializePullSecret(ctx, s.AppWorkspace(ctx, a), a, a.Spec.Image, a.Spec.RegistryCredentialID)
	if err != nil {
		return "", pullSecretErr("materializing", a.Spec.Image, err)
	}
	if !ok {
		return "", nil
	}
	return name, nil
}

// deployPullSecretBridge gives deploys.Service the deploy-time materialization
// path without exposing an unauthenticated public Service verb.
type deployPullSecretBridge struct{ svc *Service }

func (b deployPullSecretBridge) EnsurePullSecret(ctx context.Context, a *appv1alpha1.App) (string, error) {
	return b.svc.ensureExternalRegistryPullSecret(ctx, a)
}

// EnsureCredentialPullSecret refreshes credentialID's pull Secret for a from
// its stored token, for a Restart or rollback whose release runs image and
// recorded that credential (w8/m529): a rotated token is used, as a new pull
// on Render would. image names the host of a credential that has none; it may
// be a digest in bex's own registry, which the credential does not serve and
// the release does not pull with it. It returns the Secret and the credential
// it holds, which is another one once credentialID was replaced. Neither means
// the credential is gone (deleted, or no longer this workspace's), and the
// release pulls anonymously.
func (b deployPullSecretBridge) EnsureCredentialPullSecret(ctx context.Context, a *appv1alpha1.App, image, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error) {
	if b.svc.RegistryCreds == nil {
		return appv1alpha1.ReleaseRegistryBinding{}, core.ErrRegistryCredentialsUnavailable
	}
	binding, err := b.svc.RegistryCreds.RefreshHistoricalPullSecret(ctx, b.svc.AppWorkspace(ctx, a), a, image, credentialID)
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
		return appv1alpha1.ReleaseRegistryBinding{}, nil
	}
	return binding, err
}

func (s *Service) DeployPullSecretPreparer() deployPullSecretBridge {
	return deployPullSecretBridge{s}
}

// deleteExternalRegistryPullSecrets removes every registry-pull Secret of an
// App on service delete: one per credential it used (w8/m529), and the legacy
// per-App one. An absent Secret (no credential ever bound, or registry
// credentials are off) is not an error. Needed because the Secrets carry no
// ownerRef (see registrycreds.materializePullSecret's doc comment) — the App
// CR's delete cascade wouldn't reach them otherwise.
func (s *Service) deleteExternalRegistryPullSecrets(ctx context.Context, namespace, app string) error {
	if err := s.DeleteListed(ctx, &corev1.SecretList{}, client.InNamespace(namespace), client.MatchingLabels{appv1alpha1.LabelRegistryPullApp: app}); err != nil {
		return err
	}
	legacy := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.LegacyExternalRegistryPullSecretName(app), Namespace: namespace}}
	return client.IgnoreNotFound(s.Client.Delete(ctx, legacy))
}
