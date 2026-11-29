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
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w8/m150 t002: an idempotent GitHub read retries a 5xx or a transport error,
// never a 4xx or a write, and never past its deadline.
func TestRetryTransportRetriesOnlyTransientReads(t *testing.T) {
	for _, tc := range []struct {
		name      string
		method    string
		answers   []int // 0 = transport error
		wantCalls int32
		wantCode  int
	}{
		{"502 then 200", http.MethodGet, []int{502, 200}, 2, 200},
		{"reset then 200", http.MethodGet, []int{0, 200}, 2, 200},
		{"three 503s return the last", http.MethodGet, []int{503, 503, 503, 200}, 3, 503},
		{"404 is the repository's answer", http.MethodGet, []int{404, 200}, 1, 404},
		{"429 is not retried", http.MethodGet, []int{429, 200}, 1, 429},
		{"a write is not retried", http.MethodPost, []int{502, 200}, 1, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			base := publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
				n := calls.Add(1)
				code := tc.answers[n-1]
				if code == 0 {
					return nil, errors.New("http2: stream reset")
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("x"))}, nil
			})
			client := &http.Client{Transport: retryTransport{base: base, wait: func(int) time.Duration { return 0 }}}
			req, _ := http.NewRequest(tc.method, "https://api.github.com/x", nil)
			resp, err := client.Do(req)
			if err != nil || resp.StatusCode != tc.wantCode || calls.Load() != tc.wantCalls {
				t.Fatalf("got %v, %v after %d calls; want %d after %d", resp, err, calls.Load(), tc.wantCode, tc.wantCalls)
			}
		})
	}

	// A request whose deadline has passed stops retrying.
	var calls atomic.Int32
	slow := retryTransport{base: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(""))}, nil
	}), wait: func(int) time.Duration { return time.Hour }}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/x", nil)
	if _, err := slow.RoundTrip(req); !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatalf("expiring context: err %v after %d calls, want DeadlineExceeded after 1", err, calls.Load())
	}
}

// fallbackNet serves a public repo over git transport and GitHub's raw CDN,
// counting what the fallback reached.
type fallbackNet struct {
	refs, raw atomic.Int32
	rawStatus int
}

func (n *fallbackNet) client() *http.Client {
	return &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "github.com":
			n.refs.Add(1)
			return gitResponse(http.StatusOK, gitAdvertisement(testCommitA+" HEAD\x00symref=HEAD:refs/heads/main\n", testCommitA+" refs/heads/main\n")), nil
		case "raw.githubusercontent.com":
			n.raw.Add(1)
			if !strings.HasSuffix(req.URL.Path, "/"+testCommitA+"/examples/render.yaml") {
				return nil, errors.New("unexpected raw path " + req.URL.Path)
			}
			status := n.rawStatus
			if status == 0 {
				status = http.StatusOK
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("services: []\n"))}, nil
		}
		return nil, errors.New("unexpected host " + req.URL.Host)
	})}
}

