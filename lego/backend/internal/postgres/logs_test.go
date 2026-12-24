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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// staticPodLogs returns a PodLogSource that maps pod names to fixed log lines.
func staticPodLogs(podLines map[string]string) core.PodLogSource {
	return func(_ context.Context, _, pod, _ string, _ int64) (io.ReadCloser, error) {
		lines, ok := podLines[pod]
		if !ok {
			return nil, errors.New("no such pod")
		}
		return io.NopCloser(strings.NewReader(lines)), nil
	}
}

func seedPods(t *testing.T, svc *Service, dbName string, podNames ...string) {
	t.Helper()
	for _, name := range podNames {
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: "default",
				Labels:    map[string]string{core.PodLabelCNPGCluster: dbName},
			},
		}
		if err := svc.Client.Create(context.Background(), pod); err != nil {
			t.Fatalf("seed pod %s: %v", name, err)
		}
	}
}

func TestQueryDatabaseLogsNoSource(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	// PodLogs intentionally not wired.
	_, err := svc.QueryDatabaseLogs(context.Background(), "my-pg", DatabaseLogQuery{})
	if !errors.Is(err, core.ErrLogsUnavailable) {
		t.Errorf("QueryDatabaseLogs without PodLogs = %v, want ErrLogsUnavailable", err)
	}
}

func TestQueryDatabaseLogsDelegatesWhenDurableSourceIsWired(t *testing.T) {
	id := ids.New(ids.Postgres)
	want := DatabaseLogEntry{Message: "durable", Labels: map[string]string{"service": id}}
	var gotName string
	var gotQuery DatabaseLogQuery
	svc := &Service{DatabaseLogs: func(_ context.Context, name string, q DatabaseLogQuery) ([]DatabaseLogEntry, error) {
		gotName, gotQuery = name, q
		return []DatabaseLogEntry{want}, nil
	}}
	query := DatabaseLogQuery{Search: "checkpoint", Limit: 7, Instance: []string{"db-1"}}
	entries, err := svc.QueryDatabaseLogs(context.Background(), id, query)
	if err != nil {
		t.Fatalf("QueryDatabaseLogs: %v", err)
	}
	if gotName != id || gotQuery.Search != query.Search || gotQuery.Limit != query.Limit || gotQuery.Instance[0] != query.Instance[0] {
		t.Fatalf("delegate got name=%q query=%+v, want name=%q query=%+v", gotName, gotQuery, id, query)
	}
	if len(entries) != 1 || entries[0].Message != want.Message || entries[0].Labels["service"] != id {
		t.Fatalf("delegate entries = %+v, want %+v", entries, want)
	}
}

func TestQueryDatabaseLogsUnknownDatabase(t *testing.T) {
	svc, _ := newService()
	svc.PodLogs = staticPodLogs(nil)
	_, err := svc.QueryDatabaseLogs(context.Background(), "no-such-db", DatabaseLogQuery{})
	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("QueryDatabaseLogs unknown db = %v, want ErrNotFound", err)
	}
}

func TestQueryDatabaseLogsReturnsParsedLines(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	seedPods(t, svc, "my-pg", "my-pg-1", "my-pg-2")

	podLines := map[string]string{
		"my-pg-1": "2026-07-15T10:00:00.000000000Z LOG: checkpoint starting: time\n2026-07-15T10:00:01.000000000Z LOG: checkpoint complete\n",
		"my-pg-2": "2026-07-15T09:59:00.000000000Z LOG: autovacuum: VACUUM my_table\n",
	}
	svc.PodLogs = staticPodLogs(podLines)

	entries, err := svc.QueryDatabaseLogs(context.Background(), "my-pg", DatabaseLogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs: %v", err)
	}
	// All 3 lines from both pods, sorted by timestamp.
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(entries), entries)
	}
	// Oldest first: my-pg-2's 09:59 line, then my-pg-1's two 10:00 lines.
	if !strings.Contains(entries[0].Timestamp, "09:59") {
		t.Errorf("entries[0] should be the oldest: %+v", entries[0])
	}
	// Labels set correctly.
	if entries[0].Labels["instance"] != "my-pg-2" {
		t.Errorf("entries[0].Labels[instance] = %q, want my-pg-2", entries[0].Labels["instance"])
	}
	if entries[0].Labels["type"] != "app" {
		t.Errorf("entries[0].Labels[type] = %q, want Render's app (w6/326)", entries[0].Labels["type"])
	}
}

