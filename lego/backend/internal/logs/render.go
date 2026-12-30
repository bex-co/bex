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
	"cmp"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// render.go maps LogEntry onto Render's public-API log object: a required id,
// and labels as a [{name,value}] array. The REST logs API and MCP list_logs
// both return this shape: Render's MCP server marshals the REST response
// (w4/m378).

// renderLabels is the order labels appear on a REST log line (Render's `name`) and
// the LogEntry key each reads from — they differ only for `resource`, which Core
// carries as `service`. A line carries only the labels its stream actually had: an
// app line has no method/statusCode, a request line no instance, a build or a
// pre-deploy line no instance either (tagLogEntry). Core's
// `container` label stays off the REST line: Render's label-name enum is closed
// and has no container (w3/m272), so GraphQL and MCP list_logs leave it off too.
// requestID stays off for the same reason: a request line carries it in its
// message, as Render's does. The order is Render's, captured on an app line
// (resource, instance, level, type) and a request line (resource, method,
// statusCode, host, path, level, type) (w4/m325,
// docs/render-artifacts/request-logs.md). A build line's build (w8/m442) goes
// before its level, as on Render's build line (resource, build, level, type;
// read live 2026-12-24, w6/m1163), and no line carries a build beside an
// instance, a request label or a sandbox. A sandbox line's sandbox (w1/m757)
// goes between its level and its type, where Render's label enum puts it.
var renderLabels = []struct{ name, key string }{
	{"resource", "service"},
	{LabelInstance, LabelInstance},
	{LabelMethod, LabelMethod},
	{LabelStatusCode, LabelStatusCode},
	{LabelHost, LabelHost},
	{LabelPath, LabelPath},
	{LabelBuild, LabelBuild},
	{LabelLevel, LabelLevel},
	{LabelSandbox, LabelSandbox},
	{LabelType, LabelType},
}

// renderLabel is Render's logLabel ({name, value}); the REST logs API returns
// labels as an ordered array rather than LogEntry's map.
type renderLabel struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// renderLog is Render's public-API log object (id/labels/message/timestamp all
// required by the spec). Fields of renderLog and renderLogList are in the order
// of Render's generated client (render-mcp-server pkg/client, alphabetical),
// the type Render's MCP list_logs marshals, so REST's body and the MCP text are
// the same bytes (w4/m378 t007).
type renderLog struct {
	ID        string        `json:"id"`
	Labels    []renderLabel `json:"labels"`
	Message   string        `json:"message"`
	Timestamp string        `json:"timestamp"`
}

// renderLogList is the logs envelope; Render marks all four fields required.
// nextStartTime/nextEndTime name the *next page's* window for the query's
// direction — feed them straight back as startTime/endTime (Render's contract,
// the official CLI's scroll-to-load path). They are not the current page's
// newest/oldest bounds.
type renderLogList struct {
	HasMore       bool        `json:"hasMore"`
	Logs          []renderLog `json:"logs"`
	NextEndTime   string      `json:"nextEndTime"`
	NextStartTime string      `json:"nextStartTime"`
}

// logID synthesizes a stable, unique id (Render ids are opaque; bex derives one
// from instance + timestamp + a message hash so the same line is always the same
// id). Request logs carry no instance label (they come from the edge, not a
// replica), a sandbox line names its sandbox instead and a build line its
// build, so fall back to the sandbox, then the build, then the service name,
// to avoid a leading "-": two builds' identical lines at one instant stay
// apart. A platform line, and a build pod's, is named by its deploy or cron
// run first (LogEntry.idOwner), so two deploys' rollout lines at one instant
// stay apart too. A line whose moment was moved after it was made keeps the id it was
// made with (LogEntry.idStamp).
func logID(e LogEntry) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(e.Message))
	instance := cmp.Or(e.idOwner, e.Labels[LabelInstance], e.Labels[LabelSandbox], e.Labels[LabelBuild], e.Labels["service"])
	stamp := e.Timestamp
	if e.idStamp != "" {
		stamp = e.idStamp
	}
	return fmt.Sprintf("%s-%s-%08x", instance, stamp, h.Sum32())
}

