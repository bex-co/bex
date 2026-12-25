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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A create that is undone because its request ended is still undone.
func TestRollbackCreateOutlivesItsRequest(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	made := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-1", Namespace: "default"}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(made).WithInterceptorFuncs(interceptor.Funcs{
		Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if err := ctx.Err(); err != nil { // as a real API server's client answers
				return err
			}
			return cl.Delete(ctx, obj, opts...)
		},
	}).Build()
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	cause := errors.New("could not be finished")
	if err := (&Base{Client: cl}).RollbackCreate(ended, made, cause); !errors.Is(err, cause) {
		t.Errorf("RollbackCreate = %v, want its cause", err)
	}
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(made), &appv1alpha1.Database{}); client.IgnoreNotFound(err) != nil || err == nil {
		t.Errorf("reading the database after its create was undone = %v, want not found", err)
	}
}
