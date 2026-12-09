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

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's GitRepo.branchesNamed(names), behind its dashboard's
// gitRepoBranchesNamed and gitRepoRefBranches reads (w2/m863).

const branchHead = "3cf8c293cf8c293cf8c293cf8c293cf8c293cf8c"

// branchAdvertisement is a repository's advertisement naming branches, a tag
// and a pull request ref.
func branchAdvertisement(branches ...string) string {
	records := []string{branchHead + " HEAD\x00symref=HEAD:refs/heads/main multi_ack\n"}
	for _, branch := range branches {
		records = append(records, branchHead+" refs/heads/"+branch+"\n")
	}
	records = append(records, branchHead+" refs/pull/1/head\n", branchHead+" refs/tags/v1\n")
	return gitAdvertisement(records...)
}

// anonymousGit answers every anonymous advertisement read with resp and
// records the URLs read.
func anonymousGit(resp func() (*http.Response, error), read *[]string) *http.Client {
	return &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		*read = append(*read, req.URL.String())
		return resp()
	})}
}

func TestBranchesNamedAnswersTheRepositorysSpellingOnEveryPath(t *testing.T) {
	branches := []string{"main", "feature", "feature/x", "Release"}
	for _, path := range commitPaths {
		t.Run(path.name, func(t *testing.T) {
			cl := &fakeClient{token: "ghs_fresh", advertisedBranches: branches}
			svc := commitService(cl, path.connected)
			var read []string
			svc.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
				return gitResponse(http.StatusOK, branchAdvertisement(branches...)), nil
			}, &read)
			for _, tc := range []struct {
				names []string
				want  []string
			}{
				// A typed name and Render's spellings of it: only the
				// repository's own is a branch.
				{[]string{"Main", "main", "MAIN"}, []string{"main"}},
				{[]string{"release", "RELEASE", "Release"}, []string{"Release"}},
				// A /tree/ link's prefixes, shortest first.
				{[]string{"feature", "feature/x", "feature/x/dir"}, []string{"feature", "feature/x"}},
				{[]string{"nope", "nope/dir"}, []string{}},
				// Tags and pull requests are not branches; a name Git
				// refuses is no branch either.
				{[]string{"v1", "pull/1/head", "a..b", ""}, []string{}},
			} {
				got, readable, err := svc.BranchesNamed(context.Background(), "", path.repo, tc.names)
				if err != nil || !readable || !slices.Equal(got, tc.want) {
					t.Errorf("BranchesNamed(%q) = %q,%v,%v, want %q", tc.names, got, readable, err, tc.want)
				}
			}
			if path.connected {
				if len(read) != 0 || len(cl.gotAdvertisedBranches) != 5 || cl.gotAdvertisedBranches[0] != "ghs_fresh" {
					t.Errorf("connected reads: anonymous %v, installation %v; want every read through the installation token", read, cl.gotAdvertisedBranches)
				}
			} else if len(read) != 5 || read[0] != "https://github.com/render-examples/express-hello-world/info/refs?service=git-upload-pack" || len(cl.gotAdvertisedBranches) != 0 {
				t.Errorf("anonymous reads %v, installation %v; want github.com's advertisement, anonymously", read, cl.gotAdvertisedBranches)
			}
		})
	}
}

