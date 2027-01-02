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
	"maps"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/kubernetes"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/types/podmetrics"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// source.go holds the production metrics backends — the domain depends only on
// the injected source function types, so it stays apiserver-thin and every read
// is faked in tests. The transport is thin; the tricky parts (quantity parsing,
// the PromQL builder, the Prometheus matrix parser) are pure and unit-tested.

// --- Resource metrics: metrics.k8s.io (metrics-server) ---

// NewResourceMetricsSource returns the production ResourceMetricsSource, reading
// PodMetrics from metrics-server's aggregated API (metrics.k8s.io/v1beta1).
func NewResourceMetricsSource(cs kubernetes.Interface) ResourceMetricsSource {
	return func(ctx context.Context, namespace, app string) ([]PodResourceUsage, error) {
		// Bound the read like every other upstream (codex round-8 #10): the
		// shared clientset carries no request deadline of its own, and a wedged
		// aggregated API would otherwise hold this handler indefinitely. (The
		// buffered DoRaw body has no size cap — an in-cluster platform service,
		// documented residual.)
		ctx, cancel := context.WithTimeout(ctx, core.UpstreamTimeout)
		defer cancel()
		raw, err := cs.Discovery().RESTClient().Get().
			AbsPath("/apis/metrics.k8s.io/v1beta1/namespaces", namespace, "pods").
			Param("labelSelector", core.PodLabelApp+"="+app).
			DoRaw(ctx)
		if err != nil {
			return nil, err
		}
		return podmetrics.Parse(raw)
	}
}

// --- Request metrics: Traefik scraped by Prometheus ---

// LabelDegradedSources is the reserved series label carrying the comma-joined
// egress sources whose health product failed inside the queried window
// (ADR023 § Observability reads vs billing reads). It rides the existing
// labels array so REST/GraphQL/MCP expose it without a schema change; absent
// means every applicable source was healthy for the whole window.
const LabelDegradedSources = "degraded_sources"

// LabelResource carries the public id or name the caller asked about, restored
// onto every series because aggregation commonly drops the selector labels.
const LabelResource = "resource"

// LabelMetric names which metric a series came from, so a multi-metric result
// stays distinguishable after the per-metric results are concatenated.
const LabelMetric = "metric"

// maxConcurrentSourceReads bounds the egress sources one bandwidth read asks
// Prometheus about at once: a web service has three.
const maxConcurrentSourceReads = 3

// readSources reads each of one bandwidth read's sources, at most
// maxConcurrentSourceReads at once, so the read waits for its slowest source
// and not for all of them in turn. The answers are in the sources' order and
// the error is the first source's that failed, as one after another they were.
func readSources[S, R any](sources []S, read func(S) (R, error)) ([]R, error) {
	out, errs := make([]R, len(sources)), make([]error, len(sources))
	var g errgroup.Group
	g.SetLimit(maxConcurrentSourceReads)
	for i, source := range sources {
		g.Go(func() error {
			out[i], errs[i] = read(source)
			return nil
		})
	}
	_ = g.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// NewPrometheusRequestSource returns the production RequestMetricsSource, backed
// by a Prometheus range query over Traefik's metrics. egress judges a bandwidth
// read's sources, and answers one on the hour's grid.
func NewPrometheusRequestSource(base string, hc *http.Client, egress *egressquery.Reader) RequestMetricsSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		// The health check reads the same bounded window as the range: over
		// minutes that have not happened, every source read as degraded (w8/413).
		var ok bool
		if req.End, ok = untilNow(req.Start, req.End); !ok {
			return []MetricSeries{}, nil
		}
		query := promQueryFor(req)
		if query == "" {
			return []MetricSeries{}, nil
		}
		wholeWindow := func() ([]MetricSeries, error) {
			return promQueryRange(ctx, hc, base, query, req.Start, req.End, stepSeconds(req.Resolution))
		}
		if req.Metric == MetricBandwidth {
			return bandwidthSeries(ctx, egress, req, wholeWindow)
		}
		return wholeWindow()
	}
}

// bandwidthSeries reads a bandwidth chart and judges its sources. A chart on the
// hour's grid comes from egress, which keeps the ended hours (w27/004), also one
// a plan's floor starts inside an hour (withinRetention). One off that grid has
// points of its own and runs its window's query.
//
// Interactive reads are best-effort (ADR023 § Observability reads vs billing
// reads, w1/m50): a source failing its health product (up gap, in-window
// counter reset, counter loss) no longer rejects the whole window — the series
// is served and the failing sources travel as the degraded_sources label so
// clients can annotate. The usage rollup keeps the strict gate.
func bandwidthSeries(ctx context.Context, egress *egressquery.Reader, req RequestMetricsRequest, wholeWindow func() ([]MetricSeries, error)) ([]MetricSeries, error) {
	type sourceRead struct {
		healthy bool
		bytes   []float64 // in each step
	}
	specs, step := bandwidthSpecs(req), stepSeconds(req.Resolution)
	byHour := egressquery.OnHourGrid(req.Start, step)
	reads, err := readSources(specs, func(spec egressquery.Spec) (read sourceRead, err error) {
		read.healthy, err = egress.Healthy(ctx, spec, req.End.Sub(req.Start), req.End)
		if err == nil && byHour {
			read.bytes, err = egress.Increases(ctx, spec, req.Start, req.End, step)
		}
		return read, err
	})
	if err != nil {
		return nil, err
	}
	var series []MetricSeries
	if byHour {
		points := make([]MetricPoint, len(reads[0].bytes))
		for i := range points {
			points[i].Timestamp = time.Unix(req.Start.Unix()+int64(i)*step, 0).UTC().Format(time.RFC3339)
			for _, read := range reads {
				points[i].Value += read.bytes[i]
			}
		}
		series = []MetricSeries{{Labels: map[string]string{}, Points: points}}
	} else if series, err = wholeWindow(); err != nil {
		return nil, err
	}
	var degraded []string
	for i, spec := range specs {
		if !reads[i].healthy {
			degraded = append(degraded, string(spec.Source))
		}
	}
	if len(degraded) > 0 {
		setLabelOnEach(series, LabelDegradedSources, strings.Join(degraded, ","))
	}
	return series, nil
}

// untilNow bounds a range read's end at now, and reports false for a range
// wholly in the future, which reads nothing. No metrics read returns a point
// after the request time (w4/644): a step after now reads the lookback's last
// samples again, and a zero fallback (`or vector(0)`) answers 0 there (w8/413).
func untilNow(start, end time.Time) (time.Time, bool) {
	if now := time.Now(); now.Before(end) {
		end = now
	}
	return end, !end.Before(start)
}

