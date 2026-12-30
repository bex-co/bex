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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/480: what a plain request read costs. Its labels are pinned through the
// composed server (internal/api, TestRenderMetricsRequestSeriesAreLabelledAsRendersLiveRead).

// plainService is a service named routedID that serves hosts, and what each
// read of its request log asked for: GroupBy, then the lines it may scan for a
// host it can do without. The log answers one series with every label asked
// for.
func plainService(t *testing.T, history *routerHistoryFake, hosts ...string) (*Service, func() string) {
	t.Helper()
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: routedID}
	app.Spec.Expose = true
	svc := newService(nil, nil, app, ingressFor("web", "web", hosts...))
	if history != nil {
		svc.RouterHistory = history
	}
	var mu sync.Mutex
	var asked []string
	svc.RequestLogMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		mu.Lock()
		defer mu.Unlock()
		read := req.GroupBy
		if req.HostLines > 0 {
			read += fmt.Sprintf(" in %d", req.HostLines)
		}
		asked = append(asked, read)
		labels := map[string]string{}
		if strings.Contains(req.GroupBy, groupByStatus) {
			labels[sourceStatusCodeLabel] = "200"
		}
		if groupsByHost(req.GroupBy) {
			labels[groupByHost] = "logged.example.com"
		}
		return []MetricSeries{{Labels: labels, Points: []MetricPoint{{Timestamp: rfc(req.End), Value: 1}}}}, nil
	}
	return svc, func() string {
		mu.Lock()
		defer mu.Unlock()
		out := strings.Join(asked, ",")
		asked = nil
		return out
	}
}

// The recorded series answer a status code's requests in under a second and
// have no host, so a service that had one host through the window is read by
// status code and labelled with it. Where another host may have served, the
// log says which.
func TestPlainReadNamesAnOnlyHostWithoutReadingTheLogForIt(t *testing.T) {
	hourBack := fixedClock().Add(-time.Hour)
	window := "&startTime=" + rfc(hourBack) + "&endTime=" + rfc(fixedClock())
	for _, tc := range []struct {
		name    string
		history *routerHistoryFake
		hosts   []string
		want    string // the host the series names
	}{
		{"one host", &routerHistoryFake{}, []string{"web.onbex.co"}, "web.onbex.co"},
		{"a host gone before the window", &routerHistoryFake{gone: map[string]time.Time{removedRouter: hourBack.Add(-time.Minute)}}, []string{"web.onbex.co"}, "web.onbex.co"},
		{"a host gone inside the window", &routerHistoryFake{gone: map[string]time.Time{removedRouter: hourBack.Add(time.Minute)}}, []string{"web.onbex.co"}, "logged.example.com"},
		{"two hosts", &routerHistoryFake{}, []string{"web.onbex.co", "www.example.com"}, "logged.example.com"},
		{"a wildcard host", &routerHistoryFake{}, []string{"*.example.com"}, "logged.example.com"},
		{"a history that does not answer", &routerHistoryFake{err: errors.New("down")}, []string{"web.onbex.co"}, "logged.example.com"},
		{"no history kept", nil, []string{"web.onbex.co"}, "logged.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, asked := plainService(t, tc.history, tc.hosts...)
			wantRead := groupByStatus
			if tc.want == "logged.example.com" {
				wantRead = groupByStatusHost + " in 2000000"
			}
			for _, read := range []string{"http-requests?", "http-latency?quantile=0.5&"} {
				got := seriesFrom(t, serveREST(svc, "/v1/metrics/"+read+"resource="+routedID+window).Body.Bytes())
				if len(got) != 1 || labelValue(got[0].Labels, "host") != tc.want || labelValue(got[0].Labels, "statusCode") != "200" || labelValue(got[0].Labels, "resource") != routedID {
					t.Errorf("%s = %+v, want one series of host %s", read, got, tc.want)
				}
				if reads := asked(); reads != wantRead {
					t.Errorf("%s asked the log for %q, want %q", read, reads, wantRead)
				}
			}
			// So is a breakdown by host, which otherwise reads every line.
			for by, wantRead := range map[string]string{"host": groupByHost, "host&aggregateBy=statusCode": groupByStatusHost} {
				if tc.want != "logged.example.com" {
					wantRead = map[string]string{groupByHost: "", groupByStatusHost: groupByStatus}[wantRead]
				}
				got := seriesFrom(t, serveREST(svc, "/v1/metrics/http-requests?aggregateBy="+by+"&resource="+routedID+window).Body.Bytes())
				if len(got) != 1 || labelValue(got[0].Labels, "host") != tc.want {
					t.Errorf("aggregateBy=%s = %+v, want one series of host %s", by, got, tc.want)
				}
				if reads := asked(); reads != wantRead {
					t.Errorf("aggregateBy=%s asked the log for %q, want %q", by, reads, wantRead)
				}
			}
		})
	}

	// The percentiles of one read look the host up once.
	history := &routerHistoryFake{}
	svc, asked := plainService(t, history, "web.onbex.co")
	serveREST(svc, "/v1/metrics/http-latency?quantile=0.5,0.9,0.99&resource="+routedID+window)
	if reads := asked(); reads != "status,status,status" || len(history.ids) != 1 {
		t.Errorf("three percentiles asked the log for %q and the history %d times, want status three times and once", reads, len(history.ids))
	}
	// Several share the lines a read may scan for the host.
	svc, asked = plainService(t, nil, "web.onbex.co", "www.example.com")
	serveREST(svc, "/v1/metrics/http-latency?quantile=0.5,0.9&resource="+routedID+window)
	if reads := asked(); reads != "status,host in 1000000,status,host in 1000000" {
		t.Errorf("two percentiles asked the log for %q, want half the lines each", reads)
	}
	// A breakdown by host that was asked for has no bound on its lines.
	serveREST(svc, "/v1/metrics/http-requests?aggregateBy=host&resource="+routedID+window)
	if reads := asked(); reads != groupByHost {
		t.Errorf("aggregateBy=host asked the log for %q, want %q", reads, groupByHost)
	}
}

