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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A read replica's id is a log resource of its own, as Render's replica Logs
// page reads its own id (w6/m1158): its lines alone, never its Postgres's nor
// a sibling replica's, labelled with its id, under its Postgres's
// authorization.
var (
	eastReplicaID   = core.ReadReplicaID(postgresID, "east")
	eastReplicaPod  = appv1alpha1.ReadReplicaClusterName(postgresID, "east") + "-1"
	westReplicaPod  = appv1alpha1.ReadReplicaClusterName(postgresID, "west") + "-1"
	primaryPostgres = postgresID + "-1"
)

func newReplicaLogService() *Service {
	database := sampleDatabase(postgresID)
	database.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "east"}, {Name: "west"}}
	return newService(map[string][]string{
		primaryPostgres: {"2026-07-05T00:00:01Z " + pgRecord(1, "LOG", "primary checkpoint")},
		eastReplicaPod:  {"2026-07-05T00:00:02Z " + pgRecord(2, "LOG", "east checkpoint")},
		westReplicaPod:  {"2026-07-05T00:00:03Z " + pgRecord(3, "LOG", "west checkpoint")},
	}, database,
		databasePod(postgresID, primaryPostgres),
		databasePod(appv1alpha1.ReadReplicaClusterName(postgresID, "east"), eastReplicaPod),
		databasePod(appv1alpha1.ReadReplicaClusterName(postgresID, "west"), westReplicaPod))
}

func assertOnlyEast(t *testing.T, surface, body string) {
	t.Helper()
	if !strings.Contains(body, "east checkpoint") {
		t.Errorf("%s lacks the replica's own line:\n%s", surface, body)
	}
	for _, other := range []string{"primary checkpoint", "west checkpoint"} {
		if strings.Contains(body, other) {
			t.Errorf("%s carries %q, another instance's line:\n%s", surface, other, body)
		}
	}
}

func TestReadReplicaLogsAreItsOwnOnEverySurface(t *testing.T) {
	svc := newReplicaLogService()

	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+eastReplicaID+"&startTime="+fixtureDay)
	var env renderLogList
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || len(env.Logs) != 1 {
		t.Fatalf("REST replica logs => %d %s", rec.Code, rec.Body.String())
	}
	assertOnlyEast(t, "REST", rec.Body.String())
	labels := map[string]string{}
	for _, label := range env.Logs[0].Labels {
		labels[label.Name] = label.Value
	}
	if labels["resource"] != eastReplicaID || labels[LabelType] != LogTypeApp || labels[LabelInstance] != ids.ServiceInstanceID(eastReplicaID, eastReplicaPod) {
		t.Fatalf("REST replica labels = %+v, want the replica's id and its own instance", labels)
	}

	values := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+eastReplicaID+"&label=instance&startTime="+fixtureDay)
	var got []string
	if values.Code != http.StatusOK || json.Unmarshal(values.Body.Bytes(), &got) != nil {
		t.Fatalf("REST replica instance values => %d %s", values.Code, values.Body.String())
	}
	if want := ids.ServiceInstanceID(eastReplicaID, eastReplicaPod); len(got) != 1 || got[0] != want {
		t.Fatalf("replica instance values = %v, want [%s]", got, want)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"`+eastReplicaID+`", startTime:"`+fixtureDay+`") { logs { message } } }`)
	raw, _ := json.Marshal(data)
	assertOnlyEast(t, "GraphQL", string(raw))

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{eastReplicaID}, "startTime": fixtureDay,
	}})
	if err != nil || result.IsError {
		t.Fatalf("MCP replica logs = %+v, err=%v", result, err)
	}
	assertOnlyEast(t, "MCP", result.Content[0].(*mcp.TextContent).Text)

	mux := http.NewServeMux()
	newReplicaLogService().RegisterREST(mux)
	tail := httptest.NewRecorder()
	serveSubscribe(mux, tail, httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource="+eastReplicaID, nil))
	if tail.Code != http.StatusOK {
		t.Fatalf("replica tail => %d %s", tail.Code, tail.Body.String())
	}
	assertOnlyEast(t, "the live tail", tail.Body.String())

	// The Postgres's own id still reads every one of its instances.
	primary := serveREST(newReplicaLogService(), http.MethodGet, "/v1/logs?resource="+postgresID+"&startTime="+fixtureDay)
	for _, line := range []string{"primary checkpoint", "east checkpoint", "west checkpoint"} {
		if !strings.Contains(primary.Body.String(), line) {
			t.Errorf("the Postgres's own read lacks %q: %s", line, primary.Body.String())
		}
	}
}

// The store reads a replica's own CNPG cluster by its exact label.
func TestReadReplicaHistorySelectsItsOwnCluster(t *testing.T) {
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"database":"` + appv1alpha1.ReadReplicaClusterName(postgresID, "east") + `","pod":"` + eastReplicaPod + `","container":"postgres","type":"app"}`,
		"values": `[["1751673601000000000","duration: 2100 ms statement: select 1"]]`,
	}))
	defer f.srv.Close()
	svc := newReplicaLogService()
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: eastReplicaID})
	if err != nil || len(entries) != 1 || entries[0].Labels["service"] != eastReplicaID {
		t.Fatalf("replica history = %+v, err=%v", entries, err)
	}
	if got, want := f.lastValues.Get("query"), `{namespace="default", database="`+appv1alpha1.ReadReplicaClusterName(postgresID, "east")+`"}`; got != want {
		t.Fatalf("replica selector = %q, want %q", got, want)
	}
}

