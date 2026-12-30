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
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// requestlog_recorder.go records, once a minute, each service's request lines
// from the request log in Loki: their count per status and method, and their
// count per latency bucket, written to Prometheus with a marker that says the
// minute was recorded (w22/m1206). A request or latency chart then reads the
// minutes it covers from Prometheus (requestlog_recorded.go) instead of
// scanning every line of its window in Loki, which took 14 to 31 s for the
// busiest service's 7 days.
//
// Loki's own ruler cannot record these: it evaluates a group at the minute
// plus an offset hashed from the group's name and file, so its minutes do not
// add up to a chart's step buckets, and Loki 3.6 has no evaluation delay (it
// drops a group's query_offset), so a line that reaches Loki a second after
// the evaluation is never counted. The recorder queries whole minutes, on the
// minute, a fixed delay after they end.

// The recorded series (docs/ADR010-observability.md § Recorded request-log
// series). Each sample is stamped at the end of its minute m and counts the
// lines whose own timestamp lies in (m-60s, m], as count_over_time does.
const (
	// recordedLinesSeries counts a minute's lines per namespace, app, status
	// and method.
	recordedLinesSeries = "bex:request_log_lines:count1m"
	// recordedLatencySeries counts a minute's lines per namespace, app, status
	// and latency bucket. Unlike a Prometheus histogram's le, a bucket counts
	// only the lines above the bound below it (recordedLatencyBounds).
	recordedLatencySeries = "bex:request_log_latency_lines:count1m"
	// recordedMinuteSeries is 1 at every minute whose lines were all written:
	// a minute without it was not recorded and is read from Loki, never as a
	// zero.
	recordedMinuteSeries = "bex:request_log_minutes:recorded"
	// recordedSkippedSeries is 1, per namespace and app, at a minute whose
	// lines of that service were not written (maxRecordedSeries). They are
	// then read from Loki, never as none.
	recordedSkippedSeries = "bex:request_log_minutes:skipped"
	// recordedBucketLabel is the latency bucket's label: its upper bound in
	// seconds, or recordedOverflowBucket.
	recordedBucketLabel    = "bucket"
	recordedOverflowBucket = "+Inf"
	// recordedNoLatency is the template's value for a line with no Duration;
	// such a line is counted but never written to a latency bucket.
	recordedNoLatency = "none"
)

// The recorded series by host (w6/501), which answer a breakdown that names
// it. They have names and a marker of their own: while a deploy rolls, a
// replica that does not record hosts writes the series above for the same
// minutes, and a sum over one name would count both.
const (
	// recordedHostLinesSeries counts a minute's lines per namespace, app,
	// status and request_host.
	recordedHostLinesSeries = "bex:request_log_host_lines:count1m"
	// recordedHostLatencySeries is recordedLatencySeries per request_host.
	recordedHostLatencySeries = "bex:request_log_host_latency_lines:count1m"
	// recordedHostMinuteSeries is 1 at every minute whose lines were written
	// by host too, but for the services recordedHostSkippedSeries names.
	recordedHostMinuteSeries = "bex:request_log_host_minutes:recorded"
	// recordedHostSkippedSeries is 1, per namespace and app, at a minute in
	// which the service had lines that were not written by host. Its hosts are
	// then read from Loki, never as none.
	recordedHostSkippedSeries = "bex:request_log_host_minutes:skipped"
)

// maxRecordedHosts is the most hosts a service is recorded by. A service whose
// routes name more keeps its hosts in Loki alone. On production no service had
// more than three (2026-12-29).
const maxRecordedHosts = 20

// maxRecordedSeries is the most series a service is recorded in over
// recordedSeriesSpan, about as long as Prometheus keeps a series that has
// ended in memory. A minute that would take it past that is left to Loki
// (recordedSkippedSeries). On production the busiest service had 323, before
// any was recorded by host (2026-12-29).
const (
	maxRecordedSeries  = 4000
	recordedSeriesSpan = 3 * time.Hour
)

