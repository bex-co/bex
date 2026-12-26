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

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
)

func TestInstanceMonthlyUSD(t *testing.T) {
	tests := []struct {
		name, tier, kind, want string
		listed                 bool
	}{
		{name: "free service", tier: "free", kind: store.ResourceKindService, want: "0.00", listed: true},
		{name: "starter service", tier: "starter", kind: store.ResourceKindService, want: "4.90", listed: true},
		{name: "standard key value", tier: "standard", kind: store.ResourceKindKeyValue, want: "14.00", listed: true},
		{name: "unknown tier", tier: "gold", kind: store.ResourceKindService},
		{name: "unknown kind", tier: "starter", kind: "mystery"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, listed := Default.InstanceMonthlyUSD(tt.tier, tt.kind)
			if got != tt.want || listed != tt.listed {
				t.Fatalf("InstanceMonthlyUSD(%q, %q) = (%q, %v), want (%q, %v)", tt.tier, tt.kind, got, listed, tt.want, tt.listed)
			}
		})
	}
}

// A plan review prices a datastore's storage per GB-month (w3/m674): the
// storage capacity meter's rate over one pricing month, ADR030's $0.21 for a
// paid Postgres, and $0 for a Free tier's included storage (w4/427), a Key
// Value, whose storage Render does not charge (w4/m713), or a kind the meter
// does not price.
func TestStorageMonthlyUSDPerGB(t *testing.T) {
	for _, tt := range []struct {
		tier, kind, want string
	}{
		{"basic-1gb", store.ResourceKindPostgres, "0.21"},
		{"1c-2g", store.ResourceKindPostgres, "0.21"},
		{"starter", store.ResourceKindKeyValue, "0.00"},
		{"free", store.ResourceKindPostgres, "0.00"},
		{"starter", store.ResourceKindService, "0.00"},
	} {
		if got := Default.StorageMonthlyUSDPerGB(tt.tier, tt.kind); got != tt.want {
			t.Errorf("StorageMonthlyUSDPerGB(%q, %q) = %q, want %q", tt.tier, tt.kind, got, tt.want)
		}
	}
	// The same rate MonthlyEstimate prices a datastore's storage line at.
	est := Default.MonthlyEstimate([]MonthlyResource{{Name: "db", ResourceKind: store.ResourceKindPostgres, Tier: "basic-1gb", StorageGB: 100}})
	if got := est.Lines[0].StorageUSD; got != "21.00" {
		t.Errorf("100 GB storage line = %q, want 100 × 0.21 = 21.00", got)
	}
	var nilSheet *Sheet
	if got := nilSheet.StorageMonthlyUSDPerGB("basic-1gb", store.ResourceKindPostgres); got != "0.00" {
		t.Errorf("nil sheet = %q, want 0.00", got)
	}
}

// A 231 GB disk bills 231 × $0.175 = $40.425 a month on the disk_gb_hours
// meter, which rounds to 4043c; the float64 product
// (float64(231) × rate × MonthSeconds) lands just below the half cent and
// the monthly panel read $40.42 for the same disk. Sizes 397, 919 and 929
// GB diverge the same way (swept 1..1024 GB, the 1 TB disk cap).
func TestMonthlyEstimateDiskHalfCent(t *testing.T) {
	est := Default.MonthlyEstimate([]MonthlyResource{{Name: "svc", ResourceKind: store.ResourceKindService, Tier: "starter", StorageGB: 231}})
	if len(est.Lines) != 1 {
		t.Fatalf("Lines = %+v, want one line", est.Lines)
	}
	if got := est.Lines[0].StorageUSD; got != "40.43" {
		t.Errorf("231 GB disk line = %q, want 40.43", got)
	}
	if got := est.Lines[0].MonthlyUSD; got != "45.33" {
		t.Errorf("MonthlyUSD = %q, want 4.90 + 40.43 = 45.33", got)
	}
	if est.TotalUSD != "45.33" {
		t.Errorf("TotalUSD = %q, want 45.33", est.TotalUSD)
	}
}

// The same disk price outside the blueprint panel: DiskMonthlyUSD is the
// billing line a service dialog shows, and at every size whose monthly
// price reaches a dollar it is a cents figure — so it must read the cents
// the disk_gb_hours meter bills (4043c at 231 GB, 263c at 15 GB), not the
// float product's cent-under reading. Below a dollar it stays the
// three-significant-digit rate ("0.175" for 1 GB).
func TestDiskMonthlyUSDHalfCent(t *testing.T) {
	for gb, want := range map[int32]string{231: "40.43", 15: "2.63", 1: "0.175"} {
		if got := Default.DiskMonthlyUSD(gb); got != want {
			t.Errorf("DiskMonthlyUSD(%d) = %q, want %q", gb, got, want)
		}
	}
}

