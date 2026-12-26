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

package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m114: a failed cron run's cron_job_run_ended event says why, in the shape
// of Render's "Cron Job Run Ended" details: cronJobRunId plus a reason object.
// REST and MCP share toRenderEvent, so this pins both.
func TestCronJobRunEndedCarriesRendersReasonObject(t *testing.T) {
	exit := int32(3)
	for _, tc := range []struct {
		name        string
		reasonCode  string
		exitCode    *int32
		memoryLimit string
		status      string
		want        string
	}{
		{"non-zero exit", store.EventReasonNonZeroExit, &exit, "512Mi", store.EventStatusFailed, `{"evicted":false,"nonZeroExit":3}`},
		{"out of memory with recorded limit", store.EventReasonOOMKilled, nil, "2Gi", store.EventStatusFailed, `{"evicted":false,"oomKilled":{"memoryLimit":"2Gi"}}`},
		{"out of memory pre-migration empty limit", store.EventReasonOOMKilled, nil, "", store.EventStatusFailed, `{"evicted":false,"oomKilled":{"memoryLimit":""}}`},
		{"evicted", store.EventReasonEvicted, nil, "", store.EventStatusFailed, `{"evicted":true}`},
		{"timed out", store.EventReasonTimedOut, nil, "", store.EventStatusFailed, `{"evicted":false,"timedOutSeconds":43200}`},
		{"image pull failed (reported via sibling image_pull_failed event)", store.EventReasonImagePullBackoff, nil, "", store.EventStatusFailed, ``},
		{"cause not observed", "", nil, "", store.EventStatusFailed, ``},
		{"succeeded", "", nil, "512Mi", store.EventStatusSucceeded, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := store.ServiceEventRow{
				Key: "cron:srv-cron:nightly-100:ended", At: time.Date(2026, 10, 5, 5, 51, 27, 0, time.UTC),
				Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactStatus: tc.status,
				ReasonCode: tc.reasonCode, FactExitCode: tc.exitCode, FactRunID: "crr-abc", FactMemoryLimit: tc.memoryLimit,
			}
			ev := view(row, "srv-cron")
			if tc.reasonCode != store.EventReasonOOMKilled && ev.Details.MemoryLimit != "" {
				t.Fatalf("non-OOM event carried MemoryLimit %q", ev.Details.MemoryLimit)
			}
			body, err := json.Marshal(toRenderEvent(ev).Details)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				CronJobRunID string          `json:"cronJobRunId"`
				Status       string          `json:"status"`
				Reason       json.RawMessage `json:"reason"`
			}
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatal(err)
			}
			// w4/507: the run's own enum, not the lifecycle word.
			wantStatus := map[string]string{store.EventStatusSucceeded: "successful", store.EventStatusFailed: "unsuccessful"}[tc.status]
			if got.CronJobRunID != "crr-abc" || got.Status != wantStatus {
				t.Fatalf("details = %s, want cronJobRunId crr-abc and status %s", body, wantStatus)
			}
			if string(got.Reason) != tc.want {
				t.Fatalf("reason = %s, want %s", got.Reason, tc.want)
			}
		})
	}
}

// Only cron run events carry a cronJobRunId and the cron run reason: another
// event type never grows either from a fact row that happens to carry the
// columns. build_ended has a reason of its own (w8/m146) — Render's
// buildDeployEndReason, a failure with the build's own exit (w6/m1167,
// w6/396) — never the cron run's.
func TestCronRunReasonIsOnlyOnCronJobRunEnded(t *testing.T) {
	exit := int32(1)
	row := store.ServiceEventRow{
		Key: "deploy:dep-1:build_ended", Source: store.EventSourceFact, FactType: TypeBuildEnded,
		FactStatus: store.EventStatusFailed, ReasonCode: store.EventReasonNonZeroExit, FactExitCode: &exit, FactRunID: "crr-x",
	}
	d := toRenderEvent(view(row, "srv-1")).Details
	reason, _ := json.Marshal(d.Reason)
	if string(reason) != `{"failure":{"evicted":false,"nonZeroExit":1}}` || d.CronJobRunID != "" {
		t.Fatalf("build_ended reason = %s cronJobRunId = %q, want the build's own failure and no cron run id", reason, d.CronJobRunID)
	}
}

