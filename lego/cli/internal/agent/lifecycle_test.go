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
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// routeFake answers the routes a test registers and records every request.
type routeFake struct {
	t     *testing.T
	srv   *httptest.Server
	mu    sync.Mutex
	calls []capturedCall
}

func newRouteFake(t *testing.T, routes map[string]http.HandlerFunc) *routeFake {
	f := &routeFake{t: t}
	mux := http.NewServeMux()
	for pattern, handler := range routes {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			f.mu.Lock()
			f.calls = append(f.calls, capturedCall{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: body})
			f.mu.Unlock()
			r.Body = io.NopCloser(bytes.NewReader(raw))
			handler(w, r)
		})
	}
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *routeFake) deps() deps { return serverDeps(f.srv) }

func (f *routeFake) callsTo(method string) []capturedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []capturedCall
	for _, c := range f.calls {
		if c.method == method {
			out = append(out, c)
		}
	}
	return out
}

func (f *routeFake) only(t *testing.T) capturedCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 {
		t.Fatalf("%d requests, want 1: %+v", len(f.calls), f.calls)
	}
	return f.calls[0]
}

func answer(status int, v any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, status, v) }
}

func sessionJSON(id, state string) map[string]any {
	return map[string]any{"id": id, "state": state, "title": "Fix the crash", "agentConfig": map[string]any{"agent": "claude"}}
}

func TestSessionURLsAreAcceptedAsIDs(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-sessions/{id}": func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, sessionJSON(r.PathValue("id"), stateSucceeded))
	}})
	if _, stderr, code := run(t, f.deps(), "get", "https://dashboard.example.com/agents/ags-abc123?tab=files"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := f.only(t).path; got != "/v1/agent-sessions/ags-abc123" {
		t.Fatalf("GET %s", got)
	}
	for _, bad := range []string{"https://dashboard.bex.co/services/srv-1", "srv-abc", "ags-", "ags-one ags-two", "ags-../x", "https://dashboard.bex.co/agents/ags-a%20b"} {
		if _, stderr, code := run(t, f.deps(), "get", bad); code != exitUsage {
			t.Errorf("%q: exit %d (%s), want 2", bad, code, stderr)
		}
	}
}

func TestListFiltersMapToTheAPIQuery(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"GET /v1/agent-sessions":                 answer(http.StatusOK, []any{}),
		"GET /v1/agent-automations/nightly-deps": answer(http.StatusOK, map[string]any{"id": "aut-resolved1", "name": "nightly-deps"}),
	})
	_, stderr, code := run(t, f.deps(), "list", "--mine", "--created-by", "usr-a", "--created-by", "usr-b",
		"--automation", "nightly-deps", "--parent", "https://dashboard.bex.co/agents/ags-parent1",
		"--phase", "running", "--since", "2026-11-01T00:00:00Z", "--until", "2026-11-02T00:00:00+01:00")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	gets := f.callsTo(http.MethodGet)
	got, _ := url.ParseQuery(gets[len(gets)-1].query)
	want := url.Values{
		"ownerId": {"tea-ws"}, "limit": {"20"}, "mine": {"true"}, "createdBy": {"usr-a", "usr-b"},
		"automationId": {"aut-resolved1"}, "parentSessionId": {"ags-parent1"}, "phase": {"running"},
		"createdAfter": {"2026-11-01T00:00:00Z"}, "createdBefore": {"2026-11-01T23:00:00Z"},
	}
	if got.Encode() != want.Encode() {
		t.Fatalf("query\n got %s\nwant %s", got.Encode(), want.Encode())
	}
	if _, stderr, code := run(t, f.deps(), "list", "--since", "yesterday"); code != exitUsage || !strings.Contains(stderr, "is not a time") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestParseTimeOrAgeTakesUpstreamsSyntax(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"7d":                   now.AddDate(0, 0, -7),
		"90m":                  now.Add(-90 * time.Minute),
		"2026-11-01T08:00:00Z": time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC),
	} {
		got, err := parseTimeOrAge(in, now)
		if err != nil || !got.Equal(want) {
			t.Errorf("%s: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"-3d", "soon", "2026-11-01"} {
		if _, err := parseTimeOrAge(bad, now); err == nil || exitCode(err) != exitUsage {
			t.Errorf("%q: %v, want a usage error", bad, err)
		}
	}
}

func TestRunParentSendsParentSessionID(t *testing.T) {
	f := newFakeAPI(t)
	d := f.deps(t).deps
	if _, stderr, code := run(t, d, "run", "--parent", "https://dashboard.bex.co/agents/ags-parent1", "Split the work"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	_ = json.Unmarshal(f.creates[0].body, &body)
	if body["parentSessionId"] != "ags-parent1" {
		t.Fatalf("create body %v", body)
	}
}

func TestArchiveReportsEveryOutcome(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{"POST /v1/agent-sessions/{id}/archive": func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "ags-missing" {
			writeAPIError(w, http.StatusNotFound, "AGENT_SESSION_NOT_FOUND", "agent session not found")
			return
		}
		writeJSON(w, http.StatusOK, sessionJSON(r.PathValue("id"), stateSucceeded))
	}})
	stdout, stderr, code := run(t, f.deps(), "-o", "text", "archive", "ags-one", "ags-missing", "ags-two")
	if code != 1 || !strings.Contains(stdout, "Archived ags-one") || !strings.Contains(stdout, "Archived ags-two") ||
		!strings.Contains(stderr, "could not archive 1 of 3") || !strings.Contains(stderr, "ags-missing") {
		t.Fatalf("exit %d\nstdout %s\nstderr %s", code, stdout, stderr)
	}
	stdout, _, _ = run(t, f.deps(), "-o", "json", "archive", "ags-one")
	var out []map[string]any
	if err := json.Unmarshal([]byte(stdout), &out); err != nil || len(out) != 1 || out[0]["id"] != "ags-one" {
		t.Fatalf("-o json is not the array of answers: %v\n%s", err, stdout)
	}
}

