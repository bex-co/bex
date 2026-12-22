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
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w4/241: a five-minute dashboard range asked for bandwidth at a 3s step. A
// byte bucket is increase(counter[step]) and the counters are scraped every
// 15s, so every 3s bucket held fewer than two samples and "or vector(0)"
// reported recorded traffic as a flat zero. A sub-minute bandwidth step (or
// window) is now a named bad request on every adapter instead.

func bandwidthGranularityService(t *testing.T) (*Service, *[]RequestMetricsRequest) {
	t.Helper()
	var mu sync.Mutex // the traffic types are read at once
	var got []RequestMetricsRequest
	src := func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		mu.Lock()
		got = append(got, req)
		mu.Unlock()
		return []MetricSeries{{Unit: unitBytes, Points: []MetricPoint{{Timestamp: "2026-10-10T16:15:00Z", Value: 245}}}}, nil
	}
	return newService(nil, src, sampleApp("web")), &got
}

func TestBandwidthRefusesStepsAndWindowsBelowOneMinute(t *testing.T) {
	svc, got := bandwidthGranularityService(t)
	end := time.Now().UTC().Truncate(time.Second)
	five := end.Add(-5 * time.Minute)

	for _, tc := range []struct {
		name       string
		start      time.Time
		resolution time.Duration
		want       string
	}{
		{"3s step over five minutes", five, 3 * time.Second, "at least 60 seconds (got 3)"},
		{"30s step", five, 30 * time.Second, "at least 60 seconds (got 30)"},
		{"59s step", five, 59 * time.Second, "at least 60 seconds (got 59)"},
		{"window shorter than one bucket", end.Add(-30 * time.Second), time.Minute, "window must span at least 60 seconds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Metrics(context.Background(), MetricQuery{
				App: "web", Metric: MetricBandwidth, Start: tc.start, End: end, Resolution: tc.resolution,
			})
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want ErrBadRequest containing %q", err, tc.want)
			}
		})
	}
	if len(*got) != 0 {
		t.Fatalf("refused bandwidth reached the source: %+v", *got)
	}

	for _, tc := range []struct {
		name       string
		resolution time.Duration
		want       time.Duration
	}{
		{"omitted resolution reads five minutes at 60s (bandwidthStep)", 0, time.Minute},
		{"60s", time.Minute, time.Minute},
		{"300s", 5 * time.Minute, 5 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			*got = nil
			series, err := svc.Metrics(context.Background(), MetricQuery{
				App: "web", Metric: MetricBandwidth, Start: five, End: end, Resolution: tc.resolution,
			})
			if err != nil || len(series) != 1 || series[0].Unit != unitBytes || series[0].Points[0].Value != 245 {
				t.Fatalf("Metrics: err=%v series=%+v", err, series)
			}
			if len(*got) != 1 || (*got)[0].Resolution != tc.want {
				t.Fatalf("source requests = %+v, want one at step %v", *got, tc.want)
			}
		})
	}

	// The minimum is bandwidth-only: request counts keep the finer step.
	*got = nil
	if _, err := svc.Metrics(context.Background(), MetricQuery{
		App: "web", Metric: MetricHTTPRequests, Start: five, End: end, Resolution: 3 * time.Second,
	}); err != nil || len(*got) != 1 || (*got)[0].Resolution != 3*time.Second {
		t.Fatalf("http_requests at 3s: err=%v requests=%+v", err, *got)
	}
}

