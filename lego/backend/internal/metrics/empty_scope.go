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
	"fmt"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// A project, environment or region scope with nothing to read answers empty,
// but only after refusing what a read of any one of its resources would
// refuse, so bad input is the same 400 whether or not the scope holds data
// (w37/m927, w34-routine/479, w34-routine/033). Each check below is the one
// the per-resource read itself runs. The scope is already authorized as a
// whole (resolveMetricScope), so judging the input first leaks nothing.

// checkEmptyMetricRead refuses, for a scope with no resource to read, what a
// read of q.Metric refuses past authorization: the window, the arguments,
// the percentiles (w34-routine/033) and the step, then the workspace plan's
// latency gate and host and path gate (w37/m924), in the per-resource
// read's order — an invalid read answers its own 400 on any plan.
func (s *Service) checkEmptyMetricRead(ctx context.Context, workspace string, q MetricQuery) error {
	var err error
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return err
	}
	if q, err = checkMetricArgs(q); err != nil {
		return err
	}
	if err := checkQuantileArgs(q); err != nil {
		return err
	}
	q = q.normalized(s.Now())
	if _, err := checkReadWindow(q.Metric, q.Start, q.End, q.Resolution); err != nil {
		return err
	}
	if q.Metric == MetricHTTPLatency && workspace != "" {
		if err := s.RequirePlanFeature(ctx, workspace, core.FeatureLatencyMetrics); err != nil {
			return err
		}
	}
	return s.requireRequestFilters(ctx, workspace, q)
}

// checkMetricNonPlanArgs runs every non-plan validation from
// checkEmptyMetricRead. Used by MCP get_metrics when a workspace plan does not
// support http_latency (Render MCP answers an empty latency series instead of
// failing the call, w37/m897) so malformed arguments, percentiles, and windows
// still fail on Hobby just as on Pro (w34-routine/033).
func (s *Service) checkMetricNonPlanArgs(q MetricQuery) error {
	var err error
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return err
	}
	if q, err = checkMetricArgs(q); err != nil {
		return err
	}
	if err := checkQuantileArgs(q); err != nil {
		return err
	}
	q = q.normalized(s.Now())
	_, err = checkReadWindow(q.Metric, q.Start, q.End, q.Resolution)
	return err
}

// checkQuantileArgs validates both percentile bounds ([0, 1]) and the
// per-request percentile count limit (matching Metrics and MetricsWithQuantiles).
func checkQuantileArgs(q MetricQuery) error {
	if err := checkQuantileRange(q); err != nil {
		return err
	}
	if len(normalizeQuantiles(q.Quantiles)) > maxLatencyQuantiles {
		return fmt.Errorf("%w: at most %d latency percentiles per request", core.ErrBadRequest, maxLatencyQuantiles)
	}
	return nil
}

// checkMetricArgs judges q's arguments against q.Metric whichever resource
// the read names: a service metric by checkMetricFilters, and a datastore's
// own series (active connections, disk usage, replication lag) by what their
// reads refuse. It returns q with a service metric's request filters
// normalized, as the read takes them. activeConnections and diskUsage call
// it themselves.
func checkMetricArgs(q MetricQuery) (MetricQuery, error) {
	switch q.Metric {
	case renderActiveConnections, MetricDisk:
		if q.Percentage {
			return q, errPercentageNotApplicable
		}
		// A Key Value's kv_connections takes the arguments a Postgres's
		// db_connections does.
		read := q.Metric
		if read == renderActiveConnections {
			read = MetricDBConnections
		}
		if err := checkGroupBy(read, q.GroupBy); err != nil {
			return q, err
		}
		if err := validateInstanceSelection(q.Instances); err != nil {
			return q, err
		}
		return q, checkInstanceFilter(read, q.Instances)
	case MetricReplicationLag, MetricReplicationApplyLag:
		if q.Percentage {
			return q, errPercentageNotApplicable
		}
		return q, nil
	}
	return checkMetricFilters(q)
}

