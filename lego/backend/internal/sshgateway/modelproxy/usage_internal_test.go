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

package modelproxy

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// The tee sees the stream in whatever chunks the upstream produced; usage
// must come out the same when every byte arrives on its own.
func TestUsageMeterSurvivesByteAtATimeSSE(t *testing.T) {
	stream := `data: {"type":"message_start","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":4}}}` + "\r\n\r\n" +
		`data: {"type":"message_delta","usage":{"output_tokens":7,"cache_creation_input_tokens":3}}` + "\n\n"
	m := newUsageMeter("text/event-stream; charset=utf-8")
	for i := range len(stream) {
		if n, err := m.Write([]byte{stream[i]}); n != 1 || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	tokens, cost, ok := m.result()
	if !ok || tokens != [4]int64{10, 7, 4, 3} {
		t.Fatalf("tokens = %v ok=%v", tokens, ok)
	}
	if cost != nil {
		t.Fatalf("cost = %v, want nil when the stream reports none", *cost)
	}
}

// OpenRouter reports its cost on the stream's message_delta usage;
// message_start carries none.
func TestUsageMeterReadsSSECostFromMessageDelta(t *testing.T) {
	m := newUsageMeter("text/event-stream")
	_, _ = m.Write([]byte(`data: {"type":"message_start","message":{"usage":{"input_tokens":10}}}` + "\n\n" +
		`data: {"type":"message_delta","usage":{"output_tokens":7,"cost":1.415e-05,"is_byok":false}}` + "\n\n"))
	tokens, cost, ok := m.result()
	if !ok || tokens != [4]int64{10, 7, 0, 0} || cost == nil || *cost != 1.415e-05 {
		t.Fatalf("tokens = %v cost = %v ok=%v, want cost 1.415e-05", tokens, cost, ok)
	}
}

// A non-streaming response carries cost as top-level usage.cost; a negative
// cost is ignored like a negative count.
func TestUsageMeterReadsJSONCost(t *testing.T) {
	m := newUsageMeter("application/json")
	_, _ = m.Write([]byte(`{"id":"x","usage":{"input_tokens":3,"output_tokens":5,"cost":0.001,"cost_details":{"upstream_inference_cost":0.001},"is_byok":false}}`))
	if _, cost, ok := m.result(); !ok || cost == nil || *cost != 0.001 {
		t.Fatalf("cost = %v ok=%v, want 0.001", cost, ok)
	}
	n := newUsageMeter("application/json")
	_, _ = n.Write([]byte(`{"usage":{"input_tokens":3,"output_tokens":5,"cost":-1}}`))
	if _, cost, ok := n.result(); !ok || cost != nil {
		t.Fatalf("negative cost = %v ok=%v, want nil", cost, ok)
	}
}

// An exchange the provider completed is charged whether or not the meter read
// its usage: without it, it is settled like a stopped one. One the provider
// broke off or failed is not (ADR091 D2.4).
func TestUsageMeterSettlesWhatTheProviderCompleted(t *testing.T) {
	const (
		sse      = "text/event-stream"
		jsonType = "application/json"
	)
	overlong := "data: " + strings.Repeat("x", maxMeteredSSELine+10) + "\n\n"
	for _, c := range []struct {
		name, contentType, body string
		usage, settles          bool
	}{
		{"chat stream with its usage chunk", sse, `data: {"object":"chat.completion.chunk","choices":[{"delta":{"content":"hi"}}],"usage":null}` + "\n\n" +
			`data: {"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2}}` + "\n\ndata: [DONE]\n\n", true, false},
		{"chat stream ended without a usage chunk", sse, `data: {"object":"chat.completion.chunk","choices":[{"delta":{"content":"hi"}}],"usage":null}` + "\n\ndata: [DONE]\n\n", false, true},
		{"responses stream completed without usage", sse, `data: {"type":"response.completed","response":{"id":"r"}}` + "\n\n", false, true},
		{"responses stream incomplete with a null usage", sse, `data: {"type":"response.incomplete","response":{"usage":null}}` + "\n\n", false, true},
		{"messages stream stopped without its closing usage", sse, `data: {"type":"message_start","message":{"usage":{"input_tokens":10}}}` + "\n\n" +
			`data: {"type":"message_delta","usage":{"output_tokens":null}}` + "\n\n" + `data: {"type":"message_stop"}` + "\n\n", true, true},
		{"a line too long to read, then the usage", sse, overlong + `data: {"type":"message_delta","usage":{"output_tokens":2}}` + "\n\n", true, false},
		{"a line too long to read, then the end", sse, `data: {"type":"response.output_text.delta","delta":"hi"}` + "\n\n" + overlong, false, true},
		{"stream the provider broke off", sse, `data: {"type":"response.output_text.delta","delta":"hi"}` + "\n\n", false, false},
		{"chat stream with an error chunk", sse, `data: {"object":"chat.completion.chunk","choices":[],"error":{"code":502}}` + "\n\ndata: [DONE]\n\n", false, false},
		{"responses stream that failed", sse, `data: {"type":"response.failed","response":{"usage":null}}` + "\n\n", false, false},
		{"JSON body with its usage", jsonType, `{"object":"response","usage":{"input_tokens":5,"output_tokens":2}}`, true, false},
		{"JSON body without usage", jsonType, `{"object":"chat.completion","choices":[{"message":{"content":"hi"}}]}`, false, true},
		{"JSON body with an empty usage", jsonType, `{"type":"message","usage":{}}`, false, true},
		{"JSON body too long to read", jsonType, `{"content":"` + strings.Repeat("x", maxMeteredJSONBytes) + `"}`, false, true},
		{"JSON body cut short", jsonType, `{"object":"response","output":[`, false, false},
		{"JSON error body", jsonType, `{"error":{"message":"overloaded"}}`, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newUsageMeter(c.contentType)
			if n, _ := m.Write([]byte(c.body)); n != len(c.body) {
				t.Fatalf("Write reported %d of %d bytes", n, len(c.body))
			}
			if _, _, ok := m.result(); ok != c.usage || m.settles(false) != c.settles {
				t.Fatalf("usage=%v settles=%v, want %v and %v", ok, m.settles(false), c.usage, c.settles)
			}
		})
	}
}

