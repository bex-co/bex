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
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// compareOverHTTP is a fakeClient whose CompareCommits is the real client's,
// so the lookup is read end to end from GitHub's HTTP answer.
type compareOverHTTP struct {
	*fakeClient
	api *Client
}

func (c compareOverHTTP) CompareCommits(ctx context.Context, token, owner, repo, base, head string) (string, error) {
	return c.api.CompareCommits(ctx, token, owner, repo, base, head)
}

// TestCommitContains (w2/m1205/t001): GitHub's compare of ancestor...commit,
// addressed by SHA through the workspace's connection, answers yes, no, or an
// error that means bex cannot say.
func TestCommitContains(t *testing.T) {
	const ancestor, commit = testCommitB, testCommitA
	for _, c := range []struct {
		name      string
		status    int
		body      string
		connected bool
		want      bool
		cannotSay bool
	}{
		{name: "ahead", status: http.StatusOK, body: `{"status":"ahead","ahead_by":2}`, connected: true, want: true},
		{name: "identical", status: http.StatusOK, body: `{"status":"identical","ahead_by":0}`, connected: true, want: true},
		{name: "behind", status: http.StatusOK, body: `{"status":"behind","ahead_by":0}`, connected: true},
		{name: "diverged", status: http.StatusOK, body: `{"status":"diverged","ahead_by":1}`, connected: true},
		{name: "a commit GitHub does not show", status: http.StatusNotFound, body: `{"message":"Not Found"}`, connected: true, cannotSay: true},
		{name: "server error", status: http.StatusBadGateway, body: `{"message":"Server Error"}`, connected: true, cannotSay: true},
		{name: "an unknown status", status: http.StatusOK, body: `{"status":"unrelated"}`, connected: true, cannotSay: true},
		{name: "no connection", status: http.StatusOK, body: `{"status":"ahead"}`, cannotSay: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = append(asked, r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.body)
			}))
			defer srv.Close()
			st := newFakeStore()
			if c.connected {
				st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
			}
			svc := &Service{Base: &core.Base{Namespace: "default"}, Store: st,
				GitHub: compareOverHTTP{fakeClient: &fakeClient{token: "inst"}, api: &Client{baseURL: srv.URL, httpClient: srv.Client()}}}

			got, err := svc.DeployCommitSource().CommitContains(context.Background(), "default", "https://github.com/octo/app", commit, ancestor)
			if c.cannotSay {
				if err == nil {
					t.Fatalf("CommitContains = %v with no error, want cannot say", got)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("CommitContains = %v, %v, want %v", got, err, c.want)
			}
			if want := "/repos/octo/app/compare/" + ancestor + "..." + commit + "?per_page=1 token inst"; len(asked) != 1 || asked[0] != want {
				t.Fatalf("asked %v, want %q: the commits by SHA, through the connection", asked, want)
			}
		})
	}
}

func TestCommitContainsOffGitHubCannotSay(t *testing.T) {
	svc := commitService(&fakeClient{}, true)
	if _, err := svc.DeployCommitSource().CommitContains(context.Background(), "default", "https://gitlab.com/octo/app", testCommitA, testCommitB); err == nil {
		t.Fatal("a repository off GitHub answered, want cannot say")
	}
	svc.GitHub = nil
	if _, err := svc.DeployCommitSource().CommitContains(context.Background(), "default", "https://github.com/octo/app", testCommitA, testCommitB); !errors.Is(err, core.ErrGitHubUnavailable) {
		t.Fatalf("GitHub unconfigured => %v, want ErrGitHubUnavailable", err)
	}
}
