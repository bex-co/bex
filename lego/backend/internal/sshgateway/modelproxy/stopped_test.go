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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/modelproxy"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// haltingTransport answers an inference request with head, holds the rest
// until release is closed, then sends tail (or tailErr). It ends early when
// its request is canceled. A generation read gets the next of generations.
type haltingTransport struct {
	contentType, head, tail string
	tailErr                 error
	status                  int
	generationID            string
	beforeHeaders           bool // hold the headers too
	release                 chan struct{}
	arrived                 chan struct{} // closed once an inference request is upstream
	canceled                chan struct{} // closed when the upstream request is canceled

	mu          sync.Mutex
	generations []string // bodies; "" is a 404
	lookups     []*http.Request
}

func newHalting(head, tail string) *haltingTransport {
	return &haltingTransport{
		contentType: "text/event-stream", head: head, tail: tail, status: http.StatusOK,
		release: make(chan struct{}), arrived: make(chan struct{}), canceled: make(chan struct{}),
	}
}

func (h *haltingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet {
		h.mu.Lock()
		defer h.mu.Unlock()
		body := ""
		if n := len(h.lookups); n < len(h.generations) {
			body = h.generations[n]
		}
		h.lookups = append(h.lookups, r)
		status := http.StatusOK
		if body == "" {
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	close(h.arrived)
	hold := func() error {
		select {
		case <-r.Context().Done():
			close(h.canceled)
			return r.Context().Err()
		case <-h.release:
			return nil
		}
	}
	if h.beforeHeaders {
		if err := hold(); err != nil {
			return nil, err
		}
	}
	pr, pw := io.Pipe()
	go func() {
		_, _ = io.WriteString(pw, h.head)
		if !h.beforeHeaders {
			if err := hold(); err != nil {
				_ = pw.CloseWithError(err)
				return
			}
		}
		_, _ = io.WriteString(pw, h.tail)
		_ = pw.CloseWithError(h.tailErr)
	}()
	header := http.Header{"Content-Type": {h.contentType}}
	if h.generationID != "" {
		header.Set("X-Generation-Id", h.generationID)
	}
	return &http.Response{StatusCode: h.status, Header: header, Body: pr}, nil
}

func (h *haltingTransport) lookupCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.lookups)
}

// platformRoute is one platform-paid route and a stream on it: head carries
// generated text, tail the closing usage.
type platformRoute struct{ name, config, path, body, head, tail string }

const answer = "0123456789012345678901234567890123456789012345678901234567890123" // 64 characters, 8 estimated tokens

var (
	claudeRoute = platformRoute{
		name: "claude", config: `{"agent":"claude","modelEndpoint":"https://api.anthropic.com/v1"}`, path: "/v1/messages",
		body: `{"model":"` + agentsession.DefaultDevModel + `","stream":true,"messages":[{"role":"user","content":"` + answer + `"}]}`,
		head: `data: {"type":"message_start","message":{"id":"gen-body","usage":{"input_tokens":1200,"output_tokens":1,"cache_read_input_tokens":800}}}` + "\n\n" +
			`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"` + answer + `"}}` + "\n\n",
		tail: `data: {"type":"message_delta","usage":{"output_tokens":9000,"cost":0.5}}` + "\n\n",
	}
	deepseekRoute = platformRoute{
		name: "deepseek", config: `{"agent":"deepseek","modelEndpoint":"https://openrouter.ai/api"}`, path: "/v1/chat/completions",
		body: `{"model":"~deepseek/deepseek-flash-latest","stream":true,"messages":[{"role":"user","content":"` + answer + `"}]}`,
		head: `data: {"id":"gen-body","object":"chat.completion.chunk","choices":[{"delta":{"content":"` + answer + `"}}],"usage":null}` + "\n\n",
		tail: `data: {"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":1200,"completion_tokens":9000,"cost":0.5}}` + "\n\n",
	}
	museRoute = platformRoute{
		name: "muse", config: `{"agent":"muse","modelEndpoint":"https://api.meta.ai/v1"}`, path: "/v1/responses",
		body: `{"model":"muse-ember-1.1","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"` + answer + `"},{"type":"input_image","image_url":"data:image/png;base64,` + strings.Repeat("A", 4000) + `"}]}]}`,
		head: `data: {"type":"response.output_text.delta","delta":"` + answer + `"}` + "\n\n",
		tail: `data: {"type":"response.completed","response":{"usage":{"input_tokens":1200,"output_tokens":9000}}}` + "\n\n",
	}
	platformRoutes = []platformRoute{claudeRoute, deepseekRoute, museRoute}
)

