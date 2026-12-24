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
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// refusal_table_test.go pins what every logs read answers on REST, GraphQL
// and MCP, and in which order it refuses (w22/m1218/t001): for each scope a
// read takes (a resource, a project or its view, an environment of it), a
// caller who may read it, one with no access, a scope that exists nowhere
// and both, each with valid arguments, an argument that does not parse, one
// the read refuses once parsed, and a region that is not Render's. Every row
// records the status, the code, the message and the denied audit rows the
// read leaves. A change to testdata/refusals.golden is a change to what a
// caller reads: rewrite it with -update-refusals only when that is the point.

var updateRefusals = flag.Bool("update-refusals", false, "rewrite testdata/refusals.golden")

const refusalsGolden = "testdata/refusals.golden"

const (
	tableEnvironment     = "evm-c185th5c2rvvnhbfiltg" // the fixture's web service and Postgres
	tableMissingResource = "srv-00000000000000000000"
)

// tableLogProjects is the fixture's listing as projects.Service answers it:
// a caller who may not view the project is refused, and a project or
// environment that exists nowhere is not found.
type tableLogProjects struct {
	*fakeProject
	denied bool
}

func (p tableLogProjects) ProjectLogResources(ctx context.Context, projectID string) (string, []savedsearch.Resource, error) {
	if p.denied {
		return "", nil, core.ErrForbidden
	}
	return p.fakeProject.ProjectLogResources(ctx, projectID)
}

func (p tableLogProjects) ProjectScopeResources(ctx context.Context, projectID, environmentID string) (string, []savedsearch.Resource, error) {
	if p.denied {
		return "", nil, core.ErrForbidden
	}
	if environmentID == "evm-missing" {
		return "", nil, core.NotFound("environment")
	}
	return p.fakeProject.ProjectScopeResources(ctx, projectID, environmentID)
}

// logRefusalCaller is who reads and what: their access, and whether the
// scope they name exists.
type logRefusalCaller struct {
	name    string
	denied  bool
	missing bool
	// noLogs may view the project but not read its logs.
	noLogs bool
}

var logRefusalCallers = []logRefusalCaller{
	{name: "access"},
	{name: "no access", denied: true},
	{name: "missing", missing: true},
	{name: "no access, missing", denied: true, missing: true},
	{name: "no log access", noLogs: true},
}

// logRefusalScope is a scope kind and its target, its own or one that exists
// nowhere.
type logRefusalScope struct {
	kind         string
	own, missing string
}

var (
	logResourceScope    = logRefusalScope{kind: "resource", own: projectWeb, missing: tableMissingResource}
	logProjectScope     = logRefusalScope{kind: "project", own: "prj-observed", missing: "prj-missing"}
	logEnvironmentScope = logRefusalScope{kind: "environment", own: tableEnvironment, missing: "evm-missing"}
	logViewScope        = logRefusalScope{kind: "view", own: "prj-observed", missing: "prj-missing"}
)

func (sc logRefusalScope) target(c logRefusalCaller) string {
	if c.missing {
		return sc.missing
	}
	return sc.own
}

type logRefusalArg struct{ name, value string }

// logRefusalRead is one read on one surface: the scopes it takes, the
// arguments its rows send, and how a row's request is made (a REST path, a
// GraphQL query, or an MCP tool call's arguments as JSON).
type logRefusalRead struct {
	surface, name, tool string
	scopes              []logRefusalScope
	args                []logRefusalArg
	request             func(sc logRefusalScope, target string, arg logRefusalArg) string
}

// refusalTableService is the project fixture behind a checker that allows
// everything, or, for c with no access, one that refuses everything and a
// listing that refuses the project; with no log access, the listing answers.
func refusalTableService(c logRefusalCaller) (*Service, *auditRows) {
	svc, project := projectFixture()
	svc.Projects = tableLogProjects{fakeProject: project, denied: c.denied}
	rows := &auditRows{}
	svc.Audit = rows
	if c.denied || c.noLogs {
		svc.Authz = denyLogChecker{}
	}
	return svc, rows
}

func (a *auditRows) deniedRows() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, ev := range a.events {
		if ev.Outcome == core.AuditDenied {
			n++
		}
	}
	return n
}

