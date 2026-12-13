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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// answer is what one surface said to one filter: a refusal with its sentence,
// or the ids it listed.
type answer struct {
	refused bool
	message string
	status  string
}

func (a answer) String() string {
	if a.refused {
		return fmt.Sprintf("refused(%s) %q", a.status, a.message)
	}
	return "ok"
}

// filterCase is one input sent to every surface of a twin: the REST query
// parameters it sets (a surface applies it when it declares all of them).
type filterCase struct {
	name   string
	params [][2]string
	// refused is whether the contract (Render's, or ADR006's rule for an
	// inverted window) refuses the input, so a case every
	// surface accepts alike still fails: `limit 101` is a limit the logs
	// list admits (1 to 1000) and a cursor REST cannot judge without a page.
	refused bool
}

// refusalSentence strips the prefix some surfaces lead a refusal with, so the
// same sentence compares equal.
func refusalSentence(message string) string {
	message = strings.TrimPrefix(message, "bad request: ")
	return strings.TrimSpace(message)
}

type censusEnv struct {
	t         *testing.T
	h         http.Handler
	cs        *mcp.ClientSession
	schema    *graphql.Schema
	ctx       context.Context
	mcpArgs   map[string]map[string]bool
	mcpArrays map[string][]string
	pin       *renderMCPContract
}

func newCensusEnv(t *testing.T) *censusEnv {
	t.Helper()
	at := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC)
	base := &core.Base{
		Client: fakeClient(eventsApp(),
			tenantBuildSource("tea-a", "bds-aaaaaaaaaaaaaaaaaaaa", "alpha"),
			tenantBuildSource("tea-a", "bds-bbbbbbbbbbbbbbbbbbbb", "beta"),
			tenantBuildSource("tea-a", "bds-cccccccccccccccccccc", "gamma"),
			tenantWebApp("tea-a", "srv-aaaaaaaaaaaaaaaaaaaa", "api"),
			tenantWebApp("tea-a", "srv-bbbbbbbbbbbbbbbbbbbb", "worker")), Namespace: "default", Authz: &fakeChecker{allow: true},
		Workspace: coretest.Workspaces{"tea-a"},
		Clock:     func() time.Time { return at },
	}
	sandboxUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// A list that is not refused first reads the runtime; it has none here.
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(sandboxUpstream.Close)
	h, srv := serverWith(t, base, Deps{EventStore: eventFixture(at), JobStore: &listQueryJobStore{},
		SandboxClient:          sandbox.NewClient(sandboxUpstream.URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter, PodLogs: staticLogs(map[string][]string{}),
		LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) { return nil, nil }})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	pin, err := loadRenderMCPContract()
	if err != nil {
		t.Fatal(err)
	}
	env := &censusEnv{t: t, h: h, cs: mcpSessionAs(t, srv, "user-1"), schema: &schema, pin: pin,
		ctx: core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodSession})}
	env.mcpArgs = map[string]map[string]bool{}
	env.mcpArrays = map[string][]string{}
	for _, bt := range enumerateBexTools(t) {
		args := map[string]bool{}
		for _, a := range bt.Args {
			args[a] = true
			if slices.Contains(bt.Types[a], "array") {
				env.mcpArrays[bt.Name] = append(env.mcpArrays[bt.Name], a)
			}
		}
		env.mcpArgs[bt.Name] = args
	}
	return env
}

func (e *censusEnv) rest(path string, q url.Values) answer {
	e.t.Helper()
	target := "/v1/" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	rec := do(e.t, e.h, http.MethodGet, target, testToken, "")
	if rec.Code < 400 {
		return answer{}
	}
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return answer{refused: true, status: fmt.Sprint(rec.Code), message: refusalSentence(body.Message)}
}

