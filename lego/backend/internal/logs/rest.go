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
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// wsUpgrader upgrades the subscribe connection to WebSocket when the Render
// CLI (v2+) requests it. Leaving CheckOrigin nil uses Gorilla's safe default:
// requests without an Origin (the official CLI) are accepted, while browser
// handshakes must have an Origin whose host matches the API host. The HTTP auth
// gate remains the authorization boundary; Origin is an independent browser
// request-integrity check.
var wsUpgrader = websocket.Upgrader{}

// rest.go is the REST logs adapter — Render logs-API compatible. It maps the
// query string (resource/type/text/startTime/endTime/limit) and the {hasMore,
// next*Time, logs} envelope onto QueryLogs, and serves a live tail over SSE.

// RegisterREST mounts the logs query, label-value discovery, and live-tail routes.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/logs", core.HandleJSON(http.StatusOK, s.logsQuery))
	mux.HandleFunc("GET /v1/logs/values", core.HandleJSON(http.StatusOK, s.logsValues))
	mux.HandleFunc("GET /v1/logs/subscribe", s.logsSubscribe)
}

// renderLookback is how far back before now a read on Render's logs surfaces
// starts when it names no startTime, whatever its endTime. Render's live
// /v1/logs and /v1/logs/values answer a read with no startTime with a
// nextStartTime seven days before the request, with an endTime a day or six
// days back too, on a workspace that keeps 7 days of logs and one that keeps
// 14, and refuse an endTime alone seven days or more back (read live
// 2026-12-23, w6/339, w6/350). Its contract still documents "Defaults to
// `now() - 1 hour`" and its MCP server's list_logs and list_log_label_values
// "Defaults to 1 hour ago", but that server sends no startTime of its own
// (render-mcp-server pkg/logs/tools.go at the pinned commit), so its reads
// take the API's week too. bex read the documented hour from w5/197 until
// w6/350.
const renderLookback = 7 * 24 * time.Hour

// renderWindow resolves a read's window on Render's logs surfaces and bounds
// it by BEX_MAX_QUERY_HOURS. Every REST log read goes through it — the
// historical query AND label discovery — and so do MCP's
// `list_logs`/`list_log_label_values` (mcp.go, w9/004). It refuses the
// windows Render refuses, in Render's sentences (checkRenderWindow), before
// the omitted start is filled in.
func (s *Service) renderWindow(q *LogQuery) error {
	return s.resolveWindow(q, checkRenderWindow)
}

// graphQLWindow is renderWindow for GraphQL's `logs`/`logLabelValues`
// (graphql.go, w9/m1/t002), the reads the dashboard makes. Render has no
// GraphQL API. These reads refuse the window's shape in Render's sentences
// (checkWindowShape), but a start before Render's 30-day floor is clamped
// like any start past the cap, never refused (w6/339): an old deploy's log
// panel, an older page of a 30-day view opened more than an hour ago, and a
// link to a range that ended before the floor read what is kept, or an empty
// page, as they did before REST refused them.
func (s *Service) graphQLWindow(q *LogQuery) error {
	return s.resolveWindow(q, checkWindowShape)
}

// resolveWindow judges the caller's window with check, then fills in an
// omitted startTime and clamps the start to BEX_MAX_QUERY_HOURS.
//
// An omitted startTime reads from renderLookback before now, whatever the
// endTime, as Render's live API does; check has refused an endTime alone at
// or before that start (checkWindowShape), so the window is never inverted.
// Setting it here, before the read, is what makes the store, the pod-log
// fallback and the page cursors all name that one window.
//
// A start more than the cap before the part of the window that can hold
// lines, which ends at now (w8/123), is clamped to the cap, never refused
// (w8/374). The default cap, 720 hours, is the longest plan window and the
// store's retention, so the clamp hides no kept line; the plan's own floor
// narrows the read further (floorAt).
func (s *Service) resolveWindow(q *LogQuery, check func(start, end, now time.Time) error) error {
	now := time.Now()
	if err := check(q.Since, q.End, now); err != nil {
		return err
	}
	if q.Since.IsZero() {
		q.Since = defaultWindowStart(now)
	}
	q.Since = core.CapQueryStart(s.MaxQueryHours, now, q.Since, q.End)
	// Where the cap would clamp the oldest start: a discovery that reads the
	// whole first day of its window (wholeDays) still stops there.
	q.capFloor = core.CapQueryStart(s.MaxQueryHours, now, time.Unix(0, 0), q.End)
	return nil
}

// defaultWindowStart is the start of a window that names none: renderLookback
// before now, whatever its end. checkWindowShape refuses an endTime alone at
// or before it.
func defaultWindowStart(now time.Time) time.Time {
	return now.Add(-renderLookback)
}

// Render's /v1/logs and /v1/logs/values answer a window they will not read
// with these sentences alone, and /v1/logs/subscribe before it upgrades (read
// live 2026-12-22 and 2026-12-23, w6/328, w6/338 and w6/339).
var (
	errLogWindowOrder   = core.BadRequestSentence("start time must be before end time")
	errLogStartInFuture = core.BadRequestSentence("start time must not be in the future")
	errLogStartTooOld   = core.BadRequestSentence("start time must not be before 30 days ago")
)

// renderOldestStart is how far back Render's logs reads and tail take a
// startTime. Render refuses an older one with "start time must not be before
// 30 days ago" on every plan, a workspace that keeps 7 days of logs and one
// that keeps 14 at the same age, yet reads a start up to an hour past the 30
// days (read live 2026-12-23: 30 days, 59 minutes and 50 seconds back is
// read, 30 days, an hour and 2 seconds back refused; w6/339). The hour keeps
// `render logs --start 30d`, which the CLI counts back on its own clock,
// inside the floor when the request arrives, and the dashboard's 30-day reads
// with it.
const renderOldestStart = 30*24*time.Hour + time.Hour

// renderStartFloor is the oldest startTime Render's logs reads and tail take
// at now; the zero time takes any. A variable so this package's tests, whose
// fixtures are dated in the past, read them (TestMain);
// TestRenderLogReadsRefuseAStartBeforeTheirFloor pins the production rule.
var renderStartFloor = func(now time.Time) time.Time { return now.Add(-renderOldestStart) }

// checkRenderWindow refuses the windows Render's logs reads and tail refuse:
// the window's shape (checkWindowShape), then a startTime more than
// renderOldestStart back. Render judges the order first, so a start years
// back with an earlier end reads the order sentence. The service's own reads
// keep the inclusive [t, t] window (core.ValidateInclusiveQueryRange,
// w8/043): page cursors and the line-beyond probe can name one.
func checkRenderWindow(start, end, now time.Time) error {
	if err := checkWindowShape(start, end, now); err != nil {
		return err
	}
	if floor := renderStartFloor(now); !floor.IsZero() && !start.IsZero() && start.Before(floor) {
		return errLogStartTooOld
	}
	return nil
}

