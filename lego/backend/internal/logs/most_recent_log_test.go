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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m884: when a preset range comes back empty and nothing is searched,
// Render's log explorer asks `mostRecentLog` (its dashboard bundle's
// Logs-*.js, read 2026-12-09): its own `logs(query: {pageSize: 1, direction:
// BACKWARD, start, end})` over the plan's log window back from the moment it
// asks, for the explorer's scope and log type, and reads the one line's
// timestamp. It is an operation over `logs`, not a field of its own. bex's
// dashboard sends the same read through bex's `logs` field (its MostRecentLog
// document in dashboard/src/features/logs/api/logs.graphql), 30 days back,
// which the server floors at the plan's window. These pin that read for every
// scope the dashboard sends it for.

// mostRecentScopes are the explorers that ask: a service's Logs tab (on a
// log type and on All logs), a Postgres's and a Key Value's Logs tabs, and a
// project's Application Logs view, saved or not.
var mostRecentScopes = []string{
	`resource:"web", type:"app"`,
	`resource:"web"`,
	`resource:"` + postgresID + `"`,
	`resource:"` + keyValueID + `"`,
	`project:"prj-observed", type:"app"`,
	`project:"prj-observed", type:"app", filterDocument:{filters: [], version: 1}`,
}

// mostRecentService is web, a Postgres and a Key Value in workspace tea-a on
// plan, each in project prj-observed, with stored lines at the given ages
// behind Loki's own bounds and limit.
func mostRecentService(t *testing.T, plan string, ages ...time.Duration) (*Service, time.Time) {
	t.Helper()
	now := time.Now()
	stamps := make([]time.Time, len(ages))
	for i, age := range ages {
		stamps[i] = now.Add(-age)
	}
	store := exclusiveEndLoki(t, stamps)
	t.Cleanup(store.Close)

	tenant := map[string]string{core.LabelTenant: "tea-a"}
	app := sampleApp("web")
	app.Labels = tenant
	database := sampleDatabase(postgresID)
	database.Labels = tenant
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: keyValueID, Namespace: "default", Labels: tenant}}
	svc := newService(nil, app, podFor("web", webInst), database, databasePod(postgresID, postgresID+"-1"),
		kv, keyValuePod(keyValueID, keyValueID+"-0"))
	svc.History = NewLokiSource(store.URL, store.Client())
	svc.Plans = &tenantPlans{plan: plan}
	svc.Projects = &fakeProject{workspace: "tea-a", resources: []savedsearch.Resource{
		{ID: "web", Name: "storefront", Type: "web_service"},
		{ID: postgresID, Name: "orders-db", Type: savedsearch.KindPostgres},
		{ID: keyValueID, Name: "cache", Type: savedsearch.KindKeyValue},
	}}
	return svc, now
}

// readMostRecent runs the dashboard's MostRecentLog read for scope: 30 days
// back from now, one line.
func readMostRecent(svc *Service, scope string) (*graphql.Result, error) {
	schema, err := gqlSchema(svc)
	if err != nil {
		return nil, err
	}
	end := time.Now().UTC()
	query := fmt.Sprintf(`{ logs(%s, startTime:%q, endTime:%q, limit:1) { logs { timestamp } } }`,
		scope, end.Add(-30*day).Format(time.RFC3339Nano), end.Format(time.RFC3339Nano))
	return graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()}), nil
}

// newestStamps reads the MostRecentLog answer's timestamps for scope.
func newestStamps(t *testing.T, svc *Service, scope string) []time.Time {
	t.Helper()
	res, err := readMostRecent(svc, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %v", scope, res.Errors)
	}
	rows := res.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any)
	out := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		ts, err := time.Parse(time.RFC3339Nano, row.(map[string]any)["timestamp"].(string))
		if err != nil {
			t.Fatalf("%s: %v", scope, err)
		}
		out = append(out, ts)
	}
	return out
}

// The read answers the newest line in the plan's window, whatever older
// lines the window also holds: three hours ago, not two days or nine. The
// dashboard reads the first line; a project's resources that logged at the
// same instant come back together, as a page keeps a shared instant whole.
func TestMostRecentLogIsTheNewestLineInEveryScope(t *testing.T) {
	svc, now := mostRecentService(t, "hobby", 9*day, 3*time.Hour, 2*day)
	want := now.Add(-3 * time.Hour)
	for _, scope := range mostRecentScopes {
		got := newestStamps(t, svc, scope)
		if len(got) == 0 || slices.ContainsFunc(got, func(ts time.Time) bool { return !ts.Equal(want) }) {
			t.Errorf("%s: newest = %v, want %s", scope, got, want.UTC())
		}
	}
}

// A line the plan no longer keeps is not the newest log: on Hobby, nine days
// back answers no line (the explorer then says "No logs in the past 7
// days"), and on Pro the same line is the answer.
func TestMostRecentLogStopsAtThePlansWindow(t *testing.T) {
	for _, tc := range []struct {
		plan  string
		found bool
	}{
		{"hobby", false},
		{"pro", true},
	} {
		t.Run(tc.plan, func(t *testing.T) {
			svc, _ := mostRecentService(t, tc.plan, 20*day, 9*day)
			for _, scope := range mostRecentScopes {
				if got := newestStamps(t, svc, scope); (len(got) > 0) != tc.found {
					t.Errorf("%s on %s: newest = %v, want found=%v", scope, tc.plan, got, tc.found)
				}
			}
		})
	}
}

// A caller who may not read the scope's logs is answered as the explorer's
// own logs read answers them: a resource's read is refused, and a project
// view reads no line and names no resource.
func TestMostRecentLogRefusesAsLogsDoes(t *testing.T) {
	svc, _ := mostRecentService(t, "hobby", 3*time.Hour)
	svc.Base.Authz = denyLogChecker{}
	for _, scope := range mostRecentScopes {
		res, err := readMostRecent(svc, scope)
		if err != nil {
			t.Fatal(err)
		}
		project := strings.HasPrefix(scope, "project:")
		switch {
		case project && len(res.Errors) > 0:
			t.Errorf("%s: %v, want an empty page", scope, res.Errors)
		case project:
			if rows := res.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any); len(rows) != 0 {
				t.Errorf("%s: a caller without log access read %v", scope, rows)
			}
		case len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "forbidden"):
			t.Errorf("%s: errors %v, want the logs read's refusal", scope, res.Errors)
		}
	}
}
