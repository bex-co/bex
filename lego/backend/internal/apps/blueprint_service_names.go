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
	"maps"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// annotationBlueprintServiceName records, on a Blueprint-managed service's App,
// the name its file declares it under, as typed, so the Blueprint finds the
// service again whatever name the dashboard has given it since (w6/518). The
// ownership stamp writes it; a service last stamped before it existed has none.
const annotationBlueprintServiceName = "app.bex.co/blueprint-service-name"

// blueprintServiceNames maps each service a file declares, by its name as
// typed, onto one resource name: the name every plan, claim, reference and
// write after the compile uses. Render's Blueprint spec identifies a resource
// by its `name`, so two names that differ only in case or spaces are two
// services, though both map onto one slug (w6/518).
type blueprintServiceNames struct {
	declared map[string]string // name as typed -> resource name
	typed    map[string]string // the other way round
	shown    map[string]string // name a workspace service shows -> its resource name
	legacy   map[string]string // slug -> the resource name an earlier mapping gave it
}

// resource is the resource name of the declared service typed as name. A source
// that did not compile to an IR has no names yet, so its slug answers.
func (n blueprintServiceNames) resource(name string) string {
	return cmp.Or(n.declared[name], blueprintResourceSlug(name))
}

// target is the resource name a fromService reference to name reads: the
// declared service of that name, else the workspace's service shown as it. A
// file written while the slug was the key may spell a reference in another case
// than the entry, or name a renamed service as it was created, so the slug
// answers last, when one service has it.
func (n blueprintServiceNames) target(name string) string {
	if resource, ok := n.declared[name]; ok {
		return resource
	}
	if resource, ok := n.shown[name]; ok {
		return resource
	}
	slug, same := blueprintResourceSlug(name), ""
	for typed, resource := range n.declared {
		if blueprintResourceSlug(typed) != slug {
			continue
		}
		if same != "" {
			return name // two declared services share the slug, so it names neither
		}
		same = resource
	}
	return cmp.Or(same, n.legacy[slug], slug)
}

// declare gives each of names no service answers yet a resource name: its slug,
// or, where a live service or another entry has that one, the slug and a suffix
// made from the name, so a plan and its apply agree on it. An entry that is
// itself a resource name comes first, and keeps it.
func (n *blueprintServiceNames) declare(names []string, held func(string) bool) {
	free := func(resource string) bool { return n.typed[resource] == "" && !held(resource) }
	for _, own := range []bool{true, false} {
		for _, name := range names {
			slug := blueprintResourceSlug(name)
			if _, done := n.declared[name]; done || own != (slug == name) {
				continue
			}
			resource := slug
			for attempt := 0; !free(resource); attempt++ {
				resource = derivedResourceName(name, slug, attempt)
			}
			n.bind(name, resource)
		}
	}
}

func (n *blueprintServiceNames) bind(name, resource string) {
	n.declared[name], n.typed[resource] = resource, name
}

// derivedResourceName is slug with the "-xxxx" a taken name gets
// (suffixedResourceName), made from name rather than at random.
func derivedResourceName(name, slug string, attempt int) string {
	return withNameSuffix(slug, "-"+anonymousSlug(fmt.Sprintf("%s\x00%d", name, attempt))[1:5])
}

