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

// Package tiers is bex's single instance-size catalog: one reviewed YAML
// (tiers.yaml, embedded at build time) holding one ladder per product surface
// — Compute (App/web-service instance types), Postgres (Database instance
// types), and Valkey (KeyValue instance types) — replacing what used to be
// independent hardcoded copies in the operator, the backend store, and the
// docs that could only drift apart. The Postgres and Valkey plans' connection
// limits come from the connlimit subpackage instead, which the SNI proxies
// link without the rest of the catalog (w6/154).
//
// It mirrors Render's published ladders (render.com/docs/compute-plans and
// their Postgres instance types) and carries no pricing. Backend-only
// internal/pricing owns estimates and the Stripe catalog; this resource
// package keeps money out of the operator by construction.
package tiers

import (
	_ "embed"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/yaml"

	"github.com/bex-co/bex/lego/types/tiers/connlimit"
)

//go:embed tiers.yaml
var catalogYAML []byte

// ComputeTier is one rung of the App/web-service ladder: a named, fixed pod
// resource allocation. The operator sets a pod's requests == limits from
// CPU/Memory/EphemeralStorage (Guaranteed QoS), and a higher CPU limit where
// the tier names a CPULimit.
type ComputeTier struct {
	// ID is the App CRD's spec.tier value (and the store's app/tenant "plan"
	// column) — DNS-label-safe, hyphenated (e.g. "pro-plus").
	ID string `json:"id"`
	// RenderPlan is Render's own public-API `plan` spelling (their OpenAPI
	// enum, e.g. "pro_plus") — used only at the public API boundary; never
	// leaks into spec.tier or internal storage.
	RenderPlan string `json:"renderPlan"`
	// CPU and Memory are k8s resource.Quantity strings. CPU is the plan's
	// figure: the pod's request, and what every surface states and measures
	// usage against.
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	// CPULimit is the most CPU the container may use while its node has CPU to
	// spare; omitted means CPU (w8-routine/m1009, ADR053 § What a plan's CPU is
	// worth). It is no plan figure: nothing a customer reads shows it. Only a
	// tier of one instance may name one, because the autoscaler counts usage
	// against CPU, and usage above it would add instances.
	CPULimit string `json:"cpuLimit,omitempty"`
	// EphemeralStorage is the container's writable-layer + log disk bound (a
	// k8s resource.Quantity string) — the third Guaranteed axis (round-14 #2):
	// tenant code controls what its container writes, so the tier bounds that
	// disk like it bounds CPU and memory. Applied to every tenant execution
	// mode that flows through the compute ladder (serving, cron, pre-deploy).
	EphemeralStorage string `json:"ephemeralStorage"`
	// MaxInstances is the plan's ceiling on running instances (w6/m118). 0 (the
	// omitted default) means "no plan-specific cap" — only the platform ceiling
	// types.MaxReplicas applies. The free tier is rated $0.00/second in
	// internal/pricing, so N free instances would be N× the capacity for $0;
	// free therefore pins to 1, matching Render, whose free instance types offer
	// no horizontal scaling (render.com/docs/scaling, docs/render-artifacts).
	MaxInstances int32 `json:"maxInstances,omitempty"`
	// ServingPool names the dedicated serving node pool this tier runs on
	// (w2/m250): "" for every tier a standard bex-tenant-0 node can hold, and
	// the pool's bex.co/serving-pool value (xl, xxl) for the tiers it cannot.
	// The operator projects it as a toleration of, and a required node
	// affinity to, that pool; the CAPH overlay owns the pool itself, and
	// scripts/clusterapi-validate.sh fails when the tier no longer fits it.
	ServingPool string `json:"servingPool,omitempty"`
	// Paused marks a tier temporarily refused for new selections (w2/m250):
	// service create, Blueprint and plan change refuse it, while Apps already
	// on it keep running and instance-type listings still show it (as
	// unavailable). A temporary, ADR018-recorded divergence from Render —
	// released by deleting the field from tiers.yaml.
	Paused bool `json:"paused,omitempty"`
}

