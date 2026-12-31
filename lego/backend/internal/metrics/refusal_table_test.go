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

package metrics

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

// refusal_table_test.go pins what every /metrics read answers on REST,
// GraphQL and MCP, and in which order it refuses (w22/m1218/t001): for each
// scope a read takes (a resource, a project, an environment), a caller who
// may read it, one with no access, a scope that exists nowhere and both,
// each with valid arguments, an argument that does not parse, one the read
// refuses once parsed, and a region that is not Render's. Every row records
// the status, the code, the message and the denied audit rows the read
// leaves. A change to testdata/refusals.golden is a change to what a caller
// reads: rewrite it with -update-refusals only when that is the point.

var updateRefusals = flag.Bool("update-refusals", false, "rewrite testdata/refusals.golden")

const refusalsGolden = "testdata/refusals.golden"

// The table's resources: the fixture's own web service and Postgres, and an
// id of each kind that exists nowhere.
const (
	tableOwnService     = "srv-c185th5c2rvvnhbfilt0" // projectIDs["web"]
	tableOwnPostgres    = "dpg-c185th5c2rvvnhbfiltg"
	tableMissingService = "srv-00000000000000000000"
	tableMissingPG      = "dpg-00000000000000000000"
	// tableEmptyWindow ends before the hour an omitted start opens on the
	// fixture's 1970-01-12 clock: a window every read parses and refuses.
	tableEmptyWindow = "1970-01-01T00:00:00Z"
)

// refusalCaller is who reads and what: their access, and whether the scope
// they name exists.
type refusalCaller struct {
	name    string
	denied  bool
	missing bool
}

var refusalCallers = []refusalCaller{
	{name: "access"},
	{name: "no access", denied: true},
	{name: "missing", missing: true},
	{name: "no access, missing", denied: true, missing: true},
}

// refusalScope names a scope kind's target, its own or one that exists
// nowhere, as a read of a service or of a datastore names it. project, when
// set, is named beside the target.
type refusalScope struct {
	kind              string
	own, missing      string
	ownPG, missingPG  string
	resourceArg, gqlF string
	project           string
}

var (
	resourceScope    = refusalScope{kind: "resource", own: tableOwnService, missing: tableMissingService, ownPG: tableOwnPostgres, missingPG: tableMissingPG, resourceArg: "resource", gqlF: "RESOURCE"}
	projectScope     = refusalScope{kind: "project", own: "prj-x", missing: "prj-missing", ownPG: "prj-x", missingPG: "prj-missing", resourceArg: "project", gqlF: "PROJECT"}
	environmentScope = refusalScope{kind: "environment", own: projectEnv, missing: "evm-missing", ownPG: projectEnv, missingPG: "evm-missing", resourceArg: "environment", gqlF: "ENVIRONMENT"}
	// An environment beside its project, or beside a project it is not one of.
	projectEnvScope = refusalScope{kind: "project environment", own: projectEnv, missing: "evm-other-project", ownPG: projectEnv, missingPG: "evm-other-project", resourceArg: "environment", gqlF: "ENVIRONMENT", project: "prj-x"}
	allScopes       = []refusalScope{resourceScope, projectScope, environmentScope, projectEnvScope}
)

func (sc refusalScope) target(c refusalCaller, datastore bool) string {
	switch {
	case datastore && c.missing:
		return sc.missingPG
	case datastore:
		return sc.ownPG
	case c.missing:
		return sc.missing
	default:
		return sc.own
	}
}

// refusalArg is one set of arguments a row sends beside its scope.
type refusalArg struct {
	name  string
	value string
}

// refusalRead is one read on one surface: the scopes it takes, the
// arguments its rows send, and how a row's request is made.
type refusalRead struct {
	surface, name string
	scopes        []refusalScope
	datastore     bool
	args          []refusalArg
	// request is the row's request: a REST path, a GraphQL query, or an MCP
	// tool call's arguments as JSON.
	request func(sc refusalScope, target string, arg refusalArg) string
	tool    string
}

