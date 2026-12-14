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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w37/012 on real Postgres, through Render's REST Blueprint verbs: approving a
// Blueprint whose apply creates the shop (staging, production) and blog
// (production) groupings logs, beside the approval's ApplyBlueprintEvent, a
// CreateProjectEvent for each project followed by one CreateEnvironmentEvent
// per environment it brought, by prj- or evm- id and name; disconnecting it
// reclaims the groupings nothing holds and logs a DeleteEnvironmentEvent for
// each environment, then a DeleteProjectEvent for the project that went with
// them. REST's default list (Render's events alone) and GraphQL auditLogs read
// the same rows, as a project created or deleted over the API is logged
// (w37/m949), and no bex-only grouping row repeats them.
func TestBlueprintGroupingsLogTheProjectAndEnvironmentEventsPG(t *testing.T) {
	f := newRegroupPG(t, "grouping-audit")
	file := regroupManifest("shop", "staging")
	f.srv.Apps.GitFetcher = movingBlueprintFile{contents: &file}

	created := f.post(t, "/v1/blueprints", fmt.Sprintf(`{"name":"shop","ownerId":%q,"source":{"repo":"https://github.com/acme/shop","branch":"main","path":"render.yaml"}}`, f.owner), http.StatusCreated)
	bpID, _ := created["blueprint"].(map[string]any)["id"].(string)
	f.post(t, "/v1/blueprints/"+bpID+"/approve", `{}`, http.StatusOK)
	staging, production, blog := f.at(t, "shop", "staging"), f.at(t, "shop", "production"), f.at(t, "blog", "production")
	if rec := do(t, f.handler, http.MethodDelete, "/v1/blueprints/"+bpID+"?ownerId="+f.owner, testToken, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /v1/blueprints/%s = %d %s", bpID, rec.Code, rec.Body.String())
	}
	// shop keeps the service its staging environment holds.
	if rec := do(t, f.handler, http.MethodGet, "/v1/environments/"+staging[1], testToken, ""); rec.Code != http.StatusOK {
		t.Fatalf("shop/staging after the disconnect = %d, want it kept", rec.Code)
	}

	want := []loggedEvent{
		{"CreateProjectEvent", "project:" + staging[0], "shop"},
		{"CreateEnvironmentEvent", "environment:" + staging[1], "staging"},
		{"CreateEnvironmentEvent", "environment:" + production[1], "production"},
		{"CreateProjectEvent", "project:" + blog[0], "blog"},
		{"CreateEnvironmentEvent", "environment:" + blog[1], "production"},
		{"DeleteEnvironmentEvent", "environment:" + production[1], "production"},
		{"DeleteEnvironmentEvent", "environment:" + blog[1], "production"},
		{"DeleteProjectEvent", "project:" + blog[0], "blog"},
	}
	groupingEvent := func(event string) bool {
		return strings.HasSuffix(event, "ProjectEvent") || strings.HasSuffix(event, "EnvironmentEvent")
	}

	// REST's default list, oldest first: Render's events alone.
	rec := do(t, f.handler, http.MethodGet, "/v1/owners/"+f.owner+"/audit-logs?direction=forward&limit=1000", testToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("audit log = %d: %s", rec.Code, rec.Body.String())
	}
	var rows []struct {
		AuditLog struct {
			Event    string            `json:"event"`
			Status   string            `json:"status"`
			Metadata map[string]string `json:"metadata"`
		} `json:"auditLog"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	var rest []loggedEvent
	applied := 0
	for _, row := range rows {
		event, md := row.AuditLog.Event, row.AuditLog.Metadata
		if event == "ApplyBlueprintEvent" && row.AuditLog.Status == "success" {
			applied++
		}
		if !groupingEvent(event) {
			continue
		}
		if row.AuditLog.Status != "success" {
			t.Errorf("%s row status = %q, want success", event, row.AuditLog.Status)
		}
		target := "project:" + md["project"]
		if md["environment"] != "" {
			target = "environment:" + md["environment"]
		}
		rest = append(rest, loggedEvent{event, target, md["targetName"]})
	}
	if !slices.Equal(rest, want) {
		t.Errorf("REST audit log =\n  %v\nwant\n  %v", rest, want)
	}
	if applied != 1 {
		t.Errorf("REST audit log has %d successful ApplyBlueprintEvent rows, want the approval's one", applied)
	}

	// GraphQL auditLogs, oldest first, reads the same rows, and no bex-only
	// grouping row beside them.
	data := gql(t, f.handler, fmt.Sprintf(`{ auditLogs(ownerId: %q, direction: "forward", limit: 1000) { action resource targetName status } }`, f.owner))
	var graphQL []loggedEvent
	for _, raw := range data["auditLogs"].([]any) {
		row := raw.(map[string]any)
		action := row["action"].(string)
		if strings.HasPrefix(action, "apps.BlueprintGrouping.") {
			t.Errorf("GraphQL lists bex's own grouping row %v", row)
		}
		if !groupingEvent(action) {
			continue
		}
		if row["status"] != "success" {
			t.Errorf("GraphQL %v row status = %v, want success", action, row["status"])
		}
		name, _ := row["targetName"].(string)
		graphQL = append(graphQL, loggedEvent{action, row["resource"].(string), name})
	}
	if !slices.Equal(graphQL, want) {
		t.Errorf("GraphQL auditLogs =\n  %v\nwant\n  %v", graphQL, want)
	}
}

// w37/029 on real Postgres, through Render's REST Blueprint and environment
// verbs: a Blueprint sync that protects an existing environment logs one
// ChangeEnvironmentProtectionEvent, and one that turns an existing
// environment's network isolation on or off logs one
// UpdateEnvironmentIsolatedEvent, each naming the environment's evm- id and
// name, in the same shape as PATCH /v1/environments/{id}; a re-sync that
// changes nothing logs none, and no apps.BlueprintGrouping.* row is recorded.
// ChangeEnvironmentProtectionEvent appears on REST's default list and GraphQL
// auditLogs; UpdateEnvironmentIsolatedEvent stays docs-only on REST
// (includeBexEvents=true, w22/060) and appears on GraphQL auditLogs, matching
// the environment API's own row.
func TestBlueprintEnvironmentControlsLogRenderEventsPG(t *testing.T) {
	f := newRegroupPG(t, "env-controls-audit")
	file := regroupManifest("shop", "staging")
	f.srv.Apps.GitFetcher = movingBlueprintFile{contents: &file}

	created := f.post(t, "/v1/blueprints", fmt.Sprintf(`{"name":"shop","ownerId":%q,"source":{"repo":"https://github.com/acme/shop","branch":"main","path":"render.yaml"}}`, f.owner), http.StatusCreated)
	bpID, _ := created["blueprint"].(map[string]any)["id"].(string)
	f.post(t, "/v1/blueprints/"+bpID+"/approve", `{}`, http.StatusOK)

	staging := f.at(t, "shop", "staging")[1]
	production := f.at(t, "shop", "production")[1]
	blog := f.at(t, "blog", "production")[1]

	apply := func(next string) {
		t.Helper()
		file = next
		plan := f.post(t, "/v1/blueprints/"+bpID+"/syncs", "", http.StatusCreated)
		if plan["planningOutcome"] != apps.PlanningPlanned {
			t.Fatalf("plan = %v, want planned", plan)
		}
		f.post(t, "/v1/blueprints/"+bpID+"/approve", `{}`, http.StatusOK)
	}

	const shopProduction = "      - name: production\n  - name: blog\n"
	const blogProduction = "  - name: blog\n    environments:\n      - name: production\n"
	if !strings.Contains(file, shopProduction) || !strings.Contains(file, blogProduction) {
		t.Fatalf("fixture changed: %q", file)
	}

	// 1. Protect shop/production.
	apply(strings.Replace(file, shopProduction,
		"      - name: production\n        permissions:\n          protection: enabled\n  - name: blog\n", 1))

	// 2. Turn network isolation on for blog/production.
	apply(strings.Replace(file, blogProduction,
		"  - name: blog\n    environments:\n      - name: production\n        networking:\n          isolation: enabled\n", 1))

	// 3. Protect blog/production and turn its network isolation off together.
	apply(strings.Replace(file,
		"  - name: blog\n    environments:\n      - name: production\n        networking:\n          isolation: enabled\n",
		"  - name: blog\n    environments:\n      - name: production\n        permissions:\n          protection: enabled\n        networking:\n          isolation: disabled\n", 1))

	// 4. Unchanged re-sync (plan no_changes + direct DeployStack): records none.
	if again := f.post(t, "/v1/blueprints/"+bpID+"/syncs", "", http.StatusOK); again["planningOutcome"] != apps.PlanningNoChanges || again["sync"] != nil {
		t.Fatalf("re-plan of applied file = %v, want no_changes", again)
	}
	caller := core.WithIdentity(f.ctx, core.Identity{Subject: "client-1", Method: "session"})
	if _, err := f.srv.Apps.DeployStack(caller, apps.DeployRequest{OwnerID: f.owner, Manifest: file}); err != nil {
		t.Fatalf("idempotent DeployStack: %v", err)
	}

	// 5. Same changes over the environment REST API for direct shape parity.
	if status, body := restAs(t, f.srv, core.Identity{Subject: "client-1", Method: core.MethodSession},
		http.MethodPatch, "/v1/environments/"+staging,
		`{"protectedStatus":"protected","networkIsolationEnabled":true}`); status != http.StatusOK {
		t.Fatalf("PATCH /v1/environments/%s = %d %v", staging, status, body)
	}

	wantDefaultREST := []loggedEvent{
		{"ChangeEnvironmentProtectionEvent", "environment:" + production, "production"},
		{"ChangeEnvironmentProtectionEvent", "environment:" + blog, "production"},
		{"ChangeEnvironmentProtectionEvent", "environment:" + staging, "staging"},
	}
	wantAll := []loggedEvent{
		{"ChangeEnvironmentProtectionEvent", "environment:" + production, "production"},
		{"UpdateEnvironmentIsolatedEvent", "environment:" + blog, "production"},
		{"ChangeEnvironmentProtectionEvent", "environment:" + blog, "production"},
		{"UpdateEnvironmentIsolatedEvent", "environment:" + blog, "production"},
		{"ChangeEnvironmentProtectionEvent", "environment:" + staging, "staging"},
		{"UpdateEnvironmentIsolatedEvent", "environment:" + staging, "staging"},
	}
	isControlEvent := func(event string) bool {
		return event == "ChangeEnvironmentProtectionEvent" || event == "UpdateEnvironmentIsolatedEvent"
	}
	readREST := func(h http.Handler, query string) []loggedEvent {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/owners/"+f.owner+"/audit-logs?"+query, testToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("audit log (%s) = %d: %s", query, rec.Code, rec.Body.String())
		}
		var rows []struct {
			AuditLog struct {
				Event    string            `json:"event"`
				Status   string            `json:"status"`
				Metadata map[string]string `json:"metadata"`
			} `json:"auditLog"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		var out []loggedEvent
		for _, row := range rows {
			event, md := row.AuditLog.Event, row.AuditLog.Metadata
			if strings.HasPrefix(event, "apps.BlueprintGrouping.") {
				t.Errorf("REST (%s) listed bex-only grouping row %+v", query, row.AuditLog)
			}
			if !isControlEvent(event) {
				continue
			}
			if row.AuditLog.Status != "success" {
				t.Errorf("REST (%s) %s status = %q, want success", query, event, row.AuditLog.Status)
			}
			out = append(out, loggedEvent{event, "environment:" + md["environment"], md["targetName"]})
		}
		return out
	}

	if got := readREST(f.handler, "direction=forward&limit=1000"); !slices.Equal(got, wantDefaultREST) {
		t.Errorf("REST default audit log =\n  %v\nwant\n  %v", got, wantDefaultREST)
	}
	// includeBexEvents=true reads through the unvalidated handler because
	// UpdateEnvironmentIsolatedEvent is docs-only outside Render's closed enum
	// (w22/060).
	plain, err := f.srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	if got := readREST(plain, "direction=forward&limit=1000&includeBexEvents=true"); !slices.Equal(got, wantAll) {
		t.Errorf("REST includeBexEvents=true audit log =\n  %v\nwant\n  %v", got, wantAll)
	}

	data := gql(t, f.handler, fmt.Sprintf(`{ auditLogs(ownerId: %q, direction: "forward", limit: 1000) { action resource targetName status } }`, f.owner))
	var graphQL []loggedEvent
	for _, raw := range data["auditLogs"].([]any) {
		row := raw.(map[string]any)
		action := row["action"].(string)
		if strings.HasPrefix(action, "apps.BlueprintGrouping.") {
			t.Errorf("GraphQL listed bex-only grouping row %v", row)
		}
		if !isControlEvent(action) {
			continue
		}
		if row["status"] != "success" {
			t.Errorf("GraphQL %v row status = %v, want success", action, row["status"])
		}
		name, _ := row["targetName"].(string)
		graphQL = append(graphQL, loggedEvent{action, row["resource"].(string), name})
	}
	if !slices.Equal(graphQL, wantAll) {
		t.Errorf("GraphQL auditLogs =\n  %v\nwant\n  %v", graphQL, wantAll)
	}
}