func gqlLiteral(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (e *censusEnv) graphql(field string, args map[string]any) answer {
	e.t.Helper()
	def := e.schema.QueryType().Fields()[field]
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+": "+gqlLiteral(args[k]))
	}
	query := "{ " + field
	if len(parts) > 0 {
		query += "(" + strings.Join(parts, ", ") + ")"
	}
	query += gqlSelection(def.Type) + " }"
	res := graphql.Do(graphql.Params{Schema: *e.schema, RequestString: query, Context: e.ctx})
	if len(res.Errors) == 0 {
		return answer{}
	}
	return answer{refused: true, status: "gql", message: refusalSentence(res.Errors[0].Message)}
}

func (e *censusEnv) mcp(tool string, args map[string]any) answer {
	e.t.Helper()
	res, err := e.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return answer{refused: true, status: "mcp-protocol", message: refusalSentence(err.Error())}
	}
	if !res.IsError {
		return answer{}
	}
	return answer{refused: true, status: "mcp", message: refusalSentence(rendertest.MCPText(e.t, res))}
}

// restFilterParams is the query parameters the pinned OpenAPI declares for op,
// with whether each is an enum.
func restFilterParams(t *testing.T, opID string) map[string]bool {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, item := range contract.document.Paths.Map() {
		for _, op := range item.Operations() {
			if op.OperationID != opID {
				continue
			}
			for _, p := range op.Parameters {
				if p.Value.In != "query" {
					continue
				}
				enum := false
				if s := p.Value.Schema; s != nil && s.Value != nil {
					enum = len(s.Value.Enum) > 0 || (s.Value.Items != nil && s.Value.Items.Value != nil && len(s.Value.Items.Value.Enum) > 0)
				}
				out[p.Value.Name] = enum
			}
		}
	}
	return out
}

// filterCases is every invalid input the census sends a twin whose REST
// operation declares the parameters involved.
func filterCases(op string, declared map[string]bool) []filterCase {
	var cases []filterCase
	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		switch {
		case strings.HasSuffix(name, "Before"), strings.HasSuffix(name, "After"), strings.HasSuffix(name, "Time"):
			cases = append(cases,
				filterCase{name + " malformed", [][2]string{{name, "yesterday"}}, true},
				filterCase{name + " empty", [][2]string{{name, ""}}, true})
		case name == "cursor":
			cases = append(cases, filterCase{"cursor malformed", [][2]string{{"cursor", "!!not-a-cursor"}}, false})
		case declared[name]:
			cases = append(cases, filterCase{name + " unknown value", [][2]string{{name, "not_a_value"}}, true})
		}
	}
	if _, ok := declared["limit"]; ok {
		cases = append(cases,
			filterCase{"limit 0", [][2]string{{"limit", "0"}}, true},
			filterCase{"limit 101", [][2]string{{"limit", "101"}}, op != "list-logs" && op != "list-logs-values"})
	}
	const early, late = "2026-07-01T00:00:00Z", "2026-07-10T00:00:00Z"
	for _, pair := range [][2]string{
		{"createdAfter", "createdBefore"}, {"updatedAfter", "updatedBefore"}, {"startedAfter", "startedBefore"},
		{"finishedAfter", "finishedBefore"}, {"sentAfter", "sentBefore"}, {"startTime", "endTime"},
	} {
		if _, ok := declared[pair[0]]; ok {
			if _, ok := declared[pair[1]]; ok {
				cases = append(cases, filterCase{pair[0] + " after " + pair[1], [][2]string{{pair[0], late}, {pair[1], early}}, true})
			}
		}
	}
	return cases
}

// typed is a case value as a GraphQL or MCP argument: limit is a number there.
func typed(name, value string) any {
	if name == "limit" {
		var n int
		fmt.Sscan(value, &n)
		return n
	}
	return value
}

