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
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestDetectRuntime(t *testing.T) {
	tests := []struct {
		name    string
		entries []RepoTreeEntry
		want    RuntimeDetection
	}{
		{"docker", []RepoTreeEntry{{Name: "Dockerfile", Type: "file"}}, RuntimeDetection{"docker", "Dockerfile"}},
		{"go", []RepoTreeEntry{{Name: "go.mod", Type: "file"}}, RuntimeDetection{"go", "go.mod"}},
		{"node", []RepoTreeEntry{{Name: "package.json", Type: "file"}}, RuntimeDetection{"node", "package.json"}},
		{"python requirements", []RepoTreeEntry{{Name: "requirements.txt", Type: "file"}}, RuntimeDetection{"python", "requirements.txt"}},
		{"python pyproject", []RepoTreeEntry{{Name: "pyproject.toml", Type: "file"}}, RuntimeDetection{"python", "pyproject.toml"}},
		{"ruby", []RepoTreeEntry{{Name: "Gemfile", Type: "file"}}, RuntimeDetection{"ruby", "Gemfile"}},
		{"elixir", []RepoTreeEntry{{Name: "mix.exs", Type: "file"}}, RuntimeDetection{"elixir", "mix.exs"}},
		{"rust", []RepoTreeEntry{{Name: "Cargo.toml", Type: "file"}}, RuntimeDetection{"rust", "Cargo.toml"}},
		{"docker wins over native", []RepoTreeEntry{{Name: "package.json", Type: "file"}, {Name: "Dockerfile", Type: "file"}}, RuntimeDetection{"docker", "Dockerfile"}},
		{"two python manifests agree", []RepoTreeEntry{{Name: "pyproject.toml", Type: "file"}, {Name: "requirements.txt", Type: "file"}}, RuntimeDetection{"python", "requirements.txt"}},
		{"conflicting native manifests", []RepoTreeEntry{{Name: "go.mod", Type: "file"}, {Name: "package.json", Type: "file"}}, RuntimeDetection{}},
		{"manifest-named directory ignored", []RepoTreeEntry{{Name: "Cargo.toml", Type: "dir"}}, RuntimeDetection{}},
		{"unknown", []RepoTreeEntry{{Name: "README.md", Type: "file"}}, RuntimeDetection{}},
		{"empty", nil, RuntimeDetection{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectRuntime(tt.entries); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DetectRuntime() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func runtimeProbeService(client *fakeClient) *Service {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{
		WorkspaceID: core.DefaultTenant, InstallationID: 42, AccountLogin: "acme",
	})
	return &Service{
		Base:                &core.Base{Namespace: "default"},
		GitHub:              client,
		Store:               st,
		publicGitHTTPClient: missingPublicGitClient(),
	}
}

// publicGitHub stands in for the two anonymous reads of a public repository:
// github.com's Git advertisement and the raw CDN. Any other host is an error,
// api.github.com above all: every workspace shares its anonymous budget.
type publicGitHub struct {
	defaultBranch string          // "" when github.com shows no such repository
	files         map[string]bool // "<branch>:<path>"
	// answer replaces the CDN's for one manifest's name.
	answer func(*http.Request) (*http.Response, error)
	broken string

	mu   sync.Mutex
	refs []string // the advertisements read
	raw  []string // the CDN paths asked for
	bad  []string // every other request
}

func (g *publicGitHub) client() *http.Client {
	return &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if req.Header.Get("Authorization") != "" {
			g.bad = append(g.bad, "a credential to "+req.URL.Host)
		}
		switch {
		case req.URL.Host == "github.com" && req.Method == http.MethodGet:
			g.refs = append(g.refs, req.URL.Path)
			if g.defaultBranch == "" {
				return gitResponse(http.StatusUnauthorized, "Repository not found."), nil
			}
			return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/"+g.defaultBranch+"\n")), nil
		case req.URL.Host == "raw.githubusercontent.com" && req.Method == http.MethodHead:
			g.raw = append(g.raw, req.URL.Path)
			if g.answer != nil && strings.HasSuffix(req.URL.Path, "/"+g.broken) {
				g.mu.Unlock()
				defer g.mu.Lock()
				return g.answer(req)
			}
			at := strings.TrimPrefix(req.URL.Path, "/render-examples/hello-world/refs/heads/")
			for file := range g.files {
				if at == strings.Replace(file, ":", "/", 1) {
					return plainResponse(http.StatusOK, "text/plain", ""), nil
				}
			}
			return plainResponse(http.StatusNotFound, "text/plain", ""), nil
		}
		g.bad = append(g.bad, req.Method+" "+req.URL.String())
		return nil, errors.New("unexpected request")
	})}
}

