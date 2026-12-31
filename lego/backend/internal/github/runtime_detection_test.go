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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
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
		{name: "another Git host", repo: "https://git.example.com/render-examples/hello-world", github: &publicGitHub{}},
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

// publicForge stands in for what an anonymous client reads of one public
// repository on gitlab.com, its GraphQL API, and on bitbucket.org, its raw
// files. Any other request is an error, one to github.com above all.
type publicForge struct {
	repo          string // its path, as each host spells it
	defaultBranch string
	files         map[string]string // "<branch>:<path>" to its Git mode
	// answer replaces the host's own: to each question on GitLab, and on
	// Bitbucket to the one about broken.
	answer func(*http.Request) (*http.Response, error)
	broken string

	mu    sync.Mutex
	reads map[string]int // per host
	bad   []string       // every other request
}

func (f *publicForge) client() *http.Client {
	f.reads = map[string]int{}
	return &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if req.Header.Get("Authorization") != "" {
			f.bad = append(f.bad, "a credential to "+req.URL.Host)
		}
		switch {
		case req.Method == http.MethodPost && req.URL.String() == "https://gitlab.com/api/graphql":
			f.reads[req.URL.Host]++
			if f.answer != nil {
				f.mu.Unlock()
				defer f.mu.Lock()
				return f.answer(req)
			}
			return f.gitlab(req)
		case req.Method == http.MethodHead && req.URL.Host == "bitbucket.org" && strings.Contains(req.URL.Path, "/raw/"):
			f.reads[req.URL.Host]++
			if f.answer != nil && strings.HasSuffix(req.URL.Path, "/"+f.broken) {
				f.mu.Unlock()
				defer f.mu.Lock()
				return f.answer(req)
			}
			return f.bitbucket(req.URL.Path), nil
		}
		f.bad = append(f.bad, req.Method+" "+req.URL.String())
		return nil, errors.New("unexpected request")
	})}
}

func (f *publicForge) gitlab(req *http.Request) (*http.Response, error) {
	var question struct {
		Query     string
		Variables struct {
			Project string
			Branch  *string
			Files   []string
		}
	}
	if err := json.NewDecoder(req.Body).Decode(&question); err != nil {
		return nil, err
	}
	if req.Header.Get("Content-Type") != "application/json" || !strings.Contains(question.Query, "refType: HEADS") {
		f.bad = append(f.bad, "a question GitLab reads otherwise: "+question.Query)
	}
	asked := question.Variables
	if !strings.EqualFold(asked.Project, f.repo) {
		return plainResponse(http.StatusOK, "application/json", `{"data":{"project":null}}`), nil
	}
	branch := f.defaultBranch
	if asked.Branch != nil {
		branch = *asked.Branch
	}
	nodes := []string{}
	for _, file := range asked.Files {
		if mode := f.files[branch+":"+file]; mode != "" {
			nodes = append(nodes, fmt.Sprintf(`{"path":%q,"mode":%q}`, file, mode))
		}
	}
	return plainResponse(http.StatusOK, "application/json",
		`{"data":{"project":{"repository":{"blobs":{"nodes":[`+strings.Join(nodes, ",")+`]}}}}}`), nil
}

func (f *publicForge) bitbucket(asked string) *http.Response {
	at, ok := strings.CutPrefix(asked, "/"+f.repo+"/raw/")
	if !ok {
		return plainResponse(http.StatusNotFound, "text/html", "")
	}
	if file, isDefault := strings.CutPrefix(at, "HEAD/"); isDefault {
		at = "refs/heads/" + f.defaultBranch + "/" + file
	}
	for file, mode := range f.files {
		if mode != "40000" && at == "refs/heads/"+strings.Replace(file, ":", "/", 1) {
			return plainResponse(http.StatusOK, "text/plain", "")
		}
	}
	return plainResponse(http.StatusNotFound, "text/html", "")
}

// How many requests one detection costs each host (publicRepoManifests).
var forgeReads = map[string]int{"gitlab.com": 1, "bitbucket.org": manifestCount}