// promQueryRange runs one Prometheus query_range and parses the matrix reply —
// the shared transport under every Prometheus-backed metrics source, so each
// one is bounded at now (untilNow).
func promQueryRange(ctx context.Context, hc *http.Client, base, query string, start, end time.Time, step int64) ([]MetricSeries, error) {
	end, ok := untilNow(start, end)
	if !ok {
		return []MetricSeries{}, nil
	}
	u := fmt.Sprintf("%s/api/v1/query_range?%s", base, url.Values{
		"query": {query},
		"start": {strconv.FormatInt(start.Unix(), 10)},
		"end":   {strconv.FormatInt(end.Unix(), 10)},
		"step":  {strconv.FormatInt(step, 10)},
	}.Encode())
	return queryRangeMatrix(ctx, hc, u, "prometheus")
}

// queryRangeMatrix performs a query_range GET and parses the matrix reply. Both
// Prometheus and Loki return the identical {status, data:{resultType:"matrix",
// result:[{metric, values:[[unixSeconds, "value"]]}]}} envelope, so the Loki
// request-metrics source (w5/m58) reuses this parser after building its own URL.
// store names the backend for the transport error message only.
func queryRangeMatrix(ctx context.Context, hc *http.Client, u, store string) ([]MetricSeries, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if store == "loki" {
			return nil, lokiStatusError(resp)
		}
		return nil, fmt.Errorf("%s: status %d", store, resp.StatusCode)
	}
	var pr promRangeResponse
	if err := core.DecodeUpstreamJSON(resp.Body, &pr); err != nil {
		return nil, fmt.Errorf("decode %s response: %w", store, err)
	}
	return parsePromMatrix(pr)
}

func stepSeconds(res time.Duration) int64 {
	if res <= 0 {
		res = defaultResolution
	}
	return int64(res / time.Second)
}

// minRateLookback floors the rate() lookback of the CPU and latency-histogram
// reads. rate needs two samples inside its window, and cAdvisor and Traefik
// are scraped every 15s (deploy/gitops/base/prometheus.yaml), so the
// 30-minute preset's 15s step as the lookback returned an empty or sparse
// series for a mature, busy service (w4/214). Four scrape intervals ride out a
// skipped scrape. Raise this if the scrape interval grows.
const minRateLookback = 60

// rateLookbackSeconds is a rate() window: the query step, floored at
// minRateLookback. Only rates use it; per-bucket counts and byte windows keep
// the step, since widening those would count a request in several buckets.
func rateLookbackSeconds(res time.Duration) int64 {
	return max(stepSeconds(res), minRateLookback)
}

// cadvisorRate is the per-second rise of the cAdvisor counters selector names,
// over the window seconds before each point. cAdvisor reads a container every
// 10 to 20 seconds and stamps the sample itself, so a window holds few samples
// at uneven distances. rate() divides by the whole window, and where the last
// sample is far from its end it takes the container for stopped and makes up
// only half a distance: a steady load charted single points a third low, others
// with each read (w8-routine/645).
//
// So the rise between the two samples that were newest as the window began and
// as it ends is divided by the time between them. rate() still answers for a
// counter that is not there at both ends, one that began inside the window, has
// had no sample for a minute or started again: a short run then counts for its
// share of a coarse step, and a stopped instance's points end within a minute.
func cadvisorRate(selector string, window int64) string {
	return fmt.Sprintf(`((%[1]s - %[1]s offset %[2]ds >= 0) / (timestamp(%[1]s) - timestamp(%[1]s offset %[2]ds)) and count_over_time(%[1]s[%[3]ds]) or rate(%[1]s[%[2]ds]))`,
		selector, window, minRateLookback)
}

// --- Resource metrics history: cAdvisor scraped by Prometheus ---

// NewPrometheusResourceSource returns the production ResourceMetricsRangeSource
// — stepped cpu/memory/instance-count series via query_range over the cAdvisor
// series the kubernetes-cadvisor scrape job collects
// (deploy/gitops/base/prometheus.yaml). base/hc as NewPrometheusRequestSource.
func NewPrometheusResourceSource(base string, hc *http.Client) ResourceMetricsRangeSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		series, err := promQueryRange(ctx, hc, base, promResourceQueryFor(req), req.Start, req.End, stepSeconds(req.Resolution))
		if err != nil {
			return nil, err
		}
		// Rewrite Prometheus's label vocabulary into Core's: pod => instance,
		// plus the resource (App) tag every series carries. instance_count has
		// no pod label (it's a scalar count), so it keeps just resource.
		for i := range series {
			labels := map[string]string{"resource": req.App}
			if pod := series[i].Labels["pod"]; pod != "" {
				labels["instance"] = pod
			}
			series[i].Labels = labels
		}
		return series, nil
	}
}

// promResourceQueryFor builds the PromQL range query for a resource metric over
// cAdvisor's per-container series:
//
//   - cpu:            per-pod rate of container_cpu_usage_seconds_total (cores)
//   - memory:         per-pod sum of container_memory_working_set_bytes (bytes)
//   - instance_count: count of pods with live cAdvisor series, 0 where there
//     are none (ZeroWhenNone)
//
// kubelet metrics carry pod NAMES but not pod labels (there is no
// app.bex.co/app to match on), so an App's pods are matched by the Deployment
// pod-name shape — see egressquery.PodNameRegex, which owns both the
// untruncated <app>-<replicaset-hash>-<5-char-suffix> form and the single-
// segment name Kubernetes leaves once generateName truncates past 58 chars
// (w6/m110: the two-segment-only selector blanked Memory/CPU/Total Instances
// for every service whose object name crossed that threshold). Like the Traefik
// service selector this is a reconstruction from names, but fully anchored, so
// app "web" never matches a "web-api-…-…" pod.
// instanceLivenessSeconds is how recently a pod must have reported a cAdvisor
// sample to count as a live instance. The kubernetes-cadvisor job scrapes every
// 15s (deploy/gitops/base/prometheus.yaml), so 90s tolerates several missed
// scrapes while keeping a terminated pod out of the count roughly 3.3x sooner
// than Prometheus's 5m lookback did.
const instanceLivenessSeconds = 90

// bucketWindow is the range a memory or coarse instance-count point covers: the
// liveness window, or the step once the step is coarser, so no part of a step
// goes unread (a short cron run between two 300s points charted nothing,
// w4/m322 t010). Widening only past the liveness window keeps w4/644's fix: a
// stopped pod still draws at most the one point whose step it ran in.
func bucketWindow(res time.Duration) int64 {
	return max(stepSeconds(res), instanceLivenessSeconds)
}

// podCreatedLookback is how far back a pod's creation is read. A deleted pod's
// kube_pod_created series ends with it while its last cAdvisor samples still
// answer for Prometheus's 5m lookback (and instanceLivenessSeconds), so the
// window must outlast both. Limit: pod names come from generated suffixes; a
// same-named pod recreated inside the window (a StatefulSet's -0) would also
// match the predecessor's earlier creation and be dropped until it ages out.
const podCreatedLookback = "10m"