// start opens route's exchange and returns the client's response and stop.
func start(t *testing.T, proxy *httptest.Server, st *usageStore, route platformRoute) (*http.Request, context.CancelFunc) {
	t.Helper()
	agentsession.EnablePlatformMetaRoute("meta-key")
	t.Cleanup(func() { agentsession.EnablePlatformMetaRoute("") })
	st.mu.Lock()
	st.session.AgentConfig = json.RawMessage(route.config)
	st.mu.Unlock()
	base, err := agentsession.ModelProxyURL(proxy.URL, "tea-a-sandbox", "ags-one")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+route.path, strings.NewReader(route.body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req, stop
}

// stopAfterHead reads the answer's first text and then leaves.
func stopAfterHead(t *testing.T, proxy *httptest.Server, st *usageStore, route platformRoute) {
	t.Helper()
	req, stop := start(t, proxy, st, route)
	resp, err := proxy.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, len(route.head))
	if _, err := io.ReadFull(resp.Body, buf); err != nil {
		t.Fatal(err)
	}
	stop()
}

func onlyRecord(t *testing.T, st *usageStore) store.AgentModelUsage {
	t.Helper()
	eventually(t, func() bool { got, _ := st.snapshot(); return len(got) > 0 })
	time.Sleep(50 * time.Millisecond) // a second record would follow at once
	got, _ := st.snapshot()
	if len(got) != 1 {
		t.Fatalf("recorded %d exchanges, want 1: %+v", len(got), got)
	}
	return got[0]
}

func quick(b *modelproxy.Broker) { modelproxy.StoppedTimings(30*time.Millisecond, time.Millisecond)(b) }

// Usage that arrives shortly after the client left is recorded as reported.
func TestStoppedExchangeRecordsTheUsageThatStillArrives(t *testing.T) {
	for _, route := range platformRoutes {
		t.Run(route.name, func(t *testing.T) {
			upstream := newHalting(route.head, route.tail)
			proxy, st := platformHarness(t, upstream, modelproxy.StoppedTimings(3*time.Second, time.Millisecond))
			stopAfterHead(t, proxy, st, route)
			time.AfterFunc(50*time.Millisecond, func() { close(upstream.release) })
			u := onlyRecord(t, st)
			if u.OutputTokens != 9000 || u.InputTokens != 1200 || u.CostSource == store.AgentModelCostEstimated || upstream.lookupCount() != 0 {
				t.Fatalf("recorded %+v after %d lookups, want the provider's own usage", u, upstream.lookupCount())
			}
		})
	}
}

// A call stopped before its headers is read on too.
func TestStoppedBeforeHeadersRecordsTheUsageThatStillArrives(t *testing.T) {
	upstream := newHalting(`{"object":"response","usage":{"input_tokens":1200,"output_tokens":9000}}`, "")
	upstream.contentType, upstream.beforeHeaders = "application/json", true
	proxy, st := platformHarness(t, upstream, modelproxy.StoppedTimings(3*time.Second, time.Millisecond))
	req, stop := start(t, proxy, st, museRoute)
	go func() {
		<-upstream.arrived
		stop()
		time.Sleep(50 * time.Millisecond)
		close(upstream.release)
	}()
	if _, err := proxy.Client().Do(req); !errors.Is(err, context.Canceled) {
		t.Fatalf("client error = %v, want its own cancellation", err)
	}
	if u := onlyRecord(t, st); u.OutputTokens != 9000 || u.CostSource != store.AgentModelCostComputed {
		t.Fatalf("recorded %+v", u)
	}
}