func (g *publicGitHub) reads() (refs, raw int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.refs), len(g.raw)
}

const (
	publicRepo = "https://github.com/render-examples/hello-world"
	// How many files name a runtime, each asked for once.
	manifestCount = 8
)

// w3-routine/m835: a repository no connection covers answered unknown, so the
// create form of a customer who pasted a Python repository's URL stayed on
// Node.
func TestDetectRepoRuntimeReadsAPublicRepository(t *testing.T) {
	files := map[string]bool{
		"main:requirements.txt": true, "main:package.json/index.js": true,
		"feature/js:package.json":        true,
		"main:apps/web app/Dockerfile":   true,
		"main:apps/web app/package.json": true,
		"main:mixed/go.mod":              true,
		"main:mixed/package.json":        true,
	}
	for _, tc := range []struct {
		name, repo, branch, rootDir string
		want                        RuntimeDetection
		refs                        int
	}{
		{name: "Python on the default branch", want: RuntimeDetection{"python", "requirements.txt"}, refs: 1},
		{name: "Python on a named one", branch: "main", want: RuntimeDetection{"python", "requirements.txt"}},
		{name: "Node on a branch with a slash", branch: "feature/js", want: RuntimeDetection{"node", "package.json"}},
		{name: "Docker in a Root Directory", rootDir: "./apps/web app/", want: RuntimeDetection{"docker", "Dockerfile"}, refs: 1},
		{name: "another spelling of the URL", repo: "git@github.com:Render-Examples/Hello-World.git", want: RuntimeDetection{"python", "requirements.txt"}, refs: 1},
		{name: "two native runtimes", rootDir: "mixed", refs: 1},
		{name: "a folder without a manifest", branch: "main", rootDir: "docs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			github := &publicGitHub{defaultBranch: "main", files: files}
			client := &fakeClient{treeErr: errors.New("the REST API must not be asked")}
			svc := runtimeProbeService(client)
			svc.publicGitHTTPClient = github.client()
			repo := tc.repo
			if repo == "" {
				repo = publicRepo
			}
			// The second question, in the cache's time, reads nothing.
			for range 2 {
				got, err := svc.DetectRepoRuntime(context.Background(), "", repo, tc.branch, tc.rootDir)
				if err != nil || got != tc.want {
					t.Fatalf("detection = %+v, %v; want %+v", got, err, tc.want)
				}
			}
			if refs, raw := github.reads(); refs != tc.refs || raw != manifestCount {
				t.Errorf("read %d advertisements and %d files, want %d and %d", refs, raw, tc.refs, manifestCount)
			}
			if len(github.bad) != 0 || client.gotTree != nil || client.repoTokens != nil {
				t.Errorf("unexpected requests %v, API reads %v %v", github.bad, client.gotTree, client.repoTokens)
			}
		})
	}
}

// Without the GitHub App no repository is connected, and a public one is read
// the same way.
func TestDetectRepoRuntimeNeedsNoGitHubApp(t *testing.T) {
	github := &publicGitHub{defaultBranch: "main", files: map[string]bool{"main:Gemfile": true}}
	svc := &Service{Base: &core.Base{Namespace: "default"}, publicGitHTTPClient: github.client()}
	got, err := svc.DetectRepoRuntime(context.Background(), "", publicRepo, "", "")
	if err != nil || got.Runtime != "ruby" {
		t.Fatalf("detection = %+v, %v; want ruby", got, err)
	}
}

