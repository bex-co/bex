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

package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The commit list behind Render's Deploy a specific commit picker (w2/m861).

func TestRecentCommitsReadsThroughTheConnectionOrAnonymously(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)
	for _, path := range []struct {
		name      string
		connected bool
		token     string
	}{
		{"installation", true, "inst-token"},
		{"public repository", false, ""},
	} {
		t.Run(path.name, func(t *testing.T) {
			cl := &fakeClient{token: "inst-token", branchCommits: []Commit{
				{SHA: testCommitA, Message: "newest\n\nbody", AuthorAt: &at},
				{SHA: testCommitB, Message: "older"},
			}}
			got, err := commitService(cl, path.connected).DeployCommitSource().RecentCommits(context.Background(), "default", "https://github.com/octo/app.git", "main", 10)
			if err != nil {
				t.Fatal(err)
			}
			want := []store.CommitInfo{{Hash: testCommitA, Message: "newest\n\nbody", AuthorAt: &at}, {Hash: testCommitB, Message: "older"}}
			if len(got) != 2 || got[0].Hash != want[0].Hash || got[0].Message != want[0].Message || got[0].AuthorAt != &at || got[1] != want[1] {
				t.Fatalf("RecentCommits = %+v, want %+v newest first", got, want)
			}
			if len(cl.gotListCommits) != 1 || cl.gotListCommits[0] != [5]string{path.token, "octo", "app", "main", "10"} {
				t.Fatalf("ListCommits reads = %v, want one of octo/app@main, 10, with token %q", cl.gotListCommits, path.token)
			}
		})
	}
}

func TestRecentCommitsRefusesAHostItCannotList(t *testing.T) {
	cl := &fakeClient{}
	svc := commitService(cl, true)
	for _, repo := range []string{
		"https://gitlab.com/octo/app",
		"https://bitbucket.org/octo/app",
		"https://evil.example/@github.com/octo/app", // never a github.com origin
	} {
		_, err := svc.DeployCommitSource().RecentCommits(context.Background(), "default", repo, "main", 10)
		if !errors.Is(err, core.ErrRepoCommitsUnlistable) {
			t.Errorf("RecentCommits(%s) err = %v, want ErrRepoCommitsUnlistable", repo, err)
		}
	}
	if len(cl.gotListCommits) != 0 {
		t.Fatalf("ListCommits reads = %v, want none", cl.gotListCommits)
	}
	unconfigured := &Service{Base: &core.Base{Namespace: "default"}}
	if _, err := unconfigured.DeployCommitSource().RecentCommits(context.Background(), "default", "https://github.com/octo/app", "main", 10); !errors.Is(err, core.ErrRepoCommitsUnlistable) {
		t.Fatalf("unconfigured GitHub err = %v, want ErrRepoCommitsUnlistable", err)
	}
}

// GitHub answers 404 both for a branch the repository lacks and for a
// repository it does not show: only the first is a list with nothing in it.
func TestRecentCommitsTellsAMissingBranchFromAHiddenRepository(t *testing.T) {
	ctx := context.Background()
	empty := &fakeClient{token: "inst-token", repoOK: true, listCommitsErr: ErrNoBranchCommits}
	got, err := commitService(empty, true).DeployCommitSource().RecentCommits(ctx, "default", "https://github.com/octo/app", "gone", 10)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("missing branch = %v, %v; want an empty list", got, err)
	}
	hidden := &fakeClient{token: "inst-token", listCommitsErr: ErrNoBranchCommits}
	if got, err := commitService(hidden, true).DeployCommitSource().RecentCommits(ctx, "default", "https://github.com/octo/app", "main", 10); !errors.Is(err, core.ErrBadRequest) || got != nil {
		t.Fatalf("hidden repository = %v, %v; want a refusal, not an empty list", got, err)
	}
	failing := &fakeClient{token: "inst-token", listCommitsErr: &APIError{Status: http.StatusBadGateway}}
	if _, err := commitService(failing, true).DeployCommitSource().RecentCommits(ctx, "default", "https://github.com/octo/app", "main", 10); err == nil {
		t.Fatal("a failed read answered no error")
	}
}

