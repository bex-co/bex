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
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/registrylogin"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// pullsecret.go materializes a workspace's stored registry credential into a
// per-App, per-credential `kubernetes.io/dockerconfigjson` Secret (w2/m14/t002,
// w8/m529) — the same "bex-api creates the opaque Secret, the operator only
// references it" pattern the git clone-secret path already established (apps'
// copyCloneSecret). The operator never resolves which credential (if any)
// serves an image: it wires the release's pull Secret (App.ReleasePullSecret)
// into imagePullSecrets when set, and gives it to a Dockerfile build.

// registryHost resolves the registry hostname a plain image reference pulls
// against, following Docker's own reference-parsing rule: the first "/"-
// delimited segment is a registry host only if it contains a "." or ":" or is
// exactly "localhost" — any other shape ("nginx:latest", "acme/app:1.0") is a
// Docker Hub repository name with no explicit host, so it resolves against
// Docker Hub's canonical host.
func registryHost(image string) string {
	first, _, found := strings.Cut(image, "/")
	if found && (first == "localhost" || strings.ContainsAny(first, ".:")) {
		return foldRegistryHost(first)
	}
	return "docker.io"
}

// pullCredential is a resolved credential: where it signs in, and with what.
type pullCredential struct {
	id    string
	scope registryScope
	login registryread.Credential
}

// resolvePullCredential reads the credential a service selected, for image. A
// blank image (a Dockerfile build, whose FROM is not known here) checks no
// host. ok=false, nil error means the service selected none and pulls
// anonymously.
func (s *Service) resolvePullCredential(ctx context.Context, workspaceID, image string, credentialID *string) (cred pullCredential, ok bool, err error) {
	// No credential selected: the image is read anonymously, as on Render,
	// where a credential applies only to the services that choose it. A
	// workspace credential for the same host is never picked up by host
	// (w4/m301): it used to capture every public image from that host, so one
	// bad token broke unrelated deploys and could not be deleted. A blank id is
	// an explicit clear, which reads the same.
	if credentialID == nil || strings.TrimSpace(*credentialID) == "" {
		return pullCredential{}, false, nil
	}
	if !s.configured() {
		return pullCredential{}, false, core.ErrRegistryCredentialsUnavailable
	}
	id := strings.TrimSpace(*credentialID)
	var row store.RegistryCredential
	if workspaceID != "" {
		row, err = s.Store.GetRegistryCredential(ctx, workspaceID, id)
	} else {
		err = store.ErrNotFound
	}
	scope := scopeOf(row)
	switch {
	case errors.Is(err, store.ErrNotFound), err == nil && row.WorkspaceID != workspaceID:
		// Names what is missing, a registry credential: the image is not
		// (w8/354). Not the id the caller sent, which may be a secret pasted
		// into the wrong field (ADR006, w22/m1215). Scoping the lookup by
		// workspaceID also makes nonexistent and foreign-workspace ids answer
		// identically, closing the cross-tenant existence oracle
		// (w34-routine/175).
		return pullCredential{}, false, core.NotFound("registry credential")
	case err != nil:
		return pullCredential{}, false, err
	case strings.TrimSpace(image) != "" && !scope.serves(registryHost(image)):
		return pullCredential{}, false, fmt.Errorf("%w: %s", core.ErrBadRequest, scope.mismatch())
	}
	cred, err = s.storedCredential(ctx, row)
	return cred, err == nil, err
}

// storedCredential is row with its password from OpenBao. A metadata row whose
// secret is gone (deleted out-of-band, or a prior create's secret write rolled
// back after this read raced it) is refused rather than used with an empty
// password that would just fail every pull.
func (s *Service) storedCredential(ctx context.Context, row store.RegistryCredential) (pullCredential, error) {
	secretMap, err := s.Secret.Get(ctx, secretPath(row.WorkspaceID, row.ID))
	if err != nil {
		return pullCredential{}, err
	}
	password, ok := secretMap["password"]
	if !ok {
		return pullCredential{}, core.Err("registry credential " + row.ID + " has no stored secret")
	}
	scope := scopeOf(row)
	return pullCredential{id: row.ID, scope: scope, login: scope.login(row.Username, password)}, nil
}