// PostgresTier is one rung of the managed-Postgres ladder (the Database
// CRD's spec.plan), named in Render's family-size style (basic-256mb, ...).
type PostgresTier struct {
	ID string `json:"id"`
	// CPU and Memory are k8s resource.Quantity strings (per instance).
	// Memory is the plan's RAM as Render sells it: PostgreSQL's own settings
	// (shared_buffers, duckdb.max_memory) and every surface that states the
	// plan's memory read it.
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	// ContainerMemory is the instance container's memory when the plan's RAM
	// cannot also hold bex's own overhead (CNPG's instance manager, the
	// extension preloads, per-connection kernel memory) beside the plan's
	// connection limit (w6/m1156). Empty is Memory.
	ContainerMemory string `json:"containerMemory,omitempty"`
	// StorageGB is the storage a new database gets when its create names no
	// size (a Blueprint entry's is BlueprintStorageGB), and the size Free is
	// fixed at. It is no floor: a database keeps its size on every plan
	// (EffectiveStorageGB).
	StorageGB int32 `json:"storageGB"`
	// BlueprintStorageGB is the storage a new Blueprint database gets when its
	// entry names no diskSizeGB: Render's default for the plan. Only a create
	// reads it, so an existing database keeps its size (w3-routine/294).
	BlueprintStorageGB int32 `json:"blueprintStorageGB"`
	// Instances is the CNPG cluster size.
	Instances int32 `json:"instances"`
	// Backup is the durability axis (docs/ADR009-postgresql-management.md §5): when
	// true and the operator's backup store is configured, the plan gets
	// continuous WAL archiving + a daily base backup to object storage, which
	// is what makes point-in-time recovery available. Free plans keep it off
	// (Render's Free is ephemeral); paid plans opt in.
	Backup bool `json:"backup"`
	// MaxConnections is Render's connection limit for the plan: the client
	// connections a tenant holds before the server refuses the next (w6/m457).
	// Every surface that states the limit, PgBouncer's pool and the SNI
	// proxies' route admission read it. The server runs ServerMaxConnections,
	// which no declared parameter can change (w6/134). It comes from
	// connlimit.Postgres, never from tiers.yaml (w6/154).
	MaxConnections int32 `json:"-"`
}

// ValkeyTier is one rung of the managed key-value ladder (the KeyValue CRD's
// spec.plan), the Redis-compatible sibling of the Postgres family. MVP tiers are
// single-instance (Instances==1), differing by compute and storage.
type ValkeyTier struct {
	ID string `json:"id"`
	// CPU and Memory are k8s resource.Quantity strings (per instance).
	// Memory is the plan's RAM as Render sells it.
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
	// StorageGB is the plan's volume-size floor — spec.storageGB may grow
	// past it, never shrink below. 0 is an in-memory plan, Render's Free Key
	// Value (w4/m726): its store has no volume and no persistence.
	StorageGB int32 `json:"storageGB"`
	// ContainerMemory is an in-memory plan's Valkey container memory. Such a
	// plan's Memory is the store's whole maxmemory budget, so the container
	// needs Valkey's own overhead above it. Empty is Memory, for every plan
	// with a volume.
	ContainerMemory string `json:"containerMemory,omitempty"`
	// WithVolume is what an in-memory plan's store runs when it has a volume
	// all the same: a Free store created before w4/m726 keeps the volume and
	// the memory it was created with (ForStore).
	WithVolume *ValkeyVolumeShape `json:"withVolume,omitempty"`
	// Instances is the Valkey StatefulSet size (1 for MVP).
	Instances int32 `json:"instances"`
	// ConnectionLimit is Render's connection limit for the plan: the client
	// connections a store accepts before the next is refused (w6/m456). It
	// comes from connlimit.Valkey, never from tiers.yaml (w6/154).
	ConnectionLimit int32 `json:"-"`
	// ServingPool and Paused mean what they mean on ComputeTier: a store
	// larger than a standard bex-tenant-0 node runs on the dedicated pool the
	// compute ladder already names, and a paused tier is refused for new
	// selections while stores already on it keep running (w5/m266).
	ServingPool string `json:"servingPool,omitempty"`
	Paused      bool   `json:"paused,omitempty"`
}

// ValkeyVolumeShape is the memory and volume floor of an in-memory plan's
// store that has a volume (ValkeyTier.WithVolume).
type ValkeyVolumeShape struct {
	Memory    string `json:"memory"`
	StorageGB int32  `json:"storageGB"`
}

// InMemory reports whether the tier is an in-memory plan: its store has no
// volume, so a restart, or a move to a plan with one, deletes its data.
func (t ValkeyTier) InMemory() bool { return t.StorageGB == 0 }

// ServerMemory is the Valkey container's memory: ContainerMemory for an
// in-memory plan, the plan's RAM for every other.
func (t ValkeyTier) ServerMemory() string {
	if t.ContainerMemory != "" {
		return t.ContainerMemory
	}
	return t.Memory
}

// ComputeCatalog is the parsed, validated compute ladder with O(1) lookups
// by both vocabularies a caller might have in hand.
type ComputeCatalog struct {
	tiers     []ComputeTier
	byID      map[string]ComputeTier
	byRender  map[string]ComputeTier
	defaultID string
}

// PostgresCatalog is the parsed, validated Postgres ladder.
type PostgresCatalog struct {
	tiers                []PostgresTier
	byID                 map[string]PostgresTier
	defaultID            string
	diskAutoscalingCapGB int32
}

