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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w3/068: Render's MCP server ships run_cron_job and cancel_cron_job_run
// (render-mcp-server #268). An agent written to it calls run_cron_job with
// cancelActiveRun and cancel_cron_job_run with only a serviceId; bex's tools
// of the same names take that contract, on the service verbs REST's
// POST/DELETE /v1/cron-jobs/{id}/runs use.

var cronMCPNow = time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC)

// cronMCPService is a cron job whose newest run (nightly-run-live) is in
// progress, with a fixed clock and a patch counter.
func cronMCPService(app *appv1alpha1.App) (*Service, *cronPatchCountingClient) {
	svc, _ := newService(nil, app)
	cl := &cronPatchCountingClient{Client: svc.Client}
	svc.Client = cl
	svc.Clock = func() time.Time { return cronMCPNow }
	return svc, cl
}

func TestRenderMCPRunCronJobHonorsCancelActiveRun(t *testing.T) {
	liveID := ids.Derive(ids.CronRun, "nightly-run-live")
	newID := ids.Derive(ids.CronRun, appv1alpha1.ManualCronRunJobName("nightly", cronMCPNow.Format(time.RFC3339Nano)))

	t.Run("refuses while a run is in progress", func(t *testing.T) {
		svc, cl := cronMCPService(cronWithRuns("nightly"))
		res := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly"})
		text := mcpResultText(res)
		if !res.IsError || !strings.Contains(text, CronErrorRunActive) || !strings.Contains(text, liveID) || !strings.Contains(text, "cancelActiveRun") {
			t.Fatalf("run_cron_job over an active run = %q (isError %v), want %s naming %s and cancelActiveRun", text, res.IsError, CronErrorRunActive, liveID)
		}
		app := getApp(t, cl, "nightly")
		if cl.patches != 0 || app.Spec.RunAt != "" || app.Spec.CancelRun != nil {
			t.Fatalf("refused run wrote intent: %d patches, runAt %q, cancelRun %+v", cl.patches, app.Spec.RunAt, app.Spec.CancelRun)
		}
	})

	t.Run("cancelActiveRun replaces it as REST's POST does", func(t *testing.T) {
		svc, cl := cronMCPService(cronWithRuns("nightly"))
		res := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly", "cancelActiveRun": true})
		rendertest.AssertRenderMCPResult(t, "run_cron_job", res)
		out := decodeMap(t, []byte(mcpResultText(res)))
		run, _ := out["run"].(map[string]any)
		canceled, _ := out["canceledRun"].(map[string]any)
		if run["id"] != newID || run["status"] != "pending" {
			t.Fatalf("run = %v, want %s pending", run, newID)
		}
		if canceled["id"] != liveID || canceled["startedAt"] != "2026-07-14T12:03:00Z" {
			t.Fatalf("canceledRun = %v, want %s started 2026-07-14T12:03:00Z", canceled, liveID)
		}
		mcpIntent := getApp(t, cl, "nightly").Spec

		rest, restCl := cronMCPService(cronWithRuns("nightly"))
		mux := http.NewServeMux()
		rest.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/cron-jobs/nightly/runs", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), newID) {
			t.Fatalf("REST trigger status=%d body=%s, want the same run %s", rec.Code, rec.Body.String(), newID)
		}
		restIntent := getApp(t, restCl, "nightly").Spec
		if mcpIntent.RunAt != restIntent.RunAt || mcpIntent.CancelRun == nil || restIntent.CancelRun == nil || *mcpIntent.CancelRun != *restIntent.CancelRun {
			t.Fatalf("MCP intent runAt %q cancel %+v, REST runAt %q cancel %+v", mcpIntent.RunAt, mcpIntent.CancelRun, restIntent.RunAt, restIntent.CancelRun)
		}
	})

	t.Run("no run in progress runs without the flag", func(t *testing.T) {
		svc, cl := cronMCPService(cronApp("nightly"))
		res := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly"})
		rendertest.AssertRenderMCPResult(t, "run_cron_job", res)
		out := decodeMap(t, []byte(mcpResultText(res)))
		if run, _ := out["run"].(map[string]any); run["id"] != newID {
			t.Fatalf("run = %v, want %s", out, newID)
		}
		if _, ok := out["canceledRun"]; ok {
			t.Fatalf("canceledRun = %v with no run in progress", out["canceledRun"])
		}
		if app := getApp(t, cl, "nightly"); app.Spec.CancelRun != nil {
			t.Fatalf("cancel intent %+v with no run in progress", app.Spec.CancelRun)
		}
	})

	t.Run("refuses unserved repo, build-source, and image cron jobs", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			edit func(*appv1alpha1.App)
		}{
			{"repo", func(a *appv1alpha1.App) { a.Spec.Image = ""; a.Spec.Repo = "https://github.com/example/cron" }},
			{"build_source", func(a *appv1alpha1.App) {
				a.Spec.Image = ""
				a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "carrier"}
			}},
			{"image", func(a *appv1alpha1.App) { a.Spec.Image = "docker.io/library/busybox:1.36" }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := cronApp("nightly")
				app.Status = appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding}
				tc.edit(app)
				svc, cl := cronMCPService(app)
				res := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly", "cancelActiveRun": true})
				text := mcpResultText(res)
				if !res.IsError || !strings.Contains(text, CronErrorNoSuccessfulBuild) {
					t.Fatalf("run_cron_job on unserved %s = %q (isError %v), want %s", tc.name, text, res.IsError, CronErrorNoSuccessfulBuild)
				}
				if got := getApp(t, cl, "nightly"); cl.patches != 0 || got.Spec.RunAt != "" || got.Spec.CancelRun != nil {
					t.Fatalf("unserved %s wrote intent: %d patches, runAt=%q, cancelRun=%+v", tc.name, cl.patches, got.Spec.RunAt, got.Spec.CancelRun)
				}
			})
		}
	})
}