func TestDeleteTagsTreeCost(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"DELETE /v1/agent-sessions/{id}": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
		"PUT /v1/agent-sessions/{id}/tags": func(w http.ResponseWriter, r *http.Request) {
			var body map[string][]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			v := sessionJSON(r.PathValue("id"), stateSucceeded)
			v["tags"] = body["tags"]
			writeJSON(w, http.StatusOK, v)
		},
		"GET /v1/agent-sessions/{id}/tree": answer(http.StatusOK, map[string]any{"rootSessionId": "ags-root", "sessions": []any{
			map[string]any{"id": "ags-root", "state": "working", "title": "Plan", "depth": 0},
			map[string]any{"id": "ags-child", "state": "succeeded", "title": "Do part one", "depth": 1, "parentSessionId": "ags-root",
				"outcome": map[string]any{"cost": map[string]any{"totalUSD": "0.12"}}},
		}}),
		"GET /v1/agent-sessions/{id}/model-cost": answer(http.StatusOK, map[string]any{"sessionId": "ags-root", "modelSource": "platform",
			"costUsd": "1.56", "requests": 12, "turns": []any{map[string]any{"turn": 1, "costUsd": "1.56", "requests": 12,
				"inputTokens": 1000, "outputTokens": 200, "models": []string{"claude-sonnet-5-5"}}}}),
	})
	d := f.deps()
	if _, stderr, code := run(t, d, "delete", "ags-root"); code != exitUsage || !strings.Contains(stderr, "pass --confirm") {
		t.Fatalf("delete without --confirm: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "delete", "ags-root", "--confirm"); code != 0 {
		t.Fatalf("delete: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "tags", "ags-root", "ci", "team:payments"); code != 0 {
		t.Fatalf("tags: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "tags", "ags-root", "--clear"); code != 0 {
		t.Fatalf("tags --clear: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "tags", "ags-root"); code != exitUsage {
		t.Fatalf("tags with nothing: exit %d: %s", code, stderr)
	}
	var puts []string
	for _, c := range f.callsTo(http.MethodPut) {
		puts = append(puts, asJSON(t, c.body))
	}
	if strings.Join(puts, " ") != `{"tags":["ci","team:payments"]} {"tags":[]}` {
		t.Fatalf("PUT bodies %v", puts)
	}
	stdout, _, _ := run(t, d, "-o", "text", "tree", "ags-child")
	if !strings.Contains(stdout, "ags-root · working · Plan") || !strings.Contains(stdout, "  ags-child · succeeded · $0.12 · Do part one  ←") {
		t.Fatalf("tree:\n%s", stdout)
	}
	stdout, _, _ = run(t, d, "-o", "text", "cost", "ags-root")
	if !strings.Contains(stdout, "ags-root · $1.56 · 12 request(s) · platform model") || !strings.Contains(stdout, "claude-sonnet-5-5") {
		t.Fatalf("cost:\n%s", stdout)
	}
}

func TestSecretValuesNeverComeFromArguments(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"PUT /v1/agent-secrets/{name}": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"name": r.PathValue("name")})
		},
	})
	d := f.deps()
	d.stdin = strings.NewReader("s3cret-value\n")
	stdout, stderr, code := run(t, d, "-o", "text", "secrets", "set", "SENTRY_TOKEN")
	if code != 0 || !strings.Contains(stdout, "Set agent secret SENTRY_TOKEN.") {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	if got := f.only(t); got.body["value"] != "s3cret-value" || got.query != "ownerId=tea-ws" {
		t.Fatalf("PUT %+v: want the stdin value without its newline", got)
	}
	if strings.Contains(stdout+stderr, "s3cret-value") {
		t.Fatal("the value was echoed")
	}
	d.stdin = strings.NewReader("")
	d.lookupEnv = func(name string) (string, bool) { return map[string]string{"TOKEN": "from-env"}[name], name == "TOKEN" }
	if _, stderr, code := run(t, d, "secrets", "set", "X", "--from-env", "TOKEN"); code != 0 {
		t.Fatalf("--from-env: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "secrets", "set", "X"); code != exitUsage || !strings.Contains(stderr, "is empty") {
		t.Fatalf("empty value: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "secrets", "set", "X", "--from-env", "MISSING"); code != exitUsage {
		t.Fatalf("missing env: exit %d: %s", code, stderr)
	}
}

// Text that bex-api would refuse as INVALID_TEXT (not UTF-8, or a NUL) is
// refused before any request, naming where it came from and the first bad
// byte and never echoing the value: encoding/json would otherwise send each
// byte that is not UTF-8 as U+FFFD, and a write-only secret would be stored
// as a value that cannot work (w8-routine/472).
func TestTextThatIsNotUTF8IsRefusedBeforeAnyRequest(t *testing.T) {
	dir := t.TempDir()
	const front = "---\nname: qa-b5\ndescription: ok\n---\n"
	b5 := filepath.Join(dir, "b5.md")
	writeFile(t, b5, front+"\xff\xfe bad utf8\n")
	latin1 := filepath.Join(dir, "latin1.md")
	writeFile(t, latin1, "---\nname: x\ndescription: caf\xe9\n---\nbody \xe9\n")
	task := filepath.Join(dir, "task.txt")
	writeFile(t, task, "  Fix the caf\xe9 page\n")
	for _, tc := range []struct {
		name   string
		args   []string
		stdin  string
		hidden string // typed at the terminal prompt
		env    map[string]string
		want   string
		value  string // what must not be echoed
	}{
		{name: "secret on stdin", args: []string{"secrets", "set", "QA_X"}, stdin: "p\xe4ss\n", value: "p\xe4ss",
			want: "the value of QA_X on stdin is not valid UTF-8 (first bad byte at offset 1): agent secrets hold text; re-encode it as UTF-8 or base64 it"},
		{name: "secret with a NUL", args: []string{"secrets", "set", "QA_X"}, stdin: "ab\x00cd", value: "ab\x00cd",
			want: "the value of QA_X on stdin holds a NUL byte (at offset 2)"},
		{name: "secret at the prompt", args: []string{"secrets", "set", "QA_X"}, hidden: "p\xe4ss", value: "p\xe4ss",
			want: "the value of QA_X typed at the prompt is not valid UTF-8 (first bad byte at offset 1)"},
		{name: "secret from env", args: []string{"secrets", "set", "QA_X", "--from-env", "QA_VAR"}, env: map[string]string{"QA_VAR": "p\xe4ss"}, value: "p\xe4ss",
			want: "--from-env: the environment variable QA_VAR is not valid UTF-8 (first bad byte at offset 1): agent secrets hold text"},
		{name: "inline secret from env", args: []string{"run", "--secret-from-env", "STRIPE=CI_STRIPE", "task"}, env: map[string]string{"CI_STRIPE": "sk_\xe4"}, value: "sk_\xe4",
			want: "--secret-from-env STRIPE: the environment variable CI_STRIPE is not valid UTF-8 (first bad byte at offset 3)"},
		{name: "model key", args: []string{"env", "set", "--model-key-stdin"}, stdin: "sk-\xe4\n", value: "sk-\xe4",
			want: "the model API key on stdin is not valid UTF-8 (first bad byte at offset 3)"},
		{name: "skill file", args: []string{"skills", "create", "-f", b5},
			want: "the SKILL.md from " + b5 + " is not valid UTF-8 (first bad byte at offset " + strconv.Itoa(len(front)) + "): a skill is text; save the file as UTF-8"},
		{name: "skill update", args: []string{"skills", "update", "x", "-f", latin1}, want: "the SKILL.md from " + latin1 + " is not valid UTF-8 (first bad byte at offset 28)"},
		{name: "skill on stdin", args: []string{"skills", "create", "-f", "-"}, stdin: "---\nname: x\n---\na\x00b", want: "the SKILL.md from stdin holds a NUL byte (at offset 17)"},
		{name: "prompt file", args: []string{"run", "-f", task}, want: "the prompt from " + task + " is not valid UTF-8 (first bad byte at offset 13): a prompt is text; re-encode it as UTF-8"},
		{name: "prompt on stdin", args: []string{"send", "ags-s1", "-f", "-"}, stdin: "more\x00", want: "the prompt from stdin holds a NUL byte (at offset 4)"},
		{name: "prompt words", args: []string{"run", "Fix", "caf\xe9"}, want: "the prompt given as arguments is not valid UTF-8 (first bad byte at offset 7)"},
		{name: "automation task", args: []string{"automations", "create", "--name", "x", "--every", "day", "caf\xe9"},
			want: "the prompt given as arguments is not valid UTF-8 (first bad byte at offset 3)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRouteFake(t, map[string]http.HandlerFunc{"/": answer(http.StatusInternalServerError, map[string]any{"message": "no request was expected"})})
			d := f.deps()
			d.stdin = strings.NewReader(tc.stdin)
			if tc.hidden != "" {
				d.readHidden = func(string) ([]byte, error) { return []byte(tc.hidden), nil }
			}
			d.lookupEnv = func(name string) (string, bool) { v, ok := tc.env[name]; return v, ok }
			stdout, stderr, code := run(t, d, tc.args...)
			if code != exitUsage || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q; want exit 2 with %q", code, stderr, tc.want)
			}
			if len(f.calls) != 0 {
				t.Fatalf("a refused command sent %d request(s): %+v", len(f.calls), f.calls)
			}
			if tc.value != "" && (strings.Contains(stdout+stderr, tc.value) || strings.Contains(stdout+stderr, "\ufffd")) {
				t.Fatalf("the value was echoed: %q", stdout+stderr)
			}
		})
	}
}

