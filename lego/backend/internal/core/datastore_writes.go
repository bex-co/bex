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

package core

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Datastore is a Postgres or a Key Value: the two kinds that keep their
// project and environment placement, and their environment's inbound-IP layer,
// on the CR itself.
type Datastore interface {
	*appv1alpha1.Database | *appv1alpha1.KeyValue
	client.Object
}

// LockedPatchAttempts is how many times DatastoreWriter.Patch sends one write
// before it gives up on races that keep coming.
const LockedPatchAttempts = 3

// DatastoreWriter is the write path Postgres and Key Value share: a conflict
// retry under the resourceVersion read, and the project and environment
// placement writes on top of it (w22/149). Each package authorizes and fetches
// the datastore itself, since its audit verb comes from the call stack, and
// hands the object over. Stamp marks a write before it is sent (the
// restart-free mark, updatedAt), which core cannot do: it does not import
// resourcemeta.
type DatastoreWriter[T Datastore] struct {
	Base  *Base
	Stamp func(before, after T)
}

// Patch applies mutate to obj and merge-patches the result under the
// resourceVersion obj was read at. mutate reports whether obj needs a write —
// false writes nothing and leaves obj as it was read — or refuses with an
// error, and must be safe to run again: a write that loses to a concurrent one
// (another caller's change, the operator's status) re-reads the datastore and
// runs mutate on the fresh copy, so its rechecks see the write that won. A dry
// run sends the same patch for admission alone, unstamped (Base.PatchObject).
//
// After LockedPatchAttempts losses, or once the datastore was replaced under
// the same name, it answers a named 409 conflict, never the raw Kubernetes 409
// that IsPublicError redacts to 500 "internal error" (w36/m842, w36/m981). One
// deleted meanwhile answers the not-found its kind's lookup does.
func (w DatastoreWriter[T]) Patch(ctx context.Context, obj T, dryRun bool, mutate func(cur T) (bool, error)) (bool, error) {
	key, uid := client.ObjectKeyFromObject(obj), obj.GetUID()
	kind := missingDatastore(obj)
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		before := obj.DeepCopyObject().(T)
		changed, err := mutate(obj)
		if err != nil || !changed {
			assign(obj, before)
			return false, err
		}
		if !dryRun {
			w.Stamp(before, obj)
		}
		err = w.Base.PatchObject(ctx, obj, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}), dryRun)
		if err == nil {
			return true, nil
		}
		if !apierrors.IsConflict(err) {
			return false, err
		}
		if attempt == LockedPatchAttempts {
			return false, fmt.Errorf("%w: too many concurrent updates to %s %q; retry", ErrConflict, NotFoundResource(kind.absent), obj.GetName())
		}
		// A fresh object, not obj: a field the server no longer has must not
		// survive from this attempt's mutation.
		fresh := reflect.New(reflect.TypeOf(obj).Elem()).Interface().(T)
		if err := w.Base.Client.Get(ctx, key, fresh); err != nil {
			if apierrors.IsNotFound(err) {
				return false, kind.absent
			}
			return false, err
		}
		if uid != "" && fresh.GetUID() != uid {
			return false, fmt.Errorf("%w: %s %q was replaced during the update; retry", ErrConflict, NotFoundResource(kind.absent), obj.GetName())
		}
		assign(obj, fresh)
	}
}

// assign sets *dst to *src.
func assign[T client.Object](dst, src T) {
	reflect.ValueOf(dst).Elem().Set(reflect.ValueOf(src).Elem())
}

// missingDatastore is what a lookup of obj's kind answers when it finds none.
func missingDatastore(obj client.Object) missing {
	if _, ok := obj.(*appv1alpha1.Database); ok {
		return missingPostgres
	}
	return missingKeyValue
}