// A usage object is read on a line that also carries a null usage, such as a
// response.completed that repeats a schema of the request; a line whose only
// usage is null, such as response.created, is not decoded.
func TestUsageMeterReadsUsageBesideANullOne(t *testing.T) {
	echoed := `data: {"type":"response.completed","response":{"tools":[{"type":"function","parameters":{"type":"object","default":{"usage":null}}}],` +
		`"text":{"format":{"type":"json_schema","schema":{"properties":{"usage":null}}}},"usage":{"input_tokens":120,"output_tokens":9}}}` + "\n\n"
	m := newUsageMeter("text/event-stream")
	_, _ = m.Write([]byte(echoed))
	if tokens, _, ok := m.result(); !ok || !m.final || tokens != [4]int64{120, 9, 0, 0} {
		t.Fatalf("tokens = %v ok=%v final=%v, want the usage beside the echoed null", tokens, ok, m.final)
	}
	for _, c := range []struct {
		data string
		want bool
	}{
		{`{"type":"response.created","response":{"id":"r","usage":null}}`, false},
		{`{"type":"response.in_progress","response":{"tools":[{"default":{"usage":null}}],"usage":null}}`, false},
		{`{"type":"response.output_text.delta","delta":"\"usage\":{\"input_tokens\":1}"}`, false},
		{`{"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":1}}`, true},
		{strings.TrimPrefix(strings.TrimSpace(echoed), "data: "), true},
	} {
		if got := carriesUsage([]byte(c.data)); got != c.want {
			t.Errorf("carriesUsage(%s) = %v, want %v", c.data, got, c.want)
		}
	}
}