func promResourceQueryFor(req ResourceMetricsRangeRequest) string {
	containers := serviceContainers(req.Namespace, req.App)
	own := func(perPod string) string { return excludePodsBefore(perPod, req.Namespace, req.NotBefore) }
	switch req.Metric {
	case MetricMemory:
		return own(resourceUsageQuery(req.Metric, containers, req.Resolution))
	case MetricInstanceCount:
		count := mostInStep(own(livePods(egressquery.PodNameMatcher(req.Namespace, req.App))), req.Resolution)
		if req.ZeroWhenNone {
			return zeroWhereNone(count)
		}
		return count
	}
	return own(planCPUUsage(resourceUsageQuery(MetricCPU, containers, req.Resolution), containers, req.Free))
}

// planCPUUsage is a service's per-pod CPU usage stated against its plan
// (w8-routine/m1009, ADR053 § What a plan's CPU is worth). A Free instance
// runs under a CPU limit above the plan's figure, because a tenth of a CPU
// does less work on bex's servers than on Render's. Its usage reads as the
// plan's share of that limit, so an instance at its limit reads the plan's 0.1
// CPU and 100%. A pod whose limit is its request, any paid plan's, reads as it
// was measured.
//
// No point passes the plan's CPU, as none does on Render's chart. The operator
// takes a Free instance's limit down in the running pod when its node is full
// (controller.CPURoom), often seconds after its start. The minute that covers
// both then sets usage under the higher limit against the lower one, which is
// up to four times the plan without the bound. A pod kube-state-metrics has no
// series for yet has the bound when the service is free.
func planCPUUsage(perPod, containers string, free bool) string {
	unknown := perPod
	if free {
		cpu := resource.MustParse(tiers.Compute.Default().CPU)
		unknown = fmt.Sprintf(`clamp_max(%s, %g)`, perPod, cpu.AsApproximateFloat64())
	}
	return fmt.Sprintf(`clamp_max(%s / on(pod) %s, 1) * on(pod) %s or on(pod) %s`, perPod, podCPU(limitsSeries, containers), podCPU(requestsSeries, containers), unknown)
}

// The kube-state-metrics series podCPU reads, each written whole:
// scripts/obs-scrape-keep-check.sh finds a metric's readers by its name.
const (
	requestsSeries = "kube_pod_container_resource_requests"
	limitsSeries   = "kube_pod_container_resource_limits"
)

// podCPU is each pod's CPU in series, requestsSeries or limitsSeries, to state
// usage against. It is read over podCreatedLookback, because a deleted pod's
// last usage outlives its kube-state-metrics series, and the newest counts,
// because a Free instance's limit moves (planCPUUsage). The window ends a
// minute ahead: that scrape is once a minute, and a new pod's usage is known
// sooner.
func podCPU(series, containers string) string {
	return fmt.Sprintf(`sum by (pod) (max by (pod, container) (last_over_time(%s{%s,resource="cpu"}[%s] offset -1m)))`, series, containers, podCreatedLookback)
}

// planCPUSeconds is a service's per-pod CPU seconds stated against its plan,
// for a reader that takes their rate (the metrics stream). A sum must never
// fall or jump, and a Free instance's limit moves, so Prometheus adds its
// seconds up as they are used: bex:free_cpu_seconds_total, in
// deploy/gitops/base/rules/alerting_rules.yml. Any other instance's are sent
// as they were measured. A Free service's pod has none until its limit is
// known.
func planCPUSeconds(app *appv1alpha1.App, containers string) string {
	stated := fmt.Sprintf(`sum by (pod) (bex:free_cpu_seconds_total{namespace=%q,pod=~%q})`, app.Namespace, egressquery.PodNameRegex(app.Name))
	measured := fmt.Sprintf(`sum by (pod) (max by (pod, container) (container_cpu_usage_seconds_total{%s}))`, containers)
	if !core.PaidPlan(app.RunningTier()) {
		measured = fmt.Sprintf(`(%s and on(pod) (%s == on(pod) %s))`, measured, podCPU(requestsSeries, containers), podCPU(limitsSeries, containers))
	}
	return fmt.Sprintf(`%s or on(pod) %s`, stated, measured)
}

// livePods is the pods of matchers an instance count counts, a sample each.
//
// The `sum by (pod)` already reduces a pod's (possibly duplicated) container
// series to one series per pod, so counting pods is unaffected by the restart
// double-count resourceUsageQuery guards against: no per-container max needed.
//
// Only pods that actually reported inside instanceLivenessSeconds count, never
// pods merely carried forward by Prometheus's 5m lookback (w4/m110 t002). An
// instant selector at each range step resolves every series whose LAST sample
// is up to 5 minutes old, so for five minutes after any rollout the terminated
// pods were counted alongside the live one and a 1-replica service read 4
// instances decaying to 1 with nothing changing. A range selector has no
// lookback: `count_over_time` over a window a few scrapes wide sees a
// terminated pod only until its last sample ages out. Unlike the per-pod
// cpu/memory gauges — where a stale point merely extends a line — staleness on
// a *count* invents instances, so this is the one query that must be
// liveness-gated.
func livePods(matchers string) string {
	return fmt.Sprintf(`sum by (pod) (count_over_time(container_memory_working_set_bytes{%s}[%ds])) > 0`, matchers, instanceLivenessSeconds)
}

// mostInStep counts the live pods, a sample each. Over a coarse step it is the
// most instances live at once inside it, not a count over the whole step, since
// sequential runs in one step never add up to instances that did not run
// together.
func mostInStep(live string, resolution time.Duration) string {
	count := fmt.Sprintf(`count(%s)`, live)
	if window := bucketWindow(resolution); window > instanceLivenessSeconds {
		return fmt.Sprintf(`max_over_time((%s)[%ds:%ds])`, count, window, scrapeSubstep)
	}
	return count
}

// zeroWhereNone answers 0 where an instance count has no sample, as Render
// answers a suspended Postgres (read live 2026-12-27, w6/455) and web service
// (2026-12-28, w6/479), and keeps the gap where everyNodeScraped has none
// either. It takes the count of the whole step (mostInStep), so a step is 0
// when nothing ran in it and every node was read as it ended.
func zeroWhereNone(count string) string {
	return fmt.Sprintf(`%s or 0 * (%s)`, count, everyNodeScraped)
}

// nodeScrapedSeconds is how recently every node's cAdvisor must have answered a
// scrape for a silent pod to count as stopped (everyNodeScraped). It is well
// inside instanceLivenessSeconds because a pod's samples carry cAdvisor's own
// time, up to about 20 seconds before the scrape's: over the same 90 seconds, a
// running pod's last sample ran out before its node's last scrape as an outage
// began, and the count read 0 (production's outages, w6/479). It tolerates two
// missed 15s scrapes.
const nodeScrapedSeconds = instanceLivenessSeconds / 2

