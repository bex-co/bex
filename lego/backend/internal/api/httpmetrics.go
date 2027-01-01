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
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/clitelemetry"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/panics"
)

// OriginMetrics is bex-api's own request telemetry — the ORIGIN half of the
// picture whose only half used to be Traefik's edge counters (docs/ADR088 §6
// recorded that as a known gap; w3/m84 closes it). With both halves, an API
// incident can be attributed: an origin-side 2xx under an edge-side error is
// the edge/LB, an origin-side 5xx is bex-api.
//
// Every label is bounded by construction, because a metric label is the one
// place a tenant string turns into permanent server memory:
//
//   - surface: rest | graphql | mcp | auth | internal (closed set below).
//   - route: the REGISTERED mux PATTERN the request matched ("GET
//     /v1/services/{serviceId}"), never the raw path — so no srv-…/dpg-…/tea-…
//     id can ever become a series. Nothing matched => "unmatched", which is also
//     what a path scanner collapses into.
//   - method: bounded to the HTTP methods bex registers; anything else folds to
//     "other" (a client may send any valid token).
//   - status: the response code as written, and 500 for a request whose handler
//     panicked, whatever it had written. A REST request, and one on any
//     surface still in the auth gate, that ended because its caller hung up
//     reads 499 (core.WriteHangUp), apart from the 5xx of a failure, as
//     Traefik's edge counts it.
//   - GraphQL operation: the document's first top-level field, and only when
//     apiActions (api_actions.go) lists it;
//     everything else, including an anonymous or unparseable document, is
//     "other". type is query/mutation/subscription, outcome the closed
//     classification below. Each member of a batch is one observation of its
//     own time (w22/m1090); a request refused before any document ran is one
//     "other" observation.
//   - MCP tool: the REGISTERED tool name only — an unknown tool creates no
//     series at all.
//
// Streaming responses (SSE log tails, MCP SSE, hijacked upgrades) are counted in
// http_requests_total but deliberately NOT observed into the duration histogram:
// a tail that is healthy for an hour would otherwise dominate every bucket and
// make the p95 of ordinary unary requests unreadable. Their latency question is
// "did it start and stay up", answered by the in-flight gauge and the counter.
type OriginMetrics struct {
	duration  *prometheus.HistogramVec
	requests  *prometheus.CounterVec
	inFlight  *prometheus.GaugeVec
	graphql   *prometheus.HistogramVec
	mcpTools  *prometheus.HistogramVec
	telemetry *prometheus.CounterVec
	// cliRequests counts the REST requests the CLI sends (ADR113 D6): what
	// the stored telemetry events are compared against.
	cliRequests *prometheus.CounterVec
	// auth is the gate's own telemetry (introspection misses, admission sheds,
	// the Hydra round trip): authmetrics.go.
	auth authMetrics
	// keyFailures counts API keys refused as bearers (auth_apikey.go).
	keyFailures *prometheus.CounterVec
	// mcpSessionless counts the streamable-HTTP MCP POSTs that carry no
	// session and answer mcp-go's 404 (mcp_session.go): who meets it
	// (w37/m990).
	mcpSessionless *prometheus.CounterVec
}

// Request surfaces — the coarse "which product surface" axis every panel and
// the origin alert rules group by.
const (
	// Aliases, not copies: core.ProductSurface switches on these same values to
	// attribute a creation to a surface (w5/m97), so a second set of literals
	// here could drift from it silently.
	surfaceREST     = core.TransportREST
	surfaceGraphQL  = core.TransportGraphQL
	surfaceMCP      = core.TransportMCP
	surfaceAuth     = core.TransportAuth
	surfaceInternal = core.TransportInternal
)

// routeUnmatched is the single series every unrouted request (404s, scanners)
// collapses into, so probing cannot inflate cardinality one path at a time.
const routeUnmatched = "unmatched"

// methodOther bounds the method axis: net/http accepts any RFC-token method, so
// an unregistered one folds here instead of minting a series.
const methodOther = "other"

