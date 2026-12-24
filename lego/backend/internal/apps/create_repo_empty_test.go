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
	"fmt"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w4/m995: a service created on a Git repository with no commits opens no
// first deploy and carries the wait the operator honors; the first push or
// deploy ends it. Render shows the service as not yet deployed.

type emptyRepoCommits struct {
	commitsByRef
	empty    bool
	emptyErr error
	asked    int
}

func (c *emptyRepoCommits) RepoEmpty(context.Context, string, string) (bool, error) {
	c.asked++
	return c.empty, c.emptyErr
}

func TestCreateOnAnEmptyRepositoryOpensNoFirstDeploy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		commits   *emptyRepoCommits
		wantEmpty bool
	}{
		{"no commits", &emptyRepoCommits{empty: true}, true},
		{"has commits", &emptyRepoCommits{}, false},
		{"the lookup failed", &emptyRepoCommits{emptyErr: errors.New("github is down")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
			svc.GitHub = &fakeCloneTokens{defaultBranch: "main"}
			svc.Commits = tc.commits
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

			if _, err := svc.create(ctx, CreateRequest{
				Name: "web", Type: appv1alpha1.TypeWebService, Runtime: "node",
				Repo:         "https://github.com/expressjs/serve-static",
				BuildCommand: "node --version", StartCommand: "node server.js",
			}); err != nil {
				t.Fatalf("create: %v", err)
			}
			if len(rec.appCreates) != 1 || rec.appCreates[0].SkipFirstDeploy != tc.wantEmpty {
				t.Fatalf("store rows = %+v, want SkipFirstDeploy=%v", rec.appCreates, tc.wantEmpty)
			}
			a := getTenantApp(t, cl, "tea-a", "web")
			if _, held := a.Annotations[appv1alpha1.AnnotationRepoEmpty]; held != tc.wantEmpty {
				t.Errorf("repo-empty annotation = %v, want %v", held, tc.wantEmpty)
			}
		})
	}
}

func TestRepoEmptyAsksOnlyForAServiceThatNeverServed(t *testing.T) {
	for _, served := range []bool{false, true} {
		a := blueprintIntentApp(true)
		a.Spec.Repo, a.Spec.Image = checksRepo, ""
		if served {
			a.Status.ActiveRevision = "web-1"
		}
		commits := &emptyRepoCommits{empty: true}
		svc := &Service{Base: &core.Base{Client: fakeClient(a), Namespace: "default"}, Commits: commits}
		got, err := svc.RepoEmpty(context.Background(), a.Name)
		if err != nil || got == served || (commits.asked == 0) != served {
			t.Errorf("served=%v: RepoEmpty = %v, %v after %d GitHub reads", served, got, err, commits.asked)
		}
	}
}

// w4/865: GitHub's answer to a page is kept for minutes without a connection,
// so a deploy opened from a commit ends the notice by itself, while it still
// builds and with no GitHub read. A deploy of another repository, one with no
// commit and a store that cannot say leave the question to GitHub.
func TestRepoEmptyEndsWithADeployFromTheRepository(t *testing.T) {
	const appID = "srv-1"
	for name, tc := range map[string]struct {
		deploy    store.Deploy
		storeErr  error
		wantEmpty bool
	}{
		"building from a commit": {deploy: store.Deploy{Repo: checksRepo, Commit: shaA, Status: store.DeployBuildInProgress}},
		"from another repo":      {deploy: store.Deploy{Repo: checksRepo + "-old", Commit: shaA}, wantEmpty: true},
		"no commit resolved":     {deploy: store.Deploy{Repo: checksRepo}, wantEmpty: true},
		"the store failed":       {deploy: store.Deploy{Repo: checksRepo, Commit: shaA}, storeErr: errors.New("db is down"), wantEmpty: true},
	} {
		t.Run(name, func(t *testing.T) {
			a := blueprintIntentApp(true)
			a.Spec.Repo, a.Spec.Image = checksRepo, ""
			metav1.SetMetaDataLabel(&a.ObjectMeta, store.LabelAppID, appID)
			rec := &recordingStore{}
			// The kept answer, which no later push changes.
			commits := &emptyRepoCommits{empty: true}
			svc := &Service{Base: &core.Base{Client: fakeClient(a), Namespace: "default"}, Store: rec, Commits: commits}
			ctx := core.WithRepoEmptyPageRead(context.Background())
			if got, err := svc.RepoEmpty(ctx, a.Name); err != nil || !got {
				t.Fatalf("before the deploy: RepoEmpty = %v, %v; want empty", got, err)
			}
			asked := commits.asked

			tc.deploy.AppID = appID
			rec.deployCalls, rec.err = []store.Deploy{tc.deploy}, tc.storeErr
			got, err := svc.RepoEmpty(ctx, a.Name)
			if err != nil || got != tc.wantEmpty {
				t.Fatalf("after the deploy: RepoEmpty = %v, %v; want %v", got, err, tc.wantEmpty)
			}
			if read := commits.asked > asked; read != tc.wantEmpty {
				t.Errorf("asked GitHub = %v, want %v", read, tc.wantEmpty)
			}
		})
	}
}

