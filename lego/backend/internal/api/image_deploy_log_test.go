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
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/504: Render's log of a prebuilt image's deploy, read live on 2026-12-28
// (w32/085), opens with `==> Starting service...` and the WEB_CONCURRENCY
// line, on the first deploy and on the redeploy. Every line is an app line,
// and type=build answers none. A rollback's log is unread, so it keeps naming
// its image. This drives the rows through NewServer, Render's OpenAPI
// validator, GraphQL and MCP.
func TestAnImageServicesDeployLogReadsAsRendersDoes(t *testing.T) {
	const (
		image    = "docker.io/library/alpine:3.20"
		starting = "\x1b[0;34m\x1b[1m==> \x1b[0m\x1b[1mStarting service...\x1b[0m"
		webConc  = "\x1b[0;34m\x1b[1m==> \x1b[0m\x1b[1mSetting WEB_CONCURRENCY=1 by default, based on available CPUs in the instance\x1b[0m"
		live     = "\x1b[0;32m\x1b[1m==> \x1b[0m\x1b[1mYour service is live 🎉\x1b[0m"
	)
	ws, srvID, at := "tea-a", ids.New(ids.Service), settledHour()
	app := sampleApp("img")
	app.Labels = map[string]string{core.LabelTenant: ws, store.LabelAppID: srvID}
	app.Spec.Type, app.Spec.Repo, app.Spec.Image = appv1alpha1.TypeWebService, "", image
	deploy := func(trigger string, from time.Duration) store.Deploy {
		created := at.Add(from)
		started, rollout, finished := created.Add(time.Second), created.Add(1500*time.Millisecond), created.Add(20*time.Second)
		return store.Deploy{
			ID: ids.New(ids.Deploy), AppID: srvID, Trigger: trigger, Status: store.DeployLive, Image: image,
			CreatedAt: created, StartedAt: &started, FinishedAt: &finished,
			Rollout: store.DeployRollout{StartedAt: &rollout, WebConcurrency: 1},
		}
	}
	first, redeploy, rollback := deploy(store.TriggerCreate, 0), deploy(store.TriggerAPI, time.Minute), deploy(store.TriggerRollback, 2*time.Minute)
	h, srv := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{srvID: {rollback, redeploy, first}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	want := []string{
		starting, webConc, live,
		starting, webConc, live,
		"==> Deploy queued", "==> Deploying image " + image, webConc, live,
	}

	type line struct {
		Message string
		Labels  []struct{ Name, Value string }
	}
	start, end := at.Format(time.RFC3339), at.Add(10*time.Minute).Format(time.RFC3339)
	check := func(surface string, got []line, want []string) {
		t.Helper()
		var messages []string
		for _, l := range got {
			messages = append(messages, l.Message)
			if len(l.Labels) != 2 || l.Labels[0].Name != "resource" || l.Labels[1].Name != logs.LabelType || l.Labels[1].Value != logs.LogTypeApp {
				t.Errorf("%s: %q labels = %+v, want resource and type app alone", surface, l.Message, l.Labels)
			}
		}
		if !slices.Equal(messages, want) {
			t.Errorf("%s = %q\nwant %q", surface, messages, want)
		}
	}
	for _, c := range []struct {
		types []string
		want  []string
	}{{nil, want}, {[]string{"app"}, want}, {[]string{"build"}, nil}} {
		q := url.Values{"ownerId": {ws}, "resource": {srvID}, "direction": {"forward"}, "limit": {"100"}, "startTime": {start}, "endTime": {end}}
		if c.types != nil {
			q["type"] = c.types
		}
		res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		var body struct{ Logs []line }
		if err := json.Unmarshal(res.Body.Bytes(), &body); res.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/logs type=%v: %d %s", c.types, res.Code, res.Body)
		}
		check(fmt.Sprintf("REST type=%v", c.types), body.Logs, c.want)
	}

	body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(
		`{ logs(resource: %q, type: "app", startTime: %q, endTime: %q, direction: "forward", limit: 100) { logs { message type build } } }`, srvID, start, end)})
	res := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	var gql struct {
		Data struct {
			Logs struct {
				Logs []struct{ Message, Type, Build string }
			}
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &gql); err != nil {
		t.Fatalf("GraphQL = %s (%v)", res.Body, err)
	}
	var messages []string
	for _, row := range gql.Data.Logs.Logs {
		messages = append(messages, row.Message)
		if row.Type != logs.LogTypeApp || row.Build != "" {
			t.Errorf("GraphQL row = %+v, want type app and no build", row)
		}
	}
	if !slices.Equal(messages, want) {
		t.Errorf("GraphQL = %q\nwant %q", messages, want)
	}

	called, err := mcpSessionAs(t, srv, "alice").CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{srvID}, "direction": "forward", "limit": 100, "startTime": start, "endTime": end,
	}})
	if err != nil || called.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, called)
	}
	var list struct{ Logs []line }
	if err := json.Unmarshal([]byte(called.Content[0].(*mcp.TextContent).Text), &list); err != nil {
		t.Fatal(err)
	}
	check("MCP", list.Logs, want)
}
