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
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
	for _, claim := range claims {
		if declared[claim.Key()] {
			continue
		}
		if resolver == nil {
			if resolver, err = resolve(); err != nil {
				return nil, err
			}
		}
		kind := blueprintClaimResourceKind(claim.Kind)
		current, exists, err := resolver.ResolveBlueprintResource(ctx, kind, claim.Name)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		resourceType := string(kind)
		name := claim.Name
		if kind == BlueprintResourceService {
			app := resolver.services[claim.Name]
			resourceType = effectiveType(app.Spec.Type)
			name = core.DisplayedAppName(app)
		}
		out = append(out, blueprintDetachment{BlueprintResource: BlueprintResource{ID: current.ID, Name: name, Type: resourceType}, kind: kind})
	}
	slices.SortFunc(out, func(a, b blueprintDetachment) int {
		if c := strings.Compare(a.Type, b.Type); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}
