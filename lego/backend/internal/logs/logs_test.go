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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// gqlSchema builds a Query-only schema from the logs fragment; runQuery runs a
// query against it and returns the data map (failing on any GraphQL error).
func gqlSchema(svc *Service) (graphql.Schema, error) {
	return graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
}

func runQuery(t *testing.T, schema graphql.Schema, query string) map[string]any {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql errors: %v", res.Errors)
	}
	data, _ := res.Data.(map[string]any)
	return data
}

const webInst = "web-1"

func testScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return scheme
}

func sampleApp(name string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
}

const postgresID = "dpg-c185th5c2rvvnhbfiltg"

func sampleDatabase(name string) *appv1alpha1.Database {
	return &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
}

func databasePod(database, name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", Labels: map[string]string{core.PodLabelCNPGCluster: database},
	}}
}

func keyValuePod(keyValue, name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", Labels: map[string]string{core.PodLabelKeyValue: keyValue},
	}}
}

func podFor(app, name string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", Labels: map[string]string{core.PodLabelApp: app},
	}}
}

func buildPodFor(app, name, namespace, container string, created time.Time) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              name,
			Namespace:         namespace,
			Labels:            map[string]string{appv1alpha1.LabelBuild: app},
			CreationTimestamp: metav1.NewTime(created),
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: container}}},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  container,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			}},
		},
	}
}

// staticLogs serves canned, timestamped lines per pod.
func staticLogs(lines map[string][]string) PodLogSource {
	return func(_ context.Context, _, pod, _ string, _ int64) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(strings.Join(lines[pod], "\n"))), nil
	}
}

func staticLogStream(lines map[string][]string) PodLogStream {
	return func(_ context.Context, _, pod, _ string, _ time.Time) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(strings.Join(lines[pod], "\n"))), nil
	}
}

// serveSubscribe serves one request through h into rec. An app tail no longer
// ends on its own when its pods' logs run out (w1/m146), so the test is the
// client that disconnects: after the canned lines have had time to be written,
// the request context is cancelled and the handler's return is awaited before
// rec is read. A request that ends by itself returns straight away.
//
// It runs in a synctest bubble, whose clock moves only once the handler has
// nothing left to do but wait. The lines are therefore written, and every
// keepalive due in the time is sent, however busy the machine is: 300 ms of
// real time sometimes ended before the tail had opened (w36/025). The bubble's
// clock starts at the real time, by which the handler judges the fixtures'
// dates.
func serveSubscribe(t *testing.T, h http.Handler, rec *httptest.ResponseRecorder, req *http.Request) {
	t.Helper()
	now := time.Now().Round(0) // the wall clock alone: the bubble has its own monotonic one
	synctest.Test(t, func(*testing.T) {
		time.Sleep(time.Until(now))
		ctx, cancel := context.WithCancel(req.Context())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, req.WithContext(ctx))
		}()
		select {
		case <-done:
			return
		case <-time.After(300 * time.Millisecond):
		}
		cancel()
		<-done
	})
}

// fixtureDay is the day the pod-log fixtures are stamped. A read on Render's
// surfaces without a startTime reads only the last seven days (w6/350), so a
// test that reads these months-old lines names the window that holds them.
const fixtureDay = "2026-07-05T00:00:00Z"

func newService(logs map[string][]string, objs ...client.Object) *Service {
	return &Service{
		Base:          &core.Base{Client: fakeClientWith(objs...), Namespace: "default"},
		PodLogs:       staticLogs(logs),
		PodLogsFollow: staticLogStream(logs),
	}
}

// fakeClientWith builds a fake controller-runtime client seeded with objs — the
// shared seam under newService and the Loki-source tests.
func fakeClientWith(objs ...client.Object) client.Client {
	return fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(objs...).Build()
}

type homeWorkspaceOnly struct{}

func (homeWorkspaceOnly) Tenant(context.Context, core.Identity) (string, bool) {
	return "tea-home", true
}

func (homeWorkspaceOnly) IsMember(_ context.Context, _ core.Identity, tenantID string) (bool, error) {
	return tenantID == "tea-home", nil
}

type denyLogChecker struct{}

func (denyLogChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// decodeJSON is a thin json.Unmarshal over a string, for the Loki-response tests.
func decodeJSON(s string, v any) error { return json.Unmarshal([]byte(s), v) }

// --- Logs verb (MCP read path) ---

func TestLogsAggregatesAndSorts(t *testing.T) {
	svc := newService(map[string][]string{
		webInst: {"2026-07-05T00:00:01Z hello from 1", "2026-07-05T00:00:03Z later from 1"},
		"web-2": {"2026-07-05T00:00:02Z hello from 2"},
	}, sampleApp("web"), podFor("web", webInst), podFor("web", "web-2"))

	entries, err := svc.Logs(context.Background(), "web", 0)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	want := []string{"hello from 1", "hello from 2", "later from 1"} // interleaved by timestamp
	if len(entries) != len(want) {
		t.Fatalf("want %d lines, got %d", len(want), len(entries))
	}
	for i, w := range want {
		if entries[i].Message != w {
			t.Errorf("entry %d = %q, want %q", i, entries[i].Message, w)
		}
	}
	if entries[0].Labels["instance"] != ids.ServiceInstanceID("web", webInst) || entries[0].Labels["service"] != "web" {
		t.Errorf("missing render log labels: %+v", entries[0].Labels)
	}
}

func TestLogsErrors(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(sampleApp("web")).Build()

	nolog := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}
	if _, err := nolog.Logs(context.Background(), "web", 0); !errors.Is(err, core.ErrLogsUnavailable) {
		t.Errorf("nil PodLogs => ErrLogsUnavailable, got %v", err)
	}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, PodLogs: staticLogs(nil)}
	if _, err := svc.Logs(context.Background(), "nope", 0); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown app => ErrNotFound, got %v", err)
	}
}

// NormalizeTypes (shared by all three surfaces) reads Render's repeatable
// `type` filter as Render matches it: the canonical types among the values,
// each once, and nothing for a value that names no type. Render's reference
// web service answered `type=all`, `type=bogus`, `type=application`, `type=`
// and `type=APP` with no line and `type=app&type=bogus` with its app lines
// (2026-12-23, w6/346).
func TestNormalizeTypes(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{nil, nil},
		{[]string{}, nil},
		{[]string{"all"}, nil},
		{[]string{""}, nil},
		{[]string{"application"}, nil},
		{[]string{"APP"}, nil},
		{[]string{"bogus"}, nil},
		{[]string{"all", "bogus", ""}, nil},
		{[]string{"app"}, []string{"app"}},
		{[]string{"request"}, []string{"request"}},
		{[]string{"build"}, []string{"build"}},
		{[]string{"predeploy"}, []string{"predeploy"}},
		{[]string{"sandbox"}, []string{"sandbox"}},
		{[]string{"request", "app"}, []string{"app", "request"}},
		{[]string{"app", "app"}, []string{"app"}},
		{[]string{"app", "bogus"}, []string{"app"}},
		{[]string{"bogus", "app"}, []string{"app"}},
		{[]string{"all", "request"}, []string{"request"}},
		{[]string{"", "app", "application"}, []string{"app"}},
		{[]string{"predeploy", "all"}, []string{"predeploy"}},
		{[]string{"predeploy", "app"}, []string{"app", "predeploy"}},
	}
	for _, c := range cases {
		if got := NormalizeTypes(c.in); !slices.Equal(got, c.want) {
			t.Errorf("NormalizeTypes(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	in := []string{"request", "bogus", "app"}
	NormalizeTypes(in)
	if !slices.Equal(in, []string{"request", "bogus", "app"}) {
		t.Errorf("NormalizeTypes rewrote the caller's slice: %q", in)
	}
}

// Pre-deploy lines are still read on their own (LogQuery.validate): beside
// another type a read is a 400 in either order, while a value that names no
// line beside it is dropped and leaves the pre-deploy read.
func TestPreDeployTypeIsReadOnItsOwn(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), podFor("web", "web-1"))
	for _, path := range []string{
		"/v1/logs?resource=web&startTime=" + fixtureDay + "&type=predeploy&type=app",
		"/v1/logs?resource=web&startTime=" + fixtureDay + "&type=request&type=predeploy",
	} {
		rec := serveREST(svc, "GET", path)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `log type \"predeploy\" must be requested on its own`) {
			t.Errorf("GET %s = %d (%s), want the pre-deploy 400", path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{
		"/v1/logs?resource=web&startTime=" + fixtureDay + "&type=predeploy&type=all",
		"/v1/logs?resource=web&startTime=" + fixtureDay + "&type=&type=predeploy",
	} {
		if rec := serveREST(svc, "GET", path); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d (%s), want 200", path, rec.Code, rec.Body.String())
		}
	}
}

// --- REST logs fragment (Render envelope) ---

func serveREST(svc *Service, method, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestRESTLogsEnvelopeAndFilters(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok", "2026-07-05T00:00:03Z GET / 200"},
		"web-2": {"2026-07-05T00:00:02Z second boot ok"},
	}, sampleApp("web"), podFor("web", "web-1"), podFor("web", "web-2"))

	var env renderLogList
	rec := serveREST(svc, "GET", "/v1/logs?resource=web&startTime="+fixtureDay)
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// The default direction is backward: Render lists the most recent first.
	if len(env.Logs) != 3 || env.Logs[0].Message != "GET / 200" || env.Logs[2].Message != "first boot ok" {
		t.Fatalf("want 3 lines newest-first: %+v", env.Logs)
	}
	if last := env.Logs[0].Labels[len(env.Logs[0].Labels)-1]; env.Logs[0].ID == "" || last.Name != "type" || last.Value != LogTypeApp {
		t.Errorf("render log id/type label wrong: %+v", env.Logs[0])
	}
	if env.NextStartTime == "" || env.NextEndTime == "" {
		t.Errorf("envelope must carry cursors: %+v", env)
	}

	// text search, limit+hasMore.
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/logs?resource=web&text=get&startTime="+fixtureDay).Body.Bytes(), &env)
	if len(env.Logs) != 1 || env.Logs[0].Message != "GET / 200" {
		t.Errorf("text=get should match one line: %+v", env.Logs)
	}
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/logs?resource=web&limit=1&startTime="+fixtureDay).Body.Bytes(), &env)
	if len(env.Logs) != 1 || !env.HasMore {
		t.Errorf("limit=1 => newest line + hasMore: %+v", env)
	}
}

// TestRESTLogsPageCursorsChain walks pages in both directions until
// hasMore=false and asserts the union equals one unpaged query — including a
// boundary timestamp shared by two instances (w4/m107 t008).
func TestRESTLogsPageCursorsChain(t *testing.T) {
	const (
		start = "2026-07-05T00:00:00Z"
		end   = "2026-07-05T00:01:00Z"
	)
	svc := newService(map[string][]string{
		"web-1": {
			"2026-07-05T00:00:01Z a1",
			"2026-07-05T00:00:02Z a2",
			"2026-07-05T00:00:03Z a3",
			"2026-07-05T00:00:04Z a4",
			"2026-07-05T00:00:05Z a5",
			"2026-07-05T00:00:06.000000000Z twin-a", // shared boundary with web-2
			"2026-07-05T00:00:07Z a7",
			"2026-07-05T00:00:08Z a8",
			"2026-07-05T00:00:09Z a9",
			"2026-07-05T00:00:10Z a10",
			"2026-07-05T00:00:11Z a11",
		},
		"web-2": {
			"2026-07-05T00:00:06.000000000Z twin-b",
		},
	}, sampleApp("web"), podFor("web", "web-1"), podFor("web", "web-2"))

	unpaged := decodeLogList(t, serveREST(svc, "GET",
		"/v1/logs?resource=web&startTime="+start+"&endTime="+end+"&limit=100"))
	if len(unpaged.Logs) != 12 {
		t.Fatalf("unpaged = %d lines, want 12", len(unpaged.Logs))
	}
	wantIDs := map[string]struct{}{}
	for _, line := range unpaged.Logs {
		wantIDs[line.ID] = struct{}{}
	}

	collect := func(direction string) map[string]struct{} {
		t.Helper()
		seen := map[string]struct{}{}
		for page, env := range walkLogPages(t, svc, "resource=web", start, end, 5, direction) {
			for _, line := range env.Logs {
				if _, dup := seen[line.ID]; dup {
					t.Fatalf("%s page %d duplicated id %s (%s)", direction, page, line.ID, line.Message)
				}
				seen[line.ID] = struct{}{}
			}
		}
		return seen
	}

	for _, direction := range []string{"", DirectionForward} {
		got := collect(direction)
		if len(got) != len(wantIDs) {
			t.Errorf("direction=%q collected %d unique lines, want %d", direction, len(got), len(wantIDs))
		}
		for id := range wantIDs {
			if _, ok := got[id]; !ok {
				t.Errorf("direction=%q missing id %s from the unpaged set", direction, id)
			}
		}
	}

	// The shared-timestamp twins must both appear in the backward first page
	// when limit covers them, and following the cursor must not drop either.
	first := decodeLogList(t, serveREST(svc, "GET",
		"/v1/logs?resource=web&startTime="+start+"&endTime="+end+"&limit=7"))
	msgs := map[string]bool{}
	for _, line := range first.Logs {
		msgs[line.Message] = true
	}
	if !msgs["twin-a"] || !msgs["twin-b"] {
		t.Fatalf("first backward page must keep both shared-timestamp siblings: %+v", msgs)
	}
}

func decodeLogList(t *testing.T, rec *httptest.ResponseRecorder) renderLogList {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("logs => %d %s", rec.Code, rec.Body.String())
	}
	var env renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	return env
}

