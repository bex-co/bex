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
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestPGBuildAndPreDeployEventsReadTheirFraction reads, over real SQL, a
// deploy's build and pre-deploy events at the microsecond the operator now
// records those steps at (w37/069). Render's build_started, build_ended,
// pre_deploy_started and pre_deploy_ended read their time to the microsecond,
// trailing zeros trimmed (read live 2026-12-29: …T04:19:57.718395Z,
// …T04:20:07.5311Z, …T04:20:08.373257Z, …T04:20:14.208403Z), and so does each
// of bex's on REST's list-events and retrieve-event, GraphQL's serviceEvents
// and serviceEvent, and MCP's list_events and get_service_event. A failed
// build's end, which Render's reads to the whole second (…T04:21:14Z), reads
// none.
func TestPGBuildAndPreDeployEventsReadTheirFraction(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "step-fraction-"+uniqueRunSuffix(), store.PlanHobby, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "web", Repo: "https://github.com/render-examples/express-hello-world", Type: "web_service",
		Branch: "main", Port: 10000, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	dep := app.FirstDeployID
	at := time.Now().UTC().Truncate(time.Second)
	// stamp is t to the microsecond as the operator records it, read back as
	// the store reads it (stepTimes, recordedBuildRun).
	stamp := func(offset time.Duration, micros int) time.Time {
		t.Helper()
		parsed, err := time.Parse(time.RFC3339Nano, at.Add(offset).Add(time.Duration(micros)*time.Microsecond).Format(time.RFC3339Nano))
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	type want struct{ id, timestamp string }
	fact := func(f store.ServiceEventFact) want {
		t.Helper()
		f.AppID = app.ID
		if _, err := st.InsertServiceEventFact(ctx, f); err != nil {
			t.Fatal(err)
		}
		return want{ids.Derive(ids.Event, "fact:"+f.SourceKey), core.EventTimestamp(f.At)}
	}
	key := func(deploy string, typ store.ServiceEventFactType) string {
		return "deploy:" + deploy + ":" + string(typ)
	}
	failedDeploy := ids.New(ids.Deploy)
	// Newest first, as every list reads.
	wants := []want{
		fact(store.ServiceEventFact{SourceKey: key(failedDeploy, store.EventFactBuildEnded), Type: store.EventFactBuildEnded,
			At: stamp(-3*time.Minute, 0), DeployID: failedDeploy, Status: store.EventStatusFailed}),
		fact(store.ServiceEventFact{SourceKey: key(dep, store.EventFactPreDeployEnded), Type: store.EventFactPreDeployEnded,
			At: stamp(-4*time.Minute, 208403), DeployID: dep, Status: store.EventStatusSucceeded}),
		fact(store.ServiceEventFact{SourceKey: key(dep, store.EventFactPreDeployStarted), Type: store.EventFactPreDeployStarted,
			At: stamp(-4*time.Minute-6*time.Second, 373257), DeployID: dep}),
		fact(store.ServiceEventFact{SourceKey: key(dep, store.EventFactBuildEnded), Type: store.EventFactBuildEnded,
			At: stamp(-4*time.Minute-7*time.Second, 531100), DeployID: dep, Status: store.EventStatusSucceeded}),
		fact(store.ServiceEventFact{SourceKey: key(dep, store.EventFactBuildStarted), Type: store.EventFactBuildStarted,
			At: stamp(-4*time.Minute-17*time.Second, 718395), DeployID: dep}),
	}
	second := func(w want) string { return w.timestamp[len("2006-01-02T15:04:05"):] }
	for i, frac := range []string{"Z", ".208403Z", ".373257Z", ".5311Z", ".718395Z"} {
		if second(wants[i]) != frac {
			t.Fatalf("fixture: event %d reads %s, want the fraction %s", i, wants[i].timestamp, frac)
		}
	}

	cr := eventsApp()
	cr.Labels[store.LabelAppID], cr.Labels[core.LabelTenant] = app.ID, tenant.ID
	base := &core.Base{
		Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true},
		Workspace: fakeWorkspace{"client-1": tenant.ID, "user-x": tenant.ID},
		Clock:     func() time.Time { return at },
	}
	h, srv := serverWith(t, base, Deps{EventStore: st})
	cs := mcpSessionAs(t, srv, "user-x")
	types := []string{events.TypeBuildStarted, events.TypeBuildEnded, events.TypePreDeployStarted, events.TypePreDeployEnded}
	start, end := at.Add(-10*time.Minute).Format(time.RFC3339), at.Add(-time.Minute).Format(time.RFC3339)
	stamps := func(page []wireEvent) []want {
		out := make([]want, 0, len(page))
		for _, ev := range page {
			out = append(out, want{ev.ID, ev.Timestamp})
		}
		return out
	}

	query := url.Values{"type": {events.TypeBuildStarted + "," + events.TypeBuildEnded + "," + events.TypePreDeployStarted + "," + events.TypePreDeployEnded},
		"startTime": {start}, "endTime": {end}}
	res := do(t, h, http.MethodGet, "/v1/services/web/events?"+query.Encode(), testToken, "")
	var page []restEvent
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &page) != nil {
		t.Fatalf("REST list-events = %d: %s", res.Code, res.Body.String())
	}
	rest := make([]wireEvent, 0, len(page))
	for _, item := range page {
		rest = append(rest, item.Event)
	}
	if got := stamps(rest); !slices.Equal(got, wants) {
		t.Errorf("REST list-events = %v, want %v", got, wants)
	}

	gqlPage := gql(t, h, fmt.Sprintf(`{serviceEvents(serviceId:"web",type:%q,startTime:%q,endTime:%q){id timestamp}}`, query.Get("type"), start, end))
	var gqlEvents []wireEvent
	for _, raw := range gqlPage["serviceEvents"].([]any) {
		row := raw.(map[string]any)
		gqlEvents = append(gqlEvents, wireEvent{ID: row["id"].(string), Timestamp: row["timestamp"].(string)})
	}
	if got := stamps(gqlEvents); !slices.Equal(got, wants) {
		t.Errorf("GraphQL serviceEvents = %v, want %v", got, wants)
	}

	mcpEvents, _ := callRenderEvents(t, cs, map[string]any{"serviceId": "web", "eventTypes": types, "startTime": start, "endTime": end})
	if got := stamps(mcpEvents); !slices.Equal(got, wants) {
		t.Errorf("MCP list_events = %v, want %v", got, wants)
	}

	for _, w := range wants {
		res := do(t, h, http.MethodGet, "/v1/events/"+w.id, testToken, "")
		var ev wireEvent
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &ev) != nil {
			t.Fatalf("REST retrieve-event %s = %d: %s", w.id, res.Code, res.Body.String())
		}
		if ev.Timestamp != w.timestamp {
			t.Errorf("REST retrieve-event %s timestamp = %q, want %q", w.id, ev.Timestamp, w.timestamp)
		}
		one := gql(t, h, fmt.Sprintf(`{serviceEvent(id:%q){timestamp}}`, w.id))["serviceEvent"].(map[string]any)
		if got := one["timestamp"]; got != w.timestamp {
			t.Errorf("GraphQL serviceEvent %s timestamp = %v, want %q", w.id, got, w.timestamp)
		}
		if got := callGetServiceEvent(t, srv, w.id).Timestamp; got != w.timestamp {
			t.Errorf("MCP get_service_event %s timestamp = %q, want %q", w.id, got, w.timestamp)
		}
	}
}