// GraphQL outcome classes. GraphQL answers 200 with an `errors` array, so the
// HTTP status says nothing about whether the operation worked. The vocabulary is
// the sentinel classes core.WriteErr maps to statuses (extensions.code itself is
// open-ended — every new *_LIMIT code would be a new label value), plus "ok",
// "rejected" for a coded error carrying no sentinel, "canceled" for a resolver
// whose caller went away before the answer (core.CallerCanceled, which bex-api
// does not log, w37/055), and "internal" for an unclassified resolver failure.
const (
	gqlOutcomeOK          = "ok"
	gqlOutcomeInvalid     = "invalid"
	gqlOutcomeDenied      = "denied"
	gqlOutcomeNotFound    = "not_found"
	gqlOutcomeConflict    = "conflict"
	gqlOutcomePayment     = "payment_required"
	gqlOutcomeUnavailable = "unavailable"
	gqlOutcomeRejected    = "rejected"
	gqlOutcomeCanceled    = "canceled"
	gqlOutcomeInternal    = "internal"
)

// GraphQL operation dimensions: the label for a document whose top-level field
// isn't in the schema's operation table, and the three operation types.
const (
	gqlOperationOther   = "other"
	gqlTypeQuery        = "query"
	gqlTypeMutation     = "mutation"
	gqlTypeSubscription = "subscription"
)

// MCP tool outcomes: a denial (workspace/scope/authz) is separated from a fault
// because they page different people.
const (
	mcpOutcomeOK     = "ok"
	mcpOutcomeError  = "error"
	mcpOutcomeDenied = "denied"
)

// registeredMethods is the closed method axis (every method bex-api registers a
// route for).
var registeredMethods = map[string]struct{}{
	http.MethodGet: {}, http.MethodHead: {}, http.MethodPost: {}, http.MethodPut: {},
	http.MethodPatch: {}, http.MethodDelete: {}, http.MethodOptions: {},
}

