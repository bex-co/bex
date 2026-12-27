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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"time"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// Platform-route metering (w10/m14 t003) and data policy (t006). Only an
// exchange whose mint carried PinnedModel — the platform-owned key — is
// metered; workspace BYO keys are the tenant's own spend and are never read.

// platformDataPolicy is the OpenRouter provider-routing object the gateway
// merges into every platform-route request: route only to providers
// that do not store prompts non-transiently or train on them. Verified live
// on 2026-10-27: https://openrouter.ai/api/v1/messages validates
// provider.data_collection (a bad value is a 400 naming the field) and
// serves the pinned model with "deny".
const platformDataPolicy = `"provider":{"data_collection":"deny"}`

// withPlatformDataPolicy appends platformDataPolicy as the last member of
// body, a JSON object pinnedModelRequest has already accepted (so it carries
// no client "provider" to conflict with).
func withPlatformDataPolicy(body []byte) []byte {
	return withMember(body, platformDataPolicy)
}

// withMember appends member as the last member of body, a JSON object
// pinnedModelRequest has accepted (so it is one object and carries a "model"
// member). The client's own bytes are kept verbatim ahead of it.
func withMember(body []byte, member string) []byte {
	trimmed := bytes.TrimRight(body, " \t\r\n")
	out := make([]byte, 0, len(trimmed)+len(member)+1)
	out = append(out, trimmed[:len(trimmed)-1]...)
	out = append(out, ',')
	out = append(out, member...)
	return append(out, '}')
}

// withStreamUsage asks a Chat Completions stream for its usage, so that the
// provider closes it with a usage chunk: when body, a JSON object
// pinnedModelRequest has accepted, sets stream to true, every stream_options
// member it carries gets include_usage true, and one is appended when it
// carries none. Its other bytes are kept verbatim, and the client's other
// stream options are kept.
func withStreamUsage(body []byte) []byte {
	var (
		streaming bool
		options   [][2]int64 // the byte span of each stream_options value
	)
	decoder := json.NewDecoder(bytes.NewReader(body))
	if _, err := decoder.Token(); err != nil {
		return body
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return body
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return body
		}
		end := decoder.InputOffset()
		switch token {
		case "stream":
			streaming = streaming || string(value) == "true"
		case "stream_options":
			options = append(options, [2]int64{end - int64(len(value)), end})
		}
	}
	if !streaming {
		return body
	}
	if len(options) == 0 {
		return withMember(body, `"stream_options":{"include_usage":true}`)
	}
	out := make([]byte, 0, len(body)+len(options)*len(`{"include_usage":true}`))
	next := int64(0)
	for _, span := range options {
		out = append(out, body[next:span[0]]...)
		out = append(out, includingUsage(body[span[0]:span[1]])...)
		next = span[1]
	}
	return append(out, body[next:]...)
}

// includingUsage is a stream_options value with include_usage set to true.
// A value that is not an object is replaced.
func includingUsage(raw []byte) []byte {
	var options map[string]json.RawMessage
	if json.Unmarshal(raw, &options) != nil || options == nil {
		options = map[string]json.RawMessage{}
	}
	options["include_usage"] = json.RawMessage("true")
	out, _ := json.Marshal(options)
	return out
}

const (
	// maxMeteredJSONBytes bounds the copy of a non-streaming response kept for
	// its usage object; a Messages response is far smaller. Past it the
	// exchange is relayed unchanged and settled without its usage.
	maxMeteredJSONBytes = 8 << 20
	// maxMeteredSSELine bounds one buffered SSE line; a longer line is
	// skipped, and an exchange that loses its usage with it is settled
	// without it. Anthropic usage rides on small message_start / message_delta
	// events, but a Responses stream reports it on response.completed, which
	// carries the whole response, so the bound matches a JSON body's.
	maxMeteredSSELine = maxMeteredJSONBytes
)

