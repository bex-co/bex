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
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// webEgress is a web service's three egress sources.
func webEgress() []egressquery.Spec {
	return egressquery.App("srv-web", []string{"default-web-web-onbex-co@kubernetes"}, true)
}

// counterOf names the source whose counter or meter a query reads.
func counterOf(query string) egressquery.Source {
	switch {
	case strings.Contains(query, "traefik_router_responses_bytes_total"):
		return egressquery.HTTP
	case strings.Contains(query, "bex_websocket_egress_bytes_total"):
		return egressquery.WebSocket
	default:
		return egressquery.Direct
	}
}

// w27/m1134: a web service's month-to-date read waits for its slowest source,
// not for its three sources in turn, and a second read in the hour asks each
// source one query.
func TestMonthToDateReadsItsSourcesAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var inFlight, most atomic.Int64
		prom := &egressProm{unhealthy: []string{`up{job="traefik"}`}, before: func(string) int {
			most.Store(max(most.Load(), inFlight.Add(1)))
			time.Sleep(100 * time.Millisecond)
			inFlight.Add(-1)
			return 0
		}}
		_, month := prom.sources()
		at := time.Now() // synctest's clock starts at midnight UTC, 2000-01-01
		at = at.Add(-time.Duration(at.UnixNano()) % time.Hour).Add(-20 * time.Minute)
		since := at.Add(-300 * time.Hour).Truncate(24 * time.Hour)
		ended := float64(at.Sub(since) / time.Hour)
		for _, want := range []time.Duration{300 * time.Millisecond, 100 * time.Millisecond} {
			began := time.Now()
			value, degraded, err := month(context.Background(), webEgress(), since, at)
			if err != nil {
				t.Fatal(err)
			}
			source := ended*egressPromHour + egressPromCurrent
			if value != (BandwidthBytes{HTTP: source, WebSocket: source, NAT: source}) || !slices.Equal(degraded, []string{"http"}) {
				t.Errorf("month = %+v degraded %v, want %v from each source and http degraded", value, degraded, source)
			}
			if took := time.Since(began); took != want {
				t.Errorf("a read of three sources with 100 ms queries took %s, want %s", took, want)
			}
		}
		if got := most.Load(); got != maxConcurrentSourceReads {
			t.Errorf("at most %d queries ran at once, want %d", got, maxConcurrentSourceReads)
		}
	})
}

// w27/004: a chart that starts on the hour asks for an ended hour's points
// once, source by source, and answers what one query over its window would.
func TestABandwidthChartReadsEachEndedHourOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		prom := &egressProm{unhealthy: []string{"bex_websocket_meter_healthy"}}
		chart, _ := prom.sources()
		time.Sleep(20*time.Minute + 30*time.Second) // past synctest's midnight UTC, 2000-01-01
		from := time.Now().Truncate(time.Hour).Add(-30 * 24 * time.Hour)
		for _, c := range []struct {
			name  string
			after time.Duration // since the read before
			from  time.Time
			end   time.Duration // the window's, from now
			// asked is where the points asked of each source start and end, from
			// the start of the hour in progress.
			asked [][2]time.Duration
		}{
			{"the first read, which ends after now", 0, from, time.Hour,
				[][2]time.Duration{{-30*24*time.Hour - 56*time.Minute, 0}, {4 * time.Minute, 20*time.Minute + 30*time.Second}}},
			{"a poll", 25 * time.Second, from, 0, [][2]time.Duration{{4 * time.Minute, 20*time.Minute + 55*time.Second}}},
			{"the dashboard's poll, up to the last ended hour", 0, from, -20*time.Minute - 55*time.Second, nil},
			{"a poll in the next hour", time.Hour, from.Add(time.Hour), 0,
				[][2]time.Duration{{-56 * time.Minute, 0}, {4 * time.Minute, 20*time.Minute + 55*time.Second}}},
		} {
			time.Sleep(c.after)
			before := len(prom.asked())
			req := bandwidthReq()
			req.Start, req.End, req.Resolution = c.from, time.Now().Add(c.end), 4*time.Minute
			series, err := chart(context.Background(), req)
			if err != nil || len(series) != 1 || !maps.Equal(series[0].Labels, map[string]string{LabelDegradedSources: "websocket"}) {
				t.Fatalf("%s = %+v, %v, want one series with websocket degraded", c.name, series, err)
			}
			wantEgressPromSteps(t, series[0].Points, req)
			asked := map[egressquery.Source][][2]time.Duration{}
			hour := time.Now().Truncate(time.Hour).Unix()
			for _, q := range chartQueries(prom.asked()[before:]) {
				source := counterOf(q.query)
				asked[source] = append(asked[source], [2]time.Duration{time.Duration(q.start-hour) * time.Second, time.Duration(q.end-hour) * time.Second})
			}
			for _, spec := range webEgress() {
				if !slices.Equal(asked[spec.Source], c.asked) {
					t.Errorf("%s asked for %s points over %v from the hour, want %v", c.name, spec.Source, asked[spec.Source], c.asked)
				}
			}
		}
	})
}

