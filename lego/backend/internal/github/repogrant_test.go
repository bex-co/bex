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
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestRepoGrantedNeverDivergesFromCloneToken is w6/m99's anti-drift guard. The
// product now REPORTS push-deliverability from RepoGranted while a deploy still
// ACTS on cloneToken; if those two ever answered differently, the dashboard
// would be lying again — the exact failure this milestone exists to close. Both
// delegate to repoGrant, and this pins that they agree over every branch that
// decides the verdict, URL normalization included.
func TestRepoGrantedNeverDivergesFromCloneToken(t *testing.T) {
	st := newFakeStore()
	st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	granted := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}
	ungranted := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoOK: false}, Store: st}
	off := &Service{Base: &core.Base{Namespace: "default"}}
	noConn := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoOK: true}, Store: newFakeStore()}
	failCheck := &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "x", repoErr: &APIError{Status: 500}}, Store: st}

	for _, c := range []struct {
		name    string
		svc     *Service
		repo    string
		want    bool
		wantErr bool
	}{
		// URL normalization: every spelling of the SAME granted repo must land
		// on the same verdict, so a service stored with a `.git` suffix or the
		// scp form isn't told its pushes need a manual webhook.
		{name: "granted-https", svc: granted, repo: "https://github.com/octo/app", want: true},
		{name: "granted-dot-git", svc: granted, repo: "https://github.com/octo/app.git", want: true},
		{name: "granted-trailing-slash", svc: granted, repo: "https://github.com/octo/app/", want: true},
		{name: "granted-scp-form", svc: granted, repo: "git@github.com:octo/app.git", want: true},
		{name: "granted-mixed-case-owner", svc: granted, repo: "https://github.com/Octo/App", want: true},
		// The live-found case: a github.com repo under a connected account that
		// the installation does not grant.
		{name: "ungranted-repo", svc: ungranted, repo: "https://github.com/octo/app", want: false},
		// Owner outside every connection, another git host, GitHub off.
		{name: "unconnected-owner", svc: granted, repo: "https://github.com/stranger/repo", want: false},
		{name: "other-git-host", svc: granted, repo: "https://gitlab.com/octo/app", want: false},
		{name: "github-off", svc: off, repo: "https://github.com/octo/app", want: false},
		{name: "no-connection-at-all", svc: noConn, repo: "https://github.com/octo/app", want: false},
		// A GitHub failure must surface as an error on BOTH, so the read path
		// can report "unknown" instead of a false negative.
		{name: "grant-check-failure", svc: failCheck, repo: "https://github.com/octo/app", wantErr: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			_, tokenOK, tokenErr := c.svc.cloneToken(ctx, "default", c.repo)
			grant, grantErr := c.svc.DeployTokenSource().CloneToken(ctx, "default", c.repo)
			readOK, readErr := c.svc.DeployTokenSource().RepoGranted(ctx, "default", c.repo)
			if (tokenErr != nil) != (readErr != nil) || (grantErr != nil) != (readErr != nil) {
				t.Fatalf("cloneToken err=%v, CloneToken err=%v, RepoGranted err=%v — paths disagree", tokenErr, grantErr, readErr)
			}
			if c.wantErr {
				if readErr == nil {
					t.Fatalf("RepoGranted(%q) = %v, want an error", c.repo, readOK)
				}
				return
			}
			if readErr != nil {
				t.Fatalf("RepoGranted(%q): %v", c.repo, readErr)
			}
			if readOK != tokenOK || grant.Granted != readOK {
				t.Errorf("RepoGranted(%q) = %v, cloneToken ok = %v, CloneToken.Granted = %v", c.repo, readOK, tokenOK, grant.Granted)
			}
			if readOK != c.want {
				t.Errorf("RepoGranted(%q) = %v, want %v", c.repo, readOK, c.want)
			}
		})
	}
}