// w4/259: Render's "Cron Job Run Started" details require cronJobRunId, and
// bex's starts carried none — not stored, and not formatted for REST/MCP even
// when present. A start now names the same crr- id as its run and its end;
// starts stored before the fix derive it from their canonical source key.
func TestCronJobRunStartedCarriesItsRunID(t *testing.T) {
	derived := ids.Derive(ids.CronRun, "nightly-100")
	for _, tc := range []struct {
		name, key, stored, want string
	}{
		{"stored id", "fact:cron:srv-cron:nightly-100:started", derived, derived},
		{"stored id wins over the key", "fact:cron:srv-cron:other-1:started", "crr-stored", "crr-stored"},
		{"pre-fix start, canonical key", "fact:cron:srv-cron:nightly-100:started", "", derived},
		{"manual run job name", "fact:cron:srv-cron:" + "manual-abc123:started", "", ids.Derive(ids.CronRun, "manual-abc123")},
		{"no fact prefix", "cron:srv-cron:nightly-100:started", "", ""},
		{"ended key", "fact:cron:srv-cron:nightly-100:ended", "", ""},
		{"no app id", "fact:cron::nightly-100:started", "", ""},
		{"no run name", "fact:cron:srv-cron::started", "", ""},
		{"not a job name", "fact:cron:srv-cron:Nightly_100:started", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exit := int32(3)
			row := store.ServiceEventRow{
				Key: tc.key, At: time.Date(2026, 10, 11, 16, 34, 0, 0, time.UTC),
				Source: store.EventSourceFact, FactType: TypeCronJobRunStarted, FactRunID: tc.stored,
				// Reason columns on a start must still never become a reason.
				ReasonCode: store.EventReasonNonZeroExit, FactExitCode: &exit,
			}
			ev := view(row, "srv-cron")
			if ev.Details.CronJobRunID != tc.want {
				t.Fatalf("GraphQL/neutral cronJobRunId = %q, want %q", ev.Details.CronJobRunID, tc.want)
			}
			if ev.ID != ids.Derive(ids.Event, tc.key) {
				t.Fatalf("event id changed: %q", ev.ID)
			}
			body, err := json.Marshal(toRenderEvent(ev).Details)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatal(err)
			}
			if _, has := got["reason"]; has {
				t.Fatalf("started details carry a reason: %s", body)
			}
			id, has := got["cronJobRunId"]
			if tc.want == "" {
				if has {
					t.Fatalf("a malformed key manufactured an id: %s", body)
				}
				return
			}
			if id != tc.want {
				t.Fatalf("REST/MCP details = %s, want cronJobRunId %s", body, tc.want)
			}
		})
	}
}

// w4/507: cron_job_run_ended speaks Render's cronJobRun status enum, matching
// GET /v1/cron-jobs/{id}/runs for the same run; a canceled run keeps
// "canceled", and job_run_ended keeps succeeded|failed|canceled.
func TestCronJobRunEndedStatusUsesTheRunEnum(t *testing.T) {
	status := func(factType, fact string) any {
		row := store.ServiceEventRow{
			Key: "k:" + factType + fact, Source: store.EventSourceFact, FactType: factType, FactStatus: fact, FactRunID: "crr-x",
		}
		return toRenderEvent(view(row, "srv-1")).Details.Status
	}
	for fact, want := range map[string]string{
		store.EventStatusSucceeded: "successful",
		store.EventStatusFailed:    "unsuccessful",
		store.EventStatusCanceled:  "canceled",
	} {
		if got := status(TypeCronJobRunEnded, fact); got != want {
			t.Errorf("cron_job_run_ended %s -> %q, want %q", fact, got, want)
		}
	}
	// build_ended carries its outcome as Render's buildStatus, with the
	// integer Render's own events read in status beside it (w37/m890).
	built := toRenderEvent(view(store.ServiceEventRow{
		Key: "k:build", Source: store.EventSourceFact, FactType: TypeBuildEnded, FactStatus: store.EventStatusFailed,
	}, "srv-1")).Details
	if built.BuildStatus != store.EventStatusFailed || built.Status != 3 {
		t.Errorf("build_ended failed -> buildStatus %q status %v, want buildStatus failed and status 3", built.BuildStatus, built.Status)
	}
	if got := status(TypeJobRunEnded, store.EventStatusSucceeded); got != store.EventStatusSucceeded {
		t.Errorf("job_run_ended succeeded -> %q, want it unchanged", got)
	}
}