func TestRenderMCPCancelCronJobRunCancelsTheRunInProgress(t *testing.T) {
	liveID := ids.Derive(ids.CronRun, "nightly-run-live")

	t.Run("serviceId alone cancels the active run as REST's DELETE does", func(t *testing.T) {
		svc, cl := cronMCPService(cronWithRuns("nightly"))
		res := callMCPTool(t, svc, "cancel_cron_job_run", map[string]any{"serviceId": "nightly"})
		rendertest.AssertRenderMCPResult(t, "cancel_cron_job_run", res)
		out := decodeMap(t, []byte(mcpResultText(res)))
		run, _ := out["run"].(map[string]any)
		if out["serviceId"] != "nightly" || out["canceled"] != true || run["id"] != liveID || run["status"] != "canceled" {
			t.Fatalf("cancel_cron_job_run = %v, want Render's {serviceId, canceled: true} and run %s canceled", out, liveID)
		}
		mcpIntent := getApp(t, cl, "nightly").Spec.CancelRun

		rest, restCl := cronMCPService(cronWithRuns("nightly"))
		mux := http.NewServeMux()
		rest.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/cron-jobs/nightly/runs", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("REST cancel status=%d body=%s", rec.Code, rec.Body.String())
		}
		restIntent := getApp(t, restCl, "nightly").Spec.CancelRun
		if mcpIntent == nil || restIntent == nil || mcpIntent.Name != "nightly-run-live" || *mcpIntent != *restIntent {
			t.Fatalf("MCP cancel intent %+v, REST %+v, want both on nightly-run-live", mcpIntent, restIntent)
		}
	})

	t.Run("rapid run_cron_job(cancelActiveRun) then cancel_cron_job_run preserves both cancellations", func(t *testing.T) {
		svc, cl := cronMCPService(cronWithRuns("nightly"))
		now := cronMCPNow
		svc.Clock = func() time.Time { return now }

		res1 := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly", "cancelActiveRun": true})
		rendertest.AssertRenderMCPResult(t, "run_cron_job", res1)
		out1 := decodeMap(t, []byte(mcpResultText(res1)))
		m1ID := out1["run"].(map[string]any)["id"].(string)
		if out1["canceledRun"].(map[string]any)["id"] != liveID {
			t.Fatalf("canceledRun = %v, want %s", out1["canceledRun"], liveID)
		}

		now = now.Add(200 * time.Millisecond)
		res2 := callMCPTool(t, svc, "cancel_cron_job_run", map[string]any{"serviceId": "nightly"})
		rendertest.AssertRenderMCPResult(t, "cancel_cron_job_run", res2)
		out2 := decodeMap(t, []byte(mcpResultText(res2)))
		if out2["run"].(map[string]any)["id"] != m1ID || out2["run"].(map[string]any)["status"] != "canceled" {
			t.Fatalf("cancel_cron_job_run = %v, want M1 (%s) canceled", out2, m1ID)
		}

		app := getApp(t, cl, "nightly")
		if len(app.Spec.CancelRuns) != 2 || app.Spec.CancelRuns[0].Name != "nightly-run-live" || app.Spec.CancelRuns[1].Name != appv1alpha1.ManualCronRunJobName("nightly", cronMCPNow.Format(time.RFC3339Nano)) {
			t.Fatalf("spec.cancelRuns = %+v, want [S, M1]", app.Spec.CancelRuns)
		}

		// With both S and M1 canceled, a fresh run_cron_job without cancelActiveRun
		// succeeds without falsely reporting S as still active.
		now = now.Add(200 * time.Millisecond)
		res3 := callMCPTool(t, svc, "run_cron_job", map[string]any{"serviceId": "nightly"})
		if res3.IsError {
			t.Fatalf("run_cron_job after M1 canceled unexpectedly failed: %s", mcpResultText(res3))
		}
		out3 := decodeMap(t, []byte(mcpResultText(res3)))
		if _, hasCanceled := out3["canceledRun"]; hasCanceled {
			t.Fatalf("run_cron_job after M1 canceled reported unexpected canceledRun: %v", out3["canceledRun"])
		}
	})

	t.Run("no run in progress is REST's conflict", func(t *testing.T) {
		svc, cl := cronMCPService(cronApp("nightly"))
		res := callMCPTool(t, svc, "cancel_cron_job_run", map[string]any{"serviceId": "nightly"})
		if text := mcpResultText(res); !res.IsError || !strings.Contains(text, "no active run") {
			t.Fatalf("cancel with no run in progress = %q (isError %v), want the conflict", text, res.IsError)
		}
		if cl.patches != 0 {
			t.Fatalf("cancel with no run in progress used %d patches", cl.patches)
		}
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/cron-jobs/nightly/runs", nil))
		if rec.Code != http.StatusConflict {
			t.Fatalf("REST cancel with no run in progress status=%d, want 409", rec.Code)
		}
	})
}