// anthropicUsage is the Messages API usage object. Pointers, because
// OpenRouter sends null for absent cache counts and a message_delta carries
// only the counts that changed. Cost is OpenRouter's own USD cost of the
// exchange (ADR091 D2.1): returned by default on /api/v1/messages, top-level
// usage.cost on a JSON response and on the message_delta event of a stream.
type anthropicUsage struct {
	InputTokens              *int64   `json:"input_tokens"`
	OutputTokens             *int64   `json:"output_tokens"`
	CacheCreationInputTokens *int64   `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     *int64   `json:"cache_read_input_tokens"`
	Cost                     *float64 `json:"cost"`
}

// responsesUsage is the Responses API usage object (Meta's API, ADR108):
// input_tokens includes the cached prompt tokens it details.
type responsesUsage struct {
	InputTokens        *int64 `json:"input_tokens"`
	OutputTokens       *int64 `json:"output_tokens"`
	InputTokensDetails *struct {
		CachedTokens *int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
}

// anthropic maps a Responses usage onto the meter's Messages shape: uncached
// input, output and cache reads.
func (u *responsesUsage) anthropic() *anthropicUsage {
	if u == nil {
		return nil
	}
	out := &anthropicUsage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	if d := u.InputTokensDetails; d != nil && d.CachedTokens != nil && u.InputTokens != nil {
		cached := min(*d.CachedTokens, *u.InputTokens)
		uncached := *u.InputTokens - cached
		out.InputTokens, out.CacheReadInputTokens = &uncached, &cached
	}
	return out
}

// chatUsage is the Chat Completions usage object (OpenRouter's
// OpenAI-compatible API, which DeepSeek Harness speaks, ADR114):
// prompt_tokens includes the cached and cache-written prompt tokens it
// details, and cost is OpenRouter's USD cost of the exchange, on the final
// chunk of a stream.
type chatUsage struct {
	PromptTokens        *int64 `json:"prompt_tokens"`
	CompletionTokens    *int64 `json:"completion_tokens"`
	PromptTokensDetails *struct {
		CachedTokens     *int64 `json:"cached_tokens"`
		CacheWriteTokens *int64 `json:"cache_write_tokens"`
	} `json:"prompt_tokens_details"`
	Cost *float64 `json:"cost"`
}

// anthropic maps a Chat Completions usage onto the meter's Messages shape:
// uncached input, output, cache reads and cache writes.
func (u *chatUsage) anthropic() *anthropicUsage {
	if u == nil {
		return nil
	}
	out := &anthropicUsage{InputTokens: u.PromptTokens, OutputTokens: u.CompletionTokens, Cost: u.Cost}
	if d := u.PromptTokensDetails; d != nil && u.PromptTokens != nil {
		prompt := *u.PromptTokens
		read := min(max(ptr.Deref(d.CachedTokens, 0), 0), prompt)
		write := min(max(ptr.Deref(d.CacheWriteTokens, 0), 0), prompt-read)
		uncached := prompt - read - write
		out.InputTokens, out.CacheReadInputTokens, out.CacheCreationInputTokens = &uncached, &read, &write
	}
	return out
}

// decodeUsage reads a raw usage object in the shape its response object
// names: Responses, Chat Completions, or else Anthropic's Messages shape (a
// message_delta event names none). Nil when it does not decode.
func decodeUsage(object string, raw json.RawMessage) *anthropicUsage {
	switch object {
	case "response":
		var usage *responsesUsage
		if json.Unmarshal(raw, &usage) == nil {
			return usage.anthropic()
		}
	case "chat.completion", "chat.completion.chunk":
		var usage *chatUsage
		if json.Unmarshal(raw, &usage) == nil {
			return usage.anthropic()
		}
	default:
		var usage *anthropicUsage
		if json.Unmarshal(raw, &usage) == nil {
			return usage
		}
	}
	return nil
}

// usageMeter is the tee side of a relayed platform-route response: it reads
// the bytes the client is being sent, never delays or alters them, and
// extracts the Anthropic, Responses or Chat Completions usage. Write never
// fails, so a parse problem can never break the relay.
type usageMeter struct {
	sse      bool
	jsonBuf  bytes.Buffer
	line     []byte
	skipping bool
	seen     bool
	tokens   [4]int64 // input, output, cache read, cache write
	cost     *float64 // last reported non-negative usage.cost, USD
	// final is set once the exchange's closing usage was read, failed once the
	// provider reported an error, ended once the provider completed the
	// response (its closing event, [DONE], or a whole JSON body), and dropped
	// once the meter skipped bytes too long to hold. generation and output
	// serve settling an exchange that ends before final (stopped.go).
	final, failed, ended, dropped bool
	generation                    string
	output                        textCount
}

func newUsageMeter(contentType string) *usageMeter {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	return &usageMeter{sse: mediaType == "text/event-stream"}
}

func (m *usageMeter) Write(p []byte) (int, error) {
	n := len(p)
	if !m.sse {
		// The copy stops at the first chunk past the bound, so what it holds
		// is always the body's beginning.
		if m.dropped || m.jsonBuf.Len()+len(p) > maxMeteredJSONBytes {
			m.dropped = true
		} else {
			m.jsonBuf.Write(p)
		}
		return n, nil
	}
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		chunk := p
		if i >= 0 {
			chunk = p[:i]
		}
		if !m.skipping {
			if len(m.line)+len(chunk) > maxMeteredSSELine {
				m.skipping, m.dropped, m.line = true, true, m.line[:0]
			} else {
				m.line = append(m.line, chunk...)
			}
		}
		if i < 0 {
			break
		}
		if !m.skipping {
			m.sseLine(bytes.TrimRight(m.line, "\r"))
		}
		m.line, m.skipping = m.line[:0], false
		p = p[i+1:]
	}
	return n, nil
}

var (
	usageMarker     = []byte(`"usage"`)
	nullUsageMarker = []byte(`"usage":null`)
	// doneMarker is the data of a Chat Completions stream's last event.
	doneMarker = []byte("[DONE]")
)

// carriesUsage reports whether an event's data names a usage member that is
// not null. response.created / in_progress carry "usage":null on the whole
// response object: nothing to read, so they are not decoded. A null usage
// elsewhere on the line, such as inside a schema the response repeats, does
// not hide a usage object beside it.
func carriesUsage(data []byte) bool {
	return bytes.Count(data, usageMarker) > bytes.Count(data, nullUsageMarker)
}

// sseLine handles one complete SSE line: the text it adds, then its usage.
func (m *usageMeter) sseLine(line []byte) {
	data, ok := bytes.CutPrefix(line, []byte("data:"))
	if !ok {
		return
	}
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, doneMarker) {
		m.ended = true
		return
	}
	var delta streamDelta
	if json.Unmarshal(data, &delta) == nil {
		delta.addText(&m.output)
		m.failed = m.failed || delta.failed()
		m.ended = m.ended || delta.ended()
		if m.generation == "" {
			m.generation = cmp.Or(delta.Message.ID, delta.ID)
		}
	}
	if !carriesUsage(data) {
		return
	}
	var event struct {
		Type    string `json:"type"`
		Object  string `json:"object"`
		Message struct {
			Usage *anthropicUsage `json:"usage"`
		} `json:"message"`
		Usage    json.RawMessage `json:"usage"`
		Response struct {
			Usage *responsesUsage `json:"usage"`
		} `json:"response"`
	}
	if json.Unmarshal(data, &event) != nil {
		return
	}
	switch {
	case event.Type == "message_start":
		m.merge(event.Message.Usage)
	case event.Type == "message_delta":
		// Anthropic's message_delta usage is cumulative for the message, so a
		// present count replaces the message_start one.
		m.finish(decodeUsage("", event.Usage))
	case event.Type == "response.completed", event.Type == "response.incomplete", event.Type == "response.failed":
		// A Responses stream reports the whole exchange's usage once, on its
		// terminal event.
		m.finish(event.Response.Usage.anthropic())
	case event.Object == "chat.completion.chunk":
		// A Chat Completions stream reports it once, on its final chunk.
		m.finish(decodeUsage(event.Object, event.Usage))
	}
}

// finish merges the exchange's closing usage. It is final only once it
// carried a count.
func (m *usageMeter) finish(u *anthropicUsage) {
	m.final = m.merge(u) || m.final
}

// merge reads u's counts and cost, and reports whether it carried a count.
func (m *usageMeter) merge(u *anthropicUsage) bool {
	if u == nil {
		return false
	}
	counted := false
	for i, v := range []*int64{u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens} {
		if v != nil && *v >= 0 {
			m.tokens[i] = *v
			counted = true
		}
	}
	m.seen = m.seen || counted
	if u.Cost != nil && *u.Cost >= 0 {
		cost := *u.Cost
		m.cost = &cost
	}
	return counted
}

// outputChars counts the generated text received so far. A JSON body cut short
// counts up to the cut.
func (m *usageMeter) outputChars() int64 {
	if m.sse {
		return m.output.n
	}
	return textChars(m.jsonBuf.Bytes(), answerTextKeys)
}

// result is the exchange's usage once the relay is done; ok is false when
// none was found. cost is the reported USD cost, nil when the provider sent
// none. A JSON body that does not decode was cut short.
func (m *usageMeter) result() (tokens [4]int64, cost *float64, ok bool) {
	if !m.sse && !m.dropped {
		var body struct {
			Object string          `json:"object"`
			Usage  json.RawMessage `json:"usage"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(m.jsonBuf.Bytes(), &body) == nil {
			m.ended = true
			m.failed = present(body.Error)
			m.finish(decodeUsage(body.Object, body.Usage))
		}
	}
	if !m.seen {
		return tokens, nil, false
	}
	return m.tokens, m.cost, true
}