// Render's project Service Metrics page asks GraphQL for bandwidth at its CPU
// step, 30 seconds up to a 12-hour window (w2/m852): GraphQL reads a step
// below the minimum at the minimum instead of failing the chart, and still
// refuses a window shorter than one bucket. MCP delegates step selection to
// the bandwidth endpoint.
func TestBandwidthStepsOnGraphQLAndMCP(t *testing.T) {
	svc, got := bandwidthGranularityService(t)
	end := time.Now().UTC().Truncate(time.Second)
	start := end.Add(-5 * time.Minute)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	// ENRICHED_BANDWIDTH reads each traffic type on its own (w6/m868).
	for name, reads := range map[string]int{"BANDWIDTH": 1, "ENRICHED_BANDWIDTH": 3} {
		for _, tc := range []struct {
			resolution string
			want       time.Duration
		}{{"resolution: 3", time.Minute}, {"resolution: 30", time.Minute}, {"resolution: 60", time.Minute}, {"resolution: 300", 5 * time.Minute}, {"", time.Minute}} {
			*got = nil
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
				`{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: %q, start: %q, end: %q, %s}) { series { unit values { value } } } }`,
				name, start.Format(time.RFC3339), end.Format(time.RFC3339), tc.resolution)})
			if len(res.Errors) > 0 {
				t.Errorf("%s %q: unexpected errors %v", name, tc.resolution, res.Errors)
				continue
			}
			if len(*got) != reads {
				t.Errorf("%s %q: source requests = %+v, want %d", name, tc.resolution, *got, reads)
			}
			for _, req := range *got {
				if req.Resolution != tc.want {
					t.Errorf("%s %q: source request %+v, want step %v", name, tc.resolution, req, tc.want)
				}
			}
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
			`{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: %q, start: %q, end: %q, resolution: 30}) { series { unit } } }`,
			name, end.Add(-30*time.Second).Format(time.RFC3339), end.Format(time.RFC3339))})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "window must span at least 60 seconds") {
			t.Errorf("%s over 30 seconds: errors=%v, want the named minimum window", name, res.Errors)
		}
	}

	cs := mcpSession(t, svc)
	for _, metricType := range []string{"bandwidth", "bandwidth_usage"} {
		for _, spelling := range []string{"resolution", "resolutionSeconds"} {
			for _, seconds := range []float64{30, 300} {
				*got = nil
				result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
					Name: "get_metrics",
					Arguments: map[string]any{
						"resourceId": "web", "metricTypes": []string{metricType},
						"startTime": start.Format(time.RFC3339), "endTime": end.Format(time.RFC3339),
						spelling: seconds,
					},
				})
				if err != nil || result.IsError {
					t.Fatalf("%s %s=%v: err=%v result=%+v", metricType, spelling, seconds, err, result)
				}
				if len(*got) != 1 || (*got)[0].Resolution != time.Minute {
					t.Errorf("%s %s=%v: source requests=%+v, want step 1m", metricType, spelling, seconds, *got)
				}
			}
		}
	}
}

// REST reads the whole hours that begin in a bandwidth window at bandwidthStep,
// whatever resolutionSeconds names, so neither a coarser step nor a window
// shorter than a minute changes the read: Render answered [12:00:00, 12:00:30]
// with its whole 12:00 hour (read live 2026-12-22, w6/317).
func TestRESTBandwidthReadsWholeHoursAtTheDefaultStep(t *testing.T) {
	svc, got := bandwidthGranularityService(t)
	now := time.Date(2026, 10, 10, 16, 40, 0, 0, time.UTC)
	svc.Clock = func() time.Time { return now }
	for _, tc := range []struct{ name, end, resolution string }{
		{"five minutes", "2026-10-10T16:05:00Z", ""},
		{"a 300-second step", "2026-10-10T16:05:00Z", "300"},
		{"thirty seconds", "2026-10-10T16:00:30Z", ""},
	} {
		*got = nil
		query := "/v1/metrics/bandwidth?resource=web&startTime=2026-10-10T16:00:00Z&endTime=" + tc.end
		if tc.resolution != "" {
			query += "&resolutionSeconds=" + tc.resolution
		}
		rec := serveREST(svc, query)
		if rec.Code != http.StatusOK || len(*got) != 1 || (*got)[0].Resolution != time.Minute ||
			!(*got)[0].Start.Equal(now.Truncate(time.Hour)) || !(*got)[0].End.Equal(now) {
			t.Fatalf("%s: status=%d body=%s requests=%+v, want one read of 16:00 to now at 1m", tc.name, rec.Code, rec.Body, *got)
		}
		series := seriesFrom(t, rec.Body.Bytes())
		if len(series) != 1 || len(series[0].Values) != 1 || series[0].Values[0] != (renderMetricValue{Timestamp: "2026-10-10T16:00:00Z", Value: 245.0 / bytesPerMiB}) {
			t.Errorf("%s: series = %s, want the 16:00 hour's 245 bytes in MiB", tc.name, rec.Body)
		}
	}
}
