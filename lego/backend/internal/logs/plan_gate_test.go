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
	"net/http/httptest"
	"net/url"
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

// The scoped projections must judge the plan rule as the named read does
// (TestRequestLogsValidateAndScopeBeforePlan): type=request over a scope
// holding no resource that can produce request lines — a static site here —
// answers empty on Hobby, never the plan refusal; over a scope holding a web
// service it answers the plan refusal before any header.
func TestScopedRequestLogsPlanFollowsTheScope(t *testing.T) {
	staticOnly := savedsearch.Resource{ID: "srv-static", Name: "docs", Type: appv1alpha1.TypeStaticSite}

	resolveScoped := func(t *testing.T, svc *Service) error {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs?project=prj-observed&type=request", nil)
		scopeReq, q, err := parseLogParams(req)
		if err != nil {
			t.Fatal(err)
		}
		if scopeReq.Project == "" {
			t.Fatal("project read must resolve scoped")
		}
		resolved, err := svc.resolveLogScope(context.Background(), scopeReq, &q, nil)
		if scopeReq.Project != "" && err == nil && !resolved.Scoped {
			t.Fatal("project read must resolve scoped")
		}
		return err
	}
	resolveView := func(t *testing.T, svc *Service) error {
		t.Helper()
		v, err := newProjectView("prj-observed", "", nil, &LogQuery{Types: []string{LogTypeRequest}})
		if err != nil {
			t.Fatal(err)
		}
		_, resources, err := svc.resolveProjectView(context.Background(), v, nil)
		if err == nil && len(resources) != 0 {
			t.Fatalf("static-only Request Logs scope = %v, want empty", resources)
		}
		return err
	}

	for _, tc := range []struct {
		name      string
		resources []savedsearch.Resource
		refused   bool
	}{
		{"static only", []savedsearch.Resource{staticOnly}, false},
		{"web present", nil, true}, // nil keeps the fixture's web service
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, project := projectFixture()
			if tc.resources != nil {
				project.set(tc.resources...)
			}
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
			for _, read := range []struct {
				name string
				run  func(t *testing.T, svc *Service) error
			}{
				{"scoped resolve", resolveScoped},
				{"project view", resolveView},
			} {
				err := read.run(t, svc)
				if tc.refused {
					if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "HTTP request logs require the Pro plan") {
						t.Fatalf("%s = %v, want the plan refusal", read.name, err)
					}
				} else if err != nil {
					t.Fatalf("%s = %v, want no refusal over a request-less scope", read.name, err)
				}
			}
		})
	}
}

// A project-view tail asking for request lines by filter alone (statusCode,
// no type=request) meets the plan gate at admission on Hobby, as a named
// tail does (w32/102) — before any streaming header, not as a refusal frame
// after the upgrade.
func TestProjectSubscribeRequestFilterMeetsPlanGate(t *testing.T) {
	svc, _ := projectFixture()
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
	rec := subscribeProject(t, svc, url.Values{
		"project":    {"prj-observed"},
		"statusCode": {"200"},
	}, 200*time.Millisecond)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "HTTP request logs require the Pro plan") {
		t.Fatalf("project tail with a request filter => %d %s, want the 400 plan refusal", rec.Code, rec.Body.String())
	}
}
