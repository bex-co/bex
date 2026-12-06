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
	"math"
	"math/rand"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w10/062: seeded properties pinning the 10% deadband vote that the
// table test only samples. metricDesiredReplicas must hold at current
// everywhere inside the band (including the exact float64 ±10% edges,
// which need the 1e-12 epsilon), move strictly with the load direction
// outside the band, and stay monotone in utilization so more load never
// votes fewer replicas.
func TestMetricDesiredReplicasProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(10062))
	currents := []int32{1, 2, 3, 5, 12, 20}
	targets := []float64{0.05, 0.4, 0.6, 2.0}
	const drawsPerClass = 4

	var nHoldLo, nHoldHi, nEdgeLo, nEdgeHi, nUp, nDown int
	for _, current := range currents {
		for _, target := range targets {
			// Ratios are generated with margins (>= 0.01) from the band
			// edges so float64 noise (~1e-16) can never flip a class.
			ratios := make([]float64, 0, 2+4*drawsPerClass)
			ratios = append(ratios, 0.9, 1.1)
			for range drawsPerClass {
				ratios = append(ratios,
					1-0.01-0.08*rng.Float64(), // in-band below target
					1+0.01+0.08*rng.Float64(), // in-band above target
					0.50+0.38*rng.Float64(),   // below band
					1.12+0.88*rng.Float64(),   // above band
				)
			}
			for _, r := range ratios {
				avg := r * target
				got := metricDesiredReplicas(current, avg, target)
				switch {
				case r == 0.9:
					nEdgeLo++
					if got != current {
						t.Errorf("current=%d target=%v ratio=0.9: got %d, want hold at %d",
							current, target, got, current)
					}
				case r == 1.1:
					nEdgeHi++
					if got != current {
						t.Errorf("current=%d target=%v ratio=1.1: got %d, want hold at %d",
							current, target, got, current)
					}
				case math.Abs(r-1.0) < 0.1:
					if r < 1 {
						nHoldLo++
					} else {
						nHoldHi++
					}
					if got != current {
						t.Errorf("current=%d target=%v ratio=%v: got %d, want hold at %d",
							current, target, r, got, current)
					}
				case r < 1:
					nDown++
					want := int32(math.Ceil(float64(current) * (avg / target)))
					if got != want {
						t.Errorf("current=%d target=%v ratio=%v: got %d, want ceil %d",
							current, target, r, got, want)
					}
					// ceil(c*r) <= c for r < 1: a shallow dip with few
					// replicas can still vote current (e.g. 3x0.85 -> 3).
					if got > current {
						t.Errorf("current=%d target=%v ratio=%v: scale-down vote %d above %d",
							current, target, r, got, current)
					}
				default:
					nUp++
					want := int32(math.Ceil(float64(current) * (avg / target)))
					if got != want {
						t.Errorf("current=%d target=%v ratio=%v: got %d, want ceil %d",
							current, target, r, got, want)
					}
					if got <= current {
						t.Errorf("current=%d target=%v ratio=%v: scale-up vote %d not above %d",
							current, target, r, got, current)
					}
				}
			}
		}
	}
	for name, n := range map[string]int{
		"hold-below": nHoldLo, "hold-above": nHoldHi,
		"edge-0.9": nEdgeLo, "edge-1.1": nEdgeHi,
		"scale-up": nUp, "scale-down": nDown,
	} {
		if n == 0 {
			t.Errorf("coverage: no %s votes exercised", name)
		}
	}
}