func TestBranchesNamedKeepsTheTypedNameWhenItCannotReadTheRepository(t *testing.T) {
	ctx := context.Background()

	// GitHub does not show bex the repository.
	cl := &fakeClient{token: "ghs_fresh", advertisedBranchesErr: ErrRepoNotFoundOrNoAccess}
	if got, readable, err := commitService(cl, true).BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"main"}); err != nil || readable || got != nil {
		t.Errorf("hidden repository = %q,%v,%v, want unreadable", got, readable, err)
	}
	var read []string
	anonymous := commitService(&fakeClient{}, false)
	anonymous.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
		return gitResponse(http.StatusUnauthorized, "Authentication failed"), nil
	}, &read)
	if got, readable, err := anonymous.BranchesNamed(ctx, "", "https://github.com/octo/private", []string{"main"}); err != nil || readable || got != nil {
		t.Errorf("private repository read anonymously = %q,%v,%v, want unreadable", got, readable, err)
	}

	// A public advertisement past its bound: asking branch by branch
	// anonymously would spend the shared 60 requests an hour.
	cl = &fakeClient{}
	big := commitService(cl, false)
	big.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
		return gitResponse(http.StatusOK, branchAdvertisement("main")+strings.Repeat("0", maxPublicGitAdvertisement)), nil
	}, &read)
	if got, readable, err := big.BranchesNamed(ctx, "", "https://github.com/octo/huge", []string{"main"}); err != nil || readable || got != nil {
		t.Errorf("oversized public advertisement = %q,%v,%v, want unreadable", got, readable, err)
	}
	if len(cl.gotBranchNames) != 0 {
		t.Errorf("anonymous branch reads %v, want none", cl.gotBranchNames)
	}

	// A URL that names no Git repository bex can read.
	for _, repo := range []string{"", "not a url", "http://gitlab.com/octo/app", "https://127.0.0.1/octo/app"} {
		if got, readable, err := commitService(&fakeClient{}, true).BranchesNamed(ctx, "", repo, []string{"main"}); err != nil || readable || got != nil {
			t.Errorf("BranchesNamed(%q) = %q,%v,%v, want unreadable", repo, got, readable, err)
		}
	}
}

func TestBranchesNamedTellsAFailedGitHubReadFromAnUnreadableRepository(t *testing.T) {
	ctx := context.Background()
	cl := &fakeClient{token: "ghs_fresh", advertisedBranchesErr: errors.New("github: git advertisement answered status 503")}
	got, readable, err := commitService(cl, true).BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"main"})
	var apiErr *core.CodedError
	if !errors.As(err, &apiErr) || apiErr.Code != CodeGitHubUnavailable || readable || got != nil {
		t.Fatalf("GitHub outage = %q,%v,%v, want %s", got, readable, err, CodeGitHubUnavailable)
	}

	var read []string
	anonymous := commitService(&fakeClient{}, false)
	anonymous.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
		return gitResponse(http.StatusTooManyRequests, ""), nil
	}, &read)
	if _, _, err := anonymous.BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"main"}); !errors.As(err, &apiErr) {
		t.Fatalf("a rate-limited anonymous read = %v, want a lookup failure", err)
	}
}

func TestBranchesNamedAsksAConnectedRepositoryBranchByBranchPastTheBound(t *testing.T) {
	ctx := context.Background()
	cl := &fakeClient{
		token:                 "ghs_fresh",
		advertisedBranchesErr: errAdvertisementTooLarge,
		// GitHub's branch read answers its own spelling.
		branchNamed: map[string]string{"Main": "main", "main": "main", "feature/x": "feature/x"},
	}
	svc := commitService(cl, true)
	got, readable, err := svc.BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"Main", "main", "MAIN", "feature", "feature/x"})
	if err != nil || !readable || !slices.Equal(got, []string{"main", "feature/x"}) {
		t.Fatalf("BranchesNamed past the bound = %q,%v,%v, want [main feature/x]", got, readable, err)
	}
	if !slices.Equal(cl.gotBranchNames, []string{"Main", "main", "MAIN", "feature", "feature/x"}) {
		t.Errorf("branch reads %q, want one per name", cl.gotBranchNames)
	}

	cl.gotBranchNames = nil
	cl.getBranchErr = &APIError{Status: http.StatusNotFound, Body: `{"message":"Not Found"}`}
	if got, readable, err := svc.BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"main", "dev"}); err != nil || readable || got != nil {
		t.Errorf("a repository GitHub stopped showing = %q,%v,%v, want unreadable", got, readable, err)
	}
	if len(cl.gotBranchNames) != 1 {
		t.Errorf("branch reads %q, want it to stop at the first", cl.gotBranchNames)
	}

	cl.getBranchErr = &APIError{Status: http.StatusForbidden, RateLimited: true}
	var apiErr *core.CodedError
	if _, _, err := svc.BranchesNamed(ctx, "", "https://github.com/octo/app", []string{"main"}); !errors.As(err, &apiErr) || apiErr.Code != CodeGitHubRateLimited {
		t.Errorf("a rate-limited branch read = %v, want %s", err, CodeGitHubRateLimited)
	}
}

