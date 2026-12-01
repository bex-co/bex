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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w32/120: two manual deploys three minutes apart built a commit and then its
// parent, and the parent went live. GitHub's REST commits/{branch} read
// answered a tip from before the push, minutes after it, while the Git
// advertisement a clone reads had it. A deploy that names no commit pins the
// commit `git fetch origin <branch>` would get.
const (
	staleParent = "6ca65046ca65046ca65046ca65046ca65046ca65"
	pushedTip   = "3cf8c293cf8c293cf8c293cf8c293cf8c293cf8c"
)

// laggingGitHub is a GitHub whose REST branch read still answers the parent
// while its advertisement and a read of the pushed SHA have the push.
func laggingGitHub() *fakeClient {
	at := time.Date(2026, 12, 1, 3, 24, 46, 0, time.UTC)
	return &fakeClient{
		token: "ghs_fresh",
		commitByRef: map[string]Commit{
			"main":      {SHA: staleParent, Message: "the commit before the push"},
			staleParent: {SHA: staleParent, Message: "the commit before the push"},
			pushedTip:   {SHA: pushedTip, Message: "the pushed commit", AuthorAt: &at},
		},
		advertised: map[string]string{"main": pushedTip, "refs/heads/main": pushedTip},
	}
}

// commitPaths are the two GitHub paths a deploy's commit resolves through:
// the workspace's installation, and anonymous reads of a public repository.
var commitPaths = []struct {
	name, repo, token string
	connected         bool
}{
	{name: "installation", repo: "https://github.com/octo/app", token: "ghs_fresh", connected: true},
	{name: "anonymous", repo: "https://github.com/render-examples/express-hello-world"},
}

func commitService(cl *fakeClient, connected bool) *Service {
	st := newFakeStore()
	if connected {
		st.conns = append(st.conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})
	}
	return &Service{Base: &core.Base{Namespace: "default"}, GitHub: cl, Store: st}
}

func TestResolveCommitPinsTheAdvertisedTip(t *testing.T) {
	ctx := context.Background()
	for _, path := range commitPaths {
		t.Run(path.name, func(t *testing.T) {
			cl := laggingGitHub()
			c, ok, err := commitService(cl, path.connected).DeployCommitSource().ResolveCommit(ctx, "default", path.repo, "main")
			if err != nil || !ok || c.Hash != pushedTip {
				t.Fatalf("ResolveCommit(main) = %+v,%v,%v, want the advertised tip %s, not the lagging API's parent", c, ok, err, pushedTip)
			}
			if c.Message != "the pushed commit" || c.AuthorAt == nil || !c.AuthorAt.Equal(time.Date(2026, 12, 1, 3, 24, 46, 0, time.UTC)) {
				t.Errorf("metadata = %q at %v, want the pushed commit's own message and time", c.Message, c.AuthorAt)
			}
			if len(cl.gotAdvertised) != 1 || cl.gotAdvertised[0] != [2]string{path.token, "main"} {
				t.Errorf("advertisement reads = %v, want one for main with token %q", cl.gotAdvertised, path.token)
			}
			if cl.getCommitCalls != 1 || cl.gotCommitRef[0] != path.token || cl.gotCommitRef[3] != pushedTip {
				t.Errorf("API reads = %d, last %v, want one read of the pinned SHA, never of the branch", cl.getCommitCalls, cl.gotCommitRef)
			}
		})
	}
}

// A replica that has not seen the push answers "No commit found" for the new
// SHA. The build still pins the advertised commit, without a message, and
// the answer never refuses the deploy.
func TestResolveCommitPinsTheAdvertisedTipWithoutMetadata(t *testing.T) {
	ctx := context.Background()
	for _, path := range commitPaths {
		t.Run(path.name, func(t *testing.T) {
			for name, readErr := range map[string]error{"no such commit": noCommitFound, "outage": &APIError{Status: 503}, "rate limit": &APIError{Status: 403, Body: "API rate limit exceeded"}} {
				cl := laggingGitHub()
				cl.commitErrByRef = map[string]error{pushedTip: readErr}
				c, ok, err := commitService(cl, path.connected).resolveCommit(ctx, "default", path.repo, "main")
				if err != nil || !ok || c.Hash != pushedTip || c.Message != "" || c.AuthorAt != nil {
					t.Errorf("%s: resolve = %+v,%v,%v, want the advertised tip with no metadata", name, c, ok, err)
				}
			}
		})
	}
}

// No answer from the advertisement, or one that does not name the ref (a
// short SHA), leaves resolution to the API exactly as before.
func TestResolveCommitFallsBackToTheAPI(t *testing.T) {
	ctx := context.Background()
	for _, path := range commitPaths {
		t.Run(path.name, func(t *testing.T) {
			cl := laggingGitHub()
			cl.advertised, cl.advertiseErr = nil, errors.New("github: git advertisement answered status 503")
			if c, ok, err := commitService(cl, path.connected).resolveCommit(ctx, "default", path.repo, "main"); err != nil || !ok || c.Hash != staleParent {
				t.Errorf("no advertisement: resolve = %+v,%v,%v, want the API's answer", c, ok, err)
			}

			cl = laggingGitHub()
			cl.commitByRef["6ca6504"] = Commit{SHA: staleParent, Message: "the commit before the push"}
			c, ok, err := commitService(cl, path.connected).resolveCommit(ctx, "default", path.repo, "6ca6504")
			if err != nil || !ok || c.Hash != staleParent || cl.gotCommitRef[3] != "6ca6504" {
				t.Errorf("short SHA: resolve = %+v,%v,%v (API asked %v), want the API to expand it", c, ok, err, cl.gotCommitRef)
			}

			// A short SHA the repository lacks is still refused (w8/280).
			cl = laggingGitHub()
			cl.commitErrByRef = map[string]error{"0123456": noCommitFound}
			if _, ok, err := commitService(cl, path.connected).resolveCommit(ctx, "default", path.repo, "0123456"); ok || !errors.Is(err, store.ErrCommitNotFound) {
				t.Errorf("unknown short SHA: ok=%v err=%v, want store.ErrCommitNotFound", ok, err)
			}
		})
	}
}