// Without the closing usage the cost OpenRouter reports for the exchange is
// recorded, once, however many reads it takes, and is not an estimate.
func TestStoppedExchangeRecordsTheLookedUpCostOnce(t *testing.T) {
	settled := func(id string) string {
		return `{"data":{"id":"` + id + `","total_cost":0.001,"native_tokens_prompt":2000,"native_tokens_completion":70,"native_tokens_cached":800}}`
	}
	for _, c := range []struct {
		name, header, id string
		route            platformRoute
	}{
		{"id from the header", "gen-header", "gen-header", claudeRoute},
		{"id from the stream", "", "gen-body", deepseekRoute},
	} {
		t.Run(c.name, func(t *testing.T) {
			upstream := newHalting(c.route.head, c.route.tail)
			upstream.generationID = c.header
			// Not there yet, then not settled yet, then settled.
			upstream.generations = []string{"", strings.Replace(settled(c.id), "0.001", "0", 1), settled(c.id)}
			proxy, st := platformHarness(t, upstream, quick)
			stopAfterHead(t, proxy, st, c.route)
			u := onlyRecord(t, st)
			if u.CostSource != store.AgentModelCostReported || u.UpstreamCostMicroUSD != 1000 || u.PriceMicroUSD != 1300 ||
				u.OutputTokens != 70 || u.InputTokens != 1200 || u.CacheReadTokens != 800 {
				t.Fatalf("recorded %+v", u)
			}
			last := upstream.lookups[len(upstream.lookups)-1]
			if upstream.lookupCount() != 3 || last.URL.String() != "https://openrouter.ai/api/v1/generation?id="+c.id ||
				last.Header.Get("Authorization") != "Bearer "+platformKey {
				t.Fatalf("%d lookups, last %s", upstream.lookupCount(), last.URL)
			}
		})
	}
}

// When no cost can be read, one record marked as an estimate counts the text
// that was relayed and nothing else: no framing, no image, no uncached prompt.
func TestStoppedExchangeIsEstimatedFromTheRelayedText(t *testing.T) {
	for _, c := range []struct {
		route                platformRoute
		input, cached        int64
		wantSource           string
		upstreamCostMicroUSD int64
	}{
		// The harness has no OpenRouter price table, so these two are unpriced.
		{claudeRoute, 1200, 800, store.AgentModelCostUnpriced, 0},
		{deepseekRoute, 0, 8, store.AgentModelCostUnpriced, 0},
		// 8 × $0.002/M + 8 × $0.35/M = 2.8 µUSD.
		{museRoute, 0, 8, store.AgentModelCostEstimated, 3},
	} {
		t.Run(c.route.name, func(t *testing.T) {
			upstream := newHalting(c.route.head, c.route.tail)
			proxy, st := platformHarness(t, upstream, quick)
			stopAfterHead(t, proxy, st, c.route)
			u := onlyRecord(t, st)
			if u.InputTokens != c.input || u.CacheReadTokens != c.cached || u.OutputTokens != 8 ||
				u.CostSource != c.wantSource || u.UpstreamCostMicroUSD != c.upstreamCostMicroUSD {
				t.Fatalf("recorded %+v", u)
			}
		})
	}
}

// An upstream that never ends is canceled at the bound, which frees the slot
// the stopped exchange held until then.
func TestStoppedExchangeHoldsItsSlotOnlyForTheBound(t *testing.T) {
	const drain = 300 * time.Millisecond
	upstream := newHalting(museRoute.head, "")
	limits := sshgateway.NewSessionLimiter(1, 1)
	proxy, st := platformHarness(t, upstream, modelproxy.StoppedTimings(drain, time.Millisecond), func(b *modelproxy.Broker) { b.Limits = limits })
	stopAfterHead(t, proxy, st, museRoute)
	time.Sleep(drain / 3)
	if ok, _ := limits.Acquire("other"); ok {
		t.Fatal("the slot was free while the exchange was still read")
	}
	select {
	case <-upstream.canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("the upstream request outlived the bound")
	}
	eventually(t, func() bool { ok, _ := limits.Acquire("other"); return ok })
}