// Valid UTF-8, a U+FFFD the input really holds included, reaches the API byte
// for byte from every reader the check guards.
func TestUTF8TextIsSentByteForByte(t *testing.T) {
	const text = "Unicode: héllo — 日本 ✓ \ufffd"
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"PUT /v1/agent-secrets/{name}": answer(http.StatusOK, map[string]any{"name": "QA_X"}),
		"POST /v1/agent-skills":        answer(http.StatusCreated, map[string]any{"name": "x", "version": 1}),
	})
	d := f.deps()
	d.stdin = strings.NewReader(text + "\n")
	if _, stderr, code := run(t, d, "secrets", "set", "QA_X"); code != 0 || f.only(t).body["value"] != text {
		t.Fatalf("secret on stdin: exit %d, %s, body %v", code, stderr, f.calls)
	}
	f.calls = nil
	d.lookupEnv = func(name string) (string, bool) { return text, name == "QA_VAR" }
	if _, stderr, code := run(t, d, "secrets", "set", "QA_X", "--from-env", "QA_VAR"); code != 0 || f.only(t).body["value"] != text {
		t.Fatalf("secret from env: exit %d, %s, body %v", code, stderr, f.calls)
	}
	f.calls = nil
	skill := filepath.Join(t.TempDir(), "SKILL.md")
	writeFile(t, skill, "---\nname: x\ndescription: café\n---\n"+text+"\n")
	if _, stderr, code := run(t, d, "skills", "create", "-f", skill); code != 0 || f.only(t).body["content"] != "---\nname: x\ndescription: café\n---\n"+text+"\n" {
		t.Fatalf("skill: exit %d, %s, body %v", code, stderr, f.calls)
	}

	sessions := newFakeAPI(t)
	td := sessions.deps(t)
	td.stdin = strings.NewReader(text + "\n")
	if _, stderr, code := run(t, td.deps, "run", "-f", "-"); code != 0 {
		t.Fatalf("prompt on stdin: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, td.deps, "run", "Unicode:", "héllo", "—", "日本", "✓", "\ufffd"); code != 0 {
		t.Fatalf("prompt words: exit %d: %s", code, stderr)
	}
	for i, c := range sessions.creates {
		var body createRequest
		if err := json.Unmarshal(c.body, &body); err != nil || body.AgentConfig.Task != text {
			t.Fatalf("create %d task = %q (%v), want %q", i, body.AgentConfig.Task, err, text)
		}
	}
}

// Scopes (ADR098 D9): set sends --scope/--repo with the value, rescope sends
// only the scope (the value is kept), and list prints each secret's scope.
func TestSecretScopes(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"PUT /v1/agent-secrets/{name}": answer(http.StatusOK, map[string]any{"name": "APP_TOKEN", "scope": "repo", "repo": "bex-co/app"}),
		"GET /v1/agent-secrets": answer(http.StatusOK, map[string]any{"ownerId": "tea-ws", "secrets": []any{
			map[string]any{"name": "APP_TOKEN", "scope": "repo", "repo": "bex-co/app"},
			map[string]any{"name": "OLD", "scope": "explicit"},
			map[string]any{"name": "ORG", "scope": "workspace"},
		}}),
	})
	d := f.deps()
	d.stdin = strings.NewReader("v\n")
	if _, stderr, code := run(t, d, "secrets", "set", "APP_TOKEN", "--scope", "repo", "--repo", "bex-co/app"); code != 0 {
		t.Fatalf("set --scope: exit %d: %s", code, stderr)
	}
	if got := f.only(t); got.body["value"] != "v" || got.body["scope"] != "repo" || got.body["repo"] != "bex-co/app" {
		t.Fatalf("set body = %+v", got.body)
	}
	stdout, stderr, code := run(t, d, "-o", "text", "secrets", "rescope", "APP_TOKEN", "--scope", "repo", "--repo", "bex-co/app")
	if code != 0 || !strings.Contains(stdout, "Agent secret APP_TOKEN is now repo:bex-co/app.") {
		t.Fatalf("rescope: exit %d: %s %s", code, stdout, stderr)
	}
	puts := f.callsTo(http.MethodPut)
	if got := puts[len(puts)-1]; got.body["scope"] != "repo" || got.body["repo"] != "bex-co/app" {
		t.Fatalf("rescope body = %+v", got.body)
	} else if _, ok := got.body["value"]; ok {
		t.Fatalf("rescope sent a value: %+v", got.body)
	}
	if _, stderr, code := run(t, d, "secrets", "rescope", "APP_TOKEN"); code != exitUsage || !strings.Contains(stderr, "--scope is required") {
		t.Fatalf("rescope without --scope: exit %d: %s", code, stderr)
	}
	stdout, _, code = run(t, d, "-o", "text", "secrets", "list")
	if code != 0 || stdout != "APP_TOKEN\trepo:bex-co/app\nOLD\texplicit\nORG\tworkspace\n" {
		t.Fatalf("list: exit %d: %q", code, stdout)
	}
}