func TestBranchesNamedReadsAnotherHostsAdvertisement(t *testing.T) {
	ctx := context.Background()
	svc := commitService(&fakeClient{}, true)
	var read []string
	svc.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
		return gitResponse(http.StatusOK, branchAdvertisement("main", "feature/x")), nil
	}, &read)
	got, readable, err := svc.BranchesNamed(ctx, "", "https://gitlab.com/octo/app", []string{"feature", "feature/x", "feature/x/dir"})
	if err != nil || !readable || !slices.Equal(got, []string{"feature/x"}) {
		t.Fatalf("gitlab.com = %q,%v,%v, want [feature/x]", got, readable, err)
	}
	if len(read) != 1 || read[0] != "https://gitlab.com/octo/app/info/refs?service=git-upload-pack" {
		t.Errorf("reads %v, want gitlab.com's advertisement once", read)
	}

	// An outage at another host never holds a save.
	for _, resp := range []func() (*http.Response, error){
		func() (*http.Response, error) { return gitResponse(http.StatusServiceUnavailable, ""), nil },
		func() (*http.Response, error) { return nil, errors.New("connection reset") },
	} {
		svc.publicGitHTTPClient = anonymousGit(resp, &read)
		if got, readable, err := svc.BranchesNamed(ctx, "", "https://gitlab.com/octo/app", []string{"main"}); err != nil || readable || got != nil {
			t.Errorf("another host's outage = %q,%v,%v, want unreadable", got, readable, err)
		}
	}
}

func TestBranchesNamedAsksAboutTwentyNamesAtMost(t *testing.T) {
	cl := &fakeClient{token: "ghs_fresh", advertisedBranches: []string{"main"}}
	names := make([]string, maxBranchesNamed+1)
	for i := range names {
		names[i] = fmt.Sprintf("b%d", i)
	}
	if _, _, err := commitService(cl, true).BranchesNamed(context.Background(), "", "https://github.com/octo/app", names); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("21 names = %v, want ErrBadRequest", err)
	}
	if len(cl.gotAdvertisedBranches) != 0 {
		t.Errorf("a refused read reached GitHub: %v", cl.gotAdvertisedBranches)
	}
	if _, _, err := commitService(cl, true).BranchesNamed(context.Background(), "", "https://github.com/octo/app", names[:maxBranchesNamed]); err != nil {
		t.Fatalf("20 names = %v, want an answer", err)
	}
}

