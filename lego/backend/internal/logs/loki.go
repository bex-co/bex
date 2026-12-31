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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/time/rate"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// loki.go is the durable-history backend: a LogHistorySource backed by Loki's
// query_range API (docs/ADR010-observability.md). The domain depends only on the
// injected LogHistorySource; the transport here is thin and the tricky parts —
// the LogQL builder and the stream-response parser — are pure and unit-tested,
// exactly like metrics' Prometheus source. Loki owns metrics? no: Prometheus
// owns metrics, Loki owns logs — this is the logs sibling of NewPrometheus*.

// lokiLookback is the default lower time bound for a store query that carries
// none: the point of durable history is a real window, so an unbounded "recent
// logs" read still reaches back across restarts. It is the shortest plan
// window, so a bare query never reaches past any workspace's retention floor
// (w9/m389). Render's logs surfaces never get here without a start: they
// read the last seven days, as Render's live API does (renderWindow, w6/350).
// What still does is bex's own reads with no Render counterpart, such as
// Service.Logs' tail and the per-datastore log endpoints.
var lokiLookback = core.ShortestLogRetention()

// NewLokiSource returns the production LogHistorySource, backed by a Loki
// query_range over the streams the log-shipper DaemonSet labels with
// namespace/app/container (deploy/gitops/base/loki.yaml). base is BEX_LOKI_URL;
// hc nil => core.UpstreamClient (bounded, codex round-8 #10 — mirrors
// NewPrometheusRequestSource).
func NewLokiSource(base string, hc *http.Client) LogHistorySource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, namespace string, q LogQuery) ([]LogEntry, error) {
		q.Search = normalizeLogText(q.Search)
		start, end := lokiRange(q, time.Now())
		// A start after now with no end names a window that has not begun: it
		// holds no lines yet, and Loki would refuse the inverted range (w8/120).
		if start.After(end) {
			return nil, nil
		}
		// A local text search reads raw pages and matches in Go, so each request
		// asks for a scan page of raw lines rather than the caller's page of matches.
		pageQ := q
		pageQ.Limit = lokiFetchLimit(q)
		// A clamped end is not the caller's, so it stays exclusive (lokiEndParam).
		if q.localTextSearch() && !q.End.IsZero() && end.Equal(q.End) {
			// Its coverage edges are Loki-exclusive ends, so the caller's inclusive
			// End is applied once, here, rather than re-bumped whenever an edge
			// lands on it (which could re-read the same full page forever).
			end = end.Add(time.Nanosecond)
			pageQ.End = time.Time{}
		}
		reader := lokiReader{
			hc: hc, base: base, pageQ: pageQ,
			query: lokiQueryFor(namespace, q),
		}
		entries, err := scanLokiWindow(ctx, q, start, end, lokiScansLines(q), lokiScanBudget, reader.fetch)
		if errors.Is(err, errLogSearchTimeout) {
			return nil, lokiOutOfTime(ctx, hc, base, namespace, q, start, end)
		}
		return entries, err
	}
}

// A line-filtered history read (text, path, or host) reads every line in the
// window (Loki applies path/host; text is matched in Go over raw pages Loki
// prefilters), so a search with few or no matches over a week of a busy
// service outlasts the HTTP write deadline and reaches the browser as an edge
// 502 (w4/m140). Such reads are scanned in slices from the end the direction
// keeps (newest-first by default), each twice the last, so the common case (the
// newest hour already holds a page) costs one request. A scan stops at
// lokiScanBudget and returns what it covered, and the adapters page on from
// there. Label-only reads stop at `limit` inside Loki and stay one request.
const (
	lokiFirstSlice = time.Hour
	// lokiScanBudget is how long one read may spend scanning. It sits well under
	// the GraphQL execution budget (api.gqlExecTimeout) and the server's
	// WriteTimeout, so the answer (partial or whole) is always written.
	lokiScanBudget = 18 * time.Second
	// lokiScanMargin is kept back from a caller deadline for serializing the
	// page, or for asking whether the store answers at all (lokiOutOfTime).
	lokiScanMargin = 2 * time.Second
	// lokiAliveBudget is how long the store has to answer lokiOutOfTime's read.
	lokiAliveBudget = 2 * time.Second
	// lokiAliveMargin is kept back from a caller deadline for writing the error.
	lokiAliveMargin = time.Second
)

// lokiDeadline is budget from now, or margin before ctx's own deadline when
// that is sooner.
func lokiDeadline(ctx context.Context, budget, margin time.Duration) time.Time {
	deadline := time.Now().Add(budget)
	if d, ok := ctx.Deadline(); ok {
		return earlier(deadline, d.Add(-margin))
	}
	return deadline
}

// lokiOutOfTime names why a read of q over [start, end] got nothing inside its
// budget (w4/873). A store that hangs looks the same to that read as one busy
// with a search too large for it, but only the second is mended by narrowing
// the search. So it asks for one line of q's streams, unfiltered, from the
// minute at the end the read began from, where the same ingesters or chunks
// answer. A store that does not answer that either is down
// (errLogHistoryDown); any answer, a refusal included, leaves the timeout.
func lokiOutOfTime(ctx context.Context, hc *http.Client, base, namespace string, q LogQuery, start, end time.Time) error {
	if lokiDirection(q) == DirectionForward {
		end = earlier(end, start.Add(time.Minute))
	} else {
		start = later(start, end.Add(-time.Minute))
	}
	deadline := lokiDeadline(ctx, lokiAliveBudget, lokiAliveMargin)
	if !time.Now().Before(deadline) {
		return errLogSearchTimeout // the caller left no time to ask
	}
	aliveCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	_, err := lokiNewestLines(aliveCtx, hc, base, lokiSelectorFor(namespace, q), q, start, end, 1)
	switch {
	case err == nil:
		return errLogSearchTimeout
	case ctx.Err() != nil:
		return err // the caller went away
	case aliveCtx.Err() != nil:
		return lokiDown(ctx, err)
	case errors.Is(err, errLogHistoryDown):
		return err
	default:
		return errLogSearchTimeout
	}
}

// ScanIncompleteError reports a history read that stopped before covering its
// whole window: its scan ran out of time, or it looked at as many deploys as
// one read may (maxDeployBatches). Entries are every match in the covered part,
// and ScannedTo is where coverage stops. A backward read covered
// [ScannedTo, end] and a forward read covered [start, ScannedTo). The adapters
// turn it into an honest page (hasMore, with the cursor at ScannedTo) rather
// than an error.
type ScanIncompleteError struct {
	Entries   []LogEntry
	ScannedTo time.Time
}

func (e *ScanIncompleteError) Error() string {
	return fmt.Sprintf("log search covered only up to %s before its budget ran out", e.ScannedTo.UTC().Format(time.RFC3339))
}

// inScan reports whether e lies in the part of q's window that a read which
// stopped at edge covered (ScanIncompleteError.ScannedTo). A line with an
// unparseable moment stays, as in keep.
func (q LogQuery) inScan(e LogEntry, edge time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	return err != nil || at.Before(edge) == (q.Direction == DirectionForward)
}

// scannedTo is q over the part of its window that a read which stopped at edge
// covered.
func (q LogQuery) scannedTo(edge time.Time) LogQuery {
	if q.Direction == DirectionForward {
		q.End = edge.Add(-time.Nanosecond)
	} else {
		q.Since = edge
	}
	return q
}

