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
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/069: the operator records a build's push and a pre-deploy step's start
// and end to the microsecond, and the facts bex-api dates build_ended,
// pre_deploy_started and pre_deploy_ended by keep it, as Render's events read
// (…T04:20:07.5311Z, read live 2026-12-29). What an older operator recorded
// to the whole second reads so.
func TestBuildAndPreDeployFactsKeepTheOperatorsMicrosecond(t *testing.T) {
	ctx := context.Background()
	d := DesiredApp{App: App{Repo: "https://example.com/r.git", Type: appv1alpha1.TypeWebService}}
	for name, stamps := range map[string]struct{ buildStarted, pushed, stepStarted, stepEnded string }{
		"recorded to the microsecond":                 {"2026-12-29T04:19:58Z", "2026-12-29T04:20:07.5311Z", "2026-12-29T04:20:08.373257Z", "2026-12-29T04:20:14.208403Z"},
		"recorded to the second by an older operator": {"2026-12-26T05:04:40Z", "2026-12-26T05:05:02Z", "2026-12-26T05:05:03Z", "2026-12-26T05:05:08Z"},
	} {
		t.Run(name, func(t *testing.T) {
			rec, st, _ := newTestReconciler(t)
			app := &appv1alpha1.App{}
			app.Status.ReleaseGeneration = 4
			app.Status.BuildRun = &appv1alpha1.BuildRunStatus{Generation: 4, StartedAt: stamps.buildStarted, FinishedAt: stamps.pushed}
			app.Status.PreDeploy = &appv1alpha1.PreDeployStatus{Job: "pre-web-gen-4", Generation: 4, Status: appv1alpha1.PreDeploySucceeded,
				StartedAt: stamps.stepStarted, FinishedAt: stamps.stepEnded}
			open := Deploy{ID: "dep-1", AppID: "srv-1", Generation: 4, Status: DeployBuildInProgress, CreatedAt: time.Now()}
			rec.recordLifecycleFacts(ctx, d, open, app, DeployPreDeployInProgress)

			st.mu.Lock()
			defer st.mu.Unlock()
			for key, want := range map[string]string{
				"build_ended":        stamps.pushed,
				"pre_deploy_started": stamps.stepStarted,
				"pre_deploy_ended":   stamps.stepEnded,
			} {
				fact, ok := st.eventFacts["deploy:dep-1:"+key]
				if !ok {
					t.Fatalf("no %s fact among %v", key, st.eventFacts)
				}
				if got := fact.At.UTC().Format(time.RFC3339Nano); got != want {
					t.Errorf("%s at %s, want the operator's %s", key, got, want)
				}
			}
		})
	}
}
