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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's GitRepo.branchesNamed(names), behind its dashboard's
// gitRepoBranchesNamed and gitRepoRefBranches reads (w2/m863).

const branchHead = "3cf8c293cf8c293cf8c293cf8c293cf8c293cf8c"

// branchAdvertisement is a repository's advertisement naming branches, a tag
// and a pull request ref, sorted as Git sends them.
func branchAdvertisement(branches ...string) string {
	records := []string{branchHead + " HEAD\x00symref=HEAD:refs/heads/main multi_ack\n"}
	for _, branch := range slices.Sorted(slices.Values(branches)) {
		records = append(records, branchHead+" refs/heads/"+branch+"\n")
	}
	records = append(records, branchHead+" refs/pull/1/head\n", branchHead+" refs/tags/v1\n")
	return gitAdvertisement(records...)
}

// refStream serves n generated ref records as pkt-lines, one at a time, so a
// test can stream megabytes of advertisement without holding them.
type refStream struct {
	ref     func(i int) string
	i, n    int
	pending []byte
}

func (r *refStream) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.i == r.n {
			return 0, io.EOF
		}
		r.pending = []byte(gitPacket(branchHead + " " + r.ref(r.i) + "\n"))
		r.i++
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

// refs is n refs named by format and their index, which sorts them.
func refs(format string, n int) *refStream {
	return &refStream{ref: func(i int) string { return fmt.Sprintf(format, i) }, n: n}
}

// endless is more refs of format than any read gets through.
const endless = 1 << 30

// largeAdvertisement streams an advertisement of HEAD, then parts, then a
// flush, counting the bytes read of it.
type largeAdvertisement struct {
	io.Reader
	read int
}

func newLargeAdvertisement(parts ...io.Reader) *largeAdvertisement {
	head := strings.NewReader(gitPacket("# service=git-upload-pack\n") + "0000" + gitPacket(branchHead+" HEAD\x00symref=HEAD:refs/heads/main multi_ack\n"))
	return &largeAdvertisement{Reader: io.MultiReader(append(append([]io.Reader{head}, parts...), strings.NewReader("0000"))...)}
}

func (a *largeAdvertisement) Read(p []byte) (int, error) {
	n, err := a.Reader.Read(p)
	a.read += n
	return n, err
}

func headRecords(branches ...string) io.Reader {
	var records strings.Builder
	for _, branch := range branches {
		records.WriteString(gitPacket(branchHead + " refs/heads/" + branch + "\n"))
	}
	return strings.NewReader(records.String())
}

func streamResponse(body io.Reader) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {publicGitAdvertisementType}}, Body: io.NopCloser(body)}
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

	// A public repository whose branches run past the bound: asking branch
	// by branch anonymously would spend the shared 60 requests an hour.
	cl = &fakeClient{}
	big := commitService(cl, false)
	big.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
		return streamResponse(newLargeAdvertisement(refs("refs/heads/b%010d", endless))), nil
	}, &read)
	if got, readable, err := big.BranchesNamed(ctx, "", "https://github.com/octo/huge", []string{"main"}); err != nil || readable || got != nil {
		t.Errorf("branches past the bound = %q,%v,%v, want unreadable", got, readable, err)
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
}