// checkWindowShape refuses a startTime equal to or after endTime, a startTime
// after now when endTime is omitted, and an endTime alone at or before the
// start an omitted one takes, renderLookback before now, in Render's
// sentences (w6/328, w6/350). A future startTime with a later endTime is a
// window that has not begun, which Render reads as an empty page, and an
// endTime alone may lie anywhere after that start, the future included
// (w6/316).
func checkWindowShape(start, end, now time.Time) error {
	switch {
	case start.IsZero():
		if !end.IsZero() && !end.After(defaultWindowStart(now)) {
			return errLogWindowOrder
		}
	case end.IsZero():
		if start.After(now) {
			return errLogStartInFuture
		}
	case !start.Before(end):
		return errLogWindowOrder
	}
	return nil
}

// restLabel is the label a REST `/logs/values` read names: the last of
// several, as Render's live read takes it (`label=bogus&label=level` reads
// level, read 2026-12-23, w6/348).
func restLabel(v url.Values) string {
	return lastValue(v["label"])
}

// lastValue is the last of a REST log read's values for a parameter that
// takes one, as Render reads `label` (w6/348), `direction`
// (`direction=backward&direction=forward` reads forward, read 2026-12-24,
// w6/364) and `region` (w6/384).
func lastValue(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[len(values)-1]
}

// CheckRESTLabel refuses what Render's live `/logs/values` refuses of its
// label, before ownerId, the filters and the scope (read 2026-12-23,
// w6/348), in Render's sentences (checkLabel).
func CheckRESTLabel(v url.Values) error {
	return checkLabel(restLabel(v))
}

// logsValues serves GET /v1/logs/values — Render's filter-value discovery: the
// values one label takes among the logs the same filter set selects. Render
// returns a bare JSON string array, and so does bex.
func (s *Service) logsValues(r *http.Request) (any, error) {
	v := restLogValues(r)
	ctx := core.WithRequestMemo(core.WithWorkspace(core.WithAuditVerb(r.Context(), AuditVerbLogLabelValues), v.Get("ownerId")))
	resolved, q, err := s.openLogRead(ctx, logRead{
		scope:   scopeRequestFromValues(v),
		filters: scopeQueryFromValues(v),
		arguments: func() (LogQuery, error) {
			q, err := s.restLogQuery(r)
			if err != nil {
				return q, err
			}
			// The REST gate has judged the label before every other
			// parameter, as Render does (api.judgeLogLabel); a caller the
			// gate does not front reads the same refusal once the scope is
			// authorized.
			return q, CheckRESTLabel(v)
		},
		byOwnWorkspace: true,
	})
	if err != nil {
		return nil, restScopeRefusal(err)
	}
	label := restLabel(v)
	all, err := s.queryLogLabelValues(inResourcesWorkspace(ctx, resolved), resolved, label, q)
	if err != nil {
		return nil, err
	}
	// Every value, whatever `limit` says: the gate still refuses a limit
	// outside 1 to 100, but Render's answer is not a page. Its cron job
	// answered 10,051 instances under `limit=1`, and a web service 15 status
	// codes under `limit=1` (read live 2026-12-23, w6/352).
	return all, nil
}

// restLogQuery is the query a REST read takes, judged: its parameters, then
// its window (renderWindow).
func (s *Service) restLogQuery(r *http.Request) (LogQuery, error) {
	_, q, err := parseLogParams(r)
	if err != nil {
		return q, err
	}
	return q, s.renderWindow(&q)
}

// restScopeRefusal is Render's REST answer on its three log reads to a
// region outside Render's (savedsearch.RESTUnknownRegion, w6/370) and to a
// scope they cannot find (read live 2026-12-24, w6/369): a resource beside a
// project or environment that does not hold it is 404 `not found: <id>`,
// whether it is of another project, of none or of nothing; a project that
// exists nowhere `not found: project <id> not found`; and an environment of
// another project or of none `not found: environment: <id>`. Every such
// refusal reads alike, so the sentence tells a caller nothing the status did
// not, and a scope the caller may not view still answers 403. A resource
// named with no project that they cannot find answers restNamedRefusal. Each
// repeats the id only when it is made of an id's characters
// (core.IDCharacters, ADR006), where Render repeats any value. MCP relays
// the same sentences (relayedRefusal); GraphQL answers savedsearch's refusal
// as it is.
func restScopeRefusal(err error) error {
	if refusal := restScopeNotFound(err); refusal != nil {
		return refusal
	}
	return savedsearch.RESTUnknownRegion(err)
}

// restScopeNotFound is restScopeRefusal's answer to a scope the read cannot
// find, and nil for any other refusal.
func restScopeNotFound(err error) error {
	var named *namedResourceNotFound
	if errors.As(err, &named) {
		return restNamedRefusal(named.resource)
	}
	var scope *savedsearch.ScopeNotFound
	if !errors.As(err, &scope) {
		return nil
	}
	switch scope.Kind {
	case "project":
		return core.NotFoundSentence("not found: project" + core.RepeatedID(" ", scope.ID) + " not found")
	case "environment":
		return core.NotFoundSentence("not found: environment" + core.RepeatedID(": ", scope.ID))
	default:
		return core.NotFoundSentence("not found" + core.RepeatedID(": ", scope.ID))
	}
}

// renderLogKindPrefixes are the prefixes Render's /logs reads look a named
// resource up by besides a service's: a Postgres, a Key Value, a one-off job,
// a sandbox group and a workflow.
var renderLogKindPrefixes = []string{"dpg", "red", "job", "sbg", "wfl"}

// restNamedRefusal is Render's REST answer on its three log reads to a
// resource named with no project that they cannot find (read live
// 2026-12-24, w6/382). Render reads the kind from the value's first letters,
// in the order the resources are named: one starting `srv` or `crn` is
// looked up as a service, 404 `not found: service: <value>`; one starting
// `dpg`, `red`, `job`, `sbg` or `wfl` is 404 `not found`; and any other, a
// name or an id of another kind, is 400 `unknown resource type for logs:
// <value>`. bex also reads a service by its name and a build source by its
// bds- id (ADR018 § Logs); one it cannot find answers what Render answers
// for its first letters. A resource of a workspace the caller may not read
// answers as one that exists nowhere.
func restNamedRefusal(resource string) error {
	hasPrefix := func(prefix string) bool { return strings.HasPrefix(resource, prefix) }
	switch {
	case hasPrefix("srv") || hasPrefix("crn"):
		return core.NotFoundSentence("not found: service" + core.RepeatedID(": ", resource))
	case slices.ContainsFunc(renderLogKindPrefixes, hasPrefix):
		return core.NotFoundSentence("not found")
	}
	return core.BadRequestSentence("unknown resource type for logs" + core.RepeatedID(": ", resource))
}

// inResourcesWorkspace is ctx naming the workspace the resources a read
// names with no project are in (logRead.byOwnWorkspace), so the read runs
// there as if ownerId had named it; a project's or environment's read, and
// one whose resources are in no workspace, keep ctx.
func inResourcesWorkspace(ctx context.Context, resolved savedsearch.ResolvedScope) context.Context {
	if resolved.Scoped {
		return ctx
	}
	return core.WithWorkspace(ctx, resolved.WorkspaceID)
}

