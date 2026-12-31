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

package metrics

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// lokisource.go is the request-log metrics backend: a RequestMetricsSource that
// serves host/path-filtered request time-series from the Traefik access log in
// Loki, the one store that carries a per-request host/path axis (w5/m58).
// Prometheus's Traefik counters have no host/path label, so the request-metrics
// service routes any host/path-filtered read here instead. Loki's metric
// query_range returns the same {resultType:"matrix"} envelope as Prometheus, so
// this reuses queryRangeMatrix/parsePromMatrix; only the LogQL builder is new,
// and it is pure and unit-tested like promQueryFor.

// lokiLatencyNanoDivisor converts the Traefik access log's Duration field
// (nanoseconds) to seconds, matching the Prometheus latency series' unit
// (histogram_quantile over *_seconds_bucket).
const lokiLatencyNanoDivisor = "1000000000"

// NewRecordedRequestMetricsSource returns the production RequestLogMetrics
// source, backed by a LogQL metric query_range over the App's request-log
// streams in Loki at loki (BEX_LOKI_URL); hc nil => core.UpstreamClient. The
// service sends it every http_requests and http_latency read it can serve: a
// host/path filter or a per-host breakdown, and the unfiltered count and
// latency too (w4/m119, w4/605). Any other metric yields no series rather than
// an error. A read the recorded series can answer (recordedQualifies) reads
// the minutes they hold from Prometheus at prom (BEX_PROM_URL), and only the
// rest from Loki (w22/m1206, w22/150). A failed recorded read is read from
// Loki alone. An empty prom reads Loki alone. A read with HostLines is refused
// (errTooManyHostLines) where Loki would scan more lines than that.
func NewRecordedRequestMetricsSource(loki, prom string, hc *http.Client) RequestMetricsSource {
	return newRecordedRequestMetricsSource(loki, prom, hc, nil)
}

// newRecordedRequestMetricsSource reads the recorded series a recorder with
// this scope (RequestLogRecorder.scope) writes.
func newRecordedRequestMetricsSource(loki, prom string, hc *http.Client, scope map[string]string) RequestMetricsSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	loki = strings.TrimRight(loki, "/")
	recorded := newRecordedReader(hc, loki, prom, scope)
	read := func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		reads := lokiRequestReads(req)
		if len(reads) == 0 {
			return []MetricSeries{}, nil
		}
		if prom != "" && recordedQualifies(req) {
			if len(reads) > 1 && !req.readsOwnValues() {
				series, err := recorded.read(ctx, req, reads)
				if err == nil {
					return relabelRequestLogSeries(series), nil
				}
				if errors.Is(err, errTooManyHostLines) {
					return nil, err
				}
				if tooManyLatencyBuckets(req, err) {
					return nil, errTooManyLatencyBuckets
				}
				log.Printf("metrics: recorded request-log %s for %s/%s failed, reading Loki: %v", req.Metric, req.Namespace, req.App, err)
			}
			// Loki alone scans the whole window.
			if err := recorded.withinHostLines(ctx, req, [2]int64{req.Start.UnixNano(), req.End.UnixNano()}); err != nil {
				return nil, err
			}
		}
		series, err := lokiReadAll(ctx, hc, loki, reads, stepSeconds(req.Resolution))
		if tooManyLatencyBuckets(req, err) {
			return nil, errTooManyLatencyBuckets
		}
		if err != nil {
			return nil, err
		}
		return relabelRequestLogSeries(series), nil
	}
	return func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		if brokenDownLabel(req.GroupBy) == "" || req.readsOwnValues() {
			return read(ctx, req)
		}
		return readByOwnValue(ctx, req, hc, loki, read)
	}
}

// errTooManyLatencyBuckets refuses a LatencyBuckets read whose window, step
// and breakdown hold more samples than one answer of a store may.
var errTooManyLatencyBuckets = fmt.Errorf("%w: this window, step and aggregateBy hold too many points for this many quantiles in one read — raise resolutionSeconds, drop aggregateBy or read at most %d quantiles of one resource", core.ErrBadRequest, maxExactQuantiles)

