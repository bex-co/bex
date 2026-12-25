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
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// promLikeBandwidth answers a bandwidth read as Prometheus does under w8/413's
// bound at now: a point every step from req.Start to the earlier of req.End
// and now, each holding the bytes sent in the step that ends there. The
// websocket and nat sources sent nothing.
func promLikeBandwidth(now time.Time, sent map[time.Time]float64) RequestMetricsSource {
	return func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		end := req.End
		if end.After(now) {
			end = now
		}
		points := []MetricPoint{}
		for at := req.Start; !at.After(end); at = at.Add(req.Resolution) {
			var bytes float64
			for when, b := range sent {
				if req.BandwidthSource != "websocket" && req.BandwidthSource != "nat" &&
					when.After(at.Add(-req.Resolution)) && !when.After(at) {
					bytes += b
				}
			}
			points = append(points, MetricPoint{Timestamp: at.Format(time.RFC3339), Value: bytes})
		}
		return []MetricSeries{{Unit: unitBytes, Points: points}}, nil
	}
}

type sourcePoints map[string][]bandwidthSourcePoint

func getBandwidthSources(t *testing.T, svc *Service, query url.Values) sourcePoints {
	t.Helper()
	rec := serveREST(svc, "/v1/metrics/bandwidth-sources?"+query.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var body bandwidthSourcesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	out := sourcePoints{}
	for _, series := range body.Data {
		if series.Labels.Resource != "web" {
			t.Fatalf("series = %+v", series)
		}
		out[series.Labels.TrafficSource] = series.Values
	}
	return out
}

// The w8/414 repro: a free service served paced requests from 02:03:24 to
// 02:05:54, and the read came at 02:11:06.
var (
	sourcesNow  = time.Date(2026, 11, 23, 2, 11, 6, 0, time.UTC)
	sourcesSent = func() map[time.Time]float64 {
		sent := map[time.Time]float64{}
		for i := range 6 {
			sent[time.Date(2026, 11, 23, 2, 3, 24, 0, time.UTC).Add(time.Duration(i)*30*time.Second)] = 16 << 10
		}
		return sent
	}()
)

func hourOf(h int) int64 { return time.Date(2026, 11, 23, h, 0, 0, 0, time.UTC).Unix() }

func sourcesService(app *appv1alpha1.App) *Service {
	svc := newService(nil, promLikeBandwidth(sourcesNow, sourcesSent), app)
	svc.Clock = func() time.Time { return sourcesNow }
	return svc
}

// w8/190, w8/414, w6/300: Render's hourly breakdown, one source-narrowed read
// each, in MiB, stamped on whole UTC hours, the hour in progress included. A
// source that sent nothing (websocket and nat here) has no series, and an
// hour with no traffic no point, as on Render's live API (2026-12-21).
func TestBandwidthSourcesStampsWholeHoursFromTheirStart(t *testing.T) {
	sentMiB := 6.0 * (16 << 10) / (1 << 20)
	for _, tc := range []struct {
		name       string
		start, end string
		created    time.Time
		want       []bandwidthSourcePoint
	}{
		{"a window ending now", "2026-11-23T00:00:00Z", "2026-11-23T02:11:06Z", time.Time{},
			[]bandwidthSourcePoint{{hourOf(2), sentMiB}}},
		{"a service created this hour", "2026-11-23T00:00:00Z", "2026-11-23T02:11:06Z", time.Date(2026, 11, 23, 2, 2, 37, 0, time.UTC),
			[]bandwidthSourcePoint{{hourOf(2), sentMiB}}},
		{"a window ending after now", "2026-11-23T00:00:00Z", "2026-11-23T06:00:00Z", time.Time{},
			[]bandwidthSourcePoint{{hourOf(2), sentMiB}}},
		{"no window", "", "", time.Time{},
			[]bandwidthSourcePoint{{hourOf(2), sentMiB}}},
		{"a window wholly after now", "2026-11-23T04:00:00Z", "2026-11-23T06:00:00Z", time.Time{}, nil},
		{"hours with no traffic", "2026-11-23T00:00:00Z", "2026-11-23T01:30:00Z", time.Time{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.CreationTimestamp = metav1.NewTime(tc.created)
			query := url.Values{"resource": {"web"}}
			if tc.start != "" {
				query.Set("startTime", tc.start)
				query.Set("endTime", tc.end)
			}
			got := getBandwidthSources(t, sourcesService(app), query)
			wantSources := []string{"http", "total"}
			if tc.want == nil {
				wantSources = []string{}
			}
			if sources := slices.Sorted(maps.Keys(got)); !slices.Equal(sources, wantSources) {
				t.Errorf("sources = %v, want %v", sources, wantSources)
			}
			for _, source := range wantSources {
				if !slices.Equal(got[source], tc.want) {
					t.Errorf("%s = %v, want %v", source, got[source], tc.want)
				}
			}
		})
	}
}

// Render answers the UTC hours that begin within [startTime, endTime], each
// holding its whole hour (read live 2026-12-21, w6/300): a start off the hour
// leaves out the hour it falls in, an end on the hour keeps the hour it
// begins, and a window no hour begins in answers [].
func TestBandwidthSourcesAnswersTheHoursThatBeginInTheWindow(t *testing.T) {
	sent := map[time.Time]float64{}
	for _, at := range []string{"2026-11-23T00:20:00Z", "2026-11-23T01:40:00Z", "2026-11-23T02:03:00Z"} {
		when, _ := time.Parse(time.RFC3339, at)
		sent[when] = 16 << 10
	}
	svc := newService(nil, promLikeBandwidth(sourcesNow, sent), sampleApp("web"))
	svc.Clock = func() time.Time { return sourcesNow }
	const hourMiB = 16.0 / 1024
	for _, tc := range []struct {
		name       string
		start, end string
		hours      []int
	}{
		{"whole hours", "2026-11-23T00:00:00Z", "2026-11-23T02:11:06Z", []int{0, 1, 2}},
		{"a start off the hour", "2026-11-23T00:20:00Z", "2026-11-23T02:11:06Z", []int{1, 2}},
		{"an end on the hour", "2026-11-23T00:00:00Z", "2026-11-23T01:00:00Z", []int{0, 1}},
		{"an end off the hour", "2026-11-23T00:00:00Z", "2026-11-23T01:30:00Z", []int{0, 1}},
		{"no hour begins in it", "2026-11-23T00:10:00Z", "2026-11-23T00:50:00Z", nil},
		{"no window", "", "", []int{2}},
	} {
		query := url.Values{"resource": {"web"}}
		if tc.start != "" {
			query.Set("startTime", tc.start)
			query.Set("endTime", tc.end)
		}
		rec := serveREST(svc, "/v1/metrics/bandwidth-sources?"+query.Encode())
		if tc.hours == nil {
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
				t.Errorf("%s: %d %s, want 200 []", tc.name, rec.Code, rec.Body)
			}
			continue
		}
		want := []bandwidthSourcePoint{}
		for _, h := range tc.hours {
			want = append(want, bandwidthSourcePoint{hourOf(h), hourMiB})
		}
		got := getBandwidthSources(t, svc, query)
		for _, source := range []string{"total", "http"} {
			if !slices.Equal(got[source], want) {
				t.Errorf("%s: %s = %v, want %v", tc.name, source, got[source], want)
			}
		}
	}
}

