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
	"context"
	"errors"
	"log"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// plain_request.go answers http_requests and http_latency as Render's REST
// reads do (read live 2026-12-28, w6/480). A read with no aggregateBy, a plain
// one, is a series for each host and status code, labelled with both and the
// resource. A breakdown's series carry what aggregateBy names alone, so the
// services a read covers share them. GraphQL keeps its total and its labels.

// plainRead marks a plain read, and holds what the reads it is made of share.
type plainRead struct {
	once     sync.Once
	onlyHost string
}

// isPlainRequestRead reports whether q is a REST read of requests or latency
// that names no breakdown. One that asks for bex's own collapse
// (aggregateAllMethod) still collapses the service's total.
func (q MetricQuery) isPlainRequestRead() bool {
	return q.restAnswer && q.GroupBy == "" && q.ReplicaAggregate == "" &&
		(q.Metric == MetricHTTPRequests || q.Metric == MetricHTTPLatency)
}

// plainBreakdowns are the breakdowns a plain read answers, finest first. With
// a path filter Render's is by host alone.
func (q MetricQuery) plainBreakdowns() []string {
	if q.namesPath() {
		return []string{groupByHost}
	}
	return []string{groupByStatusHost, groupByStatus}
}

// restServiceSeries reads q of one service as Render's REST read answers it,
// each series labelled with the service. Nobody asked a plain read for its
// breakdown, so one too large to answer gives way to a coarser one, and at
// last to the service's total, rather than refusing the read.
func (s *Service) restServiceSeries(ctx context.Context, q MetricQuery) ([]MetricSeries, error) {
	if q.isPlainRequestRead() {
		q.plain = &plainRead{}
		for _, q.GroupBy = range q.plainBreakdowns() {
			series, err := q.inREST(s.MetricsWithQuantiles(ctx, q))
			if !answerTooLarge(err) && countPoints(series)*max(q.reads, 1) <= maxAnswerPoints {
				return series, err
			}
		}
		q.GroupBy = ""
	}
	return q.inREST(s.MetricsWithQuantiles(ctx, q))
}

// inREST is a read's series, if it did not fail, in REST's order, label names
// and unit.
func (q MetricQuery) inREST(series []QuantileSeries, err error) ([]MetricSeries, error) {
	if err != nil {
		return nil, err
	}
	ordered, err := q.inRESTQuantileOrder(series)
	if err != nil {
		return nil, err
	}
	for i := range ordered {
		ordered[i] = restStatusCode(ordered[i])
		if q.Metric == MetricHTTPLatency && q.namesPath() {
			ordered[i] = inMilliseconds(ordered[i])
		}
	}
	return ordered, nil
}

// unitMilliseconds is the unit of a REST http-latency read that names a path.
const unitMilliseconds = "milliseconds"

// inMilliseconds is a series of seconds in milliseconds, to the nanosecond the
// request log holds. Its points are not shared with s's.
func inMilliseconds(s MetricSeries) MetricSeries {
	s.Unit = unitMilliseconds
	s.Points = slices.Clone(s.Points)
	for i, p := range s.Points {
		s.Points[i].Value = math.Round(p.Value*1e9) / 1e6
	}
	return s
}

func countPoints(series []MetricSeries) int {
	n := 0
	for _, ser := range series {
		n += len(ser.Points)
	}
	return n
}

// answerPointsError refuses an answer whose series, once read, hold more
// points than checkAnswerPoints allows.
type answerPointsError struct{ error }

func (e answerPointsError) Unwrap() error { return e.error }

// answerTooLarge reports whether err refuses a read for the size of its
// answer, which a coarser breakdown makes smaller.
func answerTooLarge(err error) bool {
	var points answerPointsError
	return errors.As(err, &points) || errors.Is(err, errTooManyLatencyBuckets) || errors.Is(err, errTooManyHostLines) ||
		errors.Is(err, errLokiSeriesLimit) || errors.Is(err, errMatrixTooLarge) || errors.Is(err, core.ErrUpstreamResponseTooLarge)
}

// maxHostLines is the most request lines a plain read, over all its services
// and percentiles, has Loki scan for their hosts, where the recorded series do
// not hold them. On production Loki read 2.27 million lines, the busiest
// service's 7 days, by status code and host in 10.4 to 13.2 s, where a request
// may take 30 s in all (api.HTTPWriteTimeout) and the recorded series answer
// in 0.8 s.
const maxHostLines = 2_000_000

// hostLines is one read's share of maxHostLines, or 0 for a read that is not
// a plain read's by host.
func (q MetricQuery) hostLines() int {
	if q.plain == nil || !groupsByHost(q.GroupBy) {
		return 0
	}
	scans := max(q.reads, 1)
	if !q.latencyBuckets {
		scans *= max(len(normalizeQuantiles(q.Quantiles)), 1)
	}
	return maxHostLines / scans
}

