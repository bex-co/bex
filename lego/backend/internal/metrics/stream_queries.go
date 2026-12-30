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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// StreamQuery is one instant PromQL read the metrics stream exporter makes
// for a service (w6/m1003, ADR129). It is built from the same matchers and
// expressions as the Render-shaped /metrics reads above, so a streamed value
// and a charted one cannot disagree about which pods or routers are the
// service's. Every result series carries `pod` (the instance) and, for HTTP
// reads, `router` and `code`.
type StreamQuery struct {
	// Name is Render's metric name (metrics-streams-reference), Unit its
	// OpenTelemetry unit.
	Name, Unit string
	// Cumulative marks a monotonic sum; the rest are gauges.
	Cumulative bool
	// Quantile, set for http.requests.latency, becomes the `quantile` attribute.
	Quantile string
	// HTTP marks a read whose series carry the router and status code.
	HTTP bool
	// Disk marks a read of the service's disk, a datastore-less volume.
	Disk bool
	// Constant is the value of a read answered from the spec rather than
	// Prometheus (a disk's capacity); Query is empty then.
	Constant float64
	Query    string
	// Attrs names the result labels that become the point's attributes:
	// Prometheus label to Render's attribute key (a datastore's datname is
	// database_name). A series with none carries none.
	Attrs map[string]string
}

// StreamHTTPWindow is the lookback of the latency quantiles.
const StreamHTTPWindow = 5 * time.Minute

// StreamServiceQueries are the reads for one running service: its pods'
// CPU, memory and network, and, when it has routers, its HTTP counters, and
// when it has a disk, the volume's usage and capacity. A static site, cron job
// or one-off job has no stream (Render emits no metrics for them): the caller
// does not ask.
func StreamServiceQueries(app *appv1alpha1.App, routers []string) []StreamQuery {
	ns, name := app.Namespace, app.Name
	pods := serviceContainers(ns, name)
	// A pod's network counters exist only on its pod-level row (container=""),
	// which PodNameMatcher's container!="" drops (production, w6/m1003 t004).
	podsOnly := fmt.Sprintf(`namespace=%q,pod=~%q,interface="eth0"`, ns, egressquery.PodNameRegex(name))
	res := time.Minute
	q := []StreamQuery{
		{Name: "render.service.cpu.limit", Unit: "{cpu}", Query: resourceLimitQuery(pods, "cpu")},
		{Name: "render.service.cpu.time", Unit: "s", Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (max by (pod, container) (container_cpu_usage_seconds_total{%s}))`, pods)},
		{Name: "render.service.memory.limit", Unit: "By", Query: resourceLimitQuery(pods, "memory")},
		{Name: "render.service.memory.usage", Unit: "By", Query: resourceUsageQuery(MetricMemory, pods, res)},
		{Name: "render.service.memory.rss", Unit: "By", Query: resourceUsageQuery(MetricMemoryRSS, pods, res)},
		{Name: "render.service.memory.cache", Unit: "By", Query: resourceUsageQuery(MetricMemoryCache, pods, res)},
		{Name: "render.service.network.transmit.bytes", Unit: "By", Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (container_network_transmit_bytes_total{%s})`, podsOnly)},
		{Name: "render.service.network.receive.bytes", Unit: "By", Cumulative: true,
			Query: fmt.Sprintf(`sum by (pod) (container_network_receive_bytes_total{%s})`, podsOnly)},
	}
	// The empty type is the legacy spelling of web_service (the operator's
	// isWebService, the API's normalizeType, the exporter's router lookup):
	// an untyped service with routers is served at the public edge, so it
	// streams HTTP reads like a web service does.
	if app.Spec.Type == appv1alpha1.TypeWebService || app.Spec.Type == "" {
		if matcher, ok := routerSelector(routers); ok {
			q = append(q,
				StreamQuery{Name: "render.service.http.requests.total", Unit: "{request}", Cumulative: true, HTTP: true,
					Query: fmt.Sprintf(`sum by (router, code) (%s{%s})`, requestCounters.requests, matcher)})
			for _, quantile := range []string{"0.50", "0.95", "0.99"} {
				q = append(q, StreamQuery{Name: "render.service.http.requests.latency", Unit: "s", HTTP: true, Quantile: quantile,
					Query: fmt.Sprintf(`histogram_quantile(%s, sum by (le, router, code) (rate(%s{%s}[%dm])))`,
						quantile, requestCounters.duration, matcher, int(StreamHTTPWindow.Minutes()))})
			}
		}
	}
	if app.Spec.Disk != nil {
		pvc := ServiceDiskPVCPattern(name)
		q = append(q,
			StreamQuery{Name: "render.service.disk.capacity", Unit: "By", Disk: true,
				Constant: float64(app.Spec.Disk.SizeGB) * BytesPerGiB},
			StreamQuery{Name: "render.service.disk.usage", Unit: "By", Disk: true,
				Query: fmt.Sprintf(`sum(kubelet_volume_stats_used_bytes{namespace=%q,persistentvolumeclaim=~%q})`, ns, pvc)})
	}
	return q
}

func routerSelector(routers []string) (string, bool) {
	return requestSelector(RequestMetricsRequest{Routers: routers})
}
