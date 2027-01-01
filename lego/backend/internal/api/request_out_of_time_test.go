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

package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3/176: a browser's POST /graphql whose body stopped arriving reached the
// edge log as a 502 after 3,600 s. bex-api failed the body read at its
// ReadTimeout, but the answer met a write deadline that had expired at the
// same instant, and the connection closed unanswered. The edge's proxy
// (Go's ReverseProxy, as in Traefik) cannot end a round trip until its copy of
// the client's body ends, so it held the request until the edge load balancer
// closed the silent client an hour later. Here the client stays silent but
// connected, so before the fix the edge's proxy never returns.
//
// As in production, the client speaks HTTP/2 to the edge and the edge HTTP/1.1
// to bex-api, and the edge records what Traefik's access log does: the status
// and duration when its handler returns. bex-api runs its own ReadTimeout,
// scaled down 20 times, and keeps production's whole gap between it and the
// WriteTimeout: a ReadTimeout moved back onto the WriteTimeout fails this test
// too, and a busy machine has as long to write the answer as production does.
func TestABodyThatNeverArrivesIsAnsweredThroughTheEdge(t *testing.T) {
	logged := captureLog(t)
	h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	const scale = 20
	origin := httptest.NewUnstartedServer(h)
	writeTimeout := HTTPReadTimeout/scale + (HTTPWriteTimeout - HTTPReadTimeout)
	origin.Config.ReadTimeout = HTTPReadTimeout / scale
	origin.Config.WriteTimeout = writeTimeout
	origin.Start()
	t.Cleanup(origin.Close)
	originURL, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	type accessLine struct {
		status int
		took   time.Duration
	}
	accessLog := make(chan accessLine, 1)
	proxy := httputil.NewSingleHostReverseProxy(originURL)
	edge := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		proxy.ServeHTTP(sw, r)
		accessLog <- accessLine{sw.statusCode(), time.Since(start)}
	}))
	edge.EnableHTTP2 = true
	edge.StartTLS()
	t.Cleanup(edge.Close)

	// The body sends its first 9 bytes and then nothing, until the cleanup
	// (which runs before the servers close) ends it.
	body, stall := io.Pipe()
	t.Cleanup(func() { _ = stall.CloseWithError(errors.New("test over")) })
	go func() { _, _ = stall.Write([]byte(`{"query":`)) }()
	req, err := http.NewRequest(http.MethodPost, edge.URL+"/graphql", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Rndr-Id", "stalled-body")
	go func() {
		if resp, err := edge.Client().Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case line := <-accessLog:
		if line.status != http.StatusBadRequest || line.took >= writeTimeout {
			t.Fatalf("edge logged %d after %s, want bex-api's 400 inside its write timeout %s", line.status, line.took, writeTimeout)
		}
	case <-time.After(writeTimeout + 3*time.Second):
		t.Fatalf("the edge's proxy is still waiting on a request whose body stopped arriving; bex-api logged: %s", logged)
	}
	if line := logged.String(); !strings.Contains(line, `out of time: rndr-id="stalled-body" POST /graphql`) ||
		!strings.Contains(line, "its body stopped arriving after 9 bytes") {
		t.Errorf("log %q does not name the stalled body", line)
	}
}

// serveStalledBody sends target to h through a real server, with a body that
// stops after one byte and the server's readTimeout, and returns the answer's
// status, or 0 when none came within limit.
func serveStalledBody(t *testing.T, h http.Handler, method, target string, readTimeout, limit time.Duration) int {
	t.Helper()
	ts := httptest.NewUnstartedServer(h)
	ts.Config.ReadTimeout = readTimeout
	ts.Start()
	t.Cleanup(ts.Close)
	conn, err := net.Dial("tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() }) // before the server closes
	if _, err := fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: api.example.test\r\nAuthorization: Bearer %s\r\n"+
		"Content-Type: application/json\r\nRndr-Id: stalled\r\nContent-Length: 50\r\n\r\n{", method, target, testToken); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(limit))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// A request no route matches is answered its 404 at once: nothing waits for a
