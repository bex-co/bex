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
	"net/url"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's REST aggregationMethod (read live 2026-12-24, w6/m1168): every
// /metrics read but the three filter reads takes it, each with methods of its
// own, and refuses any other in one sentence of its own. NONE, or no value,
// answers every series with its labels; an accepted AVG, MIN or MAX on cpu,
// memory and postgres-database-size answers one series with no labels, at
// each timestamp the mean, least or greatest of the series the read covers,
// across every instance and resource. It is not a reduction within each step:
// with one instance all three read its values exactly.
//
// MCP get_metrics' cpuUsageAggregationMethod is the same parameter, which
// Render's MCP server sends to REST's cpu read when the call names one
// (render-oss/render-mcp-server pkg/metrics/repo.go getCpuUsage). GraphQL's
// aggregationMethod is Render's dashboard's instead, a ReplicaAggregate of
// each resource's instances (gqlAggregation, w2/m852).

// errAggregationOneValue is Render's REST refusal of more than one
// aggregationMethod, repeated or comma-separated, a blank one beside another
// included (read live 2026-12-24, w6/m1168).
var errAggregationOneValue = core.BadRequestSentence("field aggregationMethod only accepts one value")

// parseAggregationMethod reads a REST read's aggregationMethod as Render's
// live reads take it: one value, as sent, a blank one being none. More than
// one is errAggregationOneValue, a parameter that does not parse. The read
// takes the value upper-cased and not trimmed (Render reads `max` as `MAX`
// and ` max` as ` MAX`, restAggregation.refuse).
func parseAggregationMethod(v url.Values) (string, error) {
	values := v["aggregationMethod"]
	switch {
	case len(values) == 0:
		return "", nil
	case len(values) > 1 || strings.Contains(values[0], ","):
		return "", errAggregationOneValue
	}
	return values[0], nil
}

// restAggregation is how one REST /metrics read takes Render's
// aggregationMethod. Its zero value is a bex path Render does not serve,
// which reads no aggregationMethod, as it reads no parameter it does not name.
type restAggregation struct {
	// metric is the name Render's refusal gives the read's metric.
	metric string
	// methods are the methods the read takes, refusing any other; nil takes
	// any one value and reads it as none (http-latency).
	methods []string
	// collapse makes an accepted AVG, MIN or MAX answer one series with no
	// labels (collapseSeries).
	collapse bool
}

// The methods Render's reads take: every one takes NONE but http-requests,
// which takes SUM alone.
var (
	aggregationStats = []string{aggregationNone, replicaAggregateAvg, replicaAggregateMin, replicaAggregateMax}
	aggregationOnly  = []string{aggregationNone}
)

// restAggregations is, by REST path, how each /metrics read Render serves
// takes aggregationMethod (read live 2026-12-24, w6/m1168). Render's
// disk-usage and disk-capacity took AVG, MIN and MAX over one Postgres's disk
// and kept its series and its resource label, so they keep each resource's
// series; no read over two disks was observed (w6/403). replication-lag takes
// AVG beside NONE, and the reference Postgres had no replica to read it over,
// so it keeps each replica's series too. http-requests' SUM answers its series
// as they are. Render's task-runs reads take SUM alone; bex serves neither
// (Workflows are a non-goal).
var restAggregations = map[string]restAggregation{
	"cpu":                                    {metric: "CPU", methods: aggregationStats, collapse: true},
	"memory":                                 {metric: "MEMORY", methods: aggregationStats, collapse: true},
	"cpu-limit":                              {metric: "CPU_LIMIT", methods: aggregationOnly},
	"cpu-target":                             {metric: "CPU_TARGET", methods: aggregationOnly},
	"memory-limit":                           {metric: "MEMORY_LIMIT", methods: aggregationOnly},
	"memory-target":                          {metric: "MEMORY_TARGET", methods: aggregationOnly},
	"instance-count":                         {metric: "INSTANCES", methods: aggregationOnly},
	"http-requests":                          {metric: "HTTP_REQUESTS", methods: []string{replicaAggregateSum}},
	"http-latency":                           {metric: "HTTP_LATENCY"},
	"bandwidth":                              {metric: "BANDWIDTH", methods: aggregationOnly},
	"bandwidth-sources":                      {metric: "BANDWIDTH_SOURCES", methods: aggregationOnly},
	"disk-usage":                             {metric: "DISK_USAGE", methods: aggregationStats},
	"disk-capacity":                          {metric: "DISK_CAPACITY", methods: aggregationStats},
	"active-connections":                     {metric: "ACTIVE_CONNECTIONS", methods: aggregationOnly},
	"replication-lag":                        {metric: "REPLICATION_LAG", methods: []string{aggregationNone, replicaAggregateAvg}},
	"postgres-load":                          {metric: "DATABASE_LOAD", methods: aggregationOnly},
	"postgres-database-size":                 {metric: "DATABASE_SIZE", methods: aggregationStats, collapse: true},
	"postgres-replication-slot-active":       {metric: "DATABASE_REPLICATION_SLOT_ACTIVE", methods: aggregationOnly},
	"postgres-replication-slot-lag":          {metric: "DATABASE_REPLICATION_SLOT_LAG", methods: aggregationOnly},
	"postgres-replication-slot-retained-wal": {metric: "DATABASE_REPLICATION_SLOT_RETAINED_WAL", methods: aggregationOnly},
	"postgres-transaction-id-exhaustion":     {metric: "DATABASE_TRANSACTION_EXHAUSTION", methods: aggregationOnly},
	"postgres-transaction-id-exhaustion-limit": {metric: "DATABASE_TRANSACTION_EXHAUSTION_LIMIT", methods: aggregationOnly},
}