// refusalTableService is the project fixture with its own Postgres and every
// source a read of it reaches answering, so a row that passes every check
// answers 200; denied, the caller is a member of another workspace only.
func refusalTableService(t *testing.T, denied bool) (*Service, *metricsAuditRows) {
	t.Helper()
	svc, _ := projectFixture(t)
	db := sampleDatabase(tableOwnPostgres, false)
	db.Labels = map[string]string{core.LabelTenant: "tea-a"}
	if err := svc.Client.Create(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	none := func(context.Context, any) ([]MetricSeries, error) { return nil, nil }
	svc.DiskUsage = func(ctx context.Context, req DiskUsageRequest) ([]MetricSeries, error) { return none(ctx, req) }
	svc.DatastoreResource = func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) { return none(ctx, req) }
	svc.DBConnections = func(ctx context.Context, req DBConnectionsRequest) ([]MetricSeries, error) { return none(ctx, req) }
	svc.ReplicationLag = func(ctx context.Context, req ReplicationLagRequest) ([]MetricSeries, error) { return none(ctx, req) }
	svc.PathFilterSuggestionsSource = func(context.Context, PathFilterSuggestionsRequest) ([]string, error) { return []string{"/"}, nil }
	svc.MetricsFilterValuesSource = func(context.Context, MetricsFilterValuesRequest) ([]string, error) { return []string{"200"}, nil }
	svc.Projects = tableProjects{svc.Projects.(fakeProjects)}
	rows := &metricsAuditRows{}
	svc.Audit = rows
	if denied {
		svc.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	}
	return svc, rows
}

// tableProjects is the fixture's listing, with a project view that exists
// nowhere answering as a project scope does, and a scope it cannot find
// refused as projects.ProjectScopeResources refuses it
// (savedsearch.ScopeNotFound).
type tableProjects struct{ fakeProjects }

func (p tableProjects) ProjectScopeResources(ctx context.Context, projectID, environmentID string) (string, []savedsearch.Resource, error) {
	workspace, all, err := p.fakeProjects.ProjectScopeResources(ctx, projectID, environmentID)
	switch {
	case err == nil:
		return workspace, all, nil
	case projectID == "prj-missing":
		return "", nil, &savedsearch.ScopeNotFound{Kind: "project", ID: projectID, Err: err}
	case environmentID == "evm-missing" || environmentID == "evm-other-project":
		return "", nil, &savedsearch.ScopeNotFound{Kind: "environment", ID: environmentID, Err: err}
	}
	return "", nil, err
}

func (p tableProjects) ProjectLogResources(ctx context.Context, projectID string) (string, []savedsearch.Resource, error) {
	if projectID == "prj-missing" {
		return "", nil, core.NotFound("project")
	}
	return p.fakeProjects.ProjectLogResources(ctx, projectID)
}

// deniedRows counts the denied audit rows a read left.
func (a *metricsAuditRows) deniedRows() int {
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

func restOutcome(rec *httptest.ResponseRecorder) string {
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

// tableCaller is the session a row reads as.
var tableCaller = core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession})

func serveTableREST(t *testing.T, svc *Service, path string) string {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(tableCaller))
	return restOutcome(rec)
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

// restRead is a REST read of path, its scope in the query string.
func restRead(name, path string, scopes []refusalScope, datastore bool, args ...refusalArg) refusalRead {
	return refusalRead{
		surface: "REST", name: name, scopes: scopes, datastore: datastore, args: args,
		request: func(sc refusalScope, target string, arg refusalArg) string {
			read, sep := path, "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			if sc.project != "" {
				read += sep + "project=" + sc.project
				sep = "&"
			}
			return read + sep + sc.resourceArg + "=" + target + arg.value
		},
	}
}

