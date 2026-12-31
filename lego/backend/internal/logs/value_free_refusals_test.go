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
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// A log filter's refusal names the filter and the rule, never the value: a
// malformed /regex/ is refused by RE2's objection alone, as regexp's own error
// quotes the expression (w34-routine/436), and an unknown type or textMode by
// the values the field accepts (w34-routine/429).
func TestLogFilterRefusalsDoNotRepeatTheValue(t *testing.T) {
	regex := "/(" + valueFreeMarker + "/"
	for _, tc := range []struct {
		name string
		q    LogQuery
		want string
	}{
		{"text", LogQuery{Search: []string{"ok", regex}}, "invalid text filter: a /…/ value must be an RE2 regular expression (missing closing ))"},
		{"host", LogQuery{Host: []string{regex}}, "invalid host filter: "},
		{"statusCode", LogQuery{StatusCode: []string{regex}}, "invalid statusCode filter: "},
		{"method", LogQuery{Method: []string{regex}}, "invalid method filter: "},
		{"path", LogQuery{Path: []string{regex}}, "invalid path filter: "},
		{"instance", LogQuery{Instance: []string{regex}}, "invalid instance ID"},
		{"a view's instance", LogQuery{Instance: []string{regex}, viewInstance: true}, "invalid instance filter: "},
		{"level", LogQuery{Level: []string{regex}}, "invalid level filter: "},
		{"type", LogQuery{Types: []string{valueFreeMarker}}, "type must be one of app|request|build|predeploy|sandbox"},
		{"textMode", LogQuery{TextMode: valueFreeMarker}, "textMode must be one of raw|display"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.q.validate()
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validate = %v, want a 400 containing %q", err, tc.want)
			}
			if strings.Contains(err.Error(), valueFreeMarker) {
				t.Errorf("validate = %q repeats the value", err.Error())
			}
		})
	}
	// compileLevelFilter refuses with the same sentence should the combined
	// pattern ever fail where each value compiled.
	if err := core.FilterExpressionRefusal("level", errors.New(valueFreeMarker)); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), valueFreeMarker) {
		t.Errorf("FilterExpressionRefusal = %v, want a 400 without the parser's error", err)
	}
}

// The same refusals reach REST, GraphQL and MCP without the value. A `type`
// value is never refused there: one that names no line reads none (w6/346).
func TestLogFilterRefusalsAreValueFreeOnEverySurface(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z x"}}, sampleApp("web"), podFor("web", "web-1"))
	regex := "/[" + valueFreeMarker + "/"
	for name, query := range map[string]url.Values{
		"text":     {"text": {regex}},
		"path":     {"path": {regex}},
		"textMode": {"textMode": {valueFreeMarker}},
	} {
		query.Set("resource", "web")
		for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=level&"} {
			rec := serveREST(svc, http.MethodGet, path+query.Encode())
			if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), valueFreeMarker) {
				t.Errorf("REST %s %s = %d %s, want a 400 without the value", path, name, rec.Code, rec.Body)
			}
		}
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]string{
		"text":     `text: "` + regex + `"`,
		"host":     `host: ["` + regex + `"]`,
		"textMode": `textMode: "` + valueFreeMarker + `"`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ logs(resource: "web", ` + args + `) { hasMore } }`})
		raw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || strings.Contains(string(raw), valueFreeMarker) {
			t.Errorf("GraphQL %s errors = %s, want a refusal without the value", name, raw)
		}
	}

	cs := mcpLogsClient(t, svc)
	for name, args := range map[string]map[string]any{
		"text": {"text": []string{regex}},
	} {
		args["resource"] = []string{"web"}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil || !res.IsError || strings.Contains(rendertest.MCPText(t, res), valueFreeMarker) {
			t.Errorf("MCP list_logs %s = %v %+v, want a tool error without the value", name, err, res)
		}
	}
}

// A sandbox group's unsupported label is refused, without repeating it,
// before the group resolves: the same 400 whether the group exists or not
// (w34-routine/452). One of Render's six names the labels a group carries,
// and a label no read takes answers REST's sentence (w6/355).
func TestSandboxLabelRefusalIsValueFreeAndPrecedesTheGroup(t *testing.T) {
	svc := &Service{
		Base:      &core.Base{Client: fakeClientWith(), Namespace: "default"},
		Sandboxes: &scriptedSandboxes{workspace: "tea-1", visible: []string{sbxMine}},
		LabelValues: func(context.Context, string, string, LogQuery) ([]string, error) {
			return []string{LogTypeSandbox}, nil
		},
	}
	ctx := context.Background()
	for _, group := range []string{sbxGroup, unknownSbg} {
		for label, want := range map[string]string{
			LabelHost:       "bad request: label must be one of level|type for a sandbox group (sbg-)",
			valueFreeMarker: "invalid label",
		} {
			_, err := svc.LogLabelValues(ctx, label, LogQuery{App: group})
			if !errors.Is(err, core.ErrBadRequest) || err.Error() != want {
				t.Errorf("%s label %s = %v, want %q", group, label, err, want)
			}
		}
	}
	if got, err := svc.LogLabelValues(ctx, LabelType, LogQuery{App: sbxGroup}); err != nil || !slices.Equal(got, []string{LogTypeSandbox}) {
		t.Errorf("a supported label = %v %v, want its values", got, err)
	}
	// level answers Render's fixed list (w6/344), but only once the group
	// resolves.
	if got, err := svc.LogLabelValues(ctx, LabelLevel, LogQuery{App: sbxGroup}); err != nil || !slices.Equal(got, renderLevels) {
		t.Errorf("level = %v %v, want Render's %v", got, err, renderLevels)
	}
	for _, label := range []string{LabelType, LabelLevel} {
		if _, err := svc.LogLabelValues(ctx, label, LogQuery{App: unknownSbg}); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s on an unknown group = %v, want not found", label, err)
		}
	}
}

// A project read names a resource outside its scope by its index, and a
// project tail's malformed filterDocument without the text (w34-routine/438).
func TestProjectScopeRefusalsDoNotRepeatTheValue(t *testing.T) {
	svc, _ := projectFixture()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ logs(project: "prj-observed", resource: "` + valueFreeMarker + `") { hasMore } }`})
	raw, _ := json.Marshal(res.Errors)
	if len(res.Errors) == 0 || !strings.Contains(string(raw), "resource[0] does not belong to the requested scope") || strings.Contains(string(raw), valueFreeMarker) {
		t.Errorf("GraphQL errors = %s, want resource[0]'s 400", raw)
	}
	rec := subscribeProject(t, svc, url.Values{"project": {"prj-observed"}, "filterDocument": {`{"` + valueFreeMarker}}, time.Second)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "filterDocument is not JSON") || strings.Contains(rec.Body.String(), valueFreeMarker) {
		t.Errorf("subscribe = %d %s, want a 400 without the document", rec.Code, rec.Body)
	}
	rec = subscribeProject(t, svc, url.Values{"project": {"prj-observed"}, "filterDocument": {`{"version": 1, "timeRange": {"relative": "` + valueFreeMarker + `"}}`}}, time.Second)
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), valueFreeMarker) {
		t.Errorf("subscribe = %d %s, want a 400 without the value", rec.Code, rec.Body)
	}
}
