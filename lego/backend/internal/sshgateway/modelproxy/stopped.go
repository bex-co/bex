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
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// Metering an exchange whose client left before its final usage (ADR091 D2):
// the gateway reads on briefly, then asks OpenRouter what the exchange cost,
// then estimates. An exchange the provider completed without usage the meter
// could read is settled the same way. Each exchange is reported once, after
// that is settled, so a late cost can never add to one already recorded.

const (
	// stoppedDrain is how long a metered exchange is read on after its client
	// left. It keeps its concurrency slot for that time.
	stoppedDrain = 3 * time.Second
	// OpenRouter does not document how soon a generation can be read, so the
	// lookup waits 1, 2, 4, 8 and 16 seconds before its attempts.
	generationLookupAttempts  = 5
	generationLookupBaseDelay = time.Second
	generationLookupTimeout   = 5 * time.Second
	maxGenerationBytes        = 1 << 20
	// maxGenerationLookups bounds the lookups in flight; past it an exchange
	// is estimated at once.
	maxGenerationLookups = 64
	// estimateCharsPerToken is what an estimate counts as one token, on the
	// characters textCount counts. Measured on Muse (2026-12-22), prose runs 4
	// to 7 of them a token and code and other scripts fewer, so an estimate of
	// ordinary text stays below the real count.
	estimateCharsPerToken = 8
)

// outliveClient returns a context for the upstream request that lives at most
// life and ends drain after client does. left starts that bound early, for a
// write failure seen before client is canceled.
func outliveClient(client context.Context, life, drain time.Duration) (ctx context.Context, left, cancel func()) {
	ctx, cancelCtx := context.WithTimeout(context.WithoutCancel(client), life)
	left = sync.OnceFunc(func() { time.AfterFunc(drain, cancelCtx) })
	unwatch := context.AfterFunc(client, left)
	return ctx, left, func() { unwatch(); cancelCtx() }
}

// stoppedExchange is what settling needs of an exchange that ended without its
// final usage.
type stoppedExchange struct {
	report     agentsession.ModelUsageReport // identity, and the usage seen so far
	credential agentsession.ModelMintResponse
	generation string // OpenRouter's id of the exchange, "" when unknown
	prompt     []byte
	output     int64 // characters of generated text received, as textCount counts
}

// settleStopped reports an exchange without its final usage once: at
// OpenRouter's own cost when it can be read, else as an estimate. It never
// blocks the caller.
func (b *Broker) settleStopped(s stoppedExchange) {
	estimate := func() {
		b.Metrics.ModelUsageReport("estimated")
		b.usageReporter().enqueue(s.estimate())
	}
	if s.credential.EndpointHost != agentsession.OpenRouterHost || !generationIDPattern.MatchString(s.generation) {
		estimate()
		return
	}
	if b.lookups.Add(1) > maxGenerationLookups {
		b.lookups.Add(-1)
		estimate()
		return
	}
	go func() {
		defer b.lookups.Add(-1)
		g, err := b.lookUpGeneration(s.credential, s.generation)
		if err != nil {
			log.Printf("agent model proxy: generation lookup failed, estimating (session=%s): %v", s.report.SessionID, err)
			estimate()
			return
		}
		b.Metrics.ModelUsageReport("looked_up")
		b.usageReporter().enqueue(g.settle(s.report))
	}()
}

// estimate fills in the tokens no usage reported from the text that crossed
// the relay. The relay cannot see how much of the prompt was cached, so an
// unreported prompt counts as cached, the lowest it can have cost.
func (s stoppedExchange) estimate() agentsession.ModelUsageReport {
	rep := s.report
	rep.Estimated = true
	if rep.InputTokens+rep.CacheReadTokens+rep.CacheWriteTokens == 0 {
		rep.CacheReadTokens = textChars(s.prompt, promptTextKeys) / estimateCharsPerToken
	}
	rep.OutputTokens = max(rep.OutputTokens, s.output/estimateCharsPerToken)
	return rep
}

var generationIDPattern = regexp.MustCompile(`^gen-[A-Za-z0-9_-]{1,128}$`)

// generation is the part of OpenRouter's GET /api/v1/generation bex reads:
// the exchange's cost and the provider's own token counts, of which the
// prompt count includes the cached one.
type generation struct {
	ID               string   `json:"id"`
	TotalCost        *float64 `json:"total_cost"`
	PromptTokens     int64    `json:"native_tokens_prompt"`
	CompletionTokens int64    `json:"native_tokens_completion"`
	CachedTokens     int64    `json:"native_tokens_cached"`
}

// settle is rep with the generation's cost and counts. Prompt counts the
// stream already reported stay, because they also split out cache writes.
func (g generation) settle(rep agentsession.ModelUsageReport) agentsession.ModelUsageReport {
	rep.UpstreamCostUSD = g.TotalCost
	rep.OutputTokens = max(g.CompletionTokens, 0)
	if rep.InputTokens+rep.CacheReadTokens+rep.CacheWriteTokens == 0 {
		prompt := max(g.PromptTokens, 0)
		rep.CacheReadTokens = min(max(g.CachedTokens, 0), prompt)
		rep.InputTokens = prompt - rep.CacheReadTokens
	}
	return rep
}

// lookUpGeneration reads an exchange's cost, retrying while OpenRouter does
// not have it yet. A zero cost beside generated tokens may not be settled, so
// it is read again and accepted only on the last attempt.
func (b *Broker) lookUpGeneration(credential agentsession.ModelMintResponse, id string) (generation, error) {
	delay := b.lookupDelay
	if delay <= 0 {
		delay = generationLookupBaseDelay
	}
	var (
		unsettled *generation
		err       error
	)
	for range generationLookupAttempts {
		time.Sleep(delay)
		delay *= 2
		var g generation
		if g, err = b.readGeneration(credential, id); err != nil {
			continue
		}
		if *g.TotalCost > 0 || g.CompletionTokens <= 0 {
			return g, nil
		}
		unsettled = &g
	}
	if unsettled != nil {
		return *unsettled, nil
	}
	return generation{}, err
}