// materializePullSecret ensures app has an up-to-date dockerconfigjson Secret
// for the credential it selected — the create/update-time hook apps.Service
// calls before writing the App CR (mirrors the clone-secret path). ok=false,
// nil error means it selected none. A non-nil error means materializing it
// failed, which the caller must surface rather than silently deploy without
// the pull secret it needs.
//
// Unexported and reached only through pullSecretSource (DeployPullSecretSource)
// on purpose: it authenticates via the deploy path's own authorization, not
// an Authorize call, so exposing it as a public Service verb would (rightly)
// trip TestAuthzGuardsEveryVerb — the same reason github.Service's cloneToken
// is unexported behind tokenSource.
func (s *Service) materializePullSecret(ctx context.Context, workspaceID string, app *appv1alpha1.App, image string, credentialID *string) (secretName string, ok bool, err error) {
	cred, ok, err := s.resolvePullCredential(ctx, workspaceID, image, credentialID)
	if err != nil || !ok {
		return "", ok, err
	}
	name, err := s.writePullSecret(ctx, app, image, cred)
	return name, err == nil, err
}

// writePullSecret writes cred's pull Secret for app and returns its name. One
// Secret per credential: materializing B never rewrites the A that a serving
// release, its Restart or a rollback to it pulls with (w8/m529).
func (s *Service) writePullSecret(ctx context.Context, app *appv1alpha1.App, image string, cred pullCredential) (string, error) {
	hosts, err := s.pullHosts(ctx, app, cred.scope, image)
	if err != nil {
		return "", err
	}
	sec, err := s.ensurePullSecret(ctx, app, hosts, cred, "")
	if err != nil {
		return "", err
	}
	return sec.Name, nil
}

// pullHosts are the hosts app's pull Secret signs in to. A credential with a
// host has that one. One without is written per host, as a kubelet reads it,
// for the images app runs now and next: image, the release about to open; the
// saved image and the one a Restart or rollback selected, either of which a
// deploy in flight may still be pulling; and the serving release's, which has
// to pull again on another node if the new one fails. A build source's image
// is pulled by the services linked to it too, whose releases may be older. The
// Secret is written whole, so a host none of them uses is dropped.
func (s *Service) pullHosts(ctx context.Context, app *appv1alpha1.App, scope registryScope, image string) ([]string, error) {
	if scope.host != "" {
		return []string{scope.host}, nil
	}
	images := []string{image, app.Spec.Image, app.Status.Image}
	if selected := app.Spec.ReleaseConfig; selected != nil {
		images = append(images, selected.Image)
	}
	if core.IsBuildSource(app) {
		var services appv1alpha1.AppList
		if err := s.Client.List(ctx, &services, client.InNamespace(app.Namespace)); err != nil {
			return nil, err
		}
		for i := range services.Items {
			if link := services.Items[i].Spec.BuildSource; link != nil && link.Name == app.Name {
				images = append(images, link.Image, services.Items[i].Status.Image)
			}
		}
	}
	var hosts []string
	for _, used := range images {
		if host := registryHost(used); used != "" && scope.serves(host) && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return hosts, nil
}

func (s *Service) ensurePullSecret(ctx context.Context, app *appv1alpha1.App, hosts []string, cred pullCredential, rotationFrom string) (*corev1.Secret, error) {
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ExternalRegistryPullSecretName(app.Name, cred.id), Namespace: app.Namespace}}
	// No owner reference, deliberately: this can run as part of a brand-new
	// App's own Create call, before the App has a UID an owner reference could
	// point at (an owner reference with an empty UID is rejected by the API
	// server). Mirrors apps' clone-secret Secret, which has the identical
	// constraint and the identical fix: apps.Service.Delete deletes an App's
	// pull Secrets by LabelRegistryPullApp, and this package's Delete reaps a
	// credential's by LabelRegistryPullCredential.
	_, err := controllerutil.CreateOrUpdate(ctx, s.Client, sec, func() error {
		if current := sec.Labels[appv1alpha1.LabelRegistryPullCredential]; current != "" && current != cred.id {
			return core.NewConflictError("REGISTRY_CREDENTIAL_BINDING_CHANGED", "the pull credential changed; retry the operation", nil)
		}
		setPullSecret(sec, app.Name, hosts, cred)
		if rotationFrom != "" {
			if pending := sec.Labels[rotationFromLabel]; pending != "" && pending != rotationFrom {
				return core.NewConflictError("REGISTRY_CREDENTIAL_REPLACEMENT_PENDING", "finish the previous registry credential replacement first", nil)
			}
			sec.Labels[rotationFromLabel] = rotationFrom
		}
		return nil
	})
	return sec, err
}