// A cron job's price is per minute of run time (w4/546, w4/m715): Render's
// cron per-minute price × 0.70, to two significant digits.
func TestInstanceUSDPerMinute(t *testing.T) {
	for _, tt := range []struct {
		tier, want string
		listed     bool
	}{
		{"starter", "0.00011", true},
		{"standard", "0.00041", true},
		{"pro", "0.0014", true},
		{"pro-plus", "0.0028", true},
		{"pro-max", "0.0036", true},
		{"pro-ultra", "0.0073", true},
		{"free", "0", true},
		{"gold", "", false},
	} {
		got, listed := Default.InstanceUSDPerMinute(tt.tier, store.ResourceKindService)
		if got != tt.want || listed != tt.listed {
			t.Errorf("InstanceUSDPerMinute(%q) = (%q, %v), want (%q, %v)", tt.tier, got, listed, tt.want, tt.listed)
		}
	}
}

func TestMonthlyEstimateTierFamilies(t *testing.T) {
	got := Default.MonthlyEstimate([]MonthlyResource{
		{Name: "web", ResourceKind: store.ResourceKindService, Tier: "standard"},
		{Name: "db", ResourceKind: store.ResourceKindPostgres, Tier: "basic-1gb", StorageGB: 5},
		{Name: "cache", ResourceKind: store.ResourceKindKeyValue, Tier: "standard", StorageGB: 5},
	})
	if len(got.Lines) != 3 {
		t.Fatalf("lines = %d, want 3: %+v", len(got.Lines), got.Lines)
	}
	// A Key Value's plan includes its storage, as on Render: no storage
	// line however large its volume (w4/m713).
	wantLines := []struct{ name, monthly, instance, storage string }{
		{"web", "17.50", "17.50", ""},
		{"db", "14.35", "13.30", "1.05"},
		{"cache", "14.00", "14.00", ""},
	}
	for i, w := range wantLines {
		l := got.Lines[i]
		if l.Name != w.name || l.MonthlyUSD != w.monthly || l.InstanceUSD != w.instance || l.StorageUSD != w.storage {
			t.Errorf("line %d = %+v, want %+v", i, l, w)
		}
	}
	if got.TotalUSD != "45.85" {
		t.Errorf("TotalUSD = %s, want 45.85", got.TotalUSD)
	}
	if len(got.Variable) != 0 {
		t.Errorf("Variable = %+v, want empty", got.Variable)
	}
}

func TestMonthlyEstimateFreeAndUnknownTiersProduceNothing(t *testing.T) {
	got := Default.MonthlyEstimate([]MonthlyResource{
		{Name: "web", ResourceKind: store.ResourceKindService, Tier: "free"},
		// A free datastore's storage floor must not surface as a paid line.
		{Name: "db", ResourceKind: store.ResourceKindPostgres, Tier: "free", StorageGB: 1},
		{Name: "mystery", ResourceKind: store.ResourceKindService, Tier: "does-not-exist"},
	})
	if len(got.Lines) != 0 || got.TotalUSD != "0.00" {
		t.Fatalf("free/unknown tiers must contribute nothing, got lines=%+v total=%s", got.Lines, got.TotalUSD)
	}
	if got.Lines == nil || got.Variable == nil {
		t.Fatal("Lines and Variable must be non-nil slices")
	}
}

func TestMonthlyEstimateHighAvailabilityDoublesAndReplicasAdd(t *testing.T) {
	got := Default.MonthlyEstimate([]MonthlyResource{
		{Name: "db", ResourceKind: store.ResourceKindPostgres, Tier: "1c-2g", StorageGB: 10, HighAvailability: true, ReadReplicas: 2},
	})
	// primary + standby + 2 replicas, each $30.10 ($28.00 instance + 10 GB at
	// $0.21): the standby bills like the primary, as on Render (w2/m171).
	if len(got.Lines) != 4 {
		t.Fatalf("lines = %d, want 4: %+v", len(got.Lines), got.Lines)
	}
	wantNames := []string{"db", "db (standby)", "db (replica)", "db (replica)"}
	for i, name := range wantNames {
		if got.Lines[i].Name != name || got.Lines[i].MonthlyUSD != "30.10" {
			t.Errorf("line %d = %+v, want name %q at 30.10", i, got.Lines[i], name)
		}
	}
	if got.TotalUSD != "120.40" {
		t.Errorf("TotalUSD = %s, want 120.40", got.TotalUSD)
	}
}

func TestMonthlyEstimateVariableClassification(t *testing.T) {
	got := Default.MonthlyEstimate([]MonthlyResource{
		{Name: "auto", ResourceKind: store.ResourceKindService, Tier: "starter", Autoscaling: true, Instances: 3},
		{Name: "fixed", ResourceKind: store.ResourceKindService, Tier: "starter", Instances: 3},
		{Name: "nightly", ResourceKind: store.ResourceKindService, Tier: "starter", Cron: true},
	})
	// Autoscaling wins over multi-instance; cron is variable-only (no line);
	// scaled services still price one base instance toward the total.
	wantVar := []VariableCost{
		{Name: "auto", Reason: VariableAutoscaling},
		{Name: "fixed", Reason: VariableMultiInstance},
		{Name: "nightly", Reason: VariableCron},
	}
	if len(got.Variable) != len(wantVar) {
		t.Fatalf("Variable = %+v, want %+v", got.Variable, wantVar)
	}
	for i, w := range wantVar {
		if got.Variable[i] != w {
			t.Errorf("Variable[%d] = %+v, want %+v", i, got.Variable[i], w)
		}
	}
	if len(got.Lines) != 2 {
		t.Fatalf("lines = %d, want 2 (cron unpriced): %+v", len(got.Lines), got.Lines)
	}
	if got.TotalUSD != "9.80" { // 2 × starter $4.90
		t.Errorf("TotalUSD = %s, want 9.80", got.TotalUSD)
	}
}

