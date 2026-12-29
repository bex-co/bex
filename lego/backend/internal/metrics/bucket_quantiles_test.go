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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/431: a latency read of more than maxExactQuantiles percentiles, or of
// enough to take the request past its fan-out budget, computes them all from
// one read of the lines per latency bucket, on every surface.

// spreadQuantiles is n distinct percentiles spread over 0 to 1, neither
// included, in ascending order.
func spreadQuantiles(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = float64(i+1) / float64(n+1)
	}
	return out
}

// gqlQuantiles is quantiles as entries of GraphQL's parameters list.
func gqlQuantiles(quantiles []float64) string {
	var out []string
	for _, quantile := range quantiles {
		out = append(out, fmt.Sprintf("{quantile: %g}", quantile))
	}
	return strings.Join(out, ", ")
}

// restQuantileList is quantiles as one comma-separated query value.
func restQuantileList(quantiles []float64) string {
	var out []string
	for _, quantile := range quantiles {
		out = append(out, strconv.FormatFloat(quantile, 'g', -1, 64))
	}
	return strings.Join(out, ",")
}

// bucketService is a Service whose request log answers a latency read's
// lines per bucket with one line in the bucket up to 0.5 s and one in the
// bucket up to 2 s, at points points, once per breakdown value, and a
// percentile read with the percentile. reads lists what each read asked for,
// a percentile or "buckets".
func bucketService(t *testing.T, points int, breakdown ...string) (svc *Service, reads func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	_, objs := distinctApps(11)
	svc = newService(nil, nil, append(objs, sampleApp("web"))...)
	svc.RequestLogMetrics = func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		mu.Lock()
		defer mu.Unlock()
		if !r.LatencyBuckets {
			got = append(got, fmt.Sprint(r.Quantile))
			return []MetricSeries{{Points: []MetricPoint{{Value: r.Quantile}}}}, nil
		}
		got = append(got, "buckets")
		if len(breakdown) == 0 {
			breakdown = []string{""}
		}
		var out []MetricSeries
		for _, value := range breakdown {
			for _, bucket := range []string{"0.5", "2", recordedNoLatency} {
				ser := MetricSeries{Labels: map[string]string{recordedBucketLabel: bucket}}
				if value != "" {
					ser.Labels["code"] = value
				}
				for i := range points {
					ser.Points = append(ser.Points, MetricPoint{Timestamp: r.Start.Add(time.Duration(i) * r.Resolution).Format(time.RFC3339), Value: 1})
				}
				out = append(out, ser)
			}
		}
		return out, nil
	}
	return svc, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

// twoLinePercentile is the phi-quantile of bucketService's two lines, each in
// the middle of its bucket on a log scale.
func twoLinePercentile(phi float64) float64 {
	lo, hi := 0.5*math.Pow(2, -0.125), 2*math.Pow(2, -0.125)
	return lo*(1-phi) + hi*phi
}