// declaredServices are ir's service names as typed, sorted, so the names a file
// gets do not depend on the order of its entries.
func (ir BlueprintIR) declaredServices() []string {
	var names []string
	for _, resource := range ir.Resources {
		if resource.Kind == BlueprintResourceService {
			names = append(names, resource.typedName())
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// typedName is the name the file gives the resource, before any mapping.
func (r BlueprintResourceIR) typedName() string {
	name, _ := r.Fields["name"].Value.(string)
	return name
}

// nameServices names ir's services as names maps them.
func (ir *BlueprintIR) nameServices(names blueprintServiceNames) {
	for i := range ir.Resources {
		if r := &ir.Resources[i]; r.Kind == BlueprintResourceService {
			r.Name = names.declared[r.typedName()]
		}
	}
	ir.sort()
}

// newBlueprintServiceNames are names with no workspace to look them up in: a
// structural validation, or a generated file's own check.
func newBlueprintServiceNames(names []string) blueprintServiceNames {
	n := blueprintServiceNames{declared: map[string]string{}, typed: map[string]string{}}
	n.declare(names, func(string) bool { return false })
	return n
}

// nameBlueprintServices finds the service each of a compiled file's service
// entries is, for the Blueprint blueprintID ("" for none yet), and gives an
// entry that is none of them a resource name no live service has. In this
// order, one service to an entry (w6/518):
//
//  1. a service blueprintID manages, by the name its file last declared it as,
//     so a rename in the dashboard changes nothing;
//  2. a service blueprintID manages that no sync has recorded a declared name
//     on, by its resource name: the slug was the whole key until w6/518, so its
//     file may spell the name in another case or with other spaces, and the
//     service may have been renamed since. Of two entries with that slug, which
//     no file had then, the one the service shows, or else its resource name;
//  3. any service of the workspace, by the name it shows. One another Blueprint
//     manages is that Blueprint's still (blueprintOwnershipConflicts).
func (s *Service) nameBlueprintServices(ctx context.Context, source *BlueprintSource, ir *BlueprintIR, blueprintID string, snap *workspaceSnapshot) error {
	entries := ir.declaredServices()
	if snap == nil || s.Client == nil || len(entries) == 0 {
		return nil
	}
	services, err := snap.services(ctx)
	if err != nil {
		return err
	}
	names := blueprintServiceNames{
		declared: map[string]string{}, typed: map[string]string{},
		shown: servicesByShownName(services), legacy: legacyServiceNames(services),
	}
	var managed []string
	if blueprintID != "" {
		// A failed read leaves the CR labels to decide, as for the ownership
		// conflicts (blueprintOwnershipConflicts).
		owners, _ := snap.claimOwners(ctx)
		for _, resource := range slices.Sorted(maps.Keys(services)) {
			if blueprintResourceOwner(owners, blueprintID, store.BlueprintClaimService, resource, services[resource].Labels[core.LabelBlueprint]) == blueprintID {
				managed = append(managed, resource)
			}
		}
	}
	declaredAs := func(resource string) string {
		return services[resource].Annotations[annotationBlueprintServiceName]
	}
	find := func(name, resource string) {
		if _, found := names.declared[name]; !found && resource != "" && names.typed[resource] == "" && slices.Contains(entries, name) {
			names.bind(name, resource)
		}
	}
	for _, resource := range managed {
		find(declaredAs(resource), resource)
	}
	for _, resource := range managed {
		if declaredAs(resource) != "" {
			continue
		}
		var same []string
		for _, name := range entries {
			if slug := blueprintResourceSlug(name); slug == resource || names.legacy[slug] == resource {
				same = append(same, name)
			}
		}
		for _, name := range append([]string{core.DisplayedAppName(services[resource]), resource}, same...) {
			if slices.Contains(same, name) {
				find(name, resource)
			}
		}
	}
	for _, name := range entries {
		find(name, names.shown[name])
	}
	names.declare(entries, func(resource string) bool { return services[resource] != nil })
	source.services = names
	ir.nameServices(names)
	return nil
}

// servicesByShownName maps the name each service shows onto its resource name. A
// shown name is one service's in its workspace; where two from before w8/m47
// share it, the one created under it answers.
func servicesByShownName(services map[string]*appv1alpha1.App) map[string]string {
	byName := make(map[string]string, len(services))
	for _, resource := range slices.Sorted(maps.Keys(services)) {
		name := core.DisplayedAppName(services[resource])
		if byName[name] == "" || resource == blueprintResourceSlug(name) {
			byName[name] = resource
		}
	}
	return byName
}

// legacyServiceNames maps a slug onto the resource name of the service an
// earlier mapping gave another one: "resource" or "resource-<hash>" for a name
// with no Latin letters, and the name without its accented letters, before
// w4/385 and w6/465; and an unlabelled service kept as typed before w8/230
// ("my--app", now "my-app"). A Blueprint's claim on one may name the slug. A
// slug a service has as its resource name is never in it.
func legacyServiceNames(services map[string]*appv1alpha1.App) map[string]string {
	legacy := map[string]string{}
	for _, resource := range slices.Sorted(maps.Keys(services)) {
		shown := cmp.Or(services[resource].Spec.DisplayName, resource)
		if !slices.Contains(legacyBlueprintResourceSlugs(shown), resource) {
			continue
		}
		if slug := blueprintResourceSlug(shown); slug != resource && services[slug] == nil && legacy[slug] == "" {
			legacy[slug] = resource
		}
	}
	return legacy
}