func TestQueryDatabaseLogsInstanceFilter(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	seedPods(t, svc, "my-pg", "my-pg-1", "my-pg-2")

	podLines := map[string]string{
		"my-pg-1": "2026-07-15T10:00:00.000000000Z LOG: from-1\n",
		"my-pg-2": "2026-07-15T10:00:01.000000000Z LOG: from-2\n",
	}
	svc.PodLogs = staticPodLogs(podLines)

	entries, err := svc.QueryDatabaseLogs(context.Background(), "my-pg", DatabaseLogQuery{Instance: []string{"my-pg-1"}})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs: %v", err)
	}
	if len(entries) != 1 || entries[0].Labels["instance"] != "my-pg-1" {
		t.Errorf("instance filter = %+v, want one entry from my-pg-1", entries)
	}
}

func TestQueryDatabaseLogsTextFilter(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	seedPods(t, svc, "my-pg", "my-pg-1")

	podLines := map[string]string{
		"my-pg-1": "2026-07-15T10:00:00.000000000Z LOG: checkpoint complete\n2026-07-15T10:00:01.000000000Z LOG: autovacuum ran\n",
	}
	svc.PodLogs = staticPodLogs(podLines)

	entries, err := svc.QueryDatabaseLogs(context.Background(), "my-pg", DatabaseLogQuery{Search: "checkpoint"})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs: %v", err)
	}
	if len(entries) != 1 || !strings.Contains(entries[0].Message, "checkpoint") {
		t.Errorf("text filter = %+v, want only the checkpoint line", entries)
	}
}

func TestGQLDatabaseLogEntryExposesInstanceAndType(t *testing.T) {
	// Regression for w2/m50: databaseLogGQLType previously omitted "instance"
	// and "type" even though the service layer populated Labels with both. This
	// test drives the real GraphQL schema to confirm the fields are present and
	// correctly resolved.
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	seedPods(t, svc, "my-pg", "my-pg-1")
	svc.PodLogs = staticPodLogs(map[string]string{
		"my-pg-1": "2026-07-16T12:00:00.000000000Z LOG: checkpoint complete\n",
	})
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "any", Method: "session"})
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `{ databaseLogs(id:"my-pg") { timestamp message instance type } }`,
		Context:       ctx,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql databaseLogs: %v", res.Errors)
	}
	rows, _ := res.Data.(map[string]any)["databaseLogs"].([]any)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	row := rows[0].(map[string]any)
	if row["instance"] != "my-pg-1" {
		t.Errorf("instance = %v, want my-pg-1", row["instance"])
	}
	if row["type"] != "app" {
		t.Errorf("type = %v, want Render's app (w6/326)", row["type"])
	}
}

func TestQueryDatabaseLogsCrossWorkspaceIsNotFound(t *testing.T) {
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	seedDatabase(t, cl, "my-pg")
	// Label the DB as belonging to tea-a.
	db := &appv1alpha1.Database{}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "my-pg"}, db); err != nil {
		t.Fatalf("get db: %v", err)
	}
	db.Labels = map[string]string{core.LabelTenant: "tea-a"}
	if err := cl.Update(context.Background(), db); err != nil {
		t.Fatalf("update db labels: %v", err)
	}

	svcOther := &Service{Base: &core.Base{Client: svc.Client, Namespace: "default", Workspace: fakeWorkspace{"user-b": "tea-b"}}}
	svcOther.PodLogs = staticPodLogs(nil)

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-b", Method: "session"})
	_, err := svcOther.QueryDatabaseLogs(ctx, "my-pg", DatabaseLogQuery{})
	if !errors.Is(err, core.ErrForbidden) {
		t.Errorf("cross-workspace QueryDatabaseLogs = %v, want ErrForbidden", err)
	}
}