func TestLogResourceFanoutIsBoundedAndDeduplicated(t *testing.T) {
	svc := newService(nil, sampleApp("web"), sampleApp("worker"))
	request := httptest.NewRequest(http.MethodGet, "/v1/logs?resource=web&resource=web&resource=worker", nil)
	scopeReq, q, err := parseLogParams(request)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := svc.resolveLogScope(context.Background(), scopeReq, &q, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resolved.IDs, []string{"web", "worker"}) {
		t.Fatalf("resources = %v, want first-seen unique values", resolved.IDs)
	}

	// The cap counts resources, not values: Render's API admitted 101
	// `resource` values naming nine services (w4/m886).
	request = httptest.NewRequest(http.MethodGet, "/v1/logs?"+strings.Repeat("resource=web&", maxLogResources+1), nil)
	scopeReq, q, err = parseLogParams(request)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := svc.resolveLogScope(context.Background(), scopeReq, &q, nil, false); err != nil || !slices.Equal(resolved.IDs, []string{"web"}) {
		t.Fatalf("one resource named %d times = %v, %v; want it read once", maxLogResources+1, resolved.IDs, err)
	}

	var apps []client.Object
	for i := range maxLogResources + 1 {
		apps = append(apps, sampleApp(fmt.Sprintf("srv-%03d", i)))
	}
	svc = newService(nil, apps...)
	resources := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "resource=srv-%03d&", i)
		}
		return b.String()
	}
	request = httptest.NewRequest(http.MethodGet, "/v1/logs?"+resources(maxLogResources), nil)
	scopeReq, q, err = parseLogParams(request)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := svc.resolveLogScope(context.Background(), scopeReq, &q, nil, false); err != nil || len(resolved.IDs) != 100 {
		t.Fatalf("100 resources = %d ids, %v; want all admitted", len(resolved.IDs), err)
	}
	request = httptest.NewRequest(http.MethodGet, "/v1/logs?"+resources(maxLogResources+1), nil)
	scopeReq, q, err = parseLogParams(request)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.resolveLogScope(context.Background(), scopeReq, &q, nil, false)
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != savedsearch.TooManyResourcesCode {
		t.Fatalf("101 resources error = %v, want 400 too_many_resources", err)
	}
}

func TestManagedPostgresLogsAcrossRESTGraphQLAndMCP(t *testing.T) {
	pod := postgresID + "-1"
	otherPod := "dpg-d185th5c2rvvnhbfiltg-1"
	svc := newService(map[string][]string{
		pod: {
			`2026-07-05T00:00:01Z {"logger":"postgres","msg":"record","record":{"log_time":"2026-07-05 00:00:01 UTC","process_id":7,"error_severity":"FATAL","message":"checkpoint failed"}}`,
			`2026-07-05T00:00:02Z {"logger":"postgres","msg":"record","record":{"log_time":"2026-07-05 00:00:02 UTC","process_id":7,"error_severity":"LOG","message":"checkpoint complete"}}`,
		},
		otherPod: {"2026-07-05T00:00:02Z must not leak"},
	}, sampleDatabase(postgresID), databasePod(postgresID, pod), databasePod("dpg-d185th5c2rvvnhbfiltg", otherPod))

	// REST keeps Render's generic resource filter and returns the immutable dpg-
	// id and Render's type app (w6/326) without a database-only route, and no
	// instance: Render labels a database's lines resource, level and type
	// alone (w6/345). A type filter naming app reads the lines, as on Render.
	rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+postgresID+"&type=app&text=checkpoint&level=warning&level=error&startTime="+fixtureDay)
	var env renderLogList
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || len(env.Logs) != 1 {
		t.Fatalf("REST Postgres logs => %d %s", rec.Code, rec.Body.String())
	}
	if want := []renderLabel{{"resource", postgresID}, {LabelLevel, "error"}, {LabelType, LogTypeApp}}; !slices.Equal(env.Logs[0].Labels, want) {
		t.Fatalf("REST Postgres labels = %+v, want %+v", env.Logs[0].Labels, want)
	}
	if strings.Contains(rec.Body.String(), "must not leak") {
		t.Fatal("REST Postgres query mixed another database's pod logs")
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"`+postgresID+`", type:"app", text:"checkpoint", level:["warning","error"], startTime:"`+fixtureDay+`") { logs { message type instance level } } }`)
	rows := data["logs"].(map[string]any)["logs"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["type"] != LogTypeApp || rows[0].(map[string]any)["level"] != "error" || rows[0].(map[string]any)["instance"] != "" {
		t.Fatalf("GraphQL Postgres logs = %+v", rows)
	}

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
		"resource": []string{postgresID}, "type": []string{"app"}, "text": []string{"checkpoint"}, "level": []string{"warning", "error"}, "startTime": fixtureDay,
	}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "checkpoint failed") || strings.Contains(result.Content[0].(*mcp.TextContent).Text, "checkpoint complete") {
		t.Fatalf("MCP Postgres logs = %+v, err=%v", result, err)
	}
	var mcpList renderLogList
	rendertest.DecodeMCPText(t, result, &mcpList)
	if len(mcpList.Logs) != 1 || !slices.Equal(mcpList.Logs[0].Labels, env.Logs[0].Labels) {
		t.Fatalf("MCP Postgres labels = %+v", mcpList.Logs)
	}
}

func TestManagedPostgresLogsRejectAnotherWorkspaceOnEveryAdapter(t *testing.T) {
	database := sampleDatabase(postgresID)
	database.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelWorkspace: "tea-other"}
	svc := newService(nil, database)
	svc.Base.Workspace = homeWorkspaceOnly{}
	called := false
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) {
		called = true
		return nil, nil
	}

	requestContext := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+postgresID, nil).WithContext(requestContext)
	serveSubscribe(t, mux, rec, req)
	// REST reads a resource named by its id in its own workspace, so one of
	// a workspace the caller is not in reads as one that exists nowhere
	// (w6/398).
	if rec.Code != http.StatusNotFound {
		t.Fatalf("REST cross-workspace Postgres logs => %d, want 404", rec.Code)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ logs(resource:"` + postgresID + `") { logs { message } } }`, Context: requestContext})
	if len(result.Errors) == 0 || !strings.Contains(strings.ToLower(result.Errors[0].Message), "forbidden") {
		t.Fatalf("GraphQL cross-workspace Postgres logs = %+v", result.Errors)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	// The in-memory MCP transport does not carry auth middleware context, so pin
	// the same fail-closed adapter property with a relation denial here. The
	// membership denial above already proves the cross-workspace resource gate.
	svc.Base.Authz = denyLogChecker{}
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
	mcpResult, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{"resource": []string{postgresID}}})
	if err != nil || !mcpResult.IsError {
		t.Fatalf("MCP cross-workspace Postgres logs = %+v, err=%v", mcpResult, err)
	}
	if called {
		t.Fatal("cross-workspace denial happened after the log source was queried")
	}
}

func TestRESTLogsResolveTypedIDToTenantPrefixedApp(t *testing.T) {
	app := sampleApp(core.CRName("tea-a", "web"))
	app.Labels = map[string]string{
		core.LabelTenant:      "tea-a",
		core.LabelServiceName: "web",
		core.LabelAppID:       "srv-c185th5c2rvvnhbfiltg",
	}
	physicalName := app.Name
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z booted"},
	}, app, podFor(physicalName, "web-1"))

	rec := serveREST(svc, "GET", "/v1/logs?resource=srv-c185th5c2rvvnhbfiltg&startTime="+fixtureDay)
	var env renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("typed-id logs => %d: %v %s", rec.Code, err, rec.Body.String())
	}
	if len(env.Logs) != 1 || env.Logs[0].Message != "booted" {
		t.Fatalf("typed-id logs = %+v, want the tenant-prefixed App's line", env.Logs)
	}
	labels := map[string]string{}
	for _, label := range env.Logs[0].Labels {
		labels[label.Name] = label.Value
	}
	if labels["resource"] != "srv-c185th5c2rvvnhbfiltg" {
		t.Fatalf("resource label = %q, want public typed id", labels["resource"])
	}
}

func TestRESTLogsTypeAndErrors(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z hi"}},
		sampleApp("web"), podFor("web", "web-1"))

	// `build` and `request` both live in the durable log store; without it the API
	// says so — 503 — instead of serving a fake empty page (w7/m28).
	if got := serveREST(svc, "GET", "/v1/logs?resource=web&type=build").Code; got != 503 {
		t.Errorf("type=build without the store => 503, got %d", got)
	}
	if got := serveREST(svc, "GET", "/v1/logs?resource=web&type=request").Code; got != 503 {
		t.Errorf("type=request without the store => 503, got %d", got)
	}
	if serveREST(svc, "GET", "/v1/logs").Code != 400 {
		t.Error("missing resource => 400")
	}
	// One that names nothing, in Render's words (w6/382).
	if rec := serveREST(svc, "GET", "/v1/logs?resource=srv-d00000000000000000a0"); rec.Code != 404 || !strings.Contains(rec.Body.String(), "not found: service: srv-d00000000000000000a0") {
		t.Errorf("unknown service => %d %s, want 404 not found: service", rec.Code, rec.Body.String())
	}
	if rec := serveREST(svc, "GET", "/v1/logs?resource=nope"); rec.Code != 400 || !strings.Contains(rec.Body.String(), "unknown resource type for logs: nope") {
		t.Errorf("unknown name => %d %s, want 400 unknown resource type", rec.Code, rec.Body.String())
	}
	// A type that names no line is an empty page, without the store too, as
	// on Render (w6/346).
	if rec := serveREST(svc, "GET", "/v1/logs?resource=web&type=bogus"); rec.Code != 200 || len(decodeLogList(t, rec).Logs) != 0 {
		t.Errorf("type=bogus => %d %s, want an empty page", rec.Code, rec.Body.String())
	}
	// So is a direction other than forward, read as the default (w6/364).
	if rec := serveREST(svc, "GET", "/v1/logs?resource=web&direction=sideways"); rec.Code != 200 {
		t.Errorf("direction=sideways => %d %s, want the default page", rec.Code, rec.Body.String())
	}
}

// The honesty rule, on the surface that enforces it: in pod-log fallback mode a
// structured filter bex cannot honor is refused (503) — never accepted and
// ignored, which would answer a narrow question with unfiltered lines.
func TestRESTStructuredFiltersRefusedWithoutStore(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z hi"}},
		sampleApp("web"), podFor("web", "web-1"))

	for _, filter := range []string{"level=error", "statusCode=500", "method=GET", "path=/x", "host=web.example.com"} {
		rec := serveREST(svc, "GET", "/v1/logs?resource=web&"+filter)
		if rec.Code != 503 {
			t.Errorf("%s without the store => 503, got %d (%s)", filter, rec.Code, rec.Body.String())
		}
	}
	// `instance` is the one structured filter the pod-log path CAN honor — an
	// instance id names a pod — so it narrows rather than refusing.
	const resource = "srv-podlogs00000000001"
	app := logTenantNSApp("web", logTestWS, resource)
	pod := podFor(app.Name, "web-1")
	pod.Namespace = app.Namespace
	svc = newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z hi"}}, app, pod)
	var env renderLogList
	rec := serveREST(svc, "GET", "/v1/logs?resource="+resource+"&instance="+ids.ServiceInstanceID(resource, "web-1")+"&startTime="+fixtureDay)
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || rec.Code != 200 || len(env.Logs) != 1 {
		t.Errorf("instance filter should be honored on pod logs: %d %+v", rec.Code, env.Logs)
	}
	if rec = serveREST(svc, "GET", "/v1/logs?resource="+resource+"&instance="+ids.ServiceInstanceID(resource, "web-9")); rec.Code != 200 {
		t.Errorf("unknown instance => 200 empty, got %d", rec.Code)
	} else if _ = json.Unmarshal(rec.Body.Bytes(), &env); len(env.Logs) != 0 {
		t.Errorf("an id of no replica matches no line: %+v", env.Logs)
	}
}

// The request-log split over the REST surface, end to end: `type=request` reaches
// the store's request streams and comes back as Render log lines whose labels tell
// the truth (type/method/statusCode), and `/v1/logs/values` discovers real values.
func TestRESTRequestLogsAndDiscovery(t *testing.T) {
	access := `{\"ServiceName\":\"default-web-80@kubernetes\",\"RequestMethod\":\"GET\",\"RequestPath\":\"/healthz\",\"DownstreamStatus\":200,\"Duration\":3000000,\"request_Rndr-Id\":\"r-healthz\"}`
	f := newFakeLoki(lokiResp(map[string]any{
		"stream": `{"app":"web","type":"request","method":"GET","status":"200"}`,
		"values": `[["1751673601000000000","` + access + `"]]`,
	}))
	defer f.srv.Close()

	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z app line"}},
		sampleApp("web"), podFor("web", "web-1"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())

	var env renderLogList
	rec := serveREST(svc, "GET", "/v1/logs?resource=web&type=request&statusCode=2*&method=GET&path=/healthz")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &env) != nil || len(env.Logs) != 1 {
		t.Fatalf("type=request => the access line, got %d %s", rec.Code, rec.Body.String())
	}
	if got := env.Logs[0].Message; got != `requestID="r-healthz" responseTimeMS=3` {
		t.Errorf("the request line must read like Render's (w4/m325): %q", got)
	}
	labels := map[string]string{}
	for _, l := range env.Logs[0].Labels {
		labels[l.Name] = l.Value
	}
	if labels[LabelType] != LogTypeRequest || labels[LabelMethod] != "GET" || labels[LabelStatusCode] != "200" || labels[LabelPath] != "/healthz" {
		t.Errorf("request line labels must be truthful: %+v", labels)
	}
	// The filters reached the store as LogQL rather than being dropped on the floor.
	if q := f.lastValues.Get("query"); !strings.Contains(q, `type="request"`) ||
		!strings.Contains(q, `method="GET"`) || !strings.Contains(q, `status=~"^(2.*)$"`) ||
		!strings.Contains(q, `request_path=~"(?i)^(/healthz)$"`) {
		t.Errorf("filters not pushed down as LogQL: %s", q)
	}

	// Discovery: GET /v1/logs/values?label=… returns Render's bare string array.
	f.body = `{"status":"success","data":["503","200"]}`
	rec = serveREST(svc, "GET", "/v1/logs/values?resource=web&label=statusCode")
	var values []string
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &values) != nil || !slices.Equal(values, []string{"200", "503"}) {
		t.Errorf("label discovery => [200 503], got %d %s", rec.Code, rec.Body.String())
	}
	// level and method answer Render's fixed list whole, whatever the store
	// holds and whatever the limit, as Render answers limit=2 (w6/344).
	for _, label := range []string{LabelLevel, LabelMethod} {
		rec = serveREST(svc, "GET", "/v1/logs/values?resource=web&limit=3&label="+label)
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &values) != nil || !slices.Equal(values, renderLists[label]) {
			t.Errorf("%s discovery&limit=3 => Render's %v, got %d %s", label, renderLists[label], rec.Code, rec.Body.String())
		}
	}
	if rec = serveREST(svc, "GET", "/v1/logs/values?resource=web"); rec.Code != 400 {
		t.Errorf("missing label => 400, got %d", rec.Code)
	}
	if rec = serveREST(svc, "GET", "/v1/logs/values?resource=web&label=bogus"); rec.Code != 400 {
		t.Errorf("unknown label => 400, got %d", rec.Code)
	}
}

