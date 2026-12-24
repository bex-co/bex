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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// namedServiceFixture is one service, "web", whose srv- id is id, with three
// lines on its one instance.
func namedServiceFixture() (svc *Service, id string) {
	id = ids.New(ids.Service)
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: id}
	svc = newService(map[string][]string{"web-1": {
		"2026-07-05T00:00:01Z one",
		"2026-07-05T00:00:02Z two",
		"2026-07-05T00:00:03Z three",
	}}, app, podFor("web", "web-1"))
	svc.LabelValues = func(_ context.Context, _, label string, q LogQuery) ([]string, error) {
		if label == LabelInstance && q.App == "web" {
			return []string{"web-1"}, nil
		}
		return nil, nil
	}
	return svc, id
}

func logResources(list renderLogList) []string {
	out := make([]string, 0, len(list.Logs))
	for _, l := range list.Logs {
		for _, label := range l.Labels {
			if label.Name == "resource" {
				out = append(out, label.Value)
			}
		}
	}
	return out
}

// w37/m923 (w34-routine/414): bex reads a service by its name as well as by
// its srv- id, and a service named both ways is one resource. REST /v1/logs
// and MCP list_logs read it once, so `limit` holds and no line comes back
// twice; before, each form was read on its own and `limit: 1` answered two
// copies of one line.
func TestServiceNamedByIDAndNameIsReadOnce(t *testing.T) {
	svc, id := namedServiceFixture()
	cs := connectTestMCP(t, svc)
	for _, pair := range [][]string{{id, "web"}, {"web", id}} {
		for limit, want := range map[int][]string{1: {"three"}, 3: {"three", "two", "one"}} {
			path := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&limit=%d&startTime=%s", pair[0], pair[1], limit, fixtureDay)
			rec := serveREST(svc, http.MethodGet, path)
			var rest renderLogList
			if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("GET %s => %d %s", path, rec.Code, rec.Body)
			}
			if got := renderLogMessages(rest); !slices.Equal(got, want) {
				t.Errorf("GET %s = %v, want %v", path, got, want)
			}
			if got := logResources(rest); slices.ContainsFunc(got, func(r string) bool { return r != id }) {
				t.Errorf("GET %s resources = %v, want each %s", path, got, id)
			}

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": pair, "limit": limit, "startTime": fixtureDay,
			}})
			if err != nil || res.IsError {
				t.Fatalf("list_logs %v limit %d: err=%v res=%+v", pair, limit, err, res)
			}
			var mcpGot renderLogList
			rendertest.DecodeMCPText(t, res, &mcpGot)
			if got := renderLogMessages(mcpGot); !slices.Equal(got, want) {
				t.Errorf("list_logs %v limit %d = %v, want %v", pair, limit, got, want)
			}
		}
	}
}

// w37/m923 (w34-routine/414): a live tail of a service named by its id and
// its name follows it once: it takes one subscription slot, so it opens
// where one slot is all there is, and delivers each line once.
func TestSubscribeServiceNamedByIDAndNameTakesOneSlot(t *testing.T) {
	svc, id := namedServiceFixture()
	svc.MaxSSEConns = 1
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, pair := range [][]string{{id, "web"}, {"web", id}} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource="+pair[0]+"&resource="+pair[1]+"&startTime="+fixtureDay, nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("subscribe %v => %d %s", pair, rec.Code, rec.Body)
		}
		for _, line := range []string{`"one"`, `"two"`, `"three"`} {
			if n := strings.Count(rec.Body.String(), line); n != 1 {
				t.Errorf("subscribe %v delivered %s %d times, want once:\n%s", pair, line, n, rec.Body)
			}
		}
	}
}

