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
	"strconv"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// NameAvailability is the result of a create-form availability check
// (w4/m19): whether name is free in the caller's workspace, and — when
// taken — the next free "<name>-N" suggestion.
type NameAvailability struct {
	Available  bool
	Suggestion string
}

// NameAvailable answers whether name is free for a create in the caller's
// workspace, and if not, the next free "<name>-N" suggestion — the
// dashboard's debounced create-form check (Render's own "Name is already in
// use" + suggestion UX, docs/render-artifacts/duplicate-service-names.md).
// Scoped strictly to the caller's own tenant: uniqueness is per-workspace
// (apps.Store's UNIQUE(tenant_id, name)), so this must never reflect another
// workspace's names — the same reason Service.create's own duplicate check
// (nameTaken) never widens past the target tenant.
func (s *Service) NameAvailable(ctx context.Context, name string) (NameAvailability, error) {
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return NameAvailability{}, err
	}
	// Every name but an empty one is a service's name, compared as typed: a
	// name whose resource name another service keeps is free (Create).
	if err := core.CheckTypedName("name", name); err != nil {
		return NameAvailability{}, err
	}
	taken, err := s.tenantNames(ctx)
	if err != nil {
		return NameAvailability{}, err
	}
	if !taken[name] {
		return NameAvailability{Available: true}, nil
	}
	return NameAvailability{Suggestion: nextFreeName(name, taken)}, nil
}

// tenantNames lists the names every App in the caller's resolved workspace
// is shown as, or — store off / unbound caller — every App in the namespace,
// the single flat scope that mode has always had. An unlabelled App shows its
// public name, which reads LabelServiceName when set (a store-managed App's
// object name is CRName(tenant, name), not its public name, w4/m19), falling
// back to the object name for hand-applied or pre-migration Apps.
func (s *Service) tenantNames(ctx context.Context) (map[string]bool, error) {
	var list appv1alpha1.AppList
	if tenantID, ok := s.Tenant(ctx); ok {
		// App-scoped, per-tenant-namespace-aware (not core.ListByTenant, whose
		// shared b.Namespace still serves the non-App purge paths): a workspace's
		// Apps live in AppNamespace(tenantID) under per-tenant isolation (ADR043).
		if err := s.Client.List(ctx, &list,
			client.InNamespace(s.AppNamespace(tenantID)),
			client.MatchingLabels{core.LabelTenant: tenantID}); err != nil {
			return nil, err
		}
	} else if err := s.Client.List(ctx, &list, client.InNamespace(s.Namespace)); err != nil {
		return nil, err
	}
	names := make(map[string]bool, len(list.Items))
	for i := range list.Items {
		// A deleted service's name is free at once, as on Render: a create
		// runs beside its teardown under a suffixed object name (w2/m365).
		// Build source carriers have their own name uniqueness namespace and
		// never reserve a service name (w34-routine/242, w36/m836).
		if !list.Items[i].DeletionTimestamp.IsZero() || core.IsBuildSource(&list.Items[i]) {
			continue
		}
		// The name a service is shown as is what is taken (w8/m47, w8/367):
		// a renamed service's creation name is free, and a create under it
		// takes a suffixed resource name.
		names[core.DisplayedAppName(&list.Items[i])] = true
	}
	return names, nil
}

// nextFreeName finds the smallest N such that "<base>-N" is free in taken —
// the Render dashboard's own suggestion shape ("beancount-cms-v2" taken →
// "beancount-cms-v2-1", then "-2", …).
func nextFreeName(base string, taken map[string]bool) string {
	for n := 1; ; n++ {
		suggestion := suffixedName(base, n)
		if !taken[suggestion] {
			return suggestion
		}
	}
}

// suffixedName joins base and "-N". A base that is a resource name is
// truncated so the suggestion is one too, never just the taken name with a
// tail bolted on regardless of length; any other name takes the tail as it is.
func suffixedName(base string, n int) string {
	suffix := "-" + strconv.Itoa(n)
	if slugKeepsName(base) {
		return withNameSuffix(base, suffix)
	}
	return base + suffix
}

// suffixedResourceName is the resource name a create takes when name is kept
// by another service (w8/367): name plus a random "-xxxx", the shape a taken
// subdomain gets.
func suffixedResourceName(name string) string {
	return withNameSuffix(name, "-"+store.NewNameSuffix())
}

// withNameSuffix joins base and suffix, truncating base so the result fits
// the resource-name cap, and never to one that ends in a hyphen: a name with a
// run of them routes nowhere (slugKeepsName).
func withNameSuffix(base, suffix string) string {
	if maxBase := appv1alpha1.MaxResourceNameLength - len(suffix); len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	return base + suffix
}