// body that no handler would read, so none of it runs out of time.
func TestAnUnmatchedRouteIsAnsweredWithoutItsBody(t *testing.T) {
	for name, maxBody := range map[string]int64{"body limit": 2 << 20, "no body limit": 0} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			_, srv := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
			srv.MaxBodyBytes = maxBody
			if code := serveStalledBody(t, buildHandler(t, srv), http.MethodPost, "/v1/no-such-route", 20*time.Second, 5*time.Second); code != http.StatusNotFound {
				t.Errorf("answer %d within 5s, want 404 (0 is none)", code)
			}
			if line := logged.String(); strings.Contains(line, "out of time") {
				t.Errorf("log %q, want no request out of time", line)
			}
		})
	}
}

// A log line names a request by its method and the route it matched. The path
// is the caller's text, whatever it holds, and one request is one line.
func TestALogLineNamesTheRouteNotThePath(t *testing.T) {
	const sent = "given%0Aby-the-caller"
	t.Run("out of time", func(t *testing.T) {
		for route, target := range map[string]string{
			"PATCH /v1/services/{id}":                     "/v1/services/" + sent,
			"PUT /v1/objects/{ownerId}/{region}/{key...}": "/v1/objects/tea-a/oregon/" + sent,
		} {
			logged := captureLog(t)
			h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
			method, _, _ := strings.Cut(route, " ")
			if code := serveStalledBody(t, h, method, target, 300*time.Millisecond, 5*time.Second); code == 0 {
				t.Errorf("%s: no answer within 5s", route)
			}
			assertOneLine(t, logged.String(), `out of time: rndr-id="stalled" `+route+" after ")
		}
	})
	t.Run("gate failure", func(t *testing.T) {
		srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{Onboard: failingOnboard{errStoreReset}})
		srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), fakeKratos(t).URL
		h := buildHandler(t, srv)
		for target, route := range map[string]string{
			"/v1/services/" + sent:      "GET /v1/services/{id}",
			"/v1/no-such-route/" + sent: "GET <unmatched>",
		} {
			logged := captureLog(t)
			if w := request(h, http.MethodGet, target, "", map[string]string{"X-Session-Token": "live-session"}); w.Code != http.StatusServiceUnavailable {
				t.Errorf("%s = %d, want the gate's 503", route, w.Code)
			}
			assertOneLine(t, logged.String(), "tenant onboarding unavailable: rndr-id=\"-\" "+route+" credential=")
		}
	})
}

// assertOneLine fails unless logged is one line that holds want and nothing
// by-the-caller.
func assertOneLine(t *testing.T, logged, want string) {
	t.Helper()
	if strings.Count(logged, "\n") != 1 || !strings.Contains(logged, want) || strings.Contains(logged, "by-the-caller") {
		t.Errorf("log %q, want one line with %q and nothing of the path", logged, want)
	}
}

// stalledOnboard is a gate dependency that answers only when its context
// ends, like a store call queued behind a held lock.
type stalledOnboard struct {
	mu    sync.Mutex
	ended []error
}

func (o *stalledOnboard) EnsureTenant(ctx context.Context, _, _ string) (string, error) {
	<-ctx.Done()
	o.mu.Lock()
	o.ended = append(o.ended, ctx.Err())
	o.mu.Unlock()
	return "", ctx.Err()
}