// TestNoFlagCarriesASecretValue walks every `bex agent` command: a value on
// the command line lands in shell history and the process list (ADR098).
func TestNoFlagCarriesASecretValue(t *testing.T) {
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			name := f.Name
			if name == "value" || strings.HasSuffix(name, "-value") || name == "model-key" || name == "api-key" || name == "token" {
				t.Errorf("%s --%s would take a secret on the command line", c.CommandPath(), name)
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(newCommand(stubDeps(nil)))
}

func TestSkillsCommands(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"POST /v1/agent-skills":                   answer(http.StatusCreated, map[string]any{"name": "triage", "version": 1}),
		"PATCH /v1/agent-skills/{ref}":            answer(http.StatusOK, map[string]any{"name": "triage", "version": 2}),
		"GET /v1/agent-skills/{ref}/versions/{n}": answer(http.StatusOK, map[string]any{"name": "triage", "content": "---\nname: triage\n---\nv1 body\n"}),
		"GET /v1/agent-skills/{ref}/versions": answer(http.StatusOK, map[string]any{"versions": []any{
			map[string]any{"version": 2, "shortId": "abc1234", "message": "Update skills/triage/SKILL.md", "createdBy": "usr-me", "createdAt": "2026-11-12T08:00:00Z", "current": true},
		}}),
	})
	d := f.deps()
	skill := filepath.Join(t.TempDir(), "SKILL.md")
	writeFile(t, skill, "---\nname: triage\ndescription: Triage errors\n---\nDo it.\n")
	stdout, stderr, code := run(t, d, "-o", "text", "skills", "create", "-f", skill)
	if code != 0 || !strings.Contains(stdout, "Saved skill triage, version 1.") {
		t.Fatalf("create: exit %d: %s %s", code, stdout, stderr)
	}
	if _, stderr, code := run(t, d, "skills", "update", "triage", "-f", skill); code != 0 {
		t.Fatalf("update: exit %d: %s", code, stderr)
	}
	for _, c := range f.calls[:2] {
		if c.body["content"] != "---\nname: triage\ndescription: Triage errors\n---\nDo it.\n" {
			t.Fatalf("%s body %v: want the file as content", c.method, c.body)
		}
	}
	stdout, _, _ = run(t, d, "-o", "text", "skills", "get", "triage", "--version", "1")
	if stdout != "---\nname: triage\n---\nv1 body\n" {
		t.Fatalf("get --version printed %q", stdout)
	}
	stdout, _, _ = run(t, d, "-o", "text", "skills", "versions", "triage")
	if !strings.Contains(stdout, "2 (current)") || !strings.Contains(stdout, "abc1234") {
		t.Fatalf("versions:\n%s", stdout)
	}
	if _, stderr, code := run(t, d, "skills", "create"); code != exitUsage || !strings.Contains(stderr, "-f FILE") {
		t.Fatalf("create without -f: exit %d: %s", code, stderr)
	}
}

