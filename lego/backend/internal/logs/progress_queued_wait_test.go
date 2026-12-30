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
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/073: on production pin 6cd8f5d7e37c, otari-render-template's deploy log
// read "==> Waiting for linked database dpg-… to become available" while its
// release waited for the Postgres its Blueprint created, then lost the line
// once the deploy started, and dated the deploy's opening line to when the wait
// began. The control plane now keeps each wait on the deploy's row, and the
// operator starts a held release when it leaves the wait.

const (
	heldImage  = "docker.io/mzdotai/otari:0.2.0"
	heldDBLine = "==> Waiting for linked database dpg-otari to become available"
	heldKVLine = "==> Waiting for linked Key Value red-otari to become available"
)

var (
	heldCreated = time.Date(2026, 12, 11, 4, 44, 16, 0, time.UTC)
	// heldLeft is when the release left its wait: the database was Ready at
	// 04:46:01 and the Deployment was created at 04:46:05.
	heldLeft    = time.Date(2026, 12, 11, 4, 46, 5, 0, time.UTC)
	heldRollout = heldLeft.Add(200 * time.Millisecond)
)

func heldWait(code string, param, value string) QueuedWait {
	return QueuedWait{
		Reason:  appv1alpha1.ReasonDatastorePending,
		Message: appv1alpha1.FormatDeployReason(code, appv1alpha1.DeployReasonParam{Name: param, Value: value}),
	}
}

// heldRow is the otari deploy after it went live: its row recorded the two
// datastore waits its release was held in while it was queued.
func heldRow() DeployProgress {
	return DeployProgress{
		ID: "dep-otari-1", Generation: 1, Status: "live", Image: heldImage,
		CreatedAt: heldCreated, StartedAt: heldLeft, RolloutStartedAt: heldRollout, FinishedAt: heldLeft.Add(42 * time.Second),
		QueuedWaits: []QueuedWait{
			heldWait(appv1alpha1.DeployReasonWaitingDatabase, "database", "dpg-otari"),
			heldWait(appv1alpha1.DeployReasonWaitingKeyValue, "keyvalue", "red-otari"),
		},
	}
}

func otariApp() *appv1alpha1.App {
	app := sampleApp("otari")
	app.Spec.Image = heldImage
	return app
}

type stampedLine struct{ at, message string }

// TestHeldDeployKeepsItsWaitLinesOnEveryLogSurface reads the otari deploy after
// it went live, over REST, GraphQL and MCP: the wait lines stay at the
// deploy's creation, where a tail read them, and Render's `==> Starting
// service...` is dated to the rollout, after the release left the wait. An image deploy builds nothing, so
// they are app lines (w6/m1166). An older deploy keeps its waits
// too: the App's current Ready condition describes only the newest.
func TestHeldDeployKeepsItsWaitLinesOnEveryLogSurface(t *testing.T) {
	const since = "2026-12-11T04:00:00Z"
	for _, tc := range []struct {
		name string
		rows []DeployProgress
	}{
		{name: "newest deploy", rows: []DeployProgress{heldRow()}},
		{name: "older deploy", rows: []DeployProgress{{
			ID: "dep-otari-2", Generation: 2, Status: "live", Image: heldImage,
			CreatedAt: heldLeft.Add(time.Hour), StartedAt: heldLeft.Add(time.Hour + time.Second), FinishedAt: heldLeft.Add(time.Hour + 30*time.Second),
		}, heldRow()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newService(nil, otariApp())
			svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return tc.rows, nil }

			created := heldCreated.Format(time.RFC3339Nano)
			want := []stampedLine{
				{created, heldDBLine},
				{created, heldKVLine},
				{heldRollout.Format(time.RFC3339Nano), rendersStarting},
				{heldLeft.Add(42 * time.Second).Format(time.RFC3339Nano), rendersLive},
			}
			rest := restAppLines(t, svc, since)
			if got := rest[:min(len(rest), len(want))]; !slices.Equal(got, want) {
				t.Fatalf("REST app log = %q,\nwant it to open %q", rest, want)
			}
			var restMessages []string
			for _, l := range rest {
				restMessages = append(restMessages, l.message)
			}
			if got := gqlAppMessages(t, svc, since); !slices.Equal(got, restMessages) {
				t.Errorf("GraphQL app log = %q, REST = %q", got, restMessages)
			}
			if got := mcpAppMessages(t, svc, since); !slices.Equal(got, restMessages) {
				t.Errorf("MCP app log = %q, REST = %q", got, restMessages)
			}
		})
	}
}

