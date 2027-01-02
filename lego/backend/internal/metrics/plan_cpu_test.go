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
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// freeCPURules writes the rule pack's free-cpu group to a file of its own for
// promtool, which evaluates it once a minute as Prometheus does. An edit changes
// the sum's expression first.
func freeCPURules(t *testing.T, edits ...func(expr string) string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../../deploy/gitops/base/rules/alerting_rules.yml")
	if err != nil {
		t.Fatal(err)
	}
	var pack struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := yaml.Unmarshal(raw, &pack); err != nil {
		t.Fatal(err)
	}
	for _, group := range pack.Groups {
		if group["name"] != "free-cpu" {
			continue
		}
		if group["interval"] != "1m" {
			t.Fatalf("the free-cpu group runs every %v; its rules count a minute at a time", group["interval"])
		}
		for _, r := range group["rules"].([]any) {
			if rule := r.(map[string]any); rule["record"] == "bex:free_cpu_seconds_total" {
				for _, edit := range edits {
					rule["expr"] = edit(rule["expr"].(string))
				}
			}
		}
		own, err := yaml.Marshal(map[string]any{"groups": []any{group}})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "free-cpu.yml")
		if err := os.WriteFile(path, own, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Fatal("the rule pack has no free-cpu group")
	return ""
}

// promtoolTest writes one `promtool test rules` test, its rules evaluated once a
// minute, over series sampled every interval, 15 seconds if it names none.
type promtoolTest struct {
	interval        string
	series, samples strings.Builder
}

func (p *promtoolTest) add(series, values string) {
	fmt.Fprintf(&p.series, "      - series: '%s'\n        values: '%s'\n", series, values)
}

// expect has expr answer want at the time at, by the labels of each sample.
func (p *promtoolTest) expect(expr, at string, want map[string]float64) {
	fmt.Fprintf(&p.samples, "      - expr: '%s'\n        eval_time: %s\n        exp_samples:\n", strings.ReplaceAll(expr, "'", "''"), at)
	for labels, v := range want {
		fmt.Fprintf(&p.samples, "          - labels: '%s'\n            value: %g\n", labels, v)
	}
}

func (p *promtoolTest) run(t *testing.T, promtool string, rules ...string) {
	t.Helper()
	runPromtoolTests(t, promtool, fmt.Sprintf("rule_files: %q\nevaluation_interval: 1m\ntests:\n  - interval: %s\n    input_series:\n%s    promql_expr_test:\n%s",
		rules, cmp.Or(p.interval, "15s"), p.series.String(), p.samples.String()))
}

// freeCPUTest is a test of the free-cpu group over Free instances of one
// workspace, in seconds.
type freeCPUTest struct{ promtoolTest }

// instance is a pod whose containers' CPU seconds and whose CPU limit take these
// values.
func (p *freeCPUTest) instance(pod, limits string, containers ...string) {
	add := func(metric, more, values string) {
		p.add(fmt.Sprintf(`%s{namespace="tea-web1",pod=%q,container="app"%s}`, metric, pod, more), values)
	}
	for id, values := range containers {
		add("container_cpu_usage_seconds_total", fmt.Sprintf(`,id="%d"`, id), values)
	}
	add(limitsSeries, `,resource="cpu"`, limits)
	add(requestsSeries, `,resource="cpu"`, "0.1x2400")
}

// expectPods has expr answer want at the time at, by pod.
func (p *freeCPUTest) expectPods(expr, at string, want map[string]float64) {
	byLabels := map[string]float64{}
	for pod, v := range want {
		byLabels[fmt.Sprintf(`{namespace="tea-web1",pod=%q}`, pod)] = v
	}
	p.expect(expr, at, byLabels)
}

// freeCPUStamps are the seconds between a container's samples: one a scrape, and
// as cAdvisor stamps them.
var freeCPUStamps = map[string][]int{"at every scrape": {15}, "as cAdvisor stamps them": cadvisorStamps}

// A Free instance's CPU seconds rise by its plan's 0.1 a second while it uses
// all it may, whichever limit it runs under, however often that moves and
// however unevenly its samples are stamped. The sum never falls: over a
// restarted container, or ten minutes that Prometheus did not see. It begins at
// the plan's share of what an instance that already runs has used, under the
// limit every start has.
func TestFreeCPUSecondsFollowTheLimitOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	free := tiers.Compute.Default()
	plan, limit := resource.MustParse(free.CPU), resource.MustParse(free.CPULimit)
	share := plan.AsApproximateFloat64() / limit.AsApproximateFloat64()
	// The cgroup makes 0.11 of a limit of 0.101.
	const high, held, always = 0.4, 0.11, "0.4x2400"
	for name, gaps := range freeCPUStamps {
		t.Run(name, func(t *testing.T) {
			p := freeCPUTest{promtoolTest{interval: "1s"}}
			usage := func(from float64, stretches ...stretch) string { return counterSamples(from, gaps, stretches...) }
			// Forty minutes in four parts. kube-state-metrics sees each move up to a
			// minute late.
			p.instance("moves", "0.4x644 0.101x599 0.4x599 0.101x600",
				usage(0, stretch{600, high, false}, stretch{600, held, false}, stretch{600, high, false}, stretch{600, held, false}))
			p.instance("restarts", always,
				usage(0, stretch{600, high, false}), usage(0, stretch{615, 0, true}, stretch{1785, high, false}))
			// Held from its fifth minute, so a sum that began again would fall. Then
			// nothing is scraped for ten minutes, or its usage alone is not.
			for pod, limits := range map[string]string{"unseen": "0.4x300 0.101x299 _x600 0.101x1200", "unread": "0.4x300 0.101x2100"} {
				p.instance(pod, limits, usage(0, stretch{300, high, false}, stretch{300, held, false}, stretch{600, held, true}, stretch{1200, held, false}))
			}
			// A node that is not read for three minutes: the last sample before is the
			// newest one for both ends of a minute.
			p.instance("missed", always, usage(0, stretch{1500, high, false}, stretch{180, high, true}, stretch{720, high, false}))
			p.instance("half", always, usage(0, stretch{2400, high / 2, false})) // half of what it may use
			p.instance("running", always, usage(6000, stretch{2400, high, false}))
			// Runs of 80 seconds, the next one 90 seconds after it ends.
			var runs []string
			for begin := 0; begin <= 2210; begin += 170 {
				runs = append(runs, usage(0, stretch{begin, 0, true}, stretch{80, high / 2, false}))
			}
			p.instance("crashes", always, runs...)

			p.expectPods(`round(bex:free_cpu_seconds_total{pod="running"})`, "1m", map[string]float64{"running": share * 6000})
			p.expectPods(`round(bex:free_cpu_seconds_total{pod!="crashes"} - bex:free_cpu_seconds_total offset 10m, 0.1)`, "40m",
				map[string]float64{"moves": 60, "restarts": 60, "unseen": 60, "unread": 60, "missed": 60, "half": 30, "running": 60})
			// The minutes that were not seen add nothing.
			p.expectPods(`last_over_time(bex:free_cpu_seconds_total{pod=~"unseen|unread"}[10m]) - bex:free_cpu_seconds_total offset 8m`, "20m",
				map[string]float64{"unseen": 0, "unread": 0})
			// Whichever ten minutes a reader takes.
			for _, fold := range []string{"min", "max"} {
				p.expectPods(fmt.Sprintf(`round(%s_over_time((bex:free_cpu_seconds_total{pod=~"half|moves|running"} - bex:free_cpu_seconds_total offset 10m)[28m:1m]), 0.1)`, fold), "40m",
					map[string]float64{"moves": 60, "half": 30, "running": 60})
			}
			// What a container used before its first sample and after its last is not
			// known, and one that stopped adds no whole minute at its last rate.
			for pod, ran := range map[string]float64{"crashes": float64(len(runs)) * 80 * high / 2, "restarts": (600 + 1785 - 60) * high} {
				p.expectPods(fmt.Sprintf(`(bex:free_cpu_seconds_total{pod=%q} / %g > 0.88) <= bool 1`, pod, ran*share), "40m", map[string]float64{pod: 1})
			}
			never := map[string]float64{"moves": 0, "restarts": 0, "unseen": 0, "unread": 0, "missed": 0, "half": 0, "running": 0, "crashes": 0}
			p.expectPods(`resets(bex:free_cpu_seconds_total[40m])`, "40m", never)
			// No minute adds more than the plan's 6 seconds.
			p.expectPods(`max_over_time((bex:free_cpu_seconds_total - bex:free_cpu_seconds_total offset 1m)[39m:1m]) > bool 6.001`, "40m", never)
			p.run(t, promtool, freeCPURules(t))
		})
	}
}

