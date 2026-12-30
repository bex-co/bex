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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprintDetachment is a resource a sync stops managing, with the manifest
// kind its plan action names.
type blueprintDetachment struct {
	BlueprintResource
	kind BlueprintResourceKind
}

// Only durable claims belonging to this blueprint can become detach actions.
// Missing resources are not advertised as continuing to run, and resources
// declared by other blueprints never enter this diff. resolve supplies the
// resolver, asked only once a claim needs resolving.
func (s *Service) blueprintDetachments(ctx context.Context, tenantID, blueprintID string, st parsedStack, resolve func() (*blueprintActionResolver, error)) ([]blueprintDetachment, error) {
	out := []blueprintDetachment{}
	if blueprintID == "" || s.Blueprints == nil {
		return out, nil
	}
	claims, err := s.Blueprints.ListBlueprintResourceClaims(ctx, tenantID, blueprintID)
	if err != nil {
		return nil, fmt.Errorf("listing Blueprint detach candidates: %w", err)
	}
	declared := blueprintDeclaredClaims(st)
	var resolver *blueprintActionResolver
	ensureResolver := func() (*blueprintActionResolver, error) {
		if resolver == nil {
			var rerr error
			if resolver, rerr = resolve(); rerr != nil {
				return nil, rerr
			}
		}
		return resolver, nil
	}
	declaredBuildSources := make(map[string]bool, len(st.buildSources))
	for _, b := range st.buildSources {
		declaredBuildSources[b.name] = true
	}
	for _, claim := range claims {
		if declared[claim.Key()] {
			continue
		}
		res, err := ensureResolver()
		if err != nil {
			return nil, err
		}
		kind := blueprintClaimResourceKind(claim.Kind)
		if kind == BlueprintResourceBuildSource {
			bs, err := res.liveBuildSources(ctx)
			if err != nil {
				return nil, err
			}
			carrier := resolveBlueprintBuildSourceCarrier(blueprintID, claim.Name, bs, declaredBuildSources)
			if carrier == nil || declaredBuildSources[buildSourceName(carrier)] {
				continue
			}
			out = append(out, blueprintDetachment{
				BlueprintResource: BlueprintResource{ID: core.AppPublicID(carrier), Name: buildSourceName(carrier), Type: string(kind)},
				kind:              kind,
			})
			continue
		}
		if claim.ResourceID != "" && (kind == BlueprintResourcePostgres || kind == BlueprintResourceKeyValue) {
			// A datastore is followed by the id its claim records, under the
			// name it has now (w33/m959). One the file now declares under that
			// name is still managed, not detached.
			name, exists, err := res.liveDatastoreName(ctx, claim.Kind, claim.ResourceID)
			if err != nil {
				return nil, err
			}
			if !exists || declared[store.BlueprintResourceKey{Kind: claim.Kind, Name: name}] {
				continue
			}
			out = append(out, blueprintDetachment{BlueprintResource: BlueprintResource{ID: claim.ResourceID, Name: name, Type: string(kind)}, kind: kind})
			continue
		}
		live := claim.Name
		if kind == BlueprintResourceService {
			// A claim from before w4/385, w8/230 or w6/465 changed the name
			// mapping may name the slug of a service that keeps another resource
			// name. The file may still declare that service under it.
			services, err := res.liveServices(ctx)
			if err != nil {
				return nil, err
			}
			live = cmp.Or(legacyServiceNames(services)[claim.Name], claim.Name)
			if declared[store.BlueprintResourceKey{Kind: claim.Kind, Name: live}] {
				continue
			}
		}
		current, exists, err := res.ResolveBlueprintResource(ctx, kind, live)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		resourceType := string(kind)
		name := claim.Name
		if kind == BlueprintResourceService {
			app := res.services[live]
			resourceType = effectiveType(app.Spec.Type)
			name = core.DisplayedAppName(app)
		}
		out = append(out, blueprintDetachment{BlueprintResource: BlueprintResource{ID: current.ID, Name: name, Type: resourceType}, kind: kind})
	}
	envGroups, err := s.blueprintEnvGroupDetachments(ctx, tenantID, blueprintID, st, ensureResolver)
	if err != nil {
		return nil, err
	}
	out = append(out, envGroups...)
	slices.SortFunc(out, func(a, b blueprintDetachment) int {
		if c := strings.Compare(a.Type, b.Type); c != 0 {
			return c
		}
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

// blueprintEnvGroupDetachments finds claimed environment groups the manifest
// no longer declares (w3/152). Claims live in blueprint_env_group_claims by
// declared name → id (w8/382); a group renamed outside the file and now
// declared under its live name stays managed and is not detached, and a
// deleted group is skipped so missing resources are not advertised.
func (s *Service) blueprintEnvGroupDetachments(ctx context.Context, tenantID, blueprintID string, st parsedStack, ensureResolver func() (*blueprintActionResolver, error)) ([]blueprintDetachment, error) {
	claims, err := s.Blueprints.BlueprintEnvGroupClaims(ctx, tenantID, blueprintID)
	if err != nil {
		return nil, fmt.Errorf("listing Blueprint env group detach candidates: %w", err)
	}
	if len(claims) == 0 {
		return nil, nil
	}
	declaredNames := make(map[string]bool, len(st.envGroups))
	for _, g := range st.envGroups {
		declaredNames[g.name] = true
	}
	var candidateIDs []string
	seen := map[string]bool{}
	for declaredName, groupID := range claims {
		if declaredNames[declaredName] || groupID == "" || seen[groupID] {
			continue
		}
		seen[groupID] = true
		candidateIDs = append(candidateIDs, groupID)
	}
	if len(candidateIDs) == 0 {
		return nil, nil
	}
	res, err := ensureResolver()
	if err != nil {
		return nil, err
	}
	liveByName, err := res.liveEnvGroups(ctx)
	if err != nil {
		return nil, err
	}
	liveNameByID := make(map[string]string, len(liveByName))
	for liveName, groupID := range liveByName {
		liveNameByID[groupID] = liveName
	}
	declaredIDs := make(map[string]bool, len(st.envGroups))
	for _, g := range st.envGroups {
		if groupID, ok := liveByName[g.name]; ok {
			declaredIDs[groupID] = true
		}
		if groupID, ok := claims[g.name]; ok {
			declaredIDs[groupID] = true
		}
	}
	var out []blueprintDetachment
	for _, groupID := range candidateIDs {
		if declaredIDs[groupID] {
			continue
		}
		liveName, exists := liveNameByID[groupID]
		if !exists {
			continue
		}
		out = append(out, blueprintDetachment{
			BlueprintResource: BlueprintResource{ID: groupID, Name: liveName, Type: "environment_group"},
			kind:              BlueprintResourceEnvVarGroup,
		})
	}
	return out, nil
}
