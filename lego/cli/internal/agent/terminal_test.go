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

package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode"

	"gopkg.in/yaml.v3"
)

// controlled is word among CSI and OSC sequences and lone control characters,
// none of which text output prints.
func controlled(word string) string {
	return "\x1b[2K\x1b[1A\x1b]52;c;QQ==\a\x1b]8;;https://example.com\x1b\\" + word + "\x1b]8;;\x1b\\\x1b\r\b\u009b"
}

// checkTerminalText fails when got has a control character other than a tab
// or a newline, or lacks one of the words.
func checkTerminalText(t *testing.T, got string, words ...string) {
	t.Helper()
	if i := strings.IndexFunc(got, func(r rune) bool { return unicode.IsControl(r) && r != '\t' && r != '\n' }); i >= 0 {
		t.Errorf("control character at byte %d of %q", i, got)
	}
	for _, word := range words {
		if !strings.Contains(got, word) {
			t.Errorf("%q is missing from %q", word, got)
		}
	}
}

// controlledFake serves one session whose every text field is controlled.
func controlledFake(t *testing.T) *routeFake {
	view := map[string]any{
		"id": "ags-c1", "state": stateFailed, "title": controlled("Title"), "turns": 1,
		"agentConfig":   map[string]any{"agent": "claude"},
		"failureReason": controlled("Reason"), "failureReasonCode": "AGENT_TURN_FAILED",
		"outcome": map[string]any{"state": stateFailed, "turn": 1, "summary": controlled("Summary"),
			"deliveryNote": controlled("Note"), "files": []map[string]any{{"id": "aat-1", "name": controlled("Shared")}}},
	}
	part := func(i int, part map[string]any) map[string]any {
		return map[string]any{"seq": i, "partIndex": i, "turn": 1, "part": part}
	}
	var stream strings.Builder
	for _, chunk := range []map[string]any{
		{"type": "data-user-prompt", "data": map[string]any{"turn": 1, "text": controlled("Prompt")}},
		{"type": "tool-input-available", "toolCallId": "c1", "toolName": "Bash", "input": map[string]any{"command": controlled("Command")}},
		{"type": "tool-output-error", "toolCallId": "c1", "errorText": controlled("ToolError")},
		{"type": "text-start", "id": "t1"},
		{"type": "text-delta", "id": "t1", "delta": controlled("Text")},
		{"type": "text-end", "id": "t1"},
		{"type": "error", "errorText": controlled("TurnError")},
	} {
		raw, err := json.Marshal(chunk)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(&stream, "data: %s\n\n", raw)
	}
	stream.WriteString("data: [DONE]\n\n")

	answer := func(v any) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, v) }
	}
	var f *routeFake
	f = newRouteFake(t, map[string]http.HandlerFunc{
		"GET /v1/agent-sessions":      answer([]any{view}),
		"GET /v1/agent-sessions/{id}": answer(view),
		"GET /v1/agent-sessions/{id}/transcript": func(w http.ResponseWriter, r *http.Request) {
			page := map[string]any{"parts": []any{}, "turns": []any{map[string]any{"turn": 1, "prompt": controlled("Prompt")}}, "nextAfterSeq": 4}
			if after := r.URL.Query().Get("afterSeq"); after == "" || after == "-1" {
				page["parts"] = []any{
					part(1, map[string]any{"type": "reasoning", "text": controlled("Thought")}),
					part(2, map[string]any{"type": "dynamic-tool", "toolName": "Bash", "state": "output-error",
						"input": map[string]any{"command": controlled("Command")}, "errorText": controlled("ToolError")}),
					part(3, map[string]any{"type": "file", "filename": controlled("Filename")}),
					part(4, map[string]any{"type": "text", "text": controlled("Text")}),
				}
			}
			writeJSON(w, http.StatusOK, page)
		},
		"GET /v1/agent-sessions/{id}/attachments": answer([]any{map[string]any{"id": "aat-1", "turn": 1, "direction": "output", "name": controlled("Shared")}}),
		"POST /v1/agent-sessions/{id}/attach-ticket": func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"ticket": "tkt-a", "turns": 1, "streamUrl": f.srv.URL + "/stream"})
		},
		"GET /stream":                        func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(stream.String())) },
		"POST /v1/agent-sessions/{id}/steer": answer(view),
		"POST /v1/agent-automations/{id}/run": answer(map[string]any{"automationId": "aut-1", "fireAt": "2026-12-01T10:00:00Z",
			"outcome": "failed", "error": controlled("RunError")}),
		"DELETE /v1/agent-sessions/{id}": func(w http.ResponseWriter, _ *http.Request) {
			writeAPIError(w, http.StatusConflict, "AGENT_SESSION_BUSY", controlled("Refusal"))
		},
	})
	return f
}