// plainRequestMetric reads one of a plain read's breakdowns (plainBreakdowns).
// One by host has Loki scan at most its share of maxHostLines, and is refused
// past it (errTooManyHostLines). The series carry no host below Pro
// (requestFiltersInPlan), nor while the log store does not answer.
func (s *Service) plainRequestMetric(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	if !groupsByHost(q.GroupBy) {
		return s.requestMetric(ctx, q, app)
	}
	hostless := q.withoutHost()
	q.plain.once.Do(func() { q.plain.onlyHost = s.onlyHost(ctx, app, q.Start) })
	if host := q.plain.onlyHost; host != "" {
		series, err := s.requestMetric(ctx, hostless, app)
		setLabelOnEach(series, groupByHost, host)
		return series, err
	}
	if s.RequestLogMetrics == nil {
		return s.requestMetric(ctx, hostless, app)
	}
	series, err := s.readRequestSeries(ctx, s.RequestLogMetrics, q, app, nil)
	if err == nil || answerTooLarge(err) || q.readsLogAlone() {
		return series, err
	}
	log.Printf("metrics: request-log %s by host for %s/%s failed: %v", q.Metric, app.Namespace, app.Name, err)
	return s.counterRequestMetric(ctx, hostless, app)
}

// withoutHost is q, a breakdown by host broken down by its other value alone.
func (q MetricQuery) withoutHost() MetricQuery {
	switch q.GroupBy {
	case groupByStatusHost:
		q.GroupBy = groupByStatus
	case groupByHost:
		q.GroupBy = ""
	}
	return q
}

// hostBreakdown reads the breakdown by host that aggregateBy names. The
// recorder keeps no host for a service with one (recordedHosts), so one that
// had one host through the window is read without it and labelled with it,
// rather than by a scan of every line of the window.
func (s *Service) hostBreakdown(ctx context.Context, q MetricQuery, app *appv1alpha1.App) ([]MetricSeries, error) {
	if len(q.Hosts) == 0 && len(q.Paths) == 0 {
		if host := s.onlyHost(ctx, app, q.Start); host != "" {
			series, err := s.readRequestSeries(ctx, s.RequestLogMetrics, q.withoutHost(), app, nil)
			setLabelOnEach(series, groupByHost, host)
			return series, err
		}
	}
	return s.readRequestSeries(ctx, s.RequestLogMetrics, q, app, nil)
}

// onlyHost is the one host app's requests since since can have named, or ""
// when it had several, a wildcard one, or bex cannot tell: its routes now, and
// no other in RouterHistory, which keeps each name an Ingress stopped
// carrying (routersSince).
func (s *Service) onlyHost(ctx context.Context, app *appv1alpha1.App, since time.Time) string {
	id := app.Labels[core.LabelAppID]
	if s.RouterHistory == nil || id == "" {
		return ""
	}
	routers, hosts, err := s.TraefikRoutes(ctx, app)
	if err != nil || len(hosts) != 1 || strings.HasPrefix(hosts[0], "*") {
		return ""
	}
	all, err := egressquery.RoutersSince(ctx, s.RouterHistory, id, routers, since)
	if err != nil || len(all) != len(routers) {
		return ""
	}
	return hosts[0]
}

// mergeBreakdown is the answer to a breakdown q named, read of each service on
// its own (reads): one series per label set, with no resource. The counts two
// services share add up. A percentile is computed again from both services'
// lines per latency bucket (bucketQuantiles); where those cannot be read, each
// service keeps its own series and its resource label.
func (s *Service) mergeBreakdown(ctx context.Context, q MetricQuery, services []string, reads [][]MetricSeries) []MetricSeries {
	var all, own []MetricSeries
	owner := map[string]int{}
	shared := false
	for i, series := range reads {
		own = append(own, series...)
		for _, ser := range withoutResource(series) {
			key := labelSetKey(ser.Labels)
			if j, ok := owner[key]; ok && j != i {
				shared = true
			}
			owner[key] = i
			all = append(all, ser)
		}
	}
	if !shared {
		return all
	}
	if q.Metric != MetricHTTPLatency {
		return addByLabels(all)
	}
	// The services answer as one read.
	q.reads = 1
	merged, err := q.inREST(s.bucketQuantiles(ctx, q, normalizeQuantiles(q.Quantiles), services...))
	if err != nil {
		log.Printf("metrics: %s of %d services by %s not merged: %v", q.Metric, len(services), q.GroupBy, err)
		return own
	}
	return merged
}

// withoutResource is series with no resource label, their maps not shared
// with series'.
func withoutResource(series []MetricSeries) []MetricSeries {
	out := make([]MetricSeries, 0, len(series))
	for _, ser := range series {
		ser.Labels = maps.Clone(ser.Labels)
		delete(ser.Labels, LabelResource)
		out = append(out, ser)
	}
	return out
}