// w6/317: Render's /metrics/bandwidth answers bandwidth-sources' total hour by
// hour, in mb, as one series labelled service and then resource, both the
// service's id, whatever resolutionSeconds says (read live 2026-12-22). Unlike
// bandwidth-sources, a window the service sent nothing in keeps its series,
// with no values. MCP get_metrics' bandwidth_usage is the same series, which
// Render's MCP server forwards from REST.
func TestBandwidthAnswersTheSourcesTotalHourByHour(t *testing.T) {
	sent := map[time.Time]float64{}
	for at, bytes := range map[string]float64{"2026-11-23T00:20:00Z": 16 << 10, "2026-11-23T02:03:00Z": 48 << 10} {
		when, _ := time.Parse(time.RFC3339, at)
		sent[when] = bytes
	}
	svc := newService(nil, promLikeBandwidth(sourcesNow, sent), sampleApp("web"))
	svc.Clock = func() time.Time { return sourcesNow }
	hourMiB := map[int]float64{0: 16.0 / 1024, 2: 48.0 / 1024}
	wantLabels := []renderMetricLabel{{Field: LabelService, Value: "web"}, {Field: LabelResource, Value: "web"}}
	cs := mcpSession(t, svc)
	for _, tc := range []struct {
		name       string
		start, end string
		resolution string
		hours      []int
	}{
		{"whole hours, one with no traffic", "2026-11-23T00:00:00Z", "2026-11-23T02:11:06Z", "", []int{0, 2}},
		{"a step named", "2026-11-23T00:00:00Z", "2026-11-23T02:11:06Z", "60", []int{0, 2}},
		{"a start off the hour", "2026-11-23T00:20:00Z", "2026-11-23T02:11:06Z", "", []int{2}},
		{"an end on the hour", "2026-11-23T00:00:00Z", "2026-11-23T01:00:00Z", "", []int{0}},
		{"thirty seconds from the hour", "2026-11-23T00:00:00Z", "2026-11-23T00:00:30Z", "", []int{0}},
		{"no hour begins in it", "2026-11-23T00:10:00Z", "2026-11-23T00:50:00Z", "", nil},
		{"no window", "", "", "", []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := url.Values{"resource": {"web"}}
			if tc.start != "" {
				query.Set("startTime", tc.start)
				query.Set("endTime", tc.end)
			}
			total := getBandwidthSources(t, svc, query)["total"]
			if tc.resolution != "" {
				query.Set("resolutionSeconds", tc.resolution)
			}
			rec := serveREST(svc, "/v1/metrics/bandwidth?"+query.Encode())
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			series := seriesFrom(t, rec.Body.Bytes())
			if len(series) != 1 || series[0].Unit != "mb" || !slices.Equal(series[0].Labels, wantLabels) || series[0].Values == nil {
				t.Fatalf("series = %s, want one mb series labelled service and resource", rec.Body)
			}
			var got, want []bandwidthSourcePoint
			for _, v := range series[0].Values {
				at, err := time.Parse(time.RFC3339, v.Timestamp)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, bandwidthSourcePoint{at.Unix(), v.Value})
			}
			for _, h := range tc.hours {
				want = append(want, bandwidthSourcePoint{hourOf(h), hourMiB[h]})
			}
			if !slices.Equal(got, want) || !slices.Equal(got, total) {
				t.Errorf("points = %v, want %v, bandwidth-sources' total %v", got, want, total)
			}

			args := map[string]any{"resourceId": "web", "metricTypes": []string{"bandwidth_usage"}}
			if tc.start != "" {
				args["startTime"], args["endTime"] = tc.start, tc.end
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			if mcpSeries, _ := json.Marshal(decodeGetMetrics(t, res).series()); string(mcpSeries) != strings.TrimSpace(rec.Body.String()) {
				t.Errorf("MCP bandwidth_usage = %s, want REST's %s", mcpSeries, rec.Body)
			}
		})
	}
}