// NewOriginMetrics registers the families on reg. One instance is shared by the
// public :8090 listener, the internal :8091 listener, and the GraphQL/MCP
// observation points, so all of bex-api's request telemetry lands on the one
// registry /metrics serves.
func NewOriginMetrics(reg prometheus.Registerer) *OriginMetrics {
	m := &OriginMetrics{
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "api", Name: "http_request_duration_seconds",
			Help:    "bex-api origin request duration by surface, registered route pattern, method, and status. Streaming responses are excluded (counted in bex_api_http_requests_total).",
			Buckets: core.RequestDurationBuckets,
		}, []string{"surface", "route", "method", "status"}),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "http_requests_total",
			Help: "bex-api origin requests completed by surface, registered route pattern, method, and status (includes streaming responses).",
		}, []string{"surface", "route", "method", "status"}),
		inFlight: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "api", Name: "http_in_flight_requests",
			Help: "bex-api requests currently being served, by surface.",
		}, []string{"surface"}),
		graphql: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "api", Name: "graphql_operation_duration_seconds",
			Help:    "GraphQL document handling duration by schema operation, operation type, and outcome class. Each member of a batched request is observed on its own, under its own operation.",
			Buckets: core.RequestDurationBuckets,
		}, []string{"operation", "type", "outcome"}),
		mcpTools: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "bex", Subsystem: "api", Name: "mcp_tool_duration_seconds",
			Help:    "MCP tool call duration by registered tool name and outcome (ok/error/denied).",
			Buckets: core.RequestDurationBuckets,
		}, []string{"tool", "outcome"}),
		// Stored CLI telemetry events only (w5/m92) — rejections stay on
		// http_requests_total's status axis instead. Every label is a closed
		// set that clitelemetry.MetricLabels clamps the body into (ADR113 D8):
		// nothing a client sends becomes a series. The command, the version and
		// every identity live in Postgres behind the retention window.
		telemetry: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "cli_telemetry_events_total",
			Help: "Stored CLI telemetry events by completion kind, output format, and client (bex or render-cli). Each label is clamped to a closed set.",
		}, []string{"completion_kind", "output_format", "client"}),
		// CLI requests (ADR113 D6): a REST request whose User-Agent is the
		// CLI's, by client — bex when the launcher's release header is present,
		// render-cli without it. The telemetry deliveries are left out, so
		// stored events per CLI request reads as coverage: a drop toward zero
		// while CLI requests continue is a broken collector, not a quiet week.
		// No command, path, version or identity is a label.
		cliRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "cli_requests_total",
			Help: "bex-api REST requests sent by the CLI (User-Agent render-cli/...), excluding telemetry deliveries, by client: bex (X-Bex-CLI-Version present) or render-cli.",
		}, []string{"client"}),
		// An API key sent as the bearer and not accepted (docs/ADR012-auth.md
		// §8e, w7/m426). reason is the closed set in auth_apikey.go; neither the
		// key nor its client id is ever a label, so guessing at keys cannot mint
		// series. The backing series of ApiKeyBearerFailuresSustained.
		keyFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "apikey_bearer_failures_total",
			Help: "API keys sent as Authorization: Bearer and not accepted, by reason (malformed/refused/cached/inactive/limited).",
		}, []string{"reason"}),
		// A POST other than initialize with no Mcp-Session-Id, in a protocol
		// that has sessions, answered 404 "Invalid session ID" as Render's
		// server answers it (w37/m990). endpoint is the mount,
		// method and client the closed classes below, so no User-Agent,
		// tool, workspace or subject is ever a label.
		mcpSessionless: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "mcp_sessionless_requests_total",
			Help: "Streamable-HTTP MCP POSTs other than initialize that carried no Mcp-Session-Id (protocols before 2026-07-28) and answered 404 Invalid session ID, by endpoint, JSON-RPC method class and User-Agent class.",
		}, []string{"endpoint", "method", "client"}),
	}
	reg.MustRegister(m.duration, m.requests, m.inFlight, m.graphql, m.mcpTools, m.telemetry, m.cliRequests, m.keyFailures, m.mcpSessionless)
	m.auth = newAuthMetrics(reg)
	panics.Register(reg)
	// Every series of the two CLI counters exists from the start, at 0
	// (ADR113 D8): a series that first appears at 1 is invisible to increase()
	// and rate(), and each replica starts empty after every rollout, which on
	// production lost the first stored events of every new pod (w3/m438). Both
	// label sets are closed, so this is all of them.
	for _, client := range clitelemetry.Clients {
		m.cliRequests.WithLabelValues(client)
		for _, kind := range clitelemetry.CompletionKinds {
			for _, format := range clitelemetry.OutputFormats {
				m.telemetry.WithLabelValues(kind, format, client)
			}
		}
	}
	// The sessionless count is read as increase() over days in which every
	// rollout restarts both replicas, and a series that first appears at 1
	// loses that request: every series starts at 0 too.
	for _, endpoint := range mcpEndpointPaths {
		for _, method := range mcpMethodClasses {
			for _, client := range mcpClientClasses {
				m.mcpSessionless.WithLabelValues(endpoint, method, client.class)
			}
			m.mcpSessionless.WithLabelValues(endpoint, method, mcpClientNone)
			m.mcpSessionless.WithLabelValues(endpoint, method, mcpClientOther)
		}
	}
	return m
}

// observeAPIKeyFailure counts one API key refused as a bearer. Nil-safe: with
// metrics off the gate counts nothing.
func (m *OriginMetrics) observeAPIKeyFailure(reason string) {
	if m == nil {
		return
	}
	m.keyFailures.WithLabelValues(reason).Inc()
}

// ObserveTelemetry counts one stored CLI telemetry event (w5/m92), with labels
// clitelemetry.MetricLabels has already clamped. Nil-safe like observeMCPTool:
// the ingest service calls it only after a successful insert, and a nil
// receiver (metrics off) is a silent no-op.
func (m *OriginMetrics) ObserveTelemetry(completionKind, outputFormat, client string) {
	if m == nil {
		return
	}
	m.telemetry.WithLabelValues(completionKind, outputFormat, client).Inc()
}

