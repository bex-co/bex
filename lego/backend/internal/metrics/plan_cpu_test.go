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
// promtool, which evaluates it once a minute as Prometheus does.
func freeCPURules(t *testing.T) string {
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

// A Free instance's CPU seconds rise by its plan's 0.1 a second while it uses
// all it may, whichever limit it runs under and however often that moves, and
// the sum never falls: over a restarted container, or ten minutes that
// Prometheus did not see. It begins at the plan's share of what an instance
// that already runs has used, under the limit every start has.
func TestFreeCPUSecondsFollowTheLimitOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	free := tiers.Compute.Default()
	plan, limit := resource.MustParse(free.CPU), resource.MustParse(free.CPULimit)
	share := plan.AsApproximateFloat64() / limit.AsApproximateFloat64()
	var p promtoolTest
	add := func(metric, pod, more, values string) {
		p.add(fmt.Sprintf(`%s{namespace="tea-web1",pod=%q,container="app"%s}`, metric, pod, more), values)
	}
	expect := func(expr, at string, want map[string]float64) {
		byLabels := map[string]float64{}
		for pod, v := range want {
			byLabels[fmt.Sprintf(`{namespace="tea-web1",pod=%q}`, pod)] = v
		}
		p.expect(expr, at, byLabels)
	}
	// Forty minutes in four parts of 40 samples: 6 seconds a sample under 0.4
	// CPU, 1.65 under 0.101, of which the cgroup makes 0.11.
	const usage, cpu = "container_cpu_usage_seconds_total", `,resource="cpu"`
	limits := func(pod, values string) {
		add(limitsSeries, pod, cpu, values)
		add(requestsSeries, pod, cpu, "0.1x160")
	}
	add(usage, "moves", "", "0+6x40 241.65+1.65x39 312+6x39 547.65+1.65x40")
	// kube-state-metrics sees each move up to a minute late.
	limits("moves", "0.4x43 0.101x39 0.4x39 0.101x40")
	add(usage, "restarts", `,id="1"`, "0+6x40 stale")
	add(usage, "restarts", `,id="2"`, "_x41 0+6x119")
	limits("restarts", "0.4x160")
	// Held from its fifth minute, so a sum that began again would fall. Then
	// nothing is scraped for ten minutes, or its usage alone is not.
	for pod, limit := range map[string]string{"unseen": "0.4x20 0.101x19 _x40 0.101x79", "unread": "0.4x20 0.101x139"} {
		add(usage, pod, "", "0+6x20 121.65+1.65x19 _x40 220.65+1.65x79")
		limits(pod, limit)
	}
	add(usage, "half", "", "0+3x160") // half of what it may use
	limits("half", "0.4x160")
	add(usage, "running", "", "6000+6x160")
	limits("running", "0.4x160")
	expect(`round(bex:free_cpu_seconds_total{pod="running"})`, "1m", map[string]float64{"running": share * 6000})
	const tenMinutes = `round(bex:free_cpu_seconds_total - bex:free_cpu_seconds_total offset 10m)`
	// The 15 seconds between the two containers have no CPU.
	expect(tenMinutes, "20m", map[string]float64{"moves": 60, "restarts": 59, "half": 30, "running": 60})
	expect(tenMinutes, "30m", map[string]float64{"moves": 60, "restarts": 60, "half": 30, "running": 60})
	expect(tenMinutes, "40m", map[string]float64{"moves": 60, "restarts": 60, "unseen": 60, "unread": 60, "half": 30, "running": 60})
	never := map[string]float64{"moves": 0, "restarts": 0, "unseen": 0, "unread": 0, "half": 0, "running": 0}
	expect(`resets(bex:free_cpu_seconds_total[40m])`, "40m", never)
	// No minute adds more than the plan's 6 seconds.
	expect(`max_over_time((bex:free_cpu_seconds_total - bex:free_cpu_seconds_total offset 1m)[39m:1m]) > bool 6.001`, "40m", never)
	p.run(t, promtool, freeCPURules(t))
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
		// A Free instance's seconds are added up against the plan, about 75
		// seconds late, whichever limit it runs under. The pod whose limit is
		// unknown has none on a Free service and the measured ones on a paid.
		{"the stream's CPU seconds", spent, "20m", map[string]float64{free: 112.5, before: 120, paid: 360, fresh: 22.5, held: 112.5}},
		{"the stream's CPU seconds before", spent, "10m", map[string]float64{free: 52.5, before: 60, paid: 180, gone: 52.5, held: 52.5}},
		{"a paid service's CPU seconds", spentPaid, "20m", map[string]float64{free: 112.5, before: 120, paid: 360, fresh: 22.5, held: 112.5, unknown: 240}},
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