// everyNodeScraped has a sample only where every node's cAdvisor answered a
// scrape inside nodeScrapedSeconds: there an instance that reported nothing was
// not running, and anywhere else it is unknown. No target failed throughout,
// and none of the nodes kube-state-metrics lists is without a sample. The
// second half is what holds as Prometheus starts: the nodes' first scrapes
// spread over some 15 seconds, and those that have one would answer for the
// rest (one of 17 nodes, in production).
var everyNodeScraped = fmt.Sprintf(`min(%[1]s) == 1 and count(kube_node_info) == count(kube_node_info and on(node) %[1]s)`,
	fmt.Sprintf(`max_over_time(up{job="kubernetes-cadvisor"}[%ds])`, nodeScrapedSeconds))

// serviceContainers selects a service's own containers: its pods
// (egressquery.PodNameMatcher) without the platform's edge-cache sidecar,
// whose usage and limits are never the service's, as on Render, where the
// cache runs on the CDN (w3/m487). podmetrics.Parse and podResourceLimits
// leave it out alike. Total Instances counts pods, not containers, so it keeps
// PodNameMatcher, which the usage meter bills instance-seconds by.
func serviceContainers(namespace, app string) string {
	return egressquery.PodNameMatcher(namespace, app) + fmt.Sprintf(`,container!=%q`, appv1alpha1.EdgeCacheContainer)
}

// excludePodsBefore drops from a per-pod expression the pods created before
// notBefore. Pod names cannot tell an App from an earlier one of the same
// name, but kube-state-metrics knows each pod's creation: drop the pods known
// to predate the App (w8/m124). `unless`, not `and`, so a pod KSM has no
// series for still charts rather than vanishing. The creation is read over
// podCreatedLookback, so a predecessor deleted moments ago stays out. A zero
// notBefore keeps every pod.
func excludePodsBefore(perPod, namespace string, notBefore time.Time) string {
	if notBefore.IsZero() {
		return perPod
	}
	return fmt.Sprintf(`(%s) unless on(pod) (last_over_time(kube_pod_created{namespace=%q}[%s]) < %d)`, perPod, namespace, podCreatedLookback, notBefore.Unix())
}

// resourceUsageQuery is the per-pod cpu (cores) or memory (bytes) usage over
// cAdvisor for pods matched by matchers — a service's (promResourceQueryFor)
// or a datastore's (promDatastoreResourceQuery). memory is the working set; a
// datastore's memory_rss and memory_cache read the same way from cAdvisor's
// resident set and page cache (memoryGauges, w6/m871). cpu is the plain mean
// over its lookback (cadvisorRate): Render's aggregationMethod combines the
// series a read answers, not the samples within each step (restAggregation,
// w6/m1168).
func resourceUsageQuery(metric, matchers string, resolution time.Duration) string {
	if gauge, ok := memoryGauges[metric]; ok {
		// `max by (pod, container)` before the sum collapses cAdvisor's DUPLICATE
		// series for one container across a restart: while a container is being
		// OOM-killed and its replacement starts, cAdvisor briefly reports BOTH
		// instances (same pod + container labels, different cgroup id), so a bare
		// `sum by (pod)` added the dying and the new instance and read ABOVE the
		// pod's real working set — a Guaranteed 512Mi App momentarily showed
		// ~745 MiB (~145% against the enforced limit) at every OOM restart, which
		// read as an enforcement gap when the limit was in fact being applied
		// (w4/050, confirmed on prod: single-instance peak 508.9 MiB vs the
		// double-counted 743 MiB, and per-pod instance count reaching 2). Taking
		// the per-container max first yields one truthful value per running
		// container; the outer sum still adds genuinely distinct containers.
		//
		// `last_over_time` over the liveness window, not an instant selector:
		// cAdvisor's samples carry their own timestamps, so a stopped pod gets
		// no staleness marker and an instant selector kept drawing its last
		// value for Prometheus's five-minute lookback after every rollout
		// (w4/644). A range selector has no lookback, and sharing the instance
		// count's window keeps the memory lines and Total Instances in step.
		return fmt.Sprintf(`sum by (pod) (max by (pod, container) (last_over_time(%s{%s}[%ds])))`,
			gauge, matchers, bucketWindow(resolution))
	}
	// cpu. Same cAdvisor restart double-count guard as memory: dedupe a
	// container's overlapping instances before summing across containers
	// (w4/050).
	return fmt.Sprintf(`sum by (pod) (max by (pod, container) (%s))`,
		cadvisorRate(fmt.Sprintf(`container_cpu_usage_seconds_total{%s}`, matchers), rateLookbackSeconds(resolution)))
}

// memoryGauges is the cAdvisor gauge each memory metric reads: Render's three
// Memory lines on a Postgres or Key Value page, Working set, Resident set size
// (RSS) and Page cache (w6/m871).
var memoryGauges = map[string]string{
	MetricMemory:      "container_memory_working_set_bytes",
	MetricMemoryRSS:   "container_memory_rss",
	MetricMemoryCache: "container_memory_cache",
}

// scrapeSubstep is the subquery resolution of a coarse instance-count read:
// the cAdvisor scrape interval (deploy/gitops/base/prometheus.yaml), the
// finest grain a sample can change at.
const scrapeSubstep = 15

// ResourceLimitRangeRequest is the backend-neutral per-instance limit-history
// ask handed to a ResourceLimitRangeSource — the limit sibling of
// ResourceMetricsRangeRequest. The source owns the query language; the service
// only resolves defaults and delegates.
type ResourceLimitRangeRequest struct {
	Namespace  string
	App        string
	Metric     string // cpu | memory (the usage metric whose denominator is wanted)
	Start, End time.Time
	Resolution time.Duration
}

// ResourceLimitRangeSource returns stepped per-instance limit series for an App
// over a time range (kube-state-metrics scraped by Prometheus) — one series
// per pod holding that pod's own configured limit in absolute units (cores for
// cpu, bytes for memory), labeled exactly like a ResourceMetricsRangeSource
// result (instance = raw pod name). When non-nil, percentage mode joins each
// usage sample against the limit observed at that same timestamp; nil => the
// service falls back to the pods' current spec limits (documented assumption).
type ResourceLimitRangeSource func(ctx context.Context, req ResourceLimitRangeRequest) ([]MetricSeries, error)

// NewPrometheusResourceLimitSource returns the production
// ResourceLimitRangeSource — stepped per-pod limit history via query_range over
// kube-state-metrics' kube_pod_container_resource_limits (the
// deploy/gitops/base/prometheus.yaml kube-state-metrics job scrapes it
// cluster-wide, so no new scrape config is needed). base/hc as
// NewPrometheusRequestSource.
func NewPrometheusResourceLimitSource(base string, hc *http.Client) ResourceLimitRangeSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req ResourceLimitRangeRequest) ([]MetricSeries, error) {
		q := promLimitQueryFor(req)
		if q == "" {
			return []MetricSeries{}, nil
		}
		series, err := promQueryRange(ctx, hc, base, q, req.Start, req.End, stepSeconds(req.Resolution))
		if err != nil {
			return nil, err
		}
		// Same vocabulary as NewPrometheusResourceSource: pod => instance,
		// plus the resource (App) tag every series carries.
		for i := range series {
			labels := map[string]string{"resource": req.App}
			if pod := series[i].Labels["pod"]; pod != "" {
				labels["instance"] = pod
			}
			series[i].Labels = labels
		}
		return series, nil
	}
}

