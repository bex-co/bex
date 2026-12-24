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

package deploys

import (
	"context"
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGSuspendEndsADeployJustRequested is w34-routine/591's journey on one
// real database: an image-backed Free service is suspended before the operator
// adopts the deploy requested just before, then resumed and deployed again. The
// first deploy ends with the suspend, whether or not a pass runs before the
// resume, and the second starts at once instead of waiting out the gate.
func TestPGSuspendEndsADeployJustRequested(t *testing.T) {
	for _, tc := range []struct {
		name      string
		passFirst bool // a reconciler pass runs before the resume
	}{{"a pass before the resume", true}, {"resumed before any pass", false}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := openPGStore(t)
			stamp := fmt.Sprintf("w34-591-%d", time.Now().UnixNano())
			ten, err := st.CreateWorkspace(ctx, stamp, store.PlanHobby, "owner-"+stamp)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ten.ID) })
			row, err := st.CreateApp(ctx, store.App{TenantID: ten.ID, Name: "web", Type: appv1alpha1.TypeWebService,
				Image: "docker.io/traefik/whoami:v1.10.1", Port: 10000, Replicas: 1, Tier: "free"})
			if err != nil {
				t.Fatal(err)
			}
			cl := interceptor.NewClient(fakeClient().(client.WithWatch), rendertest.AppWrites(t))
			rec := store.NewReconciler(cl, st)
			pass := func() {
				t.Helper()
				if err := rec.ReconcileOnce(ctx); err != nil {
					t.Fatal(err)
				}
			}
			base := &core.Base{Client: cl, Namespace: "default", Clock: time.Now}
			svc := &Service{Base: base, Store: st}
			lifecycle := &apps.Service{Base: base, Store: st}
			app := func() *appv1alpha1.App {
				t.Helper()
				var list appv1alpha1.AppList
				if err := cl.List(ctx, &list, client.MatchingLabels{store.LabelAppID: row.ID}); err != nil || len(list.Items) != 1 {
					t.Fatalf("Apps of %s = %d (err %v), want one", row.ID, len(list.Items), err)
				}
				return &list.Items[0]
			}

			pass() // creates the App
			live := app()
			live.Status = appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, Image: row.Image, ReleaseGeneration: 1, ObservedGeneration: 1, ActiveRevision: "rev-1",
				Conditions: []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Running", ObservedGeneration: 1}}}
			if err := cl.Update(ctx, live); err != nil {
				t.Fatal(err)
			}
			pass() // closes the create's deploy live

			first, err := svc.Trigger(ctx, row.ID, TriggerParams{})
			if err != nil {
				t.Fatal(err)
			}
			pass()
			if held := app().Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; held != "" {
				t.Fatalf("the pass after the deploy held generation %s: nobody saved a source", held)
			}
			if _, err := lifecycle.Suspend(ctx, row.ID); err != nil {
				t.Fatal(err)
			}
			if tc.passFirst {
				pass()
			}
			if _, err := lifecycle.Resume(ctx, row.ID); err != nil {
				t.Fatal(err)
			}
			if !tc.passFirst {
				pass()
			}
			if got, err := svc.Get(ctx, row.ID, first.ID); err != nil || got.Status != store.DeployCanceled || got.CancelReason != "Canceled when the service was suspended" {
				t.Fatalf("the suspended deploy = %s %q (err %v), want canceled by the suspend", got.Status, got.CancelReason, err)
			}

			second, err := svc.Trigger(ctx, row.ID, TriggerParams{})
			if err != nil {
				t.Fatal(err)
			}
			if second.Status != store.DeployCreated {
				t.Errorf("the deploy after the resume = %s, want it to start at once", second.Status)
			}
		})
	}
}
