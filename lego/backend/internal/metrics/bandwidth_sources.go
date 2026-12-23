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
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's GET /metrics/bandwidth-sources (w8/190): hourly bandwidth broken down
// by traffic source. bex meters the sources as Prometheus counters (egressquery),
// so each Render source is one source-narrowed bandwidth read:
//
//	http       Traefik's response bytes
//	websocket  the WebSocket meter
//	nat        direct egress (Render's NAT gateway; the egress meter)
//	privatelink does not exist in bex and is omitted, as the spec allows
//	total      every source summed (the all-sources bandwidth read)
//
// The answer is the series array every /metrics read answers (w2/m1156), as
// Render's live API answers it (w6/300): MiB per hour, as the month-to-date
// figures count them (MonthToDateBandwidth), a point for each hour with
// traffic, and a series for each source with any.
//
// Render's GET /metrics/bandwidth answers the same hours: its values are
// bandwidth-sources' total, hour by hour (read 2026-12-22, w6/317).
//
// Neither REST read answers a Postgres or Key Value (read live 2026-12-22,
// w6/318): /metrics/bandwidth refuses one as not a service
// (bandwidthNotAService), and bandwidth-sources answers it no series, even
// within the hour after its database sent traffic. Its egress stays on
// GraphQL, which Render's datastore Network Metrics card reads.
//
// A cron job is refused by /metrics/bandwidth too, and left out of its scoped
// reads (keepBandwidthService), while bandwidth-sources answers its egress,
// all of it nat (read live 2026-12-22, w6/330).

// bandwidthUnit is the unit Render's live bandwidth-sources and
// /metrics/bandwidth answer (read 2026-12-21 and 2026-12-22).
const bandwidthUnit = "mb"

// LabelService is the label Render's /metrics/bandwidth names the service by,
// before resource, both its id (read 2026-12-22, w6/317).
const LabelService = "service"

// bandwidthSourcesSince is when Render's traffic-source data begins; an earlier
// window is a 400, as Render's spec says.
var bandwidthSourcesSince = time.Date(2025, time.March, 9, 0, 0, 0, 0, time.UTC)

// maxBandwidthSourceResources is Render's cap (error code too_many_resources).
const maxBandwidthSourceResources = 30

// TooManyResourcesCode is Render's errorCode when a metrics read exceeds its
// resource cap (30 on bandwidth-sources, 50 on other /metrics/* endpoints).
const TooManyResourcesCode = savedsearch.TooManyResourcesCode

// bandwidthTrafficSources maps Render's trafficSource values onto the metric
// source each is read from; "" is the all-sources total.
var bandwidthTrafficSources = []struct{ render, metric string }{
	{"total", ""},
	{trafficSourceHTTP, trafficSourceHTTP},
	{trafficSourceWebSocket, trafficSourceWebSocket},
	{trafficSourceNAT, trafficSourceNAT},
}

// bandwidthSpecs are the egress sources a bandwidth request reads: every
// applicable one of its service's or datastore's, or only those of the
// requested traffic type.
func bandwidthSpecs(req RequestMetricsRequest) []egressquery.Spec {
	specs := egressquery.App(req.AppID, req.Routers, req.Direct)
	if req.DatastoreKind != "" {
		specs = egressquery.Datastore(req.AppID, req.DatastoreKind, true)
	}
	if req.BandwidthSource == "" {
		return specs
	}
	out := specs[:0:0]
	for _, spec := range specs {
		if trafficSourceOf(spec.Source) == req.BandwidthSource {
			out = append(out, spec)
		}
	}
	return out
}

// trafficSourceOf is the Render traffic type an egress source's bytes are. A
// Postgres's or Key Value's public proxy egress is Service-Initiated (nat), as
// a service's direct egress is: Render's service-metrics docs give HTTP
// Responses to web services and static sites and WebSocket Responses to web
// services, and only Service-Initiated, plain or over Private Link, to every
// service type (w6/m868).
func trafficSourceOf(source egressquery.Source) string {
	switch source {
	case egressquery.HTTP:
		return trafficSourceHTTP
	case egressquery.WebSocket:
		return trafficSourceWebSocket
	default:
		return trafficSourceNAT
	}
}

