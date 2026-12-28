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
	"maps"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// The reads past their scope: each reads the scope openMetricRead answered
// for the scope a request names, as Render's REST read answers it. The REST
// handlers only decode, open the read and encode (w22/m1218).

// skipsUnreadable reports whether a read skips each resource of resolved the
// caller may not read: a project or environment read whole is authorized as a
// whole, and answers what it can read (w9/m621).
func skipsUnreadable(resolved savedsearch.ResolvedScope, scope savedsearch.ScopeRequest) bool {
	return resolved.Scoped && len(scope.Resources) == 0
}

// unreadable reports whether err refuses one resource to the caller.
func unreadable(err error) bool {
	return errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)
}

// metricSeries reads q.Metric of each resource in resolved, merged into one
// answer and collapsed as its aggregationMethod asks (agg), as Render's REST
// metric reads answer them.
func (s *Service) metricSeries(ctx context.Context, q MetricQuery, agg restAggregation, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope) ([]MetricSeries, error) {
	if err := checkRESTMetricArgs(q, agg, slices.Concat(scope.Resources, resolved.IDs)); err != nil {
		return nil, err
	}
	// Render looks up the resource an instance id names once the window
	// holds, and answers 404 when it does not exist (read live 2026-12-22,
	// w6/342), as filters/application does (w6/336), on a read of a project
	// or environment too (read live 2026-12-24, w6/358).
	if len(q.Instances) > 0 && instanceFilterSupported(q.Metric) {
		if err := s.checkMetricNonPlanArgs(q); err != nil {
			return nil, err
		}
		if err := s.checkInstanceResources(core.WithAuditVerb(ctx, AuditVerbMetrics), q.Instances, resolved.IDs, resolved.WorkspaceID); err != nil {
			return nil, err
		}
	}
	// The window cap lives in the shared service (Metrics); only the
	// resource-array fan-out is adapter-shaped, so it is checked here.
	if err := checkFanOut(len(resolved.IDs), 1); err != nil {
		return nil, err
	}
	q.reads = len(resolved.IDs)
	if len(resolved.IDs) == 0 {
		return nil, s.checkEmptyMetricRead(ctx, resolved.WorkspaceID, q)
	}
	skip := skipsUnreadable(resolved, scope)
	q.restAnswer = true
	var all []MetricSeries
	var services []string
	var reads [][]MetricSeries
	for _, res := range resolved.IDs {
		if core.IsDatastoreResource(res) {
			series, err := s.datastoreAppMetric(ctx, q, res)
			if err != nil {
				if skip && unreadable(err) {
					continue
				}
				return nil, err
			}
			all = append(all, series...)
			continue
		}
		q.App = res
		series, err := s.restServiceSeries(ctx, q)
		if err != nil {
			if skip && unreadable(err) {
				continue
			}
			return nil, err
		}
		if q.GroupBy != "" {
			services, reads = append(services, res), append(reads, series)
			continue
		}
		all = append(all, series...)
	}
	all = append(all, s.mergeBreakdown(ctx, q, services, reads)...)
	return agg.answer(q.AggregationMethod, all), nil
}

// inRESTQuantileOrder answers an http-latency read's series as Render's REST
// read does (read live 2026-12-26, w6/419): those of each quantile named, in
// the query's order, a repeated one's again and NaN's none, each labelled as
// one quantile's series is, with no label naming its quantile. Any other
// read's series, named nothing, answer as read. Past maxExactQuantiles named,
// the points the read found hold to the answer's bound (checkAnswerPoints).
func (q MetricQuery) inRESTQuantileOrder(series []QuantileSeries) ([]MetricSeries, error) {
	if len(q.restQuantiles) == 0 {
		out := make([]MetricSeries, len(series))
		for i, ser := range series {
			out[i] = ser.MetricSeries
		}
		return out, nil
	}
	read := map[float64][]MetricSeries{}
	points, most := map[float64]int{}, 0
	for _, ser := range series {
		read[ser.Quantile] = append(read[ser.Quantile], ser.MetricSeries)
		points[ser.Quantile] += len(ser.Points)
		most = max(most, points[ser.Quantile])
	}
	if len(q.restQuantiles) > maxExactQuantiles {
		if err := q.checkAnswerPoints(most); err != nil {
			return nil, answerPointsError{err}
		}
	}
	var out []MetricSeries
	for _, quantile := range q.restQuantiles {
		for _, ser := range read[quantile] {
			ser.Labels = maps.Clone(ser.Labels)
			delete(ser.Labels, "quantile")
			out = append(out, ser)
		}
	}
	return out, nil
}

