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
	"sync/atomic"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestUpsertOwnedTreatsACreateRacingAStaleCacheAsAConflict pins what a cached
// Middleware read costs when the cache has not yet seen the Middleware an
// earlier pass created (w22/m1132): CreateOrUpdate reads nothing, creates, and
// meets AlreadyExists. That is a lost race the next pass settles, and the App
// must not record it as a failure, which would fail its open deploy.
func TestUpsertOwnedTreatsACreateRacingAStaleCacheAsAConflict(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(traefikHTTPMiddlewareGVK, &unstructured.Unstructured{})
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "apps", UID: "uid-web"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
	}
	ctx := context.Background()
	store := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	if err := upsertOwned(ctx, store, scheme, app, traefikHTTPMiddlewareGVK, "web-ip-allow", cidrMiddlewareSpec([]string{"203.0.113.0/24"})); err != nil {
		t.Fatal(err)
	}

	var stale atomic.Bool
	stale.Store(true)
	cached := interceptor.NewClient(store, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if u, ok := obj.(*unstructured.Unstructured); ok && u.GroupVersionKind() == traefikHTTPMiddlewareGVK && stale.Load() {
				return apierrors.NewNotFound(schema.GroupResource{Group: "traefik.io", Resource: "middlewares"}, key.Name)
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	spec := cidrMiddlewareSpec([]string{"198.51.100.0/24"})
	err := upsertOwned(ctx, cached, scheme, app, traefikHTTPMiddlewareGVK, "web-ip-allow", spec)
	if !apierrors.IsConflict(err) {
		t.Fatalf("upsert over a stale cache = %v, want a Conflict", err)
	}
	r := &AppReconciler{Client: store, Scheme: scheme}
	if _, failErr := r.fail(ctx, app, "IngressFailed", err); failErr == nil {
		t.Fatal("the lost race must still requeue the pass")
	}
	if app.Status.Phase != appv1alpha1.PhaseDeploying {
		t.Fatalf("the App recorded a lost race as phase %q", app.Status.Phase)
	}

	stale.Store(false) // the informer caught up
	if err := upsertOwned(ctx, cached, scheme, app, traefikHTTPMiddlewareGVK, "web-ip-allow", spec); err != nil {
		t.Fatalf("the next pass: %v", err)
	}
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := store.Get(ctx, client.ObjectKey{Namespace: "apps", Name: "web-ip-allow"}, live); err != nil {
		t.Fatal(err)
	}
	ranges, _, _ := unstructured.NestedStringSlice(live.Object, "spec", "ipAllowList", "sourceRange")
	if len(ranges) != 1 || ranges[0] != "198.51.100.0/24" {
		t.Fatalf("the next pass left sourceRange %v, want the new range", ranges)
	}
}
