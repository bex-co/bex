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

package savedsearch

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const env = "evm-c185th5c2rvvnhbfiltg"

func TestParseAcceptsRenderShapedDocuments(t *testing.T) {
	for _, tc := range []struct {
		viewType, raw string
	}{
		{TypeApplicationLogs, `{"filters": [], "version": 1}`},
		{TypeRequestLogs, `{"filters": [], "version": 1}`},
		{TypeMetrics, `{"filters": [], "version": 1}`},
		{TypeApplicationLogs, `{"version": 1}`},
		{TypeApplicationLogs, `{"filters": [
			{"field": "ENVIRONMENT", "operator": "IS", "values": ["` + env + `"]},
			{"field": "RESOURCE_TYPE", "operator": "IS_NOT", "values": ["POSTGRES", "KEY_VALUE"]},
			{"field": "RESOURCE", "operator": "IS", "values": ["srv-c185th5c2rvvnhbfiltg", "crn-d0ibji4funbc73fd4h30", "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"]},
			{"field": "LEVEL", "operator": "IS", "values": ["error", "warning"]},
			{"field": "INSTANCE", "operator": "IS", "values": ["srv-c185th5c2rvvnhbfiltg-abcde"]},
			{"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": ["timeout"]}],
			"timeRange": {"relative": "4h"}, "version": 1}`},
		// Render's whole document: a metrics view's display options, kept.
		{TypeMetrics, `{"version": 1, "filters": [], "timeRange": {"relative": "7d"},
			"display": {"aggregationMethod": "AVG", "requestGroupBy": "STATUS_CODE", "groupBy": "RESOURCE", "rootTasksOnly": false}}`},
		{TypeApplicationLogs, `{"version": 1, "filters": [], "timeRange": {}, "display": null}`},
		// Every value Render's Edit view keeps for the two options the page
		// reads (w2/m854).
		{TypeMetrics, `{"version": 1, "display": {"aggregationMethod": "NONE", "requestGroupBy": "RESOURCE"}}`},
		{TypeMetrics, `{"version": 1, "display": {"aggregationMethod": "MIN", "requestGroupBy": "NONE"}}`},
		{TypeMetrics, `{"version": 1, "display": {"aggregationMethod": "MAX"}}`},
		{TypeMetrics, `{"version": 1, "display": {"aggregationMethod": "SUM"}}`},
		{TypeMetrics, `{"version": 1, "display": {"aggregationMethod": "QUANTILE"}}`},
		// bex's own spellings before w3/083 still read.
		{TypeApplicationLogs, `{"filters": [
			{"field": "TEXT", "operator": "IS", "values": ["timeout"]},
			{"field": "TIME_RANGE", "operator": "IS", "values": ["4h"]}], "version": 1}`},
		{TypeRequestLogs, `{"filters": [
			{"field": "METHOD", "operator": "IS", "values": ["GET"]},
			{"field": "STATUS_CODE", "operator": "IS", "values": ["5*"]},
			{"field": "HOST", "operator": "IS", "values": ["example.com"]},
			{"field": "PATH", "operator": "IS", "values": ["/api/*"]}], "version": 1}`},
		// Render's Edit view offers `is not one of` on every line field but
		// Text Search (w3/m523).
		{TypeApplicationLogs, `{"filters": [
			{"field": "LEVEL", "operator": "IS_NOT", "values": ["info"]},
			{"field": "INSTANCE", "operator": "IS_NOT", "values": ["srv-c185th5c2rvvnhbfiltg-abcde"]}], "version": 1}`},
		{TypeRequestLogs, `{"filters": [
			{"field": "LEVEL", "operator": "IS_NOT", "values": ["info", "debug"]},
			{"field": "INSTANCE", "operator": "IS_NOT", "values": ["srv-c185th5c2rvvnhbfiltg-abcde"]},
			{"field": "METHOD", "operator": "IS_NOT", "values": ["GET", "HEAD"]},
			{"field": "STATUS_CODE", "operator": "IS_NOT", "values": ["2xx", "304"]},
			{"field": "HOST", "operator": "IS_NOT", "values": ["*.onrender.com"]},
			{"field": "PATH", "operator": "IS_NOT", "values": ["/healthz", "/^/static//"]}], "version": 1}`},
		// A legacy env- spelling of an environment is the same environment.
		{TypeApplicationLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["env-c185th5c2rvvnhbfiltg"]}], "version": 1}`},
	} {
		doc, err := Parse([]byte(tc.raw), tc.viewType)
		if err != nil {
			t.Errorf("%s %s: %v", tc.viewType, tc.raw, err)
			continue
		}
		if doc.Filters == nil {
			t.Errorf("%s: filters decoded as null, want []", tc.raw)
		}
	}
}

// Every refusal is a 400 that names what it objects to.
func TestParseRefusesByName(t *testing.T) {
	for _, tc := range []struct {
		viewType, raw, want string
	}{
		{"WORKFLOW_RUNS", `{"filters": [], "version": 1}`, "type must be one of APPLICATION_LOGS|METRICS|REQUEST_LOGS"},
		{TypeApplicationLogs, `{"filters": [], "version": 2}`, "filterDocument version must be 1"},
		{TypeApplicationLogs, `{"version": 1, "extra": true}`, `unknown field "extra"`},
		{TypeApplicationLogs, `{"version": 1} {}`, "trailing data"},
		{TypeApplicationLogs, `[]`, "not a filter document"},
		{TypeApplicationLogs, `{"filters": [{"field": "METHOD", "operator": "IS", "values": ["GET"]}], "version": 1}`, `filter field "METHOD" is not a field of a APPLICATION_LOGS view`},
		{TypeRequestLogs, `{"filters": [{"field": "TEXT", "operator": "IS", "values": ["x"]}], "version": 1}`, `filter field "TEXT_SEARCH" is not a field of a REQUEST_LOGS view`},
		{TypeMetrics, `{"filters": [{"field": "LEVEL", "operator": "IS", "values": ["error"]}], "version": 1}`, `filter field "LEVEL" is not a field of a METRICS view`},
		{TypeApplicationLogs, `{"filters": [{"field": "LEVEL", "operator": "IS", "values": ["error"]}, {"field": "LEVEL", "operator": "IS", "values": ["info"]}], "version": 1}`, `"LEVEL" appears more than once`},
		{TypeApplicationLogs, `{"filters": [{"field": "LEVEL", "operator": "MATCHES", "values": ["error"]}], "version": 1}`, `"LEVEL" has an unknown operator (want one of [CONTAINS IS IS_NOT])`},
		{TypeApplicationLogs, `{"filters": [{"field": "LEVEL", "operator": "CONTAINS", "values": ["error"]}], "version": 1}`, `"LEVEL" does not support operator CONTAINS`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "IS", "values": ["timeout"]}], "version": 1}`, `"TEXT_SEARCH" does not support operator IS`},
		{TypeRequestLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": ["x"]}], "version": 1}`, `filter field "TEXT_SEARCH" is not a field of a REQUEST_LOGS view`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT", "operator": "IS", "values": ["a"]}, {"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": ["b"]}], "version": 1}`, `"TEXT_SEARCH" appears more than once`},
		{TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "IS", "values": ["4h"]}], "timeRange": {"relative": "1h"}, "version": 1}`, `"TIME_RANGE" appears more than once, or beside timeRange`},
		{TypeApplicationLogs, `{"filters": [], "timeRange": {"relative": "90d"}, "version": 1}`, "timeRange.relative must be one of 30m|1h|4h|12h|24h|2d|7d|14d|30d"},
		{TypeApplicationLogs, `{"filters": [], "timeRange": {"relative": "4h", "absolute": "x"}, "version": 1}`, `unknown field "absolute"`},
		{TypeMetrics, `{"filters": [], "display": ["RESOURCE"], "version": 1}`, "display must be a JSON object"},
		{TypeMetrics, `{"filters": [], "display": {"groupBy": "\u0000"}, "version": 1}`, "display must be a JSON object of valid text"},
		{TypeMetrics, `{"filters": [], "display": {"groupBy": "` + strings.Repeat("x", maxDisplayBytes) + `"}, "version": 1}`, "at most 4096 bytes"},
		// The two display options the page reads take Render's values only
		// (w2/m854); the rest of display stays unread.
		{TypeMetrics, `{"filters": [], "display": {"requestGroupBy": "BOGUS", "rootTasksOnly": true}, "version": 1}`, "display.requestGroupBy must be one of NONE|RESOURCE|STATUS_CODE"},
		{TypeMetrics, `{"filters": [], "display": {"requestGroupBy": "HOST"}, "version": 1}`, "display.requestGroupBy must be one of"},
		{TypeMetrics, `{"filters": [], "display": {"requestGroupBy": "resource"}, "version": 1}`, "display.requestGroupBy must be one of"},
		{TypeMetrics, `{"filters": [], "display": {"aggregationMethod": "MEDIAN"}, "version": 1}`, "display.aggregationMethod must be one of AVG|MAX|MIN|NONE|QUANTILE|SUM"},
		{TypeMetrics, `{"filters": [], "display": {"aggregationMethod": 3}, "version": 1}`, "display.aggregationMethod must be one of"},
		{TypeMetrics, `{"filters": [], "display": {"aggregationMethod": null}, "version": 1}`, "display.aggregationMethod must be one of"},
		{TypeApplicationLogs, `{"filters": [], "display": {"aggregationMethod": "AVERAGE"}, "version": 1}`, "display.aggregationMethod must be one of"},
		{TypeApplicationLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS_NOT", "values": ["` + env + `"]}], "version": 1}`, `"ENVIRONMENT" does not support operator IS_NOT`},
		{TypeRequestLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS_NOT", "values": ["` + env + `"]}], "version": 1}`, `"ENVIRONMENT" does not support operator IS_NOT`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "IS_NOT", "values": ["timeout"]}], "version": 1}`, `"TEXT_SEARCH" does not support operator IS_NOT`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT", "operator": "IS_NOT", "values": ["timeout"]}], "version": 1}`, `"TEXT_SEARCH" does not support operator IS_NOT`},
		{TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "IS_NOT", "values": ["4h"]}], "version": 1}`, `"TIME_RANGE" does not support operator IS_NOT`},
		{TypeMetrics, `{"filters": [{"field": "TIME_RANGE", "operator": "IS_NOT", "values": ["4h"]}], "version": 1}`, `"TIME_RANGE" does not support operator IS_NOT`},
		{TypeApplicationLogs, `{"filters": [{"field": "LEVEL", "operator": "IS", "values": []}], "version": 1}`, `"LEVEL" needs at least one value`},
		{TypeApplicationLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["` + env + `", "` + env + `"]}], "version": 1}`, `"ENVIRONMENT" takes exactly one value`},
		{TypeApplicationLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["prj-c185th5c2rvvnhbfiltg"]}], "version": 1}`, `"ENVIRONMENT" has an invalid value: values[0] must be an environment id (evm-)`},
		{TypeApplicationLogs, `{"filters": [{"field": "RESOURCE", "operator": "IS", "values": ["evg-c185th5c2rvvnhbfiltg"]}], "version": 1}`, `"RESOURCE" has an invalid value: values[0] must be a service, Postgres or Key Value id`},
		{TypeApplicationLogs, `{"filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["STATIC_SITE"]}], "version": 1}`, `"RESOURCE_TYPE" has an invalid value: values[0] must be one of server|cron_job|postgres|redis`},
		{TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "IS", "values": ["90d"]}], "version": 1}`, "timeRange.relative must be one of"},
		{TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "IS", "values": ["4h", "1h"]}], "version": 1}`, `"TIME_RANGE" takes exactly one value`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": [""]}], "version": 1}`, `"TEXT_SEARCH" has an empty, invalid or over-long value`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": ["` + strings.Repeat("x", maxValueBytes+1) + `"]}], "version": 1}`, `"TEXT_SEARCH" has an empty, invalid or over-long value`},
		{TypeApplicationLogs, `{"filters": [{"field": "TEXT_SEARCH", "operator": "CONTAINS", "values": [` + strings.Repeat(`"x",`, maxValues) + `"x"]}], "version": 1}`, `"TEXT_SEARCH" takes at most 50 values`},
	} {
		_, err := Parse([]byte(tc.raw), tc.viewType)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: %v, want a bad request naming %q", tc.viewType, tc.raw, err, tc.want)
		}
	}
}

func TestParseValueTakesADecodedObject(t *testing.T) {
	doc, err := ParseValue(map[string]any{"filters": []any{map[string]any{"field": "LEVEL", "operator": "IS", "values": []any{"error"}}}, "version": int64(1)}, TypeApplicationLogs)
	if err != nil {
		t.Fatal(err)
	}
	if values, negated := doc.Values(FieldLevel); len(values) != 1 || values[0] != "error" || negated {
		t.Fatalf("LEVEL = %v (negated %v)", values, negated)
	}
	if values, _ := doc.Values(FieldTextSearch); values != nil {
		t.Fatalf("an absent field reads %v", values)
	}
}

// bex's pre-w3/083 document reads as Render's: TEXT with IS is TEXT_SEARCH
// with CONTAINS, and a TIME_RANGE row is the top-level timeRange. Render's
// own document, display included, comes back as it was written.
func TestParseReturnsRenderShape(t *testing.T) {
	for _, tc := range []struct {
		name, viewType, raw, want string
	}{
		{"bex's earlier spellings", TypeApplicationLogs, `{"filters": [
			{"field": "TIME_RANGE", "operator": "IS", "values": ["4h"]},
			{"field": "LEVEL", "operator": "IS_NOT", "values": ["info"]},
			{"field": "TEXT", "operator": "IS", "values": ["timeout", "refused"]}], "version": 1}`,
			`{"filters":[{"field":"LEVEL","operator":"IS_NOT","values":["info"]},{"field":"TEXT_SEARCH","operator":"CONTAINS","values":["timeout","refused"]}],"version":1,"timeRange":{"relative":"4h"}}`},
		{"a metrics view's earlier range", TypeMetrics, `{"filters": [{"field": "TIME_RANGE", "operator": "IS", "values": ["7d"]}], "version": 1}`,
			`{"filters":[],"version":1,"timeRange":{"relative":"7d"}}`},
		{"Render's document", TypeMetrics, `{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["server", "redis"]}],
			"timeRange": {"relative": "24h"}, "display": {"requestGroupBy": "STATUS_CODE", "rootTasksOnly": false, "zoom": 1.5}}`,
			`{"filters":[{"field":"RESOURCE_TYPE","operator":"IS","values":["server","redis"]}],"version":1,"timeRange":{"relative":"24h"},"display":{"requestGroupBy":"STATUS_CODE","rootTasksOnly":false,"zoom":1.5}}`},
		// bex's Edit view wrote its own Resource Type spelling until w2/088.
		{"bex's earlier Resource Types", TypeApplicationLogs, `{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS_NOT", "values": ["SERVICE", "CRON_JOB", "postgres", "KEY_VALUE"]}]}`,
			`{"filters":[{"field":"RESOURCE_TYPE","operator":"IS_NOT","values":["server","cron_job","postgres","redis"]}],"version":1}`},
		{"a metrics view's earlier Resource Type", TypeMetrics, `{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["POSTGRES"]}]}`,
			`{"filters":[{"field":"RESOURCE_TYPE","operator":"IS","values":["postgres"]}],"version":1}`},
		{"an unset range and display", TypeApplicationLogs, `{"version": 1, "filters": [], "timeRange": {}, "display": null}`,
			`{"filters":[],"version":1}`},
		{"Render's empty default", TypeRequestLogs, `{"filters": [], "version": 1}`, `{"filters":[],"version":1}`},
	} {
		doc, err := Parse([]byte(tc.raw), tc.viewType)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != tc.want {
			t.Errorf("%s: stored as %s, want %s", tc.name, raw, tc.want)
		}
		// Render's shape parses back to itself.
		again, err := Parse(raw, tc.viewType)
		if err != nil {
			t.Errorf("%s: the stored document %s does not parse: %v", tc.name, raw, err)
		} else if back, _ := json.Marshal(again); string(back) != tc.want {
			t.Errorf("%s: re-parsed as %s, want %s", tc.name, back, tc.want)
		}
	}
	doc, err := Parse([]byte(`{"filters": [{"field": "TEXT", "operator": "IS", "values": ["timeout"]}], "version": 1}`), TypeApplicationLogs)
	if err != nil {
		t.Fatal(err)
	}
	if values, negated := doc.Values(FieldTextSearch); len(values) != 1 || values[0] != "timeout" || negated {
		t.Fatalf("an earlier TEXT filter reads as TEXT_SEARCH %v (negated %v)", values, negated)
	}
}