func TestClientAdvertisedBranches(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	status := http.StatusOK
	body := branchAdvertisement("main", "feature/x")
	var gotAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/octo/app/info/refs" || r.URL.RawQuery != "service=git-upload-pack" {
			t.Errorf("request %s?%s, want a clone's discovery read", r.URL.Path, r.URL.RawQuery)
		}
		_, pass, _ := r.BasicAuth()
		gotAuth = append(gotAuth, pass)
		w.Header().Set("Content-Type", publicGitAdvertisementType)
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	c.gitBaseURL = srv.URL
	ctx := context.Background()

	got, err := c.AdvertisedBranches(ctx, "ghs_tok", "octo", "app")
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"feature/x", "main"}) || !slices.Equal(gotAuth, []string{"ghs_tok"}) {
		t.Fatalf("AdvertisedBranches = %q,%v with credentials %q, want [feature/x main] through the token", got, err, gotAuth)
	}
	status = http.StatusNotFound
	if _, err := c.AdvertisedBranches(ctx, "ghs_tok", "octo", "app"); !errors.Is(err, ErrRepoNotFoundOrNoAccess) {
		t.Errorf("a refused read = %v, want ErrRepoNotFoundOrNoAccess", err)
	}
	status, body = http.StatusOK, branchAdvertisement("main")+strings.Repeat("0", maxPublicGitAdvertisement)
	if _, err := c.AdvertisedBranches(ctx, "ghs_tok", "octo", "app"); !errors.Is(err, errAdvertisementTooLarge) {
		t.Errorf("an oversized read = %v, want errAdvertisementTooLarge", err)
	}
	status = http.StatusBadGateway
	if _, err := c.AdvertisedBranches(ctx, "ghs_tok", "octo", "app"); err == nil || errors.Is(err, ErrRepoNotFoundOrNoAccess) {
		t.Errorf("a 502 = %v, want no answer", err)
	}
}

func TestClientGetBranchAnswersTheRepositorysSpelling(t *testing.T) {
	keyPEM, _ := testKeyPEM(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/repos/octo/app/branches/Main":
			fmt.Fprintf(w, `{"name":"main","commit":{"sha":%q}}`, branchHead)
		case "/repos/octo/app/branches/feature%2Fx":
			fmt.Fprintf(w, `{"name":"feature/x","commit":{"sha":%q}}`, branchHead)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Branch not found"}`)
		}
	}))
	defer srv.Close()
	c, err := NewClient(Config{AppID: "1", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	ctx := context.Background()
	for typed, want := range map[string]string{"Main": "main", "feature/x": "feature/x"} {
		if got, err := c.GetBranch(ctx, "ghs_tok", "octo", "app", typed); err != nil || got != want {
			t.Errorf("GetBranch(%q) = %q,%v, want %q", typed, got, err, want)
		}
	}
	if _, err := c.GetBranch(ctx, "ghs_tok", "octo", "app", "nope"); !errors.Is(classifyBlueprintCommitLookup(err), ErrBranchNotFound) {
		t.Errorf("a missing branch = %v, want GitHub's Branch not found", err)
	}
}

func TestGraphQLRepoBranchesNamed(t *testing.T) {
	cl := &fakeClient{token: "ghs_fresh", advertisedBranches: []string{"main", "feature/x"}}
	svc := commitService(cl, true)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	do := func(schema graphql.Schema, ctx context.Context, repo string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(
			`{ named: repoBranchesNamed(repo: %q, names: ["Main", "main"]) refBranches: repoBranchesNamed(repo: %q, names: ["feature", "feature/x", "feature/x/dir"]) }`, repo, repo)})
	}
	res := do(schema, context.Background(), "https://github.com/octo/app")
	if len(res.Errors) != 0 {
		t.Fatalf("errors = %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	if fmt.Sprint(data["named"]) != "[main]" || fmt.Sprint(data["refBranches"]) != "[feature/x]" {
		t.Errorf("data = %v, want named [main] and refBranches [feature/x]", data)
	}

	// A repository bex cannot read answers null, not an empty list.
	cl.advertisedBranchesErr = ErrRepoNotFoundOrNoAccess
	res = do(schema, context.Background(), "https://github.com/octo/app")
	if len(res.Errors) != 0 || res.Data.(map[string]any)["named"] != nil {
		t.Errorf("unreadable data=%v errors=%v, want null", res.Data, res.Errors)
	}

	denied := commitService(cl, true)
	denied.Base.Authz = allowChecker{core.RelCanView: true}
	deniedSchema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: denied.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res = do(deniedSchema, withIdentity(context.Background()), "https://github.com/octo/app")
	if len(res.Errors) != 2 || res.Data.(map[string]any)["named"] != nil {
		t.Errorf("a viewer's read data=%v errors=%v, want both refused", res.Data, res.Errors)
	}
}
