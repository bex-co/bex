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
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// requestBudgetExempt names the REST routes that outlive core.RequestBudget on
// purpose (w5/m286). Each one extends its own write deadline and streams, so a
// fixed deadline would cut it: the log tail clears its write deadline, and a
// sandbox exec SSE stream waits up to LongResumeWait for a suspended sandbox
// to resume (allowLongResume pushes the write deadline past that wait).
var requestBudgetExempt = []struct{ method, prefix string }{
	{http.MethodGet, "/v1/logs/subscribe"},
}

func budgetExempt(r *http.Request) bool {
	for _, e := range requestBudgetExempt {
		if (e.method == "" || e.method == r.Method) && strings.HasPrefix(r.URL.Path, e.prefix) {
			return true
		}
	}
	// The dashboard's Blueprint history and detail share one SSE route.
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/blueprints/") && strings.HasSuffix(r.URL.Path, "/syncs/subscribe") {
		return true
	}
	// The single-step exec is the only sandbox route that streams past the
	// budget; the {id} segment means no literal prefix can name it. Every
	// other sandbox route (get, execution history, the connect-token mints
	// that answer at once, terminate/suspend/resume, snapshot create) and
	// every attachment route (an upload's body cannot outlive the server's
	// own 28 s read timeout, and metadata, the content redirect and delete
	// are quick) answers inside the budget, so a stalled gate ends in
	// REQUEST_TIMEOUT instead of a cut connection (w3/176).
	if r.Method == http.MethodPost &&
		strings.HasPrefix(r.URL.Path, "/v1/sandboxes/") &&
		strings.HasSuffix(r.URL.Path, "/exec") {
		return true
	}
	// An MCP GET is the listening stream, held until the client leaves, as
	// Render's server holds it (mcpEndpoint.serveGetOrDelete, w37/m990).
	return r.Method == http.MethodGet && slices.Contains(mcpEndpointPaths, r.URL.Path)
}

// withRequestBudget cancels a request's context at core.RequestBudget, inside
// the server's write timeout, so a slow dependency ends in an answer
// (REQUEST_TIMEOUT on REST, QUERY_TIMEOUT on GraphQL, the gate's own 503)
// instead of a 502 whose work keeps running. It sits in front of the auth gate
// on REST, GraphQL and MCP, so the gate's store and onboarding calls share the
// budget too (w3/176); GraphQL's execution budget and each MCP tool call's
// budget nest inside it. A request that runs out of time is logged by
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
		report := &outOfTimeReport{}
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

// outOfTimeReport carries what only an inner handler knows about a request
// that ran out of time: the GraphQL operation whose execution budget ended.
type outOfTimeReport struct{ operation string }

type outOfTimeKey struct{}

// noteGraphQLOutOfTime records the first GraphQL document of the request that
// ran out of its execution budget: its type and root field (the bounded
// telemetry name) and the operation name the client sent.
func noteGraphQLOutOfTime(ctx context.Context, opType, operation, operationName string) {
	report, _ := ctx.Value(outOfTimeKey{}).(*outOfTimeReport)
	if report == nil || report.operation != "" {
		return
	}
	if len(operationName) > 64 {
		operationName = operationName[:64]
	}
	report.operation = fmt.Sprintf("%s %s operationName=%q", opType, operation, operationName)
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
// route, the GraphQL operation when one ran out, and the edge's request id
// (Rndr-Id), so a slow or stalled request can be traced from the edge log to
// its cause. A request that finished in time writes nothing.
func logOutOfTime(r *http.Request, took, budget time.Duration, ctxErr error, body *watchedBody, report *outOfTimeReport) {
	var cause string
	switch {
	case body != nil && body.timedOut:
		cause = fmt.Sprintf("its body stopped arriving after %d bytes", body.read)
	case errors.Is(ctxErr, context.DeadlineExceeded):
		cause = fmt.Sprintf("it used its %s budget", budget)
	case report.operation != "":
		cause = "its GraphQL execution budget ran out"
	default:
		return
	}
	operation := ""
	if report.operation != "" {
		operation = " (" + report.operation + ")"
	}
	log.Printf("bex-api: out of time: rndr-id=%q %s %s%s after %s: %s", edgeRequestID(r), r.Method, r.URL.Path, operation, took.Round(time.Millisecond), cause)
}