// The read widens the window to whole hours, and BEX_MAX_QUERY_HOURS holds for
// the window as requested: the last 30 days off the hour are served, and a
// longer window reads the same hours instead of a 400 (w6/m869). The step
// stays within the per-series point budget.
func TestBandwidthSourcesCapAppliesToTheRequestedWindow(t *testing.T) {
	var reads []RequestMetricsRequest
	svc := newService(nil, func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		reads = append(reads, req)
		return nil, nil
	}, sampleApp("web"))
	svc.Clock = func() time.Time { return sourcesNow }
	svc.MaxQueryHours = 720
	window := func(span time.Duration) url.Values {
		return url.Values{"resource": {"web"}, "startTime": {sourcesNow.Add(-span).Format(time.RFC3339)}, "endTime": {sourcesNow.Format(time.RFC3339)}}
	}
	// The first hour that begins in the capped window.
	wantStart := sourcesNow.Add(-720 * time.Hour).Add(time.Hour - 1).Truncate(time.Hour)
	for _, span := range []time.Duration{720 * time.Hour, 721 * time.Hour, 60 * 24 * time.Hour} {
		reads = nil
		getBandwidthSources(t, svc, window(span))
		if len(reads) == 0 {
			t.Fatalf("%s: no read", span)
		}
		for _, req := range reads {
			if !req.Start.Equal(wantStart) || !req.End.Equal(sourcesNow) || req.Resolution != 4*time.Minute {
				t.Fatalf("%s: read %s–%s every %s, want %s–%s every 4m", span, req.Start, req.End, req.Resolution, wantStart, sourcesNow)
			}
		}
	}
}

func TestHourlyReadSpansTheWholeHoursUpToNow(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 23, h, m, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name            string
		start, end, now time.Time
		from, to        time.Time
		step            time.Duration
	}{
		{"past hours", at(0, 10), at(1, 50), at(5, 0), at(0, 0), at(2, 0), time.Minute},
		{"an end on the hour", at(0, 0), at(2, 0), at(5, 0), at(0, 0), at(2, 0), time.Minute},
		{"the hour in progress", at(1, 30), at(2, 11), at(2, 11), at(1, 0), at(2, 11), time.Minute},
		{"its first minute", at(2, 0), at(2, 0).Add(30 * time.Second), at(2, 0).Add(30 * time.Second), at(2, 0), at(2, 1), time.Minute},
		{"after now", at(4, 0), at(6, 0), at(2, 11), at(4, 0), at(4, 1), time.Minute},
		{"ten days", at(2, 0).Add(-240 * time.Hour), at(2, 0), at(2, 0), at(2, 0).Add(-240 * time.Hour), at(2, 0), 2 * time.Minute},
	} {
		from, to, step := hourlyRead(tc.start, tc.end, tc.now)
		if !from.Equal(tc.from) || !to.Equal(tc.to) || step != tc.step {
			t.Errorf("%s: %s–%s every %s, want %s–%s every %s", tc.name, from, to, step, tc.from, tc.to, tc.step)
		}
	}
}

