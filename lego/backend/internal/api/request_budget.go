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
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// budgetExemption is one exempt route: its pattern and the requests it is.
type budgetExemption struct {
	route string
	match func(*http.Request) bool
}

// budgetExemptions are the routes that outlive core.RequestBudget on purpose
// (w5/m286). Each streams and keeps its own write deadline, so a fixed deadline
// would cut it, and each is bounded in its place: a held stream by a lease of
// its kind (core.StreamLeases), which every one of them takes before it
// streams; the single-step sandbox exec by the time it may wait for a
// suspended sandbox to resume (LongResumeWait, which allowLongResume pushes
// the write deadline past) and then by the ssh-gateway's cap on its streams.
// TestEveryBudgetExemptRouteIsBounded holds each to it.
var budgetExemptions = []budgetExemption{
	{"GET /v1/logs/subscribe", func(r *http.Request) bool {
		return r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/logs/subscribe")
	}},
	// The dashboard's Blueprint history and detail share one SSE route.
	{"GET /v1/blueprints/{id}/syncs/subscribe", func(r *http.Request) bool {
		return r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/blueprints/") && strings.HasSuffix(r.URL.Path, "/syncs/subscribe")
	}},
	// The single-step exec is the only sandbox route that streams past the
	// budget; the {id} segment means no literal prefix can name it. Every
	// other sandbox route (get, execution history, the connect-token mints
	// that answer at once, terminate/suspend/resume, snapshot create) and
	// every attachment route (an upload's body cannot outlive the server's
	// own 28 s read timeout, and metadata, the content redirect and delete
	// are quick) answers inside the budget, so a stalled gate ends in
	// REQUEST_TIMEOUT instead of a cut connection (w3/176).
	{"POST /v1/sandboxes/{id}/exec", func(r *http.Request) bool {
		return r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/sandboxes/") && strings.HasSuffix(r.URL.Path, "/exec")
	}},
	// /mcp's GET is the listening stream, held until the client leaves, as
	// Render's server holds it (mcpEndpoint.serveGetOrDelete, w37/m990).
	// /mcp/cloud-agents refuses a GET at once, as Devin's server does
	// (admitDevinRequest, w37/091).
	{"GET /mcp", func(r *http.Request) bool {
		return r.Method == http.MethodGet && r.URL.Path == "/mcp"
	}},
}

func budgetExempt(r *http.Request) bool {
	for _, e := range budgetExemptions {
		if e.match(r) {
			return true
		}
	}
	return false
}

// withRequestBudget cancels a request's context at core.RequestBudget, inside
// the server's write timeout, so a slow dependency ends in an answer
// (REQUEST_TIMEOUT on REST, QUERY_TIMEOUT on GraphQL, the gate's own 503)
// instead of a 502 whose work keeps running. It sits in front of the auth gate
// on REST, GraphQL and MCP, so the gate's store and onboarding calls share the
// budget too (w3/176); GraphQL's execution budget and each MCP call's budget
// (mcpCallBudget) nest inside it. A request that runs out of time is logged by
// logOutOfTime.
func (s *Server) withRequestBudget(next http.Handler) http.Handler {
	budget := s.requestBudget
	if budget <= 0 {
		budget = core.RequestBudget
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if budgetExempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), budget)
		defer cancel()
		report := &outOfTimeReport{requestEnds: start.Add(budget)}
		r = r.WithContext(context.WithValue(ctx, outOfTimeKey{}, report))
		var body *watchedBody
		if r.Body != nil && r.Body != http.NoBody {
			body = &watchedBody{ReadCloser: r.Body}
			r.Body = body
		}
		next.ServeHTTP(w, r)
		logOutOfTime(r, time.Since(start), budget, ctx.Err(), body, report)
	})
}

// outOfTimeReport travels with a request on its context. It carries when the
// request's budget ends to an MCP call, whose context has no deadline, and
// brings back what only an inner handler knows about a request that ran out of
// time: the GraphQL operation or MCP call whose own budget ended, and which
// budget that was.
type outOfTimeReport struct {
	requestEnds time.Time

	mu               sync.Mutex // an MCP batch runs its calls at once
	operation, cause string
}

type outOfTimeKey struct{}

func outOfTimeReportFrom(ctx context.Context) *outOfTimeReport {
	report, _ := ctx.Value(outOfTimeKey{}).(*outOfTimeReport)
	return report
}

// note records the first operation of the request that ran out of its budget.
func (p *outOfTimeReport) note(operation, cause string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.operation == "" {
		p.operation, p.cause = operation, cause
	}
}

func (p *outOfTimeReport) noted() (operation, cause string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.operation, p.cause
}

// noteGraphQLOutOfTime notes a GraphQL document that ran out of its execution
// budget: its type and root field (the bounded telemetry name) and the
// operation name the client sent.
func noteGraphQLOutOfTime(ctx context.Context, opType, operation, operationName string) {
	if len(operationName) > 64 {
		operationName = operationName[:64]
	}
	outOfTimeReportFrom(ctx).note(fmt.Sprintf("%s %s operationName=%q", opType, operation, operationName), "its GraphQL execution budget ran out")
}

// mcpCallBudget ends an MCP call, the gates in front of its tool included,
// while its answer can still be sent: as much sooner than the HTTP request that
// carried it as core.MCPCallBudget is shorter than core.RequestBudget. The
// go-sdk runs a call on a context that keeps the request's values and drops its
// deadline, so the time comes from outOfTimeReport. A call no HTTP request
// carried (an in-memory test session) has none, and has the budget
// mcputil.AddTool gives its tool.
func mcpCallBudget(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		report := outOfTimeReportFrom(ctx)
		if report == nil {
			return next(ctx, method, req)
		}
		ctx, cancel := context.WithDeadline(ctx, report.requestEnds.Add(core.MCPCallBudget-core.RequestBudget))
		defer cancel()
		result, err := next(ctx, method, req)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			report.note(strings.TrimSpace(method+" "+calledMCPTool(req)), "its MCP call budget ran out")
		}
		return result, err
	}
}

// watchedBody counts a request body's bytes and notes a read that failed on
// the server's read deadline: a body that stopped arriving.
type watchedBody struct {
	io.ReadCloser
	read     int64
	timedOut bool
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.read += int64(n)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		b.timedOut = true
	}
	return n, err
}

// logOutOfTime writes one line for a request that ran out of time, naming the
// route (loggedRoute), the GraphQL operation or MCP tool when one ran out, and
// the edge's request id (Rndr-Id), so a slow or stalled request can be traced
// from the edge log to its cause. A request that finished in time writes
// nothing.
func logOutOfTime(r *http.Request, took, budget time.Duration, ctxErr error, body *watchedBody, report *outOfTimeReport) {
	operation, cause := report.noted()
	switch {
	case body != nil && body.timedOut:
		cause = fmt.Sprintf("its body stopped arriving after %d bytes", body.read)
	case errors.Is(ctxErr, context.DeadlineExceeded):
		cause = fmt.Sprintf("it used its %s budget", budget)
	case operation == "":
		return
	}
	if operation != "" {
		operation = " (" + operation + ")"
	}
	log.Printf("bex-api: out of time: rndr-id=%q %s%s after %s: %s", edgeRequestID(r), loggedRoute(r), operation, took.Round(time.Millisecond), cause)
}
