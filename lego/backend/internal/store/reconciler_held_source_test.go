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

	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w36/018: a source save marks the App (generation 5 of an App at 4), writes
// its row, then changes the App. A resync that copies the row in between, or
// after a save whose App write never landed, copies a source no deploy asked
// for. A deploy requested after the marker has taken the generation it names,
// so the copy holds the source itself and records the spec that deploy was
// requested with. A copy the marker still holds, and the row writes a deploy
// makes ahead of its own App write, change no annotation.
func TestAResyncHoldsTheSourceItCopies(t *testing.T) {
	const saved, deployed, legacyImage = "5", "5", "nginx:1.26"
	saveBranch := func(row *App) { row.Branch = "release" }
	cases := map[string]struct {
		row              func(row *App)
		pending, release string // on the App the resync finds; "" for none
		adopted          int64
		image            string // the App's image before the resync
		wantPending      string
		wantRecord       int64
	}{
		"a save, no deploy since":           {row: saveBranch, pending: saved, release: "4", adopted: 4, wantPending: saved},
		"a deploy since the marker":         {row: saveBranch, pending: saved, release: deployed, adopted: 4, wantPending: "6", wantRecord: 5},
		"a deploy since, adopted already":   {row: saveBranch, pending: saved, release: deployed, adopted: 5, wantPending: "6"},
		"a new repository":                  {row: func(row *App) { row.Repo = "https://github.com/acme/other" }, pending: saved, release: deployed, adopted: 4, wantPending: "6", wantRecord: 5},
		"a prebuilt image":                  {row: func(row *App) { row.Repo, row.Image = "", "nginx:1.27" }, pending: saved, release: deployed, adopted: 4, wantPending: "6", wantRecord: 5},
		"a registry credential":             {row: func(row *App) { row.RegistryCredentialID = new("rgc-1") }, pending: saved, release: deployed, adopted: 4, wantPending: "6", wantRecord: 5},
		"a build source":                    {row: func(row *App) { row.Repo, row.BuildSourceID = "", "bds-1" }, pending: saved, release: deployed, adopted: 4, wantPending: "6", wantRecord: 5},
		"a deploy leaving a rollback image": {row: func(*App) {}, release: "4", adopted: 4, image: legacyImage},
		"a scale":                           {row: func(row *App) { row.Replicas = 3 }, pending: saved, release: deployed, adopted: 4, wantPending: saved},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			ten, _ := st.CreateTenant(ctx, "acme", "starter")
			row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Repo: "https://github.com/acme/web", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
			if err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("create projection: %v", err)
			}
			read := func() *appv1alpha1.App {
				var list appv1alpha1.AppList
				if err := cl.List(ctx, &list); err != nil || len(list.Items) != 1 {
					t.Fatalf("Apps = %d (err %v), want one", len(list.Items), err)
				}
				return &list.Items[0]
			}
			live := read()
			live.Generation = 5
			live.Spec.Image = tc.image
			live.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: tc.release}
			if tc.pending != "" {
				metav1.SetMetaDataAnnotation(&live.ObjectMeta, appv1alpha1.AnnotationPendingSourceGeneration, tc.pending)
			}
			if err := cl.Update(ctx, live); err != nil {
				t.Fatal(err)
			}
			live.Status.ReleaseGeneration = tc.adopted
			if err := cl.Status().Update(ctx, live); err != nil {
				t.Fatal(err)
			}
			requested := *read().Spec.DeepCopy()

			st.mu.Lock()
			changed := st.apps[row.ID]
			tc.row(&changed)
			st.apps[row.ID] = changed
			st.mu.Unlock()
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatalf("resync: %v", err)
			}

			got := &appv1alpha1.App{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(live), got); err != nil {
				t.Fatal(err)
			}
			if apiequality.Semantic.DeepEqual(got.Spec, requested) {
				t.Fatal("the resync copied nothing onto the App")
			}
			if pending := got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; pending != tc.wantPending {
				t.Errorf("pending generation = %q, want %q", pending, tc.wantPending)
			}
			record, err := appv1alpha1.RequestedReleaseOf(got)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantRecord == 0 {
				if record != nil {
					t.Fatalf("record %+v, want none", record)
				}
				return
			}
			if record == nil || record.Generation != tc.wantRecord || !apiequality.Semantic.DeepEqual(record.Spec, requested) {
				t.Fatalf("record %+v, want release %d with the spec it was requested with", record, tc.wantRecord)
			}
		})
	}
}
