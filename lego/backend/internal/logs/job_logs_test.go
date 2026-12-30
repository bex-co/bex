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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// job_logs_test.go pins w6/m998 t004: a one-off job's lines are read by its
// id (Render's logs `resource` takes a job's), from its service's streams
// narrowed to exactly the job's id; a job of another workspace, or one the
// caller cannot read through its service, answers as an id that names
// nothing, on REST, GraphQL and MCP.

const (
	jobLogID     = "job-d4b2c0j5lhkc73a1b2c0"
	jobLogOther  = "job-d4b2c0j5lhkc73a1b2c1"
	jobLogSrvID  = "srv-d4b2c0j5lhkc73a1b2c0"
	jobLogNobody = "job-d4b2c0j5lhkc73a1b2c9"
)

type jobLookup map[string]store.Job

func (l jobLookup) JobByID(_ context.Context, id string) (store.Job, error) {
	if j, ok := l[id]; ok {
		return j, nil
	}
	return store.Job{}, store.ErrNotFound
}

// jobLogsService serves one service in tea-home with a job of its own, and a
// job of a service in another workspace. reads records each store read.
func jobLogsService(reads *[]LogQuery) *Service {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-home", core.LabelAppID: jobLogSrvID}
	other := sampleApp("other")
	other.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-d4b2c0j5lhkc73a1b2c1"}
	svc := newService(nil, app, other)
	svc.Base.Workspace = homeWorkspaceOnly{}
	svc.Jobs = jobLookup{
		jobLogID:    {ID: jobLogID, ServiceName: jobLogSrvID, TenantID: "tea-home"},
		jobLogOther: {ID: jobLogOther, ServiceName: "srv-d4b2c0j5lhkc73a1b2c1", TenantID: "tea-other"},
	}
	svc.History = buildless(func(_ context.Context, ns string, q LogQuery) ([]LogEntry, error) {
		*reads = append(*reads, q)
		return []LogEntry{{Timestamp: "2026-12-11T10:00:01Z", Message: "hi", Labels: map[string]string{"service": "web", "instance": "job-x-abcde"}}}, nil
	})
	return svc
}

func TestJobLogsReadTheJobsLinesByItsID(t *testing.T) {
	var reads []LogQuery
	svc := jobLogsService(&reads)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+jobLogID+"&startTime=2026-12-11T09:00:00Z", nil).WithContext(ctx))
	var page renderLogList
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Logs) != 1 {
		t.Fatalf("job logs = %d %s", rec.Code, rec.Body.String())
	}
	var resource string
	for _, l := range page.Logs[0].Labels {
		if l.Name == "resource" {
			resource = l.Value
		}
	}
	if page.Logs[0].Message != "hi" || resource != jobLogID {
		t.Fatalf("line = %+v, want the job's, labeled with its id", page.Logs[0])
	}
	if len(reads) != 1 {
		t.Fatalf("store reads = %d", len(reads))
	}
	q := reads[0]
	selector := lokiSelectorFor("default", q)
	for _, want := range []string{`app="web"`, `app_id="` + jobLogID + `"`, `container="app"`} {
		if !strings.Contains(selector, want) {
			t.Errorf("selector %s lacks %s", selector, want)
		}
	}
	if strings.Contains(selector, `app_id=~`) {
		t.Errorf("selector %s admits streams that are not the job's", selector)
	}

	// The service's own read keeps the job's lines out: its app_id is the
	// service's (or a stream shipped before app_id).
	reads = nil
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+jobLogSrvID+"&startTime=2026-12-11T09:00:00Z", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || len(reads) != 1 {
		t.Fatalf("service logs = %d %s", rec.Code, rec.Body.String())
	}
	if selector := lokiSelectorFor("default", reads[0]); strings.Contains(selector, jobLogID) || !strings.Contains(selector, `app_id=~"`+jobLogSrvID+`|"`) {
		t.Errorf("service selector = %s", selector)
	}

	// Only app lines: a build or request read of a job matches nothing, and
	// neither does a type that names no line (w6/346).
	for _, types := range []string{"type=build", "type=bogus", "type=all"} {
		reads = nil
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+jobLogID+"&"+types+"&startTime=2026-12-11T09:00:00Z", nil).WithContext(ctx))
		if rec.Code != http.StatusOK || len(reads) != 0 || !strings.Contains(rec.Body.String(), `"logs":[]`) {
			t.Fatalf("a job's %s lines = %d %s (reads %d)", types, rec.Code, rec.Body.String(), len(reads))
		}
	}
}