// tooManyLatencyBuckets reports whether err is a LatencyBuckets read past
// Loki's series limit or bex's own bounds on a store's answer. No other
// store is asked again for as much.
func tooManyLatencyBuckets(req RequestMetricsRequest, err error) bool {
	return req.LatencyBuckets && (errors.Is(err, errLokiSeriesLimit) || errors.Is(err, errMatrixTooLarge) || errors.Is(err, core.ErrUpstreamResponseTooLarge))
}

// relabelRequestLogSeries moves the store's `status` group label onto
// Prometheus's `code` vocabulary so a host/path-filtered group-by series
// legends identically to the unfiltered Prometheus one, and a host
// breakdown's extracted request host onto Render's `host`.
func relabelRequestLogSeries(series []MetricSeries) []MetricSeries {
	for i := range series {
		if v, ok := series[i].Labels["status"]; ok {
			delete(series[i].Labels, "status")
			series[i].Labels["code"] = v
		}
		if v, ok := series[i].Labels[lokiLabelRequestHost]; ok {
			delete(series[i].Labels, lokiLabelRequestHost)
			series[i].Labels[groupByHost] = v
		}
	}
	return series
}

// lokiRead is one LogQL metric query_range of a request read: the query and
// its first and last evaluation points, in nanoseconds on the step grid.
type lokiRead struct {
	query    string
	from, to int64
}

// lokiRequestReads plans a request read as the query_range calls that answer
// it (w22/m1176). The points are the step-rounded ones lokiStepBounds names,
// each counting (t-step, t]. The points whose whole bucket lies inside
// [start, end] are read by one query that names no time: its bounds sit on the
// step grid, so a poll a few seconds later sends the same call until the
// window crosses a step, and Loki's results cache answers what it has
// already read. Only the first point's bucket, which reaches back before
// start, and the last one's when end is not on the grid, keep the per-line
// window clip (w4/m175), each read on its own, a step of lines apiece. A
// window with no whole bucket inside it is read clipped, in one call.
func lokiRequestReads(req RequestMetricsRequest) []lokiRead {
	clipped := lokiRequestQueryFor(req, lokiEntryWindow(req.Start, req.End))
	if clipped == "" {
		return nil
	}
	step := stepSeconds(req.Resolution)
	from, to := lokiStepBounds(req.Start, req.End, step)
	stepNs := step * int64(time.Second)
	if stepNs <= 0 || req.Start.IsZero() || req.End.IsZero() {
		return []lokiRead{{clipped, from, to}}
	}
	// lo is the first point whose bucket starts at or after start, hi the
	// last one at or before end.
	lo, hi := from+stepNs, req.End.UnixNano()/stepNs*stepNs
	if lo > hi {
		return []lokiRead{{clipped, from, to}}
	}
	reads := []lokiRead{{clipped, from, from}, {lokiRequestQueryFor(req, ""), lo, hi}}
	if to > hi {
		reads = append(reads, lokiRead{clipped, to, to})
	}
	return reads
}