// w34-routine/619: a caller whose variable is empty sends runId "". Read as
// left out, it stopped the run at work instead of the waiting one it meant.
// GraphQL requires a runId, and a blank one names no run there.
func TestCancelCronJobRunRefusesABlankRunID(t *testing.T) {
	for _, blank := range []string{"", "   "} {
		for surface, cancel := range map[string]func(svc *Service) string{
			"MCP": func(svc *Service) string {
				res := callMCPTool(t, svc, "cancel_cron_job_run", map[string]any{"serviceId": "nightly", "runId": blank})
				if !res.IsError {
					return ""
				}
				return mcpResultText(res)
			},
			"GraphQL": func(svc *Service) string {
				res := graphql.Do(graphql.Params{Schema: gqlSchema(t, svc), Context: context.Background(),
					RequestString: `mutation { cancelCronJobRun(serviceId: "nightly", runId: "` + blank + `") { id } }`})
				if len(res.Errors) == 0 {
					return ""
				}
				return res.Errors[0].Message
			},
		} {
			t.Run(surface+"/"+blank, func(t *testing.T) {
				want := map[string]string{
					"MCP":     "runId must name the run to cancel; leave it out to cancel the run in progress",
					"GraphQL": "was not found",
				}[surface]
				svc, cl := cronMCPService(cronWithRuns("nightly"))
				if text := cancel(svc); !strings.Contains(text, want) {
					t.Errorf("runId %q = %q, want %q", blank, text, want)
				}
				if app := getApp(t, cl, "nightly"); cl.patches != 0 || app.Spec.CancelRun != nil {
					t.Errorf("a refused cancel wrote intent: %d patches, cancelRun %+v", cl.patches, app.Spec.CancelRun)
				}
			})
		}
	}
}

