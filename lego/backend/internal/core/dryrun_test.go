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
	"errors"
	"fmt"
	"slices"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestInvalidFieldsErrorNamesTheFields pins the 400 a CRD refusal becomes,
// against the status a live API server returned for a server-side dry-run of
// an App whose startCommand was 5,000 bytes (w5/m116; the CRD has had no
// command cap since w6/183): the field cause, without the object's name or the
// fieldless note that CEL rules went unchecked.
func TestInvalidFieldsErrorNamesTheFields(t *testing.T) {
	live := &apierrors.StatusError{ErrStatus: metav1.Status{
		Status: metav1.StatusFailure, Code: 422, Reason: metav1.StatusReasonInvalid,
		Message: `App.app.bex.co "tea-x-web" is invalid: [spec.startCommand: Too long: may not be more than 4096 bytes, <nil>: Invalid value: "null": some validation rules were not checked because the object was invalid; correct the existing errors to complete validation]`,
		Details: &metav1.StatusDetails{Name: "tea-x-web", Group: "app.bex.co", Kind: "App", Causes: []metav1.StatusCause{
			{Type: metav1.CauseType("FieldValueTooLong"), Message: "Too long: may not be more than 4096 bytes", Field: "spec.startCommand"},
			{Type: metav1.CauseTypeFieldValueInvalid, Message: "Invalid value: null: some validation rules were not checked because the object was invalid; correct the existing errors to complete validation", Field: "<nil>"},
		}},
	}}
	mapped, ok := InvalidFieldsError(fmt.Errorf("creating App: %w", live))
	if !ok || !errors.Is(mapped, ErrBadRequest) {
		t.Fatalf("mapped = %v, %v; want a bad request", mapped, ok)
	}
	if want := "bad request: spec.startCommand: Too long: may not be more than 4096 bytes"; mapped.Error() != want {
		t.Fatalf("message = %q\nwant      %q", mapped.Error(), want)
	}
	if _, ok := InvalidFieldsError(apierrors.NewForbidden(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, "x", errors.New("quota"))); ok {
		t.Fatal("a Forbidden is not an invalid object")
	}
}

// TestDryRunCreateValidatesAFirstResourceInTheBootstrapNamespace: before a
// workspace's namespace exists, the dry-run validates the object in the
// bootstrap namespace without its workspace label (the only form the app
// admission policy accepts there), a name taken only there is no refusal, and
// the caller's object is never touched.
func TestDryRunCreateValidatesAFirstResourceInTheBootstrapNamespace(t *testing.T) {
	var seen []string
	cl := interceptor.NewClient(fakeAppClient().(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			var o client.CreateOptions
			o.ApplyOptions(opts)
			if !slices.Contains(o.DryRun, metav1.DryRunAll) {
				t.Fatalf("DryRunCreate persisted %s/%s", obj.GetNamespace(), obj.GetName())
			}
			seen = append(seen, obj.GetNamespace())
			if obj.GetNamespace() == "tea-a" {
				return apierrors.NewNotFound(schema.GroupResource{Resource: "namespaces"}, "tea-a")
			}
			if _, labeled := obj.GetLabels()[LabelWorkspace]; labeled {
				t.Fatal("the stand-in carried the workspace label the admission policy refuses there")
			}
			return apierrors.NewAlreadyExists(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, obj.GetName())
		},
	})
	b := &Base{Client: cl, Namespace: "default"}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "tea-a-web", Namespace: "tea-a", Labels: TenantLabels("tea-a")}}
	if err := b.DryRunCreate(context.Background(), app); err != nil {
		t.Fatalf("DryRunCreate = %v, want nil", err)
	}
	if !slices.Equal(seen, []string{"tea-a", "default"}) {
		t.Fatalf("dry-run namespaces = %v, want the workspace's, then the bootstrap one", seen)
	}
	if app.Namespace != "tea-a" || app.Labels[LabelWorkspace] != "tea-a" {
		t.Fatalf("caller's object changed: %s %v", app.Namespace, app.Labels)
	}
}

// TestPatchObjectDryRunIsolatesGenerationBump verifies w36/m842 t004: against a
// real Kubernetes API server, Patch(..., client.DryRunAll) decodes a simulated
// generation bump into the passed object. PatchObject must patch a DeepCopy
// probe on dryRun=true so obj.Generation stays unchanged while admission
// errors still map through InvalidFieldsError.
func TestPatchObjectDryRunIsolatesGenerationBump(t *testing.T) {
	seeded := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-dry", Namespace: "default", Generation: 4},
		Spec:       appv1alpha1.DatabaseSpec{Name: "orders", Plan: "free"},
	}
	base := fakeAppClient(seeded).(client.WithWatch)
	var sawDryRun bool
	cl := interceptor.NewClient(base, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			var o client.PatchOptions
			o.ApplyOptions(opts)
			if slices.Contains(o.DryRun, metav1.DryRunAll) {
				sawDryRun = true
				obj.SetGeneration(obj.GetGeneration() + 1)
				return nil
			}
			if err := c.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			obj.SetGeneration(obj.GetGeneration() + 1)
			return nil
		},
	})
	b := &Base{Client: cl, Namespace: "default"}

	obj := seeded.DeepCopy()
	patch := client.MergeFrom(obj.DeepCopy())
	obj.Spec.Plan = "basic-256mb"
	if err := b.PatchObject(context.Background(), obj, patch, true); err != nil {
		t.Fatalf("PatchObject(dryRun=true): %v", err)
	}
	if !sawDryRun {
		t.Fatal("PatchObject(dryRun=true) did not pass client.DryRunAll")
	}
	if obj.Generation != 4 {
		t.Fatalf("dryRun PatchObject mutated caller Generation to %d, want 4", obj.Generation)
	}

	// Non-dry-run patches the live object directly and sees the server's generation bump.
	if err := b.PatchObject(context.Background(), obj, patch, false); err != nil {
		t.Fatalf("PatchObject(dryRun=false): %v", err)
	}
	if obj.Generation != 5 {
		t.Fatalf("live PatchObject Generation = %d, want 5", obj.Generation)
	}
}