// lokiReadAll runs a request read's query_range calls at once and joins
// their series by label set. The reads cover disjoint points in time order,
// so each joined series stays oldest-first; the series are ordered by their
// labels, as Loki orders one call's.
func lokiReadAll(ctx context.Context, hc *http.Client, base string, reads []lokiRead, step int64) ([]MetricSeries, error) {
	results := make([][]MetricSeries, len(reads))
	g, gctx := errgroup.WithContext(ctx)
	for i, r := range reads {
		g.Go(func() (err error) {
			results[i], err = lokiQueryRange(gctx, hc, base, r, step)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if len(results) == 1 {
		return results[0], nil
	}
	var out []MetricSeries
	index := map[string]int{}
	for _, series := range results {
		for _, s := range series {
			key := labelSetKey(s.Labels)
			if i, ok := index[key]; ok {
				out[i].Points = append(out[i].Points, s.Points...)
				continue
			}
			index[key] = len(out)
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b MetricSeries) int {
		return strings.Compare(labelSetKey(a.Labels), labelSetKey(b.Labels))
	})
	if out == nil {
		out = []MetricSeries{}
	}
	return out, nil
}

// labelSetKey is a series' labels as one comparable string, sorted by name.
func labelSetKey(labels map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(labels)) {
		b.WriteString(k)
		b.WriteByte(0)
		b.WriteString(labels[k])
		b.WriteByte(0)
	}
	return b.String()
}

// lokiQueryRange runs one LogQL metric query_range. Loki takes nanosecond
// bounds (like NewLokiSource), on the step grid, and a step in seconds; the
// reply is a Prometheus-shaped matrix.
func lokiQueryRange(ctx context.Context, hc *http.Client, base string, r lokiRead, step int64) ([]MetricSeries, error) {
	u := fmt.Sprintf("%s/loki/api/v1/query_range?%s", base, url.Values{
		"query": {r.query},
		"start": {strconv.FormatInt(r.from, 10)},
		"end":   {strconv.FormatInt(r.to, 10)},
		"step":  {strconv.FormatInt(step, 10)},
	}.Encode())
	return queryRangeMatrix(ctx, hc, u, "loki")
}

// lokiStepBounds rounds a read's bounds UP to the step, in nanoseconds (w4/m175).
// Loki's query frontend (align_queries_with_step) floors start and end to the
// step, and each point t counts (t-step, t], so a floored end dropped every
// request after the last boundary. Rounded up, the last point is the bucket
// that contains end and the first the bucket that contains start.
func lokiStepBounds(start, end time.Time, step int64) (int64, int64) {
	stepNs := step * int64(time.Second)
	if stepNs <= 0 {
		return start.UnixNano(), end.UnixNano()
	}
	ceil := func(t time.Time) int64 {
		n := t.UnixNano()
		if r := n % stepNs; r != 0 {
			n += stepNs - r
		}
		return n
	}
	return ceil(start), ceil(end)
}

// lokiRequestQueryFor builds the LogQL metric query for a host/path-filtered
// request read. http_requests uses count_over_time (matched lines per step
// bucket, matching the Prometheus path's sum(increase(...)) so a filter never
// rescales the chart); http_latency uses quantile_over_time over the unwrapped
// Duration field, nanoseconds converted to seconds, or, asked for its
// LatencyBuckets, count_over_time per latency bucket. The [Ns] window is always
// stepSeconds(req.Resolution) — the same step the matrix is sampled at. Every
// interpolated value is %q-escaped, so a service name or filter value can never
// break out of a matcher (the same label-injection guard as logs/loki.go).
// Returns "" for any metric that has no per-request host/path axis (bandwidth)
// — those are rejected upstream anyway.
func lokiRequestSelector(namespace, app string, labels ...string) string {
	return "{" + strings.Join(append([]string{
		fmt.Sprintf("namespace=%q", namespace),
		fmt.Sprintf("app=%q", app),
		fmt.Sprintf("type=%q", "request"),
	}, labels...), ", ") + "}"
}

func lokiRequestQueryFor(req RequestMetricsRequest, entryWindow string) string {
	selector := lokiRequestSelector(req.Namespace, req.App, req.labelMatchers()...)
	window := stepSeconds(req.Resolution)

	switch req.Metric {
	case MetricHTTPLatency:
		pipeline := lokiRequestPipeline(req, true, entryWindow)
		if req.LatencyBuckets {
			by := recordedBucketLabel
			if g := lokiGroupLabel(req.GroupBy); g != "" {
				by += ", " + g
			}
			return fmt.Sprintf("sum by (%s) (count_over_time(%s%s%s [%ds]))", by, selector, pipeline, recordedLatencyStage, window)
		}
		// Aggregate samples inside the quantile, retaining only the requested
		// group. Otherwise every parsed path/stream gets its own percentile and
		// host-only reads can exceed Loki's series limit. The service resolves
		// the default percentile before the read, so a 0 here was asked for:
		// the minimum, as Prometheus's histogram_quantile reads it
		// (w34-routine/547).
		return fmt.Sprintf("quantile_over_time(%s, %s%s | unwrap latency_ns [%ds]) by (%s) / %s",
			strconv.FormatFloat(req.Quantile, 'g', -1, 64), selector, pipeline, window, lokiGroupLabel(req.GroupBy), lokiLatencyNanoDivisor)
	case MetricHTTPRequests:
		// count_over_time: request lines in the step bucket (unit: count).
		inner := fmt.Sprintf("count_over_time(%s%s [%ds])", selector, lokiRequestPipeline(req, false, entryWindow), window)
		if g := lokiGroupLabel(req.GroupBy); g != "" {
			return fmt.Sprintf("sum by (%s) (%s)", g, inner)
		}
		return fmt.Sprintf("sum(%s)", inner)
	default:
		return ""
	}
}

// lokiRequestPipeline renders the LogQL pipeline that extracts the access-log
// fields the read needs, applies the host/path line filters, and ends with
// entryWindow, lokiEntryWindow's clip or "". It extracts only what is read
// (w22/m1176): the numeric Duration field a latency read unwraps, RequestHost
// for a host filter or a per-host breakdown, RequestPath for a path filter.
// A count with neither has no parser stage at all, since status and method
// are stream labels, unless it reads the streams of a label that stands for
// several values (ownValueStages).
func lokiRequestPipeline(req RequestMetricsRequest, latency bool, entryWindow string) string {
	hostFilter := lokiOrFilter(lokiLabelRequestHost, req.Hosts)
	pathFilter := lokiPathFilter(lokiLabelRequestPath, req.Paths)
	var fields []string
	if latency {
		fields = append(fields, `latency_ns="Duration"`)
	}
	if hostFilter != "" || groupsByHost(req.GroupBy) {
		fields = append(fields, lokiLabelRequestHost+`="RequestHost"`)
	}
	if pathFilter != "" {
		fields = append(fields, lokiLabelRequestPath+`="RequestPath"`)
	}
	own, statusFilter, relabel := req.ownValueStages()
	fields = append(fields, own...)
	var p string
	if len(fields) > 0 {
		p = " | json " + strings.Join(fields, ", ")
	}
	for _, f := range []string{statusFilter, hostFilter, pathFilter} {
		if f != "" {
			p += " | " + f
		}
	}
	// Last, so the timestamp templates run only on lines the filters kept.
	return p + relabel + entryWindow
}

// lokiOrFilter renders one label filter: a single value keeps the plain
// equality form byte-for-byte; several values are ORed (Render ORs repeated
// host/path values), and distinct fields stay separate pipeline stages, so
// they AND.
func lokiOrFilter(field string, values []string) string {
	parts := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		parts = append(parts, fmt.Sprintf("%s=%q", field, v))
	}
	return strings.Join(parts, " or ")
}

// lokiPathFilter renders one path label filter supporting `*` glob wildcards
// (w34/m587). A path without `*` keeps exact equality `field="v"` byte-for-byte;
// a path containing `*` compiles to an anchored RE2 regex (`field=~"^...$"`)
// with every literal segment escaped via regexp.QuoteMeta and `%q`-escaped so
// regex metacharacters are literal and LogQL injection is impossible.
func lokiPathFilter(field string, paths []string) string {
	parts := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		p = slashedPath(p)
		if seen[p] {
			continue
		}
		seen[p] = true
		if !strings.Contains(p, "*") {
			parts = append(parts, fmt.Sprintf("%s=%q", field, p))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=~%q", field, wildcardRegex(p)))
	}
	return strings.Join(parts, " or ")
}

// slashedPath is a path filter with the leading `/` it may leave out, since
// Traefik request paths always carry one (as w6/239 does for request logs), so
// `api/*` and `/api/*` are the same filter. One starting with `*` stays.
func slashedPath(p string) string {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "*") {
		return p
	}
	return "/" + p
}