func setPullSecret(sec *corev1.Secret, appName string, hosts []string, cred pullCredential) {
	if sec.Labels == nil {
		sec.Labels = map[string]string{}
	}
	// A tenant App must not be able to read the dockerconfig as an env or
	// volume Secret. The label protects that mount without affecting kubelet.
	sec.Labels[appv1alpha1.LabelProtectedFromTenantMount] = appv1alpha1.ProtectedFromTenantMount
	sec.Labels[appv1alpha1.LabelRegistryPullApp] = appName
	sec.Labels[appv1alpha1.LabelRegistryPullCredential] = cred.id
	sec.Type = corev1.SecretTypeDockerConfigJson
	sec.Data = map[string][]byte{corev1.DockerConfigJsonKey: dockerConfigJSON(hosts, cred.login)}
	if cred.scope.host == "" {
		// What a Dockerfile build signs in with, whose private bases name their
		// own hosts (registrylogin.Login).
		login, _ := json.Marshal(registrylogin.Login{Registry: cred.scope.registry, Username: cred.login.Username, Password: cred.login.Password}) // only strings — cannot fail
		sec.Data[registrylogin.SecretKey] = login
	}
}

// The marker covers the gap between saving a service binding and transferring
// the pull Secrets used by its already-deployed pod templates.
const rotationFromLabel = "app.bex.co/registry-rotation-from"

func (s *Service) finishReplacementPulls(ctx context.Context, app *appv1alpha1.App, marker *corev1.Secret, oldID string, hosts []string, candidate pullCredential) error {
	var secrets corev1.SecretList
	if err := s.Client.List(ctx, &secrets, client.InNamespace(app.Namespace), client.MatchingLabels{
		appv1alpha1.LabelRegistryPullApp:        app.Name,
		appv1alpha1.LabelRegistryPullCredential: oldID,
	}); err != nil {
		return err
	}
	for i := range secrets.Items {
		alias := &secrets.Items[i]
		setPullSecret(alias, app.Name, hosts, candidate)
		if err := s.Client.Update(ctx, alias); err != nil {
			return err
		}
	}
	delete(marker.Labels, rotationFromLabel)
	return s.Client.Update(ctx, marker)
}

// dockerConfigJSON builds the .dockerconfigjson payload kubelet/containerd
// read for registry auth: {"auths":{"<host>":{"username","password","auth"}}}
// — "auth" is the base64(username:password) form some pullers still expect
// alongside the plain fields. No host is a config that signs in nowhere.
//
// Docker Hub's login is there twice: kubelet matches docker.io, but a
// Dockerfile build's BuildKit looks only under the key `docker login` writes.
func dockerConfigJSON(hosts []string, login registryread.Credential) []byte {
	entry := map[string]string{
		"username": login.Username,
		"password": login.Password,
		"auth":     base64.StdEncoding.EncodeToString([]byte(login.Username + ":" + login.Password)),
	}
	auths := make(map[string]any, len(hosts))
	for _, host := range hosts {
		auths[host] = entry
		if host == "docker.io" {
			auths[authn.DefaultAuthKey] = entry
		}
	}
	b, _ := json.Marshal(map[string]any{"auths": auths}) // fixed shape, string values — cannot fail
	return b
}