// Middleware meters the public listener, deriving the surface from the request
// path. It is the OUTERMOST wrapper on that listener so a request shed by the
// auth gate, a rate limiter, or the body cap is still counted — those rejections
// are exactly what an origin error-ratio panel must show.
//
// The public listener is where the CLI telemetry ingest route is mounted, so
// the route's answers that its alerts and backoff panel read (202 stored, 429
// rate limited, 500 and 503 failed) are created here at 0, for the same reason
// as the CLI counters in NewOriginMetrics: a replica's first 503 must count.
func (m *OriginMetrics) Middleware(next http.Handler) http.Handler {
	if m != nil {
		for _, status := range []int{http.StatusAccepted, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
			m.requests.WithLabelValues(surfaceREST, clitelemetry.IngestRoute, http.MethodPost, strconv.Itoa(status))
		}
	}
	return m.middleware(publicSurface, next)
}

// InternalMiddleware meters the cluster-internal control-plane listener (:8091).
// Its whole mux is one surface: nothing there is a product API, and the
// projection/mint/ops-role verbs must never be averaged into the public SLIs.
func (m *OriginMetrics) InternalMiddleware(next http.Handler) http.Handler {
	return m.middleware(func(*http.Request) string { return surfaceInternal }, next)
}

func (m *OriginMetrics) middleware(surfaceOf func(*http.Request) string, next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		surface := surfaceOf(r)
		cliClient := cliRequestClient(surface, r)
		// The recorder travels in the CONTEXT, not on the request struct: the
		// auth gate and several handlers clone the request (r.WithContext /
		// r.Clone), so an inner mux sets r.Pattern on a copy this middleware
		// never sees. A pointer in the context survives every clone, and
		// recordRoutePattern writes the pattern of each mux the request
		// descends through — innermost last, which is the most specific.
		route := &routeRecorder{}
		r = r.WithContext(withRouteRecorder(r.Context(), route))
		sw := &statusWriter{ResponseWriter: w}
		m.inFlight.WithLabelValues(surface).Inc()
		start := time.Now()
		// Deferred, so a request whose handler panics is settled too: net/http
		// recovers a panic only after every frame here has unwound (w36/016).
		defer func() {
			elapsed := time.Since(start)
			panicked := recover()
			m.inFlight.WithLabelValues(surface).Dec()
			if panicked == http.ErrAbortHandler {
				panic(panicked) // a handler cutting its connection on purpose, not a fault
			}
			// Nothing recorded means no inner mux was descended: fall back to this
			// middleware's OWN request pattern (the listener's top-level mux mutates
			// the very request we hold) for routes mounted there directly, e.g.
			// GET /readyz.
			pattern := cmp.Or(route.pattern, r.Pattern, routeUnmatched)
			code := sw.statusCode()
			if panicked != nil {
				code = http.StatusInternalServerError
				panics.Record(surface, pattern, panicked)
			}
			status := strconv.Itoa(code)
			method := requestMethod(r.Method)
			m.requests.WithLabelValues(surface, pattern, method, status).Inc()
			if cliClient != "" {
				m.cliRequests.WithLabelValues(cliClient).Inc()
			}
			if !sw.streamed {
				m.duration.WithLabelValues(surface, pattern, method, status).Observe(elapsed.Seconds())
			}
			if panicked != nil {
				answerPanic(sw)
			}
		}()
		next.ServeHTTP(sw, r)
	})
}

