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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// sandbox_filter_authz_order_test.go pins the logs-read invariant at the
// per-resource verbs: QueryLogs, LogLabelValues and FollowLogs authorize the
// named resource BEFORE judging the sandbox-only filters (the `sandbox`
// filter and the sandbox log type), and a job's label values authorize before
// judging the label — so a caller who may not read the resource reads the
// authz refusal, never the argument's 400. The adapters' own order lives in
// openLogRead and testdata/refusals.golden pins it; these verbs judge the
// sandbox filters after it, where the table does not reach. An authorized
// caller still reads each refusal's 400, unchanged.

// deniedLogsService serves pod logs for web and web2 behind a checker that
// refuses every relation, with a project scope that refuses every listing:
// the unauthorized caller for these cells.
func deniedLogsService() *Service {
	svc := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), sampleApp("web2"), podFor("web", "web-1"))
	svc.Base.Authz = denyLogChecker{}
	svc.Projects = &fakeProject{err: core.ErrForbidden}
	return svc
}

func serveLogsREST(svc *Service, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	return rec
}

func wantAuthzRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: want the authz refusal, got nil", what)
	}
	if errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%s: denied caller read the argument's 400 (%v), want the authz refusal", what, err)
	}
	if !errors.Is(err, core.ErrForbidden) && !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("%s: denied caller read %v, want forbidden or not found", what, err)
	}
}

func wantSandboxRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%s: authorized caller read %v, want the sandbox filters' 400", what, err)
	}
}

func TestQueryLogsSandboxFiltersAuthorizeFirst(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	sandboxed := LogQuery{App: "web", Sandbox: []string{"sbx-1"}}
	sandboxTyped := LogQuery{App: "web", Types: []string{LogTypeSandbox}}

	denied := deniedLogsService()
	_, err := denied.QueryLogs(ctx, sandboxed)
	wantAuthzRefusal(t, "QueryLogs app + sandbox filter", err)
	_, err = denied.QueryLogs(ctx, sandboxTyped)
	wantAuthzRefusal(t, "QueryLogs app + sandbox type", err)

	allowed := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), podFor("web", "web-1"))
	_, err = allowed.QueryLogs(ctx, sandboxed)
	wantSandboxRefusal(t, "QueryLogs app + sandbox filter (authorized)", err)
	_, err = allowed.QueryLogs(ctx, sandboxTyped)
	wantSandboxRefusal(t, "QueryLogs app + sandbox type (authorized)", err)
}

func TestQueryLogsSandboxFiltersAuthorizeFirstDatastoreAndJob(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})

	deniedDB := newService(nil, sampleDatabase(postgresID))
	deniedDB.Base.Authz = denyLogChecker{}
	_, err := deniedDB.QueryLogs(ctx, LogQuery{App: postgresID, Sandbox: []string{"sbx-1"}})
	wantAuthzRefusal(t, "QueryLogs datastore + sandbox filter", err)

	allowedDB := newService(nil, sampleDatabase(postgresID))
	_, err = allowedDB.QueryLogs(ctx, LogQuery{App: postgresID, Sandbox: []string{"sbx-1"}})
	wantSandboxRefusal(t, "QueryLogs datastore + sandbox filter (authorized)", err)
	if err != nil {
		if got := err.Error(); !strings.Contains(got, "sandbox filter applies to a sandbox group") {
			t.Errorf("authorized datastore refusal = %q, want the sandbox-filter sentence, not the datastore contract's", got)
		}
	}

	var reads []LogQuery
	deniedJob := jobLogsService(&reads)
	deniedJob.Base.Authz = denyLogChecker{}
	_, err = deniedJob.QueryLogs(ctx, LogQuery{App: jobLogID, Sandbox: []string{"sbx-1"}})
	wantAuthzRefusal(t, "QueryLogs job + sandbox filter", err)

	allowedJob := jobLogsService(&reads)
	_, err = allowedJob.QueryLogs(ctx, LogQuery{App: jobLogID, Sandbox: []string{"sbx-1"}})
	wantSandboxRefusal(t, "QueryLogs job + sandbox filter (authorized)", err)

	// A job's label discovery authorizes before judging the label.
	_, err = deniedJob.LogLabelValues(ctx, "bogus", LogQuery{App: jobLogID})
	wantAuthzRefusal(t, "LogLabelValues job + bad label", err)
	_, err = allowedJob.LogLabelValues(ctx, "bogus", LogQuery{App: jobLogID})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("LogLabelValues job + bad label (authorized) = %v, want the label's 400", err)
	}
}

func TestFollowLogsSandboxFiltersAuthorizeFirst(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: "session"})
	emit := func(LogEntry) error { return nil }

	denied := deniedLogsService()
	err := denied.FollowLogs(ctx, LogQuery{App: "web", Sandbox: []string{"sbx-1"}}, emit)
	wantAuthzRefusal(t, "FollowLogs app + sandbox filter", err)

	allowed := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), podFor("web", "web-1"))
	err = allowed.FollowLogs(ctx, LogQuery{App: "web", Sandbox: []string{"sbx-1"}}, emit)
	wantSandboxRefusal(t, "FollowLogs app + sandbox filter (authorized)", err)
}

func TestRESTSingleResourceSandboxFilterAuthorizeFirst(t *testing.T) {
	denied := func(path string) *httptest.ResponseRecorder {
		return serveLogsREST(deniedLogsService(), path)
	}

	valid := denied("/v1/logs?resource=web")
	if valid.Code != http.StatusForbidden && valid.Code != http.StatusNotFound {
		t.Fatalf("denied valid single-resource read = %d %s, want 403 or 404", valid.Code, valid.Body.String())
	}
	for _, path := range []string{
		"/v1/logs?resource=web&sandbox=sbx-1",
		"/v1/logs?resource=web&type=sandbox",
		"/v1/logs/values?resource=web&label=host&sandbox=sbx-1",
	} {
		rec := denied(path)
		if rec.Code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400 %s, want the authz refusal, never the argument's 400", path, rec.Body.String())
		}
		if rec.Code != valid.Code {
			t.Errorf("denied GET %s = %d %s, want exactly the valid read's %d", path, rec.Code, rec.Body.String(), valid.Code)
		}
	}

	allowed := newService(map[string][]string{
		"web-1": {"2026-07-05T00:00:01Z first boot ok"},
	}, sampleApp("web"), podFor("web", "web-1"))
	for _, path := range []string{
		"/v1/logs?resource=web&sandbox=sbx-1",
		"/v1/logs?resource=web&type=sandbox",
		"/v1/logs/values?resource=web&label=host&sandbox=sbx-1",
	} {
		if rec := serveLogsREST(allowed, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
}
