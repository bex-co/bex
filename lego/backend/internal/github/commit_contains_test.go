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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// compareOverHTTP is a fakeClient whose Compare is the real client's, so the
// lookup is read end to end from GitHub's HTTP answer.
type compareOverHTTP struct {
	*fakeClient
	api *Client
}

func (c compareOverHTTP) Compare(ctx context.Context, token, owner, repo, base, head string) (Comparison, error) {
	return c.api.Compare(ctx, token, owner, repo, base, head)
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

// TestPushFilesChangedFiles (w2/m1206/t002): the files a force push dropped
// are GitHub's compare of after...before, read through the installation that
// delivered the push, a rename under both its names. A list at GitHub's
// 300-file limit and any failed read mean bex cannot list them all.
func TestPushFilesChangedFiles(t *testing.T) {
	const base, head = testCommitA, testCommitB
	files := func(n int) string {
		entries := make([]string, n)
		for i := range entries {
			entries[i] = fmt.Sprintf(`{"filename":"docs/%d.md","status":"modified"}`, i)
		}
		return `{"status":"diverged","files":[` + strings.Join(entries, ",") + `]}`
	}
	for _, c := range []struct {
		name      string
		status    int
		body      string
		want      []string
		wantN     int
		cannotSay bool
	}{
		{name: "a rename and a change", status: http.StatusOK,
			body: `{"status":"diverged","files":[{"filename":"docs/moved.go","status":"renamed","previous_filename":"services/api/moved.go"},{"filename":"README.md","status":"modified"}]}`,
			want: []string{"docs/moved.go", "services/api/moved.go", "README.md"}, wantN: 3},
		{name: "nothing dropped", status: http.StatusOK, body: `{"status":"behind","files":[]}`},
		{name: "299 files, one renamed", status: http.StatusOK,
			body: strings.Replace(files(299), `"status":"modified"}`, `"status":"renamed","previous_filename":"old.md"}`, 1), wantN: 300},
		{name: "300 files", status: http.StatusOK, body: files(300), cannotSay: true},
		{name: "a commit GitHub does not show", status: http.StatusNotFound, body: `{"message":"Not Found"}`, cannotSay: true},
		{name: "server error", status: http.StatusBadGateway, body: `{"message":"Server Error"}`, cannotSay: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked = append(asked, r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.body)
			}))
			defer srv.Close()
			api := &Client{baseURL: srv.URL, httpClient: srv.Client()}
			svc := &Service{Base: &core.Base{Namespace: "default"},
				GitHub: compareOverHTTP{fakeClient: &fakeClient{tokenByInst: map[int64]string{7: "inst"}}, api: api}}

			got, err := svc.PushFiles().ChangedFiles(context.Background(), 7, "https://github.com/octo/app.git", base, head)
			if want := "/repos/octo/app/compare/" + base + "..." + head + "?per_page=1 token inst"; len(asked) == 0 || asked[0] != want {
				t.Fatalf("asked %v, want %q: the commits by SHA, through the delivery's installation", asked, want)
			}
			if c.cannotSay {
				if err == nil {
					t.Fatalf("ChangedFiles = %v with no error, want cannot say", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ChangedFiles: %v", err)
			}
			if len(got) != c.wantN || c.want != nil && !slices.Equal(got, c.want) {
				t.Fatalf("ChangedFiles = %d names %v, want %d %v", len(got), got, c.wantN, c.want)
			}
		})
	}
}

func TestPushFilesOffGitHubCannotSay(t *testing.T) {
	svc := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{}}
	if _, err := svc.PushFiles().ChangedFiles(context.Background(), 7, "https://gitlab.com/octo/app", testCommitA, testCommitB); err == nil {
		t.Fatal("a repository off GitHub answered, want cannot say")
	}
	svc.GitHub = nil
	if _, err := svc.PushFiles().ChangedFiles(context.Background(), 7, "https://github.com/octo/app", testCommitA, testCommitB); !errors.Is(err, core.ErrGitHubUnavailable) {
		t.Fatalf("GitHub unconfigured => %v, want ErrGitHubUnavailable", err)
	}
}