// labelValuesBody is the store's label-values answer holding n values, v000
// onwards.
func labelValuesBody(n int) string {
	quoted := make([]string, n)
	for i := range quoted {
		quoted[i] = fmt.Sprintf("%q", fmt.Sprintf("v%03d", i))
	}
	return `{"status":"success","data":[` + strings.Join(quoted, ",") + `]}`
}

// Render's /logs/values is not a page: read live with the reference
// account's Render CLI login on 2026-12-23 (w6/352), a cron job answered 8
// instances under no limit, `limit=2` and `limit=100` alike, a busier one
// 5,730 over the default week and 10,051 over 13 days under `limit=1`, and a
// web service 15 status codes and 3 types under `limit=1`; `limit=0`, `-1`,
// `abc` and `101` are still refused. So REST and GraphQL answer every value
// whatever the limit, and refuse one outside 1 to 100.
func TestLabelValuesAreEveryValueWhateverTheLimit(t *testing.T) {
	f := newFakeLoki(labelValuesBody(150))
	defer f.srv.Close()
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	svc.LabelValues = NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}

	for _, limit := range []string{"", "1", "3", "20", "100"} {
		path, gqlArgs := "/v1/logs/values?resource=web&label=statusCode", `resource:"web", label:"statusCode"`
		if limit != "" {
			path += "&limit=" + limit
			gqlArgs += ", limit:" + limit
		}
		var rest []string
		rec := serveREST(svc, http.MethodGet, path)
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
			t.Fatalf("REST %s => %d %s", path, rec.Code, rec.Body)
		}
		gql := runQuery(t, schema, "{ logLabelValues("+gqlArgs+") }")["logLabelValues"].([]any)
		if len(rest) != 150 || rest[0] != "v000" || rest[149] != "v149" || len(gql) != 150 {
			t.Errorf("limit %q: REST answered %d values, GraphQL %d, want all 150", limit, len(rest), len(gql))
		}
	}

	for _, limit := range []string{"0", "101"} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ logLabelValues(resource:"web", label:"statusCode", limit:` + limit + `) }`})
		if len(res.Errors) == 0 {
			t.Errorf("GraphQL logLabelValues limit:%s answered %v, want a refusal", limit, res.Data)
		}
	}
}

func TestRESTLogsUnavailableWithoutSource(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(sampleApp("web")).Build()
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}} // no PodLogs
	if serveREST(svc, "GET", "/v1/logs?resource=web").Code != 503 {
		t.Error("no source => 503")
	}
}

func TestRESTLogsSubscribeSSE(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z live one", "2026-07-05T00:00:02Z live two"},
	}, sampleApp("web"), podFor("web", "web-1"))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("subscribe => 200 SSE, got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	if !strings.Contains(body, "data: ") || !strings.Contains(body, "live one") || !strings.Contains(body, "live two") {
		t.Errorf("SSE body missing streamed lines: %q", body)
	}
}

func TestFollowBuildLogsStreamsNewestActiveBuildPod(t *testing.T) {
	old := buildPodFor("web", "bld-web-gen-1-old", "builds", "buildkit", time.Unix(1, 0))
	newest := buildPodFor("web", "bld-web-gen-2-new", "builds", "buildkit", time.Unix(2, 0))
	svc := newService(map[string][]string{
		old.Name:    {"2026-07-05T00:00:00Z stale build"},
		newest.Name: {"2026-07-05T00:00:01Z live build one", "2026-07-05T00:00:02Z live build two"},
	}, sampleApp("web"), old, newest)
	svc.BuildNamespace = "builds"

	var entries []LogEntry
	err := svc.FollowLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(entry LogEntry) error {
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("FollowLogs(type=build): %v", err)
	}
	if len(entries) != 2 || entries[0].Message != "live build one" || entries[1].Message != "live build two" {
		t.Fatalf("build entries = %+v, want newest build's two lines", entries)
	}
	for _, entry := range entries {
		// A build line names no instance, as Render's names none (w6/m1163).
		if entry.Labels[LabelType] != LogTypeBuild || entry.Labels["instance"] != "" || entry.Labels["container"] != "buildkit" {
			t.Errorf("build labels = %+v", entry.Labels)
		}
	}
}

// A buildpack release builds in kpack's own namespace after its source Job ran
// beside the other build Jobs: the tail finds the pod there and reads its log
// from there.
func TestFollowBuildLogsReadsKpacksNamespace(t *testing.T) {
	source := buildPodFor("web", "bld-web-gen-2-source", "builds", "source-push", time.Unix(1, 0))
	source.Status.Phase = corev1.PodSucceeded
	kpack := buildPodFor("web", "bld-web-gen-2-build-1-build-pod", "builds-kpack", "build", time.Unix(2, 0))
	svc := newService(map[string][]string{kpack.Name: {"2026-07-05T00:00:01Z ===> DETECTING"}}, sampleApp("web"), source, kpack)
	svc.BuildNamespace, svc.KpackNamespace = "builds", "builds-kpack"
	read := svc.PodLogsFollow
	svc.PodLogsFollow = func(ctx context.Context, namespace, pod, container string, since time.Time) (io.ReadCloser, error) {
		if namespace != kpack.Namespace {
			return nil, fmt.Errorf("pod %s read in %s, where it does not run", pod, namespace)
		}
		return read(ctx, namespace, pod, container, since)
	}

	var messages []string
	if err := svc.FollowLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(entry LogEntry) error {
		messages = append(messages, entry.Message)
		return nil
	}); err != nil {
		t.Fatalf("FollowLogs(type=build): %v", err)
	}
	if len(messages) != 1 || messages[0] != "===> DETECTING" {
		t.Fatalf("build lines = %q, want kpack's", messages)
	}
}

// A Pending build pod (scheduling, image pull — minutes on a cold node) is a
// build in flight: the tail must wait for it to start, not answer the terminal
// "no running build" event to a subscriber who connected the moment the deploy
// opened (the prod symptom behind w9: a deploy page that never showed a single
// build line because its one subscription died before buildkit's image arrived).
func TestFollowBuildLogsWaitsForPendingPodToStart(t *testing.T) {
	pending := buildPodFor("web", "bld-web-gen-3-slow", "builds", "buildkit", time.Unix(3, 0))
	pending.Status = corev1.PodStatus{Phase: corev1.PodPending}
	svc := newService(map[string][]string{
		pending.Name: {"2026-07-05T00:00:01Z build line one", "2026-07-05T00:00:02Z build line two"},
	}, sampleApp("web"), pending)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 5 * time.Millisecond

	// Flip the pod to Running (container up) after the tail has begun waiting.
	go func() {
		time.Sleep(25 * time.Millisecond)
		started := buildPodFor("web", pending.Name, "builds", "buildkit", time.Unix(3, 0))
		started.ResourceVersion = pending.ResourceVersion
		if err := svc.Client.Status().Update(context.Background(), started); err != nil {
			t.Errorf("flip pod to Running: %v", err)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var entries []LogEntry
	err := svc.FollowLogs(ctx, LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(entry LogEntry) error {
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("FollowLogs(type=build) while pod Pending->Running: %v", err)
	}
	if len(entries) != 2 || entries[0].Message != "build line one" || entries[1].Message != "build line two" {
		t.Fatalf("build entries = %+v, want the started pod's two lines", entries)
	}
}

func TestFollowBuildLogsNoActivePodIsNamedTerminalOutcome(t *testing.T) {
	completed := buildPodFor("web", "bld-web-gen-1-done", "builds", "buildkit", time.Unix(1, 0))
	completed.Status.Phase = corev1.PodSucceeded
	svc := newService(nil, sampleApp("web"), completed)
	svc.BuildNamespace = "builds"

	err := svc.FollowLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(LogEntry) error { return nil })
	if !errors.Is(err, ErrBuildNotRunning) {
		t.Fatalf("no active build => %v, want ErrBuildNotRunning", err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/v1/logs/subscribe?resource=web&type=build", nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, rec, req)
	// Released mobile apps know this frame by its text, so it cannot change
	// (mobile/src/features/logs/sse-parser.ts).
	if body := rec.Body.String(); !strings.HasSuffix(body, "event: error\ndata: \"no running build is available to follow\"\n\n") {
		t.Fatalf("terminal SSE body = %q", body)
	}
}

// --- Platform progress lines (w1/m48) ---

// inFlightDeploy is a repo-backed deploy row mid-build: queued + building
// lines earned, no terminal line yet.
func inFlightDeploy() DeployProgress {
	return DeployProgress{
		ID:        "dep-progress100000000000",
		Status:    "build_in_progress",
		Commit:    "abc1234def5678",
		CreatedAt: time.Date(2026, 7, 17, 20, 16, 14, 0, time.UTC),
		StartedAt: time.Date(2026, 7, 17, 20, 16, 16, 0, time.UTC),
	}
}

func TestQueryLogsSynthesizesProgressLinesForExplicitBuildType(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		if !slices.Contains(q.Types, LogTypeBuild) {
			return []LogEntry{{Timestamp: "2026-07-17T20:17:00Z", Message: "app noise", Labels: map[string]string{LabelType: LogTypeApp}}}, nil
		}
		return []LogEntry{{Timestamp: "2026-07-17T20:18:20Z", Message: "#1 real build line", Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: "bld-pod"}}}, nil
	}
	failed := inFlightDeploy()
	failed.Status = "build_failed"
	failed.Built = true // a real build ran and failed — the Events tab has its build_started
	failed.FailureReason = `clone: the publish directory "public" does not exist`
	failed.FinishedAt = time.Date(2026, 7, 17, 20, 18, 46, 0, time.UTC)
	svc.DeployProgress = func(_ context.Context, resource string, _ time.Time) ([]DeployProgress, error) {
		if resource != "web" {
			t.Errorf("progress source keyed by %q, want the public resource id", resource)
		}
		return []DeployProgress{failed}, nil
	}

	q := LogQuery{App: "web", Types: []string{LogTypeBuild},
		Since: time.Date(2026, 7, 17, 20, 16, 14, 0, time.UTC),
		End:   time.Date(2026, 7, 17, 20, 18, 46, 0, time.UTC)}
	entries, err := svc.QueryLogs(context.Background(), q)
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	want := []string{
		"==> Build queued",
		"==> Building from https://github.com/x/y.git@abc1234",
		"#1 real build line",
		`==> Build failed: clone: the publish directory "public" does not exist`,
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %d lines", entries, len(want))
	}
	for i, w := range want {
		if entries[i].Message != w {
			t.Errorf("entry %d = %q, want %q (chronological interleave)", i, entries[i].Message, w)
		}
	}
	for _, e := range entries {
		if e.Message == "#1 real build line" {
			continue
		}
		// A platform line names its deploy's build (w6/m1167), and no
		// instance (w6/m1163), and is named by its deploy.
		if e.Labels[LabelType] != LogTypeBuild || e.Labels[LabelBuild] != "bld-progress100000000000" || e.Labels[LabelInstance] != "" || e.Labels["container"] != progressContainer {
			t.Errorf("synthesized labels = %+v", e.Labels)
		}
		if id := logID(e); !strings.HasPrefix(id, "dep-progress100000000000-") {
			t.Errorf("synthesized line %q id = %s, want it named by its deploy", e.Message, id)
		}
	}

	// Determinism: a second identical read yields identical entries and ids.
	again, err := svc.QueryLogs(context.Background(), q)
	if err != nil {
		t.Fatalf("QueryLogs (second read): %v", err)
	}
	for i := range entries {
		if logID(entries[i]) != logID(again[i]) {
			t.Errorf("entry %d id drifted across reads: %q vs %q", i, logID(entries[i]), logID(again[i]))
		}
	}
}

// TestQueryLogsProgressTerminalLineIsTypeAware guards w32/081 and w6/394: a
// static site closes with Render's "Your site is live 🎉", and every other
// type, a cron job included, with Render's "Your service is live 🎉" line, as
// Render's cron job deploy does (read live, w6/394). The static site is w32/081's repro:
// a built no-build site whose log read Build queued, Building from, then the
// web service's verdict.
func TestQueryLogsProgressTerminalLineIsTypeAware(t *testing.T) {
	const repo = "https://github.com/bex-co/bex"
	for _, c := range []struct {
		svcType string
		repo    string // "" is image-backed: no build lines
		want    []string
	}{
		{appv1alpha1.TypeStaticSite, repo, []string{
			"==> Build queued", "==> Building from " + repo + "@24b25a6", "==> Your site is live 🎉"}},
		{appv1alpha1.TypeWebService, repo, []string{
			"==> Build queued", "==> Building from " + repo + "@24b25a6", rendersLive}},
		{appv1alpha1.TypeWebService, "", []string{rendersStarting, rendersLive}},
		{"", "", []string{rendersStarting, rendersLive}}, // an empty spec.type is a web service
		{appv1alpha1.TypePrivateService, "", []string{rendersStarting, rendersLive}},
		{appv1alpha1.TypeBackgroundWorker, "", []string{rendersStarting, rendersLive}},
		{appv1alpha1.TypeCronJob, "", []string{
			"==> Deploy queued", "==> Deploying image busybox:latest", rendersLive}},
	} {
		t.Run(c.svcType+"/"+c.repo, func(t *testing.T) {
			app := sampleApp("svc")
			app.Spec.Type = c.svcType
			app.Spec.Repo = c.repo
			svc := newService(nil, app)
			svc.History = func(_ context.Context, _ string, _ LogQuery) ([]LogEntry, error) {
				return nil, nil
			}
			deploy := DeployProgress{
				ID:         "dep-1",
				Status:     "live",
				CreatedAt:  time.Date(2026, 8, 20, 1, 0, 0, 0, time.UTC),
				StartedAt:  time.Date(2026, 8, 20, 1, 0, 2, 0, time.UTC),
				FinishedAt: time.Date(2026, 8, 20, 1, 0, 5, 0, time.UTC),
			}
			if c.repo != "" {
				deploy.Commit, deploy.Built = "24b25a6f00d1c0ffee", true
			} else {
				deploy.Image, deploy.RolloutStartedAt = "busybox:latest", deploy.StartedAt.Add(time.Second)
			}
			svc.DeployProgress = func(_ context.Context, _ string, _ time.Time) ([]DeployProgress, error) {
				return []DeployProgress{deploy}, nil
			}
			// The deploy's story: its build's lines and its rollout's, which
			// are app lines on every type but a static site (w6/m1166).
			entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "svc", Types: []string{LogTypeApp, LogTypeBuild}})
			if err != nil {
				t.Fatalf("QueryLogs: %v", err)
			}
			got := make([]string, 0, len(entries))
			for _, e := range entries { // oldest first: the verdict is last
				got = append(got, e.Message)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("%s deploy log = %q, want %q", c.svcType, got, c.want)
			}
		})
	}
	// A deactivated deploy keeps its type's live line.
	if got := terminalLine("deactivated", appv1alpha1.TypeStaticSite); got != "==> Your site is live 🎉" {
		t.Errorf("deactivated static site = %q, want the site line", got)
	}
}

// A query that names no type reads a service's build lines beside its app
// lines, its narration included, as Render's read does (w6/m1163); one that
// names app alone narrates nothing, as the store selector reads no build
// stream for it.
func TestQueryLogsNarrateOnlyAReadOfBuildLines(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(nil, app)
	svc.History = buildless(func(context.Context, string, LogQuery) ([]LogEntry, error) {
		return []LogEntry{{Timestamp: "2026-07-17T20:17:00Z", Message: "app noise", Labels: map[string]string{LabelType: LogTypeApp}}}, nil
	})
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{inFlightDeploy()}, nil
	}
	for _, c := range []struct {
		types    []string
		narrated bool
	}{{nil, true}, {[]string{LogTypeApp}, false}, {[]string{LogTypeApp, LogTypeRequest}, false}} {
		entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: c.types})
		if err != nil {
			t.Fatalf("QueryLogs(type=%v): %v", c.types, err)
		}
		narrated := slices.ContainsFunc(entries, func(e LogEntry) bool { return e.Message == "==> Build queued" })
		if narrated != c.narrated || !slices.ContainsFunc(entries, func(e LogEntry) bool { return e.Message == "app noise" }) {
			t.Errorf("type=%v read %+v, want the app line and narration %v", c.types, entries, c.narrated)
		}
	}
}

// Without a durable store, type=build history stays the named 503 — platform
// lines never masquerade as a successful (empty) build history.
func TestQueryLogsBuildTypeStillRefusedStorelessDespiteProgressSource(t *testing.T) {
	svc := newService(nil, sampleApp("web"))
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{inFlightDeploy()}, nil
	}
	_, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}})
	if !errors.Is(err, core.ErrLogStoreUnavailable) {
		t.Fatalf("storeless type=build => ErrLogStoreUnavailable, got %v", err)
	}
}

// The build tail narrates immediately: queued/building lines arrive while the
// pod is still Pending (image pull), before any real stdout exists — the
// incident this milestone closes (a subscriber staring at silence for the
// build's whole cold start).
func TestFollowBuildLogsNarratesWhileAwaitingPendingPod(t *testing.T) {
	pending := buildPodFor("web", "bld-web-gen-9-slow", "builds", "buildkit", time.Unix(9, 0))
	pending.Status = corev1.PodStatus{Phase: corev1.PodPending}
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(map[string][]string{
		pending.Name: {"2026-07-17T20:18:20Z real build line"},
	}, app, pending)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 5 * time.Millisecond
	// The row never leaves its build here; the close wait is not under test.
	svc.BuildCloseWait = 20 * time.Millisecond
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{inFlightDeploy()}, nil
	}

	go func() {
		time.Sleep(25 * time.Millisecond)
		started := buildPodFor("web", pending.Name, "builds", "buildkit", time.Unix(9, 0))
		started.ResourceVersion = pending.ResourceVersion
		if err := svc.Client.Status().Update(context.Background(), started); err != nil {
			t.Errorf("flip pod to Running: %v", err)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var msgs []string
	err := svc.FollowLogs(ctx, LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(e LogEntry) error {
		msgs = append(msgs, e.Message)
		return nil
	})
	if err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}
	want := []string{"==> Build queued", "==> Building from https://github.com/x/y.git@abc1234", "real build line"}
	if !slices.Equal(msgs, want) {
		t.Fatalf("tail = %v, want narration before stdout, each line once: %v", msgs, want)
	}
}

// Subscribing to an already-terminal deploy whose pod output is still
// streamable catches up on every earned line exactly once, including the
// closing one.
func TestFollowBuildLogsEmitsTerminalLineOnce(t *testing.T) {
	running := buildPodFor("web", "bld-web-gen-9-live", "builds", "buildkit", time.Unix(9, 0))
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	svc := newService(map[string][]string{
		running.Name: {"2026-07-17T20:18:20Z real build line"},
	}, app, running)
	svc.BuildNamespace = "builds"
	failed := inFlightDeploy()
	failed.Status = "build_failed"
	failed.Built = true // a real build ran and failed — the Events tab has its build_started
	failed.FinishedAt = time.Date(2026, 7, 17, 20, 18, 46, 0, time.UTC)
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{failed}, nil
	}

	var msgs []string
	err := svc.FollowLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}}, func(e LogEntry) error {
		msgs = append(msgs, e.Message)
		return nil
	})
	if err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}
	count := 0
	for _, m := range msgs {
		if m == "==> Build failed" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("terminal line emitted %d times in %v, want exactly once", count, msgs)
	}
	if !slices.Contains(msgs, "real build line") {
		t.Fatalf("real stdout missing from %v", msgs)
	}
}

func TestTerminalLinesAppendFailureReason(t *testing.T) {
	if got := terminalLines("update_failed", "web_service", ""); !slices.Equal(got, []string{"==> Deploy failed"}) {
		t.Fatalf("empty reason = %v", got)
	}
	if got := terminalLines("update_failed", "web_service", `clone: missing "public"`); !slices.Equal(got, []string{`==> Deploy failed: clone: missing "public"`}) {
		t.Fatalf("single-line reason = %v", got)
	}
	if got := terminalLines("pre_deploy_failed", "web_service", "exit 128\nfatal detail"); !slices.Equal(got, []string{
		"==> Pre-deploy failed: exit 128",
		"==> fatal detail",
	}) {
		t.Fatalf("multi-line reason = %v", got)
	}
	// A native build's tail quotes bex's own narration lines (w8/369): each
	// keeps a single marker, and a line that is only a marker drops out.
	if got := terminalLines("build_failed", "web_service",
		"build failed in the build command step:\n==> Installing Bundler 2.5.23 (from Gemfile.lock)\n==>\n==> ==> nested\nerror: build command 'bundle install' exited with code 5"); !slices.Equal(got, []string{
		"==> Build failed: build failed in the build command step:",
		"==> Installing Bundler 2.5.23 (from Gemfile.lock)",
		"==> nested",
		"==> error: build command 'bundle install' exited with code 5",
	}) {
		t.Fatalf("marked tail = %v", got)
	}
	if got := terminalLines("update_failed", "web_service", "==> rollout stalled"); !slices.Equal(got, []string{"==> Deploy failed: rollout stalled"}) {
		t.Fatalf("marked first line = %v", got)
	}
	if got := terminalLines("live", "web_service", "should-not-appear"); !slices.Equal(got, []string{rendersLive}) {
		t.Fatalf("success must ignore a stray reason: %v", got)
	}
}

// TestTerminalLinesCloseARolloutTimeoutAsRendersDo is w8/391: a deploy that
// ran out its rollout budget closes with Render's `==> Timed Out` and its
// troubleshooting line, with no cause, whatever the reason says. Every other
// failure, the build and pre-deploy timeouts included, keeps its own line.
func TestTerminalLinesCloseARolloutTimeoutAsRendersDo(t *testing.T) {
	const probe = "The container is running but its startup health check never succeeded within the rollout window, so the deploy failed: a TCP connect to any open port on the instance."
	for _, c := range []struct {
		name, status, reason string
		timedOut             bool
		want                 []string
	}{
		{"the rollout budget ran out", "update_failed", probe, true, rendersTimeout},
		{"the budget ran out on a multi-line reason", "update_failed", "first\nsecond", true, rendersTimeout},
		{"the budget ran out with no reason", "update_failed", "", true, rendersTimeout},
		{"a rollout that failed before its budget", "update_failed", probe, false, []string{"==> Deploy failed: " + probe}},
		{"the build window ran out", "build_failed", "The build did not finish within the build window; check the build logs", false,
			[]string{"==> Build failed: The build did not finish within the build window; check the build logs"}},
		{"a build failure is never a rollout timeout", "build_failed", "boom", true, []string{"==> Build failed: boom"}},
		{"the pre-deploy window ran out", "pre_deploy_failed", "The pre-deploy command did not finish within its window; check the pre-deploy logs", true,
			[]string{"==> Pre-deploy failed: The pre-deploy command did not finish within its window; check the pre-deploy logs"}},
		{"canceled", "canceled", "", true, []string{"==> Deploy canceled"}},
		{"live", "live", "", true, []string{rendersLive}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := slices.Concat(closingLines(DeployProgress{Status: c.status, FailureReason: c.reason, TimedOut: c.timedOut}, "web_service")); !slices.Equal(got, c.want) {
				t.Fatalf("closing = %q, want %q", got, c.want)
			}
		})
	}
}

// TestClosingLinesCloseAFailedBuildAndAnExitAsRendersDo is w8/393: a build
// whose own work failed closes with Render's `==> Build failed 😞`, and a start
// command that exited with `==> Exited with status N`, each followed by the
// troubleshooting line and naming no cause. A failure whose Render close is
// not observed keeps bex's line with its cause: a build that timed out, hit an
// infrastructure fault or never started, a pre-deploy failure, an image pull
// failure and an out-of-memory kill. A static site's publish Job writes no
// build log, so its missing publish directory's line comes first (w8/395), as
// do a missing root directory's two lines, the builder's with no marker
// (w6/219).
func TestClosingLinesCloseAFailedBuildAndAnExitAsRendersDo(t *testing.T) {
	exit := func(code int32) *int32 { return &code }
	rendersBuildFailed := []string{"==> Build failed 😞", rendersTroubleshoot}
	exited := func(code string) []string {
		return []string{renderlog.PlatformFailure.Line("Exited with status " + code), rendersTroubleshoot}
	}
	const (
		crash     = "Container exited shortly after start and its instance has stopped (last exit code 1) — check the service logs for the crash output."
		infra     = appv1alpha1.BuildInfrastructureFailureMessage + " — this was not caused by a change in your code; trigger a new deploy to retry, and contact support if it keeps happening"
		buildTime = appv1alpha1.BuildTimeLimitMessage + " (60 minutes) — reduce work done at build time, or enable the build cache so unchanged layers are reused"
		pull      = "The image docker.io/library/nope:1 was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists"
		oom       = "The instance ran out of memory during startup (512Mi limit on its compute plan; exit code 137) — reduce memory use or choose a larger compute plan"
		// Rows stored before w3-routine/248, whose reasons opened in lower
		// case.
		storedCommand   = "build failed in the build command step:\n==> Running build command 'exit 3'...\nerror: build command 'exit 3' exited with code 3"
		storedInfra     = "build failed for an infrastructure reason and was retried — this was not caused by a change in your code; trigger a new deploy to retry, and contact support if it keeps happening"
		storedBuildTime = "build exceeded its time limit (60 minutes) — reduce work done at build time, or enable the build cache so unchanged layers are reused"
	)
	command := appv1alpha1.FormatBuildFailed("build command", "==> Running build command 'exit 3'...\nerror: build command 'exit 3' exited with code 3")
	for _, c := range []struct {
		name string
		d    DeployProgress
		want []string
	}{
		{"the build command failed", DeployProgress{Status: "build_failed", FailureReason: command}, rendersBuildFailed},
		{"a build command failure stored in lower case", DeployProgress{Status: "build_failed", FailureReason: storedCommand}, rendersBuildFailed},
		{"a Dockerfile step failed with no tail", DeployProgress{Status: "build_failed",
			FailureReason: appv1alpha1.FormatBuildFailed("docker build", "")}, rendersBuildFailed},
		{"a Dockerfile step with no tail stored in lower case", DeployProgress{Status: "build_failed",
			FailureReason: "build failed in the docker build step — check the build logs for the failing step's output"}, rendersBuildFailed},
		{"a missing publish directory", DeployProgress{Status: "build_failed",
			FailureReason: appv1alpha1.FormatBuildFailed("publish directory", "Publish directory nope does not exist!")}, rendersBuildFailed},
		// w8/395: the publish Job's output is not in the build log, so its
		// line comes first.
		{"a publish with no publish directory", DeployProgress{Status: "build_failed",
			FailureReason: appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory nope does not exist!")},
			append([]string{"==> Publish directory nope does not exist!"}, rendersBuildFailed...)},
		{"a publish with no publish directory stored in lower case", DeployProgress{Status: "build_failed",
			FailureReason: "build failed in the publish step:\nPublish directory nope does not exist!"},
			append([]string{"==> Publish directory nope does not exist!"}, rendersBuildFailed...)},
		{"a publish's root directory that does not exist", DeployProgress{Status: "build_failed",
			FailureReason: appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, renderlog.MissingRootDirectory("nope")+"\n"+renderlog.RootDirectoryCdFailure("nope"))},
			append([]string{
				`==> Root directory "nope" does not exist. Verify the Root Directory configured in your service settings.`,
				"builder.sh: line 51: cd: /opt/render/project/src/nope: No such file or directory",
			}, rendersBuildFailed...)},
		// w41/032: git's lines and bex's sentence for a failed Git LFS
		// download, as the publish step printed them.
		{"a publish whose Git LFS download failed", DeployProgress{Status: "build_failed",
			FailureReason: appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "fatal: model.bin: smudge filter lfs failed\ncould not download the repository's Git LFS files: GitHub says the repository is over its Git LFS data quota")},
			append([]string{
				"fatal: model.bin: smudge filter lfs failed",
				"could not download the repository's Git LFS files: GitHub says the repository is over its Git LFS data quota",
			}, rendersBuildFailed...)},
		// A row an operator recorded before w6/219 keeps the line it closed with.
		{"an older publish's root directory that does not exist", DeployProgress{Status: "build_failed",
			FailureReason: `the publish directory "nope/dist" does not exist in the repository at "main"`},
			[]string{`==> Build failed: the publish directory "nope/dist" does not exist in the repository at "main"`}},
		// w33/m590: the build's output stops where the kernel killed it, so
		// Render's sentence says why before Render's verdict.
		{"a build that ran out of memory", DeployProgress{Status: "build_failed", FailureReason: appv1alpha1.BuildOutOfMemoryReason("8G")},
			append([]string{"==> " + appv1alpha1.BuildOutOfMemoryReason("8G")}, rendersBuildFailed...)},
		{"an infrastructure fault", DeployProgress{Status: "build_failed", FailureReason: infra}, []string{"==> Build failed: " + infra}},
		{"an infrastructure fault stored in lower case", DeployProgress{Status: "build_failed", FailureReason: storedInfra}, []string{"==> Build failed: " + storedInfra}},
		{"the build's time limit", DeployProgress{Status: "build_failed", FailureReason: buildTime}, []string{"==> Build failed: " + buildTime}},
		{"the build's time limit stored in lower case", DeployProgress{Status: "build_failed", FailureReason: storedBuildTime}, []string{"==> Build failed: " + storedBuildTime}},
		{"a build that never started", DeployProgress{Status: "build_failed", FailureReason: "The build never started: waiting"},
			[]string{"==> Build failed: The build never started: waiting"}},
		{"a build with no reason", DeployProgress{Status: "build_failed"}, []string{"==> Build failed"}},
		{"a start command that exited 1", DeployProgress{Status: "update_failed", FailureReason: crash, ExitCode: exit(1)}, exited("1")},
		{"a start command that exited 2", DeployProgress{Status: "update_failed", FailureReason: crash, ExitCode: exit(2)}, exited("2")},
		// w6/m772: Render's verdict for status 0 (Ebook-creator#7).
		{"a start command that exited 0", DeployProgress{Status: "update_failed", FailureReason: crash, ExitCode: exit(0)}, []string{rendersExitedEarly, rendersTroubleshoot}},
		{"an exit and then the budget ran out", DeployProgress{Status: "update_failed", FailureReason: crash, ExitCode: exit(0), TimedOut: true}, rendersTimeout},
		{"killed for memory", DeployProgress{Status: "update_failed", FailureReason: oom, ExitCode: exit(137), OOMKilled: true},
			[]string{"==> Deploy failed: " + oom}},
		{"an image pull failure", DeployProgress{Status: "update_failed", FailureReason: pull}, []string{"==> Deploy failed: " + pull}},
		{"a pre-deploy command that exited", DeployProgress{Status: "pre_deploy_failed", FailureReason: "The pre-deploy command exited with code 3; check the pre-deploy logs", ExitCode: exit(3)},
			[]string{"==> Pre-deploy failed: The pre-deploy command exited with code 3; check the pre-deploy logs"}},
		{"a build failure's reason on a live deploy", DeployProgress{Status: "live", FailureReason: command, ExitCode: exit(1)}, []string{rendersLive}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := slices.Concat(closingLines(c.d, "web_service")); !slices.Equal(got, c.want) {
				t.Fatalf("closing = %q, want %q", got, c.want)
			}
		})
	}
}

// TestNoBuildPublishFailureReadsAsRendersLog is w8/395 through a read: a
// static site with no build command whose publish directory does not exist
// logs Render's cause line, then its verdict and troubleshooting line, oldest
// first, all at the close. Render's log (EthanM32122/cloaket#1) ends
// `==> Publish directory 1.0 does not exist!`, `==> Build failed 😞`, then the
// troubleshooting line.
//
// A row stored before w3-routine/248, whose reason opened in lower case,
// reads the same.
func TestNoBuildPublishFailureReadsAsRendersLog(t *testing.T) {
	for name, reason := range map[string]string{
		"now":                  appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory nope does not exist!"),
		"stored in lower case": "build failed in the publish step:\nPublish directory nope does not exist!",
	} {
		t.Run(name, func(t *testing.T) {
			app := sampleApp("site")
			app.Spec.Type, app.Spec.Repo = appv1alpha1.TypeStaticSite, "https://github.com/x/site"
			svc := newService(nil, app)
			svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
			failed := inFlightDeploy()
			failed.Status, failed.Built = "build_failed", true
			failed.FailureReason = reason
			failed.FinishedAt = failed.StartedAt.Add(20 * time.Second)
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
				return []DeployProgress{failed}, nil
			}
			entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "site", Types: []string{LogTypeBuild},
				Since: failed.CreatedAt, End: failed.FinishedAt})
			if err != nil {
				t.Fatalf("QueryLogs: %v", err)
			}
			want := []string{
				"==> Build queued",
				"==> Building from https://github.com/x/site@abc1234",
				"==> Publish directory nope does not exist!",
				"==> Build failed 😞",
				rendersTroubleshoot,
			}
			got := make([]string, len(entries))
			for i, e := range entries {
				got[i] = e.Message
			}
			if !slices.Equal(got, want) {
				t.Fatalf("build log = %q, want %q", got, want)
			}
		})
	}
}

// TestNoBuildPublishOfAMissingRootDirectoryReadsAsRendersLog is w6/219
// through a read: a static site with no build command whose root directory
// does not exist reads Render's clone lines, then its root directory line and
// its builder's (officechbusinessservices-creator/CompliCore#10), then the
// verdict and troubleshooting line, oldest first, with no `Empty build
// command` (Render's build stops before it) and no bex sentence.
func TestNoBuildPublishOfAMissingRootDirectoryReadsAsRendersLog(t *testing.T) {
	const commit = "4b399e3bd8e0af88da4a16bd20bcb827e78dda3b"
	app := sampleApp("site")
	app.Spec.Type, app.Spec.Repo = appv1alpha1.TypeStaticSite, "https://github.com/x/site"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	failed := inFlightDeploy()
	failed.Status, failed.Built, failed.Commit, failed.Repo, failed.Branch = "build_failed", true, commit, app.Spec.Repo, "main"
	failed.CloneLines = appv1alpha1.CloneLinesNarration
	failed.FailureReason = appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep,
		renderlog.MissingRootDirectory("backend")+"\n"+renderlog.RootDirectoryCdFailure("backend"))
	failed.FinishedAt = failed.StartedAt.Add(20 * time.Second)
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{failed}, nil
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "site", Types: []string{LogTypeBuild},
		Since: failed.CreatedAt, End: failed.FinishedAt})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	want := []string{
		"==> Build queued",
		renderlog.BuildShell.Line("Cloning from https://github.com/x/site"),
		renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main"),
		`==> Root directory "backend" does not exist. Verify the Root Directory configured in your service settings.`,
		"builder.sh: line 51: cd: /opt/render/project/src/backend: No such file or directory",
		"==> Build failed 😞",
		rendersTroubleshoot,
	}
	got := make([]string, len(entries))
	for i, e := range entries {
		got[i] = e.Message
	}
	if !slices.Equal(got, want) {
		t.Fatalf("build log = %q, want %q", got, want)
	}
}

