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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6369Projects is two projects of one workspace, each with an environment,
// served to the real projects feature, which reads each service's region
// from its App.
type w6369Projects struct {
	sweepProjectStore
	projects []store.Project
	envs     []store.Environment
	services map[string][]store.ProjectService
}

func (p w6369Projects) GetProject(_ context.Context, id string) (store.Project, error) {
	for _, project := range p.projects {
		if id == project.ID {
			return project, nil
		}
	}
	return store.Project{}, fmt.Errorf("project: %w", store.ErrNotFound)
}

func (p w6369Projects) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	for _, env := range p.envs {
		if ids.EnvironmentStorageID(id) == env.ID {
			return env, nil
		}
	}
	return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
}

func (p w6369Projects) ListProjectServices(_ context.Context, projectID string) ([]store.ProjectService, error) {
	return p.services[projectID], nil
}

// w6/369: Render's /v1/logs, /logs/values and /logs/subscribe answer a scope
// they cannot find in sentences of their own (read live 2026-12-24 with the
// reference account's Render CLI login, on its running web service, the
// project holding it, another of its projects and their environments):
//
//   - a resource beside a project or environment that does not hold it, one
//     of another project, one in no project and one that exists nowhere
//     alike, is 404 `not found: <id>`, the first such in the order named;
//   - a project that exists nowhere is 404 `not found: project <id> not
//     found`, and an environment of another project, or of none, 404 `not
//     found: environment: <id>`;
//   - those answer after a parameter that does not parse and before the
//     window, a zero limit, the region and an instance, the project before
//     the environment and the environment before the resource;
//   - a region none of the scope's resources are in is 400 `none of the
//     project's resources are in region <region>`, a resource of the scope
//     named beside it or not: after the window and a zero limit, before an
//     instance;
//   - a blank resource beside a project is dropped.
//
// Render repeats any value; bex repeats one only when it is made of an id's
// characters (ADR006). A resource of the scope named beside a region some of
// the scope's other resources are in reads nothing, as the /metrics reads
// answer it (w6/356). The tail takes a zero limit.
func TestRenderLogReadsAnswerAScopeTheyCannotFindInRendersWords(t *testing.T) {
	const (
		ws      = "tea-cli"
		missing = "srv-c185th5c2rvvnhbfiltj"
		noPrj   = "prj-c185th5c2rvvnhbfiltj"
		noEnv   = "evm-c185th5c2rvvnhbfiltj"
		none    = "none of the project's resources are in region singapore"
	)
	now := currentHour()
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	inverted := "&startTime=" + end + "&endTime=" + start
	prjA, prjB := ids.New(ids.Project), ids.New(ids.Project)
	envA, envB := ids.New(ids.Environment), ids.New(ids.Environment)
	webA, webF, webB, loose := ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service)
	app := func(name, id, region string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = ws
		a.Labels[core.LabelTenant] = ws
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		if region != "" {
			a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: region}
		}
		return a
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(
			app("web-a", webA, "oregon"), app("web-f", webF, "frankfurt"),
			app("web-b", webB, "oregon"), app("loose", loose, "oregon"),
		),
		Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
		Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prjA, TenantID: ws, Name: "shop"}, {ID: prjB, TenantID: ws, Name: "blog"}},
			envs: []store.Environment{
				{ID: ids.EnvironmentStorageID(envA), ProjectID: prjA, TenantID: ws},
				{ID: ids.EnvironmentStorageID(envB), ProjectID: prjB, TenantID: ws},
			},
			services: map[string][]store.ProjectService{
				prjA: {
					{ID: webA, Name: "web-a", Type: appv1alpha1.TypeWebService, EnvironmentID: envA},
					{ID: webF, Name: "web-f", Type: appv1alpha1.TypeWebService, EnvironmentID: envA},
				},
				prjB: {{ID: webB, Name: "web-b", Type: appv1alpha1.TypeWebService, EnvironmentID: envB}},
			},
		},
		LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
			return []logs.LogEntry{{
				Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
				Message:   "hello from " + q.App,
				Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
			}}, nil
		},
		LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
			return []string{q.App + "-1"}, nil
		},
		Region:       "fsn1",
		DashboardURL: "https://dashboard.bex.co",
	})
	read := func(path string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	reads := []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"}
	for _, path := range reads {
		path += "ownerId=" + ws + "&"
		for query, want := range map[string]string{
			// A resource the scope does not hold, the first such in order.
			"resource=" + webB + "&project=" + prjA:                                                 "not found: " + webB,
			"resource=" + loose + "&project=" + prjA:                                                "not found: " + loose,
			"resource=" + missing + "&project=" + prjA:                                              "not found: " + missing,
			"resource=" + webB + "&project=" + prjA + "&environment=" + envA:                        "not found: " + webB,
			"resource=" + webA + "&resource=" + loose + "&resource=" + missing + "&project=" + prjA: "not found: " + loose,
			"resource=" + missing + "&resource=" + loose + "&project=" + prjA:                       "not found: " + missing,
			"resource=" + webB + "&project=" + prjA + "&region=singapore":                           "not found: " + webB,
			"resource=" + webB + "&project=" + prjA + "&region=mars":                                "not found: " + webB,
			"resource=" + webB + "&project=" + prjA + inverted:                                      "not found: " + webB,
			"resource=" + webB + "&project=" + prjA + "&limit=0":                                    "not found: " + webB,
			"resource=" + webB + "&project=" + prjA + "&instance=bogus":                             "not found: " + webB,
			// A project or an environment it cannot find.
			"project=" + noPrj:                                                "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&environment=" + envA:                       "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&resource=" + loose:                         "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&region=singapore":                          "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&region=mars":                               "not found: project " + noPrj + " not found",
			"project=" + noPrj + inverted:                                     "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&limit=0":                                   "not found: project " + noPrj + " not found",
			"project=" + noPrj + "&instance=bogus":                            "not found: project " + noPrj + " not found",
			"project=" + prjA + "&environment=" + envB:                        "not found: environment: " + envB,
			"project=" + prjA + "&environment=" + noEnv:                       "not found: environment: " + noEnv,
			"project=" + prjA + "&environment=" + envB + "&resource=" + loose: "not found: environment: " + envB,
			"project=" + prjA + "&environment=" + envB + "&region=singapore":  "not found: environment: " + envB,
			"project=" + prjA + "&environment=" + envB + inverted:             "not found: environment: " + envB,
			"project=" + prjA + "&environment=" + envB + "&limit=0":           "not found: environment: " + envB,
			"project=" + prjA + "&environment=" + envB + "&instance=bogus":    "not found: environment: " + envB,
			// A value of other characters than an id's is not repeated (ADR006).
			"resource=SRV-UPPER&project=" + prjA:         "not found",
			"project=PRJ-UPPER":                          "not found: project not found",
			"project=" + prjA + "&environment=EVM-UPPER": "not found: environment",
		} {
			if status, msg, body := read(path + query); status != http.StatusNotFound || msg != want {
				t.Errorf("GET %s%s = %d %s, want 404 %q", path, query, status, body, want)
			}
		}
		// A region none of the scope's resources are in, a resource of the
		// scope named beside it or not.
		for _, query := range []string{
			"project=" + prjA + "&region=singapore",
			"project=" + prjA + "&region=singapore&resource=" + webA,
			"project=" + prjA + "&environment=" + envA + "&region=singapore",
			"project=" + prjA + "&region=singapore&instance=bogus",
			"project=" + prjA + "&region=singapore&type=bogus",
		} {
			if status, msg, body := read(path + query); status != http.StatusBadRequest || msg != none {
				t.Errorf("GET %s%s = %d %s, want 400 %q", path, query, status, body, none)
			}
		}
		// The window answers before it.
		if status, msg, body := read(path + "project=" + prjA + "&region=singapore" + inverted); status != http.StatusBadRequest || msg != "start time must be before end time" {
			t.Errorf("GET %s with region=singapore and an inverted window = %d %s, want the window's 400", path, status, body)
		}
		// A parameter that does not parse answers first.
		for _, query := range []string{
			"resource=" + webB + "&project=" + prjA + "&startTime=garbage",
			"project=" + noPrj + "&startTime=garbage",
			"project=" + prjA + "&environment=" + envB + "&startTime=garbage",
			"project=" + prjA + "&region=singapore&startTime=garbage",
		} {
			if status, msg, body := read(path + query); status != http.StatusBadRequest || !strings.Contains(msg, "startTime") {
				t.Errorf("GET %s%s = %d %s, want startTime's 400", path, query, status, body)
			}
		}
	}
	// A zero limit answers before the region on the reads that page; the
	// tail takes one.
	for _, path := range reads[:2] {
		for _, scope := range []string{"project=" + prjA + "&region=singapore", "project=" + prjA, "resource=" + webA, "resource=" + webA + "&project=" + prjA} {
			query := path + "ownerId=" + ws + "&" + scope + "&limit=0"
			if status, msg, body := read(query); status != http.StatusBadRequest || msg != "limit must be greater than 0" {
				t.Errorf("GET %s = %d %s, want the limit's 400", query, status, body)
			}
		}
	}
	if status, msg, body := read("/v1/logs/subscribe?ownerId=" + ws + "&project=" + prjA + "&region=singapore&limit=0"); status != http.StatusBadRequest || msg != none {
		t.Errorf("GET /logs/subscribe with region=singapore and limit=0 = %d %s, want 400 %q", status, body, none)
	}

	// A blank resource beside a project is dropped; a resource of the scope
	// named beside a region other resources of the scope are in reads
	// nothing.
	window := "&startTime=" + start + "&endTime=" + end
	for query, want := range map[string][]string{
		"project=" + prjA + "&resource=":                              {webA, webF},
		"project=" + prjA + "&resource=&resource=" + webA:             {webA},
		"project=" + prjA + "&region=frankfurt":                       {webF},
		"project=" + prjA + "&region=frankfurt&resource=" + webA:      {},
		"project=" + prjA + "&region=frankfurt&resource=" + webF:      {webF},
		"project=" + prjA + "&environment=" + envA + "&region=oregon": {webA},
	} {
		status, _, body := read("/v1/logs?ownerId=" + ws + "&" + query + window)
		if status != http.StatusOK {
			t.Errorf("GET /logs?%s = %d %s, want 200", query, status, body)
			continue
		}
		for _, id := range []string{webA, webF} {
			if got, wanted := strings.Contains(body, `"value":"`+id+`"`), strings.Contains(strings.Join(want, " "), id); got != wanted {
				t.Errorf("GET /logs?%s read %s: %s, want only %v", query, id, body, want)
			}
		}
	}

	// GraphQL and MCP share the scope: the region's sentence, and a resource
	// of the scope beside another region reads nothing.
	gql := func(args string) string {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"{ logs(`+args+`){ logs { message } } }"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("GraphQL logs(%s) = %d %s", args, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := gql(`project:\"` + prjA + `\", region:\"singapore\"`); !strings.Contains(body, none) {
		t.Errorf("GraphQL logs region=singapore = %s, want %q", body, none)
	}
	if body := gql(`project:\"` + prjA + `\", resource:\"` + webA + `\", region:\"frankfurt\", startTime:\"` + start + `\", endTime:\"` + end + `\"`); strings.Contains(body, `"errors"`) || strings.Contains(body, webA) {
		t.Errorf("GraphQL logs of an oregon resource with region=frankfurt = %s, want an empty page", body)
	}
	caller := core.Identity{Subject: "client-1", Method: "api_key"}
	// MCP relays it, as Render's handler relays its read's refusals (w6/381).
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjA, "region": "singapore"}); !res.IsError || mcpText(res) != "received response code 400: "+none {
		t.Errorf("MCP list_logs region=singapore = %s, want the relayed %q", mcpText(res), none)
	}
	if res := mcpCall(t, srv, caller, "list_logs", map[string]any{"project": prjA, "resource": []string{webA}, "region": "frankfurt", "startTime": start, "endTime": end}); res.IsError || strings.Contains(mcpText(res), "hello from") {
		t.Errorf("MCP list_logs of an oregon resource with region=frankfurt = %s, want an empty page", mcpText(res))
	}
}
