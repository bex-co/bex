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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// shortestReadBudget is the least a surface gives a read: a GraphQL
// document's execution budget (api.gqlExecTimeout), under MCP's and REST's.
const shortestReadBudget = 25 * time.Second

// emptyLoki is Loki's answer to a read that finds nothing.
const emptyLoki = `{"status":"success","data":{"resultType":"streams","result":[]}}`

// hangingLoki is a Loki that accepts every read and never answers one that
// hangs says it holds, counting what it was sent.
func hangingLoki(hangs func(*http.Request) bool) (*http.Client, *atomic.Int32) {
	var sent atomic.Int32
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent.Add(1)
		if hangs(r) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		body := emptyLoki
		if strings.HasSuffix(r.URL.Path, "/values") {
			body = `{"status":"success","data":[]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}, &sent
}

func everyRead(*http.Request) bool { return true }

// asked holds every read but the short one that asks whether the store
// answers at all.
func asked(r *http.Request) bool { return r.URL.Query().Get("limit") != "1" }

// readWithin is one read's error code and message on a surface, within the
// shortest budget a surface has.
type readWithin func(t *testing.T, svc *Service) (code, message string)

func overREST(path string) readWithin {
	return func(t *testing.T, svc *Service) (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), shortestReadBudget)
		defer cancel()
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want 503", rec.Code)
		}
		return "", rec.Body.String() // Render's operations carry no code
	}
}

func overGraphQL(query string) readWithin {
	return func(t *testing.T, svc *Service) (string, string) {
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), shortestReadBudget)
		defer cancel()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: ctx})
		if len(res.Errors) != 1 {
			t.Fatalf("errors = %+v, want one", res.Errors)
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return code, res.Errors[0].Message
	}
}

func overMCP(tool string, args map[string]any) readWithin {
	return func(t *testing.T, svc *Service) (string, string) {
		res, err := mcpClient(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		code, message, _ := strings.Cut(res.Content[0].(*mcp.TextContent).Text, ": ")
		return code, message
	}
}

// A read that runs out of time tells a store that answers nothing, which only
// waiting mends, from a search too large for its budget, which a narrower one
// does. Both answers come inside the budget of every surface.
func TestAReadOutOfTimeSaysWhetherTheStoreAnswers(t *testing.T) {
	reads := map[string]readWithin{
		"REST search":           overREST("/v1/logs?resource=web&text=pod"),
		"REST page":             overREST("/v1/logs?resource=web"),
		"REST build and app":    overREST("/v1/logs?resource=web&type=app&type=build"),
		"REST an instance":      overREST("/v1/logs?resource=web&instance=srv-x-abcde"),
		"REST database":         overREST("/v1/logs?resource=" + postgresID),
		"REST values":           overREST("/v1/logs/values?resource=web&label=instance"),
		"REST host values":      overREST("/v1/logs/values?resource=web&label=host"),
		"REST values of a text": overREST("/v1/logs/values?resource=web&label=statusCode&text=pod"),
		"GraphQL search":        overGraphQL(`{ logs(resource: "web", text: "pod") { logs { message } } }`),
		"GraphQL values":        overGraphQL(`{ logLabelValues(resource: "web", label: "host") }`),
		"MCP search":            overMCP("list_logs", map[string]any{"resource": []string{"web"}, "text": []string{"pod"}}),
		"MCP values":            overMCP("list_log_label_values", map[string]any{"resource": []string{"web"}, "label": "host"}),
	}
	for _, store := range []struct {
		name  string
		hangs func(*http.Request) bool
		want  *core.CodedError
	}{
		{"hangs on every read", everyRead, errLogHistoryDown},
		{"hangs on what was asked", asked, errLogSearchTimeout},
	} {
		for name, read := range reads {
			t.Run(store.name+"/"+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					hc, _ := hangingLoki(store.hangs)
					started := time.Now()
					code, message := read(t, lokiAt("http://loki", hc))
					if took := time.Since(started); took >= shortestReadBudget {
						t.Errorf("answered after %v, want under the %v a GraphQL read has", took, shortestReadBudget)
					}
					if !strings.Contains(message, store.want.Error()) || (code != "" && code != store.want.Code) {
						t.Errorf("answer = %q %q, want %s: %s", code, message, store.want.Code, store.want.Error())
					}
				})
			})
		}
	}
}

// A caller who leaves while the store is asked whether it answers learns
// nothing about it.
func TestACallerWhoLeavesARunOutReadGetsNoVerdict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hc, sent := hangingLoki(everyRead)
		svc := lokiAt("http://loki", hc)
		for name, read := range map[string]func(context.Context) error{
			"search": func(ctx context.Context) error {
				_, err := svc.History(ctx, "default", LogQuery{App: "web", Search: []string{"pod"}})
				return err
			},
			"values": func(ctx context.Context) error {
				_, err := svc.LabelValues(ctx, "default", LabelInstance, LogQuery{App: "web"})
				return err
			},
		} {
			sent.Store(0)
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(lokiScanBudget+lokiAliveBudget/2, cancel)
			if err := read(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, core.ErrUnavailable) {
				t.Errorf("%s = %v, want the caller's cancellation", name, err)
			}
			if n := sent.Load(); n != 2 {
				t.Errorf("%s sent %d reads, want it to leave during the second", name, n)
			}
		}
	})
}

// A read that succeeds asks the store nothing more.
func TestAReadInTimeAsksNothingMore(t *testing.T) {
	hc, sent := hangingLoki(func(*http.Request) bool { return false })
	svc := lokiAt("http://loki", hc)
	since := time.Now().Add(-30 * time.Minute)
	if _, err := svc.History(context.Background(), "default", LogQuery{App: "web", Search: []string{"pod"}, Since: since}); err != nil || sent.Load() != 1 {
		t.Errorf("a search = %v after %d reads, want one", err, sent.Load())
	}
	sent.Store(0)
	if _, err := svc.LabelValues(context.Background(), "default", LabelInstance, LogQuery{App: "web", Since: since}); err != nil || sent.Load() != 1 {
		t.Errorf("a discovery = %v after %d reads, want one", err, sent.Load())
	}
}