// wildcardRegex turns a `*`-glob pattern of a path, host or status code (such
// as `/api/*/items`) into an anchored RE2 regular expression
// (`^/api/.*/items$`). Consecutive `*` runs collapse into one `.*`, and every
// literal segment is escaped with regexp.QuoteMeta so `.`, `+`, `?`, `(`, `)`,
// etc. match literally.
func wildcardRegex(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); {
		if pattern[i] == '*' {
			b.WriteString(".*")
			for i < len(pattern) && pattern[i] == '*' {
				i++
			}
			continue
		}
		next := strings.IndexByte(pattern[i:], '*')
		if next < 0 {
			b.WriteString(regexp.QuoteMeta(pattern[i:]))
			break
		}
		b.WriteString(regexp.QuoteMeta(pattern[i : i+next]))
		i += next
	}
	b.WriteByte('$')
	return b.String()
}

// lokiTSSec and lokiTSNano are lokiEntryWindow's temporary entry-timestamp
// labels; the bex_ prefix keeps them clear of shipped stream labels.
const (
	lokiTSSec  = "bex_ts_s"
	lokiTSNano = "bex_ts_ns"
)

// lokiEntryWindow renders the stage that keeps only entries whose own Loki
// timestamp lies in [start, end] (w4/m175). lokiStepBounds widens the evaluation
// to whole step buckets, so without it the first and last buckets also counted
// requests just before start or just after end. The comparison is on the entry
// timestamp, split into integer seconds and the nanosecond remainder: LogQL's
// numeric label filter parses float64, which cannot hold a Unix-nanosecond
// value exactly, while each half is exact. Both temporary labels are dropped
// before any aggregation, so they never become series dimensions. A zero bound leaves that side open.
// lokiRequestReads applies it only to the edge buckets, the ones that reach
// past the window.
func lokiEntryWindow(start, end time.Time) string {
	var conds []string
	if !start.IsZero() {
		s, ns := start.Unix(), start.Nanosecond()
		conds = append(conds, fmt.Sprintf("(%[1]s > %[3]d or (%[1]s == %[3]d and %[2]s >= %[4]d))", lokiTSSec, lokiTSNano, s, ns))
	}
	if !end.IsZero() {
		s, ns := end.Unix(), end.Nanosecond()
		conds = append(conds, fmt.Sprintf("(%[1]s < %[3]d or (%[1]s == %[3]d and %[2]s <= %[4]d))", lokiTSSec, lokiTSNano, s, ns))
	}
	if len(conds) == 0 {
		return ""
	}
	return fmt.Sprintf(` | label_format %[1]s="{{ unixEpoch (__timestamp__) }}", %[2]s="{{ (__timestamp__).Nanosecond }}" | %[3]s | drop %[1]s, %[2]s`,
		lokiTSSec, lokiTSNano, strings.Join(conds, " and "))
}