// w37/m890: status is an interface since it carries an integer on the
// terminal deploy events and a string on run events, so an outcome with no
// value must still leave the key out, never send `"status":null` or
// `"status":""`. Render read its integer only for succeeded, failed and
// canceled; a row with no outcome sends none rather than a guessed one.
func TestStatusIsLeftOutWhenNoValueIsKnown(t *testing.T) {
	for _, row := range []store.ServiceEventRow{
		{Key: "k:build", Source: store.EventSourceFact, FactType: TypeBuildEnded},
		{Key: "k:pre", Source: store.EventSourceFact, FactType: TypePreDeployEnded, FactStatus: store.PreDeployRunning},
		{Key: "k:job", Source: store.EventSourceFact, FactType: TypeJobRunEnded, FactRunID: "job-1"},
		{Key: "k:cron", Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactRunID: "crr-1"},
	} {
		ev := toRenderEvent(view(row, "srv-1"))
		body, err := json.Marshal(ev.Details)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), `"status"`) {
			t.Errorf("%s with no outcome: details %s carry status, want it left out", ev.Type, body)
		}
	}
}

// w4/631: cron_job_run_ended names its user as Render's {id, email} — the
// subject the store resolved for the run (its canceler, else its trigger),
// filled with the email and usr- id like every other event user. A run with
// no recorded user (a scheduled one nobody canceled) carries none, and no
// other fact type grows one from the caller column.
func TestCronJobRunEndedNamesItsUser(t *testing.T) {
	row := store.ServiceEventRow{
		Key: "fact:cron:srv-1:nightly-100:ended", At: time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC),
		Source: store.EventSourceFact, FactType: TypeCronJobRunEnded, FactStatus: store.EventStatusCanceled,
		FactRunID: "crr-abc", Caller: "kratos-a",
	}
	st := &fakeStore{rows: []store.ServiceEventRow{row}}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	svc.Identities = emailLookup{"kratos-a": "a@example.com"}
	svc.UserIDs = fakeUserIDs{"kratos-a": "own-00000000000000000007"}
	events, err := svc.List(context.Background(), "web", Filter{})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(toRenderEvent(events[0]).Details)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"user":{"id":"usr-00000000000000000007","email":"a@example.com"}`) {
		t.Fatalf("REST/MCP details = %s, want the resolved user", body)
	}

	row.Caller = ""
	if d := toRenderEvent(view(row, "srv-1")).Details; d.User != nil {
		t.Errorf("a run with no recorded user carries %+v", d.User)
	}
	other := store.ServiceEventRow{Key: "fact:deploy:dep-1:build_ended", Source: store.EventSourceFact, FactType: TypeBuildEnded, FactStatus: store.EventStatusSucceeded, Caller: "kratos-a"}
	if ev := view(other, "srv-1"); ev.Details.User != nil {
		t.Errorf("build_ended grew a user: %+v", ev.Details.User)
	}
}

// w4/563: an env-group link or unlink names its group on REST and MCP.
func TestEnvGroupLinkDetailsNameTheGroup(t *testing.T) {
	id, name := "evg-shared", "shared"
	for _, verb := range []string{core.AuditVerbLinkService, core.AuditVerbUnlinkService} {
		row := store.ServiceEventRow{Key: "aud-1:", Source: store.EventSourceAudit, Verb: verb}
		row.AuditChanges.EnvGroupID, row.AuditChanges.EnvGroupName = &id, &name
		body, err := json.Marshal(toRenderEvent(view(row, "srv-1")).Details)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"envGroupId":"evg-shared"`) || !strings.Contains(string(body), `"envGroupName":"shared"`) {
			t.Fatalf("%s details = %s, want the group named", verb, body)
		}
	}
}