func TestBandwidthSourcesRefusals(t *testing.T) {
	svc := newService(nil, func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) { return nil, nil }, sampleApp("web"))
	// The default window ends now, which must be past the 2025-03-09 floor.
	svc.Clock = func() time.Time { return sourcesNow }
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	limit := make([]string, maxBandwidthSourceResources)
	for i := range limit {
		limit[i] = "resource=web"
	}
	rrOK := httptest.NewRecorder()
	mux.ServeHTTP(rrOK, httptest.NewRequest(http.MethodGet, "/v1/metrics/bandwidth-sources?"+strings.Join(limit, "&"), nil))
	if rrOK.Code != http.StatusOK {
		t.Fatalf("at limit (%d resources): %d %s, want 200", maxBandwidthSourceResources, rrOK.Code, rrOK.Body.String())
	}
	svc.Projects = fakeProjects{workspace: "tea-a"}
	for _, query := range []string{
		// An end alone within the last hour: [now-1h, endTime] (w6/316).
		"resource=web&endTime=2026-11-23T01:30:00Z",
		"resource=web&startTime=2025-03-09T00:00:00Z&endTime=2025-03-09T02:00:00Z",
		"project=prj-x&endTime=2026-11-23T01:30:00Z",
	} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/metrics/bandwidth-sources?"+query, nil))
		if rr.Code != http.StatusOK {
			t.Errorf("%s: %d %s, want 200", query, rr.Code, rr.Body.String())
		}
	}
	many := append(limit, "resource=web")
	for _, tc := range []struct{ name, query, want, wantCode string }{
		{"before the data begins", "resource=web&startTime=2025-03-08T00:00:00Z&endTime=2025-03-10T00:00:00Z", "only available after 2025-03-09", ""},
		{"a start alone before the data begins", "resource=web&startTime=2025-03-08T12:00:00Z", "only available after 2025-03-09", ""},
		// An omitted start opens the window an hour before now, so an end
		// alone an hour or more back is an empty window, refused before the
		// floor is judged, as Render's live API does (w6/316).
		{"an end alone before the data begins", "resource=web&endTime=2025-03-08T12:00:00Z", `"message":"end time must be after start time"`, ""},
		{"an end alone an hour back", "resource=web&endTime=2026-11-23T01:11:06Z", `"message":"end time must be after start time"`, ""},
		{"an end alone on an empty project", "project=prj-x&endTime=2025-03-08T12:00:00Z", `"message":"end time must be after start time"`, ""},
		{"an inverted window before the data begins", "resource=web&startTime=2025-03-08T14:00:00Z&endTime=2025-03-08T12:00:00Z", `"message":"end time must be after start time"`, ""},
		{"an empty window", "resource=web&startTime=2026-11-23T01:00:00Z&endTime=2026-11-23T01:00:00Z", `"message":"end time must be after start time"`, ""},
		// One service named 31 times is 31, as Render counts it (w6/418).
		{"too many resources", strings.Join(many, "&"), `"message":"too many resources requested (max 30, got 31)"`, TooManyResourcesCode},
		{"no resource", "startTime=2026-10-10T15:00:00Z", `"message":"must specify at least one required filter"`, ""},
	} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/metrics/bandwidth-sources?"+tc.query, nil))
		if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), tc.want) {
			t.Errorf("%s: %d %s, want 400 containing %q", tc.name, rr.Code, rr.Body.String(), tc.want)
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Errorf("%s: invalid JSON %q: %v", tc.name, rr.Body.String(), err)
			continue
		}
		gotCode, _ := body["code"].(string)
		if gotCode != tc.wantCode {
			t.Errorf("%s: code = %q, want %q (body: %s)", tc.name, gotCode, tc.wantCode, rr.Body.String())
		}
	}
}

// A source-narrowed read selects only that source's counters; the all-sources
// read is unchanged.
func TestBandwidthSpecsNarrowToTheRequestedSource(t *testing.T) {
	base := RequestMetricsRequest{AppID: "srv-1", Routers: []string{"web"}, Direct: true}
	sourcesOf := func(source string) []egressquery.Source {
		req := base
		req.BandwidthSource = source
		var out []egressquery.Source
		for _, spec := range bandwidthSpecs(req) {
			out = append(out, spec.Source)
		}
		return out
	}
	if got := sourcesOf(""); !slices.Equal(got, []egressquery.Source{egressquery.HTTP, egressquery.WebSocket, egressquery.Direct}) {
		t.Errorf("all = %v", got)
	}
	for source, want := range map[string]egressquery.Source{"http": egressquery.HTTP, "websocket": egressquery.WebSocket, "nat": egressquery.Direct} {
		if got := sourcesOf(source); !slices.Equal(got, []egressquery.Source{want}) {
			t.Errorf("%s = %v, want [%s]", source, got, want)
		}
	}
}
