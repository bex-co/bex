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

package store

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/591: an image-backed or linked service's row has no branch, and
// the API server stores the CRD's `branch: main` in its place. Each pass read
// that as a source saved ahead of its App, wrote the App, and, once a deploy
// had taken the last marker, held a source nobody saved. A pass over an App
// its row already describes writes nothing, whatever the API server filled in.
func TestAPassOverAnUnchangedAppWritesNothing(t *testing.T) {
	cases := map[string]struct {
		row    App
		branch string // the branch the App has; "" for the CRD's default
	}{
		"built from a repository": {row: App{Repo: "https://github.com/acme/web", Branch: "release"}, branch: "release"},
		"a prebuilt image":        {row: App{Image: "nginx:1.27"}},
		"linked to a build source": {
			row: App{BuildSourceID: "bds-1", BuildSourceImage: "zot/tea-a/src@sha256:aaa"},
		},
		// The App keeps its last repository's branch for a switch back to Git.
		"switched from a repository to an image": {row: App{Image: "nginx:1.27"}, branch: "release"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).
				WithInterceptorFuncs(rendertest.AppWrites(t)).Build()
			st := newMemStore()
			rec := NewReconciler(cl, st)
			ten, err := st.CreateTenant(ctx, "acme", "starter")
			if err != nil {
				t.Fatal(err)
			}
			tc.row.TenantID, tc.row.Name, tc.row.Type = ten.ID, "web", appv1alpha1.TypeWebService
			tc.row.Port, tc.row.Replicas, tc.row.Tier = 10000, 1, "starter"
			if _, err := st.CreateApp(ctx, tc.row); err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			read := func() *appv1alpha1.App {
				t.Helper()
				var list appv1alpha1.AppList
				if err := cl.List(ctx, &list); err != nil || len(list.Items) != 1 {
					t.Fatalf("Apps = %d (err %v), want one", len(list.Items), err)
				}
				return &list.Items[0]
			}
			live := read()
			if tc.branch != "" {
				live.Spec.Branch = tc.branch
			}
			// A deploy requested since: no earlier marker holds anything.
			metav1.SetMetaDataAnnotation(&live.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, "4")
			if err := cl.Update(ctx, live); err != nil {
				t.Fatal(err)
			}
			before := read()
			if tc.branch == "" && before.Spec.Branch != appv1alpha1.DefaultBranch {
				t.Fatalf("stored branch = %q, want the CRD's default: the client applies none", before.Spec.Branch)
			}

			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("resync: %v", err)
			}
			after := read()
			if after.ResourceVersion != before.ResourceVersion {
				t.Error("a pass over an unchanged App wrote it")
			}
			if pending := after.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; pending != "" {
				t.Errorf("a pass held generation %s: nobody saved a source", pending)
			}
			if after.Spec.Branch != before.Spec.Branch {
				t.Errorf("branch = %q, want %q kept", after.Spec.Branch, before.Spec.Branch)
			}
		})
	}
}
