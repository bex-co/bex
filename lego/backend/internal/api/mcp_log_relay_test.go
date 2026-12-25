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
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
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

// TestMCPLogToolsRelayTheirReadsNotFoundAndForbidden is w6/397: Render's
// list_logs and list_log_label_values forward a call to /v1/logs or
// /v1/logs/values beside the selected workspace, and client.ErrorFromResponse
// (render-mcp-server pkg/client/client.go at 7466ded) relays a 404 as
// `received response code 404: <message>` and any 403 as `forbidden`. Read
// live 2026-12-25 with the reference account's Render CLI login: a srv- or
// crn- id that exists nowhere answers `received response code 404: not found:
// service: <id>`, a dpg-, red-, job-, sbg- or wfl- one `received response
// code 404: not found`, and a name `received response code 400: unknown
// resource type for logs: <name>`, on both tools, before an inverted window.
// bex's tools relay what its REST reads answer (w6/369, w6/382): in the
// workspace a call names or selects, a resource, project or environment of
// another workspace answers as one that exists nowhere, and a caller who may
// not read its logs reads `forbidden` whether the resource exists or not.
func TestMCPLogToolsRelayTheirReadsNotFoundAndForbidden(t *testing.T) {
	const (
		ws, other = "tea-cli", "tea-other"
		nowhere   = "c185th5c2rvvnhbfiltj"
	)
	now := currentHour()
	prj, otherPrj, foreignPrj := ids.New(ids.Project), ids.New(ids.Project), ids.New(ids.Project)
	env, otherEnv, foreignEnv := ids.New(ids.Environment), ids.New(ids.Environment), ids.New(ids.Environment)
	web, otherWeb, foreign := ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service)
	foreignKV, foreignPG := censusDatastore(other, "other", now)
	app := func(tenant, name, id string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = tenant
		a.Labels[core.LabelTenant] = tenant
		a.Spec.Type = appv1alpha1.TypeWebService
		return a
	}
	server := func(authz core.Checker) *Server {
		_, srv := serverWith(t, &core.Base{
			Client:    fakeClient(app(ws, "web", web), app(ws, "other-web", otherWeb), app(other, "foreign", foreign), foreignKV, foreignPG),
			Namespace: "default", Workspace: fakeWorkspace{"client-1": ws}, Authz: authz,
			Clock: func() time.Time { return now }, Plans: proPlan(),
		}, Deps{
			APIKeys: newFakeKeyStore(),
			ProjectsStore: w6369Projects{
				projects: []store.Project{{ID: prj, TenantID: ws, Name: "shop"}, {ID: otherPrj, TenantID: ws, Name: "blog"}, {ID: foreignPrj, TenantID: other, Name: "other"}},
				envs: []store.Environment{
					{ID: ids.EnvironmentStorageID(env), ProjectID: prj, TenantID: ws},
					{ID: ids.EnvironmentStorageID(otherEnv), ProjectID: otherPrj, TenantID: ws},
					{ID: ids.EnvironmentStorageID(foreignEnv), ProjectID: foreignPrj, TenantID: other},
				},
				services: map[string][]store.ProjectService{
					prj:        {{ID: web, Name: "web", Type: appv1alpha1.TypeWebService, EnvironmentID: env}},
					otherPrj:   {{ID: otherWeb, Name: "other-web", Type: appv1alpha1.TypeWebService, EnvironmentID: otherEnv}},
					foreignPrj: {{ID: foreign, Name: "foreign", Type: appv1alpha1.TypeWebService, EnvironmentID: foreignEnv}},
				},
			},
			LogHistory:     func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
			LogLabelValues: func(context.Context, string, string, logs.LogQuery) ([]string, error) { return nil, nil },
		})
		return srv
	}
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	call := func(srv *Server, tool string, args map[string]any) (bool, string) {
		t.Helper()
		args = maps.Clone(args)
		args["workspaceId"] = ws
		if tool == "list_log_label_values" {
			args["label"] = "level"
		}
		res := mcpCall(t, srv, caller, tool, args)
		return res.IsError, mcpText(res)
	}
	relayed404 := func(msg string) string { return "received response code 404: " + msg }
	relayed400 := func(msg string) string { return "received response code 400: " + msg }
	inverted := map[string]any{"startTime": now.Format(time.RFC3339), "endTime": now.Add(-time.Hour).Format(time.RFC3339)}
	with := func(args map[string]any, more map[string]any) map[string]any {
		out := maps.Clone(args)
		maps.Copy(out, more)
		return out
	}
	resource := func(values ...string) map[string]any { return map[string]any{"resource": values} }

	member := server(nil)
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		// A resource named alone, of nothing or of another workspace.
		{"a srv- id that exists nowhere", resource("srv-" + nowhere), relayed404("not found: service: srv-" + nowhere)},
		{"a crn- id that exists nowhere", resource("crn-" + nowhere), relayed404("not found: service: crn-" + nowhere)},
		{"another workspace's service", resource(foreign), relayed404("not found: service: " + foreign)},
		{"a dpg- id that exists nowhere", resource("dpg-" + nowhere), relayed404("not found")},
		{"a red- id that exists nowhere", resource("red-" + nowhere), relayed404("not found")},
		{"a job- id that exists nowhere", resource("job-" + nowhere), relayed404("not found")},
		{"another workspace's Postgres", resource(foreignPG.Name), relayed404("not found")},
		{"another workspace's Key Value", resource(foreignKV.Name), relayed404("not found")},
		{"a name", resource("my-service"), relayed400("unknown resource type for logs: my-service")},
		{"another workspace's service by name", resource("foreign"), relayed400("unknown resource type for logs: foreign")},
		{"a value of other characters than an id's", resource("SRV-UPPER"), relayed400("unknown resource type for logs")},
		{"several, the first it cannot find", resource(web, "srv-"+nowhere, foreign), relayed404("not found: service: srv-" + nowhere)},
		{"before an inverted window", with(resource("srv-"+nowhere), inverted), relayed404("not found: service: srv-" + nowhere)},
		// A project or an environment, of nothing, of another project or of
		// another workspace, and a resource the scope does not hold.
		{"a project that exists nowhere", map[string]any{"project": "prj-" + nowhere}, relayed404("not found: project prj-" + nowhere + " not found")},
		{"another workspace's project", map[string]any{"project": foreignPrj}, relayed404("not found: project " + foreignPrj + " not found")},
		{"an environment that exists nowhere", map[string]any{"project": prj, "environment": "evm-" + nowhere}, relayed404("not found: environment: evm-" + nowhere)},
		{"another project's environment", map[string]any{"project": prj, "environment": otherEnv}, relayed404("not found: environment: " + otherEnv)},
		{"another workspace's environment", map[string]any{"project": prj, "environment": foreignEnv}, relayed404("not found: environment: " + foreignEnv)},
		{"another project's resource", map[string]any{"project": prj, "resource": []string{otherWeb}}, relayed404("not found: " + otherWeb)},
		{"another workspace's resource beside a project", map[string]any{"project": prj, "resource": []string{foreign}}, relayed404("not found: " + foreign)},
		{"a resource that exists nowhere beside a project", map[string]any{"project": prj, "resource": []string{"srv-" + nowhere}}, relayed404("not found: srv-" + nowhere)},
		{"a project before an inverted window", with(map[string]any{"project": "prj-" + nowhere}, inverted), relayed404("not found: project prj-" + nowhere + " not found")},
	} {
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			if failed, got := call(member, tool, tc.args); !failed || got != tc.want {
				t.Errorf("%s, %s = isError %v %q, want %q", tool, tc.name, failed, got, tc.want)
			}
		}
	}

	// A workspace selected for the session reads alike.
	session := mcpSelectingSession(t, member, caller)
	selectWorkspace(t, session, ws)
	for _, tool := range []string{"list_logs", "list_log_label_values"} {
		args := resource(foreign)
		if tool == "list_log_label_values" {
			args["label"] = "level"
		}
		if failed, got := callResult(t, session, tool, args); !failed || got != relayed404("not found: service: "+foreign) {
			t.Errorf("%s, another workspace's service with %s selected = isError %v %q", tool, ws, failed, got)
		}
	}

	// The workspace's own scope reads.
	for _, args := range []map[string]any{resource(web), {"project": prj}, {"project": prj, "environment": env, "resource": []string{web}}} {
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			if failed, got := call(member, tool, args); failed {
				t.Errorf("%s %v = %q, want a read", tool, args, got)
			}
		}
	}

	// A viewer, who may view the workspace but not read its logs, reads
	// Render's relayed 403 for a resource of it and one that exists nowhere
	// alike.
	viewer := server(&relationChecker{workspace: ws, held: map[string]bool{core.RelCanView: true}})
	for _, args := range []map[string]any{resource(web), resource("srv-" + nowhere), resource("dpg-" + nowhere), resource("red-" + nowhere)} {
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			if failed, got := call(viewer, tool, args); !failed || got != "forbidden" {
				t.Errorf("%s %v as a viewer = isError %v %q, want %q", tool, args, failed, got, "forbidden")
			}
		}
	}
}
