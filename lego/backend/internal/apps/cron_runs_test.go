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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type cronBillingGate struct {
	calls []string
	err   error
}

func (g *cronBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	return g.err
}

type cronAuthzCounter struct{ calls int }

func (c *cronAuthzCounter) Check(_ context.Context, _, _, _ string) (bool, error) {
	c.calls++
	return true, nil
}

type cronPatchCountingClient struct {
	client.Client
	patches int
}

func (c *cronPatchCountingClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	c.patches++
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func cronWithRuns(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeCronJob, Image: "busybox", Schedule: "*/5 * * * *",
		},
		Status: appv1alpha1.AppStatus{
			ActiveRevision: "rev-1",
			Image:          "busybox",
			Runs: []appv1alpha1.CronRun{
				{Name: name + "-run-live", StartedAt: "2026-07-14T12:03:00Z", Status: appv1alpha1.CronRunRunning},
				{Name: name + "-run-ok", StartedAt: "2026-07-14T12:02:00Z", FinishedAt: "2026-07-14T12:02:10Z", Status: appv1alpha1.CronRunSucceeded},
				{Name: name + "-run-bad", StartedAt: "2026-07-14T12:01:00Z", FinishedAt: "2026-07-14T12:01:10Z", Status: appv1alpha1.CronRunFailed},
				{Name: name + "-run-canceled", StartedAt: "2026-07-14T12:00:00Z", FinishedAt: "2026-07-14T12:00:10Z", Status: appv1alpha1.CronRunCanceled},
			},
		},
	}
}

func TestCronRunListGetPaginationAndStableIDs(t *testing.T) {
	svc, _ := newService(nil, cronWithRuns("nightly"))
	first, err := svc.ListCronRuns(context.Background(), "nightly", "", 2)
	if err != nil || len(first) != 2 {
		t.Fatalf("first page: len=%d err=%v", len(first), err)
	}
	if first[0].Status != "pending" || first[1].Status != "successful" {
		t.Fatalf("Render statuses = %q/%q", first[0].Status, first[1].Status)
	}
	if kind, ok := ids.KindOf(first[0].ID); !ok || kind != ids.CronRun {
		t.Fatalf("run id %q is not a registered crr- id", first[0].ID)
	}
	second, err := svc.ListCronRuns(context.Background(), "nightly", first[1].ID, 2)
	if err != nil || len(second) != 2 || second[0].Status != "unsuccessful" || second[1].Status != "canceled" {
		t.Fatalf("second page = %+v err=%v", second, err)
	}
	got, err := svc.GetCronRun(context.Background(), "nightly", first[0].ID)
	if err != nil || got != first[0] {
		t.Fatalf("get = %+v err=%v, want %+v", got, err, first[0])
	}
	again, _ := svc.ListCronRuns(context.Background(), "nightly", "", 1)
	if again[0].ID != first[0].ID {
		t.Fatalf("derived id changed across reads: %q != %q", again[0].ID, first[0].ID)
	}
	unknown, err := svc.ListCronRuns(context.Background(), "nightly", "crr-00000000000000000000", 2)
	if err != nil || len(unknown) != 0 {
		t.Fatalf("unknown cursor = %+v err=%v, want empty page", unknown, err)
	}
}

func TestCronRunReadFailuresAndLastSuccessfulRun(t *testing.T) {
	svc, _ := newService(nil, cronWithRuns("nightly"), sampleApp("web"))
	if _, err := svc.ListCronRuns(context.Background(), "web", "", 20); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("non-cron list = %v, want not found", err)
	}
	if _, err := svc.GetCronRun(context.Background(), "nightly", "crr-00000000000000000000"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown run = %v, want not found", err)
	}
	view, err := svc.Get(context.Background(), "nightly")
	if err != nil || view.LastSuccessfulRunAt != "2026-07-14T12:02:10Z" {
		t.Fatalf("lastSuccessfulRunAt = %q err=%v", view.LastSuccessfulRunAt, err)
	}
	rendered := toRenderService(view)
	if got := rendered.ServiceDetails["lastSuccessfulRunAt"]; got != "2026-07-14T12:02:10Z" {
		t.Fatalf("cronJobDetails.lastSuccessfulRunAt = %v", got)
	}
}

// TestCronNextRunAt covers w9/056: the computed next scheduled fire time (a bex
// extension), consistent across the view, REST cronJobDetails, and GraphQL, and
// omitted for a suspended cron, a non-cron service, and an invalid schedule.
func TestCronNextRunAt(t *testing.T) {
	// A cron on */5 * * * * at 12:02:10 next fires at 12:05:00 (UTC).
	svc, _ := newService(nil, cronWithRuns("nightly"), sampleApp("web"))
	svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 2, 10, 0, time.UTC) }

	view, err := svc.Get(context.Background(), "nightly")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	const wantNext = "2026-07-14T12:05:00Z"
	if view.NextRunAt != wantNext {
		t.Fatalf("view.NextRunAt = %q, want %q", view.NextRunAt, wantNext)
	}
	if got := toRenderService(view).ServiceDetails["nextRunAt"]; got != wantNext {
		t.Errorf("cronJobDetails.nextRunAt = %v, want %q", got, wantNext)
	}

	// A non-cron service carries no next-run.
	web, err := svc.Get(context.Background(), "web")
	if err != nil {
		t.Fatalf("Get web: %v", err)
	}
	if web.NextRunAt != "" {
		t.Errorf("non-cron NextRunAt = %q, want empty", web.NextRunAt)
	}
}

// TestCronNextRunAtSuspendedAndInvalid confirms the two omission paths: a
// suspended cron (its CronJob is paused, so there is no next run) and a cron
// whose stored schedule does not parse.
func TestCronNextRunAtSuspendedAndInvalid(t *testing.T) {
	suspended := cronApp("paused")
	suspended.Spec.Suspended = true
	invalid := cronApp("broken")
	invalid.Spec.Schedule = "99 99 * * *" // a legacy/hand-edited unparseable schedule
	svc, _ := newService(nil, suspended, invalid)
	svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 2, 10, 0, time.UTC) }

	for _, name := range []string{"paused", "broken"} {
		view, err := svc.Get(context.Background(), name)
		if err != nil {
			t.Fatalf("Get %s: %v", name, err)
		}
		if view.NextRunAt != "" {
			t.Errorf("%s NextRunAt = %q, want empty", name, view.NextRunAt)
		}
	}
}

func TestCancelCronRunRecordsIntentAndRejectsTerminal(t *testing.T) {
	fixed := time.Date(2026, 7, 14, 12, 4, 5, 123, time.UTC)
	svc, cl := newService(nil, cronWithRuns("nightly"))
	svc.Clock = func() time.Time { return fixed }
	runs, _ := svc.ListCronRuns(context.Background(), "nightly", "", 20)
	canceled, err := svc.CancelCronRun(context.Background(), "nightly", runs[0].ID)
	if err != nil {
		t.Fatalf("cancel pending: %v", err)
	}
	if canceled.Status != "canceled" || canceled.FinishedAt != fixed.Format(time.RFC3339Nano) {
		t.Fatalf("cancel response = %+v", canceled)
	}
	intent := getApp(t, cl, "nightly").Spec.CancelRun
	if intent == nil || intent.Name != "nightly-run-live" || intent.RequestedAt != fixed.Format(time.RFC3339Nano) {
		t.Fatalf("cancel intent = %+v", intent)
	}
	if _, err := svc.CancelCronRun(context.Background(), "nightly", runs[1].ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cancel successful run = %v, want conflict", err)
	}
}

func TestTriggerCronRunReturnsPendingRunAndCancelsActive(t *testing.T) {
	fixed := time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC)
	svc, _ := newService(nil, cronWithRuns("nightly"))
	cl := &cronPatchCountingClient{Client: svc.Client}
	svc.Client = cl
	svc.Clock = func() time.Time { return fixed }
	run, _, err := svc.TriggerCronRun(context.Background(), "nightly", true)
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}
	wantName := appv1alpha1.ManualCronRunJobName("nightly", fixed.Format(time.RFC3339Nano))
	if run.Name != wantName || run.ID != ids.Derive(ids.CronRun, wantName) || run.Status != "pending" {
		t.Fatalf("trigger run = %+v", run)
	}
	app := getApp(t, cl, "nightly")
	wantRequestedAt := fixed.Format(time.RFC3339Nano)
	if app.Spec.RunAt != wantRequestedAt || app.Spec.CancelRun == nil || app.Spec.CancelRun.Name != "nightly-run-live" || app.Spec.CancelRun.RequestedAt != wantRequestedAt {
		t.Fatalf("trigger intent = runAt %q cancel %+v", app.Spec.RunAt, app.Spec.CancelRun)
	}
	if cl.patches != 1 {
		t.Fatalf("active cancel-and-replace used %d Kubernetes patches, want 1", cl.patches)
	}
}