// ValkeyCatalog is the parsed, validated key-value (Valkey) ladder.
type ValkeyCatalog struct {
	tiers        []ValkeyTier
	byID         map[string]ValkeyTier
	defaultID    string
	maxStorageGB int32
}

// Compute, Postgres, and Valkey are parsed once at package init from the
// embedded YAML. A malformed catalog panics at init — this is checked-in data
// with its own test (tiers_test.go); it must never fail silently at
// reconcile/request time.
var Compute, Postgres, Valkey = mustLoad(catalogYAML)

// --- Compute ---

// Default returns the tier a plan-less App/tenant defaults to (mirrors the
// backend store's prior normalizeTier("") => "free" behavior).
func (c ComputeCatalog) Default() ComputeTier { return c.byID[c.defaultID] }

// ByID looks up a tier by its spec.tier / store "plan" spelling.
func (c ComputeCatalog) ByID(id string) (ComputeTier, bool) {
	t, ok := c.byID[id]
	return t, ok
}

// ByRenderPlan looks up a tier by Render's public-API `plan` spelling: the
// legacy instance-type name (starter, pro_plus, ...) or an exact-size compute
// plan ID alias (0.5c-512mb, ...; see computeInputAliases).
func (c ComputeCatalog) ByRenderPlan(plan string) (ComputeTier, bool) {
	if t, ok := c.byRender[plan]; ok {
		return t, true
	}
	if id, ok := computeInputAliases[plan]; ok {
		t, ok := c.byID[id]
		return t, ok
	}
	return ComputeTier{}, false
}

// IDs returns every valid spec.tier id, in catalog order — for error messages
// that need to list the valid names (e.g. "tier must be one of: ...").
func (c ComputeCatalog) IDs() []string {
	ids := make([]string, len(c.tiers))
	for i, t := range c.tiers {
		ids[i] = t.ID
	}
	return ids
}

// RenderPlans returns every valid Render `plan` spelling, in catalog order —
// the public-API-facing sibling of IDs (which lists the internal spec.tier
// spelling instead), for error messages the plan-change verb needs.
func (c ComputeCatalog) RenderPlans() []string {
	plans := make([]string, len(c.tiers))
	for i, t := range c.tiers {
		plans[i] = t.RenderPlan
	}
	return plans
}

// InstanceCap returns tier id's plan ceiling on running instances (w6/m118),
// and ok=false when the tier has no plan-specific cap — in which case only the
// caller's platform ceiling (types.MaxReplicas) applies. An empty or unknown id
// also returns ok=false, so an untiered/bare-CR App is never capped by plan.
// Both the backend (refusing over-cap writes) and the operator (clampReplicas
// defense-in-depth) read the limit from here rather than testing for the
// literal "free", so the plan catalog stays the single source of the bound.
func (c ComputeCatalog) InstanceCap(id string) (int32, bool) {
	t, found := c.byID[id]
	if !found || t.MaxInstances <= 0 {
		return 0, false
	}
	return t.MaxInstances, true
}

// ServingPool returns tier id's dedicated serving node pool (the
// bex.co/serving-pool value), or "" when the tier runs on the standard serving
// pool — including an empty or unknown id, so an untiered/bare-CR App keeps
// today's placement.
func (c ComputeCatalog) ServingPool(id string) string {
	return c.byID[id].ServingPool
}

// Paused reports whether tier id is temporarily refused for new selections
// (ComputeTier.Paused). An empty or unknown id is never paused.
func (c ComputeCatalog) Paused(id string) bool {
	return c.byID[id].Paused
}

// ServingPools returns every distinct dedicated serving pool the ladder
// names, in catalog order — the set workload admission must admit.
func (c ComputeCatalog) ServingPools() []string {
	var pools []string
	for _, t := range c.tiers {
		if t.ServingPool != "" && !slices.Contains(pools, t.ServingPool) {
			pools = append(pools, t.ServingPool)
		}
	}
	return pools
}

// Resources returns the pod requests/limits (as parseable Quantity strings)
// for a tier id — cpu, memory, and the ephemeral-storage bound (round-14 #2);
// ok is false for an empty or unknown id — the caller's existing best-effort
// (no resource constraints) fallback.
func (c ComputeCatalog) Resources(id string) (cpu, memory, ephemeralStorage string, ok bool) {
	t, found := c.byID[id]
	if !found {
		return "", "", "", false
	}
	return t.CPU, t.Memory, t.EphemeralStorage, true
}

// CPULimit returns the container CPU limit for a tier id (ComputeTier.CPULimit,
// the plan's CPU unless the tier names a higher one), or "" for an empty or
// unknown id.
func (c ComputeCatalog) CPULimit(id string) string {
	return c.byID[id].CPULimit
}