// TestJobLogRefusalsMatchAnUnknownID: another workspace's job answers exactly
// as an id that names nothing, on every surface, and nothing is read.
func TestJobLogRefusalsMatchAnUnknownID(t *testing.T) {
	var reads []LogQuery
	svc := jobLogsService(&reads)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	restOf := func(id string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+id, nil).WithContext(ctx))
		return rec.Code, rec.Body.String()
	}
	foreignCode, foreignBody := restOf(jobLogOther)
	unknownCode, unknownBody := restOf(jobLogNobody)
	if foreignCode < 400 || foreignCode != unknownCode || foreignBody != unknownBody {
		t.Fatalf("REST foreign job = %d %s, unknown = %d %s", foreignCode, foreignBody, unknownCode, unknownBody)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlOf := func(id string) string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ logs(resource:"` + id + `") { logs { message } } }`})
		if len(res.Errors) == 0 {
			t.Fatalf("GraphQL %s read without error", id)
		}
		return res.Errors[0].Message
	}
	if foreign, unknown := gqlOf(jobLogOther), gqlOf(jobLogNobody); foreign != unknown {
		t.Fatalf("GraphQL foreign job = %q, unknown = %q", foreign, unknown)
	}

	// The in-memory MCP transport carries no identity, so the refusal is pinned
	// with a relation denial, as the managed Postgres test pins its own.
	svc.Base.Authz = denyLogChecker{}
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	mcpOf := func(id string) string {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{"resource": []string{id}}})
		if err != nil || !res.IsError {
			t.Fatalf("MCP %s = %+v, %v", id, res, err)
		}
		var text string
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		return text
	}
	if foreign, unknown := mcpOf(jobLogOther), mcpOf(jobLogNobody); foreign != unknown {
		t.Fatalf("MCP foreign job = %q, unknown = %q", foreign, unknown)
	}
	if len(reads) != 0 {
		t.Fatalf("a refused job read reached the store %d times", len(reads))
	}
}

// TestJobLogTailFollowsTheJobsLines: a subscribe on a job's id streams its
// lines from the store, labeled with its id.
func TestJobLogTailFollowsTheJobsLines(t *testing.T) {
	var reads []LogQuery
	svc := jobLogsService(&reads)
	svc.RequestPollInterval = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"}), 2*time.Second)
	defer cancel()
	var got []LogEntry
	err := svc.FollowLogs(ctx, LogQuery{App: jobLogID, Since: time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)}, func(e LogEntry) error {
		got = append(got, e)
		cancel()
		return nil
	})
	if len(got) != 1 || got[0].Message != "hi" || got[0].Labels["service"] != jobLogID {
		t.Fatalf("tail = %+v (%v)", got, err)
	}
	if len(reads) == 0 || !reads[0].job {
		t.Fatalf("tail reads = %+v", reads)
	}
}

// TestShipperFilesJobLinesUnderTheJob: the log shipper's app pipeline sets a
// job pod's app_id from app.bex.co/job, after the service id rule, so its
// lines carry the job's id and a read of the service, which admits its own id
// and unlabeled streams, never takes them.
func TestShipperFilesJobLinesUnderTheJob(t *testing.T) {
	data, err := os.ReadFile(findRepoFile(t, filepath.Join("deploy", "gitops", "base", "log-shipper.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	idx := strings.Index(body, `discovery.relabel "app_pods"`)
	if idx < 0 {
		t.Fatal(`missing discovery.relabel "app_pods"`)
	}
	block := body[idx:]
	if next := strings.Index(block[1:], `discovery.relabel "`); next >= 0 {
		block = block[:next+1]
	}
	service := strings.Index(block, `__meta_kubernetes_pod_label_bex_co_app_id"]`)
	job := strings.Index(block, `__meta_kubernetes_pod_label_app_bex_co_job"]`)
	if service < 0 || job < service {
		t.Fatalf("app_pods must set app_id from app.bex.co/job after the service id rule; block:\n%s", block)
	}
	rule := block[job:]
	rule = rule[:strings.Index(rule, "}")]
	if !strings.Contains(rule, `regex         = "(.+)"`) || !strings.Contains(rule, `target_label  = "app_id"`) {
		t.Fatalf("job rule = %s, want a non-empty job id written to app_id", rule)
	}
}

