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
	"fmt"
	"maps"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type boundService struct {
	ID   string
	Name string
	Slug string
}

func viewBoundService(app *appv1alpha1.App) boundService {
	var slug string
	switch app.Spec.Type {
	case appv1alpha1.TypeWebService:
		slug = "web"
	case appv1alpha1.TypePrivateService:
		slug = "pserv"
	case appv1alpha1.TypeBackgroundWorker:
		slug = "worker"
	case appv1alpha1.TypeCronJob:
		slug = "cron"
	case appv1alpha1.TypeStaticSite:
		slug = "static"
	}
	return boundService{
		ID:   core.AppPublicID(app),
		Name: core.DisplayedAppName(app),
		Slug: slug,
	}
}

type replacementValidation struct {
	Valid           bool
	InvalidServices []boundService
}

func (s *Service) managementCredential(ctx context.Context, id, verb string) (context.Context, store.RegistryCredential, error) {
	ctx, err := s.scopeCredential(ctx, id)
	if err != nil {
		return ctx, store.RegistryCredential{}, err
	}
	if err := s.AuthorizeAs(ctx, verb, core.RelCanManage); err != nil {
		return ctx, store.RegistryCredential{}, err
	}
	if !s.configured() {
		return ctx, store.RegistryCredential{}, core.ErrRegistryCredentialsUnavailable
	}
	row, err := s.Store.GetRegistryCredential(ctx, s.WorkspaceOrDefault(ctx), id)
	return ctx, row, mapStoreErr(err)
}

// ServicesForRegistryCredential lists the bindings an admin must move before
// deleting a workspace credential.
func (s *Service) ServicesForRegistryCredential(ctx context.Context, id string) ([]boundService, error) {
	ctx, row, err := s.managementCredential(ctx, id, "registrycreds.ServicesForRegistryCredential")
	if err != nil {
		return nil, err
	}
	bindings, err := s.serviceReplacementBindings(ctx, row)
	if err != nil {
		return nil, err
	}
	out := make([]boundService, 0, len(bindings))
	for i := range bindings {
		out = append(out, viewBoundService(&bindings[i].app))
	}
	return out, nil
}

// ValidateRegistryCredentialUpdate checks a possible replacement without
// creating the new credential or changing any existing binding.
func (s *Service) ValidateRegistryCredentialUpdate(ctx context.Context, id, existingID string, newCredential *CreateRequest) (replacementValidation, error) {
	ctx, row, err := s.managementCredential(ctx, id, "registrycreds.ValidateRegistryCredentialUpdate")
	if err != nil {
		return replacementValidation{}, err
	}
	bindings, err := s.serviceReplacementBindings(ctx, row)
	if err != nil {
		return replacementValidation{}, err
	}
	candidate, err := s.replacementCandidate(ctx, row, existingID, newCredential)
	if err != nil {
		return replacementValidation{}, err
	}
	validation, err := s.checkReplacementImages(ctx, row, bindings, candidate)
	if err != nil || !validation.Valid {
		return validation, err
	}
	// The apply refuses a replacement another rotation already selected for
	// these services, so the preview refuses it too: a green preview the
	// apply then rejects wastes the user's replacement (created or chosen on
	// the preview's word). A replacement that names no existing credential
	// can never match a pending selection, so any pending rotation blocks it.
	if err := checkNoForeignPendingRotation(bindings, existingID); err != nil {
		return replacementValidation{}, err
	}
	return validation, nil
}

// checkNoForeignPendingRotation refuses a replacement the apply would refuse:
// a binding whose in-progress rotation already selected another credential.
// Shared by the preview and the apply so the two never disagree about which
// target may proceed.
func checkNoForeignPendingRotation(bindings []replacementBinding, newID string) error {
	for _, binding := range bindings {
		if binding.pendingTarget != "" && binding.pendingTarget != newID {
			return core.NewConflictError("REGISTRY_CREDENTIAL_REPLACEMENT_PENDING", "retry with the replacement credential already selected for these services", nil)
		}
	}
	return nil
}

type replacementBinding struct {
	app           appv1alpha1.App
	pendingTarget string
}