var (
	restValid      = refusalArg{name: "valid"}
	restUnparsed   = refusalArg{name: "unparsed", value: "&startTime=bogus"}
	restRefused    = refusalArg{name: "refused", value: "&endTime=" + tableEmptyWindow}
	restRegion     = refusalArg{name: "region", value: "&region=mars"}
	restArgs       = []refusalArg{restValid, restUnparsed, restRefused, restRegion}
	gqlValid       = refusalArg{name: "valid"}
	gqlUnparsed    = refusalArg{name: "unparsed", value: `, start: "bogus"`}
	gqlRefused     = refusalArg{name: "refused", value: `, end: "` + tableEmptyWindow + `"`}
	mcpValid       = refusalArg{name: "valid"}
	mcpUnparsed    = refusalArg{name: "unparsed", value: `, "startTime": "bogus"`}
	mcpRefused     = refusalArg{name: "refused", value: `, "endTime": "` + tableEmptyWindow + `"`}
	mcpRegion      = refusalArg{name: "region", value: `, "region": "mars"`}
	gqlScopeRegion = refusalArg{name: "region", value: "region"}
)

// gqlFilters is a GraphQL MetricsFilterInput list naming target in sc, with
// REGION mars beside it for the region row.
func gqlFilters(sc refusalScope, target string, arg refusalArg) (filters, rest string) {
	filters = `{field: "` + sc.gqlF + `", values: ["` + target + `"]}`
	if sc.project != "" {
		filters = `{field: "PROJECT", values: ["` + sc.project + `"]}, ` + filters
	}
	if arg == gqlScopeRegion {
		return filters + `, {field: "REGION", values: ["mars"]}`, ""
	}
	return filters, arg.value
}