// pullSecretSource adapts Service to apps.PullSecretSource (mirrors
// github.tokenSource) without exposing materializePullSecret as a public,
// authz-swept Service verb — the interface method itself must be exported for
// cross-package satisfaction, but the wrapper type is not a Service verb.
type pullSecretSource struct{ s *Service }

// ValidatePullSecret satisfies apps.PullSecretSource without writing any pull
// Secret.
func (p pullSecretSource) ValidatePullSecret(ctx context.Context, workspaceID, image string, credentialID *string) error {
	_, _, err := p.s.resolvePullCredential(ctx, workspaceID, image, credentialID)
	return err
}

// MaterializePullSecret satisfies apps.PullSecretSource.
func (p pullSecretSource) MaterializePullSecret(ctx context.Context, workspaceID string, app *appv1alpha1.App, image string, credentialID *string) (string, bool, error) {
	return p.s.materializePullSecret(ctx, workspaceID, app, image, credentialID)
}

// RegistryCredentialName supplies the safe summary metadata Render includes
// on service reads. Keep this on the deploy adapter rather than exporting a
// second unguarded Service verb; the caller has already authorized the App.
func (p pullSecretSource) RegistryCredentialName(ctx context.Context, workspaceID, credentialID string) (string, bool) {
	if p.s.Store == nil {
		return "", false
	}
	credential, err := p.s.Store.GetRegistryCredential(ctx, workspaceID, credentialID)
	if err != nil {
		return "", false
	}
	return credential.Name, true
}

// ResolveCredentialNames batch-resolves display names for a slice of credential
// ids owned by workspaceID (one query for the whole page). The workspace filter
// keeps enrichment within the caller's tenant — a foreign id resolves to
// nothing, not even its name. Unknown/foreign ids are silently omitted. Callers
// have already authorized each App that owns these ids.
func (p pullSecretSource) ResolveCredentialNames(ctx context.Context, workspaceID string, ids []string) map[string]string {
	if p.s.Store == nil || workspaceID == "" || len(ids) == 0 {
		return nil
	}
	creds, err := p.s.Store.GetRegistryCredentialsByIDs(ctx, workspaceID, ids)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(creds))
	for _, c := range creds {
		out[c.ID] = c.Name
	}
	return out
}

// FindCredentialIDByName resolves a workspace registry credential by display
// name — the reference form render.yaml's fromRegistryCreds uses (w8/m19).
// found=false with nil err means no credential carries the name; two sharing
// it is an error (the reference would be ambiguous). Deploy-adapter seam like
// the rest: the blueprint caller has already authorized the workspace verb.
func (p pullSecretSource) FindCredentialIDByName(ctx context.Context, workspaceID, name string) (string, bool, error) {
	if p.s.Store == nil {
		return "", false, core.ErrRegistryCredentialsUnavailable
	}
	rows, err := p.s.Store.ListRegistryCredentials(ctx, workspaceID)
	if err != nil {
		return "", false, err
	}
	var id string
	for _, c := range rows {
		if c.Name != name {
			continue
		}
		if id != "" {
			return "", false, fmt.Errorf("%w: registry credential name %q is ambiguous (multiple credentials share it); bind by id through the service API instead", core.ErrBadRequest, name)
		}
		id = c.ID
	}
	return id, id != "", nil
}

// DeployPullSecretSource returns the deploy path's pull-secret seam (wired
// onto apps.Service in the composition root).
func (s *Service) DeployPullSecretSource() pullSecretSource { return pullSecretSource{s} }

