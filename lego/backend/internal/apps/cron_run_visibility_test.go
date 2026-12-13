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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type countingCronRunActors struct {
	fakeCronRunActors
	readCalls int
}

func (c *countingCronRunActors) CronRunActors(ctx context.Context, appID string, runIDs []string) (map[string]store.CronRunActor, error) {
	c.readCalls++
	return c.fakeCronRunActors.CronRunActors(ctx, appID, runIDs)
}

type countingEmails struct {
	emails map[string]string
	calls  int
}

func (c *countingEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	c.calls++
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := c.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

type countingRelationChecker struct {
	allowed map[string]bool
	errOn   string
	counts  map[string]int
}

func (c *countingRelationChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	if c.counts == nil {
		c.counts = map[string]int{}
	}
	c.counts[relation]++
	if c.errOn == relation {
		return false, errors.New("openfga unavailable")
	}
	return c.allowed[relation], nil
}

func appsMCPClientWithCtx(t *testing.T, svc *Service, ctx context.Context) (func(string, map[string]any) any, func()) {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	call := func(name string, args map[string]any) any {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v isErr=%v", name, err, res.IsError)
		}
		var out any
		if res.StructuredContent != nil {
			b, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(b, &out)
			return out
		}
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				_ = json.Unmarshal([]byte(tc.Text), &out)
				return out
			}
		}
		return out
	}
	return call, func() { _ = cs.Close() }
}