// TestRepoGrantedUnionsEveryInstallation covers the milestone README's
// "Unverified this run" item: a workspace may hold several GitHub App
// installations (ADR078 §4), and deliverability must be answered against the
// union of their grants — resolving each repo through ITS OWN owner's
// connection, never only the first/active one.
func TestRepoGrantedUnionsEveryInstallation(t *testing.T) {
	fc := &fakeClient{repoOK: true, tokenByInst: map[int64]string{7: "tok-octo", 9: "tok-personal"}}
	svc := multiConnSvc(t, fc)
	src := svc.DeployTokenSource()
	ctx := context.Background()

	for _, repo := range []string{"https://github.com/octo/app", "https://github.com/personal/site"} {
		granted, err := src.RepoGranted(ctx, core.DefaultTenant, repo)
		if err != nil || !granted {
			t.Errorf("RepoGranted(%q) = %v,%v; want true,nil — each installation's grant counts", repo, granted, err)
		}
	}
	// An owner none of the installations covers stays false, so the union is a
	// union and not an "any connection exists" shortcut — the workspace-level
	// check that produced this milestone's bug in the first place.
	if granted, err := src.RepoGranted(ctx, core.DefaultTenant, "https://github.com/stranger/repo"); err != nil || granted {
		t.Errorf("RepoGranted(stranger) = %v,%v; want false,nil", granted, err)
	}
}

func offlinePublicGitClient() *http.Client {
	return &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("test: smart-HTTP unavailable")
	})}
}

func TestValidateRepoSourceAccess(t *testing.T) {
	for _, tc := range []struct {
		name           string
		repo           string
		workspace      string
		client         fakeClient
		publicGit      *http.Client
		wantBadRequest bool
		wantError      bool
		wantTokens     []string
	}{
		{name: "connected private", repo: "https://github.com/octo/app", workspace: "default", client: fakeClient{token: "installation", repoOK: true}, publicGit: offlinePublicGitClient(), wantTokens: []string{"installation"}},
		{name: "unconnected public via smart-HTTP skips REST API", repo: "https://github.com/stranger/app", workspace: "default", publicGit: &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/main\n")), nil
		})}},
		{name: "unconnected missing or private via smart-HTTP skips REST API", repo: "https://github.com/stranger/app", workspace: "default", publicGit: &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return gitResponse(http.StatusUnauthorized, "Repository not found."), nil
		})}, wantBadRequest: true},
		{name: "connected but ungranted public uses smart-HTTP after grant miss", repo: "https://github.com/octo/app", workspace: "default", client: fakeClient{token: "installation"}, publicGit: &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/main\n")), nil
		})}, wantTokens: []string{"installation"}},
		{name: "unconnected public fallback when smart-HTTP unavailable", repo: "https://github.com/stranger/app", workspace: "default", client: fakeClient{publicRepoOK: true}, publicGit: offlinePublicGitClient(), wantTokens: []string{""}},
		{name: "unconnected private or missing fallback", repo: "https://github.com/stranger/app", workspace: "default", publicGit: offlinePublicGitClient(), wantBadRequest: true, wantTokens: []string{""}},
		{name: "other workspace connection cannot grant access", repo: "https://github.com/octo/app", workspace: "other", publicGit: offlinePublicGitClient(), wantBadRequest: true, wantTokens: []string{""}},
		{name: "connected but ungranted public fallback", repo: "https://github.com/octo/app", workspace: "default", client: fakeClient{token: "installation", publicRepoOK: true}, publicGit: offlinePublicGitClient(), wantTokens: []string{"installation", ""}},
		{name: "connected but ungranted private fallback", repo: "https://github.com/octo/app", workspace: "default", client: fakeClient{token: "installation"}, publicGit: offlinePublicGitClient(), wantBadRequest: true, wantTokens: []string{"installation", ""}},
		{name: "grant failure is not anonymous fallback", repo: "https://github.com/octo/app", workspace: "default", client: fakeClient{token: "installation", repoErr: &APIError{Status: 503}}, publicGit: offlinePublicGitClient(), wantError: true, wantTokens: []string{"installation"}},
		{name: "public lookup failure after smart-HTTP rate limit", repo: "https://github.com/stranger/app", workspace: "default", client: fakeClient{repoErr: &APIError{Status: 503}}, publicGit: &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return gitResponse(http.StatusForbidden, "You have exceeded a secondary rate limit."), nil
		})}, wantError: true, wantTokens: []string{""}},
		// Read as public Git (w8/343), never through GitHub: missing there.
		{name: "other git provider", repo: "https://gitlab.com/octo/app", workspace: "default", publicGit: missingPublicGitClient(), wantBadRequest: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
			svc := &Service{Base: &core.Base{Namespace: "default"}, Store: st, GitHub: &tc.client, publicGitHTTPClient: tc.publicGit}
			_, _, err := svc.DeployTokenSource().ValidateRepo(context.Background(), tc.workspace, tc.repo)
			if errors.Is(err, core.ErrBadRequest) != tc.wantBadRequest || (err != nil) != (tc.wantBadRequest || tc.wantError) {
				t.Fatalf("validation error = %v", err)
			}
			if !reflect.DeepEqual(tc.client.repoTokens, tc.wantTokens) {
				t.Fatalf("access checks used tokens %q, want %q", tc.client.repoTokens, tc.wantTokens)
			}
		})
	}
}

