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
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// maxInstanceBytes bounds the instance ids a read takes by their bytes in
// all, so a caller cannot pin the control plane with an unbounded selector
// list (w5/m89). Render bounds them where its metrics backend refuses a query
// too long, `invalid query syntax`, after every other refusal: of 31-byte ids
// of one service, cpu took 84, memory, memory-limit and disk-usage about 225,
// cpu-limit, disk-capacity and filters/application about 460 (14,782 bytes
// with a separator each), and active-connections of a service, which reads
// none, 1,596, up to the 414 of a 64 KiB request line (read live 2026-12-25,
// w6/406). bex takes every list each of those reads took (checkInstanceBytes).
const maxInstanceBytes = 16384

// Replica aggregate method values (Render aggregateAllMethod vocabulary).
const (
	replicaAggregateMin = "MIN"
	replicaAggregateMax = "MAX"
	replicaAggregateAvg = "AVG"
	// replicaAggregateSum adds the replicas up: GraphQL's aggregationMethod
	// SUM (Render's dashboard vocabulary, w2/m852); aggregateAllMethod does
	// not take it.
	replicaAggregateSum = "SUM"
)

// instanceFilterSupported reports whether an INSTANCE filter is meaningful for
// a metric. cpu/memory carry per-instance series and cpu_limit/memory_limit
// carry per-instance limit series (w5/m89 limit consumers); db/kv_connections
// carry per-instance backend counts (w34/m589 MCP parity). Every other metric
// (request metrics, instance_count, autoscale targets) has no per-instance
// axis, so an INSTANCE filter on it is a defined bad request (w5/m91).
func instanceFilterSupported(metric string) bool {
	switch metric {
	case MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit,
		MetricDBConnections, MetricKVConnections:
		return true
	default:
		return false
	}
}

// instanceFilterError refuses an instance selection in the name GraphQL's
// metrics queries give it, their INSTANCE filter. argument is the same refusal
// in the name get_metrics gives it, `instance`, which mcpMetricsError answers
// (w34-routine/582). REST judges its own `instance` before either
// (checkInstanceIDs, errInstanceNotAFilter).
type instanceFilterError struct {
	error
	argument error
}

func (e *instanceFilterError) Unwrap() error { return e.error }

// refuseInstanceFilter is the instanceFilterError whose sentence is filter on
// GraphQL and argument on get_metrics.
func refuseInstanceFilter(filter, argument string) error {
	return &instanceFilterError{
		error:    fmt.Errorf("%w: %s", core.ErrBadRequest, filter),
		argument: fmt.Errorf("%w: %s", core.ErrBadRequest, argument),
	}
}

// errInstanceFilterInapplicable refuses an instance selection on a metric
// without per-instance series.
var errInstanceFilterInapplicable = refuseInstanceFilter(
	"INSTANCE filter applies only to per-instance cpu/memory and connection metrics",
	"instance applies only to per-instance cpu/memory and connection metrics")

// checkInstanceFilter refuses an INSTANCE filter on a metric without
// per-instance series. A datastore read judges it before any store, so a
// refused filter costs no backend read.
func checkInstanceFilter(metric string, instances []string) error {
	if len(instances) > 0 && !instanceFilterSupported(metric) {
		return errInstanceFilterInapplicable
	}
	return nil
}

// validateInstanceSelection rejects a blank INSTANCE value. Omitted
// selection (nil/empty slice) means all instances and is valid. How many a
// read takes is judged where it reads them (checkInstanceBytes).
func validateInstanceSelection(instances []string) error {
	if i := slices.Index(instances, ""); i >= 0 {
		return refuseInstanceFilter("INSTANCE filter values must be non-empty", fmt.Sprintf("instance[%d] must be non-empty", i))
	}
	return nil
}

// errInstancesTooLong refuses instance ids of more than maxInstanceBytes in
// all, in the INSTANCE filter's name on GraphQL and the `instance` argument's
// on get_metrics. REST answers it in Render's words (restInstancesTooLong).
var errInstancesTooLong = refuseInstanceFilter(
	fmt.Sprintf("at most %d bytes of INSTANCE values per request", maxInstanceBytes),
	fmt.Sprintf("at most %d bytes of instance values per request", maxInstanceBytes))

// checkInstanceBytes refuses instance ids of more than maxInstanceBytes in
// all. A read judges it once every other refusal has held and before it
// reads, as Render's backend refuses the query it would send; a read with no
// series to read (active-connections of a service) does not judge it.
func checkInstanceBytes(instances []string) error {
	n := 0
	for _, id := range instances {
		n += len(id)
	}
	if n > maxInstanceBytes {
		return errInstancesTooLong
	}
	return nil
}

