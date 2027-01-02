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
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/591: the operator adopts no release while a saved source holds
// the App or a cancel is settling. A suspend then left the requested deploy
// "created", and every later deploy waiting behind it, until the gate timeout.
// It ends that deploy like an adopted one, but only on an App that carries the
// deploy's request, and only while the service is suspended.
func TestASuspendEndsADeployTheOperatorHasNotAdopted(t *testing.T) {
	const served, requested = 6, 7
	cases := map[string]struct {
		annotations map[string]string
		resumed     bool // the row's suspension is over; the App this pass read is older
		canceled    bool
	}{
		"requested, then suspended": {
			annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "7"}, canceled: true,
		},
		"held by a saved source": {
			annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "7", appv1alpha1.AnnotationPendingSourceGeneration: "8"}, canceled: true,
		},
		"left running by the cancel of a newer deploy": {
			annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "8", appv1alpha1.AnnotationCanceledReleaseGeneration: "8",
				appv1alpha1.AnnotationSurvivingReleaseGeneration: "7"}, canceled: true,
		},
		"an App read before the deploy": {annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "6"}},
		"the deploy its resume opened": {
			annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "7", appv1alpha1.AnnotationResumeReleaseGeneration: "7"},
		},
		"resumed since the pass read the App": {
			annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "7"}, resumed: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			rec, st, cl := newTestReconciler(t)
			row, open := unadoptedDeploy(t, st, requested, !tc.resumed)
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-suspend", Generation: requested, Annotations: tc.annotations},
				Spec:       appv1alpha1.AppSpec{Image: row.Image, Suspended: true},
				Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseHibernated, ReleaseGeneration: served, ActiveRevision: "rev-6", ObservedGeneration: requested},
			}
			if err := cl.Create(ctx, app); err != nil {
				t.Fatal(err)
			}
			rec.recordDeploy(ctx, DesiredApp{App: row}, open, app)

			got, err := st.GetDeploy(ctx, row.ID, open.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.canceled {
				if got.Status != DeployCreated {
					t.Fatalf("deploy = %s %q, want it left open", got.Status, got.CancelReason)
				}
				return
			}
			if got.Status != DeployCanceled || got.CancelReason != suspendCancelReason {
				t.Fatalf("deploy = %s %q, want canceled by the suspend", got.Status, got.CancelReason)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
				t.Fatal(err)
			}
			if canceled, _ := canceledReleaseGeneration(&stored); canceled < requested {
				t.Errorf("cancel stamp = %d, want the release ended or a resume rolls it", canceled)
			}
			if survivor, ok := appv1alpha1.GenerationAnnotation(&stored, appv1alpha1.AnnotationSurvivingReleaseGeneration); ok {
				t.Errorf("release %d is still named as running", survivor)
			}
			next, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, requested+2, CommitInfo{}, "")
			if err != nil {
				t.Fatal(err)
			}
			if next.Status != DeployCreated || next.OverlapPending {
				t.Errorf("the next deploy = %s (waiting %v), want it to start at once", next.Status, next.OverlapPending)
			}
		})
	}
}

// The suspend verb stamps the cancel itself, so a resume that lands before the
// next pass leaves every deploy that was in progress canceled, and saying why.
// A cancel stamped later is its own.
func TestADeployEndedByASuspendStaysCanceledOnceResumed(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	row, first := unadoptedDeploy(t, st, 7, false)
	second, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, 8, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-suspend", Generation: 8,
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "8"}},
		Spec:   appv1alpha1.AppSpec{Image: row.Image},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 6, ActiveRevision: "rev-6", ObservedGeneration: 8},
	}
	if err := cl.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := StampSuspendedRelease(ctx, cl, app, 8); err != nil {
		t.Fatal(err)
	}
	for _, open := range []Deploy{first, second} {
		rec.recordDeploy(ctx, DesiredApp{App: row}, open, app)
		got, err := st.GetDeploy(ctx, row.ID, open.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != DeployCanceled || got.CancelReason != suspendCancelReason {
			t.Errorf("release %d = %s %q, want canceled by the suspend", open.Generation, got.Status, got.CancelReason)
		}
	}

	third, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, 9, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := CancelUnservedRelease(ctx, cl, app, 9, nil, ""); err != nil {
		t.Fatal(err)
	}
	rec.recordDeploy(ctx, DesiredApp{App: row}, third, app)
	if got, err := st.GetDeploy(ctx, row.ID, third.ID); err != nil || got.Status != DeployCanceled || got.CancelReason != "" {
		t.Errorf("a user's cancel after the suspend = %s %q (err %v), want no suspend reason", got.Status, got.CancelReason, err)
	}
}

// unadoptedDeploy is a service with a deploy of generation the operator has
// not adopted.
func unadoptedDeploy(t *testing.T, st *memStore, generation int64, suspended bool) (App, Deploy) {
	t.Helper()
	ctx := context.Background()
	tenant, err := st.CreateTenant(ctx, "suspend", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "docker.io/traefik/whoami:latest", Tier: "free", Suspended: suspended})
	if err != nil {
		t.Fatal(err)
	}
	// The create's own deploy ended before this one.
	open, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, generation, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	for id, d := range st.deploys {
		if d.AppID == row.ID && id != open.ID {
			delete(st.deploys, id)
		}
	}
	open.Status, open.OverlapPending = DeployCreated, false
	st.deploys[open.ID] = open
	return row, open
}