// settles reports whether an exchange that relayed is charged without its
// closing usage (ADR091 D2.4): it was stopped by its client or a bound of the
// gateway, the provider completed it, or the meter skipped part of it. One
// the provider broke off or failed is not.
func (m *usageMeter) settles(stopped bool) bool {
	return !m.final && !m.failed && (stopped || m.ended || m.dropped)
}

// usageAPI is the bex-api usage verb; *agentsession.ModelClient satisfies it.
type usageAPI interface {
	ReportUsage(ctx context.Context, rep agentsession.ModelUsageReport) error
}

const (
	usageQueueSize      = 4096
	usageReportAttempts = 6
	usageReportTimeout  = 10 * time.Second
	usageRetryBaseDelay = time.Second
)

// usageReporter delivers usage reports off the request path: the response
// has already been relayed when a report is queued, so metering can never
// block or fail a model exchange. One worker drains a bounded queue, retrying
// each report with backoff under its fixed request id (bex-api records a
// request id once). A full queue or an exhausted retry drops the report with
// a log line and a metric — the OpenRouter account balance (ADR091 D5) is the
// spend backstop for such a loss.
type usageReporter struct {
	api   usageAPI
	note  func(result string)
	delay time.Duration
	queue chan agentsession.ModelUsageReport
}