// TestValidateRepoReportsTheRepositoryDefaultBranch is w8/m76's source
// boundary: the access check's own repository read names the default branch an
// omitted-branch create builds, through whichever path (installation grant,
// public smart-HTTP, or anonymous REST fallback) answered — one read, never a
// second lookup.
func TestValidateRepoReportsTheRepositoryDefaultBranch(t *testing.T) {
	headClient := func(branch string) *http.Client {
		return &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
			if branch == "" {
				return gitResponse(http.StatusOK, gitAdvertisement(strings.Repeat("0", 40)+" capabilities^{}\x00\n")), nil
			}
			return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/"+branch+"\n")), nil
		})}
	}
	for _, tc := range []struct {
		name       string
		repo       string
		client     fakeClient
		publicGit  *http.Client
		want       string
		wantErr    bool
		wantTokens []string
	}{
		{name: "public master via smart-HTTP", repo: "https://github.com/expressjs/serve-static", publicGit: headClient("master"), want: "master"},
		{name: "public trunk via smart-HTTP", repo: "https://github.com/stranger/app", publicGit: headClient("trunk"), want: "trunk"},
		{name: "public empty repo via smart-HTTP", repo: "https://github.com/stranger/app", publicGit: headClient(""), want: ""},
		{name: "public master fallback when smart-HTTP unavailable", repo: "https://github.com/expressjs/serve-static", client: fakeClient{publicRepoOK: true, defaultBranch: "master"}, publicGit: offlinePublicGitClient(), want: "master", wantTokens: []string{""}},
		{name: "granted master via installation", repo: "https://github.com/octo/app", client: fakeClient{token: "installation", repoOK: true, defaultBranch: "master"}, publicGit: offlinePublicGitClient(), want: "master", wantTokens: []string{"installation"}},
		{name: "granted main", repo: "https://github.com/octo/app", client: fakeClient{token: "installation", repoOK: true, defaultBranch: "main"}, publicGit: offlinePublicGitClient(), want: "main", wantTokens: []string{"installation"}},
		{name: "connected but ungranted public falls through to smart-HTTP", repo: "https://github.com/octo/app", client: fakeClient{token: "installation"}, publicGit: headClient("master"), want: "master", wantTokens: []string{"installation"}},
		// Reported as-is: a source edit with its own branch must not be refused
		// over a default it never builds; create judges usability.
		{name: "absent default is reported as absent", repo: "https://github.com/stranger/app", client: fakeClient{publicRepoOK: true, noDefaultBranch: true}, publicGit: offlinePublicGitClient(), wantTokens: []string{""}},
		{name: "unusual default is reported verbatim", repo: "https://github.com/stranger/app", client: fakeClient{publicRepoOK: true, defaultBranch: "-x;y"}, publicGit: offlinePublicGitClient(), want: "-x;y", wantTokens: []string{""}},
		{name: "public lookup failure", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: &APIError{Status: 503}}, publicGit: offlinePublicGitClient(), wantErr: true, wantTokens: []string{""}},
		// Its own host's HEAD, never GitHub's answer for the same path (w8/343).
		{name: "other git provider reports its own HEAD", repo: "https://gitlab.com/octo/app", client: fakeClient{publicRepoOK: true, defaultBranch: "master"}, publicGit: headClient("trunk"), want: "trunk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
			svc := &Service{Base: &core.Base{Namespace: "default"}, Store: st, GitHub: &tc.client, publicGitHTTPClient: tc.publicGit}
			got, _, err := svc.DeployTokenSource().ValidateRepo(context.Background(), "default", tc.repo)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateRepo error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("default branch = %q, want %q", got, tc.want)
			}
			if !reflect.DeepEqual(tc.client.repoTokens, tc.wantTokens) {
				t.Errorf("repository reads used tokens %q, want %q", tc.client.repoTokens, tc.wantTokens)
			}
		})
	}

	t.Run("github unconfigured has no opinion", func(t *testing.T) {
		svc := &Service{Base: &core.Base{Namespace: "default"}}
		got, _, err := svc.DeployTokenSource().ValidateRepo(context.Background(), "default", "https://github.com/octo/app")
		if err != nil || got != "" {
			t.Fatalf("ValidateRepo with GitHub off = %q, %v; want \"\", nil", got, err)
		}
	})
}