// lokiLabelRequestHost and lokiLabelRequestPath are the labels extracted from
// each Traefik access-log line's RequestHost / RequestPath fields.
const (
	lokiLabelRequestHost = "request_host"
	lokiLabelRequestPath = "request_path"

	// lokiPathSuggestionsLimit is Render's documented scan window for
	// GET /metrics/filters/path ("the most recent 5000 log lines as filtered
	// by the provided filters").
	lokiPathSuggestionsLimit = 5000
	// lokiHTTPFilterValuesLimit bounds the Loki access-log scan for HTTP
	// host/statusCode discovery and cross-filtering (w34/m588).
	lokiHTTPFilterValuesLimit = 5000
	// maxPathFilterSuggestions caps the distinct path suggestions returned per
	// request so high-cardinality routes stay bounded while surfacing the most
	// frequent paths first.
	maxPathFilterSuggestions = 100
)

// lokiStreamResponse is the subset of Loki's stream query_range reply read by
// NewLokiPathFilterSuggestionsSource and NewLokiHTTPFilterValuesSource.
type lokiStreamResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// lokiStreamQuery executes a bounded backward stream query_range against Loki.
func lokiStreamQuery(ctx context.Context, hc *http.Client, base, query string, start, end time.Time, limit, defaultLimit int) (lokiStreamResponse, error) {
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return lokiStreamResponse{}, nil
	}
	if limit <= 0 || limit > defaultLimit {
		limit = defaultLimit
	}
	if !end.IsZero() {
		// Loki's query_range end is exclusive; bump by 1 ns so entries
		// stamped exactly at end are included.
		end = end.Add(time.Nanosecond)
	}
	u := fmt.Sprintf("%s/loki/api/v1/query_range?%s", base, url.Values{
		"query":     {query},
		"start":     {strconv.FormatInt(start.UnixNano(), 10)},
		"end":       {strconv.FormatInt(end.UnixNano(), 10)},
		"limit":     {strconv.Itoa(limit)},
		"direction": {"backward"},
	}.Encode())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return lokiStreamResponse{}, err
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		return lokiStreamResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return lokiStreamResponse{}, fmt.Errorf("loki: status %d", resp.StatusCode)
	}
	var lr lokiStreamResponse
	if err := core.DecodeUpstreamJSON(resp.Body, &lr); err != nil {
		return lokiStreamResponse{}, fmt.Errorf("decode loki response: %w", err)
	}
	if lr.Status != "" && lr.Status != promStatusSuccess {
		return lokiStreamResponse{}, fmt.Errorf("loki status %q", lr.Status)
	}
	return lr, nil
}