// A running sum goes on from what it was when its rule changes: it does not
// begin again, and no minute adds more than the plan's 6 seconds, also where the
// limit moves in that minute or Prometheus is away for it. The rule as it was
// until 2027-01-02 (w8-routine/647) adds to the sum for twenty minutes, and the
// pack's from then on.
func TestFreeCPUSecondsGoOnWhenTheirRuleChangesOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const before = `
last_over_time(bex:free_cpu_seconds_total[1d])
  + on (namespace, pod)
(
  60 * max by (namespace, pod) (kube_pod_container_resource_requests{namespace=~"tea-[0-9a-z]+",container="app",resource="cpu"})
    * on (namespace, pod)
  clamp_max(
    sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{namespace=~"tea-[0-9a-z]+",container="app"}[2m] offset 30s))
      / on (namespace, pod) bex:free_cpu_limit,
    1
  )
    or on (namespace, pod)
  0 * max by (namespace, pod) (container_cpu_usage_seconds_total{namespace=~"tea-[0-9a-z]+",container="app"})
)
  or on (namespace, pod)
0.25 * (
  max by (namespace, pod) (container_cpu_usage_seconds_total{namespace=~"tea-[0-9a-z]+",container="app"} offset 1m)
    and on (namespace, pod) bex:free_cpu_limit
    and on (namespace, pod) container_cpu_usage_seconds_total{namespace=~"tea-[0-9a-z]+",container="app"}
)`
	const high, held, always = 0.4, 0.11, "0.4x2400"
	for name, gaps := range freeCPUStamps {
		t.Run(name, func(t *testing.T) {
			p := freeCPUTest{promtoolTest{interval: "1s"}}
			usage := func(stretches ...stretch) string { return counterSamples(0, gaps, stretches...) }
			p.instance("full", always, usage(stretch{2400, high, false}))
			p.instance("half", always, usage(stretch{2400, high / 2, false}))
			p.instance("moves", "0.4x1200 0.101x1199", usage(stretch{1200, high, false}, stretch{1200, held, false}))
			p.instance("unseen", "0.4x1020 _x600 0.4x780", usage(stretch{1020, high, false}, stretch{600, high, true}, stretch{780, high, false}))
			// Its sum is one minute old at the change, and the other's begins after it.
			p.instance("young", always, usage(stretch{1050, 0, true}, stretch{1350, high, false}))
			p.instance("new", always, usage(stretch{1150, 0, true}, stretch{1250, high, false}))

			// The ten minutes after the last one that the rule before added.
			p.expectPods(`round(bex:free_cpu_seconds_total{pod=~"full|half|moves"} - bex:free_cpu_seconds_total offset 10m, 0.1)`, "29m",
				map[string]float64{"full": 60, "half": 30, "moves": 60})
			for pod, began := range map[string]float64{"young": 1050, "new": 1150} {
				p.expectPods(fmt.Sprintf(`(bex:free_cpu_seconds_total{pod=%q} / %g > 0.9) <= bool 1`, pod, (2400-60-began)/10), "40m", map[string]float64{pod: 1})
			}
			p.expectPods(`round(bex:free_cpu_seconds_total{pod="unseen"} - bex:free_cpu_seconds_total offset 10m, 0.1)`, "40m", map[string]float64{"unseen": 60})
			never := map[string]float64{"full": 0, "half": 0, "moves": 0, "unseen": 0, "young": 0, "new": 0}
			p.expectPods(`resets(bex:free_cpu_seconds_total[40m])`, "40m", never)
			p.expectPods(`max_over_time((bex:free_cpu_seconds_total - bex:free_cpu_seconds_total offset 1m)[39m:1m]) > bool 6.001`, "40m", never)
			p.run(t, promtool, freeCPURules(t, func(now string) string {
				return fmt.Sprintf("(%s) and on () vector(time()) < 1200 or (%s) and on () vector(time()) >= 1200", before, now)
			}))
		})
	}
}

