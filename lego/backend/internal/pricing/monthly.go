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
	"math"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// MonthSeconds is one pricing month (730 h), the same constant the sheet's
// per-second rates were derived from (pricing.yaml).
const MonthSeconds = 2_628_000

// InstanceMonthlyUSD returns the always-on 730-hour monthly estimate for one
// catalog instance tier. listed is false for an unknown tier or resource kind;
// a cataloged free tier returns "0.00", true.
func (s *Sheet) InstanceMonthlyUSD(tier, resourceKind string) (usd string, listed bool) {
	rate, listed := s.instanceRate(tier, resourceKind)
	if !listed {
		return "", false
	}
	return FormatUSD(rate * MonthSeconds), true
}

// PostgresTierAtLeast reports whether the Postgres plan is no lower a tier
// than floor: its monthly price is at least floor's, so an equal price is the
// same tier. Render's recover-postgres refuses "a lower tier plan than the
// original database" without defining tier across its legacy and flexible
// families, so bex orders plans by price (ADR009 § Restore choices, w6/m732).
// listed is false when the sheet does not price either plan.
func (s *Sheet) PostgresTierAtLeast(plan, floor string) (atLeast, listed bool) {
	rate, planListed := s.instanceRate(plan, store.ResourceKindPostgres)
	floorRate, floorListed := s.instanceRate(floor, store.ResourceKindPostgres)
	if !planListed || !floorListed {
		return false, false
	}
	return rate >= floorRate, true
}

// DiskMonthlyUSD returns the monthly price of a service disk of sizeGB, which
// bills provisioned capacity (ADR082 D8), to three significant digits
// ("0.175" for 1 GB).
func (s *Sheet) DiskMonthlyUSD(sizeGB int32) string {
	if s == nil || sizeGB <= 0 {
		return ""
	}
	monthly := float64(sizeGB) * s.disk * MonthSeconds
	// At a dollar or more this figure is shown to the cent, so it must read
	// the cents the disk_gb_hours meter bills: the float product lands
	// below the half cent at some sizes (231 GB read $40.42 against the
	// $40.43 bill, as MonthlyEstimate's disk component did before it
	// priced through exactLineCents). Below a dollar it stays the
	// three-significant-digit rate ("0.175" for 1 GB).
	if monthly >= 1 {
		if cents, ok := s.exactLineCents(store.UsageKindDiskGBSeconds, "", store.ResourceKindService, int64(sizeGB)*MonthSeconds); ok {
			return FormatUSD(float64(cents) / 100)
		}
	}
	return formatDecimal(monthly, 3, 2)
}

// CustomDomainMonthlyUSD returns what each custom domain beyond a plan's
// included count costs a month ("0.175", Render's $0.25 × 0.70; ADR030 §16),
// the rate the custom domain meter bills by the second.
// "" when the sheet prices no custom domain.
func (s *Sheet) CustomDomainMonthlyUSD() string {
	if s == nil || s.customDomain <= 0 {
		return ""
	}
	return formatDecimal(s.customDomain*MonthSeconds, 3, 2)
}

// StorageMonthlyUSDPerGB returns what one GB of a datastore instance's storage
// capacity costs a month on tier ("0.21" for a paid Postgres, ADR030), the rate
// MonthlyEstimate prices a datastore's storage line at. A Free tier's fixed
// storage is included at $0 (w4/427), so it answers "0.00", and so does a Key
// Value, which has no storage rate on Render (w4/m713), and any other resource
// kind. A plan review multiplies it by the storage size and by every instance
// the database bills (w3/m674), which is what the capacity meter bills.
func (s *Sheet) StorageMonthlyUSDPerGB(tier, resourceKind string) string {
	if s == nil {
		return "0.00"
	}
	rate := s.rateFor(store.UsageKindStorageCapacityGBSeconds, tier, resourceKind)
	if rate <= 0 {
		return "0.00"
	}
	return formatDecimal(rate*MonthSeconds, 3, 2)
}

// InstanceUSDPerMinute returns one catalog instance tier's rate per minute of
// run time, to two significant digits ("0.00011"): the price of a cron job,
// which is billed per second only while a run executes (w4/546, VariableCron,
// w4/m715), where the monthly estimate would be the cost of running all month.
// For services it quotes the cron tier rate (Render's per-minute cron price ×
// 0.70) when listed, falling back to instanceRate on sheets without cron tiers.
// listed is false for an unknown tier or resource kind; a free tier returns "0".
func (s *Sheet) InstanceUSDPerMinute(tier, resourceKind string) (usd string, listed bool) {
	if s != nil && resourceKind == store.ResourceKindService {
		if rate, ok := s.cron[tier]; ok {
			return formatDecimal(rate*60, 2, 2), true
		}
	}
	rate, listed := s.instanceRate(tier, resourceKind)
	if !listed {
		return "", false
	}
	if rate <= 0 {
		return "0", true
	}
	return formatDecimal(rate*60, 2, 2), true
}

