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
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// cadvisorStamps are the seconds between one container's samples as a kubelet
// (v1.36.1) stamped them for a scrape every 15 seconds, read on 2027-01-02. The
// 32 is a scrape that found no newer reading.
var cadvisorStamps = []int{14, 19, 11, 18, 17, 32, 16, 15, 12, 17, 17, 14, 11, 18, 17, 18, 20, 15}

// stretch is a part of a container's life in which its counter rises by
// perSecond, and of which no sample comes in where it is unread.
type stretch struct {
	seconds   int
	perSecond float64
	unread    bool
}

// counterSamples is a counter that stands at from in second 0 and rises through
// the stretches, sampled gaps apart, as promtool reads it at an interval of a
// second.
func counterSamples(from float64, gaps []int, stretches ...stretch) string {
	var b strings.Builder
	next, due, i := 0, 0, 0 // the second the next value stands for, and that of the next sample
	begin := 0
	for _, s := range stretches {
		end := begin + s.seconds
		for ; due <= end; i++ {
			if !s.unread {
				if due > next {
					fmt.Fprintf(&b, "_x%d ", due-next)
				}
				fmt.Fprintf(&b, "%g ", from+s.perSecond*float64(due-begin))
				next = due + 1
			}
			due += gaps[i%len(gaps)]
		}
		from += s.perSecond * float64(s.seconds)
		begin = end
	}
	return strings.TrimSpace(b.String())
}

// steadySamples is a counter that rises by perSecond from second 0 to until,
// sampled at cadvisorStamps.
func steadySamples(perSecond float64, until int) string {
	return counterSamples(0, cadvisorStamps, stretch{seconds: until, perSecond: perSecond})
}

// A steady load charts as a steady line, whichever moments a read asks for and
// however unevenly cAdvisor stamped the samples: CPU on a service and on a
// datastore, and the network and disk graphs, which read cAdvisor's counters
// too. rate() alone read single points a third low (w8-routine/645).
func TestASteadyLoadChartsASteadyLineOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const until = 25 * 60
	const (
		paid = `namespace="ns",pod="web-6d5896f9c9-paid1",container="app"`
		free = `namespace="ns",pod="free-6d5896f9c9-free1",container="app"`
		pg   = `namespace="ns",pod="pg-1"`
	)
	p := promtoolTest{interval: "1s"}
	p.add(`container_cpu_usage_seconds_total{`+paid+`}`, steadySamples(0.3, until))
	p.add(`container_cpu_usage_seconds_total{`+free+`}`, steadySamples(0.2, until))
	p.add(`container_cpu_usage_seconds_total{`+pg+`,container="postgres"}`, steadySamples(0.7, until))
	p.add(`container_network_receive_bytes_total{`+pg+`,container="",interface="eth0"}`, steadySamples(200, until))
	p.add(`container_fs_writes_bytes_total{`+pg+`,container="postgres",device="/dev/sdb"}`, steadySamples(400, until))
	for pod, cpu := range map[string][2]float64{paid: {0.5, 0.5}, free: {0.1, 0.4}} {
		p.add(requestsSeries+`{`+pod+`,resource="cpu"}`, fmt.Sprintf("%gx%d", cpu[0], until))
		p.add(limitsSeries+`{`+pod+`,resource="cpu"}`, fmt.Sprintf("%gx%d", cpu[1], until))
	}
	for _, step := range []time.Duration{15 * time.Second, time.Minute, 5 * time.Minute} {
		service := func(app string, free bool) string {
			return promResourceQueryFor(ResourceMetricsRangeRequest{Namespace: "ns", App: app, Metric: MetricCPU, Resolution: step, Free: free})
		}
		activity := func(metric string) string {
			query, _ := promDatastoreActivityQuery(DatastoreActivityRequest{Kind: DatastoreDatabase, Namespace: "ns", Resource: "pg", Metric: metric, Resolution: step})
			return query
		}
		for _, c := range []struct {
			expr, labels string
			want         float64
		}{
			{service("web", false), `{pod="web-6d5896f9c9-paid1"}`, 0.3},
			// Half of the 0.4 CPU it may use is half of its plan's 0.1.
			{service("free", true), `{pod="free-6d5896f9c9-free1"}`, 0.05},
			{promDatastoreResourceQuery(DatastoreResourceRequest{Namespace: "ns", Resource: "pg", Container: postgresContainer, Metric: MetricCPU, Resolution: step}),
				`{pod="pg-1"}`, 0.7},
			{activity(MetricNetworkActivity), `{direction="read",pod="pg-1"}`, 200 * step.Seconds()},
			{activity(MetricDiskActivity), `{direction="write",pod="pg-1"}`, 400 * step.Seconds()},
		} {
			// Every five seconds of a quarter of an hour.
			for fold, want := range map[string]float64{"min": c.want, "max": c.want, "count": 180} {
				p.expect(fmt.Sprintf(`round(%s_over_time((%s)[15m:5s]), 0.001)`, fold, c.expr), "22m", map[string]float64{c.labels: want})
			}
		}
	}
	p.run(t, promtool)
}

// An instance that was not there for a whole step reads the share of the step
// that it ran, and one that stopped is drawn for no more than a minute. A
// counter that started again never charts below zero or above its load.
func TestAPartOfAStepReadsItsShareOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	cpu := func(resource string, step time.Duration) string {
		return promDatastoreResourceQuery(DatastoreResourceRequest{Namespace: "ns", Resource: resource, Container: postgresContainer, Metric: MetricCPU, Resolution: step})
	}
	// Each uses one CPU while it runs.
	var p promtoolTest
	for pod, values := range map[string]string{
		"stopped-1": "0+15x40",         // at 10m
		"short-1":   "_x42 0+15x4",     // from 10m30s to 11m30s
		"again-1":   "0+15x40 0+15x40", // its counter at 10m15s
	} {
		p.add(fmt.Sprintf(`container_cpu_usage_seconds_total{namespace="ns",pod=%q,container="postgres"}`, pod), values)
	}
	// At 14m the last five minutes hold one minute of each, give or take the
	// half distance rate() adds at an end.
	p.expect(fmt.Sprintf(`round(%s, 0.025)`, cpu("stopped", 5*time.Minute)), "14m", map[string]float64{`{pod="stopped-1"}`: 0.225})
	p.expect(fmt.Sprintf(`round(%s, 0.025)`, cpu("short", 5*time.Minute)), "14m", map[string]float64{`{pod="short-1"}`: 0.225})
	p.expect(cpu("stopped", time.Minute), "11m", nil)
	again := cpu("again", time.Minute)
	p.expect(fmt.Sprintf(`round(max_over_time((%s)[18m:5s]), 0.001)`, again), "20m", map[string]float64{`{pod="again-1"}`: 1})
	p.expect(fmt.Sprintf(`min_over_time((%s)[18m:5s]) >= bool 0.5`, again), "20m", map[string]float64{`{pod="again-1"}`: 1})
	p.run(t, promtool)
}