// TestNoBuildPublishOfAFailedGitLFSDownloadReadsAsABuildsLog is w41/032
// through a read: a static site with no build command whose checkout could
// not download a Git LFS file reads Render's first clone line, then git's own
// lines and bex's sentence as the step printed them, then the verdict and
// troubleshooting line, as a build's log on the same commit reads. Its
// checkout never finished, so no `Checking out commit` or `Empty build
// command` comes between.
func TestNoBuildPublishOfAFailedGitLFSDownloadReadsAsABuildsLog(t *testing.T) {
	const (
		commit = "4b399e3bd8e0af88da4a16bd20bcb827e78dda3b"
		said   = `could not download the repository's Git LFS files: a file this commit stores in Git LFS does not exist on GitHub: "model.bin"`
	)
	git := []string{
		"Downloading model.bin (12 B)",
		"Error downloading object: model.bin (ad45bbf): Smudge error: Error downloading model.bin (ad45bbf): [ad45bbf] Object does not exist on the server: [404] Object does not exist on the server",
		"Errors logged to '/work/.git/lfs/logs/20261225T212557.607358.log'.",
		"Use `git lfs logs last` to view the log.",
		"error: external filter 'git-lfs filter-process' failed",
		"fatal: model.bin: smudge filter lfs failed",
	}
	app := sampleApp("site")
	app.Spec.Type, app.Spec.Repo = appv1alpha1.TypeStaticSite, "https://github.com/x/site"
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	failed := inFlightDeploy()
	failed.Status, failed.Built, failed.Commit, failed.Repo, failed.Branch = "build_failed", true, commit, app.Spec.Repo, "main"
	failed.CloneLines = appv1alpha1.CloneLinesNarration
	failed.CloneStartedAt = failed.StartedAt
	failed.FailureReason = appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, strings.Join(append(slices.Clone(git), said), "\n"))
	failed.FinishedAt = failed.StartedAt.Add(20 * time.Second)
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{failed}, nil
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "site", Types: []string{LogTypeBuild},
		Since: failed.CreatedAt, End: failed.FinishedAt})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	want := append(append([]string{"==> Build queued", renderlog.BuildShell.Line("Cloning from https://github.com/x/site")}, git...),
		said, "==> Build failed 😞", rendersTroubleshoot)
	got := make([]string, len(entries))
	for i, e := range entries {
		got[i] = e.Message
	}
	if !slices.Equal(got, want) {
		t.Fatalf("build log = %q, want %q", got, want)
	}
}