func nearly(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

func TestManyQuantilesAreOneRead(t *testing.T) {
	svc, reads := bucketService(t, 3)
	ctx := context.Background()

	// Ten percentiles are read one by one, as before.
	if _, err := svc.MetricsWithQuantiles(ctx, MetricQuery{App: "web", Metric: MetricHTTPLatency, Quantiles: spreadQuantiles(maxExactQuantiles)}); err != nil {
		t.Fatal(err)
	}
	if got := reads(); len(got) != maxExactQuantiles || strings.Contains(fmt.Sprint(got), "buckets") {
		t.Errorf("%d quantiles made the reads %v, want one each", maxExactQuantiles, got)
	}

	// REST, in the query's order, a repeated one again.
	named := append([]float64{0.9, 0.1, 0.9}, spreadQuantiles(500)...)
	rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile="+restQuantileList(named))
	var series []renderMetricSeries
	if err := json.Unmarshal(rec.Body.Bytes(), &series); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST = %d %v %.200s", rec.Code, err, rec.Body)
	}
	if got := reads(); fmt.Sprint(got) != "[buckets]" {
		t.Errorf("REST made the reads %v, want one of the buckets", got)
	}
	if len(series) != len(named) {
		t.Fatalf("REST answered %d series, want %d", len(series), len(named))
	}
	for i, ser := range series {
		if fmt.Sprint(ser.Labels) != "[{resource web}]" || ser.Unit != unitSeconds || len(ser.Values) != 3 || !nearly(ser.Values[2].Value, twoLinePercentile(named[i])) {
			t.Fatalf("series %d = %+v, want 3 points of p%g, %g s", i, ser, named[i]*100, twoLinePercentile(named[i]))
		}
	}

	// GraphQL and MCP label each with its percentile.
	quantiles := spreadQuantiles(40)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", parameters: [` +
		gqlQuantiles(quantiles) + `]}) { series { parameters { quantile } values { value } } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)
	if got := reads(); fmt.Sprint(got) != "[buckets]" || len(list) != len(quantiles) {
		t.Fatalf("GraphQL answered %d series from the reads %v, want %d from one of the buckets", len(list), got, len(quantiles))
	}
	for i, item := range list {
		ser := item.(map[string]any)
		if phi := ser["parameters"].(map[string]any)["quantile"].(float64); phi != quantiles[i] || !nearly(ser["values"].([]any)[0].(map[string]any)["value"].(float64), twoLinePercentile(phi)) {
			t.Errorf("GraphQL series %d = %v, want p%g", i, ser, quantiles[i]*100)
		}
	}
	result, err := mcpSession(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"http_latency"}, "quantiles": quantiles,
	}})
	if err != nil {
		t.Fatal(err)
	}
	answered := decodeGetMetrics(t, result).series()
	if got := reads(); fmt.Sprint(got) != "[buckets]" || len(answered) != len(quantiles) {
		t.Fatalf("MCP answered %d series from the reads %v, want %d from one of the buckets", len(answered), got, len(quantiles))
	}
	for i, ser := range answered {
		if ser.label("quantile") != strconv.FormatFloat(quantiles[i], 'g', -1, 64) || !nearly(ser.Values[0].Value, twoLinePercentile(quantiles[i])) {
			t.Errorf("MCP series %d = %+v, want p%g", i, ser, quantiles[i]*100)
		}
	}
}

// Eleven services at ten percentiles are 110 reads one by one, past the
// request's budget of 100, so each service is one read of the buckets; ten
// services stay within it.
func TestQuantilesOfManyResourcesStayInTheFanOutBudget(t *testing.T) {
	svc, reads := bucketService(t, 1)
	names, _ := distinctApps(11)
	target := "/v1/metrics/http-latency?quantile=" + restQuantileList(spreadQuantiles(maxExactQuantiles)) + "&resource="
	for services, want := range map[int]string{
		10: "100 reads, 0 of the buckets",
		11: "11 reads, 11 of the buckets",
	} {
		rec := serveREST(svc, target+strings.Join(names[:services], "&resource="))
		var series []renderMetricSeries
		if err := json.Unmarshal(rec.Body.Bytes(), &series); err != nil || len(series) != services*maxExactQuantiles {
			t.Fatalf("%d services = %d with %d series, want %d: %.200s", services, rec.Code, len(series), services*maxExactQuantiles, rec.Body)
		}
		got := reads()
		if s := fmt.Sprintf("%d reads, %d of the buckets", len(got), strings.Count(fmt.Sprint(got), "buckets")); s != want {
			t.Errorf("%d services made %s, want %s", services, s, want)
		}
	}
}

// The points an answer may hold bound the percentiles it names, a repeated
// one included and NaN not, over the request's resources; a breakdown's
// series count once the read finds them.
func TestLatencyAnswerPointsBound(t *testing.T) {
	const most = maxAnswerPoints / 60 // of the default hour at its default step
	svc, reads := bucketService(t, 60)
	names, _ := distinctApps(2)
	target := "/v1/metrics/http-latency?resource=web&quantile="
	refusal := func(quantiles, points int) string {
		return fmt.Sprintf("%d quantiles over this window and step answer %d points; the limit is 1100000", quantiles, points)
	}
	for _, tc := range []struct{ name, target, want string }{
		{"distinct", target + restQuantileList(spreadQuantiles(most+1)), refusal(most+1, (most+1)*60)},
		{"repeated", target + strings.Repeat("0.5,", most) + "0.5", refusal(most+1, (most+1)*60)},
		{"two services", "/v1/metrics/http-latency?resource=" + strings.Join(names, "&resource=") + "&quantile=" + strings.Repeat("0.5,", most/2) + "0.5", refusal(most/2+1, (most/2+1)*120)},
	} {
		if rec := serveREST(svc, tc.target); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s = %d %.300s, want 400 %q", tc.name, rec.Code, rec.Body, tc.want)
		}
		if got := reads(); len(got) != 0 {
			t.Errorf("%s made the reads %v, want none", tc.name, got)
		}
	}
	if rec := serveREST(svc, target+strings.Repeat("NaN,", most)+"0.5"); rec.Code != http.StatusOK {
		t.Errorf("NaN = %d %.300s, want 200", rec.Code, rec.Body)
	}
	reads()

	// Five statuses hold five times the points one series would.
	svc, reads = bucketService(t, 60, "200", "301", "404", "500", "503")
	byStatus := strings.Replace(target, "?", "?aggregateBy=statusCode&", 1)
	rec := serveREST(svc, byStatus+restQuantileList(spreadQuantiles(most/5)))
	var series []renderMetricSeries
	if err := json.Unmarshal(rec.Body.Bytes(), &series); err != nil || len(series) != most/5*5 {
		t.Fatalf("by status = %d with %d series, want %d", rec.Code, len(series), most/5*5)
	}
	reads()
	if rec := serveREST(svc, byStatus+restQuantileList(spreadQuantiles(most/5+1))); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), refusal(most/5+1, (most/5+1)*300)) {
		t.Errorf("by status past the bound = %d %.300s, want 400", rec.Code, rec.Body)
	}
	if got := reads(); fmt.Sprint(got) != "[buckets]" {
		t.Errorf("by status past the bound made the reads %v, want one of the buckets", got)
	}
}

// A latency series has no instance to aggregate, so aggregateAllMethod keeps
// each percentile's series and every step of it, as it does one percentile's
// (w22/154).
func TestManyQuantilesKeepEachPercentilesSteps(t *testing.T) {
	svc, _ := bucketService(t, 2, "200", "500")
	quantiles := spreadQuantiles(20)
	out, err := svc.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency, GroupBy: groupByStatus, ReplicaAggregate: replicaAggregateMax, Quantiles: quantiles})
	if err != nil || len(out) != 2*len(quantiles) {
		t.Fatalf("%d series, %v; want one for each status code of %d percentiles", len(out), err, len(quantiles))
	}
	for i, ser := range out {
		quantile := quantiles[i/2]
		if ser.Quantile != quantile || len(ser.Points) != 2 || !nearly(ser.Points[0].Value, twoLinePercentile(quantile)) || !nearly(ser.Points[1].Value, twoLinePercentile(quantile)) {
			t.Errorf("series %d = %+v, want p%g at both steps", i, ser, quantile*100)
		}
	}
}

// Without the request log there are no latency buckets to read: Traefik's
// histogram is not asked for them.
func TestManyQuantilesNeedTheRequestLog(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))
	_, err := svc.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency, Quantiles: spreadQuantiles(maxExactQuantiles + 1)})
	if !errors.Is(err, core.ErrLogStoreUnavailable) || len(calls) != 0 {
		t.Errorf("no request log = %v after the reads %v, want ErrLogStoreUnavailable and none", err, calls)
	}
}

// The source reads the lines per bucket as it reads a count: recorded
// minutes from Prometheus, the rest from Loki, and joins them by bucket.
func TestLatencyBucketsReadFromBothStores(t *testing.T) {
	req := recordedWindow(MetricHTTPLatency)
	req.LatencyBuckets = true
	whole := lokiRequestReads(req)[1]
	firstCovered := whole.from/int64(time.Second) + 6*300
	prom := &fakeRecordedProm{buckets: map[string]float64{"0.25": 3, recordedOverflowBucket: 9}, unrecorded: func(m int64) bool { return m <= firstCovered-300 }}
	loki, calls := lineLoki(t, lineLatency)
	series, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := latencyGroups(series)
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups %v, %v; want one", groups, err)
	}
	if got, want := len(groups[0].times), int((whole.to-whole.from)/int64(req.Resolution))+3; got != want {
		t.Errorf("%d points, want %d: the edges and every whole bucket", got, want)
	}
	// The first edge and the uncovered buckets, which no recorded minute
	// holds, and the minute the window's end cuts. The lines past the last
	// bucket are not read again, unlike one percentile's: p99 is the last
	// bound.
	if got := len(calls()); got != 3 {
		t.Errorf("Loki got %d calls, want 3: %+v", got, calls())
	}
	points := groups[0].percentile(0.99).Points
	if got := points[len(points)-2].Value; got != 131072 {
		t.Errorf("p99 past the last bucket = %g, want its bound, 131072 s", got)
	}
	perBucket := regexp.MustCompile(`^sum by \(bucket\) \(count_over_time\(\{.*` + regexp.QuoteMeta("`"+recordedLatencyTemplate+"`") + ` \[\d+s\]\)\)$`)
	for _, c := range calls() {
		if !perBucket.MatchString(c.query) {
			t.Errorf("Loki was asked %q, want the lines per bucket", c.query)
		}
	}
}

// A latency read whose buckets pass a bound on a store's answer is refused as
// the caller's to narrow, and asks no other store for as much.
func TestTooManyLatencyBucketsAreRefused(t *testing.T) {
	limit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "maximum number of series (500) reached for a single query; consider reducing query cardinality", http.StatusBadRequest)
	}))
	t.Cleanup(limit.Close)
	req := recordedWindow(MetricHTTPLatency)
	req.LatencyBuckets = true
	if _, err := NewRecordedRequestMetricsSource(limit.URL, "", nil)(context.Background(), req); !errors.Is(err, errTooManyLatencyBuckets) {
		t.Errorf("Loki's series limit = %v, want errTooManyLatencyBuckets", err)
	}
	// A percentile read keeps the store's error.
	req.LatencyBuckets = false
	if _, err := NewRecordedRequestMetricsSource(limit.URL, "", nil)(context.Background(), req); !errors.Is(err, errLokiSeriesLimit) || errors.Is(err, core.ErrBadRequest) {
		t.Errorf("a percentile read past Loki's series limit = %v, want errLokiSeriesLimit", err)
	}

	// 11,000 points of 24 buckets are past the samples one matrix may hold.
	req.LatencyBuckets, req.Resolution, req.End = true, time.Minute, req.Start.Add(maxPointsPerSeries*time.Minute)
	buckets := map[string]float64{}
	for _, ns := range recordedLatencyBounds[40:64] {
		buckets[recordedBucketName(ns)] = 1
	}
	prom := &fakeRecordedProm{buckets: buckets}
	loki, calls := recordingLoki(t, func(lokiCall) string { return emptyMatrix })
	if _, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req); !errors.Is(err, errTooManyLatencyBuckets) || !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("a matrix past its budget = %v, want errTooManyLatencyBuckets", err)
	}
	if got := wholeLokiCalls(calls()); len(got) != 0 {
		t.Errorf("Loki was asked for the whole window too: %+v", got)
	}
}