// A provider that breaks off or reports an error did not get stopped: nothing
// is estimated or looked up, whether the client is still there or left
// because of it.
func TestProviderFailureIsNotAStoppedExchange(t *testing.T) {
	for _, c := range []struct {
		name, tail string
		err        error
	}{
		{"broken stream", "", errors.New("connection reset")},
		{"stream ends without usage", "", nil},
		{"error event", `data: {"type":"response.failed","response":{"error":{"code":"server_error"}}}` + "\n\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			upstream := newHalting(museRoute.head, c.tail)
			upstream.tailErr = c.err
			close(upstream.release)
			proxy, st := platformHarness(t, upstream, quick)
			req, _ := start(t, proxy, st, museRoute)
			resp, err := proxy.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			time.Sleep(100 * time.Millisecond)
			if got, _ := st.snapshot(); len(got) != 0 {
				t.Fatalf("recorded %+v for a provider failure", got)
			}
		})
	}
	t.Run("chat stream ends after an error chunk", func(t *testing.T) {
		upstream := newHalting(deepseekRoute.head+`data: {"object":"chat.completion.chunk","choices":[],"error":{"code":502,"message":"provider error"}}`+"\n\n", "data: [DONE]\n\n")
		close(upstream.release)
		proxy, st := platformHarness(t, upstream, quick)
		req, _ := start(t, proxy, st, deepseekRoute)
		resp, err := proxy.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		time.Sleep(100 * time.Millisecond)
		if got, _ := st.snapshot(); len(got) != 0 || upstream.lookupCount() != 0 {
			t.Fatalf("recorded %+v after %d lookups for a provider failure", got, upstream.lookupCount())
		}
	})
	t.Run("client leaves after the error event", func(t *testing.T) {
		route := museRoute
		route.head += `data: {"type":"error","code":"server_error"}` + "\n\n"
		upstream := newHalting(route.head, "")
		proxy, st := platformHarness(t, upstream, quick)
		stopAfterHead(t, proxy, st, route)
		<-upstream.canceled
		time.Sleep(100 * time.Millisecond)
		if got, _ := st.snapshot(); len(got) != 0 {
			t.Fatalf("recorded %+v for a provider failure", got)
		}
	})
}

// A response the provider completed without usage the meter could read is
// charged like a stopped one: at OpenRouter's cost of the generation, else as
// an estimate of the text that crossed the relay. A usage it can read beside
// a null one is recorded as reported.
func TestCompletedExchangeWithoutUsageIsSettled(t *testing.T) {
	looked := `{"data":{"id":"gen-body","total_cost":0.001,"native_tokens_prompt":2000,"native_tokens_completion":70,"native_tokens_cached":800}}`
	echo := `"tools":[{"type":"function","parameters":{"type":"object","default":{"usage":null}}}]`
	musePrompt := museRoute.head + `data: {"type":"response.completed","response":{"instructions":"` + strings.Repeat("x", 9<<20) + `","usage":{"input_tokens":1200,"output_tokens":9000}}}` + "\n\n"
	for _, c := range []struct {
		name               string
		route              platformRoute
		head, tail, json   string
		generations        []string
		source             string
		input, cached, out int64
	}{
		{name: "chat stream without a usage chunk", route: deepseekRoute, tail: "data: [DONE]\n\n", generations: []string{looked},
			source: store.AgentModelCostReported, input: 1200, cached: 800, out: 70},
		{name: "chat stream without a usage chunk or a cost to read", route: deepseekRoute, tail: "data: [DONE]\n\n",
			source: store.AgentModelCostUnpriced, cached: 8, out: 8},
		{name: "messages stream without its closing usage", route: claudeRoute, tail: `data: {"type":"message_stop"}` + "\n\n",
			source: store.AgentModelCostUnpriced, input: 1200, cached: 800, out: 8},
		{name: "responses stream completed with only a null usage echoed", route: museRoute, tail: `data: {"type":"response.completed","response":{` + echo + `}}` + "\n\n",
			source: store.AgentModelCostEstimated, cached: 8, out: 8},
		{name: "responses stream whose completed line is too long to read", route: museRoute, head: musePrompt,
			source: store.AgentModelCostEstimated, cached: 8, out: 8},
		{name: "responses JSON body without usage", route: museRoute, json: `{"object":"response","output":[{"content":[{"type":"output_text","text":"` + answer + `"}]}]}`,
			source: store.AgentModelCostEstimated, cached: 8, out: 8},
		{name: "responses stream with its usage beside a null one", route: museRoute,
			tail:   `data: {"type":"response.completed","response":{` + echo + `,"usage":{"input_tokens":1200,"output_tokens":9000}}}` + "\n\n",
			source: store.AgentModelCostComputed, input: 1200, out: 9000},
	} {
		t.Run(c.name, func(t *testing.T) {
			upstream := newHalting(cmp.Or(c.head, c.route.head), c.tail)
			if c.json != "" {
				upstream.contentType, upstream.head = "application/json", c.json
			}
			upstream.generations = c.generations
			close(upstream.release)
			proxy, st := platformHarness(t, upstream, quick)
			req, _ := start(t, proxy, st, c.route)
			resp, err := proxy.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			relayed, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if want := upstream.head + upstream.tail; string(relayed) != want {
				t.Fatalf("relayed %d bytes, want the provider's %d", len(relayed), len(want))
			}
			u := onlyRecord(t, st)
			if u.CostSource != c.source || u.InputTokens != c.input || u.CacheReadTokens != c.cached || u.OutputTokens != c.out {
				t.Fatalf("recorded %+v", u)
			}
		})
	}
}