// --- Postgres ---

// Default returns the plan an empty/unknown Database spec.plan resolves to
// (the operator's prior dbPlans fallback).
func (c PostgresCatalog) Default() PostgresTier { return c.byID[c.defaultID] }

// ByID looks up a Postgres plan by the Database CRD's spec.plan spelling.
func (c PostgresCatalog) ByID(id string) (PostgresTier, bool) {
	t, ok := c.byID[id]
	return t, ok
}

// Resolve is the plan a Database runs on for its spec.plan: that tier, or the
// default for an empty or unknown id. The operator sizes the server and the
// external front door admits its routes from the same resolution.
func (c PostgresCatalog) Resolve(id string) PostgresTier {
	if t, ok := c.byID[id]; ok {
		return t
	}
	return c.Default()
}

// IDs returns every valid spec.plan id, in catalog order.
func (c PostgresCatalog) IDs() []string {
	ids := make([]string, len(c.tiers))
	for i, t := range c.tiers {
		ids[i] = t.ID
	}
	return ids
}

// DiskAutoscalingCapGB is the shared maximum grow-only Postgres disk size.
// The reviewed catalog is the runtime source for both operator decisions and
// backend tool descriptions; the dashboard reads per-plan storage metadata.
func (c PostgresCatalog) DiskAutoscalingCapGB() int32 { return c.diskAutoscalingCapGB }

// MaxStorageGB is the admitted logical storage ceiling for the plan. Free
// storage is fixed; paid plans share the catalog's storage/autoscaling cap.
func (c PostgresCatalog) MaxStorageGB(planID string) int32 {
	tier := c.Resolve(c.CanonicalID(planID))
	if !tier.paid() {
		return tier.StorageGB
	}
	return c.diskAutoscalingCapGB
}

// ServerMemory is the instance container's memory: ContainerMemory when the
// plan sets one, the plan's RAM for every other.
func (t PostgresTier) ServerMemory() string {
	if t.ContainerMemory != "" {
		return t.ContainerMemory
	}
	return t.Memory
}

func (t PostgresTier) paid() bool { return t.ID != "" && t.ID != "free" }

// SupportsDiskAutoscaling excludes fixed-storage free databases.
func (t PostgresTier) SupportsDiskAutoscaling() bool { return t.paid() }

// SupportsConnectionPooling follows Render's paid-compute requirement.
func (t PostgresTier) SupportsConnectionPooling() bool { return t.paid() }

// PostgresPoolerReservedConnections are the server connections a managed
// PgBouncer leaves to everything else: "Render Postgres reserves 10
// connections for direct database connections and internal operations"
// (render.com/docs/postgresql-connection-pooling, read 2026-11-17, w6/m458).
const PostgresPoolerReservedConnections = 10

// PoolerPoolSize is the server connections the plan's managed PgBouncer opens
// to one database, Render's default_pool_size and max_db_connections: the
// plan's max_connections minus PostgresPoolerReservedConnections.
func (t PostgresTier) PoolerPoolSize() int32 {
	return t.MaxConnections - PostgresPoolerReservedConnections
}

// PostgresSuperuserReservedConnections is PostgreSQL's default
// superuser_reserved_connections: the max_connections slots only a superuser
// may take.
const PostgresSuperuserReservedConnections = 3

// ServerMaxConnections is the max_connections the plan's server runs: the
// plan's limit plus PostgreSQL's superuser-reserved slots, so a tenant holds
// the plan's limit (w6/m1152). Render's configuration file runs 103 on a
// 100-connection basic_256mb (docs/render-artifacts/postgres-wal-settings.md,
// read 2026-12-01). The plus-3 rule is inferred from that one plan: Render's
// figure for its 200- and 400-connection plans is unread (w6/296).
func (t PostgresTier) ServerMaxConnections() int32 {
	return t.MaxConnections + PostgresSuperuserReservedConnections
}

const (
	PostgresReadReplicaMinCPU             = "0.5"
	PostgresMaxReadReplicas               = 5
	PostgresReadReplicaMinStorageGB int32 = 10
	// PostgresLogicalReplicationMinStorageGB is Render's floor for a
	// logical-replication publisher: "Your database must have at least 10 GB
	// of storage" (render.com/docs/postgresql-logical-replication, read
	// 2026-11-20; w34/m541).
	PostgresLogicalReplicationMinStorageGB int32 = 10
)

var readReplicaMinCPU = resource.MustParse(PostgresReadReplicaMinCPU)