// A Free instance may use 0.4 CPU where its plan names 0.1 (w8-routine/m1009),
// and no customer reads that: usage is stated against the plan, so an instance
// at its limit reads 0.1 CPU, and the limit beside it reads 0.1. Evaluated in
// Prometheus' own engine, on the scrapes production has: usage every 15 s, and
// kube-state-metrics every minute, so later than a new pod's first usage and
// gone before a deleted pod's last.
func TestFreeCPUReadsAgainstThePlanOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const (
		free    = "web-6d5896f9c9-free1" // at its 0.4 limit
		before  = "web-6d5896f9c9-older" // Free, from before the higher limit
		paid    = "web-6d5896f9c9-paid1" // Starter, 60% of its 0.5
		fresh   = "web-6d5896f9c9-fresh" // Free, started at 15m
		gone    = "web-6d5896f9c9-gone1" // Free, deleted at 15m
		held    = "web-6d5896f9c9-held1" // Free, its limit taken down to 0.101 at 10m as its node filled
		unknown = "web-6d5896f9c9-noksm" // kube-state-metrics never saw it
	)
	var p promtoolTest
	usage := func(pod, lead string, cores float64, samples int) {
		p.add(fmt.Sprintf(`container_cpu_usage_seconds_total{namespace="tea-web1",pod=%q,container="app"}`, pod), fmt.Sprintf("%s0+%gx%d", lead, cores*15, samples))
	}
	ksm := func(pod, lead string, request, limit float64, samples int) {
		for name, v := range map[string]float64{"requests": request, "limits": limit} {
			p.add(fmt.Sprintf(`kube_pod_container_resource_%s{namespace="tea-web1",pod=%q,container="app",resource="cpu"}`, name, pod), fmt.Sprintf("%s%gx%d stale", lead, v, samples))
		}
	}
	usage(free, "", 0.4, 100)
	ksm(free, "", 0.1, 0.4, 100)
	usage(before, "", 0.1, 100)
	ksm(before, "", 0.1, 0.1, 100)
	usage(paid, "", 0.3, 100)
	ksm(paid, "", 0.5, 0.5, 100)
	// 15m is sample 60. Its first kube-state-metrics sample is at 15m45s.
	usage(fresh, "_x60 ", 0.4, 40)
	ksm(fresh, "_x63 ", 0.1, 0.4, 37)
	usage(gone, "", 0.4, 60)
	ksm(gone, "", 0.1, 0.4, 60)
	usage(unknown, "", 0.2, 100)
	// All it may for 20 minutes: 0.4 CPU for ten, then the 0.11 the cgroup
	// makes of 0.101.
	p.add(fmt.Sprintf(`container_cpu_usage_seconds_total{namespace="tea-web1",pod=%q,container="app"}`, held), "0+6x40 241.65+1.65x59")
	p.add(fmt.Sprintf(`kube_pod_container_resource_requests{namespace="tea-web1",pod=%q,container="app",resource="cpu"}`, held), "0.1x100")
	p.add(fmt.Sprintf(`kube_pod_container_resource_limits{namespace="tea-web1",pod=%q,container="app",resource="cpu"}`, held), "0.4x40 0.101x59")

	usageOn := func(free bool) string {
		return promResourceQueryFor(ResourceMetricsRangeRequest{Namespace: "tea-web1", App: "web", Metric: MetricCPU, Resolution: time.Minute, Free: free})
	}
	cpu := usageOn(false)
	limit := promLimitQueryFor(ResourceLimitRangeRequest{Namespace: "tea-web1", App: "web", Metric: MetricCPU, Resolution: time.Minute})
	stream := func(tier, name string) string {
		app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: tier}}
		app.Namespace, app.Name = "tea-web1", "web"
		for _, q := range StreamServiceQueries(app, nil) {
			if q.Name == name {
				return q.Query
			}
		}
		t.Fatalf("the stream has no %s", name)
		return ""
	}
	streamed := stream("free", "render.service.cpu.limit")
	spent, spentPaid := stream("free", "render.service.cpu.time"), stream("starter", "render.service.cpu.time")
	plans := map[string]float64{free: 0.1, before: 0.1, paid: 0.5, fresh: 0.1, held: 0.1}
	for _, c := range []struct {
		name, expr, at string
		want           map[string]float64
	}{
		{"usage", cpu, "20m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.1, held: 0.1, unknown: 0.2}},
		// On a Free service a pod whose share is not known yet stays within the plan.
		{"a Free service's usage", usageOn(true), "20m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.1, held: 0.1, unknown: 0.1}},
		// fresh ran for half of the minute, 0.2 CPU by its rate. gone may still
		// run for all Prometheus knows: cAdvisor's samples come late (cadvisorRate).
		{"usage as one pod replaces another", cpu, "15m30s", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.05, gone: 0.1, held: 0.1, unknown: 0.2}},
		{"usage before the limit moved", cpu, "8m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, gone: 0.1, held: 0.1, unknown: 0.2}},
		// A minute under the higher limit, read beside the lower one.
		{"usage as the limit moves", cpu, "10m15s", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, gone: 0.1, held: 0.1, unknown: 0.2}},
		{"limit", limit, "20m", plans},
		{"the stream's limit", streamed, "20m", plans},
		// A Free instance's seconds are added up against the plan, a minute
		// late, whichever limit it runs under. The pod whose limit is
		// unknown has none on a Free service and the measured ones on a paid.
		{"the stream's CPU seconds", spent, "20m", map[string]float64{free: 114, before: 120, paid: 360, fresh: 24, held: 114}},
		{"the stream's CPU seconds before", spent, "10m", map[string]float64{free: 54, before: 60, paid: 180, gone: 54, held: 54}},
		{"a paid service's CPU seconds", spentPaid, "20m", map[string]float64{free: 114, before: 120, paid: 360, fresh: 24, held: 114, unknown: 240}},
	} {
		want := map[string]float64{}
		for pod, v := range c.want {
			want[fmt.Sprintf("{pod=%q}", pod)] = v
		}
		// Rounded: a rate is exact only up to float error.
		p.expect(fmt.Sprintf("round(%s, 0.001)", c.expr), c.at, want)
	}
	p.run(t, promtool, freeCPURules(t))
}