// What cannot be read is unknown, never an error and never half an answer, and
// is asked again after the short time. A private repository and a missing one
// are the same to github.com, and to the caller.
func TestDetectRepoRuntimeOfAnUnreadablePublicRepositoryIsUnknown(t *testing.T) {
	python := map[string]bool{"main:requirements.txt": true}
	for _, tc := range []struct {
		name, repo, branch string
		github             *publicGitHub
		refs, raw          int
		took               time.Duration
	}{
		{name: "private or missing", github: &publicGitHub{}, refs: 1},
		{name: "private or missing, with a branch", branch: "main", github: &publicGitHub{}, raw: manifestCount},
		{
			name: "one file rate limited", branch: "main", raw: manifestCount,
			github: &publicGitHub{files: python, broken: "Dockerfile", answer: func(*http.Request) (*http.Response, error) {
				return plainResponse(http.StatusTooManyRequests, "text/plain", ""), nil
			}},
		},
		{
			name: "one file that never comes", branch: "main", raw: manifestCount, took: repoTreeProbeTimeout,
			github: &publicGitHub{files: python, broken: "Dockerfile", answer: func(req *http.Request) (*http.Response, error) {
				<-req.Context().Done()
				return nil, req.Context().Err()
			}},
		},
		{name: "another Git host", repo: "https://gitlab.com/render-examples/hello-world", github: &publicGitHub{}},
		{name: "a branch no repository can have", branch: "../../other/main", github: &publicGitHub{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := runtimeProbeService(&fakeClient{treeErr: errors.New("the REST API must not be asked")})
				svc.publicGitHTTPClient = tc.github.client()
				repo := tc.repo
				if repo == "" {
					repo = publicRepo
				}
				ask := func() {
					t.Helper()
					began := time.Now()
					got, err := svc.DetectRepoRuntime(context.Background(), "", repo, tc.branch, "")
					if err != nil || got != (RuntimeDetection{}) {
						t.Fatalf("detection = %+v, %v; want unknown", got, err)
					}
					if took := time.Since(began); took != tc.took {
						t.Errorf("answered after %s, want %s", took, tc.took)
					}
				}
				ask()
				if refs, raw := tc.github.reads(); refs != tc.refs || raw > tc.raw || (raw == 0) != (tc.raw == 0) {
					t.Errorf("read %d advertisements and %d files, want %d and at most %d", refs, raw, tc.refs, tc.raw)
				}
				before, _ := tc.github.reads()
				time.Sleep(runtimeDetectionUnknownTTL + time.Second)
				ask()
				if after, _ := tc.github.reads(); after != 2*before {
					t.Errorf("read %d advertisements in all, want %d: unknown is kept for the short time only", after, 2*before)
				}
				if len(tc.github.bad) != 0 {
					t.Errorf("unexpected requests: %v", tc.github.bad)
				}
			})
		})
	}
}

// A connection that covers the account reads first. The public read follows
// only GitHub's answer that the connection cannot read what it was asked for.
func TestDetectRepoRuntimeAsksTheConnectionFirst(t *testing.T) {
	const repo = "https://github.com/acme/mono"
	for _, tc := range []struct {
		name   string
		client *fakeClient
		want   string
		public bool
	}{
		{"the connection reads it", &fakeClient{token: "ghs", tree: []RepoTreeEntry{{Name: "go.mod", Type: "file"}}}, "go", false},
		{"nothing there names a runtime", &fakeClient{token: "ghs", tree: []RepoTreeEntry{{Name: "README.md", Type: "file"}}}, "", false},
		{"the grant leaves it out", &fakeClient{token: "ghs", treeErr: &APIError{Status: http.StatusNotFound}}, "python", true},
		{"the grant refuses it", &fakeClient{token: "ghs", treeErr: &APIError{Status: http.StatusForbidden}}, "python", true},
		{"the installation is gone", &fakeClient{tokenErr: &APIError{Status: http.StatusNotFound}}, "python", true},
		{"rate limited", &fakeClient{token: "ghs", treeErr: &APIError{Status: http.StatusForbidden, RateLimited: true}}, "", false},
		{"an outage", &fakeClient{token: "ghs", treeErr: &APIError{Status: http.StatusBadGateway}}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := runtimeProbeService(tc.client)
			asked := 0
			svc.publicGitHTTPClient = &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				asked++
				if tc.client.gotMintInst != 42 {
					t.Error("the public read came before the connection's")
				}
				if req.URL.Host == "github.com" {
					return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/main\n")), nil
				}
				status := http.StatusNotFound
				if req.URL.Path == "/acme/mono/refs/heads/main/pyproject.toml" {
					status = http.StatusOK
				}
				return plainResponse(status, "text/plain", ""), nil
			})}
			got, err := svc.DetectRepoRuntime(context.Background(), "", repo, "", "")
			if err != nil || got.Runtime != tc.want {
				t.Fatalf("detection = %+v, %v; want %q", got, err, tc.want)
			}
			if tc.client.tokenErr == nil && !reflect.DeepEqual(tc.client.gotTree, []string{"ghs", "acme", "mono", "", ""}) {
				t.Errorf("the connection was asked for %v, want the default branch's root", tc.client.gotTree)
			}
			if (asked > 0) != tc.public {
				t.Errorf("%d public reads, want any: %v", asked, tc.public)
			}
		})
	}
}

