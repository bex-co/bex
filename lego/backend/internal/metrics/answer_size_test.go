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
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
)

// oneRoundTripAnswer is the most a chart answer may weigh, gzipped at
// bex-api's level, to cross from bex-api to a far Cloudflare edge in one
// round trip (w22/m1222/t001): on 2026-12-23, from a host 0.26 s away, every
// answer up to 9.7 KB took one, answers of 10.1 to 11.3 KB took one or two,
// and from 11.7 KB on every answer took two, 0.17 to 0.2 s more.
const oneRoundTripAnswer = 9_500

// dashboardMetricsQuery is the dashboard's Metrics document as Apollo sends
// it, with a __typename in every selection.
const dashboardMetricsQuery = `query Metrics($query: MetricsQueryInput!) { metrics(query: $query) { __typename series { __typename unit labels { __typename field value } values { __typename time value } parameters { __typename quantile } } } }`

// busyServiceSource answers a 12-hour window at 30 s the way the busiest
// request-log service's answered on 2026-12-23: eight instances, each a
// replacement of the one before with a minute of overlap, whose CPU wanders
// under a 0.5-core limit with every digit of a float64.
func busyServiceSource(end time.Time) (ResourceMetricsRangeSource, ResourceLimitRangeSource) {
	const instances, step = 8, 30 * time.Second
	start := end.Add(-12 * time.Hour)
	pod := func(i int) string { return fmt.Sprintf("web-6d5896f9c9-%05d", i) }
	usage := func(_ context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		rng := rand.New(rand.NewPCG(1, 2))
		span := 12 * time.Hour / instances
		var out []MetricSeries
		for i := range instances {
			from, to := start.Add(time.Duration(i)*span-time.Minute), start.Add(time.Duration(i+1)*span)
			if from.Before(start) {
				from = start
			}
			ser := MetricSeries{Labels: map[string]string{"instance": pod(i)}}
			v := 0.15
			for ts := from; !ts.After(to); ts = ts.Add(step) {
				v = min(max(v+(rng.Float64()-0.5)*0.04, 0.01), 0.49)
				if req.Metric == MetricMemory {
					ser.Points = append(ser.Points, MetricPoint{Timestamp: ts.UTC().Format(time.RFC3339), Value: float64(200<<20) + v*float64(300<<20)})
				} else {
					ser.Points = append(ser.Points, MetricPoint{Timestamp: ts.UTC().Format(time.RFC3339), Value: v})
				}
			}
			out = append(out, ser)
		}
		return out, nil
	}
	limits := func(_ context.Context, req ResourceLimitRangeRequest) ([]MetricSeries, error) {
		limit := 0.5
		if req.Metric == MetricMemory {
			limit = float64(512 << 20)
		}
		var out []MetricSeries
		for i := range instances {
			out = append(out, limitSeries(pod(i), MetricPoint{Timestamp: start.UTC().Format(time.RFC3339), Value: limit}))
		}
		return out, nil
	}
	return usage, limits
}

// gzippedGraphQLAnswer is the dashboard's read of one metric as bex-api sends
// it: the GraphQL answer's JSON, gzipped at compress/gzip's default level
// (internal/api's gzip.go), and the number of points in it.
func gzippedGraphQLAnswer(t *testing.T, svc *Service, name string, percentage bool, start, end time.Time) (int, int) {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: dashboardMetricsQuery,
		VariableValues: map[string]any{"query": map[string]any{
			"filters": []any{map[string]any{"field": "RESOURCE", "values": []any{"web"}}}, "name": name,
			"start": start.Format(time.RFC3339), "end": end.Format(time.RFC3339), "resolution": 30, "percentage": percentage,
		}}})
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %v", name, res.Errors)
	}
	body, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var points struct {
		Data struct {
			Metrics struct {
				Series []struct{ Values []json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(body, &points); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range points.Data.Metrics.Series {
		n += len(s.Values)
	}
	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return zipped.Len(), n
}

// w22/m1222/t002: a 12-hour CPU or memory percentage read at 30 s of a
// service that ran eight instances in the window answers in one round trip.
// With the 16 or 17 digits a division leaves, each weighs about 20 KB.
func TestTwelveHourPercentageAnswersFitOneRoundTrip(t *testing.T) {
	end := fixedClock()
	start := end.Add(-12 * time.Hour)
	usage, limits := busyServiceSource(end)
	svc := rangeService(usage, nil, sampleApp("web"))
	svc.ResourceLimitRange = limits
	for _, name := range []string{"CPU", "MEMORY"} {
		size, points := gzippedGraphQLAnswer(t, svc, name, true, start, end)
		if points < 1_440 {
			t.Fatalf("%s percentage has %d points, want the window's 1,440 and the overlaps", name, points)
		}
		if size > oneRoundTripAnswer {
			t.Errorf("%s percentage answer gzips to %d bytes, want at most %d", name, size, oneRoundTripAnswer)
		}
	}
}
