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
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// CPU interval aggregations other than the default AVG (MetricQuery.
// CPUAggregation).
const (
	cpuAggregationMax = "MAX"
	cpuAggregationMin = "MIN"
)

// parseCPUAggregation reads Render's CPU interval aggregation under the
// caller's parameter name — REST and GraphQL aggregationMethod, MCP
// cpuUsageAggregationMethod — so the three surfaces share one vocabulary and
// one refusal. Empty and AVG are the default ("").
func parseCPUAggregation(param, method string) (string, error) {
	switch m := strings.ToUpper(strings.TrimSpace(method)); m {
	case "", "AVG":
		return "", nil
	case cpuAggregationMax, cpuAggregationMin:
		return m, nil
	default:
		// The refusal names the parameter and its values, never the value
		// sent, which may be a secret pasted into the wrong field (w22/m1214).
		return "", fmt.Errorf("%w: %s must be one of AVG|MAX|MIN", core.ErrBadRequest, param)
	}
}

// checkCPUAggregation refuses a CPU interval aggregation on any metric but cpu,
// as Render scopes aggregationMethod to /metrics/cpu.
func checkCPUAggregation(metric, agg string) error {
	if agg != "" && metric != MetricCPU {
		return fmt.Errorf("%w: aggregationMethod applies only to cpu, not %s", core.ErrBadRequest, metric)
	}
	return nil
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

// cpuAggregationFor is agg for the cpu metric and "" for every other read that
// shares a funnel with it (limits, instance count).
func cpuAggregationFor(metric, agg string) string {
	if metric == MetricCPU {
		return agg
	}
	return ""
}