// NewLokiPathFilterSuggestionsSource returns the production
// PathFilterSuggestionsSource backed by Loki's /loki/api/v1/query_range over
// the App's Traefik request-log streams (direction=backward, limit<=5000).
// Each matched line is projected to its RequestPath so the transport transfers
// only paths, then deduplicated and ordered by frequency descending then
// lexicographically ascending, bounded to maxPathFilterSuggestions.
func NewLokiPathFilterSuggestionsSource(base string, hc *http.Client) PathFilterSuggestionsSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req PathFilterSuggestionsRequest) ([]string, error) {
		lr, err := lokiStreamQuery(ctx, hc, base, lokiPathSuggestionsQueryFor(req), req.Start, req.End, req.Limit, lokiPathSuggestionsLimit)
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
		return topPathSuggestions(counts, maxPathFilterSuggestions), nil
	}
}

// NewLokiHTTPFilterValuesSource returns the production HTTPFilterValuesSource
// backed by Loki's /loki/api/v1/query_range over the App's Traefik request-log
// streams (direction=backward, limit<=5000, w34/m588). It discovers distinct
// observed RequestHost and status values and honors optional host/statusCode
// cross-filtering.
func NewLokiHTTPFilterValuesSource(base string, hc *http.Client) HTTPFilterValuesSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req HTTPFilterValuesRequest) (HTTPFilterValues, error) {
		lr, err := lokiStreamQuery(ctx, hc, base, lokiHTTPFilterValuesQueryFor(req), req.Start, req.End, req.Limit, lokiHTTPFilterValuesLimit)
		if err != nil {
			return HTTPFilterValues{}, err
		}
		hostSet := map[string]struct{}{}
		codeSet := map[string]struct{}{}
		for _, st := range lr.Data.Result {
			if len(st.Values) == 0 {
				continue
			}
			if code := cmp.Or(st.Stream[lokiOwnStatus], st.Stream["status"]); code != "" {
				codeSet[code] = struct{}{}
			}
			if host := st.Stream[lokiLabelRequestHost]; host != "" {
				hostSet[host] = struct{}{}
			}
			for _, pair := range st.Values {
				if len(pair) == 2 && pair[1] != "" {
					hostSet[pair[1]] = struct{}{}
				}
			}
		}
		return HTTPFilterValues{
			Hosts:       sortedStringSet(hostSet),
			StatusCodes: sortedStringSet(codeSet),
		}, nil
	}
}

// lokiFilteredRequestLines selects the request lines of req's App under its
// status filter, with fields extracted from each. fields holds the line's own
// code (lokiOwnStatus) where the filter names one a class label stands for.
func lokiFilteredRequestLines(req RequestMetricsRequest, fields string) string {
	q := lokiRequestSelector(req.Namespace, req.App, req.labelMatchers()...) + " | json " + fields
	if _, own := statusLabelPattern(req.StatusCodes); own != "" {
		q += fmt.Sprintf(" | %s=~%q", lokiOwnStatus, own)
	}
	return q
}