// toRenderLog is e as Render's log object, on REST, MCP and the WebSocket
// tail. A build line's type reads `app`, as Render's does, though
// `type=build` selects it and `label=type` lists `build`, Render's stored
// type (read live 2026-12-24, w6/m1163).
func toRenderLog(e LogEntry) renderLog {
	return renderLogOf(e, LogTypeApp)
}

// toStreamLog is e on the dashboard's SSE tail, which keeps a build line's
// stored type, as GraphQL's row does: the deploy viewer buckets a line by it.
func toStreamLog(e LogEntry) renderLog {
	return renderLogOf(e, LogTypeBuild)
}

// renderLogOf is e as Render's log object with a build line typed buildType.
func renderLogOf(e LogEntry, buildType string) renderLog {
	labels := make([]renderLabel, 0, len(e.Labels))
	for _, l := range renderLabels {
		v := e.Labels[l.key]
		if l.key == LabelType && v == LogTypeBuild {
			v = buildType
		}
		if v != "" {
			labels = append(labels, renderLabel{Name: l.name, Value: v})
		}
	}
	return renderLog{ID: logID(e), Message: e.Message, Timestamp: e.Timestamp, Labels: labels}
}

// toRenderLogList builds the REST logs envelope from a resolved page. Render
// marks nextStartTime/nextEndTime as REQUIRED timestamps (never omitted or
// empty, verified against the render-oss/cli generated client's
// Logs200Response: both are plain time.Time, not pointers), which logPage
// guarantees.
func toRenderLogList(page logPage) renderLogList {
	out := renderLogList{
		Logs:          make([]renderLog, 0, len(page.Entries)),
		HasMore:       page.HasMore,
		NextStartTime: page.NextStartTime,
		NextEndTime:   page.NextEndTime,
	}
	for _, e := range page.Entries {
		out.Logs = append(out.Logs, toRenderLog(e))
	}
	return out
}