// Render's trafficSource values bex meters; privatelink has no bex source.
const (
	trafficSourceHTTP      = "http"
	trafficSourceWebSocket = "websocket"
	trafficSourceNAT       = "nat"
)

// trafficSources are the traffic types a service's bandwidth splits into.
var trafficSources = []string{trafficSourceHTTP, trafficSourceWebSocket, trafficSourceNAT}

// trafficDirectionEgress is the TRAFFIC_DIRECTION every bex bandwidth series
// carries: Render's Outbound Bandwidth chart keeps the series labelled egress.
const trafficDirectionEgress = "egress"

// graphQLBandwidth reads one resource after the requested window has been
// checked and capped. Only enriched reads label their individual traffic types.
func (s *Service) graphQLBandwidth(ctx context.Context, q MetricQuery, res string, enriched bool, completeThrough time.Time) ([]QuantileSeries, error) {
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	sources := []string{""}
	datastore := core.IsDatastoreResource(res)
	if enriched {
		sources = trafficSources
		if datastore {
			sources = []string{trafficSourceNAT}
		}
	}
	reads, err := readSources(sources, func(source string) ([]MetricSeries, error) {
		if datastore {
			return s.datastoreAppMetricInWindow(ctx, q, res)
		}
		read := q
		read.App, read.BandwidthSource = res, source
		return s.metricsInWindow(ctx, read)
	})
	if err != nil {
		return nil, err
	}
	out := []QuantileSeries{}
	for i, source := range sources {
		for _, ser := range reads[i] {
			if enriched {
				ser.SetLabel(LabelTrafficSource, source)
				ser.SetLabel(LabelTrafficDirection, trafficDirectionEgress)
			}
			if !completeThrough.IsZero() {
				ser.Points = completedBandwidthPoints(q, ser, completeThrough)
			}
			bandwidthInMB(&ser)
			out = append(out, QuantileSeries{MetricSeries: ser})
		}
	}
	return out, nil
}

// bandwidthSources answers GET /v1/metrics/bandwidth-sources.
func (s *Service) bandwidthSources(w http.ResponseWriter, r *http.Request) {
	// The scope resolves (and authorizes) first, and a resource the caller
	// cannot read gives way to the window's refusal, like metricQuery. The
	// floor below is judged after the resource, as Render judges it (read
	// live 2026-12-22, w6/329).
	scopeReq := metricScopeFromQuery(r.URL.Query())
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxBandwidthSourceResources, keepMetricResource(MetricBandwidth))
	if err == nil {
		resolved.IDs, err = s.namedResources(r.Context(), resolved)
	}
	_, q, parseErr := parseMetricParams(r)
	// An omitted startTime opens the window an hour before now, whatever
	// endTime says, so an endTime alone before 2025-03-09 is an empty window,
	// refused as one before the floor is judged (read live 2026-12-22, w6/316).
	now := s.Now()
	q = q.normalized(now)
	if refusal := argumentsBeforeResource(err, scopeReq, parseErr, func() error { return core.ValidateQueryRange(q.Start, q.End) }); refusal != nil {
		core.WriteErr(w, restNotFound(refusal))
		return
	}
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		core.WriteErr(w, err)
		return
	}
	// The floor holds for the window as requested, before the cap moves its
	// start (w34-routine/478).
	if q.Start.Before(bandwidthSourcesSince) {
		core.WriteErrStatus(w, http.StatusBadRequest, "bandwidth sources data is only available after 2025-03-09")
		return
	}
	read, last, err := s.bandwidthHours(q, now)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	// The widened reads skip Metrics' cap, so they name its verb themselves.
	ctx := core.WithAuditVerb(r.Context(), AuditVerbMetrics)
	out := []renderMetricSeries{}
	answer := func(res, source string, series []MetricSeries) {
		if values := hourlyMiB(read, last, series); len(values) > 0 {
			out = append(out, renderMetricSeries{
				Labels: []renderMetricLabel{{Field: LabelResource, Value: res}, {Field: LabelTrafficSource, Value: source}},
				Unit:   bandwidthUnit,
				Values: values,
			})
		}
	}
	skipUnreadable := resolved.Scoped && len(scopeReq.Resources) == 0
	for _, res := range resolved.IDs {
		if core.IsDatastoreResource(res) {
			// Authorized above, and answered no series, as Render answers a
			// Postgres that sent traffic within the hour (w6/318).
			continue
		}
		read.App = res
		for _, source := range bandwidthTrafficSources {
			read.BandwidthSource = source.metric
			series, err := s.metricsInWindow(ctx, read)
			if err != nil {
				if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
					break
				}
				core.WriteErr(w, err)
				return
			}
			answer(res, source.render, series)
		}
	}
	core.WriteJSON(w, http.StatusOK, out)
}