// surfacesOf sends tc to every surface of op's twin that declares the
// parameters involved and returns each answer, keyed by surface.
func (e *censusEnv) surfacesOf(tw listTwin, tc filterCase) map[string]answer {
	e.t.Helper()
	q := url.Values{}
	for k, v := range tw.restFixed {
		q.Set(k, v)
	}
	for _, p := range tc.params {
		q.Set(p[0], p[1])
	}
	answers := map[string]answer{"REST": e.rest(tw.rest, q)}
	if field := e.schema.QueryType().Fields()[tw.graphql]; field != nil {
		have := map[string]bool{}
		for _, a := range field.Args {
			have[a.PrivateName] = true
		}
		args := map[string]any{}
		for k, v := range tw.gqlFixed {
			args[k] = v
		}
		for k, v := range tw.restFixed {
			if have[k] {
				args[k] = v
			}
		}
		ok := true
		for _, p := range tc.params {
			ok = ok && have[p[0]]
			args[p[0]] = typed(p[0], p[1])
		}
		if ok {
			answers["GraphQL "+tw.graphql] = e.graphql(tw.graphql, args)
		}
	}
	for _, tool := range tw.mcp {
		args := map[string]any{}
		for k, v := range tw.mcpFixed {
			args[k] = v
		}
		if e.mcpArgs[tool] == nil {
			continue
		}
		for k, v := range tw.restFixed {
			if e.mcpArgs[tool][k] {
				args[k] = e.mcpValue(tool, k, v)
			}
		}
		ok := true
		for _, p := range tc.params {
			ok = ok && e.mcpArgs[tool][p[0]]
			args[p[0]] = e.mcpValue(tool, p[0], p[1])
		}
		if ok {
			answers["MCP "+tool] = e.mcp(tool, args)
		}
	}
	return answers
}

// mcpValue is a case value as the tool declares the argument: a list for an
// array, a number for limit.
func (e *censusEnv) mcpValue(tool, name, value string) any {
	if slices.Contains(e.mcpArrays[tool], name) {
		return []string{value}
	}
	return typed(name, value)
}

// disagreement says how the surfaces differ on one case, or "" when they
// agree: the same class everywhere, and the same sentence on REST and GraphQL
// and on every MCP tool that does not share Render's name (ADR006 § MCP
// argument refusals: a tool that does answers Render's handler sentence).
func (e *censusEnv) disagreement(answers map[string]answer) string {
	rest := answers["REST"]
	var diffs []string
	for _, name := range slices.Sorted(maps.Keys(answers)) {
		got := answers[name]
		switch {
		case got.refused != rest.refused:
			diffs = append(diffs, fmt.Sprintf("%s answers %s where REST answers %s", name, got, rest))
		case !got.refused || strings.HasPrefix(name, "REST"):
		case strings.HasPrefix(name, "MCP "):
			tool := strings.TrimPrefix(name, "MCP ")
			if _, renders := e.pin.Tool(tool); !renders && stripToolCode(got.message) != rest.message {
				diffs = append(diffs, fmt.Sprintf("%s says %q where REST says %q", name, got.message, rest.message))
			}
		case got.message != rest.message:
			diffs = append(diffs, fmt.Sprintf("%s says %q where REST says %q", name, got.message, rest.message))
		}
	}
	return strings.Join(diffs, "; ")
}

// stripToolCode drops the leading CODE: an MCP tool puts before a Core error.
func stripToolCode(message string) string {
	if code, rest, ok := strings.Cut(message, ": "); ok && code == strings.ToUpper(code) && !strings.Contains(code, " ") {
		return rest
	}
	return message
}

var unreached = regexp.MustCompile(`not configured|not found|NOT_FOUND|unavailable|UNAVAILABLE|required|requires|invalid path|invalid query parameter|not present|missing|not a static_site|BEX_CP_DB_URI|not available on this deployment|not answering`)

// reaches reports whether a surface's answer came from the list's filter
// handling rather than from a missing store, a missing resource or a missing
// required argument the census did not supply.
func reaches(a answer) bool { return !a.refused || !unreached.MatchString(a.message) }

