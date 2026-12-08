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

package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/types/podmetrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestPrometheusQueryHonorsCancellationDuringResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := promInstantQuery(ctx, server.Client(), server.URL, "up")
	if err == nil || !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > time.Second {
		t.Fatalf("stalled Prometheus body err=%v elapsed=%s", err, time.Since(started))
	}
}

// fakePodMetricsList builds a minimal metrics-server PodMetricsList JSON body.
func fakePodMetricsList(items []struct{ cpu, mem string }) []byte {
	type usage struct {
		CPU    string `json:"cpu"`
		Memory string `json:"memory"`
	}
	type container struct {
		Name  string `json:"name"`
		Usage usage  `json:"usage"`
	}
	type item struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Containers []container `json:"containers"`
	}
	type list struct {
		Items []item `json:"items"`
	}
	var l list
	for i, it := range items {
		l.Items = append(l.Items, item{
			Metadata: struct {
				Name string `json:"name"`
			}{Name: "pod-" + string(rune('a'+i))},
			Containers: []container{
				{Name: "app", Usage: usage{CPU: it.cpu, Memory: it.mem}},
			},
		})
	}
	b, _ := json.Marshal(l)
	return b
}

func TestParsePodUsage(t *testing.T) {
	raw := fakePodMetricsList([]struct{ cpu, mem string }{
		{"100m", "128Mi"},
		{"250m", "256Mi"},
	})
	usage, err := podmetrics.Parse(raw)
	if err != nil {
		t.Fatalf("podmetrics.Parse: %v", err)
	}
	if len(usage) != 2 {
		t.Fatalf("len = %d, want 2", len(usage))
	}
	// pod-a: 0.1 CPU, 128 MiB
	if got := usage[0].CPUCores; got < 0.099 || got > 0.101 {
		t.Errorf("pod-a CPU = %.4f, want ~0.1", got)
	}
	if got := usage[0].MemoryBytes; got != float64(128*1024*1024) {
		t.Errorf("pod-a mem = %v, want 128 MiB", got)
	}
	// pod-b: 0.25 CPU, 256 MiB
	if got := usage[1].CPUCores; got < 0.249 || got > 0.251 {
		t.Errorf("pod-b CPU = %.4f, want ~0.25", got)
	}
}

func TestAutoscaleDesiredNilSpec(t *testing.T) {
	_, _, skip := autoscaleDesired(nil, []PodUsage{{Pod: "p", CPUCores: 0.5}}, 1, "starter")
	if !skip {
		t.Fatal("nil spec should skip")
	}
}

func TestAutoscaleDesiredNoUsage(t *testing.T) {
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)),
	}
	_, _, skip := autoscaleDesired(as, nil, 1, "starter")
	if !skip {
		t.Fatal("empty usage should skip")
	}
}

func TestAutoscaleDesiredBestEffortTier(t *testing.T) {
	// Best-effort tier has no limits — should hold steady.
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 999, MemoryBytes: 999e9}}
	_, _, skip := autoscaleDesired(as, usage, 1, "") // empty tier = best-effort
	if !skip {
		t.Fatal("best-effort tier should skip (no limits)")
	}
}

func TestAutoscaleDesiredScaleUp(t *testing.T) {
	// starter tier: 0.5 CPU, 512 MiB
	// target: 80% CPU → 0.5 * 0.8 = 0.4 CPU per pod target
	// current: 1 pod using 0.6 CPU → desired = ceil(1 * 0.6/0.4) = 2
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 0.6, MemoryBytes: 100 * 1024 * 1024}}
	got, _, skip := autoscaleDesired(as, usage, 1, "starter")
	if skip {
		t.Fatal("should not skip for starter tier")
	}
	if got != 2 {
		t.Errorf("desired = %d, want 2", got)
	}
}

func TestAutoscaleDesiredScaleDown(t *testing.T) {
	// 3 pods, each using 0.05 CPU (very low).
	// starter: 0.5 CPU limit, target 80% → 0.4 CPU/pod target
	// avg usage per pod = 0.05 CPU
	// desired = ceil(3 * 0.05/0.4) = ceil(0.375) = 1
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)),
	}
	usage := []PodUsage{
		{Pod: "p1", CPUCores: 0.05},
		{Pod: "p2", CPUCores: 0.05},
		{Pod: "p3", CPUCores: 0.05},
	}
	got, _, skip := autoscaleDesired(as, usage, 3, "starter")
	if skip {
		t.Fatal("should not skip")
	}
	if got != 1 {
		t.Errorf("desired = %d, want 1", got)
	}
}

func TestAutoscaleDesiredClampToMax(t *testing.T) {
	// 1 pod, 10× over target → would be 10, but max is 3
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      3,
		TargetCPUPercent: new(int32(10)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 0.5}} // starter limit 0.5; target 10% = 0.05
	got, _, skip := autoscaleDesired(as, usage, 1, "starter")
	if skip {
		t.Fatal("should not skip")
	}
	if got != 3 {
		t.Errorf("desired = %d, want 3 (clamped to max)", got)
	}
}

func TestAutoscaleDesiredCapsOversizedBounds(t *testing.T) {
	// A hand-applied App CR can carry min/max far above the CRD/API ceiling
	// when the apiserver is bypassed (fake client, pre-schema objects). The
	// operator must still refuse to compute a Deployment target past MaxReplicas.
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      1_000_000_000,
		TargetCPUPercent: new(int32(1)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 0.5}}
	got, _, skip := autoscaleDesired(as, usage, 1, "starter")
	if skip {
		t.Fatal("should not skip")
	}
	if got != appv1alpha1.MaxReplicas {
		t.Errorf("desired = %d, want platform ceiling %d", got, appv1alpha1.MaxReplicas)
	}
}

func TestAutoscaleDesiredClampToMin(t *testing.T) {
	// Min replicas = 2; computed would be 1
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      2,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 0.05}}
	got, _, skip := autoscaleDesired(as, usage, 1, "starter")
	if skip {
		t.Fatal("should not skip")
	}
	if got != 2 {
		t.Errorf("desired = %d, want 2 (clamped to min)", got)
	}
}

func TestAutoscaleDesiredMemoryMetric(t *testing.T) {
	// standard: 1 CPU, 2 Gi — target mem 50% → 1 Gi per pod
	// 1 pod using 1.5 Gi → desired = ceil(1 * 1.5/1.0) = 2
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:             true,
		MinReplicas:         1,
		MaxReplicas:         5,
		TargetMemoryPercent: new(int32(50)),
	}
	usage := []PodUsage{{Pod: "p", CPUCores: 0.1, MemoryBytes: 1.5 * 1024 * 1024 * 1024}}
	got, _, skip := autoscaleDesired(as, usage, 1, "standard")
	if skip {
		t.Fatal("should not skip")
	}
	if got != 2 {
		t.Errorf("desired = %d, want 2", got)
	}
}

func TestAutoscaleDesiredBothMetrics(t *testing.T) {
	// CPU says scale to 2, memory says scale to 3 → max wins → 3
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:             true,
		MinReplicas:         1,
		MaxReplicas:         5,
		TargetCPUPercent:    new(int32(80)),
		TargetMemoryPercent: new(int32(50)),
	}
	// starter: 0.5 CPU, 512 MiB
	// CPU: target 0.4, avg usage 0.6 → desired = ceil(1*0.6/0.4) = 2
	// mem: target 256 MiB (50% of 512), avg usage 768 MiB → desired = ceil(1*768/256) = 3
	usage := []PodUsage{{Pod: "p", CPUCores: 0.6, MemoryBytes: 768 * 1024 * 1024}}
	got, _, skip := autoscaleDesired(as, usage, 1, "starter")
	if skip {
		t.Fatal("should not skip")
	}
	if got != 3 {
		t.Errorf("desired = %d, want 3 (max of cpu=2, mem=3)", got)
	}
}

// w10/062: autoscaleDesired applies HPA's 10% relative target tolerance
// deadband (|avg/target - 1.0| <= 0.10) per enabled criterion so utilization
// jitter around the target does not flap replicas, while scaling normally
// outside the band and always honoring [minR, maxR] clamping.
func TestAutoscaleDesiredToleranceDeadband(t *testing.T) {
	// standard tier: 1.0 CPU, 2 GiB memory.
	const memLimit = 2.0 * 1024 * 1024 * 1024
	usageAt := func(n int32, cpuPct, memPct float64) []PodUsage {
		out := make([]PodUsage, n)
		for i := range n {
			out[i] = PodUsage{
				Pod:         "p" + strconv.Itoa(int(i)),
				CPUCores:    cpuPct / 100.0,
				MemoryBytes: memPct / 100.0 * memLimit,
			}
		}
		return out
	}

	cases := []struct {
		name    string
		as      *appv1alpha1.AutoscalingSpec
		current int32
		cpuPct  float64
		memPct  float64
		want    int32
	}{
		{
			name: "cpu slightly above target holds (60.5% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 2, cpuPct: 60.5, want: 2,
		},
		{
			name: "cpu at exact upper tolerance boundary holds (66% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 2, cpuPct: 66.0, want: 2,
		},
		{
			name: "cpu slightly below target holds (55% on 60% would scale 12->11 without tolerance)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 12, cpuPct: 55.0, want: 12,
		},
		{
			name: "cpu at exact lower tolerance boundary holds (54% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 12, cpuPct: 54.0, want: 12,
		},
		{
			name: "cpu above tolerance band scales up (67% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 2, cpuPct: 67.0, want: 3,
		},
		{
			name: "cpu below tolerance band scales down (53% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)),
			},
			current: 12, cpuPct: 53.0, want: 11,
		},
		{
			name: "memory inside tolerance band holds above target (65% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetMemoryPercent: new(int32(60)),
			},
			current: 2, memPct: 65.0, want: 2,
		},
		{
			name: "memory inside tolerance band holds below target (55% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetMemoryPercent: new(int32(60)),
			},
			current: 12, memPct: 55.0, want: 12,
		},
		{
			name: "memory above tolerance band scales up (67% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetMemoryPercent: new(int32(60)),
			},
			current: 2, memPct: 67.0, want: 3,
		},
		{
			name: "memory below tolerance band scales down (53% on 60%)",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetMemoryPercent: new(int32(60)),
			},
			current: 12, memPct: 53.0, want: 11,
		},
		{
			name: "dual-metric: cpu inside band, memory above band scales up to memory vote",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20,
				TargetCPUPercent: new(int32(60)), TargetMemoryPercent: new(int32(60)),
			},
			current: 2, cpuPct: 62.0, memPct: 90.0, want: 3,
		},
		{
			name: "dual-metric: cpu inside band, memory well below band holds at current",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 20,
				TargetCPUPercent: new(int32(60)), TargetMemoryPercent: new(int32(60)),
			},
			current: 12, cpuPct: 55.0, memPct: 10.0, want: 12,
		},
		{
			name: "current below minR clamps up to minR even inside tolerance band",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 4, MaxReplicas: 10, TargetCPUPercent: new(int32(60)),
			},
			current: 2, cpuPct: 60.0, want: 4,
		},
		{
			name: "current above maxR clamps down to maxR even inside tolerance band",
			as: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: new(int32(60)),
			},
			current: 5, cpuPct: 60.0, want: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, skip := autoscaleDesired(tc.as, usageAt(tc.current, tc.cpuPct, tc.memPct), tc.current, "standard")
			if skip {
				t.Fatal("should not skip")
			}
			if got != tc.want {
				t.Errorf("autoscaleDesired = %d, want %d", got, tc.want)
			}
		})
	}
}