// A provider failure that arrives after the client left is not reported
// against the session: a stopped turn did not fail.
func TestStoppedExchangeReportsNoProviderFailure(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		upstream := newHalting("{}", "")
		upstream.beforeHeaders, upstream.status = true, status
		var reports atomic.Int64
		proxy, st := platformHarness(t, upstream, modelproxy.StoppedTimings(3*time.Second, time.Millisecond), func(b *modelproxy.Broker) {
			b.API.HTTP = &http.Client{Transport: failureCounter{inner: b.API.HTTP.Transport, count: &reports}}
		})
		req, stop := start(t, proxy, st, claudeRoute)
		go func() { <-upstream.arrived; stop(); time.Sleep(50 * time.Millisecond); close(upstream.release) }()
		if resp, err := proxy.Client().Do(req); err == nil {
			resp.Body.Close()
			t.Fatalf("%d: the client was answered", status)
		}
		time.Sleep(200 * time.Millisecond)
		if n := reports.Load(); n != 0 {
			t.Fatalf("%d after the client left was reported %d times", status, n)
		}
	}
}

// failureCounter counts the calls to bex-api that report a failed exchange.
type failureCounter struct {
	inner http.RoundTripper
	count *atomic.Int64
}

func (f failureCounter) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasPrefix(r.URL.Path, agentsession.InternalModelAuthFailurePath) {
		f.count.Add(1)
	}
	return f.inner.RoundTrip(r)
}

// A workspace's own key is the tenant's own spend: its exchange ends with its
// client, and nothing is recorded.
func TestStoppedByoExchangeEndsWithItsClient(t *testing.T) {
	upstream := newHalting(claudeRoute.head, claudeRoute.tail)
	_, st := platformHarness(t, upstream)
	minter := &agentsession.ModelMinter{
		Keys:     fakeKV{data: map[string]map[string]string{agentsession.ModelKeySecretPath("tea-a"): {agentsession.ModelKeyField: "sk-ant-api03-REAL"}}},
		Sessions: &fakeStore{session: liveSession("https://api.anthropic.com/v1")},
	}
	api := httptest.NewServer(&agentsession.ModelHandler{Secret: secret, Minter: minter})
	t.Cleanup(api.Close)
	broker := &modelproxy.Broker{
		Pods: fakePods{pod: sandboxPod("ags-one")},
		API:  &agentsession.ModelClient{URL: api.URL + agentsession.InternalModelMintPath, Secret: secret, HTTP: api.Client()},
		HTTP: &http.Client{Transport: upstream},
	}
	modelproxy.StoppedTimings(6*time.Second, time.Millisecond)(broker)
	proxy := httptest.NewServer(broker.Handler())
	t.Cleanup(proxy.Close)
	_ = agentsession.EnablePlatformModelRoute("", "", "", "")
	stopAfterHead(t, proxy, st, claudeRoute)
	select {
	case <-upstream.canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("a BYO exchange was read on after its client left")
	}
	time.Sleep(50 * time.Millisecond)
	if got, _ := st.snapshot(); len(got) != 0 {
		t.Fatalf("recorded %+v for a BYO exchange", got)
	}
}