// instanceIDResource is the resource an instance id belongs to, and false for
// an id Render's live API refuses as malformed (read 2026-12-22, w6/336).
// Render takes `<prefix>-<id>-<slug>`, three hyphen-separated parts whose
// first two name the resource, and refuses any other shape. bex also takes
// `<resource>-<slug>` for each service of resources, whose id may be the name
// of a hand-applied App. A datastore's is judged by Render's shape alone, so
// a read replica's `dpg-…-ro-<key>-<slug>` is malformed, as Render's live
// reads answer it (read 2026-12-24, w6/371). The slug holds no hyphen, so one
// resource alone can match: a read may name thousands, repeats included
// (w6/459), beside thousands of instances.
func instanceIDResource(id string, resources []string) (string, bool) {
	if i := strings.LastIndex(id, "-"); i > 0 {
		if r := id[:i]; !core.IsDatastoreResource(r) && slices.Contains(resources, r) {
			return r, true
		}
	}
	if parts := strings.Split(id, "-"); len(parts) == 3 {
		return parts[0] + "-" + parts[1], true
	}
	return "", false
}

// postgresInstance reports whether id names an instance of a Postgres or of
// one of its read replicas: its first two hyphen-separated parts are a
// Postgres's id, as every id bex gives one's instances, and its pods' names,
// are.
func postgresInstance(id string) bool {
	parts := strings.SplitN(id, "-", 3)
	if len(parts) < 3 {
		return false
	}
	kind, _ := ids.KindOf(parts[0] + "-" + parts[1])
	return kind == ids.Postgres
}

// checkNoPostgresInstance refuses the first of instances that names a
// Postgres's instance. A Postgres's series name no instance on Render, which
// answers `invalid instance ID <id>` for an instance of one on cpu, memory,
// their limits, filters/application, disk-usage, disk-capacity and
// active-connections, whichever resource the read names (read live
// 2026-12-24 on a Postgres whose id has bex's two parts, w6/371). The id is
// repeated only when it is made of an id's characters (core.IDCharacters,
// ADR006).
func checkNoPostgresInstance(instances []string) error {
	for _, id := range instances {
		if !postgresInstance(id) {
			continue
		}
		if core.IDCharacters.MatchString(id) {
			return core.BadRequestSentence("invalid instance ID " + id)
		}
		return core.BadRequestSentence("invalid instance ID")
	}
	return nil
}

// checkInstanceIDs refuses what Render's filters/application refuses of its
// `instance` filter, before the window (w6/336): an id of no instance's shape,
// in Render's sentence.
func checkInstanceIDs(instances, resources []string) error {
	for _, id := range instances {
		if _, ok := instanceIDResource(id, resources); ok {
			continue
		}
		if core.IDCharacters.MatchString(id) {
			return core.BadRequestSentence("invalid instance id: " + id)
		}
		return core.BadRequestSentence("invalid instance id")
	}
	return nil
}

// parseReplicaAggregate maps aggregateAllMethod onto ReplicaAggregate and the
// legacy AggregateMax flag. Unknown methods error instead of being ignored.
// Empty method leaves both unset (raw per-instance series).
func parseReplicaAggregate(method string) (replica string, aggregateMax bool, err error) {
	switch method {
	case "":
		return "", false, nil
	case replicaAggregateMin, replicaAggregateAvg:
		return method, false, nil
	case replicaAggregateMax:
		// Preserve AggregateMax for existing limit callers; ReplicaAggregate
		// drives per-timestamp MAX when series carry instance labels.
		return replicaAggregateMax, true, nil
	default:
		return "", false, fmt.Errorf("%w: aggregateAllMethod must be MIN, MAX, or AVG", core.ErrBadRequest)
	}
}

// filterSeriesByInstances keeps the series of the pods the selectors name.
// A selector takes any form ids.MatchServiceInstance does (the public id, a
// lengthened one, Render's slug, the 20-character id bex issued before
// w4/m736, the legacy UID-derived id against live candidates, or a raw pod
// name), matched against each series' own pod and the live pods. A selector
// that names no pod, or two, keeps nothing: when nothing resolves the result
// is empty, never silently broadened to all instances (w5/m89).
func filterSeriesByInstances(resourceID string, selectors []string, series []MetricSeries, live []ids.InstanceCandidate) []MetricSeries {
	if len(selectors) == 0 {
		return series
	}
	pods := make([]string, 0, len(series))
	for _, ser := range series {
		pods = append(pods, seriesPod(ser))
	}
	want := map[string]bool{}
	for _, pod := range ids.ResolveInstanceSelectors(selectors, resourceID, instanceCandidates(live, pods)) {
		want[pod] = true
	}
	out := make([]MetricSeries, 0, len(series))
	for _, ser := range series {
		if want[seriesPod(ser)] {
			out = append(out, ser)
		}
	}
	return out
}