// TestServiceLogsExcludeComponentJobPods pins w38/001: one-off job and
// ephemeral shell pods carry app.bex.co/app=<app> and app.bex.co/component=job
// with no bex.co/app-id. Service-level reads (ownPods, pod-log fallback
// QueryLogs/Logs, live tail followLogs including relist, and LogLabelValues
// instance-filter resolution) must never include them, while job log reads
// (resource=job-…) keep working unchanged.
func TestServiceLogsExcludeComponentJobPods(t *testing.T) {
	created := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-home", core.LabelAppID: jobLogSrvID}
	app.CreationTimestamp = metav1.NewTime(created)

	instPod := podFor("web", "web-1")
	instPod.Labels[core.LabelAppID] = jobLogSrvID
	instPod.CreationTimestamp = metav1.NewTime(created.Add(time.Second))

	jobPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "job-cmd-abcde",
			Namespace:         "default",
			CreationTimestamp: metav1.NewTime(created.Add(time.Minute)),
			Labels: map[string]string{
				core.PodLabelApp:       "web",
				core.PodLabelComponent: appv1alpha1.ComponentJob,
				appv1alpha1.LabelJob:   jobLogID,
			},
		},
	}
	shellPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "job-shell-fghij",
			Namespace:         "default",
			CreationTimestamp: metav1.NewTime(created.Add(2 * time.Minute)),
			Labels: map[string]string{
				core.PodLabelApp:       "web",
				core.PodLabelComponent: appv1alpha1.ComponentJob,
				appv1alpha1.LabelJob:   "job-d4b2c0j5lhkc73a1b2c2",
			},
		},
	}

	podLines := map[string][]string{
		instPod.Name:  {"2026-12-12T10:05:00Z serving"},
		jobPod.Name:   {"2026-12-12T10:05:01Z one-off job stdout"},
		shellPod.Name: {"2026-12-12T10:05:02Z ==> Running '/bex-health/ssh-helper idle'"},
	}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})

	t.Run("ownPods excludes job and shell pods", func(t *testing.T) {
		svc := newService(podLines, app.DeepCopy(), instPod.DeepCopy(), jobPod.DeepCopy(), shellPod.DeepCopy())
		var q LogQuery
		q.scopeToApp(app)
		pods, err := svc.ownPods(ctx, "default", q)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range pods {
			names = append(names, p.Name)
		}
		if !slices.Equal(names, []string{instPod.Name}) {
			t.Fatalf("ownPods = %v, want [%s]", names, instPod.Name)
		}
	})

	t.Run("pod-log fallback QueryLogs and Logs exclude job and shell pods", func(t *testing.T) {
		svc := newService(podLines, app.DeepCopy(), instPod.DeepCopy(), jobPod.DeepCopy(), shellPod.DeepCopy())
		svc.Base.Workspace = homeWorkspaceOnly{}
		var readPods []string
		baseLogs := svc.PodLogs
		svc.PodLogs = func(ctx context.Context, ns, pod, container string, tail int64) (io.ReadCloser, error) {
			readPods = append(readPods, pod)
			return baseLogs(ctx, ns, pod, container, tail)
		}

		got, err := svc.QueryLogs(ctx, LogQuery{App: jobLogSrvID, Since: created})
		if err != nil {
			t.Fatalf("QueryLogs: %v", err)
		}
		if len(got) != 1 || got[0].Message != "serving" {
			t.Fatalf("QueryLogs entries = %+v, want only the service instance's line", got)
		}
		if !slices.Equal(readPods, []string{instPod.Name}) {
			t.Fatalf("QueryLogs read pods = %v, want [%s]", readPods, instPod.Name)
		}

		readPods = nil
		got, err = svc.Logs(ctx, jobLogSrvID, 0)
		if err != nil {
			t.Fatalf("Logs: %v", err)
		}
		if len(got) != 1 || got[0].Message != "serving" {
			t.Fatalf("Logs entries = %+v, want only the service instance's line", got)
		}
		if !slices.Equal(readPods, []string{instPod.Name}) {
			t.Fatalf("Logs read pods = %v, want [%s]", readPods, instPod.Name)
		}
	})

	t.Run("followLogs excludes active and newly-created job and shell pods", func(t *testing.T) {
		lateShellPod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:              "job-shell-late9",
				Namespace:         "default",
				CreationTimestamp: metav1.NewTime(created.Add(3 * time.Minute)),
				Labels: map[string]string{
					core.PodLabelApp:       "web",
					core.PodLabelComponent: appv1alpha1.ComponentJob,
					appv1alpha1.LabelJob:   "job-d4b2c0j5lhkc73a1b2c3",
				},
			},
		}
		allLines := map[string][]string{
			instPod.Name:      podLines[instPod.Name],
			jobPod.Name:       podLines[jobPod.Name],
			shellPod.Name:     podLines[shellPod.Name],
			lateShellPod.Name: {"2026-12-12T10:05:03Z ==> Running '/bex-health/ssh-helper idle'"},
		}
		svc := newService(allLines, app.DeepCopy(), instPod.DeepCopy(), jobPod.DeepCopy(), shellPod.DeepCopy())
		svc.Base.Workspace = homeWorkspaceOnly{}
		svc.TailRelistInterval = 5 * time.Millisecond

		var mu sync.Mutex
		var followed []string
		baseFollow := svc.PodLogsFollow
		svc.PodLogsFollow = func(ctx context.Context, ns, pod, container string, since time.Time) (io.ReadCloser, error) {
			mu.Lock()
			followed = append(followed, pod)
			mu.Unlock()
			return baseFollow(ctx, ns, pod, container, since)
		}

		tailCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var got []LogEntry
		firstSeen := make(chan struct{}, 1)
		done := make(chan error, 1)
		go func() {
			done <- svc.FollowLogs(tailCtx, LogQuery{App: jobLogSrvID, Since: created}, func(e LogEntry) error {
				mu.Lock()
				got = append(got, e)
				mu.Unlock()
				select {
				case firstSeen <- struct{}{}:
				default:
				}
				return nil
			})
		}()

		select {
		case <-firstSeen:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for service instance log line")
		}
		// Add a shell pod mid-tail and wait through several relist cycles.
		if err := svc.Base.Client.Create(ctx, lateShellPod); err != nil {
			t.Fatalf("create late shell pod: %v", err)
		}
		time.Sleep(40 * time.Millisecond)
		cancel()
		<-done

		mu.Lock()
		defer mu.Unlock()
		if len(got) != 1 || got[0].Message != "serving" {
			t.Fatalf("FollowLogs emitted = %+v, want only the service instance's line", got)
		}
		for _, pod := range followed {
			if pod != instPod.Name {
				t.Fatalf("FollowLogs tailed non-instance pod %q (all tailed: %v)", pod, followed)
			}
		}
	})

	t.Run("LogLabelValues excludes job pods from live instance resolution", func(t *testing.T) {
		svc := newService(podLines, app.DeepCopy(), instPod.DeepCopy(), jobPod.DeepCopy(), shellPod.DeepCopy())
		svc.Base.Workspace = homeWorkspaceOnly{}
		var queries []LogQuery
		var mu sync.Mutex // a discovery reads its days at once (readByDay)
		svc.LabelValues = func(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
			// type is a store-backed label (level answers Render's fixed
			// list without a read, w6/344): its read carries the resolved
			// instance filter.
			if label == LabelType {
				mu.Lock()
				defer mu.Unlock()
				queries = append(queries, q)
				return []string{LogTypeApp}, nil
			}
			// Return no historical instances from Loki so live ownPods is the
			// only candidate source for translateInstanceFilter.
			return nil, nil
		}

		jobInstanceID := ids.ServiceInstanceID(jobLogSrvID, jobPod.Name)
		if _, err := svc.LogLabelValues(ctx, LabelType, LogQuery{
			App:      jobLogSrvID,
			Instance: []string{jobInstanceID},
			Since:    created,
		}); err != nil {
			t.Fatalf("LogLabelValues(job instance): %v", err)
		}
		if len(queries) == 0 {
			t.Fatal("LabelValues queries = 0, want a read of each day")
		}
		for _, q := range queries {
			if !slices.Equal(q.Instance, []string{noSuchInstance}) {
				t.Fatalf("resolved job instance filter = %v, want [%s] (job pod must not resolve)", q.Instance, noSuchInstance)
			}
		}

		queries = nil
		if _, err := svc.LogLabelValues(ctx, LabelType, LogQuery{
			App:      jobLogSrvID,
			Instance: []string{ids.ServiceInstanceID(jobLogSrvID, instPod.Name)},
			Since:    created,
		}); err != nil {
			t.Fatalf("LogLabelValues(service instance): %v", err)
		}
		if len(queries) == 0 {
			t.Fatal("LabelValues(service instance) queries = 0, want a read of each day")
		}
		for _, q := range queries {
			if !slices.Equal(q.Instance, []string{instPod.Name}) {
				t.Fatalf("resolved service instance filter = %v, want [%s]", q.Instance, instPod.Name)
			}
		}
	})

	t.Run("job log reads keep working unchanged alongside service reads", func(t *testing.T) {
		var reads []LogQuery
		svc := jobLogsService(&reads)
		if err := svc.Base.Client.Create(ctx, instPod.DeepCopy()); err != nil {
			t.Fatal(err)
		}
		if err := svc.Base.Client.Create(ctx, jobPod.DeepCopy()); err != nil {
			t.Fatal(err)
		}
		got, err := svc.QueryLogs(ctx, LogQuery{App: jobLogID, Since: created})
		if err != nil {
			t.Fatalf("QueryLogs(job): %v", err)
		}
		if len(got) != 1 || got[0].Message != "hi" || got[0].Labels["service"] != jobLogID {
			t.Fatalf("job QueryLogs = %+v", got)
		}
		if len(reads) != 1 || !reads[0].job || reads[0].appID != jobLogID {
			t.Fatalf("job store reads = %+v", reads)
		}
	})
}