// Turning on edge caching never scales a service out (w3/m487). The edge-cache
// sidecar shares the service's pods, but Render's cache runs on its CDN,
// outside the instance, so the autoscaler must reach the same count from
// metrics-server's payload with the sidecar as from the app container alone.
// Here the sidecar's 200Mi would lift each instance from 300Mi to 500Mi, well
// past starter's 80% memory target (409.6Mi) and its 10% tolerance band, and
// buy a third instance.
func TestAutoscalingLeavesTheEdgeCacheSidecarOut(t *testing.T) {
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:             true,
		MinReplicas:         1,
		MaxReplicas:         5,
		TargetCPUPercent:    new(int32(80)),
		TargetMemoryPercent: new(int32(80)),
	}
	payload := func(sidecar string) []byte {
		pod := func(name string) string {
			return `{"metadata":{"name":"` + name + `"},"containers":[{"name":"app","usage":{"cpu":"300m","memory":"300Mi"}}` + sidecar + `]}`
		}
		return []byte(`{"items":[` + pod("web-6d5896f9c9-aaaaa") + `,` + pod("web-6d5896f9c9-bbbbb") + `]}`)
	}
	desired := func(raw []byte) int32 {
		t.Helper()
		usage, err := podmetrics.Parse(raw)
		if err != nil {
			t.Fatalf("podmetrics.Parse: %v", err)
		}
		got, _, skip := autoscaleDesired(as, usage, 2, "starter")
		if skip {
			t.Fatal("should not skip")
		}
		return got
	}
	alone := desired(payload(""))
	if alone != 2 {
		t.Fatalf("app container alone: desired = %d, want 2", alone)
	}
	if got := desired(payload(`,{"name":"edge-cache","usage":{"cpu":"80m","memory":"200Mi"}}`)); got != alone {
		t.Errorf("with the edge-cache sidecar: desired = %d, want %d, the same as the app container alone", got, alone)
	}
}

// TestApplyAutoscalingWritesAnnotationNotSpec is a regression test for the
// 2026-07-12 incident where applyAutoscaling patched spec.replicas, bumping
// metadata.generation on every autoscaler tick and causing git-backed Apps
// (eden-cms-v2-git) to rebuild 51 times and fill the Zot registry (9.7 Gi).
// The fix: persist the desired count in annotAutoscaleReplicas instead, which
// does NOT bump generation and therefore does NOT trigger a rebuild.
func TestApplyAutoscalingWritesAnnotationNotSpec(t *testing.T) {
	scheme := wakeScheme()

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-app",
			Namespace: "default",
		},
		Spec: appv1alpha1.AppSpec{
			Tier:     "starter",
			Replicas: 1,
			Autoscaling: &appv1alpha1.AutoscalingSpec{
				Enabled:          true,
				MinReplicas:      1,
				MaxReplicas:      5,
				TargetCPUPercent: new(int32(80)),
			},
		},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()

	// MetricsReader returns one pod at 0.6 CPU on starter tier (limit 0.5 CPU):
	// target = 80% of 0.5 = 0.4; desired = ceil(1 * 0.6/0.4) = 2
	r := &AppReconciler{
		Client: cl,
		MetricsReader: func(_ context.Context, _, _ string) ([]PodUsage, error) {
			return []PodUsage{{Pod: "pod-a", CPUCores: 0.6, MemoryBytes: 64 * 1024 * 1024}}, nil
		},
	}

	got, _ := r.applyAutoscaling(context.Background(), app, 1, settledDeployment(app, 1, "rev-1"))

	if got != 2 {
		t.Errorf("applyAutoscaling returned %d, want 2", got)
	}

	// spec.replicas must NOT have been touched — any change bumps generation
	// and triggers an unnecessary rebuild on git-backed Apps.
	if app.Spec.Replicas != 1 {
		t.Errorf("spec.replicas = %d, want 1 (must not be modified by autoscaler)", app.Spec.Replicas)
	}

	// The desired count must be persisted in the annotation.
	if got := app.Annotations[annotAutoscaleReplicas]; got != "2" {
		t.Errorf("annotation %s = %q, want \"2\"", annotAutoscaleReplicas, got)
	}

	// Confirm the patch was written to the fake store (not just the in-memory object).
	var stored appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatalf("get stored app: %v", err)
	}
	if stored.Spec.Replicas != 1 {
		t.Errorf("stored spec.replicas = %d, want 1", stored.Spec.Replicas)
	}
	if v := stored.Annotations[annotAutoscaleReplicas]; v != "2" {
		t.Errorf("stored annotation %s = %q, want \"2\"", annotAutoscaleReplicas, v)
	}
	if transition := app.Status.Autoscaling; transition == nil ||
		transition.State != appv1alpha1.AutoscalingTransitionStarted ||
		transition.FromReplicas != 1 || transition.ToReplicas != 2 {
		t.Fatalf("autoscaling status = %+v, want Started 1→2", transition)
	}
}

func TestCompleteAutoscalingTransitionEndsOnlyAtReadyTarget(t *testing.T) {
	app := &appv1alpha1.App{Status: appv1alpha1.AppStatus{
		Autoscaling: &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-1", FromReplicas: 1, ToReplicas: 3,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: "2026-07-18T12:00:00Z",
		},
	}}
	now := time.Date(2026, 7, 18, 12, 1, 0, 0, time.UTC)
	completeAutoscalingTransition(app, 3, 2, now)
	if app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionStarted {
		t.Fatal("transition ended before every target replica was ready")
	}
	completeAutoscalingTransition(app, 3, 3, now)
	if app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded || app.Status.Autoscaling.FinishedAt == "" {
		t.Fatalf("completed transition = %+v, want Ended with finishedAt", app.Status.Autoscaling)
	}
	finished := app.Status.Autoscaling.FinishedAt
	completeAutoscalingTransition(app, 3, 3, now.Add(time.Minute))
	if app.Status.Autoscaling.FinishedAt != finished {
		t.Fatal("reconcile retry changed an already-ended transition")
	}
}

// autoscaledApp is a starter-tier App the autoscaler holds at three replicas,
// with a scale-down stamped at stamped.
func autoscaledApp(stamped time.Time) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "test-app", Namespace: "default", Annotations: map[string]string{
			annotAutoscaleReplicas:  "3",
			annotAutoscaleScaleDown: stamped.UTC().Format(time.RFC3339),
		}},
		Spec: appv1alpha1.AppSpec{Tier: "starter", Replicas: 1, Autoscaling: &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 5, TargetCPUPercent: new(int32(80)),
		}},
	}
}

// podsAt is n pods using cpu cores each.
func podsAt(n int32, cpu float64) []PodUsage {
	out := make([]PodUsage, n)
	for i := range n {
		out[i] = PodUsage{Pod: string('a' + i), CPUCores: cpu}
	}
	return out
}

// threePodsAt is three pods using cpu cores each. On the starter tier the
// target is 0.4 cores a pod: at 0.35 the autoscaler wants three, at 0.05 one.
func threePodsAt(cpu float64) []PodUsage {
	return podsAt(3, cpu)
}

// TestARecoveredSignalVoidsAPendingScaleDown (w5/109): a dip stamps a pending
// scale-down, and when the signal came back to the current count nothing
// cleared that stamp. A later one-tick dip read the old stamp, past the
// window, and scaled down at once. The window exists to require a sustained
// low signal, so any recovery voids the stamp and the new dip waits again.
func TestARecoveredSignalVoidsAPendingScaleDown(t *testing.T) {
	for _, tc := range []struct {
		name      string
		recovered []PodUsage
		replicas  int32
	}{
		{"back to the current count", threePodsAt(0.35), 3},
		{"above it", threePodsAt(0.5), 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := autoscaledApp(time.Now().Add(-20 * time.Minute)) // a dip long ago
			usage := tc.recovered
			r := &AppReconciler{
				Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return usage, nil },
			}

			if got, _ := r.applyAutoscaling(context.Background(), app, 3, nil); got != tc.replicas {
				t.Fatalf("the recovered signal scaled to %d, want %d", got, tc.replicas)
			}
			completeAutoscalingTransition(app, tc.replicas, tc.replicas, time.Now())
			usage = podsAt(tc.replicas, 0.05)
			if got, _ := r.applyAutoscaling(context.Background(), app, tc.replicas, nil); got != tc.replicas {
				t.Fatalf("the new dip scaled to %d at once, want it held for a full window", got)
			}
			if stamped, err := time.Parse(time.RFC3339, app.Annotations[annotAutoscaleScaleDown]); err != nil || time.Since(stamped) > time.Minute {
				t.Fatalf("scale-down stamp = %q, want the new dip's", app.Annotations[annotAutoscaleScaleDown])
			}
		})
	}
}

// TestACommittedScaleDownSettlesInOneWrite (w5/109): committing a scale-down
// cleared the stamp and recorded the new count in two writes. When one failed
// and the other landed, the stamp was gone, so the next pass started the window
// over. One write now carries both: when it fails, the stamp stays, and the
// retry commits.
func TestACommittedScaleDownSettlesInOneWrite(t *testing.T) {
	app := autoscaledApp(time.Now().Add(-scaleDownStabilizationWindow - time.Minute))
	failed := false
	cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if data, _ := patch.Data(obj); !failed && bytes.Contains(data, []byte(annotAutoscaleScaleDown)) {
				failed = true
				return errors.New("injected patch failure")
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	}).Build()
	r := &AppReconciler{
		Client:        cl,
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return threePodsAt(0.05), nil },
	}

	got, _ := r.applyAutoscaling(context.Background(), app, 3, nil)
	if !failed {
		t.Fatal("setup: the pass never wrote the stamp's clear")
	}
	if got != 3 {
		t.Fatalf("the pass whose write failed scaled to %d, want it held at 3", got)
	}
	if got, _ := r.applyAutoscaling(context.Background(), app, 3, nil); got != 1 {
		t.Fatalf("the retry scaled to %d, want 1: a failed write must not restart the window", got)
	}
}