// hourlyRead is the stepped read under Render's hourly points (w8/414). It
// spans the UTC hours [start, end) touches (bandwidthHours passes whole
// hours, the ones Render answers), from the first one's start to the
// last one's end, and stops at now: the hour in progress is read so far. The
// step is bandwidthStep's, a bandwidth read's default, and divides an hour.
//
// An hourly step would not do: Prometheus evaluates at start+k*step, and each
// point holds the step that ends there, so the hour in progress showed only on
// a point after now, which w8/413's bound never reads, and the grid followed
// startTime instead of the clock.
//
// The read is at least one step long, so one that begins in the current
// hour's first minute, or after now, still authorizes the resource and then
// answers nothing: the transport stops at now (promQueryRange).
func hourlyRead(start, end, now time.Time) (from, to time.Time, step time.Duration) {
	from = start.UTC().Truncate(time.Hour)
	to = end.UTC().Add(time.Hour - 1).Truncate(time.Hour)
	if to.After(now) {
		to = now
	}
	step = bandwidthStep(from, to)
	if minimum := from.Add(step); to.Before(minimum) {
		to = minimum
	}
	return from, to, step
}

// bandwidthHours lays Render's hour grid over a REST bandwidth read, as
// /metrics/bandwidth and bandwidth-sources answer it: the UTC hours that begin
// within [startTime, endTime], each holding its whole hour, the one in
// progress so far. A start off the hour leaves out the hour it falls in, and
// an end on the hour keeps the hour it begins (read live 2026-12-21 and
// 2026-12-22, w6/300, w6/317). read is the stepped read under those hours
// (hourlyRead), whatever step q names, and last the start of the last one.
// When no hour begins in the window, read still runs, to authorize the
// resource, and answers nothing.
func (s *Service) bandwidthHours(q MetricQuery, now time.Time) (read MetricQuery, last time.Time, err error) {
	q = q.normalized(now)
	// The cap holds for the window as requested; the read then widens it to
	// the whole hours it touches.
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		return q, time.Time{}, err
	}
	first := q.Start.UTC().Add(time.Hour - 1).Truncate(time.Hour)
	last = q.End.UTC().Truncate(time.Hour)
	read = q
	read.Metric = MetricBandwidth
	read.Start, read.End, read.Resolution = hourlyRead(first, last.Add(time.Hour), now)
	return read, last, nil
}