// w37/m923 (w34-routine/541): list_logs and list_log_label_values read a
// scope value trimmed, as their own check for a call that names nothing reads
// it (w9/m801): a padded id reads its service, a blank entry beside one is
// absent, and a blank project, environment or region beside a resource is no
// scope. REST /v1/logs and GraphQL logs read the same ids the same way, and
// REST its region as Render's log reads do (w6/384).
func TestLogsTrimScopeValues(t *testing.T) {
	svc, id := namedServiceFixture()
	cs := connectTestMCP(t, svc)
	for _, args := range []map[string]any{
		{"resource": []string{" " + id + " "}},
		{"resource": []string{"   ", id}},
		{"resource": []string{id, ""}},
		{"resource": []string{id}, "project": "   "},
		{"resource": []string{id}, "region": " \t "},
		{"resource": []string{id}, "project": " ", "environment": " "},
	} {
		args["startTime"] = fixtureDay
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil || res.IsError {
			t.Errorf("list_logs %v: err=%v res=%+v", args, err, res)
		} else {
			var got renderLogList
			rendertest.DecodeMCPText(t, res, &got)
			if msgs := renderLogMessages(got); len(msgs) != 3 {
				t.Errorf("list_logs %v = %v, want the service's three lines", args, msgs)
			}
		}

		args["label"] = LabelInstance
		res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
		if err != nil || res.IsError {
			t.Errorf("list_log_label_values %v: err=%v res=%+v", args, err, res)
		} else {
			var values []string
			rendertest.DecodeMCPText(t, res, &values)
			if len(values) != 1 {
				t.Errorf("list_log_label_values %v = %v, want the service's one instance", args, values)
			}
		}
	}

	// Nothing but blanks still names nothing: the read's refusal, relayed
	// as Render's handler relays it (w6/381).
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"  "}, "project": " ",
	}})
	if err != nil || !res.IsError || rendertest.MCPText(t, res) != relayLead+"must specify at least one resource in filters" {
		t.Errorf("list_logs of blanks = %v, %+v; want the relayed missing-resource refusal", err, res)
	}

	// So does GraphQL, which names one resource.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	data := runQuery(t, schema, `{ logs(resource:" `+id+` ", project:" ", region:" ", startTime:"`+fixtureDay+`") { logs { message } } }`)
	if got := data["logs"].(map[string]any)["logs"].([]any); len(got) != 3 {
		t.Errorf("GraphQL logs of a padded id = %v, want the service's three lines", got)
	}

	// REST reads a blank region as none, and a padded one as sent, as
	// Render's log reads do (w6/384).
	for _, query := range []string{
		"resource=" + url.QueryEscape(" "+id+" "),
		"resource=%20&resource=" + id,
		"resource=" + id + "&project=%20&region=",
	} {
		rec := serveREST(svc, http.MethodGet, "/v1/logs?"+query+"&startTime="+fixtureDay)
		var got renderLogList
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || len(got.Logs) != 3 {
			t.Errorf("GET /v1/logs?%s => %d %s, want the service's three lines", query, rec.Code, rec.Body)
		}
	}
}

