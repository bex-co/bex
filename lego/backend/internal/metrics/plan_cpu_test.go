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
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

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
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n")
	add := func(series, values string) {
		fmt.Fprintf(&b, "      - series: '%s'\n        values: '%s'\n", series, values)
	}
	usage := func(pod, lead string, cores float64, samples int) {
		add(fmt.Sprintf(`container_cpu_usage_seconds_total{namespace="ns",pod=%q,container="app"}`, pod), fmt.Sprintf("%s0+%gx%d", lead, cores*15, samples))
	}
	ksm := func(pod, lead string, request, limit float64, samples int) {
		for name, v := range map[string]float64{"requests": request, "limits": limit} {
			add(fmt.Sprintf(`kube_pod_container_resource_%s{namespace="ns",pod=%q,container="app",resource="cpu"}`, name, pod), fmt.Sprintf("%s%gx%d stale", lead, v, samples))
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
	add(fmt.Sprintf(`container_cpu_usage_seconds_total{namespace="ns",pod=%q,container="app"}`, held), "0+6x40 241.65+1.65x59")
	add(fmt.Sprintf(`kube_pod_container_resource_requests{namespace="ns",pod=%q,container="app",resource="cpu"}`, held), "0.1x100")
	add(fmt.Sprintf(`kube_pod_container_resource_limits{namespace="ns",pod=%q,container="app",resource="cpu"}`, held), "0.4x40 0.101x59")

	usageOn := func(free bool) string {
		return promResourceQueryFor(ResourceMetricsRangeRequest{Namespace: "ns", App: "web", Metric: MetricCPU, Resolution: time.Minute, Free: free})
	}
	cpu := usageOn(false)
	limit := promLimitQueryFor(ResourceLimitRangeRequest{Namespace: "ns", App: "web", Metric: MetricCPU, Resolution: time.Minute})
	stream := func(tier, name string) string {
		app := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: tier}}
		app.Namespace, app.Name = "ns", "web"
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
	b.WriteString("    promql_expr_test:\n")
	for _, c := range []struct {
		name, expr, at string
		want           map[string]float64
	}{
		{"usage", cpu, "20m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.1, held: 0.1, unknown: 0.2}},
		// On a Free service a pod whose share is not known yet stays within the plan.
		{"a Free service's usage", usageOn(true), "20m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.1, held: 0.1, unknown: 0.1}},
		// The two ran for part of the minute, 0.2 and 0.25 CPU by its rate.
		{"usage as one pod replaces another", cpu, "15m30s", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, fresh: 0.05, gone: 0.063, held: 0.1, unknown: 0.2}},
		{"usage before the limit moved", cpu, "8m", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, gone: 0.1, held: 0.1, unknown: 0.2}},
		// A minute under the higher limit, read beside the lower one.
		{"usage as the limit moves", cpu, "10m15s", map[string]float64{free: 0.1, before: 0.1, paid: 0.3, gone: 0.1, held: 0.1, unknown: 0.2}},
		{"limit", limit, "20m", plans},
		{"the stream's limit", streamed, "20m", plans},
		// A Free limit's seconds are a quarter of the measured ones, before and
		// after its limit moved, so the sum never jumps. The pod whose share is
		// unknown has none on a Free service and the measured ones on a paid.
		{"the stream's CPU seconds", spent, "20m", map[string]float64{free: 120, before: 120, paid: 360, fresh: 30, held: 76.5}},
		{"the stream's CPU seconds before", spent, "10m", map[string]float64{free: 60, before: 60, paid: 180, gone: 60, held: 60}},
		{"a paid service's CPU seconds", spentPaid, "20m", map[string]float64{free: 120, before: 120, paid: 360, fresh: 30, held: 76.5, unknown: 240}},
	} {
		// Rounded: a rate is exact only up to float error.
		fmt.Fprintf(&b, "      # %s\n      - expr: 'round(%s, 0.001)'\n        eval_time: %s\n        exp_samples:\n", c.name, strings.ReplaceAll(c.expr, "'", "''"), c.at)
		for pod, v := range c.want {
			fmt.Fprintf(&b, "          - labels: '{pod=%q}'\n            value: %g\n", pod, v)
		}
	}
	runPromtoolTests(t, promtool, b.String())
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