// A platform-route Chat Completions stream asks for its usage. The client's
// other bytes and stream options stay as they were, and a request that does
// not stream is left alone.
func TestStreamUsageIsRequested(t *testing.T) {
	const model = `"model":"m","messages":[{"role":"user","content":"stream_options"}]`
	for _, c := range []struct{ body, want string }{
		{`{` + model + `,"stream":true}`, `{` + model + `,"stream":true,"stream_options":{"include_usage":true}}`},
		{"{" + model + ",\n \"stream\" : true }\n", `{` + model + ",\n \"stream\" : true ,\"stream_options\":{\"include_usage\":true}}"},
		{`{` + model + `,"stream":true,"stream_options":{"include_usage":false}}`, `{` + model + `,"stream":true,"stream_options":{"include_usage":true}}`},
		{`{"stream_options": {"include_obfuscation":false} ,` + model + `,"stream":true}`, `{"stream_options": {"include_obfuscation":false,"include_usage":true} ,` + model + `,"stream":true}`},
		{`{` + model + `,"stream":true,"stream_options":null}`, `{` + model + `,"stream":true,"stream_options":{"include_usage":true}}`},
		{`{` + model + `,"stream":true,"stream_options":"none"}`, `{` + model + `,"stream":true,"stream_options":{"include_usage":true}}`},
		{`{"stream_options":{"include_usage":false},` + model + `,"stream":true,"stream_options":{}}`, `{"stream_options":{"include_usage":true},` + model + `,"stream":true,"stream_options":{"include_usage":true}}`},
		{`{` + model + `,"stream":false,"stream_options":{"include_usage":false}}`, `{` + model + `,"stream":false,"stream_options":{"include_usage":false}}`},
		{`{` + model + `}`, `{` + model + `}`},
	} {
		if got := string(withStreamUsage([]byte(c.body))); got != c.want {
			t.Errorf("withStreamUsage(%s)\n = %s\nwant %s", c.body, got, c.want)
		}
	}
}

type flakyUsageAPI struct {
	mu       sync.Mutex
	failures int
	err      error
	calls    []agentsession.ModelUsageReport
}

func (f *flakyUsageAPI) ReportUsage(_ context.Context, rep agentsession.ModelUsageReport) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, rep)
	if len(f.calls) <= f.failures {
		return f.err
	}
	return nil
}

func (f *flakyUsageAPI) snapshot() []agentsession.ModelUsageReport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]agentsession.ModelUsageReport(nil), f.calls...)
}

type notes struct {
	mu  sync.Mutex
	got []string
}