// RefreshHistoricalPullSecret refreshes the credential behind a historical
// template, for the release that runs image. Only an operational Secret
// already belonging to the App can redirect an old binding to its explicit
// replacement. image is never refused here: it may be bex's own copy, which no
// external credential pulls. It returns that Secret and the credential it now
// holds: id, or its replacement.
func (p pullSecretSource) RefreshHistoricalPullSecret(ctx context.Context, workspaceID string, app *appv1alpha1.App, image, id string) (appv1alpha1.ReleaseRegistryBinding, error) {
	name := appv1alpha1.ExternalRegistryPullSecretName(app.Name, id)
	var secret corev1.Secret
	err := p.s.Client.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &secret)
	if err != nil && !apierrors.IsNotFound(err) {
		return appv1alpha1.ReleaseRegistryBinding{}, err
	}
	replacement := ""
	if err == nil && secret.Type == corev1.SecretTypeDockerConfigJson &&
		secret.Labels[appv1alpha1.LabelProtectedFromTenantMount] == appv1alpha1.ProtectedFromTenantMount &&
		secret.Labels[appv1alpha1.LabelRegistryPullApp] == app.Name {
		if current := secret.Labels[appv1alpha1.LabelRegistryPullCredential]; current != id {
			replacement = current
		}
	}
	current := cmp.Or(replacement, id)
	cred, _, err := p.s.resolvePullCredential(ctx, workspaceID, "", &current)
	if err != nil {
		return appv1alpha1.ReleaseRegistryBinding{}, err
	}
	refreshed := appv1alpha1.ReleaseRegistryBinding{CredentialID: current, PullSecret: name}
	if replacement == "" {
		_, err := p.s.writePullSecret(ctx, app, image, cred)
		return refreshed, err
	}
	hosts, err := p.s.pullHosts(ctx, app, cred.scope, image)
	if err != nil {
		return appv1alpha1.ReleaseRegistryBinding{}, err
	}
	setPullSecret(&secret, app.Name, hosts, cred)
	return refreshed, p.s.Client.Update(ctx, &secret)
}

// appsBoundToCredential lists Apps in workspaceID's namespace that select
// the credential explicitly (spec.registryCredentialId), the only way an App
// uses a credential (w4/m301). A credential still bound is refused delete: the
// service would lose the credential its next deploy pulls with (w4/029.md
// #12). An App whose deletion has begun no longer counts: the service is gone
// on every read, and its Secrets are reaped with it (w4/599).
func (s *Service) appsBoundToCredential(ctx context.Context, workspaceID, id string) ([]appv1alpha1.App, error) {
	var list appv1alpha1.AppList
	opts := []client.ListOption{client.InNamespace(s.AppNamespace(workspaceID))}
	// DefaultTenant is the legacy store-off/shared-namespace mode (mirrors
	// TenantNamespace's own special case): Apps there carry no LabelTenant, so
	// namespace scoping alone is correct and a label filter would find nothing.
	if workspaceID != "" && workspaceID != core.DefaultTenant {
		opts = append(opts, client.MatchingLabels{core.LabelTenant: workspaceID})
	}
	if err := s.Client.List(ctx, &list, opts...); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list.Items, func(a appv1alpha1.App) bool {
		return a.DeletionTimestamp != nil || !usesRegistryCredential(&a, id)
	}), nil
}

func usesRegistryCredential(app *appv1alpha1.App, id string) bool {
	return app.Spec.RegistryCredentialID != nil && strings.TrimSpace(*app.Spec.RegistryCredentialID) == id
}

func (s *Service) pendingRotationSecrets(ctx context.Context, workspaceID, id string) ([]corev1.Secret, error) {
	var list corev1.SecretList
	err := s.Client.List(ctx, &list, client.InNamespace(s.AppNamespace(workspaceID)), client.MatchingLabels{rotationFromLabel: id})
	return list.Items, err
}

// reapCredentialPullSecrets deletes every per-App copy of credential id in
// workspaceID's namespace once no App binds it (w8/m529): each still holds the
// password, and carries no owner reference to reap it. A release that went
// live with the credential pulls anonymously from then on, as a deleted
// credential leaves nothing to pull with.
func (s *Service) reapCredentialPullSecrets(ctx context.Context, workspaceID, id string) error {
	return s.DeleteListed(ctx, &corev1.SecretList{}, client.InNamespace(s.AppNamespace(workspaceID)),
		client.MatchingLabels{appv1alpha1.LabelRegistryPullCredential: id})
}

// mismatch is why the credential cannot pull an image on another registry: a
// deploy's refusal, and the reason a registry check reports. It names the
// credential's own host or registry, never the image's (ADR006, w22/m1215).
func (r registryScope) mismatch() string {
	return "the registry credential is for " + r.name() + "; it cannot pull from another registry"
}