// censusDrift is every disagreement the census found that is not fixed, keyed
// "<operation> | <case>", with the inbox note that owns it. A key whose
// disagreement is gone fails the test, so the list only shrinks.
var censusDrift = map[string]string{
	"list-build-sources | createdAfter empty":   "w2/109",
	"list-build-sources | createdBefore empty":  "w2/109",
	"list-build-sources | updatedAfter empty":   "w2/109",
	"list-build-sources | updatedBefore empty":  "w2/109",
	"list-custom-domains | createdAfter empty":  "w2/109",
	"list-custom-domains | createdBefore empty": "w2/109",
	"list-job | createdAfter empty":             "w2/109",
	"list-job | createdBefore empty":            "w2/109",
	"list-job | startedAfter empty":             "w2/109",
	"list-job | startedBefore empty":            "w2/109",
	"list-job | finishedAfter empty":            "w2/109",
	"list-job | finishedBefore empty":           "w2/109",
	"list-logs-values | label unknown value":    "w2/110",
	"list-sandboxes | status unknown value":     "w2/110",
	"list-logs | limit 0":                       "w2/110",
	"list-logs | limit 101":                     "w2/110",
}

// censusUnwired is every twin the in-memory server cannot drive end to end,
// with what is missing and the note that owns wiring it. A twin the census
// does reach fails the test until it is removed.
var censusUnwired = map[string]string{
	"list-blueprint-syncs":          "w2/111",
	"get-env-vars-for-service":      "w2/111",
	"list-secret-files-for-service": "w2/111",
	"list-projects":                 "w2/111",
	"list-environments":             "w2/111",
	"list-builds-in-build-source":   "w2/111",
	"list-webhook-events":           "w2/111",
	// list-sandbox-builds joins its sandbox siblings here: its GraphQL and
	// MCP adapters now resolve the group before judging filters (the
	// authorize-first order), and the census fixture has no sbg-1 group or
	// images store, so those surfaces answer not-found before filter
	// handling. Wiring that fixture is w2/111's work, as for the siblings.
	"list-sandbox-builds":     "w2/111",
	"list-sandbox-groups":     "w2/111",
	"list-sandbox-snapshots":  "w2/111",
	"list-sandbox-executions": "w2/111",
}

// TestListFiltersMeanTheSameOnEverySurface is w2/m1012: each served Render
// list is sent the same invalid filters on REST, its GraphQL field and its MCP
// tools, and the surfaces must answer in one class and one sentence (a tool
// that shares Render's name answers Render's handler sentence instead,
// ADR006). A list the in-memory server cannot reach, and a difference not yet
// fixed, are recorded with an owner above and fail when they stop being true.
func TestListFiltersMeanTheSameOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	seenDrift := map[string]bool{}
	reachedBy, askedOf := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		tw := listTwins[op]
		cases := filterCases(op, restFilterParams(t, op))
		if len(cases) == 0 {
			t.Errorf("%s: the pinned operation declares no filter the census can send", op)
		}
		reachedBy[op], askedOf[op] = map[string]bool{}, map[string]bool{}
		for _, tc := range cases {
			answers := env.surfacesOf(tw, tc)
			for name, a := range answers {
				askedOf[op][name] = true
				if reaches(a) {
					reachedBy[op][name] = true
				} else {
					delete(answers, name)
				}
			}
			key := op + " | " + tc.name
			if _, ok := answers["REST"]; !ok {
				continue
			}
			if rest := answers["REST"]; tc.refused && !rest.refused && censusUnwired[op] == "" {
				t.Errorf("%s: REST accepts an input the contract refuses", key)
			}
			if d := env.disagreement(answers); d != "" {
				seenDrift[key] = true
				if _, owned := censusDrift[key]; !owned && censusUnwired[op] == "" {
					t.Errorf("%s: %s", key, d)
				}
			}
		}
	}
	for key, owner := range censusDrift {
		if !seenDrift[key] {
			t.Errorf("censusDrift[%q] (%s) no longer disagrees: remove it", key, owner)
		}
	}
	for op := range listTwins {
		// A surface is reached when at least one case got an answer from the
		// filter handling itself; one that took none of the cases is not asked.
		var missing []string
		for _, name := range slices.Sorted(maps.Keys(askedOf[op])) {
			if !reachedBy[op][name] {
				missing = append(missing, name)
			}
		}
		switch {
		case censusUnwired[op] != "" && len(missing) == 0:
			t.Errorf("censusUnwired[%q] is reached now: remove it", op)
		case censusUnwired[op] == "" && len(missing) > 0:
			t.Errorf("%s: %v never reached the filter handling; wire its fixture or record it in censusUnwired with an owner", op, missing)
		}
	}
}