// TestQueuedWaitLinesAreWrittenOnce: a wait the row recorded and the App's
// current Ready condition still holds is one line, and a recorded wait the
// allow-list cannot place keeps the neutral line, never the operator's text.
func TestQueuedWaitLinesAreWrittenOnce(t *testing.T) {
	db := heldWait(appv1alpha1.DeployReasonWaitingDatabase, "database", "dpg-otari")
	row := DeployProgress{ID: "dep-otari-1", Status: "queued", Image: heldImage, CreatedAt: heldCreated,
		QueuedWaits: []QueuedWait{db, {Reason: appv1alpha1.ReasonServicePending, Message: "node-3 is busy"}}}
	current := buildWait{Reason: db.Reason, Message: db.Message}
	got := queuedWaitLines(row, current)
	if want := []string{heldDBLine, waitLineService}; !slices.Equal(got, want) {
		t.Fatalf("queuedWaitLines = %q, want %q", got, want)
	}
	row.Status, row.StartedAt = "update_in_progress", heldLeft
	kv := heldWait(appv1alpha1.DeployReasonWaitingKeyValue, "keyvalue", "red-otari")
	if got := queuedWaitLines(row, buildWait{Reason: kv.Reason, Message: kv.Message}); !slices.Equal(got, []string{heldDBLine, waitLineService}) {
		t.Fatalf("a started row narrated the App's current wait: %q", got)
	}
}

// TestTailSendsAHeldDeploysWaitLineOnce follows the otari deploy from its
// queue to live: the wait line goes out once while it waits and never again,
// and a tail that attaches after the deploy started still sends it, before
// `==> Starting service...`.
func TestTailSendsAHeldDeploysWaitLineOnce(t *testing.T) {
	ctx := context.Background()
	app := otariApp()
	app.Status.Phase = appv1alpha1.PhaseDeploying
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.ReasonDatastorePending,
		Message:            heldWait(appv1alpha1.DeployReasonWaitingDatabase, "database", "dpg-otari").Message,
		ObservedGeneration: app.Generation, LastTransitionTime: metav1.NewTime(heldCreated),
	}}
	svc := newService(nil, app)
	row := heldRow()
	row.Status, row.StartedAt, row.RolloutStartedAt, row.FinishedAt, row.QueuedWaits = "queued", time.Time{}, time.Time{}, time.Time{}, nil
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}
	q := LogQuery{App: "otari", Types: []string{LogTypeApp}}
	follow := func() *rolloutFollower {
		var cur appv1alpha1.App
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "otari"}, &cur); err != nil {
			t.Fatal(err)
		}
		return svc.newRolloutFollower(q, "otari", newProgressContext(&cur))
	}
	var sent []string
	emit := func(e LogEntry) error { sent = append(sent, e.Message); return nil }
	tail := follow()
	if err := tail.emitReached(ctx, emit); err != nil {
		t.Fatal(err)
	}

	// The control plane records the wait; the database becomes Ready and the
	// release leaves the wait.
	row.QueuedWaits = heldRow().QueuedWaits[:1]
	var cur appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "otari"}, &cur); err != nil {
		t.Fatal(err)
	}
	cur.Status.Conditions[0].Reason, cur.Status.Conditions[0].Message = "RolloutProgressing", "rolling out"
	if err := svc.Client.Update(ctx, &cur); err != nil {
		t.Fatal(err)
	}
	row.Status, row.StartedAt, row.RolloutStartedAt = "update_in_progress", heldLeft, heldRollout
	if err := tail.emitReached(ctx, emit); err != nil {
		t.Fatal(err)
	}
	var late []string
	if err := follow().emitReached(ctx, func(e LogEntry) error { late = append(late, e.Message); return nil }); err != nil {
		t.Fatal(err)
	}
	row.Status, row.FinishedAt = "live", heldLeft.Add(42*time.Second)
	if err := tail.emitReached(ctx, emit); err != nil {
		t.Fatal(err)
	}

	if want := []string{heldDBLine, rendersStarting, rendersLive}; !slices.Equal(sent, want) {
		t.Fatalf("tail sent %q, want %q, each once", sent, want)
	}
	if want := []string{heldDBLine, rendersStarting}; !slices.Equal(late, want) {
		t.Fatalf("a tail attached after the start sent %q, want %q", late, want)
	}
}

func restAppLines(t *testing.T, svc *Service, since string) []stampedLine {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/logs?resource=otari&type=app&direction=forward&startTime="+since, nil))
	var env renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode REST logs: %v (body %s)", err, rec.Body.String())
	}
	var out []stampedLine
	for _, l := range env.Logs {
		out = append(out, stampedLine{l.Timestamp, l.Message})
	}
	return out
}

func gqlAppMessages(t *testing.T, svc *Service, since string) []string {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"otari", type:"app", direction:"forward", startTime:"`+since+`") { logs { message } } }`)
	var out []string
	for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
		msg, _ := row.(map[string]any)["message"].(string)
		out = append(out, msg)
	}
	return out
}

func mcpAppMessages(t *testing.T, svc *Service, since string) []string {
	t.Helper()
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"otari"}, "type": []string{LogTypeApp}, "direction": "forward", "startTime": since,
	}})
	if err != nil || out.IsError {
		t.Fatalf("list_logs = %+v, err %v", out, err)
	}
	var env struct {
		Logs []struct {
			Message string `json:"message"`
		} `json:"logs"`
	}
	text := out.Content[0].(*mcp.TextContent).Text
	if err := json.Unmarshal([]byte(text), &env); err != nil {
		t.Fatalf("decode MCP list_logs payload: %v (%s)", err, text)
	}
	var msgs []string
	for _, l := range env.Logs {
		msgs = append(msgs, l.Message)
	}
	return msgs
}