// lokiScansLines reports whether q carries a line filter, which can only be
// answered by reading every line in the window.
func lokiScansLines(q LogQuery) bool {
	return len(q.Search) > 0 || len(q.Path) > 0 || len(q.Host) > 0 || lokiRequestLabelStages(q) != ""
}

// lokiTextScanPage is how many raw lines one request of a local text search
// reads (w4/m189, w8/m58). Loki cannot match the displayed text — an escape
// inside the needle breaks a raw substring — and its raw case-insensitive regexp
// simplifier is not a safe Unicode superset, so text searches read raw pages and
// match in Go; Loki drops only the lines that cannot match (lokiTextPrefilter,
// w5/m520), and a raw page holds the rest. A page larger than Render's 100-line
// cap keeps a week's scan to fewer round trips; it stays under Loki's default
// max_entries_limit_per_query (5000).
const lokiTextScanPage = 1000

// lokiFetchLimit is the line cap of one query_range request: the caller's page
// of matches, or a raw scan page for a local text search.
func lokiFetchLimit(q LogQuery) int64 {
	if q.localTextSearch() {
		return lokiTextScanPage
	}
	return lokiLimit(q)
}

// scanLokiWindow walks [start, end] until q's limit is filled, the window is
// covered, or budget is spent. sliced reads it in growing slices from the
// direction's end; otherwise it is one request under the same budget. fetch
// reads one slice.
func scanLokiWindow(
	ctx context.Context,
	q LogQuery,
	start, end time.Time,
	sliced bool,
	budget time.Duration,
	fetch func(ctx context.Context, from, to time.Time) ([]LogEntry, error),
) ([]LogEntry, error) {
	scanCtx, cancel := context.WithDeadline(ctx, lokiDeadline(ctx, budget, lokiScanMargin))
	defer cancel()

	forward := lokiDirection(q) == DirectionForward
	limit := lokiLimit(q)
	local := q.localTextSearch()
	var out []LogEntry
	seen := map[string]struct{}{}
	covered := end // backward: [covered, end] is done; forward: [start, covered)
	if forward {
		covered = start
	}
	initial := covered
	slice := lokiFirstSlice
	if !sliced {
		slice = end.Sub(start)
	}
	// busy: the scan is in lines too dense for a slice to fit a raw page, so it
	// reads one split bucket at a time, which Loki answers exactly in one
	// request. A slice across a cut there would come back full and be read
	// again (w5/m503). It starts at a full raw page and ends at a whole bucket
	// that held under half a raw page, where slices grow again.
	busy := false
	for {
		from, to := covered.Add(-slice), covered
		if forward {
			from, to = covered, covered.Add(slice)
		}
		if busy && forward {
			to = earlier(to, splitBucketStart(from).Add(lokiSplitBucket))
		} else if busy {
			from = later(from, splitBucketStart(to.Add(-time.Nanosecond)))
		}
		if from.Before(start) {
			from = start
		}
		if to.After(end) {
			to = end
		}
		wholeBucket := busy && to.Sub(from) == lokiSplitBucket
		page, err := fetch(scanCtx, from, to)
		if err != nil {
			if ctx.Err() != nil || scanCtx.Err() == nil {
				return nil, err // the caller went away, or Loki itself failed
			}
			// Our own budget ran out mid-slice: report what is covered, or, if
			// not even the first slice finished, a named timeout.
			if covered.Equal(initial) {
				return nil, errLogSearchTimeout
			}
			return nil, &ScanIncompleteError{Entries: q.capToLimit(sortedEntries(out)), ScannedTo: covered}
		}
		next, raw, saturated := from, len(page), false
		if forward {
			next = to
		}
		if local {
			page, next, saturated = textScanPage(q, page, forward, next)
		}
		// Adjacent slices share a boundary instant; a line exactly on it may come
		// back from both, and must count once.
		for _, e := range page {
			key := logEntryKey(e)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, e)
		}
		covered = next
		done := int64(len(out)) >= limit || (forward && !covered.Before(end)) || (!forward && !covered.After(start))
		if done {
			return q.capToLimit(sortedEntries(out)), nil
		}
		if scanCtx.Err() != nil {
			return nil, &ScanIncompleteError{Entries: q.capToLimit(sortedEntries(out)), ScannedTo: covered}
		}
		busy = saturated || (busy && !(wholeBucket && 2*raw <= lokiTextScanPage))
		if !busy {
			slice *= 2
		}
	}
}

// textScanPage turns one raw page of a local text search (raw or display
// mode) into its matches and the coverage edge the page proves (w4/m189,
// w8/m58); next is the edge of a fully read slice. Coverage advances by raw
// lines actually read, never by matches: when Loki filled the raw page (saturated), the slice was only read
// back to the page's far timestamp t. That instant's group may have been cut
// by Loki's limit, so its lines are dropped and re-read whole by the next
// request — a backward edge of t+1ns (Loki's end is exclusive), a forward edge
// of t (its start is inclusive). A page that is one single instant cannot
// progress that way; it is kept as read, and the edge moves just past t.
func textScanPage(q LogQuery, page []LogEntry, forward bool, next time.Time) (matches []LogEntry, edge time.Time, saturated bool) {
	edge = next
	if int64(len(page)) >= lokiTextScanPage {
		saturated = true
		far := page[0] // backward: the oldest line read
		if forward {
			far = page[len(page)-1] // forward: the newest line read
		}
		near := page[len(page)-1].Timestamp
		if forward {
			near = page[0].Timestamp
		}
		t, _ := time.Parse(time.RFC3339Nano, far.Timestamp) // parseLokiStreams formatted it
		cut := far.Timestamp != near
		if cut {
			page = slices.DeleteFunc(page, func(e LogEntry) bool { return e.Timestamp == far.Timestamp })
		}
		// Backward re-reads t (edge t+1ns) unless the page is all t; forward
		// re-reads t (edge t) unless the page is all t.
		if cut == forward {
			edge = t
		} else {
			edge = t.Add(time.Nanosecond)
		}
	}
	for _, e := range page {
		if q.matchesText(e.Message) {
			matches = append(matches, e)
		}
	}
	return matches, edge, saturated
}

// errLogSearchTimeout is the answer when even the first slice of a search cannot
// finish inside the budget though the store answers (lokiOutOfTime): nothing
// honest can be paged, so the caller is told to narrow the search (a 503 on
// REST, a QUERY_TIMEOUT-coded error on GraphQL).
var errLogSearchTimeout = core.NewUnavailableError(core.CodeQueryTimeout,
	"log search timed out before it covered any of the time range; narrow the range or search a more specific term", nil)

// errLogHistoryDown is every history read's answer while the log store cannot be
// read. No read falls back to the pods' own buffers (PodLogs): they lack the
// lines from before a restart, those of replaced pods and every request line,
// and a page has no field that says so. The code is ErrLogsUnavailable's,
// Render's own `logs_unavailable`, not ErrLogStoreUnavailable's, which tells
// the reader this deployment has no store.
var errLogHistoryDown = core.NewUnavailableError("LOGS_UNAVAILABLE",
	"log history is temporarily unavailable; try again in a few minutes", nil)

func sortedEntries(entries []LogEntry) []LogEntry {
	sort.SliceStable(entries, func(i, j int) bool { return core.TimestampLess(entries[i].Timestamp, entries[j].Timestamp) })
	return entries
}