// A plain read answered one series before it was broken down, and still does
// where its breakdown is too large, never a refusal.
func TestPlainReadTooLargeToBreakDownAnswersACoarserOne(t *testing.T) {
	for _, tc := range []struct {
		tooLarge map[string]error // the breakdowns the log refuses for their size
		points   int
		query    string
		reads    string
		labels   string
	}{
		{map[string]error{groupByStatusHost: errTooManyHostLines}, 1, "http-requests?", "status,host in 2000000,status", "resource,statusCode"},
		{map[string]error{groupByStatusHost: errMatrixTooLarge, groupByStatus: errMatrixTooLarge}, 1, "http-requests?", "status,host in 2000000,status,", "resource"},
		// 600 percentiles of two series of 1,000 points pass the points an
		// answer holds, and of one series do not.
		{nil, 1000, "http-latency?quantile=" + restQuantileList(spreadQuantiles(600)) + "&", "status,host in 2000000,status,", "resource"},
	} {
		svc, asked := plainService(t, nil, "web.onbex.co", "www.example.com")
		answer := svc.RequestLogMetrics
		svc.RequestLogMetrics = func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
			series, err := answer(ctx, req)
			if refusal := tc.tooLarge[req.GroupBy]; refusal != nil {
				return nil, fmt.Errorf("%w: 300000 samples", refusal)
			}
			points := make([]MetricPoint, tc.points)
			for i := range points {
				points[i] = MetricPoint{Timestamp: rfc(req.Start.Add(time.Duration(i) * time.Second)), Value: 1}
			}
			series[0].Points = points
			if req.LatencyBuckets {
				series[0].SetLabel(recordedBucketLabel, "1")
			}
			if req.GroupBy != "" {
				second := withoutResource(series)[0]
				second.Labels[sourceStatusCodeLabel] = "404"
				series = append(series, second)
			}
			return series, err
		}
		rec := serveREST(svc, "/v1/metrics/"+tc.query+"resource="+routedID)
		if rec.Code != http.StatusOK {
			t.Errorf("%.40s = %d %.200s, want its coarser series", tc.query, rec.Code, rec.Body)
			continue
		}
		assertEveryFields(t, tc.query, labelFields(seriesFrom(t, rec.Body.Bytes())), tc.labels)
		if reads := asked(); reads != tc.reads {
			t.Errorf("%.40s asked the log for %q, want %q", tc.query, reads, tc.reads)
		}
	}
}