// promLimitQueryFor builds the PromQL range query for one App's per-pod limit
// history: the kube-state-metrics limit series of the service's own containers
// (serviceContainers) summed by pod, so multi-container pods report the same
// total the pod-spec reader (podResourceLimits) sums. resource="cpu" reports
// cores, resource="memory" bytes — matching the usage series' absolute units,
// so the service divides without conversion. Non cpu/memory metrics have no limit denominator and
// yield no query.
func promLimitQueryFor(req ResourceLimitRangeRequest) string {
	containers := serviceContainers(req.Namespace, req.App)
	switch req.Metric {
	case MetricCPU:
		return planCPUQuery(containers)
	case MetricMemory:
		return resourceLimitQuery(containers, "memory")
	}
	return ""
}

// planCPUQuery is the CPU limit of a service's pods as every surface states
// it: the plan's figure, which is the pod's request. The container's own limit
// may be higher (planCPUUsage).
func planCPUQuery(containers string) string {
	return fmt.Sprintf(`sum by (pod) (kube_pod_container_resource_requests{%s,resource="cpu"})`, containers)
}

// resourceLimitQuery is the per-pod configured limit (kube-state-metrics) of
// resource ("cpu" cores or "memory" bytes) for pods matched by matchers.
func resourceLimitQuery(matchers, resource string) string {
	return fmt.Sprintf(`sum by (pod) (kube_pod_container_resource_limits{%s,resource=%q})`, matchers, resource)
}

// promQueryFor builds the PromQL range query for a request metric over Traefik's
// counters, selected by the App's exact router identities (requestCounters), as
// bandwidth is, so shared backends remain attributable. Traefik's
// Prometheus counters carry no host or path labels (the router label is a name,
// not a matched Host()/PathPrefix() value), so a host/path-filtered read is never
// routed here — it goes to the Loki request-metrics source instead (w5/m58); this
// builder ignores RequestMetricsRequest.Host/Path.
//
// The [Ns] lookback on increase/rate/count_over_time is always stepSeconds
// (req.Resolution) — the same value passed as query_range's step — so each
// sample covers exactly one bucket. Widening or narrowing that window relative
// to the step would double-count or drop traffic at the seams.
func promQueryFor(req RequestMetricsRequest) string {
	if req.Metric == MetricBandwidth {
		// Per-bucket bytes (increase over the step), matching month-to-date and
		// usage metering — see docs/render-artifacts/metrics-page.md (w4/m108).
		return egressquery.SumIncreases(bandwidthSpecs(req), stepSeconds(req.Resolution))
	}
	selector, ok := requestSelector(req)
	if !ok {
		return ""
	}
	counters := requestCounters
	sel := []string{selector}
	// The counters keep no line to read a code from, so one that a class
	// stands for is answered by its class.
	if c, _ := statusLabelPattern(req.StatusCodes); c != "" {
		sel = append(sel, fmt.Sprintf(`code=~%q`, c))
	}
	matchers := strings.Join(sel, ",")
	window := fmt.Sprintf("%ds", stepSeconds(req.Resolution))

	switch req.Metric {
	case MetricHTTPLatency:
		by := "le"
		if g := groupLabel(req.GroupBy); g != "" {
			by += "," + g
		}
		return fmt.Sprintf(`histogram_quantile(%s, %s)`,
			strconv.FormatFloat(req.Quantile, 'g', -1, 64),
			sumRate(counters.duration, matchers, fmt.Sprintf("%ds", rateLookbackSeconds(req.Resolution)), by))
	default: // http_requests — per-bucket request count (unit: count), not req/s
		return sumIncrease(counters.requests, matchers, window, groupLabel(req.GroupBy))
	}
}

// requestCounters are Traefik's per-ROUTER counters, read under the App's own
// Ingress routers. A request belongs to the App whose public route answered
// it, whichever backend did: its own pods, the wake activator holding a Free
// service's request after sleep and answering its first deploy, or the
// maintenance page — a per-Service selector named only the first, so Response
// Times missed an 11.8 s cold-start wake and the Status Code picker the
// activator's 503s (w4/559). A static site has no Service of its own at all:
// ADR029 points its Ingress at the shared static-server (w4/m113). The router
// series carry `code`, `method` and `le` as the service series do (verified
// 2026-09-18 against the production Prometheus's /api/v1/series), and the
// request log attributes a line by the same Ingress. From bex.61 `code` takes
// the values of the request log's `status` label (core.RequestStatusLabel,
// deploy/traefik/traefik-patches/0026), and a gRPC answer's its gRPC status.
var requestCounters = struct{ requests, duration string }{
	requests: "traefik_router_requests_total",
	duration: "traefik_router_request_duration_seconds_bucket",
}

// requestSelector is the App's router matcher, and whether a query can be
// built at all. ok=false when the App has no resolved routers. That MUST NOT
// degrade into a router-less match: an empty router matcher would select every
// router in the cluster and serve one tenant another tenant's request counts.
// An empty query yields an empty series.
func requestSelector(req RequestMetricsRequest) (string, bool) {
	matcher := egressquery.RouterMatcher(req.Routers)
	if matcher == "" {
		return "", false
	}
	return fmt.Sprintf(`router=~%q`, matcher), true
}

// sumIncrease builds sum(increase(counter[window])) — the per-bucket count for
// http_requests. Prometheus increase() extrapolates over a partial leading
// bucket (a window that starts mid-scrape); we accept that fractional count
// rather than clamping, so Σ values over a full window stay within ±1 bucket of
// the true total. Do not "fix" a fractional sample back into a rate.
func sumIncrease(metric, matchers, window, by string) string {
	if by != "" {
		return fmt.Sprintf(`sum(increase(%s{%s}[%s])) by (%s)`, metric, matchers, window, by)
	}
	return fmt.Sprintf(`sum(increase(%s{%s}[%s]))`, metric, matchers, window)
}

// sumRate builds sum(rate(...)). Remaining caller: http_latency's
// histogram_quantile path (still a per-second density over buckets). Do not
// copy-paste this for a count-unit metric — use sumIncrease / egressquery.Increase.
func sumRate(metric, matchers, window, by string) string {
	if by != "" {
		return fmt.Sprintf(`sum(rate(%s{%s}[%s])) by (%s)`, metric, matchers, window, by)
	}
	return fmt.Sprintf(`sum(rate(%s{%s}[%s]))`, metric, matchers, window)
}

// maxStatusCodeFilters bounds STATUS_CODE / statusCode filter cardinality so a
// caller cannot hand Prometheus or Loki an unbounded alternation regex.
const maxStatusCodeFilters = 64