// Render's branch lookup fails, and its form says "Couldn't check that
// branch. Try again.", when its Git provider gives no answer (w2/092).
// Render deploys from gitlab.com and bitbucket.org; on a host it does not
// deploy from, an outage never holds a save.
func TestBranchesNamedFailsWhenGitLabOrBitbucketGivesNoAnswer(t *testing.T) {
	ctx := context.Background()
	outages := map[string]func() (*http.Response, error){
		"503": func() (*http.Response, error) { return gitResponse(http.StatusServiceUnavailable, ""), nil },
		"429": func() (*http.Response, error) { return gitResponse(http.StatusTooManyRequests, ""), nil },
		"rate limited": func() (*http.Response, error) {
			resp := gitResponse(http.StatusForbidden, "")
			resp.Header.Set("Retry-After", "60")
			return resp, nil
		},
		"reset": func() (*http.Response, error) { return nil, errors.New("connection reset") },
		"cut off": func() (*http.Response, error) {
			return streamResponse(io.MultiReader(strings.NewReader(gitPacket("# service=git-upload-pack\n")+"0000"), refs("refs/environments/%06d", 100))), nil
		},
	}
	answers := map[string]func() (*http.Response, error){
		"no such repository": func() (*http.Response, error) { return gitResponse(http.StatusNotFound, "Not Found"), nil },
		"sign-in page": func() (*http.Response, error) {
			return gitResponse(http.StatusUnauthorized, "HTTP Basic: Access denied"), nil
		},
		"malformed": func() (*http.Response, error) {
			return gitResponse(http.StatusOK, "0000"+gitPacket("hello\n")+"0000"), nil
		},
		"dumb refs": func() (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(branchHead + "\trefs/heads/main\n"))}, nil
		},
		// The host was sending its advertisement when the read's time ran
		// out, as gitlab-org/gitlab's sometimes does: bex's bound, no outage.
		"too slow to read": func() (*http.Response, error) {
			return streamResponse(io.MultiReader(strings.NewReader(gitPacket("# service=git-upload-pack\n")+"0000"), refs("refs/environments/%06d", 100), iotest.ErrReader(os.ErrDeadlineExceeded))), nil
		},
	}
	var read []string
	for name, resp := range outages {
		svc := commitService(&fakeClient{}, false)
		svc.publicGitHTTPClient = anonymousGit(resp, &read)
		for _, host := range []string{"gitlab.com", "bitbucket.org"} {
			got, readable, err := svc.BranchesNamed(ctx, "", "https://"+host+"/octo/app", []string{"main"})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != CodeGitHostUnavailable || coded.Params["host"] != host || !errors.Is(err, core.ErrUnavailable) || readable || got != nil {
				t.Errorf("%s at %s = %q,%v,%v, want %s naming the host", name, host, got, readable, err, CodeGitHostUnavailable)
			}
		}
		if got, readable, err := svc.BranchesNamed(ctx, "", "https://git.example.org/octo/app", []string{"main"}); err != nil || readable || got != nil {
			t.Errorf("%s at a host Render does not deploy from = %q,%v,%v, want unreadable", name, got, readable, err)
		}
	}
	for name, resp := range answers {
		svc := commitService(&fakeClient{}, false)
		svc.publicGitHTTPClient = anonymousGit(resp, &read)
		if got, readable, err := svc.BranchesNamed(ctx, "", "https://gitlab.com/octo/app", []string{"main"}); err != nil || readable || got != nil {
			t.Errorf("%s = %q,%v,%v, want unreadable: the host answered", name, got, readable, err)
		}
	}
}

// A large repository's branches are read up to the last of them (w2/092):
// GitHub sends them before refs/pull/, GitLab after refs/environments/ and
// before refs/merge-requests/, both past the 1 MiB an advertisement read
// keeps.
func TestBranchesNamedReadsALargeRepositorysBranches(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, repo string
		branches   func() []io.Reader // the refs up to the last branch
		rest       string             // the refs after it, endlessly
	}{{
		name: "kubernetes/kubernetes",
		repo: "https://github.com/octo/large",
		branches: func() []io.Reader {
			return []io.Reader{headRecords("feature-x", "main", "release-1.0")}
		},
		rest: "refs/pull/%010d/head",
	}, {
		name: "gitlab-org/gitlab-runner",
		repo: "https://gitlab.com/octo/large",
		branches: func() []io.Reader {
			return []io.Reader{refs("refs/environments/%010d", 50_000), headRecords("feature-x", "main", "release-1.0")}
		},
		rest: "refs/merge-requests/%010d/head",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			upToBranches := newLargeAdvertisement(tc.branches()...)
			if _, err := io.Copy(io.Discard, upToBranches); err != nil {
				t.Fatal(err)
			}
			var bodies []*largeAdvertisement
			var read []string
			svc := commitService(&fakeClient{}, false)
			svc.publicGitHTTPClient = anonymousGit(func() (*http.Response, error) {
				bodies = append(bodies, newLargeAdvertisement(append(tc.branches(), refs(tc.rest, endless))...))
				return streamResponse(bodies[len(bodies)-1]), nil
			}, &read)
			got, readable, err := svc.BranchesNamed(ctx, "", tc.repo, []string{"Main", "main", "MAIN", "nope"})
			if err != nil || !readable || !slices.Equal(got, []string{"main"}) {
				t.Fatalf("BranchesNamed = %q,%v,%v, want [main]", got, readable, err)
			}
			// The read stops at the first ref past the branches.
			if n := bodies[0].read; n < upToBranches.read || n > upToBranches.read+1024 {
				t.Errorf("read %d bytes, want the %d up to the last branch and one ref past it", n, upToBranches.read)
			}
			// A missing branch is an answer: the form refuses it.
			if got, readable, err := svc.BranchesNamed(ctx, "", tc.repo, []string{"release"}); err != nil || !readable || len(got) != 0 {
				t.Errorf("a missing branch = %q,%v,%v, want []", got, readable, err)
			}
		})
	}
}