// --- GraphQL logs fragment ---

func TestGraphQLLogs(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z hello"}},
		sampleApp("web"), podFor("web", "web-1"))

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"web", startTime:"`+fixtureDay+`") { hasMore logs { message type instance } } }`)
	env := data["logs"].(map[string]any)
	list := env["logs"].([]any)
	if len(list) != 1 {
		t.Fatalf("want 1 log, got %d", len(list))
	}
	if env["hasMore"] != false {
		t.Errorf("hasMore = %v, want false for a complete page", env["hasMore"])
	}
	first := list[0].(map[string]any)
	if first["message"] != "hello" || first["type"] != LogTypeApp || first["instance"] != ids.ServiceInstanceID("web", "web-1") {
		t.Fatalf("unexpected log shape: %+v", first)
	}
}

// TestGraphQLLogsTimeWindow covers w9/m1/t002: startTime/endTime filter to the
// window exactly as REST's ?startTime=&endTime= does (both routed through the
// same LogQuery.Since/.End the pod-log fallback's keep() applies) — the
// deploy detail page's log panel depends on this to scope a query to one
// deploy's createdAt..finishedAt range.
func TestGraphQLLogsTimeWindow(t *testing.T) {
	svc := newService(map[string][]string{
		webInst: {
			"2026-07-05T00:00:01Z before the window",
			"2026-07-05T00:00:05Z inside the window",
			"2026-07-05T00:00:09Z after the window",
		},
	}, sampleApp("web"), podFor("web", webInst))

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	data := runQuery(t, schema, `{ logs(resource:"web", startTime:"2026-07-05T00:00:03Z", endTime:"2026-07-05T00:00:07Z") { logs { message } } }`)
	list := data["logs"].(map[string]any)["logs"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["message"] != "inside the window" {
		t.Fatalf("windowed logs = %+v, want exactly [inside the window]", list)
	}
}

// TestGraphQLLogsMalformedTimeErrors covers w9/m1/t002 + w9/m799/t001's
// error-shape parity: a malformed startTime/endTime is a bad request naming
// the offending field, never a silently-dropped filter, that repeats no value
// but one made of an id's characters (ADR006, w6/m1173).
func TestGraphQLLogsMalformedTimeErrors(t *testing.T) {
	svc := newService(map[string][]string{webInst: {"2026-07-05T00:00:01Z hi"}},
		sampleApp("web"), podFor("web", webInst))
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	for _, tc := range []struct{ field, query string }{
		{"startTime", `{ logs(resource:"web", startTime:"Not a time") { logs { message } } }`},
		{"endTime", `{ logs(resource:"web", endTime:"Not a time") { logs { message } } }`},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: tc.query, Context: context.Background()})
		if len(res.Errors) == 0 {
			t.Fatalf("malformed %s: want a resolver error, got none", tc.field)
		}
		msg := res.Errors[0].Message
		if want := `could not parse filter parameters: schema: error converting value for "` + tc.field + `"`; msg != want {
			t.Errorf("malformed %s error = %q, want %q", tc.field, msg, want)
		}
	}
}

// TestLogsSubscribeCapSpeaksRenderErrorDialect pins w9/m39/t001: the
// GET /v1/logs/subscribe SSE-connection-cap 429 answers in the one Render error
// dialect ({error,message,id}), not a bare {"error"}, so a Render client reading
// .message on a rejected live tail sees a real reason. One lease fills the cap
// so the next connection is refused without a live blocking stream.
func TestLogsSubscribeCapSpeaksRenderErrorDialect(t *testing.T) {
	s := &Service{Base: &core.Base{Namespace: "default"}, MaxSSEConns: 1}
	if _, _, err := s.tails.Acquire(context.Background(), s.tailPolicy(), func() (string, error) { return "tea-x", nil }); err != nil {
		t.Fatal(err) // at the cap already
	}

	rec := httptest.NewRecorder()
	s.logsSubscribe(rec, httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=srv-x", nil))

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body not JSON: %v (%q)", err, rec.Body.String())
	}
	if msg, ok := body["message"].(string); !ok || msg == "" {
		t.Errorf("429 body missing non-empty string `message`: %v", body)
	}
	if body["id"] != "too_many_requests" {
		t.Errorf("429 body id = %v, want too_many_requests", body["id"])
	}
	// The cap must be released on rejection, not leaked.
	if got := s.tails.Held(); got != 1 {
		t.Errorf("tail leases leaked: got %d, want 1", got)
	}
}

// acquireSubscription takes the slot a live tail of q's resource takes, its
// stream and its admission on one context, and answers its release.
func (s *Service) acquireSubscription(ctx context.Context, q LogQuery) (func(), error) {
	_, _, release, err := s.acquireSubscriptionWorkspace(ctx, ctx, q)
	return release, err
}

func TestSubscriptionWorkspaceCapPreservesAnotherTenantsCapacity(t *testing.T) {
	appA := sampleApp("a")
	appA.Labels = map[string]string{core.LabelTenant: "tea-a"}
	appB := sampleApp("b")
	appB.Labels = map[string]string{core.LabelTenant: "tea-b"}
	s := &Service{
		Base:                    &core.Base{Client: fakeClientWith(appA, appB), Namespace: "default"},
		MaxSSEConns:             3,
		MaxSSEConnsPerWorkspace: 2,
		MaxSSEConnsPerSubject:   0,
	}

	r1, err := s.acquireSubscription(context.Background(), LogQuery{App: "a"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := s.acquireSubscription(context.Background(), LogQuery{App: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.acquireSubscription(context.Background(), LogQuery{App: "a"}); !errors.Is(err, errSubscriptionLimit) {
		t.Fatalf("third tenant A subscription = %v, want capacity error", err)
	}
	rb, err := s.acquireSubscription(context.Background(), LogQuery{App: "b"})
	if err != nil {
		t.Fatalf("tenant B could not use reserved capacity: %v", err)
	}
	rb()
	r2()
	r1()
	if got := s.tails.Held(); got != 0 {
		t.Fatalf("global subscriptions leaked: %d", got)
	}
}

// TestLogLabelValuesPathIsNotAResourceLabel pins what the metrics Network
// card's filters reuse (w5/m58): `path` is deliberately NOT a discoverable
// label of one resource's read — a high-cardinality line field outside
// Render's six — so the metrics UI uses a free-text Path filter rather than a
// fabricated dropdown, exactly as the Logs tab does. Render's read takes the
// label and lists nothing for it, on a web service with request lines too
// (w6/355), so it answers [] without asking the store. Only a project view's
// pickers sample it (w3/084, path_values_test.go). Its Host dropdown reads
// `host`, which comes from request lines (w4/m883, loki_test.go).
func TestLogLabelValuesPathIsNotAResourceLabel(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClientWith(sampleApp("web")), Namespace: "default"},
		LabelValues: func(_ context.Context, _, label string, _ LogQuery) ([]string, error) {
			return nil, fmt.Errorf("the store was asked for %s", label)
		}}
	if got, err := svc.LogLabelValues(context.Background(), "path", LogQuery{App: "web"}); err != nil || got == nil || len(got) != 0 {
		t.Errorf("path discovery = %q %v, want []", got, err)
	}
}

// TestParseContainerLogLineTruncatesHugeMessage pins round-5 finding 17: a
// near-1MiB log record is truncated at the source so a tenant workload emitting
// huge lines cannot exhaust every downstream (count-capped) log client.
func TestParseContainerLogLineTruncatesHugeMessage(t *testing.T) {
	huge := strings.Repeat("A", maxLogMessageBytes+5000)
	entry := parseContainerLogLine("web", "web-1", core.AppContainer, LogTypeApp, "2026-08-14T00:00:00Z "+huge)
	if len(entry.Message) > maxLogMessageBytes+len(" …[truncated]") {
		t.Fatalf("message not truncated: len=%d", len(entry.Message))
	}
	if !strings.HasSuffix(entry.Message, "[truncated]") {
		t.Errorf("truncated message must carry the marker, got tail %q", entry.Message[max(0, len(entry.Message)-20):])
	}
	// A normal line is untouched.
	short := parseContainerLogLine("web", "web-1", core.AppContainer, LogTypeApp, "2026-08-14T00:00:00Z hello")
	if short.Message != "hello" {
		t.Errorf("short message = %q, want hello", short.Message)
	}
}

// --- Live-tail authorization revalidation (w4/034) ---

// freshGateChecker answers the cached admission Check from one flag and the
// authoritative CheckFresh from another — the stale-positive / fresh-deny shape
// the log-tail watchdog exists to close (an OpenFGA positive cache letting a
// revoked caller's established tail run on).
type freshGateChecker struct {
	mu         sync.Mutex
	cached     bool
	fresh      bool
	freshErr   error
	freshCalls int
}

func (c *freshGateChecker) Check(context.Context, string, string, string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cached, nil
}

func (c *freshGateChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.freshCalls++
	return c.fresh, c.freshErr
}

func (c *freshGateChecker) setFresh(allow bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fresh, c.freshErr = allow, err
}

func (c *freshGateChecker) freshCallCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.freshCalls
}

// blockingStream is an io.ReadCloser whose Read blocks until ctx ends, so a
// tail stays established long enough for the revalidation watchdog to tick.
type blockingStream struct{ ctx context.Context }

func (s blockingStream) Read([]byte) (int, error) {
	<-s.ctx.Done()
	return 0, s.ctx.Err()
}

func (s blockingStream) Close() error { return nil }

func blockingLogStream() PodLogStream {
	return func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
		return blockingStream{ctx: ctx}, nil
	}
}

// revalidationService builds a tail-capable Service with the watchdog on a
// test-fast cadence and a small global SSE cap so tests can observe slot
// release.
func revalidationService(checker *freshGateChecker, stream PodLogStream, objs ...client.Object) *Service {
	return &Service{
		Base:               &core.Base{Client: fakeClientWith(objs...), Namespace: "default", Authz: checker},
		PodLogsFollow:      stream,
		MaxSSEConns:        5,
		RevalidateInterval: 10 * time.Millisecond,
	}
}

// revalidationTestServer serves svc's REST routes behind the identity an
// auth-gate would have resolved — the Authz checker requires one in ctx.
func revalidationTestServer(svc *Service) *httptest.Server {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: "alice", Method: "session"})))
	}))
}

func subscribeSSE(t *testing.T, srv *httptest.Server, resource string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/logs/subscribe?resource="+resource, nil)
	if err != nil {
		t.Fatalf("build subscribe request: %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return resp
}

// streamDone closes when the response body ends (the server-side stream closed)
// or errors.
func streamDone(body io.ReadCloser) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, body)
	}()
	return done
}

// streamLines delivers the stream's lines as they arrive and closes at EOF.
func streamLines(body io.ReadCloser) <-chan string {
	lines := make(chan string, 16)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(body)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	return lines
}

func waitForFreshCalls(t *testing.T, c *freshGateChecker, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c.freshCallCount() >= n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("fresh re-checks = %d, want >= %d", c.freshCallCount(), n)
}

// waitForStreamEnd fails unless the stream ends within one generous bound of
// the watchdog interval (10ms cadence here; 5s absorbs slow CI).
func waitForStreamEnd(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("established tail outlived its failed re-check")
	}
}

func waitForSlotRelease(t *testing.T, svc *Service) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if svc.tails.Held() == 0 {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("SSE slot not released: %d", svc.tails.Held())
}

func TestLogStreamRevalidationEndsStaleAuthorizedTail(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	svc := revalidationService(checker, blockingLogStream(), sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("subscribe status = %d, want 200 (cached admission allow)", resp.StatusCode)
	}
	done := streamDone(resp.Body)

	// The tail is established on the CACHED allow; once the watchdog's first
	// healthy re-check has ticked, revoke: the next FRESH check (uncached, so
	// the positive cache cannot mask it) must end the stream within one
	// interval and release the subscription's cap slot.
	waitForFreshCalls(t, checker, 1)
	checker.setFresh(false, nil)

	waitForStreamEnd(t, done)
	waitForSlotRelease(t, svc)
}

func TestLogStreamRevalidationFailsClosedOnCheckerError(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	svc := revalidationService(checker, blockingLogStream(), sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	done := streamDone(resp.Body)

	// A checker that cannot be reached is a failed check, not an allow: the
	// watchdog fails closed and ends the tail.
	waitForFreshCalls(t, checker, 1)
	checker.setFresh(false, errors.New("openfga unreachable"))

	waitForStreamEnd(t, done)
	waitForSlotRelease(t, svc)
}

func TestLogStreamRevalidationEndsTailWhenAppDeleted(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	app := sampleApp("web")
	svc := revalidationService(checker, blockingLogStream(), app, podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	done := streamDone(resp.Body)

	// The resource disappearing ends the tail too: a stream of a gone App has
	// nothing left to be authorized for.
	waitForFreshCalls(t, checker, 1)
	if err := svc.Client.Delete(context.Background(), app); err != nil {
		t.Fatalf("delete App: %v", err)
	}

	waitForStreamEnd(t, done)
	waitForSlotRelease(t, svc)
}

func TestLogStreamRevalidationPreservesHealthyTail(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	pr, pw := io.Pipe()
	stream := func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
		go func() { <-ctx.Done(); _ = pr.CloseWithError(ctx.Err()) }()
		return pr, nil
	}
	svc := revalidationService(checker, stream, sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	lines := streamLines(resp.Body)

	assertLine := func(want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("healthy tail ended while waiting for %q", want)
				}
				if strings.Contains(line, want) {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q on a healthy tail", want)
			}
		}
	}

	if _, err := pw.Write([]byte("2026-08-19T00:00:01Z one\n")); err != nil {
		t.Fatalf("write line one: %v", err)
	}
	assertLine("one")

	// Several healthy re-checks tick by; an allowed re-check must not interrupt
	// delivery.
	waitForFreshCalls(t, checker, 3)
	if _, err := pw.Write([]byte("2026-08-19T00:00:02Z two\n")); err != nil {
		t.Fatalf("write line two: %v", err)
	}
	assertLine("two")
}

func TestLogStreamRevalidationEndsStaleAuthorizedWebSocketTail(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	svc := revalidationService(checker, blockingLogStream(), sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/logs/subscribe?resource=web"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()

	// Same contract as the SSE path: a fresh deny ends the established tail —
	// the server closes the connection, so the client's next read fails.
	waitForFreshCalls(t, checker, 1)
	checker.setFresh(false, nil)

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("stale-authorized WebSocket tail outlived its revocation")
	}
	waitForSlotRelease(t, svc)
}

func TestLogStreamRejectsCrossOriginWebSocketHandshake(t *testing.T) {
	checker := &freshGateChecker{cached: true, fresh: true}
	svc := revalidationService(checker, blockingLogStream(), sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/logs/subscribe?resource=web"
	headers := http.Header{"Origin": []string{"https://attacker.example"}}
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, headers)
	if conn != nil {
		conn.Close()
	}
	if err == nil {
		t.Fatal("cross-origin WebSocket handshake unexpectedly succeeded")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		status := "<nil>"
		if resp != nil {
			status = resp.Status
		}
		t.Fatalf("cross-origin WebSocket response = %s, want 403", status)
	}
	waitForSlotRelease(t, svc)
}

func TestLogStreamReconnectStillAuthorizesAtAdmission(t *testing.T) {
	// Revoked everywhere: a NEW subscription is refused at admission (the
	// watchdog only governs established tails; it is not a loophole around the
	// admission gate).
	checker := &freshGateChecker{cached: false, fresh: false}
	opened := make(chan struct{}, 1)
	stream := func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
		opened <- struct{}{}
		return blockingStream{ctx: ctx}, nil
	}
	svc := revalidationService(checker, stream, sampleApp("web"), podFor("web", "web-1"))
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reconnect after revocation = %d, want 403 at admission", resp.StatusCode)
	}
	select {
	case <-opened:
		t.Fatal("pod log stream opened despite the admission denial")
	default:
	}
}

func TestLogStreamRevalidationNegativeIntervalDisables(t *testing.T) {
	// A fresh check WOULD deny, but a negative interval restores the
	// admission-only behavior: the watchdog never ticks and the tail lives on.
	checker := &freshGateChecker{cached: true, fresh: false}
	svc := revalidationService(checker, blockingLogStream(), sampleApp("web"), podFor("web", "web-1"))
	svc.RevalidateInterval = -1
	srv := revalidationTestServer(svc)
	defer srv.Close()

	resp := subscribeSSE(t, srv, "web")
	defer resp.Body.Close()
	done := streamDone(resp.Body)

	select {
	case <-done:
		t.Fatal("tail ended with the watchdog disabled")
	case <-time.After(100 * time.Millisecond):
	}
	if got := checker.freshCallCount(); got != 0 {
		t.Errorf("fresh re-checks with the watchdog disabled = %d, want 0", got)
	}
}

// recordingLogStream is staticLogStream plus the `since` bound each follow was
// opened with — the whole point of w6/m93's fix is that the bound reaches
// kubelet, and only a fake that records it can prove that.
func recordingLogStream(lines map[string][]string, seen *[]time.Time) PodLogStream {
	return func(_ context.Context, _, pod, _ string, since time.Time) (io.ReadCloser, error) {
		*seen = append(*seen, since)
		out := make([]string, 0, len(lines[pod]))
		for _, l := range lines[pod] {
			// Mimic kubelet's own SinceTime filtering so the test exercises the
			// bound rather than trusting that it was merely passed along.
			if !since.IsZero() {
				if ts, _, ok := strings.Cut(l, " "); ok {
					if t, err := time.Parse(time.RFC3339Nano, ts); err == nil && t.Before(since) {
						continue
					}
				}
			}
			out = append(out, l)
		}
		return io.NopCloser(strings.NewReader(strings.Join(out, "\n"))), nil
	}
}

// TestSubscribeSSEEmitsResumableFrameIDs: without an `id:` per frame a browser
// EventSource has nothing to send back as Last-Event-ID on its own invisible
// reconnect, which is what left every reconnect re-reading the pod's whole log
// from offset 0 (w6/m93).
func TestSubscribeSSEEmitsResumableFrameIDs(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z live one", "2026-07-05T00:00:02Z live two"},
	}, sampleApp("web"), podFor("web", "web-1"))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "id: 2026-07-05T00:00:01Z\ndata: ") ||
		!strings.Contains(body, "id: 2026-07-05T00:00:02Z\ndata: ") {
		t.Fatalf("every SSE frame needs its line's timestamp as the id: %q", body)
	}
}

// TestSubscribeNDJSONHasNoFrameIDArtifact guards the formatting hazard the id
// change introduced: the emit closure now passes a second argument, and an
// unindexed %s in the NDJSON format would append %!(EXTRA string=…) to every
// line — corrupting the JSON for CLI clients while SSE looked fine.
func TestSubscribeNDJSONHasNoFrameIDArtifact(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z live one"},
	}, sampleApp("web"), podFor("web", "web-1"))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	serveSubscribe(t, mux, rec, httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil))

	body := rec.Body.String()
	if strings.Contains(body, "EXTRA") || strings.Contains(body, "id: ") {
		t.Fatalf("NDJSON must carry the bare JSON line and no SSE framing: %q", body)
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &line); err != nil {
		t.Fatalf("NDJSON line is not valid JSON (%v): %q", err, body)
	}
}

// TestSubscribeResumesFromLastEventID is the fix itself: a reconnect carrying
// Last-Event-ID must push that bound down to the pod stream instead of
// re-reading from offset 0. The lines were always filtered before reaching the
// viewer — this is about not shipping them from kubelet only to drop them.
func TestSubscribeResumesFromLastEventID(t *testing.T) {
	var since []time.Time
	lines := map[string][]string{
		"web-1": {
			"2026-07-05T00:00:01Z live one",
			"2026-07-05T00:00:02Z live two",
			"2026-07-05T00:00:03Z live three",
		},
	}
	svc := &Service{
		Base:          &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		PodLogs:       staticLogs(lines),
		PodLogsFollow: recordingLogStream(lines, &since),
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Last-Event-ID", "2026-07-05T00:00:02Z")
	serveSubscribe(t, mux, rec, req)

	// The follow opens where the line cap's replay starts: a minute before
	// the latest five-minute boundary at or before the bound (w8/341,
	// w3/m758).
	if len(since) != 1 || !since[0].Equal(time.Date(2026, 7, 4, 23, 59, 0, 0, time.UTC)) {
		t.Fatalf("follow opened with since=%v, want 23:59:00, a minute before the boundary at or before the Last-Event-ID bound", since)
	}
	body := rec.Body.String()
	if strings.Contains(body, "live one") {
		t.Errorf("a resumed stream must not replay lines before the cursor: %q", body)
	}
	if !strings.Contains(body, "live three") {
		t.Errorf("a resumed stream must still deliver lines after the cursor: %q", body)
	}
}

// w8/288, w6/391: Render's subscribe (the WebSocket the CLI opens) with no
// startTime sends the 100 lines before it opened and then the new ones; bex's
// followed the pod from offset 0 and replayed its whole log first, and then
// sent nothing from before it opened. With no store the backlog is read from
// the pods, and their follow begins just past it. Not parallel: it pins the
// package's tail clock, which TestMain leaves unbounded for the fixtures.
func TestATailWithNoStartTimeSendsItsBacklogThenNewLines(t *testing.T) {
	opened := time.Date(2026, 7, 5, 0, 0, 3, 0, time.UTC)
	prev := tailOpenedAt
	tailOpenedAt = func() time.Time { return opened }
	t.Cleanup(func() { tailOpenedAt = prev })
	var mu sync.Mutex
	var since []time.Time
	lines := map[string][]string{"web-1": {
		"2026-07-05T00:00:01Z before the tail",
		"2026-07-05T00:00:04Z after the tail",
	}}
	svc := newService(lines, sampleApp("web"), podFor("web", "web-1"))
	record := recordingLogStream(lines, &since)
	svc.PodLogsFollow = func(ctx context.Context, ns, pod, container string, from time.Time) (io.ReadCloser, error) {
		mu.Lock()
		defer mu.Unlock()
		return record(ctx, ns, pod, container, from)
	}
	srv := revalidationTestServer(svc)
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&type=app", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	for _, want := range []string{"before the tail", "after the tail"} {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read %q: %v", want, err)
		}
		var line renderLog
		if err := json.Unmarshal(payload, &line); err != nil || line.Message != want {
			t.Fatalf("frame %s (%v), want %q: the backlog, then the new line, each once", payload, err, want)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(since) == 0 || !since[0].Equal(newLineCap().replayFrom(time.Date(2026, 7, 5, 0, 0, 1, 1, time.UTC))) {
		t.Fatalf("follow opened with since=%v, want the cap's replay point for just past the backlog's line", since)
	}
}

// TestSubscribeIgnoresUnparseableLastEventID: a client-invented cursor must
// degrade to the unbounded read, never fail the subscription.
func TestSubscribeIgnoresUnparseableLastEventID(t *testing.T) {
	var since []time.Time
	lines := map[string][]string{"web-1": {"2026-07-05T00:00:01Z live one"}}
	svc := &Service{
		Base:          &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		PodLogs:       staticLogs(lines),
		PodLogsFollow: recordingLogStream(lines, &since),
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Last-Event-ID", "not-a-timestamp")
	serveSubscribe(t, mux, rec, req)

	if rec.Code != 200 {
		t.Fatalf("subscribe => %d, want 200 — a bad cursor is ignored, not refused", rec.Code)
	}
	if len(since) != 1 || !since[0].IsZero() {
		t.Fatalf("follow opened with since=%v, want the unbounded zero value", since)
	}
	if !strings.Contains(rec.Body.String(), "live one") {
		t.Errorf("the stream must still deliver: %q", rec.Body.String())
	}
}

// TestExplicitStartTimeWinsOverLastEventID: the caller asked for a window.
func TestExplicitStartTimeWinsOverLastEventID(t *testing.T) {
	var since []time.Time
	lines := map[string][]string{"web-1": {"2026-07-05T00:00:01Z live one"}}
	svc := &Service{
		Base:          &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		PodLogs:       staticLogs(lines),
		PodLogsFollow: recordingLogStream(lines, &since),
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/v1/logs/subscribe?resource=web&startTime=2026-07-05T00:00:05Z", nil)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Last-Event-ID", "2026-07-05T00:00:02Z")
	serveSubscribe(t, mux, rec, req)

	want := newLineCap().replayFrom(time.Date(2026, 7, 5, 0, 0, 5, 0, time.UTC))
	if len(since) != 1 || !since[0].Equal(want) {
		t.Fatalf("follow opened with since=%v, want the cap's replay point for the explicit startTime, %v", since, want)
	}
}

// TestReconnectAdvancesPastStartTime: the browser now sends the window's start
// as startTime on every connect (w6/m111), and its own invisible reconnects
// carry that startTime alongside the Last-Event-ID. When the resume cursor is
// LATER than the window start, it must still win — otherwise every reconnect
// re-reads the whole window from kubelet, the exact cost w6/m93 removed. The
// window is a floor, not a competing cursor: the later of the two bounds wins.
func TestReconnectAdvancesPastStartTime(t *testing.T) {
	var since []time.Time
	lines := map[string][]string{"web-1": {"2026-07-05T00:00:09Z live nine"}}
	svc := &Service{
		Base:          &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		PodLogs:       staticLogs(lines),
		PodLogsFollow: recordingLogStream(lines, &since),
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/v1/logs/subscribe?resource=web&startTime=2026-07-05T00:00:01Z", nil)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Last-Event-ID", "2026-07-05T00:00:08Z")
	serveSubscribe(t, mux, rec, req)

	want := newLineCap().replayFrom(time.Date(2026, 7, 5, 0, 0, 8, 0, time.UTC))
	if len(since) != 1 || !since[0].Equal(want) {
		t.Fatalf("follow opened with since=%v, want the cap's replay point for the later Last-Event-ID, %v (the window is a floor, not a re-read)", since, want)
	}
}

// TestSubscribeSSEOmitsIDForStamplessLine guards a spec-level trap in the
// resume design: per the SSE spec an empty `id:` field SETS the client's
// last-event-id buffer to empty, after which the browser stops sending the
// Last-Event-ID header at all. So a single log line with no parseable timestamp
// must emit no id line rather than an empty one — otherwise one stray line
// silently disables resume for the rest of the tail (w6/m93).
func TestSubscribeSSEOmitsIDForStamplessLine(t *testing.T) {
	svc := newService(map[string][]string{
		"web-1": {"no-timestamp-here just a message", "2026-07-05T00:00:02Z stamped"},
	}, sampleApp("web"), podFor("web", "web-1"))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web", nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, rec, req)

	body := rec.Body.String()
	if strings.Contains(body, "id: \n") {
		t.Fatalf("an empty id resets the client's cursor and must never be emitted: %q", body)
	}
	if !strings.Contains(body, "id: 2026-07-05T00:00:02Z\ndata: ") {
		t.Errorf("the stamped line must still carry its id: %q", body)
	}
	if !strings.Contains(body, "just a message") {
		t.Errorf("the stampless line must still be delivered: %q", body)
	}
}

// TestRequestStreamStatesAgreeAcrossRESTGraphQLAndMCP is w6/m131's parity guard
// (t005) over the decision t002 recorded: there are exactly THREE states for a
// request-log read, and all three adapters must agree on each.
//
//	store absent                     => 503 / error, never a fake empty page
//	store present, stream not produced => honest empty (200, logs: [])
//	store present, stream produced      => the rows
//
// The middle case is the one this milestone was filed for. It is deliberately
// INDISTINGUISHABLE from a genuinely quiet service — bex cannot tell them apart
// from one resource's vantage point (Loki's label index is empty either way), so
// inventing an error would misreport every quiet service. This test pins that
// choice so a future "make the empty state honest" change has to confront it
// rather than quietly break the quiet-service case. The platform-level
// assertion lives out-of-band in scripts/ops/request-logs-liveness.sh.
func TestRequestStreamStatesAgreeAcrossRESTGraphQLAndMCP(t *testing.T) {
	produced := []LogEntry{{
		Timestamp: "2026-07-05T00:00:01Z",
		Message:   `{"RequestMethod":"GET","DownstreamStatus":200}`,
		Labels:    map[string]string{LabelType: LogTypeRequest, LabelMethod: "GET"},
	}}

	for _, c := range []struct {
		name string
		// history nil => no store wired at all (the 503 path).
		history   LogHistorySource
		wantREST  int
		wantRows  int
		wantError bool
	}{
		{
			name:      "store absent: every surface refuses rather than answering empty",
			history:   nil,
			wantREST:  http.StatusServiceUnavailable,
			wantError: true,
		},
		{
			name:     "store present, stream not produced: an honest empty on every surface",
			history:  func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil },
			wantREST: http.StatusOK,
			wantRows: 0,
		},
		{
			name:     "store present, stream produced: the rows on every surface",
			history:  func(context.Context, string, LogQuery) ([]LogEntry, error) { return produced, nil },
			wantREST: http.StatusOK,
			wantRows: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc := newService(nil, sampleApp("web"))
			svc.PodLogs, svc.PodLogsFollow = nil, nil // force the store path
			svc.History = c.history

			// --- REST
			rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=request")
			if rec.Code != c.wantREST {
				t.Fatalf("REST => %d, want %d (%s)", rec.Code, c.wantREST, rec.Body.String())
			}
			if !c.wantError {
				var env renderLogList
				if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
					t.Fatalf("REST body: %v", err)
				}
				if len(env.Logs) != c.wantRows {
					t.Errorf("REST rows = %d, want %d", len(env.Logs), c.wantRows)
				}
				if env.HasMore {
					t.Error("REST hasMore = true, want false")
				}
			}

			// --- GraphQL
			schema, err := gqlSchema(svc)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			res := graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `{ logs(resource:"web", type:"request") { logs { message } } }`,
				Context:       context.Background(),
			})
			if c.wantError {
				if len(res.Errors) == 0 {
					t.Error("GraphQL returned no error while REST returned 503")
				}
			} else {
				if len(res.Errors) > 0 {
					t.Fatalf("GraphQL errors: %v", res.Errors)
				}
				rows, _ := res.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any)
				if len(rows) != c.wantRows {
					t.Errorf("GraphQL rows = %d, want %d", len(rows), c.wantRows)
				}
			}

			// --- MCP (exercised, not assumed — the filing hunt never ran it live)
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
			out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{"web"}, "type": []string{LogTypeRequest},
			}})
			if err != nil {
				t.Fatalf("MCP call: %v", err)
			}
			if c.wantError {
				if !out.IsError {
					t.Error("MCP succeeded while REST returned 503 — the surfaces disagree")
				}
			} else if out.IsError {
				t.Errorf("MCP errored while REST returned 200: %+v", out)
			}
		})
	}
}

// TestQuietServiceAndDarkPipelineAreTheSameResponse states the limit plainly:
// the two cases the milestone had to tell apart produce byte-identical
// responses, because from one App's vantage point they ARE identical. Recorded
// as a test so the claim in ADR018 row 182 is checkable, not just prose.
func TestQuietServiceAndDarkPipelineAreTheSameResponse(t *testing.T) {
	body := func() string {
		svc := newService(nil, sampleApp("web"))
		svc.PodLogs, svc.PodLogsFollow = nil, nil
		svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
		// A pinned window: the default one ends at the clock, so two requests a
		// second apart would differ in their paging cursors alone.
		return serveREST(svc, http.MethodGet,
			"/v1/logs?resource=web&type=request&startTime=2026-07-05T00:00:00Z&endTime=2026-07-05T01:00:00Z").Body.String()
	}
	// Same wire bytes whether the service was quiet or the shipper was dropping
	// every line — which is exactly why the guard is a scheduled platform probe
	// (scripts/ops/request-logs-liveness.sh) and not a field in this response.
	if quiet, dark := body(), body(); quiet != dark {
		t.Fatalf("expected identical responses, got %q vs %q", quiet, dark)
	}
}

// w8/024: `bex logs -r A,B --tail` streamed A only — subscribe followed
// resources[0] and dropped the rest without a word, while the history query
// over the same pair merged both. Every requested resource is followed now,
// on every transport.
func TestSubscribeFollowsEveryRequestedResource(t *testing.T) {
	newPair := func() *Service {
		return newService(map[string][]string{
			"web-1": {"2026-07-05T00:00:01Z from web"},
			"api-1": {"2026-07-05T00:00:02Z from api"},
		}, sampleApp("web"), podFor("web", "web-1"), sampleApp("api"), podFor("api", "api-1"))
	}
	for _, accept := range []string{"text/event-stream", ""} {
		for _, query := range []string{"resource=web&resource=api", "resource=api&resource=web"} {
			mux := http.NewServeMux()
			newPair().RegisterREST(mux)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+query, nil)
			if accept != "" {
				req.Header.Set("Accept", accept)
			}
			serveSubscribe(t, mux, rec, req)
			body := rec.Body.String()
			if rec.Code != 200 || !strings.Contains(body, "from web") || !strings.Contains(body, "from api") {
				t.Errorf("accept %q, %s: %d %q, want both services' lines", accept, query, rec.Code, body)
			}
		}
	}

	srv := httptest.NewServer(func() http.Handler {
		mux := http.NewServeMux()
		newPair().RegisterREST(mux)
		return mux
	}())
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&resource=api", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	seen := map[string]bool{}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for !(seen["from web"] && seen["from api"]) {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("WS read after %v: %v", seen, err)
		}
		for _, want := range []string{"from web", "from api"} {
			if strings.Contains(string(msg), want) {
				seen[want] = true
			}
		}
	}
}

// A resource the caller may not read refuses the whole tail before it opens;
// it is never merged or silently skipped.
func TestSubscribeRefusesWhenAnyResourceIsUnknown(t *testing.T) {
	svc := newService(map[string][]string{"web-1": {"2026-07-05T00:00:01Z from web"}}, sampleApp("web"), podFor("web", "web-1"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	serveSubscribe(t, mux, rec, httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource=web&resource=srv-d00000000000000000a0", nil))
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "from web") {
		t.Errorf("subscribe with an unknown second resource = %d %q, want 404 before streaming", rec.Code, rec.Body.String())
	}
}

// w8/025, w8/050, w5/m122: once a container's log is gone the kubelet answers
// the pod-log read with an untimestamped body naming its containerd id or its
// /var/log/pods path, which was served as the tenant's output. A line without
// the Timestamps:true stamp is the kubelet's, whatever it says, and becomes the
// platform line; the same words timestamped are the tenant's own. The bodies
// come from the table the shipper is tested against.
func TestTheKubeletsOwnAnswerIsAPlatformLine(t *testing.T) {
	raw, err := os.ReadFile("testdata/tenant-log-lines.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct{ Kubelet []string }
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Kubelet) == 0 {
		t.Fatalf("read the shared table: %v", err)
	}
	for _, body := range append(table.Kubelet, "some other untimestamped kubelet answer") {
		got := parseContainerLogLine("web", "web-1", "app", LogTypeApp, body)
		if got.Message != logsGoneMessage || got.Labels["container"] != progressContainer {
			t.Errorf("%q = %+v, want the platform line", body, got)
		}
		own := parseContainerLogLine("web", "web-1", "app", LogTypeApp, "2026-10-03T22:00:25Z "+body)
		if own.Labels["container"] != "app" || own.Message != body {
			t.Errorf("timestamped %q = %+v, want the tenant's line untouched", body, own)
		}
	}
}

// w5/m122: a follow starts at its since second, and the kubelet stamps nothing
// on the rest of a split line whose first chunk it skipped as older. An
// unstamped first line is therefore the tenant's text when more output
// follows, and the kubelet's own answer when the stream ends there. A follow
// opened early to warm the line cap (w8/341) drops the text: its line began
// before the warm-up, long before anything the tail shows.
func TestFollowHoldsAnUnstampedFirstLine(t *testing.T) {
	for name, tc := range map[string]struct {
		stream     []string
		warming    bool
		messages   []string
		containers []string
	}{
		"split line continued": {
			stream:     []string{"…the tail of a long line", "2026-10-05T01:00:00Z next"},
			messages:   []string{"…the tail of a long line", "next"},
			containers: []string{"app", "app"},
		},
		"the kubelet's answer": {
			stream:     []string{"unable to retrieve container logs for containerd://4336b7cbe0f1"},
			messages:   []string{logsGoneMessage},
			containers: []string{progressContainer},
		},
		"split line before the warm-up": {
			stream:     []string{"…the tail of a long line", "2026-10-05T01:00:00Z next"},
			warming:    true,
			messages:   []string{"next"},
			containers: []string{"app"},
		},
		"the kubelet's answer to a warming follow": {
			stream:     []string{"unable to retrieve container logs for containerd://4336b7cbe0f1"},
			warming:    true,
			messages:   []string{logsGoneMessage},
			containers: []string{progressContainer},
		},
	} {
		svc := &Service{PodLogsFollow: staticLogStream(map[string][]string{"web-1": tc.stream})}
		ch := make(chan LogEntry, len(tc.stream)+1)
		svc.streamContainerLogs(context.Background(), "default", "web", "web-1", "app", LogTypeApp, time.Time{}, tc.warming, ch, nil)
		close(ch)
		var messages, containers []string
		for e := range ch {
			messages, containers = append(messages, e.Message), append(containers, e.Labels["container"])
		}
		if !slices.Equal(messages, tc.messages) || !slices.Equal(containers, tc.containers) {
			t.Errorf("%s: followed %q in %q, want %q in %q", name, messages, containers, tc.messages, tc.containers)
		}
	}
}

// w8/030: the direct-pod Postgres read unwraps CNPG's envelope and drops the
// instance manager's chatter, like the shipper does for history, and the
// kubelet's own answer, like datastorelogs.ParseLine (w5/m122).
func TestManagedPostgresPodLogsUnwrapCNPG(t *testing.T) {
	pod := postgresID + "-1"
	svc := newService(map[string][]string{
		pod: {
			`2026-07-05T00:00:01Z {"level":"info","logger":"instance-manager","msg":"Starting EventSource"}`,
			`2026-07-05T00:00:01Z {"level":"info","msg":"startup probe failing","logging_pod":"dpg-test-1"}`,
			`2026-07-05T00:00:01Z {"logger":"postgres","msg":"Starting log pipe"}`,
			`2026-07-05T00:00:02Z {"logger":"postgres","msg":"record","record":{"log_time":"2026-07-05 00:00:02.000 UTC","user_name":"app","database_name":"app","process_id":"7","connection_from":"10.244.1.7:51310","session_id":"6b2a6b00.7","session_line_num":"2","error_severity":"FATAL","message":"password authentication failed for user \"app\"","backend_type":"client backend"}}`,
			// The kubelet's own answer: a datastore read drops it, as the
			// datastorelogs fallback does (w5/m122).
			`unable to retrieve container logs for containerd://4336b7cbe0f1`,
		},
	}, sampleDatabase(postgresID), databasePod(postgresID, pod))

	env := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource="+postgresID+"&startTime="+fixtureDay))
	if len(env.Logs) != 1 || env.Logs[0].Message != `[6b2a6b00.7-2] user=app,db=app,app=[unknown],client=10.244.1.7,FATAL:  password authentication failed for user "app"` {
		t.Fatalf("Postgres logs = %+v, want only the unwrapped record", env.Logs)
	}
	for _, label := range env.Logs[0].Labels {
		if label.Name == LabelLevel && label.Value != "error" {
			t.Errorf("level = %q, want error", label.Value)
		}
	}
}