func TestEnvSet(t *testing.T) {
	env := map[string]any{"networkTier": "standard", "modelSource": "platform", "agentModelMonthlySpendCapUsd": 50.0, "agentModelSpendMonthToDateUsd": 3.25,
		"enabledAgents": []any{"claude", "codex"}, "agentDataUse": []any{map[string]any{"agent": "muse", "acknowledgedAt": nil, "acknowledgedBy": nil}},
		"defaultTemplate": "agent-8c-16g", "templates": []any{
			map[string]any{"name": "agent", "cpu": 2, "memoryGb": 4},
			map[string]any{"name": "agent-8c-16g", "cpu": 8, "memoryGb": 16},
		}, "idleTimeoutMinutes": 5, "idleTimeoutConfigurable": false}
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"GET /v1/agent-environment":   answer(http.StatusOK, env),
		"PATCH /v1/agent-environment": answer(http.StatusOK, env),
	})
	d := f.deps()
	stdout, _, code := run(t, d, "-o", "text", "env")
	if code != 0 || !strings.Contains(stdout, "$50.00 a month, $3.25 used this month") || !strings.Contains(stdout, "claude, codex") ||
		!strings.Contains(stdout, "needs an admin's --acknowledge-data-use to turn on") ||
		!regexp.MustCompile(`(?m)^Default sandbox\s+agent-8c-16g \(8 CPU, 16 GB\)$`).MatchString(stdout) ||
		// A bex-api that predates githubCliEnabled cannot turn gh off (w10/m524),
		// and one that predates the automations default and the mandatory
		// flag reads as inherit and not mandatory (w10/m561).
		!regexp.MustCompile(`(?m)^GitHub CLI\s+on$`).MatchString(stdout) ||
		!regexp.MustCompile(`(?m)^Automations GitHub CLI\s+inherit$`).MatchString(stdout) ||
		// w6/m563: the idle close, and that only Enterprise can change it.
		!regexp.MustCompile(`(?m)^Idle timeout\s+5 minutes after a turn \(automations and child sessions close at once\); Enterprise workspaces can change it$`).MatchString(stdout) {
		t.Fatalf("env:\n%s", stdout)
	}
	// Each body is compared whole, so githubCliEnabled is sent only when
	// --github-cli is given.
	cases := []struct {
		args []string
		body string
	}{
		{[]string{"--spend-cap", "default"}, `{"resetAgentModelMonthlySpendCap":true}`},
		{[]string{"--spend-cap", "120"}, `{"agentModelMonthlySpendCapUsd":120}`},
		{[]string{"--no-custom-hosts", "--default-model", ""}, `{"customHosts":[],"defaultModel":""}`},
		{[]string{"--clear-model-key"}, `{"clearModelApiKey":true}`},
		{[]string{"--agents", "claude,muse", "--acknowledge-data-use", "muse"}, `{"acknowledgeAgentDataUse":["muse"],"enabledAgents":["claude","muse"]}`},
		{[]string{"--agents", ""}, `{"enabledAgents":[]}`},
		{[]string{"--default-template", "agent-4c-8g"}, `{"defaultTemplate":"agent-4c-8g"}`},
		{[]string{"--default-template", ""}, `{"defaultTemplate":""}`},
		{[]string{"--github-cli", "off"}, `{"githubCliEnabled":false}`},
		{[]string{"--github-cli", "on", "--network-tier", "full"}, `{"githubCliEnabled":true,"networkTier":"full"}`},
		// Each gh field is sent only when its flag is given, and inherit is an
		// explicit null (an absent field keeps the stored value) (w10/m561).
		{[]string{"--github-cli-mandatory", "on"}, `{"githubCliMandatory":true}`},
		{[]string{"--github-cli-mandatory", "off"}, `{"githubCliMandatory":false}`},
		{[]string{"--automations-github-cli", "off"}, `{"automationsGithubCliEnabled":false}`},
		{[]string{"--automations-github-cli", "on"}, `{"automationsGithubCliEnabled":true}`},
		{[]string{"--automations-github-cli", "inherit"}, `{"automationsGithubCliEnabled":null}`},
		{[]string{"--github-cli", "off", "--github-cli-mandatory", "on", "--automations-github-cli", "inherit"},
			`{"automationsGithubCliEnabled":null,"githubCliEnabled":false,"githubCliMandatory":true}`},
		// w10/m592: a list is an explicit allowlist, even of every model;
		// all is Devin's "Allow all models".
		{[]string{"--models", "deepseek/deepseek-v4.1-flash-1017,anthropic/claude-haiku-5.5"}, `{"allowAllModels":false,"enabledModels":["deepseek/deepseek-v4.1-flash-1017","anthropic/claude-haiku-5.5"]}`},
		{[]string{"--models", "all"}, `{"allowAllModels":true}`},
		{[]string{"--idle-timeout", "30"}, `{"idleTimeoutMinutes":30}`},
		// w10/m573: the filter by provider, the other filter type.
		{[]string{"--providers", "anthropic,moonshotai"}, `{"enabledProviders":["anthropic","moonshotai"]}`},
	}
	for _, tc := range cases {
		f.calls = nil
		if _, stderr, code := run(t, d, append([]string{"env", "set"}, tc.args...)...); code != 0 {
			t.Fatalf("%v: exit %d: %s", tc.args, code, stderr)
		}
		if got := asJSON(t, f.only(t).body); got != tc.body {
			t.Errorf("%v: body %s, want %s", tc.args, got, tc.body)
		}
	}
	f.calls = nil
	d.stdin = strings.NewReader("sk-ant-key\n")
	stdout, stderr, code := run(t, d, "env", "set", "--model-key-stdin")
	if code != 0 || f.only(t).body["modelApiKey"] != "sk-ant-key" || strings.Contains(stdout+stderr, "sk-ant-key") {
		t.Fatalf("--model-key-stdin: exit %d, body %v, output %q", code, f.only(t).body, stdout+stderr)
	}
	f.calls = nil
	if _, stderr, code := run(t, d, "env", "set", "--models", "", "--network-tier", "full"); code != exitUsage || !strings.Contains(stderr, "the catalog's default always stays on") || len(f.calls) != 0 {
		t.Errorf("--models \"\": exit %d, %d requests, stderr %q; want a usage error and nothing sent", code, len(f.calls), stderr)
	}
	for _, bad := range []struct {
		args []string
		want string
	}{
		{[]string{"--providers", "", "--network-tier", "full"}, "--providers takes the providers"},
		{[]string{"--providers", "anthropic", "--models", "deepseek/deepseek-v4.1-flash-1017"}, "use --models or --providers, not both"},
		{[]string{"--providers", "anthropic", "--models", "all"}, "use --models or --providers, not both"},
		{[]string{"--models", "all,anthropic/claude-haiku-5.5"}, "--models all allows every catalog model and takes no model id beside it"},
		{[]string{"--models", "anthropic/claude-haiku-5.5,all"}, "--models all allows every catalog model and takes no model id beside it"},
	} {
		f.calls = nil
		if _, stderr, code := run(t, d, append([]string{"env", "set"}, bad.args...)...); code != exitUsage || !strings.Contains(stderr, bad.want) || len(f.calls) != 0 {
			t.Errorf("%v: exit %d, %d requests, stderr %q; want a usage error saying %q and nothing sent", bad.args, code, len(f.calls), stderr, bad.want)
		}
	}
	for _, bad := range [][]string{{}, {"--spend-cap", "lots"}, {"--model-key-stdin", "--clear-model-key"}} {
		if _, stderr, code := run(t, d, append([]string{"env", "set"}, bad...)...); code != exitUsage {
			t.Errorf("%v: exit %d (%s), want 2", bad, code, stderr)
		}
	}
	for _, bad := range []string{"yes", "ON", "false", ""} {
		f.calls = nil
		_, stderr, code := run(t, d, "env", "set", "--github-cli", bad, "--network-tier", "full")
		if code != exitUsage || !strings.Contains(stderr, "--github-cli takes on or off") || len(f.calls) != 0 {
			t.Errorf("--github-cli %q: exit %d, %d requests, stderr %q; want a usage error naming on and off and nothing sent", bad, code, len(f.calls), stderr)
		}
	}
	for _, bad := range []struct{ flag, value, want string }{
		{"--automations-github-cli", "yes", "--automations-github-cli takes on, off or inherit"},
		{"--automations-github-cli", "", "--automations-github-cli takes on, off or inherit"},
		{"--github-cli-mandatory", "inherit", "--github-cli-mandatory takes on or off"},
		{"--github-cli-mandatory", "true", "--github-cli-mandatory takes on or off"},
	} {
		f.calls = nil
		_, stderr, code := run(t, d, "env", "set", bad.flag, bad.value, "--network-tier", "full")
		if code != exitUsage || !strings.Contains(stderr, bad.want) || len(f.calls) != 0 {
			t.Errorf("%s %q: exit %d, %d requests, stderr %q; want a usage error and nothing sent", bad.flag, bad.value, code, len(f.calls), stderr)
		}
	}
}

// TestEnvShowsGitHubCLI: `bex agent env` words the setting, and -o json
// prints the API's githubCliEnabled as it came (w10/m524).
func TestEnvShowsGitHubCLI(t *testing.T) {
	for _, tc := range []struct {
		enabled bool
		line    string
	}{
		{true, `(?m)^GitHub CLI\s+on$`},
		{false, `(?m)^GitHub CLI\s+off \(sessions get no gh; Git pushes and the bex tools still work\)$`},
	} {
		f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-environment": answer(http.StatusOK,
			map[string]any{"networkTier": "registries", "modelSource": "platform", "githubCliEnabled": tc.enabled})})
		stdout, stderr, code := run(t, f.deps(), "-o", "text", "env")
		if code != 0 || !regexp.MustCompile(tc.line).MatchString(stdout) {
			t.Errorf("githubCliEnabled %v: exit %d (%s):\n%s", tc.enabled, code, stderr, stdout)
		}
		stdout, stderr, code = run(t, f.deps(), "-o", "json", "env")
		var got map[string]any
		if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || got["githubCliEnabled"] != tc.enabled {
			t.Errorf("githubCliEnabled %v: -o json exit %d (%s), %v:\n%s", tc.enabled, code, stderr, err, stdout)
		}
	}
}