func newUsageReporter(api usageAPI, note func(string), delay time.Duration) *usageReporter {
	r := &usageReporter{api: api, note: note, delay: delay, queue: make(chan agentsession.ModelUsageReport, usageQueueSize)}
	go r.run()
	return r
}

func (r *usageReporter) enqueue(rep agentsession.ModelUsageReport) {
	select {
	case r.queue <- rep:
	default:
		r.note("dropped_queue_full")
		log.Printf("agent model proxy: usage report dropped, queue full (session=%s request=%s)", rep.SessionID, rep.RequestID)
	}
}

func (r *usageReporter) run() {
	for rep := range r.queue {
		r.deliver(rep)
	}
}

func (r *usageReporter) deliver(rep agentsession.ModelUsageReport) {
	delay := r.delay
	var err error
	for attempt := 1; attempt <= usageReportAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), usageReportTimeout)
		err = r.api.ReportUsage(ctx, rep)
		cancel()
		if err == nil {
			r.note("reported")
			return
		}
		// A refusal (unknown/cross session, malformed report) will not change
		// on retry.
		if errors.Is(err, agentsession.ErrForbidden) {
			break
		}
		if attempt < usageReportAttempts {
			r.note("retried")
			time.Sleep(delay)
			delay *= 2
		}
	}
	r.note("dropped_failed")
	log.Printf("agent model proxy: usage report dropped (session=%s request=%s): %v", rep.SessionID, rep.RequestID, err)
}