// logsQuery serves GET /v1/logs — a historical query across App, managed
// Postgres, Key Value, or a whole project/environment, matching Render's
// resource/project/environment/region contract.
func (s *Service) logsQuery(r *http.Request) (any, error) {
	v := restLogValues(r)
	// Render's `resource` / `project` resolve to a bounded set of resource ids;
	// queryLogPage merges each resource's lines, then sorts and caps. QueryLogs
	// gets the query as parsed, and the verb judges and normalizes it.
	ctx := core.WithRequestMemo(core.WithWorkspace(core.WithAuditVerb(r.Context(), AuditVerbQueryLogs), v.Get("ownerId")))
	resolved, q, err := s.openLogRead(ctx, logRead{
		scope:   scopeRequestFromValues(v),
		filters: scopeQueryFromValues(v),
		arguments: func() (LogQuery, error) {
			q, err := s.restLogQuery(r)
			q.maxLimit = maxRESTLogLimit
			return q, err
		},
		byOwnWorkspace: true,
	})
	if err != nil {
		return nil, restScopeRefusal(err)
	}
	page, err := s.readLogPage(inResourcesWorkspace(ctx, resolved), resolved.IDs, q)
	if err != nil {
		return nil, err
	}
	return toRenderLogList(page), nil
}

// logsSubscribe serves GET /v1/logs/subscribe — a live tail of every
// requested resource (or a project/environment scope), merged onto one stream
// in arrival order (w8/024, w4/m596). Three wire formats are supported:
//
//   - WebSocket upgrade → WS text frames, one per log line; the Render CLI
//     v2+ sends Upgrade: websocket and expects this protocol.
//   - Accept: text/event-stream → SSE (`data: <JSON>\n\n` per line); for
//     browser EventSource and curl -N.
//   - Anything else → NDJSON (`<JSON>\n` per line).
func (s *Service) logsSubscribe(w http.ResponseWriter, r *http.Request) {
	// Mounted as a method value, this has no verb method beneath it: the tail's
	// authorizations name FollowLogs, as the other surfaces' tail does (w21/093).
	// Keep admission memoization local to the pre-stream checks below so the
	// long-lived stream and its revalidation ticks never inherit T=0 cached
	// workspace plans or sandbox listings (w36/008).
	// Refuse before authorization or store lookups when this process is already
	// at its global subscription ceiling (matching acquireSlot's local-cap-first
	// contract).
	if s.MaxSSEConns > 0 && s.sseConns.Load() >= s.MaxSSEConns {
		writeSubscriptionRefusal(w, errSubscriptionLimit)
		return
	}
	baseCtx := core.WithWorkspace(core.WithAuditVerb(r.Context(), AuditVerbFollowLogs), r.URL.Query().Get("ownerId"))
	r = r.WithContext(baseCtx)
	v := restLogValues(r)
	if v.Has("project") && v.Has("filterDocument") {
		s.projectSubscribe(w, r)
		return
	}
	// The scope resolves (and authorizes) before the filters or bounds are
	// judged, as in logsQuery and logsValues, so an unauthorized caller reads
	// the authz refusal instead of an argument's 400.
	scopeReq := scopeRequestFromValues(v)
	admissionCtx := core.WithRequestMemo(baseCtx)
	resolved, q, err := s.openLogRead(admissionCtx, logRead{
		scope:   scopeReq,
		filters: scopeQueryFromValues(v),
		arguments: func() (LogQuery, error) {
			_, q, err := parseLogParams(r)
			if err != nil {
				return q, err
			}
			// Resume where this client's previous connection stopped. A browser
			// EventSource reconnects on its own — invisibly to the page — and replays
			// the last `id:` we emitted as Last-Event-ID; honoring it is what keeps a
			// reconnect from re-reading the pod's whole log from offset 0 (w6/m93).
			//
			// An explicit startTime is the window's LOWER bound, not a competing cursor:
			// the browser now sends it on every connect (w6/m111), so it rides along on
			// the invisible reconnects too. Take the LATER of the two — the resume never
			// re-reads below the caller's window, and a window never re-reads what the
			// tail already delivered. With no startTime (a CLI/NDJSON client) the resume
			// is the only bound, and on the WebSocket transport with neither the tail
			// begins when it opens (followLogs, w8/288); with a startTime and no resume
			// (the first connect) the window is the bound.
			//
			// The caller's own window is judged first, as Render's subscribe judges
			// it before the upgrade (w6/338); a resume is a line's timestamp, never
			// the caller's, so it is not.
			if err := checkRenderWindow(q.Since, q.End, time.Now()); err != nil {
				return q, err
			}
			resumeTail(r, &q)
			return q, nil
		},
		byOwnWorkspace: true,
	})
	if err != nil {
		core.WriteErr(w, restScopeRefusal(err))
		return
	}
	// The tail, its admission included, reads the resources it names in
	// their own workspace.
	baseCtx, admissionCtx = inResourcesWorkspace(baseCtx, resolved), inResourcesWorkspace(admissionCtx, resolved)
	r = r.WithContext(baseCtx)
	// Refuse invalid bounds and filters before writing streaming headers or
	// upgrading to WebSocket; FollowLogs' validation would otherwise run
	// after HTTP 200/101. They answer after a region none of the scope's
	// resources are in, as Render's tail answers an instance (w6/369).
	if err := q.validate(); err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := s.checkSandboxShape(admissionCtx, resolved.IDs, q); err != nil {
		core.WriteErr(w, err)
		return
	}
	if !resolved.Scoped {
		resolved.IDs, q, err = s.resolveSandboxSelection(admissionCtx, resolved.IDs, q)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
	}

	queries := make([]LogQuery, 0, len(resolved.IDs))
	for _, resource := range resolved.IDs {
		if q.skipDatastoreForQuery(resource) {
			continue
		}
		queries = append(queries, q.forResource(resource))
	}

	if resolved.Scoped {
		if err := s.checkLiveSubscribable(queries, resolved.Scoped); err != nil {
			core.WriteErr(w, err)
			return
		}
		if err := s.checkRequestLogsPlan(admissionCtx, resolved.WorkspaceID, q); err != nil {
			core.WriteErr(w, err)
			return
		}
		release, err := s.acquireSlot(baseCtx, func() (string, error) { return resolved.WorkspaceID, nil })
		if err != nil {
			writeSubscriptionRefusal(w, err)
			return
		}
		defer release()
		follow := func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error {
			return s.followProjectScope(ctx, scopeReq, q, resolved.Resources, emit, heartbeat)
		}
		if websocket.IsWebSocketUpgrade(r) {
			s.subscribeWebSocket(w, r, func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error {
				liveFrom, err := s.sendBacklog(ctx, resolved.IDs, q, emit)
				if err != nil {
					return err
				}
				q.renderStream, q.liveFrom = true, liveFrom
				return follow(ctx, emit, heartbeat)
			})
			return
		}
		s.subscribeStream(w, r, follow)
		return
	}

	// Admission retains a final process ceiling and adds caller/workspace shares
	// after resource authorization, leaving capacity for unrelated tenants —
	// one slot per followed resource, so a multi-resource tail costs what that
	// many single tails would. Skipped datastores in a mixed service+datastore
	// query are still authorized (preserving 403/404) without holding a slot.
	// Check the workspace plan's request-log gate right after resource
	// authorization so a Hobby refusal answers HTTP 400 before any streaming
	// header or WebSocket 101 (w32/102).
	for _, resource := range resolved.IDs {
		if q.skipDatastoreForQuery(resource) {
			if _, err := s.authorizeLogOwner(admissionCtx, resource); err != nil {
				core.WriteErr(w, err)
				return
			}
			continue
		}
		rq := q.forResource(resource)
		workspace, skipsRequest, release, err := s.acquireSubscriptionWorkspace(baseCtx, admissionCtx, rq)
		if err != nil {
			writeSubscriptionRefusal(w, err)
			return
		}
		defer release()
		if !skipsRequest {
			if err := s.checkRequestLogsPlan(admissionCtx, workspace, rq); err != nil {
				core.WriteErr(w, err)
				return
			}
		}
	}

	// The producer check runs only after admission authorized every named
	// resource, so an unauthorized caller reads the authz refusal, never a
	// filter's 400; an authorized caller's refusal still answers before any
	// streaming header (the slots above release on return).
	if err := s.checkLiveSubscribable(queries, resolved.Scoped); err != nil {
		core.WriteErr(w, err)
		return
	}

	follow := func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error {
		return s.followAll(ctx, queries, emit, heartbeat)
	}
	// Render CLI v2+ sends an upgrade request; everyone else gets SSE or NDJSON.
	if websocket.IsWebSocketUpgrade(r) {
		// Render's own transport: Render's subscription semantics
		// (renderStream), its backlog first.
		s.subscribeWebSocket(w, r, func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error {
			liveFrom, err := s.sendBacklog(ctx, resolved.IDs, q, emit)
			if err != nil {
				return err
			}
			for i := range queries {
				queries[i].renderStream, queries[i].liveFrom = true, liveFrom
			}
			return follow(ctx, emit, heartbeat)
		})
		return
	}
	s.subscribeStream(w, r, follow)
}