// TestAnUnreadableScaleDownStampRestartsTheWindow (w5/120): a stamp that does
// not parse held every dip and was never written again, so a sustained dip
// never scaled down. It is now treated as no stamp: the pass stamps anew and
// holds for a full window from there.
func TestAnUnreadableScaleDownStampRestartsTheWindow(t *testing.T) {
	app := autoscaledApp(time.Now())
	app.Annotations[annotAutoscaleScaleDown] = "not-a-time"
	r := &AppReconciler{
		Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return threePodsAt(0.05), nil },
	}

	if got, _ := r.applyAutoscaling(context.Background(), app, 3, nil); got != 3 {
		t.Fatalf("the dip scaled to %d at once, want it held", got)
	}
	if stamped, err := time.Parse(time.RFC3339, app.Annotations[annotAutoscaleScaleDown]); err != nil || time.Since(stamped) > time.Minute {
		t.Fatalf("scale-down stamp = %q, want a fresh one", app.Annotations[annotAutoscaleScaleDown])
	}
	if got := app.Annotations[annotAutoscaleScaleDownTo]; got != "1" {
		t.Fatalf("the fresh window records %q, want the first reading's 1", got)
	}
}

// TestAScaleDownWindowCommitsTheHighestCountItAskedFor (w5/120): a shallow
// dip stamped the window, and one deep reading at its end committed the deep
// count at once. As HPA's stabilization does, the window now commits the
// highest count any reading in it asked for. A shallower reading while it runs
// raises that record.
func TestAScaleDownWindowCommitsTheHighestCountItAskedFor(t *testing.T) {
	ctx := context.Background()
	usage := threePodsAt(0.2) // wants two of three: a shallow dip
	app := autoscaledApp(time.Now().Add(-time.Minute))
	app.Annotations[annotAutoscaleScaleDownTo] = "1"
	r := &AppReconciler{
		Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return usage, nil },
	}

	if got, _ := r.applyAutoscaling(ctx, app, 3, nil); got != 3 {
		t.Fatalf("the shallow reading scaled to %d inside the window, want it held", got)
	}
	if got := app.Annotations[annotAutoscaleScaleDownTo]; got != "2" {
		t.Fatalf("the window records %q, want the shallower 2", got)
	}

	app.Annotations[annotAutoscaleScaleDown] = time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)
	if err := r.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	usage = threePodsAt(0.05) // wants one: a deep reading at the end
	if got, _ := r.applyAutoscaling(ctx, app, 3, nil); got != 2 {
		t.Fatalf("the window committed %d, want the 2 the whole window supports", got)
	}
	if scaleDownPending(app) {
		t.Fatalf("the committed window is still recorded: %v", app.Annotations)
	}
}

// TestAPauseInAutoscalingClearsAPendingScaleDown (w5/120): desiredReplicas
// skips the autoscaler while the App is suspended or autoscaling is off, so a
// stamp from before the pause survived it. After the window, the first low
// reading committed at once. A pass that skips autoscaling now clears the
// window, and the dip after the pause waits a full window again.
func TestAPauseInAutoscalingClearsAPendingScaleDown(t *testing.T) {
	for name, pause := range map[string]func(*appv1alpha1.App){
		"suspended":         func(a *appv1alpha1.App) { a.Spec.Suspended = true },
		"autoscaling off":   func(a *appv1alpha1.App) { a.Spec.Autoscaling.Enabled = false },
		"autoscaling unset": func(a *appv1alpha1.App) { a.Spec.Autoscaling = nil },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			app := autoscaledApp(time.Now().Add(-20 * time.Minute)) // a dip from before the pause
			app.Annotations[annotAutoscaleScaleDownTo] = "1"
			r := &AppReconciler{
				Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return threePodsAt(0.05), nil },
			}
			paused := app.DeepCopy()
			pause(paused)
			r.desiredReplicas(ctx, paused, effectiveReplicas(paused), releaseObservation{})
			if scaleDownPending(paused) {
				t.Fatalf("the paused pass left the window recorded: %v", paused.Annotations)
			}

			resumed := paused.DeepCopy()
			resumed.Spec = app.Spec
			if got, _ := r.applyAutoscaling(ctx, resumed, 3, settledDeployment(resumed, 3, "")); got != 3 {
				t.Fatalf("the first dip after the pause scaled to %d, want it held for a full window", got)
			}
		})
	}
}

// TestTurningAutoscalingBackOnStartsFromTheServicesOwnCount (w5/130): every
// autoscaled pass starts from the count the autoscaler last chose, and nothing
// cleared it when autoscaling was turned off. Turned back on, a service set to
// one replica whose autoscaler had chosen four jumped to four, and the
// scale-down window held it there. A scale-up still under way held at its
// target the same way. Turning autoscaling off now forgets the count and ends
// the transition. Suspending, or losing the metrics reader, keeps both, so the
// service resumes where it was.
func TestTurningAutoscalingBackOnStartsFromTheServicesOwnCount(t *testing.T) {
	off := func(_ *AppReconciler, a *appv1alpha1.App) { a.Spec.Autoscaling.Enabled = false }
	for name, tc := range map[string]struct {
		midScale bool
		pause    func(*AppReconciler, *appv1alpha1.App)
		want     int32
	}{
		"autoscaling off":           {pause: off, want: 1},
		"autoscaling off mid-scale": {midScale: true, pause: off, want: 1},
		"autoscaling unset":         {pause: func(_ *AppReconciler, a *appv1alpha1.App) { a.Spec.Autoscaling = nil }, want: 1},
		"suspended":                 {pause: func(_ *AppReconciler, a *appv1alpha1.App) { a.Spec.Suspended = true }, want: 4},
		"metrics unwired":           {pause: func(r *AppReconciler, _ *appv1alpha1.App) { r.MetricsReader = nil }, want: 4},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			app := autoscaledApp(time.Now())
			// No window pending, so forgetting the count is a write of its own.
			delete(app.Annotations, annotAutoscaleScaleDown)
			app.Annotations[annotAutoscaleReplicas] = "4"
			if tc.midScale {
				app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
					TransitionID: "to-4", FromReplicas: 1, ToReplicas: 4,
					State: appv1alpha1.AutoscalingTransitionStarted, StartedAt: time.Now().Format(time.RFC3339Nano),
				}
			}
			reader := func(context.Context, string, string) ([]PodUsage, error) { return threePodsAt(0.05), nil }
			r := &AppReconciler{
				Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build(),
				MetricsReader: reader,
			}
			paused := app.DeepCopy()
			tc.pause(r, paused)
			r.desiredReplicas(ctx, paused, effectiveReplicas(paused), releaseObservation{})
			if tc.midScale && paused.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
				t.Fatalf("turning autoscaling off left its transition %s", paused.Status.Autoscaling.State)
			}

			// The pass writes its status; the stored App, which never paused, is
			// the service turned back on.
			r.MetricsReader = reader
			resumed := &appv1alpha1.App{}
			if err := r.Get(ctx, client.ObjectKeyFromObject(app), resumed); err != nil {
				t.Fatal(err)
			}
			resumed.Status = paused.Status
			if err := r.Status().Update(ctx, resumed); err != nil {
				t.Fatal(err)
			}
			if got, _, _ := r.desiredReplicas(ctx, resumed, effectiveReplicas(resumed), releaseObservation{}); got != tc.want {
				t.Fatalf("turned back on at %d replicas, want %d", got, tc.want)
			}
		})
	}
}

// TestAScaleDownWindowHonorsAMaxLoweredWhileItRan (w5/120): the window's
// record predates a change to the bounds. When max is lowered below it, the
// window commits within the new max rather than at the old record.
func TestAScaleDownWindowHonorsAMaxLoweredWhileItRan(t *testing.T) {
	app := autoscaledApp(time.Now().Add(-scaleDownStabilizationWindow - time.Minute))
	app.Annotations[annotAutoscaleReplicas] = "5"
	app.Annotations[annotAutoscaleScaleDownTo] = "4"
	app.Spec.Autoscaling.MaxReplicas = 2
	fivePods := append(threePodsAt(0.05), PodUsage{Pod: "d", CPUCores: 0.05}, PodUsage{Pod: "e", CPUCores: 0.05})
	r := &AppReconciler{
		Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return fivePods, nil },
	}

	if got, _ := r.applyAutoscaling(context.Background(), app, 5, nil); got != 2 {
		t.Fatalf("the window committed %d, want the new max 2", got)
	}
}

// TestUnwiredMetricsClearAPendingScaleDown (w5/120): an operator without a
// metrics reader never runs the autoscaler, so a window recorded before it
// lost one must not survive to commit on the first reading after.
func TestUnwiredMetricsClearAPendingScaleDown(t *testing.T) {
	app := autoscaledApp(time.Now().Add(-20 * time.Minute))
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build()}

	r.desiredReplicas(context.Background(), app, effectiveReplicas(app), releaseObservation{})
	if scaleDownPending(app) {
		t.Fatalf("the unwired pass left the window recorded: %v", app.Annotations)
	}
}

// w4/571: while a web image release is held, its new pods run beside the
// serving ones without traffic; their start-up usage must not scale the
// service in the middle of its deploy.
func TestAHeldWebImageReleaseHoldsTheReplicaCount(t *testing.T) {
	app := autoscaledApp(time.Now())
	app.Spec.Type, app.Spec.PortMode = appv1alpha1.TypeWebService, appv1alpha1.PortModeWebImageV1
	app.Spec.Image = "docker.io/traefik/whoami:v1.10.3"
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:a", Revision: "rev-1", PrimaryPort: 80}
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{HTTPSelection: appv1alpha1.HTTPSelectionDetected, Image: "nginx@sha256:b", Revision: "rev-2", PrimaryPort: 80}
	if !webImageReleaseHeld(app) {
		t.Fatal("the fixture is not a held release")
	}
	read := false
	r := &AppReconciler{
		Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
			read = true
			return threePodsAt(2), nil
		},
	}
	if got, requeue := r.applyAutoscaling(context.Background(), app, 3, nil); got != 3 || !requeue || read {
		t.Fatalf("held release: replicas %d requeue %v metrics read %v, want 3, true, unread", got, requeue, read)
	}
}