// bandwidth answers GET /v1/metrics/bandwidth as Render's live API does (read
// 2026-12-22, w6/317): for each resource, one series of its hours
// (bandwidthHours) in MiB, bandwidth-sources' total, labelled service and
// resource. Render validates resolutionSeconds and then answers hours anyway.
func (s *Service) bandwidth(w http.ResponseWriter, r *http.Request) {
	// The scope resolves (and authorizes) first, and a resource the caller
	// cannot read gives way to the arguments' refusal, as on every /metrics
	// read (argumentsBeforeResource).
	scopeReq := metricScopeFromQuery(r.URL.Query())
	resolved, err := s.resolveMetricScope(r.Context(), scopeReq, maxMetricResources, keepBandwidthService)
	if err == nil {
		resolved.IDs, err = s.namedResources(r.Context(), resolved)
	}
	_, q, parseErr := parseMetricParams(r)
	if refusal := argumentsBeforeResource(err, scopeReq, parseErr, func() error {
		read, _, err := s.bandwidthHours(q, s.Now())
		if err != nil {
			return err
		}
		return s.checkMetricNonPlanArgs(read)
	}); refusal != nil {
		core.WriteErr(w, restNotFound(refusal))
		return
	}
	if err := checkFanOut(max(len(scopeReq.Resources), len(resolved.IDs)), 1, 1); err != nil {
		core.WriteErr(w, err)
		return
	}
	read, last, err := s.bandwidthHours(q, s.Now())
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	for i := range resolved.IDs {
		if err := s.bandwidthOfAService(r.Context(), resolved, i); err != nil {
			core.WriteErr(w, err)
			return
		}
	}
	if len(resolved.IDs) == 0 {
		if err := s.checkEmptyMetricRead(r.Context(), resolved.WorkspaceID, read); err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, []renderMetricSeries{})
		return
	}
	skipUnreadable := resolved.Scoped && len(scopeReq.Resources) == 0
	out := make([]renderMetricSeries, 0, len(resolved.IDs))
	for _, res := range resolved.IDs {
		series, err := s.hourlyBandwidth(r.Context(), read, last, res)
		if err != nil {
			if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
				continue
			}
			core.WriteErr(w, err)
			return
		}
		out = append(out, series)
	}
	core.WriteJSON(w, http.StatusOK, out)
}

// bandwidthNotAService is Render's /metrics/bandwidth answer to a resource the
// caller can read that its read does not answer, a 404 wherever the id sits
// among the ids and after the window is judged. The read looks every id up as
// a service, so a Postgres or Key Value is "not found: service: <id>" (read
// live 2026-12-22, w6/318), and a cron job, which it does not find at all,
// "not found: <id>" (read live 2026-12-22, w6/330). An id that exists nowhere
// keeps its own 404, which authorization answers first.
type bandwidthNotAService struct {
	id        string
	datastore bool
}

func (e bandwidthNotAService) Error() string {
	if e.datastore {
		return "not found: service: " + e.id
	}
	return "not found: " + e.id
}

func (e bandwidthNotAService) Unwrap() error { return core.ErrNotFound }

// bandwidthOfAService refuses a REST bandwidth read of resolved's i-th
// resource when it is a datastore or a cron job. A scope lists each
// resource's type; an id named alone is looked up unless its prefix says,
// because a cron job created before w35/m936 kept its srv- id. The caller has
// authorized the resource already.
func (s *Service) bandwidthOfAService(ctx context.Context, resolved savedsearch.ResolvedScope, i int) error {
	res := resolved.IDs[i]
	var typ string
	switch {
	case core.IsDatastoreResource(res):
		return bandwidthNotAService{id: res, datastore: true}
	case ids.Is(ids.CronJob, res):
		typ = appv1alpha1.TypeCronJob
	case resolved.Scoped:
		typ = resolved.Resources[i].Type
	default:
		app, err := s.AuthorizeApp(core.WithAuditVerb(ctx, AuditVerbMetrics), core.RelCanViewActivity, res)
		if err != nil {
			return err
		}
		typ = app.Spec.Type
	}
	if typ == appv1alpha1.TypeCronJob {
		return bandwidthNotAService{id: res}
	}
	return nil
}