// Default timing of RequestLogRecorder.
const (
	// DefaultRequestLogRecordDelay is how long after a minute ends the
	// recorder reads it. The log shipper retries a refused push with a
	// backoff of up to 5 minutes, so a line normally reaches Loki well
	// within it. A line that arrives later is missing from the recorded
	// minute (ADR010).
	DefaultRequestLogRecordDelay = 15 * time.Minute
	// DefaultRequestLogRecordGrace is how much later than its delay a minute
	// may still be recorded, after Loki or Prometheus was unavailable. A
	// minute it cannot record by then stays unrecorded.
	DefaultRequestLogRecordGrace = 10 * time.Minute
	// requestLogRecordTick is how often the recorder looks for due minutes.
	requestLogRecordTick = 10 * time.Second
	// requestLogRecordTimeout bounds one minute's reads and write.
	requestLogRecordTimeout = 45 * time.Second
	// requestLogRecordConcurrency bounds the services read at once, leaving
	// most of Loki's 4 concurrent queries to chart and log reads.
	requestLogRecordConcurrency = 2
)

// recordedLatencyBounds are the latency buckets' upper bounds, in
// nanoseconds: 2^(k/4) seconds for k from -56 (61 µs) to 68 (36.4 hours), so
// each bucket's upper bound is 2^(1/4) (1.19) times its lower one. The first
// bucket holds every latency up to 61 µs; a latency above the last bound is
// written to the +Inf bucket.
var recordedLatencyBounds = func() []int64 {
	var out []int64
	for k := -56; k <= 68; k++ {
		out = append(out, int64(math.Round(math.Pow(2, float64(k)/4)*1e9)))
	}
	return out
}()

// recordedBucketRatio is the ratio of a latency bucket's upper bound to its
// lower one, which bounds a recorded percentile's error (recordedQuantile).
var recordedBucketRatio = math.Pow(2, 0.25)

// recordedBucketName is the bucket label of an upper bound in nanoseconds:
// the bound in seconds.
func recordedBucketName(ns int64) string {
	return strconv.FormatFloat(float64(ns)/1e9, 'g', -1, 64)
}

// recordedLatencyTemplate is the label_format template that names the latency
// bucket of a request line's latency_ns, the access log's Duration. It halves
// the bounds at each comparison, seven a line: comparing them in order took
// Loki 3.6.7 three times as long over the same lines (w6/431).
var recordedLatencyTemplate = func() string {
	// bucket names the bucket of a latency above the first lo bounds and at
	// or below the bound at hi, the +Inf bucket past the last.
	var bucket func(lo, hi int) string
	bucket = func(lo, hi int) string {
		if lo == len(recordedLatencyBounds) {
			return recordedOverflowBucket
		}
		if lo == hi {
			return recordedBucketName(recordedLatencyBounds[lo])
		}
		mid := (lo + hi) / 2
		return fmt.Sprintf("{{ if le $v %d }}%s{{ else }}%s{{ end }}", recordedLatencyBounds[mid], bucket(lo, mid), bucket(mid+1, hi))
	}
	return `{{ if not .latency_ns }}` + recordedNoLatency + `{{ else }}{{ $v := int .latency_ns }}` +
		bucket(0, len(recordedLatencyBounds)) + `{{ end }}`
}()

// recordedLatencyStage labels each line whose latency_ns a json stage
// extracted with its latency bucket.
var recordedLatencyStage = fmt.Sprintf(" | label_format %s=`%s`", recordedBucketLabel, recordedLatencyTemplate)

// recordedServicesQuery finds the services that had a request line in the
// minute, in every namespace or only in namespace when it is not empty. Its
// series are services, so up to 500 of them (Loki's max_query_series) can
// have lines in one minute; past that the minute fails and stays unrecorded
// (ADR010).
func recordedServicesQuery(namespace string) string {
	sel := `type="request", app=~".+"`
	if namespace != "" {
		sel += fmt.Sprintf(", namespace=%q", namespace)
	}
	return "sum by (namespace, app) (count_over_time({" + sel + "}[1m]))"
}

// recordedSelector is one service's request streams, narrowed to one status
// when status is not empty.
func recordedSelector(namespace, app, status string) string {
	sel := fmt.Sprintf("{type=%q, namespace=%q, app=%q", "request", namespace, app)
	if status != "" {
		sel += fmt.Sprintf(", status=%q", status)
	}
	return sel + "}"
}