// answerPanic ends a request whose handler panicked: with the JSON 500 of any
// unclassified failure when nothing has been written yet, and otherwise by
// cutting the connection, so a client never takes a partial body for a whole
// one. The panic itself is never in the answer.
func answerPanic(sw *statusWriter) {
	if sw.code != 0 || sw.hijacked {
		panic(http.ErrAbortHandler)
	}
	// These describe the answer the handler did not give.
	for _, name := range []string{"Content-Length", "Content-Encoding", "Content-Disposition", "Etag", "Last-Modified"} {
		sw.Header().Del(name)
	}
	sw.Header().Set("Cache-Control", "no-store")
	core.WriteErrStatus(sw, http.StatusInternalServerError, "internal error")
}

// observeGraphQL records one document's handling: a whole single-operation
// request, or one member of a batch. A nil receiver (metrics not wired —
// tests, stdio mode) is a no-op.
func (m *OriginMetrics) observeGraphQL(operation, opType, outcome string, d time.Duration) {
	if m == nil {
		return
	}
	m.graphql.WithLabelValues(operation, opType, outcome).Observe(d.Seconds())
}

func (m *OriginMetrics) observeMCPTool(tool, outcome string, d time.Duration) {
	if m == nil {
		return
	}
	m.mcpTools.WithLabelValues(tool, outcome).Observe(d.Seconds())
}

// observeSessionlessMCP counts one sessionless POST of a JSON-RPC method to
// endpoint, sent by userAgent and refused for want of a session.
func (m *OriginMetrics) observeSessionlessMCP(endpoint, method, userAgent string) {
	if m == nil {
		return
	}
	m.mcpSessionless.WithLabelValues(endpoint, mcpMethodClass(method), mcpClientClass(userAgent)).Inc()
}

// mcpMethodClasses bound the sessionless counter's method axis: the two
// methods a sessionless caller sends most, every notification, and the rest.
var mcpMethodClasses = []string{"tools/call", "tools/list", "notifications", "other"}

func mcpMethodClass(method string) string {
	switch {
	case method == "tools/call", method == "tools/list":
		return method
	case strings.HasPrefix(method, "notifications/"):
		return "notifications"
	}
	return "other"
}

// mcpClientClasses bound the sessionless counter's client axis: the first
// whose marker the lowercased User-Agent contains names it, so a client that
// names itself beside its runtime ("claude-code/2 (node)") is counted as the
// client. bex-qa-mcp is scripts/qa-mcp.py.
var mcpClientClasses = []struct{ class, marker string }{
	{"bex-qa-mcp", "bex-qa-mcp"},
	{"claude-code", "claude-code"},
	{"claude-code", "claude-cli"},
	{"cursor", "cursor"},
	{"codex", "codex"},
	{"openai", "openai"},
	{"curl", "curl/"},
	{"python", "python"},
	{"go", "go-http-client"},
	{"node", "node"},
	{"node", "undici"},
	{"node", "axios"},
	{"browser", "mozilla/"},
}

const (
	mcpClientNone  = "none"
	mcpClientOther = "other"
)

func mcpClientClass(userAgent string) string {
	ua := strings.ToLower(strings.TrimSpace(userAgent))
	if ua == "" {
		return mcpClientNone
	}
	for _, c := range mcpClientClasses {
		if strings.Contains(ua, c.marker) {
			return c.class
		}
	}
	return mcpClientOther
}

// publicSurface classifies a request on the public listener. Path-based rather
// than pattern-based so a 404 still lands on the surface it was aimed at.
func publicSurface(r *http.Request) string {
	path := r.URL.Path
	switch {
	// OAuth 2.1 discovery + the Render CLI's credential-less device-flow
	// protocol routes: token plumbing, not product traffic, so an auth-server
	// outage doesn't read as a REST regression.
	case strings.HasPrefix(path, "/.well-known/"),
		path == "/v1/device-grant", path == "/v1/device-token",
		strings.HasPrefix(path, "/v1/token/"):
		return surfaceAuth
	case path == "/graphql":
		return surfaceGraphQL
	case path == "/mcp" || strings.HasPrefix(path, "/mcp/"):
		return surfaceMCP
	case strings.HasPrefix(path, restMountPattern):
		return surfaceREST
	default:
		// /healthz, /readyz — lifecycle endpoints, not the product surface.
		return surfaceInternal
	}
}