// TestEnvShowsTheGitHubCLIBindings: `bex agent env` marks a mandatory gh
// off and words the automations default, and -o json prints the API's
// fields as they came (w10/m561).
func TestEnvShowsTheGitHubCLIBindings(t *testing.T) {
	for _, tc := range []struct {
		env        map[string]any
		gh, robots string
	}{
		{map[string]any{"githubCliEnabled": false, "githubCliMandatory": true, "automationsGithubCliEnabled": nil},
			`off \(mandatory; sessions get no gh; Git pushes and the bex tools still work\)`, "inherit"},
		{map[string]any{"githubCliEnabled": false, "githubCliMandatory": false, "automationsGithubCliEnabled": true},
			`off \(sessions get no gh; Git pushes and the bex tools still work\)`, "on"},
		{map[string]any{"githubCliEnabled": true, "githubCliMandatory": false, "automationsGithubCliEnabled": false}, "on", "off"},
		// Mandatory has no effect while gh is on, but says what an off would be.
		{map[string]any{"githubCliEnabled": true, "githubCliMandatory": true}, `on \(an off would be mandatory\)`, "inherit"},
		// An automations on stored before the off was made mandatory does not
		// turn gh back on.
		{map[string]any{"githubCliEnabled": false, "githubCliMandatory": true, "automationsGithubCliEnabled": true},
			`off \(mandatory; .*\)`, `on \(the workspace's mandatory off wins\)`},
	} {
		env := map[string]any{"networkTier": "registries", "modelSource": "platform"}
		maps.Copy(env, tc.env)
		f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-environment": answer(http.StatusOK, env)})
		stdout, stderr, code := run(t, f.deps(), "-o", "text", "env")
		if code != 0 || !regexp.MustCompile(`(?m)^GitHub CLI\s+`+tc.gh+`$`).MatchString(stdout) ||
			!regexp.MustCompile(`(?m)^Automations GitHub CLI\s+`+tc.robots+`$`).MatchString(stdout) {
			t.Errorf("%v: exit %d (%s):\n%s", tc.env, code, stderr, stdout)
		}
		stdout, stderr, code = run(t, f.deps(), "-o", "json", "env")
		var got map[string]any
		if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || got["githubCliMandatory"] != tc.env["githubCliMandatory"] ||
			got["automationsGithubCliEnabled"] != tc.env["automationsGithubCliEnabled"] {
			t.Errorf("%v: -o json exit %d (%s), %v:\n%s", tc.env, code, stderr, err, stdout)
		}
	}
}

// TestEnvShowsTheEnabledModels: `bex agent env` lists the models members may
// choose with the catalog's default marked, the ones an admin turned off, the
// ones off because they are new in the catalog (w10/m568), and a saved
// default that is off with the model that runs instead (w10/m527). A bex-api
// that predates the list offers every catalog model, and one that predates
// newModels reads every off model as an admin's.
func TestEnvShowsTheEnabledModels(t *testing.T) {
	catalog := []any{"deepseek/deepseek-v4.1-flash-1017", "anthropic/claude-haiku-5.5", "anthropic/claude-opus-5.5"}
	for _, tc := range []struct {
		name  string
		env   map[string]any
		lines []string
		not   string
	}{
		{"an older bex-api", map[string]any{"models": catalog}, []string{
			`(?m)^Default model\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default\)$`,
			`(?m)^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\), anthropic/claude-haiku-5.5, anthropic/claude-opus-5.5$`,
		}, "Models off"},
		{"one model off", map[string]any{"models": catalog, "enabledModels": catalog[:2], "defaultModel": "anthropic/claude-haiku-5.5"}, []string{
			`(?m)^Default model\s+anthropic/claude-haiku-5.5$`,
			`(?m)^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\), anthropic/claude-haiku-5.5$`,
			`(?m)^Models off\s+anthropic/claude-opus-5.5 \(turned off by an admin\)$`,
		}, ""},
		{"the default off", map[string]any{"models": catalog, "enabledModels": catalog[:1], "defaultModel": "anthropic/claude-opus-5.5"}, []string{
			`(?m)^Default model\s+anthropic/claude-opus-5.5 \(turned off: sessions run deepseek/deepseek-v4.1-flash-1017, the platform default\)$`,
			`(?m)^Models off\s+anthropic/claude-haiku-5.5, anthropic/claude-opus-5.5 \(turned off by an admin\)$`,
		}, ""},
		// w10/m568: a model off because it joined the catalog after the list
		// was narrowed reads apart from the one an admin turned off.
		{"a model new in the catalog", map[string]any{"models": catalog, "enabledModels": catalog[:1], "newModels": []any{catalog[2]}}, []string{
			`(?m)^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\)$`,
			`(?m)^Models off\s+anthropic/claude-haiku-5.5 \(turned off by an admin\); anthropic/claude-opus-5.5 \(new in the catalog\)$`,
		}, ""},
		{"only models new in the catalog off", map[string]any{"models": catalog, "enabledModels": catalog[:2], "newModels": []any{catalog[2]}}, []string{
			`(?m)^Models off\s+anthropic/claude-opus-5.5 \(new in the catalog\)$`,
		}, ""},
		{"a default the catalog dropped", map[string]any{"models": catalog, "enabledModels": catalog, "defaultModel": "anthropic/claude-sonnet-4.5"}, []string{
			`(?m)^Default model\s+anthropic/claude-sonnet-4.5 \(no longer offered: sessions run deepseek/deepseek-v4.1-flash-1017, the platform default\)$`,
		}, "Models off"},
		{"the workspace's own key", map[string]any{"models": []any{}, "enabledModels": []any{}, "defaultModel": "claude-opus-4-1", "modelKeySet": true}, []string{
			`(?m)^Default model\s+claude-opus-4-1$`,
		}, "Models"},
		// w10/m573: under a filter by provider the allowed providers print,
		// and a model of another provider is off because of the filter.
		{"a filter by provider", map[string]any{"models": append(append([]any{}, catalog...), "moonshotai/kimi-k3"), "enabledModels": catalog, "newModels": []any{}, "enabledProviders": []any{"anthropic"}}, []string{
			`(?m)^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\), anthropic/claude-haiku-5.5, anthropic/claude-opus-5.5$`,
			`(?m)^Providers\s+anthropic \(members may choose every model of these providers, a later one included\)$`,
			`(?m)^Models off\s+moonshotai/kimi-k3 \(provider not allowed\)$`,
		}, ""},
		{"a list by model", map[string]any{"models": catalog, "enabledModels": catalog[:2], "newModels": []any{}, "enabledProviders": nil}, []string{
			`(?m)^Models off\s+anthropic/claude-opus-5.5 \(turned off by an admin\)$`,
		}, "Providers"},
		// w10/m592: the mode prints above the models, and an allowlist that
		// lists every earlier model reads a later one as new.
		{"allow all models", map[string]any{"models": catalog, "enabledModels": catalog, "newModels": []any{}, "allowAllModels": true}, []string{
			`(?m)^Models allowed\s+all \(a model added to the catalog later included\)\n^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\), anthropic/claude-haiku-5.5, anthropic/claude-opus-5.5$`,
		}, "Models off"},
		{"an allowlist of every earlier model", map[string]any{"models": catalog, "enabledModels": catalog[:2], "newModels": []any{catalog[2]}, "allowAllModels": false}, []string{
			`(?m)^Models allowed\s+allowlist \(a model added to the catalog later stays off until an admin turns it on\)$`,
			`(?m)^Models off\s+anthropic/claude-opus-5.5 \(new in the catalog\)$`,
		}, ""},
		{"a bex-api before the mode", map[string]any{"models": catalog, "enabledModels": catalog, "newModels": []any{}}, []string{
			`(?m)^Models\s+deepseek/deepseek-v4.1-flash-1017 \(the platform default, always on\), anthropic/claude-haiku-5.5, anthropic/claude-opus-5.5$`,
		}, "Models allowed"},
		{"by provider", map[string]any{"models": catalog, "enabledModels": catalog, "newModels": []any{}, "enabledProviders": []any{"deepseek", "anthropic"}, "allowAllModels": false}, []string{
			`(?m)^Models allowed\s+by provider \(a later model of an allowed provider included\)$`,
		}, ""},
	} {
		tc.env["networkTier"], tc.env["modelSource"] = "registries", "platform"
		f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-environment": answer(http.StatusOK, tc.env)})
		stdout, stderr, code := run(t, f.deps(), "-o", "text", "env")
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tc.name, code, stderr)
		}
		for _, line := range tc.lines {
			if !regexp.MustCompile(line).MatchString(stdout) {
				t.Errorf("%s: no line %s:\n%s", tc.name, line, stdout)
			}
		}
		if tc.not != "" && regexp.MustCompile(`(?m)^`+tc.not+`\s`).MatchString(stdout) {
			t.Errorf("%s: printed %q:\n%s", tc.name, tc.not, stdout)
		}
	}
}