// parse is the aggregationMethod a read names (parseAggregationMethod), none
// on a path Render does not serve.
func (a restAggregation) parse(v url.Values) (string, error) {
	if a.metric == "" {
		return "", nil
	}
	return parseAggregationMethod(v)
}

// refuse is Render's refusal of a method the read does not take, the value
// sent upper-cased, judged after the scope's refusals and the instance and
// before a resource alone's 404 and the window (read live 2026-12-24,
// w6/m1168): `<METRIC> does not support aggregation method <V>`. It repeats
// the value only when the value sent is made of an id's characters in one
// case (core.IDCharacters, ADR006), as `max`, `MAX` and `bogus` are and a
// padded or mixed-case one is not.
func (a restAggregation) refuse(sent string) error {
	method := strings.ToUpper(sent)
	if sent == "" || a.methods == nil || slices.Contains(a.methods, method) {
		return nil
	}
	msg := a.metric + " does not support aggregation method"
	if lower := strings.ToLower(sent); core.IDCharacters.MatchString(lower) && (sent == lower || sent == method) {
		msg += " " + method
	}
	return core.BadRequestSentence(msg)
}

// answer is the series a read answers for the method sent, once refuse took
// it: on a read that collapses, AVG, MIN and MAX answer collapseSeries' one
// series; NONE, none and every other read answer series as they are.
func (a restAggregation) answer(sent string, series []MetricSeries) []MetricSeries {
	switch method := strings.ToUpper(sent); method {
	case replicaAggregateAvg, replicaAggregateMin, replicaAggregateMax:
		if a.collapse {
			return collapseSeries(method, series)
		}
	}
	return series
}

// collapseSeries is Render's REST answer to an accepted AVG, MIN or MAX: one
// series with no labels holding, at each timestamp, the mean, least or
// greatest value of the series present there, none filled in or borrowed from
// another timestamp (aggregateReplicasAtTimestamps). No series answers none.
func collapseSeries(method string, series []MetricSeries) []MetricSeries {
	if len(series) == 0 {
		return series
	}
	collapsed := aggregateReplicasAtTimestamps("", method, series)
	collapsed[0].Labels = nil
	return collapsed
}

// parseMCPCPUAggregation reads get_metrics' cpuUsageAggregationMethod: AVG,
// MAX or MIN, which its cpu read collapses as REST's aggregationMethod does,
// and none when it is empty, as Render's MCP server sends REST no
// aggregationMethod then. Its refusal names the parameter and its values,
// never the value sent, which may be a secret pasted into the wrong field
// (w22/m1214).
func parseMCPCPUAggregation(method string) (string, error) {
	switch m := strings.ToUpper(strings.TrimSpace(method)); m {
	case "", replicaAggregateAvg, replicaAggregateMax, replicaAggregateMin:
		return m, nil
	default:
		return "", fmt.Errorf("%w: cpuUsageAggregationMethod must be one of AVG|MAX|MIN", core.ErrBadRequest)
	}
}

// checkGroupBy refuses a request breakdown on a metric whose series do not
// carry its axis: a status code, method or request host, or a status code
// and host at once, on anything but the two request metrics. A host
// breakdown reads the request-log store, latency's as Render's live
// http-latency takes aggregateBy=host (read 2026-12-23, w6/351). A breakdown
// the read ignored answered the ungrouped series with a 200
// (w34-routine/280).
func checkGroupBy(metric, groupBy string) error {
	switch groupBy {
	case "":
		return nil
	case groupByHost, groupByStatus, groupByMethod, groupByStatusHost:
		if metric == MetricHTTPRequests || metric == MetricHTTPLatency {
			return nil
		}
		name := groupBy
		switch groupBy {
		case groupByStatus:
			name = "statusCode"
		case groupByStatusHost:
			name = "statusCode,host"
		}
		return fmt.Errorf("%w: aggregateBy=%s applies only to http_requests and http_latency", core.ErrBadRequest, name)
	default:
		return fmt.Errorf("%w: aggregateBy must group by status code, method or host", core.ErrBadRequest)
	}
}