var projectResources = []Resource{
	{ID: "srv-web", Name: "web", Type: "web_service", EnvironmentID: env},
	{ID: "srv-legacy", Name: "legacy", Type: ""},
	{ID: "srv-private", Name: "internal", Type: "private_service", EnvironmentID: env},
	{ID: "srv-worker", Name: "worker", Type: "background_worker"},
	{ID: "srv-cron", Name: "nightly", Type: "cron_job", EnvironmentID: env},
	{ID: "srv-docs", Name: "docs", Type: "static_site", EnvironmentID: env},
	{ID: "dpg-db", Name: "db", Type: KindPostgres, EnvironmentID: env},
	{ID: "red-kv", Name: "cache", Type: KindKeyValue},
}

func scopeIDs(rs []Resource) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return strings.Join(out, ",")
}

func TestScopeSelectsWhatAViewReads(t *testing.T) {
	filter := func(field, op string, values ...string) Document {
		return Document{Filters: []Filter{{Field: field, Operator: op, Values: values}}, Version: Version}
	}
	for _, tc := range []struct {
		name     string
		viewType string
		doc      Document
		want     string
	}{
		{"application logs read every service, cron job and datastore, never a static site", TypeApplicationLogs, Default(),
			"srv-web,srv-legacy,srv-private,srv-worker,srv-cron,dpg-db,red-kv"},
		{"request logs read web services only", TypeRequestLogs, Default(), "srv-web,srv-legacy"},
		{"an environment narrows to its resources", TypeApplicationLogs, filter(FieldEnvironment, OpIs, env),
			"srv-web,srv-private,srv-cron,dpg-db"},
		{"the legacy env- spelling names the same environment", TypeApplicationLogs, filter(FieldEnvironment, OpIs, "env-c185th5c2rvvnhbfiltg"),
			"srv-web,srv-private,srv-cron,dpg-db"},
		{"resource IS", TypeApplicationLogs, filter(FieldResource, OpIs, "srv-cron", "red-kv"), "srv-cron,red-kv"},
		{"resource IS_NOT", TypeApplicationLogs, filter(FieldResource, OpIsNot, "srv-cron", "red-kv"),
			"srv-web,srv-legacy,srv-private,srv-worker,dpg-db"},
		{"resource type IS", TypeApplicationLogs, filter(FieldResourceType, OpIs, ResourceTypePostgres, ResourceTypeKeyValue), "dpg-db,red-kv"},
		{"resource type IS_NOT", TypeApplicationLogs, filter(FieldResourceType, OpIsNot, ResourceTypeService), "srv-cron,dpg-db,red-kv"},
		{"filters combine", TypeApplicationLogs, Document{Version: Version, Filters: []Filter{
			{Field: FieldEnvironment, Operator: OpIs, Values: []string{env}},
			{Field: FieldResourceType, Operator: OpIs, Values: []string{ResourceTypeService, ResourceTypeCronJob}},
		}}, "srv-web,srv-private,srv-cron"},
		{"request logs keep their own rule under a filter", TypeRequestLogs, filter(FieldResourceType, OpIs, ResourceTypeService), "srv-web,srv-legacy"},
		{"service metrics read every resource, a static site as a Service", TypeMetrics, Default(),
			"srv-web,srv-legacy,srv-private,srv-worker,srv-cron,srv-docs,dpg-db,red-kv"},
		{"a metrics view's Services include its static sites", TypeMetrics, filter(FieldResourceType, OpIs, ResourceTypeService),
			"srv-web,srv-legacy,srv-private,srv-worker,srv-docs"},
		{"a metrics view narrows to an environment", TypeMetrics, filter(FieldEnvironment, OpIs, env),
			"srv-web,srv-private,srv-cron,srv-docs,dpg-db"},
		// Render's spellings, and bex's earlier ones (before w2/088), which a
		// document built without Parse may still carry.
		{"Render's resource types", TypeApplicationLogs, filter(FieldResourceType, OpIs, "postgres", "redis"), "dpg-db,red-kv"},
		{"Render's server is every service, a metrics view's static sites too", TypeMetrics, filter(FieldResourceType, OpIs, "server"),
			"srv-web,srv-legacy,srv-private,srv-worker,srv-docs"},
		{"Render's spellings negate", TypeApplicationLogs, filter(FieldResourceType, OpIsNot, "server", "cron_job"), "dpg-db,red-kv"},
		{"bex's earlier spellings read as Render's", TypeApplicationLogs, filter(FieldResourceType, OpIs, "POSTGRES", "KEY_VALUE"), "dpg-db,red-kv"},
		{"bex's earlier spellings negate alike", TypeMetrics, filter(FieldResourceType, OpIsNot, "SERVICE", "CRON_JOB"), "dpg-db,red-kv"},
		{"an unknown type keeps nothing", TypeApplicationLogs, filter(FieldResourceType, OpIs, "worker"), ""},
	} {
		if got := scopeIDs(tc.doc.Scope(tc.viewType, projectResources)); got != tc.want {
			t.Errorf("%s: scope = %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := Default().Scope(TypeApplicationLogs, nil); got == nil || len(got) != 0 {
		t.Errorf("an empty project's scope = %#v, want an empty list", got)
	}
}

// A view's document holds Render's Resource Type spelling, bex's earlier one
// read as Render's (w2/088), and an unknown one is refused by its index and
// Render's spellings, never by the value (w2/m852, w22/m1214).
func TestResourceTypeSpellings(t *testing.T) {
	doc, err := Parse([]byte(`{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["server", "CRON_JOB", "POSTGRES", "redis"]}]}`), TypeMetrics)
	if err != nil {
		t.Fatal(err)
	}
	if values, _ := doc.Values(FieldResourceType); !slices.Equal(values, []string{"server", "cron_job", "postgres", "redis"}) {
		t.Errorf("values = %v, want Render's spelling", values)
	}
	_, err = Parse([]byte(`{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["Server"]}]}`), TypeMetrics)
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "values[0] must be one of server|cron_job|postgres|redis") || strings.Contains(err.Error(), "Server") {
		t.Errorf("a miscased type = %v, want refused by index", err)
	}
	for v, want := range map[string]string{"server": "server", "SERVICE": "server", "cron_job": "cron_job", "CRON_JOB": "cron_job", "postgres": "postgres", "POSTGRES": "postgres", "redis": "redis", "KEY_VALUE": "redis"} {
		if got, ok := CanonicalResourceType(v); !ok || got != want {
			t.Errorf("CanonicalResourceType(%q) = %q, %v; want %q", v, got, ok, want)
		}
	}
	if _, ok := CanonicalResourceType("key_value"); ok {
		t.Error("key_value is neither Render's spelling nor bex's")
	}
}