// TestModelsListsOnlyTheOfferedModels: `bex agent models` prints the models
// the server offers, so a model an admin turned off is not listed (w10/m527).
func TestModelsListsOnlyTheOfferedModels(t *testing.T) {
	f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-sessions/capabilities": answer(http.StatusOK, map[string]any{
		"ready": true, "github": map[string]any{"connected": true, "accountLogin": "acme"},
		"agents": []any{map[string]any{"id": "claude", "label": "Claude Code", "modelKeyReady": true,
			"model": "deepseek/deepseek-v4.1-flash-1017", "models": []string{"deepseek/deepseek-v4.1-flash-1017", "anthropic/claude-haiku-5.5"}}},
	})})
	stdout, stderr, code := run(t, f.deps(), "-o", "text", "models")
	if code != 0 || !strings.Contains(stdout, "Models claude can run (--model ID):\n  deepseek/deepseek-v4.1-flash-1017 (default)\n  anthropic/claude-haiku-5.5\n") ||
		strings.Contains(stdout, "opus") {
		t.Fatalf("models: exit %d (%s):\n%s", code, stderr, stdout)
	}
}

func TestModels(t *testing.T) {
	catalog := []string{"deepseek/deepseek-v4.1-flash-1017", "anthropic/claude-sonnet-5.5", "anthropic/claude-opus-5.5"}
	f := newRouteFake(t, map[string]http.HandlerFunc{"GET /v1/agent-sessions/capabilities": answer(http.StatusOK, map[string]any{
		"ready": true, "github": map[string]any{"connected": true, "accountLogin": "acme"},
		"agents": []any{map[string]any{"id": "claude", "label": "Claude Code", "modelKeyReady": true, "model": catalog[1], "models": catalog},
			map[string]any{"id": "deepseek", "label": "DeepSeek", "modelKeyReady": true, "model": "~deepseek/deepseek-flash-latest", "models": []string{"~deepseek/deepseek-flash-latest"}},
			map[string]any{"id": "codex", "label": "Codex", "modelKeyReady": false, "model": nil, "models": []string{}}},
		// A made-up third template: the CLI prints what the server lists.
		"defaultTemplate": "agent-4c-8g", "templates": []any{
			map[string]any{"name": "agent", "cpu": 2, "memoryGb": 4},
			map[string]any{"name": "agent-4c-8g", "cpu": 4, "memoryGb": 8},
			map[string]any{"name": "agent-half", "cpu": 0.5, "memoryGb": 0.5},
		},
	})})
	stdout, _, code := run(t, f.deps(), "-o", "text", "models")
	if code != 0 || !strings.Contains(stdout, "connected (acme)") || !strings.Contains(stdout, "codex") || !strings.Contains(stdout, "needs the workspace's own model key") {
		t.Fatalf("models:\n%s", stdout)
	}
	// Each agent's model, and the catalog of the one that offers a choice
	// with its default marked (w10/m516).
	for _, want := range []string{
		"Claude Code  yes", catalog[1] + "\n", "~deepseek/deepseek-flash-latest\n", "the provider's default (any model its provider serves)",
		"Models claude can run (--model ID):\n  " + catalog[0] + "\n  " + catalog[1] + " (default)\n  " + catalog[2] + "\n",
		"Sandbox templates (--template NAME):\n  agent        2 CPU, 4 GB\n  agent-4c-8g  4 CPU, 8 GB (default)\n  agent-half   0.5 CPU, 0.5 GB\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("models output lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "Models deepseek") {
		t.Errorf("a fixed-model agent listed a choice:\n%s", stdout)
	}
	if got := f.only(t).query; got != "ownerId=tea-ws" {
		t.Fatalf("query %q", got)
	}
}