// codesMatcher turns Render statusCode filters into a Prometheus `code` or Loki
// `status` regex. A single value stays bare (`5..` or `500`) so single-value
// queries remain byte-identical; multiple values compile into an anchored OR
// regex such as `^(4..|500|502)$`. Any invalid input yields "".
func codesMatcher(statusCodes []string) string {
	normalized, err := normalizeStatusCodeFilters(statusCodes)
	if err != nil || len(normalized) == 0 {
		return ""
	}
	if len(normalized) == 1 {
		return statusCodePattern(normalized[0])
	}
	parts := make([]string, len(normalized))
	for i, s := range normalized {
		parts[i] = statusCodePattern(s)
	}
	return "^(" + strings.Join(parts, "|") + ")$"
}

func statusCodePattern(normalized string) string {
	if normalized[1] == 'x' {
		return string(normalized[0]) + ".."
	}
	return normalized
}

// normalizeStatusCodeFilters validates, normalizes (lowercase/trim), and
// deduplicates a statusCode filter list while preserving order. Any invalid
// member or list past maxStatusCodeFilters fails the whole request before
// reaching a metrics backend.
func normalizeStatusCodeFilters(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > maxStatusCodeFilters {
		return nil, fmt.Errorf("%w: at most %d statusCode values per request", core.ErrBadRequest, maxStatusCodeFilters)
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		s, ok := normalizeStatusCodeFilter(raw)
		if !ok {
			return nil, fmt.Errorf("%w: statusCode must be a three-digit HTTP status or a class such as 5xx", core.ErrBadRequest)
		}
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// normalizeStatusCodeFilter accepts only the closed Render status-filter
// grammar. Builders also call it defensively so an adapter cannot accidentally
// turn an unvalidated string into PromQL or LogQL syntax.
func normalizeStatusCodeFilter(statusCode string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(statusCode))
	if s == "" {
		return "", true
	}
	if len(s) != 3 || s[0] < '1' || s[0] > '5' {
		return "", false
	}
	if s[1] == 'x' && s[2] == 'x' {
		return s, true
	}
	if s[1] < '0' || s[1] > '9' || s[2] < '0' || s[2] > '9' {
		return "", false
	}
	return s, true
}

// groupLabel maps a Render groupBy onto a Traefik service-metric label.
func groupLabel(groupBy string) string {
	switch strings.ToLower(groupBy) {
	case "status", "code":
		return "code"
	case "method":
		return "method"
	default:
		return ""
	}
}

// promStatusSuccess is Prometheus's "status" field on a successful response.
const promStatusSuccess = "success"

// promRangeResponse is the subset of Prometheus's query_range result bex reads.
type promRangeResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Values [][]any           `json:"values"` // [ [unixSeconds(float), "value"(string)], ... ]
		} `json:"result"`
	} `json:"data"`
}

// --- Month-to-date bandwidth ---

// NewMonthToDateBandwidthSource returns the production composed egress
// source. Best-effort (ADR023 § Observability reads vs billing reads, w1/m50):
// a source failing its health product still contributes whatever its counters
// recorded — chart-grade, not billing-grade — and is named in the returned
// degraded list instead of rejecting the whole month. A Postgres's or Key
// Value's proxy egress is its NAT category (w6/m868).
func NewMonthToDateBandwidthSource(egress *egressquery.Reader) MonthToDateBandwidthSource {
	type month struct {
		bytes   float64
		healthy bool
	}
	return func(ctx context.Context, specs []egressquery.Spec, since, at time.Time) (BandwidthBytes, []string, error) {
		if !at.After(since) {
			return BandwidthBytes{}, nil, nil
		}
		months, err := readSources(specs, func(spec egressquery.Spec) (m month, err error) {
			m.bytes, m.healthy, err = egress.MonthToDate(ctx, spec, since, at)
			return m, err
		})
		if err != nil {
			return BandwidthBytes{}, nil, err
		}
		var out BandwidthBytes
		var degraded []string
		for i, spec := range specs {
			if !months[i].healthy {
				degraded = append(degraded, string(spec.Source))
			}
			switch spec.Source {
			case egressquery.HTTP:
				out.HTTP += months[i].bytes
			case egressquery.Direct, egressquery.Postgres, egressquery.KeyValue:
				out.NAT += months[i].bytes
			case egressquery.WebSocket:
				out.WebSocket += months[i].bytes
			}
		}
		return out, degraded, nil
	}
}

// --- Datastore metrics: PVC stats + CNPG's postgres_exporter over Prometheus ---

// NewPrometheusDiskUsageSource returns the production DiskUsageSource — PVC
// USED bytes via query_range over kubelet's volume-stats series
// (deploy/gitops/base/prometheus.yaml's kubernetes-kubelet job, already scraped
// cluster-wide for the PersistentVolumeFillingUp alert, so no new scrape config
// is needed for this series). Capacity is no longer sourced here (w4/m91): the
// user-facing disk_capacity metric reports the datastore's logical/billed size
// from its spec, because the physical PVC (kubelet_volume_stats_capacity_bytes)
// is a fixed Hetzner floor that misrepresents fullness. That kubelet capacity
// series stays untouched for the ops-side PersistentVolumeFillingUp alert, which
// correctly cares about the real volume filling.
func NewPrometheusDiskUsageSource(base string, hc *http.Client) DiskUsageSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		q := fmt.Sprintf(`kubelet_volume_stats_used_bytes{namespace=%q,persistentvolumeclaim=~%q}`, req.Namespace, req.PVCPattern)
		series, err := promQueryRange(ctx, hc, base, q, req.Start, req.End, stepSeconds(req.Resolution))
		if err != nil {
			return nil, err
		}
		unit := unitBytes
		for i := range series {
			labels := map[string]string{"resource": req.Resource}
			if pvc := series[i].Labels["persistentvolumeclaim"]; pvc != "" {
				labels["instance"] = pvc
			}
			series[i].Labels = labels
			series[i].Unit = unit
		}
		return series, nil
	}
}

// NewPrometheusKeyValueStatsSource returns the production KeyValueStatsSource —
// stepped redis_exporter series (used-memory bytes, connected-clients count)
// via query_range, the KeyValue sibling of NewPrometheusDiskUsageSource. A
// managed KeyValue is a single-instance StatefulSet, so its pods are named
// <name>-<ordinal>; the anchored, two-segment matcher means store "cache" never
// matches a "cache-api-…" pod. The valkey-instances scrape job
// (deploy/gitops/base/prometheus.yaml) labels each series with pod + namespace.
func NewPrometheusKeyValueStatsSource(base string, hc *http.Client) KeyValueStatsSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		metric, unit := "redis_memory_used_bytes", unitBytes
		if req.Dimension == "connections" {
			metric, unit = "redis_connected_clients", unitCount
		}
		q := fmt.Sprintf(`sum by (pod) (%s{namespace=%q,pod=~%q})`,
			metric, req.Namespace, fmt.Sprintf(`%s-[0-9]+`, egressquery.RegexEscape(req.Resource)))
		return promInstanceQuery(ctx, hc, base, q, req.Resource, unit, req.Start, req.End, stepSeconds(req.Resolution))
	}
}