// TestValidateRepoClassifiesGitHubRefusals is w4/528 + w6/185: a GitHub refusal
// while checking a repository was an unclassified 500 "internal error". A rate
// limit (including a secondary-limit 403 without rate-limit headers) or an
// outage is a coded 503 (with Retry-After when GitHub gave one), an
// installation GitHub no longer authorizes and a repository nobody here can
// read a coded 400 each, and no upstream text reaches the client.
func TestValidateRepoClassifiesGitHubRefusals(t *testing.T) {
	for _, tc := range []struct {
		name       string
		repo       string
		client     fakeClient
		status     int
		code       string
		retryAfter string
	}{
		{name: "anonymous rate limit", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: &APIError{Status: 403, RateLimited: true, RetryAfter: 120, Body: "API rate limit exceeded for 1.2.3.4"}}, status: 503, code: CodeGitHubRateLimited, retryAfter: "120"},
		{name: "secondary rate limit 429", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: &APIError{Status: 429, RateLimited: true}}, status: 503, code: CodeGitHubRateLimited},
		{name: "secondary rate limit 403 without headers", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: newAPIError(&http.Response{StatusCode: 403, Header: http.Header{}}, []byte(`{"message":"You have exceeded a secondary rate limit."}`))}, status: 503, code: CodeGitHubRateLimited},
		{name: "installation secondary rate limit 403 without headers", repo: "https://github.com/octo/app", client: fakeClient{token: "installation", repoErr: newAPIError(&http.Response{StatusCode: 403, Header: http.Header{}}, []byte(`{"message":"You have exceeded a secondary rate limit."}`))}, status: 503, code: CodeGitHubRateLimited},
		{name: "anonymous 403 without budget headers", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: &APIError{Status: 403}}, status: 503, code: CodeGitHubUnavailable},
		{name: "upstream 502", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: &APIError{Status: 502, Body: "bad gateway"}}, status: 503, code: CodeGitHubUnavailable},
		{name: "transport error", repo: "https://github.com/stranger/app", client: fakeClient{repoErr: errors.New("dial tcp: i/o timeout")}, status: 503, code: CodeGitHubUnavailable},
		{name: "installation no longer authorized", repo: "https://github.com/octo/app", client: fakeClient{token: "installation", repoErr: &APIError{Status: 401}}, status: 400, code: CodeGitHubAccessDenied},
		{name: "missing, or private and not granted here", repo: "https://github.com/stranger/app", status: 400, code: CodeRepositoryNotAccessible},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
			svc := &Service{Base: &core.Base{Namespace: "default"}, Store: st, GitHub: &tc.client, publicGitHTTPClient: offlinePublicGitClient()}
			_, _, err := svc.DeployTokenSource().ValidateRepo(context.Background(), "default", tc.repo)
			rec := httptest.NewRecorder()
			core.WriteErr(rec, err)
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, tc.code) || strings.Contains(body, "github:") ||
				strings.Contains(body, "rate limit exceeded") || strings.Contains(body, "secondary rate limit") || strings.Contains(body, "bad gateway") {
				t.Fatalf("WriteErr = %d %s, want %d %s with no upstream text", rec.Code, body, tc.status, tc.code)
			}
			if got := rec.Header().Get("Retry-After"); got != tc.retryAfter {
				t.Errorf("Retry-After = %q, want %q", got, tc.retryAfter)
			}
		})
	}
}