// cliRequestClient names the CLI client behind a request for the CLI request
// counter, or returns "" when the request is not counted: anything but REST
// (the CLI's device-flow routes are the auth surface), a User-Agent other than
// the CLI's, and the telemetry deliveries themselves, which are what this
// count is compared against. The ingest route is matched on the request, not
// on the pattern it resolved to, so a delivery is left out even when the route
// is missing and it falls into "unmatched".
func cliRequestClient(surface string, r *http.Request) string {
	if surface != surfaceREST || !core.IsCLIUserAgent(r.Header.Get("User-Agent")) {
		return ""
	}
	if r.Method+" "+r.URL.Path == clitelemetry.IngestRoute {
		return ""
	}
	return clitelemetry.Client(r.Header.Get(clitelemetry.BexVersionHeader))
}

func requestMethod(method string) string {
	if _, ok := registeredMethods[method]; ok {
		return method
	}
	return methodOther
}

// routeRecorder carries the matched pattern from whichever mux matched it out to
// the metrics middleware. Written once per mux the request descends through
// (last write wins — the innermost mux is the most specific), read after the
// handler returns; single-goroutine per request.
type routeRecorder struct{ pattern string }

type routeRecorderKey struct{}

func withRouteRecorder(ctx context.Context, rec *routeRecorder) context.Context {
	return context.WithValue(ctx, routeRecorderKey{}, rec)
}

func routeRecorderFrom(ctx context.Context) *routeRecorder {
	rec, _ := ctx.Value(routeRecorderKey{}).(*routeRecorder)
	return rec
}

func (r *routeRecorder) record(pattern string) {
	if r != nil && pattern != "" {
		r.pattern = pattern
	}
}

// recordRoutePattern notes which of mux's registered patterns a request matches
// before handing it on, so the metrics middleware labels the request with the
// pattern rather than its raw path. mux.Handler is used instead of reading
// r.Pattern afterwards because the wrappers in between clone the request.
// Costs one extra match, and only while a request is actually being metered.
func recordRoutePattern(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rec := routeRecorderFrom(r.Context()); rec != nil {
			_, pattern := mux.Handler(r)
			rec.record(cmp.Or(pattern, routeUnmatched))
		}
		next.ServeHTTP(w, r)
	})
}

type routesKey struct{}

// withRoutes lets loggedRoute name the route mux gives a request, in front of
// mux too, where the request carries only the pattern of the mount.
func withRoutes(mux *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), routesKey{}, mux)))
	})
}

// loggedRoute is how a log line names a request: its method and the pattern it
// matched, both from closed lists. Never its path, which is the caller's text.
func loggedRoute(r *http.Request) string {
	pattern := r.Pattern
	if mux, ok := r.Context().Value(routesKey{}).(*http.ServeMux); ok {
		_, pattern = mux.Handler(r)
	}
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	return requestMethod(r.Method) + " " + cmp.Or(pattern, "<unmatched>")
}

// statusWriter captures the status code and whether the response streamed, and
// forwards every optional ResponseWriter capability the handlers below it rely
// on — Flusher (SSE per-event flush), Hijacker (WebSocket upgrade), ReaderFrom
// (sendfile), and Unwrap (http.ResponseController). Same contract as the gzip
// wrapper in gzip.go; losing any of them would silently buffer a live log tail.
type statusWriter struct {
	http.ResponseWriter
	code     int
	streamed bool
	hijacked bool
}

func (s *statusWriter) WriteHeader(code int) {
	// An informational status (100 Continue, 103 Early Hints) is not the answer.
	if s.code == 0 && (code >= http.StatusOK || code == http.StatusSwitchingProtocols) {
		s.code = code
		// An event stream is a long-lived response whose duration measures the
		// client's attention span, not the server's work.
		s.streamed = strings.HasPrefix(s.Header().Get("Content-Type"), "text/event-stream")
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		if s.code == 0 {
			s.WriteHeader(http.StatusOK) // a flush sends the implicit 200
		}
		f.Flush()
	}
}

