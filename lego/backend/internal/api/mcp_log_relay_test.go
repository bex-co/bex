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
	"maps"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// TestMCPLogToolsRelayTheirReadsRefusals is w6/381: Render's list_logs and
// list_log_label_values handlers judge the resource's presence, the time
// bounds, the direction and list_logs' limit themselves, in their own words,
// and forward the call to /v1/logs or /v1/logs/values, relaying any refusal
// of that read as `received response code 400: <REST's sentence>` (read live
// 2026-12-24 on the reference account's web service). An empty resource array
// reaches the read. Each tool answers both kinds as Render's does, through
// the composed server, and the store is never asked.
func TestMCPLogToolsRelayTheirReadsRefusals(t *testing.T) {
	asked := 0
	_, srv := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		LogHistory: func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) {
			asked++
			return nil, nil
		},
		LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) {
			asked++
			return nil, nil
		},
	})
	cs := mcpSession(t, srv)
	const relayed = "received response code 400: "
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const day = 24 * time.Hour
	const (
		tooOld    = relayed + "start time must not be before 30 days ago"
		order     = relayed + "start time must be before end time"
		future    = relayed + "start time must not be in the future"
		noScope   = relayed + "must specify at least one resource in filters"
		noProject = relayed + "region requires project"
		unparsed  = `parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`
		noLimit   = "invalid limit 0: must be between 1 and 100"
		missing   = "required parameter not present: resource"
		direction = `invalid direction "sideways": must be one of: backward, forward`
	)
	web := []string{"web"}
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
		// logsOnly is a case of list_logs' limit, which
		// list_log_label_values does not take.
		logsOnly bool
	}{
		// The read's refusals, relayed.
		{"a start 40 days back", map[string]any{"resource": web, "startTime": at(-40 * day)}, tooOld, false},
		{"an endTime alone 8 days back", map[string]any{"resource": web, "endTime": at(-8 * day)}, order, false},
		{"an inverted window", map[string]any{"resource": web, "startTime": at(-time.Hour), "endTime": at(-2 * time.Hour)}, order, false},
		{"a start alone ahead", map[string]any{"resource": web, "startTime": at(10 * time.Minute)}, future, false},
		{"an empty resource array", map[string]any{"resource": []string{}}, noScope, false},
		{"a resource array of blanks", map[string]any{"resource": []string{" ", ""}}, noScope, false},
		{"an empty resource array and a start 40 days back", map[string]any{"resource": []string{}, "startTime": at(-40 * day)}, noScope, false},
		{"a region beside a resource", map[string]any{"resource": web, "region": "oregon"}, noProject, false},
		{"a region alone", map[string]any{"region": "oregon"}, noProject, false},
		// The handler's own, in its words, before any of the read's.
		{"no resource", map[string]any{"startTime": at(-40 * day)}, missing, false},
		{"an unparsed start", map[string]any{"resource": web, "startTime": "yesterday"}, unparsed, false},
		{"an unparsed start beside an empty resource array", map[string]any{"resource": []string{}, "startTime": "yesterday"}, unparsed, false},
		{"an unparsed start beside a region alone", map[string]any{"region": "oregon", "startTime": "yesterday"}, unparsed, false},
		{"an unparsed end beside an old start", map[string]any{"resource": web, "startTime": at(-40 * day), "endTime": "yesterday"}, unparsed, false},
		{"a direction outside the enum", map[string]any{"resource": []string{}, "direction": "sideways"}, direction, false},
		{"a zero limit", map[string]any{"resource": web, "limit": 0}, noLimit, true},
		{"a zero limit and a start 40 days back", map[string]any{"resource": web, "limit": 0, "startTime": at(-40 * day)}, noLimit, true},
		{"a zero limit beside an empty resource array", map[string]any{"resource": []string{}, "limit": 0}, noLimit, true},
	} {
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			if tc.logsOnly && tool != "list_logs" {
				continue
			}
			args := maps.Clone(tc.args)
			if tool == "list_log_label_values" {
				args["label"] = "level"
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Fatalf("%s, %s: %v", tool, tc.name, err)
			}
			if got := rendertest.MCPText(t, res); !res.IsError || got != tc.want {
				t.Errorf("%s, %s = isError %v %q, want %q", tool, tc.name, res.IsError, got, tc.want)
			}
		}
	}
	if asked != 0 {
		t.Errorf("the store was asked %d times, want never", asked)
	}
}