// validCase is a filter every surface that declares it must answer with the
// same rows. values holds a list parameter's members: REST gets them comma
// joined and again repeated, GraphQL and MCP as a list.
type validCase struct {
	name   string
	params map[string][]string
	// want is how many rows the filter leaves, so a surface that ignores
	// it cannot agree with REST by returning everything.
	want int
}

// validCases are the filters the in-memory fixtures can answer: the lists
// that hold rows there. The other lists stay with their per-package tests
// until w2/111 wires their stores.
var validCases = map[string][]validCase{
	"list-services": {
		{"first page of two", map[string][]string{"limit": {"2"}}, 2},
		{"one row", map[string][]string{"limit": {"1"}}, 1},
	},
	"list-build-sources": {
		{"names comma or repeated", map[string][]string{"name": {"alpha", "beta"}}, 2},
		{"one name", map[string][]string{"name": {"gamma"}}, 1},
		{"a name and a page of one", map[string][]string{"name": {"alpha", "beta"}, "limit": {"1"}}, 1},
		{"a window open at the top", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}}, 3},
		{"a window that excludes every row", map[string][]string{"createdBefore": {"2000-01-01T00:00:00Z"}}, 0},
		{"a two sided window", map[string][]string{"createdAfter": {"2000-01-01T00:00:00Z"}, "createdBefore": {"2999-01-01T00:00:00Z"}}, 3},
	},
	"list-events": {
		{"a page of two", map[string][]string{"limit": {"2"}}, 2},
	},
}

// rowIDs is the id of each row of a list response in order: the first "id"
// under each element of the first array in the document.
func rowIDs(t *testing.T, doc any) []string {
	t.Helper()
	var rows []any
	switch v := doc.(type) {
	case []any:
		rows = v
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if list, ok := v[key].([]any); ok {
				rows = list
				break
			}
		}
	}
	var first func(any) string
	first = func(node any) string {
		switch v := node.(type) {
		case map[string]any:
			if id, ok := v["id"].(string); ok {
				return id
			}
			for _, key := range slices.Sorted(maps.Keys(v)) {
				if id := first(v[key]); id != "" {
					return id
				}
			}
		case []any:
			for _, item := range v {
				if id := first(item); id != "" {
					return id
				}
			}
		}
		return ""
	}
	ids := []string{}
	for _, row := range rows {
		ids = append(ids, first(row))
	}
	return ids
}