// --commit <full sha> names an immutable commit: it is read as asked, with no
// advertisement read.
func TestResolveCommitReadsAFullSHAAsAsked(t *testing.T) {
	ctx := context.Background()
	for _, path := range commitPaths {
		t.Run(path.name, func(t *testing.T) {
			cl := laggingGitHub()
			c, ok, err := commitService(cl, path.connected).resolveCommit(ctx, "default", path.repo, staleParent)
			if err != nil || !ok || c.Hash != staleParent {
				t.Fatalf("resolve(%s) = %+v,%v,%v, want that commit", staleParent, c, ok, err)
			}
			if len(cl.gotAdvertised) != 0 {
				t.Errorf("a full SHA read the advertisement: %v", cl.gotAdvertised)
			}
		})
	}
}

// A connected repository's Blueprint sync pins its branch from the same
// advertisement, not from the lagging REST branch read.
func TestBlueprintCommitOfAConnectedRepositoryPinsTheAdvertisedTip(t *testing.T) {
	ctx := context.Background()
	cl := laggingGitHub()
	cl.commitSHA = staleParent // GET /repos/{o}/{r}/branches/main, lagging
	svc := newBlueprintSourceService(cl)
	svc.Store.(*fakeStore).conns = append(svc.Store.(*fakeStore).conns, store.GitConnection{WorkspaceID: "default", InstallationID: 7, AccountLogin: "octo"})

	sha, err := svc.BlueprintFileFetcher().ResolveBlueprintCommit(ctx, "default", "https://github.com/octo/app", "main")
	if err != nil || sha != pushedTip {
		t.Fatalf("ResolveBlueprintCommit = %q,%v, want the advertised tip", sha, err)
	}
	if cl.resolveCalls != 0 || len(cl.gotAdvertised) != 1 || cl.gotAdvertised[0] != [2]string{"ghs_fresh", "refs/heads/main"} {
		t.Errorf("REST branch reads = %d, advertisement reads = %v, want only the authenticated advertisement", cl.resolveCalls, cl.gotAdvertised)
	}

	cl.advertised, cl.advertiseErr = nil, errors.New("no answer")
	if sha, err := svc.BlueprintFileFetcher().ResolveBlueprintCommit(ctx, "default", "https://github.com/octo/app", "main"); err != nil || sha != staleParent {
		t.Errorf("no advertisement: ResolveBlueprintCommit = %q,%v, want the REST branch answer", sha, err)
	}
}

// AdvertisedCommit makes the request a clone's discovery makes, with the
// installation token as the clone's x-access-token credential.
func TestClientAdvertisedCommit(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	body := gitAdvertisement(
		pushedTip+" HEAD\x00symref=HEAD:refs/heads/main multi_ack\n",
		pushedTip+" refs/heads/main\n",
		staleParent+" refs/heads/release\n",
	)
	var gotAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/octo/app/info/refs" || r.URL.RawQuery != "service=git-upload-pack" || r.Header.Get("Accept") != publicGitAdvertisementType {
			t.Errorf("request %s?%s Accept %q, want a clone's discovery read", r.URL.Path, r.URL.RawQuery, r.Header.Get("Accept"))
		}
		user, pass, ok := r.BasicAuth()
		gotAuth = append(gotAuth, fmt.Sprint(ok, user, pass))
		if ok && pass == "expired" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", publicGitAdvertisementType)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	c.gitBaseURL = srv.URL
	ctx := context.Background()

	for _, tc := range []struct{ token, ref, want, auth string }{
		{"ghs_tok", "main", pushedTip, "truex-access-tokenghs_tok"},
		{"ghs_tok", "refs/heads/release", staleParent, "truex-access-tokenghs_tok"},
		{"", "main", pushedTip, "false"},
		{"", "6ca6504", "", "false"}, // a short SHA names no ref
	} {
		gotAuth = nil
		sha, err := c.AdvertisedCommit(ctx, tc.token, "octo", "app", tc.ref)
		if err != nil || sha != tc.want {
			t.Errorf("AdvertisedCommit(%q, %q) = %q,%v, want %q", tc.token, tc.ref, sha, err, tc.want)
		}
		if len(gotAuth) != 1 || gotAuth[0] != tc.auth {
			t.Errorf("token %q sent credentials %v, want %q", tc.token, gotAuth, tc.auth)
		}
	}
	if sha, err := c.AdvertisedCommit(ctx, "expired", "octo", "app", "main"); err == nil || sha != "" {
		t.Errorf("a refused read = %q,%v, want no answer", sha, err)
	}
}
