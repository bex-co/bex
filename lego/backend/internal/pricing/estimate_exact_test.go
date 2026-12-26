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

// estimate_exact_test.go pins the estimate's half-cent agreement with the
// exact rational rates the bill is computed from. A line whose exact cost
// sits on a half-cent boundary (35,000 micro-USD = $0.035) rounds half up
// from the exact rate; pricing it through the float64 rate lands 1 ULP
// below the boundary and reads a cent under. Each case below is a quantity
// the float path priced a cent low (found by sweeping), so the estimate
// never reads under what the same rows bill.

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestEstimateExactRateHalfCentLines(t *testing.T) {
	tests := []struct {
		name string
		rows []store.UsageSummaryRow
		// want maps kind+resourceKind to the charge line's CostUSD.
		want      map[string]string
		wantTotal string
	}{
		{
			name: "cron run at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindCronInstanceSeconds, Tier: "pro-plus", ResourceKind: store.ResourceKindService, Total: 30582},
			},
			want:      map[string]string{store.UsageKindCronInstanceSeconds: "1.45"},
			wantTotal: "1.45",
		},
		{
			name: "cron run plus its minimum top-up",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindCronInstanceSeconds, Tier: "starter", ResourceKind: store.ResourceKindService, Total: 18750},
				{ServiceID: "svc", Kind: store.UsageKindCronMinimumMicroUSD, ResourceKind: store.ResourceKindService, Total: 665000},
			},
			want: map[string]string{
				store.UsageKindCronInstanceSeconds: "0.04",
				store.UsageKindCronMinimumMicroUSD: "0.67",
			},
			wantTotal: "0.71",
		},
		{
			name: "service instances at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindInstanceSeconds, Tier: "pro-ultra", ResourceKind: store.ResourceKindService, Total: 292},
			},
			want:      map[string]string{store.UsageKindInstanceSeconds: "0.04"},
			wantTotal: "0.04",
		},
		{
			name: "key value instances at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "kv", Kind: store.UsageKindInstanceSeconds, Tier: "starter", ResourceKind: store.ResourceKindKeyValue, Total: 1877},
			},
			want:      map[string]string{store.UsageKindInstanceSeconds: "0.01"},
			wantTotal: "0.01",
		},
		{
			name: "postgres storage capacity at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "db", Kind: store.UsageKindStorageCapacityGBSeconds, Tier: "basic-1gb", ResourceKind: store.ResourceKindPostgres, Total: 438000},
			},
			want:      map[string]string{store.UsageKindStorageCapacityGBSeconds: "0.04"},
			wantTotal: "0.04",
		},
		{
			name: "postgres used storage at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "db", Kind: store.UsageKindStorageGBSeconds, Tier: "basic-256mb", ResourceKind: store.ResourceKindPostgres, Total: 438000},
			},
			want:      map[string]string{store.UsageKindStorageGBSeconds: "0.04"},
			wantTotal: "0.04",
		},
		{
			name: "key value used storage at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "kv", Kind: store.UsageKindStorageGBSeconds, Tier: "starter", ResourceKind: store.ResourceKindKeyValue, Total: 438000},
			},
			want:      map[string]string{store.UsageKindStorageGBSeconds: "0.04"},
			wantTotal: "0.04",
		},
		{
			name: "free postgres storage capacity stays included",
			rows: []store.UsageSummaryRow{
				{ServiceID: "db", Kind: store.UsageKindStorageCapacityGBSeconds, Tier: "free", ResourceKind: store.ResourceKindPostgres, Total: 438000},
			},
			want:      map[string]string{store.UsageKindStorageCapacityGBSeconds: "0.00"},
			wantTotal: "0.00",
		},
		{
			name: "key value storage capacity has no rate",
			rows: []store.UsageSummaryRow{
				{ServiceID: "kv", Kind: store.UsageKindStorageCapacityGBSeconds, Tier: "starter", ResourceKind: store.ResourceKindKeyValue, Total: 438000},
			},
			want:      map[string]string{store.UsageKindStorageCapacityGBSeconds: "0.00"},
			wantTotal: "0.00",
		},
		{
			name: "egress at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindEgressBytes, ResourceKind: store.ResourceKindService, Total: 11 * BytesPerGiB},
			},
			want:      map[string]string{store.UsageKindEgressBytes: "0.17"},
			wantTotal: "0.17",
		},
		{
			name: "egress at another exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindEgressBytes, ResourceKind: store.ResourceKindService, Total: 15 * BytesPerGiB},
			},
			want:      map[string]string{store.UsageKindEgressBytes: "0.23"},
			wantTotal: "0.23",
		},
		{
			name: "egress one byte under an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindEgressBytes, ResourceKind: store.ResourceKindService, Total: 11*BytesPerGiB - 1},
			},
			want:      map[string]string{store.UsageKindEgressBytes: "0.16"},
			wantTotal: "0.16",
		},
		{
			// The bill is the build_seconds Stripe meter: the q12 price
			// ($0.0035/60/s to 12 decimals) times the seconds. 1800 s is
			// $0.105 at the true rate but 10.499...c at that price, so the
			// bill is 10c; the float64 rate product lands above the
			// boundary and read 11c.
			name: "build seconds the Stripe price truncates below the half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindBuildSeconds, ResourceKind: store.ResourceKindService, Total: 1800},
			},
			want:      map[string]string{store.UsageKindBuildSeconds: "0.10"},
			wantTotal: "0.10",
		},
		{
			// 600 s is $0.035 at the true rate and 3.499...c at the q12
			// price, so the bill is 3c — a micro-USD two-stage rounding
			// would snap it to 35000 micro-USD and read 4c.
			name: "build seconds at the true half cent bill the truncated price",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindBuildSeconds, ResourceKind: store.ResourceKindService, Total: 600},
			},
			want:      map[string]string{store.UsageKindBuildSeconds: "0.03"},
			wantTotal: "0.03",
		},
		{
			// Disk bills the disk_gb_hours meter (GB-hours at the q12
			// price). 75084 GB-seconds is a hair under a half cent at
			// that price and bills 0c; snapping the exact rate to
			// micro-USD first would read 1c.
			name: "disk gb-seconds under the meter's half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindDiskGBSeconds, ResourceKind: store.ResourceKindService, Total: 75084},
			},
			want:      map[string]string{store.UsageKindDiskGBSeconds: "0.00"},
			wantTotal: "0.00",
		},
		{
			// 525600 GB-seconds (0.2 GB-month) bills 4c on the
			// disk_gb_hours meter; rounding the yaml-literal rate
			// directly to cents reads 3c, the meter's q12 price is
			// what the invoice charges.
			name: "disk gb-seconds at the meter's half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "svc", Kind: store.UsageKindDiskGBSeconds, ResourceKind: store.ResourceKindService, Total: 525600},
			},
			want:      map[string]string{store.UsageKindDiskGBSeconds: "0.04"},
			wantTotal: "0.04",
		},
		{
			name: "custom domain seconds under the meter's half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "ws", Kind: store.UsageKindCustomDomainSeconds, ResourceKind: store.ResourceKindCustomDomains, Total: 75084},
			},
			want:      map[string]string{store.UsageKindCustomDomainSeconds: "0.00"},
			wantTotal: "0.00",
		},
		{
			// A Postgres instance bills its per-tier Stripe meter: the
			// q12 price times the seconds. At 131400 s the float product
			// lands over the half cent and read 67c; the meter bills 66c.
			name: "postgres instances the float product reads over",
			rows: []store.UsageSummaryRow{
				{ServiceID: "db", Kind: store.UsageKindInstanceSeconds, Tier: "basic-1gb", ResourceKind: store.ResourceKindPostgres, Total: 131400},
			},
			want:      map[string]string{store.UsageKindInstanceSeconds: "0.66"},
			wantTotal: "0.66",
		},
		{
			// At 26280 s the float product lands under the half cent and
			// read 38c; the meter bills 39c.
			name: "postgres instances the float product reads under",
			rows: []store.UsageSummaryRow{
				{ServiceID: "db", Kind: store.UsageKindInstanceSeconds, Tier: "pro-4gb", ResourceKind: store.ResourceKindPostgres, Total: 26280},
			},
			want:      map[string]string{store.UsageKindInstanceSeconds: "0.39"},
			wantTotal: "0.39",
		},
		{
			name: "sandbox cpu at an exact half cent",
			rows: []store.UsageSummaryRow{
				{ServiceID: "sbx", Kind: store.UsageKindSandboxCPUSeconds, ResourceKind: store.ResourceKindSandbox, Total: 1500},
			},
			want:      map[string]string{store.UsageKindSandboxCPUSeconds: "0.04"},
			wantTotal: "0.04",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Default.Estimate(tt.rows)
			if got.TotalUSD != tt.wantTotal {
				t.Errorf("TotalUSD = %s, want %s (resources %+v)", got.TotalUSD, tt.wantTotal, got.Resources)
			}
			for _, r := range got.Resources {
				for _, line := range r.Charges {
					want, ok := tt.want[line.Kind]
					if ok && line.CostUSD != want {
						t.Errorf("line %s/%s CostUSD = %s, want %s", line.Kind, r.ResourceKind, line.CostUSD, want)
					}
				}
			}
		})
	}
}

// TestBandwidthCentsExactHalfCent pins the attack-credit reader of the same
// egress rate: bytes whose exact cost sits on a half-cent boundary credit
// the billed cent, and a debit reverses it. The float product lands below
// the boundary at odd GiB counts (11 GiB = $0.165 exactly).
func TestBandwidthCentsExactHalfCent(t *testing.T) {
	for _, tt := range []struct {
		bytes int64
		want  int64
	}{
		{11 * BytesPerGiB, 17},
		{11*BytesPerGiB - 1, 16},
		{-11 * BytesPerGiB, -17},
		{BytesPerGiB, 2},
	} {
		if got := Default.BandwidthCents(tt.bytes); got != tt.want {
			t.Errorf("BandwidthCents(%d) = %d, want %d", tt.bytes, got, tt.want)
		}
	}
}
