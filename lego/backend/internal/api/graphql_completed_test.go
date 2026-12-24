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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
)

// w22/130: bex-api answers a chart read's 1,441 points by writing their JSON
// in one pass, not by graphql-go's walk of each point, and answers the bytes
// the walk answers. A no-op directive on the point's fields leaves them to
// the walk, which is the answer before w22/130.
func TestGraphQLAnswersAChartReadsPointsWithoutWalkingThem(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Minute)
	start := end.Add(-12 * time.Hour)
	h, _ := serverWith(t, &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			rng := rand.New(rand.NewPCG(7, 8))
			series := metrics.MetricSeries{Labels: map[string]string{"instance": "web-6d5896f9c9-x2x7k"}, Unit: "cpu"}
			for ts := req.Start; !ts.After(req.End); ts = ts.Add(req.Resolution) {
				series.Points = append(series.Points, metrics.MetricPoint{Timestamp: ts.Format(time.RFC3339), Value: rng.Float64() / 2})
			}
			return []metrics.MetricSeries{series}, nil
		},
	})
	// The dashboard's Metrics document, as Apollo sends it.
	const document = `query Metrics($query: MetricsQueryInput!) { metrics(query: $query) { __typename series { __typename unit labels { __typename field value } values { __typename time value } parameters { __typename quantile } } } }`
	walked := strings.Replace(document, "{ __typename time value }", "{ __typename time @include(if: true) value @include(if: true) }", 1)
	read := func(document string) *bytes.Buffer {
		body, err := json.Marshal(map[string]any{"query": document, "variables": map[string]any{"query": map[string]any{
			"filters": []any{map[string]any{"field": "RESOURCE", "values": []any{"web"}}}, "name": "CPU",
			"start": start.Format(time.RFC3339), "end": end.Format(time.RFC3339), "resolution": 30,
		}}})
		if err != nil {
			t.Fatal(err)
		}
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("metrics = %d %s", rec.Code, rec.Body)
		}
		return rec.Body
	}
	got, want := read(document), read(walked)
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatalf("answers differ:\n written %.400s\n walked  %.400s", got, want)
	}
	var answer struct {
		Data struct {
			Metrics struct {
				Series []struct{ Values []json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(got.Bytes(), &answer); err != nil || len(answer.Data.Metrics.Series) != 1 || len(answer.Data.Metrics.Series[0].Values) != 1_441 {
		t.Fatalf("answer = %.400s (%v), want one series of 1,441 points", got, err)
	}
	// The walk made about forty allocations a point.
	written := testing.AllocsPerRun(5, func() { read(document) })
	walk := testing.AllocsPerRun(5, func() { read(walked) })
	if walk-written < 30*1_441 {
		t.Errorf("a read took %.0f allocations written and %.0f walked, want at least 30 a point fewer written", written, walk)
	}
}