func TestProbeRepoTreeNestedRootFiltersDirectories(t *testing.T) {
	client := &fakeClient{
		token: "ghs-tree",
		tree: []RepoTreeEntry{
			{Name: "go.mod", Type: "file"},
			{Name: "package.json", Type: "dir"},
		},
	}
	svc := runtimeProbeService(client)
	probe, err := svc.ProbeRepoTree(context.Background(), "", "https://github.com/acme/mono", "main", "services/api")
	if err != nil {
		t.Fatal(err)
	}
	if probe.Unknown || !reflect.DeepEqual(probe.Entries, []RepoTreeEntry{{Name: "go.mod", Type: "file"}}) {
		t.Fatalf("probe = %+v", probe)
	}
	wantCall := []string{"ghs-tree", "acme", "mono", "services/api", "main"}
	if !reflect.DeepEqual(client.gotTree, wantCall) {
		t.Fatalf("ListRepoTree call = %v, want %v", client.gotTree, wantCall)
	}
}

func TestProbeRepoTreeExpectedFailuresAreTypedUnknown(t *testing.T) {
	tests := []struct {
		name   string
		client *fakeClient
	}{
		{"empty directory", &fakeClient{token: "ghs"}},
		{"missing directory", &fakeClient{token: "ghs", treeErr: &APIError{Status: 404}}},
		{"rate limited", &fakeClient{token: "ghs", treeErr: &APIError{Status: 429}}},
		{"forbidden grant", &fakeClient{token: "ghs", treeErr: &APIError{Status: 403}}},
		{"network failure", &fakeClient{token: "ghs", treeErr: errors.New("network down")}},
		{"token failure", &fakeClient{tokenErr: errors.New("token unavailable")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe, err := runtimeProbeService(tt.client).ProbeRepoTree(context.Background(), "", "https://github.com/acme/mono", "main", "")
			if err != nil || !probe.Unknown || len(probe.Entries) != 0 {
				t.Fatalf("probe = %+v, err=%v; want typed unknown", probe, err)
			}
		})
	}
}

func TestDetectRepoRuntimeAndInputGuards(t *testing.T) {
	client := &fakeClient{token: "ghs", tree: []RepoTreeEntry{{Name: "Cargo.toml", Type: "file"}}}
	svc := runtimeProbeService(client)
	detection, err := svc.DetectRepoRuntime(context.Background(), "", "https://github.com/acme/mono", "main", "crates/api")
	if err != nil || detection.Runtime != "rust" || detection.MatchedManifest != "Cargo.toml" {
		t.Fatalf("detection = %+v, err=%v", detection, err)
	}
	client.treeErr = errors.New("must not be called after a positive detection cache hit")
	cached, err := svc.DetectRepoRuntime(context.Background(), "", "https://github.com/acme/mono", "main", "crates/api")
	if err != nil || cached != detection {
		t.Fatalf("cached detection = %+v, err=%v; want %+v", cached, err, detection)
	}

	if _, err := svc.DetectRepoRuntime(context.Background(), "", "https://github.com/acme/mono", "main", "../secret"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid rootDir err = %v, want ErrBadRequest", err)
	}
	unknown, err := svc.DetectRepoRuntime(context.Background(), "", "https://gitlab.com/acme/mono", "main", "")
	if err != nil || unknown.Runtime != "" {
		t.Fatalf("non-GitHub detection = %+v, err=%v", unknown, err)
	}
}

func TestDetectRepoRuntimeDeniesUnauthorizedCaller(t *testing.T) {
	svc := runtimeProbeService(&fakeClient{})
	svc.Base.Authz = allowChecker{}
	_, err := svc.DetectRepoRuntime(withIdentity(context.Background()), "", "https://github.com/acme/mono", "main", "")
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
}