// NewLokiLabelValuesSource returns the production LogLabelValuesSource, backed by
// Loki's /label/<name>/values API scoped to the query's stream selector — so the
// values a caller discovers are only ever those of the App they asked about
// (tenancy: an unscoped label-values call would enumerate every tenant's pods).
// That API takes a stream selector and no line pipeline, so a query with a
// line filter (text, path or host) is answered from the lines matching it
// instead, as Render's "in the logs matching the provided filters" says
// (lokiLineValues, w4/m883). `path` and `host`, a request line's fields, are
// read from a sample of the request lines (lokiRequestFieldValues), and
// `statusCode`'s listed values are kept to those a line in the window carries
// (lokiValuesInWindow).
func NewLokiLabelValuesSource(base string, hc *http.Client) LogLabelValuesSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	history := NewLokiSource(base, hc)
	return func(ctx context.Context, namespace, label string, q LogQuery) ([]string, error) {
		return lokiLabelValues(ctx, hc, base, history, namespace, label, q, time.Now())
	}
}

// lokiLabelValues is NewLokiLabelValuesSource's answer when the clock reads
// now. It has a history read's budget: lokiLineValues' own read keeps it, and
// lokiStoredValues is held to it here.
func lokiLabelValues(ctx context.Context, hc *http.Client, base string, history LogHistorySource, namespace, label string, q LogQuery, now time.Time) ([]string, error) {
	start, end := lokiRange(q, now)
	if start.After(end) {
		return nil, nil
	}
	if _, field := requestFields[label]; lokiScansLines(q) && (!field || len(q.Search) > 0) {
		return lokiLineValues(ctx, history, namespace, label, q)
	}
	readCtx, cancel := context.WithDeadline(ctx, lokiDeadline(ctx, lokiScanBudget, lokiScanMargin))
	defer cancel()
	values, err := lokiStoredValues(readCtx, hc, base, namespace, label, q, start, end, now)
	if err != nil && readCtx.Err() != nil && ctx.Err() == nil {
		return nil, lokiOutOfTime(ctx, hc, base, namespace, q, start, end)
	}
	return values, err
}

// lokiStoredValues are label's values over [start, end] as the store lists
// them, or, for a request line's field, as its newest lines hold them.
func lokiStoredValues(ctx context.Context, hc *http.Client, base, namespace, label string, q LogQuery, start, end, now time.Time) ([]string, error) {
	if field, ok := requestFields[label]; ok {
		return lokiRequestFieldValues(ctx, hc, base, namespace, field, q, start, end)
	}
	if q.dayRead {
		return lokiDayValues(ctx, hc, base, namespace, label, q, start, end, now)
	}
	listed, err := lokiListedValues(ctx, hc, base, namespace, label, q, start, end)
	if err != nil || label != LabelStatusCode {
		return listed, err
	}
	found, err := lokiValuesInWindow(ctx, hc, base, namespace, label, q, start, end, listed)
	if err != nil {
		return nil, err
	}
	return lokiExactStatuses(ctx, hc, base, namespace, q, start, end, found)
}

// lokiListedValues is what Loki's label-values API lists under label for q's
// streams over [start, end].
func lokiListedValues(ctx context.Context, hc *http.Client, base, namespace, label string, q LogQuery, start, end time.Time) ([]string, error) {
	u := fmt.Sprintf("%s/loki/api/v1/label/%s/values?%s", base, url.PathEscape(lokiLabelFor(label)), url.Values{
		"query": {lokiSelectorFor(namespace, q)},
		"start": {strconv.FormatInt(start.UnixNano(), 10)},
		"end":   {lokiEndParam(q, end)},
	}.Encode())
	var lv lokiLabelValuesResponse
	if err := lokiGet(ctx, hc, u, &lv); err != nil {
		return nil, err
	}
	if lv.Status != "" && lv.Status != "success" {
		return nil, fmt.Errorf("loki status %q", lv.Status)
	}
	return lv.Data, nil
}

// maxConcurrentValueChecks bounds how many of one discovery's values
// lokiValuesInWindow checks at once.
const maxConcurrentValueChecks = 4

// lokiValuesInWindow is the values of listed that a line of q in [start, end]
// carries under label, in listed's order. Loki's label-values API answers from
// its index, which lists every stream of the 24-hour periods the window
// touches, and from its ingesters, which list every stream they hold, so a
// one-minute window with no line is offered its day's codes. Render's
// statusCode reads the window's lines (w6/372): each listed value is kept when
// a read of the window narrowed to it finds one line. On production's busiest
// service over a week (2026-12-24) the checks read 375 KB for 13 codes, where
// a `count_over_time` metric query scanned all 1.7 GB of the week's request
// lines, and a sample of the newest lines, as path and host read, found 4.
func lokiValuesInWindow(ctx context.Context, hc *http.Client, base, namespace, label string, q LogQuery, start, end time.Time, listed []string) ([]string, error) {
	selector := strings.TrimSuffix(lokiSelectorFor(namespace, q), "}")
	found := make([]bool, len(listed))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrentValueChecks)
	for i, v := range listed {
		g.Go(func() error {
			lr, err := lokiNewestLines(gctx, hc, base, fmt.Sprintf("%s, %s=%q}", selector, lokiLabelFor(label), v), q, start, end, 1)
			for _, st := range lr.Data.Result {
				if len(st.Values) > 0 {
					found[i] = true
				}
			}
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	var out []string
	for i, v := range listed {
		if found[i] {
			out = append(out, v)
		}
	}
	return out, nil
}

// lokiLineMillis is the label a first-lines read (NewLokiFirstLinesSource)
// gives each line its instant in, to unwrap.
const lokiLineMillis = "bex_line_ms"

// NewLokiFirstLinesSource returns the production LogFirstLinesSource: one
// instant metric query, the earliest of each pod's line instants in the
// window, `min_over_time(<q's read> | label_format bex_line_ms=<the line's
// Unix milliseconds> | unwrap bex_line_ms [<window>]) by (pod)`. Loki's
// instant read of a range [R] at T covers (T-R, T], R in whole milliseconds,
// so the read reaches from the window's start to less than a millisecond
// past its end: a UTC day's read covers exactly that day. An instant comes
// to the millisecond. It scans every line of the pods it names in the
// window, which a cron run's lines keep small.
func NewLokiFirstLinesSource(base string, hc *http.Client) LogFirstLinesSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, namespace string, q LogQuery) (map[string]time.Time, error) {
		start, end := lokiRange(q, time.Now())
		if start.After(end) {
			return nil, nil
		}
		pod := lokiLabelFor(LabelInstance)
		span := (end.Sub(start) + time.Millisecond) / time.Millisecond * time.Millisecond
		query := fmt.Sprintf("min_over_time(%s | label_format %s=`{{ __timestamp__ | unixEpochMillis }}` | unwrap %[2]s [%dms]) by (%s)",
			lokiQueryFor(namespace, q), lokiLineMillis, span.Milliseconds(), pod)
		u := fmt.Sprintf("%s/loki/api/v1/query?%s", base, url.Values{
			"query": {query},
			"time":  {strconv.FormatInt(start.Add(span-time.Nanosecond).UnixNano(), 10)},
		}.Encode())
		var vr lokiVectorResponse
		if err := lokiGet(ctx, hc, u, &vr); err != nil {
			return nil, err
		}
		if vr.Status != "success" || vr.Data.ResultType != "vector" {
			return nil, fmt.Errorf("loki status %q, result type %q", vr.Status, vr.Data.ResultType)
		}
		out := make(map[string]time.Time, len(vr.Data.Result))
		for _, s := range vr.Data.Result {
			v, _ := s.Value[1].(string)
			ms, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return nil, fmt.Errorf("loki: sample value %q: %w", v, err)
			}
			out[s.Metric[pod]] = time.UnixMilli(int64(ms)).UTC()
		}
		return out, nil
	}
}

