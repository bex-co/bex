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
	"maps"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refuseStackMaintenancePages judges the maintenance page each existing
// service the plan re-applies keeps or declares (checkStackMaintenanceMode)
// as the apply judges it at the service's own write: in the apply's order,
// on the hosts the services before it leave (finals), so a page on a host the
// file gives the service itself or another service by then is refused before
// the sync's first write (w22/m1210). The index is the plan's own copy.
func (r *blueprintActionResolver) refuseStackMaintenancePages(ctx context.Context) error {
	if r.service == nil {
		return nil
	}
	judged := func(name string) bool {
		return r.services[name] != nil && r.finals[name] != nil && r.finals[name].Spec.MaintenanceMode != nil
	}
	// Only a page URL is judged on hosts.
	var scope *hostClaimScope
	for name, final := range r.finals {
		if judged(name) && maintenanceModeView(final.Spec.MaintenanceMode).URI != "" {
			claims, err := r.service.hostClaimIndex(ctx)
			if err != nil {
				return err
			}
			scope = &hostClaimScope{claims: maps.Clone(claims)}
			ctx = context.WithValue(ctx, hostClaimScopeKey{}, scope)
			break
		}
	}
	for _, svc := range referencedFirst(r.parsed.services, r.services) {
		name := svc.req.Name
		if judged(name) {
			if err := r.service.checkStackMaintenanceMode(ctx, r.services[name], r.finals[name]); err != nil {
				if !blueprintManifestProblem(err) {
					return err
				}
				return blueprintResourceErrors{{kind: BlueprintResourceService, name: name, err: err}}
			}
		}
		if scope != nil && r.finals[name] != nil {
			scope.claims.replace(r.finals[name])
		}
	}
	return nil
}

// previewStackSeeds asks whether the sync:false and generateValue variables
// the sync seeds into current fit its variable limits once merged with the
// variables it holds (EnvSeedsFit), so the plan refuses what SeedEnvVars
// would refuse after the stack's earlier writes (w22/m1210). A caller who may
// not read the service's values, or a store that cannot say, leaves it to the
// apply.
func (s *Service) previewStackSeeds(ctx context.Context, current *appv1alpha1.App, svc parsedService) error {
	if s.EnvSeedsFit == nil || len(svc.seedLiterals)+len(svc.seedGenerates) == 0 {
		return nil
	}
	verbCtx, ref := stackServiceTarget(ctx, current)
	err := s.EnvSeedsFit(verbCtx, ref, svc.seedLiterals, svc.seedGenerates)
	if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrSecretsUnavailable) {
		return nil
	}
	return err
}