// NewPrometheusDatastoreResourceSource returns the production
// DatastoreResourceSource: the App resource queries (promResourceQueryFor,
// promLimitQueryFor) narrowed to a datastore's numbered instance pods and its
// own container (w1/m180). base/hc as NewPrometheusRequestSource.
func NewPrometheusDatastoreResourceSource(base string, hc *http.Client) DatastoreResourceSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		return promInstanceQuery(ctx, hc, base, promDatastoreResourceQuery(req), req.Resource, resourceUnit(req.Metric),
			req.Start, req.End, stepSeconds(req.Resolution))
	}
}

// promDatastoreResourceQuery builds the PromQL for a datastore resource series.
// The container matcher keeps sidecars (the Valkey exporter) and cAdvisor's
// pod-level aggregate out; the anchored pod regex keeps CNPG's initdb/join Job
// pods (<cluster>-1-initdb-…) out.
func promDatastoreResourceQuery(req DatastoreResourceRequest) string {
	matchers := fmt.Sprintf(`namespace=%q,pod=~%q,container=%q`,
		req.Namespace, instancePods(req.Resource), req.Container)
	switch req.Metric {
	case MetricInstanceCount:
		return zeroWhereNone(mostInStep(livePods(matchers), req.Resolution))
	case MetricCPULimit:
		return resourceLimitQuery(matchers, "cpu")
	case MetricMemoryLimit:
		return resourceLimitQuery(matchers, "memory")
	default:
		return resourceUsageQuery(req.Metric, matchers, req.Resolution)
	}
}

// promInstanceQuery runs a query_range for a datastore-instance-scoped metric
// and relabels each series onto Core's vocabulary with the given unit — the
// shared scaffold behind the CNPG, Key Value, datastore resource and activity
// sources, which differ only in their PromQL and unit.
func promInstanceQuery(ctx context.Context, hc *http.Client, base, query, resource, unit string, start, end time.Time, step int64) ([]MetricSeries, error) {
	series, err := promQueryRange(ctx, hc, base, query, start, end, step)
	if err != nil {
		return nil, err
	}
	relabelInstanceSeries(series, resource, unit)
	return series, nil
}

// relabelInstanceSeries keeps only Core's labels on a per-instance series —
// the resource tag, pod (or Loki's pod stream label) => instance, and a
// two-series graph's direction — and stamps the unit.
func relabelInstanceSeries(series []MetricSeries, resource, unit string) {
	for i := range series {
		labels := map[string]string{"resource": resource}
		if pod := series[i].Labels["pod"]; pod != "" {
			labels["instance"] = pod
		}
		if d := series[i].Labels[LabelDirection]; d != "" {
			labels[LabelDirection] = d
		}
		series[i].Labels = labels
		series[i].Unit = unit
	}
}

// NewPrometheusDBConnectionsSource returns the production DBConnectionsSource —
// a managed Postgres instance's active-connection count via query_range over
// CNPG's postgres_exporter cnpg_backends_total (verified against CNPG's
// monitoring reference: the "backends" default query's `total` column, summed
// across every datname/usename/state combination for one cluster).
func NewPrometheusDBConnectionsSource(base string, hc *http.Client) DBConnectionsSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		q := fmt.Sprintf(`sum by (pod) (cnpg_backends_total{namespace=%q,cnpg_io_cluster=%q})`,
			req.Namespace, req.Cluster)
		return promInstanceQuery(ctx, hc, base, q, req.Cluster, unitCount, req.Start, req.End, stepSeconds(req.Resolution))
	}
}

// NewPrometheusReplicationLagSource returns the production ReplicationLagSource
// — a managed Postgres instance's replication lag (seconds) via query_range
// over CNPG's postgres_exporter cnpg_pg_replication_lag (verified against
// CNPG's monitoring reference: the "pg_replication" default query's `lag`
// column), read on the read replicas' clusters only, so the HA standby in the
// primary's cluster has no line, as on Render (w6/m871), and constrained to
// recovery pods (cnpg_pg_replication_in_recovery == 1), so a pod promoted out
// of recovery never reads as a replica at 0 (w34/011). Only called when a
// Database has read replicas (datastore.go).
func NewPrometheusReplicationLagSource(base string, hc *http.Client) ReplicationLagSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req ReplicationLagRequest) ([]MetricSeries, error) {
		if req.Primary != "" {
			q := promReplicationApplyLagQuery(req.Namespace, req.Primary, req.Clusters)
			series, err := promQueryRange(ctx, hc, base, q, req.Start, req.End, stepSeconds(req.Resolution))
			for i := range series {
				series[i].Labels = map[string]string{LabelReplica: series[i].Labels["application_name"]}
				series[i].Unit = unitSeconds
			}
			return series, err
		}
		q := promReplicationLagQuery(req.Namespace, req.Clusters)
		return promInstanceQuery(ctx, hc, base, q, "", unitSeconds, req.Start, req.End, stepSeconds(req.Resolution))
	}
}

func promReplicationLagQuery(namespace string, clusters []string) string {
	return promReplicationLagBy("pod", namespace, clusters)
}

// promReplicationLagBy is promReplicationLagQuery grouped by label.
func promReplicationLagBy(label, namespace string, clusters []string) string {
	quoted := make([]string, len(clusters))
	for i, c := range clusters {
		quoted[i] = egressquery.RegexEscape(c)
	}
	matchers := fmt.Sprintf(`namespace=%q,cnpg_io_cluster=~%q`, namespace, strings.Join(quoted, "|"))
	return fmt.Sprintf(`max by (%s) (cnpg_pg_replication_lag{%s} and on (pod) cnpg_pg_replication_in_recovery{%s} == 1)`, label, matchers, matchers)
}

// Both sender-side lag samples have identical labels, so subtract before
// consolidating reconnecting senders. The two intervals are observations of
// recent WAL acknowledgements and can be reported at different instants.
func promReplicationApplyLagQuery(namespace, primary string, clusters []string) string {
	quoted := make([]string, len(clusters))
	for i, cluster := range clusters {
		quoted[i] = egressquery.RegexEscape(cluster)
	}
	matchers := fmt.Sprintf(`namespace=%q,cnpg_io_cluster=%q,usename="streaming_replica",application_name=~%q`, namespace, primary, strings.Join(quoted, "|"))
	return fmt.Sprintf(`max by (application_name) (clamp_min(cnpg_pg_stat_replication_replay_lag_seconds{%s} - cnpg_pg_stat_replication_flush_lag_seconds{%s}, 0))`, matchers, matchers)
}

// --- Filter-value discovery: Prometheus's label-values API ---