func TestDatabaseLogsLimitBoundsAcrossSurfaces(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "my-pg")
	seedPods(t, svc, "my-pg", "my-pg-1")
	svc.PodLogs = staticPodLogs(map[string]string{
		"my-pg-1": "2026-07-16T12:00:00.000000000Z LOG: checkpoint complete\n",
	})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "any", Method: "session"})

	// MCP get_postgres_logs
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{0, -5, 101} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_postgres_logs", Arguments: map[string]any{
			"postgresId": "my-pg", "limit": bad,
		}})
		if err != nil || !res.IsError {
			t.Errorf("MCP get_postgres_logs limit=%d = %+v, %v; want error", bad, res, err)
		}
	}
	for _, args := range []map[string]any{
		{"postgresId": "my-pg"},
		{"postgresId": "my-pg", "limit": 1},
		{"postgresId": "my-pg", "limit": 100},
	} {
		if res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_postgres_logs", Arguments: args}); err != nil || res.IsError {
			t.Errorf("MCP get_postgres_logs %v = %+v, %v; want success", args, res, err)
		}
	}

	// GraphQL databaseLogs
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int{0, -5, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: fmt.Sprintf(`{ databaseLogs(id:"my-pg", limit:%d) { message } }`, bad),
			Context:       ctx,
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL databaseLogs limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}
	}
	for _, q := range []string{
		`{ databaseLogs(id:"my-pg") { message } }`,
		`{ databaseLogs(id:"my-pg", limit:1) { message } }`,
		`{ databaseLogs(id:"my-pg", limit:100) { message } }`,
	} {
		if res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx}); len(res.Errors) > 0 {
			t.Errorf("GraphQL %s errors = %v", q, res.Errors)
		}
	}

	// REST GET /v1/postgres/{id}/logs
	for _, bad := range []string{"", "0", "-5", "101"} { // "" is `?limit=`: present, refused (w2/m1039)
		rec := serveREST(svc, http.MethodGet, "/v1/postgres/my-pg/logs?limit="+bad, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("REST postgres logs limit=%s = %d %s, want 400", bad, rec.Code, rec.Body)
		}
	}
	if rec := serveREST(svc, http.MethodGet, "/v1/postgres/my-pg/logs?limit=100", ""); rec.Code != http.StatusOK {
		t.Errorf("REST postgres logs limit=100 = %d %s, want 200", rec.Code, rec.Body)
	}
}