// w6/m793: autoscaleDesired scales from the active serving replica count
// (current) rather than raw len(usage), holding steady when metrics-server
// omits one or more Ready pods during startup and never inflating on excess
// samples.
func TestAutoscaleDesiredUsesActiveReplicaCountAndHoldsOnPartialSamples(t *testing.T) {
	as := &appv1alpha1.AutoscalingSpec{
		Enabled:          true,
		MinReplicas:      1,
		MaxReplicas:      5,
		TargetCPUPercent: new(int32(80)), // starter 0.5 CPU → 0.4 CPU/pod target
	}

	t.Run("partial coverage holds steady on low usage", func(t *testing.T) {
		got, _, skip := autoscaleDesired(as, podsAt(3, 0.05), 4, "starter")
		if !skip || got != 4 {
			t.Fatalf("partial sample (3 of 4) = (%d, %v), want (4, true)", got, skip)
		}
	})

	t.Run("partial coverage holds steady on high usage", func(t *testing.T) {
		got, _, skip := autoscaleDesired(as, podsAt(3, 0.45), 4, "starter")
		if !skip || got != 4 {
			t.Fatalf("partial sample (3 of 4) = (%d, %v), want (4, true)", got, skip)
		}
	})

	t.Run("zero current holds steady", func(t *testing.T) {
		got, _, skip := autoscaleDesired(as, podsAt(1, 0.5), 0, "starter")
		if !skip || got != 0 {
			t.Fatalf("zero current = (%d, %v), want (0, true)", got, skip)
		}
	})

	t.Run("extra samples scale from active count not len(usage)", func(t *testing.T) {
		// 2 active replicas; 3 samples each at 0.35 CPU (87.5% of 0.4 target).
		// Using len(usage)=3 would compute ceil(3 * 0.35/0.4) = 3; using
		// current=2 keeps ceil(2 * 0.35/0.4) = 2.
		got, _, skip := autoscaleDesired(as, podsAt(3, 0.35), 2, "starter")
		if skip || got != 2 {
			t.Fatalf("extra samples (3 for 2 active) = (%d, %v), want (2, false)", got, skip)
		}
	})
}

func makeTestPod(name string, labels map[string]string, ready, terminating bool) *corev1.Pod {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			Labels:    labels,
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{{
				Type:   corev1.PodReady,
				Status: status,
			}},
		},
	}
	if terminating {
		now := metav1.Now()
		pod.DeletionTimestamp = &now
		pod.Finalizers = []string{"test/finalizer"}
	}
	return pod
}

func settledDeployment(app *appv1alpha1.App, replicas int32, revision string) *appsv1.Deployment {
	labels := map[string]string{labelApp: app.Name, labelAppID: "srv-test"}
	if revision != "" {
		labels[labelRevision] = revision
	}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace, Generation: 2},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
			},
		},
		Status: appsv1.DeploymentStatus{
			ObservedGeneration: 2,
			Replicas:           replicas,
			UpdatedReplicas:    replicas,
			ReadyReplicas:      replicas,
			AvailableReplicas:  replicas,
		},
	}
}

// w6/m793: pre-deploy Job pods, terminating pods, unready pods, and old-revision
// pods must never skew autoscaling utilization or trigger spurious scaling.
func TestApplyAutoscalingExcludesNonServingPods(t *testing.T) {
	ctx := context.Background()

	t.Run("ignores spiking pre-deploy, terminating, unready, and old-revision pods", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "web", Namespace: "default",
				Annotations: map[string]string{annotAutoscaleReplicas: "2"},
			},
			Spec: appv1alpha1.AppSpec{
				Tier: "starter", Replicas: 2,
				Autoscaling: &appv1alpha1.AutoscalingSpec{
					Enabled: true, MinReplicas: 1, MaxReplicas: 5, TargetCPUPercent: new(int32(80)),
				},
			},
		}
		dep := settledDeployment(app, 2, "rev-2")
		servingLabels := map[string]string{labelApp: "web", labelAppID: "srv-web", labelRevision: "rev-2"}
		pods := []client.Object{
			app,
			makeTestPod("web-serving-1", servingLabels, true, false),
			makeTestPod("web-serving-2", servingLabels, true, false),
			makeTestPod("web-predeploy", map[string]string{labelApp: "web", "app.bex.co/component": "pre-deploy"}, true, false),
			makeTestPod("web-terminating", servingLabels, true, true),
			makeTestPod("web-unready", servingLabels, false, false),
			makeTestPod("web-old-rev", map[string]string{labelApp: "web", labelAppID: "srv-web", labelRevision: "rev-1"}, true, false),
		}
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(pods...).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				// Serving pods are comfortable (0.30 CPU vs 0.40 target → stay at 2);
				// non-serving pods spike at 2.0 CPU each (would drive to max=5 if included).
				return []PodUsage{
					{Pod: "web-serving-1", CPUCores: 0.30},
					{Pod: "web-serving-2", CPUCores: 0.30},
					{Pod: "web-predeploy", CPUCores: 2.0},
					{Pod: "web-terminating", CPUCores: 2.0},
					{Pod: "web-unready", CPUCores: 2.0},
					{Pod: "web-old-rev", CPUCores: 2.0},
				}, nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 2, dep)
		if got != 2 || !requeue {
			t.Fatalf("got (%d, %v), want (2, true) — non-serving pods must not skew utilization", got, requeue)
		}
		if app.Status.Autoscaling != nil {
			t.Fatalf("unexpected autoscaling transition started: %+v", app.Status.Autoscaling)
		}
	})

	t.Run("holds steady when only non-serving pods exist in namespace", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "web", Namespace: "default",
				Annotations: map[string]string{annotAutoscaleReplicas: "1"},
			},
			Spec: appv1alpha1.AppSpec{
				Tier: "starter", Replicas: 1,
				Autoscaling: &appv1alpha1.AutoscalingSpec{
					Enabled: true, MinReplicas: 1, MaxReplicas: 5, TargetCPUPercent: new(int32(80)),
				},
			},
		}
		predeployPod := makeTestPod("web-predeploy", map[string]string{labelApp: "web"}, true, false)
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app, predeployPod).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return []PodUsage{{Pod: "web-predeploy", CPUCores: 2.0}}, nil
			},
		}
		got, requeue := r.applyAutoscaling(ctx, app, 1, nil)
		if got != 1 || !requeue {
			t.Fatalf("only pre-deploy pod present: got (%d, %v), want (1, true)", got, requeue)
		}
		if app.Status.Autoscaling != nil {
			t.Fatalf("unexpected autoscaling transition: %+v", app.Status.Autoscaling)
		}
	})

	t.Run("holds steady when listing pods fails", func(t *testing.T) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "web", Namespace: "default",
				Annotations: map[string]string{annotAutoscaleReplicas: "2"},
			},
			Spec: appv1alpha1.AppSpec{
				Tier: "starter", Replicas: 2,
				Autoscaling: &appv1alpha1.AutoscalingSpec{
					Enabled: true, MinReplicas: 1, MaxReplicas: 5, TargetCPUPercent: new(int32(80)),
				},
			},
		}
		cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
			List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
				return errors.New("apiserver pod list unavailable")
			},
		}).Build()
		r := &AppReconciler{
			Client: cl,
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return []PodUsage{{Pod: "a", CPUCores: 2.0}, {Pod: "b", CPUCores: 2.0}}, nil
			},
		}
		got, requeue := r.applyAutoscaling(ctx, app, 2, nil)
		if got != 2 || !requeue {
			t.Fatalf("pod list failure: got (%d, %v), want (2, true)", got, requeue)
		}
	})
}

// w6/m793: active Deployment rollouts (rolling deploys with surge/draining pods,
// stale observed generation, or unavailable replicas) and active platform
// zero-downtime redeploys hold the current replica count without reading
// metrics. The first low reading after either kind of rollout starts a fresh
// scale-down window across web, private, and worker services.
func TestApplyAutoscalingPausesDuringRolloutAndPlatformRedeploy(t *testing.T) {
	ctx := context.Background()
	elapsedStamp := time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)

	cases := []struct {
		name        string
		serviceType string
		mutate      func(*appv1alpha1.App, *appsv1.Deployment)
		settle      func(*appv1alpha1.App, *appsv1.Deployment)
	}{
		{
			name:        "rolling deploy surge on web service",
			serviceType: appv1alpha1.TypeWebService,
			mutate: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Status = appsv1.DeploymentStatus{
					ObservedGeneration: dep.Generation,
					Replicas:           5,
					UpdatedReplicas:    2,
					ReadyReplicas:      4,
					AvailableReplicas:  4,
				}
			},
			settle: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Status = appsv1.DeploymentStatus{
					ObservedGeneration: dep.Generation,
					Replicas:           4,
					UpdatedReplicas:    4,
					ReadyReplicas:      4,
					AvailableReplicas:  4,
				}
			},
		},
		{
			name:        "stale observed generation on private service",
			serviceType: appv1alpha1.TypePrivateService,
			mutate: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Generation = 3
				dep.Status.ObservedGeneration = 2
			},
			settle: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Status.ObservedGeneration = 3
			},
		},
		{
			name:        "unavailable replica during rollout on background worker",
			serviceType: appv1alpha1.TypeBackgroundWorker,
			mutate: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Status.AvailableReplicas = 3
			},
			settle: func(_ *appv1alpha1.App, dep *appsv1.Deployment) {
				dep.Status.AvailableReplicas = 4
			},
		},
		{
			name:        "active platform zero-downtime redeploy",
			serviceType: appv1alpha1.TypeWebService,
			mutate: func(app *appv1alpha1.App, _ *appsv1.Deployment) {
				app.Status.PlatformRedeploy = &appv1alpha1.PlatformRedeployStatus{
					TransitionID: "node-1-2",
					Node:         "node-1",
					Generation:   2,
					Trigger:      appv1alpha1.PlatformRedeployTriggerNodeReplacement,
					State:        appv1alpha1.PlatformRedeployStateStarted,
					StartedAt:    time.Now().UTC().Format(time.RFC3339Nano),
				}
			},
			settle: func(app *appv1alpha1.App, _ *appsv1.Deployment) {
				app.Status.PlatformRedeploy.State = appv1alpha1.PlatformRedeployStateEnded
				app.Status.PlatformRedeploy.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "svc", Namespace: "default",
					Annotations: map[string]string{
						annotAutoscaleReplicas:    "4",
						annotAutoscaleScaleDown:   elapsedStamp,
						annotAutoscaleScaleDownTo: "2",
					},
				},
				Spec: appv1alpha1.AppSpec{
					Type: tc.serviceType, Tier: "starter", Replicas: 1,
					Autoscaling: &appv1alpha1.AutoscalingSpec{
						Enabled: true, MinReplicas: 1, MaxReplicas: 6, TargetCPUPercent: new(int32(80)),
					},
				},
			}
			dep := settledDeployment(app, 4, "rev-2")
			tc.mutate(app, dep)

			read := false
			r := &AppReconciler{
				Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
					read = true
					return podsAt(4, 0.05), nil // low load: would commit scale-down to 2 if evaluated
				},
			}

			got, requeue, _ := r.desiredReplicas(ctx, app, effectiveReplicas(app), releaseObservation{dep: dep})
			if got != 4 || !requeue || read {
				t.Fatalf("during rollout: got=%d requeue=%v read=%v, want 4, true, false", got, requeue, read)
			}
			if app.Status.Autoscaling != nil {
				t.Fatalf("during rollout: started unexpected transition %+v", app.Status.Autoscaling)
			}
			if scaleDownPending(app) {
				t.Fatalf("during rollout: pending window survived: %v", app.Annotations)
			}

			// Once settled, the next pass reads metrics and starts a new window.
			tc.settle(app, dep)
			got, requeue, _ = r.desiredReplicas(ctx, app, effectiveReplicas(app), releaseObservation{dep: dep})
			if !read || !requeue || got != 4 || !scaleDownPending(app) || app.Annotations[annotAutoscaleScaleDown] == elapsedStamp {
				t.Fatalf("after rollout settled: got=%d requeue=%v read=%v, annotations=%v; want a fresh hold at 4", got, requeue, read, app.Annotations)
			}
			if app.Status.Autoscaling != nil {
				t.Fatalf("after rollout settled: started before the new window elapsed: %+v", app.Status.Autoscaling)
			}
		})
	}
}