// w36/m1047: repeated sandbox group IDs and repeated sandbox IDs contribute
// once across REST history, label values, live subscriptions (holding one slot
// per active distinct group), and MCP, while resource limits apply to distinct
// groups.
func TestMultiGroupSandboxRepeatedSelectorsAndLimits(t *testing.T) {
	ws := "tea-m1047-dup"
	ns := ws + sbxSandboxs
	baseTime := time.Now().UTC().Add(-20 * time.Second).Truncate(time.Second)
	store := &sandboxMemoryStore{}
	store.add(ns, sbxOneSel, "info", baseTime.Add(time.Second), "dup-g1")
	store.add(ns, sbxTwoSel, "error", baseTime.Add(2*time.Second), "dup-g2")
	store.add(ns, sbxOneUnsel, "warning", baseTime.Add(3*time.Second), "dup-unsel")

	sandboxes := &scriptedSandboxes{
		workspace: ws,
		groups: map[string][]string{
			sbxGroup:  {sbxOneSel, sbxOneUnsel},
			sbxGroup2: {sbxTwoSel},
		},
	}
	slots := &recordingSlotStore{}
	svc := &Service{
		Base:                    &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History:                 store.history,
		LabelValues:             store.labelValues,
		Sandboxes:               sandboxes,
		MaxSSEConns:             2,
		MaxSSEConnsPerSubject:   2,
		MaxSSEConnsPerWorkspace: 2,
		SubscriptionStore:       slots,
		RequestPollInterval:     20 * time.Millisecond,
		RevalidateInterval:      time.Hour,
		TailHeartbeatInterval:   time.Hour,
	}
	win := "startTime=" + url.QueryEscape(baseTime.Format(time.RFC3339)) + "&endTime=" + url.QueryEscape(baseTime.Add(time.Minute).Format(time.RFC3339))

	// Repeated group IDs and repeated sandbox IDs contribute once under limit=1 and full reads.
	for limit, want := range map[int][]string{1: {"dup-g2"}, 10: {"dup-g2", "dup-g1"}} {
		path := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&sandbox=%s&limit=%d&%s",
			sbxGroup, sbxGroup2, sbxGroup, sbxOneSel, sbxTwoSel, sbxOneSel, limit, win)
		rec := serveREST(svc, http.MethodGet, path)
		var got renderLogList
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("GET %s => %d %s", path, rec.Code, rec.Body)
		}
		if msgs := renderLogMessages(got); !slices.Equal(msgs, want) {
			t.Errorf("GET %s = %v, want %v", path, msgs, want)
		}
	}

	// Label discovery and MCP list_logs / list_log_label_values also
	// deduplicate cleanly: each distinct group's store read names its selected
	// sandboxes once. level answers Render's fixed list (w6/344).
	store.resetCounts()
	valRec := serveREST(svc, http.MethodGet, fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&sandbox=%s&label=type&%s",
		sbxGroup, sbxGroup, sbxGroup2, sbxOneSel, sbxOneSel, sbxTwoSel, win))
	if valRec.Code != http.StatusOK || strings.TrimSpace(valRec.Body.String()) != `["sandbox"]` {
		t.Errorf("repeated values = %d %s, want [\"sandbox\"]", valRec.Code, valRec.Body)
	}
	if _, valReqs := store.recordedReads(); len(valReqs) != 2 ||
		!slices.ContainsFunc(valReqs, func(r []string) bool { return slices.Equal(r, []string{sbxOneSel}) }) ||
		!slices.ContainsFunc(valReqs, func(r []string) bool { return slices.Equal(r, []string{sbxTwoSel}) }) {
		t.Errorf("repeated values read the store with sandboxes %v, want [%s] and [%s] once each", valReqs, sbxOneSel, sbxTwoSel)
	}
	levelRec := serveREST(svc, http.MethodGet, fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&sandbox=%s&label=level&%s",
		sbxGroup, sbxGroup, sbxGroup2, sbxOneSel, sbxOneSel, sbxTwoSel, win))
	var levels []string
	if levelRec.Code != http.StatusOK || json.Unmarshal(levelRec.Body.Bytes(), &levels) != nil || !slices.Equal(levels, renderLevels) {
		t.Errorf("repeated level values = %d %s, want Render's %v", levelRec.Code, levelRec.Body, renderLevels)
	}
	cs := connectTestMCP(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_logs",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup, sbxGroup2, sbxGroup},
			"sandbox":   []string{sbxOneSel, sbxTwoSel, sbxOneSel},
			"startTime": baseTime.Format(time.RFC3339),
			"endTime":   baseTime.Add(time.Minute).Format(time.RFC3339),
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("MCP repeated list_logs = %v %+v", err, res)
	}
	var mcpGot renderLogList
	rendertest.DecodeMCPText(t, res, &mcpGot)
	if msgs := renderLogMessages(mcpGot); !slices.Equal(msgs, []string{"dup-g2", "dup-g1"}) {
		t.Errorf("MCP repeated list_logs = %v, want [dup-g2 dup-g1]", msgs)
	}

	// Live subscription with repeated groups (g1, g1, g2) and repeated sandboxes
	// takes 2 slots (not 3), fits inside MaxSSEConns=2, and emits each line once.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	frames := subscribeLines(t, srv.URL, "sse", fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&sandbox=%s&startTime=%s",
		sbxGroup, sbxGroup, sbxGroup2, sbxOneSel, sbxOneSel, sbxTwoSel, url.QueryEscape(baseTime.Format(time.RFC3339))), 2)
	waitFor(t, func() bool { return svc.sseConns.Load() == 0 })
	seenMsgs := map[string]int{}
	for _, f := range frames {
		seenMsgs[f.Message]++
	}
	if seenMsgs["dup-g1"] != 1 || seenMsgs["dup-g2"] != 1 {
		t.Errorf("repeated subscribe emitted %v, want each line once", seenMsgs)
	}
	if acq, rel := slots.counts(); acq != 2 || rel != 2 {
		t.Errorf("repeated subscribe slots = %d/%d, want 2/2", acq, rel)
	}

	// Distinct resource cap: 100 repeats of g1 + 1 g2 = 2 distinct groups -> 200 OK;
	// 101 distinct sandbox groups -> 400 too_many_resources before calling Sandboxes.
	var repeatParams strings.Builder
	for range maxLogResources {
		repeatParams.WriteString("resource=" + sbxGroup + "&")
	}
	repeatParams.WriteString("resource=" + sbxGroup2 + "&sandbox=" + sbxOneSel + "&sandbox=" + sbxTwoSel + "&" + win)
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?"+repeatParams.String()); rec.Code != http.StatusOK {
		t.Errorf("101 repeated group params (2 distinct) = %d %s, want 200", rec.Code, rec.Body)
	}
	sandboxes.resetCounts()
	var distinctParams strings.Builder
	for i := range maxLogResources + 1 {
		fmt.Fprintf(&distinctParams, "resource=sbg-d4b2c0j5lhkc73f1%04d&", i)
	}
	distinctParams.WriteString("sandbox=" + sbxOneSel + "&" + win)
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?"+distinctParams.String()); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too_many_resources") {
		t.Errorf("101 distinct sandbox groups = %d %s, want 400 too_many_resources", rec.Code, rec.Body)
	}
	if calls, _ := sandboxes.callCount(); calls != 0 {
		t.Errorf("101 distinct sandbox groups called Sandboxes %d times, want 0", calls)
	}
}