// w8/m150 + w6/185: a public GitHub repo resolves its branch over git transport
// and reads its Blueprint file from GitHub's raw CDN first (spending zero
// anonymous REST API quota), falling back to the anonymous REST API only when
// git transport or the raw CDN cannot answer.
func TestBlueprintPublicRepoUsesSmartHTTPAndRawCDNFirst(t *testing.T) {
	ctx := context.Background()
	net := &fallbackNet{}
	fc := &fakeClient{commitSHAErr: errors.New("REST API must not be called"), fileErr: errors.New("REST API must not be called")}
	svc := newBlueprintSourceService(fc)
	svc.publicGitHTTPClient = net.client()
	f := svc.BlueprintFileFetcher()

	sha, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/bex-co/bex", "main")
	if err != nil || sha != testCommitA {
		t.Fatalf("resolve = %q, %v; want %s over git transport", sha, err, testCommitA)
	}
	contents, err := f.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/bex-co/bex", sha, "examples/render.yaml")
	if err != nil || contents != "services: []\n" || net.refs.Load() != 1 || net.raw.Load() != 1 || fc.resolveCalls != 0 {
		t.Fatalf("fetch = %q, %v (refs %d, raw %d, api %d); want raw CDN with zero API calls", contents, err, net.refs.Load(), net.raw.Load(), fc.resolveCalls)
	}

	// A raw 404 answers as the contents API's not-found does, without hitting the REST API.
	missingRaw := &fallbackNet{rawStatus: http.StatusNotFound}
	svcMissing := newBlueprintSourceService(&fakeClient{fileErr: errors.New("REST API must not be called")})
	svcMissing.publicGitHTTPClient = missingRaw.client()
	_, err = svcMissing.BlueprintFileFetcher().FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/bex-co/bex", testCommitA, "examples/render.yaml")
	var notFound *APIError
	if !errors.As(err, &notFound) || notFound.Status != http.StatusNotFound {
		t.Fatalf("raw 404 = %v, want the contents API's not-found", err)
	}

	// When git transport or the raw CDN returns a transient/rate-limit failure,
	// fall back to the anonymous REST API.
	for _, status := range []int{http.StatusBadGateway, http.StatusTooManyRequests, http.StatusForbidden} {
		t.Run(http.StatusText(status)+"_fallback_to_REST", func(t *testing.T) {
			degraded := &http.Client{Transport: publicGitRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				body := "temporarily unavailable"
				if status == http.StatusForbidden {
					body = "You have exceeded a secondary rate limit."
				}
				return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			api := &fakeClient{commitSHA: testCommitA, fileContents: "from-rest-api\n"}
			s := newBlueprintSourceService(api)
			s.publicGitHTTPClient = degraded
			bf := s.BlueprintFileFetcher()
			gotSHA, err := bf.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/bex-co/bex", "main")
			if err != nil || gotSHA != testCommitA || api.resolveCalls != 1 {
				t.Fatalf("resolve fallback = %q, %v (api calls %d); want %s via REST fallback", gotSHA, err, api.resolveCalls, testCommitA)
			}
			gotFile, err := bf.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/bex-co/bex", gotSHA, "examples/render.yaml")
			if err != nil || gotFile != "from-rest-api\n" {
				t.Fatalf("fetch fallback = %q, %v; want REST fallback contents", gotFile, err)
			}
		})
	}
}

// Repository answers (missing branch, missing repo, missing file) are kept
// without falling back, and a connected (private) repo never leaves its
// installation's API.
func TestBlueprintFallbackKeepsTheRepositorysAnswers(t *testing.T) {
	ctx := context.Background()
	net := &fallbackNet{rawStatus: http.StatusNotFound}
	api := &fakeClient{commitSHA: testCommitA, fileContents: "must-not-be-used"}
	svc := newBlueprintSourceService(api)
	svc.publicGitHTTPClient = net.client()
	f := svc.BlueprintFileFetcher()
	if _, err := f.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/bex-co/bex", "nope"); !errors.Is(err, ErrBranchNotFound) {
		t.Errorf("missing branch = %v, want ErrBranchNotFound", err)
	}
	if _, err := f.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/bex-co/bex", testCommitA, "examples/render.yaml"); err == nil {
		t.Error("missing file: want the not-found error")
	}
	if api.resolveCalls != 0 {
		t.Errorf("REST API resolveCalls = %d, want 0 for definitive smart-HTTP branch miss", api.resolveCalls)
	}

	// Private or missing public repo (401 on info/refs) returns ErrRepoNotFoundOrNoAccess without hitting REST.
	refusedNet := &http.Client{Transport: publicGitRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return gitResponse(http.StatusUnauthorized, "Repository not found."), nil
	})}
	refusedAPI := &fakeClient{commitSHA: testCommitA}
	refusedSvc := newBlueprintSourceService(refusedAPI)
	refusedSvc.publicGitHTTPClient = refusedNet
	if _, err := refusedSvc.BlueprintFileFetcher().ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/bex-co/private", "main"); !errors.Is(err, ErrRepoNotFoundOrNoAccess) || refusedAPI.resolveCalls != 0 {
		t.Errorf("401 info/refs = %v (api calls %d), want ErrRepoNotFoundOrNoAccess with 0 API calls", err, refusedAPI.resolveCalls)
	}

	connectedNet := &fallbackNet{}
	connected := newBlueprintSourceService(&fakeClient{token: "installation-token", commitSHAErr: &APIError{Status: http.StatusBadGateway}, fileErr: &APIError{Status: http.StatusBadGateway}})
	connected.Store.(*fakeStore).conns = []store.GitConnection{{WorkspaceID: "ws-1", AccountLogin: "bex-co", InstallationID: 7}}
	connected.publicGitHTTPClient = connectedNet.client()
	cf := connected.BlueprintFileFetcher()
	if _, err := cf.ResolveBlueprintCommit(ctx, "ws-1", "https://github.com/bex-co/bex", "main"); err == nil {
		t.Error("connected repo resolve: want the API's error")
	}
	if _, err := cf.FetchBlueprintFileAtCommit(ctx, "ws-1", "https://github.com/bex-co/bex", testCommitA, "examples/render.yaml"); err == nil {
		t.Error("connected repo fetch: want the API's error")
	}
	if connectedNet.refs.Load() != 0 || connectedNet.raw.Load() != 0 {
		t.Fatalf("a connected repo reached anonymous git/raw endpoints (refs %d, raw %d)", connectedNet.refs.Load(), connectedNet.raw.Load())
	}
}