func (s *Service) serviceReplacementBindings(ctx context.Context, row store.RegistryCredential) ([]replacementBinding, error) {
	bindings, err := s.replacementBindings(ctx, row)
	if err != nil {
		return nil, err
	}
	for i := range bindings {
		if core.IsBuildSource(&bindings[i].app) {
			return nil, core.NewConflictError("REGISTRY_CREDENTIAL_BUILD_SOURCE_IN_USE",
				"update the registry credential on its build sources before replacing it for services", nil)
		}
	}
	return bindings, nil
}

func (s *Service) replacementBindings(ctx context.Context, row store.RegistryCredential) ([]replacementBinding, error) {
	apps, err := s.appsBoundToCredential(ctx, row.WorkspaceID, row.ID)
	if err != nil {
		return nil, err
	}
	pending, err := s.pendingRotationSecrets(ctx, row.WorkspaceID, row.ID)
	if err != nil {
		return nil, err
	}

	bindings := make([]replacementBinding, 0, len(apps)+len(pending))
	targets := make(map[string]string, len(pending))
	for i := range pending {
		labels := pending[i].Labels
		targets[labels[appv1alpha1.LabelRegistryPullApp]] = labels[appv1alpha1.LabelRegistryPullCredential]
	}
	for i := range apps {
		app := &apps[i]
		bindings = append(bindings, replacementBinding{app: *app, pendingTarget: targets[app.Name]})
		delete(targets, app.Name)
	}
	for name, target := range targets {
		var app appv1alpha1.App
		err := s.Client.Get(ctx, client.ObjectKey{Namespace: s.AppNamespace(row.WorkspaceID), Name: name}, &app)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if app.DeletionTimestamp == nil {
			bindings = append(bindings, replacementBinding{app: app, pendingTarget: target})
		}
	}
	return bindings, nil
}

type bindingImage struct {
	uid, image, serving, pending string
}

func bindingImages(bindings []replacementBinding) map[string]bindingImage {
	result := make(map[string]bindingImage, len(bindings))
	for _, b := range bindings {
		result[b.app.Name] = bindingImage{
			uid: string(b.app.UID), image: b.app.Spec.Image, serving: b.app.Status.Image, pending: b.pendingTarget,
		}
	}
	return result
}

