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

package logs

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template"
)

// appLevelCorpus is every severity shape the shipper's app_logs pipeline
// distinguishes, with the level it stores: a line with no severity it knows
// reads Render's `info` (w4/838).
var appLevelCorpus = []struct{ line, want string }{
	{`{"level":"error","msg":"boom"}`, "error"},
	{`{"level":"ERROR"}`, "error"},
	{`  {"level":"warn"}`, "warning"},
	{`{"level":"notice"}`, "notice"},
	{`{"level":"NOTICE"}`, "notice"},
	{`{"level":"critical"}`, "critical"},
	{`{"severity":"ALERT"}`, "alert"},
	{`{"level":"emergency"}`, "emergency"},
	{`{"level":"fatal"}`, "error"},
	{`level=emerg msg=down`, "emergency"},
	{`{"level":"trace"}`, "debug"},
	{`{"level":30,"msg":"pino info"}`, "info"},
	{`{"level":50}`, "error"},
	{`{"level":60}`, "error"},
	{`{"level":20}`, "debug"},
	{`{"level":35}`, "info"},
	{`{"level":30.5}`, "info"},
	{`{"level":"verbose"}`, "info"},
	{`level=custom-value msg=unrecognised`, "info"},
	{`{"severity":"WARNING","message":"gcp"}`, "warning"},
	{`{"level":"","severity":"error"}`, "error"},
	{`{"level":"info","severity":"error"}`, "info"},
	{`{"level":"verbose","severity":"error"}`, "info"},
	{`{"level":null,"severity":"debug"}`, "debug"},
	{`{"level":""}`, "info"},
	{`{"severity":""}`, "info"},
	{`{"level":"","severity":""}`, "info"},
	{`{"level":true}`, "info"},
	{`{"level":["error"]}`, "info"},
	{`{"Level":"error"}`, "info"},
	{`{"log":{"level":"error"}}`, "info"},
	{`{"msg":"no severity"}`, "info"},
	{`{"level":"error"} trailing`, "info"},
	{`{not json level=error`, "info"},
	{`time=2026-07-05T00:00:01Z level=WARN msg="disk low"`, "warning"},
	{`level=error msg=boom`, "error"},
	{`severity=crit`, "critical"},
	{`level="info" msg=quoted`, "info"},
	{`level="error"`, "error"},
	{`level= msg=empty`, "info"},
	{`level= severity=debug`, "debug"},
	{`level=info level=error`, "error"},
	{`msg="unterminated level=error`, "info"},
	{`a=b"c level=error`, "info"},
	{`level=info a=b"c`, "info"},
	{`=x level=error`, "info"},
	{`xlevel=error`, "info"},
	{"\tlevel=debug", "debug"},
	{"\f{\"level\":\"error\"}", "info"}, // \s, not JSON whitespace: neither stage reads it
	{`plain text with the word error in it`, "info"},
	{`ERROR: something failed`, "info"},
	{`[error] bracketed`, "info"},
	// Render's own lines (docs/ADR018/logs.md): a native instance's narrated
	// start, a package manager's failure and a Python traceback on stderr.
	{"\x1b[32m\x1b[1m==>\x1b(B\x1b[m \x1b[1mRunning 'pnpm --filter @tretta/server start'\x1b(B\x1b[m", "info"},
	{"[ERR_PNPM_RECURSIVE_RUN_FIRST_FAIL] @tretta/server@0.0.0 start: `node dist/index.js`", "info"},
	{`RuntimeError: another event worker owns the allocation`, "info"},
	{``, "info"},
}