// The read's time bound is a bound like maxBranchScan once the host is
// sending its advertisement, and no answer before it is.
func TestAdvertisedBranchesNamedTimeBound(t *testing.T) {
	stall := make(chan struct{})
	defer close(stall)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/silent/info/refs" {
			select {
			case <-stall:
			case <-r.Context().Done():
			}
			return
		}
		w.Header().Set("Content-Type", publicGitAdvertisementType)
		fmt.Fprint(w, gitPacket("# service=git-upload-pack\n")+"0000"+gitPacket(branchHead+" HEAD\x00multi_ack\n"))
		w.(http.Flusher).Flush()
		select {
		case <-stall:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	names := []string{"main"}

	timed := &http.Client{Timeout: 200 * time.Millisecond}
	if _, err := advertisedBranchesNamed(context.Background(), timed, srv.URL+"/large/info/refs", "", names); !errors.Is(err, errAdvertisementTooLarge) {
		t.Errorf("the client's timeout mid-advertisement = %v, want errAdvertisementTooLarge", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := advertisedBranchesNamed(ctx, srv.Client(), srv.URL+"/large/info/refs", "", names); !errors.Is(err, errAdvertisementTooLarge) {
		t.Errorf("the deadline mid-advertisement = %v, want errAdvertisementTooLarge", err)
	}
	if _, err := advertisedBranchesNamed(context.Background(), timed, srv.URL+"/silent/info/refs", "", names); err == nil || hostAnsweredBranches(err) {
		t.Errorf("a host that sends nothing = %v, want no answer", err)
	}
}

func TestScanAdvertisedBranches(t *testing.T) {
	head := branchHead + " HEAD\x00symref=HEAD:refs/heads/main multi_ack\n"
	for _, tc := range []struct {
		name string
		body string
		want []string
		err  error
	}{
		{"a version 1 preamble", gitPacket("# service=git-upload-pack\n") + "0000" + gitPacket("version 1\n") + gitPacket(branchHead+" refs/heads/main\x00multi_ack\n") + "0000", []string{"main"}, nil},
		{"an empty repository", gitAdvertisement(strings.Repeat("0", 40) + " capabilities^{}\x00multi_ack\n"), []string{}, nil},
		{"peeled tags before the branches", gitAdvertisement(head, branchHead+" refs/archive/v1^{}\n", branchHead+" refs/heads/main\n"), []string{"main"}, nil},
		{"a SHA-256 repository", gitAdvertisement(strings.Repeat("d", 64)+" HEAD\x00object-format=sha256\n", strings.Repeat("d", 64)+" refs/heads/main\n"), []string{"main"}, nil},
		{"refs out of order", gitAdvertisement(head, branchHead+" refs/heads/x\n", branchHead+" refs/heads/main\n"), nil, errAdvertisementUnreadable},
		{"a record with no commit", gitAdvertisement(head, "main refs/heads/main\n"), nil, errAdvertisementUnreadable},
		{"no service header", "0000" + gitPacket(head) + "0000", nil, errAdvertisementUnreadable},
		{"bad framing", gitPacket("# service=git-upload-pack\n") + "0000" + "zzzz", nil, errAdvertisementUnreadable},
	} {
		got, err := scanAdvertisedBranches(strings.NewReader(tc.body), []string{"main", "x"})
		if !errors.Is(err, tc.err) || !slices.Equal(got, tc.want) {
			t.Errorf("%s: scan = %q,%v, want %q,%v", tc.name, got, err, tc.want, tc.err)
		}
	}

	// A stream cut off before its flush gave no complete answer.
	for _, body := range []string{"", gitPacket("# service=git-upload-pack\n") + "0000" + gitPacket(head), gitAdvertisement(head)[:60]} {
		if _, err := scanAdvertisedBranches(strings.NewReader(body), []string{"main"}); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("scan(%q) = %v, want ErrUnexpectedEOF", body, err)
		}
	}

	// Branches past the bound.
	if _, err := scanAdvertisedBranches(newLargeAdvertisement(refs("refs/heads/b%010d", endless)), []string{"main"}); !errors.Is(err, errAdvertisementTooLarge) {
		t.Errorf("branches past the bound = %v, want errAdvertisementTooLarge", err)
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

func TestClientAdvertisedBranchesNamed(t *testing.T) {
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

	names := []string{"main", "feature", "feature/x"}
	got, err := c.AdvertisedBranchesNamed(ctx, "ghs_tok", "octo", "app", names)
	if err != nil || !slices.Equal(got, []string{"main", "feature/x"}) || !slices.Equal(gotAuth, []string{"ghs_tok"}) {
		t.Fatalf("AdvertisedBranchesNamed = %q,%v with credentials %q, want [main feature/x] through the token", got, err, gotAuth)
	}
	status = http.StatusNotFound
	if _, err := c.AdvertisedBranchesNamed(ctx, "ghs_tok", "octo", "app", names); !errors.Is(err, ErrRepoNotFoundOrNoAccess) {
		t.Errorf("a refused read = %v, want ErrRepoNotFoundOrNoAccess", err)
	}
	status = http.StatusBadGateway
	if _, err := c.AdvertisedBranchesNamed(ctx, "ghs_tok", "octo", "app", names); err == nil || hostAnsweredBranches(err) {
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
