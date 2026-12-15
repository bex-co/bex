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
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/gorilla/websocket"
)

// w8/m138: HTTP request logs are a Pro-and-higher feature. On Hobby an explicit
// type=request is refused with the plan error; an all-types query keeps
// answering with the app lines.
func TestRequestLogsFollowThePlan(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-a"}
	lines := recentLines(map[string][]string{webInst: {"2026-07-05T00:00:01Z hello"}})

	for plan, refused := range map[string]bool{"hobby": true, "pro": false} {
		t.Run(plan, func(t *testing.T) {
			svc := newService(lines, app, podFor("web", webInst))
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })

			_, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeRequest}})
			if refused {
				if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: type: HTTP request logs require the Pro plan or higher; this workspace is on Hobby" {
					t.Fatalf("hobby: want the Pro-plan refusal, got %v", err)
				}
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode ||
					coded.Params["plan"] != "hobby" || coded.Params["feature"] != "requestLogs" || coded.Params["requiredPlan"] != "pro" || coded.Params["field"] != "type" {
					t.Fatalf("hobby: want PLAN_FEATURE_REQUIRED params, got %#v", coded)
				}
			} else if errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("pro: request logs must not be plan-refused: %v", err)
			}

			entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web"})
			if err != nil || len(entries) == 0 {
				t.Fatalf("%s: app lines must keep answering: %v (%d lines)", plan, err, len(entries))
			}
		})
	}
}

// w8/m138 t012: on Hobby an untyped (or type=all) store read must not select
// request streams, and label discovery must not offer request-only values.
// Before the fix lokiTypeMatcher returned the app+request union for an empty
// Types before consulting noRequest. Pro keeps the union byte-for-byte.
func TestHobbyAllTypesReadExcludesRequestStreams(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-a"}
	allTypes, err := NormalizeTypes([]string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		matcher    string
		types      []string
		statusCode []string
		method     []string
	}{
		"hobby": {matcher: `container="app"`, types: []string{"app", "build"}, statusCode: []string{}, method: []string{}},
		"pro":   {matcher: `container=~"app|"`, types: []string{"app", "build", "request"}, statusCode: []string{"200", "503"}, method: []string{"GET"}},
	}
	for plan, want := range cases {
		t.Run(plan, func(t *testing.T) {
			svc := newService(nil, app, podFor("web", webInst))
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
			var selector string
			svc.History = func(_ context.Context, ns string, q LogQuery) ([]LogEntry, error) {
				selector = lokiSelectorFor(ns, q)
				return nil, nil
			}
			svc.LabelValues = func(_ context.Context, _ string, label string, _ LogQuery) ([]string, error) {
				return map[string][]string{
					LabelType:       {"request", "app", "build"},
					LabelStatusCode: {"503", "200"},
					LabelMethod:     {"GET"},
				}[label], nil
			}
			ctx := context.Background()
			for _, q := range []LogQuery{{App: "web"}, {App: "web", Types: allTypes}} {
				selector = ""
				if _, err := svc.QueryLogs(ctx, q); err != nil {
					t.Fatalf("query: %v", err)
				}
				if !strings.Contains(selector, want.matcher) || (plan == "hobby" && strings.Contains(selector, "container=~")) {
					t.Fatalf("selector %s: want %s", selector, want.matcher)
				}
			}
			selector = ""
			if _, err := svc.Logs(ctx, "web", 10); err != nil || !strings.Contains(selector, want.matcher) {
				t.Fatalf("tail read selector %s (err %v): want %s", selector, err, want.matcher)
			}
			for label, wantValues := range map[string][]string{LabelType: want.types, LabelStatusCode: want.statusCode, LabelMethod: want.method} {
				got, err := svc.LogLabelValues(ctx, label, LogQuery{App: "web"})
				if err != nil || !slices.Equal(got, wantValues) {
					t.Fatalf("%s values = %v (err %v), want %v", label, got, err, wantValues)
				}
			}
		})
	}
}

// The matcher itself: an empty Types with noRequest is app-only.
func TestLokiTypeMatcherHonorsNoRequest(t *testing.T) {
	if got := lokiTypeMatcher(LogQuery{noRequest: true}); got != `container="app"` {
		t.Fatalf("hobby all-types matcher = %s", got)
	}
	if got := lokiTypeMatcher(LogQuery{}); got != `container=~"app|"` {
		t.Fatalf("pro all-types matcher = %s", got)
	}
	if got := lokiTypeMatcher(LogQuery{noRequest: true, Types: []string{LogTypeApp}}); got != `container="app"` {
		t.Fatalf("hobby app matcher = %s", got)
	}
}