// hourlyBandwidth is one service's /metrics/bandwidth series over read's
// hours through last, REST's and MCP get_metrics' bandwidth_usage, which
// Render's MCP server forwards from REST (render-mcp-server
// pkg/metrics/repo.go getBandwidthUsage). Render labels it with the service
// twice, service first, and answers a series with no values for a service
// that sent nothing. A source that failed its health check is still named in
// degraded_sources (ADR023 § Observability reads vs billing reads).
func (s *Service) hourlyBandwidth(ctx context.Context, read MetricQuery, last time.Time, res string) (renderMetricSeries, error) {
	// The widened read skips Metrics' cap, so it names its verb itself.
	ctx = core.WithAuditVerb(ctx, AuditVerbMetrics)
	read.App, read.BandwidthSource = res, ""
	series, err := s.metricsInWindow(ctx, read)
	if err != nil {
		return renderMetricSeries{}, err
	}
	out := renderMetricSeries{
		Labels: []renderMetricLabel{{Field: LabelService, Value: res}, {Field: LabelResource, Value: res}},
		Unit:   bandwidthUnit,
		Values: hourlyMiB(read, last, series),
	}
	for _, ser := range series {
		if degraded := ser.Labels[LabelDegradedSources]; degraded != "" {
			out.Labels = append(out.Labels, renderMetricLabel{Field: LabelDegradedSources, Value: degraded})
			break
		}
	}
	return out, nil
}

// hourlyMiB folds a stepped bandwidth read into Render's hourly MiB points for
// read's hours through last. Each point holds the step that ends at its
// timestamp, so its bytes belong to the UTC hour that step began in, and the
// point for an hour is stamped with the hour's start, as Render stamps them.
// The read's first point holds the step before its first hour and is dropped.
// An hour with no traffic has no point, as on Render, whose series skip such
// hours (w6/300, w6/317).
func hourlyMiB(read MetricQuery, last time.Time, series []MetricSeries) []renderMetricValue {
	hours := bandwidthHourTotals(read.Start, read.Resolution, series)
	values := make([]renderMetricValue, 0, len(hours))
	for _, hour := range slices.Sorted(maps.Keys(hours)) {
		if hour > last.Unix() || hours[hour] == 0 {
			continue
		}
		values = append(values, renderMetricValue{
			Timestamp: time.Unix(hour, 0).UTC().Format(time.RFC3339),
			Value:     hours[hour] / bytesPerMiB,
		})
	}
	return values
}

const bytesPerMiB = 1 << 20

// bandwidthHourTotals assigns each sample to the UTC hour when its step began.
func bandwidthHourTotals(from time.Time, step time.Duration, series []MetricSeries) map[int64]float64 {
	hours := map[int64]float64{}
	for _, ser := range series {
		for _, p := range ser.Points {
			at, err := time.Parse(time.RFC3339Nano, p.Timestamp)
			if err != nil {
				continue // every source stamps RFC 3339; an unparseable point has no place on a time axis
			}
			hour := at.Add(-step).Truncate(time.Hour)
			if hour.Before(from) {
				continue
			}
			hours[hour.Unix()] += p.Value
		}
	}
	return hours
}

// completedBandwidthPoints excludes the hour containing the query end.
func completedBandwidthPoints(q MetricQuery, series MetricSeries, completeThrough time.Time) []MetricPoint {
	hours := bandwidthHourTotals(q.Start, q.Resolution, []MetricSeries{series})
	points := make([]MetricPoint, 0, len(hours))
	for _, hour := range slices.Sorted(maps.Keys(hours)) {
		if hour >= completeThrough.Unix() {
			break
		}
		points = append(points, MetricPoint{
			Timestamp: time.Unix(hour, 0).UTC().Format(time.RFC3339),
			Value:     hours[hour],
		})
	}
	return points
}

// bandwidthInMB applies the GraphQL projection; the shared reads store bytes.
func bandwidthInMB(series *MetricSeries) {
	series.Unit = "MB"
	for i := range series.Points {
		series.Points[i].Value /= bytesPerMiB
	}
}
