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

package modelproxy_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/modelproxy"
)

// countingTransport delegates to the wrapped transport after bumping a
// counter, so tests can assert how many exchanges actually crossed a hop.
type countingTransport struct {
	inner http.RoundTripper
	count *atomic.Int64
}

func (c countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.count.Add(1)
	return c.inner.RoundTrip(r)
}

// cannedUpstream counts then returns the same SSE response captureTransport
// does, without any network.
type cannedUpstream struct{ count *atomic.Int64 }

func (c cannedUpstream) RoundTrip(*http.Request) (*http.Response, error) {
	c.count.Add(1)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader("data: {\"ok\":true}\n\n")),
	}, nil
}

// budgetHarness is harness() plus the cumulative budget knobs the default
// harness leaves unset (round-13 #8). The returned counter is the number of
// bex-api credential mints actually performed.
func budgetHarness(t *testing.T, perSession, perWorkspace int) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	st := &fakeStore{session: liveSession("https://api.anthropic.com/v1")}
	minter := &agentsession.ModelMinter{
		Keys:     fakeKV{data: map[string]map[string]string{agentsession.ModelKeySecretPath("tea-a"): {agentsession.ModelKeyField: "sk-ant-api03-REAL"}}},
		Sessions: st,
	}
	api := httptest.NewServer(&agentsession.ModelHandler{Secret: secret, Minter: minter})
	t.Cleanup(api.Close)

	mints := &atomic.Int64{}
	apiTransport := api.Client().Transport
	if apiTransport == nil {
		apiTransport = http.DefaultTransport
	}
	broker := &modelproxy.Broker{
		Pods: fakePods{pod: sandboxPod("ags-one")},
		API: &agentsession.ModelClient{
			URL: api.URL + agentsession.InternalModelMintPath, Secret: secret,
			HTTP: &http.Client{Transport: countingTransport{inner: apiTransport, count: mints}},
		},
		HTTP: &http.Client{Transport: cannedUpstream{count: &atomic.Int64{}}},
		// Isolate the budget. The default cap of 2 requests at once per source
		// refuses too, and a finished exchange gives its slot back only after
		// its caller has read the response, so on a loaded machine it refused the
		// next of a sequence.
		Limits:                  sshgateway.NewSessionLimiter(1000, 1000),
		MaxRequestsPerSession:   perSession,
		MaxRequestsPerWorkspace: perWorkspace,
	}
	proxy := httptest.NewServer(broker.Handler())
	t.Cleanup(proxy.Close)
	return proxy, mints
}

// TestProxySessionRequestBudget (round-13 #8): the per-exchange bounds
// (concurrency, bytes, duration) all reset on completion, so a runaway loop in
// tenant code could bill the provider for the session's whole lifetime. The
// cumulative per-session budget refuses the Nth exchange with 400 BEFORE any
// credential is minted.
func TestProxySessionRequestBudget(t *testing.T) {
	proxy, mints := budgetHarness(t, 2, 0)
	for i := 1; i <= 2; i++ {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("exchange #%d = %d, want 200 (within budget)", i, resp.StatusCode)
		}
		resp.Body.Close()
	}
	resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("exchange #3 = %d, want 400 (session budget exhausted)", resp.StatusCode)
	}
	if got := mints.Load(); got != 2 {
		t.Fatalf("credential mints = %d, want 2 — the refused exchange must not mint", got)
	}
}

// The workspace dimension bounds the aggregate across a workspace's sessions
// (keyed by the `<ws>` every `<ws>-sandbox` session derives from), so even
// with the per-session dimension disabled the aggregate still refuses.
func TestProxyWorkspaceRequestBudget(t *testing.T) {
	proxy, mints := budgetHarness(t, 0, 2)
	for i := 1; i <= 2; i++ {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("exchange #%d = %d, want 200 (within workspace budget)", i, resp.StatusCode)
		}
		resp.Body.Close()
	}
	resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("exchange #3 = %d, want 400 (workspace budget exhausted)", resp.StatusCode)
	}
	if got := mints.Load(); got != 2 {
		t.Fatalf("credential mints = %d, want 2", got)
	}
}