// The metrics-server snapshot, which a cluster without Prometheus answers
// from, states a Free instance's CPU against its plan too.
func TestFreeCPUSnapshotReadsAgainstThePlan(t *testing.T) {
	for _, in := range []struct {
		limit       string
		cores, want float64
	}{
		{"400m", 0.2, 0.05},
		{"101m", 0.11, 0.1}, // taken down in the running pod; the cgroup allows 0.11
	} {
		free := podWithCPUAndMemoryLimits("web", webInst, in.limit, "512Mi")
		free.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU] = resource.MustParse("100m")
		svc := newService(func(context.Context, string, string) ([]PodResourceUsage, error) {
			return []PodResourceUsage{{Pod: webInst, CPUCores: in.cores, MemoryBytes: 256 << 20}}, nil
		}, nil, sampleApp("web"), free)
		for _, tc := range []struct {
			metric  string
			percent bool
			want    float64
		}{
			{MetricCPU, false, in.want}, {MetricCPU, true, in.want * 1000}, {MetricCPULimit, false, 0.1},
			{MetricMemory, false, 256 << 20}, {MetricMemory, true, 50},
		} {
			got := mustMetrics(t, svc, MetricQuery{App: "web", Metric: tc.metric, Percentage: tc.percent})
			if len(got) != 1 || len(got[0].Points) != 1 || !closeTo(got[0].Points[0].Value, tc.want) {
				t.Errorf("%s (percentage %v) under a %s limit = %+v, want %g", tc.metric, tc.percent, in.limit, got, tc.want)
			}
		}
	}
}