// checkEmptyDatastoreRead refuses, for a scope with no datastore to read,
// what DatastoreMetrics refuses of q whichever resource it names: an unknown
// kind, the window and step, and a percentage with no limit to divide by.
// q.Metric is "" when the read's metric depends on the resource's kind
// (active connections with no kind given); neither of those has a limit.
func (s *Service) checkEmptyDatastoreRead(q DatastoreMetricQuery) error {
	var err error
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return err
	}
	switch q.Kind {
	case "", DatastoreDatabase, DatastoreKeyValue, DatastoreService:
	default:
		return errUnknownDatastoreKind
	}
	q = q.normalized(s.Now())
	if _, err := checkReadWindow(q.Metric, q.Start, q.End, q.Resolution); err != nil {
		return err
	}
	if _, canPercentage := datastoreLimitMetric(q.Metric); q.Percentage && !canPercentage {
		return errPercentageNotApplicable
	}
	return nil
}

// checkEmptyMetricsFilters refuses, for a scope with no resource to list
// filter values of, what MetricsFilters refuses of any resource: an instance
// id's shape, the output fields, the statusCode and host cross-filters, and
// the window.
func (s *Service) checkEmptyMetricsFilters(q MetricsFiltersQuery) error {
	if err := checkInstanceIDs(q.Instances, q.Resources); err != nil {
		return err
	}
	start, err := s.capStart(q.Start, q.End)
	if err != nil {
		return err
	}
	if _, _, err := checkOutputFilters(q.OutputFilters); err != nil {
		return err
	}
	if _, err := normalizeStatusCodeFilters(q.StatusCodes); err != nil {
		return err
	}
	if _, err := normalizeHostFilters(q.Hosts); err != nil {
		return err
	}
	_, _, err = s.normalizeFilterWindow(start, q.End)
	return err
}

// checkEmptyPathFilterSuggestions refuses, for a scope with no service to
// suggest paths of, what PathFilterSuggestions refuses of any service: its
// statusCode, host and path filters, and the window.
func (s *Service) checkEmptyPathFilterSuggestions(q PathFilterSuggestionsQuery) error {
	start, err := s.capStart(q.Start, q.End)
	if err != nil {
		return err
	}
	if _, _, _, err := pathSuggestionFilters(q); err != nil {
		return err
	}
	_, _, err = s.normalizeFilterWindow(start, q.End)
	return err
}

// argumentsBeforeResource is the refusal a REST or MCP /metrics read answers
// before it reads, given scopeErr from resolving and authorizing its scope and
// parseErr from parsing its parameters (nil when the read may go on). Render
// judges a read's arguments
// before it looks up the resources the read names, and after the project or
// environment it names (read live 2026-12-22, w6/329): a resource that does
// not exist, or that the caller may not read, gives way to a refusal of the
// arguments. Such a refusal is the same for every resource, so it tells the
// caller nothing about the one named, and the scope has already been
// authorized, so a denied caller has left its denied row.
//
// parseErr, a parameter that did not parse, answers first on any scope, as
// Render's does, a scope that names nothing or a region alone included
// (savedsearch.IsScopeMissing, read live 2026-12-22, w6/337). judge refuses
// what a read of no resource refuses (the window, the step, the percentiles,
// the filters), on a read that names its resources alone. Any other refusal
// that is not a 404 or 403 (a scope too large, a store that is down) stands.
func argumentsBeforeResource(scopeErr error, scope savedsearch.ScopeRequest, parseErr error, judge func() error) error {
	if scopeErr == nil {
		return parseErr
	}
	// A project or environment it cannot find reads as its 404 does, an
	// environment outside the project included (savedsearch.ScopeNotFound).
	var lost *savedsearch.ScopeNotFound
	unread := errors.Is(scopeErr, core.ErrNotFound) || errors.Is(scopeErr, core.ErrForbidden) || errors.As(scopeErr, &lost)
	if parseErr != nil && (unread || savedsearch.IsScopeMissing(scopeErr)) {
		return parseErr
	}
	if !unread || scope.Project != "" || scope.Environment != "" {
		return scopeErr
	}
	if err := judge(); err != nil {
		return err
	}
	return scopeErr
}
