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

package resourcemeta

import (
	"context"
	"fmt"
	"sync/atomic"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// BackfillRegionsAndDataCenters records, on every service (build source
// carriers included), Postgres and Key Value in the cluster, the region it
// reads back and the data center it runs in, where it records neither
// (w10/m1020). A resource created before then without a region records none
// and reads back LegacyRegion; it is stamped with it, so it reads back the same
// region now that a new resource's default is DefaultRegion. Each is stamped
// with the data center its region maps to.
//
// It is idempotent: a resource that already records a Render region and a
// catalog data center is not patched, so a later run writes nothing.
// It reads a page at a time and patches through core.PatchEach (optimistic
// lock, conflict retry, deleting resources skipped). It returns how many
// resources it stamped.
func BackfillRegionsAndDataCenters(ctx context.Context, cl client.Client) (int, error) {
	var stamped atomic.Int64
	mutate := func(obj client.Object) bool {
		if !needsBackfill(obj) {
			return false
		}
		StampRegion(obj, ResourceRegion(obj))
		stamped.Add(1)
		return true
	}
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var stores appv1alpha1.KeyValueList
	for _, kind := range []struct {
		name    string
		list    client.ObjectList
		objects func() []client.Object
	}{
		{"services", &apps, func() []client.Object { return objects(apps.Items) }},
		{"Postgres", &databases, func() []client.Object { return objects(databases.Items) }},
		{"Key Value", &stores, func() []client.Object { return objects(stores.Items) }},
	} {
		for {
			if err := cl.List(ctx, kind.list, client.Limit(backfillPage), client.Continue(kind.list.GetContinue())); err != nil {
				return int(stamped.Load()), fmt.Errorf("list %s: %w", kind.name, err)
			}
			if err := core.PatchEach(ctx, cl, kind.objects(), mutate); err != nil {
				return int(stamped.Load()), fmt.Errorf("record region and data center on %s: %w", kind.name, err)
			}
			if kind.list.GetContinue() == "" {
				break
			}
		}
	}
	return int(stamped.Load()), nil
}

// backfillPage is how many resources of a kind the backfill reads at once.
const backfillPage = 500

// objects is a pointer to each listed CR, for core.PatchEach.
func objects[T any, PT interface {
	*T
	client.Object
}](items []T) []client.Object {
	out := make([]client.Object, len(items))
	for i := range items {
		out[i] = PT(&items[i])
	}
	return out
}

// needsBackfill reports whether obj lacks a Render region or a catalog data
// center.
func needsBackfill(obj client.Object) bool {
	annotations := obj.GetAnnotations()
	_, recorded := datacenters.Lookup(annotations[AnnotDataCenter])
	return annotations[AnnotRegion] != EffectiveRegion(annotations[AnnotRegion]) || !recorded
}
