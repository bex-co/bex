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
	"reflect"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/260: a deploy trigger answers Render's withApiKey and userAgent on
// GraphQL, on every event that carries one, and a manual deploy a token
// opened is not a Dashboard click there. Render's public event trigger has
// neither member, so REST (and MCP, which serializes through the same
// toRenderEvent) sends what it always did.
func TestDeployTriggerNamesItsAPIClient(t *testing.T) {
	const agent = "render-cli/2.1.0 (darwin; arm64)"
	deploy := func(trigger string, withKey bool, userAgent string) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "dep-1:started", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseStarted,
			DeployID: "dep-1", Trigger: trigger, Caller: "user-x", TriggeredWithAPIKey: withKey, TriggerUserAgent: userAgent}
	}
	plan := deploy(store.TriggerSettingsChange, false, "")
	plan.UpdatedProperty = "Plan"
	fact := func(factType store.ServiceEventFactType) store.ServiceEventRow {
		return store.ServiceEventRow{Key: "fact:" + string(factType), At: now, Source: store.EventSourceFact, FactType: string(factType),
			DeployID: "dep-1", Trigger: store.TriggerAPI, Caller: "user-x", TriggeredWithAPIKey: true, TriggerUserAgent: agent}
	}
	for _, tc := range []struct {
		name       string
		row        store.ServiceEventRow
		withKey    bool
		userAgent  any // GraphQL's: null when no client was recorded
		manual     bool
		restManual bool
	}{
		{"a compute plan edit", plan, false, nil, false, false},
		{"a historical settings edit", deploy(store.TriggerSettingsChange, false, ""), false, nil, false, false},
		{"an environment edit", deploy(store.TriggerConfigChange, false, ""), false, nil, false, false},
		{"an API deploy", deploy(store.TriggerAPI, true, agent), true, agent, false, false},
		{"an API deploy that sent no agent", deploy(store.TriggerAPI, true, ""), true, nil, false, false},
		{"a manual deploy a token opened", deploy(store.TriggerManual, true, agent), true, agent, false, true},
		{"a Dashboard manual deploy", deploy(store.TriggerManual, false, ""), false, nil, true, true},
		{"a git push", deploy(store.TriggerNewCommit, false, ""), false, nil, false, false},
		{"build_started", fact(store.EventFactBuildStarted), true, agent, false, false},
		{"pipeline_minutes_exhausted", fact(store.EventFactPipelineMinutesExhausted), true, agent, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eventID := ids.Derive(ids.Event, tc.row.Key)
			newSvc := func() *Service {
				svc := newService(&hydrationStore{fakeStore: &fakeStore{lookup: store.ServiceEventLookup{Event: tc.row, ServiceID: "srv-1"}}},
					sampleApp("web", "srv-1", "tea-b"))
				svc.Workspace = hydrationWorkspaces{}
				return svc
			}
			ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user", Method: "session"})

			schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: newSvc().GraphQLQuery()})})
			if err != nil {
				t.Fatal(err)
			}
			result := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: fmt.Sprintf(`{serviceEvent(id:%q){details{trigger{withApiKey userAgent manual updatedProperty envUpdated}}}}`, eventID)})
			if len(result.Errors) > 0 {
				t.Fatal(result.Errors)
			}
			var gql struct {
				ServiceEvent struct {
					Details struct {
						Trigger map[string]any `json:"trigger"`
					} `json:"details"`
				} `json:"serviceEvent"`
			}
			raw, _ := json.Marshal(result.Data)
			if err := json.Unmarshal(raw, &gql); err != nil {
				t.Fatal(err)
			}
			var property any
			if tc.row.UpdatedProperty != "" {
				property = tc.row.UpdatedProperty
			}
			envUpdated := tc.row.Trigger == store.TriggerConfigChange
			want := map[string]any{"withApiKey": tc.withKey, "userAgent": tc.userAgent, "manual": tc.manual,
				"updatedProperty": property, "envUpdated": envUpdated}
			if got := gql.ServiceEvent.Details.Trigger; !reflect.DeepEqual(got, want) {
				t.Errorf("GraphQL trigger = %v, want %v", got, want)
			}

			mux := http.NewServeMux()
			newSvc().RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+eventID, nil).WithContext(ctx))
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			var rest struct {
				Details struct {
					Trigger map[string]any `json:"trigger"`
				} `json:"details"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
				t.Fatal(err)
			}
			if rest.Details.Trigger["manual"] != tc.restManual {
				t.Errorf("REST trigger.manual = %v, want %v", rest.Details.Trigger["manual"], tc.restManual)
			}
			if got, present := rest.Details.Trigger["updatedProperty"]; present != (property != nil) || got != property {
				t.Errorf("REST trigger.updatedProperty = %v (present %v), want %v", got, present, property)
			}
			if got := rest.Details.Trigger["envUpdated"]; got != envUpdated {
				t.Errorf("REST trigger.envUpdated = %v, want %v", got, envUpdated)
			}
			for _, member := range []string{"withApiKey", "userAgent"} {
				if _, present := rest.Details.Trigger[member]; present {
					t.Errorf("REST sends trigger.%s, which Render's event has not: %s", member, rec.Body)
				}
			}
		})
	}
}