func TestAppLineLevelClassifiesLikeTheShipper(t *testing.T) {
	for _, tc := range appLevelCorpus {
		if got := appLineLevel(tc.line); got != tc.want {
			t.Errorf("appLineLevel(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

// shipperProcessBlock returns the lines of log-shipper.yaml's
// `loki.process "<name>"` block up to its forward_to: "app_logs" stamps an App
// line's level, "build_logs" a build line's.
func shipperProcessBlock(t *testing.T, name string) []string {
	t.Helper()
	path := findRepoFile(t, filepath.Join("deploy", "gitops", "base", "log-shipper.yaml"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(data), "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == `loki.process "`+name+`" {` })
	if start < 0 {
		t.Fatalf(`log-shipper.yaml has no loki.process %q block`, name)
	}
	end := slices.IndexFunc(lines[start:], func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "forward_to =") })
	if end < 0 {
		t.Fatalf(`the %s block has no forward_to line`, name)
	}
	return lines[start : start+end]
}

// stageBody returns the lines inside the first `<stage> {` block at or after
// from — up to the `}` at the stage line's own indentation (a brace inside a
// selector string is not structure) — and the index after it.
func stageBody(t *testing.T, block []string, stage string, from int) ([]string, int) {
	t.Helper()
	for i := from; i < len(block); i++ {
		if strings.TrimSpace(block[i]) != stage+" {" {
			continue
		}
		closing := block[i][:len(block[i])-len(strings.TrimLeft(block[i], " "))] + "}"
		for j := i + 1; j < len(block); j++ {
			if strings.TrimRight(block[j], " ") == closing {
				return block[i+1 : j], j + 1
			}
		}
	}
	t.Fatalf("the shipper block has no %s stage after line %d", stage, from)
	return nil, 0
}

var riverField = regexp.MustCompile(`^(\w+)\s*=\s*"((?:[^"\\]|\\.)*)",?$`)

func riverFields(body []string) map[string]string {
	fields := map[string]string{}
	for _, l := range body {
		if m := riverField.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			fields[m[1]] = m[2]
		}
	}
	return fields
}

// TestAppLineLevelMatchesShipper is the drift guard for applevel.go: it reads
// the deployed app_logs pipeline and fails when its severity fields, its
// logfmt gate, its default bucket or its normalization template stop agreeing
// with the Go copy — executing the real template, as Alloy does, over the
// fields each corpus line yields. A Render sandbox's command output is levelled
// as an App line, Render's `info` included (w4/842), so render_sandbox_logs is
// held to the same copy.
func TestAppLineLevelMatchesShipper(t *testing.T) {
	for _, pipeline := range []string{"app_logs", "render_sandbox_logs"} {
		t.Run(pipeline, func(t *testing.T) { checkShipperLevel(t, pipeline) })
	}
}

func checkShipperLevel(t *testing.T, pipeline string) {
	block := shipperProcessBlock(t, pipeline)

	jsonBody, next := stageBody(t, block, "stage.json", 0)
	if got := riverFields(jsonBody); !maps.Equal(got, map[string]string{"level": "level", "severity": "severity"}) {
		t.Errorf("stage.json expressions = %v, want level and severity (jsonSeverity reads exactly these)", got)
	}

	matchBody, next := stageBody(t, block, "stage.match", next)
	var selector string
	for _, l := range matchBody {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "selector =") {
			selector = strings.Trim(strings.TrimSpace(strings.TrimPrefix(l, "selector =")), "`")
		}
	}
	lineFilters := regexp.MustCompile(`(!~|\|~) "((?:[^"\\]|\\.)*)"`).FindAllStringSubmatch(selector, -1)
	if len(lineFilters) != 2 || lineFilters[0][1] != "!~" || lineFilters[1][1] != "|~" {
		t.Fatalf("stage.match selector %q: want one !~ filter then one |~ filter", selector)
	}
	for i, re := range []*regexp.Regexp{shipperJSONLine, shipperLogfmtLine} {
		pattern, err := strconv.Unquote(`"` + lineFilters[i][2] + `"`)
		if err != nil || pattern != re.String() {
			t.Errorf("stage.match line filter %d = %q (%v), want %q", i, pattern, err, re.String())
		}
	}
	logfmtBody, _ := stageBody(t, matchBody, "stage.logfmt", 0)
	if len(logfmtBody) != 1 || strings.TrimSpace(logfmtBody[0]) != `mapping = { level = "", severity = "" }` {
		t.Errorf("stage.logfmt = %q, want the level and severity keys under their own names", logfmtBody)
	}

	templateBody, next := stageBody(t, block, "stage.template", next)
	if source := riverFields(templateBody)["source"]; source != "level" {
		t.Fatalf(`the %s block's stage.template source = %q, want "level"`, pipeline, source)
	}
	var tmplText string
	for _, l := range templateBody {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "template =") {
			tmplText = l
		}
	}
	staticBody, _ := stageBody(t, block, "stage.static_labels", next)
	staticLevel := riverFields(staticBody)["level"]
	if staticLevel != appDefaultLevel {
		t.Errorf("stage.static_labels level = %q, want %q (appLineLevel's default)", staticLevel, appDefaultLevel)
	}

	tmpl := parseShipperTemplate(t, tmplText)
	for _, tc := range appLevelCorpus {
		fields := map[string]string{}
		extract := func(k, v string) {
			if k == "level" || k == "severity" {
				fields[k] = v
			}
		}
		if shipperJSONLine.MatchString(tc.line) {
			jsonSeverity(tc.line, extract)
		} else if shipperLogfmtLine.MatchString(tc.line) {
			scanLogfmt(tc.line, extract)
		}
		if got, want := appLineLevel(tc.line), alloyLevel(tmpl, fields, tc.line, staticLevel); got != want {
			t.Errorf("line %q (fields %v): appLineLevel = %q, the shipper's template gives %q", tc.line, fields, got, want)
		}
	}

	// The whole vocabulary, in any case: every severity the Go copy knows
	// stores the same level through the shipper's template, and the template
	// knows no other (a word missing from the map would read the default here).
	for word, level := range shipperLevelBuckets {
		for _, spelling := range []string{word, strings.ToUpper(word)} {
			if got := alloyLevel(tmpl, map[string]string{"level": spelling}, "", staticLevel); got != level {
				t.Errorf("level %q: the shipper's template stores %q, shipperLevelBuckets %q", spelling, got, level)
			}
		}
	}
	for _, word := range []string{"verbose", "information", "70", "fatal1", ""} {
		if got := alloyLevel(tmpl, map[string]string{"level": word}, "", staticLevel); got != appDefaultLevel {
			t.Errorf("level %q: the shipper's template stores %q, want %q", word, got, appDefaultLevel)
		}
	}
	// The template itself writes the default, so a line reads it whatever
	// the static default says: no line is left without a level label.
	for _, fields := range []map[string]string{{}, {"level": ""}, {"severity": ""}, {"level": "", "severity": ""}} {
		if got := alloyLevel(tmpl, fields, "a plain line", ""); got != appDefaultLevel {
			t.Errorf("fields %v: the shipper's template stores %q, want %q", fields, got, appDefaultLevel)
		}
	}
}

// TestShipperStoresEachRenderLevel pins the stored vocabulary to Render's
// (render.com/docs/logging; its `level` label values, w3/086): each of the
// eight levels stores under its own name, never folded into another, so a
// `notice` line reads `notice` and a `critical` line `critical`. A line with
// none reads `info` (w4/838), so the level label's budget is those eight.
func TestShipperStoresEachRenderLevel(t *testing.T) {
	render := []string{"debug", "info", "notice", "warning", "error", "critical", "alert", "emergency"}
	for _, level := range render {
		if got := shipperLevelBuckets[level]; got != level {
			t.Errorf("a %q line stores %q, want %q", level, got, level)
		}
	}
	stored := slices.Sorted(maps.Values(shipperLevelBuckets))
	if got := slices.Compact(stored); !slices.Equal(got, slices.Sorted(slices.Values(render))) {
		t.Errorf("stored levels = %v, want exactly Render's eight %v", got, render)
	}
}

// parseShipperTemplate recovers the template Alloy runs from its River line:
// Helm's tpl pass renders the escape actions to literal braces and River
// unquotes `\"` (see shipperPipelineTemplate). ToLower is Alloy's.
func parseShipperTemplate(t *testing.T, line string) *template.Template {
	t.Helper()
	text := line[strings.IndexByte(line, '"')+1 : strings.LastIndexByte(line, '"')]
	text = strings.ReplaceAll(text, `{{ "{{" }}`, "{{")
	text = strings.ReplaceAll(text, `{{ "}}" }}`, "}}")
	text = strings.ReplaceAll(text, `\"`, `"`)
	tmpl, err := template.New("level").Funcs(template.FuncMap{"ToLower": strings.ToLower}).Parse(text)
	if err != nil {
		t.Fatalf("the level template does not parse (%q): %v", text, err)
	}
	return tmpl
}

// alloyLevel is the rest of the pipeline after extraction, as Alloy runs it:
// stage.template (`.Value` is the source field; a failed execution leaves the
// extracted map alone; an empty result deletes the field), then
// stage.static_labels' default (staticLevel) overwritten by stage.labels, whose
// empty value Alloy omits.
func alloyLevel(tmpl *template.Template, fields map[string]string, line, staticLevel string) string {
	data := map[string]any{"Entry": line}
	for k, v := range fields {
		data[k] = v
		if k == "level" {
			data["Value"] = v
		}
	}
	var out strings.Builder
	if err := tmpl.Execute(&out, data); err == nil {
		if out.Len() == 0 {
			delete(fields, "level")
		} else {
			fields["level"] = out.String()
		}
	}
	if level, ok := fields["level"]; ok {
		return level
	}
	return staticLevel
}