// The request budget starts in front of the auth gate on every surface, so a
// gate dependency that stalls ends at the budget and the caller is answered.
// Before w3/176 the budget began behind the gate on REST and not at all on
// GraphQL and MCP, and such a request had no bound.
func TestTheRequestBudgetEndsAStalledGateOnEverySurface(t *testing.T) {
	logged := captureLog(t)
	onboard := &stalledOnboard{}
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{Onboard: onboard})
	srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), fakeKratos(t).URL
	const budget = 200 * time.Millisecond
	srv.requestBudget = budget
	h := buildHandler(t, srv)

	session := map[string]string{"X-Session-Token": "live-session", "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	for surface, call := range map[string]struct{ method, path, body string }{
		"REST":    {http.MethodGet, "/v1/services", ""},
		"GraphQL": {http.MethodPost, "/graphql", `{"query":"{ services { name } }"}`},
		"MCP":     {http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"list_services","arguments":{}}}`},
	} {
		w, took := answeredWithin(t, 5*time.Second, func() *httptest.ResponseRecorder {
			return request(h, call.method, call.path, call.body, session)
		})
		if w == nil {
			t.Errorf("%s: no answer within 5s of a gate that stalls", surface)
			continue
		}
		if w.Code != http.StatusServiceUnavailable || took > budget+2*time.Second {
			t.Errorf("%s = %d after %s (%s), want the gate's 503 at the %s budget", surface, w.Code, took, w.Body.String(), budget)
		}
		if !strings.Contains(logged.String(), call.method+" "+call.path+" after ") {
			t.Errorf("%s: log %q does not name the request that ran out of time", surface, logged.String())
		}
	}
	onboard.mu.Lock()
	defer onboard.mu.Unlock()
	if len(onboard.ended) != 3 {
		t.Fatalf("onboarding ended %d times, want once per surface", len(onboard.ended))
	}
	for _, err := range onboard.ended {
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("onboarding ended with %v, want the budget's deadline", err)
		}
	}
}

// The sandbox and attachment quick routes (get, execution history, the
// connect-token mints, lifecycle, snapshot create, attachment metadata,
// redirect and delete, upload) answer inside the budget: a gate that stalls
// ends each at the budget with 503, as on every other REST route. Before the
// exemption table was narrowed to the streaming routes, these hung past the
// write timeout and the edge answered 502 (w3/176).
func TestTheRequestBudgetEndsAStalledGateOnSandboxAndAttachmentRoutes(t *testing.T) {
	onboard := &stalledOnboard{}
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{Onboard: onboard})
	srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), fakeKratos(t).URL
	const budget = 200 * time.Millisecond
	srv.requestBudget = budget
	h := buildHandler(t, srv)

	session := map[string]string{"X-Session-Token": "live-session", "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	for _, call := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/sandboxes/sbx-1", ""},
		{http.MethodGet, "/v1/sandboxes/sbx-1/execs", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/runs/stream/token", `{"command":"echo hi"}`},
		{http.MethodPost, "/v1/sandboxes/sbx-1/files/read/token?path=/tmp/x", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/terminate", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/suspend", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/resume", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/execs/exe-1/stop", ""},
		{http.MethodPost, "/v1/sandboxes/sbx-1/snapshots", `{"name":"s"}`},
		{http.MethodPost, "/v1/agent-attachments?ownerId=ws-1&name=a.txt", ""},
		{http.MethodGet, "/v1/agent-attachments/att-1", ""},
		{http.MethodGet, "/v1/agent-attachments/att-1/content", ""},
		{http.MethodDelete, "/v1/agent-attachments/att-1", ""},
	} {
		w, took := answeredWithin(t, 5*time.Second, func() *httptest.ResponseRecorder {
			return request(h, call.method, call.path, call.body, session)
		})
		if w == nil {
			t.Errorf("%s %s: no answer within 5s of a gate that stalls", call.method, call.path)
			continue
		}
		if w.Code != http.StatusServiceUnavailable || took > budget+2*time.Second {
			t.Errorf("%s %s = %d after %s (%s), want the gate's 503 at the %s budget", call.method, call.path, w.Code, took, w.Body.String(), budget)
		}
	}
}

// A deploy hook opens the same deploy the authenticated trigger verb does, so
// it ends a stalled dependency at the same request budget: a store that never
// answers the hook's token lookup is answered 503 at the budget, not hung
// past the write timeout into the edge's 502 (w3/176). Before the budget
// wrapped the deploy-hook mount, this request never ended.
func TestTheRequestBudgetEndsAStalledDeployHookLookup(t *testing.T) {
	logged := captureLog(t)
	var mu sync.Mutex
	var listEnded error
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, apps := list.(*appv1alpha1.AppList); !apps {
				return c.List(ctx, list, opts...)
			}
			<-ctx.Done()
			mu.Lock()
			listEnded = ctx.Err()
			mu.Unlock()
			return ctx.Err()
		},
	}).Build()
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	const budget = 200 * time.Millisecond
	srv.requestBudget = budget
	h := buildHandler(t, srv)

	// dhk- plus 32 zero bytes: a well-formed token no App holds, so the
	// request parks in the token lookup itself, ahead of the billing gate
	// and the trigger.
	const key = "dhk-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w, took := answeredWithin(t, 5*time.Second, func() *httptest.ResponseRecorder {
			return request(h, method, "/v1/deploy-hooks?key="+key, "", nil)
		})
		if w == nil {
			t.Fatalf("%s: no answer within 5s of a token lookup that stalls", method)
		}
		if took > budget+2*time.Second {
			t.Errorf("%s answered after %s, want it at the %s budget", method, took, budget)
		}
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s = %d (%s), want the 503 a stalled dependency is answered with", method, w.Code, w.Body.String())
		}
		if body := w.Body.String(); !strings.Contains(body, core.RequestTimeoutCode) {
			t.Errorf("%s body %q lacks %s", method, body, core.RequestTimeoutCode)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !errors.Is(listEnded, context.DeadlineExceeded) {
		t.Errorf("the blocked lookup ended with %v, want the budget's deadline", listEnded)
	}
	if line := logged.String(); !strings.Contains(line, "GET /v1/deploy-hooks after ") {
		t.Errorf("log %q does not name the hook that ran out of time", line)
	}
}

// answeredWithin runs call and gives up after limit, so a request that never
// ends fails the test instead of hanging the suite.
func answeredWithin(t *testing.T, limit time.Duration, call func() *httptest.ResponseRecorder) (*httptest.ResponseRecorder, time.Duration) {
	t.Helper()
	done := make(chan *httptest.ResponseRecorder, 1)
	start := time.Now()
	go func() { done <- call() }()
	select {
	case w := <-done:
		return w, time.Since(start)
	case <-time.After(limit):
		return nil, limit
	}
}

// A GraphQL resolver blocked on a dependency (here the Kubernetes List behind
// services) is cancelled when the request runs out of time, and the client
// gets QUERY_TIMEOUT within the bound. Whichever ends first, the request
// budget that starts in front of the gate or the document's execution budget,
// the log line names the operation.
func TestAResolverBlockedOnADependencyIsCancelledAndAnsweredInTime(t *testing.T) {
	const bound = 300 * time.Millisecond
	for name, c := range map[string]struct {
		requestBudget, execBudget time.Duration
		cause                     string
	}{
		"request budget":   {requestBudget: bound, execBudget: time.Minute, cause: "it used its 300ms budget"},
		"execution budget": {requestBudget: time.Minute, execBudget: bound, cause: "its GraphQL execution budget ran out"},
	} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			var mu sync.Mutex
			var listEnded error
			cl := fake.NewClientBuilder().WithScheme(testScheme()).WithInterceptorFuncs(interceptor.Funcs{
				List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
					if _, apps := list.(*appv1alpha1.AppList); !apps {
						return c.List(ctx, list, opts...)
					}
					<-ctx.Done()
					mu.Lock()
					listEnded = ctx.Err()
					mu.Unlock()
					return ctx.Err()
				},
			}).Build()
			_, srv := serverWith(t, &core.Base{Client: cl, Namespace: "default"}, Deps{})
			srv.requestBudget, srv.gqlBudget = c.requestBudget, c.execBudget
			h := buildHandler(t, srv)

			w, took := answeredWithin(t, 5*time.Second, func() *httptest.ResponseRecorder {
				return request(h, http.MethodPost, "/graphql", `{"query":"query StalledServices { services { name } }","operationName":"StalledServices"}`,
					map[string]string{"Authorization": "Bearer " + testToken, "Content-Type": "application/json", "Rndr-Id": "stalled-list"})
			})
			if w == nil {
				t.Fatal("no answer within 5s of a resolver blocked on its dependency")
			}
			if took > bound+2*time.Second {
				t.Errorf("answered after %s, want it at the %s bound", took, bound)
			}
			var out wireResult
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
				t.Fatalf("answer %d %s (%v), want a GraphQL result", w.Code, w.Body.String(), err)
			}
			if code := errCode(out); code != core.CodeQueryTimeout {
				t.Errorf("error code %q (%s), want %s", code, w.Body.String(), core.CodeQueryTimeout)
			}
			deadline := time.Now().Add(2 * time.Second)
			for {
				mu.Lock()
				ended := listEnded
				mu.Unlock()
				if ended != nil || time.Now().After(deadline) {
					if !errors.Is(ended, context.DeadlineExceeded) {
						t.Errorf("the blocked List ended with %v, want it cancelled at the deadline", ended)
					}
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			line := logged.String()
			for _, want := range []string{`rndr-id="stalled-list" POST /graphql (query services operationName="StalledServices")`, c.cause} {
				if !strings.Contains(line, want) {
					t.Errorf("log %q lacks %q", line, want)
				}
			}
		})
	}
}

// stalledSessionStore lists agent sessions only when its context ends.
type stalledSessionStore struct{ *apiFakeAgentSessionStore }

func (stalledSessionStore) ListAgentSessions(ctx context.Context, _ string, _ store.AgentSessionListQuery) ([]store.AgentSession, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// stalledSelection reads an MCP session's selected workspace only when its
// context ends.
type stalledSelection struct{ MCPSessionStore }

func (stalledSelection) MCPSessionWorkspace(ctx context.Context, _, _ string, _ time.Time) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// An MCP call that stalls, in its tool or in the workspace gate in front of
// it, is answered with the REQUEST_TIMEOUT tool result on both endpoints, as
// one JSON body whether or not it asks for progress, and logged with its
// tool's name. A call that asks for progress goes to the go-sdk's event
// stream, and no notification comes before its answer, so it is answered as
// JSON, as mcp-go answers it (w37/m1153); /mcp/cloud-agents answers both as
// one event on Devin's stream (w37/087). The go-sdk stops waiting for a
// call's answer when the HTTP request's context ends, so a call with as long
// as its request was answered 200 with an empty body (w34-routine/613).
func TestAStalledMCPCallIsAnsweredBeforeItsRequestEnds(t *testing.T) {
	logged := captureLog(t)
	stalledApps := fake.NewClientBuilder().WithScheme(testScheme()).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, apps := list.(*appv1alpha1.AppList); !apps {
				return c.List(ctx, list, opts...)
			}
			<-ctx.Done()
			return ctx.Err()
		},
	}).Build()
	// The call gets half a second, and its answer the rest of the budget.
	const callTime = 500 * time.Millisecond
	budget := core.RequestBudget - core.MCPCallBudget + callTime
	serve := func(selections MCPSessionStore) *httptest.Server {
		srv := NewServer(&core.Base{
			Client: stalledApps, Namespace: "default", Authz: allowAllChecker{}, Workspace: coretest.Workspaces{"tea-stalled"},
		}, Deps{
			MCPSessions:              selections,
			AgentSessionStore:        stalledSessionStore{newAPIFakeAgentSessionStore()},
			AgentSessionTuples:       apiNoopSessionTuples{},
			AgentSessionTicketSecret: []byte("01234567890123456789012345678901"),
			AgentSessionGatewayURL:   "https://gateway.example.test",
			AgentModelProxyURL:       "http://proxy.internal:8080",
		})
		srv.AgentSessions.Sandbox = apiNoopSessionLifecycle{}
		srv.HydraAdminURL = fakeHydraURL(t)
		srv.requestBudget = budget
		ts := httptest.NewServer(buildHandler(t, srv))
		t.Cleanup(ts.Close)
		return ts
	}
	tool, gate := serve(nil), serve(stalledSelection{})

	// The group ends before the log is read.
	t.Run("calls", func(t *testing.T) {
		for _, at := range []struct {
			stalls string
			ts     *httptest.Server
		}{{"tool", tool}, {"workspace gate", gate}} {
			for path, name := range map[string]string{"/mcp": "list_services", cloudAgentsMountPath: "list_agent_sessions"} {
				for asks, meta := range map[string]string{"no progress": "", "progress": `,"_meta":{"progressToken":"p1"}`} {
					t.Run(at.stalls+" "+path+" "+asks, func(t *testing.T) {
						t.Parallel()
						ctx, cancel := context.WithTimeout(context.Background(), budget+5*time.Second)
						defer cancel()
						req, err := http.NewRequestWithContext(ctx, http.MethodPost, at.ts.URL+path, strings.NewReader(
							`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+name+`","arguments":{}`+meta+`}}`))
						if err != nil {
							t.Fatal(err)
						}
						for header, value := range map[string]string{
							"Authorization": "Bearer " + testToken, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
							"Mcp-Protocol-Version": "2025-06-18", mcpSessionHeader: newMCPSessionID(),
						} {
							req.Header.Set(header, value)
						}
						start := time.Now()
						resp, err := at.ts.Client().Do(req)
						if err != nil {
							t.Fatal(err)
						}
						defer func() { _ = resp.Body.Close() }()
						body, err := io.ReadAll(resp.Body)
						took := time.Since(start)
						contentType, framed := "application/json", true
						if path == cloudAgentsMountPath {
							// One event on Devin's stream (w37/087).
							contentType = "text/event-stream"
							message, prefixed := bytes.CutPrefix(body, []byte("event: message\r\ndata: "))
							message, suffixed := bytes.CutSuffix(message, []byte("\r\n\r\n"))
							body, framed = message, prefixed && suffixed
						}
						if err != nil || !framed || resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != contentType {
							t.Fatalf("answer %d %q (%v) %q, want %s", resp.StatusCode, resp.Header.Get("Content-Type"), err, body, contentType)
						}
						var answer struct {
							ID     int
							Result struct {
								IsError bool
								Content []struct{ Text string }
							}
						}
						if err := json.Unmarshal(body, &answer); err != nil {
							t.Fatalf("body %q after %s: %v, want the tool's result", body, took, err)
						}
						if answer.ID != 7 || !answer.Result.IsError || len(answer.Result.Content) != 1 ||
							!strings.Contains(answer.Result.Content[0].Text, core.RequestTimeoutCode+": "+core.RequestTimedOutMessage) {
							t.Errorf("answer %s, want the %s tool result", body, core.RequestTimeoutCode)
						}
						if took < callTime || took >= budget {
							t.Errorf("answered after %s, want the call to have %s and its answer to go out inside the %s budget", took, callTime, budget)
						}
					})
				}
			}
		}
	})
	for _, line := range []string{"POST /mcp (tools/call list_services) after ", "POST /mcp/cloud-agents (tools/call list_agent_sessions) after "} {
		if got := strings.Count(logged.String(), line); got != 4 {
			t.Errorf("log has %d lines with %q, want one per call:\n%s", got, line, logged)
		}
	}
}

