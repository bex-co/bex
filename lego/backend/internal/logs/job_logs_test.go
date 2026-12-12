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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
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

	// Only app lines: a build or request read of a job matches nothing.
	reads = nil
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/logs?resource="+jobLogID+"&type=build&startTime=2026-12-11T09:00:00Z", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || len(reads) != 0 || !strings.Contains(rec.Body.String(), `"logs":[]`) {
		t.Fatalf("a job's build lines = %d %s (reads %d)", rec.Code, rec.Body.String(), len(reads))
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