// MaxReadReplicas is the plan's compute-based replica limit. Admission also
// requires at least PostgresReadReplicaMinStorageGB of effective storage.
func (t PostgresTier) MaxReadReplicas() int {
	cpu, err := resource.ParseQuantity(t.CPU)
	if err != nil || cpu.Cmp(readReplicaMinCPU) < 0 {
		return 0
	}
	return PostgresMaxReadReplicas
}

// EffectiveStorageGB is a managed Postgres instance's logical, billed/provisioned
// disk size in GB: the larger of the requested size (spec.storageGB) and the
// operator-allocated grow-only high-water (status.allocatedStorageGB). This is
// the value the user is billed for and that the dashboard's Details "Storage"
// and autoscaling ("N GB current") show, and the size a bounded volume's
// filesystem is held at (w6/m729) — NOT the Hetzner volume under it, whose 10 GB
// minimum is a floor above it. It is the single source of truth for both the
// grow-only resize floor (postgres.DatabaseStorageHighWater) and the user-facing
// disk_capacity metric, so the two can never drift.
//
// The plan decides only the size of a database that has neither, one created
// without a size that the operator has not allocated yet. "Your Render Postgres
// compute plan does not affect storage capacity"
// (render.com/docs/compute-plans#render-postgres-plans, read 2026-12-28), so a
// plan change never moves the size of one that has storage (w3-routine/298).
func (c PostgresCatalog) EffectiveStorageGB(planID string, requestedGB, allocatedGB int32) int32 {
	if gb := max(requestedGB, allocatedGB); gb > 0 {
		return gb
	}
	return c.Resolve(planID).StorageGB
}

// highAvailabilityMinCPU is the smallest per-instance CPU a Postgres plan needs
// to offer high availability (w8/m43). Render's CLI help reads "available for
// plans with at least 1 CPU" and its API refuses HA on free/basic-256mb/
// basic-1gb; ADR030 §6 keeps a $0 plan from running a second instance.
var highAvailabilityMinCPU = resource.MustParse("1")

// SupportsHighAvailability reports whether the plan may run a replicated
// primary + standby cluster: its per-instance CPU is at least one core. It is
// the one predicate every write surface (REST, GraphQL, MCP, Blueprint) and
// the dashboard's plan metadata consult, so adding a ≥1-CPU rung to
// tiers.yaml is all it takes to offer HA on it.
func (t PostgresTier) SupportsHighAvailability() bool {
	cpu, err := resource.ParseQuantity(t.CPU)
	return err == nil && cpu.Cmp(highAvailabilityMinCPU) >= 0
}

// --- Valkey ---

// Default returns the plan an empty/unknown KeyValue spec.plan resolves to
// (mirrors the postgres family's free default).
func (c ValkeyCatalog) Default() ValkeyTier { return c.byID[c.defaultID] }

// ByID looks up a Valkey plan by the KeyValue CRD's spec.plan spelling.
func (c ValkeyCatalog) ByID(id string) (ValkeyTier, bool) {
	t, ok := c.byID[id]
	return t, ok
}

// Resolve is the plan a KeyValue runs on for its spec.plan: that tier, or the
// default for an empty or unknown id (the Postgres sibling's rule).
func (c ValkeyCatalog) Resolve(id string) ValkeyTier {
	if t, ok := c.byID[id]; ok {
		return t
	}
	return c.Default()
}

// ForStore is the tier a store on planID runs when it holds storageGB of
// volume: the plan's own, except that a store on an in-memory plan that has a
// volume runs the plan's WithVolume shape, with that volume. That is a Free
// store created before w4/m726, which keeps its data, memory and volume.
func (c ValkeyCatalog) ForStore(planID string, storageGB int32) ValkeyTier {
	t := c.Resolve(planID)
	if t.InMemory() && storageGB > 0 && t.WithVolume != nil {
		t.Memory, t.StorageGB = t.WithVolume.Memory, t.WithVolume.StorageGB
		t.ContainerMemory, t.WithVolume = "", nil
	}
	return t
}

// Paused reports whether Key Value tier id is temporarily refused for new
// selections (ValkeyTier.Paused). An empty or unknown id is never paused.
func (c ValkeyCatalog) Paused(id string) bool {
	return c.byID[id].Paused
}

// IDs returns every valid spec.plan id, in catalog order.
func (c ValkeyCatalog) IDs() []string {
	ids := make([]string, len(c.tiers))
	for i, t := range c.tiers {
		ids[i] = t.ID
	}
	return ids
}

