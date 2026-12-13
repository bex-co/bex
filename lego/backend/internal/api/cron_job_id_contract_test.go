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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCronJobIDContractAcrossRESTGraphQLAndMCP pins w35/m936 end to end:
//   - new cron jobs created over REST, GraphQL, and MCP mint Render's crn- prefix
//     with dashboardUrl …/cron/crn-…;
//   - non-cron services continue minting srv-;
//   - Render's Terraform cron cassette id (crn-d0ibji4funbc73fd4h30) and a
//     legacy srv- cron job both resolve across REST, GraphQL, MCP, cron runs,
//     and events, while malformed crn- ids are refused.
func TestCronJobIDContractAcrossRESTGraphQLAndMCP(t *testing.T) {
	st := newFakeWSStore()
	base := serverBase(t, st)
	ws := ids.New(ids.Workspace)
	st.tenants = append(st.tenants, store.Tenant{ID: ws, Name: "acme", Plan: store.PlanHobby})
	st.members[ws] = []store.TenantMember{{TenantID: ws, Subject: "client-1", Role: "admin"}}

	// Seed one cron job carrying Render's Terraform cassette id and one legacy srv- cron job.
	const cassetteCronID = "crn-d0ibji4funbc73fd4h30"
	legacyCronID := ids.New(ids.Service)
	for _, seed := range []struct{ name, id string }{
		{"cassette-cron", cassetteCronID},
		{"legacy-cron", legacyCronID},
	} {
		a := sampleApp(core.CRName(ws, seed.name))
		a.Namespace = ws
		a.Spec.Type = appv1alpha1.TypeCronJob
		a.Spec.Image = "busybox:1.37"
		a.Spec.Schedule = "0 * * * *"
		a.Spec.Command = "echo ok"
		a.Spec.Tier = "starter"
		a.Status.Image = "busybox:1.37"
		a.Status.ActiveRevision = "1"
		a.Labels = map[string]string{
			core.LabelTenant:      ws,
			core.LabelServiceName: seed.name,
			core.LabelAppID:       seed.id,
		}
		rendertest.Stamped(a)
		if err := base.Client.Create(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}

	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	cassetteEventRow := store.ServiceEventRow{
		Key: "fact:cron:" + cassetteCronID + ":run-1:started", At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactCronRunStarted), FactRunID: "crr-cassette1",
	}
	legacyEventRow := store.ServiceEventRow{
		Key: "fact:cron:" + legacyCronID + ":run-1:started", At: at,
		Source: store.EventSourceFact, FactType: string(store.EventFactCronRunStarted), FactRunID: "crr-legacy1",
	}
	cassetteEventID := ids.Derive(ids.Event, cassetteEventRow.Key)
	legacyEventID := ids.Derive(ids.Event, legacyEventRow.Key)
	evStore := &fakeEventStore{
		rows: []store.ServiceEventRow{cassetteEventRow},
		lookups: map[string]store.ServiceEventLookup{
			ws + "\x00" + cassetteEventID: {Event: cassetteEventRow, ServiceID: cassetteCronID},
			ws + "\x00" + legacyEventID:   {Event: legacyEventRow, ServiceID: legacyCronID},
		},
	}

	h, srv := serverWith(t, base, Deps{
		WorkspaceStore: st,
		DeployStore:    &conformDeployStore{},
		EventStore:     evStore,
		DashboardURL:   "https://dashboard.bex.co",
	})
	caller := core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true}

	// 1. REST POST /v1/services creates a crn- cron job and a srv- web service.
	restCreate := func(body string) (string, string) {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/v1/services", testToken, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /v1/services => %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Service struct {
				ID           string `json:"id"`
				DashboardURL string `json:"dashboardUrl"`
			} `json:"service"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Service.ID, out.Service.DashboardURL
	}
	restCronID, restCronDash := restCreate(fmt.Sprintf(
		`{"type":"cron_job","name":"rest-cron","ownerId":%q,"image":{"ownerId":%q,"imagePath":"busybox:1.37"},"serviceDetails":{"runtime":"image","plan":"starter","schedule":"0 * * * *","envSpecificDetails":{"startCommand":"echo hi"}}}`, ws, ws))
	if !ids.Is(ids.CronJob, restCronID) {
		t.Fatalf("REST created cron id = %q, want crn-<xid>", restCronID)
	}
	if want := "https://dashboard.bex.co/cron/" + restCronID; restCronDash != want {
		t.Errorf("REST cron dashboardUrl = %q, want %q", restCronDash, want)
	}
	restWebID, _ := restCreate(fmt.Sprintf(
		`{"type":"web_service","name":"rest-web","ownerId":%q,"image":{"ownerId":%q,"imagePath":"nginx:1"},"serviceDetails":{"runtime":"image","plan":"free"}}`, ws, ws))
	if !ids.Is(ids.Service, restWebID) {
		t.Fatalf("REST created web id = %q, want srv-<xid>", restWebID)
	}

	// 2. GraphQL createService creates a crn- cron job.
	gqlData := gql(t, h, `mutation { createService(name: "gql-cron", type: "cron_job", image: "busybox:1.37", plan: "starter", schedule: "0 * * * *", command: "echo hi") { id dashboardUrl type } }`)
	created, _ := gqlData["createService"].(map[string]any)
	gqlCronID, _ := created["id"].(string)
	gqlCronDash, _ := created["dashboardUrl"].(string)
	if !ids.Is(ids.CronJob, gqlCronID) {
		t.Fatalf("GraphQL created cron id = %q, want crn-<xid>", gqlCronID)
	}
	if want := "https://dashboard.bex.co/cron/" + gqlCronID; gqlCronDash != want {
		t.Errorf("GraphQL cron dashboardUrl = %q, want %q", gqlCronDash, want)
	}

	// 3. MCP create_cron_job creates a crn- cron job.
	mcpRes := mcpCall(t, srv, caller, "create_cron_job", map[string]any{
		"name": "mcp-cron", "runtime": "image", "image": "busybox:1.37", "plan": "starter",
		"schedule": "0 * * * *", "command": "echo hi",
	})
	if mcpRes.IsError {
		t.Fatalf("MCP create_cron_job error: %s", mcpText(mcpRes))
	}
	var mcpOut struct {
		Service struct {
			ID           string `json:"id"`
			DashboardURL string `json:"dashboardUrl"`
		} `json:"service"`
	}
	if err := json.Unmarshal([]byte(mcpText(mcpRes)), &mcpOut); err != nil {
		t.Fatal(err)
	}
	if !ids.Is(ids.CronJob, mcpOut.Service.ID) {
		t.Fatalf("MCP created cron id = %q, want crn-<xid>", mcpOut.Service.ID)
	}
	if want := "https://dashboard.bex.co/cron/" + mcpOut.Service.ID; mcpOut.Service.DashboardURL != want {
		t.Errorf("MCP cron dashboardUrl = %q, want %q", mcpOut.Service.DashboardURL, want)
	}

	// 4. Both the Terraform cassette crn- id and the legacy srv- cron id work
	// across REST service/cron-run/events routes, GraphQL, and MCP.
	for _, tc := range []struct {
		cronID  string
		eventID string
	}{
		{cassetteCronID, cassetteEventID},
		{legacyCronID, legacyEventID},
	} {
		cronID := tc.cronID
		if rec := do(t, h, http.MethodGet, "/v1/services/"+cronID, testToken, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"`+cronID+`"`) {
			t.Fatalf("GET /v1/services/%s => %d %s", cronID, rec.Code, rec.Body.String())
		}
		if rec := do(t, h, http.MethodPost, "/v1/cron-jobs/"+cronID+"/runs", testToken, ""); rec.Code != http.StatusOK {
			t.Fatalf("POST /v1/cron-jobs/%s/runs => %d %s", cronID, rec.Code, rec.Body.String())
		}
		if rec := do(t, h, http.MethodGet, "/v1/cron-jobs/"+cronID+"/runs", testToken, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "crr-") {
			t.Fatalf("GET /v1/cron-jobs/%s/runs => %d %s", cronID, rec.Code, rec.Body.String())
		}
		if rec := do(t, h, http.MethodDelete, "/v1/cron-jobs/"+cronID+"/runs", testToken, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE /v1/cron-jobs/%s/runs => %d %s", cronID, rec.Code, rec.Body.String())
		}
		if rec := do(t, h, http.MethodGet, "/v1/services/"+cronID+"/events", testToken, ""); rec.Code != http.StatusOK || evStore.gotApp != cronID || !strings.Contains(rec.Body.String(), `"serviceId":"`+cronID+`"`) {
			t.Fatalf("GET /v1/services/%s/events => %d gotApp=%q %s", cronID, rec.Code, evStore.gotApp, rec.Body.String())
		}
		if rec := do(t, h, http.MethodGet, "/v1/events/"+tc.eventID, testToken, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"serviceId":"`+cronID+`"`) {
			t.Fatalf("GET /v1/events/%s => %d %s", tc.eventID, rec.Code, rec.Body.String())
		}

		// GraphQL server(id:) and cronJobRuns(serviceId:)
		readData := gql(t, h, fmt.Sprintf(`{ server(id: %q) { id type } cronJobRuns(serviceId: %q) { id status } }`, cronID, cronID))
		if srvMap, _ := readData["server"].(map[string]any); srvMap["id"] != cronID {
			t.Fatalf("GraphQL server(%s) = %#v", cronID, readData)
		}

		// MCP get_service and list_cron_job_runs
		if res := mcpCall(t, srv, caller, "get_service", map[string]any{"serviceId": cronID}); res.IsError || !strings.Contains(mcpText(res), cronID) {
			t.Fatalf("MCP get_service(%s) => err=%v %s", cronID, res.IsError, mcpText(res))
		}
		if res := mcpCall(t, srv, caller, "list_cron_job_runs", map[string]any{"serviceId": cronID}); res.IsError {
			t.Fatalf("MCP list_cron_job_runs(%s) => err=%v %s", cronID, res.IsError, mcpText(res))
		}
	}

	// 5. Malformed crn- ids are refused cleanly across REST routes.
	for _, path := range []string{"/v1/services/crn-not-valid", "/v1/cron-jobs/crn-not-valid/runs"} {
		if rec := do(t, h, http.MethodGet, path, testToken, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s => %d, want 404 (%s)", path, rec.Code, rec.Body.String())
		}
	}
}

// TestMCPCronToolDescriptionsMatchRenderAndAvoidRestart verifies that
// create_cron_job points to trigger_deploy (never restart_service, which
// refuses cron jobs) and every cron tool names the crn- prefix.
func TestMCPCronToolDescriptionsMatchRenderAndAvoidRestart(t *testing.T) {
	byName := map[string]*mcp.Tool{}
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		byName[tool.Name] = tool
	}

	create, ok := byName["create_cron_job"]
	if !ok {
		t.Fatal("create_cron_job tool missing")
	}
	if strings.Contains(create.Description, "restart_service") {
		t.Errorf("create_cron_job description still points to restart_service: %q", create.Description)
	}
	if !strings.Contains(create.Description, "trigger_deploy") {
		t.Errorf("create_cron_job description must point to trigger_deploy: %q", create.Description)
	}
	if !strings.Contains(create.Description, "crn-") {
		t.Errorf("create_cron_job description must mention crn-: %q", create.Description)
	}

	for _, name := range []string{"run_cron_job", "list_cron_job_runs", "get_cron_job_run", "cancel_cron_job_run"} {
		tool, ok := byName[name]
		if !ok {
			t.Errorf("cron tool %s missing", name)
			continue
		}
		if strings.Contains(tool.Description, "restart_service") {
			t.Errorf("%s description points to restart_service: %q", name, tool.Description)
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal schema for %s: %v", name, err)
		}
		if !strings.Contains(string(raw), "crn-") {
			t.Errorf("%s input schema must describe serviceId with crn-: %s", name, string(raw))
		}
	}
}
