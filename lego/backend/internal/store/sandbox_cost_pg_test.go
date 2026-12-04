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

package store_test

import (
	"context"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"k8s.io/apimachinery/pkg/util/yaml"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// sheetRates are the four sandbox rates read straight from pricing.yaml, each
// exact on its float's shortest decimal, as the bill takes them: an
// independent reading of the sheet, not the pricing package's own.
func sheetRates(t *testing.T) map[string]*big.Rat {
	t.Helper()
	raw, err := os.ReadFile("../pricing/pricing.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var sheet struct {
		Sandbox struct {
			USDPerWeightedSecond float64 `json:"usdPerWeightedSecond"`
		} `json:"sandbox"`
		SandboxUsage struct {
			USDPerCPUSecond      float64 `json:"usdPerCPUSecond"`
			USDPerMemoryGBSecond float64 `json:"usdPerMemoryGBSecond"`
		} `json:"sandboxUsage"`
		SandboxSnapshot struct {
			USDPerGBSecond float64 `json:"usdPerGBSecond"`
		} `json:"sandboxSnapshot"`
	}
	if err := yaml.Unmarshal(raw, &sheet); err != nil {
		t.Fatal(err)
	}
	exact := func(rate float64) *big.Rat {
		if rate <= 0 {
			t.Fatalf("pricing.yaml prices a sandbox kind at %v", rate)
		}
		r, _ := new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
		return r
	}
	return map[string]*big.Rat{
		store.UsageKindSandboxComputeSeconds:    exact(sheet.Sandbox.USDPerWeightedSecond),
		store.UsageKindSandboxCPUSeconds:        exact(sheet.SandboxUsage.USDPerCPUSecond),
		store.UsageKindSandboxMemoryGBSeconds:   exact(sheet.SandboxUsage.USDPerMemoryGBSecond),
		store.UsageKindSandboxSnapshotGBSeconds: exact(sheet.SandboxSnapshot.USDPerGBSecond),
	}
}

// microUSD rounds an exact USD amount to the nearest micro-dollar.
func microUSD(usd *big.Rat) int64 {
	n, _ := strconv.ParseInt(new(big.Rat).Mul(usd, big.NewRat(1_000_000, 1)).FloatString(0), 10, 64)
	return n
}

// w1/m759 DoD 2: a sandbox's cost is what its bill charges. SandboxBilledUsage
// sums its billed rows in usage_hourly and usage_monthly: CPU and memory
// before the switch to billing on use and rows marked unbilled are shown and
// count for nothing, and so do another sandbox's rows and the same id's rows
// in another workspace. Compacting a month changes nothing. Priced by the one
// sandbox pricing function, the figure is Σ quantity × rate over the billed
// rows at pricing.yaml's rates, the sum of the sandbox's charge lines in the
// usage estimate over the same rows before each is rounded to the cent.
func TestSandboxBilledUsagePG(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// The store as bex-api wires it (cmd/api): the switches are the sheet's.
	st := store.NewPGStore(pool)
	st.SandboxUsageBilledFrom = pricing.Default.SandboxUsageBilledFrom()
	st.AgentSandboxUsageBilledFrom = pricing.Default.AgentSandboxUsageBilledFrom()
	st.StorageCapacityBilledFrom = pricing.Default.StorageCapacityBilledFrom()
	switchAt := st.SandboxUsageBilledFrom
	if switchAt.IsZero() || switchAt.Day() == 1 {
		t.Fatalf("the test needs a switch inside a month, the sheet's is %v", switchAt)
	}
	stamp := time.Now().UnixNano()
	newWorkspace := func(name string) string {
		t.Helper()
		tenant, err := st.CreateTenant(ctx, fmt.Sprintf("%s-%d", name, stamp), store.PlanPro)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenant.ID) })
		return tenant.ID
	}
	ws, otherWS := newWorkspace("sandbox-cost"), newWorkspace("sandbox-cost-other")
	sandbox := fmt.Sprintf("sbx-cost%012d", stamp%1_000_000_000_000)
	otherSandbox := sandbox + "b"

	type row struct {
		ws, id, kind string
		at           time.Time
		quantity     int64
		unbilled     bool
	}
	switchMonth := time.Date(switchAt.Year(), switchAt.Month(), 1, 0, 0, 0, 0, time.UTC)
	olderMonth := switchMonth.AddDate(0, -1, 0)
	old := olderMonth.Add(4*24*time.Hour + 10*time.Hour)
	before := switchAt.Add(-time.Hour)
	rows := []row{
		// The older month, before the switch, compacted below: the weighted
		// compute is billed, CPU and memory are shown; and the retained image.
		{ws, sandbox, store.UsageKindSandboxComputeSeconds, old, 3_600_000, false},
		{ws, sandbox, store.UsageKindSandboxMemoryGBSeconds, old, 2 * 3600, false},
		{ws, sandbox, store.UsageKindSandboxCPUSeconds, old, 600, false},
		{ws, sandbox, store.UsageKindSandboxSnapshotGBSeconds, old.Add(24 * time.Hour), 5 * 86_400, false},
		// The switch's month: its last hour before the switch, as above.
		{ws, sandbox, store.UsageKindSandboxComputeSeconds, before, 1_800_000, false},
		{ws, sandbox, store.UsageKindSandboxMemoryGBSeconds, before, 2 * 3600, false},
		{ws, sandbox, store.UsageKindSandboxCPUSeconds, before, 900, false},
		// From the switch: used CPU and allocated memory, billed.
		{ws, sandbox, store.UsageKindSandboxCPUSeconds, switchAt, 1234, false},
		{ws, sandbox, store.UsageKindSandboxMemoryGBSeconds, switchAt, 2 * 3600, false},
		{ws, sandbox, store.UsageKindSandboxCPUSeconds, switchAt.Add(time.Hour), 77, false},
		{ws, sandbox, store.UsageKindSandboxMemoryGBSeconds, switchAt.Add(time.Hour), 2 * 1800, false},
		// A row the meter marked unbilled, as an agent session's sandbox's
		// memory before its own switch: shown.
		{ws, sandbox, store.UsageKindSandboxMemoryGBSeconds, switchAt.Add(2 * time.Hour), 2 * 3600, true},
		// The retained image while it was suspended.
		{ws, sandbox, store.UsageKindSandboxSnapshotGBSeconds, switchAt.Add(3 * time.Hour), 3 * 3600, false},
		// Another sandbox of the workspace, and the same id in another
		// workspace (at other hours: the key has no workspace).
		{ws, otherSandbox, store.UsageKindSandboxCPUSeconds, switchAt, 50_000, false},
		{ws, otherSandbox, store.UsageKindSandboxComputeSeconds, old, 9_000_000, false},
		{otherWS, sandbox, store.UsageKindSandboxCPUSeconds, switchAt.Add(4 * time.Hour), 7777, false},
		{otherWS, sandbox, store.UsageKindSandboxSnapshotGBSeconds, switchAt.Add(4 * time.Hour), 99_999, false},
	}
	for _, r := range rows {
		// The running meters key a row by the sandbox's plan; the retained
		// image's has none (sandbox_storage.go).
		tier := "starter"
		if r.kind == store.UsageKindSandboxSnapshotGBSeconds {
			tier = ""
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity, unbilled)
			VALUES ($1, $2, $3, $4, 'sandbox', $5, $6, $7)`,
			r.ws, r.id, r.kind, tier, r.at, r.quantity, r.unbilled); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM usage_monthly WHERE service_id = ANY($1)`, []string{sandbox, otherSandbox})
	})

	wantUsage := store.SandboxUsage{
		ComputeMilliSeconds: 3_600_000 + 1_800_000,
		CPUSeconds:          1234 + 77,
		MemoryGBSeconds:     2*3600 + 2*1800,
		SnapshotGBSeconds:   5*86_400 + 3*3600,
	}
	rates := sheetRates(t)
	want := new(big.Rat)
	for kind, quantity := range map[string]int64{
		store.UsageKindSandboxComputeSeconds:    wantUsage.ComputeMilliSeconds,
		store.UsageKindSandboxCPUSeconds:        wantUsage.CPUSeconds,
		store.UsageKindSandboxMemoryGBSeconds:   wantUsage.MemoryGBSeconds,
		store.UsageKindSandboxSnapshotGBSeconds: wantUsage.SnapshotGBSeconds,
	} {
		want.Add(want, new(big.Rat).Mul(big.NewRat(quantity, 1), rates[kind]))
	}
	wantMicro := microUSD(want)

	// estimateMicro is the figure the usage estimate charges the sandbox over
	// the months the rows span: Σ quantity × rate over its charge lines, from
	// the rows UsageMonthToDate hands the estimate, and the lines' own cents,
	// which are each rounded to the cent.
	estimateMicro := func() (exact int64, cents int64, lines int) {
		t.Helper()
		sum := new(big.Rat)
		for _, month := range []time.Time{olderMonth, switchMonth} {
			summary, err := st.UsageMonthToDate(ctx, ws, month.AddDate(0, 1, 0).Add(-time.Second))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range summary {
				if r.ServiceID == sandbox && !r.Unbilled {
					sum.Add(sum, new(big.Rat).Mul(big.NewRat(r.Total, 1), rates[r.Kind]))
				}
			}
			estimate := pricing.Default.EstimateIncluding(summary, pricing.Default.IncludedFor(store.PlanPro))
			for _, res := range estimate.Resources {
				if res.ServiceID != sandbox {
					continue
				}
				for _, line := range res.Charges {
					if line.Unbilled {
						continue
					}
					c, ok := new(big.Rat).SetString(line.CostUSD)
					if !ok {
						t.Fatalf("charge line cost %q", line.CostUSD)
					}
					cents += microUSD(c) / 10_000
					lines++
				}
			}
		}
		return microUSD(sum), cents, lines
	}

	check := func(when string) {
		t.Helper()
		got, err := st.SandboxBilledUsage(ctx, ws, sandbox)
		if err != nil {
			t.Fatal(err)
		}
		if got != wantUsage {
			t.Errorf("%s: billed usage = %+v, want %+v", when, got, wantUsage)
		}
		micro := pricing.Default.SandboxMicroUSD(got)
		if micro != wantMicro {
			t.Errorf("%s: priced %d micro-USD, want Σ quantity × pricing.yaml rate = %d", when, micro, wantMicro)
		}
		exact, cents, lines := estimateMicro()
		if exact != micro {
			t.Errorf("%s: the estimate's charge lines sum to %d micro-USD before rounding, the cost is %d", when, exact, micro)
		}
		// Each line is rounded to the cent on its own: half a cent apiece.
		if diff := cents*10_000 - micro; diff > int64(lines)*5_000 || diff < -int64(lines)*5_000 {
			t.Errorf("%s: the estimate's %d lines read %d cents, %d micro-USD from the cost %d", when, lines, cents, diff, micro)
		}
		if lines == 0 {
			t.Errorf("%s: the estimate has no charge line for the sandbox", when)
		}
	}
	check("hot")

	// The id in the other workspace reads only its own rows.
	if got, err := st.SandboxBilledUsage(ctx, otherWS, sandbox); err != nil ||
		got != (store.SandboxUsage{CPUSeconds: 7777, SnapshotGBSeconds: 99_999}) {
		t.Errorf("the same id in another workspace = %+v, %v", got, err)
	}
	// A sandbox with no rows costs nothing.
	if got, err := st.SandboxBilledUsage(ctx, ws, sandbox+"none"); err != nil || got != (store.SandboxUsage{}) {
		t.Errorf("a sandbox with no rows = %+v, %v", got, err)
	}

	// Compaction folds the older month's billed rows into usage_monthly and
	// drops what was only shown: the cost stays what it was.
	if res, err := st.CompactUsage(ctx, switchMonth); err != nil || res.HourlyRows == 0 {
		t.Fatalf("compact = %+v, %v", res, err)
	}
	var hourly int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM usage_hourly WHERE service_id = $1 AND window_start < $2`, sandbox, switchMonth).Scan(&hourly); err != nil || hourly != 0 {
		t.Fatalf("the older month still has %d hourly rows (%v)", hourly, err)
	}
	check("compacted")
}
