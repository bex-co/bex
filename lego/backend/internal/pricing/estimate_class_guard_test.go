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

package pricing

// Class guard for the exact-rate estimate fixes (#643, #651, #653, #657,
// #658): each priced one more estimate line from its exact meter basis
// instead of the float64 rate product, which lands on the wrong side of
// half-cent boundaries. The next such line must fail here first. The guard
// enumerates every (kind, tier, resource kind) cell the sheet rates above
// zero — derived from the sheet's own catalogs, so a new tier joins on its
// own — and requires an exact basis for it (exactLineCents, or the integer
// micro-USD rounding of the two micro kinds) plus agreement between the
// estimate line and that basis across quantities chosen to straddle
// half-cent boundaries. A kind rated above zero with no exact basis fails
// the coverage assertion instead of silently falling back to float.

import (
	"math"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// pricedKinds enumerates every meter kind a usage row can carry. A new
// kind joins this list with its rate; the guard then demands its exact
// basis. Kinds the sheet rates $0 (the object-storage shadow meters and
// the agent-model token displays) are enumerated too, so rating one
// without an exact basis fails here rather than drifting.
var pricedKinds = []string{
	store.UsageKindInstanceSeconds,
	store.UsageKindCronInstanceSeconds,
	store.UsageKindEgressBytes,
	store.UsageKindBuildSeconds,
	store.UsageKindStorageGBSeconds,
	store.UsageKindStorageCapacityGBSeconds,
	store.UsageKindSandboxComputeSeconds,
	store.UsageKindSandboxMemoryGBSeconds,
	store.UsageKindSandboxCPUSeconds,
	store.UsageKindSandboxSnapshotGBSeconds,
	store.UsageKindObjectStorageGBSeconds,
	store.UsageKindObjectStorageIngressBytes,
	store.UsageKindObjectStorageEgressBytes,
	store.UsageKindDiskGBSeconds,
	store.UsageKindCustomDomainSeconds,
	store.UsageKindCronMinimumMicroUSD,
	store.UsageKindPlanFeeMicroUSD,
	store.UsageKindPlanFeeWaivedMicroUSD,
	store.UsageKindAgentModelCostMicroUSD,
	store.UsageKindAgentModelInputTokens,
	store.UsageKindAgentModelOutputTokens,
	store.UsageKindAgentModelCacheReadTokens,
	store.UsageKindAgentModelCacheWriteTokens,
}

// guardQuantities straddle the half-cent boundaries the earlier fixes
// swept (438000 GB-seconds of storage, 11 GiB of egress, 75084 disk
// GB-seconds under its meter's step, a full pricing month) plus small
// counts. The float-divergence counter in the test proves the sweep
// actually reaches a boundary where the two bases disagree.
var guardQuantities = []int64{
	1, 60, 292, 1877, 3600, 18750, 26280, 30582, 75084, 438000, 525600,
	MonthSeconds, 11 * BytesPerGiB, 15 * BytesPerGiB, 100 * BytesPerGiB,
}

func guardTiers() []string {
	seen := map[string]bool{"": true}
	var tiers []string
	add := func(m map[string]float64) {
		for tier := range m {
			if !seen[tier] {
				seen[tier] = true
				tiers = append(tiers, tier)
			}
		}
	}
	add(Default.compute)
	add(Default.postgres)
	add(Default.keyvalue)
	add(Default.cron)
	slices.Sort(tiers)
	return tiers
}

func TestEveryRatedEstimateLinePricesFromExactBasis(t *testing.T) {
	resourceKinds := []string{
		store.ResourceKindService,
		store.ResourceKindPostgres,
		store.ResourceKindKeyValue,
		store.ResourceKindSandbox,
		store.ResourceKindCustomDomains,
		store.ResourceKindAgentSession,
		store.ResourceKindObjectStorage,
		store.ResourceKindWorkspacePlan,
	}
	ratedKinds := map[string]bool{}
	cells, floatDivergent := 0, 0
	for _, kind := range pricedKinds {
		for _, tier := range guardTiers() {
			for _, rk := range resourceKinds {
				rate := Default.rateFor(kind, tier, rk)
				if rate == 0 {
					continue
				}
				cells++
				ratedKinds[kind] = true
				sign := MicroUSDSign(kind)
				for _, qty := range guardQuantities {
					var want int64
					if sign != 0 {
						want = MicroUSDLineCents(sign * qty)
					} else {
						exact, ok := Default.exactLineCents(kind, tier, rk, qty)
						if !ok {
							t.Fatalf("rated cell kind=%s tier=%q resourceKind=%s has no exact basis (qty %d): the estimate would fall back to the float rate", kind, tier, rk, qty)
						}
						want = exact
						if floatCents := int64(math.Round(rate * float64(qty) * 100)); floatCents != want {
							floatDivergent++
						}
					}
					est := Default.Estimate([]store.UsageSummaryRow{
						{ServiceID: "svc", Kind: kind, Tier: tier, ResourceKind: rk, Total: qty},
					})
					var got string
					for _, r := range est.Resources {
						for _, line := range r.Charges {
							if line.Kind == kind {
								got = line.CostUSD
							}
						}
					}
					if wantStr := FormatUSD(float64(want) / 100); got != wantStr {
						t.Errorf("kind=%s tier=%q resourceKind=%s qty=%d: line = %s, want %s from the exact basis", kind, tier, rk, qty, got, wantStr)
					}
				}
			}
		}
	}
	// Coverage: the sweep must actually enumerate the priced surface and
	// reach quantities where float and exact disagree, or it proves
	// nothing.
	if cells < 40 {
		t.Fatalf("guard enumerated only %d rated cells, want the sheet's full priced surface", cells)
	}
	for _, kind := range []string{
		store.UsageKindInstanceSeconds, store.UsageKindCronInstanceSeconds,
		store.UsageKindEgressBytes, store.UsageKindBuildSeconds,
		store.UsageKindStorageGBSeconds, store.UsageKindStorageCapacityGBSeconds,
		store.UsageKindSandboxComputeSeconds, store.UsageKindSandboxCPUSeconds,
		store.UsageKindSandboxMemoryGBSeconds, store.UsageKindSandboxSnapshotGBSeconds,
		store.UsageKindDiskGBSeconds, store.UsageKindCustomDomainSeconds,
		store.UsageKindCronMinimumMicroUSD, store.UsageKindAgentModelCostMicroUSD,
		store.UsageKindPlanFeeMicroUSD, store.UsageKindPlanFeeWaivedMicroUSD,
	} {
		if !ratedKinds[kind] {
			t.Errorf("guard never rated kind %s: it has no exact-basis coverage", kind)
		}
	}
	if floatDivergent == 0 {
		t.Fatal("guard quantities never diverged from the float product: the sweep cannot detect a float fallback")
	}
}

// TestMonthlyEstimateLinesPriceFromExactBasis is the monthly projection
// half of the same guard: a MonthlyEstimate line (the blueprint panel)
// must read the cents its meter bills for a full month, for every tier
// and every storage size class, not the float product MonthlyEstimate
// computes before its exact overrides.
func TestMonthlyEstimateLinesPriceFromExactBasis(t *testing.T) {
	instanceKinds := []struct {
		resourceKind string
		tiers        map[string]float64
	}{
		{store.ResourceKindService, Default.compute},
		{store.ResourceKindPostgres, Default.postgres},
		{store.ResourceKindKeyValue, Default.keyvalue},
	}
	checked := 0
	for _, ik := range instanceKinds {
		for tier := range ik.tiers {
			exact, ok := Default.exactLineCents(store.UsageKindInstanceSeconds, tier, ik.resourceKind, MonthSeconds)
			if !ok || exact == 0 {
				continue
			}
			est := Default.MonthlyEstimate([]MonthlyResource{
				{Name: "x", ResourceKind: ik.resourceKind, Tier: tier},
			})
			if len(est.Lines) != 1 {
				t.Fatalf("tier %q kind %s: %d lines, want 1", tier, ik.resourceKind, len(est.Lines))
			}
			if got := monthlyCents(t, est.Lines[0].InstanceUSD); got != exact {
				t.Errorf("instance tier %q kind %s: monthly line = %d cents, want %d from the exact basis", tier, ik.resourceKind, got, exact)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("guard checked no monthly instance lines")
	}
	// Postgres provisioned-storage lines, every size 1..512 GB-months
	// plus sparse larger sizes (the $0.21/GB-month step is swept whole).
	for tier := range Default.postgres {
		if tier == "free" {
			continue
		}
		for _, gb := range append(rangeGB(512), 750, 1000, 4096) {
			exact, ok := Default.exactLineCents(store.UsageKindStorageCapacityGBSeconds, tier, store.ResourceKindPostgres, int64(gb)*MonthSeconds)
			if !ok {
				t.Fatalf("postgres tier %q storage has no exact basis", tier)
			}
			est := Default.MonthlyEstimate([]MonthlyResource{
				{Name: "db", ResourceKind: store.ResourceKindPostgres, Tier: tier, StorageGB: int32(gb)},
			})
			if len(est.Lines) != 1 || est.Lines[0].StorageUSD == "" {
				t.Fatalf("postgres tier %q %d GB: no storage line in %+v", tier, gb, est.Lines)
			}
			if got := monthlyCents(t, est.Lines[0].StorageUSD); got != exact {
				t.Errorf("postgres tier %q %d GB: storage line = %d cents, want %d", tier, gb, got, exact)
			}
		}
	}
	// Service disk lines at the sizes the disk meter's half-cent steps
	// distinguish (#657's 231 GB case included).
	for _, gb := range append(rangeGB(512), 750, 1000, 4096) {
		exact, ok := Default.exactLineCents(store.UsageKindDiskGBSeconds, "", store.ResourceKindService, int64(gb)*MonthSeconds)
		if !ok {
			t.Fatal("service disk has no exact basis")
		}
		est := Default.MonthlyEstimate([]MonthlyResource{
			{Name: "svc", ResourceKind: store.ResourceKindService, Tier: "starter", StorageGB: int32(gb)},
		})
		if len(est.Lines) != 1 || est.Lines[0].StorageUSD == "" {
			t.Fatalf("service %d GB disk: no storage line in %+v", gb, est.Lines)
		}
		if got := monthlyCents(t, est.Lines[0].StorageUSD); got != exact {
			t.Errorf("service %d GB disk: storage line = %d cents, want %d", gb, got, exact)
		}
	}
}

func rangeGB(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}