func TestTextOutputIsTerminalText(t *testing.T) {
	d := controlledFake(t).deps()
	session := []string{"Title", "Reason", "Summary", "Note", "Shared"}
	for _, tc := range []struct {
		args  string
		code  int
		words []string
	}{
		{"get ags-c1", 0, session},
		{"list", 0, []string{"Title"}},
		{"files ags-c1", 0, []string{"Shared"}},
		{"logs ags-c1 --reasoning", 0, []string{"> Prompt", "(thinking) Thought", "▸ Bash Command", " — error: ToolError\n", "file: Filename\n", "\nText\n"}},
		{"logs ags-c1 --follow", exitFailed, []string{"> Prompt", "▸ Bash Command", "✗ Bash: ToolError\n", "\nText\n", "error: TurnError\n", "ags-c1 failed: AGENT_TURN_FAILED: Reason"}},
		{"wait ags-c1", exitFailed, append([]string{"ags-c1 failed: AGENT_TURN_FAILED: Reason"}, session...)},
		{"wait ags-c1 -o json", exitFailed, []string{"ags-c1 failed: AGENT_TURN_FAILED: Reason"}},
		{"send ags-c1 --follow -o json go", exitFailed, []string{"▸ Bash Command", "\nText\n", "error: TurnError\n"}}, // streams to stderr
		{"automations run aut-1", exitNotStarted, []string{"(RunError)", "(failed: RunError)"}},
		{"delete ags-c1 --confirm", 1, []string{"AGENT_SESSION_BUSY: Refusal"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			stdout, stderr, code := run(t, d, strings.Fields(tc.args)...)
			if code != tc.code {
				t.Errorf("exit %d, want %d", code, tc.code)
			}
			if strings.Contains(tc.args, "-o json") {
				stdout = "" // TestStructuredOutputKeepsTheAnswerExact
			}
			checkTerminalText(t, stdout+stderr, tc.words...)
		})
	}
	t.Run("picker", func(t *testing.T) {
		d := d
		d.interactive = func() bool { return true }
		d.stdin = strings.NewReader("1\n")
		_, stderr, _ := run(t, d, "get")
		checkTerminalText(t, stderr, "Title")
	})
}

func TestStructuredOutputKeepsTheAnswerExact(t *testing.T) {
	d := controlledFake(t).deps()
	for format, decode := range map[string]func([]byte, any) error{"json": json.Unmarshal, "yaml": yaml.Unmarshal} {
		stdout, stderr, _ := run(t, d, "get", "ags-c1", "-o", format)
		var got struct{ Title string }
		if err := decode([]byte(stdout), &got); err != nil || got.Title != controlled("Title") {
			t.Errorf("-o %s: title %q, err %v (stderr %s)", format, got.Title, err, stderr)
		}
	}
	stdout, stderr, _ := run(t, d, "logs", "ags-c1", "-o", "json")
	var texts []string
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		var row struct{ Part uiPart }
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("%q: %v (stderr %s)", line, err, stderr)
		}
		texts = append(texts, row.Part.Text)
	}
	if !slices.Contains(texts, controlled("Text")) {
		t.Errorf("logs -o json texts = %q", texts)
	}
}

func TestTerminalText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "a\tb\nc\n", "a\tb\nc\n"},
		{"colors stay and are reset", "\x1b[31mred\nnext\n", "\x1b[31mred\x1b[0m\nnext\n"},
		{"an open sequence ends with its line", "a\x1b]52;c;QQ==\nb\n", "a\nb\n"},
	} {
		var out bytes.Buffer
		n, err := terminalWriter{&out}.Write([]byte(tc.in))
		if out.String() != tc.want || n != len(tc.in) || err != nil {
			t.Errorf("%s: wrote %q (%d, %v), want %q", tc.name, out.String(), n, err, tc.want)
		}
	}
}

func TestClipCountsWhatIsShown(t *testing.T) {
	if got := clip(strings.Repeat("\x1b[31m\x1b[0m", 20)+"go test", 10); got != "go test" {
		t.Errorf("clip = %q, want the text whole", got)
	}
	if got := clip("0123\x1b]8;;https://example.com\x1b\\456789", 6); got != "01234…" {
		t.Errorf("clip = %q", got)
	}
}