func (b *Broker) readGeneration(credential agentsession.ModelMintResponse, id string) (generation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), generationLookupTimeout)
	defer cancel()
	target := url.URL{
		Scheme: "https", Host: credential.EndpointHost, Path: credential.PathPrefix + "/v1/generation",
		RawQuery: url.Values{"id": {id}}.Encode(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return generation{}, err
	}
	injectAuth(req.Header, agentsession.AuthSchemeBearer, credential.Credential)
	resp, err := b.httpClient().Do(req)
	if err != nil {
		return generation{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return generation{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	var body struct {
		Data generation `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGenerationBytes)).Decode(&body); err != nil {
		return generation{}, err
	}
	g := body.Data
	if g.ID != id || g.TotalCost == nil || *g.TotalCost < 0 || math.IsNaN(*g.TotalCost) {
		return generation{}, fmt.Errorf("no cost for the generation")
	}
	return g, nil
}

// The JSON members that hold text a model reads or writes. Everything else
// (framing, ids, base64 images, encrypted reasoning) is left out, so it can
// never raise an estimate.
var (
	promptTextKeys = map[string]bool{
		"text": true, "content": true, "system": true, "instructions": true,
		"input": true, "output": true, "arguments": true, "description": true,
	}
	answerTextKeys = map[string]bool{
		"text": true, "content": true, "thinking": true, "reasoning": true, "arguments": true,
	}
)

// cjkStart is the first code point of the CJK scripts, whose characters take
// about one token each where other scripts share one among several.
const (
	cjkStart  = 0x2e80
	cjkWeight = 3
)

// textCount counts the characters of a text fed to it in pieces. A run of one
// character counts once, because a tokenizer packs indentation, padding and
// rules (=====) into very few tokens; a CJK character counts cjkWeight.
type textCount struct {
	last rune
	n    int64
}

func (c *textCount) add(text string) {
	for _, r := range text {
		if r == c.last {
			continue
		}
		c.last = r
		if r >= cjkStart {
			c.n += cjkWeight
		} else {
			c.n++
		}
	}
}

// textChars counts the string values of keys at any depth of a JSON document.
// A document cut short counts up to the cut.
func textChars(doc []byte, keys map[string]bool) int64 {
	type frame struct {
		object  bool
		wantKey bool
		key     string
	}
	var (
		count textCount
		stack []frame
	)
	decoder := json.NewDecoder(bytes.NewReader(doc))
	for {
		token, err := decoder.Token()
		if err != nil {
			return count.n
		}
		if delim, ok := token.(json.Delim); ok && (delim == '}' || delim == ']') {
			stack = stack[:len(stack)-1]
			continue
		}
		if len(stack) > 0 && stack[len(stack)-1].object {
			top := &stack[len(stack)-1]
			if top.wantKey {
				top.key, top.wantKey = token.(string), false
				continue
			}
			top.wantKey = true
			if text, ok := token.(string); ok && keys[top.key] {
				count.add(text)
			}
		}
		if delim, ok := token.(json.Delim); ok {
			stack = append(stack, frame{object: delim == '{', wantKey: delim == '{'})
		}
	}
}

// streamDelta is one stream event's generated text in the three shapes the
// platform routes speak, the exchange's id, and whether the event reports a
// provider failure.
type streamDelta struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Message struct {
		ID string `json:"id"`
	} `json:"message"`
	Error   json.RawMessage `json:"error"`
	Delta   json.RawMessage `json:"delta"`
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			Reasoning        string `json:"reasoning"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Function struct {
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

// responsesTextDeltas are the Responses events whose delta is generated text.
var responsesTextDeltas = map[string]bool{
	"response.output_text.delta": true, "response.refusal.delta": true,
	"response.reasoning_text.delta": true, "response.reasoning_summary_text.delta": true,
	"response.function_call_arguments.delta": true, "response.custom_tool_call_input.delta": true,
}

func (d streamDelta) failed() bool {
	return d.Type == "error" || d.Type == "response.failed" || present(d.Error)
}

// ended reports whether the event closes a response the provider completed:
// a Messages message_stop, or a Responses response.completed or
// response.incomplete. A Chat Completions stream ends with [DONE] instead.
func (d streamDelta) ended() bool {
	return d.Type == "message_stop" || d.Type == "response.completed" || d.Type == "response.incomplete"
}

// present reports whether a JSON member was sent and is not null.
func present(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

// addText counts the text the event adds.
func (d streamDelta) addText(count *textCount) {
	switch {
	case d.Type == "content_block_delta":
		var delta struct {
			Text        string `json:"text"`
			Thinking    string `json:"thinking"`
			PartialJSON string `json:"partial_json"`
		}
		if json.Unmarshal(d.Delta, &delta) == nil {
			count.add(delta.Text)
			count.add(delta.Thinking)
			count.add(delta.PartialJSON)
		}
	case responsesTextDeltas[d.Type]:
		var delta string
		if json.Unmarshal(d.Delta, &delta) == nil {
			count.add(delta)
		}
	default:
		for _, choice := range d.Choices {
			count.add(choice.Delta.Content)
			// The two reasoning members are the same text under two names.
			count.add(cmp.Or(choice.Delta.Reasoning, choice.Delta.ReasoningContent))
			for _, call := range choice.Delta.ToolCalls {
				count.add(call.Function.Arguments)
			}
		}
	}
}