func TestTriggerCronRunRejectsSuspendedWithoutWritingIntent(t *testing.T) {
	app := cronWithRuns("nightly")
	app.Spec.Suspended = true
	app.Spec.RunAt = "2026-07-14T11:59:00Z"
	app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{
		Name:        "nightly-prior-run",
		RequestedAt: "2026-07-14T11:59:01Z",
	}

	svc, _ := newService(nil, app)
	cl := &cronPatchCountingClient{Client: svc.Client}
	svc.Client = cl
	authz := &cronAuthzCounter{}
	billing := &cronBillingGate{err: core.ErrBillingEnforced}
	svc.Authz = authz
	svc.Billing = billing
	svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC) }
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "cron-operator", Method: "session"})
	if _, _, err := svc.TriggerCronRun(ctx, "nightly", true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("trigger suspended cron = %v, want conflict", err)
	}
	if authz.calls != 1 {
		t.Fatalf("suspended trigger authorization calls = %d, want 1", authz.calls)
	}
	if len(billing.calls) != 0 {
		t.Fatalf("suspended trigger consulted billing gate: %v", billing.calls)
	}
	if cl.patches != 0 {
		t.Fatalf("suspended trigger used %d Kubernetes patches, want 0", cl.patches)
	}

	got := getApp(t, cl, "nightly")
	if got.Spec.RunAt != "2026-07-14T11:59:00Z" {
		t.Fatalf("suspended trigger changed runAt to %q", got.Spec.RunAt)
	}
	if got.Spec.CancelRun == nil || got.Spec.CancelRun.Name != "nightly-prior-run" || got.Spec.CancelRun.RequestedAt != "2026-07-14T11:59:01Z" {
		t.Fatalf("suspended trigger changed cancel intent to %+v", got.Spec.CancelRun)
	}
}

func TestCronRunBillingEnforcementRejectsGraphQLTriggerWithoutWriteButAllowsCancel(t *testing.T) {
	app := cronWithRuns("nightly")
	app.Labels = map[string]string{core.LabelTenant: "tea-billing"}
	svc, _ := newService(nil, app)
	cl := &cronPatchCountingClient{Client: svc.Client}
	svc.Client = cl
	billing := &cronBillingGate{err: core.ErrBillingEnforced}
	svc.Billing = billing

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `mutation { runCronJob(id:"nightly") { id status } }`,
	})
	if len(res.Errors) != 1 || res.Errors[0].Message != core.ErrBillingEnforced.Error() {
		t.Fatalf("billing-enforced run errors = %+v, want exact %q", res.Errors, core.ErrBillingEnforced.Error())
	}
	if len(billing.calls) != 1 || billing.calls[0] != "tea-billing" {
		t.Fatalf("run billing calls = %v, want [tea-billing]", billing.calls)
	}
	if cl.patches != 0 {
		t.Fatalf("billing-enforced run used %d Kubernetes patches, want 0", cl.patches)
	}
	got := getApp(t, cl, "nightly")
	if got.Spec.RunAt != "" || got.Spec.CancelRun != nil {
		t.Fatalf("billing-enforced run wrote intent: runAt=%q cancel=%+v", got.Spec.RunAt, got.Spec.CancelRun)
	}

	runs, err := svc.ListCronRuns(context.Background(), "nightly", "", 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("list active run: runs=%+v err=%v", runs, err)
	}
	if _, err := svc.CancelCronRun(context.Background(), "nightly", runs[0].ID); err != nil {
		t.Fatalf("cancel under billing enforcement: %v", err)
	}
	if len(billing.calls) != 1 {
		t.Fatalf("cancel consulted billing gate: %v", billing.calls)
	}
	if cl.patches != 1 {
		t.Fatalf("cancel under billing enforcement used %d patches, want 1", cl.patches)
	}
}

func TestCronRunRESTEnvelopeGetAndCancel(t *testing.T) {
	svc, _ := newService(nil, cronWithRuns("nightly"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	list := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs?limit=2", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	var page []cronJobRunWithCursor
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil || len(page) != 2 {
		t.Fatalf("list decode=%v page=%+v", err, page)
	}
	if page[0].Cursor != page[0].CronJobRun.ID || page[0].CronJobRun.Status != "pending" {
		t.Fatalf("list envelope = %+v", page[0])
	}

	get := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs/"+page[0].Cursor, nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", get.Code, get.Body.String())
	}
	var one renderCronJobRun
	_ = json.Unmarshal(get.Body.Bytes(), &one)
	if one != page[0].CronJobRun {
		t.Fatalf("get=%+v list=%+v", one, page[0].CronJobRun)
	}

	cancel := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(cancel, httptest.NewRequest(http.MethodPost, "/v1/cron-jobs/nightly/runs/"+page[0].Cursor+"/cancel", nil))
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel status=%d body=%s", cancel.Code, cancel.Body.String())
	}
	_ = json.Unmarshal(cancel.Body.Bytes(), &one)
	if one.Status != "canceled" {
		t.Fatalf("cancel run = %+v", one)
	}

	terminal := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(terminal, httptest.NewRequest(http.MethodPost, "/v1/cron-jobs/nightly/runs/"+page[1].Cursor+"/cancel", nil))
	if terminal.Code != http.StatusConflict {
		t.Fatalf("terminal cancel status=%d body=%s", terminal.Code, terminal.Body.String())
	}

	// Render's current route cancels the active run implicitly and returns no body.
	svc, _ = newService(nil, cronWithRuns("nightly"))
	mux = http.NewServeMux()
	svc.RegisterREST(mux)
	cancelCurrent := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(cancelCurrent, httptest.NewRequest(http.MethodDelete, "/v1/cron-jobs/nightly/runs", nil))
	if cancelCurrent.Code != http.StatusNoContent || cancelCurrent.Body.Len() != 0 {
		t.Fatalf("current cancel status=%d body=%q", cancelCurrent.Code, cancelCurrent.Body.String())
	}
}