// environmentIPLayer is the datastore's environment inbound-IP layer.
func environmentIPLayer(obj client.Object) *[]string {
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		return &o.Spec.EnvironmentIPAllowList
	case *appv1alpha1.KeyValue:
		return &o.Spec.EnvironmentIPAllowList
	}
	panic(fmt.Sprintf("environmentIPLayer: %T is no datastore", obj))
}

// SetProjectID assigns the project and drops the former environment and its
// inherited rules in the same write when the project changes.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the datastore has since moved to is refused.
func (w DatastoreWriter[T]) SetProjectID(ctx context.Context, obj T, expectedEnvironmentID, projectID string) error {
	return w.patch(ctx, obj, func(cur T) (bool, error) {
		if err := PlacementChanged(cur.GetLabels()[LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		return applyProjectID(cur, projectID), nil
	})
}

// RepairProjectID stamps LabelProject on a datastore already in
// expectedEnvironmentID (one of projectID's own environments) without
// stripping its environment, isolation or environment rules (w31/481). A
// concurrent move out of expectedEnvironmentID is refused with
// RESOURCE_PLACEMENT_CHANGED.
func (w DatastoreWriter[T]) RepairProjectID(ctx context.Context, obj T, expectedEnvironmentID, projectID string) error {
	if expectedEnvironmentID == "" || projectID == "" {
		return fmt.Errorf("%w: project and environment are required", ErrBadRequest)
	}
	return w.patch(ctx, obj, func(cur T) (bool, error) {
		if err := PlacementChanged(cur.GetLabels()[LabelEnvironment], expectedEnvironmentID); err != nil {
			return false, err
		}
		return SetLabel(cur, LabelProject, projectID), nil
	})
}

// SetEnvironmentID changes the environment without the rules inherited from
// its predecessor. The parent project and the datastore's own rules stay.
// expectedEnvironmentID is the environment the caller observed and authorized
// leaving (w4/m232); one the datastore has since moved to is refused. No
// environment also passes: the caller's own SetProjectID just dropped it.
func (w DatastoreWriter[T]) SetEnvironmentID(ctx context.Context, obj T, expectedEnvironmentID, environmentID string) error {
	return w.patch(ctx, obj, func(cur T) (bool, error) {
		if current := cur.GetLabels()[LabelEnvironment]; current != "" {
			if err := PlacementChanged(current, expectedEnvironmentID); err != nil {
				return false, err
			}
		}
		return applyEnvironmentID(cur, environmentID), nil
	})
}

// SetEnvironmentIPAllowList projects (or, with nil, clears) the environment
// inbound-IP layer onto a datastore still in expectedEnvironmentID (w4/m28),
// so a departed member never inherits rules from a delayed fan-out. The
// datastore's own IPAllowList is never touched: a source must pass both.
func (w DatastoreWriter[T]) SetEnvironmentIPAllowList(ctx context.Context, obj T, expectedEnvironmentID string, cidrs []string) error {
	return w.patch(ctx, obj, func(cur T) (bool, error) {
		layer := environmentIPLayer(cur)
		if cur.GetLabels()[LabelEnvironment] != expectedEnvironmentID || slices.Equal(*layer, cidrs) {
			return false, nil
		}
		*layer = slices.Clone(cidrs)
		return true, nil
	})
}

// SetEnvironmentIsolation stamps (or, with isolated=false, clears)
// LabelNetworkIsolation on a datastore still in expectedEnvironmentID
// (w8/m136): the operator admits only an isolated environment's own members.
func (w DatastoreWriter[T]) SetEnvironmentIsolation(ctx context.Context, obj T, expectedEnvironmentID string, isolated bool) error {
	return w.patch(ctx, obj, func(cur T) (bool, error) {
		if cur.GetLabels()[LabelEnvironment] != expectedEnvironmentID {
			return false, nil
		}
		return SetLabel(cur, LabelNetworkIsolation, WithNetworkIsolation(expectedEnvironmentID, isolated)), nil
	})
}

// ClearProjectID removes only the project the caller observed: a
// reassignment since the caller listed the datastore is left intact. fetch
// authorizes and reads it afresh on each attempt (RetryPlacementClear).
func (w DatastoreWriter[T]) ClearProjectID(ctx context.Context, fetch func() (T, error), expectedProjectID string) error {
	return RetryPlacementClear(ctx, fetch, func(obj T) error {
		if obj.GetLabels()[LabelProject] != expectedProjectID {
			return nil
		}
		return w.patchOnce(ctx, obj, func(cur T) bool { return applyProjectID(cur, "") })
	})
}

// ClearEnvironmentID removes only the environment the caller observed.
func (w DatastoreWriter[T]) ClearEnvironmentID(ctx context.Context, fetch func() (T, error), expectedEnvironmentID string) error {
	return RetryPlacementClear(ctx, fetch, func(obj T) error {
		if obj.GetLabels()[LabelEnvironment] != expectedEnvironmentID {
			return nil
		}
		return w.patchOnce(ctx, obj, func(cur T) bool { return applyEnvironmentID(cur, "") })
	})
}

// Ungroup takes the datastore out of the environment the caller observed and
// out of that environment's project, with the environment's inherited rules,
// in one write: Render's remove-from-environment, after which the resource is
// ungrouped, since a Render resource belongs to a project only through one of
// its environments (w4/714). One that has moved since is left where it is.
func (w DatastoreWriter[T]) Ungroup(ctx context.Context, fetch func() (T, error), expectedEnvironmentID string) error {
	return RetryPlacementClear(ctx, fetch, func(obj T) error {
		if obj.GetLabels()[LabelEnvironment] != expectedEnvironmentID {
			return nil
		}
		return w.patchOnce(ctx, obj, func(cur T) bool { return applyProjectID(cur, "") })
	})
}

func (w DatastoreWriter[T]) patch(ctx context.Context, obj T, mutate func(cur T) (bool, error)) error {
	_, err := w.Patch(ctx, obj, false, mutate)
	return err
}

// patchOnce is one attempt of a conditional clear (RetryPlacementClear owns
// the retry): a concurrent assignment must conflict, never lose its
// environment or rules.
func (w DatastoreWriter[T]) patchOnce(ctx context.Context, obj T, mutate func(cur T) bool) error {
	before := obj.DeepCopyObject().(T)
	if !mutate(obj) {
		return nil
	}
	w.Stamp(before, obj)
	return w.Base.PatchObject(ctx, obj, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}), false)
}