// w4/m200: the node kubelet writes each stdout/stderr record whole, stamped with
// its first chunk, so a stderr line that completed while a long stdout record
// was still being written arrives first with the later stamp. The finite and
// follow readers keep both records byte-exact and the finite read orders them
// by their own timestamps.
func TestPodReadersKeepInterleavedRecordsWhole(t *testing.T) {
	mixed := `{"case":"qa-m200-mixed","value":"` + strings.Repeat("x", 48000) + `","end":"qa-m200-mixed-end"}`
	stderr := `{"case": "qa-m200-mixed-stderr", "detail": "independent"}`
	stream := []string{
		"2026-10-11T15:28:14.670223625Z " + stderr,
		"2026-10-11T15:28:14.580061542Z " + mixed,
		"2026-10-11T15:28:14.760585958Z qa-m200-done",
	}

	svc := newService(map[string][]string{webInst: stream}, sampleApp("web"), podFor("web", webInst))
	entries, err := svc.Logs(context.Background(), "web", 0)
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Timestamp+" "+e.Message)
	}
	if want := []string{stream[1], stream[0], stream[2]}; !slices.Equal(got, want) {
		t.Errorf("finite read = %d records %.80q, want the two records whole in time order", len(got), got)
	}

	follow := &Service{PodLogsFollow: staticLogStream(map[string][]string{webInst: stream})}
	ch := make(chan LogEntry, len(stream)+1)
	follow.streamContainerLogs(context.Background(), "default", "web", webInst, "app", LogTypeApp, time.Time{}, false, ch, nil)
	close(ch)
	got = got[:0]
	for e := range ch {
		got = append(got, e.Timestamp+" "+e.Message)
	}
	if !slices.Equal(got, stream) {
		t.Errorf("follow = %.80q, want each record whole in arrival order", got)
	}
}

// TestGraphQLLogEntryIDIsTheRESTRecordID (w4/m217): GraphQL history exposes
// the same per-record id REST returns, so the dashboard can keep records that
// share a millisecond apart while recognizing a replay of one.
func TestGraphQLLogEntryIDIsTheRESTRecordID(t *testing.T) {
	entries := []LogEntry{
		{Timestamp: "2026-10-16T12:24:33.681000001Z", Message: "QA_A751 same", Labels: map[string]string{LabelInstance: "pod-a"}},
		{Timestamp: "2026-10-16T12:24:33.681000002Z", Message: "QA_A751 same", Labels: map[string]string{LabelInstance: "pod-a"}},
	}
	resolve := logGQLType.Fields()["id"].Resolve
	seen := map[any]bool{}
	for _, e := range entries {
		got, err := resolve(graphql.ResolveParams{Source: e})
		if err != nil || got != toRenderLog(e).ID {
			t.Fatalf("GraphQL id = %v (%v), REST id = %q", got, err, toRenderLog(e).ID)
		}
		seen[got] = true
	}
	if len(seen) != 2 {
		t.Fatalf("records one nanosecond apart share an id: %v", seen)
	}
}