// A list is kept briefly per workspace, repository, branch and size; a failed
// read is not kept, so a retry reads again.
func TestRecentCommitsKeepsAListBriefly(t *testing.T) {
	ctx := context.Background()
	cl := &fakeClient{branchCommits: []Commit{{SHA: testCommitA}}}
	svc := commitService(cl, false)
	src := svc.DeployCommitSource()
	for range 2 {
		if _, err := src.RecentCommits(ctx, "default", "https://github.com/Octo/App", "main", 10); err != nil {
			t.Fatal(err)
		}
	}
	if len(cl.gotListCommits) != 1 {
		t.Fatalf("ListCommits reads = %d, want 1 for a list reopened at once", len(cl.gotListCommits))
	}
	_, _ = src.RecentCommits(ctx, "default", "https://github.com/octo/app", "dev", 10)
	_, _ = src.RecentCommits(ctx, "default", "https://github.com/octo/app", "main", 25)
	_, _ = src.RecentCommits(ctx, "other", "https://github.com/octo/app", "main", 10)
	if len(cl.gotListCommits) != 4 {
		t.Fatalf("ListCommits reads = %d, want a read per branch, size and workspace", len(cl.gotListCommits))
	}
	now := time.Now()
	svc.recentCommitsCache.Now = func() time.Time { return now.Add(recentCommitsTTL) }
	if _, err := src.RecentCommits(ctx, "default", "https://github.com/octo/app", "main", 10); err != nil {
		t.Fatal(err)
	}
	if len(cl.gotListCommits) != 5 {
		t.Fatalf("ListCommits reads = %d, want a fresh read once the list is %s old", len(cl.gotListCommits), recentCommitsTTL)
	}

	flaky := &fakeClient{listCommitsErr: errors.New("github down")}
	flakySrc := commitService(flaky, false).DeployCommitSource()
	for range 2 {
		if _, err := flakySrc.RecentCommits(ctx, "default", "https://github.com/octo/app", "main", 10); err == nil {
			t.Fatal("a failed read answered no error")
		}
	}
	if len(flaky.gotListCommits) != 2 {
		t.Fatalf("ListCommits reads = %d, want a failure retried", len(flaky.gotListCommits))
	}
}

func TestClientListCommits(t *testing.T) {
	var asked []string
	status, body := http.StatusOK, `[{"sha":"`+testCommitA+`","commit":{"message":"newest","author":{"date":"2026-12-07T09:30:00Z"}}},{"sha":"`+testCommitB+`","commit":{"message":"older","author":{"date":"2026-12-06T09:30:00Z"}}}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &Client{baseURL: srv.URL, httpClient: srv.Client()}

	got, err := c.ListCommits(context.Background(), "tok", "octo", "app", "feature/x", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].SHA != testCommitA || got[0].Message != "newest" || got[0].AuthorAt == nil || !got[0].AuthorAt.Equal(time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)) || got[1].SHA != testCommitB {
		t.Fatalf("ListCommits = %+v", got)
	}
	if want := "/repos/octo/app/commits?sha=feature%2Fx&per_page=10 token tok"; len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %v, want %q", asked, want)
	}

	for _, s := range []int{http.StatusNotFound, http.StatusConflict} {
		status, body = s, `{"message":"Not Found"}`
		if _, err := c.ListCommits(context.Background(), "", "octo", "app", "gone", 10); !errors.Is(err, ErrNoBranchCommits) {
			t.Errorf("status %d err = %v, want ErrNoBranchCommits", s, err)
		}
	}
	status = http.StatusForbidden
	var apiErr *APIError
	if _, err := c.ListCommits(context.Background(), "", "octo", "app", "main", 10); !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		t.Fatalf("403 err = %v, want an *APIError", err)
	}
}