// instanceRate is a catalog tier's per-second rate for resourceKind.
func (s *Sheet) instanceRate(tier, resourceKind string) (float64, bool) {
	if s == nil {
		return 0, false
	}
	var catalog map[string]float64
	switch resourceKind {
	case store.ResourceKindService:
		catalog = s.compute
	case store.ResourceKindPostgres:
		catalog = s.postgres
	case store.ResourceKindKeyValue:
		catalog = s.keyvalue
	default:
		return 0, false
	}
	rate, ok := catalog[tier]
	return rate, ok
}

// Variable-cost reasons: resources whose real cost depends on runtime behavior
// are listed but excluded from the monthly total, mirroring Render's blueprint
// estimate ("Excluding scaling and cron jobs").
const (
	VariableAutoscaling   = "autoscaling"    // autoscaler decides the instance count
	VariableMultiInstance = "multi_instance" // fixed numInstances > 1; the line prices one instance
	VariableCron          = "cron"           // billed per-second only while runs execute
)

// MonthlyResource is one declared (not yet metered) resource to estimate — the
// forward-looking counterpart of a store.UsageSummaryRow, fed from a Blueprint
// preview's parsed plans.
type MonthlyResource struct {
	// Name is the resource's blueprint name, used to label line items.
	Name string
	// ResourceKind is store.ResourceKindService, store.ResourceKindPostgres,
	// or store.ResourceKindKeyValue.
	ResourceKind string
	// Tier is the plan/tier id priced by the sheet. Free or unknown tiers
	// contribute nothing (consistent with rateFor's $0 policy).
	Tier string
	// TierLabel is the human display name for Tier ("pro-plus" → "Pro Plus");
	// empty falls back to Tier. Display naming lives with the caller — this
	// package prices, it does not name.
	TierLabel string
	// Instances is the fixed instance count (0 means 1). A count above one is
	// reported as a variable cost; the line still prices a single instance.
	Instances int
	// Autoscaling marks a service whose instance count the autoscaler owns.
	Autoscaling bool
	// Cron marks a cron service: listed as variable, never priced into the
	// total (it only bills per-second while runs execute).
	Cron bool
	// StorageGB is the provisioned volume size. A Postgres prices it at the
	// storage capacity rate it is billed on, and a Key Value not at all: Render
	// has no Key Value storage rate (w4/m713). A service prices its attached
	// DISK at the disk rate (docs/ADR082-persistent-disks.md D8). The caller
	// resolves the plan's floor when the blueprint omits an explicit size.
	StorageGB int32
	// HighAvailability adds a standby line at the same price (ratio 1.0).
	HighAvailability bool
	// ReadReplicas adds one line per replica, each priced like the primary.
	ReadReplicas int
}

// MonthlyEstimate is the always-on monthly projection for a set of declared
// resources — what a Blueprint costs per month if everything runs continuously.
// Storage is priced on provisioned size, the capacity a Postgres's invoice
// bills (w4/m713).
type MonthlyEstimate struct {
	// TotalUSD sums the line items, formatted to cents ("0.00" when all-free).
	TotalUSD string `json:"totalUsd"`
	// Lines are the priced rows; free/unknown tiers are filtered out. Always
	// a non-nil slice.
	Lines []MonthlyLine `json:"lines"`
	// Variable lists resources whose cost depends on runtime behavior,
	// excluded from TotalUSD. Always a non-nil slice.
	Variable []VariableCost `json:"variable"`
}

// MonthlyLine is one priced resource row.
type MonthlyLine struct {
	// Name is the blueprint resource name, suffixed for derived rows
	// ("db (standby)", "db (replica)").
	Name string `json:"name"`
	// ResourceKind is store.ResourceKindService / Postgres / KeyValue.
	ResourceKind string `json:"resourceKind"`
	// Tier is the priced plan/tier id.
	Tier string `json:"tier"`
	// TierLabel is the display name for Tier (falls back to Tier).
	TierLabel string `json:"tierLabel"`
	// MonthlyUSD is InstanceUSD + StorageUSD, formatted to cents.
	MonthlyUSD string `json:"monthlyUsd"`
	// InstanceUSD is the compute component, formatted to cents.
	InstanceUSD string `json:"instanceUsd"`
	// StorageUSD is the provisioned-storage component (datastores), formatted
	// to cents; omitted when zero.
	StorageUSD string `json:"storageUsd,omitempty"`
	// StorageGB is the provisioned size StorageUSD was computed from.
	StorageGB int32 `json:"storageGb,omitempty"`
}