// datastoreSeries reads base of each datastore in resolved, merged into one
// answer and collapsed as its aggregationMethod asks (agg), of each only the
// series of instances when it names any (instanceTaken). metricFor names the
// metric a resource of a kind reads.
func (s *Service) datastoreSeries(ctx context.Context, base DatastoreMetricQuery, agg restAggregation, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope, metricFor func(kind, resource string) (string, error), instances []string) ([]MetricSeries, error) {
	if err := checkFanOut(len(resolved.IDs), 1); err != nil {
		return nil, err
	}
	// As on cpu (metricSeries): an id of no instance's shape and the
	// aggregationMethod before the window, and the resource each instance
	// names once the window holds (read live 2026-12-24, w6/358, w6/m1168).
	if err := checkInstanceIDs(instances, slices.Concat(scope.Resources, resolved.IDs)); err != nil {
		return nil, err
	}
	if err := agg.refuse(base.AggregationMethod); err != nil {
		return nil, err
	}
	if len(instances) > 0 {
		if err := s.checkEmptyDatastoreRead(emptyDatastoreRead(base, metricFor)); err != nil {
			return nil, err
		}
		if err := s.checkInstanceResources(core.WithAuditVerb(ctx, AuditVerbMetrics), instances, resolved.IDs, resolved.WorkspaceID); err != nil {
			return nil, err
		}
	}
	if len(resolved.IDs) == 0 {
		return nil, s.checkEmptyDatastoreRead(emptyDatastoreRead(base, metricFor))
	}
	if !resolved.Scoped {
		if err := core.ValidateQueryRange(base.Start, base.End); err != nil {
			return nil, err
		}
		for _, res := range resolved.IDs {
			kind := base.Kind
			if kind == "" {
				kind = datastoreKindFor(res)
			}
			if _, err := metricFor(kind, res); err != nil {
				return nil, err
			}
			switch kind {
			case DatastoreDatabase, DatastoreKeyValue, DatastoreService:
			default:
				return nil, errUnknownDatastoreKind
			}
		}
	}
	skip := skipsUnreadable(resolved, scope)
	var all []MetricSeries
	for _, res := range resolved.IDs {
		q := base
		q.Resource = res
		// Render's paths, which take an aggregationMethod, answer a
		// Postgres by its resource; bex's own keep each Pod's instance, as
		// GraphQL datastoreMetrics and MCP get_datastore_metrics do.
		q.restAnswer = agg.metric != ""
		if q.Kind == "" {
			q.Kind = datastoreKindFor(res)
		}
		var err error
		if q.Metric, err = metricFor(q.Kind, res); err != nil {
			if aerr := s.authorizeDatastoreResource(ctx, q.Kind, res); aerr != nil {
				if skip && unreadable(aerr) {
					continue
				}
				return nil, aerr
			}
			if werr := core.ValidateQueryRange(q.Start, q.End); werr != nil {
				return nil, werr
			}
			return nil, err
		}
		if q.Metric == "" {
			// A resource with no series to read (a service's active
			// connections): named, so already authorized, it answers none
			// once the read holds.
			if err := s.checkEmptyDatastoreRead(q); err != nil {
				return nil, err
			}
			continue
		}
		if err := checkInstanceBytes(instances); err != nil {
			return nil, err
		}
		series, err := s.DatastoreMetrics(ctx, q)
		if err != nil {
			if skip && unreadable(err) {
				continue
			}
			return nil, err
		}
		if len(instances) > 0 {
			series = filterSeriesByInstances(res, instances, series, nil)
		}
		projectPublicReplicaLagLabels(q.Metric, series)
		all = append(all, series...)
	}
	return agg.answer(base.AggregationMethod, all), nil
}

// filterValues reads the filter fields q asks for of the resources in
// resolved, each field with no value when there is none to read, through
// one verb for REST and GraphQL, so the surfaces cannot disagree about what
// is queryable.
func (s *Service) filterValues(ctx context.Context, q MetricsFiltersQuery, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope) ([]MetricsFilterValues, error) {
	q.Resources = resolved.IDs
	if skipsUnreadable(resolved, scope) {
		var err error
		if q.Resources, err = s.readableMetricResourceIDs(ctx, resolved.Resources); err != nil {
			return nil, err
		}
	}
	if len(q.Resources) == 0 {
		if err := s.checkEmptyMetricsFilters(q); err != nil {
			return nil, err
		}
		if err := checkInstanceBytes(q.Instances); err != nil {
			return nil, err
		}
		empty := make([]MetricsFilterValues, len(q.OutputFilters))
		for i, f := range q.OutputFilters {
			empty[i] = MetricsFilterValues{Field: f, Values: []string{}}
		}
		return empty, nil
	}
	return s.MetricsFilters(ctx, q)
}

// pathFilterValues suggests the paths q's filters keep of the services in
// resolved, `[]` when none.
func (s *Service) pathFilterValues(ctx context.Context, q PathFilterSuggestionsQuery, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope) ([]string, error) {
	q.Apps = resolved.IDs
	if skipsUnreadable(resolved, scope) {
		var err error
		if q.Apps, err = s.readableMetricResourceIDs(ctx, resolved.Resources); err != nil {
			return nil, err
		}
	}
	if len(q.Apps) == 0 {
		if err := s.checkEmptyPathFilterSuggestions(q); err != nil {
			return nil, err
		}
		return []string{}, nil
	}
	return s.PathFilterSuggestions(ctx, q)
}