// w3-routine/358: a public repository on another Git host than GitHub answered
// unknown, so the create forms stayed on Node. Render's read all three.
func TestDetectRepoRuntimeReadsGitLabAndBitbucket(t *testing.T) {
	const file, folder = "100644", "40000"
	files := map[string]string{
		"main:go.mod":                    file,
		"main:package.json":              folder,
		"feature/py:pyproject.toml":      file,
		"main:apps/web app/Dockerfile":   "120000", // a link to one
		"main:apps/web app/package.json": file,
		"main:mixed/go.mod":              file,
		"main:mixed/package.json":        file,
	}
	for host, reads := range forgeReads {
		for _, tc := range []struct {
			name, spelled, branch, rootDir string
			want                           RuntimeDetection
		}{
			{name: "the default branch", want: RuntimeDetection{"go", "go.mod"}},
			{name: "a named one", branch: "main", want: RuntimeDetection{"go", "go.mod"}},
			{name: "a branch with a slash", branch: "feature/py", want: RuntimeDetection{"python", "pyproject.toml"}},
			{name: "a Root Directory", rootDir: "./apps/web app/", want: RuntimeDetection{"docker", "Dockerfile"}},
			{name: "another spelling of the URL", spelled: "/Acme/Mono.git/", want: RuntimeDetection{"go", "go.mod"}},
			{name: "two native runtimes", rootDir: "mixed"},
			{name: "a folder without a manifest", rootDir: "docs"},
			{name: "a branch it does not have", branch: "gone"},
		} {
			t.Run(host+"/"+tc.name, func(t *testing.T) {
				forge := &publicForge{repo: "acme/mono", defaultBranch: "main", files: files}
				// The workspace's GitHub connection is for an account of the same name.
				client := &fakeClient{treeErr: errors.New("GitHub must not be asked")}
				svc := runtimeProbeService(client)
				svc.publicGitHTTPClient = forge.client()
				spelled := tc.spelled
				if spelled == "" {
					spelled = "/acme/mono"
				}
				// The second question, in the cache's time, reads nothing.
				for range 2 {
					got, err := svc.DetectRepoRuntime(context.Background(), "", "https://"+host+spelled, tc.branch, tc.rootDir)
					if err != nil || got != tc.want {
						t.Fatalf("detection = %+v, %v; want %+v", got, err, tc.want)
					}
				}
				if want := map[string]int{host: reads}; !reflect.DeepEqual(forge.reads, want) {
					t.Errorf("read %v, want %v", forge.reads, want)
				}
				if len(forge.bad) != 0 || client.gotTree != nil || client.repoTokens != nil || client.gotMintInst != 0 {
					t.Errorf("unexpected requests %v, GitHub reads %v %v", forge.bad, client.gotTree, client.repoTokens)
				}
			})
		}
	}
}

// A GitLab project can sit several groups deep.
func TestDetectRepoRuntimeReadsANestedGitLabProject(t *testing.T) {
	forge := &publicForge{repo: "acme/platform/team/api", defaultBranch: "trunk", files: map[string]string{"trunk:Cargo.toml": "100644"}}
	svc := runtimeProbeService(&fakeClient{})
	svc.publicGitHTTPClient = forge.client()
	got, err := svc.DetectRepoRuntime(context.Background(), "", "https://gitlab.com/acme/platform/team/api", "", "")
	if err != nil || got.Runtime != "rust" {
		t.Fatalf("detection = %+v, %v; want rust", got, err)
	}
}

// One name is three repositories on three hosts, each with its own answer.
func TestDetectRepoRuntimeKeepsTheHostsApart(t *testing.T) {
	github := &publicGitHub{defaultBranch: "main", files: map[string]bool{"main:Gemfile": true}}
	svc := &Service{Base: &core.Base{Namespace: "default"}}
	for host, tc := range map[string]struct {
		client *http.Client
		want   string
	}{
		"github.com":    {github.client(), "ruby"},
		"gitlab.com":    {(&publicForge{repo: "render-examples/hello-world", files: map[string]string{":go.mod": "100644"}}).client(), "go"},
		"bitbucket.org": {(&publicForge{repo: "render-examples/hello-world", files: map[string]string{":mix.exs": "100644"}}).client(), "elixir"},
	} {
		svc.publicGitHTTPClient = tc.client
		got, err := svc.DetectRepoRuntime(context.Background(), "", "https://"+host+"/render-examples/hello-world", "", "")
		if err != nil || got.Runtime != tc.want {
			t.Errorf("%s: detection = %+v, %v; want %s", host, got, err, tc.want)
		}
	}
}

