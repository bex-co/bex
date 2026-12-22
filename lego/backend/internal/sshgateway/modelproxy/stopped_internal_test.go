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

import "testing"

// Only text a model reads or writes counts, at any depth, and a document cut
// short counts up to the cut.
func TestTextBytesCountsOnlyModelText(t *testing.T) {
	for _, c := range []struct {
		name, doc string
		keys      map[string]bool
		want      int64
	}{
		{"nested content", `{"model":"xxxx","messages":[{"role":"user","content":"abc"},{"content":[{"type":"text","text":"de"}]}]}`, promptTextKeys, 5},
		{"escapes count decoded", `{"text":"a\n\u00e9"}`, promptTextKeys, 4},
		{"image and ids left out", `{"input":[{"image_url":"data:AAAA","id":"abc","text":"x"}],"n":1,"b":true,"z":null}`, promptTextKeys, 1},
		{"an answer does not count echoed instructions", `{"instructions":"abcdef","output":[{"content":[{"text":"xy"}]}]}`, answerTextKeys, 2},
		{"cut inside a string", `{"output":[{"text":"abcd"},{"text":"efg`, answerTextKeys, 4},
		{"not JSON", `<html>`, answerTextKeys, 0},
		{"empty", ``, answerTextKeys, 0},
	} {
		if got := textBytes([]byte(c.doc), c.keys); got != c.want {
			t.Errorf("%s: %d bytes, want %d", c.name, got, c.want)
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
		if got := m.outputBytes(); got != c.want || m.failed || m.final {
			t.Errorf("%s: %d bytes failed=%v final=%v, want %d", c.name, got, m.failed, m.final, c.want)
		}
	}
}