// checkLiveSubscribable refuses, before a header, a subscription with no
// live producer for one of its resources.
//
// SECURITY (codex #3): such a request (type=predeploy, say) would otherwise
// park on an idle stream and hold one of the process-global SSE slots until
// it chose to disconnect, letting one tenant exhaust the pool. Every resource
// answers to its own contract — a datastore's filters (w5/m139), an App's
// routed to the producers whose lines carry them (w8/m147) — and the check
// reads only the id's kind and the query, so it confirms nothing about
// existence. The request producer polls the log store: with none wired, a
// request-only subscription fails closed too. Project scope already resolved
// its resources. Named-resource admission checks the store after identifying
// the authorized App, so an ineligible resource can stream only keepalives.
// Mixed streams still serve their pod lines without the store.
func (s *Service) checkLiveSubscribable(queries []LogQuery, checkStore bool) error {
	requestOnly := false
	for _, q := range queries {
		routed, err := q.liveSubscribable()
		if err != nil {
			return err
		}
		requestOnly = requestOnly || routed.onlyRequest()
	}
	if checkStore && requestOnly && s.History == nil {
		return core.ErrLogStoreUnavailable
	}
	return nil
}

// serializedWriters wraps a tail's emit and heartbeat so the followers of a
// multi-resource tail, each in its own goroutine, write to the one transport
// one at a time. A nil heartbeat stays a no-op.
func serializedWriters(emit func(LogEntry) error, heartbeat func() error) (func(LogEntry) error, func() error) {
	var mu sync.Mutex
	serialized := func(write func() error) error {
		mu.Lock()
		defer mu.Unlock()
		return write()
	}
	return func(e LogEntry) error { return serialized(func() error { return emit(e) }) },
		func() error {
			if heartbeat == nil {
				return nil
			}
			return serialized(heartbeat)
		}
}

// tailFollow is what a subscription transport streams: a follow that calls
// emit per line and heartbeat on its keepalive, until the context ends or the
// tail fails.
type tailFollow func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error

// resumeTail lowers q's bound to where this client's previous connection
// stopped (the SSE Last-Event-ID), never below the caller's own window. A
// reconnect replays request lines from there even for a client that asked for
// none (replayRequests=false): its history read is from before the drop.
func resumeTail(r *http.Request, q *LogQuery) {
	resume, ok := resumeFrom(r.Header.Get("Last-Event-ID"))
	q.noReplay = !ok && r.URL.Query().Get("replayRequests") == "false"
	if ok && resume.After(q.Since) {
		q.Since = resume
	}
}

// projectSubscribe is /v1/logs/subscribe for a project view (w3/m505, a Bex
// extension: Render's public API has no project tail): `project`, the view's
// `filterDocument` (JSON, Render's empty default when absent), `type` (app or
// request) and the `region` its Region picker names (w8/427). The scope is
// resolved and every resource's filters checked before any streaming header,
// and the whole tail holds one subscription slot; followProject re-resolves
// the scope while it runs.
func (s *Service) projectSubscribe(w http.ResponseWriter, r *http.Request) {
	v := restLogValues(r)
	if v.Has("resource") {
		core.WriteErr(w, fmt.Errorf("%w: a subscription takes exactly one of resource and project", core.ErrBadRequest))
		return
	}
	ctx := core.WithRequestMemo(r.Context())
	var view projectView
	loaded, q, err := s.openLogRead(ctx, logRead{
		scope: savedsearch.ScopeRequest{Project: v.Get("project")},
		view:  true,
		arguments: func() (LogQuery, error) {
			_, q, err := parseLogParams(r)
			if err != nil {
				return q, err
			}
			var rawDoc any
			if raw := v.Get("filterDocument"); raw != "" {
				if err := json.Unmarshal([]byte(raw), &rawDoc); err != nil {
					// encoding/json's error quotes the input (w22/m1214).
					return q, fmt.Errorf("%w: filterDocument is not JSON", core.ErrBadRequest)
				}
			}
			if view, err = newProjectView(v.Get("project"), restLogRegion(v), rawDoc, &q); err != nil {
				return q, err
			}
			if err := checkRenderWindow(q.Since, q.End, time.Now()); err != nil {
				return q, err
			}
			resumeTail(r, &q)
			return q, q.validate()
		},
	})
	if err != nil {
		core.WriteErr(w, savedsearch.RESTUnknownRegion(err))
		return
	}
	workspace, resources, err := s.scopeProjectView(ctx, loaded.WorkspaceID, loaded.Resources, view, nil)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	queries := make([]LogQuery, 0, len(resources))
	for _, res := range resources {
		if q.skipDatastoreForQuery(res.ID) {
			continue
		}
		queries = append(queries, q.forResource(res.ID))
	}
	if err := s.checkLiveSubscribable(queries, true); err != nil {
		core.WriteErr(w, err)
		return
	}
	release, err := s.acquireSlot(r.Context(), func() (string, error) { return workspace, nil })
	if err != nil {
		writeSubscriptionRefusal(w, err)
		return
	}
	defer release()
	follow := func(ctx context.Context, emit func(LogEntry) error, heartbeat func() error) error {
		return s.followProject(ctx, view, q, resources, emit, heartbeat)
	}
	if websocket.IsWebSocketUpgrade(r) {
		s.subscribeWebSocket(w, r, follow)
		return
	}
	s.subscribeStream(w, r, follow)
}