// lokiVectorResponse is the shape of Loki's answer to an instant metric
// query: a sample, `[<seconds>, "<value>"]`, for each series.
type lokiVectorResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// lokiIngesterWindow is Loki's query_ingesters_within, its default of 3 hours,
// which deploy/gitops/base/loki.yaml keeps (production's /config, read
// 2026-12-24): a label read ending within it of now is answered by the
// ingesters as well as the store. An ingester lists every stream it holds,
// whatever the read's window (the pinned Loki 3.6.7 listed a pod pushed 10
// minutes before for a window that ended an hour before it, w6/m1162).
const lokiIngesterWindow = 3 * time.Hour

// lokiDayValues is a day-ordered discovery's read of one UTC day (dayRead):
// the values of the streams with a line on that day. Loki lists them from the
// day's index, which lists the day's every stream whatever part of the day a
// read covers (its period is 24 hours), and, for a read ending within
// lokiIngesterWindow of now, from its ingesters too, which list every stream
// they hold. Those are today's streams as well as the day's own that no index
// lists yet: a stream is indexed only once its first chunk is flushed, up to
// max_chunk_age (Loki's default 2 hours) after its first line. So a day that
// is over and whose read reaches that window, yesterday until 03:00 UTC, is
// read from the index alone up to the window's edge, and whole; a value only
// the whole read lists is kept when a line on the day carries it
// (lokiValuesInWindow). Today's read, and a read that ends before the window,
// list as Loki does.
func lokiDayValues(ctx context.Context, hc *http.Client, base, namespace, label string, q LogQuery, start, end, now time.Time) ([]string, error) {
	cut := now.Add(-lokiIngesterWindow)
	if utcDay(start).Add(dayLength).After(now) || !end.After(cut) {
		return lokiListedValues(ctx, hc, base, namespace, label, q, start, end)
	}
	var listed, indexed []string
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		listed, err = lokiListedValues(gctx, hc, base, namespace, label, q, start, end)
		return err
	})
	if cut.After(start) {
		g.Go(func() (err error) {
			indexed, err = lokiListedValues(gctx, hc, base, namespace, label, q, start, cut)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	inIndex := make(map[string]bool, len(indexed))
	for _, v := range indexed {
		inIndex[v] = true
	}
	kept, err := lokiValuesInWindow(ctx, hc, base, namespace, label, q, start, end, slices.DeleteFunc(listed, func(v string) bool { return inIndex[v] }))
	if err != nil {
		return nil, err
	}
	values := append(indexed, kept...)
	slices.Sort(values)
	return values, nil
}

// lokiGet performs a Loki GET and decodes the JSON body into out. Shared by the
// query_range and label-values sources so both surface an unreachable or unhappy
// Loki as an error instead of an empty page.
func lokiGet(ctx context.Context, hc *http.Client, u string, out any) error {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		return lokiDown(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("loki: status %d", resp.StatusCode)
		if resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests {
			return lokiDown(ctx, err)
		}
		// Any other status refuses the query bex-api built: a bug here, which
		// waiting does not mend.
		return err
	}
	if err := core.DecodeUpstreamJSON(resp.Body, out); err != nil {
		var broken net.Error
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &broken) {
			return lokiDown(ctx, err) // the connection was lost mid-answer
		}
		return fmt.Errorf("decode loki response: %w", err)
	}
	return nil
}

// lokiDownLog bounds the outage's log lines: every open tail polls the store.
var lokiDownLog = rate.Sometimes{Interval: 10 * time.Second}

// lokiDown answers errLogHistoryDown for a store that could not be read, and
// logs why. A read its own ctx ended keeps that error: the caller left, or the
// read's budget ran out (lokiOutOfTime then says why).
func lokiDown(ctx context.Context, cause error) error {
	if ctx.Err() != nil {
		return cause
	}
	var request *url.Error
	if errors.As(cause, &request) {
		cause = request.Err // without the URL, which holds the caller's search
	}
	lokiDownLog.Do(func() { log.Printf("logs: the log store cannot be read: %v", cause) })
	return errLogHistoryDown
}

// lokiLabelFor translates a domain label name (DiscoverableLabels — Render's
// vocabulary) into the stream label this store actually carries. Only the two that
// differ need a case; the rest are the same word. Validation is the service's
// (LogLabelValues rejects an unknown label), and `host` and `path` never reach
// here: they are read from request lines (requestFields), not stream labels.
// Keeping the mapping here is what lets a different store back the same
// domain verb.
func lokiLabelFor(label string) string {
	switch label {
	case LabelStatusCode:
		return "status"
	case LabelInstance:
		return "pod"
	default:
		return label
	}
}

// lokiRange resolves the [start, end] window for a query: an absent bound
// defaults (end=now, start=lokiLookback before end). A caller's end later than
// lokiFutureGrace past now reads only that far: no line is stamped later, and
// sending a far-future end made Loki refuse the window as too long or walk
// weeks of empty future (w8/123). A start before the workspace plan's
// retention floor is clamped to it, never refused (w9/m389). now is passed in
// so the source stays testable.
//
// Both bounds come back on the wall clock alone (Round(0)), the clock Loki
// reads: bounds taken from two time.Now() calls would subtract and compare on
// the monotonic clock, and a skew between the clocks moved the store start
// sent off the start the read resolved (w22/173).
func lokiRange(q LogQuery, now time.Time) (start, end time.Time) {
	end = now
	if !q.End.IsZero() {
		end = earlier(q.End, now.Add(lokiFutureGrace))
	}
	start = q.Since
	if start.IsZero() {
		start = end.Add(-lokiLookback)
	}
	// Nothing an App owns predates it (w8/m124), nothing older than the
	// plan keeps is read (w9/m389), and nothing before BEX_MAX_QUERY_HOURS's
	// floor (capFloor). Each only ever narrows.
	start = later(start, later(q.notBefore, later(q.retentionFloor, q.capFloor)))
	return start.Round(0), end.Round(0)
}

// lokiFutureGrace is how far past the API's clock a read still reaches: a
// node whose clock runs ahead stamps lines that far in the future, and Loki
// accepts them up to its default 10-minute creation grace period.
const lokiFutureGrace = 10 * time.Minute

// earlier is the earlier of two instants: a read never reaches past the
// instants that can hold a line (w8/120, w8/123).
func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// lokiEndParam is the `end` sent to Loki for a request whose upper bound is to.
// Loki's query_range and label-values `end` are exclusive, but a caller's End
// is inclusive: the pod-log path keeps a line stamped exactly End, and the CLI
// documents --end as "at or before". So when to is the caller-supplied End it
// goes out one nanosecond later and both sources return the line at End
// (w8/043). Interior slice boundaries and the defaulted end=now stay as they
// are, and the paging cursors already sit strictly before their boundary
// (pageCursors), so pages still neither repeat nor skip a line.
func lokiEndParam(q LogQuery, to time.Time) string {
	return strconv.FormatInt(lokiEnd(q, to).UnixNano(), 10)
}

// lokiEnd is the exclusive end lokiEndParam sends, as an instant.
func lokiEnd(q LogQuery, to time.Time) time.Time {
	if !q.End.IsZero() && to.Equal(q.End) {
		return to.Add(time.Nanosecond)
	}
	return to
}

// lokiLimit is the query_range line cap. q.Limit is already clamped to Render's
// paging range by normalized(); Logs passes an unnormalized tail, so guard the
// zero/negative case to a sane default rather than asking Loki for everything.
func lokiLimit(q LogQuery) int64 {
	if q.Limit <= 0 {
		return defaultLogTail
	}
	return q.Limit
}

// lokiDirection maps the query's direction onto Loki's. Backward (Render's
// default) has Loki return the newest lines in the window, forward the oldest;
// parseLokiStreams re-sorts either way, so the slice is always oldest-first.
func lokiDirection(q LogQuery) string {
	if q.Direction == DirectionForward {
		return DirectionForward
	}
	return DirectionBackward
}

// lokiSelectorFor builds the LogQL *stream selector* — the `{...}` half — for a
// query: the App's namespace/name, the streams its `type` asks for, and every
// structured filter that is a stream label (level, instance, method, statusCode).
// This is what scopes a read (and a label-values discovery) to one App: a caller
// can never widen it to another tenant's streams, because App and namespace are
// always equality matchers on values the service resolved, not the caller.
//
// Every interpolated value goes through %q (Go/LogQL double-quoted escaping), so
// a service name or filter value can never break out of a matcher and inject a
// selector or a line filter — the label-injection guard, covered in tests.
func lokiSelectorFor(namespace string, q LogQuery) string {
	matchers := []string{fmt.Sprintf("namespace=%q", namespace)}
	switch {
	case len(q.sandboxes) > 0:
		// A sandbox group read (w1/m757): the resolved sandboxes' streams of
		// the workspace's sandbox namespace, by their exact ids. The type
		// keeps agent-session streams out, which carry no sandbox label.
		matchers = append(matchers, fmt.Sprintf("type=%q", LogTypeSandbox), fmt.Sprintf("%s=~%q", LabelSandbox, exactValuesPattern(q.sandboxes)))
	case q.databaseCluster != "":
		// A read replica's own id reads its own cluster alone (w6/m1158).
		matchers = append(matchers, fmt.Sprintf("database=%q", q.databaseCluster))
	case q.Database != "":
		// The shipper labels a Postgres's lines with its CNPG cluster: the
		// primary's, named after the Database, or a read replica's own
		// (appv1alpha1.ReadReplicaClusterName, w6/m467).
		matchers = append(matchers, fmt.Sprintf("database=~%q", appv1alpha1.DatabaseClustersPattern(q.Database)))
	case q.KeyValue != "":
		matchers = append(matchers, fmt.Sprintf("keyvalue=%q", q.KeyValue))
	default:
		matchers = append(matchers, fmt.Sprintf("app=%q", q.App))
		// Its own id's streams, or the unlabeled ones shipped before streams
		// carried app_id (w8/m124); notBefore keeps those to this incarnation.
		// A one-off job's are its id's alone (w6/m998).
		switch {
		case q.job:
			matchers = append(matchers, fmt.Sprintf("app_id=%q", q.appID))
		case q.appID != "":
			matchers = append(matchers, fmt.Sprintf("app_id=~%q", regexp.QuoteMeta(q.appID)+"|"))
		}
	}
	if q.Database == "" && q.KeyValue == "" && len(q.sandboxes) == 0 {
		if m := lokiTypeMatcher(q); m != "" {
			matchers = append(matchers, m)
		}
	}
	// The labels the shipper attaches; `path`/`host` are deliberately absent —
	// they are line-only (see the cardinality budget in log-shipper.yaml) and are
	// applied as line filters by lokiQueryFor instead.
	add := func(label string, values []string) {
		if m := labelMatcher(lokiLabelFor(label), values, q.negates(label)); m != "" {
			matchers = append(matchers, m)
		}
	}
	add(LabelLevel, q.storedLevels())
	add(LabelInstance, q.Instance)
	if m := excludeJobsMatcher(q.excludeJobs); m != "" {
		matchers = append(matchers, m)
	}
	if m := includeJobsMatcher(q); m != "" {
		matchers = append(matchers, m)
	}
	for _, f := range lokiRequestLabelFilters(q) {
		if f.matcher != "" {
			matchers = append(matchers, f.matcher)
		}
	}
	return "{" + strings.Join(matchers, ", ") + "}"
}

// excludeJobsMatcher drops the pods of the Jobs a Deploy-scoped read excludes:
// each Job's name plus the controller's dash-free random suffix, mirroring
// LogQuery.excludesPod (w21/m324). A negative matcher, so a pod it cannot name
// is never hidden.
func excludeJobsMatcher(jobs []string) string {
	if len(jobs) == 0 {
		return ""
	}
	return fmt.Sprintf("%s!~%q", lokiLabelFor(LabelInstance), jobPodPattern(jobs))
}

// lokiTypeMatcher selects the streams a query's `type` asks for. App logs are
// identified by the container they came from rather than by the `type` label:
// container="app" holds for streams shipped before the label existed too, so a
// query still finds history the shipper labelled the old way. Request streams —
// Traefik's access log, attributed to the App — carry no container label at all,
// which is what `container=~"app|"` (match "app" OR absent) unions in when the
// caller asks for both. Build streams carry type="build" (w7/m28 — shipped by
// the build_pods pipeline in log-shipper.yaml).
//
// `build` NEVER arrives combined with another type: one selector cannot union
// a type label with the container match, so Service.queryHistory splits such a
// read into a build read and the rest and merges them (w8/m159). w6/m131
// removed the three build-plus-other branches here.
func lokiTypeMatcher(q LogQuery) string {
	if len(q.Types) == 0 {
		// No type filter (an absent `type`; one naming no line never reaches
		// the store, w6/346): the backward-compat union of app + request the
		// default Render client sees. Build is deliberately NOT in this union —
		// it is a distinct source read when asked for (`type=build`), so an
		// untyped read does not widen to it (w6/m131).
		// A plan without HTTP request logs (Hobby, w8/m138 t012) narrows the
		// union to app streams, so omitting `type` cannot bypass the gate.
		if !q.wants(LogTypeRequest) {
			return fmt.Sprintf("container=%q", core.AppContainer)
		}
		return fmt.Sprintf("container=~%q", core.AppContainer+"|")
	}
	switch {
	case q.wants(LogTypeBuild):
		// Alone — validate() rejects build alongside anything else.
		return fmt.Sprintf("type=%q", LogTypeBuild)
	case q.wants(LogTypeApp) && q.wants(LogTypeRequest):
		return fmt.Sprintf("container=~%q", core.AppContainer+"|")
	case q.wants(LogTypeRequest):
		return fmt.Sprintf("type=%q", LogTypeRequest)
	default: // app only
		return fmt.Sprintf("container=%q", core.AppContainer)
	}
}

// lokiQueryFor builds the full LogQL for a query: the stream selector, a text
// search's prefilter, and the request-only line filters (`path`, `host`) parsed
// out of the JSON access line with LogQL's `json` stage — the query-time half
// of the cardinality budget's "unbounded fields stay in the line". The text
// match itself is applied in Go to the lines Loki returns: the prefilter only
// drops lines Go's matcher cannot accept (lokiTextPrefilter), because Loki's
// case-insensitive matching is not a safe Unicode superset of the API's
// literal matching contract.
//
// An app log line has no RequestPath/RequestHost (and typically isn't JSON at all),
// so either filter also narrows the read to request logs, which is exactly Render's
// "filter request logs by their path/host".
// Search must be normalized by the source boundary.
func lokiQueryFor(namespace string, q LogQuery) string {
	return lokiSelectorFor(namespace, q) + lokiPipelineFor(q)
}

// lokiPipelineFor is the stages lokiQueryFor appends to the stream selector: a
// text search's line filter first, where Loki applies it before any parsing,
// then the status and method stages, then the path and host ones.
func lokiPipelineFor(q LogQuery) string {
	pipeline := lokiTextPrefilter(q) + lokiRequestLabelStages(q)
	if len(q.Path) == 0 && len(q.Host) == 0 {
		return pipeline
	}
	return pipeline + lokiRequestFieldStages(q)
}

// lokiRequestFieldStages is one `json` stage extracting only a request line's
// path and host (not the whole line — the access log has ~20 fields), then a
// label filter per field the query filters on.
func lokiRequestFieldStages(q LogQuery) string {
	pipeline := ` | json request_path="RequestPath", request_host="RequestHost"`
	if m := pathLabelMatcher(q.Path, q.negates(LabelPath)); m != "" {
		pipeline += " | " + m
	}
	if m := labelMatcher("request_host", q.Host, q.negates(LabelHost)); m != "" {
		pipeline += " | " + m
	}
	return pipeline
}

// Discovery from lines reads a sample: a path or a host is not a stream label
// (the cardinality budget keeps it in the access line), so Loki's label-values
// API cannot list it (w3/084), and no stream index holds the lines a text,
// path or host filter matches (w4/m883). lokiValuesSample is how many of the
// newest matching lines in the window are read, which stays under Loki's
// default max_entries_limit_per_query (5000). maxSampledValues bounds the
// answer to the sample's most frequent values, so a service whose paths carry
// ids (`/users/123`) lists its common routes rather than a thousand one-off
// ids.
const (
	lokiValuesSample = 1000
	maxSampledValues = 100
)

// requestFields are the labels a request line carries in its access record
// rather than as stream labels, by the field lokiRequestFieldStages extracts.
var requestFields = map[string]string{LabelPath: "request_path", LabelHost: "request_host"}

// lokiRequestFieldQuery is path or host discovery's LogQL: the query's streams
// and its status, method, path and host filters, then the field of every line
// that has one, so the read costs about the field's bytes a line.
func lokiRequestFieldQuery(namespace, field string, q LogQuery) string {
	return lokiSelectorFor(namespace, q) + lokiRequestLabelStages(q) + lokiRequestFieldStages(q) + fmt.Sprintf(` | %s!="" | line_format "{{.%s}}"`, field, field)
}

// lokiRequestFieldValues lists the field's values of the newest
// lokiValuesSample request lines in [start, end] that have one: the
// maxSampledValues seen most often, sorted.
func lokiRequestFieldValues(ctx context.Context, hc *http.Client, base, namespace, field string, q LogQuery, start, end time.Time) ([]string, error) {
	lr, err := lokiNewestLines(ctx, hc, base, lokiRequestFieldQuery(namespace, field, q), q, start, end, lokiValuesSample)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, st := range lr.Data.Result {
		for _, pair := range st.Values {
			if len(pair) == 2 && pair[1] != "" {
				counts[pair[1]]++
			}
		}
	}
	return mostFrequent(counts, maxSampledValues), nil
}

// lokiNewestLines is the newest limit lines of query in [start, end], q's
// inclusive end kept (lokiEndParam), as one query_range answers them.
func lokiNewestLines(ctx context.Context, hc *http.Client, base, query string, q LogQuery, start, end time.Time, limit int) (lokiRangeResponse, error) {
	u := fmt.Sprintf("%s/loki/api/v1/query_range?%s", base, url.Values{
		"query":     {query},
		"start":     {strconv.FormatInt(start.UnixNano(), 10)},
		"end":       {lokiEndParam(q, end)},
		"limit":     {strconv.Itoa(limit)},
		"direction": {DirectionBackward},
	}.Encode())
	var lr lokiRangeResponse
	if err := lokiGet(ctx, hc, u, &lr); err != nil {
		return lokiRangeResponse{}, err
	}
	if lr.Status != "" && lr.Status != "success" {
		return lokiRangeResponse{}, fmt.Errorf("loki status %q", lr.Status)
	}
	return lr, nil
}

// lokiLineValues answers a line-filtered discovery from the lines a /logs read
// of the same query returns (w4/m883): the newest lokiValuesSample of them,
// read by the same history source, so the text, path and host filters match
// here exactly as they do there (Go's text matcher on the rendered message).
// A value is offered when one of those lines carries it under label
// (sampledValues). A scan cut short by its time budget answers from the part
// it covered. A day label's discovery samples through the Service instead
// (sampleValues), which keeps the lines' days.
func lokiLineValues(ctx context.Context, history LogHistorySource, namespace, label string, q LogQuery) ([]string, error) {
	entries, err := sampleLines(ctx, history, namespace, q)
	if err != nil {
		return nil, err
	}
	return valuesOf(sampledValues(entries, label)), nil
}

// sampleLines are the lines a line-filtered discovery of q samples: the
// newest lokiValuesSample a /logs read of q returns, or those a scan cut
// short by its time budget covered.
func sampleLines(ctx context.Context, history LogHistorySource, namespace string, q LogQuery) ([]LogEntry, error) {
	q.Limit, q.Direction = lokiValuesSample, DirectionBackward
	entries, err := history(ctx, namespace, q)
	var partial *ScanIncompleteError
	if errors.As(err, &partial) {
		return partial.Entries, nil
	}
	return entries, err
}

// mostFrequent is the n values counted most often, sorted; of values counted
// equally, the first in order are kept.
func mostFrequent(counts map[string]int, n int) []string {
	values := slices.Collect(maps.Keys(counts))
	slices.SortFunc(values, func(a, b string) int {
		if c := cmp.Compare(counts[b], counts[a]); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	values = values[:min(n, len(values))]
	slices.Sort(values)
	return values
}

// labelMatcher renders one LogQL matcher for a Render filter's value set. Render's
// filters are arrays (OR within a filter) and accept `*` wildcards, so:
//
//	one plain value       => name="v"            (equality — the cheapest matcher)
//	several, or wildcards => name=~"^(a|b.*)$"   (anchored alternation)
//
// Every value is regexp.QuoteMeta'd before `*` is restored as `.*`, so a `.` stays
// a literal dot and no caller-supplied metacharacter (or quote) can escape the
// matcher. A `/…/` value is an RE2 regular expression, matched unanchored as
// Render's are (w8/176; docs/ADR010-observability.md § Log filters); validate()
// has already refused one that does not compile. An empty set matches nothing
// and renders as "" (no matcher at all).
//
// negate renders the complement (w3/m523): `!=` and `!~` with the same value
// pattern. LogQL reads a label a stream or line lacks as "", which neither
// form's pattern matches unless a value is empty, so a negated matcher keeps
// the lines without the label.
func labelMatcher(name string, values []string, negate bool) string {
	return labelMatcherWith(name, values, negate, nil)
}

// normalizePathValue ensures a literal or wildcard path filter value matches
// Traefik's `/`-prefixed RequestPath even when the caller omits the leading
// slash (e.g. Render's `path:api/resource/*/subresource` or `path:api/orders`,
// w6/239). Empty values and values already starting with `/` or `*` (whose `.*`
// already matches a leading `/` and lets `*/sub` match `/sub`) stay as written.
// Callers must check core.FilterExpression on the raw value first so a
// slashless path ending in `/` (like `api/`) is never promoted to a `/regex/`.
func normalizePathValue(v string) string {
	if v == "" || strings.HasPrefix(v, "/") || strings.HasPrefix(v, "*") {
		return v
	}
	return "/" + v
}

// pathLabelMatcher renders the `request_path` LogQL matcher with leading-slash
// normalization for non-regex values (w6/239).
func pathLabelMatcher(values []string, negate bool) string {
	return labelMatcherWith("request_path", values, negate, normalizePathValue)
}

func labelMatcherWith(name string, values []string, negate bool, normalizeLiteral func(string) string) string {
	if len(values) == 0 {
		return ""
	}
	equal, match := "=", "=~"
	if negate {
		equal, match = "!=", "!~"
	}
	if _, regex := core.FilterExpression(values[0]); len(values) == 1 && !regex && !strings.Contains(values[0], "*") {
		v := values[0]
		if normalizeLiteral != nil {
			v = normalizeLiteral(v)
		}
		return fmt.Sprintf("%s%s%q", name, equal, v)
	}
	return fmt.Sprintf("%s%s%q", name, match, labelValuePatternWith(values, normalizeLiteral))
}

// exactValuesPattern matches exactly the values given, never a wildcard or a
// pattern: the form for ids the service resolved.
func exactValuesPattern(values []string) string {
	alts := make([]string, len(values))
	for i, v := range values {
		alts[i] = regexp.QuoteMeta(v)
	}
	return "^(?:" + strings.Join(alts, "|") + ")$"
}

// labelValuePattern gives Loki and pod-log filters the same literal, OR, and
// wildcard semantics. Compile errors must be handled by callers accepting input.
func labelValuePattern(values []string) string {
	return labelValuePatternWith(values, nil)
}

func labelValuePatternWith(values []string, normalizeLiteral func(string) string) string {
	alts := make([]string, 0, len(values))
	for _, v := range values {
		alts = append(alts, labelValueAlternativeWith(v, normalizeLiteral))
	}
	return "^(" + strings.Join(alts, "|") + ")$"
}

// storedLevels maps the query's level filter onto the values its lines store.
// An App line stores Render's own eight names — debug, info, notice, warning,
// error, critical, alert, emergency, the only ones the pinned CLI accepts — so
// each selects its own lines, as on Render (w3/086). A managed Postgres or Key
// Value line still stores its pipeline's four buckets (debug|info|warning|
// error), so there `notice` also selects `info`, and `critical`, `alert` and
// `emergency` select `error` (w8/031). `warning` also matches `warn`, the
// spelling streams stored before w8/031 carry, and `fatal`, which Render does
// not name, selects the `error` lines a fatal line is stored as. On an App or
// a sandbox, `info` also matches `unknown`, what a line with no severity the
// shipper knows was stored as before it read `info` (an App's since w4/838, a
// sandbox's since w4/842); `unknown` itself still selects those lines.
func (q LogQuery) storedLevels() []string {
	if len(q.Level) == 0 {
		return q.Level
	}
	bucketed := q.Database != "" || q.KeyValue != ""
	seen := map[string]bool{}
	var out []string
	add := func(vs ...string) {
		for _, v := range vs {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	for _, v := range q.Level {
		switch lower := strings.ToLower(v); lower {
		case "warning", "warn":
			add("warning", "warn")
		case "fatal":
			add("error", "fatal")
		case "info":
			add(lower)
			if !bucketed {
				add(unknownLevel)
			}
		case "notice":
			if bucketed {
				add("info")
			}
			add(lower)
		case "critical", "alert", "emergency":
			if bucketed {
				add("error")
			}
			add(lower)
		default:
			add(v)
		}
	}
	return out
}

// statusClasses rewrites Render's status-code class shorthand (`2xx`) as the
// wildcard labelMatcher already understands (`2*`) — status codes are three digits,
// so the two describe the same set. It mirrors the metrics feature's `2xx` -> `2..`
// mapping so logs and metrics speak one status vocabulary. Any other value passes
// through untouched.
func statusClasses(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s := strings.TrimSpace(v); len(s) == 3 && s[0] >= '1' && s[0] <= '5' && strings.EqualFold(s[1:], "xx") {
			out = append(out, string(s[0])+"*")
			continue
		}
		out = append(out, v)
	}
	return out
}

// lokiRangeResponse is the subset of Loki's query_range result bex reads: a
// streams matrix, each stream a label set + [ns-timestamp, line] value pairs.
type lokiRangeResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"` // [ ["<unixNanos>", "<line>"], ... ]
		} `json:"result"`
	} `json:"data"`
}

// lokiLabelValuesResponse is Loki's /label/<name>/values shape — the same
// {status, data:[…]} envelope Prometheus uses for its label values.
type lokiLabelValuesResponse struct {
	Status string   `json:"status"`
	Data   []string `json:"data"`
}

// parseLokiStreams flattens Loki's streams into LogEntry values in the pod-log
// path's shape (service/instance/container labels, RFC3339Nano UTC timestamp),
// sorts them oldest-first, and keeps q.Limit from the end the direction asks for —
// identical ordering and capping to QueryLogs' pod-log branch, so the adapters
// can't tell the backends apart. A request line additionally carries the type /
// method / statusCode labels the shipper attached, which is what lets the REST
// adapter render a truthful `type` per line instead of assuming `app`.
// Unparseable timestamps drop the line rather than fail the query. Each message
// passes through canonicalHistoryMessage so a historical container record's
// retained transport terminator matches the live reader's stripped payload, then
// through the live reader's own capLogMessage: an over-cap record would
// otherwise come back whole from history but truncated from live, and render
// twice where the two overlap (w4/256). Text search (raw and display, both
// matched in Go) therefore sees the capped message, as it does on live and the
// pod-log fallback.
func parseLokiStreams(lr lokiRangeResponse, q LogQuery) ([]LogEntry, error) {
	if lr.Status != "" && lr.Status != "success" {
		return nil, fmt.Errorf("loki status %q", lr.Status)
	}
	var out []LogEntry
	for _, st := range lr.Data.Result {
		for _, pair := range st.Values {
			if len(pair) != 2 {
				continue
			}
			ns, err := strconv.ParseInt(pair[0], 10, 64)
			if err != nil {
				continue
			}
			labels := entryLabels(st.Stream, q)
			msg := canonicalHistoryMessage(pair[1], labels[LabelType])
			if labels[LabelType] == LogTypeRequest {
				msg = requestLine(msg, labels)
			}
			out = append(out, LogEntry{
				Timestamp: time.Unix(0, ns).UTC().Format(time.RFC3339Nano),
				Message:   capLogMessage(msg),
				Labels:    labels,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return core.TimestampLess(out[i].Timestamp, out[j].Timestamp) })
	return q.capToLimit(out), nil
}

// accessRecord is what a request line shows of Traefik's JSON access record
// (traefik.values.yaml's allowlist). The record itself stays stored as shipped:
// the path and host filters and the request metrics parse it.
type accessRecord struct {
	Method    string      `json:"RequestMethod"`
	Status    json.Number `json:"DownstreamStatus"`
	Host      string      `json:"RequestHost"`
	Path      string      `json:"RequestPath"`
	Duration  *int64      `json:"Duration"` // nanoseconds
	Bytes     *int64      `json:"DownstreamContentSize"`
	ClientIP  string      `json:"request_True-Client-Ip"` // Traefik logs a header by its canonical name
	UserAgent string      `json:"request_User-Agent"`
	// The edge-minted Rndr-Id (w8/m125), as the request carried it and as
	// the response returned it.
	RequestID  string `json:"request_Rndr-Id"`
	ResponseID string `json:"downstream_Rndr-Id"`
}

// requestLineKeys are the keys of a rendered request line, in order. A text
// term inside one of them can match every rendered line, which the Loki
// prefilter allows for (requestNeedle).
var requestLineKeys = []string{"clientIP", "requestID", "responseTimeMS", "responseBytes", "userAgent"}

// requestLine renders a stored access record as Render's request-log line
// (w4/m325, docs/render-artifacts/request-logs.md): the message is
// `clientIP="…" requestID="…" responseTimeMS=N responseBytes=N userAgent="…"`,
// and the method, status, host, path and level are labels. A field the record
// lacks (a line shipped before the edge logged it) is left out, and the
// response time is truncated to whole milliseconds. labels gains the line's
// own method and status code, host, path, a level from the status's class,
// and requestID, which only GraphQL shows: Render's label vocabulary has no
// requestID. A line that is not an access record, or carries none of the
// message's fields, is returned as stored.
func requestLine(stored string, labels map[string]string) string {
	var r accessRecord
	if json.Unmarshal([]byte(stored), &r) != nil {
		return stored
	}
	id := r.RequestID
	if id == "" {
		id = r.ResponseID
	}
	var b strings.Builder
	field := func(key, value string) {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(key + "=" + value)
	}
	if r.ClientIP != "" {
		field("clientIP", strconv.Quote(r.ClientIP))
	}
	if id != "" {
		field("requestID", strconv.Quote(id))
	}
	if r.Duration != nil {
		field("responseTimeMS", strconv.FormatInt(*r.Duration/int64(time.Millisecond), 10))
	}
	if r.Bytes != nil {
		field("responseBytes", strconv.FormatInt(*r.Bytes, 10))
	}
	if r.UserAgent != "" {
		field("userAgent", strconv.Quote(r.UserAgent))
	}
	// The line's own, where the stream's label stands for several.
	if r.Method != "" {
		labels[LabelMethod] = r.Method
	}
	if r.Status != "" {
		labels[LabelStatusCode] = r.Status.String()
	}
	if r.Host != "" {
		labels[LabelHost] = r.Host
	}
	if r.Path != "" {
		labels[LabelPath] = r.Path
	}
	if id != "" {
		labels[LabelRequestID] = id
	}
	if status := labels[LabelStatusCode]; status != "" && labels[LabelLevel] == "" {
		labels[LabelLevel] = statusLevel(status)
	}
	if b.Len() == 0 {
		return stored
	}
	return b.String()
}

// statusLevel is the level Render gives a request line: error for a 5xx,
// warning for a 4xx, info otherwise.
func statusLevel(status string) string {
	switch status[0] {
	case '5':
		return "error"
	case '4':
		return "warning"
	}
	return "info"
}

// canonicalHistoryMessage strips the single kubelet transport line terminator a
// historical container record retains but the live/fallback reader already
// removed, so one emitted record has one message-byte shape — and therefore one
// derived log id (render.go's logID hashes Message) — across history and live.
// Without this, a cron line stored as "qa-cron-success\n" and streamed as
// "qa-cron-success" keyed as two records and rendered twice on overlap (w4/m96).
//
// The live and fallback pod readers scan with bufio.Scanner (service.go), whose
// ScanLines drops the record's trailing "\n" and a single preceding "\r". A
// record shipped through loki.source.kubernetes KEEPS that "\n" (Alloy's
// parseKubernetesLog returns the timestamp-stripped remainder including the
// LF), so history applies the same drop to match. The tenant pipelines (app
// since w4/m174, postgres and keyvalue since w5/m122) tail the node's CRI files
// instead (loki.source.file + stage.cri, deploy/gitops/base/log-shipper.yaml):
// their records carry no "\n", and the drop removes at most the "\r" ScanLines
// drops too. type=build, file-tailed as well, is left byte-for-byte untouched
// so a framing we have not established is never rewritten.
//
// This mirrors ScanLines exactly and is deliberately NOT a TrimSpace/TrimRight:
// it removes at most one "\n" then one "\r" (LF, CRLF, and ScanLines' EOF dropCR
// for an unterminated final line). Interior bytes, a JSON string's escaped "\n",
// and ordinary trailing spaces all survive, and a blank record stays a blank
// record rather than being dropped.
func canonicalHistoryMessage(msg, logType string) string {
	if logType == LogTypeBuild {
		return msg
	}
	msg = strings.TrimSuffix(msg, "\n")
	return strings.TrimSuffix(msg, "\r")
}

// entryLabels renders a Loki stream's label set in the shape the adapters expect:
// Render's names (service/instance/type/level/method/statusCode) rather than the
// store's (app/pod/status). Labels a stream doesn't carry — no `pod` on a request
// stream, no `method` on an app stream — are simply absent, never faked.
func entryLabels(stream map[string]string, q LogQuery) map[string]string {
	labels := map[string]string{
		"service": labelOr(stream["app"], q.App),
		LabelType: historyType(stream[LabelType]),
	}
	// Absent labels are left absent, never faked: a request line has no pod or
	// container (it came from the edge), an app line no method or statusCode.
	for _, l := range optionalEntryLabels {
		if v := stream[l.loki]; v != "" {
			labels[l.render] = v
		}
	}
	return labels
}

// optionalEntryLabels maps the store's label names onto Render's, for the labels a
// stream may or may not carry. Package-level: parseLokiStreams walks it per line.
var optionalEntryLabels = []struct{ render, loki string }{
	{LabelInstance, "pod"},
	{"container", "container"},
	{LabelLevel, "level"},
	{LabelMethod, "method"},
	{LabelStatusCode, "status"},
	{LabelSandbox, LabelSandbox},
}

// legacyPostgresType is the type the shipper gave a Postgres's lines until
// w6/326, which shipped them as Render labels them, `app`. Loki keeps lines
// stored under it until its retention removes them.
const legacyPostgresType = "postgres"

// historyType is the type a stored stream's lines read as: its own, a
// Postgres's stored under legacyPostgresType as app, and app for a stream
// that carries none.
func historyType(stored string) string {
	if stored == legacyPostgresType {
		return LogTypeApp
	}
	return labelOr(stored, LogTypeApp)
}

// labelOr returns the stream label when present, else a fallback — so an entry
// always carries the render labels even if the shipper dropped one.
func labelOr(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}