// lokiHTTPFilterValuesQueryFor builds the LogQL stream query for HTTP host and
// status-code filter discovery (and cross-filtering): scoped to the authorized
// App's request-log streams, applying optional statusCode and host filters, and
// projecting each line to its RequestHost (empty when absent, never "<no value>").
// Each line's own code comes back as a label of its stream.
func lokiHTTPFilterValuesQueryFor(req HTTPFilterValuesRequest) string {
	lines := RequestMetricsRequest{Namespace: req.Namespace, App: req.App, StatusCodes: req.StatusCodes, GroupBy: "status", lines: req.lines}
	q := lokiFilteredRequestLines(lines, fmt.Sprintf(`%s="RequestHost", %s=%q`, lokiLabelRequestHost, lokiOwnStatus, core.RequestStatusField))
	if f := lokiOrFilter(lokiLabelRequestHost, req.Hosts); f != "" {
		q += " | " + f
	}
	q += fmt.Sprintf(` | line_format "{{with .%s}}{{.}}{{end}}"`, lokiLabelRequestHost)
	return q
}

// lokiPathSuggestionsQueryFor builds the LogQL stream query for HTTP path
// filter suggestions: scoped to the authorized App's request-log streams,
// applying optional statusCode, host, and path (exact or `*` wildcard) filters,
// and projecting each matching line to its RequestPath.
func lokiPathSuggestionsQueryFor(req PathFilterSuggestionsRequest) string {
	fields := fmt.Sprintf(`%s="RequestHost", %s="RequestPath"`, lokiLabelRequestHost, lokiLabelRequestPath)
	if _, own := statusLabelPattern(req.StatusCodes); own != "" || req.StatusPattern != "" {
		fields += fmt.Sprintf(", %s=%q", lokiOwnStatus, core.RequestStatusField)
	}
	q := lokiFilteredRequestLines(RequestMetricsRequest{Namespace: req.Namespace, App: req.App, StatusCodes: req.StatusCodes}, fields)
	for _, f := range []struct{ field, pattern string }{
		{lokiOwnStatus, req.StatusPattern}, {lokiLabelRequestHost, req.HostPattern}, {lokiLabelRequestPath, req.PathPattern},
	} {
		if f.pattern != "" {
			q += fmt.Sprintf(" | %s=~%q", f.field, f.pattern)
		}
	}
	if f := lokiOrFilter(lokiLabelRequestHost, req.Hosts); f != "" {
		q += " | " + f
	}
	if f := lokiPathFilter(lokiLabelRequestPath, req.Paths); f != "" {
		q += " | " + f
	}
	q += fmt.Sprintf(` | %s!="" | line_format "{{.%s}}"`, lokiLabelRequestPath, lokiLabelRequestPath)
	return q
}

// topPathSuggestions returns up to limit distinct paths ordered by frequency
// descending, breaking ties lexicographically ascending.
func topPathSuggestions(counts map[string]int, limit int) []string {
	if len(counts) == 0 || limit <= 0 {
		return []string{}
	}
	paths := slices.Collect(maps.Keys(counts))
	slices.SortFunc(paths, func(a, b string) int {
		if c := cmp.Compare(counts[b], counts[a]); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	if len(paths) > limit {
		paths = paths[:limit]
	}
	return paths
}

// lokiGroupLabel maps a Render groupBy onto the request-log stream label. Both
// status and method ride stream labels the shipper attaches, which a read of
// the lines' own values sets anew (ownValueStages); the status series is
// relabelled to `code` after the read to match the Prometheus grouped output.
func lokiGroupLabel(groupBy string) string {
	switch strings.ToLower(groupBy) {
	case "status", "code":
		return "status"
	case "method":
		return "method"
	case groupByHost:
		// Not a stream label: lokiRequestPipeline extracts it from each line.
		return lokiLabelRequestHost
	case groupByStatusHost:
		return "status, " + lokiLabelRequestHost
	default:
		return ""
	}
}