// followAll is followLogs over every subscribed resource, merged: one follower
// per resource, their frames and keepalives serialized onto the single
// transport writer. The first follower to fail ends the whole tail with its
// error (the transports turn it into their refusal frame); a client
// disconnect ends every follower quietly.
func (s *Service) followAll(ctx context.Context, queries []LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	// Each follower runs in a goroutine of its own, with no verb method beneath it.
	ctx = core.WithAuditVerb(ctx, AuditVerbFollowLogs)
	if len(queries) == 1 {
		return s.followLogs(ctx, queries[0], emit, heartbeat)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	emitOne, beat := serializedWriters(emit, heartbeat)
	done := make(chan error, len(queries))
	for _, q := range queries {
		go func() {
			done <- s.followLogs(ctx, q, emitOne, beat)
		}()
	}
	var first error
	for range queries {
		if err := <-done; err != nil && first == nil && !errors.Is(err, context.Canceled) {
			first = err
			cancel()
		}
	}
	return first
}

// renderBacklogLines is how many lines from before it opened a
// Render-transport tail with no startTime sends first: Render's sends the last
// 100, oldest first, under every limit, a zero and none included, then the
// live lines (read live 2026-12-24, w6/391).
const renderBacklogLines = 100

// backlogReach is how far before it opened a tail's live part may begin once
// its backlog is sent: a line the store had not ingested yet when the backlog
// was read is followed live instead of lost, and a store that stopped
// ingesting does not replay a pod's whole log (w8/288).
const backlogReach = time.Minute

// sendBacklog sends a Render-transport tail with no startTime, endTime or
// resume its backlog: the last renderBacklogLines lines across ids stamped up
// to its open, as GET /v1/logs reads them with the tail's filters and that
// endTime (in the week before it, defaultWindowStart), oldest first, whatever
// the tail's limit or direction (w6/391). It answers where the live part
// begins: just past the backlog's newest line, and at most backlogReach
// before the open. It answers zero when the tail takes no backlog, or when
// the read fails: the live tail is what was subscribed to, so a store outage
// leaves it beginning when it opened (w8/288), as before.
func (s *Service) sendBacklog(ctx context.Context, ids []string, q LogQuery, emit func(LogEntry) error) (time.Time, error) {
	opened := tailOpenedAt()
	if !q.Since.IsZero() || !q.End.IsZero() || opened.IsZero() {
		return time.Time{}, nil
	}
	q.Since = core.CapQueryStart(s.MaxQueryHours, opened, defaultWindowStart(opened), opened)
	q.End, q.Limit, q.Direction = opened, renderBacklogLines, DirectionBackward
	page, err := s.readLogPage(ctx, ids, q)
	if err != nil {
		return time.Time{}, nil
	}
	for _, e := range slices.Backward(page.Entries) { // a backward page is newest first
		if err := emit(e); err != nil {
			return time.Time{}, err
		}
	}
	liveFrom := opened.Add(-backlogReach)
	if len(page.Entries) > 0 {
		if newest, err := time.Parse(time.RFC3339Nano, page.Entries[0].Timestamp); err == nil {
			liveFrom = later(liveFrom, newest.Add(time.Nanosecond))
		}
	}
	return liveFrom, nil
}

// resumeFrom parses an SSE Last-Event-ID back into the lower bound it stands
// for. The id is the log line's own RFC3339Nano timestamp, so a resume is just
// a query window — no server-side cursor state to keep or expire. An
// unparseable value (a client that invented one, or a frame from a build that
// carried no stamp) is ignored rather than refused: the worst case is the
// unbounded read this exists to avoid, never a failed subscription.
func resumeFrom(lastEventID string) (time.Time, bool) {
	if lastEventID == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, lastEventID)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

var errSubscriptionLimit = core.ErrLogSubscriptionLimit

const (
	subscriptionStoreTimeout = 2 * time.Second
	subscriptionWarnInterval = 30 * time.Second
)

var lastSubscriptionStoreWarn atomic.Int64

func warnSubscriptionStoreFallback(op string, err error) {
	now := time.Now().UnixNano()
	prev := lastSubscriptionStoreWarn.Load()
	if now-prev >= int64(subscriptionWarnInterval) && lastSubscriptionStoreWarn.CompareAndSwap(prev, now) {
		log.Printf("bex-api: shared log-subscription store %s failed (falling back to local caps): %v", op, err)
	}
}

func newSubscriptionSlotID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("slot-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func (s *Service) subscriptionNow() time.Time {
	if s.SubscriptionNow != nil {
		return s.SubscriptionNow()
	}
	return time.Now()
}

func (s *Service) subscriptionLeaseTimings() (ttl, renew time.Duration) {
	ttl = s.SubscriptionLeaseTTL
	if ttl <= 0 {
		ttl = DefaultSubscriptionLeaseTTL
	}
	renew = s.SubscriptionRenewInterval
	if renew <= 0 {
		renew = DefaultSubscriptionRenewInterval
	}
	if renew >= ttl {
		renew = max(time.Millisecond, ttl/3)
	}
	return ttl, renew
}

// writeSubscriptionRefusal answers a subscription admission refused: 429 at
// capacity, the error's own status otherwise.
func writeSubscriptionRefusal(w http.ResponseWriter, err error) {
	if errors.Is(err, errSubscriptionLimit) {
		// Render's one error dialect ({error,message,id}) on every branch, so a
		// Render client reads .message here too, not a bare {error} (w9/m39).
		core.WriteErrStatus(w, http.StatusTooManyRequests, "too many active log subscriptions")
		return
	}
	core.WriteErr(w, err)
}

func (s *Service) checkRequestLogsPlan(ctx context.Context, workspaceID string, q LogQuery) error {
	if !slices.Contains(q.Types, LogTypeRequest) && len(q.requestFilters()) == 0 {
		return nil
	}
	wp, err := s.workspacePlanOf(ctx, workspaceID)
	if err != nil || !wp.ok {
		return err
	}
	if !core.PlanAllows(wp.plan, core.FeatureRequestLogs) {
		return core.NewPlanFeatureError("type", wp.plan, core.FeatureRequestLogs)
	}
	return nil
}

// acquireSubscriptionWorkspace takes one subscription slot for a live tail of
// q's one resource (acquireSlot), held under streamCtx while the resource is
// authorized under admissionCtx. It answers the resource's workspace, whether
// the request-log plan gate skips it, and the slot's release.
func (s *Service) acquireSubscriptionWorkspace(streamCtx, admissionCtx context.Context, q LogQuery) (string, bool, func(), error) {
	streamCtx = core.WithAuditVerb(streamCtx, AuditVerbFollowLogs)
	admissionCtx = core.WithAuditVerb(admissionCtx, AuditVerbFollowLogs)
	var skipsRequest bool
	workspace, release, err := s.acquireSlotWithWorkspace(streamCtx, func() (string, error) {
		if isSandboxGroupResource(q.App) {
			return s.sandboxSubscriptionWorkspace(admissionCtx, q)
		}
		owner, err := s.authorizeLogOwner(admissionCtx, q.App)
		if err != nil {
			return "", err
		}
		// A request filter matches none of a datastore's lines (w6/333), so
		// the plan's request-log gate is not its tail's.
		skipsRequest = core.IsDatastoreResource(q.App)
		if app, ok := owner.(*appv1alpha1.App); ok {
			skipsRequest = app.Spec.Type == appv1alpha1.TypeStaticSite || core.IsBuildSource(app)
			if !skipsRequest && s.History == nil {
				// The query's producer/filter validation ran before slot admission.
				routed, err := q.liveSubscribable()
				if err != nil {
					return "", err
				}
				if routed.onlyRequest() {
					return "", core.ErrLogStoreUnavailable
				}
			}
		}
		if workspace := owner.GetLabels()[core.LabelTenant]; workspace != "" {
			return workspace, nil
		}
		if namespace := owner.GetNamespace(); namespace != "" {
			return namespace, nil
		}
		return core.DefaultTenant, nil
	})
	return workspace, skipsRequest, release, err
}

// acquireSlot takes one subscription slot for the caller in the workspace
// workspaceOf answers: global, per-caller, and per-workspace caps. The local
// global cap is checked first so a full process refuses before authorization
// runs; when SubscriptionStore is wired (w8/m579), all three caps are enforced
// across replicas via Postgres TTL leases with heartbeat renewal, falling back
// fail-open to local counters on store outage.
func (s *Service) acquireSlot(ctx context.Context, workspaceOf func() (string, error)) (func(), error) {
	_, release, err := s.acquireSlotWithWorkspace(ctx, workspaceOf)
	return release, err
}

func (s *Service) acquireSlotWithWorkspace(ctx context.Context, workspaceOf func() (string, error)) (string, func(), error) {
	global := false
	if s.MaxSSEConns > 0 {
		if s.sseConns.Add(1) > s.MaxSSEConns {
			s.sseConns.Add(-1)
			return "", nil, errSubscriptionLimit
		}
		global = true
	}
	releaseGlobal := func() {
		if global {
			s.sseConns.Add(-1)
		}
	}
	workspace, err := workspaceOf()
	if err != nil {
		releaseGlobal()
		return "", nil, err
	}
	identity, _ := core.IdentityFrom(ctx)
	subject := identity.Subject

	if s.SubscriptionStore != nil && (s.MaxSSEConns > 0 || s.MaxSSEConnsPerSubject > 0 || s.MaxSSEConnsPerWorkspace > 0) {
		ttl, renewInterval := s.subscriptionLeaseTimings()
		slotID := newSubscriptionSlotID()
		storeCtx, cancel := context.WithTimeout(ctx, subscriptionStoreTimeout)
		acqErr := s.SubscriptionStore.AcquireLogSubscriptionSlot(
			storeCtx, s.subscriptionNow(), slotID, subject, workspace,
			ttl, s.MaxSSEConns, s.MaxSSEConnsPerSubject, s.MaxSSEConnsPerWorkspace,
		)
		cancel()
		switch {
		case acqErr == nil:
			renewCtx, cancelRenew := context.WithCancel(context.Background())
			doneCh := make(chan struct{})
			go func() {
				defer close(doneCh)
				ticker := time.NewTicker(renewInterval)
				defer ticker.Stop()
				for {
					select {
					case <-renewCtx.Done():
						return
					case <-ctx.Done():
						return
					case <-ticker.C:
						tCtx, tCancel := context.WithTimeout(renewCtx, subscriptionStoreTimeout)
						if rErr := s.SubscriptionStore.RenewLogSubscriptionSlot(tCtx, slotID, s.subscriptionNow().Add(ttl)); rErr != nil && !errors.Is(rErr, context.Canceled) {
							warnSubscriptionStoreFallback("renew", rErr)
						}
						tCancel()
					}
				}
			}()
			var once sync.Once
			return workspace, func() {
				once.Do(func() {
					cancelRenew()
					<-doneCh
					relCtx, relCancel := context.WithTimeout(context.Background(), subscriptionStoreTimeout)
					if rErr := s.SubscriptionStore.ReleaseLogSubscriptionSlot(relCtx, slotID); rErr != nil {
						warnSubscriptionStoreFallback("release", rErr)
					}
					relCancel()
					releaseGlobal()
				})
			}, nil
		case errors.Is(acqErr, core.ErrLogSubscriptionLimit):
			releaseGlobal()
			return "", nil, errSubscriptionLimit
		default:
			warnSubscriptionStoreFallback("acquire", acqErr)
			// Fall through fail-open to local per-subject/per-workspace counters.
		}
	}

	s.sseMu.Lock()
	if s.sseBySubject == nil {
		s.sseBySubject = make(map[string]int)
		s.sseByWorkspace = make(map[string]int)
	}
	if s.MaxSSEConnsPerSubject > 0 && subject != "" && s.sseBySubject[subject] >= s.MaxSSEConnsPerSubject {
		s.sseMu.Unlock()
		releaseGlobal()
		return "", nil, errSubscriptionLimit
	}
	if s.MaxSSEConnsPerWorkspace > 0 && s.sseByWorkspace[workspace] >= s.MaxSSEConnsPerWorkspace {
		s.sseMu.Unlock()
		releaseGlobal()
		return "", nil, errSubscriptionLimit
	}
	if s.MaxSSEConnsPerSubject > 0 && subject != "" {
		s.sseBySubject[subject]++
	}
	if s.MaxSSEConnsPerWorkspace > 0 {
		s.sseByWorkspace[workspace]++
	}
	s.sseMu.Unlock()

	var once sync.Once
	return workspace, func() {
		once.Do(func() {
			s.sseMu.Lock()
			if s.MaxSSEConnsPerSubject > 0 && subject != "" {
				decrementSubscriptionKey(s.sseBySubject, subject)
			}
			if s.MaxSSEConnsPerWorkspace > 0 {
				decrementSubscriptionKey(s.sseByWorkspace, workspace)
			}
			s.sseMu.Unlock()
			releaseGlobal()
		})
	}, nil
}

func decrementSubscriptionKey(counts map[string]int, key string) {
	if counts[key] <= 1 {
		delete(counts, key)
		return
	}
	counts[key]--
}

// errWSWrite marks a write failure on the WebSocket connection itself (peer
// disconnected or broken pipe), so subscribeWebSocket does not try to send a
// refusal frame back onto a dead socket.
var (
	errWSWrite      = errors.New("websocket write failed")
	errTailInternal = errors.New("internal error")
)

// tailRefusalError returns err when its text is safe to expose to a client, or
// logs the raw failure server-side and returns a generic error matching
// core.WriteErr's redaction boundary.
func tailRefusalError(err error) error {
	if errors.Is(err, ErrBuildNotRunning) || core.IsPublicError(err) {
		return err
	}
	log.Printf("bex-api: log tail error: %v", err)
	return errTailInternal
}

// subscribeWebSocket streams the follow as WS text frames, one per log line.
func (s *Service) subscribeWebSocket(w http.ResponseWriter, r *http.Request, follow tailFollow) {
	conn, wsErr := wsUpgrader.Upgrade(w, r, nil)
	if wsErr != nil {
		return // upgrader already wrote the error response
	}
	defer conn.Close()
	wsCtx, cancelWS := context.WithCancel(r.Context())
	defer cancelWS()
	wentAway := s.endOnGoingAway(wsCtx, cancelWS)
	var peerClosed atomic.Bool
	// Read pump: keep-alive + detect client disconnect.
	go func() {
		for {
			if _, _, err := conn.NextReader(); err != nil {
				peerClosed.Store(true)
				cancelWS()
				conn.Close()
				return
			}
		}
	}()
	followErr := follow(wsCtx, func(e LogEntry) error {
		payload, mErr := json.Marshal(toRenderLog(e))
		if mErr != nil {
			return mErr
		}
		if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
			return fmt.Errorf("%w: %w", errWSWrite, err)
		}
		return nil
	}, func() error {
		// A ping keeps an idle tail open through the proxies in front of
		// bex-api; the client's library answers it without any frame reaching
		// the caller (w1/m146).
		if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
			return fmt.Errorf("%w: %w", errWSWrite, err)
		}
		return nil
	})
	// A tail that bex-api's shutdown ended closes with 1001, which the pinned
	// CLI answers by reconnecting, to another replica by then (w8-routine/446).
	if wentAway() {
		if !peerClosed.Load() {
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, closeGoingAwayReason), time.Now().Add(time.Second))
		}
		return
	}
	// Every post-upgrade server refusal goes out as one final Log-shaped line
	// followed by CloseTailRefused (4000). The pinned Render CLI v2.29+ retries
	// forever on 1000/1006 EOF, whereas 4000 is terminal (w8/m67, w32/102); the
	// `==>` line carries the reason for clients that decode every frame as a
	// Log (w8/020) and matches the SSE `event: error`. Normal client
	// disconnects (context cancellation, peer close, or a write to a dead
	// socket) end silently.
	if followErr != nil && !errors.Is(followErr, context.Canceled) && !errors.Is(followErr, errWSWrite) && !peerClosed.Load() && wsCtx.Err() == nil {
		publicErr := tailRefusalError(followErr)
		if payload, err := json.Marshal(toRenderLog(refusalLogEntry(publicErr))); err == nil {
			_ = conn.WriteMessage(websocket.TextMessage, payload)
		}
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(CloseTailRefused, closeReason(publicErr)), time.Now().Add(time.Second))
	}
}