// SelectableIDs returns the ids a new selection may choose — IDs without the
// paused tiers — in catalog order, so the last is the largest selectable plan.
func (c ValkeyCatalog) SelectableIDs() []string {
	ids := make([]string, 0, len(c.tiers))
	for _, t := range c.tiers {
		if !t.Paused {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// MaxStorageGB is the admitted logical storage ceiling for the plan. In-memory
// plans (free) have no disk (0 GB); paid plans share the catalog's maxStorageGB
// ceiling.
func (c ValkeyCatalog) MaxStorageGB(planID string) int32 {
	tier := c.Resolve(c.CanonicalID(planID))
	if tier.InMemory() {
		return 0
	}
	return c.maxStorageGB
}

// EffectiveStorageGB is a managed Key Value instance's logical, billed/provisioned
// disk size in GB — the Valkey sibling of PostgresCatalog.EffectiveStorageGB, with
// the same grow-only high-water semantics (spec.storageGB override,
// status.allocatedStorageGB) and, unlike it, the plan's size as a floor: Render
// sells Key Value by its plan alone, with no storage setting. NOT the physical
// data-<name> PVC size, which shares the same fixed Hetzner floor.
func (c ValkeyCatalog) EffectiveStorageGB(planID string, requestedGB, allocatedGB int32) int32 {
	return max(c.Resolve(planID).StorageGB, requestedGB, allocatedGB)
}

// --- loading ---

type catalogFile struct {
	Compute struct {
		Default string        `json:"default"`
		Tiers   []ComputeTier `json:"tiers"`
	} `json:"compute"`
	Postgres struct {
		Default              string         `json:"default"`
		DiskAutoscalingCapGB int32          `json:"diskAutoscalingCapGB"`
		Tiers                []PostgresTier `json:"tiers"`
	} `json:"postgres"`
	Valkey struct {
		Default      string       `json:"default"`
		MaxStorageGB int32        `json:"maxStorageGB"`
		Tiers        []ValkeyTier `json:"tiers"`
	} `json:"valkey"`
}

func mustLoad(raw []byte) (ComputeCatalog, PostgresCatalog, ValkeyCatalog) {
	c, p, v, err := parse(raw)
	if err != nil {
		panic(fmt.Sprintf("tiers: %v", err))
	}
	return c, p, v
}

func parse(raw []byte) (ComputeCatalog, PostgresCatalog, ValkeyCatalog, error) {
	var f catalogFile
	if err := yaml.UnmarshalStrict(raw, &f); err != nil {
		return ComputeCatalog{}, PostgresCatalog{}, ValkeyCatalog{}, fmt.Errorf("decode: %w", err)
	}
	c, err := parseCompute(f.Compute.Tiers, f.Compute.Default)
	if err != nil {
		return ComputeCatalog{}, PostgresCatalog{}, ValkeyCatalog{}, fmt.Errorf("compute: %w", err)
	}
	p, err := parsePostgres(f.Postgres.Tiers, f.Postgres.Default)
	if err != nil {
		return ComputeCatalog{}, PostgresCatalog{}, ValkeyCatalog{}, fmt.Errorf("postgres: %w", err)
	}
	v, err := parseValkey(f.Valkey.Tiers, f.Valkey.Default, f.Valkey.MaxStorageGB, c.ServingPools())
	if err != nil {
		return ComputeCatalog{}, PostgresCatalog{}, ValkeyCatalog{}, fmt.Errorf("valkey: %w", err)
	}
	p.diskAutoscalingCapGB = f.Postgres.DiskAutoscalingCapGB
	return c, p, v, nil
}

func parseCompute(entries []ComputeTier, defaultID string) (ComputeCatalog, error) {
	if len(entries) == 0 {
		return ComputeCatalog{}, fmt.Errorf("no tiers defined")
	}
	byID := make(map[string]ComputeTier, len(entries))
	byRender := make(map[string]ComputeTier, len(entries))
	for i, t := range entries {
		if err := validateEntry(t.ID, t.CPU, t.Memory, byID); err != nil {
			return ComputeCatalog{}, err
		}
		if t.CPULimit == "" {
			t.CPULimit = t.CPU
			entries[i] = t
		}
		if limit, err := resource.ParseQuantity(t.CPULimit); err != nil {
			return ComputeCatalog{}, fmt.Errorf("tier %q: bad cpuLimit quantity %q: %w", t.ID, t.CPULimit, err)
		} else if limit.Cmp(resource.MustParse(t.CPU)) < 0 {
			return ComputeCatalog{}, fmt.Errorf("tier %q: cpuLimit %s is below its cpu %s", t.ID, t.CPULimit, t.CPU)
		} else if limit.Cmp(resource.MustParse(t.CPU)) > 0 && t.MaxInstances != 1 {
			return ComputeCatalog{}, fmt.Errorf("tier %q: a cpuLimit above its cpu needs maxInstances 1, or the autoscaler counts the difference as load", t.ID)
		}
		if t.RenderPlan == "" {
			return ComputeCatalog{}, fmt.Errorf("tier %q has an empty renderPlan", t.ID)
		}
		if _, err := resource.ParseQuantity(t.EphemeralStorage); err != nil {
			return ComputeCatalog{}, fmt.Errorf("tier %q: bad ephemeralStorage quantity %q: %w", t.ID, t.EphemeralStorage, err)
		}
		if t.ServingPool != "" && len(validation.IsDNS1123Label(t.ServingPool)) > 0 {
			return ComputeCatalog{}, fmt.Errorf("tier %q: servingPool %q is not a valid node label value", t.ID, t.ServingPool)
		}
		if _, dup := byRender[t.RenderPlan]; dup {
			return ComputeCatalog{}, fmt.Errorf("duplicate renderPlan %q (tier %q)", t.RenderPlan, t.ID)
		}
		byID[t.ID] = t
		byRender[t.RenderPlan] = t
	}
	if err := validateDefault(defaultID, byID); err != nil {
		return ComputeCatalog{}, err
	}
	if byID[defaultID].Paused {
		return ComputeCatalog{}, fmt.Errorf("default tier %q is paused", defaultID)
	}
	return ComputeCatalog{tiers: entries, byID: byID, byRender: byRender, defaultID: defaultID}, nil
}

func parsePostgres(entries []PostgresTier, defaultID string) (PostgresCatalog, error) {
	if len(entries) == 0 {
		return PostgresCatalog{}, fmt.Errorf("no tiers defined")
	}
	byID := make(map[string]PostgresTier, len(entries))
	for i := range entries {
		t := &entries[i]
		if err := validateEntry(t.ID, t.CPU, t.Memory, byID); err != nil {
			return PostgresCatalog{}, err
		}
		if err := validateDatastore(t.ID, t.StorageGB, t.Instances); err != nil {
			return PostgresCatalog{}, err
		}
		if t.ContainerMemory != "" && !containerAbove(t.ContainerMemory, t.Memory) {
			return PostgresCatalog{}, fmt.Errorf("tier %q: containerMemory must be a quantity above its memory %s, got %q", t.ID, t.Memory, t.ContainerMemory)
		}
		if t.BlueprintStorageGB <= 0 {
			return PostgresCatalog{}, fmt.Errorf("tier %q: blueprintStorageGB must be > 0", t.ID)
		}
		limit, err := datastoreLimit(connlimit.Postgres, t.ID)
		if err != nil {
			return PostgresCatalog{}, err
		}
		t.MaxConnections = limit
		byID[t.ID] = *t
	}
	if err := validateDatastoreDefault(connlimit.Postgres, defaultID, byID); err != nil {
		return PostgresCatalog{}, err
	}
	return PostgresCatalog{tiers: entries, byID: byID, defaultID: defaultID}, nil
}

// pools is the compute ladder's serving pools: the only ones workload
// admission and the CAPH overlay know, so a Key Value tier may name no other.
func parseValkey(entries []ValkeyTier, defaultID string, maxStorageGB int32, pools []string) (ValkeyCatalog, error) {
	if len(entries) == 0 {
		return ValkeyCatalog{}, fmt.Errorf("no tiers defined")
	}
	if maxStorageGB < 0 {
		return ValkeyCatalog{}, fmt.Errorf("maxStorageGB must not be negative, got %d", maxStorageGB)
	}
	byID := make(map[string]ValkeyTier, len(entries))
	for i := range entries {
		t := &entries[i]
		if err := validateEntry(t.ID, t.CPU, t.Memory, byID); err != nil {
			return ValkeyCatalog{}, err
		}
		if err := validateValkeyStorage(*t); err != nil {
			return ValkeyCatalog{}, err
		}
		if maxStorageGB > 0 && t.StorageGB > maxStorageGB {
			return ValkeyCatalog{}, fmt.Errorf("tier %q: storageGB %d exceeds maxStorageGB %d", t.ID, t.StorageGB, maxStorageGB)
		}
		if maxStorageGB > 0 && t.WithVolume != nil && t.WithVolume.StorageGB > maxStorageGB {
			return ValkeyCatalog{}, fmt.Errorf("tier %q: withVolume.storageGB %d exceeds maxStorageGB %d", t.ID, t.WithVolume.StorageGB, maxStorageGB)
		}
		limit, err := datastoreLimit(connlimit.Valkey, t.ID)
		if err != nil {
			return ValkeyCatalog{}, err
		}
		t.ConnectionLimit = limit
		if t.ServingPool != "" && !slices.Contains(pools, t.ServingPool) {
			return ValkeyCatalog{}, fmt.Errorf("tier %q: servingPool %q is not a compute serving pool %v", t.ID, t.ServingPool, pools)
		}
		byID[t.ID] = *t
	}
	if err := validateDatastoreDefault(connlimit.Valkey, defaultID, byID); err != nil {
		return ValkeyCatalog{}, err
	}
	if byID[defaultID].Paused {
		return ValkeyCatalog{}, fmt.Errorf("default tier %q is paused", defaultID)
	}
	return ValkeyCatalog{tiers: entries, byID: byID, defaultID: defaultID, maxStorageGB: maxStorageGB}, nil
}

// validateDatastore checks the fields a datastore tier (Postgres or Valkey) has
// beyond a plain compute rung: positive storage and instance counts.
func validateDatastore(id string, storageGB, instances int32) error {
	if storageGB <= 0 {
		return fmt.Errorf("tier %q: storageGB must be > 0", id)
	}
	if instances <= 0 {
		return fmt.Errorf("tier %q: instances must be > 0", id)
	}
	return nil
}

// validateValkeyStorage checks a Key Value tier's storage shape. A plan with a
// volume is a plain datastore tier. An in-memory plan (storageGB 0) needs a
// container larger than its RAM, since that RAM is the store's whole
// maxmemory budget, and the shape a store that already has a volume keeps.
func validateValkeyStorage(t ValkeyTier) error {
	if !t.InMemory() {
		if t.ContainerMemory != "" || t.WithVolume != nil {
			return fmt.Errorf("tier %q: containerMemory and withVolume are for an in-memory tier (storageGB 0) only", t.ID)
		}
		return validateDatastore(t.ID, t.StorageGB, t.Instances)
	}
	if t.Instances <= 0 {
		return fmt.Errorf("tier %q: instances must be > 0", t.ID)
	}
	if !containerAbove(t.ContainerMemory, t.Memory) {
		return fmt.Errorf("tier %q: an in-memory tier needs a containerMemory above its memory %s, got %q", t.ID, t.Memory, t.ContainerMemory)
	}
	if t.WithVolume == nil || t.WithVolume.StorageGB <= 0 {
		return fmt.Errorf("tier %q: an in-memory tier needs withVolume with storageGB > 0", t.ID)
	}
	if _, err := resource.ParseQuantity(t.WithVolume.Memory); err != nil {
		return fmt.Errorf("tier %q: bad withVolume memory quantity %q: %w", t.ID, t.WithVolume.Memory, err)
	}
	return nil
}

// containerAbove reports whether container is a quantity above memory, which
// validateEntry has parsed.
func containerAbove(container, memory string) bool {
	q, err := resource.ParseQuantity(container)
	return err == nil && q.Cmp(resource.MustParse(memory)) > 0
}

// validateEntry checks the fields every family shares: a unique non-empty id
// and parseable cpu/memory quantities. seen is the family's ids so far.
func validateEntry[T any](id, cpu, memory string, seen map[string]T) error {
	if id == "" {
		return fmt.Errorf("tier has an empty id")
	}
	if _, dup := seen[id]; dup {
		return fmt.Errorf("duplicate tier id %q", id)
	}
	if _, err := resource.ParseQuantity(cpu); err != nil {
		return fmt.Errorf("tier %q: bad cpu quantity %q: %w", id, cpu, err)
	}
	if _, err := resource.ParseQuantity(memory); err != nil {
		return fmt.Errorf("tier %q: bad memory quantity %q: %w", id, memory, err)
	}
	return nil
}

// datastoreLimit is plan id's connection limit from its family's connlimit
// ladder. A datastore tier needs one: the operator sizes the server from it,
// and the SNI proxies, which link connlimit and none of this package, size the
// tier's routes from the same figure (w6/154).
func datastoreLimit(ladder connlimit.Ladder, id string) (int32, error) {
	limit, ok := ladder.Limit(id)
	if !ok || limit <= 0 {
		return 0, fmt.Errorf("tier %q has no connection limit in package connlimit", id)
	}
	return limit, nil
}

// validateDatastoreDefault is validateDefault for a datastore family, whose
// default must also be connlimit's: the SNI proxies size an empty or unknown
// plan's route from connlimit's default, and the operator sizes its server
// from this one.
func validateDatastoreDefault[T any](ladder connlimit.Ladder, defaultID string, byID map[string]T) error {
	if err := validateDefault(defaultID, byID); err != nil {
		return err
	}
	if defaultID != ladder.DefaultPlan() {
		return fmt.Errorf("default %q is not connlimit's default %q", defaultID, ladder.DefaultPlan())
	}
	return nil
}

func validateDefault[T any](defaultID string, byID map[string]T) error {
	if defaultID == "" {
		return fmt.Errorf("default is required")
	}
	if _, ok := byID[defaultID]; !ok {
		return fmt.Errorf("default %q is not a defined tier", defaultID)
	}
	return nil
}