// Two services' percentiles that cannot be computed together stay each
// service's own, told apart by the resource label.
func TestLatencyBreakdownThatCannotMergeKeepsItsResources(t *testing.T) {
	names, objs := distinctApps(2)
	svc := newService(nil, nil, objs...)
	svc.RequestLogMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		if req.LatencyBuckets {
			return nil, errTooManyLatencyBuckets
		}
		return []MetricSeries{{Labels: map[string]string{sourceStatusCodeLabel: "200"}, Points: []MetricPoint{{Timestamp: rfc(req.End), Value: 1}}}}, nil
	}
	got := seriesFrom(t, serveREST(svc, "/v1/metrics/http-latency?quantile=0.5&aggregateBy=statusCode&resource="+names[0]+"&resource="+names[1]).Body.Bytes())
	if len(got) != 2 {
		t.Fatalf("%+v, want each service's series", got)
	}
	assertEveryFields(t, "http-latency", labelFields(got), "resource,statusCode")
}

// A read by host that the caller did not ask for has Loki scan at most
// maxHostLines lines, and is refused past them. The minutes recorded by host
// are none of them, however many lines they hold (w6/501).
func TestPlainReadByHostBoundsTheLinesItScans(t *testing.T) {
	// The read's window cuts a minute at each end: Loki reads 121 whole ones.
	const minutes = 121
	none := func(int64) bool { return true }
	recent := func(m int64) bool { return m <= recordedWindow("").Start.Add(time.Hour).Unix() }
	for _, tc := range []struct {
		name   string
		prom   *fakeRecordedProm
		change func(*RequestMetricsRequest)
		// scanned is how many minutes Loki reads, 0 when the read is refused.
		scanned int64
	}{
		{"few lines", &fakeRecordedProm{unrecorded: none, lines: maxHostLines / minutes}, nil, minutes},
		{"many lines", &fakeRecordedProm{unrecorded: none, lines: maxHostLines/minutes + 1}, nil, 0},
		{"many lines, recorded by host", &fakeRecordedProm{lines: maxHostLines/minutes + 1}, nil, 2},
		{"many lines, half recorded by host", &fakeRecordedProm{unrecorded: recent, lines: maxHostLines/minutes + 1}, nil, 61},
		{"too many lines in the half not recorded", &fakeRecordedProm{unrecorded: recent, lines: maxHostLines / 60}, nil, 0},
		{"many lines, asked for by host", &fakeRecordedProm{unrecorded: none, lines: maxHostLines}, func(r *RequestMetricsRequest) { r.HostLines = 0 }, minutes},
		// Loki scans those lines for any breakdown at this step.
		{"many lines at a step not recorded", &fakeRecordedProm{lines: maxHostLines}, func(r *RequestMetricsRequest) { r.Resolution = 90 * time.Second }, minutes},
		{"many lines in less than a step", &fakeRecordedProm{lines: maxHostLines / 100}, func(r *RequestMetricsRequest) { r.Resolution = 24 * time.Hour }, 0},
		{"no recorded series to count", &fakeRecordedProm{fail: true}, nil, minutes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := recordedWindow(MetricHTTPRequests)
			req.GroupBy, req.HostLines = groupByStatusHost, maxHostLines
			if tc.change != nil {
				tc.change(&req)
			}
			loki, calls := lineLoki(t, lineLatency)
			_, err := NewRecordedRequestMetricsSource(loki.URL, tc.prom.start(t), nil)(context.Background(), req)
			if tc.scanned == 0 {
				if !errors.Is(err, errTooManyHostLines) || len(calls()) != 0 {
					t.Errorf("answered %v after Loki's %+v, want the read refused before it", err, calls())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range calls() {
				if !strings.Contains(c.query, "RequestHost") {
					t.Errorf("Loki asked %q, want every line's host", c.query)
				}
			}
			// Loki rounds the two ends up to the read's step.
			if n := lokiSeconds(calls()) / 60; n < tc.scanned || n > tc.scanned+2*stepSeconds(req.Resolution)/60 {
				t.Errorf("Loki read %d minutes, want about %d: %+v", n, tc.scanned, calls())
			}
		})
	}
}
