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

package controller

import (
	"context"
	"errors"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// requeueConflicts wraps r for its controller, so that a pass that lost a write
// race runs again without an error line (w6/440). Reconcilers return the
// Conflict on purpose, for the next pass to decide from the current state, but
// controller-runtime logs every error it is given, which hid the real failures.
// Such a pass counts as result="requeue" in controller_runtime_reconcile_total,
// not as an error. A burst of these lines for one object is a write loop.
func requeueConflicts(r reconcile.Reconciler) reconcile.Reconciler {
	return reconcile.Func(func(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
		result, err := r.Reconcile(ctx, req)
		if !lostWriteRace(err) {
			return result, err
		}
		logf.FromContext(ctx).Info("lost a write race; trying again", "conflict", err.Error())
		//nolint:staticcheck // Requeue keeps the rate-limited backoff an error gets; RequeueAfter resets it.
		return reconcile.Result{Requeue: true}, nil
	})
}

// lostWriteRace reports whether err is a Conflict, or joins nothing but
// Conflicts. IsConflict alone answers for the first API error it finds, and
// would hide the Forbidden a cleanup joined to a Conflict.
func lostWriteRace(err error) bool {
	joined, ok := errors.AsType[interface {
		error
		Unwrap() []error
	}](err)
	if !ok {
		return apierrors.IsConflict(err)
	}
	parts := joined.Unwrap()
	return len(parts) > 0 && !slices.ContainsFunc(parts, func(part error) bool { return !lostWriteRace(part) })
}