func (s *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	conn, buf, err := h.Hijack()
	if err == nil {
		s.hijacked = true
		s.streamed = true
	}
	return conn, buf, err
}

func (s *statusWriter) ReadFrom(src io.Reader) (int64, error) {
	if s.code == 0 {
		s.WriteHeader(http.StatusOK)
	}
	if rf, ok := s.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(s.ResponseWriter, src)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// statusCode reports what the client saw: the explicit code, 101 for a hijacked
// upgrade (the handler owns the wire, no code passed through here), or the 200
// net/http writes for a handler that returned without touching the response.
func (s *statusWriter) statusCode() int {
	switch {
	case s.code != 0:
		return s.code
	case s.hijacked:
		return http.StatusSwitchingProtocols
	default:
		return http.StatusOK
	}
}

// graphqlOutcome folds a GraphQL response's first error into the closed outcome
// vocabulary, using the same sentinel classification core.WriteErr applies on
// REST so the two surfaces agree about what "denied" or "not found" means.
func graphqlOutcome(err error) string {
	switch {
	case err == nil:
		return gqlOutcomeOK
	case errors.Is(err, core.ErrForbidden):
		return gqlOutcomeDenied
	case errors.Is(err, core.ErrNotFound):
		return gqlOutcomeNotFound
	case errors.Is(err, core.ErrBadRequest):
		return gqlOutcomeInvalid
	case errors.Is(err, core.ErrConflict), errors.Is(err, core.ErrBillingEnforced):
		return gqlOutcomeConflict
	case errors.Is(err, core.ErrPaymentRequired):
		return gqlOutcomePayment
	case errors.Is(err, core.ErrUnavailable):
		return gqlOutcomeUnavailable
	case core.IsPublicError(err):
		// A coded rejection (a quota/limit code) carrying no sentinel class.
		return gqlOutcomeRejected
	default:
		return gqlOutcomeInternal
	}
}

// mcpMetricsMiddleware times tool calls. It is added LAST in buildMCPServer, which
// makes it the outermost receiving middleware, so a call the workspace/scope
// gate refuses is observed as denied rather than vanishing.
//
// An unregistered tool name is passed through unobserved: the workspace gate
// answers it Render's "tool '<name>' not found" JSON-RPC error
// (mcpToolNotFound), and minting a series per made-up name would hand any
// caller an unbounded label.
func mcpMetricsMiddleware(m *OriginMetrics) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			tool := calledMCPTool(req)
			if method != mcpCallToolMethod || tool == "" {
				return next(ctx, method, req)
			}
			outcome := &toolOutcomeRecorder{}
			ctx = withToolOutcomeRecorder(ctx, outcome)
			start := time.Now()
			var result mcp.Result
			err := errMCPPanicked // until next returns
			// Deferred, so a call that panics past its tool's own recovery is an
			// error here too, as one whose tool panicked is.
			defer func() {
				m.observeMCPTool(tool, outcome.classify(result, err), time.Since(start))
			}()
			result, err = next(ctx, method, req)
			return result, err
		}
	}
}

// errMCPPanicked is what an MCP request that panicked answers, in the words
// mcputil.AddTool answers a tool's panic with. The panic is never in it.
var errMCPPanicked = errors.New("internal error")

// mcpRecoverPanics answers an MCP request that panics outside its tool's
// handler, which mcputil.AddTool recovers: in a middleware of
// buildMCPServerFor's, or in the SDK, which checks the arguments and encodes
// the output around the handler (w36/029). The SDK handles each request on a
// goroutine of its own, where a panic nothing recovers ends the process and
// every request it is serving. A tool call answers the error result its tool's
// panic would, any other request a JSON-RPC internal error.
//
// No middleware covers what the SDK does on that goroutine before and after
// them: decode the message, encode the answer and write it. Only the write
// runs bex's code, and mcpAnswerWriter covers it; FuzzMCPMessage watches the
// rest.
func mcpRecoverPanics(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (result mcp.Result, err error) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			panics.Record(surfaceMCP, cmp.Or(calledMCPTool(req), method), p)
			if _, isCall := req.(*mcp.CallToolRequest); isCall {
				result, err = mcpCallError(ctx, errMCPPanicked), nil
			} else {
				result, err = nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: errMCPPanicked.Error()}
			}
		}()
		return next(ctx, method, req)
	}
}