// What GitLab or Bitbucket does not say is unknown, within the one time limit,
// and is never read as half an answer. A private repository and a missing one
// are alike.
func TestDetectRepoRuntimeOfAnUnreadableForgeRepositoryIsUnknown(t *testing.T) {
	signIn := func(*http.Request) (*http.Response, error) {
		resp := plainResponse(http.StatusFound, "text/html", "")
		resp.Header.Set("Location", "https://gitlab.com/users/sign_in") // which answers 200
		return resp, nil
	}
	status := func(code int, body string) func(*http.Request) (*http.Response, error) {
		return func(*http.Request) (*http.Response, error) { return plainResponse(code, "application/json", body), nil }
	}
	const goMod = `{"path":"go.mod","mode":"100644"}`
	for _, tc := range []struct {
		name   string
		hosts  []string // both when empty
		repo   string
		answer func(*http.Request) (*http.Response, error)
		took   time.Duration
	}{
		{name: "private or missing", repo: "acme/other"},
		{name: "sent to sign in", answer: signIn},
		{name: "rate limited", answer: status(http.StatusTooManyRequests, "")},
		{name: "an outage", answer: status(http.StatusBadGateway, "")},
		{name: "never answered", took: repoTreeProbeTimeout, answer: func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}},
		{
			name: "an answer with errors", hosts: []string{"gitlab.com"},
			answer: status(http.StatusOK, `{"errors":[{"message":"Timeout"}],"data":{"project":{"repository":{"blobs":{"nodes":[`+goMod+`]}}}}}`),
		},
		{name: "no answer in it", hosts: []string{"gitlab.com"}, answer: status(http.StatusOK, `{"data":null}`)},
		{name: "a page", hosts: []string{"gitlab.com"}, answer: status(http.StatusOK, `<html>`)},
		{
			name: "one without an end", hosts: []string{"gitlab.com"},
			answer: status(http.StatusOK, `{"data":{"project":{"repository":{"blobs":{"nodes":[`+goMod+strings.Repeat(","+goMod, 1<<16)+`]}}}}}`),
		},
	} {
		hosts := tc.hosts
		if hosts == nil {
			hosts = []string{"gitlab.com", "bitbucket.org"}
		}
		for _, host := range hosts {
			t.Run(host+"/"+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					forge := &publicForge{
						repo: "acme/mono", defaultBranch: "main", files: map[string]string{"main:go.mod": "100644"},
						answer: tc.answer, broken: "Dockerfile",
					}
					svc := runtimeProbeService(&fakeClient{treeErr: errors.New("GitHub must not be asked")})
					svc.publicGitHTTPClient = forge.client()
					repo := tc.repo
					if repo == "" {
						repo = "acme/mono"
					}
					began := time.Now()
					got, err := svc.DetectRepoRuntime(context.Background(), "", "https://"+host+"/"+repo, "", "")
					if err != nil || got != (RuntimeDetection{}) {
						t.Fatalf("detection = %+v, %v; want unknown", got, err)
					}
					if took := time.Since(began); took != tc.took {
						t.Errorf("answered after %s, want %s", took, tc.took)
					}
					if reads := forge.reads[host]; reads == 0 || reads > forgeReads[host] || len(forge.bad) != 0 {
						t.Errorf("read %d times, want at most %d; other requests: %v", reads, forgeReads[host], forge.bad)
					}
				})
			})
		}
	}
}

// Only the two hosts by name are read, at their own address: a self-hosted Git
// server, or a URL that only looks like one of them, is sent nothing.
func TestDetectRepoRuntimeSendsAnotherHostNothing(t *testing.T) {
	for _, repo := range []string{
		"https://gitlab.example.com/acme/mono",
		"https://gitlab.com.example.com/acme/mono",
		"https://www.gitlab.com/acme/mono",
		"https://gitlab.com:8443/acme/mono",
		"https://gitlab.com@git.example.com/acme/mono",
		"https://user:pass@gitlab.com/acme/mono",
		"http://gitlab.com/acme/mono",
		"git@gitlab.com:acme/mono.git",
		"https://gitlab.com/acme",
		"https://gitlab.com/acme/mono/-/tree/main",
		"https://gitlab.com/acme/../mono",
		"https://gitlab.com/acme/mono?ref=main",
		"https://bitbucket.example.com/acme/mono",
		"https://api.bitbucket.org/acme/mono",
		"https://bitbucket.org/acme/mono/src/main",
		"https://127.0.0.1/acme/mono",
	} {
		forge := &publicForge{repo: "acme/mono", files: map[string]string{":go.mod": "100644"}}
		svc := runtimeProbeService(&fakeClient{})
		svc.publicGitHTTPClient = forge.client()
		got, err := svc.DetectRepoRuntime(context.Background(), "", repo, "", "")
		if err != nil || got != (RuntimeDetection{}) || len(forge.reads)+len(forge.bad) != 0 {
			t.Errorf("%s: detection = %+v, %v after requests %v %v; want unknown and none", repo, got, err, forge.reads, forge.bad)
		}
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
			var asked atomic.Int32 // the CDN is read all at once
			svc.publicGitHTTPClient = &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				asked.Add(1)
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
			if (asked.Load() > 0) != tc.public {
				t.Errorf("%d public reads, want any: %v", asked.Load(), tc.public)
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
}

func TestDetectRepoRuntimeDeniesUnauthorizedCaller(t *testing.T) {
	for _, host := range []string{"github.com", "gitlab.com", "bitbucket.org"} {
		svc := runtimeProbeService(&fakeClient{})
		svc.Base.Authz = allowChecker{}
		svc.publicGitHTTPClient = &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			t.Errorf("%s was asked before the caller was authorized", req.URL.Host)
			return nil, errors.New("unexpected request")
		})}
		_, err := svc.DetectRepoRuntime(withIdentity(context.Background()), "", "https://"+host+"/acme/mono", "main", "")
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s: err = %v, want ErrForbidden", host, err)
		}
	}
}
