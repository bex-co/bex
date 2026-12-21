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

package deploys

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestGraphQLDeployUnsetTimesAreNull (w3-routine/251): GraphQL answers an
// open deploy's startedAt and finishedAt, and a deploy's unresolved
// commitCreatedAt, as null, the way REST omits them, never as "". A client
// that hands such a field to a time argument (the deploy page's
// serviceEvents(endTime:)) must not send a bound the argument refuses. Once
// set, each is an RFC3339 instant, the same string REST answers.
func TestGraphQLDeployUnsetTimesAreNull(t *testing.T) {
	created := time.Date(2026, 12, 12, 5, 24, 19, 893017000, time.UTC)
	started := created.Add(4 * time.Second)
	finished := created.Add(70*time.Second + 250*time.Millisecond)
	authored := created.Add(-time.Hour)
	ds := newFakeStore()
	ds.byApp["srv-1"] = []store.Deploy{
		{ID: "dep-closed", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployLive,
			Commit: "abc1234", CommitAuthorAt: &authored, StartedAt: &started, FinishedAt: &finished,
			CreatedAt: created.Add(-time.Hour), UpdatedAt: finished},
		{ID: "dep-open", AppID: "srv-1", Trigger: store.TriggerAPI, Status: store.DeployBuildInProgress,
			CreatedAt: created, UpdatedAt: created},
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	times := []string{"startedAt", "finishedAt", "commitCreatedAt"}

	res := graphql.Do(graphql.Params{Schema: testSchema(t, svc), Context: context.Background(), RequestString: `{
		open: deploy(serviceId: "web", deployId: "dep-open") { startedAt finishedAt commitCreatedAt }
		closed: deploy(serviceId: "web", deployId: "dep-closed") { startedAt finishedAt commitCreatedAt }
		deploys(serviceId: "web") { id startedAt finishedAt commitCreatedAt }
	}`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	data := res.Data.(map[string]any)
	got := map[string]map[string]any{
		"deploy dep-open":   data["open"].(map[string]any),
		"deploy dep-closed": data["closed"].(map[string]any),
	}
	for _, d := range data["deploys"].([]any) {
		row := d.(map[string]any)
		got["deploys "+row["id"].(string)] = row
	}
	if len(got) != 4 {
		t.Fatalf("GraphQL rows = %v, want both deploys from deploy and deploys", got)
	}

	// REST's deploy object for the same rows: its omission is the unset
	// answer, its strings the set one.
	do := newRESTHarness(t, svc)
	rest := map[string]map[string]any{}
	for _, id := range []string{"dep-open", "dep-closed"} {
		var raw map[string]any
		if err := json.Unmarshal(do("GET", "/v1/services/web/deploys/"+id).Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		commit, _ := raw["commit"].(map[string]any)
		rest[id] = map[string]any{"startedAt": raw["startedAt"], "finishedAt": raw["finishedAt"], "commitCreatedAt": commit["createdAt"]}
	}

	for _, label := range []string{"deploy dep-open", "deploys dep-open"} {
		for _, field := range times {
			v, ok := got[label][field]
			if !ok || v != nil {
				t.Errorf("GraphQL %s %s = %#v (present %v), want null", label, field, v, ok)
			}
			if r := rest["dep-open"][field]; r != nil {
				t.Errorf("REST dep-open %s = %#v, want omitted", field, r)
			}
		}
	}
	want := map[string]time.Time{"startedAt": started, "finishedAt": finished, "commitCreatedAt": authored}
	for _, label := range []string{"deploy dep-closed", "deploys dep-closed"} {
		for _, field := range times {
			s, ok := got[label][field].(string)
			at, err := time.Parse(time.RFC3339, s)
			if !ok || err != nil || !at.Equal(want[field]) {
				t.Errorf("GraphQL %s %s = %#v, want RFC3339 %s", label, field, got[label][field], want[field].Format(time.RFC3339Nano))
			}
			if r := rest["dep-closed"][field]; r != s {
				t.Errorf("GraphQL %s %s = %q, REST answers %#v", label, field, s, r)
			}
		}
	}
}