// seriesPerValue is what a REST bandwidth read of resolved answers: the series
// read of each value the scope names, in order, those of one named twice
// twice, as Render answers bandwidth and bandwidth-sources and no other
// /metrics read (read live 2026-12-28, w6/459), or of every resource a project
// or environment read whole keeps. Each was read once, so a repeat costs its
// points alone, which hold to maxAnswerPoints.
func seriesPerValue(scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope, read map[string][]renderMetricSeries) ([]renderMetricSeries, error) {
	values := scope.Resources
	if len(values) == 0 {
		values = resolved.IDs
	}
	out := make([]renderMetricSeries, 0, len(values))
	points := 0
	for _, value := range values {
		// A value beside a project or environment is the id itself.
		for _, series := range read[cmp.Or(resolved.Named[value], value)] {
			out = append(out, series)
			points += len(series.Values)
		}
	}
	if points > maxAnswerPoints {
		return nil, fmt.Errorf("%w: %d resources over this window answer %d points; the limit is %d — name each resource once or shorten the window", core.ErrBadRequest, len(values), points, maxAnswerPoints)
	}
	return out, nil
}

// bandwidthSeries is each service's hours of bandwidth in resolved
// (bandwidthHours), a series for each value the scope names (seriesPerValue),
// `[]` when none. Its aggregationMethod is judged before its window (agg).
func (s *Service) bandwidthSeries(ctx context.Context, q MetricQuery, agg restAggregation, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope) ([]renderMetricSeries, error) {
	if err := checkFanOut(len(resolved.IDs), 1); err != nil {
		return nil, err
	}
	if err := agg.refuse(q.AggregationMethod); err != nil {
		return nil, err
	}
	read, last, err := s.bandwidthHours(q, s.Now())
	if err != nil {
		return nil, err
	}
	for i := range resolved.IDs {
		if err := s.bandwidthOfAService(ctx, resolved, i); err != nil {
			return nil, err
		}
	}
	if len(resolved.IDs) == 0 {
		if err := s.checkEmptyMetricRead(ctx, resolved.WorkspaceID, read); err != nil {
			return nil, err
		}
		return []renderMetricSeries{}, nil
	}
	skip := skipsUnreadable(resolved, scope)
	byResource := make(map[string][]renderMetricSeries, len(resolved.IDs))
	for _, res := range resolved.IDs {
		series, err := s.hourlyBandwidth(ctx, read, last, res)
		if err != nil {
			if skip && unreadable(err) {
				continue
			}
			return nil, err
		}
		byResource[res] = []renderMetricSeries{series}
	}
	return seriesPerValue(scope, resolved, byResource)
}

// errBandwidthSourcesFloor is Render's refusal of a bandwidth-sources window
// that starts before it kept them.
var errBandwidthSourcesFloor = core.BadRequestSentence("bandwidth sources data is only available after 2025-03-09")

// bandwidthSourceSeries is each service's hours of bandwidth in resolved by
// traffic source, in MiB, a series per source that sent any for each value the
// scope names (seriesPerValue). q is normalized at now. Its aggregationMethod
// is judged before its window (agg).
func (s *Service) bandwidthSourceSeries(ctx context.Context, q MetricQuery, agg restAggregation, now time.Time, scope savedsearch.ScopeRequest, resolved savedsearch.ResolvedScope) ([]renderMetricSeries, error) {
	if err := agg.refuse(q.AggregationMethod); err != nil {
		return nil, err
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		return nil, err
	}
	// The floor holds for the window as requested, before the cap moves its
	// start (w34-routine/478).
	if q.Start.Before(bandwidthSourcesSince) {
		return nil, errBandwidthSourcesFloor
	}
	read, last, err := s.bandwidthHours(q, now)
	if err != nil {
		return nil, err
	}
	// The widened reads skip Metrics' cap, so they name its verb themselves.
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	byResource := make(map[string][]renderMetricSeries, len(resolved.IDs))
	skip := skipsUnreadable(resolved, scope)
	for _, res := range resolved.IDs {
		if core.IsDatastoreResource(res) {
			// Authorized already, and answered no series, as Render answers
			// a Postgres that sent traffic within the hour (w6/318).
			continue
		}
		read.App = res
		for _, source := range bandwidthTrafficSources {
			read.BandwidthSource = source.metric
			series, err := s.metricsInWindow(ctx, read)
			if err != nil {
				if skip && unreadable(err) {
					break
				}
				return nil, err
			}
			if values := hourlyMiB(read, last, series); len(values) > 0 {
				byResource[res] = append(byResource[res], renderMetricSeries{
					Labels: []renderMetricLabel{{Field: LabelResource, Value: res}, {Field: LabelTrafficSource, Value: source.render}},
					Unit:   bandwidthUnit,
					Values: values,
				})
			}
		}
	}
	return seriesPerValue(scope, resolved, byResource)
}