// instanceCandidates is live, with each pod's UID, and every other pod named.
func instanceCandidates(live []ids.InstanceCandidate, pods []string) []ids.InstanceCandidate {
	out := make([]ids.InstanceCandidate, 0, len(live)+len(pods))
	seen := make(map[string]bool, len(live)+len(pods))
	for _, c := range live {
		seen[c.Name] = true
		out = append(out, c)
	}
	for _, pod := range pods {
		if pod != "" && !seen[pod] {
			seen[pod] = true
			out = append(out, ids.InstanceCandidate{Name: pod})
		}
	}
	return out
}

// seriesPod is the pod a series' instance label was projected from, or the
// label itself for a series no projection named.
func seriesPod(ser MetricSeries) string {
	if ser.pod != "" {
		return ser.pod
	}
	return ser.Labels["instance"]
}

func seriesHaveInstanceLabels(series []MetricSeries) bool {
	for _, ser := range series {
		if ser.Labels["instance"] != "" {
			return true
		}
	}
	return false
}

// aggregateReplicasAtTimestamps combines selected per-instance series into one
// series holding MIN/MAX/AVG/SUM at each shared timestamp. Missing samples stay
// absent — no zero fill and no borrow from another timestamp (w5/m89).
func aggregateReplicasAtTimestamps(app, method string, series []MetricSeries) []MetricSeries {
	if len(series) == 0 {
		return series
	}
	unit := series[0].Unit
	type acc struct {
		min, max, sum float64
		n             int
	}
	byTS := map[string]*acc{}
	for _, ser := range series {
		for _, p := range ser.Points {
			a := byTS[p.Timestamp]
			if a == nil {
				a = &acc{min: p.Value, max: p.Value, sum: p.Value, n: 1}
				byTS[p.Timestamp] = a
				continue
			}
			if p.Value < a.min {
				a.min = p.Value
			}
			if p.Value > a.max {
				a.max = p.Value
			}
			a.sum += p.Value
			a.n++
		}
	}
	timestamps := make([]string, 0, len(byTS))
	for ts := range byTS {
		timestamps = append(timestamps, ts)
	}
	sort.Strings(timestamps)
	points := make([]MetricPoint, 0, len(timestamps))
	for _, ts := range timestamps {
		a := byTS[ts]
		var v float64
		switch method {
		case replicaAggregateMin:
			v = a.min
		case replicaAggregateMax:
			v = a.max
		case replicaAggregateAvg:
			v = a.sum / float64(a.n)
		case replicaAggregateSum:
			v = a.sum
		default:
			v = a.max
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if unit == unitPercentage {
			// An average or a sum of rounded percentages is rounded again.
			v = roundPercent(v)
		}
		points = append(points, MetricPoint{Timestamp: ts, Value: v})
	}
	return []MetricSeries{{
		Labels: map[string]string{"resource": app, "aggregate": method},
		Unit:   unit,
		Points: points,
	}}
}

// applyInstanceSelection runs after metric dispatch: optional INSTANCE filter,
// then replica MIN/MAX/AVG or the legacy latest-point AggregateMax collapse.
//
// Pipeline order (w5/m90): selection precedes aggregation, and normalization
// precedes aggregation — a percentage read arrives here already normalized per
// instance (resourceMetric divides each replica by its own trustworthy limit),
// so this step only filters and aggregates normalized values. It never divides
// an aggregate by one limit, fills missing samples with zeroes, or borrows
// across timestamps (aggregateReplicasAtTimestamps averages only the replicas
// present at each timestamp).
func applyInstanceSelection(q MetricQuery, series []MetricSeries, live []ids.InstanceCandidate) ([]MetricSeries, error) {
	if err := validateInstanceSelection(q.Instances); err != nil {
		return nil, err
	}
	if len(q.Instances) > 0 {
		// Eligibility is a property of the metric, not of the returned data:
		// an authorized empty cpu/memory (or supported limit) window must
		// succeed with no series rather than misreport a bad request (w5/m91).
		// A legacy caller that leaves Metric unset keeps the data-derived
		// check so existing unit probes without a metric still behave.
		if q.Metric != "" {
			if err := checkInstanceFilter(q.Metric, q.Instances); err != nil {
				return nil, err
			}
		} else if !seriesHaveInstanceLabels(series) {
			return nil, errInstanceFilterInapplicable
		}
		series = filterSeriesByInstances(q.App, q.Instances, series, live)
	}
	if q.ReplicaAggregate != "" && seriesHaveInstanceLabels(series) {
		return aggregateReplicasAtTimestamps(q.App, q.ReplicaAggregate, series), nil
	}
	if q.AggregateMax {
		return aggregateMaxSeries(q.App, series), nil
	}
	return series, nil
}