// A replica renamed from "east" keeps it as its key (w6/m1160), so its id
// still reads its key's cluster, the lines from before the rename and after,
// and its new name is no id.
func TestARenamedReplicasLogsStayUnderItsID(t *testing.T) {
	database := sampleDatabase(postgresID)
	database.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "reports", Key: "east"}, {Name: "west"}}
	svc := newService(map[string][]string{
		primaryPostgres: {"2026-07-05T00:00:01Z " + pgRecord(1, "LOG", "primary checkpoint")},
		eastReplicaPod:  {"2026-07-05T00:00:02Z " + pgRecord(2, "LOG", "east checkpoint")},
		westReplicaPod:  {"2026-07-05T00:00:03Z " + pgRecord(3, "LOG", "west checkpoint")},
	}, database,
		databasePod(postgresID, primaryPostgres),
		databasePod(appv1alpha1.ReadReplicaClusterName(postgresID, "east"), eastReplicaPod),
		databasePod(appv1alpha1.ReadReplicaClusterName(postgresID, "west"), westReplicaPod))
	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+eastReplicaID+"&startTime="+fixtureDay)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST renamed replica logs => %d %s", rec.Code, rec.Body.String())
	}
	assertOnlyEast(t, "REST", rec.Body.String())
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+core.ReadReplicaID(postgresID, "reports")+"&startTime="+fixtureDay); rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "checkpoint") {
		t.Errorf("the new name read lines: %s", rec.Body.String())
	}
}

// A replica is refused exactly as its Postgres is: a name the Postgres does
// not declare is absent, a caller its workspace denies and a key without
// can_view_logs get the Postgres's own refusal, on every route.
func TestReadReplicaLogsAreAuthorizedAsItsPostgres(t *testing.T) {
	for _, route := range []string{"/v1/logs?", "/v1/logs/values?label=level&", "/v1/logs/subscribe?"} {
		svc := newReplicaLogService()
		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		serveSubscribe(mux, rec, httptest.NewRequest(http.MethodGet, route+"resource="+core.ReadReplicaID(postgresID, "north"), nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s an undeclared replica => %d %s, want 404", route, rec.Code, rec.Body.String())
		}

		denied := newReplicaLogService()
		denied.Base.Authz = denyLogChecker{}
		for _, resource := range []string{postgresID, eastReplicaID} {
			rec := httptest.NewRecorder()
			mux := http.NewServeMux()
			denied.RegisterREST(mux)
			serveSubscribe(mux, rec, httptest.NewRequest(http.MethodGet, route+"resource="+resource, nil))
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s%s without can_view_logs => %d, want 403", route, resource, rec.Code)
			}
		}
	}

	database := sampleDatabase(postgresID)
	database.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelWorkspace: "tea-other"}
	database.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "east"}}
	svc := newService(nil, database)
	svc.Base.Workspace = homeWorkspaceOnly{}
	called := false
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) {
		called = true
		return nil, nil
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	statusOf := func(resource string) int {
		rec := httptest.NewRecorder()
		serveSubscribe(mux, rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+resource, nil).WithContext(ctx))
		return rec.Code
	}
	if primary, replica := statusOf(postgresID), statusOf(eastReplicaID); replica != primary || replica < 400 {
		t.Fatalf("another workspace's replica => %d, its Postgres => %d; want the Postgres's refusal", replica, primary)
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ logs(resource:"` + eastReplicaID + `") { logs { message } } }`, Context: ctx})
	if len(result.Errors) == 0 {
		t.Fatal("GraphQL read another workspace's replica's logs")
	}
	if called {
		t.Fatal("the store was read before the replica's Postgres was authorized")
	}
}