const mcpCallToolMethod = "tools/call"

// calledMCPTool is the registered tool req calls, or "": for another method,
// and for a name the caller made up, which no metric or log line repeats.
func calledMCPTool(req mcp.Request) string {
	call, ok := req.(*mcp.CallToolRequest)
	if !ok || call.Params == nil || !registeredMCPTool(call.Params.Name) {
		return ""
	}
	return call.Params.Name
}

// registeredMCPTool reports whether name is a tool bex-api actually registers.
// apiActions, which TestEveryOperationHasAnAction holds to the live registry, is
// the one closed list of tool names that cannot drift from what is mounted.
func registeredMCPTool(name string) bool {
	_, listed := actionOf("MCP " + name)
	return listed
}

// toolOutcomeRecorder lets the gates INSIDE the tool-call chain hand their
// classification out to the metrics middleware. mcp.CallToolResult.SetError
// keeps only the message, so a workspace/scope refusal is indistinguishable
// from a fault by the time the middleware sees the result — the gate marks it
// instead of the middleware guessing from text.
type toolOutcomeRecorder struct{ outcome string }

type toolOutcomeRecorderKey struct{}

func withToolOutcomeRecorder(ctx context.Context, rec *toolOutcomeRecorder) context.Context {
	return context.WithValue(ctx, toolOutcomeRecorderKey{}, rec)
}

// markToolOutcome records the class of an error a tool-call gate is about to
// render as an error result. No-op when nothing is metering the call.
func markToolOutcome(ctx context.Context, err error) {
	rec, _ := ctx.Value(toolOutcomeRecorderKey{}).(*toolOutcomeRecorder)
	if rec == nil {
		return
	}
	rec.outcome = mcpErrorOutcome(err)
}

// classify prefers a gate's own marking; otherwise it reads the tool's answer —
// a returned error (the shared mcputil.AddTool seam preserves core sentinels
// through it) or an isError result.
func (t *toolOutcomeRecorder) classify(result mcp.Result, err error) string {
	if t.outcome != "" {
		return t.outcome
	}
	if err != nil {
		return mcpErrorOutcome(err)
	}
	if call, ok := result.(*mcp.CallToolResult); ok && call.IsError {
		return mcpOutcomeError
	}
	return mcpOutcomeOK
}

func mcpErrorOutcome(err error) string {
	if errors.Is(err, core.ErrForbidden) {
		return mcpOutcomeDenied
	}
	return mcpOutcomeError
}

// RequestOriginMiddleware records how each request arrived so a successful
// resource effect can later be attributed to the surface that caused it
// (w5/m97).
//
// Deliberately separate from the metrics middleware above, and unconditional.
// That one returns the handler untouched when metrics are disabled, which is
// correct for telemetry and would be quietly wrong here: analytics attribution
// must not depend on whether a Prometheus registry happens to be wired. It
// reuses the same publicSurface classification so the two axes cannot drift.
//
// It also records where the request came from, which every audit row the
// caller's own request causes carries (w9/m450): the client address through
// proxies (BEX_TRUSTED_PROXY_CIDRS, the same trust list the rate limiters use)
// and the User-Agent.
func RequestOriginMiddleware(proxies core.TrustedProxies, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(core.WithRequestOrigin(r.Context(), core.RequestOrigin{
			Transport: publicSurface(r),
			UserAgent: r.Header.Get("User-Agent"),
			SourceIP:  proxies.ClientIP(r),
		})))
	})
}