// applyProjectID moves obj to projectID, dropping its environment and the
// environment's inherited rules, and reports whether anything changed.
func applyProjectID(obj client.Object, projectID string) bool {
	labels, layer := obj.GetLabels(), environmentIPLayer(obj)
	if labels[LabelProject] == projectID && (projectID != "" || (labels[LabelEnvironment] == "" && len(*layer) == 0 && !HasNetworkIsolation(labels))) {
		return false
	}
	dropEnvironmentRules(obj)
	SetLabel(obj, LabelEnvironment, "")
	SetLabel(obj, LabelProject, projectID)
	return true
}

// applyEnvironmentID moves obj to environmentID without the rules its former
// environment gave it, and reports whether anything changed.
func applyEnvironmentID(obj client.Object, environmentID string) bool {
	labels, layer := obj.GetLabels(), environmentIPLayer(obj)
	if labels[LabelEnvironment] == environmentID && (environmentID != "" || (len(*layer) == 0 && !HasNetworkIsolation(labels))) {
		return false
	}
	dropEnvironmentRules(obj)
	SetLabel(obj, LabelEnvironment, environmentID)
	return true
}

// dropEnvironmentRules takes away the rules an environment gives its members.
func dropEnvironmentRules(obj client.Object) {
	SetLabel(obj, LabelNetworkIsolation, "")
	*environmentIPLayer(obj) = nil
}
