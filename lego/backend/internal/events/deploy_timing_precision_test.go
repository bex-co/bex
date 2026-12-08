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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3-routine/211: deploy events must preserve sub-second precision in
// details.startedAt and details.finishedAt (matching deploys' RFC3339Nano
// formatting) across REST, GraphQL and MCP so elapsed durations computed by
// callers (such as the dashboard Events tab) agree with the Deploys tab when
// finishedAt.Nanosecond() < startedAt.Nanosecond().
func TestDeployEventTimingPreservesSubSecondPrecision(t *testing.T) {
	const (
		wantStarted  = "2026-11-29T15:15:42.715685Z"
		wantFinished = "2026-11-29T15:16:53.266217Z"
	)
	startedAt := time.Date(2026, 11, 29, 15, 15, 42, 715685000, time.UTC)
	finishedAt := time.Date(2026, 11, 29, 15, 16, 53, 266217000, time.UTC)

	serviceID := ids.New(ids.Service)
	deployID := ids.New(ids.Deploy)
	startedRow := store.ServiceEventRow{
		Key:        deployID + ":started",
		At:         startedAt,
		Source:     store.EventSourceDeploy,
		Phase:      store.EventPhaseStarted,
		DeployID:   deployID,
		Trigger:    store.TriggerAPI,
		StartedAt:  &startedAt,
		FinishedAt: &finishedAt,
	}
	endedRow := store.ServiceEventRow{
		Key:        deployID + ":ended",
		At:         finishedAt,
		Source:     store.EventSourceDeploy,
		Phase:      store.EventPhaseEnded,
		DeployID:   deployID,
		Status:     store.DeployLive,
		StartedAt:  &startedAt,
		FinishedAt: &finishedAt,
	}
	rows := []store.ServiceEventRow{endedRow, startedRow}
	endedEventID := ids.Derive(ids.Event, endedRow.Key)

	newSvc := func() *Service {
		svc := newService(&hydrationStore{fakeStore: &fakeStore{
			rows:   rows,
			lookup: store.ServiceEventLookup{Event: endedRow, ServiceID: serviceID},
		}}, sampleApp("web", serviceID, "tea-b"))
		svc.Workspace = hydrationWorkspaces{}
		return svc
	}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})

	assertTiming := func(t *testing.T, label string, details map[string]any) {
		t.Helper()
		if got := details["startedAt"]; got != wantStarted {
			t.Errorf("%s details.startedAt = %v, want %q", label, got, wantStarted)
		}
		if got := details["finishedAt"]; got != wantFinished {
			t.Errorf("%s details.finishedAt = %v, want %q", label, got, wantFinished)
		}
	}

	spec := rendertest.Load(t)

	t.Run("REST list-events", func(t *testing.T) {
		mux := http.NewServeMux()
		newSvc().RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+serviceID+"/events?startTime=2026-11-29T00:00:00Z", nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var page []struct {
			Event struct {
				Type    string         `json:"type"`
				Details map[string]any `json:"details"`
			} `json:"event"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page) != 2 {
			t.Fatalf("len(page) = %d, want 2", len(page))
		}
		for _, item := range page {
			assertTiming(t, "REST list "+item.Event.Type, item.Event.Details)
		}
		// Pinned Render OpenAPI schema validation: only the known deprecated
		// integer `status` omission on deploy_ended (row 0) may appear.
		got := rendertest.Validate(spec.Operation("list-events"), rec.Code, rec.Header(), rec.Body.Bytes())
		want := []string{"/0/event" + rendertest.MissingEventDetail(TypeDeployEnded, "status")}
		if !slices.Equal(got, want) {
			t.Errorf("list-events schema violations = %q, want %q", got, want)
		}
	})

	t.Run("REST retrieve-event", func(t *testing.T) {
		mux := http.NewServeMux()
		newSvc().RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+endedEventID, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var ev struct {
			Details map[string]any `json:"details"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &ev); err != nil {
			t.Fatal(err)
		}
		assertTiming(t, "REST retrieve deploy_ended", ev.Details)
		got := rendertest.Validate(spec.Operation("retrieve-event"), rec.Code, rec.Header(), rec.Body.Bytes())
		want := []string{rendertest.MissingEventDetail(TypeDeployEnded, "status")}
		if !slices.Equal(got, want) {
			t.Errorf("retrieve-event schema violations = %q, want %q", got, want)
		}
	})

	t.Run("GraphQL serviceEvents and serviceEvent", func(t *testing.T) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()})})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: fmt.Sprintf(`{
				serviceEvents(serviceId: %q, startTime: "2026-11-29T00:00:00Z") { type details { startedAt finishedAt } }
				serviceEvent(id: %q) { type details { startedAt finishedAt } }
			}`, serviceID, endedEventID),
		})
		if len(res.Errors) > 0 {
			t.Fatal(res.Errors)
		}
		raw, _ := json.Marshal(res.Data)
		var out struct {
			ServiceEvents []struct {
				Type    string         `json:"type"`
				Details map[string]any `json:"details"`
			} `json:"serviceEvents"`
			ServiceEvent struct {
				Type    string         `json:"type"`
				Details map[string]any `json:"details"`
			} `json:"serviceEvent"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if len(out.ServiceEvents) != 2 {
			t.Fatalf("len(serviceEvents) = %d, want 2", len(out.ServiceEvents))
		}
		for _, ev := range out.ServiceEvents {
			assertTiming(t, "GraphQL serviceEvents "+ev.Type, ev.Details)
		}
		assertTiming(t, "GraphQL serviceEvent "+out.ServiceEvent.Type, out.ServiceEvent.Details)
	})

	t.Run("MCP list_events, list_service_events and get_service_event", func(t *testing.T) {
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

		// list_events
		listRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_events",
			Arguments: map[string]any{"serviceId": serviceID, "startTime": "2026-11-29T00:00:00Z"},
		})
		if err != nil || listRes.IsError {
			t.Fatalf("list_events: %v %+v", err, listRes)
		}
		if len(listRes.Content) == 0 {
			t.Fatalf("list_events returned empty content")
		}
		tc, ok := listRes.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("list_events content[0] = %T, want *mcp.TextContent", listRes.Content[0])
		}
		jsonPart, _, _ := strings.Cut(tc.Text, "\n\n cursor: ")
		var listItems []struct {
			Type    string         `json:"type"`
			Details map[string]any `json:"details"`
		}
		if err := json.Unmarshal([]byte(jsonPart), &listItems); err != nil {
			t.Fatalf("decode list_events text: %v (%s)", err, tc.Text)
		}
		if len(listItems) != 2 {
			t.Fatalf("list_events len = %d, want 2", len(listItems))
		}
		for _, item := range listItems {
			assertTiming(t, "MCP list_events "+item.Type, item.Details)
		}

		// list_service_events
		legacyRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_service_events",
			Arguments: map[string]any{"serviceId": serviceID, "startTime": "2026-11-29T00:00:00Z"},
		})
		if err != nil || legacyRes.IsError {
			t.Fatalf("list_service_events: %v %+v", err, legacyRes)
		}
		legacyRaw, _ := json.Marshal(legacyRes.StructuredContent)
		var legacyOut struct {
			Events []struct {
				Event struct {
					Type    string         `json:"type"`
					Details map[string]any `json:"details"`
				} `json:"event"`
			} `json:"events"`
		}
		if err := json.Unmarshal(legacyRaw, &legacyOut); err != nil {
			t.Fatal(err)
		}
		if len(legacyOut.Events) != 2 {
			t.Fatalf("list_service_events len = %d, want 2", len(legacyOut.Events))
		}
		for _, item := range legacyOut.Events {
			assertTiming(t, "MCP list_service_events "+item.Event.Type, item.Event.Details)
		}

		// get_service_event
		getRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_service_event",
			Arguments: map[string]any{"id": endedEventID},
		})
		if err != nil || getRes.IsError {
			t.Fatalf("get_service_event: %v %+v", err, getRes)
		}
		getRaw, _ := json.Marshal(getRes.StructuredContent)
		var getOut struct {
			Event struct {
				Details map[string]any `json:"details"`
			} `json:"event"`
		}
		if err := json.Unmarshal(getRaw, &getOut); err != nil {
			t.Fatal(err)
		}
		assertTiming(t, "MCP get_service_event", getOut.Event.Details)
	})
}

func TestFormatTimeZeroSubSecondAndNil(t *testing.T) {
	if got := formatTime(nil); got != "" {
		t.Errorf("formatTime(nil) = %q, want empty", got)
	}
	whole := time.Date(2026, 11, 29, 15, 15, 42, 0, time.UTC)
	if got, want := formatTime(&whole), "2026-11-29T15:15:42Z"; got != want {
		t.Errorf("formatTime(whole) = %q, want %q", got, want)
	}
	micro := time.Date(2026, 11, 29, 15, 15, 42, 715685000, time.FixedZone("UTC+2", 2*3600))
	if got, want := formatTime(&micro), "2026-11-29T13:15:42.715685Z"; got != want {
		t.Errorf("formatTime(non-UTC micro) = %q, want %q", got, want)
	}
}