var tableCaller = core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession})

func serveTableREST(t *testing.T, svc *Service, path string) string {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	serveSubscribe(t, mux, rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(tableCaller))
	if rec.Code == http.StatusOK {
		return "200"
	}
	var body struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Code != "" {
		return fmt.Sprintf("%d %s: %s", rec.Code, body.Code, body.Message)
	}
	return fmt.Sprintf("%d %s", rec.Code, body.Message)
}

func serveTableGraphQL(t *testing.T, svc *Service, query string) string {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: tableCaller, RequestString: query})
	if len(res.Errors) == 0 {
		return "ok"
	}
	return "error: " + res.Errors[0].Message
}

func serveTableMCP(t *testing.T, svc *Service, tool, args string) string {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(tableCaller, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(tableCaller, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	var in map[string]any
	if err := json.Unmarshal([]byte(args), &in); err != nil {
		t.Fatalf("%s arguments %s: %v", tool, args, err)
	}
	res, err := cs.CallTool(tableCaller, &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		return "call error: " + err.Error()
	}
	if !res.IsError {
		return "ok"
	}
	return "error: " + rendertest.MCPText(t, res)
}

// restLogScope is a scope in a REST query string.
func restLogScope(sc logRefusalScope, target string) string {
	switch sc.kind {
	case "resource":
		return "resource=" + target
	case "environment":
		return "project=prj-observed&environment=" + target
	case "view":
		return "project=" + target + "&filterDocument="
	default:
		return "project=" + target
	}
}

// gqlLogScope is a scope as GraphQL arguments: a bare project is its view.
func gqlLogScope(sc logRefusalScope, target string) string {
	switch sc.kind {
	case "resource":
		return `resource: "` + target + `"`
	case "environment":
		return `project: "prj-observed", environment: "` + target + `"`
	default:
		return `project: "` + target + `"`
	}
}

// mcpLogScope is a scope as MCP arguments.
func mcpLogScope(sc logRefusalScope, target string) string {
	switch sc.kind {
	case "resource":
		return `"resource": ["` + target + `"]`
	case "environment":
		return `"project": "prj-observed", "environment": "` + target + `"`
	default:
		return `"project": "` + target + `"`
	}
}

var (
	restLogArgs = []logRefusalArg{
		{name: "valid"},
		{name: "unparsed", value: "&startTime=yesterday"},
		{name: "limit", value: "&limit=abc"},
		{name: "refused", value: "&direction=bogus"},
		{name: "pattern", value: "&text=/(/"},
		{name: "region", value: "&region=mars"},
	}
	gqlLogArgs = []logRefusalArg{
		{name: "valid"},
		{name: "unparsed", value: `, startTime: "yesterday"`},
		{name: "limit", value: `, limit: -1`},
		{name: "refused", value: `, direction: "bogus"`},
		{name: "pattern", value: `, text: "/(/"`},
		{name: "region", value: `, region: "mars"`},
	}
	mcpLogArgs = []logRefusalArg{
		{name: "valid"},
		{name: "unparsed", value: `, "startTime": "yesterday"`},
		{name: "limit", value: `, "limit": 0`},
		{name: "refused", value: `, "direction": "bogus"`},
		{name: "pattern", value: `, "text": ["/(/"]`},
		{name: "region", value: `, "region": "mars"`},
	}
	restScopes = []logRefusalScope{logResourceScope, logProjectScope, logEnvironmentScope}
)

func logRefusalReads() []logRefusalRead {
	restRead := func(name, path string, scopes []logRefusalScope, args []logRefusalArg) logRefusalRead {
		return logRefusalRead{surface: "REST", name: name, scopes: scopes, args: args,
			request: func(sc logRefusalScope, target string, arg logRefusalArg) string {
				sep := "?"
				if strings.Contains(path, "?") {
					sep = "&"
				}
				return path + sep + restLogScope(sc, target) + arg.value
			}}
	}
	valuesArgs := append(append([]logRefusalArg{}, restLogArgs...), logRefusalArg{name: "label", value: "&label=bogus"})
	return []logRefusalRead{
		restRead("logs", "/v1/logs", restScopes, restLogArgs),
		restRead("logs/values", "/v1/logs/values?label=level", restScopes, valuesArgs),
		restRead("logs/subscribe", "/v1/logs/subscribe", append(restScopes, logViewScope), restLogArgs),
		{
			surface: "GraphQL", name: "logs", scopes: []logRefusalScope{logResourceScope, logViewScope, logEnvironmentScope}, args: gqlLogArgs,
			request: func(sc logRefusalScope, target string, arg logRefusalArg) string {
				return `{ logs(` + gqlLogScope(sc, target) + arg.value + `) { logs { message } } }`
			},
		},
		{
			surface: "GraphQL", name: "logLabelValues", scopes: []logRefusalScope{logResourceScope, logViewScope, logEnvironmentScope},
			args: append(append([]logRefusalArg{}, gqlLogArgs...), logRefusalArg{name: "label", value: "bogus"}),
			request: func(sc logRefusalScope, target string, arg logRefusalArg) string {
				label, rest := "level", arg.value
				if arg.name == "label" {
					label, rest = "bogus", ""
				}
				return `{ logLabelValues(label: "` + label + `", ` + gqlLogScope(sc, target) + rest + `) }`
			},
		},
		{
			surface: "GraphQL", name: "logRetention", scopes: []logRefusalScope{logResourceScope}, args: gqlLogArgs[:1],
			request: func(_ logRefusalScope, target string, _ logRefusalArg) string {
				return `{ logRetention(resource: "` + target + `") { days } }`
			},
		},
		{
			surface: "MCP", name: "list_logs", tool: "list_logs", scopes: restScopes, args: mcpLogArgs,
			request: func(sc logRefusalScope, target string, arg logRefusalArg) string {
				return `{` + mcpLogScope(sc, target) + arg.value + `}`
			},
		},
		{
			surface: "MCP", name: "list_log_label_values", tool: "list_log_label_values", scopes: restScopes,
			args: append(append([]logRefusalArg{}, mcpLogArgs...), logRefusalArg{name: "label", value: "bogus"}),
			request: func(sc logRefusalScope, target string, arg logRefusalArg) string {
				label, rest := "level", arg.value
				if arg.name == "label" {
					label, rest = "bogus", ""
				}
				return `{"label": "` + label + `", ` + mcpLogScope(sc, target) + rest + `}`
			},
		},
	}
}

// TestLogsReadsRefuseAsTheTableRecords drives every read of the table on its
// surface and compares each row with testdata/refusals.golden.
func TestLogsReadsRefuseAsTheTableRecords(t *testing.T) {
	var got strings.Builder
	for _, rd := range logRefusalReads() {
		for _, sc := range rd.scopes {
			for _, c := range logRefusalCallers {
				for _, arg := range rd.args {
					svc, rows := refusalTableService(c)
					req := rd.request(sc, sc.target(c), arg)
					var outcome string
					switch rd.surface {
					case "REST":
						outcome = serveTableREST(t, svc, req)
					case "GraphQL":
						outcome = serveTableGraphQL(t, svc, req)
					case "MCP":
						outcome = serveTableMCP(t, svc, rd.tool, req)
					}
					if n := rows.deniedRows(); n > 0 {
						outcome += fmt.Sprintf(" [denied rows: %d]", n)
					}
					fmt.Fprintf(&got, "%s %s | %s | %s | %s => %s\n", rd.surface, rd.name, sc.kind, c.name, arg.name, outcome)
				}
			}
		}
	}
	compareRefusalTable(t, refusalsGolden, got.String(), *updateRefusals)
}

// compareRefusalTable compares got with the golden file at path, row by row,
// or rewrites it when update is set.
func compareRefusalTable(t *testing.T, path, got string, update bool) {
	t.Helper()
	if update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update-refusals to write it)", err)
	}
	wantRows, gotRows := strings.Split(string(want), "\n"), strings.Split(got, "\n")
	if len(wantRows) != len(gotRows) {
		t.Errorf("%s has %d rows, the reads answered %d", path, len(wantRows), len(gotRows))
	}
	for i := range min(len(wantRows), len(gotRows)) {
		if wantRows[i] != gotRows[i] {
			t.Errorf("row %d changed:\n  was %s\n  now %s", i+1, wantRows[i], gotRows[i])
		}
	}
}