// w34-routine/127: Postgres log endpoints must only delegate canonical dpg- IDs
// to the generic logs backend; passing srv- or red- IDs must return not-found
// across REST, GraphQL, and MCP without ever invoking s.DatabaseLogs.
func TestQueryDatabaseLogsRejectsNonPostgresIDsAcrossSurfaces(t *testing.T) {
	svc, _ := newService()
	delegated := 0
	pgID := ids.New(ids.Postgres)
	svc.DatabaseLogs = func(_ context.Context, name string, _ DatabaseLogQuery) ([]DatabaseLogEntry, error) {
		delegated++
		return []DatabaseLogEntry{{Message: "pg-log", Labels: map[string]string{"service": name}}}, nil
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()

	nonPG := []string{ids.New(ids.Service), ids.New(ids.KeyValue)}
	for _, badID := range nonPG {
		if _, err := svc.QueryDatabaseLogs(ctx, badID, DatabaseLogQuery{Limit: 2}); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("QueryDatabaseLogs(%s) = %v, want ErrNotFound", badID, err)
		}
		if rec := serveREST(svc, http.MethodGet, "/v1/postgres/"+badID+"/logs?limit=2", ""); rec.Code != http.StatusNotFound {
			t.Errorf("REST GET /v1/postgres/%s/logs = %d %s, want 404", badID, rec.Code, rec.Body)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ databaseLogs(id:%q, limit:2) { message } }`, badID),
		})
		if len(res.Errors) == 0 {
			t.Errorf("GraphQL databaseLogs(%s) succeeded, want not-found error", badID)
		}
		mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_postgres_logs",
			Arguments: map[string]any{"postgresId": badID, "limit": 2},
		})
		if err != nil || !mcpRes.IsError {
			t.Errorf("MCP get_postgres_logs(%s) = %+v, %v; want error", badID, mcpRes, err)
		}
	}
	if delegated != 0 {
		t.Fatalf("DatabaseLogs delegate called %d times for non-Postgres IDs, want 0", delegated)
	}

	// Positive control: canonical dpg- ID still delegates cleanly.
	entries, err := svc.QueryDatabaseLogs(ctx, pgID, DatabaseLogQuery{Limit: 2})
	if err != nil || len(entries) != 1 || entries[0].Message != "pg-log" || delegated != 1 {
		t.Fatalf("QueryDatabaseLogs(%s) = %+v, err=%v, delegated=%d; want 1 delegated entry", pgID, entries, err, delegated)
	}
}

// A read addressed to a read replica's derived id resolves the replica
// itself, as the generic logs read does (authorizeLogDatabase in the logs
// package): the replica-addressed postgres logs read returned only the
// replica cluster's pods, never 404 and never the primary's or a sibling
// replica's lines. The primary id keeps reading every cluster's pods.
func TestQueryDatabaseLogsOnReplicaIDReadsReplicaPodsOnly(t *testing.T) {
	svc, primaryID, eastID := newReplicaTestService(t)
	ctx := ctxAs("user-a")
	seedPods(t, svc, primaryID, "primary-1")
	seedPods(t, svc, appv1alpha1.ReadReplicaClusterName(primaryID, "east"), "east-1")
	seedPods(t, svc, appv1alpha1.ReadReplicaClusterName(primaryID, "west"), "west-1")
	podLines := map[string]string{
		"primary-1": "2026-07-15T10:00:00.000000000Z LOG: primary line\n",
		"east-1":    "2026-07-15T10:00:01.000000000Z LOG: east line\n",
		"west-1":    "2026-07-15T10:00:02.000000000Z LOG: west line\n",
	}
	svc.PodLogs = staticPodLogs(podLines)

	entries, err := svc.QueryDatabaseLogs(ctx, eastID, DatabaseLogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs(replica) = %v, want the replica's own lines", err)
	}
	if len(entries) != 1 || entries[0].Labels["instance"] != "east-1" || !strings.Contains(entries[0].Message, "east line") {
		t.Fatalf("replica logs = %+v, want only east-1's line", entries)
	}

	// The primary id reads every cluster, as the generic logs read does.
	entries, err = svc.QueryDatabaseLogs(ctx, primaryID, DatabaseLogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs(primary) = %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("primary logs = %d entries, want all 3 pods' lines", len(entries))
	}

	// An unknown replica key 404s.
	if _, err := svc.QueryDatabaseLogs(ctx, core.ReadReplicaID(primaryID, "nope"), DatabaseLogQuery{Limit: 10}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("QueryDatabaseLogs(unknown replica) = %v, want ErrNotFound", err)
	}
}

// With the durable source wired, a replica id delegates to it unchanged —
// the generic logs core resolves and filters the replica itself — instead
// of falling through to the direct pod path, which answered 404.
func TestQueryDatabaseLogsDelegatesReplicaIDWhenDurableSourceIsWired(t *testing.T) {
	replicaID := core.ReadReplicaID(ids.New(ids.Postgres), "east")
	want := DatabaseLogEntry{Message: "durable", Labels: map[string]string{"service": replicaID}}
	var gotName string
	svc := &Service{DatabaseLogs: func(_ context.Context, name string, _ DatabaseLogQuery) ([]DatabaseLogEntry, error) {
		gotName = name
		return []DatabaseLogEntry{want}, nil
	}}
	entries, err := svc.QueryDatabaseLogs(context.Background(), replicaID, DatabaseLogQuery{Limit: 7})
	if err != nil {
		t.Fatalf("QueryDatabaseLogs(replica) = %v, want delegation", err)
	}
	if gotName != replicaID || len(entries) != 1 || entries[0].Message != want.Message {
		t.Fatalf("delegate got name=%q entries=%+v, want name=%q and %+v", gotName, entries, replicaID, want)
	}
}