// TestCronJobRunEndedOOMMemoryLimitAcrossSurfaces is w22/m848: an OOM-killed
// cron_job_run_ended fact carries its recorded container memory limit across
// REST list, GET /v1/events/{eventId} (webhook hydration), MCP (list_events,
// list_service_events, get_service_event), and GraphQL (serviceEvents,
// serviceEvent) — invariant after the cron job is later resized to a different
// plan, while pre-migration facts without a recorded limit keep "".
func TestCronJobRunEndedOOMMemoryLimitAcrossSurfaces(t *testing.T) {
	exit137 := int32(137)
	for _, tc := range []struct {
		name        string
		recorded    string
		wantReason  string
		wantGraphQL string
	}{
		{
			name:        "recorded 512Mi survives later resize to pro (4Gi)",
			recorded:    "512Mi",
			wantReason:  `{"evicted":false,"oomKilled":{"memoryLimit":"512Mi"}}`,
			wantGraphQL: "512Mi",
		},
		{
			name:        "pre-migration row without limit stays empty after resize",
			recorded:    "",
			wantReason:  `{"evicted":false,"oomKilled":{"memoryLimit":""}}`,
			wantGraphQL: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("nightly", "srv-cron", "tea-a")
			// Service has since been resized to pro (4Gi); historical OOM facts
			// must never be rewritten to "4Gi".
			app.Spec.Tier = "pro"
			row := store.ServiceEventRow{
				Key:             "fact:cron:srv-cron:nightly-oom:ended",
				At:              now,
				Source:          store.EventSourceFact,
				FactType:        TypeCronJobRunEnded,
				FactStatus:      store.EventStatusFailed,
				ReasonCode:      store.EventReasonOOMKilled,
				FactExitCode:    &exit137,
				FactRunID:       "crr-oom1",
				FactMemoryLimit: tc.recorded,
			}
			eventID := ids.Derive(ids.Event, row.Key)
			newSvc := func() *Service {
				st := &hydrationStore{fakeStore: &fakeStore{
					rows:   []store.ServiceEventRow{row},
					lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-cron"},
				}}
				svc := newService(st, app)
				svc.Workspace = hydrationWorkspaces{}
				return svc
			}
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
			type wireEvent struct {
				Details struct {
					CronJobRunID string          `json:"cronJobRunId"`
					Status       string          `json:"status"`
					Reason       json.RawMessage `json:"reason"`
				} `json:"details"`
			}

			// 1. REST list: GET /v1/services/{id}/events
			mux := http.NewServeMux()
			newSvc().RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/srv-cron/events", nil).WithContext(ctx))
			var restList []struct {
				Event wireEvent `json:"event"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK || len(restList) != 1 {
				t.Fatalf("REST list status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			if string(restList[0].Event.Details.Reason) != tc.wantReason {
				t.Errorf("REST list reason = %s, want %s", restList[0].Event.Details.Reason, tc.wantReason)
			}

			// 2. REST single-event hydration: GET /v1/events/{eventId}
			rec = httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			var restOne wireEvent
			if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST get status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			if string(restOne.Details.Reason) != tc.wantReason {
				t.Errorf("REST get reason = %s, want %s", restOne.Details.Reason, tc.wantReason)
			}

			// 3. GraphQL serviceEvents + serviceEvent
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			listRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `{serviceEvents(serviceId:"srv-cron"){details{cronJobRunId reasonCode exitCode memoryLimit}}}`,
			})
			if len(listRes.Errors) > 0 {
				t.Fatal(listRes.Errors)
			}
			gqlList := listRes.Data.(map[string]any)["serviceEvents"].([]any)[0].(map[string]any)["details"].(map[string]any)
			if gqlList["memoryLimit"] != tc.wantGraphQL || gqlList["reasonCode"] != store.EventReasonOOMKilled {
				t.Errorf("GraphQL serviceEvents details = %v, want memoryLimit %q", gqlList, tc.wantGraphQL)
			}
			oneRes := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: fmt.Sprintf(`{serviceEvent(id:%q){details{cronJobRunId reasonCode exitCode memoryLimit}}}`, eventID),
			})
			if len(oneRes.Errors) > 0 {
				t.Fatal(oneRes.Errors)
			}
			gqlOne := oneRes.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any)
			if gqlOne["memoryLimit"] != tc.wantGraphQL || gqlOne["reasonCode"] != store.EventReasonOOMKilled {
				t.Errorf("GraphQL serviceEvent details = %v, want memoryLimit %q", gqlOne, tc.wantGraphQL)
			}

			// 4. MCP list_service_events, list_events, and get_service_event
			server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
			newSvc().RegisterMCP(server)
			a, b := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, a, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close() })

			called, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "list_service_events",
				Arguments: map[string]any{"serviceId": "srv-cron"},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP list_service_events: %v %+v", err, called)
			}
			payload, _ := json.Marshal(called.StructuredContent)
			var mcpList struct {
				Events []struct {
					Event wireEvent `json:"event"`
				} `json:"events"`
			}
			if err := json.Unmarshal(payload, &mcpList); err != nil || len(mcpList.Events) != 1 || string(mcpList.Events[0].Event.Details.Reason) != tc.wantReason {
				t.Errorf("MCP list_service_events = %s (%v), want reason %s", payload, err, tc.wantReason)
			}

			called, err = session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "list_events",
				Arguments: map[string]any{"serviceId": "srv-cron"},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP list_events: %v %+v", err, called)
			}
			if len(called.Content) == 0 {
				t.Fatalf("MCP list_events returned empty content")
			}
			text, ok := called.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("MCP list_events content[0] = %T, want TextContent", called.Content[0])
			}
			var mcpEvents []wireEvent
			if err := json.NewDecoder(strings.NewReader(text.Text)).Decode(&mcpEvents); err != nil || len(mcpEvents) != 1 || string(mcpEvents[0].Details.Reason) != tc.wantReason {
				t.Errorf("MCP list_events = %s (%v), want reason %s", text.Text, err, tc.wantReason)
			}

			called, err = session.CallTool(ctx, &mcp.CallToolParams{
				Name:      "get_service_event",
				Arguments: map[string]any{"id": eventID},
			})
			if err != nil || called.IsError {
				t.Fatalf("MCP get_service_event: %v %+v", err, called)
			}
			payload, _ = json.Marshal(called.StructuredContent)
			var mcpOne struct {
				Event wireEvent `json:"event"`
			}
			if err := json.Unmarshal(payload, &mcpOne); err != nil || string(mcpOne.Event.Details.Reason) != tc.wantReason {
				t.Errorf("MCP get_service_event = %s (%v), want reason %s", payload, err, tc.wantReason)
			}

			// 5. Webhook hydration (GET /v1/events/{eventId}) still returns the
			// recorded limit even after the cron job App CR is gone.
			deletedMux := http.NewServeMux()
			deletedSvc := newService(&hydrationStore{fakeStore: &fakeStore{
				lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-cron"},
			}})
			deletedSvc.Workspace = hydrationWorkspaces{}
			deletedSvc.RegisterREST(deletedMux)
			rec = httptest.NewRecorder()
			deletedMux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			var deletedOne wireEvent
			if err := json.Unmarshal(rec.Body.Bytes(), &deletedOne); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST get (deleted service) status %d: %s (%v)", rec.Code, rec.Body, err)
			}
			if string(deletedOne.Details.Reason) != tc.wantReason {
				t.Errorf("REST get (deleted service) reason = %s, want %s", deletedOne.Details.Reason, tc.wantReason)
			}
		})
	}
}

// TestCronRunImagePullFailedAcrossSurfaces is w35/m932: a cron run that failed
// its image pull projects both cron_job_run_ended (status unsuccessful,
// reasonCode image_pull_backoff) and its sibling image_pull_failed event
// (imageURL + w4/m669 cause/remedy message, and GraphQL messageTemplate) across
// REST list, GET /v1/events/{eventId}, GraphQL (serviceEvents, serviceEvent),
// and MCP (list_service_events, list_events, get_service_event).
func TestCronRunImagePullFailedAcrossSurfaces(t *testing.T) {
	const img = "docker.io/acme/cron:missing"
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound,
		appv1alpha1.DeployReasonParam{Name: "image", Value: img})
	app := sampleApp("nightly", "srv-cron", "tea-a")
	app.Spec.Type = appv1alpha1.TypeCronJob
	runID := ids.Derive(ids.CronRun, "nightly-pull-1")
	pullRow := store.ServiceEventRow{
		Key:              "fact:cron:srv-cron:nightly-pull-1:image_pull_failed",
		At:               now,
		Source:           store.EventSourceFact,
		FactType:         TypeImagePullFailed,
		Image:            img,
		ImagePullMessage: cause,
		ReasonCode:       store.EventReasonImagePullBackoff,
		FactRunID:        runID,
	}
	endedRow := store.ServiceEventRow{
		Key:        "fact:cron:srv-cron:nightly-pull-1:ended",
		At:         now,
		Source:     store.EventSourceFact,
		FactType:   TypeCronJobRunEnded,
		FactStatus: store.EventStatusFailed,
		ReasonCode: store.EventReasonImagePullBackoff,
		FactRunID:  runID,
	}
	pullEventID := ids.Derive(ids.Event, pullRow.Key)
	newSvc := func() *Service {
		st := &hydrationStore{fakeStore: &fakeStore{
			rows:   []store.ServiceEventRow{pullRow, endedRow},
			lookup: store.ServiceEventLookup{Event: pullRow, ServiceID: "srv-cron"},
		}}
		svc := newService(st, app)
		svc.Workspace = hydrationWorkspaces{}
		return svc
	}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
	type wireEvent struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Details struct {
			ImageURL     string `json:"imageURL"`
			Message      string `json:"message"`
			CronJobRunID string `json:"cronJobRunId"`
			Status       string `json:"status"`
			ReasonCode   string `json:"reasonCode"`
		} `json:"details"`
	}
	checkPair := func(surface string, got []wireEvent) {
		t.Helper()
		if len(got) != 2 {
			t.Fatalf("%s returned %d events, want 2: %+v", surface, len(got), got)
		}
		if got[0].Type != TypeImagePullFailed || got[0].Details.ImageURL != img || got[0].Details.Message != cause || got[0].Details.CronJobRunID != "" {
			t.Errorf("%s image_pull_failed = %+v, want imageURL %q, message %q, no cronJobRunId on wire", surface, got[0], img, cause)
		}
		if got[1].Type != TypeCronJobRunEnded || got[1].Details.Status != "unsuccessful" ||
			got[1].Details.CronJobRunID != runID || got[1].Details.ReasonCode != store.EventReasonImagePullBackoff {
			t.Errorf("%s cron_job_run_ended = %+v, want unsuccessful %s image_pull_backoff", surface, got[1], runID)
		}
	}

	// 1. REST list + GET /v1/events/{eventId}
	mux := http.NewServeMux()
	newSvc().RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/srv-cron/events", nil).WithContext(ctx))
	var restList []struct {
		Event wireEvent `json:"event"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST list status %d: %s (%v)", rec.Code, rec.Body, err)
	}
	checkPair("REST list", []wireEvent{restList[0].Event, restList[1].Event})

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+pullEventID, nil).WithContext(ctx))
	var restOne wireEvent
	if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST get status %d: %s (%v)", rec.Code, rec.Body, err)
	}
	if restOne.Type != TypeImagePullFailed || restOne.Details.ImageURL != img || restOne.Details.Message != cause {
		t.Errorf("REST get = %+v, want image_pull_failed for %s", restOne, img)
	}

	// 2. GraphQL serviceEvents + serviceEvent
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlList := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{serviceEvents(serviceId:"srv-cron"){type details{image message messageTemplate{code} cronJobRunId status reasonCode}}}`,
	})
	if len(gqlList.Errors) > 0 {
		t.Fatal(gqlList.Errors)
	}
	gqlItems := gqlList.Data.(map[string]any)["serviceEvents"].([]any)
	pullDetails := gqlItems[0].(map[string]any)["details"].(map[string]any)
	endedDetails := gqlItems[1].(map[string]any)["details"].(map[string]any)
	tpl, _ := pullDetails["messageTemplate"].(map[string]any)
	if pullDetails["image"] != img || pullDetails["message"] != cause || pullDetails["cronJobRunId"] != runID ||
		tpl["code"] != appv1alpha1.DeployReasonImageNotFound {
		t.Errorf("GraphQL image_pull_failed details = %v", pullDetails)
	}
	if endedDetails["status"] != store.EventStatusFailed || endedDetails["reasonCode"] != store.EventReasonImagePullBackoff ||
		endedDetails["cronJobRunId"] != runID {
		t.Errorf("GraphQL cron_job_run_ended details = %v", endedDetails)
	}
	gqlOne := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: fmt.Sprintf(`{serviceEvent(id:%q){type details{image message messageTemplate{code} cronJobRunId}}}`, pullEventID),
	})
	if len(gqlOne.Errors) > 0 {
		t.Fatal(gqlOne.Errors)
	}
	oneDetails := gqlOne.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any)
	if oneDetails["image"] != img || oneDetails["message"] != cause {
		t.Errorf("GraphQL serviceEvent details = %v", oneDetails)
	}

	// 3. MCP list_service_events, list_events, get_service_event
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	newSvc().RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	called, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_service_events", Arguments: map[string]any{"serviceId": "srv-cron"},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP list_service_events: %v %+v", err, called)
	}
	payload, _ := json.Marshal(called.StructuredContent)
	var mcpLegacy struct {
		Events []struct {
			Event wireEvent `json:"event"`
		} `json:"events"`
	}
	if err := json.Unmarshal(payload, &mcpLegacy); err != nil || len(mcpLegacy.Events) != 2 {
		t.Fatalf("MCP list_service_events = %s (%v)", payload, err)
	}
	checkPair("MCP list_service_events", []wireEvent{mcpLegacy.Events[0].Event, mcpLegacy.Events[1].Event})

	called, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_events", Arguments: map[string]any{"serviceId": "srv-cron"},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP list_events: %v %+v", err, called)
	}
	text := called.Content[0].(*mcp.TextContent)
	var mcpEvents []wireEvent
	if err := json.NewDecoder(strings.NewReader(text.Text)).Decode(&mcpEvents); err != nil {
		t.Fatalf("MCP list_events decode: %v", err)
	}
	checkPair("MCP list_events", mcpEvents)

	called, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_service_event", Arguments: map[string]any{"id": pullEventID},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP get_service_event: %v %+v", err, called)
	}
	payload, _ = json.Marshal(called.StructuredContent)
	var mcpOne struct {
		Event wireEvent `json:"event"`
	}
	if err := json.Unmarshal(payload, &mcpOne); err != nil || mcpOne.Event.Details.ImageURL != img || mcpOne.Event.Details.Message != cause {
		t.Errorf("MCP get_service_event = %s (%v)", payload, err)
	}
}

// TestCronRunEvictedAcrossSurfaces is w35/m933: a cron run ended by a platform
// disruption (API eviction, preemption, taint-manager deletion, or kubelet
// eviction) reads status unsuccessful and reason {"evicted":true} (never
// nonZeroExit or successful) across REST list, GET /v1/events/{eventId}
// (webhook hydration), GraphQL (serviceEvents, serviceEvent), and MCP
// (list_service_events, list_events, get_service_event).
func TestCronRunEvictedAcrossSurfaces(t *testing.T) {
	app := sampleApp("nightly", "srv-cron", "tea-a")
	app.Spec.Type = appv1alpha1.TypeCronJob
	runID := ids.Derive(ids.CronRun, "nightly-evicted-1")
	row := store.ServiceEventRow{
		Key:        "fact:cron:srv-cron:nightly-evicted-1:ended",
		At:         now,
		Source:     store.EventSourceFact,
		FactType:   TypeCronJobRunEnded,
		FactStatus: store.EventStatusFailed,
		ReasonCode: store.EventReasonEvicted,
		FactRunID:  runID,
	}
	eventID := ids.Derive(ids.Event, row.Key)
	newSvc := func() *Service {
		st := &hydrationStore{fakeStore: &fakeStore{
			rows:   []store.ServiceEventRow{row},
			lookup: store.ServiceEventLookup{Event: row, ServiceID: "srv-cron"},
		}}
		svc := newService(st, app)
		svc.Workspace = hydrationWorkspaces{}
		return svc
	}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})
	type wireEvent struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Details struct {
			CronJobRunID string          `json:"cronJobRunId"`
			Status       string          `json:"status"`
			Reason       json.RawMessage `json:"reason"`
		} `json:"details"`
	}
	const wantReason = `{"evicted":true}`
	checkOne := func(surface string, got wireEvent) {
		t.Helper()
		if got.Type != TypeCronJobRunEnded || got.Details.CronJobRunID != runID ||
			got.Details.Status != "unsuccessful" || string(got.Details.Reason) != wantReason {
			t.Errorf("%s = %+v (reason=%s), want cron_job_run_ended %s unsuccessful %s", surface, got, got.Details.Reason, runID, wantReason)
		}
	}

	// 1. REST list + GET /v1/events/{eventId} (webhook hydration)
	mux := http.NewServeMux()
	newSvc().RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/srv-cron/events", nil).WithContext(ctx))
	var restList []struct {
		Event wireEvent `json:"event"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil || rec.Code != http.StatusOK || len(restList) != 1 {
		t.Fatalf("REST list status %d: %s (%v)", rec.Code, rec.Body, err)
	}
	checkOne("REST list", restList[0].Event)

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
	var restOne wireEvent
	if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST get status %d: %s (%v)", rec.Code, rec.Body, err)
	}
	checkOne("REST get", restOne)

	// 2. GraphQL serviceEvents + serviceEvent
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	checkGQL := func(surface string, details map[string]any) {
		t.Helper()
		if details["cronJobRunId"] != runID || details["status"] != store.EventStatusFailed ||
			details["reasonCode"] != store.EventReasonEvicted || details["exitCode"] != nil {
			t.Errorf("%s details = %v, want %s failed evicted nil exitCode", surface, details, runID)
		}
	}
	listRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{serviceEvents(serviceId:"srv-cron"){details{cronJobRunId status reasonCode exitCode}}}`,
	})
	if len(listRes.Errors) > 0 {
		t.Fatal(listRes.Errors)
	}
	checkGQL("GraphQL serviceEvents", listRes.Data.(map[string]any)["serviceEvents"].([]any)[0].(map[string]any)["details"].(map[string]any))

	oneRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: fmt.Sprintf(`{serviceEvent(id:%q){details{cronJobRunId status reasonCode exitCode}}}`, eventID),
	})
	if len(oneRes.Errors) > 0 {
		t.Fatal(oneRes.Errors)
	}
	checkGQL("GraphQL serviceEvent", oneRes.Data.(map[string]any)["serviceEvent"].(map[string]any)["details"].(map[string]any))

	// 3. MCP list_service_events, list_events, get_service_event
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	newSvc().RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	called, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_service_events", Arguments: map[string]any{"serviceId": "srv-cron"},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP list_service_events: %v %+v", err, called)
	}
	payload, _ := json.Marshal(called.StructuredContent)
	var mcpLegacy struct {
		Events []struct {
			Event wireEvent `json:"event"`
		} `json:"events"`
	}
	if err := json.Unmarshal(payload, &mcpLegacy); err != nil || len(mcpLegacy.Events) != 1 {
		t.Fatalf("MCP list_service_events = %s (%v)", payload, err)
	}
	checkOne("MCP list_service_events", mcpLegacy.Events[0].Event)

	called, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_events", Arguments: map[string]any{"serviceId": "srv-cron"},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP list_events: %v %+v", err, called)
	}
	text := called.Content[0].(*mcp.TextContent)
	var mcpEvents []wireEvent
	if err := json.NewDecoder(strings.NewReader(text.Text)).Decode(&mcpEvents); err != nil || len(mcpEvents) != 1 {
		t.Fatalf("MCP list_events = %s (%v)", text.Text, err)
	}
	checkOne("MCP list_events", mcpEvents[0])

	called, err = session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_service_event", Arguments: map[string]any{"id": eventID},
	})
	if err != nil || called.IsError {
		t.Fatalf("MCP get_service_event: %v %+v", err, called)
	}
	payload, _ = json.Marshal(called.StructuredContent)
	var mcpOne struct {
		Event wireEvent `json:"event"`
	}
	if err := json.Unmarshal(payload, &mcpOne); err != nil {
		t.Fatalf("MCP get_service_event = %s (%v)", payload, err)
	}
	checkOne("MCP get_service_event", mcpOne.Event)
}