// TestServiceReadsGateCronRunsOnViewActivity proves Billing (RelCanView only)
// receives catalog metadata without Runs, LastSuccessfulRunAt, or email lookups
// across Service.{Get,List}, REST, GraphQL, and MCP, while Viewer/Developer/Admin
// continue receiving full run history and actors (w33/m1049 t001).
func TestServiceReadsGateCronRunsOnViewActivity(t *testing.T) {
	makeCron := func(name, appID string) *appv1alpha1.App {
		a := cronWithRuns(name)
		a.Labels = map[string]string{
			store.LabelAppID: appID,
			core.LabelTenant: "tea-1",
		}
		a.Status.LastSuccessfulRunAt = "2026-07-14T12:02:10Z"
		return a
	}
	durableOnly := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "durable-only",
			Namespace: "default",
			Labels:    map[string]string{store.LabelAppID: "srv-durable", core.LabelTenant: "tea-1"},
		},
		Spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox", Schedule: "0 * * * *"},
		Status: appv1alpha1.AppStatus{LastSuccessfulRunAt: "2026-07-10T01:00:00Z"},
	}

	canceledID := ids.Derive(ids.CronRun, "nightly-run-canceled")

	cases := []struct {
		name         string
		checker      func() *countingRelationChecker
		wantActivity bool
	}{
		{
			name: "billing lacks activity",
			checker: func() *countingRelationChecker {
				return &countingRelationChecker{allowed: map[string]bool{core.RelCanView: true}}
			},
			wantActivity: false,
		},
		{
			name: "activity check unavailable fails closed",
			checker: func() *countingRelationChecker {
				return &countingRelationChecker{allowed: map[string]bool{core.RelCanView: true}, errOn: core.RelCanViewActivity}
			},
			wantActivity: false,
		},
		{
			name: "viewer holds activity",
			checker: func() *countingRelationChecker {
				return &countingRelationChecker{allowed: map[string]bool{core.RelCanView: true, core.RelCanViewActivity: true}}
			},
			wantActivity: true,
		},
		{
			name: "admin holds activity",
			checker: func() *countingRelationChecker {
				return &countingRelationChecker{allowed: map[string]bool{
					core.RelCanView: true, core.RelCanViewActivity: true, core.RelCanOperate: true, core.RelCanCreate: true, core.RelCanManage: true,
				}}
			},
			wantActivity: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chk := tc.checker()
			svc, _ := newService(nil, makeCron("nightly", "srv-nightly"), makeCron("hourly", "srv-hourly"), durableOnly)
			svc.Authz = chk
			actors := &countingCronRunActors{fakeCronRunActors: fakeCronRunActors{rows: map[string]store.CronRunActor{
				"srv-nightly/" + canceledID: {TriggeredBy: "id-alice", CanceledBy: "id-bob"},
			}}}
			emails := &countingEmails{emails: map[string]string{"id-alice": "alice@example.com", "id-bob": "bob@example.com"}}
			svc.CronRunActors = actors
			svc.ActorEmails = emails
			svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC) }
			ctx := asUser(context.Background(), "id-caller")

			// Service.List: memoizes RelCanViewActivity once per workspace across all 3 cron jobs.
			views, err := svc.List(ctx, "")
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if len(views) != 3 {
				t.Fatalf("List len = %d, want 3", len(views))
			}
			if got := chk.counts[core.RelCanViewActivity]; got != 1 {
				t.Errorf("List checked RelCanViewActivity %d times for 3 cron jobs in one workspace, want 1", got)
			}
			for _, v := range views {
				if tc.wantActivity {
					if v.LastSuccessfulRunAt == "" {
						t.Errorf("List %s: LastSuccessfulRunAt empty, want populated", v.Name)
					}
					if v.Name != "durable-only" && len(v.Runs) == 0 {
						t.Errorf("List %s: Runs empty, want populated", v.Name)
					}
				} else {
					if v.Runs != nil || v.LastSuccessfulRunAt != "" {
						t.Errorf("List %s: Runs=%v LastSuccessfulRunAt=%q, want nil and empty", v.Name, v.Runs, v.LastSuccessfulRunAt)
					}
					if v.Schedule == "" {
						t.Errorf("List %s: catalog metadata Schedule missing", v.Name)
					}
				}
			}

			// Service.Get
			got, err := svc.Get(ctx, "nightly")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if tc.wantActivity {
				if len(got.Runs) != 4 || got.LastSuccessfulRunAt != "2026-07-14T12:02:10Z" {
					t.Fatalf("Get = %d runs / %q, want 4 runs and timestamp", len(got.Runs), got.LastSuccessfulRunAt)
				}
				foundActor := slices.ContainsFunc(got.Runs, func(r CronRunView) bool {
					return r.ID == canceledID && r.TriggeredBy == "alice@example.com" && r.CanceledBy == "bob@example.com"
				})
				if !foundActor {
					t.Errorf("Get runs = %+v, want alice/bob actors on %s", got.Runs, canceledID)
				}
			} else {
				if got.Runs != nil || got.LastSuccessfulRunAt != "" {
					t.Errorf("Get = Runs %+v LastSuccessfulRunAt %q, want nil and empty", got.Runs, got.LastSuccessfulRunAt)
				}
				if actors.readCalls != 0 || emails.calls != 0 {
					t.Errorf("Billing Get triggered actor lookups: CronRunActors=%d LookupEmails=%d, want 0", actors.readCalls, emails.calls)
				}
			}

			// REST GET /v1/services/{id} and GET /v1/services
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/nightly", nil).WithContext(ctx))
			if rec.Code != http.StatusOK {
				t.Fatalf("REST GET /v1/services/nightly = %d %s", rec.Code, rec.Body)
			}
			var restSvc map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &restSvc); err != nil {
				t.Fatal(err)
			}
			details, _ := restSvc["serviceDetails"].(map[string]any)
			if tc.wantActivity {
				if _, ok := restSvc["runs"]; !ok {
					t.Errorf("REST get_service missing runs: %v", restSvc)
				}
				if details["lastSuccessfulRunAt"] != "2026-07-14T12:02:10Z" {
					t.Errorf("REST serviceDetails.lastSuccessfulRunAt = %v", details["lastSuccessfulRunAt"])
				}
			} else {
				if _, has := restSvc["runs"]; has {
					t.Errorf("REST get_service leaked runs to Billing: %v", restSvc["runs"])
				}
				if _, has := restSvc["lastSuccessfulRunAt"]; has {
					t.Errorf("REST get_service leaked top-level lastSuccessfulRunAt to Billing: %v", restSvc["lastSuccessfulRunAt"])
				}
				if _, has := details["lastSuccessfulRunAt"]; has {
					t.Errorf("REST get_service leaked serviceDetails.lastSuccessfulRunAt to Billing: %v", details["lastSuccessfulRunAt"])
				}
			}
			listRec := httptest.NewRecorder()
			mux.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/v1/services", nil).WithContext(ctx))
			if listRec.Code != http.StatusOK {
				t.Fatalf("REST GET /v1/services = %d %s", listRec.Code, listRec.Body)
			}
			var restList []map[string]any
			if err := json.Unmarshal(listRec.Body.Bytes(), &restList); err != nil {
				t.Fatal(err)
			}
			for _, wrapper := range restList {
				item, _ := wrapper["service"].(map[string]any)
				d, _ := item["serviceDetails"].(map[string]any)
				if !tc.wantActivity {
					if _, has := item["runs"]; has {
						t.Errorf("REST GET /v1/services leaked runs: %v", item)
					}
					if _, has := item["lastSuccessfulRunAt"]; has {
						t.Errorf("REST GET /v1/services leaked lastSuccessfulRunAt: %v", item)
					}
					if _, has := d["lastSuccessfulRunAt"]; has {
						t.Errorf("REST GET /v1/services leaked serviceDetails.lastSuccessfulRunAt: %v", item)
					}
				}
			}

			// GraphQL service & services
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{
				Schema:  schema,
				Context: ctx,
				RequestString: `{
					service(id: "nightly") { name lastSuccessfulRunAt runs { id triggeredBy canceledBy } }
					services { name lastSuccessfulRunAt runs { id } }
				}`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
			gqlData := res.Data.(map[string]any)
			gqlSvc := gqlData["service"].(map[string]any)
			if tc.wantActivity {
				if gqlSvc["lastSuccessfulRunAt"] != "2026-07-14T12:02:10Z" || len(gqlSvc["runs"].([]any)) != 4 {
					t.Errorf("GraphQL service = %v, want runs and lastSuccessfulRunAt", gqlSvc)
				}
			} else {
				if gqlSvc["lastSuccessfulRunAt"] != "" || len(gqlSvc["runs"].([]any)) != 0 {
					t.Errorf("GraphQL service leaked activity: %v", gqlSvc)
				}
				for _, raw := range gqlData["services"].([]any) {
					item := raw.(map[string]any)
					if item["lastSuccessfulRunAt"] != "" || len(item["runs"].([]any)) != 0 {
						t.Errorf("GraphQL services leaked activity: %v", item)
					}
				}
			}

			// MCP get_service & list_services
			callMCP, cleanup := appsMCPClientWithCtx(t, svc, ctx)
			defer cleanup()
			mcpSvc, _ := callMCP("get_service", map[string]any{"serviceId": "nightly"}).(map[string]any)
			mcpDetails, _ := mcpSvc["serviceDetails"].(map[string]any)
			if tc.wantActivity {
				if _, ok := mcpSvc["runs"]; !ok || mcpDetails["lastSuccessfulRunAt"] != "2026-07-14T12:02:10Z" {
					t.Errorf("MCP get_service = %v, want runs and lastSuccessfulRunAt", mcpSvc)
				}
			} else {
				if _, has := mcpSvc["runs"]; has {
					t.Errorf("MCP get_service leaked runs: %v", mcpSvc["runs"])
				}
				if _, has := mcpSvc["lastSuccessfulRunAt"]; has {
					t.Errorf("MCP get_service leaked lastSuccessfulRunAt: %v", mcpSvc["lastSuccessfulRunAt"])
				}
				if _, has := mcpDetails["lastSuccessfulRunAt"]; has {
					t.Errorf("MCP get_service leaked serviceDetails.lastSuccessfulRunAt: %v", mcpDetails["lastSuccessfulRunAt"])
				}
				mcpList, _ := callMCP("list_services", map[string]any{}).([]any)
				if len(mcpList) != 3 {
					t.Fatalf("MCP list_services len = %d, want 3", len(mcpList))
				}
				for _, raw := range mcpList {
					item, _ := raw.(map[string]any)
					if _, has := item["runs"]; has {
						t.Errorf("MCP list_services leaked runs: %v", item)
					}
					if _, has := item["lastSuccessfulRunAt"]; has {
						t.Errorf("MCP list_services leaked lastSuccessfulRunAt: %v", item)
					}
					if d, _ := item["serviceDetails"].(map[string]any); d["lastSuccessfulRunAt"] != nil {
						t.Errorf("MCP list_services leaked serviceDetails.lastSuccessfulRunAt: %v", item)
					}
				}
			}

			if !tc.wantActivity && (actors.readCalls != 0 || emails.calls != 0) {
				t.Errorf("Billing across all surfaces triggered actor lookups: CronRunActors=%d LookupEmails=%d, want 0", actors.readCalls, emails.calls)
			}
		})
	}
}

