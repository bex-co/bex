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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// Only text a model reads or writes counts, at any depth, and a document cut
// short counts up to the cut.
func TestTextCharsCountsOnlyModelText(t *testing.T) {
	for _, c := range []struct {
		name, doc string
		keys      map[string]bool
		want      int64
	}{
		{"nested content", `{"model":"xxxx","messages":[{"role":"user","content":"abc"},{"content":[{"type":"text","text":"de"}]}]}`, promptTextKeys, 5},
		{"escapes count decoded", `{"text":"a\n\u00e9"}`, promptTextKeys, 3},
		{"image and ids left out", `{"input":[{"image_url":"data:AAAA","id":"abc","text":"x"}],"n":1,"b":true,"z":null}`, promptTextKeys, 1},
		{"an answer does not count echoed instructions", `{"instructions":"abcdef","output":[{"content":[{"text":"xy"}]}]}`, answerTextKeys, 2},
		{"cut inside a string", `{"output":[{"text":"abcd"},{"text":"efg`, answerTextKeys, 4},
		{"not JSON", `<html>`, answerTextKeys, 0},
		{"empty", ``, answerTextKeys, 0},
	} {
		if got := textChars([]byte(c.doc), c.keys); got != c.want {
			t.Errorf("%s: %d characters, want %d", c.name, got, c.want)
		}
	}
}

// Each stream shape's generated text counts once: the closing events that
// repeat it, and the second name of the same reasoning, add nothing.
func TestUsageMeterCountsGeneratedTextOnce(t *testing.T) {
	for _, c := range []struct {
		name, stream string
		want         int64
	}{
		{"responses", `data: {"type":"response.output_text.delta","delta":"abc"}` + "\n" +
			`data: {"type":"response.function_call_arguments.delta","delta":"{}"}` + "\n" +
			`data: {"type":"response.output_text.done","text":"abc"}` + "\n", 5},
		{"messages", `data: {"type":"content_block_delta","delta":{"thinking":"ab"}}` + "\n" +
			`data: {"type":"content_block_delta","delta":{"partial_json":"{\"a"}}` + "\n" +
			`data: {"type":"content_block_delta","delta":{"signature":"zzzzzzzz"}}` + "\n", 5},
		{"chat", `data: {"object":"chat.completion.chunk","choices":[{"delta":{"content":"a","reasoning":"bcd","reasoning_content":"bcd","tool_calls":[{"function":{"arguments":"{}"}}]}}]}` + "\n" +
			"data: [DONE]\n", 6},
	} {
		m := newUsageMeter("text/event-stream")
		_, _ = m.Write([]byte(c.stream))
		if got := m.outputChars(); got != c.want || m.failed || m.final {
			t.Errorf("%s: %d characters failed=%v final=%v, want %d", c.name, got, m.failed, m.final, c.want)
		}
	}
}

// A run of one character counts once wherever the stream cuts it, so an answer
// a tokenizer packs tightly is not estimated above its real count. Muse counted
// 91 tokens for these 21 rules of 200 equals signs.
func TestEstimateCountsARunOnce(t *testing.T) {
	const real = 91
	rule := strings.TrimSuffix(strings.Repeat(strings.Repeat("=", 200)+"\n", 21), "\n")
	var whole, pieces textCount
	whole.add(rule)
	for _, r := range rule {
		pieces.add(string(r))
	}
	if whole != pieces {
		t.Errorf("%d characters whole, %d in pieces", whole.n, pieces.n)
	}
	if got := (stoppedExchange{output: whole.n}).estimate().OutputTokens; got > real {
		t.Errorf("estimated %d tokens for %d real ones", got, real)
	}
}

// A character of any script counts by what it takes, not by its bytes.
func TestEstimateCountsCharactersNotBytes(t *testing.T) {
	for text, want := range map[string]int64{"маяк": 4, "灯塔": 6, "ab": 2, "": 0} {
		var count textCount
		if count.add(text); count.n != want {
			t.Errorf("%q counts %d, want %d", text, count.n, want)
		}
	}
	rep := stoppedExchange{report: agentsession.ModelUsageReport{OutputTokens: 7}}.estimate()
	if rep.OutputTokens != 7 || !rep.Estimated {
		t.Errorf("a count the provider sent is kept: %+v", rep)
	}
}