// rows sends one valid case to a surface and returns the ids it listed;
// refused is the refusal's text.
func (e *censusEnv) rowsOf(tw listTwin, vc validCase, surface string) (ids []string, refused string) {
	e.t.Helper()
	switch {
	case surface == "REST", surface == "REST repeated":
		q := url.Values{}
		for k, vs := range vc.params {
			if surface == "REST" {
				q.Set(k, strings.Join(vs, ","))
			} else {
				q[k] = vs
			}
		}
		// A comma that separates members travels as itself: REST keeps a
		// percent-encoded comma in a name literal.
		raw := strings.ReplaceAll(q.Encode(), "%2C", ",")
		rec := do(e.t, e.h, http.MethodGet, "/v1/"+tw.rest+"?"+raw, testToken, "")
		if rec.Code != http.StatusOK {
			return nil, rec.Body.String()
		}
		var doc any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			e.t.Fatal(err)
		}
		return rowIDs(e.t, doc), ""
	case strings.HasPrefix(surface, "GraphQL "):
		field := e.schema.QueryType().Fields()[tw.graphql]
		args := map[string]any{}
		for k, v := range tw.gqlFixed {
			args[k] = v
		}
		for _, a := range field.Args {
			vs, ok := vc.params[a.PrivateName]
			if !ok {
				continue
			}
			args[a.PrivateName] = shaped(a.PrivateName, vs, strings.Contains(a.Type.String(), "["))
		}
		query := "{ " + tw.graphql + "(" + gqlArgs(args) + ") { id } }"
		res := graphql.Do(graphql.Params{Schema: *e.schema, RequestString: query, Context: e.ctx})
		if len(res.Errors) > 0 {
			return nil, res.Errors[0].Message
		}
		b, _ := json.Marshal(res.Data)
		var doc any
		_ = json.Unmarshal(b, &doc)
		return rowIDs(e.t, doc), ""
	default:
		tool := strings.TrimPrefix(surface, "MCP ")
		args := map[string]any{}
		for k, v := range tw.mcpFixed {
			args[k] = v
		}
		for k, vs := range vc.params {
			if e.mcpArgs[tool][k] {
				args[k] = shaped(k, vs, slices.Contains(e.mcpArrays[tool], k))
			}
		}
		res, err := e.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			return nil, err.Error()
		}
		if res.IsError {
			return nil, rendertest.MCPText(e.t, res)
		}
		var doc any
		if res.StructuredContent != nil {
			b, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(b, &doc)
		} else {
			text := rendertest.MCPText(e.t, res)
			text, _, _ = strings.Cut(text, rendertest.MCPCursorMarker)
			if err := json.Unmarshal([]byte(text), &doc); err != nil {
				e.t.Fatalf("%s answered %q, not JSON", tool, text)
			}
		}
		return rowIDs(e.t, doc), ""
	}
}

// shaped is a case value as one surface takes it: a list for a list
// parameter, a number for limit, a string otherwise.
func shaped(name string, values []string, list bool) any {
	if list {
		return values
	}
	return typed(name, values[0])
}

func gqlArgs(args map[string]any) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(args)) {
		parts = append(parts, k+": "+gqlLiteral(args[k]))
	}
	return strings.Join(parts, ", ")
}

// TestListFiltersReturnTheSameRowsOnEverySurface is w2/m1012 t003: the valid
// filters of validCases leave the same ids in the same order on REST (comma
// and repeated), on the twin's GraphQL field and on its MCP tools, and leave
// the number of rows the case says, so a surface that ignores a filter fails
// even when every surface ignores it alike.
func TestListFiltersReturnTheSameRowsOnEverySurface(t *testing.T) {
	env := newCensusEnv(t)
	for _, op := range slices.Sorted(maps.Keys(validCases)) {
		tw := listTwins[op]
		for _, vc := range validCases[op] {
			t.Run(op+" | "+vc.name, func(t *testing.T) {
				env.t = t
				surfaces := []string{"REST", "REST repeated"}
				if env.schema.QueryType().Fields()[tw.graphql] != nil {
					surfaces = append(surfaces, "GraphQL "+tw.graphql)
				}
				for _, tool := range tw.mcp {
					declared := true
					for k := range vc.params {
						declared = declared && env.mcpArgs[tool][k]
					}
					if declared {
						surfaces = append(surfaces, "MCP "+tool)
					}
				}
				want, refused := env.rowsOf(tw, vc, "REST")
				if refused != "" {
					t.Fatalf("REST refused a valid filter: %s", refused)
				}
				if len(want) != vc.want {
					t.Fatalf("REST left %d rows %v, want %d", len(want), want, vc.want)
				}
				for _, surface := range surfaces[1:] {
					got, refused := env.rowsOf(tw, vc, surface)
					switch {
					case refused != "":
						t.Errorf("%s refused a valid filter: %s", surface, refused)
					case !slices.Equal(got, want):
						t.Errorf("%s listed %v, REST listed %v", surface, got, want)
					}
				}
			})
		}
	}
}