// w10/062: the dual-criterion decision must equal the maximum of the two
// single-criterion decisions (an in-band criterion votes current, which is
// exactly the veto that holds a scale-down), with matching skip behavior,
// across tiers and replica counts. Monotonicity in uniform load follows.
func TestAutoscaleDesiredMaxVoteAgreement(t *testing.T) {
	rng := rand.New(rand.NewSource(10062))
	tiers := []string{"starter", "standard"}
	for _, tier := range tiers {
		cpuLimit, memLimit := tierLimits(tier)
		if cpuLimit <= 0 || memLimit <= 0 {
			t.Fatalf("tier %s has no limits", tier)
		}
	}
	const trials = 300
	var nVetoHold, nUp, nDown, nHold int
	for i := range trials {
		tier := tiers[i%len(tiers)]
		cpuLimit, memLimit := tierLimits(tier)
		current := int32(1 + rng.Intn(6))
		// Mixture over band positions; margins (>= 0.01) keep float64
		// noise from flipping a criterion's class.
		var rCPU, rMem float64
		switch i % 5 {
		case 0: // both hold
			rCPU, rMem = 1-0.01-0.08*rng.Float64(), 1+0.01+0.08*rng.Float64()
		case 1: // cpu scales up, memory holds
			rCPU, rMem = 1.12+0.88*rng.Float64(), 1-0.01-0.08*rng.Float64()
		case 2: // cpu scales down, memory holds (veto case)
			rCPU, rMem = 0.50+0.38*rng.Float64(), 1+0.01+0.08*rng.Float64()
		case 3: // both scale up
			rCPU, rMem = 1.12+0.88*rng.Float64(), 1.12+0.88*rng.Float64()
		case 4: // both scale down
			rCPU, rMem = 0.50+0.38*rng.Float64(), 0.50+0.38*rng.Float64()
		}
		mkUsage := func(rCPU, rMem float64) []PodUsage {
			out := make([]PodUsage, current)
			for j := range out {
				out[j] = PodUsage{
					Pod:         string(rune('a' + j)),
					CPUCores:    rCPU * 0.6 * cpuLimit,
					MemoryBytes: rMem * 0.6 * memLimit,
				}
			}
			return out
		}
		usage := mkUsage(rCPU, rMem)
		cpuOnly := &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 20,
			TargetCPUPercent: new(int32(60)),
		}
		memOnly := &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 20,
			TargetMemoryPercent: new(int32(60)),
		}
		dual := &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 20,
			TargetCPUPercent: new(int32(60)), TargetMemoryPercent: new(int32(60)),
		}
		gotCPU, skipCPU := autoscaleDesired(cpuOnly, usage, current, tier)
		gotMem, skipMem := autoscaleDesired(memOnly, usage, current, tier)
		gotDual, skipDual := autoscaleDesired(dual, usage, current, tier)
		if skipDual != (skipCPU && skipMem) {
			t.Fatalf("trial %d (%s current=%d cpu=%.3f mem=%.3f): dual skip=%v, singles %v/%v",
				i, tier, current, rCPU, rMem, skipDual, skipCPU, skipMem)
		}
		if skipDual {
			t.Fatalf("trial %d: full sample must not skip", i)
		}
		want := max(gotCPU, gotMem)
		if gotDual != want {
			t.Errorf("trial %d (%s current=%d cpu=%.3f mem=%.3f): dual=%d, want max(%d,%d)",
				i, tier, current, rCPU, rMem, gotDual, gotCPU, gotMem)
		}
		switch {
		case gotCPU < current && gotDual == current,
			gotMem < current && gotDual == current:
			nVetoHold++
		case gotDual > current:
			nUp++
		case gotDual < current:
			nDown++
		default:
			nHold++
		}
	}
	for name, n := range map[string]int{
		"veto-hold": nVetoHold, "scale-up": nUp, "scale-down": nDown, "hold": nHold,
	} {
		if n == 0 {
			t.Errorf("coverage: no %s trials exercised", name)
		}
	}

	// A partial sample skips on every surface alike.
	partial := []PodUsage{{Pod: "a", CPUCores: 10, MemoryBytes: 10e9}}
	for name, as := range map[string]*appv1alpha1.AutoscalingSpec{
		"cpu-only": {Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60))},
		"dual":     {Enabled: true, MinReplicas: 1, MaxReplicas: 20, TargetCPUPercent: new(int32(60)), TargetMemoryPercent: new(int32(60))},
	} {
		if _, skip := autoscaleDesired(as, partial, 3, "standard"); !skip {
			t.Errorf("%s with 1 of 3 samples should skip", name)
		}
	}
}