// TestRenderMCPCronJobNonCronAndSuspendedRefusals pins w9/m801 (w31/519):
// both run_cron_job and cancel_cron_job_run (with and without runId) answer
// pinned render-mcp-server's exact bare getCronJob guidance sentences on
// non-cron services and suspended cron jobs post-authz, while nonexistent and
// unauthorized IDs return NOT_FOUND / FORBIDDEN and REST/GraphQL stay intact.
func TestRenderMCPCronJobNonCronAndSuspendedRefusals(t *testing.T) {
	t.Run("non-cron service types return bare Render guidance on both tools", func(t *testing.T) {
		for _, tc := range []struct {
			name, id, specType, wantType string
		}{
			{"web", "srv-web", appv1alpha1.TypeWebService, "web_service"},
			{"static", "srv-static", appv1alpha1.TypeStaticSite, "static_site"},
			{"private", "srv-priv", appv1alpha1.TypePrivateService, "private_service"},
			{"worker", "srv-work", appv1alpha1.TypeBackgroundWorker, "background_worker"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := managedApp(tc.name, tc.id)
				app.Spec.Type = tc.specType
				svc, _ := newService(nil, app)
				want := "service " + tc.id + " is a " + tc.wantType + ", not a cron job. Cron job runs only apply to cron jobs; use trigger_deploy to redeploy other service types"
				for _, call := range []struct {
					tool string
					args map[string]any
				}{
					{"run_cron_job", map[string]any{"serviceId": tc.id}},
					{"cancel_cron_job_run", map[string]any{"serviceId": tc.id}},
					{"cancel_cron_job_run", map[string]any{"serviceId": tc.id, "runId": "crr-00000000000000000000"}},
					{"list_cron_job_runs", map[string]any{"serviceId": tc.id}},
					{"get_cron_job_run", map[string]any{"serviceId": tc.id, "runId": "crr-00000000000000000000"}},
				} {
					got := callAppsMCPError(t, svc, call.tool, call.args)
					if got != want {
						t.Errorf("%s(%v) = %q, want %q", call.tool, call.args, got, want)
					}
				}
				// REST and GraphQL controls stay unchanged.
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/cron-jobs/"+tc.id+"/runs", nil))
				if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "trigger_deploy") {
					t.Errorf("REST DELETE = %d %s, want 404 without MCP guidance", rec.Code, rec.Body.String())
				}
				rec = httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/cron-jobs/"+tc.id+"/runs", nil))
				if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "trigger_deploy") {
					t.Errorf("REST POST = %d %s, want 400 without MCP guidance", rec.Code, rec.Body.String())
				}
				schema, err := graphql.NewSchema(graphql.SchemaConfig{
					Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
					Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
				})
				if err != nil {
					t.Fatal(err)
				}
				gqlRes := graphql.Do(graphql.Params{
					Schema:        schema,
					Context:       context.Background(),
					RequestString: `mutation { runCronJob(id:"` + tc.id + `") { id } }`,
				})
				if len(gqlRes.Errors) != 1 || strings.Contains(gqlRes.Errors[0].Message, "trigger_deploy") {
					t.Errorf("GraphQL runCronJob = %v, want non-cron error without MCP guidance", gqlRes.Errors)
				}
				for query, want := range map[string]string{
					`{ cronJobRuns(serviceId:"` + tc.id + `") { id } }`:                                  "cron job not found",
					`{ cronJobRun(serviceId:"` + tc.id + `", runId:"crr-00000000000000000000") { id } }`: `cron run "crr-00000000000000000000" was not found`,
				} {
					res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
					if len(res.Errors) != 1 || res.Errors[0].Message != want {
						t.Errorf("GraphQL %s = %v, want %q", query, res.Errors, want)
					}
				}
			})
		}
	})

	t.Run("suspended cron job returns bare Render guidance on both tools", func(t *testing.T) {
		app := cronWithRuns("nightly")
		app.Labels = map[string]string{core.LabelAppID: "srv-nightly"}
		app.Spec.Suspended = true
		svc, _ := newService(nil, app)
		want := "cron job srv-nightly is suspended and cannot run. Resume it first: with resume_service if this server offers that tool, otherwise in the bex Dashboard"
		for _, call := range []struct {
			tool string
			args map[string]any
		}{
			{"run_cron_job", map[string]any{"serviceId": "srv-nightly"}},
			{"cancel_cron_job_run", map[string]any{"serviceId": "srv-nightly"}},
			{"cancel_cron_job_run", map[string]any{"serviceId": "srv-nightly", "runId": "crr-00000000000000000000"}},
		} {
			got := callAppsMCPError(t, svc, call.tool, call.args)
			if got != want {
				t.Errorf("%s(%v) = %q, want %q", call.tool, call.args, got, want)
			}
		}
		// Its past runs still read.
		if res := callMCPTool(t, svc, "list_cron_job_runs", map[string]any{"serviceId": "srv-nightly"}); res.IsError || !strings.Contains(mcpResultText(res), `"cronJobRuns":[{`) {
			t.Errorf("list_cron_job_runs of a suspended cron job = %s, want its runs", mcpResultText(res))
		}
	})

	t.Run("nonexistent and unauthorized services never leak type or suspension state", func(t *testing.T) {
		web := managedApp("web", "srv-web")
		svc, _ := newService(nil, web)
		// Render's two tools relay its 404 (w6/526); bex's own say it their way.
		const relayed, own = "received response code 404: not found: service: srv-missing", "NOT_FOUND: service not found"
		for _, call := range []struct {
			tool string
			args map[string]any
			want string
		}{
			{"run_cron_job", map[string]any{"serviceId": "srv-missing"}, relayed},
			{"cancel_cron_job_run", map[string]any{"serviceId": "srv-missing"}, relayed},
			{"cancel_cron_job_run", map[string]any{"serviceId": "srv-missing", "runId": "crr-00000000000000000000"}, relayed},
			{"list_cron_job_runs", map[string]any{"serviceId": "srv-missing"}, own},
			{"get_cron_job_run", map[string]any{"serviceId": "srv-missing", "runId": "crr-00000000000000000000"}, own},
		} {
			if got := callAppsMCPError(t, svc, call.tool, call.args); got != call.want {
				t.Errorf("%s(missing) = %q, want %q", call.tool, got, call.want)
			}
		}

		// Denied caller targeting an existing web service gets FORBIDDEN, not type guidance.
		svc.Authz = &relationChecker{allow: map[string]bool{core.RelCanView: true}}
		ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: "session"}), "tea-a")
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		a, b := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		for _, tool := range []string{"run_cron_job", "cancel_cron_job_run", "list_cron_job_runs", "get_cron_job_run"} {
			args := map[string]any{"serviceId": "srv-web"}
			if tool == "get_cron_job_run" {
				args["runId"] = "crr-00000000000000000000"
			}
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Fatalf("%s: %v", tool, err)
			}
			text := mcpResultText(res)
			if !res.IsError || !strings.Contains(text, "FORBIDDEN") || strings.Contains(text, "web_service") {
				t.Errorf("%s(viewer on web) = isError=%v %q, want FORBIDDEN without leaking type", tool, res.IsError, text)
			}
		}
	})
}