func refusalReads() []refusalRead {
	reads := []refusalRead{
		restRead("cpu", "/v1/metrics/cpu", allScopes, false, restArgs...),
		restRead("http-latency", "/v1/metrics/http-latency?quantile=0.95", allScopes, false, restArgs...),
		restRead("http-requests", "/v1/metrics/http-requests", allScopes, false, append(restArgs, refusalArg{name: "aggregateBy", value: "&aggregateBy=bogus"})...),
		restRead("disk-usage", "/v1/metrics/disk-usage", allScopes, true, restArgs...),
		restRead("active-connections", "/v1/metrics/active-connections", allScopes, true, restArgs...),
		restRead("replication-lag", "/v1/metrics/replication-lag", allScopes, true, restArgs...),
		restRead("filters/application", "/v1/metrics/filters/application", allScopes, false, restArgs...),
		restRead("filters/http", "/v1/metrics/filters/http", allScopes, false, restArgs...),
		restRead("filters/path", "/v1/metrics/filters/path", allScopes, false, restValid, refusalArg{name: "refused", value: "&path=" + strings.Repeat("/*", maxPathWildcards+1)}, restRegion),
		restRead("bandwidth", "/v1/metrics/bandwidth", allScopes, false, restArgs...),
		restRead("bandwidth-sources", "/v1/metrics/bandwidth-sources", allScopes, false, append(restArgs, refusalArg{name: "floor", value: "&startTime=1970-01-12T00:00:00Z"})...),
		{
			surface: "GraphQL", name: "metrics", scopes: allScopes,
			args: []refusalArg{gqlValid, gqlUnparsed, gqlRefused, gqlScopeRegion, {name: "name", value: `, name: "BOGUS"`}},
			request: func(sc refusalScope, target string, arg refusalArg) string {
				filters, rest := gqlFilters(sc, target, arg)
				name := `name: "CPU"`
				if strings.HasPrefix(rest, ", name:") {
					name, rest = strings.TrimPrefix(rest, ", "), ""
				}
				return `{ metrics(query: {filters: [` + filters + `], ` + name + rest + `}) { series { unit } } }`
			},
		},
		{
			surface: "GraphQL", name: "projectMetrics", scopes: []refusalScope{projectScope},
			args: []refusalArg{gqlValid, gqlUnparsed, gqlRefused, {name: "region", value: `, region: "mars"`}, {name: "groupBy", value: `, groupBy: "BOGUS"`}},
			request: func(_ refusalScope, target string, arg refusalArg) string {
				return `{ projectMetrics(query: {project: "` + target + `", name: "CPU"` + arg.value + `}) { series { unit } } }`
			},
		},
		{
			surface: "GraphQL", name: "datastoreMetrics", scopes: []refusalScope{resourceScope}, datastore: true,
			args: []refusalArg{gqlValid, gqlUnparsed, gqlRefused, {name: "kind", value: `, kind: "bogus"`}},
			request: func(_ refusalScope, target string, arg refusalArg) string {
				return `{ datastoreMetrics(query: {resource: "` + target + `", name: "DISK"` + arg.value + `}) { unit } }`
			},
		},
		{
			surface: "GraphQL", name: "metricsFilters", scopes: allScopes,
			args: []refusalArg{gqlValid, gqlUnparsed, gqlRefused, gqlScopeRegion},
			request: func(sc refusalScope, target string, arg refusalArg) string {
				filters, rest := gqlFilters(sc, target, arg)
				return `{ metricsFilters(query: {filters: [` + filters + `], outputFilters: ["INSTANCE"]` + rest + `}) { values { field } } }`
			},
		},
		{
			surface: "GraphQL", name: "metricsPathFilterSuggestions", scopes: []refusalScope{resourceScope},
			args: []refusalArg{gqlValid},
			request: func(_ refusalScope, target string, _ refusalArg) string {
				return `{ metricsPathFilterSuggestions(query: {serviceIDs: ["` + target + `"]}) { paths } }`
			},
		},
		{
			surface: "GraphQL", name: "metricsRetention", scopes: []refusalScope{resourceScope},
			args: []refusalArg{gqlValid},
			request: func(_ refusalScope, target string, _ refusalArg) string {
				return `{ metricsRetention(resource: "` + target + `") { days } }`
			},
		},
		{
			surface: "GraphQL", name: "monthToDateBandwidth", scopes: []refusalScope{resourceScope},
			args: []refusalArg{gqlValid},
			request: func(_ refusalScope, target string, _ refusalArg) string {
				return `{ monthToDateBandwidth(resourceId: "` + target + `") { egressBandwidthMB } }`
			},
		},
		{
			surface: "MCP", name: "get_metrics", tool: "get_metrics", scopes: allScopes,
			args: []refusalArg{mcpValid, mcpUnparsed, mcpRefused, mcpRegion, {name: "metricType", value: `, "metricTypes": ["bogus"]`}},
			request: func(sc refusalScope, target string, arg refusalArg) string {
				key := sc.resourceArg
				if key == "resource" {
					key = "resourceId"
				}
				types := `, "metricTypes": ["cpu_usage"]`
				if strings.Contains(arg.value, "metricTypes") {
					types = ""
				}
				project := ""
				if sc.project != "" {
					project = `"project": "` + sc.project + `", `
				}
				return `{` + project + `"` + key + `": "` + target + `"` + types + arg.value + `}`
			},
		},
		{
			surface: "MCP", name: "get_datastore_metrics", tool: "get_datastore_metrics", scopes: []refusalScope{resourceScope}, datastore: true,
			args: []refusalArg{mcpValid, mcpUnparsed, mcpRefused, {name: "kind", value: `, "kind": "bogus"`}},
			request: func(_ refusalScope, target string, arg refusalArg) string {
				return `{"resourceId": "` + target + `", "metricTypes": ["disk"]` + arg.value + `}`
			},
		},
	}
	return reads
}

// TestMetricsReadsRefuseAsTheTableRecords drives every read of the table on
// its surface and compares each row with testdata/refusals.golden.
func TestMetricsReadsRefuseAsTheTableRecords(t *testing.T) {
	var got strings.Builder
	for _, rd := range refusalReads() {
		for _, sc := range rd.scopes {
			for _, c := range refusalCallers {
				for _, arg := range rd.args {
					svc, rows := refusalTableService(t, c.denied)
					req := rd.request(sc, sc.target(c, rd.datastore), arg)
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