// w6/m793: when metrics-server omits one or more Ready serving pods (partial
// coverage during startup), applyAutoscaling holds steady and clears the
// scale-down window until every active replica reports usage.
func TestApplyAutoscalingHoldsOnPartialPodSamples(t *testing.T) {
	ctx := context.Background()
	elapsedStamp := time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: "default",
			Annotations: map[string]string{
				annotAutoscaleReplicas:    "4",
				annotAutoscaleScaleDown:   elapsedStamp,
				annotAutoscaleScaleDownTo: "1",
			},
		},
		Spec: appv1alpha1.AppSpec{
			Tier: "starter", Replicas: 1,
			Autoscaling: &appv1alpha1.AutoscalingSpec{
				Enabled: true, MinReplicas: 1, MaxReplicas: 6, TargetCPUPercent: new(int32(80)),
			},
		},
	}
	dep := settledDeployment(app, 4, "rev-1")
	servingLabels := map[string]string{labelApp: "web", labelAppID: "srv-web", labelRevision: "rev-1"}
	objs := []client.Object{
		app,
		makeTestPod("web-1", servingLabels, true, false),
		makeTestPod("web-2", servingLabels, true, false),
		makeTestPod("web-3", servingLabels, true, false),
		makeTestPod("web-4", servingLabels, true, false),
	}
	samples := make([]PodUsage, 0, 4)
	samples = append(samples,
		PodUsage{Pod: "web-1", CPUCores: 0.05},
		PodUsage{Pod: "web-2", CPUCores: 0.05},
		PodUsage{Pod: "web-3", CPUCores: 0.05},
	)
	r := &AppReconciler{
		Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(objs...).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
			return samples, nil
		},
	}

	got, requeue := r.applyAutoscaling(ctx, app, 4, dep)
	if got != 4 || !requeue {
		t.Fatalf("partial samples (3 of 4): got (%d, %v), want (4, true)", got, requeue)
	}
	if app.Status.Autoscaling != nil {
		t.Fatalf("partial samples started unexpected transition: %+v", app.Status.Autoscaling)
	}
	if scaleDownPending(app) {
		t.Fatalf("partial samples left a pending window: %v", app.Annotations)
	}

	// Once the 4th serving pod reports usage, scale-down gets a fresh window.
	samples = append(samples, PodUsage{Pod: "web-4", CPUCores: 0.05})
	got, requeue = r.applyAutoscaling(ctx, app, 4, dep)
	if got != 4 || !requeue || !scaleDownPending(app) || app.Annotations[annotAutoscaleScaleDown] == elapsedStamp {
		t.Fatalf("complete samples: got (%d, %v), annotations=%v; want a fresh hold at 4", got, requeue, app.Annotations)
	}
}

func TestAutoscalingSeedStartsAtMinimumAndReportsOnlyAResize(t *testing.T) {
	for _, tc := range []struct {
		name          string
		configured    int32
		hasDeployment bool
	}{
		{name: "initial deployment", configured: 1},
		{name: "initial deployment with a higher manual count", configured: 5},
		{name: "already running", configured: 1, hasDeployment: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := autoscaledApp(time.Now())
			app.Annotations = nil
			app.Spec.Replicas = tc.configured
			app.Spec.Autoscaling.MinReplicas = 3
			var dep *appsv1.Deployment
			if tc.hasDeployment {
				dep = settledDeployment(app, 1, "rev-1")
			}
			r := &AppReconciler{
				Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
					if !tc.hasDeployment {
						t.Fatal("read autoscaling metrics before the initial Deployment existed")
					}
					return nil, nil
				},
			}
			got, requeue := r.applyAutoscaling(t.Context(), app, autoscaleStart(app, tc.configured, dep), dep)
			if got != 3 || !requeue || app.Annotations[annotAutoscaleReplicas] != "3" {
				t.Fatalf("want seeded count 3, got (%d, %v), annotations %v", got, requeue, app.Annotations)
			}
			tr := app.Status.Autoscaling
			if !tc.hasDeployment && tr != nil {
				t.Fatalf("initial sizing produced an event: %+v", tr)
			}
			if tc.hasDeployment && (tr == nil || tr.State != appv1alpha1.AutoscalingTransitionStarted || tr.FromReplicas != 1 || tr.ToReplicas != 3) {
				t.Fatalf("running service did not record resize from 1 to 3: %+v", tr)
			}
		})
	}
}

func TestInitialAutoscalingSeedWriteFailureKeepsMinimum(t *testing.T) {
	app := autoscaledApp(time.Now())
	app.Annotations = nil
	app.Spec.Autoscaling.MinReplicas = 3
	cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return errors.New("injected seed patch failure")
		},
	}).Build()
	r := &AppReconciler{
		Client: cl,
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
			t.Fatal("read metrics without a Deployment")
			return nil, nil
		},
	}
	if got, requeue := r.applyAutoscaling(t.Context(), app, 1, nil); got != 3 || !requeue || app.Status.Autoscaling != nil {
		t.Fatalf("failed seed should still size the first Deployment at 3: got (%d, %v), transition %+v", got, requeue, app.Status.Autoscaling)
	}
}

func TestAutoscalingReadFailuresResetStabilization(t *testing.T) {
	for _, failure := range []string{"metrics", "pod list"} {
		t.Run(failure, func(t *testing.T) {
			elapsed := time.Now().Add(-scaleDownStabilizationWindow - time.Minute)
			app := autoscaledApp(elapsed)
			app.Annotations[annotAutoscaleScaleDownTo] = "1"
			failing := true
			patches := 0
			cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
				List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
					if failing && failure == "pod list" {
						return errors.New("pod list failed")
					}
					return c.List(ctx, list, opts...)
				},
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					patches++
					return c.Patch(ctx, obj, patch, opts...)
				},
			}).Build()
			r := &AppReconciler{
				Client: cl,
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
					if failing && failure == "metrics" {
						return nil, errors.New("metrics unavailable")
					}
					return threePodsAt(0.05), nil
				},
			}
			for range 2 {
				got, requeue := r.applyAutoscaling(t.Context(), app, 3, nil)
				if got != 3 || !requeue || scaleDownPending(app) || patches != 1 {
					t.Fatalf("hold with one reset: got (%d, %v), patches=%d, annotations=%v", got, requeue, patches, app.Annotations)
				}
			}
			failing = false
			got, requeue := r.applyAutoscaling(t.Context(), app, 3, nil)
			fresh, err := time.Parse(time.RFC3339, app.Annotations[annotAutoscaleScaleDown])
			if got != 3 || !requeue || patches != 2 || err != nil || time.Since(fresh) > time.Minute {
				t.Fatalf("fresh window after recovery: got (%d, %v), patches=%d, annotations=%v", got, requeue, patches, app.Annotations)
			}
		})
	}
}

func TestAutoscalingWindowResetRetriesAgainstLiveMetadata(t *testing.T) {
	ctx := t.Context()
	app := autoscaledApp(time.Now().Add(-scaleDownStabilizationWindow - time.Minute))
	app.Annotations[annotAutoscaleScaleDownTo] = "1"
	unavailable := true
	patches := 0
	cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			patches++
			if patches == 1 {
				return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, obj.GetName(), errors.New("concurrent metadata write"))
			}
			return c.Patch(ctx, obj, p, opts...)
		},
	}).Build()
	r := &AppReconciler{
		Client: cl,
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
			if unavailable {
				return nil, errors.New("metrics unavailable")
			}
			return threePodsAt(0.05), nil
		},
	}
	r.applyAutoscaling(ctx, app, 3, nil)
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	if patches != 2 || scaleDownPending(app) {
		t.Fatalf("conflict retry must clear the live window: patches=%d annotations=%v", patches, app.Annotations)
	}
	unavailable = false
	if got, _ := r.applyAutoscaling(ctx, app, 3, nil); got != 3 || !scaleDownPending(app) {
		t.Fatalf("after recovery want a fresh hold at 3, got %d with annotations %v", got, app.Annotations)
	}
}

// w6/m794: lowering maxInstances below current scales down immediately,
// bypassing an unelapsed stabilization window and clearing pending stamps.
func TestApplyAutoscalingLoweredMaxBypassesWindow(t *testing.T) {
	ctx := context.Background()

	t.Run("bypasses unelapsed scale-down window and clears stamp", func(t *testing.T) {
		app := autoscaledApp(time.Now().Add(-time.Minute)) // unelapsed window
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Annotations[annotAutoscaleScaleDownTo] = "4"
		app.Spec.Autoscaling.MaxReplicas = 2
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(5, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, nil)
		if got != 2 || !requeue || read {
			t.Fatalf("got (%d, %v, read=%v), want (2, true, false)", got, requeue, read)
		}
		if scaleDownPending(app) {
			t.Fatalf("pending scale-down annotations were not cleared: %v", app.Annotations)
		}
		if app.Annotations[annotAutoscaleReplicas] != "2" {
			t.Fatalf("annotAutoscaleReplicas = %q, want \"2\"", app.Annotations[annotAutoscaleReplicas])
		}
		if tr := app.Status.Autoscaling; tr == nil || tr.State != appv1alpha1.AutoscalingTransitionStarted ||
			tr.FromReplicas != 5 || tr.ToReplicas != 2 {
			t.Fatalf("transition = %+v, want Started 5→2", tr)
		}
	})

	t.Run("scales down immediately with no scale-down stamp", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "4"
		app.Spec.Autoscaling.MaxReplicas = 2
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return podsAt(4, 0.35), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 4, nil)
		if got != 2 || !requeue {
			t.Fatalf("got (%d, %v), want (2, true)", got, requeue)
		}
		if tr := app.Status.Autoscaling; tr == nil || tr.State != appv1alpha1.AutoscalingTransitionStarted ||
			tr.FromReplicas != 4 || tr.ToReplicas != 2 {
			t.Fatalf("transition = %+v, want Started 4→2", tr)
		}
	})
}