// recordedLinesQuery counts one service's request lines of one minute per
// status and method: at most a series per request stream.
func recordedLinesQuery(namespace, app string) string {
	return fmt.Sprintf("sum by (status, method) (count_over_time(%s[1m]))", recordedSelector(namespace, app, ""))
}

// recordedLatencyQuery counts one service's request lines of one minute per
// status and latency bucket. A status narrows it to at most a series per
// bucket, which the recorder reads when the whole service's would return
// more series than Loki allows.
func recordedLatencyQuery(namespace, app, status string) string {
	return fmt.Sprintf("sum by (status, %s) (count_over_time(%s | json latency_ns=%q%s [1m]))",
		recordedBucketLabel, recordedSelector(namespace, app, status), "Duration", recordedLatencyStage)
}

// recordedHostLatencyQuery is recordedLatencyQuery of a whole service per
// request host too. A line's host is what its client sent, so Loki answers
// only the names in hosts and gives every other line no host: whatever
// clients send, the answer holds no more hosts than that, and no other name.
func recordedHostLatencyQuery(namespace, app string, hosts []string) string {
	known := fmt.Sprintf(" | label_format %[1]s=`{{ if eq .%[1]s %[2]s }}{{ .%[1]s }}{{ end }}`", lokiLabelRequestHost, templateStrings(hosts))
	return fmt.Sprintf("sum by (status, %s, %s) (count_over_time(%s | json latency_ns=%q, %s=%q%s%s [1m]))",
		recordedBucketLabel, lokiLabelRequestHost, recordedSelector(namespace, app, ""), "Duration", lokiLabelRequestHost, "RequestHost", recordedLatencyStage, known)
}

// templateStrings are values as arguments of a LogQL template's function.
func templateStrings(values []string) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = strconv.Quote(v)
	}
	return strings.Join(out, " ")
}

// RequestLogRecorder writes recordedLinesSeries, recordedLatencySeries and
// recordedMinuteSeries for every minute, in order, Delay after it ends, and
// the same by host for the services with several (recordedHosts). Every
// bex-api replica runs one: they write the same samples, which Prometheus
// keeps once, and a replica that writes a minute another one already wrote is
// refused and moves on.
type RequestLogRecorder struct {
	// Loki is BEX_LOKI_URL; Write is Prometheus's remote-write URL.
	Loki, Write string
	// Hosts answers the hosts a service's routes serve, a wildcard domain's as
	// "*.<base>" (core.Base.RoutedHosts). Nil records nothing by host.
	Hosts  func(ctx context.Context, namespace, app string) ([]string, error)
	Client *http.Client
	Delay  time.Duration
	Grace  time.Duration
	// Now overrides the clock in tests.
	Now func() time.Time
	// scope labels every sample it writes, and namespace narrows the lines
	// it reads to one namespace, so that tests sharing one Prometheus and one
	// Loki never write the same series or read each other's lines; production
	// leaves both empty.
	scope     map[string]string
	namespace string
	// written holds when each service's series were last written
	// (withinSeries), by a hash of their labels.
	written map[string]map[uint64]time.Time
}

func (r *RequestLogRecorder) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *RequestLogRecorder) client() *http.Client {
	if r.Client != nil {
		return r.Client
	}
	return core.UpstreamClient
}

func (r *RequestLogRecorder) delay() time.Duration {
	if r.Delay > 0 {
		return r.Delay
	}
	return DefaultRequestLogRecordDelay
}

func (r *RequestLogRecorder) grace() time.Duration {
	if r.Grace > 0 {
		return r.Grace
	}
	return DefaultRequestLogRecordGrace
}