func TestNewAPIErrorReadsRateLimitHeaders(t *testing.T) {
	resp := func(status int, headers map[string]string) *http.Response {
		r := &http.Response{StatusCode: status, Header: http.Header{}}
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		return r
	}
	reset := strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10)
	for _, tc := range []struct {
		name    string
		resp    *http.Response
		body    string
		limited bool
		wait    bool
	}{
		{"primary limit", resp(403, map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": reset}), "", true, true},
		{"secondary limit header", resp(403, map[string]string{"Retry-After": "60"}), "", true, true},
		{"secondary limit body without headers", resp(403, nil), `{"message":"You have exceeded a secondary rate limit. Please wait a few minutes before you try again."}`, true, false},
		{"primary limit body without headers", resp(403, nil), `{"message":"API rate limit exceeded for 1.2.3.4"}`, true, false},
		{"429", resp(429, nil), "", true, false},
		{"plain forbidden", resp(403, map[string]string{"X-Ratelimit-Remaining": "42"}), `{"message":"Resource not accessible by integration"}`, false, false},
		{"server error", resp(502, nil), "", false, false},
	} {
		e := newAPIError(tc.resp, []byte(tc.body))
		if e.RateLimited != tc.limited || (e.RetryAfter > 0) != tc.wait {
			t.Errorf("%s: %+v, want limited=%v wait=%v", tc.name, e, tc.limited, tc.wait)
		}
	}
}

// TestRepositoryIDComesOnlyFromTheInstallation is w10/m490's source of ids:
// ValidateRepo reports GitHub's repository id when the workspace's
// installation grants the repository, the id its signed pushes carry, and
// none for a repository read anonymously, whose pushes never reach bex
// signed. GrantedRepo answers a renamed repository's stale name with the
// repository GitHub followed it to.
func TestRepositoryIDComesOnlyFromTheInstallation(t *testing.T) {
	renamed := Repo{ID: 42, FullName: "octo/new-name", HTMLURL: "https://github.com/octo/new-name"}
	newService := func(client *fakeClient) *Service {
		st := newFakeStore()
		st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
		return &Service{Base: &core.Base{Namespace: "default"}, Store: st, GitHub: client, publicGitHTTPClient: offlinePublicGitClient()}
	}
	ctx := context.Background()

	granted := newService(&fakeClient{token: "installation", repoOK: true, lookedUp: renamed})
	if _, id, err := granted.DeployTokenSource().ValidateRepo(ctx, "default", "https://github.com/octo/old-name"); err != nil || id != 42 {
		t.Errorf("granted ValidateRepo id = %d, %v; want 42", id, err)
	}
	public := newService(&fakeClient{publicRepoOK: true, lookedUp: Repo{ID: 99}})
	if _, id, err := public.DeployTokenSource().ValidateRepo(ctx, "default", "https://github.com/stranger/app"); err != nil || id != 0 {
		t.Errorf("anonymous ValidateRepo id = %d, %v; want 0", id, err)
	}

	got, ok, err := granted.DeployTokenSource().GrantedRepo(ctx, "default", "https://github.com/octo/old-name")
	if err != nil || !ok || got.ID != 42 || got.FullName != "octo/new-name" {
		t.Errorf("GrantedRepo(stale name) = %+v, %v, %v; want the renamed repository", got, ok, err)
	}
	if _, ok, err := granted.DeployTokenSource().GrantedRepo(ctx, "other", "https://github.com/octo/old-name"); err != nil || ok {
		t.Errorf("GrantedRepo from a workspace with no connection = %v, %v; want not granted", ok, err)
	}
	ungranted := newService(&fakeClient{token: "installation", lookedUp: renamed})
	if _, ok, err := ungranted.DeployTokenSource().GrantedRepo(ctx, "default", "https://github.com/octo/old-name"); err != nil || ok {
		t.Errorf("GrantedRepo outside the grant = %v, %v; want not granted", ok, err)
	}
}

// TestSecondaryRateLimit403MapsToGitHubRateLimited is w6/185's regression test:
// a real HTTP 403 carrying GitHub's secondary-rate-limit body and no rate-limit
// headers flows from *Client.LookupRepo through ValidateRepo into a 503
// GITHUB_RATE_LIMITED response, never a 400 access-denied or bare unavailable.
func TestSecondaryRateLimit403MapsToGitHubRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"You have exceeded a secondary rate limit. Please wait a few minutes before you try again."}`))
	}))
	defer srv.Close()

	client := testFileClient(t, srv)
	svc := &Service{
		Base:                &core.Base{Namespace: "default"},
		Store:               newFakeStore(),
		GitHub:              client,
		publicGitHTTPClient: offlinePublicGitClient(),
	}
	_, _, err := svc.DeployTokenSource().ValidateRepo(context.Background(), "default", "https://github.com/render-examples/webhook-playground")
	rec := httptest.NewRecorder()
	core.WriteErr(rec, err)
	body := rec.Body.String()
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, CodeGitHubRateLimited) || strings.Contains(body, "secondary rate limit") {
		t.Fatalf("WriteErr = %d %s, want 503 %s with no upstream body", rec.Code, body, CodeGitHubRateLimited)
	}
}

// TestDeployTokenSourceCloneToken pins w6/224: Render's lost-access notice
// fires when the workspace holds a GitHub connection whose installations do not
// cover a github.com repository (including another owner's repository on Deploy
// to Render), and not for a granted repository, a workspace with no GitHub
// connection, a non-github.com host, or when GitHub is unconfigured.
func TestDeployTokenSourceCloneToken(t *testing.T) {
	connStore := func() *fakeStore {
		st := newFakeStore()
		st.conns = append(st.conns, store.GitConnection{WorkspaceID: "ws-connected", InstallationID: 7, AccountLogin: "octo"})
		return st
	}

	for _, tc := range []struct {
		name           string
		workspace      string
		repo           string
		setup          func() (*Service, *fakeStore)
		want           CloneGrant
		wantErr        bool
		wantCountCalls int
	}{
		{
			name:      "granted public repository",
			workspace: "ws-connected",
			repo:      "https://github.com/octo/app",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			want: CloneGrant{Token: "ghs_fresh", Granted: true, Public: true},
		},
		{
			name:      "granted private repository",
			workspace: "ws-connected",
			repo:      "https://github.com/octo/app",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				gh := &fakeClient{token: "ghs_fresh", repoOK: true, lookedUp: Repo{Private: true}}
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: gh, Store: st}, st
			},
			want: CloneGrant{Token: "ghs_fresh", Granted: true},
		},
		{
			name:      "ungranted repository under connected owner needs no second store read",
			workspace: "ws-connected",
			repo:      "https://github.com/octo/unselected",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: false}, Store: st}, st
			},
			want: CloneGrant{NoAccess: true},
		},
		{
			name:      "ungranted repository under another owner when workspace has a GitHub connection",
			workspace: "ws-connected",
			repo:      "https://github.com/CaviraOSS/OpenMemory",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			want:           CloneGrant{NoAccess: true},
			wantCountCalls: 1,
		},
		{
			name:      "public github.com repository in workspace with no GitHub connection",
			workspace: "ws-unconnected",
			repo:      "https://github.com/documenso/documenso",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			want:           CloneGrant{},
			wantCountCalls: 1,
		},
		{
			name:      "non-github.com repository in workspace with a GitHub connection",
			workspace: "ws-connected",
			repo:      "https://gitlab.com/octo/app",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			want: CloneGrant{},
		},
		{
			name:      "spoofed non-github.com host in workspace with a GitHub connection",
			workspace: "ws-connected",
			repo:      "https://evil.example/@github.com/octo/app",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			want: CloneGrant{},
		},
		{
			name:      "github integration off",
			workspace: "ws-connected",
			repo:      "https://github.com/CaviraOSS/OpenMemory",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				return &Service{Base: &core.Base{Namespace: "default"}, Store: st}, st
			},
			want: CloneGrant{},
		},
		{
			name:      "connection count failure surfaces",
			workspace: "ws-connected",
			repo:      "https://github.com/CaviraOSS/OpenMemory",
			setup: func() (*Service, *fakeStore) {
				st := connStore()
				st.countErr = errors.New("db unavailable")
				return &Service{Base: &core.Base{Namespace: "default"}, GitHub: &fakeClient{token: "ghs_fresh", repoOK: true}, Store: st}, st
			},
			wantErr:        true,
			wantCountCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, st := tc.setup()
			got, err := svc.DeployTokenSource().CloneToken(context.Background(), tc.workspace, tc.repo)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CloneToken(%q) err = %v, wantErr %v", tc.repo, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Errorf("CloneToken(%q) = %+v, want %+v", tc.repo, got, tc.want)
			}
			if st.countCalls != tc.wantCountCalls {
				t.Errorf("CountGitConnections calls = %d, want %d", st.countCalls, tc.wantCountCalls)
			}
		})
	}
}