func (n *notes) note(result string) { n.mu.Lock(); n.got = append(n.got, result); n.mu.Unlock() }
func (n *notes) has(result string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, g := range n.got {
		if g == result {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A transient bex-api failure is retried under the SAME request id (so the
// ledger records it once); a refusal is dropped without retrying.
func TestUsageReporterRetriesUnderOneRequestID(t *testing.T) {
	api := &flakyUsageAPI{failures: 2, err: errors.New("agent credential broker unavailable")}
	n := &notes{}
	r := newUsageReporter(api, n.note, time.Millisecond)
	r.enqueue(agentsession.ModelUsageReport{RequestID: "amr-x", SessionID: "ags-one"})
	waitFor(t, func() bool { return n.has("reported") })
	calls := api.snapshot()
	if len(calls) != 3 || calls[0].RequestID != "amr-x" || calls[2].RequestID != "amr-x" || !n.has("retried") {
		t.Fatalf("calls = %+v notes = %v", calls, n.got)
	}

	refused := &flakyUsageAPI{failures: usageReportAttempts, err: agentsession.ErrForbidden}
	n2 := &notes{}
	r2 := newUsageReporter(refused, n2.note, time.Millisecond)
	r2.enqueue(agentsession.ModelUsageReport{RequestID: "amr-y"})
	waitFor(t, func() bool { return n2.has("dropped_failed") })
	if got := len(refused.snapshot()); got != 1 {
		t.Fatalf("a refusal was retried %d times", got)
	}
}

func TestUsageReporterDropsWhenTheQueueIsFull(t *testing.T) {
	n := &notes{}
	r := &usageReporter{note: n.note, queue: make(chan agentsession.ModelUsageReport)} // no worker, no buffer
	r.enqueue(agentsession.ModelUsageReport{RequestID: "amr-z"})
	if !n.has("dropped_queue_full") {
		t.Fatal("a full queue must drop loudly, never block the relay")
	}
}

// Meta's Responses API (ADR108) reports usage once, on the terminal event of
// a stream or as the response's usage; input_tokens includes the cached
// tokens, which the meter records as cache reads.
func TestUsageMeterReadsResponsesUsage(t *testing.T) {
	m := newUsageMeter("text/event-stream")
	_, _ = m.Write([]byte(`data: {"type":"response.created","response":{"usage":null}}` + "\n\n" +
		`data: {"type":"response.output_text.delta","delta":"usage is not here"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"object":"response","usage":{"input_tokens":120,"output_tokens":9,"input_tokens_details":{"cached_tokens":100}}}}` + "\n\n"))
	tokens, cost, ok := m.result()
	if !ok || tokens != [4]int64{20, 9, 100, 0} || cost != nil {
		t.Fatalf("stream tokens = %v cost = %v ok=%v, want [20 9 100 0] with no cost", tokens, cost, ok)
	}
	j := newUsageMeter("application/json")
	_, _ = j.Write([]byte(`{"object":"response","usage":{"input_tokens":5,"output_tokens":2}}`))
	if tokens, _, ok := j.result(); !ok || tokens != [4]int64{5, 2, 0, 0} {
		t.Fatalf("json tokens = %v ok=%v, want [5 2 0 0]", tokens, ok)
	}
	// A cached count above the input total is clamped, never negative input.
	c := newUsageMeter("text/event-stream")
	_, _ = c.Write([]byte(`data: {"type":"response.completed","response":{"usage":{"input_tokens":3,"output_tokens":1,"input_tokens_details":{"cached_tokens":9}}}}` + "\n\n"))
	if tokens, _, ok := c.result(); !ok || tokens != [4]int64{0, 1, 3, 0} {
		t.Fatalf("clamped tokens = %v ok=%v, want [0 1 3 0]", tokens, ok)
	}
}

// A Chat Completions stream (OpenRouter, ADR114) carries "usage":null on its
// content chunks and the exchange's usage and cost on its final chunk;
// prompt_tokens includes the cached and cache-written tokens it details.
func TestUsageMeterReadsChatCompletionsUsage(t *testing.T) {
	m := newUsageMeter("text/event-stream")
	_, _ = m.Write([]byte(`data: {"id":"gen-1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"the word \"usage\""}}],"usage":null}` + "\n\n" +
		": OPENROUTER PROCESSING\n\n" +
		`data: {"id":"gen-1","object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":20,"total_tokens":1020,"cost":0.0001,"prompt_tokens_details":{"cached_tokens":600,"cache_write_tokens":100}}}` + "\n\n" +
		"data: [DONE]\n\n"))
	tokens, cost, ok := m.result()
	if !ok || tokens != [4]int64{300, 20, 600, 100} || cost == nil || *cost != 0.0001 {
		t.Fatalf("tokens = %v cost = %v ok=%v", tokens, cost, ok)
	}
	n := newUsageMeter("application/json")
	_, _ = n.Write([]byte(`{"id":"gen-2","object":"chat.completion","choices":[],"usage":{"prompt_tokens":50,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":80}}}`))
	if tokens, _, ok := n.result(); !ok || tokens != [4]int64{0, 5, 50, 0} {
		t.Fatalf("JSON tokens = %v ok=%v, want the cached count clamped to the prompt", tokens, ok)
	}
}