func TestCronRunGraphQLAndMCPAdapters(t *testing.T) {
	// GraphQL list/get/cancel all return the same CronRun fields.
	svc, _ := newService(nil, cronWithRuns("nightly"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ cronJobRuns(serviceId:"nightly", limit:2) { id status startedAt finishedAt } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql list: %v", res.Errors)
	}
	gqlRuns := res.Data.(map[string]any)["cronJobRuns"].([]any)
	first := gqlRuns[0].(map[string]any)
	if first["status"] != "pending" {
		t.Fatalf("graphql run = %+v", first)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ cronJobRun(serviceId:"nightly", runId:"` + first["id"].(string) + `") { id status } }`})
	if len(res.Errors) > 0 || res.Data.(map[string]any)["cronJobRun"].(map[string]any)["id"] != first["id"] {
		t.Fatalf("graphql get: data=%v errors=%v", res.Data, res.Errors)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `mutation { cancelCronJobRun(serviceId:"nightly", runId:"` + first["id"].(string) + `") { id status } }`})
	if len(res.Errors) > 0 || res.Data.(map[string]any)["cancelCronJobRun"].(map[string]any)["status"] != "canceled" {
		t.Fatalf("graphql cancel: data=%v errors=%v", res.Data, res.Errors)
	}

	// MCP uses the same verbs and wire field names.
	svc, _ = newService(nil, cronWithRuns("nightly"))
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpList := call("list_cron_job_runs", map[string]any{"serviceId": "nightly", "limit": 2})
	mcpRuns := mcpList["cronJobRuns"].([]any)
	mcpFirst := mcpRuns[0].(map[string]any)
	if mcpFirst["id"] != first["id"] || mcpFirst["status"] != first["status"] {
		t.Fatalf("MCP run=%v GraphQL run=%v", mcpFirst, first)
	}
	mcpGet := call("get_cron_job_run", map[string]any{"serviceId": "nightly", "runId": mcpFirst["id"]})
	if mcpGet["id"] != mcpFirst["id"] || mcpGet["status"] != "pending" {
		t.Fatalf("MCP get = %v", mcpGet)
	}
	// runId is bex's optional extension of Render's cancel_cron_job_run.
	mcpCancel := call("cancel_cron_job_run", map[string]any{"serviceId": "nightly", "runId": mcpFirst["id"]})
	if run, _ := mcpCancel["run"].(map[string]any); mcpCancel["canceled"] != true || run["id"] != mcpFirst["id"] || run["status"] != "canceled" {
		t.Fatalf("MCP cancel = %v", mcpCancel)
	}
}

func callAppsMCPError(t *testing.T, svc *Service, name string, args map[string]any) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "cron-error-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "cron-error-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || !result.IsError || len(result.Content) != 1 {
		t.Fatalf("MCP %s result = %#v, want one error", name, result)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("MCP %s error content = %T, want text", name, result.Content[0])
	}
	return content.Text
}

func TestCronActionErrorCodesMatchRESTGraphQLAndMCP(t *testing.T) {
	unknownRunID := "crr-00000000000000000000"
	terminalRunID := ids.Derive(ids.CronRun, "nightly-run-ok")
	tests := []struct {
		name        string
		service     func() *Service
		restMethod  string
		restPath    string
		gql         string
		mcpTool     string
		mcpArgs     map[string]any
		wantStatus  int
		wantCode    string
		wantMCPText string
		// wantMCPCode overrides wantCode for the MCP cell only: MCP's
		// run_cron_job without cancelActiveRun refuses an active run where
		// REST/GraphQL (always replace) meet the billing gate instead.
		wantMCPCode string
	}{
		{
			name: "suspended",
			service: func() *Service {
				app := cronWithRuns("nightly")
				app.Spec.Suspended = true
				svc, _ := newService(nil, app)
				return svc
			},
			restMethod:  http.MethodPost,
			restPath:    "/v1/cron-jobs/nightly/runs",
			gql:         `mutation { runCronJob(id:"nightly") { id } }`,
			mcpTool:     "run_cron_job",
			mcpArgs:     map[string]any{"serviceId": "nightly"},
			wantStatus:  http.StatusConflict,
			wantCode:    CronErrorSuspended,
			wantMCPText: "cron job nightly is suspended and cannot run. Resume it first: with resume_service if this server offers that tool, otherwise in the bex Dashboard",
		},
		{
			name: "run not found",
			service: func() *Service {
				svc, _ := newService(nil, cronWithRuns("nightly"))
				return svc
			},
			restMethod: http.MethodGet,
			restPath:   "/v1/cron-jobs/nightly/runs/" + unknownRunID,
			gql:        `{ cronJobRun(serviceId:"nightly", runId:"` + unknownRunID + `") { id } }`,
			mcpTool:    "get_cron_job_run",
			mcpArgs:    map[string]any{"serviceId": "nightly", "runId": unknownRunID},
			wantStatus: http.StatusNotFound,
			wantCode:   CronErrorRunNotFound,
		},
		{
			name: "terminal run",
			service: func() *Service {
				svc, _ := newService(nil, cronWithRuns("nightly"))
				return svc
			},
			restMethod: http.MethodPost,
			restPath:   "/v1/cron-jobs/nightly/runs/" + terminalRunID + "/cancel",
			gql:        `mutation { cancelCronJobRun(serviceId:"nightly", runId:"` + terminalRunID + `") { id } }`,
			mcpTool:    "cancel_cron_job_run",
			mcpArgs:    map[string]any{"serviceId": "nightly", "runId": terminalRunID},
			wantStatus: http.StatusConflict,
			wantCode:   CronErrorRunTerminal,
		},
		{
			name: "billing enforcement",
			service: func() *Service {
				app := cronWithRuns("nightly")
				app.Labels = map[string]string{core.LabelTenant: "tea-billing"}
				svc, _ := newService(nil, app)
				svc.Billing = &cronBillingGate{err: core.ErrBillingEnforced}
				return svc
			},
			restMethod: http.MethodPost,
			restPath:   "/v1/cron-jobs/nightly/runs",
			gql:        `mutation { runCronJob(id:"nightly") { id } }`,
			mcpTool:    "run_cron_job",
			mcpArgs:    map[string]any{"serviceId": "nightly"},
			wantStatus: http.StatusConflict,
			wantCode:   core.BillingErrorEnforced,
			// The fixture carries a live run: REST/GraphQL replace it and
			// meet the billing gate, while MCP without cancelActiveRun
			// refuses the active run first (pure refusal, no gate).
			wantMCPCode: CronErrorRunActive,
		},
		{
			name: "no successful build yet",
			service: func() *Service {
				app := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: "default"},
					Spec: appv1alpha1.AppSpec{
						Type:     appv1alpha1.TypeCronJob,
						Repo:     "https://github.com/example/cron",
						Schedule: "*/5 * * * *",
					},
					Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding},
				}
				svc, _ := newService(nil, app)
				return svc
			},
			restMethod: http.MethodPost,
			restPath:   "/v1/cron-jobs/nightly/runs",
			gql:        `mutation { runCronJob(id:"nightly") { id } }`,
			mcpTool:    "run_cron_job",
			mcpArgs:    map[string]any{"serviceId": "nightly"},
			wantStatus: http.StatusConflict,
			wantCode:   CronErrorNoSuccessfulBuild,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" REST", func(t *testing.T) {
			svc := tt.service()
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(tt.restMethod, tt.restPath, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status=%d body=%s, want %d", rec.Code, rec.Body.String(), tt.wantStatus)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["code"] != tt.wantCode {
				t.Fatalf("body=%#v, want code %s", body, tt.wantCode)
			}
		})

		t.Run(tt.name+" GraphQL", func(t *testing.T) {
			svc := tt.service()
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: tt.gql})
			if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != tt.wantCode {
				t.Fatalf("errors=%#v, want code %s", res.Errors, tt.wantCode)
			}
		})

		t.Run(tt.name+" MCP", func(t *testing.T) {
			text := callAppsMCPError(t, tt.service(), tt.mcpTool, tt.mcpArgs)
			if tt.wantMCPText != "" {
				if text != tt.wantMCPText {
					t.Fatalf("MCP error=%q, want %q", text, tt.wantMCPText)
				}
				return
			}
			wantMCP := tt.wantCode
			if tt.wantMCPCode != "" {
				wantMCP = tt.wantMCPCode
			}
			if !strings.Contains(text, wantMCP) {
				t.Fatalf("MCP error=%q, want code %s", text, wantMCP)
			}
		})
	}
}

// TestCronScheduleThatNeverFires is w4/197: "0 0 31 2 *" parses but no date
// matches. A legacy App carrying it reports no next run (not Go's zero time,
// which the dashboard rendered as "Next run: now"), and create/update refuse
// it with a named code while a leap-day schedule stays accepted.
func TestCronScheduleThatNeverFires(t *testing.T) {
	legacy := cronApp("february")
	legacy.Spec.Schedule = "0 0 31 2 *"
	svc, _ := newService(nil, legacy)
	svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 2, 10, 0, time.UTC) }
	view, err := svc.Get(context.Background(), "february")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.NextRunAt != "" {
		t.Fatalf("NextRunAt = %q, want empty for a schedule that never fires", view.NextRunAt)
	}
	if _, present := toRenderService(view).ServiceDetails["nextRunAt"]; present {
		t.Errorf("REST cronJobDetails carries nextRunAt for a schedule that never fires")
	}

	for _, schedule := range []string{"0 0 31 2 *", "0 0 30 2 *", "0 0 31 4 *"} {
		var coded *core.CodedError
		if err := checkCronSchedule(schedule); !errors.As(err, &coded) || coded.Code != "SCHEDULE_NEVER_FIRES" || !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("checkCronSchedule(%q) = %v, want SCHEDULE_NEVER_FIRES", schedule, err)
		}
	}
	if err := checkCronSchedule("0 0 29 2 *"); err != nil {
		t.Errorf("leap-day schedule refused: %v", err)
	}
	if _, err := svc.Create(context.Background(), CreateRequest{Name: "feb31", Type: appv1alpha1.TypeCronJob,
		Image: "busybox:1.37", Schedule: "0 0 31 2 *", StartCommand: "echo hi"}); !strings.Contains(fmt.Sprint(err), "never fires") {
		t.Errorf("create with a never-firing schedule = %v, want SCHEDULE_NEVER_FIRES", err)
	}
	sched := "0 0 30 2 *"
	if _, err := svc.SetCronJob(context.Background(), "february", &sched, nil); !strings.Contains(fmt.Sprint(err), "never fires") {
		t.Errorf("update to a never-firing schedule = %v, want SCHEDULE_NEVER_FIRES", err)
	}
}

// w4/m300: the run a trigger answers is the run — readable, cancellable and
// accounted for before the operator has reconciled it into status.runs.
func TestAcknowledgedCronRunIsReadableCancellableAndNeverLost(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 10, 7, 39, 0, 0, time.UTC)
	svc, cl := newService(nil, cronApp("nightly"))
	svc.Clock = func() time.Time { return now }

	// P1: get-by-id and the list find it pending at once, with no startedAt.
	a, _, err := svc.TriggerCronRun(ctx, "nightly", true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetCronRun(ctx, "nightly", a.ID)
	if err != nil || got.Status != cronRunPending || got.StartedAt != "" {
		t.Fatalf("get acknowledged run = %+v, %v; want pending without startedAt", got, err)
	}
	list, err := svc.ListCronRuns(ctx, "nightly", "", 0)
	if err != nil || len(list) == 0 || list[0].ID != a.ID {
		t.Fatalf("list = %+v, %v; want the acknowledged run first", list, err)
	}

	// P3: a second trigger cancels the first, which reads canceled, not 404.
	now = now.Add(300 * time.Millisecond)
	b, _, err := svc.TriggerCronRun(ctx, "nightly", true)
	if err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "nightly")
	if c := app.Spec.CancelRun; c == nil || c.Name != a.Name || !c.Unmaterialized {
		t.Fatalf("replacement cancel intent = %+v, want the unmaterialized first run", c)
	}
	if got, err := svc.GetCronRun(ctx, "nightly", a.ID); err != nil || got.Status != cronRunCanceled || got.FinishedAt == "" {
		t.Fatalf("replaced run = %+v, %v; want canceled", got, err)
	}
	if got, err := svc.GetCronRun(ctx, "nightly", b.ID); err != nil || got.Status != cronRunPending {
		t.Fatalf("replacement = %+v, %v; want pending", got, err)
	}

	// P2: Render's DELETE /runs finds the acknowledged run and cancels it.
	canceled, err := svc.CancelCurrentCronRun(ctx, "nightly")
	if err != nil || canceled.ID != b.ID || canceled.Status != cronRunCanceled {
		t.Fatalf("cancel current = %+v, %v; want %s canceled", canceled, err, b.ID)
	}
	app = getApp(t, cl, "nightly")
	if c := app.Spec.CancelRun; c == nil || c.Name != b.Name || !c.Unmaterialized {
		t.Fatalf("cancel intent = %+v", c)
	}
	if got, err := svc.GetCronRun(ctx, "nightly", b.ID); err != nil || got.Status != cronRunCanceled {
		t.Fatalf("canceled run = %+v, %v", got, err)
	}
	if _, err := svc.CancelCronRun(ctx, "nightly", b.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cancel a canceled run = %v, want conflict", err)
	}
	if _, err := svc.GetCronRun(ctx, "nightly", ids.Derive(ids.CronRun, "other-run")); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown run = %v, want not found", err)
	}
}

// Once the operator has acknowledged a run long ago and history has moved
// on, the stale runAt is not resurrected as pending; nor is a recorded
// unmaterialized cancel re-synthesized after eviction.
func TestCronRunsOfDoesNotResurrectSettledRequests(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	runAt := now.Add(-time.Hour).Format(time.RFC3339Nano)
	a := cronApp("nightly")
	a.Spec.RunAt = runAt
	a.Status.ManualRunHandledAt = runAt
	a.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: "nightly-run-old", RequestedAt: now.Add(-time.Minute).Format(time.RFC3339Nano), Unmaterialized: true}
	a.Status.CancelRunRecorded = "nightly-run-old@" + a.Spec.CancelRun.RequestedAt
	if runs := cronRunsOf(a, now); len(runs) != len(a.Status.Runs) {
		t.Fatalf("runs = %+v, want only the operator's history", runs)
	}
	// Just acknowledged, history not yet written: still pending.
	a.Spec.RunAt = now.Add(-time.Second).Format(time.RFC3339Nano)
	a.Status.ManualRunHandledAt = a.Spec.RunAt
	if runs := cronRunsOf(a, now); len(runs) != len(a.Status.Runs)+1 || runs[0].Status != appv1alpha1.CronRunRunning {
		t.Fatalf("runs = %+v, want the just-acknowledged run pending first", runs)
	}
}

// TestCronRunListLimitValidationAcrossSurfaces is w34-routine/016: REST
// (/v1/cron-jobs/{id}/runs and /v1/services/{id}/runs), MCP
// (list_cron_job_runs), GraphQL (cronJobRuns), and Service.ListCronRuns all
// reject explicit out-of-range limits (<= 0 or > 100) with ErrBadRequest rather
// than silently falling back to three different page sizes (1, 10, 20), while
// keeping each surface's omitted default (20 on REST/GraphQL, 10 on MCP).
func TestCronRunListLimitValidationAcrossSurfaces(t *testing.T) {
	base := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	app := cronApp("nightly")
	app.Status.Runs = nil
	for i := 24; i >= 0; i-- {
		at := base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		app.Status.Runs = append(app.Status.Runs, appv1alpha1.CronRun{
			Name:       fmt.Sprintf("nightly-run-%02d", i),
			StartedAt:  at,
			FinishedAt: at,
			Status:     appv1alpha1.CronRunSucceeded,
		})
	}
	svc, _ := newService(nil, app)

	const wantRangeMsg = "limit must be an integer between 1 and 100"

	t.Run("REST", func(t *testing.T) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		handler := validated(t, mux)

		for _, basePath := range []string{"/v1/cron-jobs/nightly/runs", "/v1/services/nightly/runs"} {
			for _, bad := range []string{"0", "-1", "101", "500"} {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, basePath+"?limit="+bad, nil))
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), wantRangeMsg) {
					t.Errorf("GET %s?limit=%s = %d %s, want 400 containing %q", basePath, bad, rec.Code, rec.Body.String(), wantRangeMsg)
				}
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, basePath+"?limit=abc", nil))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET %s?limit=abc = %d %s, want 400", basePath, rec.Code, rec.Body.String())
			}

			// Omitted limit keeps Render's default page of 20.
			rec = httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, basePath, nil))
			var page []cronJobRunWithCursor
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page) != core.DefaultPageLimit {
				t.Fatalf("GET %s (omitted limit) = %d len=%d body=%s, want 200 with %d runs", basePath, rec.Code, len(page), rec.Body.String(), core.DefaultPageLimit)
			}

			// Valid bounds (1 and 100) succeed.
			for _, tc := range []struct {
				q    string
				want int
			}{{"1", 1}, {"100", 25}} {
				rec = httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, basePath+"?limit="+tc.q, nil))
				page = nil
				if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page) != tc.want {
					t.Errorf("GET %s?limit=%s = %d len=%d, want 200 with %d runs", basePath, tc.q, rec.Code, len(page), tc.want)
				}
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		for _, bad := range []int{0, -1, 101, 500} {
			got := callAppsMCPError(t, svc, "list_cron_job_runs", map[string]any{"serviceId": "nightly", "limit": bad})
			if !strings.Contains(got, wantRangeMsg) {
				t.Errorf("MCP list_cron_job_runs(limit=%d) = %q, want %q", bad, got, wantRangeMsg)
			}
		}

		// Explicit JSON null is rejected by the default non-null schema.
		server := mcp.NewServer(&mcp.Implementation{Name: "cron-null-test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		st, ct := mcp.NewInMemoryTransports()
		if _, err := server.Connect(context.Background(), st, nil); err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "cron-null-test", Version: "0"}, nil).Connect(context.Background(), ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		if res, err := client.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "list_cron_job_runs",
			Arguments: map[string]any{"serviceId": "nightly", "limit": nil},
		}); err == nil && (res == nil || !res.IsError) {
			t.Errorf("MCP list_cron_job_runs(limit=null) succeeded: %#v", res)
		}

		// Omitted limit keeps MCP's documented default of 10; valid bounds work.
		call, cleanup := appsMCPClient(t, svc)
		defer cleanup()
		omitted := call("list_cron_job_runs", map[string]any{"serviceId": "nightly"})
		if runs := omitted["cronJobRuns"].([]any); len(runs) != 10 {
			t.Errorf("MCP omitted limit = %d runs, want 10", len(runs))
		}
		one := call("list_cron_job_runs", map[string]any{"serviceId": "nightly", "limit": 1})
		if runs := one["cronJobRuns"].([]any); len(runs) != 1 {
			t.Errorf("MCP limit=1 = %d runs, want 1", len(runs))
		}
		hundred := call("list_cron_job_runs", map[string]any{"serviceId": "nightly", "limit": 100})
		if runs := hundred["cronJobRuns"].([]any); len(runs) != 25 {
			t.Errorf("MCP limit=100 = %d runs, want 25", len(runs))
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		const q = `query($id: String!, $l: Int) { cronJobRuns(serviceId: $id, limit: $l) { id } }`
		for _, bad := range []int{0, -1, 101, 500} {
			res := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        context.Background(),
				RequestString:  q,
				VariableValues: map[string]any{"id": "nightly", "l": bad},
			})
			if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, wantRangeMsg) {
				t.Errorf("GraphQL cronJobRuns(limit=%d) errors=%+v, want %q", bad, res.Errors, wantRangeMsg)
			}
		}

		// Omitted and explicit null variable keep the default page of 20.
		for _, vars := range []map[string]any{
			{"id": "nightly"},
			{"id": "nightly", "l": nil},
		} {
			res := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        context.Background(),
				RequestString:  q,
				VariableValues: vars,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL cronJobRuns(%v) errors=%+v", vars, res.Errors)
			}
			if runs := res.Data.(map[string]any)["cronJobRuns"].([]any); len(runs) != core.DefaultPageLimit {
				t.Errorf("GraphQL cronJobRuns(%v) = %d runs, want %d", vars, len(runs), core.DefaultPageLimit)
			}
		}

		// Valid bounds (1, 30, 100) succeed.
		for _, tc := range []struct {
			limit int
			want  int
		}{{1, 1}, {30, 25}, {100, 25}} {
			res := graphql.Do(graphql.Params{
				Schema:         schema,
				Context:        context.Background(),
				RequestString:  q,
				VariableValues: map[string]any{"id": "nightly", "l": tc.limit},
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL cronJobRuns(limit=%d) errors=%+v", tc.limit, res.Errors)
			}
			if runs := res.Data.(map[string]any)["cronJobRuns"].([]any); len(runs) != tc.want {
				t.Errorf("GraphQL cronJobRuns(limit=%d) = %d runs, want %d", tc.limit, len(runs), tc.want)
			}
		}
	})

	t.Run("Service", func(t *testing.T) {
		for _, bad := range []int{-1, 101, 500} {
			if _, err := svc.ListCronRuns(context.Background(), "nightly", "", bad); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), wantRangeMsg) {
				t.Errorf("ListCronRuns(limit=%d) = %v, want ErrBadRequest %q", bad, err, wantRangeMsg)
			}
		}
		if runs, err := svc.ListCronRuns(context.Background(), "nightly", "", 0); err != nil || len(runs) != core.DefaultPageLimit {
			t.Errorf("ListCronRuns(limit=0) = %d runs, %v; want %d", len(runs), err, core.DefaultPageLimit)
		}
	})
}

// w22/m845: triggering a cron run before the cron job's first release has
// served must fail with 409 CRON_NO_SUCCESSFUL_BUILD across repo, Build-Source,
// and image cron jobs without patching spec.runAt or recording a trigger actor,
// and succeed once ActiveRevision indicates a served release.
func TestTriggerCronRunRefusesBeforeFirstReleaseServes(t *testing.T) {
	unservedCases := []struct {
		name string
		spec appv1alpha1.AppSpec
	}{
		{
			name: "repo-backed",
			spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Repo:     "https://github.com/example/cron",
				Branch:   "main",
				Schedule: "*/5 * * * *",
			},
		},
		{
			name: "build-source-linked",
			spec: appv1alpha1.AppSpec{
				Type:        appv1alpha1.TypeCronJob,
				BuildSource: &appv1alpha1.BuildSourceLink{Name: "carrier"},
				Schedule:    "*/5 * * * *",
			},
		},
		{
			name: "image-backed",
			spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Image:    "docker.io/library/busybox:1.36",
				Schedule: "*/5 * * * *",
			},
		},
	}

	fixed := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for _, tc := range unservedCases {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "nightly",
					Namespace: "default",
					Labels: map[string]string{
						core.LabelTenant: "tea-billing",
						core.LabelAppID:  "srv-nightly",
					},
				},
				Spec:   tc.spec,
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding},
			}
			svc, _ := newService(nil, app)
			cl := &cronPatchCountingClient{Client: svc.Client}
			svc.Client = cl
			actors := &fakeCronRunActors{rows: map[string]store.CronRunActor{}}
			svc.CronRunActors = actors
			svc.Clock = func() time.Time { return fixed }

			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-alice", Method: "session"})
			_, _, err := svc.TriggerCronRun(ctx, "nightly", true)
			var coded *core.CodedError
			if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != CronErrorNoSuccessfulBuild {
				t.Fatalf("unserved trigger = %v, want 409 %s", err, CronErrorNoSuccessfulBuild)
			}
			if cl.patches != 0 {
				t.Fatalf("unserved trigger wrote %d patches, want 0", cl.patches)
			}
			if got := getApp(t, cl, "nightly"); got.Spec.RunAt != "" || got.Spec.CancelRun != nil {
				t.Fatalf("unserved trigger mutated intent: runAt=%q cancelRun=%+v", got.Spec.RunAt, got.Spec.CancelRun)
			}
			if len(actors.rows) != 0 {
				t.Fatalf("unserved trigger recorded cron_run_actors: %+v", actors.rows)
			}
			if runs, listErr := svc.ListCronRuns(ctx, "nightly", "", 20); listErr != nil || len(runs) != 0 {
				t.Fatalf("ListCronRuns after refused trigger = %+v (%v), want empty", runs, listErr)
			}

			// Precedence: suspended still fires ahead of no successful build;
			// the pure no-deploy refusal now fires ahead of billing, as
			// jobs.Create's does (#493) — see
			// TestTriggerCronRunPureRefusalsMeetNoBillingGate.
			suspendedApp := getApp(t, cl, "nightly")
			suspendedApp.Spec.Suspended = true
			if err := cl.Update(ctx, suspendedApp); err != nil {
				t.Fatal(err)
			}
			_, _, err = svc.TriggerCronRun(ctx, "nightly", true)
			if !errors.As(err, &coded) || coded.Code != CronErrorSuspended {
				t.Fatalf("suspended+unserved trigger = %v, want %s", err, CronErrorSuspended)
			}
			suspendedApp.Spec.Suspended = false
			if err := cl.Update(ctx, suspendedApp); err != nil {
				t.Fatal(err)
			}
			svc.Billing = &cronBillingGate{err: core.ErrBillingEnforced}
			_, _, err = svc.TriggerCronRun(ctx, "nightly", true)
			if !errors.As(err, &coded) || coded.Code != CronErrorNoSuccessfulBuild {
				t.Fatalf("billing-blocked+unserved trigger = %v, want %s", err, CronErrorNoSuccessfulBuild)
			}
			svc.Billing = nil

			// Once the first release serves, TriggerCronRun succeeds normally.
			served := getApp(t, cl, "nightly")
			served.Status.Phase = appv1alpha1.PhaseRunning
			served.Status.ActiveRevision = "rev-1"
			served.Status.Image = "busybox:1.36"
			if err := cl.Update(ctx, served); err != nil {
				t.Fatal(err)
			}
			run, _, err := svc.TriggerCronRun(ctx, "nightly", true)
			if err != nil {
				t.Fatalf("served trigger = %v, want success", err)
			}
			if run.Status != cronRunPending || cl.patches != 1 {
				t.Fatalf("served trigger = %+v (patches=%d), want pending and 1 patch", run, cl.patches)
			}
		})
	}
}

// w22/m845: a pre-existing unserved cron CR that already carries a stale
// spec.runAt must not synthesize a phantom pending run in cronRunsOf,
// ListCronRuns, GetCronRun, or pendingCronRun / ActionCronCancelRun.
func TestCronRunsOfSuppressesPhantomPendingRunBeforeFirstRelease(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	runAt := now.Add(-15 * time.Second).Format(time.RFC3339Nano)
	jobName := appv1alpha1.ManualCronRunJobName("nightly", runAt)
	runID := ids.Derive(ids.CronRun, jobName)

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nightly",
			Namespace: "default",
			Labels:    map[string]string{core.LabelTenant: core.DefaultTenant, core.LabelAppID: "srv-nightly"},
		},
		Spec: appv1alpha1.AppSpec{
			Type:     appv1alpha1.TypeCronJob,
			Repo:     "https://github.com/example/cron",
			Schedule: "*/5 * * * *",
			RunAt:    runAt,
		},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding},
	}

	if got := cronRunsOf(app, now); len(got) != 0 {
		t.Fatalf("cronRunsOf(unserved with stale runAt) = %+v, want empty", got)
	}
	if active, ok := pendingCronRun(app, now); ok {
		t.Fatalf("pendingCronRun(unserved with stale runAt) = %+v, want none", active)
	}

	svc, cl := newService(&recordingStore{}, app)
	svc.Clock = func() time.Time { return now }
	if runs, err := svc.ListCronRuns(context.Background(), "nightly", "", 20); err != nil || len(runs) != 0 {
		t.Fatalf("ListCronRuns(unserved with stale runAt) = %+v (%v), want empty", runs, err)
	}
	if _, err := svc.GetCronRun(context.Background(), "nightly", runID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetCronRun(phantom) = %v, want not found", err)
	}
	acts, err := svc.ActionCapabilities(context.Background(), "nightly")
	if err != nil {
		t.Fatalf("ActionCapabilities: %v", err)
	}
	if cancel := actionByID(t, acts, core.ActionCronCancelRun); cancel.Precondition != core.PrecondNoActiveRun {
		t.Fatalf("cancel precondition on unserved stale-runAt CR = %+v, want %s", cancel, core.PrecondNoActiveRun)
	}

	// Regression control: once served, an unhandled spec.runAt synthesizes pending as before.
	served := getApp(t, cl, "nightly")
	served.Status.ActiveRevision = "rev-1"
	if got := cronRunsOf(served, now); len(got) != 1 || got[0].Name != jobName || got[0].Status != appv1alpha1.CronRunRunning {
		t.Fatalf("cronRunsOf(served with unhandled runAt) = %+v, want single Running %s", got, jobName)
	}
}

// w22/m847: triggering manual run M1 while run S is active and then canceling
// M1 before any operator reconcile must preserve BOTH cancellation intents in
// spec.cancelRuns, project both S and M1 as canceled across REST/GraphQL/MCP,
// and clear pendingCronRun once M1 is canceled.
func TestTriggerThenCancelPreservesPreemptedRunAcrossSurfaces(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	svc, cl := newService(nil, cronWithRuns("nightly"))
	svc.Clock = func() time.Time { return now }

	sID := ids.Derive(ids.CronRun, "nightly-run-live")
	tTrigger := now.Format(time.RFC3339Nano)
	m1, replaced, err := svc.TriggerCronRun(ctx, "nightly", true)
	if err != nil {
		t.Fatalf("TriggerCronRun(M1): %v", err)
	}
	if replaced == nil || replaced.ID != sID {
		t.Fatalf("replaced = %+v, want %s", replaced, sID)
	}

	// Cancel M1 before any operator reconcile (100ms later).
	now = now.Add(100 * time.Millisecond)
	tCancelM1 := now.Format(time.RFC3339Nano)
	canceledM1, err := svc.CancelCronRun(ctx, "nightly", m1.ID)
	if err != nil {
		t.Fatalf("CancelCronRun(M1): %v", err)
	}
	if canceledM1.Status != cronRunCanceled || canceledM1.FinishedAt != tCancelM1 {
		t.Fatalf("canceledM1 = %+v, want canceled at %s", canceledM1, tCancelM1)
	}

	// Both S (materialized) and M1 (unmaterialized) remain in spec.cancelRuns,
	// while legacy spec.cancelRun holds the newest intent (M1).
	app := getApp(t, cl, "nightly")
	wantCancels := []appv1alpha1.CronRunCancellation{
		{Name: "nightly-run-live", RequestedAt: tTrigger, Unmaterialized: false},
		{Name: m1.Name, RequestedAt: tCancelM1, Unmaterialized: true},
	}
	if len(app.Spec.CancelRuns) != len(wantCancels) || app.Spec.CancelRuns[0] != wantCancels[0] || app.Spec.CancelRuns[1] != wantCancels[1] {
		t.Fatalf("spec.cancelRuns = %+v, want %+v", app.Spec.CancelRuns, wantCancels)
	}
	if app.Spec.CancelRun == nil || *app.Spec.CancelRun != wantCancels[1] {
		t.Fatalf("legacy spec.cancelRun = %+v, want %+v", app.Spec.CancelRun, wantCancels[1])
	}

	// pendingCronRun is false once both S and M1 are canceled.
	if active, ok := pendingCronRun(app, now); ok {
		t.Fatalf("pendingCronRun = %+v, want none after M1 canceled", active)
	}
	if _, err := svc.CancelCurrentCronRun(ctx, "nightly"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("CancelCurrentCronRun after M1 canceled = %v, want conflict", err)
	}

	// REST, GraphQL, and MCP all read both S and M1 as canceled with exact finish times.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := validated(t, mux)
	for _, tc := range []struct {
		id, wantFinished string
	}{
		{sID, tTrigger},
		{m1.ID, tCancelM1},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs/"+tc.id, nil))
		var got renderCronJobRun
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("REST GET %s = %d %s", tc.id, rec.Code, rec.Body.String())
		}
		if got.Status != cronRunCanceled || got.FinishedAt != tc.wantFinished {
			t.Errorf("REST GET %s = %+v, want canceled at %s", tc.id, got, tc.wantFinished)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs", nil))
	var restList []cronJobRunWithCursor
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &restList) != nil || len(restList) < 2 {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body.String())
	}
	if restList[0].CronJobRun.ID != m1.ID || restList[0].CronJobRun.Status != cronRunCanceled ||
		restList[1].CronJobRun.ID != sID || restList[1].CronJobRun.Status != cronRunCanceled {
		t.Errorf("REST list head = %+v, want [M1 canceled, S canceled]", restList[:2])
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{
		cronJobRuns(serviceId:"nightly") { id status finishedAt }
		service(id:"nightly") { runs { id status finishedAt } }
		s: cronJobRun(serviceId:"nightly", runId:"` + sID + `") { id status finishedAt }
		m1: cronJobRun(serviceId:"nightly", runId:"` + m1.ID + `") { id status finishedAt }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql errors: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	if g := data["s"].(map[string]any); g["status"] != cronRunCanceled || g["finishedAt"] != tTrigger {
		t.Errorf("graphql s = %v, want canceled at %s", g, tTrigger)
	}
	if g := data["m1"].(map[string]any); g["status"] != cronRunCanceled || g["finishedAt"] != tCancelM1 {
		t.Errorf("graphql m1 = %v, want canceled at %s", g, tCancelM1)
	}
	gqlRuns := data["cronJobRuns"].([]any)
	if gqlRuns[0].(map[string]any)["id"] != m1.ID || gqlRuns[0].(map[string]any)["status"] != cronRunCanceled ||
		gqlRuns[1].(map[string]any)["id"] != sID || gqlRuns[1].(map[string]any)["status"] != cronRunCanceled {
		t.Errorf("graphql cronJobRuns head = %v, want [M1 canceled, S canceled]", gqlRuns[:2])
	}
	svcRuns := data["service"].(map[string]any)["runs"].([]any)
	if svcRuns[0].(map[string]any)["id"] != m1.ID || svcRuns[0].(map[string]any)["status"] != cronRunCanceled ||
		svcRuns[1].(map[string]any)["id"] != sID || svcRuns[1].(map[string]any)["status"] != cronRunCanceled {
		t.Errorf("graphql service.runs head = %v, want [M1 canceled, S canceled]", svcRuns[:2])
	}

	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpS := call("get_cron_job_run", map[string]any{"serviceId": "nightly", "runId": sID})
	mcpM1 := call("get_cron_job_run", map[string]any{"serviceId": "nightly", "runId": m1.ID})
	if mcpS["status"] != cronRunCanceled || mcpS["finishedAt"] != tTrigger {
		t.Errorf("MCP get S = %v, want canceled at %s", mcpS, tTrigger)
	}
	if mcpM1["status"] != cronRunCanceled || mcpM1["finishedAt"] != tCancelM1 {
		t.Errorf("MCP get M1 = %v, want canceled at %s", mcpM1, tCancelM1)
	}
	mcpList := call("list_cron_job_runs", map[string]any{"serviceId": "nightly"})
	mcpRuns := mcpList["cronJobRuns"].([]any)
	if mcpRuns[0].(map[string]any)["id"] != m1.ID || mcpRuns[0].(map[string]any)["status"] != cronRunCanceled ||
		mcpRuns[1].(map[string]any)["id"] != sID || mcpRuns[1].(map[string]any)["status"] != cronRunCanceled {
		t.Errorf("MCP list head = %v, want [M1 canceled, S canceled]", mcpRuns[:2])
	}
}

func TestRapidChainedTriggersSuspendLegacyAndPruningBounds(t *testing.T) {
	ctx := context.Background()

	t.Run("Trigger(M1) -> Trigger(M2) -> Cancel(M2) preserves S, M1, and M2", func(t *testing.T) {
		now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
		svc, cl := newService(nil, cronWithRuns("nightly"))
		svc.Clock = func() time.Time { return now }

		m1, _, err := svc.TriggerCronRun(ctx, "nightly", true)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(200 * time.Millisecond)
		m2, replaced2, err := svc.TriggerCronRun(ctx, "nightly", true)
		if err != nil {
			t.Fatal(err)
		}
		if replaced2 == nil || replaced2.ID != m1.ID {
			t.Fatalf("second trigger replaced %+v, want M1 (%s)", replaced2, m1.ID)
		}
		now = now.Add(200 * time.Millisecond)
		if _, err := svc.CancelCurrentCronRun(ctx, "nightly"); err != nil {
			t.Fatal(err)
		}
		app := getApp(t, cl, "nightly")
		if len(app.Spec.CancelRuns) != 3 ||
			app.Spec.CancelRuns[0].Name != "nightly-run-live" ||
			app.Spec.CancelRuns[1].Name != m1.Name ||
			app.Spec.CancelRuns[2].Name != m2.Name {
			t.Fatalf("spec.cancelRuns = %+v, want [S, M1, M2]", app.Spec.CancelRuns)
		}
		list, err := svc.ListCronRuns(ctx, "nightly", "", 10)
		if err != nil || len(list) < 3 {
			t.Fatalf("list = %+v (%v)", list, err)
		}
		if list[0].ID != m2.ID || list[0].Status != cronRunCanceled ||
			list[1].ID != m1.ID || list[1].Status != cronRunCanceled ||
			list[2].Name != "nightly-run-live" || list[2].Status != cronRunCanceled {
			t.Fatalf("list head = %+v, want [M2, M1, S] all canceled", list[:3])
		}
		if active, ok := pendingCronRun(app, now); ok {
			t.Fatalf("pendingCronRun = %+v, want false", active)
		}
	})

	t.Run("Suspend after Trigger(M1) preserves prior cancellation of S", func(t *testing.T) {
		now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
		svc, cl := newService(nil, cronWithRuns("nightly"))
		svc.Clock = func() time.Time { return now }

		m1, _, err := svc.TriggerCronRun(ctx, "nightly", true)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(200 * time.Millisecond)
		if _, err := svc.Suspend(ctx, "nightly"); err != nil {
			t.Fatal(err)
		}
		app := getApp(t, cl, "nightly")
		if !app.Spec.Suspended || len(app.Spec.CancelRuns) != 2 ||
			app.Spec.CancelRuns[0].Name != "nightly-run-live" ||
			app.Spec.CancelRuns[1].Name != m1.Name {
			t.Fatalf("after suspend: suspended=%v cancelRuns=%+v, want [S, M1]", app.Spec.Suspended, app.Spec.CancelRuns)
		}
	})

	t.Run("Legacy CancelRun-only CR is preserved when a new cancel merges", func(t *testing.T) {
		now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
		app := cronWithRuns("nightly")
		app.Spec.RunAt = now.Format(time.RFC3339Nano)
		app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: "nightly-run-live", RequestedAt: now.Format(time.RFC3339Nano)}
		svc, cl := newService(nil, app)
		now = now.Add(200 * time.Millisecond)
		svc.Clock = func() time.Time { return now }

		if _, err := svc.CancelCurrentCronRun(ctx, "nightly"); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "nightly")
		if len(got.Spec.CancelRuns) != 2 || got.Spec.CancelRuns[0].Name != "nightly-run-live" {
			t.Fatalf("legacy CancelRun lost on merge: cancelRuns=%+v", got.Spec.CancelRuns)
		}
	})

	t.Run("Pruning drops settled/stale entries and cap keeps materialized active run", func(t *testing.T) {
		now := time.Date(2026, 12, 7, 10, 10, 0, 0, time.UTC)
		app := cronWithRuns("nightly")
		oldAt := now.Add(-10 * time.Minute).Format(time.RFC3339Nano)
		recentAt := now.Add(-10 * time.Second).Format(time.RFC3339Nano)
		app.Status.CancelRunsRecorded = []string{"unmat-recorded@" + recentAt}
		app.Spec.CancelRuns = []appv1alpha1.CronRunCancellation{
			{Name: "nightly-run-ok", RequestedAt: recentAt},                       // Succeeded -> prune
			{Name: "nightly-run-bad", RequestedAt: recentAt},                      // Failed -> prune
			{Name: "nightly-run-canceled", RequestedAt: oldAt},                    // Canceled & stale -> prune
			{Name: "evicted-old", RequestedAt: oldAt},                             // Evicted & stale -> prune
			{Name: "unmat-recorded", RequestedAt: recentAt, Unmaterialized: true}, // Recorded -> prune
			{Name: "nightly-run-live", RequestedAt: oldAt, Unmaterialized: false}, // Still Running in status -> KEEP
		}
		recordPendingCronCancel(app, &appv1alpha1.CronRunCancellation{Name: "fresh-m1", RequestedAt: now.Format(time.RFC3339Nano), Unmaterialized: true}, now)
		if len(app.Spec.CancelRuns) != 2 || app.Spec.CancelRuns[0].Name != "nightly-run-live" || app.Spec.CancelRuns[1].Name != "fresh-m1" {
			t.Fatalf("after prune: cancelRuns=%+v, want [nightly-run-live, fresh-m1]", app.Spec.CancelRuns)
		}

		// Burst > MaxCronRunCancellations unmaterialized cancels: cap holds and
		// materialized nightly-run-live is never evicted.
		for i := range appv1alpha1.MaxCronRunCancellations + 5 {
			now = now.Add(time.Millisecond)
			recordPendingCronCancel(app, &appv1alpha1.CronRunCancellation{
				Name:           fmt.Sprintf("burst-%02d", i),
				RequestedAt:    now.Format(time.RFC3339Nano),
				Unmaterialized: true,
			}, now)
		}
		if len(app.Spec.CancelRuns) != appv1alpha1.MaxCronRunCancellations {
			t.Fatalf("len(cancelRuns) = %d, want %d", len(app.Spec.CancelRuns), appv1alpha1.MaxCronRunCancellations)
		}
		if app.Spec.CancelRuns[0].Name != "nightly-run-live" {
			t.Fatalf("materialized active cancellation evicted by burst: cancelRuns[0]=%+v", app.Spec.CancelRuns[0])
		}
	})
}

// w35/m932, w35/m933: a cron run that failed its image pull or was ended by a
// platform disruption reads status "unsuccessful" across REST
// GET /v1/cron-jobs/{id}/runs and /runs/{runId}, GraphQL
// cronJobRuns/cronJobRun, and MCP list_cron_job_runs/get_cron_job_run, and
// never populates lastSuccessfulRunAt.
func TestCronRunImagePullFailedReadsUnsuccessfulAcrossSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  appv1alpha1.CronRun
	}{
		{
			name: "image pull failed",
			run: appv1alpha1.CronRun{
				Name:           "nightly-pull-1",
				StartedAt:      "2026-12-13T01:00:00Z",
				FinishedAt:     "2026-12-13T01:01:30Z",
				Status:         appv1alpha1.CronRunFailed,
				FailureReason:  appv1alpha1.CronRunReasonImagePullFailed,
				FailureMessage: "the image docker.io/acme/job:gone was not found in its registry",
				Image:          "docker.io/acme/job:gone",
			},
		},
		{
			name: "platform eviction",
			run: appv1alpha1.CronRun{
				Name:          "nightly-evicted-1",
				StartedAt:     "2026-12-13T02:00:00Z",
				FinishedAt:    "2026-12-13T02:04:00Z",
				Status:        appv1alpha1.CronRunFailed,
				FailureReason: appv1alpha1.CronRunReasonEvicted,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "nightly", Namespace: "default",
					Labels: map[string]string{store.LabelAppID: "srv-nightly"},
				},
				Spec: appv1alpha1.AppSpec{
					Type: appv1alpha1.TypeCronJob, Image: "docker.io/acme/job:gone", Schedule: "0 * * * *",
				},
				Status: appv1alpha1.AppStatus{
					Phase:          appv1alpha1.PhaseRunning,
					ActiveRevision: "rev-1",
					Image:          "docker.io/acme/job:gone",
					Runs:           []appv1alpha1.CronRun{tc.run},
				},
			}
			svc, _ := newService(nil, app)
			runID := ids.Derive(ids.CronRun, tc.run.Name)

			// REST list + get
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs", nil))
			var restList []cronJobRunWithCursor
			if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK ||
				len(restList) != 1 || restList[0].CronJobRun.ID != runID || restList[0].CronJobRun.Status != cronRunUnsuccessful {
				t.Fatalf("REST list = %d %s (%v)", rec.Code, rec.Body, err)
			}
			rec = httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs/"+runID, nil))
			var restOne renderCronJobRun
			if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil || rec.Code != http.StatusOK ||
				restOne.ID != runID || restOne.Status != cronRunUnsuccessful {
				t.Fatalf("REST get = %d %s (%v)", rec.Code, rec.Body, err)
			}

			// GraphQL cronJobRuns + cronJobRun
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			gqlList := graphql.Do(graphql.Params{
				Schema: schema, Context: ctx,
				RequestString: `{cronJobRuns(serviceId:"nightly"){id status startedAt finishedAt}}`,
			})
			if len(gqlList.Errors) > 0 {
				t.Fatal(gqlList.Errors)
			}
			gqlRuns := gqlList.Data.(map[string]any)["cronJobRuns"].([]any)
			if len(gqlRuns) != 1 || gqlRuns[0].(map[string]any)["status"] != cronRunUnsuccessful {
				t.Fatalf("GraphQL cronJobRuns = %v", gqlRuns)
			}
			gqlOne := graphql.Do(graphql.Params{
				Schema: schema, Context: ctx,
				RequestString: fmt.Sprintf(`{cronJobRun(serviceId:"nightly",runId:%q){id status}}`, runID),
			})
			if len(gqlOne.Errors) > 0 || gqlOne.Data.(map[string]any)["cronJobRun"].(map[string]any)["status"] != cronRunUnsuccessful {
				t.Fatalf("GraphQL cronJobRun = %v %v", gqlOne.Data, gqlOne.Errors)
			}

			// MCP list_cron_job_runs + get_cron_job_run
			server := mcp.NewServer(&mcp.Implementation{Name: "apps", Version: "0"}, nil)
			svc.RegisterMCP(server)
			a, b := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, a, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "apps", Version: "0"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })

			for _, call := range []struct {
				tool string
				args map[string]any
			}{
				{"list_cron_job_runs", map[string]any{"serviceId": "nightly"}},
				{"get_cron_job_run", map[string]any{"serviceId": "nightly", "runId": runID}},
			} {
				res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: call.tool, Arguments: call.args})
				if err != nil || res.IsError {
					t.Fatalf("MCP %s: %v %+v", call.tool, err, res)
				}
				raw, _ := json.Marshal(res.StructuredContent)
				if !strings.Contains(string(raw), `"status":"unsuccessful"`) || !strings.Contains(string(raw), runID) {
					t.Fatalf("MCP %s = %s, want %s unsuccessful", call.tool, raw, runID)
				}
			}

			// Service view must not advance lastSuccessfulRunAt for a failed run.
			view, err := svc.Get(ctx, "nightly")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if view.LastSuccessfulRunAt != "" {
				t.Fatalf("LastSuccessfulRunAt = %q, want empty", view.LastSuccessfulRunAt)
			}
		})
	}
}

// w35/m934 t002: REST, GraphQL and MCP project cronJobRun.startedAt from the
// app container's start: a run waiting for a node stays pending with no
// startedAt, a waited-then-ran run starts at container start, a pull-failed
// run has no startedAt, historical runs fall back to Job start, and evicted
// runs read the same times back from CronRunHistory.
func TestCronRunContainerStartAcrossSurfaces(t *testing.T) {
	ctx := context.Background()
	waiting := appv1alpha1.CronRun{
		Name:                  "nightly-waiting",
		StartedAt:             "2026-12-13T10:10:00Z",
		ContainerStartTracked: true,
		Status:                appv1alpha1.CronRunRunning,
	}
	waitedRan := appv1alpha1.CronRun{
		Name:                  "nightly-waited-ran",
		StartedAt:             "2026-12-13T10:00:00Z",
		ContainerStartedAt:    "2026-12-13T10:03:00Z",
		ContainerStartTracked: true,
		FinishedAt:            "2026-12-13T10:04:00Z",
		Status:                appv1alpha1.CronRunSucceeded,
	}
	pullFailed := appv1alpha1.CronRun{
		Name:                  "nightly-pull-fail",
		StartedAt:             "2026-12-13T09:50:00Z",
		ContainerStartTracked: true,
		FinishedAt:            "2026-12-13T09:51:30Z",
		Status:                appv1alpha1.CronRunFailed,
		FailureReason:         appv1alpha1.CronRunReasonImagePullFailed,
	}
	historical := appv1alpha1.CronRun{
		Name:       "nightly-historical",
		StartedAt:  "2026-12-13T09:00:00Z",
		FinishedAt: "2026-12-13T09:01:00Z",
		Status:     appv1alpha1.CronRunSucceeded,
	}
	evictedWaited := store.CronRunRecord{
		ID:         ids.Derive(ids.CronRun, "nightly-evicted-waited"),
		Name:       "nightly-evicted-waited",
		StartedAt:  time.Date(2026, 12, 13, 8, 3, 0, 0, time.UTC),
		FinishedAt: time.Date(2026, 12, 13, 8, 4, 0, 0, time.UTC),
		Status:     store.EventStatusSucceeded,
	}
	evictedNeverStarted := store.CronRunRecord{
		ID:         ids.Derive(ids.CronRun, "nightly-evicted-pull"),
		Name:       "nightly-evicted-pull",
		FinishedAt: time.Date(2026, 12, 13, 7, 1, 30, 0, time.UTC),
		Status:     store.EventStatusFailed,
	}

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly", Namespace: "default",
			Labels: map[string]string{store.LabelAppID: "srv-nightly"},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeCronJob, Image: "busybox:1.37", Schedule: "0 * * * *",
		},
		Status: appv1alpha1.AppStatus{
			Phase:          appv1alpha1.PhaseRunning,
			ActiveRevision: "rev-1",
			Image:          "busybox:1.37",
			Runs:           []appv1alpha1.CronRun{waiting, waitedRan, pullFailed, historical},
		},
	}
	svc, _ := newService(nil, app)
	svc.CronRunHistory = &fakeCronRunHistory{
		appID: "srv-nightly",
		runs:  []store.CronRunRecord{evictedWaited, evictedNeverStarted},
	}

	type wantRun struct {
		id, status, startedAt, finishedAt string
	}
	want := []wantRun{
		{ids.Derive(ids.CronRun, waiting.Name), cronRunPending, "", ""},
		{ids.Derive(ids.CronRun, waitedRan.Name), cronRunSuccessful, "2026-12-13T10:03:00Z", "2026-12-13T10:04:00Z"},
		{ids.Derive(ids.CronRun, pullFailed.Name), cronRunUnsuccessful, "", "2026-12-13T09:51:30Z"},
		{ids.Derive(ids.CronRun, historical.Name), cronRunSuccessful, "2026-12-13T09:00:00Z", "2026-12-13T09:01:00Z"},
		{evictedWaited.ID, cronRunSuccessful, "2026-12-13T08:03:00Z", "2026-12-13T08:04:00Z"},
		{evictedNeverStarted.ID, cronRunUnsuccessful, "", "2026-12-13T07:01:30Z"},
	}

	// REST list + point reads (also verify waiting/pull-failed omit startedAt on wire).
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs", nil))
	var restList []cronJobRunWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK || len(restList) != len(want) {
		t.Fatalf("REST list = %d %s (%v)", rec.Code, rec.Body, err)
	}
	for i, w := range want {
		got := restList[i].CronJobRun
		if got.ID != w.id || got.Status != w.status || got.StartedAt != w.startedAt || got.FinishedAt != w.finishedAt {
			t.Errorf("REST list[%d] = %+v, want %+v", i, got, w)
		}
		oneRec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(oneRec, httptest.NewRequest(http.MethodGet, "/v1/cron-jobs/nightly/runs/"+w.id, nil))
		var oneMap map[string]any
		if err := json.Unmarshal(oneRec.Body.Bytes(), &oneMap); err != nil || oneRec.Code != http.StatusOK {
			t.Fatalf("REST get(%s) = %d %s (%v)", w.id, oneRec.Code, oneRec.Body, err)
		}
		if w.startedAt == "" {
			if _, present := oneMap["startedAt"]; present {
				t.Errorf("REST get(%s) included startedAt=%v, want omitted", w.id, oneMap["startedAt"])
			}
		} else if oneMap["startedAt"] != w.startedAt {
			t.Errorf("REST get(%s) startedAt=%v, want %q", w.id, oneMap["startedAt"], w.startedAt)
		}
	}

	// GraphQL cronJobRuns + cronJobRun (waiting/pull-failed return null startedAt).
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlList := graphql.Do(graphql.Params{
		Schema: schema, Context: ctx,
		RequestString: `{cronJobRuns(serviceId:"nightly"){id status startedAt finishedAt}}`,
	})
	if len(gqlList.Errors) > 0 {
		t.Fatal(gqlList.Errors)
	}
	gqlRuns := gqlList.Data.(map[string]any)["cronJobRuns"].([]any)
	if len(gqlRuns) != len(want) {
		t.Fatalf("GraphQL cronJobRuns len = %d, want %d", len(gqlRuns), len(want))
	}
	for i, w := range want {
		row := gqlRuns[i].(map[string]any)
		if row["id"] != w.id || row["status"] != w.status {
			t.Errorf("GraphQL list[%d] = %v, want %+v", i, row, w)
		}
		if w.startedAt == "" {
			if row["startedAt"] != nil {
				t.Errorf("GraphQL list[%d] startedAt = %v, want nil", i, row["startedAt"])
			}
		} else if row["startedAt"] != w.startedAt {
			t.Errorf("GraphQL list[%d] startedAt = %v, want %q", i, row["startedAt"], w.startedAt)
		}
		gqlOne := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx,
			RequestString: fmt.Sprintf(`{cronJobRun(serviceId:"nightly",runId:%q){id status startedAt finishedAt}}`, w.id),
		})
		if len(gqlOne.Errors) > 0 {
			t.Fatalf("GraphQL cronJobRun(%s): %v", w.id, gqlOne.Errors)
		}
		one := gqlOne.Data.(map[string]any)["cronJobRun"].(map[string]any)
		if w.startedAt == "" {
			if one["startedAt"] != nil {
				t.Errorf("GraphQL get(%s) startedAt = %v, want nil", w.id, one["startedAt"])
			}
		} else if one["startedAt"] != w.startedAt {
			t.Errorf("GraphQL get(%s) startedAt = %v, want %q", w.id, one["startedAt"], w.startedAt)
		}
	}

	// MCP list_cron_job_runs + get_cron_job_run
	server := mcp.NewServer(&mcp.Implementation{Name: "apps", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "apps", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_cron_job_runs", Arguments: map[string]any{"serviceId": "nightly"}})
	if err != nil || listRes.IsError {
		t.Fatalf("MCP list_cron_job_runs: %v %+v", err, listRes)
	}
	var mcpList listCronJobRunsResult
	rawList, _ := json.Marshal(listRes.StructuredContent)
	if err := json.Unmarshal(rawList, &mcpList); err != nil || len(mcpList.CronJobRuns) != len(want) {
		t.Fatalf("MCP list decode = %+v (%v)", mcpList, err)
	}
	for i, w := range want {
		got := mcpList.CronJobRuns[i]
		if got.ID != w.id || got.Status != w.status || got.StartedAt != w.startedAt || got.FinishedAt != w.finishedAt {
			t.Errorf("MCP list[%d] = %+v, want %+v", i, got, w)
		}
		oneRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_cron_job_run", Arguments: map[string]any{"serviceId": "nightly", "runId": w.id}})
		if err != nil || oneRes.IsError {
			t.Fatalf("MCP get_cron_job_run(%s): %v %+v", w.id, err, oneRes)
		}
		var mcpOne renderCronJobRun
		rawOne, _ := json.Marshal(oneRes.StructuredContent)
		if err := json.Unmarshal(rawOne, &mcpOne); err != nil {
			t.Fatalf("MCP get decode(%s): %v", w.id, err)
		}
		if mcpOne.ID != w.id || mcpOne.Status != w.status || mcpOne.StartedAt != w.startedAt || mcpOne.FinishedAt != w.finishedAt {
			t.Errorf("MCP get(%s) = %+v, want %+v", w.id, mcpOne, w)
		}
	}

	// Service.Get nested Runs (the in-status window) projects the exact same starts.
	view, err := svc.Get(ctx, "nightly")
	if err != nil {
		t.Fatalf("svc.Get: %v", err)
	}
	if len(view.Runs) != 4 {
		t.Fatalf("Service.Runs len = %d, want 4", len(view.Runs))
	}
	for i := range 4 {
		if view.Runs[i].ID != want[i].id || view.Runs[i].Status != want[i].status ||
			view.Runs[i].StartedAt != want[i].startedAt || view.Runs[i].FinishedAt != want[i].finishedAt {
			t.Errorf("Service.Runs[%d] = %+v, want %+v", i, view.Runs[i], want[i])
		}
	}
}

// TestTriggerCronRunPureRefusalsMeetNoBillingGate pins the ordering jobs.Create
// already carries (#493): the served-release and already-active-run refusals
// are pure reads of the fetched cron job, so they refuse (409) on their own
// merits before — and without consulting — the billing gate a valid trigger
// meets. The valid control cell proves the same verb still meets the gate
// exactly once. ActionCapabilities' cron_run_now precondition mirrors this
// order (suspended, then no_successful_build, then billing).
func TestTriggerCronRunPureRefusalsMeetNoBillingGate(t *testing.T) {
	fixed := time.Date(2026, 12, 7, 12, 5, 0, 0, time.UTC)
	cronApp := func(mutate func(a *appv1alpha1.App)) *appv1alpha1.App {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "nightly",
				Namespace: "default",
				Labels: map[string]string{
					core.LabelTenant: "tea-billing",
					core.LabelAppID:  "srv-nightly",
				},
			},
			Spec: appv1alpha1.AppSpec{
				Type:     appv1alpha1.TypeCronJob,
				Repo:     "https://github.com/example/cron",
				Branch:   "main",
				Schedule: "*/5 * * * *",
			},
			Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, Image: "busybox:1.36"},
		}
		if mutate != nil {
			mutate(app)
		}
		return app
	}
	seed := func(t *testing.T, app *appv1alpha1.App) (*Service, *cronBillingGate, *cronPatchCountingClient) {
		t.Helper()
		svc, _ := newService(nil, app)
		cl := &cronPatchCountingClient{Client: svc.Client}
		svc.Client = cl
		gate := &cronBillingGate{err: core.ErrBillingEnforced}
		svc.Billing = gate
		svc.Clock = func() time.Time { return fixed }
		return svc, gate, cl
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-alice", Method: "session"})

	t.Run("no served release meets no billing gate", func(t *testing.T) {
		svc, gate, cl := seed(t, cronApp(nil))
		_, _, err := svc.TriggerCronRun(ctx, "nightly", true)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != CronErrorNoSuccessfulBuild {
			t.Fatalf("TriggerCronRun(unserved) under enforcement = %v, want %s", err, CronErrorNoSuccessfulBuild)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("unserved refusal consulted the billing gate: %v", gate.calls)
		}
		if cl.patches != 0 {
			t.Fatalf("unserved refusal wrote %d patches, want 0", cl.patches)
		}
	})

	t.Run("active run meets no billing gate", func(t *testing.T) {
		svc, gate, cl := seed(t, cronApp(func(a *appv1alpha1.App) {
			a.Status.ActiveRevision = "rev-1"
			a.Spec.RunAt = fixed.Add(-time.Minute).Format(time.RFC3339Nano)
		}))
		_, _, err := svc.TriggerCronRun(ctx, "nightly", false)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != CronErrorRunActive {
			t.Fatalf("TriggerCronRun(active run, cancelActive=false) under enforcement = %v, want %s", err, CronErrorRunActive)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("active-run refusal consulted the billing gate: %v", gate.calls)
		}
		if cl.patches != 0 {
			t.Fatalf("active-run refusal wrote %d patches, want 0", cl.patches)
		}
	})

	t.Run("valid trigger meets the billing gate once", func(t *testing.T) {
		svc, gate, cl := seed(t, cronApp(func(a *appv1alpha1.App) {
			a.Status.ActiveRevision = "rev-1"
		}))
		_, _, err := svc.TriggerCronRun(ctx, "nightly", true)
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("TriggerCronRun(valid) under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-billing" {
			t.Fatalf("billing gate calls = %v, want [tea-billing]", gate.calls)
		}
		if cl.patches != 0 {
			t.Fatalf("billing-refused trigger wrote %d patches, want 0", cl.patches)
		}
	})
}