// bare sends a request with no body or headers of its own, as Claude Code's
// connection warm-up is, and returns the status.
func bare(t *testing.T, proxy *httptest.Server, method, subpath string) int {
	t.Helper()
	base, err := agentsession.ModelProxyURL(proxy.URL, "tea-a-sandbox", "ags-one")
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, base+subpath, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := proxy.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// w6/490: each start of Claude Code sends HEAD <base URL>/api/hello twice. A
// HEAD costs no request of either budget and no mint, and its answer is the
// same for every path, before and after the budget is spent.
func TestProxyAnswersAHeadWithoutACharge(t *testing.T) {
	proxy, mints := budgetHarness(t, 1, 1)
	heads := func(when string) {
		t.Helper()
		for _, path := range []string{"/api/hello", "/api/hello", "/v1/messages", "/v1/files"} {
			if got := bare(t, proxy, http.MethodHead, path); got != http.StatusNoContent {
				t.Fatalf("HEAD %s %s = %d, want 204", path, when, got)
			}
		}
	}
	heads("before the first call")
	if got := mints.Load(); got != 0 {
		t.Fatalf("credential mints = %d, want 0 for a HEAD", got)
	}
	for i, want := range []int{http.StatusOK, http.StatusBadRequest} {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("model call #%d = %d, want %d under a budget of 1", i+1, resp.StatusCode, want)
		}
	}
	heads("after the budget is spent")
	if got := mints.Load(); got != 1 {
		t.Fatalf("credential mints = %d, want 1, the model call's", got)
	}
}

// Every other refused operation still uses the budget up, so that a loop
// cannot probe for free.
func TestProxyChargesARefusedOperation(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/v1/files"},
		{http.MethodGet, "/v1/messages"},
		{http.MethodGet, "/api/hello"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			proxy, _ := budgetHarness(t, 1, 0)
			if got := bare(t, proxy, tc.method, tc.path); got != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", got)
			}
			resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("the model call after it = %d, want 400 (session budget exhausted)", resp.StatusCode)
			}
		})
	}
}

// 0 disables a dimension: the pre-round-13 behavior, byte-identical.
func TestProxyBudgetDisabled(t *testing.T) {
	proxy, mints := budgetHarness(t, 0, 0)
	for i := 0; i < 5; i++ {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("exchange #%d = %d, want 200 (budget disabled)", i+1, resp.StatusCode)
		}
		resp.Body.Close()
	}
	if got := mints.Load(); got != 5 {
		t.Fatalf("mints = %d, want 5", got)
	}
}

// The budget is shared across concurrent connections atomically: with a
// budget of N, exactly N exchanges succeed no matter how they race.
func TestProxyBudgetAtomicAcrossConnections(t *testing.T) {
	proxy, mints := budgetHarness(t, 8, 0)
	var ok, rejected atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ok.Add(1)
			} else if resp.StatusCode == http.StatusBadRequest {
				rejected.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := mints.Load(); got != 8 {
		t.Fatalf("mints = %d, want 8 — exactly the budget crossed the credential hop", got)
	}
	if ok.Load() != 8 || rejected.Load() != 24 {
		t.Fatalf("budget outcomes ok=%d rejected=%d, want 8/24 under an 8-exchange budget", ok.Load(), rejected.Load())
	}
}

// A workspace-budget refusal spends no session token: a session that only
// ever exchanged under the workspace cap keeps naming the workspace budget,
// never its own, however often it retries. The refusal dimensions are one
// charge (sshgateway.ExchangeBudget.Charge), as core.ReserveEach refuses a
// request whole (#722, #725, #734).
func TestProxyWorkspaceRefusalSpendsNoSessionToken(t *testing.T) {
	proxy, mints := budgetHarness(t, 3, 2)
	for i := 1; i <= 2; i++ {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("exchange #%d = %d, want 200 (within both budgets)", i, resp.StatusCode)
		}
	}
	for i := 3; i <= 5; i++ {
		resp := request(t, proxy, "ags-one", "/v1/messages", "X-Api-Key", "placeholder")
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "for this workspace") {
			t.Fatalf("exchange #%d = %d %q, want 400 naming the workspace budget", i, resp.StatusCode, body)
		}
	}
	if got := mints.Load(); got != 2 {
		t.Fatalf("credential mints = %d, want 2", got)
	}
}