// closeGoingAwayReason is the reason a tail ended by bex-api's shutdown
// carries beside close code 1001.
const closeGoingAwayReason = "bex-api is restarting; reconnect to continue the tail"

// endOnGoingAway cancels a tail's context once s.GoingAway closes, and returns
// whether it has (w8-routine/446). It stops watching once ctx ends.
func (s *Service) endOnGoingAway(ctx context.Context, cancel context.CancelFunc) (wentAway func() bool) {
	var away atomic.Bool
	if s.GoingAway != nil {
		go func() {
			select {
			case <-s.GoingAway:
				away.Store(true)
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	return away.Load
}

// CloseTailRefused ends a tail the server will not continue (no running build,
// logs unavailable, bad request, plan gate, access loss). Render CLI v2.29+
// reconnects after a 1000/1001/1006/1011/1012/1013 close, so a normal or bare
// close would make a refused tail retry forever; an application code is
// terminal, and the CLI exits non-zero with the reason. Older clients end on
// any close (w8/m67, user decision D2, w32/102).
const CloseTailRefused = 4000

// closeReason fits err's text in a close frame's 123-byte reason.
func closeReason(err error) string {
	reason := err.Error()
	for len(reason) > 123 {
		_, size := utf8.DecodeLastRuneInString(reason)
		reason = reason[:len(reason)-size]
	}
	return reason
}

// refusalLogEntry is the platform `==>` line announcing why a tail ended.
func refusalLogEntry(err error) LogEntry {
	labels := map[string]string{"container": progressContainer}
	if errors.Is(err, ErrBuildNotRunning) {
		labels[LabelType] = LogTypeBuild
	}
	return LogEntry{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Message:   "==> " + err.Error(),
		Labels:    labels,
	}
}

// subscribeStream streams the follow as SSE (Accept: text/event-stream) or
// NDJSON. The two differ only in content type and per-line framing.
func (s *Service) subscribeStream(w http.ResponseWriter, r *http.Request, follow tailFollow) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		core.WriteErrStatus(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	// Stream is long-lived; clear the per-request write deadline so the
	// server's WriteTimeout doesn't kill it.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	useSSE := r.Header.Get("Accept") == "text/event-stream"
	errorFormat := "{\"error\":%q}\n"
	contentType := "application/x-ndjson"
	if useSSE {
		errorFormat = "event: error\ndata: %q\n\n"
		contentType = "text/event-stream"
	}
	// frame renders one log record for the negotiated transport. SSE carries an
	// `id:` — that is what makes the browser's OWN reconnect resumable, since
	// EventSource replays the last id as Last-Event-ID with no client code
	// involved, and resumeFrom below turns it back into the query's lower bound.
	// Without it every invisible reconnect re-read the pod's whole log from
	// offset 0 (w6/m93).
	//
	// A record with no parseable stamp gets NO id line, deliberately: per the SSE
	// spec an empty `id:` field SETS the last-event-id buffer to empty, and the
	// browser then stops sending the header entirely — so emitting one would let
	// a single stamp-less line silently disable resume for the rest of the tail.
	frame := func(payload []byte, id string) string {
		if !useSSE {
			return string(payload) + "\n"
		}
		if id == "" {
			return "data: " + string(payload) + "\n\n"
		}
		return "id: " + id + "\ndata: " + string(payload) + "\n\n"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// keepalive holds an idle tail — a cron job between runs — open through the
	// proxies in front of bex-api, and neither decoder sees it: an SSE comment
	// line fires no EventSource event, and a line-delimited JSON reader skips a
	// blank line (w1/m146).
	keepalive := "\n"
	if useSSE {
		keepalive = ": keepalive\n\n"
	}
	write := func(chunk string) error {
		if _, wErr := io.WriteString(w, chunk); wErr != nil {
			return wErr
		}
		flusher.Flush()
		return nil
	}
	// bex-api's shutdown ends the response, and the client reconnects to
	// another replica (w8-routine/446).
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	s.endOnGoingAway(ctx, cancel)
	err := follow(ctx, func(e LogEntry) error {
		payload, mErr := json.Marshal(toStreamLog(e))
		if mErr != nil {
			return mErr
		}
		return write(frame(payload, e.Timestamp))
	}, func() error { return write(keepalive) })
	// Headers are already sent, so a refusal can't be an HTTP status. For SSE
	// callers surface it as a terminal error event; for NDJSON callers it is
	// a best-effort final line (the client should treat a non-JSON tail as EOF).
	// Cancellation/disconnect is normal and silent; named refusals such as
	// ErrBuildNotRunning must reach the client instead of leaving an empty stream.
	if err != nil && !errors.Is(err, context.Canceled) && ctx.Err() == nil {
		_, _ = fmt.Fprintf(w, errorFormat, tailRefusalError(err).Error())
		flusher.Flush()
	}
}

// unsupportedLogFilters are list-logs filters Render declares that select
// streams this API has none of, each with the reason it names in its refusal:
// Render Workflows task runs, an ADR018 omission. Honoring one could only
// answer an empty page, and ignoring it silently widened the read to every log
// (w8/132), so each is refused by name. A slice, not a map, so a request
// carrying several names the same one every time. `sandbox` left this list in
// w1/m757: a sandbox group's output is served (sandbox_logs.go).
var unsupportedLogFilters = []struct{ name, reason string }{
	{"task", "bex runs no Render Workflows, so no log belongs to a task"},
	{"taskRun", "bex runs no Render Workflows, so no log belongs to a task run"},
}

// RenderListFilters are the list (array) query parameters Render's three log
// reads declare.
var RenderListFilters = []string{
	"resource", "instance", "host", "statusCode", "method", "task", "taskRun",
	"sandbox", "build", "level", "type", "text", "path",
}

// restLogValues is a REST log read's query with each value of a list filter
// split at its commas (splitAtCommas), as Render's three reads split them
// (w6/399). The three handlers read their query through it alone, so the
// scope, the filters and the refusals all see the same parts.
func restLogValues(r *http.Request) url.Values {
	v := r.URL.Query()
	for _, name := range RenderListFilters {
		if values, ok := v[name]; ok {
			v[name] = splitAtCommas(values)
		}
	}
	return v
}

// parseLogParams maps Render's logs query string onto a ScopeRequest + a LogQuery.
// Every filter Render documents (level/instance/host/statusCode/method/path/
// build/sandbox, repeatable; project/environment/region/resource) is parsed into the
// query and honored downstream; a filter bex has no streams for
// (unsupportedLogFilters) is a 400 naming it, never a silently widened query.
// A `type` that names no line reads none (w6/346), and a `direction` other
// than `forward` reads the default (w6/364), as on Render.
// Shared by /v1/logs, /v1/logs/values and /v1/logs/subscribe so the three agree
// on what a filter means.
func parseLogParams(r *http.Request) (savedsearch.ScopeRequest, LogQuery, error) {
	v := restLogValues(r)
	if err := refuseUnsupportedLogFilters(v); err != nil {
		return savedsearch.ScopeRequest{}, LogQuery{}, err
	}
	q, err := parseLogQuery(v)
	if err != nil {
		return savedsearch.ScopeRequest{}, LogQuery{}, err
	}
	return scopeRequestFromValues(v), q, nil
}

// scopeRequestFromValues is parseLogParams' scope shape alone: project,
// environment, region and resources carry no vocabulary to judge, so the
// historical reads resolve (and authorize) the scope before judging any
// filter — an unauthorized caller reads the scope's refusal instead of an
// argument's 400. Each id is trimmed (ScopeRequest.Trimmed, w37/m923), and
// the region is restLogRegion's.
func scopeRequestFromValues(v url.Values) savedsearch.ScopeRequest {
	scope := savedsearch.ScopeRequest{
		Project:     v.Get("project"),
		Environment: v.Get("environment"),
		Resources:   v["resource"],
	}.Trimmed()
	scope.Region = restLogRegion(v)
	return scope
}

// restLogRegion is the region a REST log read names: the last `region` it
// sends, as sent, and none when that one is blank. Render's three log reads
// read `region=mars&region=oregon` as oregon and `region=oregon&region=` as
// no region, and answer a padded one as a region they do not know, `unknown
// region " oregon"` (read live 2026-12-24, w6/384), so it is not trimmed as
// an id is.
func restLogRegion(v url.Values) string {
	return lastValue(v["region"])
}

// scopeQueryFromValues is parseLogQuery's filters without its judgments, for
// the same pre-authorization resolve: every filter slice rides along as sent,
// its blank values read as Render reads them (withBlankValuesRead), its
// patterns vetted by LogQuery.validate after the resolve, and types are
// the canonical ones sent (NormalizeTypes). The window and limit stay
// unset — parseLogQuery judges them after the resolve. Keep the filter copies
// in sync with parseLogQuery.
func scopeQueryFromValues(v url.Values) LogQuery {
	return LogQuery{
		Search:     v["text"],
		TextMode:   v.Get("textMode"), // vetted by LogQuery.validate
		Level:      v["level"],
		Instance:   v["instance"],
		Host:       v["host"],
		StatusCode: v["statusCode"],
		Method:     v["method"],
		Path:       v["path"],
		Build:      v["build"],
		Sandbox:    v["sandbox"],
		Direction:  lastValue(v["direction"]),
		Types:      NormalizeTypes(v["type"]),
	}.withBlankValuesRead()
}

// refuseUnsupportedLogFilters refuses a task or task run filter that names
// one. A blank value names none, and Render reads a filter of blank values as
// though it were absent (read live 2026-12-24, w6/383).
func refuseUnsupportedLogFilters(v url.Values) error {
	for _, f := range unsupportedLogFilters {
		if len(nonBlank(v[f.name])) > 0 {
			return fmt.Errorf("%w: log filter %q is not supported: %s", core.ErrBadRequest, f.name, f.reason)
		}
	}
	return nil
}

// parseLogQuery is parseLogParams without the scope: every filter, the
// window, direction and limit (`resource` only tells setTypes a read of
// datastores alone). The caller refuses the unsupported filters
// first (refuseUnsupportedLogFilters). The historical reads call it after the
// scope resolves (and authorizes); the live tails call it first, as before.
func parseLogQuery(v url.Values) (LogQuery, error) {
	q := scopeQueryFromValues(v)
	q.setTypes(v["type"], v["resource"])

	var err error
	q.Since, q.End, err = core.ParseTimeWindowArg(core.QueryArg(v, "startTime"), core.QueryArg(v, "endTime"))
	if err != nil {
		return LogQuery{}, err
	}
	if q.Limit, err = core.QueryLimit64(v, "limit"); err != nil {
		return LogQuery{}, err
	}
	// In Render's sentences: the REST gate refuses every limit out of range
	// but zero, which /logs and /logs/values refuse once the scope holds
	// (read live 2026-12-24, w6/369).
	if v.Get("limit") != "" {
		if sentence := core.LimitRangeSentence(q.Limit, maxRESTLogLimit, core.ZeroLimitSentence); sentence != "" {
			return LogQuery{}, core.BadRequestSentence(sentence)
		}
	}
	return q, nil
}

// maxRESTLogLimit is the most lines a REST GET /v1/logs page admits and
// serves, as Render's does: its live /v1/logs answered limit=1000 with 1,000
// lines on one resource, three and a whole project, and limit=1001 with 400
// (read 2026-12-23, w6/359). The pinned Render CLI's viewer asks for it on
// every scroll (w3/m475).
const maxRESTLogLimit = 1000

// maxLogResources is how many resources one log read, tail or value
// discovery covers: Render's `resource` array (each resource counted once),
// a project or environment scope, and a sandbox group's sandboxes. Render's
// dashboard answers its server's too_many_resources with "Logs can show up to
// 100 resources at a time" (its `Logs-*.js`, read 2026-12-09), and its REST
// API admitted 101 `resource` values naming its reference account's nine
// services (w4/m886). A page reads its resources eight at a time
// (maxConcurrentLogReads) and a tail paces its followers (tailPaceUnit).
const maxLogResources = 100
