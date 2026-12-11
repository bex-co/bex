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
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// Render's GET /metrics/bandwidth-sources (w8/190): hourly bandwidth broken down
// by traffic source. bex meters the sources as Prometheus counters (egressquery),
// so each Render source is one source-narrowed bandwidth read:
//
//	http       Traefik's response bytes
//	websocket  the WebSocket meter
//	nat        direct egress (Render's NAT gateway; the egress meter), and
//	           all of a Postgres's or Key Value's (its public proxy's, w6/m868)
//	privatelink does not exist in bex and is omitted, as the spec allows
//	total      every source summed (the all-sources bandwidth read)
//
// Values are MiB per hour, the unit of the month-to-date figures (MonthToDateBandwidth).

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
	sources := []string{""}
	datastore := isDatastoreResource(res)
	if enriched {
		sources = trafficSources
		if datastore {
			sources = []string{trafficSourceNAT}
		}
	}
	out := []QuantileSeries{}
	for _, source := range sources {
		var series []MetricSeries
		var err error
		if datastore {
			series, err = s.datastoreAppMetricInWindow(ctx, q, res)
		} else {
			q.App, q.BandwidthSource = res, source
			series, err = s.metricsInWindow(ctx, q)
		}
		if err != nil {
			return nil, err
		}
		for _, ser := range series {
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

type bandwidthSourceSeries struct {
	Labels struct {
		Resource      string `json:"resource"`
		TrafficSource string `json:"trafficSource"`
	} `json:"labels"`
	Values []bandwidthSourcePoint `json:"values"`
}

type bandwidthSourcePoint struct {
	Timestamp int64   `json:"timestamp"`
	Value     float64 `json:"value"`
}

// bandwidthSources answers GET /v1/metrics/bandwidth-sources.
func (s *Service) bandwidthSources(w http.ResponseWriter, r *http.Request) {
	// The scope resolves (and authorizes) before the arguments are judged,
	// like metricQuery and MCP get_metrics: an unauthorized caller reads
	// 403/404, never a 400 naming which argument was wrong.
	resolved, err := s.resolveMetricScope(r.Context(), metricScopeFromQuery(r.URL.Query()), maxBandwidthSourceResources, keepMetricResource(MetricBandwidth))
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	scopeReq, q, err := parseMetricParams(r)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	// The floor holds for the window as requested, before the cap moves its
	// start: an omitted startTime opens it an hour before endTime, as the
	// read does (w34-routine/478).
	if q.normalized(s.Now()).Start.Before(bandwidthSourcesSince) {
		core.WriteErrStatus(w, http.StatusBadRequest, "bandwidth sources data is only available after 2025-03-09")
		return
	}
	// The order and the cap hold for the window as requested; the read then
	// widens it to the whole hours it touches.
	if q.Start, err = s.capStart(q.Start, q.End); err != nil {
		core.WriteErr(w, err)
		return
	}
	if resolved.IDs, err = s.namedResources(r.Context(), resolved, q.Start, q.End); err != nil {
		core.WriteErr(w, err)
		return
	}
	now := s.Now()
	q = q.normalized(now)
	if err := core.ValidateQueryRange(q.Start, q.End); err != nil {
		core.WriteErr(w, err)
		return
	}
	q.Metric = MetricBandwidth
	read := q
	read.Start, read.End, read.Resolution = hourlyRead(q.Start, q.End, now)
	// The widened reads skip Metrics' cap, so they name its verb themselves.
	ctx := core.WithAuditVerb(r.Context(), AuditVerbMetrics)
	out := []bandwidthSourceSeries{}
	skipUnreadable := resolved.Scoped && len(scopeReq.Resources) == 0
	for _, res := range resolved.IDs {
		if isDatastoreResource(res) {
			// A datastore's egress is one source, nat, so its total and its
			// nat series are the same read (w6/m868).
			series, err := s.datastoreAppMetricInWindow(ctx, read, res)
			if err != nil {
				if skipUnreadable && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden)) {
					continue
				}
				core.WriteErr(w, err)
				return
			}
			for _, source := range []string{"total", trafficSourceNAT} {
				out = append(out, bandwidthSourcesFor(res, source, read.Start, read.Resolution, series))
			}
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
			out = append(out, bandwidthSourcesFor(res, source.render, read.Start, read.Resolution, series))
		}
	}
	core.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

// hourlyRead is the stepped read under Render's hourly points (w8/414). It
// spans the UTC hours [start, end) touches, from the first one's start to the
// last one's end, and stops at now: the hour in progress is read so far. The
// step is bandwidthStep's, the one /metrics/bandwidth reads a window at, and
// divides an hour.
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

// bandwidthSourcesFor folds one source's stepped read into Render's hourly MiB
// points. Each point holds the step that ends at its timestamp, so its bytes
// belong to the UTC hour that step began in, and the point for an hour is
// stamped with the hour's start, as Render's example stamps whole hours
// (1709856000, 1709859600). The read's first point holds the step before from
// and is dropped. An hour with no point at all (before the service existed)
// has no entry; an hour with no traffic reads 0.
func bandwidthSourcesFor(resource, trafficSource string, from time.Time, step time.Duration, series []MetricSeries) bandwidthSourceSeries {
	var out bandwidthSourceSeries
	out.Labels.Resource, out.Labels.TrafficSource = resource, trafficSource
	hours := bandwidthHourTotals(from, step, series)
	out.Values = make([]bandwidthSourcePoint, 0, len(hours))
	for _, hour := range slices.Sorted(maps.Keys(hours)) {
		out.Values = append(out.Values, bandwidthSourcePoint{Timestamp: hour, Value: hours[hour] / bytesPerMiB})
	}
	return out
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