// w6/m794: raising minInstances above current scales up immediately even when
// MetricsReader fails or returns empty usage.
func TestApplyAutoscalingRaisedMinIgnoresMetricsOutage(t *testing.T) {
	ctx := context.Background()

	t.Run("scales up despite MetricsReader error", func(t *testing.T) {
		app := autoscaledApp(time.Now().Add(-time.Minute))
		app.Annotations[annotAutoscaleReplicas] = "1"
		app.Spec.Autoscaling.MinReplicas = 3
		app.Spec.Autoscaling.MaxReplicas = 5
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return nil, errors.New("metrics-server unavailable")
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 1, nil)
		if got != 3 || !requeue {
			t.Fatalf("got (%d, %v), want (3, true)", got, requeue)
		}
		if scaleDownPending(app) {
			t.Fatalf("pending scale-down annotations were not cleared: %v", app.Annotations)
		}
		if app.Annotations[annotAutoscaleReplicas] != "3" {
			t.Fatalf("annotAutoscaleReplicas = %q, want \"3\"", app.Annotations[annotAutoscaleReplicas])
		}
		if tr := app.Status.Autoscaling; tr == nil || tr.State != appv1alpha1.AutoscalingTransitionStarted ||
			tr.FromReplicas != 1 || tr.ToReplicas != 3 {
			t.Fatalf("transition = %+v, want Started 1→3", tr)
		}
	})

	t.Run("scales up despite empty metrics", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "2"
		app.Spec.Autoscaling.MinReplicas = 4
		app.Spec.Autoscaling.MaxReplicas = 6
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return nil, nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 2, nil)
		if got != 4 || !requeue {
			t.Fatalf("got (%d, %v), want (4, true)", got, requeue)
		}
		if tr := app.Status.Autoscaling; tr == nil || tr.FromReplicas != 2 || tr.ToReplicas != 4 {
			t.Fatalf("transition = %+v, want Started 2→4", tr)
		}
	})
}

// w6/m794: boundary, patch-failure, and plan-cap edge cases for immediate
// bounds clamping.
func TestApplyAutoscalingBoundsEdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("exact boundaries current==minR and current==maxR follow normal evaluation", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			current int32
			minR    int32
			maxR    int32
			cpu     float64
			want    int32
		}{
			{"at minR holds on low load", 2, 2, 5, 0.05, 2},
			{"at maxR holds in unelapsed scale-down window", 4, 1, 4, 0.05, 4},
		} {
			t.Run(tc.name, func(t *testing.T) {
				app := autoscaledApp(time.Now().Add(-time.Minute))
				app.Annotations[annotAutoscaleReplicas] = strconv.Itoa(int(tc.current))
				app.Spec.Autoscaling.MinReplicas = tc.minR
				app.Spec.Autoscaling.MaxReplicas = tc.maxR
				read := false
				r := &AppReconciler{
					Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
					MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
						read = true
						return podsAt(tc.current, tc.cpu), nil
					},
				}

				got, requeue := r.applyAutoscaling(ctx, app, tc.current, nil)
				if got != tc.want || !requeue || !read || app.Status.Autoscaling != nil {
					t.Fatalf("got (%d, %v, read=%v, tr=%+v), want (%d, true, true, nil)",
						got, requeue, read, app.Status.Autoscaling, tc.want)
				}
			})
		}
	})

	t.Run("settleAutoscaler patch failure holds current and succeeds on retry", func(t *testing.T) {
		app := autoscaledApp(time.Now().Add(-time.Minute))
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Spec.Autoscaling.MaxReplicas = 2
		failOnce := true
		cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if failOnce {
					failOnce = false
					return errors.New("injected patch failure")
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
		r := &AppReconciler{
			Client:        cl,
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, nil)
		if got != 5 || !requeue || app.Status.Autoscaling != nil {
			t.Fatalf("on patch failure: got (%d, %v, tr=%+v), want (5, true, nil)", got, requeue, app.Status.Autoscaling)
		}

		got, requeue = r.applyAutoscaling(ctx, app, 5, nil)
		if got != 2 || !requeue {
			t.Fatalf("on retry: got (%d, %v), want (2, true)", got, requeue)
		}
		if tr := app.Status.Autoscaling; tr == nil || tr.FromReplicas != 5 || tr.ToReplicas != 2 {
			t.Fatalf("retry transition = %+v, want Started 5→2", tr)
		}
	})

	t.Run("free running tier skips autoscaling and clamps via desiredReplicas", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Spec.Tier = "free"
		app.Annotations[annotAutoscaleReplicas] = "3"
		app.Spec.Autoscaling.MinReplicas = 2
		app.Spec.Autoscaling.MaxReplicas = 5
		if minR, maxR := effectiveAutoscaleBounds(app); minR != 1 || maxR != 1 {
			t.Fatalf("effectiveAutoscaleBounds(free) = (%d, %d), want (1, 1)", minR, maxR)
		}
		metricsCalls := 0
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				metricsCalls++
				return nil, nil
			},
		}

		replicas, requeue, _ := r.desiredReplicas(ctx, app, effectiveReplicas(app), releaseObservation{})
		if replicas != 1 || requeue {
			t.Fatalf("free tier desiredReplicas: got (%d, %v), want (1, false)", replicas, requeue)
		}
		if metricsCalls != 0 {
			t.Fatalf("free tier polled MetricsReader %d times, want 0", metricsCalls)
		}
		if got := app.Annotations[annotAutoscaleReplicas]; got != "" {
			t.Fatalf("free tier left annotAutoscaleReplicas = %q, want cleared", got)
		}
	})
}

// w6/m794: editing minInstances/maxInstances while a Started transition is in
// flight immediately ends and clamps an out-of-bounds target, while preserving
// an in-bounds Started transition.
func TestApplyAutoscalingPreservesSupersessionsAcrossBoundsChanges(t *testing.T) {
	ctx := t.Context()
	app := autoscaledApp(time.Now().Add(-time.Minute))
	app.Labels = map[string]string{appv1alpha1.ManagedAppLabel: appv1alpha1.ManagedAppLabelValue}
	app.Annotations[annotAutoscaleReplicas] = "5"
	app.Spec.Autoscaling.MinReplicas = 1
	app.Spec.Autoscaling.MaxReplicas = 3
	app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
		TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
		State:     appv1alpha1.AutoscalingTransitionStarted,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	dep := settledDeployment(app, 5, "rev-1")
	dep.Status.ReadyReplicas = 2
	dep.Status.AvailableReplicas = 2
	r := &AppReconciler{
		Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, errors.New("unused") },
	}

	got, requeue := r.applyAutoscaling(ctx, app, 5, dep)
	if got != 3 || !requeue || app.Annotations[annotAutoscaleReplicas] != "3" || scaleDownPending(app) {
		t.Fatalf("got (%d, %v, ann=%v), want (3, true, settled=3)", got, requeue, app.Annotations)
	}
	tr := app.Status.Autoscaling
	if tr == nil || tr.TransitionID == "scale-2-5" || tr.State != appv1alpha1.AutoscalingTransitionStarted ||
		tr.FromReplicas != 5 || tr.ToReplicas != 3 {
		t.Fatalf("transition = %+v, want new Started 5→3", tr)
	}
	pending := app.PendingAutoscalingSupersessions()
	if len(pending) != 1 || pending[0].TransitionID != "scale-2-5" ||
		pending[0].State != appv1alpha1.AutoscalingTransitionEnded || pending[0].FinishedAt == "" {
		t.Fatalf("superseded transition should remain alongside replacement: %+v", pending)
	}

	// A second bounds edit can land before the control plane sees either
	// supersession. Both completed transitions remain in status.
	firstReplacement := tr.TransitionID
	app.Spec.Autoscaling.MaxReplicas = 2
	dep.Spec.Replicas = new(int32(3))
	got, _ = r.applyAutoscaling(ctx, app, 3, dep)
	if pending := app.PendingAutoscalingSupersessions(); got != 2 || len(pending) != 2 ||
		pending[0].TransitionID != "scale-2-5" || pending[1].TransitionID != firstReplacement {
		t.Fatalf("second supersession = %d replicas, pending %+v", got, pending)
	}

	// The control plane acknowledged the first transition. The next
	// bounds edit frees that entry while retaining the unobserved ones.
	secondReplacement := app.Status.Autoscaling.TransitionID
	app.Annotations[appv1alpha1.AnnotationAutoscalingObserved] = "scale-2-5"
	if err := r.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	app.Spec.Autoscaling.MaxReplicas = 1
	dep.Spec.Replicas = new(int32(2))
	got, _ = r.applyAutoscaling(ctx, app, 2, dep)
	if retained := app.Status.SupersededAutoscaling; got != 1 || len(retained) != 2 ||
		retained[0].TransitionID != firstReplacement || retained[1].TransitionID != secondReplacement {
		t.Fatalf("supersession after acknowledgment = %d replicas, retained %+v", got, retained)
	}
}

func TestApplyAutoscalingClampsOutOfBoundsActiveTransition(t *testing.T) {
	ctx := context.Background()

	t.Run("raising minInstances above active ToReplicas clamps immediately", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "2"
		app.Spec.Autoscaling.MinReplicas = 4
		app.Spec.Autoscaling.MaxReplicas = 6
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-5-2", FromReplicas: 5, ToReplicas: 2,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		}
		r := &AppReconciler{
			Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, errors.New("unused") },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 2, nil)
		if got != 4 || !requeue {
			t.Fatalf("got (%d, %v), want (4, true)", got, requeue)
		}
		tr := app.Status.Autoscaling
		if tr == nil || tr.TransitionID == "scale-5-2" || tr.State != appv1alpha1.AutoscalingTransitionStarted ||
			tr.FromReplicas != 2 || tr.ToReplicas != 4 {
			t.Fatalf("transition = %+v, want new Started 2→4", tr)
		}
	})

	t.Run("in-bounds active transition is preserved without reading metrics", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "3"
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 5
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-3", FromReplicas: 2, ToReplicas: 3,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		}
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(3, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 3, nil)
		if got != 3 || !requeue || read {
			t.Fatalf("got (%d, %v, read=%v), want (3, true, false)", got, requeue, read)
		}
		if app.Status.Autoscaling.TransitionID != "scale-2-3" || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionStarted {
			t.Fatalf("in-bounds transition changed: %+v", app.Status.Autoscaling)
		}
	})
}