func TestCreateOfAnImageServiceAsksNoRepository(t *testing.T) {
	rec := &recordingStore{}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec)
	svc.GitHub = &fakeCloneTokens{defaultBranch: "main"}
	commits := &emptyRepoCommits{empty: true}
	svc.Commits = commits
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	if _, err := svc.create(ctx, CreateRequest{
		Name: "img", Type: appv1alpha1.TypeWebService, Image: "nginx:1", Port: 80,
	}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if commits.asked != 0 {
		t.Errorf("an image service asked whether a repository is empty %d times", commits.asked)
	}
}

type fakeRepoEmptyReader struct {
	core.RepoCommitReader
	empty bool
	err   error
	paged bool
}

func (f *fakeRepoEmptyReader) RepoEmpty(ctx context.Context, _ string) (bool, error) {
	f.paged = core.RepoEmptyPageRead(ctx)
	return f.empty, f.err
}

// Service.isGithubRepoEmpty is non-null and rides every Server query: a read
// that fails must answer false, never null the service, and a page's read is
// marked so the GitHub layer may keep it.
func TestIsGithubRepoEmptyFieldNeverFailsTheService(t *testing.T) {
	for name, tc := range map[string]struct {
		reader *fakeRepoEmptyReader
		app    AppView
		want   bool
	}{
		"empty":            {&fakeRepoEmptyReader{empty: true}, AppView{ID: "srv-1", Repo: "https://github.com/o/r"}, true},
		"not empty":        {&fakeRepoEmptyReader{}, AppView{ID: "srv-1", Repo: "https://github.com/o/r"}, false},
		"the read failed":  {&fakeRepoEmptyReader{empty: true, err: errors.New("boom")}, AppView{ID: "srv-1", Repo: "https://github.com/o/r"}, false},
		"an image service": {&fakeRepoEmptyReader{empty: true}, AppView{ID: "srv-1"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := core.WithRepoCommits(context.Background(), tc.reader)
			got, err := repoEmptyResolve(graphql.ResolveParams{Source: tc.app, Context: ctx})
			if err != nil || got != tc.want {
				t.Fatalf("isGithubRepoEmpty = %v, %v; want %v", got, err, tc.want)
			}
			if tc.app.Repo != "" && !tc.reader.paged {
				t.Error("the field's read was not marked as a page read")
			}
		})
	}
}

// The first push to the repository deploys the service and ends the wait, at
// once or, under After CI Checks Pass, when its checks pass.
func TestFirstPushEndsTheEmptyRepositoryWait(t *testing.T) {
	waiting := func(a *appv1alpha1.App) *appv1alpha1.App {
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationRepoEmpty, "true")
		return a
	}
	assertDeployed := func(t *testing.T, a *appv1alpha1.App) {
		t.Helper()
		if _, held := a.Annotations[appv1alpha1.AnnotationRepoEmpty]; held || a.Spec.RestartedAt == "" {
			t.Errorf("waiting %v, restartedAt %q; want the push's deploy", held, a.Spec.RestartedAt)
		}
	}
	t.Run("on commit", func(t *testing.T) {
		svc, cl := newService(nil, waiting(autoDeployApp("api", checksRepo)))
		h := &GitWebhook{Svc: svc, GitHubSecret: "gh-key"}
		if rec := postPush(t, h, "gh-key", "push", pushBody(t, checksRepo, "refs/heads/main")); rec.Code != http.StatusOK {
			t.Fatalf("push => %d: %s", rec.Code, rec.Body)
		}
		assertDeployed(t, getApp(t, cl, "api"))
	})
	t.Run("after checks pass", func(t *testing.T) {
		svc, cl := newService(nil, waiting(checksApp("api", checksRepo, shaA)))
		svc.Checks = &fakeChecks{permitted: true, runs: []github.CheckRun{run("completed", "success")}}
		h := &GitWebhook{Svc: svc, GitHubSecret: "gh-key"}
		if rec := postPush(t, h, "gh-key", "check_suite", checkSuiteBody(t, checksRepo, "main", shaA, "completed")); rec.Code != http.StatusOK {
			t.Fatalf("check_suite => %d: %s", rec.Code, rec.Body)
		}
		assertDeployed(t, getApp(t, cl, "api"))
	})
}

// A Blueprint sync that changes a waiting service holds the change while the
// repository is still empty, and deploys it once there is a commit.
func TestBlueprintSyncOnAnEmptyRepositoryOpensNoDeploy(t *testing.T) {
	for _, empty := range []bool{true, false} {
		t.Run(fmt.Sprintf("empty=%v", empty), func(t *testing.T) {
			existing := blueprintIntentApp(true)
			existing.Spec.Repo, existing.Spec.Image = checksRepo, ""
			existing.Annotations = map[string]string{appv1alpha1.AnnotationRepoEmpty: "true"}
			cl := fakeClient(existing)
			rec := &recordingStore{}
			svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rec, Commits: &emptyRepoCommits{empty: empty}}
			final := existing.DeepCopy()
			final.Spec.StartCommand = "node new.js"
			if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
				t.Fatal(err)
			}
			got := getApp(t, cl, existing.Name)
			_, waiting := got.Annotations[appv1alpha1.AnnotationRepoEmpty]
			if waiting != empty || (len(rec.deployCalls) == 0) != empty || got.Spec.StartCommand != "node new.js" {
				t.Errorf("waiting %v, deploy rows %d, start %q; want empty=%v to decide both, and the change saved",
					waiting, len(rec.deployCalls), got.Spec.StartCommand, empty)
			}
		})
	}
}
