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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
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
	svc.History = func(_ context.Context, ns string, q LogQuery) ([]LogEntry, error) {
		*reads = append(*reads, q)
		return []LogEntry{{Timestamp: "2026-12-11T10:00:01Z", Message: "hi", Labels: map[string]string{"service": "web", "instance": "job-x-abcde"}}}, nil
	}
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
		svc.LabelValues = func(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
			// type is a store-backed label (level answers Render's fixed
			// list without a read, w6/344): its read carries the resolved
			// instance filter.
			if label == LabelType {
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
		if len(queries) != 1 {
			t.Fatalf("LabelValues queries = %d, want 1", len(queries))
		}
		if !slices.Equal(queries[0].Instance, []string{noSuchInstance}) {
			t.Fatalf("resolved job instance filter = %v, want [%s] (job pod must not resolve)", queries[0].Instance, noSuchInstance)
		}

		queries = nil
		if _, err := svc.LogLabelValues(ctx, LabelType, LogQuery{
			App:      jobLogSrvID,
			Instance: []string{"*"},
			Since:    created,
		}); err != nil {
			t.Fatalf("LogLabelValues(*): %v", err)
		}
		if len(queries) != 1 {
			t.Fatalf("LabelValues(*) queries = %d, want 1", len(queries))
		}
		if !slices.Equal(queries[0].Instance, []string{instPod.Name}) {
			t.Fatalf("resolved wildcard instance filter = %v, want [%s]", queries[0].Instance, instPod.Name)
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