func jobLogsTestServer(t *testing.T, history LogHistorySource, jobs JobLookup) (*Service, *httptest.Server) {
	t.Helper()
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-home", core.LabelAppID: jobLogSrvID}
	svc := newService(nil, app)
	svc.Base.Workspace = homeWorkspaceOnly{}
	svc.Jobs = jobs
	svc.History = history
	svc.RequestPollInterval = 15 * time.Millisecond
	svc.RevalidateInterval = time.Hour
	svc.TailHeartbeatInterval = time.Hour
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	id := core.Identity{Subject: "alice", Method: "session"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), id)))
	}))
	t.Cleanup(srv.Close)
	return svc, srv
}

// w36/m1045 DoD 1 & 3: a bounded one-off job subscription
// honors both inclusive bounds across WebSocket, NDJSON and dashboard SSE and
// matches REST, GraphQL and MCP history (same IDs, timestamps, messages and
// labels), including lines older than one minute and excluding lines after
// endTime. End-only windows do not invert, omitted end allows new live lines,
// and an unbounded WebSocket starts live.
func TestJobTailHonorsExplicitTimeBoundsAndMatchesHistoryAcrossSurfaces(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	start := now.Add(-3 * time.Minute)
	end := now.Add(-10 * time.Second)
	stream := map[string]string{
		"namespace": "default",
		"app":       "web",
		"app_id":    jobLogID,
		"pod":       "job-x-abcde",
		"container": "app",
		LabelType:   LogTypeApp,
		LabelLevel:  "info",
	}
	loki := newTimedLokiServer(t, []timedStoreEntry{
		{stream: stream, at: start.Add(-time.Nanosecond), msg: "before-start"},
		{stream: stream, at: start, msg: "at-start"},
		{stream: stream, at: now.Add(-120 * time.Second), msg: "aged-120s"},
		{stream: stream, at: now.Add(-20 * time.Second), msg: "aged-20s"},
		{stream: stream, at: end, msg: "at-end"},
		{stream: stream, at: end.Add(time.Nanosecond), msg: "after-end"},
		{stream: stream, at: now.Add(-3 * time.Second), msg: "aged-3s"},
	})
	jobs := jobLookup{jobLogID: {ID: jobLogID, ServiceName: jobLogSrvID, TenantID: "tea-home"}}
	svc, srv := jobLogsTestServer(t, NewLokiSource(loki.srv.URL, loki.srv.Client()), jobs)

	id := core.Identity{Subject: "alice", Method: "session"}
	ctx := core.WithIdentity(context.Background(), id)
	startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
	endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
	wantMsgs := []string{"at-start", "aged-120s", "aged-20s", "at-end"}

	// 1. REST, GraphQL and MCP history agree on the exact inclusive interval.
	restResp, err := http.Get(srv.URL + "/v1/logs?resource=" + jobLogID + "&direction=forward&limit=100&startTime=" + startQ + "&endTime=" + endQ)
	if err != nil {
		t.Fatal(err)
	}
	defer restResp.Body.Close()
	var restPage renderLogList
	if restResp.StatusCode != http.StatusOK || json.NewDecoder(restResp.Body).Decode(&restPage) != nil {
		t.Fatalf("REST /v1/logs status = %d", restResp.StatusCode)
	}
	wantIDs, gotRestMsgs := renderLogIDsAndMessages(restPage.Logs)
	if !slices.Equal(gotRestMsgs, wantMsgs) {
		t.Fatalf("REST job history = %v, want %v", gotRestMsgs, wantMsgs)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: ctx,
		RequestString: fmt.Sprintf(`{ logs(resource: %q, direction: "forward", limit: 100, startTime: %q, endTime: %q) { logs { id message } } }`,
			jobLogID, start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano)),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL job logs: %v", gqlRes.Errors)
	}
	var gqlIDs, gqlMsgs []string
	for _, raw := range gqlRes.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any) {
		row := raw.(map[string]any)
		gqlIDs = append(gqlIDs, row["id"].(string))
		gqlMsgs = append(gqlMsgs, row["message"].(string))
	}
	if !slices.Equal(gqlIDs, wantIDs) || !slices.Equal(gqlMsgs, wantMsgs) {
		t.Fatalf("GraphQL job history = (%v, %v), want (%v, %v)", gqlIDs, gqlMsgs, wantIDs, wantMsgs)
	}

	cs := mcpClientAs(t, svc, &id)
	mcpOut, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_logs",
		Arguments: map[string]any{
			"resource":  []string{jobLogID},
			"direction": "forward",
			"limit":     100,
			"startTime": start.Format(time.RFC3339Nano),
			"endTime":   end.Format(time.RFC3339Nano),
		},
	})
	if err != nil || mcpOut.IsError {
		t.Fatalf("MCP job list_logs = %v %+v", err, mcpOut)
	}
	var mcpPage renderLogList
	if err := json.Unmarshal([]byte(mcpOut.Content[0].(*mcp.TextContent).Text), &mcpPage); err != nil {
		t.Fatal(err)
	}
	mcpIDs, mcpMsgs := renderLogIDsAndMessages(mcpPage.Logs)
	if !slices.Equal(mcpIDs, wantIDs) || !slices.Equal(mcpMsgs, wantMsgs) {
		t.Fatalf("MCP job history = (%v, %v), want (%v, %v)", mcpIDs, mcpMsgs, wantIDs, wantMsgs)
	}

	// 2. WebSocket, NDJSON and dashboard SSE match history's IDs, messages and labels.
	for _, tc := range []struct {
		name      string
		transport string
		path      string
	}{
		{"ws", "ws", "/v1/logs/subscribe?resource=" + jobLogID + "&startTime=" + startQ + "&endTime=" + endQ},
		{"ndjson", "ndjson", "/v1/logs/subscribe?resource=" + jobLogID + "&startTime=" + startQ + "&endTime=" + endQ},
		{"dashboard-sse", "sse", "/v1/logs/subscribe?resource=" + jobLogID + "&ownerId=tea-home&startTime=" + startQ + "&endTime=" + endQ},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := subscribeCollect(t, srv.URL, tc.transport, tc.path, "", len(wantMsgs), 120*time.Millisecond)
			gotIDs, gotMsgs := renderLogIDsAndMessages(got)
			if !slices.Equal(gotIDs, wantIDs) || !slices.Equal(gotMsgs, wantMsgs) {
				t.Fatalf("%s job subscribe = (%v, %v), want (%v, %v)", tc.name, gotIDs, gotMsgs, wantIDs, wantMsgs)
			}
			for i := range got {
				if !slices.Equal(got[i].Labels, restPage.Logs[i].Labels) {
					t.Errorf("%s line %d labels = %v, want %v", tc.name, i, got[i].Labels, restPage.Logs[i].Labels)
				}
			}
		})
	}

	// 3. End-only window (no startTime) does not invert and reads [end-1h, end].
	endOnlyGot, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+jobLogID+"&endTime="+endQ, "", 5, 80*time.Millisecond)
	if _, msgs := renderLogIDsAndMessages(endOnlyGot); !slices.Equal(msgs, []string{"before-start", "at-start", "aged-120s", "aged-20s", "at-end"}) {
		t.Fatalf("job end-only subscribe = %v, want every line in [end-1h, end]", msgs)
	}

	// 4. Omitted end still allows newly arriving live lines.
	liveMsg := "job-live-line"
	openDone := make(chan []renderLog, 1)
	go func() {
		lines, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+jobLogID+"&startTime="+startQ, "", 7, 160*time.Millisecond)
		openDone <- lines
	}()
	time.Sleep(40 * time.Millisecond)
	loki.append(timedStoreEntry{stream: stream, at: time.Now().UTC(), msg: liveMsg})
	openGot := <-openDone
	if _, msgs := renderLogIDsAndMessages(openGot); !slices.Contains(msgs, "aged-120s") || !slices.Contains(msgs, "aged-3s") || !slices.Contains(msgs, liveMsg) {
		t.Fatalf("job open-ended subscribe = %v, want aged-120s, aged-3s, and %q", msgs, liveMsg)
	}

	// 5. Unbounded WebSocket starts live (omits old lines, streams new ones).
	wsLiveMsg := "job-ws-live-only"
	wsDone := make(chan []renderLog, 1)
	go func() {
		lines, _ := subscribeCollect(t, srv.URL, "ws", "/v1/logs/subscribe?resource="+jobLogID, "", 2, 180*time.Millisecond)
		wsDone <- lines
	}()
	time.Sleep(50 * time.Millisecond)
	loki.append(timedStoreEntry{stream: stream, at: time.Now().UTC(), msg: wsLiveMsg})
	wsGot := <-wsDone
	if _, msgs := renderLogIDsAndMessages(wsGot); !slices.Contains(msgs, wsLiveMsg) || slices.Contains(msgs, "aged-120s") || slices.Contains(msgs, "aged-20s") || slices.Contains(msgs, "aged-3s") {
		t.Fatalf("job unbounded WebSocket = %v, want only %q and no older lines", msgs, wsLiveMsg)
	}
}