// UpdateRegistryCredentialOnServices moves the old credential's explicit
// bindings. Completed moves disappear from the next retry's input.
func (s *Service) UpdateRegistryCredentialOnServices(ctx context.Context, oldID, newID string) error {
	ctx, row, err := s.managementCredential(ctx, oldID, "registrycreds.UpdateRegistryCredentialOnServices")
	if err != nil {
		return err
	}
	if s.RebindService == nil {
		return core.ErrRegistryCredentialsUnavailable
	}
	ctx = core.WithWorkspace(ctx, row.WorkspaceID)
	bindings, err := s.serviceReplacementBindings(ctx, row)
	if err != nil {
		return err
	}
	candidate, err := s.replacementCandidate(ctx, row, newID, nil)
	if err != nil {
		return err
	}
	validation, err := s.checkReplacementImages(ctx, row, bindings, candidate)
	if err != nil {
		return err
	}
	if !validation.Valid {
		return core.NewConflictError("REGISTRY_CREDENTIAL_REPLACEMENT_INVALID",
			"the replacement registry credential cannot pull all affected images", nil)
	}
	validated := bindingImages(bindings)
	return core.WithTenantAdvisoryLock(ctx, s.Workspace, row.WorkspaceID, func(ctx context.Context) error {
		if err := s.AuthorizeFresh(ctx, core.RelCanManage); err != nil {
			return err
		}
		if _, err := s.Store.GetRegistryCredential(ctx, row.WorkspaceID, oldID); err != nil {
			return mapStoreErr(err)
		}
		current, err := s.serviceReplacementBindings(ctx, row)
		if err != nil {
			return err
		}
		freshCandidate, err := s.replacementCandidate(ctx, row, newID, nil)
		if err != nil {
			return err
		}
		if freshCandidate != candidate || !maps.Equal(bindingImages(current), validated) {
			return core.NewConflictError("REGISTRY_CREDENTIAL_BINDING_CHANGED",
				"the replacement or its services changed during validation; retry the operation", nil)
		}
		if err := checkNoForeignPendingRotation(current, newID); err != nil {
			return err
		}

		for i := range current {
			app := &current[i].app
			if err := s.AuthorizeAppFresh(ctx, core.RelCanCreate, app); err != nil {
				return err
			}
			hosts, err := s.pullHosts(ctx, app, candidate.scope, app.Spec.Image)
			if err != nil {
				return err
			}
			marker, err := s.ensurePullSecret(ctx, app, hosts, candidate, oldID)
			if err != nil {
				return err
			}
			if usesRegistryCredential(app, oldID) {
				if err := s.RebindService(ctx, core.AppPublicID(app), oldID, newID); err != nil {
					return err
				}
			}
			if err := s.finishReplacementPulls(ctx, app, marker, oldID, hosts, candidate); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) checkReplacementImages(ctx context.Context, row store.RegistryCredential, bindings []replacementBinding, candidate pullCredential) (replacementValidation, error) {
	result := replacementValidation{Valid: true, InvalidServices: []boundService{}}
	if len(bindings) == 0 {
		return result, nil
	}
	checker := s.imageChecker()
	release, ok := checker.Acquire(row.WorkspaceID)
	if !ok {
		return replacementValidation{}, core.NewTooManyRequestsError(CodeImageCheckLimit,
			"this workspace is already checking as many images as it may at once; try again in a moment", nil)
	}
	defer release()
	old := scopeOf(row)
	checked := map[string]bool{}
	for i := range bindings {
		app := &bindings[i].app
		// A credential held to one host cannot be shown to serve the private
		// bases a build reads with one that serves its whole registry: the
		// Dockerfile names them.
		if old.host == "" && candidate.scope.host != "" && app.Spec.Image == "" && core.IsDockerfileBuild(app.Spec) {
			result.Valid = false
			result.InvalidServices = append(result.InvalidServices, viewBoundService(app))
			continue
		}
		// A Dockerfile build supplies its FROM images at build time; its
		// platform-built serving image does not use this external credential.
		serving := app.Status.Image
		if store.PlatformImage(serving) || (serving != "" && !old.serves(registryHost(serving))) {
			serving = ""
		}
		for _, image := range []string{app.Spec.Image, serving} {
			if image == "" {
				continue
			}
			valid, seen := checked[image]
			if !seen {
				valid = store.ValidateImage(image) == nil && candidate.scope.serves(registryHost(image)) &&
					checker.Check(ctx, image, &candidate.login).Deployable
				checked[image] = valid
			}
			if !valid {
				result.Valid = false
				result.InvalidServices = append(result.InvalidServices, viewBoundService(app))
				break
			}
		}
	}
	return result, nil
}

// replacementCandidate is the credential that would replace current: a stored
// one, or one not created yet.
func (s *Service) replacementCandidate(ctx context.Context, current store.RegistryCredential, existingID string, newCredential *CreateRequest) (pullCredential, error) {
	if (existingID == "") == (newCredential == nil) {
		return pullCredential{}, fmt.Errorf("%w: choose one replacement credential", core.ErrBadRequest)
	}
	if existingID != "" {
		if existingID == current.ID {
			return pullCredential{}, fmt.Errorf("%w: choose a different registry credential", core.ErrBadRequest)
		}
		row, err := s.Store.GetRegistryCredential(ctx, current.WorkspaceID, existingID)
		if err != nil {
			return pullCredential{}, mapStoreErr(err)
		}
		scope := scopeOf(row)
		if err := scope.checkReplaces(scopeOf(current)); err != nil {
			return pullCredential{}, err
		}
		if row.ExpiresAt != nil && !s.Now().Before(*row.ExpiresAt) {
			return pullCredential{}, fmt.Errorf("%w: replacement credential has expired", core.ErrBadRequest)
		}
		return s.storedCredential(ctx, row)
	}

	req, err := normalizeCreateCredential(*newCredential)
	if err != nil {
		return pullCredential{}, err
	}
	if req.OwnerID != "" && req.OwnerID != current.WorkspaceID {
		return pullCredential{}, core.ErrForbidden
	}
	scope := registryScope{registry: req.Registry, host: req.Host}
	if err := scope.checkReplaces(scopeOf(current)); err != nil {
		return pullCredential{}, err
	}
	return pullCredential{scope: scope, login: scope.login(req.Username, req.Secret)}, nil
}
