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
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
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
	}
	ratedKinds := map[string]bool{}
	cells, floatDivergent := 0, 0
	for _, kind := range pricedKinds {
		for _, tier := range guardTiers() {
			for _, rk := range resourceKinds {
				rate := Default.rateFor(kind, tier, rk)
				if rate <= 0 {
					continue
				}
				cells++
				ratedKinds[kind] = true
				micro := kind == store.UsageKindCronMinimumMicroUSD ||
					kind == store.UsageKindAgentModelCostMicroUSD
				for _, qty := range guardQuantities {
					var want int64
					if micro {
						want = MicroUSDLineCents(qty)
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

// monthlyDisplayWant renders an exact micro-USD amount the way the monthly
// helpers display it (three significant digits, at least two decimals,
// half up), computed with integer arithmetic only, so the check below does
// not share the implementation's rounding path.
func monthlyDisplayWant(micro int64) string {
	decimals := 2
	switch {
	case micro >= 1_000_000:
		decimals = 2
	case micro >= 100_000:
		decimals = 3
	case micro >= 10_000:
		decimals = 4
	case micro >= 1_000:
		decimals = 5
	default:
		decimals = 6
	}
	step := int64(1)
	for i := 0; i < 6-decimals; i++ {
		step *= 10
	}
	units := (micro + step/2) / step
	digits := fmt.Sprintf("%0*d", decimals+1, units)
	intPart, frac := digits[:len(digits)-decimals], digits[len(digits)-decimals:]
	for decimals > 2 && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
		decimals--
	}
	return intPart + "." + frac
}

// exactMonthlyMicro is rate (USD per unit) times qty units, in micro-USD,
// rounded half away from zero.
func exactMonthlyMicro(t *testing.T, rate *big.Rat, qty int64) int64 {
	t.Helper()
	micro := new(big.Rat).Mul(rate, big.NewRat(qty*1_000_000, 1))
	rounded, ok := roundRatHalfAway(micro)
	if !ok {
		t.Fatalf("exact micro-USD for qty %d overflows int64", qty)
	}
	return rounded
}

// TestMonthlyHelpersPriceFromExactBasis extends the class guard to the
// standalone monthly helpers (the tier tables' and dialogs' billing
// lines): each must read the cents its meter bills, not the float64 rate
// product, which lands below exact half-cent boundaries (a 15 GB disk
// read $2.62 from DiskMonthlyUSD while its meter bills $2.63, and 231 GB
// $40.42 against $40.43).
func TestMonthlyHelpersPriceFromExactBasis(t *testing.T) {
	checked := 0
	for _, gb := range append(rangeGB(512), 750, 1000, 4096) {
		want := monthlyDisplayWant(exactMonthlyMicro(t, Default.diskUSD, int64(gb)*MonthSeconds))
		if got := Default.DiskMonthlyUSD(int32(gb)); got != want {
			t.Errorf("DiskMonthlyUSD(%d GB) = %s, want %s from the exact basis", gb, got, want)
		}
		checked++
	}
	if got := Default.DiskMonthlyUSD(15); got != "2.63" {
		t.Errorf("DiskMonthlyUSD(15 GB) = %s, want 2.63 (the billed half-cent)", got)
	}
	if got := Default.DiskMonthlyUSD(231); got != "40.43" {
		t.Errorf("DiskMonthlyUSD(231 GB) = %s, want 40.43 (the billed half-cent)", got)
	}
	if want := monthlyDisplayWant(exactMonthlyMicro(t, Default.customDomainUSD, MonthSeconds)); Default.CustomDomainMonthlyUSD() != want {
		t.Errorf("CustomDomainMonthlyUSD() = %s, want %s from the exact basis", Default.CustomDomainMonthlyUSD(), want)
	}
	checked++
	for tier := range Default.postgres {
		// A Free tier's storage is included at $0 (w4/427).
		want := "0.00"
		if tier != "free" {
			want = monthlyDisplayWant(exactMonthlyMicro(t, Default.storageUSD, MonthSeconds))
		}
		if got := Default.StorageMonthlyUSDPerGB(tier, store.ResourceKindPostgres); got != want {
			t.Errorf("StorageMonthlyUSDPerGB(%q, postgres) = %s, want %s from the exact basis", tier, got, want)
		}
		checked++
	}
	if got := Default.StorageMonthlyUSDPerGB("pro", store.ResourceKindKeyValue); got != "0.00" {
		t.Errorf("StorageMonthlyUSDPerGB(pro, keyvalue) = %s, want 0.00 (no Key Value storage rate)", got)
	}
	for _, ik := range []struct {
		resourceKind string
		tiers        map[string]float64
	}{
		{store.ResourceKindService, Default.compute},
		{store.ResourceKindPostgres, Default.postgres},
		{store.ResourceKindKeyValue, Default.keyvalue},
	} {
		for tier := range ik.tiers {
			exact, ok := Default.exactLineCents(store.UsageKindInstanceSeconds, tier, ik.resourceKind, MonthSeconds)
			if !ok {
				continue
			}
			got, listed := Default.InstanceMonthlyUSD(tier, ik.resourceKind)
			if !listed || got != FormatUSD(float64(exact)/100) {
				t.Errorf("InstanceMonthlyUSD(%q, %s) = %s (listed %v), want %s from the exact basis", tier, ik.resourceKind, got, listed, FormatUSD(float64(exact)/100))
			}
			checked++
		}
	}
	if checked < 500 {
		t.Fatalf("guard checked only %d monthly helper cells, want the disk sizes and tier tables whole", checked)
	}
}

func rangeGB(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}