// filterValuesMatch is the series selector label-value discovery runs over —
// the request-count counter for this App, chosen by the same rule the chart's
// own query uses. Empty when no bounded selector exists (an App whose routers
// could not be resolved), which the caller turns into "no values".
func filterValuesMatch(req MetricsFilterValuesRequest) string {
	selector, ok := requestSelector(RequestMetricsRequest{Routers: req.Routers})
	if !ok {
		return ""
	}
	return fmt.Sprintf("%s{%s}", requestCounters.requests, selector)
}

// NewPrometheusFilterValuesSource returns the production MetricsFilterValuesSource,
// backed by Prometheus's /api/v1/label/<name>/values endpoint.
func NewPrometheusFilterValuesSource(base string, hc *http.Client) MetricsFilterValuesSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req MetricsFilterValuesRequest) ([]string, error) {
		// Discovery must read the SAME series the chart reads, or the dropdown
		// and the graph disagree — which is exactly what a static site got
		// (w4/m113) and a compute service's activator-answered 503s (w4/559).
		// requestSelector owns the one rule both paths follow, and refuses an
		// unbounded router match rather than leaking another tenant's codes.
		match := filterValuesMatch(req)
		if match == "" {
			return []string{}, nil
		}
		return promLabelValues(ctx, hc, base, req.Label, match, req.Since, req.End)
	}
}

// instanceFilterValuesMatch builds the Prometheus cAdvisor series selector for
// historical pod discovery over [Start, End] (w34/m588). It mirrors the exact
// namespace, pod, and container matchers used by cpu/memory so historical
// instances returned by /filters/application match what cpu/memory charts.
func instanceFilterValuesMatch(req InstanceFilterValuesRequest) string {
	if req.Namespace == "" || req.Resource == "" {
		return ""
	}
	switch req.Kind {
	case DatastoreDatabase:
		return fmt.Sprintf(`container_cpu_usage_seconds_total{namespace=%q,pod=~%q,container=%q}`,
			req.Namespace, instancePods(req.Resource), postgresContainer)
	case DatastoreKeyValue:
		return fmt.Sprintf(`container_cpu_usage_seconds_total{namespace=%q,pod=~%q,container=%q}`,
			req.Namespace, instancePods(req.Resource), keyValueContainer)
	default:
		return fmt.Sprintf(`container_cpu_usage_seconds_total{%s,container!="POD"}`,
			serviceContainers(req.Namespace, req.Resource))
	}
}

// NewPrometheusInstanceFilterValuesSource returns the production
// InstanceFilterValuesSource backed by Prometheus's /api/v1/label/pod/values
// endpoint over cAdvisor series (w34/m588).
func NewPrometheusInstanceFilterValuesSource(base string, hc *http.Client) InstanceFilterValuesSource {
	if hc == nil {
		hc = core.UpstreamClient
	}
	base = strings.TrimRight(base, "/")
	return func(ctx context.Context, req InstanceFilterValuesRequest) ([]string, error) {
		match := instanceFilterValuesMatch(req)
		if match == "" {
			return []string{}, nil
		}
		return promLabelValues(ctx, hc, base, "pod", match, req.Start, req.End)
	}
}

// promLabelValues queries Prometheus's /api/v1/label/<label>/values endpoint
// bounded by match[] and optional [start, end] Unix timestamps.
func promLabelValues(ctx context.Context, hc *http.Client, base, label, match string, start, end time.Time) ([]string, error) {
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return []string{}, nil
	}
	params := url.Values{"match[]": {match}}
	if !start.IsZero() {
		params.Set("start", strconv.FormatInt(start.Unix(), 10))
	}
	if !end.IsZero() {
		params.Set("end", strconv.FormatInt(end.Unix(), 10))
	}
	u := fmt.Sprintf("%s/api/v1/label/%s/values?%s", base, url.PathEscape(label), params.Encode())

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prometheus: status %d", resp.StatusCode)
	}
	var lr promLabelValuesResponse
	if err := core.DecodeUpstreamJSON(resp.Body, &lr); err != nil {
		return nil, fmt.Errorf("decode prometheus response: %w", err)
	}
	if lr.Status != "" && lr.Status != promStatusSuccess {
		return nil, fmt.Errorf("prometheus status %q", lr.Status)
	}
	if lr.Data == nil {
		return []string{}, nil
	}
	return lr.Data, nil
}

// promLabelValuesResponse is Prometheus's /api/v1/label/<name>/values shape.
type promLabelValuesResponse struct {
	Status string   `json:"status"`
	Data   []string `json:"data"`
}

// maxMatrixTotalPoints bounds the samples one matrix response may
// materialize ACROSS all its series. checkPointBudget caps the requested
// samples per series before the query, but the returned series count is
// upstream cardinality (status codes, hosts, pods) — nothing upstream of
// here bounds series × points, so a wide grouped read could allocate
// without limit (w4/375). Past the cap the read fails rather than
// truncating: a silently shortened chart is worse than an honest error,
// the same call DecodeUpstreamJSON makes on bytes.
const maxMatrixTotalPoints = 250_000

// errMatrixTooLarge is a matrix response past maxMatrixTotalPoints.
var errMatrixTooLarge = errors.New("matrix response too large")

// parsePromMatrix maps a Prometheus matrix response onto MetricSeries: one series
// per result, points RFC3339-stamped and oldest-first. NaN/parse-failures drop
// the point rather than fail the series.
func parsePromMatrix(pr promRangeResponse) ([]MetricSeries, error) {
	if pr.Status != "" && pr.Status != promStatusSuccess {
		return nil, fmt.Errorf("prometheus status %q", pr.Status)
	}
	total := 0
	for _, res := range pr.Data.Result {
		total += len(res.Values)
	}
	if total > maxMatrixTotalPoints {
		return nil, fmt.Errorf("%w: %d samples across %d series exceeds the %d-sample budget", errMatrixTooLarge, total, len(pr.Data.Result), maxMatrixTotalPoints)
	}
	out := make([]MetricSeries, 0, len(pr.Data.Result))
	for _, res := range pr.Data.Result {
		labels := make(map[string]string, len(res.Metric))
		maps.Copy(labels, res.Metric)
		points := make([]MetricPoint, 0, len(res.Values))
		for _, pair := range res.Values {
			if len(pair) != 2 {
				continue
			}
			ts, ok := pair[0].(float64)
			if !ok {
				continue
			}
			str, ok := pair[1].(string)
			if !ok {
				continue
			}
			val, err := strconv.ParseFloat(str, 64)
			if err != nil || math.IsNaN(val) {
				continue // Prometheus emits "NaN" for empty buckets; skip it
			}
			points = append(points, MetricPoint{
				Timestamp: time.Unix(int64(ts), 0).UTC().Format(time.RFC3339),
				Value:     val,
			})
		}
		out = append(out, MetricSeries{Labels: labels, Points: points})
	}
	return out, nil
}