// A GraphQL client that disconnects mid-request cancels the request context
// (context.Canceled, edge 499) without running out of time. Before the fix,
// serveGraphQL's ctx.Err() != nil check recorded it as an execution-budget
// timeout, flooding production logs with sub-second "out of time" lines
// (w3-routine/176).
func TestACancelledGraphQLClientDoesNotLogOutOfTime(t *testing.T) {
	logged := captureLog(t)
	started := make(chan struct{})
	cl := fake.NewClientBuilder().WithScheme(testScheme()).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, apps := list.(*appv1alpha1.AppList); !apps {
				return c.List(ctx, list, opts...)
			}
			close(started)
			<-ctx.Done()
			return ctx.Err()
		},
	}).Build()
	_, srv := serverWith(t, &core.Base{Client: cl, Namespace: "default"}, Deps{})
	srv.requestBudget, srv.gqlBudget = time.Minute, time.Minute
	h := buildHandler(t, srv)

	reqCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"query CancelledServices { services { name } }","operationName":"CancelledServices"}`)).WithContext(reqCtx)
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Rndr-Id", "client-cancelled")

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(5 * time.Second):
		t.Fatal("resolver never reached the List call")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after client cancel")
	}
	if line := logged.String(); strings.Contains(line, "out of time:") {
		t.Errorf("client cancel logged out-of-time line: %q", line)
	}
}