// w36/m1045 DoD 2 & 3: one-off job tails drain multi-page retained
// backlogs larger than one poll budget without gaps or duplicates, honor
// Last-Event-ID beside an explicit start, and bound idle polls once caught up.
func TestJobTailMultiPageBacklogReconnectAndIdlePollBounded(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	start := now.Add(-5 * time.Minute)
	end := now.Add(-2 * time.Minute)
	stream := map[string]string{
		"namespace": "default",
		"app":       "web",
		"app_id":    jobLogID,
		"pod":       "job-x-abcde",
		"container": "app",
		LabelType:   LogTypeApp,
		LabelLevel:  "info",
	}

	const total = 1150
	entries := make([]timedStoreEntry, total)
	for i := range total {
		entries[i] = timedStoreEntry{
			stream: stream,
			at:     start.Add(time.Duration(i) * 100 * time.Millisecond),
			msg:    fmt.Sprintf("job-backlog-%04d", i),
		}
	}
	loki := newTimedLokiServer(t, entries)
	var historyCalls atomic.Int32
	baseHistory := NewLokiSource(loki.srv.URL, loki.srv.Client())
	countingHistory := func(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
		historyCalls.Add(1)
		return baseHistory(ctx, ns, q)
	}
	jobs := jobLookup{jobLogID: {ID: jobLogID, ServiceName: jobLogSrvID, TenantID: "tea-home"}}
	_, srv := jobLogsTestServer(t, countingHistory, jobs)

	startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
	endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
	got, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+jobLogID+"&startTime="+startQ+"&endTime="+endQ, "", total, 80*time.Millisecond)
	if len(got) != total {
		t.Fatalf("job multi-page backlog emitted %d lines, want %d", len(got), total)
	}
	seenIDs := make(map[string]int, total)
	for i, l := range got {
		if want := fmt.Sprintf("job-backlog-%04d", i); l.Message != want {
			t.Fatalf("job line[%d] = %q, want %q", i, l.Message, want)
		}
		seenIDs[l.ID]++
		if seenIDs[l.ID] > 1 {
			t.Fatalf("job duplicate line ID %q", l.ID)
		}
	}
	if calls := historyCalls.Load(); calls > 14 {
		t.Errorf("settled past job backlog made %d History calls, want <= 14 (no idle replays)", calls)
	}

	// SSE reconnect with Last-Event-ID older than one minute resumes at the
	// later of startTime and Last-Event-ID and stops at endTime.
	resumeAt := entries[900].at
	wantResume := total - 900
	gotResume, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+jobLogID+"&startTime="+startQ+"&endTime="+endQ, resumeAt.Format(time.RFC3339Nano), wantResume, 60*time.Millisecond)
	if len(gotResume) != wantResume || gotResume[0].Message != "job-backlog-0900" || gotResume[len(gotResume)-1].Message != "job-backlog-1149" {
		t.Fatalf("job SSE reconnect = %d lines, want %d (0900..1149)", len(gotResume), wantResume)
	}

	// Open-ended job tail with a 3-hour start catches up once and keeps
	// subsequent idle polls bounded to ~1m.
	openStart := now.Add(-3 * time.Hour)
	idleLoki := newTimedLokiServer(t, []timedStoreEntry{
		{stream: stream, at: now.Add(-2 * time.Hour), msg: "job-old-2h"},
	})
	idleSvc, _ := jobLogsTestServer(t, NewLokiSource(idleLoki.srv.URL, idleLoki.srv.Client()), jobs)
	ctx, cancel := context.WithCancel(core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"}))
	done := make(chan error, 1)
	var idleGot []LogEntry
	go func() {
		done <- idleSvc.FollowLogs(ctx, LogQuery{App: jobLogID, Since: openStart}, func(e LogEntry) error {
			idleGot = append(idleGot, e)
			return nil
		})
	}()
	waitFor(t, func() bool { return len(idleLoki.recorded()) >= 3 })
	cancel()
	<-done
	if len(idleGot) != 1 || idleGot[0].Message != "job-old-2h" {
		t.Fatalf("job open-ended tail emitted %+v, want [job-old-2h]", idleGot)
	}
	qs := idleLoki.recorded()
	if !qs[0].start.Equal(openStart) {
		t.Errorf("job initial catch-up started at %s, want %s", qs[0].start, openStart)
	}
	for i := 1; i < len(qs); i++ {
		if span := qs[i].end.Sub(qs[i].start); span > time.Minute+2*time.Second {
			t.Errorf("job idle poll %d spanned %s (%s..%s), want <= %s", i, span, qs[i].start, qs[i].end, time.Minute)
		}
	}
}