// w6/m794: edge cases when clamping an active Started transition (Deployment
// already at clamped count, and settleAutoscaler patch failure).
func TestApplyAutoscalingActiveTransitionClampEdgeCases(t *testing.T) {
	ctx := context.Background()

	t.Run("clamped target matching Deployment replicas ends superseded transition without self-transition", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 3
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-3-5", FromReplicas: 3, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 3, "rev-1")
		r := &AppReconciler{
			Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, dep)
		if got != 3 || !requeue {
			t.Fatalf("got (%d, %v), want (3, true)", got, requeue)
		}
		tr := app.Status.Autoscaling
		if tr == nil || tr.TransitionID != "scale-3-5" || tr.State != appv1alpha1.AutoscalingTransitionEnded || tr.FinishedAt == "" {
			t.Fatalf("transition = %+v, want superseded scale-3-5 Ended", tr)
		}
	})

	t.Run("settleAutoscaler failure preserves original transition and retries cleanly", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Spec.Autoscaling.MaxReplicas = 3
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		}
		failOnce := true
		cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if failOnce {
					failOnce = false
					return errors.New("injected patch failure")
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
		r := &AppReconciler{
			Client:        cl,
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, nil)
		if got != 5 || !requeue || app.Status.Autoscaling.TransitionID != "scale-2-5" ||
			app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionStarted {
			t.Fatalf("on patch failure: got (%d, %v, tr=%+v), want (5, true, original Started)", got, requeue, app.Status.Autoscaling)
		}

		got, requeue = r.applyAutoscaling(ctx, app, 5, nil)
		if got != 3 || !requeue || app.Status.Autoscaling.FromReplicas != 5 || app.Status.Autoscaling.ToReplicas != 3 {
			t.Fatalf("on retry: got (%d, %v, tr=%+v), want (3, true, Started 5→3)", got, requeue, app.Status.Autoscaling)
		}
	})
}

func TestAutoscalingSupersessionPersistsStatusBeforeResizing(t *testing.T) {
	ctx := t.Context()
	app := autoscaledApp(time.Now())
	app.Labels = map[string]string{appv1alpha1.ManagedAppLabel: appv1alpha1.ManagedAppLabelValue}
	app.Annotations[annotAutoscaleReplicas] = "5"
	app.Spec.Autoscaling.MaxReplicas = 3
	app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
		TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
		State: appv1alpha1.AutoscalingTransitionStarted, StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	dep := settledDeployment(app, 5, "rev-1")
	failOnce := true
	cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).WithInterceptorFuncs(interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, c client.Client, subresource string, obj client.Object, p client.Patch, opts ...client.SubResourcePatchOption) error {
			if failOnce {
				failOnce = false
				return errors.New("injected status patch failure")
			}
			return c.SubResource(subresource).Patch(ctx, obj, p, opts...)
		},
	}).Build()
	r := &AppReconciler{
		Client:        cl,
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, errors.New("unused") },
	}
	if got, _ := r.applyAutoscaling(ctx, app, 5, dep); got != 5 || app.Status.Autoscaling.TransitionID != "scale-2-5" {
		t.Fatalf("unrecorded supersession changed desired replicas: %d, transition %+v", got, app.Status.Autoscaling)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.applyAutoscaling(ctx, app, 3, dep); got != 3 {
		t.Fatalf("retry returned %d replicas, want 3", got)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	tr := app.Status.Autoscaling
	ended := app.Status.SupersededAutoscaling
	if tr.FromReplicas != 5 || tr.ToReplicas != 3 || len(ended) != 1 ||
		ended[0].TransitionID != "scale-2-5" || ended[0].State != appv1alpha1.AutoscalingTransitionEnded {
		t.Fatalf("supersession wasn't durable before resize: active=%+v, ended=%+v", tr, ended)
	}
}

func TestAutoscalingWaitsWhenItsHistoryIsFull(t *testing.T) {
	ctx := t.Context()
	app := autoscaledApp(time.Now())
	app.Labels = map[string]string{appv1alpha1.ManagedAppLabel: appv1alpha1.ManagedAppLabelValue}
	app.Annotations[annotAutoscaleReplicas] = "5"
	app.Spec.Autoscaling.MaxReplicas = 3
	app.Status.Autoscaling = newAutoscalingTransition(2, 5, time.Now().UTC(), autoscaleMetrics{})
	for i := range appv1alpha1.MaxPendingAutoscalingTransitions {
		app.Status.SupersededAutoscaling = append(app.Status.SupersededAutoscaling, appv1alpha1.AutoscalingStatus{
			TransitionID: strconv.Itoa(i), State: appv1alpha1.AutoscalingTransitionEnded,
		})
	}
	cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithStatusSubresource(app).Build()
	r := &AppReconciler{
		Client:        cl,
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, errors.New("unused") },
	}
	dep := settledDeployment(app, 5, "rev-1")
	if got, _ := r.applyAutoscaling(ctx, app, 5, dep); got != 5 ||
		len(app.Status.SupersededAutoscaling) != appv1alpha1.MaxPendingAutoscalingTransitions {
		t.Fatalf("a full history should delay the new transition without losing events: replicas=%d, history=%d",
			got, len(app.Status.SupersededAutoscaling))
	}
	app.Annotations[appv1alpha1.AnnotationAutoscalingObserved] = "0"
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.applyAutoscaling(ctx, app, 5, dep); got != 3 ||
		len(app.Status.SupersededAutoscaling) != appv1alpha1.MaxPendingAutoscalingTransitions || app.Status.SupersededAutoscaling[0].TransitionID != "1" {
		t.Fatalf("after acknowledging one entry, expected the new target and a full history with the old entry freed: replicas=%d, history=%d",
			got, len(app.Status.SupersededAutoscaling))
	}
}

// w6/m794: a Started transition younger than autoscaleTransitionTimeout stays
// held; once past the deadline it ends cleanly and resumes metrics evaluation.
func TestApplyAutoscalingRecoversStalledTransition(t *testing.T) {
	ctx := context.Background()

	t.Run("transition younger than timeout stays Started and holds target", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-(autoscaleTransitionTimeout - time.Minute)).UTC().Format(time.RFC3339Nano),
		}
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(5, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, nil)
		if got != 5 || !requeue || read || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionStarted {
			t.Fatalf("young transition: got (%d, %v, read=%v, tr=%+v), want (5, true, false, Started)",
				got, requeue, read, app.Status.Autoscaling)
		}
	})

	t.Run("stalled transition without Deployment ends cleanly and resumes metrics scale-down", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(5, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, nil)
		if got != 5 || !requeue || !read || !scaleDownPending(app) {
			t.Fatalf("stalled pass: got (%d, %v, read=%v, pending=%v), want (5, true, true, true)",
				got, requeue, read, scaleDownPending(app))
		}
		if tr := app.Status.Autoscaling; tr.State != appv1alpha1.AutoscalingTransitionEnded || tr.FinishedAt == "" {
			t.Fatalf("stalled transition = %+v, want Ended with FinishedAt", tr)
		}

		app.Annotations[annotAutoscaleScaleDown] = time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)
		if err := r.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		got, requeue = r.applyAutoscaling(ctx, app, 5, nil)
		if got != 1 || !requeue {
			t.Fatalf("after stabilization window: got (%d, %v), want (1, true)", got, requeue)
		}
		if tr := app.Status.Autoscaling; tr.State != appv1alpha1.AutoscalingTransitionStarted ||
			tr.FromReplicas != 5 || tr.ToReplicas != 1 {
			t.Fatalf("scale-down transition = %+v, want Started 5→1", tr)
		}
	})

	t.Run("unparseable StartedAt ends transition cleanly without panicking or looping", func(t *testing.T) {
		for _, badStamp := range []string{"", "not-a-timestamp"} {
			app := autoscaledApp(time.Now())
			delete(app.Annotations, annotAutoscaleScaleDown)
			app.Annotations[annotAutoscaleReplicas] = "3"
			app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
				TransitionID: "corrupt-1-3", FromReplicas: 1, ToReplicas: 3,
				State:     appv1alpha1.AutoscalingTransitionStarted,
				StartedAt: badStamp,
			}
			read := false
			r := &AppReconciler{
				Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
				MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
					read = true
					return podsAt(3, 0.35), nil
				},
			}

			got, requeue := r.applyAutoscaling(ctx, app, 3, nil)
			if got != 3 || !requeue || !read || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded ||
				app.Status.Autoscaling.FinishedAt == "" {
				t.Fatalf("badStamp %q: got (%d, %v, read=%v, tr=%+v), want (3, true, true, Ended)",
					badStamp, got, requeue, read, app.Status.Autoscaling)
			}
			finished := app.Status.Autoscaling.FinishedAt
			got, requeue = r.applyAutoscaling(ctx, app, 3, nil)
			if got != 3 || !requeue || app.Status.Autoscaling.FinishedAt != finished {
				t.Fatalf("badStamp %q second pass: got (%d, %v, finished=%q), want (3, true, %q)",
					badStamp, got, requeue, app.Status.Autoscaling.FinishedAt, finished)
			}
		}
	})
}

// w6/m794: a stalled scale-up whose Deployment never brought all replicas Ready
// falls back to the ready count (clamped to minInstances) so Kubernetes reaps
// unschedulable/crashing pods and metrics-driven scale-down resumes.
func TestApplyAutoscalingStalledScaleUpFallback(t *testing.T) {
	ctx := context.Background()

	t.Run("unschedulable 5th pod falls back to ready count then scales down on low load", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 5, "rev-1")
		dep.Status.ReadyReplicas = 4
		dep.Status.AvailableReplicas = 4
		servingLabels := map[string]string{labelApp: app.Name, labelAppID: "srv-test", labelRevision: "rev-1"}
		objs := []client.Object{
			app,
			makeTestPod("a", servingLabels, true, false),
			makeTestPod("b", servingLabels, true, false),
			makeTestPod("c", servingLabels, true, false),
			makeTestPod("d", servingLabels, true, false),
			makeTestPod("e", servingLabels, false, false), // Pending / CrashLoopBackOff
		}
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(objs...).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return podsAt(4, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, dep)
		if got != 4 || !requeue || app.Annotations[annotAutoscaleReplicas] != "4" {
			t.Fatalf("stall fallback: got (%d, %v, ann=%v), want (4, true, 4)", got, requeue, app.Annotations)
		}
		if tr := app.Status.Autoscaling; tr.TransitionID != "scale-2-5" || tr.State != appv1alpha1.AutoscalingTransitionEnded || tr.FinishedAt == "" {
			t.Fatalf("transition = %+v, want scale-2-5 Ended", tr)
		}

		dep = settledDeployment(app, 4, "rev-1")
		got, requeue = r.applyAutoscaling(ctx, app, 4, dep)
		if got != 4 || !requeue || !scaleDownPending(app) {
			t.Fatalf("after fallback settled: got (%d, %v, pending=%v), want (4, true, true)", got, requeue, scaleDownPending(app))
		}
		app.Annotations[annotAutoscaleScaleDown] = time.Now().Add(-scaleDownStabilizationWindow - time.Minute).UTC().Format(time.RFC3339)
		if err := r.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		got, requeue = r.applyAutoscaling(ctx, app, 4, dep)
		if got != 1 || !requeue || app.Status.Autoscaling.FromReplicas != 4 || app.Status.Autoscaling.ToReplicas != 1 {
			t.Fatalf("after scale-down window: got (%d, %v, tr=%+v), want (1, true, Started 4→1)", got, requeue, app.Status.Autoscaling)
		}
	})

	t.Run("fallback respects minInstances floor", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "4"
		app.Spec.Autoscaling.MinReplicas = 2
		app.Spec.Autoscaling.MaxReplicas = 5
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-4", FromReplicas: 2, ToReplicas: 4,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 4, "rev-1")
		dep.Status.ReadyReplicas = 0
		dep.Status.AvailableReplicas = 0
		r := &AppReconciler{
			Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 4, dep)
		if got != 2 || !requeue {
			t.Fatalf("zero ready fallback: got (%d, %v), want (2, true)", got, requeue)
		}
	})

	t.Run("fallback patch failure keeps Started until retry succeeds", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "5"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-5", FromReplicas: 2, ToReplicas: 5,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 5, "rev-1")
		dep.Status.ReadyReplicas = 3
		dep.Status.AvailableReplicas = 3
		failOnce := true
		cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if failOnce {
					failOnce = false
					return errors.New("injected patch failure")
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
		r := &AppReconciler{
			Client:        cl,
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return nil, nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 5, dep)
		if got != 5 || !requeue || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionStarted {
			t.Fatalf("on patch failure: got (%d, %v, tr=%+v), want (5, true, Started)", got, requeue, app.Status.Autoscaling)
		}
		got, requeue = r.applyAutoscaling(ctx, app, 5, dep)
		if got != 3 || !requeue || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
			t.Fatalf("on retry: got (%d, %v, tr=%+v), want (3, true, Ended)", got, requeue, app.Status.Autoscaling)
		}
	})
}

