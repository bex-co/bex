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
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// lokiAt is a service whose pods hold bufferedLine and whose log store is the
// Loki at url.
const bufferedLine = "only the pod still has this"

func lokiAt(url string, hc *http.Client) *Service {
	live := []string{"2026-07-05T00:00:01Z " + bufferedLine}
	svc := newService(map[string][]string{webInst: live, postgresID + "-1": live, keyValueID + "-0": live},
		sampleApp("web"), podFor("web", webInst),
		sampleDatabase(postgresID), databasePod(postgresID, postgresID+"-1"),
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: keyValueID, Namespace: "default"}}, keyValuePod(keyValueID, keyValueID+"-0"))
	svc.History = NewLokiSource(url, hc)
	svc.LabelValues = NewLokiLabelValuesSource(url, hc)
	return svc
}

// lokiAnswering serves every request with status and body.
func lokiAnswering(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// While the log store is down, every history read says so with one named 503
// on every surface. None answers the pods' own buffer: it lacks the lines from
// before a restart, those of replaced pods and every request line, and no
// field of Render's page could say so (w4/864).
func TestAStoreOutageIsNamedOnEverySurface(t *testing.T) {
	outages := []struct {
		name string
		url  func(t *testing.T) string
	}{
		// A closed server's port can pass to another test's server, which answers 404.
		{"connection refused", func(*testing.T) string { return "http://127.0.0.1:1" }},
		{"no answer in time", func(t *testing.T) string {
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				select {
				case <-release:
				case <-r.Context().Done():
				}
			}))
			t.Cleanup(func() { close(release); srv.Close() })
			return srv.URL
		}},
		{"500", func(t *testing.T) string { return lokiAnswering(t, http.StatusInternalServerError, "boom") }},
		{"503", func(t *testing.T) string {
			return lokiAnswering(t, http.StatusServiceUnavailable, "Ingester not ready")
		}},
		{"429", func(t *testing.T) string {
			return lokiAnswering(t, http.StatusTooManyRequests, "too many outstanding requests")
		}},
		{"cut off mid-answer", func(t *testing.T) string {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "4096")
				_, _ = w.Write([]byte(`{"status":"success","data":{`))
			}))
			t.Cleanup(srv.Close)
			return srv.URL
		}},
	}
	for _, outage := range outages {
		t.Run(outage.name, func(t *testing.T) {
			svc := lokiAt(outage.url(t), &http.Client{Timeout: 100 * time.Millisecond})

			for _, path := range []string{
				"/v1/logs?resource=web",
				"/v1/logs?resource=web&type=app",
				"/v1/logs?resource=web&type=request",
				"/v1/logs?resource=web&type=build",
				"/v1/logs?resource=web&type=app&type=build",
				"/v1/logs?resource=web&text=pod",
				"/v1/logs?resource=web&level=error",
				"/v1/logs?resource=" + postgresID,
				"/v1/logs?resource=" + keyValueID,
				"/v1/logs?resource=web&resource=" + postgresID,
				"/v1/logs/values?resource=web&label=instance",
				"/v1/logs/values?resource=web&label=host",
			} {
				rec := serveREST(svc, http.MethodGet, path)
				if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "log history is temporarily unavailable") {
					t.Errorf("REST %s = %d %s, want the named 503", path, rec.Code, rec.Body)
				}
			}

			schema, err := gqlSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			for _, query := range []string{
				`{ logs(resource: "web") { logs { message } hasMore } }`,
				`{ logLabelValues(resource: "web", label: "host") }`,
			} {
				res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()})
				if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != "LOGS_UNAVAILABLE" || res.Errors[0].Extensions["errorCode"] != "logs_unavailable" {
					t.Errorf("GraphQL %s = %+v, want LOGS_UNAVAILABLE as Render's logs_unavailable", query, res)
				}
			}

			cs := mcpClient(t, svc)
			for tool, args := range map[string]map[string]any{
				"list_logs":             {"resource": []string{"web"}},
				"list_log_label_values": {"resource": []string{"web"}, "label": "host"},
			} {
				res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil {
					t.Fatal(err)
				}
				if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.HasPrefix(text, "LOGS_UNAVAILABLE: ") || strings.Contains(text, bufferedLine) {
					t.Errorf("MCP %s = %q, want LOGS_UNAVAILABLE", tool, text)
				}
			}

			if entries, err := svc.Logs(context.Background(), "web", 10); !errors.Is(err, errLogHistoryDown) {
				t.Errorf("Logs = %v, %v, want the named outage", entries, err)
			}
		})
	}
}

// A query Loki refuses is not an outage: waiting does not mend it, so it must
// not tell the caller to try again later.
func TestAQueryTheStoreRefusesIsNoOutage(t *testing.T) {
	svc := lokiAt(lokiAnswering(t, http.StatusBadRequest, "parse error"), http.DefaultClient)
	_, err := svc.QueryLogs(context.Background(), LogQuery{App: "web"})
	if err == nil || errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("a Loki 400 = %v, want an error that is no outage", err)
	}
}

// A caller who leaves, or whose own deadline passes, says nothing about the store.
func TestACallerWhoLeavesIsNoOutage(t *testing.T) {
	svc := lokiAt(lokiAnswering(t, http.StatusOK, "{}"), http.DefaultClient)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.History(canceled, "default", LogQuery{App: "web", Limit: 1}); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled read = %v, want context.Canceled", err)
	}
	if _, err := svc.LabelValues(canceled, "default", LabelInstance, LogQuery{App: "web"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled discovery = %v, want context.Canceled", err)
	}
}

// The live tail reads the pods, so an outage of the store does not end it.
func TestTheLiveTailOutlivesAStoreOutage(t *testing.T) {
	svc := lokiAt(lokiAnswering(t, http.StatusServiceUnavailable, ""), http.DefaultClient)
	svc.PodLogsFollow = staticLogStream(map[string][]string{webInst: {time.Now().UTC().Format(time.RFC3339Nano) + " " + bufferedLine}})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var got []string
	err := svc.FollowLogs(ctx, LogQuery{App: "web"}, func(e LogEntry) error {
		got = append(got, e.Message)
		cancel()
		return nil
	})
	if len(got) == 0 || got[0] != bufferedLine {
		t.Fatalf("tail = %q, %v, want the pod's line", got, err)
	}
}