// w27/004: a plan's floor starts its longest chart inside an hour, a step later
// every step. The chart still starts there, and a poll of it asks for no ended
// hour again.
func TestAPlansLongestBandwidthChartReadsEachEndedHourOnce(t *testing.T) {
	for plan, days := range map[string]time.Duration{"hobby": 7, "pro": 14, "scale": 30} {
		t.Run(plan, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				app := sampleApp("web")
				app.Labels = map[string]string{core.LabelAppID: "srv-web", core.LabelTenant: retentionTea}
				app.Spec.Host = "web.onbex.co"
				prom := &egressProm{}
				chart, _ := prom.sources()
				svc := newService(nil, chart, app, ingressFor("web", "web", "web.onbex.co"))
				svc.Clock, svc.Plans = time.Now, &planReader{plan: plan}
				time.Sleep(20*time.Minute + 30*time.Second) // past synctest's midnight UTC, 2000-01-01
				for _, after := range []time.Duration{0, 25 * time.Second, 10 * time.Minute} {
					time.Sleep(after)
					before, now := len(prom.asked()), time.Now()
					floor, ended := now.Add(-days*retentionDay), now.Truncate(time.Hour)
					step := bandwidthStep(floor.Truncate(time.Hour), ended)
					want := map[string]float64{} // each hour's bytes from the floor's first step on
					for at := floor.Truncate(time.Hour); !at.After(ended); at = at.Add(step) {
						if !at.Before(floor) {
							want[rfc(at.Add(-step).Truncate(time.Hour))] += float64(egressPromStep(at.Unix()))
						}
					}
					series := gqlMetricSeriesWindow(t, svc, "web", "ENRICHED_BANDWIDTH", floor, now, 3600)
					if len(series) != 3 {
						t.Fatalf("%s after the read before: %d series, want one per traffic type", after, len(series))
					}
					for _, s := range series {
						got := map[string]float64{}
						for _, v := range s.Values {
							got[v.Time] = v.Value * bytesPerMiB
						}
						if !maps.Equal(got, want) {
							t.Errorf("%s after the read before: %s = %v, want %v", after, s.label("TRAFFIC_SOURCE"), got, want)
						}
					}
					asked := chartQueries(prom.asked()[before:])
					if first := before == 0; first != (len(asked) > 0) {
						t.Errorf("%s after the read before, the chart asked for the points of %+v", after, asked)
					}
				}
			})
		})
	}
}

// The error of a read is the one a read of its sources in turn would meet
// first, whichever source fails first.
func TestABandwidthReadFailsAsItsFirstFailedSource(t *testing.T) {
	for _, c := range []struct {
		name   string
		status map[egressquery.Source]int
		want   string
	}{
		{"the slow first source and the quick last", map[egressquery.Source]int{egressquery.HTTP: 502, egressquery.Direct: 500}, "prometheus: status 502"},
		{"only the last", map[egressquery.Source]int{egressquery.Direct: 500}, "prometheus: status 500"},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				prom := &egressProm{before: func(query string) int {
					source := counterOf(query)
					if source == egressquery.HTTP {
						time.Sleep(time.Second)
					}
					return c.status[source]
				}}
				chart, month := prom.sources()
				at := time.Now()
				if value, _, err := month(context.Background(), webEgress(), at.Add(-50*time.Hour), at); err == nil || err.Error() != c.want || value != (BandwidthBytes{}) {
					t.Errorf("month = %+v, %v, want %q", value, err, c.want)
				}
				req := bandwidthReq()
				req.Start, req.End = at.Add(-50*time.Hour), at
				if series, err := chart(context.Background(), req); err == nil || err.Error() != c.want || series != nil {
					t.Errorf("chart = %+v, %v, want %q", series, err, c.want)
				}
			})
		})
	}
}