// w6/m794: cases where a stalled transition ends without triggering scale-up
// fallback (already ready, active rolling deploy, or stalled scale-down).
func TestApplyAutoscalingStalledTransitionNoFallbackCases(t *testing.T) {
	ctx := context.Background()

	t.Run("stalled scale-up already at ready target ends and evaluates metrics on the same pass", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "4"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-4", FromReplicas: 2, ToReplicas: 4,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 4, "rev-1")
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(4, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 4, dep)
		if got != 4 || !requeue || !read || !scaleDownPending(app) ||
			app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
			t.Fatalf("already-ready stalled scale-up: got (%d, %v, read=%v, pending=%v, tr=%+v)",
				got, requeue, read, scaleDownPending(app), app.Status.Autoscaling)
		}
	})

	t.Run("stalled scale-up during active rolling deploy ends transition without shrinking", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "4"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-2-4", FromReplicas: 2, ToReplicas: 4,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 4, "rev-2")
		dep.Status.Replicas = 5
		dep.Status.UpdatedReplicas = 2
		dep.Status.ReadyReplicas = 2
		dep.Status.AvailableReplicas = 2
		read := false
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				read = true
				return podsAt(4, 0.05), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 4, dep)
		if got != 4 || !requeue || read || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
			t.Fatalf("during rolling deploy: got (%d, %v, read=%v, tr=%+v), want (4, true, false, Ended)",
				got, requeue, read, app.Status.Autoscaling)
		}
	})

	t.Run("stalled scale-down does not shrink below target via scale-up fallback", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "3"
		app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
			TransitionID: "scale-5-3", FromReplicas: 5, ToReplicas: 3,
			State:     appv1alpha1.AutoscalingTransitionStarted,
			StartedAt: time.Now().Add(-autoscaleTransitionTimeout - time.Minute).UTC().Format(time.RFC3339Nano),
		}
		dep := settledDeployment(app, 3, "rev-1")
		dep.Status.ReadyReplicas = 2
		dep.Status.AvailableReplicas = 2
		r := &AppReconciler{
			Client:        fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) { return podsAt(3, 0.35), nil },
		}

		got, requeue := r.applyAutoscaling(ctx, app, 3, dep)
		if got != 3 || !requeue || app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
			t.Fatalf("stalled scale-down: got (%d, %v, tr=%+v), want (3, true, Ended)", got, requeue, app.Status.Autoscaling)
		}
	})
}

// w6/m795: autoscaleDesired evaluates pod CPU/memory utilization against
// App.RunningTier() (status.servedTier when set, else spec.tier), so a
// save-only compute plan change (w6/m609) never inverts utilization before the
// deploy applies the new tier.
func TestApplyAutoscalingUsesRunningTierForUtilizationMath(t *testing.T) {
	ctx := context.Background()

	t.Run("save-only upgrade starter to pro evaluates against running starter limits", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "1"
		app.Spec.Tier = "pro"             // saved, not yet deployed (2 CPU)
		app.Status.ServedTier = "starter" // running (0.5 CPU)
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 5
		app.Spec.Autoscaling.TargetCPUPercent = new(int32(50))

		// 0.45 CPU on starter (0.5 CPU limit) is 90% → ceil(1 * 0.45/0.25) = 2.
		// Against pro (2.0 CPU limit) it would be 22.5% → 1 (no scale-up).
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return podsAt(1, 0.45), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 1, nil)
		if got != 2 || !requeue {
			t.Fatalf("starter->pro save-only: got (%d, %v), want (2, true)", got, requeue)
		}
	})

	t.Run("save-only downgrade pro to starter evaluates against running pro limits", func(t *testing.T) {
		app := autoscaledApp(time.Now().Add(-scaleDownStabilizationWindow - time.Minute))
		app.Annotations[annotAutoscaleReplicas] = "2"
		app.Annotations[annotAutoscaleScaleDownTo] = "1"
		app.Spec.Tier = "starter"     // saved, not yet deployed (0.5 CPU)
		app.Status.ServedTier = "pro" // running (2.0 CPU)
		app.Spec.Autoscaling.MinReplicas = 1
		app.Spec.Autoscaling.MaxReplicas = 5
		app.Spec.Autoscaling.TargetCPUPercent = new(int32(50))

		// 0.45 CPU/pod on pro (2.0 CPU limit) is 22.5% → ceil(2 * 0.45/1.0) = 1.
		// Against starter (0.5 CPU limit) it would be 90% → ceil(2 * 0.45/0.25) = 4.
		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return podsAt(2, 0.45), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 2, nil)
		if got != 1 || !requeue {
			t.Fatalf("pro->starter save-only: got (%d, %v), want (1, true)", got, requeue)
		}
	})

	t.Run("empty servedTier falls back to spec.tier", func(t *testing.T) {
		app := autoscaledApp(time.Now())
		delete(app.Annotations, annotAutoscaleScaleDown)
		app.Annotations[annotAutoscaleReplicas] = "1"
		app.Spec.Tier = "starter"
		app.Status.ServedTier = ""
		app.Spec.Autoscaling.TargetCPUPercent = new(int32(50))

		r := &AppReconciler{
			Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
			MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
				return podsAt(1, 0.45), nil
			},
		}

		got, requeue := r.applyAutoscaling(ctx, app, 1, nil)
		if got != 2 || !requeue {
			t.Fatalf("unset servedTier fallback: got (%d, %v), want (2, true)", got, requeue)
		}
	})
}

// w6/m795: a Free-running App with a saved-only paid plan (status.servedTier =
// "free", spec.tier = "starter") must stay capped at 1 instance and skip
// autoscaling metrics polling until the deploy moves servedTier to the paid
// tier. Untiered/bare CRs (empty RunningTier) keep their uncapped behavior.
func TestSaveOnlyFreeToPaidHoldsOneInstanceAndSkipsAutoscaler(t *testing.T) {
	ctx := context.Background()

	app := autoscaledApp(time.Now())
	app.Spec.Tier = "starter"
	app.Status.ServedTier = "free"
	app.Spec.Replicas = 5
	app.Spec.Autoscaling.MinReplicas = 2
	app.Spec.Autoscaling.MaxReplicas = 5
	app.Annotations[annotAutoscaleReplicas] = "4"
	app.Status.Autoscaling = &appv1alpha1.AutoscalingStatus{
		TransitionID: "scale-1-4", FromReplicas: 1, ToReplicas: 4,
		State:     appv1alpha1.AutoscalingTransitionStarted,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}

	if got := clampReplicas(app, 5); got != 1 {
		t.Fatalf("clampReplicas(free-running, saved starter) = %d, want 1", got)
	}
	if autoscalingEnabled(app) {
		t.Fatal("autoscalingEnabled(free-running, saved starter) = true, want false")
	}

	metricsCalls := 0
	r := &AppReconciler{
		Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(app).Build(),
		MetricsReader: func(context.Context, string, string) ([]PodUsage, error) {
			metricsCalls++
			return podsAt(1, 0.45), nil
		},
	}

	replicas, requeue, _ := r.desiredReplicas(ctx, app, effectiveReplicas(app), releaseObservation{})
	if replicas != 1 || requeue {
		t.Fatalf("desiredReplicas while still running free: got (%d, %v), want (1, false)", replicas, requeue)
	}
	if metricsCalls != 0 {
		t.Fatalf("free-running App polled MetricsReader %d times, want 0", metricsCalls)
	}
	if got := app.Annotations[annotAutoscaleReplicas]; got != "" {
		t.Fatalf("free-running App kept annotAutoscaleReplicas = %q, want cleared", got)
	}
	if app.Status.Autoscaling.State != appv1alpha1.AutoscalingTransitionEnded {
		t.Fatalf("free-running App transition state = %q, want Ended", app.Status.Autoscaling.State)
	}

	// Once the deploy lands and servedTier becomes starter, scaling and
	// autoscaling resume cleanly.
	app.Status.ServedTier = "starter"
	if got := clampReplicas(app, 5); got != 5 {
		t.Fatalf("clampReplicas after starter deploy = %d, want 5", got)
	}
	if !autoscalingEnabled(app) {
		t.Fatal("autoscalingEnabled after starter deploy = false, want true")
	}
	replicas, requeue, _ = r.desiredReplicas(ctx, app, effectiveReplicas(app), releaseObservation{})
	if replicas < 2 || !requeue {
		t.Fatalf("desiredReplicas after starter deploy: got (%d, %v), want (>=2, true)", replicas, requeue)
	}

	// Untiered/bare CRs (empty RunningTier) remain uncapped and eligible.
	bare := &appv1alpha1.App{
		Spec: appv1alpha1.AppSpec{
			Replicas:    4,
			Autoscaling: &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 5},
		},
	}
	if got := clampReplicas(bare, 4); got != 4 {
		t.Fatalf("clampReplicas(bare untiered) = %d, want 4", got)
	}
	if !autoscalingEnabled(bare) {
		t.Fatal("autoscalingEnabled(bare untiered) = false, want true")
	}
}
