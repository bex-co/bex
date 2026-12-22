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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m995: a service on a Git repository with no commits opens no doomed
// deploy. Render's dashboard matches /git repository is empty/ on the refusal.

type emptinessResolver struct {
	fakeResolver
	empty    bool
	emptyErr error
}

func (f *emptinessResolver) RepoEmpty(context.Context, string, string) (bool, error) {
	return f.empty, f.emptyErr
}

func TestTriggerRefusesAnEmptyRepositoryAndOpensNothing(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, repoApp("web", "srv-1", "main"))
	svc.Commits = &emptinessResolver{empty: true}

	_, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != core.CodeRepoEmpty {
		t.Fatalf("Trigger = %v, want a coded 400 %s", err, core.CodeRepoEmpty)
	}
	if !strings.Contains(err.Error(), "Git repository is empty") || err.Error() != core.RepoEmptyDeployMessage {
		t.Errorf("refusal = %q, want Render's sentence", err)
	}
	if list, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{}); len(list) != 0 {
		t.Errorf("a refused deploy opened %d deploy rows", len(list))
	}

	// The deploy hook answers 400 with the same message.
	hook, err := svc.GetDeployHook(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	svc.DeployHookHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, hook.URL, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Git repository is empty") {
		t.Errorf("hook = %d %s, want 400 with the empty-repository message", rec.Code, rec.Body.String())
	}
}

// A lookup that cannot be made, a repository with commits and a restart all
// open the deploy as before, and the deploy clears the wait the create left.
func TestRepoEmptyRefusesOnlyAnEmptyRepository(t *testing.T) {
	for name, resolver := range map[string]*emptinessResolver{
		"has commits":        {empty: false},
		"GitHub unreachable": {emptyErr: errors.New("github is down")},
	} {
		t.Run(name, func(t *testing.T) {
			ds := newFakeStore()
			app := repoApp("web", "srv-1", "main")
			app.Annotations = map[string]string{appv1alpha1.AnnotationRepoEmpty: "true"}
			svc, cl := newService(ds, app)
			svc.Commits = resolver
			if _, err := svc.Trigger(context.Background(), "web", TriggerParams{}); err != nil {
				t.Fatalf("Trigger = %v, want the deploy to open", err)
			}
			if _, held := getApp(t, cl, "web").Annotations[appv1alpha1.AnnotationRepoEmpty]; held {
				t.Error("a deploy left the repo-empty wait on the App")
			}
		})
	}
	t.Run("a restart", func(t *testing.T) {
		svc, _ := newService(newFakeStore(), repoApp("web", "srv-1", "main"))
		svc.Commits = &emptinessResolver{empty: true}
		if _, err := svc.triggerFetched(context.Background(), "web", repoApp("web", "srv-1", "main"), TriggerParams{restart: true}, store.TriggerRestart); errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("a restart was refused: %v", err)
		}
	})
}

// A resume of a service whose repository has no commits has nothing to deploy:
// it resumes at once instead of being refused.
func TestResumeOnAnEmptyRepositoryOpensNoDeploy(t *testing.T) {
	ds := newFakeStore()
	app := repoApp("web", "srv-1", "main")
	app.Spec.Suspended = true
	svc, _ := newService(ds, app)
	svc.Commits = &emptinessResolver{empty: true}
	id, opened, err := svc.ResumeDeploy(context.Background(), "web", app, (&resumeChange{}).apply)
	if err != nil || opened || id != "" {
		t.Fatalf("ResumeDeploy = %q opened %v, %v; want no deploy and no refusal", id, opened, err)
	}
	if list, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{}); len(list) != 0 {
		t.Errorf("the resume opened %d deploy rows", len(list))
	}
}
