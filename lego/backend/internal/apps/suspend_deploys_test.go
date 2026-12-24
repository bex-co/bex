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

package apps

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/591: "Suspending also cancels a deploy … that is in progress"
// (Render's suspend_service). The suspend stamps the cancel itself, so a resume
// that follows at once, before the control plane's next pass, does not bring
// the deploy back. A deploy that serves already, or one that has ended, is left
// alone, and a deploy history that cannot be read does not refuse the suspend.
func TestSuspendEndsTheDeploysInProgress(t *testing.T) {
	building := store.Deploy{ID: "dep-1", Generation: 7, Status: store.DeployBuildInProgress}
	waiting := store.Deploy{ID: "dep-2", Generation: 8, Status: store.DeployQueued, OverlapPending: true}
	ended := store.Deploy{ID: "dep-0", Generation: 6, Status: store.DeployLive}
	cases := map[string]struct {
		history []store.Deploy
		listErr error
		serving string
		want    string // the release both annotations name; "" for neither
	}{
		"one in progress":                    {history: []store.Deploy{building, ended}, serving: "rev-6", want: "7"},
		"one waiting behind it":              {history: []store.Deploy{waiting, building, ended}, serving: "rev-6", want: "8"},
		"its release serves, the row behind": {history: []store.Deploy{building, ended}, serving: "rev-7"},
		"none in progress":                   {history: []store.Deploy{ended}, serving: "rev-6"},
		"no history to read":                 {history: []store.Deploy{building}, listErr: errors.New("database unavailable"), serving: "rev-6"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			app := managedApp("web", "srv-1")
			app.Spec.Type, app.Spec.Tier = appv1alpha1.TypeWebService, "free"
			app.Status.ActiveRevision = tc.serving
			svc, cl := newService(&recordingStore{liveDeploys: tc.history, listErr: tc.listErr}, app)
			if view, err := svc.Suspend(ctx, "web"); err != nil || !view.Suspended {
				t.Fatalf("Suspend = suspended %v, %v", view.Suspended, err)
			}
			if !getApp(t, cl, "web").Spec.Suspended {
				t.Fatal("the App is not suspended")
			}
			if _, err := svc.Resume(ctx, "web"); err != nil {
				t.Fatalf("Resume: %v", err)
			}
			got := getApp(t, cl, "web")
			if got.Spec.Suspended {
				t.Fatal("the App is still suspended")
			}
			for _, key := range []string{appv1alpha1.AnnotationCanceledReleaseGeneration, appv1alpha1.AnnotationSuspendCanceledReleaseGeneration} {
				if got.Annotations[key] != tc.want {
					t.Errorf("%s = %q after the resume, want %q", key, got.Annotations[key], tc.want)
				}
			}
		})
	}
}