// w36/m1045: exercises bounded job log streaming backed by a real
// PostgreSQL job row (store.PGStore) and NewLokiSource.
func TestJobTailBoundedWindowWithPGStore(t *testing.T) {
	pg := subscriptionPGStore(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	tenant, err := pg.CreateTenant(context.Background(), fmt.Sprintf("m1045-job-%d", now.UnixNano()), "pro")
	if err != nil {
		t.Fatalf("CreateTenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenant.ID)
	})
	pgJobID := ids.New(ids.Job)
	if _, err := pg.CreateJob(context.Background(), store.Job{
		ID:           pgJobID,
		TenantID:     tenant.ID,
		ServiceName:  jobLogSrvID,
		StartCommand: "echo done",
		PlanID:       "plan-srv-006",
		Status:       "succeeded",
	}); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM jobs WHERE id = $1`, pgJobID)
	})
	start := now.Add(-3 * time.Minute)
	end := now.Add(-10 * time.Second)
	stream := map[string]string{
		"namespace": "default",
		"app":       "web",
		"app_id":    pgJobID,
		"pod":       "job-pg-abcde",
		"container": "app",
		LabelType:   LogTypeApp,
		LabelLevel:  "info",
	}
	loki := newTimedLokiServer(t, []timedStoreEntry{
		{stream: stream, at: now.Add(-120 * time.Second), msg: "pg-job-120s"},
		{stream: stream, at: now.Add(-20 * time.Second), msg: "pg-job-20s"},
		{stream: stream, at: now.Add(-3 * time.Second), msg: "pg-job-3s"},
	})
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: tenant.ID, core.LabelAppID: jobLogSrvID}
	svc := newService(nil, app)
	svc.Base.Workspace = fixedWorkspaces{"alice": {tenant.ID}}
	svc.Jobs = pg
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.RequestPollInterval = 15 * time.Millisecond
	svc.RevalidateInterval = time.Hour
	svc.TailHeartbeatInterval = time.Hour
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	id := core.Identity{Subject: "alice", Method: "session"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), id)))
	}))
	defer srv.Close()

	startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
	endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
	got, _ := subscribeCollect(t, srv.URL, "ws", "/v1/logs/subscribe?resource="+pgJobID+"&startTime="+startQ+"&endTime="+endQ, "", 2, 120*time.Millisecond)
	if _, msgs := renderLogIDsAndMessages(got); !slices.Equal(msgs, []string{"pg-job-120s", "pg-job-20s"}) {
		t.Fatalf("PG-backed job WS subscribe = %v, want [pg-job-120s pg-job-20s]", msgs)
	}
}

// TestAJobsLinesNameNoInstance pins w6/374: a one-off job's lines carry no
// instance, as Render's instance filter takes a service's or a cron job's id
// alone (w6/353) and its job Logs explorer shows none
// (`shouldDisplayInstanceId: false`). They name none on REST, MCP, GraphQL
// and the SSE and WebSocket tails, and `label=instance` lists none. An
// instance filter reads none of them: an empty page with the window's
// cursors, no value, no store read and an idle tail, for a well-formed id of
// another resource, bare or in slashes, and an empty value. The id bex named
// the job's pod by is refused, as Render refuses a job- id, and a negated
// filter excludes none of the job's lines.
func TestAJobsLinesNameNoInstance(t *testing.T) {
	const start, end = "2026-12-11T09:00:00Z", "2026-12-11T11:00:00Z"
	const pod = "job-x-abcde" // the pod jobLogsService's store names
	var reads []LogQuery
	svc := jobLogsService(&reads)
	svc.LabelValues = func(_ context.Context, _ string, label string, _ LogQuery) ([]string, error) {
		return map[string][]string{LabelInstance: {pod}, LabelType: {LogTypeApp}}[label], nil
	}
	svc.TailHeartbeatInterval = 20 * time.Millisecond
	svc.RequestPollInterval = 10 * time.Millisecond
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := connectTestMCP(t, svc)
	noInstance := func(what string, l renderLog) {
		t.Helper()
		if l.Message != "hi" || slices.Contains(labelNames(l), LabelInstance) {
			t.Errorf("%s line %q labels %+v, want the job's line with no instance", what, l.Message, l.Labels)
		}
	}

	window := url.Values{"resource": {jobLogID}, "startTime": {start}, "endTime": {end}}
	page := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+window.Encode()))
	if len(page.Logs) != 1 {
		t.Fatalf("REST read %d job lines, want 1", len(page.Logs))
	}
	noInstance("REST", page.Logs[0])
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{jobLogID}, "startTime": start, "endTime": end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs: err=%v res=%+v", err, res)
	}
	var mcpPage renderLogList
	rendertest.DecodeMCPText(t, res, &mcpPage)
	if len(mcpPage.Logs) != 1 {
		t.Fatalf("MCP read %d job lines, want 1", len(mcpPage.Logs))
	}
	noInstance("MCP", mcpPage.Logs[0])
	args := fmt.Sprintf(`resource:%q, startTime:%q, endTime:%q`, jobLogID, start, end)
	data := runQuery(t, schema, `{ logs(`+args+`) { logs { message instance } } }`)
	rows := data["logs"].(map[string]any)["logs"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["instance"] != "" {
		t.Errorf("GraphQL job lines = %v, want one with no instance", rows)
	}
	from, to := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	checkSurfaces(t, "job instance", valuesOn(t, svc, LabelInstance, []string{jobLogID}, from, to, nil), []string{})
	checkSurfaces(t, "job type", valuesOn(t, svc, LabelType, []string{jobLogID}, from, to, nil), []string{LogTypeApp})

	tail := httptest.NewRecorder()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?resource="+jobLogID+"&startTime="+start, nil)
	req.Header.Set("Accept", "text/event-stream")
	serveSubscribe(t, mux, tail, req)
	frames := 0
	for _, line := range strings.Split(tail.Body.String(), "\n") {
		payload, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var l renderLog
		if err := json.Unmarshal([]byte(payload), &l); err != nil {
			t.Fatalf("SSE frame %q: %v", payload, err)
		}
		frames++
		noInstance("SSE", l)
	}
	if frames == 0 {
		t.Fatalf("SSE tail sent no job line:\n%s", tail.Body.String())
	}
	tailEnded := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(tailEnded)
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: "alice", Method: "session"})))
	}))
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+jobLogID+"&startTime="+start, nil)
	if err != nil {
		srv.Close()
		t.Fatalf("WS dial: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, frame, err := conn.ReadMessage()
	_ = conn.Close()
	srv.Close()
	// srv.Close waits for no WebSocket handler, so a store read the tail has in
	// flight would be counted below as an instance filter's.
	select {
	case <-tailEnded:
	case <-time.After(5 * time.Second):
		t.Fatal("the WS tail did not end after its client closed")
	}
	var l renderLog
	if err != nil || json.Unmarshal(frame, &l) != nil {
		t.Fatalf("WS tail frame %s: %v", frame, err)
	}
	noInstance("WS", l)

	named := ids.ServiceInstanceID(jobLogID, pod)
	for _, instance := range []string{jobLogSrvID + "-abcde", "/" + jobLogSrvID + "-abcde/", ""} {
		name := "instance=" + instance
		reads = nil
		filtered := url.Values{"resource": {jobLogID}, "instance": {instance}, "startTime": {start}, "endTime": {end}}
		rec := serveREST(svc, http.MethodGet, "/v1/logs?"+filtered.Encode())
		page := decodeLogList(t, rec)
		if len(page.Logs) != 0 || page.HasMore || page.NextStartTime != start || page.NextEndTime != end {
			t.Errorf("REST %s => %s, want an empty page with the window's cursors", name, rec.Body.String())
		}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{jobLogID}, "instance": []string{instance}, "startTime": start, "endTime": end,
		}})
		if err != nil || res.IsError {
			t.Fatalf("MCP %s: err=%v res=%+v", name, err, res)
		}
		var mcpPage renderLogList
		rendertest.DecodeMCPText(t, res, &mcpPage)
		if len(mcpPage.Logs) != 0 {
			t.Errorf("MCP %s = %q, want no line", name, renderLogMessages(mcpPage))
		}
		filtered.Set("label", LabelType)
		if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+filtered.Encode()); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("REST type values %s => %d %s, want []", name, rec.Code, rec.Body.String())
		}
		args := fmt.Sprintf(`resource:%q, instance:[%q], startTime:%q, endTime:%q`, jobLogID, instance, start, end)
		data := runQuery(t, schema, `{ logs(`+args+`) { logs { message } } values: logLabelValues(`+args+`, label:"type") }`)
		if rows := data["logs"].(map[string]any)["logs"].([]any); len(rows) != 0 {
			t.Errorf("GraphQL %s = %v, want no line", name, rows)
		}
		if raw, _ := json.Marshal(data["values"]); string(raw) != "[]" {
			t.Errorf("GraphQL type values %s = %s, want []", name, raw)
		}
		if len(reads) != 0 {
			t.Errorf("%s read the store %d times, want none", name, len(reads))
		}

		tail := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+url.Values{"resource": {jobLogID}, "instance": {instance}, "startTime": {start}}.Encode(), nil)
		req.Header.Set("Accept", "text/event-stream")
		serveSubscribe(t, mux, tail, req)
		if body := tail.Body.String(); tail.Code != http.StatusOK || strings.Contains(body, "data:") || !strings.Contains(body, ": keepalive") {
			t.Errorf("tail %s = %d %q, want keepalives and no line", name, tail.Code, body)
		}
	}

	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+jobLogID+"&instance="+named+"&startTime="+start+"&endTime="+end); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid instance ID "+named) {
		t.Errorf("REST instance=%s => %d %s, want 400 invalid instance ID", named, rec.Code, rec.Body.String())
	}

	reads = nil
	since, until := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	negated, err := svc.QueryLogs(context.Background(), LogQuery{App: jobLogID, Since: since, End: until, Limit: 100, Instance: []string{"*"}, negated: []string{LabelInstance}, viewInstance: true})
	if err != nil || len(negated) != 1 || len(reads) != 1 || len(reads[0].Instance) != 0 {
		t.Errorf("job instance IS_NOT * = %+v, %v (store reads %+v), want its line, read with no instance filter", negated, err, reads)
	}
}