// lineBeyond reports whether any resource holds a line in the window
// [start, end] that a page's cursors name, reading at most one line each. An
// unscanned remainder counts as a line: the walk must go on to see it.
func (s *Service) lineBeyond(ctx context.Context, resources []string, q LogQuery, start, end string) (bool, error) {
	since, errSince := time.Parse(time.RFC3339Nano, start)
	until, errUntil := time.Parse(time.RFC3339Nano, end)
	if errSince != nil || errUntil != nil || until.Before(since) {
		return false, nil
	}
	next := q
	next.Since, next.End, next.Limit = since, until, 1
	for _, id := range resources {
		if next.skipDatastoreForQuery(id) {
			continue
		}
		entries, err := s.QueryLogs(ctx, next.forResource(id))
		var partial *ScanIncompleteError
		if errors.As(err, &partial) || len(entries) > 0 {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

// maxConcurrentLogReads bounds how many resources one page reads at once. A
// project view reads up to maxLogResources, and one at a time its page
// took the sum of every resource's store latency (w3/m505).
const maxConcurrentLogReads = 8

// resourceRead is one resource's part of a page read, or one part of an App's
// (LogQuery.storeReads).
type resourceRead struct {
	entries []LogEntry
	err     error
}

// covered is the lines r found and, when it stopped before the end of its
// window (*ScanIncompleteError), where.
func (r resourceRead) covered() (entries []LogEntry, edge *time.Time, err error) {
	var partial *ScanIncompleteError
	if errors.As(r.err, &partial) {
		return partial.Entries, &partial.ScannedTo, nil
	}
	return r.entries, nil, r.err
}

// mergeReads merges reads, the parts of one read of q, in time order. The least
// covered part bounds the whole at edge: lines beyond it are dropped, so the
// page after it repeats none. edge is nil when every part is whole. The first
// part that failed fails the read.
func (q LogQuery) mergeReads(reads []resourceRead) (all []LogEntry, edge *time.Time, err error) {
	forward := q.Direction == DirectionForward
	for _, r := range reads {
		entries, to, err := r.covered()
		if err != nil {
			return nil, nil, err
		}
		if to != nil && (edge == nil || (forward && to.Before(*edge)) || (!forward && to.After(*edge))) {
			edge = to
		}
		all = append(all, entries...)
	}
	if edge != nil {
		all = slices.DeleteFunc(all, func(e LogEntry) bool { return !q.inScan(e, *edge) })
	}
	sortByMoment(all)
	return all, edge, nil
}

// readEach reads q from every resource, at most maxConcurrentLogReads at a
// time, and answers in resource order, so the page's first error is the
// first failing resource's, as a sequential read answered.
func (s *Service) readEach(ctx context.Context, resources []string, q LogQuery) []resourceRead {
	if core.CurrentVerb(ctx) == "" {
		ctx = core.WithAuditVerb(ctx, AuditVerbQueryLogs)
	}
	reads := make([]resourceRead, len(resources))
	var g errgroup.Group
	g.SetLimit(maxConcurrentLogReads)
	for i, id := range resources {
		g.Go(func() error {
			if q.skipDatastoreForQuery(id) {
				_, reads[i].err = s.authorizeLogOwner(ctx, id)
				return nil
			}
			reads[i].entries, reads[i].err = s.QueryLogs(ctx, q.forResource(id))
			return nil
		})
	}
	_ = g.Wait() // each read keeps its own error
	return reads
}

// logPage is one resolved page of a logs query: the lines in the query's
// direction (backward, the default, most recent first) and Render's paging
// fields. REST, GraphQL, and MCP all build it with
// Service.queryLogPage, so the three surfaces page identically.
type logPage struct {
	Entries       []LogEntry
	HasMore       bool
	NextStartTime string
	NextEndTime   string
}

// queryLogPage reads every resource in Render's `resource` array, merges their
// lines, applies the limit as a total, and resolves the paging cursors.
//
// A durable-history scan that ran out of time (*ScanIncompleteError) is not an
// error here: its covered part is a valid page, and hasMore with the cursor at
// the coverage edge lets the caller page on into the rest of the window
// instead of a week-long search dying at the HTTP write deadline (w4/m140).
// Across several resources, the least-covered one bounds the page (mergeReads).
func (s *Service) queryLogPage(ctx context.Context, resources []string, q LogQuery) (_ logPage, err error) {
	started, partial := time.Now(), false
	defer func() { s.Metrics.observePage(q, partial, err, time.Since(started)) }()
	// The resources' workspace plans are read once for the whole page, the
	// line-beyond probe included.
	ctx = core.WithRequestMemo(ctx)
	resources, q, err = s.resolveSandboxSelection(ctx, resources, q)
	if err != nil {
		return logPage{}, err
	}
	if !q.mixedResources && hasMixedLogResources(resources) {
		q.mixedResources = true
	}
	n := q.normalized()
	forward := n.Direction == DirectionForward
	// Each resource is read one line past the page, so the page can say
	// whether anything lies beyond it rather than guessing from a full page —
	// a guess that sent clients to an empty next page (w8/m116).
	probe := q
	probe.Limit, probe.probe = n.Limit+1, true
	reads := s.readEach(ctx, resources, probe)
	all, edge, err := n.mergeReads(reads)
	if err != nil {
		return logPage{}, err
	}
	partial = edge != nil
	filled := slices.ContainsFunc(reads, func(r resourceRead) bool {
		entries, _, _ := r.covered()
		return int64(len(entries)) > n.Limit
	})
	entries := n.capToLimit(all) // the limit is a total across resources, not per resource
	dropped := len(entries) < len(all)
	page := logPage{Entries: entries, HasMore: dropped || filled}
	page.NextStartTime, page.NextEndTime = pageCursors(entries, n.Since, n.End, n.Direction)
	if !dropped && filled && edge == nil {
		// A shared-timestamp group kept whole absorbed the probe line, so only a
		// read past this page can say whether anything is left.
		more, err := s.lineBeyond(ctx, resources, q, page.NextStartTime, page.NextEndTime)
		if err != nil {
			return logPage{}, err
		}
		page.HasMore = more
	}
	// An unscanned remainder resumes at the scan's edge — including when the
	// edge cut every line from this page, whose own cursors would repeat it.
	if edge != nil && (!page.HasMore || len(entries) == 0) {
		since, end := resolveCursorWindow(n.Since, n.End)
		page.HasMore = true
		if forward {
			page.NextStartTime = edge.UTC().Format(time.RFC3339Nano)
			page.NextEndTime = end.UTC().Format(time.RFC3339Nano)
		} else {
			page.NextStartTime, page.NextEndTime = backwardCursors(since, edge.Add(-time.Nanosecond))
		}
	}
	// Selection, cursors and grouping are computed oldest-first; Render's
	// contract presents a backward page most recent first.
	if !forward {
		slices.Reverse(page.Entries)
	}
	return page, nil
}

// pageCursors computes the Render paging envelope fields shared by REST,
// GraphQL, and MCP. Callers feed nextStartTime/nextEndTime back as
// startTime/endTime to fetch the next page.
//
// Boundary rule (start and end are inclusive on the pod-log path; Loki's
// query_range end is exclusive — both stay correct with the adjustments
// below):
//
//   - backward (default): nextStartTime = query start, nextEndTime = one
//     nanosecond before the page's oldest timestamp — so an inclusive end
//     does not re-include the boundary group. capToLimit keeps a shared-
//     timestamp group whole first, so every sibling at that instant is
//     already on this page.
//   - forward: nextStartTime = one nanosecond past the page's newest
//     timestamp, nextEndTime = query end — so an inclusive start does not
//     repeat the newest line (same whole-group guarantee from capToLimit).
func pageCursors(entries []LogEntry, since, end time.Time, direction string) (nextStart, nextEnd string) {
	since, end = resolveCursorWindow(since, end)
	if len(entries) == 0 {
		// Second precision matches Render's empty-page cursors and keeps two
		// identical empty reads byte-identical within the same second.
		return since.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)
	}
	oldest, newest := entries[0].Timestamp, entries[len(entries)-1].Timestamp
	if direction == DirectionForward {
		return advancePast(newest), end.UTC().Format(time.RFC3339Nano)
	}
	t, err := time.Parse(time.RFC3339Nano, oldest)
	if err != nil {
		return since.UTC().Format(time.RFC3339Nano), retreatBefore(oldest)
	}
	return backwardCursors(since, t.Add(-time.Nanosecond))
}

// backwardCursors is the next backward window [since, before]. A source that
// ignores an omitted start (pod logs) can return lines older than the
// defaulted one; that window then holds nothing, but must not be inverted,
// which the next request would refuse (w8/125).
func backwardCursors(since, before time.Time) (string, string) {
	return earlier(since, before).UTC().Format(time.RFC3339Nano), before.UTC().Format(time.RFC3339Nano)
}

// resolveCursorWindow fills the read's defaults so REQUIRED cursors are never
// empty when the caller omitted a bound. Render's surfaces always arrive with
// a start, their last seven days (renderWindow, w6/350); a page read without
// one reads back lokiLookback, so the cursors name that same window. Cursors that
// named a shorter window than the read put a backward page's next start after
// its next end once its lines were older than it (w8/125).
func resolveCursorWindow(since, end time.Time) (time.Time, time.Time) {
	now := time.Now().UTC()
	if end.IsZero() {
		end = now
	}
	if since.IsZero() {
		since = earlier(end, now).Add(-lokiLookback)
	}
	return since, end
}

// advancePast returns an RFC3339Nano instant one nanosecond after stamp, so a
// forward page's inclusive startTime does not re-include the previous page's
// newest line. An unparseable stamp is returned unchanged (the next query's
// own validation will surface it).
func advancePast(stamp string) string {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return stamp
	}
	return t.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano)
}

// retreatBefore returns an RFC3339Nano instant one nanosecond before stamp, so
// a backward page's inclusive endTime does not re-include the previous page's
// oldest line (and its shared-timestamp siblings, already delivered).
func retreatBefore(stamp string) string {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return stamp
	}
	return t.Add(-time.Nanosecond).UTC().Format(time.RFC3339Nano)
}
