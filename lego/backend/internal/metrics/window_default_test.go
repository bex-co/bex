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
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// Render's /metrics reads open an omitted startTime an hour before now,
// whatever endTime says, and an omitted endTime at now (read live 2026-12-22
// on the reference account's running web service and Postgres, w6/316).
func TestOmittedStartOpensAnHourBeforeNow(t *testing.T) {
	now := fixedClock()
	end := now.Add(-30 * time.Minute)
	var ranged ResourceMetricsRangeRequest
	var disk DiskUsageRequest
	var instances InstanceFilterValuesRequest
	svc := rangeService(staticRangeSource(&ranged, nil), nil, sampleApp("web"), podWithLimits(webInst), sampleDatabase("db", false))
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		disk = req
		return nil, nil
	}
	svc.InstanceFilterValuesSource = func(_ context.Context, req InstanceFilterValuesRequest) ([]string, error) {
		instances = req
		return nil, nil
	}
	hourAgo := now.Add(-defaultMetricSpan)
	for _, tc := range []struct {
		path string
		read func() (time.Time, time.Time) // the window the source was asked for
	}{
		{"/v1/metrics/cpu?resource=web", func() (time.Time, time.Time) { return ranged.Start, ranged.End }},
		{"/v1/metrics/disk-usage?resource=db", func() (time.Time, time.Time) { return disk.Start, disk.End }},
		{"/v1/metrics/filters/application?resource=web", func() (time.Time, time.Time) { return instances.Start, instances.End }},
	} {
		for _, w := range []struct {
			name      string
			query     url.Values
			wantStart time.Time
			wantEnd   time.Time
		}{
			{"an end alone", url.Values{"endTime": {end.Format(time.RFC3339)}}, hourAgo, end},
			{"an end alone ahead of now", url.Values{"endTime": {now.Add(time.Hour).Format(time.RFC3339)}}, hourAgo, now.Add(time.Hour)},
			{"no window", url.Values{}, hourAgo, now},
		} {
			ranged, disk, instances = ResourceMetricsRangeRequest{}, DiskUsageRequest{}, InstanceFilterValuesRequest{}
			path := tc.path
			if q := w.query.Encode(); q != "" {
				path += "&" + q
			}
			rec := serveREST(svc, path)
			if rec.Code != http.StatusOK {
				t.Errorf("%s: %d %s, want 200", path, rec.Code, rec.Body.String())
				continue
			}
			if start, end := tc.read(); !start.Equal(w.wantStart) || !end.Equal(w.wantEnd) {
				t.Errorf("%s (%s): read [%s, %s], want [%s, %s]", path, w.name, start, end, w.wantStart, w.wantEnd)
			}
		}
	}

	// Render's MCP get_metrics passes an omitted bound on to its REST read
	// (render-oss/render-mcp-server pkg/metrics/repo.go), so it opens the
	// same window.
	cs := mcpSession(t, svc)
	ranged = ResourceMetricsRangeRequest{}
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{MetricCPU}, "endTime": end.Format(time.RFC3339),
	}})
	if err != nil || result.IsError || !ranged.Start.Equal(hourAgo) || !ranged.End.Equal(end) {
		t.Errorf("MCP an end alone: err %v, read [%s, %s], want [%s, %s]", err, ranged.Start, ranged.End, hourAgo, end)
	}
	result, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{MetricCPU}, "endTime": now.Add(-2 * time.Hour).Format(time.RFC3339),
	}})
	if err != nil || !result.IsError || rendertest.MCPText(t, result) != "end time must be after start time" {
		t.Errorf("MCP an end alone two hours back: err %v, %+v, want end time must be after start time", err, result)
	}
}

// Render's filters/path takes no window (its REST gate refuses startTime,
// endTime and resolutionSeconds, w6/327), so its read covers the hour before
// now.
func TestRESTPathFiltersReadTheHourBeforeNow(t *testing.T) {
	now := fixedClock()
	var got PathFilterSuggestionsRequest
	svc := newService(nil, nil, sampleApp("web"))
	svc.PathFilterSuggestionsSource = func(_ context.Context, req PathFilterSuggestionsRequest) ([]string, error) {
		got = req
		return []string{"/api/*"}, nil
	}
	rec := serveREST(svc, "/v1/metrics/filters/path?resource=web")
	if rec.Code != http.StatusOK || rec.Body.String() != `["/api/*"]`+"\n" {
		t.Fatalf("filters/path = %d %q, want 200 [\"/api/*\"]", rec.Code, rec.Body.String())
	}
	if !got.Start.Equal(now.Add(-defaultMetricSpan)) || !got.End.Equal(now) {
		t.Errorf("filters/path read [%s, %s], want [%s, %s]", got.Start, got.End, now.Add(-defaultMetricSpan), now)
	}
}

// An empty or inverted window, as asked or once the omitted bounds are
// filled, is Render's 400 "end time must be after start time" on every
// /metrics read, the floor of bandwidth-sources included (w6/316).
func TestEmptyOrInvertedWindowAnswersRendersSentence(t *testing.T) {
	now := fixedClock()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	const dbID = "dpg-d0000000000000000316"
	unread := func(source string) { t.Errorf("%s source consulted for an empty window", source) }
	svc := newService(
		func(context.Context, string, string) ([]PodResourceUsage, error) { unread("resource"); return nil, nil },
		func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
			unread("request")
			return nil, nil
		},
		sampleApp("web"), sampleDatabase(dbID, false))
	svc.DiskUsage = func(context.Context, DiskUsageRequest) ([]MetricSeries, error) { unread("disk"); return nil, nil }
	svc.InstanceFilterValuesSource = func(context.Context, InstanceFilterValuesRequest) ([]string, error) {
		unread("instance")
		return nil, nil
	}
	windows := []struct {
		name  string
		query url.Values
	}{
		{"an end alone an hour back", url.Values{"endTime": {at(-time.Hour)}}},
		{"an end alone two hours back", url.Values{"endTime": {at(-2 * time.Hour)}}},
		{"an end alone before bandwidth sources begin", url.Values{"endTime": {"1970-01-01T00:00:00Z"}}},
		{"a start alone after now", url.Values{"startTime": {at(10 * time.Minute)}}},
		{"an empty window", url.Values{"startTime": {at(-time.Hour)}, "endTime": {at(-time.Hour)}}},
		{"an inverted window", url.Values{"startTime": {at(-30 * time.Minute)}, "endTime": {at(-time.Hour)}}},
	}
	for _, path := range []string{
		"/v1/metrics/cpu?resource=web",
		"/v1/metrics/memory?resource=web",
		"/v1/metrics/instance-count?resource=web",
		"/v1/metrics/cpu-limit?resource=web",
		"/v1/metrics/http-requests?resource=web",
		"/v1/metrics/bandwidth?resource=web",
		"/v1/metrics/bandwidth-sources?resource=web",
		"/v1/metrics/cpu?resource=" + dbID,
		"/v1/metrics/disk-usage?resource=" + dbID,
		"/v1/metrics/active-connections?resource=" + dbID,
		"/v1/metrics/filters/application?resource=web",
		"/v1/metrics/filters/http?service=web",
	} {
		for _, w := range windows {
			rec := serveREST(svc, path+"&"+w.query.Encode())
			var body struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != http.StatusBadRequest || body.Message != "end time must be after start time" {
				t.Errorf("%s, %s: %d %s, want 400 end time must be after start time", path, w.name, rec.Code, rec.Body.String())
			}
		}
	}
}