// A service with no disk still carries no storage component. This used to hold
// for EVERY service because persistent disks were a non-goal; since ADR082
// reversed that, the invariant is narrower — no disk declared, no storage line —
// and the disk rate itself is covered in pricing_test.go.
func TestMonthlyEstimateNoStorageLineWithoutADisk(t *testing.T) {
	got := Default.MonthlyEstimate([]MonthlyResource{
		{Name: "web", ResourceKind: store.ResourceKindService, Tier: "starter"},
	})
	if len(got.Lines) != 1 {
		t.Fatalf("lines = %d, want 1: %+v", len(got.Lines), got.Lines)
	}
	if got.Lines[0].MonthlyUSD != "4.90" || got.Lines[0].StorageUSD != "" || got.Lines[0].StorageGB != 0 {
		t.Errorf("a diskless service must carry no storage component: %+v", got.Lines[0])
	}
}

// Every tier in the resource catalog is listed on the price sheet. A tier
// added to types/tiers without its pricing.yaml entry would rate at $0 and be
// dropped from every estimate and invoice line by the free-tier rule; free is
// the one rung deliberately rated $0.
func TestEveryCatalogTierIsListedOnThePriceSheet(t *testing.T) {
	families := []struct {
		name         string
		resourceKind string
		ids          []string
	}{
		{"compute", store.ResourceKindService, tiers.Compute.IDs()},
		{"postgres", store.ResourceKindPostgres, tiers.Postgres.IDs()},
		{"key value", store.ResourceKindKeyValue, tiers.Valkey.IDs()},
	}
	for _, f := range families {
		for _, id := range f.ids {
			usd, listed := Default.InstanceMonthlyUSD(id, f.resourceKind)
			if !listed {
				t.Errorf("%s tier %q is missing from pricing.yaml", f.name, id)
				continue
			}
			if id == "free" && usd != "0.00" {
				t.Errorf("%s free tier prices at %s/mo, want 0.00", f.name, usd)
			}
			if id != "free" && usd == "0.00" {
				t.Errorf("%s tier %q prices at 0.00/mo; a paid catalog tier needs a rate", f.name, id)
			}
		}
	}
}

// A recovery may not choose a lower tier than its source (Render's
// recover-postgres, w6/m732), and bex's tier order is the monthly price: every
// pair across the legacy-named (basic-4gb, pro-4gb) and flexible-named (1c-2g)
// plans compares by price, an equal price is the same tier, and an unpriced
// plan has no order at all.
func TestPostgresTierAtLeast(t *testing.T) {
	tests := []struct {
		plan, floor     string
		atLeast, listed bool
	}{
		{plan: "basic-256mb", floor: "basic-256mb", atLeast: true, listed: true},
		{plan: "basic-1gb", floor: "basic-256mb", atLeast: true, listed: true},
		{plan: "free", floor: "basic-256mb", listed: true},
		{plan: "basic-1gb", floor: "1c-2g", listed: true},
		{plan: "1c-2g", floor: "basic-1gb", atLeast: true, listed: true},
		{plan: "pro-4gb", floor: "1c-2g", atLeast: true, listed: true},
		{plan: "pro-4gb", floor: "basic-4gb", listed: true},
		{plan: "basic-4gb", floor: "pro-4gb", atLeast: true, listed: true},
		{plan: "basic-4gb", floor: "retired-plan"},
		{plan: "retired-plan", floor: "free"},
	}
	for _, tt := range tests {
		atLeast, listed := Default.PostgresTierAtLeast(tt.plan, tt.floor)
		if atLeast != tt.atLeast || listed != tt.listed {
			t.Errorf("PostgresTierAtLeast(%q, %q) = (%v, %v), want (%v, %v)", tt.plan, tt.floor, atLeast, listed, tt.atLeast, tt.listed)
		}
	}

	sameTier := &Sheet{postgres: map[string]float64{"a": 0.5, "b": 0.5, "c": 0.25}}
	for _, pair := range [][2]string{{"a", "b"}, {"b", "a"}, {"a", "c"}} {
		if atLeast, _ := sameTier.PostgresTierAtLeast(pair[0], pair[1]); !atLeast {
			t.Errorf("%s at the same or a higher price than %s is a lower tier", pair[0], pair[1])
		}
	}
	if atLeast, _ := sameTier.PostgresTierAtLeast("c", "a"); atLeast {
		t.Error("a cheaper plan counts as the same tier")
	}
}