// VariableCost is a resource listed but excluded from the monthly total.
type VariableCost struct {
	Name string `json:"name"`
	// Reason is VariableAutoscaling, VariableMultiInstance, or VariableCron.
	Reason string `json:"reason"`
}

// MonthlyEstimate projects declared resources to an always-on monthly cost.
// Free and unknown tiers produce no line (rateFor's $0 policy); cron and
// autoscaled/multi-instance resources surface in Variable instead of (or, for
// scaling, alongside) their base line. The total sums the displayed lines'
// rounded cents, so the panel always adds up: rounding the raw float sum can
// drift a cent from what the lines show. Each line is likewise the sum of its
// rounded instance and storage cents, so a line's breakdown adds to its own
// monthly figure.
func (s *Sheet) MonthlyEstimate(resources []MonthlyResource) MonthlyEstimate {
	var totalCents int64
	lines := make([]MonthlyLine, 0, len(resources))
	variable := make([]VariableCost, 0)
	for _, r := range resources {
		switch {
		case r.Cron:
			variable = append(variable, VariableCost{Name: r.Name, Reason: VariableCron})
			continue
		case r.Autoscaling:
			variable = append(variable, VariableCost{Name: r.Name, Reason: VariableAutoscaling})
		case r.Instances > 1:
			variable = append(variable, VariableCost{Name: r.Name, Reason: VariableMultiInstance})
		}

		instanceUSD := s.rateFor(store.UsageKindInstanceSeconds, r.Tier, r.ResourceKind) * MonthSeconds
		instanceCents := int64(math.Round(instanceUSD * 100))
		if instanceCents == 0 {
			// Free (or unknown) instance tier: the whole resource contributes
			// nothing — including its storage floor, matching Render's
			// blueprint estimate, which filters $0 plans out entirely.
			continue
		}
		var storageUSD float64
		switch {
		case r.ResourceKind == store.ResourceKindPostgres || r.ResourceKind == store.ResourceKindKeyValue:
			// A Key Value rates 0: its plan includes its storage.
			storageUSD = float64(r.StorageGB) * s.rateFor(store.UsageKindStorageCapacityGBSeconds, r.Tier, r.ResourceKind) * MonthSeconds
		case r.ResourceKind == store.ResourceKindService:
			// A service's storage is its attached disk, priced at the disk rate
			// on PROVISIONED capacity — the one estimate line that equals its
			// invoice exactly, since both sides bill what was reserved
			// (docs/ADR082-persistent-disks.md D8).
			storageUSD = float64(r.StorageGB) * s.disk * MonthSeconds
		}
		// The line is the sum of its rounded components, not the rounded
		// float sum: a half-cent component (a 1 GB disk at $0.175) rounds
		// up alone but its float sum with the instance can land 1 ULP
		// below the boundary and round down, so the panel would print
		// "Instance $4.90 + Disk $0.18" over a $5.07 line. Summing cents
		// keeps every displayed figure agreeing to the cent.
		storageCents := int64(math.Round(storageUSD * 100))
		if r.ResourceKind == store.ResourceKindService && r.StorageGB > 0 {
			// The disk component bills on the disk_gb_hours meter, so
			// price it at that basis (exactLineCents): the float product
			// above lands below the half cent at some sizes (231 GB
			// read $40.42 against the $40.43 bill).
			if cents, ok := s.exactLineCents(store.UsageKindDiskGBSeconds, "", store.ResourceKindService, int64(r.StorageGB)*MonthSeconds); ok {
				storageCents = cents
			}
		}
		lineCents := instanceCents + storageCents

		label := r.TierLabel
		if label == "" {
			label = r.Tier
		}
		addLine := func(name string) {
			// One entry per displayed line: the total is the sum of what
			// the lines show, to the cent.
			totalCents += lineCents
			line := MonthlyLine{
				Name:         name,
				ResourceKind: r.ResourceKind,
				Tier:         r.Tier,
				TierLabel:    label,
				MonthlyUSD:   FormatUSD(float64(lineCents) / 100),
				InstanceUSD:  FormatUSD(float64(instanceCents) / 100),
			}
			if storageCents != 0 {
				line.StorageUSD = FormatUSD(float64(storageCents) / 100)
				line.StorageGB = r.StorageGB
			}
			lines = append(lines, line)
		}
		addLine(r.Name)
		if r.HighAvailability {
			addLine(r.Name + " (standby)")
		}
		for i := 0; i < r.ReadReplicas; i++ {
			addLine(r.Name + " (replica)")
		}
	}
	return MonthlyEstimate{
		TotalUSD: FormatUSD(float64(totalCents) / 100),
		Lines:    lines,
		Variable: variable,
	}
}