// Run records every due minute until ctx is canceled, starting with the
// newest minute due when it starts. A nil recorder, or one without Loki or a
// write URL, does nothing.
func (r *RequestLogRecorder) Run(ctx context.Context) {
	if r == nil || r.Loki == "" || r.Write == "" {
		return
	}
	next := r.now().Add(-r.delay()).Truncate(time.Minute)
	t := time.NewTicker(requestLogRecordTick)
	defer t.Stop()
	for {
		next = r.RecordDue(ctx, next)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RecordDue records, in order, every minute from next on that is due, and
// returns the first minute it has not recorded yet. A minute whose end is
// more than Delay+Grace ago is skipped and stays unrecorded. A failed read or
// write stops the pass, to retry that minute on the next one; a write the
// receiver refuses moves on.
func (r *RequestLogRecorder) RecordDue(ctx context.Context, next time.Time) time.Time {
	for ctx.Err() == nil {
		now := r.now()
		if now.Before(next.Add(r.delay())) {
			return next
		}
		if oldest := now.Add(-r.delay() - r.grace()); next.Before(oldest) {
			skipTo := oldest.Truncate(time.Minute)
			if skipTo.Before(oldest) {
				skipTo = skipTo.Add(time.Minute)
			}
			log.Printf("metrics: request-log recorder skips the minutes %s to %s, past their %s grace", next.UTC().Format(time.RFC3339), skipTo.Add(-time.Minute).UTC().Format(time.RFC3339), r.grace())
			next = skipTo
			continue
		}
		err := r.RecordMinute(ctx, next)
		if errors.Is(err, errWriteRejected) {
			// Another replica wrote it, or Prometheus refuses it for good.
			log.Printf("metrics: request-log recorder: minute %s not written: %v", next.UTC().Format(time.RFC3339), err)
		} else if err != nil {
			log.Printf("metrics: request-log recorder: minute %s: %v (retrying)", next.UTC().Format(time.RFC3339), err)
			return next
		}
		next = next.Add(time.Minute)
	}
	return next
}

// RecordMinute reads the request lines of the minute ending at end from Loki
// and writes them, with the minute's marker, in one remote-write request.
func (r *RequestLogRecorder) RecordMinute(ctx context.Context, end time.Time) error {
	samples, err := r.readMinute(ctx, end)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, requestLogRecordTimeout)
	defer cancel()
	return remoteWrite(ctx, r.client(), r.Write, samples)
}

// readMinute returns the minute's samples, marker included, stamped at end.
// It finds the services with lines in the minute, then reads each one's line
// counts and latency buckets, so that no query's series grow with the number
// of services.
func (r *RequestLogRecorder) readMinute(ctx context.Context, end time.Time) ([]writeSample, error) {
	ctx, cancel := context.WithTimeout(ctx, requestLogRecordTimeout)
	defer cancel()
	services, err := lokiInstantVector(ctx, r.client(), r.Loki, recordedServicesQuery(r.namespace), end)
	if err != nil {
		return nil, fmt.Errorf("services: %w", err)
	}
	type service struct{ namespace, app string }
	var todo []service
	for _, s := range services {
		if s.Labels["namespace"] != "" && s.Labels["app"] != "" {
			todo = append(todo, service{s.Labels["namespace"], s.Labels["app"]})
		}
	}
	read := make([][]writeSample, len(todo))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(requestLogRecordConcurrency)
	for i, svc := range todo {
		g.Go(func() (err error) {
			read[i], err = r.readService(gctx, svc.namespace, svc.app, end)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	samples := []writeSample{{Labels: map[string]string{"__name__": recordedMinuteSeries}, Value: 1}}
	if r.Hosts != nil {
		samples = append(samples, writeSample{Labels: map[string]string{"__name__": recordedHostMinuteSeries}, Value: 1})
	}
	for i, svc := range todo {
		if !r.withinSeries(svc.namespace+"/"+svc.app, read[i], end) {
			read[i] = skippedMinute(svc.namespace, svc.app)
		}
		samples = append(samples, read[i]...)
	}
	maps.DeleteFunc(r.written, func(_ string, series map[uint64]time.Time) bool {
		for _, at := range series {
			if end.Sub(at) < recordedSeriesSpan {
				return false
			}
		}
		return true
	})
	for i := range samples {
		samples[i].TimestampMs = end.UnixMilli()
		maps.Copy(samples[i].Labels, r.scope)
	}
	return samples, nil
}

// skippedMinute is the samples of a minute in which a service is not recorded.
func skippedMinute(namespace, app string) []writeSample {
	return []writeSample{{Labels: map[string]string{"__name__": recordedSkippedSeries, "namespace": namespace, "app": app}, Value: 1}}
}

// recordedSeriesSeed seeds the hashes RequestLogRecorder.written keeps.
var recordedSeriesSeed = maphash.MakeSeed()

// withinSeries reports whether a service's samples of the minute ending at end
// keep it within maxRecordedSeries, and notes their series when they do. Each
// replica counts what it read since it started.
func (r *RequestLogRecorder) withinSeries(service string, samples []writeSample, end time.Time) bool {
	written := map[uint64]time.Time{}
	for key, at := range r.written[service] {
		if end.Sub(at) < recordedSeriesSpan {
			written[key] = at
		}
	}
	for _, s := range samples {
		written[maphash.String(recordedSeriesSeed, labelSetKey(s.Labels))] = end
	}
	if len(written) > maxRecordedSeries {
		return false
	}
	if r.written == nil {
		r.written = map[string]map[uint64]time.Time{}
	}
	r.written[service] = written
	return true
}

// readService returns one service's samples of the minute ending at end, not
// yet stamped.
func (r *RequestLogRecorder) readService(ctx context.Context, namespace, app string, end time.Time) ([]writeSample, error) {
	hc := r.client()
	var out []writeSample
	// write adds a recorded series' samples: vector added up by the labels by.
	write := func(name string, vector []lokiSample, by ...string) {
		for _, s := range sumBy(vector, by...) {
			s.Labels["__name__"], s.Labels["namespace"], s.Labels["app"] = name, namespace, app
			out = append(out, writeSample{Labels: s.Labels, Value: s.Value})
		}
	}
	lines, err := lokiInstantVector(ctx, hc, r.Loki, recordedLinesQuery(namespace, app), end)
	if errors.Is(err, errLokiSeriesLimit) {
		return skippedMinute(namespace, app), nil
	}
	if err != nil {
		return nil, fmt.Errorf("line counts of %s/%s: %w", namespace, app, err)
	}
	write(recordedLinesSeries, lines, "status", "method")

	// The lines per bucket and host add up to those per bucket, so a service
	// recorded by host costs Loki no read of its own.
	hosts := r.recordedHosts(ctx, namespace, app)
	query := recordedLatencyQuery(namespace, app, "")
	if len(hosts) > 0 {
		query = recordedHostLatencyQuery(namespace, app, hosts)
	}
	buckets, err := lokiInstantVector(ctx, hc, r.Loki, query, end)
	if errors.Is(err, errLokiSeriesLimit) && len(hosts) > 0 {
		hosts = nil
		buckets, err = lokiInstantVector(ctx, hc, r.Loki, recordedLatencyQuery(namespace, app, ""), end)
	}
	if errors.Is(err, errLokiSeriesLimit) {
		buckets, err = nil, nil
		for _, s := range sumBy(lines, "status") {
			status := s.Labels["status"]
			one, err := lokiInstantVector(ctx, hc, r.Loki, recordedLatencyQuery(namespace, app, status), end)
			if err != nil {
				return nil, fmt.Errorf("latency buckets of %s/%s status %s: %w", namespace, app, status, err)
			}
			buckets = append(buckets, one...)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("latency buckets of %s/%s: %w", namespace, app, err)
	}
	bucketed := slices.DeleteFunc(slices.Clone(buckets), func(s lokiSample) bool {
		b := s.Labels[recordedBucketLabel]
		return b == "" || b == recordedNoLatency
	})
	write(recordedLatencySeries, bucketed, "status", recordedBucketLabel)
	switch {
	case r.Hosts == nil:
	case len(hosts) == 0 || slices.ContainsFunc(buckets, func(s lokiSample) bool { return s.Labels[lokiLabelRequestHost] == "" }):
		out = append(out, writeSample{Labels: map[string]string{"__name__": recordedHostSkippedSeries, "namespace": namespace, "app": app}, Value: 1})
	default:
		write(recordedHostLinesSeries, buckets, "status", lokiLabelRequestHost)
		write(recordedHostLatencySeries, bucketed, "status", lokiLabelRequestHost, recordedBucketLabel)
	}
	return out, nil
}

// recordedHosts are the hosts a service's minute is recorded by: the names its
// routes serve, none of them a client's. There are none for a service with one
// host, whose other recorded series already are that host's, for one with more
// than maxRecordedHosts, and for one whose routes cannot be read. A wildcard
// domain's subdomains are not among them, so a minute with a request to one is
// left to Loki (readService).
func (r *RequestLogRecorder) recordedHosts(ctx context.Context, namespace, app string) []string {
	if r.Hosts == nil {
		return nil
	}
	routed, err := r.Hosts(ctx, namespace, app)
	if err != nil {
		log.Printf("metrics: request-log recorder: hosts of %s/%s: %v", namespace, app, err)
		return nil
	}
	if len(routed) < 2 || len(routed) > maxRecordedHosts {
		return nil
	}
	return slices.DeleteFunc(slices.Sorted(slices.Values(routed)), func(h string) bool {
		return len(validation.IsDNS1123Subdomain(h)) > 0
	})
}

// sumBy adds up a vector's samples by the labels by, in label order. A label a
// sample does not have, or has empty, is left out.
func sumBy(vector []lokiSample, by ...string) []lokiSample {
	sums := map[string]*lokiSample{}
	for _, s := range vector {
		labels := map[string]string{}
		for _, k := range by {
			if v := s.Labels[k]; v != "" {
				labels[k] = v
			}
		}
		key := labelSetKey(labels)
		if sums[key] == nil {
			sums[key] = &lokiSample{Labels: labels}
		}
		sums[key].Value += s.Value
	}
	out := make([]lokiSample, 0, len(sums))
	for _, key := range slices.Sorted(maps.Keys(sums)) {
		out = append(out, *sums[key])
	}
	return out
}

// errLokiSeriesLimit is Loki refusing a metric query whose result would hold
// more series than its max_query_series.
var errLokiSeriesLimit = errors.New("loki: series limit")

// lokiStatusError is the error of a Loki answer that is not 200.
func lokiStatusError(resp *http.Response) error {
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if bytes.Contains(msg, []byte("maximum number of series")) {
		return fmt.Errorf("%w: %s", errLokiSeriesLimit, bytes.TrimSpace(msg))
	}
	return fmt.Errorf("loki: status %d: %s", resp.StatusCode, bytes.TrimSpace(msg))
}

// lokiSample is one element of an instant query's vector.
type lokiSample struct {
	Labels map[string]string
	Value  float64
}

// lokiInstantVector runs a LogQL instant metric query at t.
func lokiInstantVector(ctx context.Context, hc *http.Client, base, query string, t time.Time) ([]lokiSample, error) {
	u := fmt.Sprintf("%s/loki/api/v1/query?%s", strings.TrimRight(base, "/"), url.Values{
		"query": {query},
		"time":  {strconv.FormatInt(t.UnixNano(), 10)},
	}.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, lokiStatusError(resp)
	}
	var vr struct {
		Status string `json:"status"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]any            `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := core.DecodeUpstreamJSON(resp.Body, &vr); err != nil {
		return nil, fmt.Errorf("decode loki response: %w", err)
	}
	if vr.Status != promStatusSuccess || vr.Data.ResultType != "vector" {
		return nil, fmt.Errorf("loki: status %q, result type %q", vr.Status, vr.Data.ResultType)
	}
	out := make([]lokiSample, 0, len(vr.Data.Result))
	for _, res := range vr.Data.Result {
		str, ok := res.Value[1].(string)
		if !ok {
			return nil, fmt.Errorf("loki: sample value %v is not a string", res.Value[1])
		}
		v, err := strconv.ParseFloat(str, 64)
		if err != nil {
			return nil, fmt.Errorf("loki: sample value %q: %w", str, err)
		}
		labels := res.Metric
		if labels == nil {
			labels = map[string]string{}
		}
		out = append(out, lokiSample{Labels: labels, Value: v})
	}
	return out, nil
}