// Static sites and Build Sources have no HTTP request producer, including on
// Hobby. Validation must still run before an eligible query can answer empty.
func TestRequestLogsValidateAndScopeBeforePlan(t *testing.T) {
	for _, kind := range []string{appv1alpha1.TypeStaticSite, appv1alpha1.TypeBuildSource} {
		t.Run(kind, func(t *testing.T) {
			app := sampleApp("resource")
			app.Spec.Type = kind
			app.Labels = map[string]string{core.LabelTenant: "tea-a"}
			resource := app.Name
			if kind == appv1alpha1.TypeBuildSource {
				resource = ids.New(ids.BuildSource)
				app = sampleBuildSourceCarrier("tea-a", resource, "builds", "")
			}
			svc := newService(nil, app)
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })

			q := LogQuery{App: resource, Types: []string{LogTypeRequest}}
			bad := q
			bad.TextMode = "unknown"
			for _, read := range []struct {
				name string
				run  func(context.Context, LogQuery) error
			}{
				{"list", func(ctx context.Context, q LogQuery) error {
					lines, err := svc.QueryLogs(ctx, q)
					if len(lines) != 0 {
						return fmt.Errorf("returned %d unexpected lines", len(lines))
					}
					return err
				}},
				{"labels", func(ctx context.Context, q LogQuery) error {
					values, err := svc.LogLabelValues(ctx, LabelHost, q)
					if len(values) != 0 {
						return fmt.Errorf("returned unexpected labels %v", values)
					}
					return err
				}},
				{"follow", func(ctx context.Context, q LogQuery) error {
					return svc.FollowLogs(ctx, q, func(LogEntry) error { return errors.New("unexpected request line") })
				}},
			} {
				t.Run(read.name, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
					defer cancel()
					if err := read.run(ctx, bad); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "unknown textMode") {
						t.Fatalf("invalid filters = %v, want textMode validation", err)
					}
					err := read.run(ctx, q)
					if read.name == "follow" {
						if !errors.Is(err, context.DeadlineExceeded) {
							t.Fatalf("follow = %v, want a quiet tail until timeout", err)
						}
					} else if err != nil {
						t.Fatalf("well-formed request = %v", err)
					}
				})
			}

			srv := revalidationTestServer(svc)
			defer srv.Close()
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/logs/subscribe?resource=" + resource + "&type=request"
			conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
			if err != nil {
				if resp != nil {
					defer resp.Body.Close()
					t.Fatalf("request-only tail status = %d, want %d: %v", resp.StatusCode, http.StatusSwitchingProtocols, err)
				}
				t.Fatal(err)
			}
			defer conn.Close()
		})
	}
}

// The project-scoped request-logs plan gate runs last, as a single-resource
// read's does: after the scope-size refusal and after the readable-resource
// filter. A caller who may view the project but cannot read its logs reads
// an empty scope (TestProjectViewNamesNothingTheCallerCannotRead) — on
// Hobby a Request Logs view must answer that empty scope, not the plan
// refusal — and a view past the resource cap answers the cap, on either
// project path (scopeProjectView and resolveLogScope). A readable Hobby
// Request Logs read still meets the gate (TestProjectRequestLogsFollowThePlan).
func TestProjectRequestLogsPlanGateRunsLast(t *testing.T) {
	hobbyCounting := func(svc *Service, calls *int) {
		svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
			*calls++
			return "hobby", nil
		})
	}
	viewerCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: "session"})

	t.Run("no readable resources answer empty", func(t *testing.T) {
		svc, _ := projectFixture()
		svc.Base.Workspace = homeWorkspaceOnly{}
		svc.Base.Authz = relationChecker{deny: core.RelCanViewLogs}
		var calls int
		hobbyCounting(svc, &calls)
		list, errs := runProjectQuery(t, svc, viewerCtx, `project:"prj-observed", type:"request"`)
		if errs != nil {
			t.Fatalf("no-access Hobby Request Logs = %v, want an empty scope", errs)
		}
		if rows := list["logs"].([]any); len(rows) != 0 {
			t.Fatalf("a caller without log access read %v", rows)
		}
		if rs := list["resources"].([]any); len(rs) != 0 {
			t.Fatalf("a caller without log access was told about %v", rs)
		}
		if calls != 0 {
			t.Fatalf("plan source consulted %d times for an empty scope, want 0", calls)
		}

		var scopeCalls int
		hobbyCounting(svc, &scopeCalls)
		q := LogQuery{Types: []string{LogTypeRequest}}
		resolved, err := svc.resolveLogScope(viewerCtx, savedsearch.ScopeRequest{Project: "prj-observed"}, &q, nil)
		if err != nil {
			t.Fatalf("resolveLogScope no-access = %v, want an empty scope", err)
		}
		if !resolved.Scoped || len(resolved.IDs) != 0 {
			t.Fatalf("resolveLogScope no-access = %+v, want a scoped empty result", resolved)
		}
		if scopeCalls != 0 {
			t.Fatalf("plan source consulted %d times for an empty scope, want 0", scopeCalls)
		}
	})

	t.Run("over the cap answers the cap", func(t *testing.T) {
		svc, project := projectFixture()
		var many []savedsearch.Resource
		for i := range maxLogResources + 1 {
			many = append(many, savedsearch.Resource{ID: fmt.Sprintf("srv-%03d", i), Name: "s", Type: "web_service"})
		}
		project.set(many...)
		var calls int
		hobbyCounting(svc, &calls)
		_, errs := runProjectQuery(t, svc, context.Background(), `project:"prj-observed", type:"request"`)
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "this view reads 101 resources, and one project log query reads at most 100") {
			t.Fatalf("over-cap Hobby Request Logs = %v, want the too-many-resources refusal", errs)
		}
		if calls != 0 {
			t.Fatalf("plan source consulted %d times for an over-cap view, want 0", calls)
		}
	})

	t.Run("readable Hobby scope still meets the gate", func(t *testing.T) {
		svc, _ := projectFixture()
		var calls int
		hobbyCounting(svc, &calls)
		q := LogQuery{Types: []string{LogTypeRequest}}
		_, err := svc.resolveLogScope(context.Background(), savedsearch.ScopeRequest{Project: "prj-observed"}, &q, nil)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode {
			t.Fatalf("readable Hobby Request Logs scope = %v, want PLAN_FEATURE_REQUIRED", err)
		}
		if calls == 0 {
			t.Fatal("plan source never consulted for a readable Hobby Request Logs scope")
		}
	})
}