// TestCronRunActorsGateOnKeyWorkspaceMembers proves withCronRunActors withholds
// workspace member emails (triggeredBy, canceledBy) with zero CronRunActors or
// LookupEmails calls for scoped keys lacking core.KeyWorkspaceMembers (and on
// grant-resolution errors), across all five cron-run verbs and REST/GraphQL/MCP,
// while keys with workspaces:read, All keys, and human sessions still resolve
// emails (w33/m1049 t002).
func TestCronRunActorsGateOnKeyWorkspaceMembers(t *testing.T) {
	canceledID := ids.Derive(ids.CronRun, "nightly-run-canceled")
	liveID := ids.Derive(ids.CronRun, "nightly-run-live")
	apiKeyCtx := func() context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2,
		})
	}

	cases := []struct {
		name         string
		ctx          context.Context
		grants       core.KeyGrantResolver
		wantActors   bool
		testTriggers bool
	}{
		{
			name:         "scoped services:read only",
			ctx:          apiKeyCtx(),
			grants:       staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read"})},
			wantActors:   false,
			testTriggers: false,
		},
		{
			name:         "scoped services:read_write without workspaces:read",
			ctx:          apiKeyCtx(),
			grants:       staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read_write"})},
			wantActors:   false,
			testTriggers: true,
		},
		{
			name: "grant lookup error fails closed",
			ctx:  apiKeyCtx(),
			grants: keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrant{}, errors.New("grant store down")
			}),
			wantActors:   false,
			testTriggers: true,
		},
		{
			name:         "scoped services:read_write with workspaces:read",
			ctx:          apiKeyCtx(),
			grants:       staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read_write", "workspaces:read"})},
			wantActors:   true,
			testTriggers: true,
		},
		{
			name:         "All API key",
			ctx:          apiKeyCtx(),
			grants:       staticKeyGrants{grant: core.AllKeyGrant()},
			wantActors:   true,
			testTriggers: true,
		},
		{
			name:         "human session",
			ctx:          asUser(context.Background(), "id-alice"),
			grants:       staticKeyGrants{grant: core.KeyGrantFromEntries([]string{"services:read"})},
			wantActors:   true,
			testTriggers: true,
		},
	}

	setup := func(t *testing.T, grants core.KeyGrantResolver) (*Service, *countingCronRunActors, *countingEmails) {
		t.Helper()
		app := cronWithRuns("nightly")
		app.Labels = map[string]string{store.LabelAppID: "srv-nightly", core.LabelTenant: "tea-1"}
		svc, _ := newService(nil, app)
		actors := &countingCronRunActors{fakeCronRunActors: fakeCronRunActors{rows: map[string]store.CronRunActor{
			"srv-nightly/" + canceledID: {TriggeredBy: "id-alice", CanceledBy: "id-bob"},
		}}}
		emails := &countingEmails{emails: map[string]string{"id-alice": "alice@example.com", "id-bob": "bob@example.com"}}
		svc.CronRunActors = actors
		svc.ActorEmails = emails
		svc.KeyGrants = grants
		svc.KeyCreators = coretest.KeyCreators{"key-1": "id-alice"}
		svc.Clock = func() time.Time { return time.Date(2026, 7, 14, 12, 5, 0, 0, time.UTC) }
		return svc, actors, emails
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, actors, emails := setup(t, tc.grants)

			// 1. Read verbs: Get, ListCronRuns, GetCronRun
			gotSvc, err := svc.Get(tc.ctx, "nightly")
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			gotList, err := svc.ListCronRuns(tc.ctx, "nightly", "", 0)
			if err != nil {
				t.Fatalf("ListCronRuns: %v", err)
			}
			gotRun, err := svc.GetCronRun(tc.ctx, "nightly", canceledID)
			if err != nil {
				t.Fatalf("GetCronRun: %v", err)
			}
			checkRun := func(label string, r CronRunView) {
				if tc.wantActors {
					if r.TriggeredBy != "alice@example.com" || r.CanceledBy != "bob@example.com" {
						t.Errorf("%s = %+v, want alice/bob emails", label, r)
					}
				} else if r.TriggeredBy != "" || r.CanceledBy != "" {
					t.Errorf("%s leaked member emails: %+v", label, r)
				}
			}
			checkRun("GetCronRun", gotRun)
			for _, r := range gotSvc.Runs {
				if r.ID == canceledID {
					checkRun("Get.Runs", r)
				}
			}
			for _, r := range gotList {
				if r.ID == canceledID {
					checkRun("ListCronRuns", r)
				}
			}

			// 2. REST, GraphQL, MCP read surfaces
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			for _, path := range []string{
				"/v1/services/nightly",
				"/v1/cron-jobs/nightly/runs",
				"/v1/cron-jobs/nightly/runs/" + canceledID,
			} {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(tc.ctx))
				if rec.Code != http.StatusOK {
					t.Fatalf("REST GET %s = %d %s", path, rec.Code, rec.Body)
				}
				body := rec.Body.String()
				if tc.wantActors {
					if !strings.Contains(body, "alice@example.com") || !strings.Contains(body, "bob@example.com") {
						t.Errorf("REST GET %s missing actor emails: %s", path, body)
					}
				} else if strings.Contains(body, "alice@example.com") || strings.Contains(body, "bob@example.com") ||
					strings.Contains(body, "triggeredBy") || strings.Contains(body, "canceledBy") {
					t.Errorf("REST GET %s leaked member emails: %s", path, body)
				}
			}

			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{
				Schema:  schema,
				Context: tc.ctx,
				RequestString: `{
					service(id: "nightly") { runs { id triggeredBy canceledBy } }
					cronJobRuns(serviceId: "nightly") { id triggeredBy canceledBy }
					cronJobRun(serviceId: "nightly", runId: "` + canceledID + `") { id triggeredBy canceledBy }
				}`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL read errors: %v", res.Errors)
			}
			gqlData := res.Data.(map[string]any)
			gqlRun := gqlData["cronJobRun"].(map[string]any)
			if tc.wantActors {
				if gqlRun["triggeredBy"] != "alice@example.com" || gqlRun["canceledBy"] != "bob@example.com" {
					t.Errorf("GraphQL cronJobRun = %v, want alice/bob", gqlRun)
				}
			} else if gqlRun["triggeredBy"] != nil || gqlRun["canceledBy"] != nil {
				t.Errorf("GraphQL cronJobRun leaked actors: %v", gqlRun)
			}
			rawGQL, _ := json.Marshal(gqlData)
			if !tc.wantActors && (strings.Contains(string(rawGQL), "alice@example.com") || strings.Contains(string(rawGQL), "bob@example.com")) {
				t.Errorf("GraphQL read surfaces leaked emails: %s", rawGQL)
			}

			callMCP, cleanup := appsMCPClientWithCtx(t, svc, tc.ctx)
			defer cleanup()
			for tool, args := range map[string]map[string]any{
				"get_service":        {"serviceId": "nightly"},
				"list_cron_job_runs": {"serviceId": "nightly"},
				"get_cron_job_run":   {"serviceId": "nightly", "runId": canceledID},
			} {
				raw, _ := json.Marshal(callMCP(tool, args))
				if tc.wantActors {
					if !strings.Contains(string(raw), "alice@example.com") || !strings.Contains(string(raw), "bob@example.com") {
						t.Errorf("MCP %s missing actor emails: %s", tool, raw)
					}
				} else if strings.Contains(string(raw), "alice@example.com") || strings.Contains(string(raw), "bob@example.com") {
					t.Errorf("MCP %s leaked actor emails: %s", tool, raw)
				}
			}

			if !tc.wantActors && (actors.readCalls != 0 || emails.calls != 0) {
				t.Errorf("denied key triggered lookups on reads: CronRunActors=%d LookupEmails=%d, want 0", actors.readCalls, emails.calls)
			}

			// 3. Mutation verbs: TriggerCronRun (run_cron_job) and CancelCronRun (cancel_cron_job_run)
			if tc.testTriggers {
				svcTrig, trigActors, trigEmails := setup(t, tc.grants)
				triggered, _, err := svcTrig.TriggerCronRun(tc.ctx, "nightly", true)
				if err != nil {
					t.Fatalf("TriggerCronRun: %v", err)
				}
				if tc.wantActors {
					if triggered.TriggeredBy != "alice@example.com" {
						t.Errorf("TriggerCronRun TriggeredBy = %q, want alice@example.com", triggered.TriggeredBy)
					}
				} else {
					if triggered.TriggeredBy != "" || triggered.CanceledBy != "" {
						t.Errorf("TriggerCronRun leaked emails: %+v", triggered)
					}
					if trigActors.readCalls != 0 || trigEmails.calls != 0 {
						t.Errorf("TriggerCronRun triggered lookups: CronRunActors=%d LookupEmails=%d, want 0", trigActors.readCalls, trigEmails.calls)
					}
					// The trigger was still recorded for human sessions / keys with workspaces:read.
					if got := trigActors.rows["srv-nightly/"+triggered.ID].TriggeredBy; got != "id-alice" {
						t.Errorf("TriggerCronRun recorded actor = %q, want id-alice", got)
					}
				}

				svcCanc, cancActors, cancEmails := setup(t, tc.grants)
				canceledRun, err := svcCanc.CancelCronRun(tc.ctx, "nightly", liveID)
				if err != nil {
					t.Fatalf("CancelCronRun: %v", err)
				}
				if tc.wantActors {
					if canceledRun.CanceledBy != "alice@example.com" {
						t.Errorf("CancelCronRun CanceledBy = %q, want alice@example.com", canceledRun.CanceledBy)
					}
				} else {
					if canceledRun.TriggeredBy != "" || canceledRun.CanceledBy != "" {
						t.Errorf("CancelCronRun leaked emails: %+v", canceledRun)
					}
					if cancActors.readCalls != 0 || cancEmails.calls != 0 {
						t.Errorf("CancelCronRun triggered lookups: CronRunActors=%d LookupEmails=%d, want 0", cancActors.readCalls, cancEmails.calls)
					}
					if got := cancActors.rows["srv-nightly/"+liveID].CanceledBy; got != "id-alice" {
						t.Errorf("CancelCronRun recorded actor = %q, want id-alice", got)
					}
				}
			}
		})
	}
}