// TestConfigContractFixtureDecodes reads the shapes ADR106 D4/D8 decode from
// the fixture the backend twin checks against the real types.
func TestConfigContractFixtureDecodes(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/agent-cli-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Session          session           `json:"session"`
		Tree             sessionTree       `json:"tree"`
		ModelCost        modelCost         `json:"modelCost"`
		Skill            agentSkill        `json:"skill"`
		SkillVersionList skillVersionList  `json:"skillVersionList"`
		Environment      agentEnvironment  `json:"environment"`
		SecretList       agentSecretList   `json:"secretList"`
		Capabilities     agentCapabilities `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if golden.Session.ParentSessionID == "" || golden.Session.Depth != 1 {
		t.Fatalf("session lineage lost: %+v", golden.Session)
	}
	if len(golden.Tree.Sessions) != 1 || golden.Tree.Sessions[0].Outcome == nil || golden.Tree.Sessions[0].Outcome.Cost.TotalUSD == "" {
		t.Fatalf("tree lost: %+v", golden.Tree)
	}
	if c := golden.ModelCost; c.CostUSD == "" || c.ModelSource == "" || len(c.Turns) != 1 || c.Turns[0].InputTokens == 0 || len(c.Turns[0].Models) != 1 {
		t.Fatalf("model cost lost: %+v", c)
	}
	if s := golden.Skill; s.Name == "" || s.Content == "" || s.Version != 2 || len(s.Triggers) != 2 {
		t.Fatalf("skill lost: %+v", s)
	}
	if v := golden.SkillVersionList; len(v.Versions) != 1 || v.Versions[0].ShortID == "" || !v.Versions[0].Current || v.NextCursor == "" {
		t.Fatalf("skill versions lost: %+v", v)
	}
	if e := golden.Environment; e.NetworkTier == "" || e.AgentModelMonthlySpendCapUSD == nil || e.TrustTier == nil || len(e.CustomHosts) != 1 || len(e.Models) != 3 ||
		e.DefaultTemplate != "agent-4c-8g" || len(e.Templates) != 2 || e.Templates[1].MemoryGB != 8 || e.GitHubCLIEnabled == nil || *e.GitHubCLIEnabled ||
		len(e.EnabledModels) != 2 || len(e.NewModels) != 1 || e.AllowAllModels == nil || *e.AllowAllModels || e.EnabledProviders != nil || e.AutomationsGitHubCLIEnabled == nil || *e.AutomationsGitHubCLIEnabled || !e.GitHubCLIMandatory {
		t.Fatalf("environment lost: %+v", e)
	}
	if l := golden.SecretList; len(l.Secrets) != 1 || l.Secrets[0].Name == "" {
		t.Fatalf("secret list lost: %+v", l)
	}
	if c := golden.Capabilities; !c.Ready || !c.GitHub.Connected || c.GitHub.AccountLogin == "" || len(c.Agents) != 2 || !c.Agents[0].ModelKeyReady ||
		c.Agents[0].Model == nil || len(c.Agents[0].Models) != 3 || len(c.Agents[1].Models) != 1 || len(c.Templates) != 2 || c.Templates[0].CPU != 2 || c.DefaultTemplate != "agent-4c-8g" {
		t.Fatalf("capabilities lost: %+v", c)
	}
}

// w10/m599: `bex agent update --github-cli` changes a session's own gh
// binding with PATCH /v1/agent-sessions/{id}, inherit sending the explicit
// null; `get` shows the binding, inherit included; a member's change prints
// the admin_required refusal; and no flag is a usage error.
func TestUpdateChangesTheSessionGitHubCLI(t *testing.T) {
	var member bool
	var stored any
	view := func(id string) map[string]any {
		v := sessionJSON(id, stateSucceeded)
		v["repo"] = "acme/api"
		config := map[string]any{"agent": "claude"}
		if stored != nil {
			config["githubCli"] = stored
		}
		v["agentConfig"] = config
		return v
	}
	f := newRouteFake(t, map[string]http.HandlerFunc{
		"PATCH /v1/agent-sessions/{id}": func(w http.ResponseWriter, r *http.Request) {
			if member {
				writeJSON(w, http.StatusForbidden, map[string]any{"code": "AGENT_SESSION_GITHUB_CLI_LOCKED",
					"message": "only a workspace admin chooses or changes gh for an automation or a session; leave it out to inherit, or unchanged on an update",
					"params":  map[string]any{"field": "agentConfig.githubCli", "reason": "admin_required"}})
				return
			}
			var body struct {
				AgentConfig map[string]any `json:"agentConfig"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			stored = body.AgentConfig["githubCli"]
			writeJSON(w, http.StatusOK, view(r.PathValue("id")))
		},
		"GET /v1/agent-sessions/{id}": func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, view(r.PathValue("id")))
		},
	})
	d := f.deps()
	getShows := func(t *testing.T, want string) {
		t.Helper()
		stdout, stderr, code := run(t, d, "-o", "text", "get", "ags-root")
		if code != 0 || !regexp.MustCompile(`GitHub CLI\s+`+want+`\n`).MatchString(stdout) {
			t.Fatalf("get: exit %d, stdout\n%s\nstderr %s; want GitHub CLI %s", code, stdout, stderr, want)
		}
	}
	getShows(t, "inherit")
	for _, value := range []string{"off", "on", "inherit"} {
		stdout, stderr, code := run(t, d, "-o", "text", "update", "ags-root", "--github-cli", value)
		if code != 0 || !regexp.MustCompile(`GitHub CLI\s+`+value+`\n`).MatchString(stdout) {
			t.Fatalf("update --github-cli %s: exit %d, stdout\n%s\nstderr %s", value, code, stdout, stderr)
		}
		getShows(t, value)
	}
	var bodies []string
	for _, c := range f.callsTo(http.MethodPatch) {
		bodies = append(bodies, asJSON(t, c.body))
	}
	if want := `{"agentConfig":{"githubCli":false}} {"agentConfig":{"githubCli":true}} {"agentConfig":{"githubCli":null}}`; strings.Join(bodies, " ") != want {
		t.Fatalf("PATCH bodies\n got %v\nwant %s", bodies, want)
	}
	if _, stderr, code := run(t, d, "update", "ags-root"); code != exitUsage || !strings.Contains(stderr, "--github-cli") {
		t.Fatalf("update with no setting: exit %d: %s", code, stderr)
	}
	if _, stderr, code := run(t, d, "update", "ags-root", "--github-cli", "maybe"); code != exitUsage {
		t.Fatalf("update --github-cli maybe: exit %d: %s", code, stderr)
	}
	member = true
	_, stderr, code := run(t, d, "update", "ags-root", "--github-cli", "off")
	if code != 1 || !strings.Contains(stderr, "AGENT_SESSION_GITHUB_CLI_LOCKED") || !strings.Contains(stderr, "only a workspace admin") {
		t.Fatalf("a member's update: exit %d, stderr %q", code, stderr)
	}
	if len(f.callsTo(http.MethodPatch)) != 4 {
		t.Fatalf("PATCH calls = %d, want the three changes and the member's", len(f.callsTo(http.MethodPatch)))
	}
}