// The enriched chart's three traffic types are read at once, each a health
// check and a range query.
func TestEnrichedBandwidthReadsItsTrafficTypesAtOnce(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web", core.LabelTenant: "tea-a"}
	app.Spec.Host = "web.onbex.co"
	arrived := make(chan struct{}, 3)
	together := make(chan struct{})
	var waited atomic.Bool
	prom := &egressProm{before: func(string) int {
		select {
		case arrived <- struct{}{}:
			if len(arrived) == cap(arrived) {
				close(together)
			}
		default: // past the first three
			return 0
		}
		select {
		case <-together:
		case <-time.After(10 * time.Second):
			waited.Store(true)
		}
		return 0
	}}
	chart, _ := prom.sources()
	svc := newService(nil, chart, app, ingressFor("web", "web", "web.onbex.co"))
	series := gqlMetricSeries(t, svc, "web", "ENRICHED_BANDWIDTH")
	if waited.Load() {
		t.Error("a traffic type waited for another's answer")
	}
	var types []string
	for _, s := range series {
		types = append(types, s.label("TRAFFIC_SOURCE"))
	}
	if len(types) != 3 {
		t.Errorf("traffic types = %v, want three in order", types)
	}
}

// The hours an attack window takes off the footer come from the hours the
// month's read already holds.
func TestAttackHoursAreNotReadTwice(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web", core.LabelTenant: "tea-a"}
	app.Spec.Host = "web.onbex.co"
	prom := &egressProm{}
	svc := newService(nil, nil, app, ingressFor("web", "web", "web.onbex.co"))
	_, svc.MonthToDateBandwidthSource = prom.sources()
	attack := store.MonthStartUTC(fixedClock()).Add(26 * time.Hour)
	svc.AttackWindows = &attackWindowsFake{windows: []store.EgressAttackWindow{{
		WorkspaceID: "tea-a", StartsAt: attack.Add(10 * time.Minute), EndsAt: attack.Add(2*time.Hour + 5*time.Minute),
	}}}
	got, err := svc.MonthToDateBandwidth(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	hours := float64(fixedClock().Sub(store.MonthStartUTC(fixedClock())) / time.Hour)
	if want := (hours-3)*4 + 1; got.HTTPEgressBandwidthMB != want || got.NATEgressBandwidthMB != want || got.WebsocketEgressBandwidthMB != want {
		t.Errorf("footer = %+v, want %v MB of each type: every ended hour but the attack's three, and the current one", got, want)
	}
	ranges := map[string]int{}
	for _, q := range prom.asked() {
		if q.step == 3600 {
			ranges[q.query]++
		}
	}
	if len(ranges) != 6 {
		t.Errorf("%d ended-hours queries, want the bytes and the health of three sources", len(ranges))
	}
	for query, times := range ranges {
		if times != 1 {
			t.Errorf("asked %d times for the ended hours of %s", times, query)
		}
	}
}

// w6/459: a REST bandwidth read answers a repeated value's series again, of
// one read of the store, so what bounds a request line full of one service is
// the points its answer holds.
func TestSeriesPerValueBoundsTheAnswersPoints(t *testing.T) {
	read := map[string][]renderMetricSeries{"srv-a": {{Values: make([]renderMetricValue, maxAnswerPoints/100)}}}
	resolved := savedsearch.ResolvedScope{IDs: []string{"srv-a"}, Named: map[string]string{"web": "srv-a"}}
	named := func(n int) savedsearch.ScopeRequest {
		return savedsearch.ScopeRequest{Resources: slices.Repeat([]string{"web"}, n)}
	}
	if got, err := seriesPerValue(named(100), resolved, read); err != nil || len(got) != 100 {
		t.Errorf("%d points = %d series, %v; want 100", maxAnswerPoints, len(got), err)
	}
	if _, err := seriesPerValue(named(101), resolved, read); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("101 series of %d points = %v, want ErrBadRequest", maxAnswerPoints/100, err)
	}
}
