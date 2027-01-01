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

// Package usage is the metering feature (w8/m1–m2, retention m4): an hourly
// pipeline that rolls Prometheus cAdvisor/Traefik data and build-Job durations
// into durable usage_hourly rows (internal/store), keyed per workspace. The
// Service exposes month-to-date aggregates as REST/GraphQL/MCP adapters (m2)
// and bounds usage_hourly's growth by compacting months older than the hot
// window into usage_monthly aggregates daily (m4, docs/ADR023-usage-metering.md).
// The loop needs BEX_CP_DB_URI (store); metering additionally needs
// BEX_PROM_URL (Prometheus). Without the store the loop never starts and the
// read verbs answer core.ErrUsageUnavailable (503).
package usage

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// UsageStore is the slice of internal/store the usage feature needs: the
// write/read methods over the usage_hourly + usage_monthly tables, plus a
// read for the store's apps list (workspace attribution) and tenant lookup.
type UsageStore interface {
	egressquery.RouterHistory
	ListApps(ctx context.Context) ([]store.App, error)
	// Build source carriers (w2/m254): metered for their builds alone.
	ListBuildSourceCarriers(ctx context.Context) ([]store.App, error)
	// One workspace's services and carriers: a usage read names its own
	// resources and lists nobody else's.
	ListWorkspaceApps(ctx context.Context, tenantID string) ([]store.App, error)
	// Deleted resources still owed their final hours (w4/m173).
	ListRetiredUsageResources(ctx context.Context, since time.Time) ([]store.RetiredUsageResource, error)
	PruneRetiredUsageResources(ctx context.Context, before time.Time) (int64, error)
	CloseUsageSourceStreams(ctx context.Context, ref store.UsageResourceRef, through time.Time) error
	CloseUsageSourceStreamsAtLastReading(ctx context.Context, ref store.UsageResourceRef) error
	// The live egress meter keeps each App's resolved egress identity, which a
	// deleted App's final hours are metered from (w6/m333).
	RecordAppEgressIdentity(ctx context.Context, appID string, identity store.EgressIdentity) error
	UpsertUsageHourly(ctx context.Context, row store.HourlyRow) error
	UpsertUsageRows(ctx context.Context, rows []store.HourlyRow) error
	// The disk meter writes each window whole, idle stream closes included,
	// or not at all (w6/132).
	UpsertUsageWindow(ctx context.Context, kind, source string, window time.Time, rows []store.HourlyRow) error
	RecordUsageSourceHealth(ctx context.Context, records []store.UsageSourceRecord) error
	ReconcileUsageSourceStreams(ctx context.Context, active []store.UsageResourceRef, through time.Time) error
	CurrentUsageCoverage(ctx context.Context, workspaceID string, now time.Time) (store.UsageCoverage, error)
	// Every coverage stream with its oldest unmetered hour, fleet-wide
	// (w6/m334), which the settled watermarks are written from (w2/m1204).
	UsageCoverageFrontiers(ctx context.Context, now time.Time) ([]store.UsageHole, error)
	ReplaceUsageSettledWatermarks(ctx context.Context, kinds []string, marks []store.UsageSettledWatermark) error
	UsageSettledWatermarks(ctx context.Context) ([]store.UsageSettledWatermark, error)
	// UsageLateWriteRecords counts the writes the database kept off exported rows.
	UsageLateWriteRecords(ctx context.Context) (int64, error)
	LatestUsageWindow(ctx context.Context, resourceKind, serviceID, kind string) (time.Time, error)
	// The provisioned-disk meter reads control-plane rows rather than the
	// cluster, so it needs its own window integration and its own cursor.
	DiskUsageForWindow(ctx context.Context, from, to time.Time) ([]store.DiskUsageRow, error)
	LatestDiskUsageWindow(ctx context.Context) (time.Time, bool, error)
	// The custom domain meter (w7/m429) reads verified domain rows and keeps
	// its own cursor: a workspace within its included count writes no row.
	CountedCustomDomains(ctx context.Context, before time.Time, workspaceID string) ([]store.CustomDomainUsage, error)
	UsageMeterCursor(ctx context.Context, kind string) (time.Time, bool, error)
	AdvanceUsageMeterCursor(ctx context.Context, kind string, window time.Time) error
	// The cron job minimum (w9/m448) records the cron jobs active each month,
	// since a deleted one's apps row is gone when its month is charged.
	RecordActiveCronJobs(ctx context.Context, month time.Time) error
	CronJobMonths(ctx context.Context, month time.Time) ([]store.CronJobMonth, error)
	InsertFinalUsageRows(ctx context.Context, rows []store.HourlyRow) error
	UsageMonthToDate(ctx context.Context, workspaceID string, now time.Time) ([]store.UsageSummaryRow, error)
	AgentModelEstimates(ctx context.Context, workspaceID string, now time.Time) (map[string]store.AgentModelEstimate, error)
	CompactUsage(ctx context.Context, before time.Time) (store.UsageCompaction, error)
	// The retained-name record (w2/m96): billing lines outlive their resources,
	// so names are read from here when the resource is gone and written back
	// here while it is still alive.
	ResourceDisplayNames(ctx context.Context, tenantID string, refs []store.ResourceDisplayName) (map[string]string, error)
	RecordResourceDisplayNames(ctx context.Context, tenantID string, records []store.ResourceDisplayName) error
	SandboxUsageMetadata(ctx context.Context, tenantID string, sandboxIDs []string) (map[string]store.SandboxUsageMetadata, error)
	// Which metered snapshots and agent sessions still exist.
	LiveSandboxSnapshotIDs(ctx context.Context, tenantID string, ids []string, now time.Time) ([]string, error)
	ExistingAgentSessionIDs(ctx context.Context, tenantID string, ids []string) ([]string, error)
	// A cron job's instance time is its runs' time (w4/691).
	CronRunsOverlapping(ctx context.Context, appID string, from, to time.Time) ([]store.CronRunRecord, error)
	// A service's one-off jobs are billed with its instance time (w6/m998).
	JobsRunningBetween(ctx context.Context, appID, tenantID string, from, to time.Time) ([]store.Job, error)
}

// Service is the usage feature. Base carries the Kubernetes client, namespace,
// and the authz gate every verb calls first. Store is the control-plane
// backing; nil means the store isn't wired and usage verbs report unavailable.
type Service struct {
	*core.Base
	Store UsageStore
	// PlanFees is the plan fees' store (w4/m689); nil, or a store whose fees
	// are not live yet, charges and shows none.
	PlanFees PlanFeeStore
	PromBase string // BEX_PROM_URL, empty means no Prometheus
	// RetentionMonths is the hot window: how many calendar months (current
	// month included) stay at hourly granularity before compaction folds them
	// into usage_monthly (BEX_USAGE_RETENTION_MONTHS). Values < 1 mean
	// DefaultRetentionMonths.
	RetentionMonths int
	// FreeInstanceHours overrides the monthly Free instance-hours allowance the
	// summary reports; non-positive means DefaultFreeInstanceHours.
	FreeInstanceHours float64
	// Billing reads real Stripe cost/invoices to surface beside the advisory
	// estimate (m48, ADR040 Phase 2). nil ⇒ billing surface off: every summary is
	// estimate-only, byte-identical to ADR030. A read failure degrades to
	// estimate-only too (logged, never a 500).
	Billing BillingReader
	// Metrics publishes the rollup's unmetered-hour ages; nil publishes nothing.
	Metrics *Metrics
	// Exclusive runs a pass on one replica at a time (store.PGStore.RunExclusive);
	// nil runs every pass, which is right for one replica.
	Exclusive func(ctx context.Context, name string, fn func(context.Context) error) (bool, error)
	// billingCache memoizes the Stripe reads BillingFor makes, keyed by
	// (tenant, period), for billingCacheTTL. It merges reads made close together,
	// from any of the three surfaces; the dashboard's 60 s poll outlasts an entry
	// and reads Stripe again. Positive results only: errors are never cached, so
	// the next poll retries (graceful degradation).
	billingCache *core.TTLCache[*billing.Billing]
	promHTTP     *http.Client
	// BuildNamespace is BEX_BUILD_NAMESPACE — the namespace the operator runs
	// build Jobs in, which is where build_seconds must look for them. Empty
	// means the operator co-locates them with the App (app_controller.go's
	// buildNamespace()), so the meter falls back to the App's own namespace.
	BuildNamespace string
	// KpackNamespace is BEX_KPACK_BUILD_NAMESPACE, where kpack runs buildpack
	// builds; "" is in BuildNamespace.
	KpackNamespace string
	// passUntraced is set when the pass running now meets a failure that left
	// no coverage trace (untraced), so it writes no rollup watermark.
	passUntraced atomic.Bool
}

// billingCacheTTL is how long billingCache serves one Stripe read. Keep it below
// the dashboard's 60 s poll: each bex-api replica has a cache of its own, so a
// longer one shows a paid invoice as unpaid for longer, and can show it unpaid
// again after another replica showed it paid.
const billingCacheTTL = 30 * time.Second

// BillingReader reads a workspace's real Stripe cost + finalized invoices
// for [periodStart, periodEnd). Returns (nil, nil) when there is nothing real
// to show (no contract / comped Mode A / excluded) so the caller falls back to
// estimate-only. Implemented by *billing.Client.
type BillingReader interface {
	BillingFor(ctx context.Context, customerID string, periodStart, periodEnd time.Time) (*billing.Billing, error)
}

// NewService constructs a Service, normalising PromBase (strips trailing slash
// so every Prometheus URL is canonical) and resolving a nil HTTP client to the
// bounded core.UpstreamClient (codex round-8 #10). Callers in tests may pass
// their own *http.Client to target an httptest.Server.
func NewService(base *core.Base, st UsageStore, promBase string, hc *http.Client) *Service {
	if hc == nil {
		hc = core.UpstreamClient
	}
	return &Service{
		Base:         base,
		Store:        st,
		PromBase:     strings.TrimRight(promBase, "/"),
		billingCache: core.NewTTLCache[*billing.Billing](),
		promHTTP:     hc,
	}
}

// --- Month-to-date verb (m2) ---

// Summary is the month-to-date usage for one workspace — the core result the
// three adapters present. Total values are in the natural unit of each kind
// (seconds/bytes/seconds/GB-seconds).
type Summary struct {
	WorkspaceID   string
	Period        string // "YYYY-MM" — the calendar month this summary covers
	Services      []ServiceUsage
	EstimatedCost pricing.EstimatedCost
	// Billing is the real Stripe-computed cost + finalized invoices (m48/m50).
	// nil ⇒ estimate-only: no contract, comped/excluded, billing off, or a
	// degraded Stripe read — clients show EstimatedCost alone.
	Billing  *billing.Billing
	Coverage Coverage
	// FreeInstanceHours is the workspace's Render-style "Monthly included
	// usage" for the period (w8/m139): hours its Free web services ran against
	// the monthly allowance.
	FreeInstanceHours FreeInstanceHours
	// BuildMinutes is the period's build minutes against the plan's included
	// pipeline minutes (docs/ADR030 §13): the estimate prices only those above.
	BuildMinutes IncludedUsage
	// IncludedBandwidth is the period's outbound bandwidth against the plan's
	// included bandwidth (w6/m319, docs/ADR030 §14), in GB as billed.
	IncludedBandwidth IncludedUsage
	// CustomDomains is the workspace's verified custom domains now against
	// the count its plan includes (w7/m429, docs/ADR030 §16); the estimate
	// prices the domain-seconds above it. nil for a past period (the count is
	// the present inventory, not a period total) and where no plan applies.
	CustomDomains *CustomDomains
	// PlanFee is the monthly fee of the plan the workspace is on, and
	// PlanFeeWaived what of it a month with no services and no activity was not
	// charged (w4/m689, docs/ADR030 §2, §19); each nil where there is none.
	PlanFee       *PlanFee
	PlanFeeWaived *PlanFeeWaived
	// AgentModel is the period's platform-route agent model spend by model
	// and token kind (ADR091 D6).
	AgentModel AgentModelSummary
	// planErr is why the workspace's plan could not be read, when a part that
	// needs it was asked for: those parts are left out, the rest stands.
	planErr error
}

// summaryParts are the parts of a Summary that take more than the usage rows
// to answer (w5/m1155). REST and MCP serve them all; a GraphQL read asks for
// those its selection shows.
type summaryParts struct {
	names         bool // ServiceName and Deleted, on Services and the estimate
	sandboxPlans  bool // the plan a sandbox row's tier names
	included      bool // BuildMinutes and IncludedBandwidth
	cost          bool // EstimatedCost and AgentModel
	billing       bool
	coverage      bool
	customDomains bool
}

var allSummaryParts = summaryParts{
	names: true, sandboxPlans: true, included: true, cost: true, billing: true, coverage: true, customDomains: true,
}

func (p summaryParts) needPlan() bool { return p.included || p.cost || p.customDomains }

// UsageTotal is one meter's total across every resource of a workspace.
type UsageTotal struct {
	Kind  string
	Total int64
}

// totals sums every row by meter kind, unbilled and unknown kinds included,
// sorted by kind.
func (s Summary) totals() []UsageTotal {
	byKind := map[string]int64{}
	for _, svc := range s.Services {
		for _, r := range svc.Rows {
			byKind[r.Kind] += r.Total
		}
	}
	out := make([]UsageTotal, 0, len(byKind))
	for _, kind := range slices.Sorted(maps.Keys(byKind)) {
		out = append(out, UsageTotal{Kind: kind, Total: byKind[kind]})
	}
	return out
}

// DefaultFreeInstanceHours is Render's monthly Free instance-hours allowance
// per workspace.
const DefaultFreeInstanceHours = 750

// FreeInstanceHours is Free instance hours used against the allowance.
type FreeInstanceHours struct {
	Used     float64
	Included float64
}

// IncludedUsage is a meter's period usage against what the workspace plan
// includes, in the meter's display unit: build minutes (w6/m308) or bandwidth
// GB (w6/m319). Included is zero where no plan applies.
type IncludedUsage struct {
	Used     float64
	Included float64
}

const (
	CoverageComplete = "complete"
	CoveragePartial  = "partial"
	CoverageUnknown  = "unknown"
)

// Coverage describes the evidence behind current-month totals. Through is the
// common end of every active source stream's contiguous accounted-for hourly
// prefix: metered (healthy or degraded), or settled beyond the catch-up window
// without a row (store.UsageCatchupWindow). It is zero for unknown evidence and
// never inferred for historical periods.
type Coverage struct {
	State           string
	Through         time.Time
	DegradedSources []string
}

// ServiceUsage is one service's contribution to the workspace's month-to-date
// totals, broken out by kind (and tier for instance_seconds).
type ServiceUsage struct {
	ServiceID string
	// ServiceName is the user-facing display name. It is resolved from the live
	// resource when one exists, and otherwise from the retained-name record
	// (w2/m96) — so a charge keeps naming its resource after deletion. Empty
	// only when bex never recorded a name for the id at all, in which case
	// presenters fall back to ServiceID.
	ServiceName string
	// Deleted reports confirmed absence (for a sandbox snapshot, its expiry
	// too) or a terminated sandbox meter state, independently of name
	// retention. Unknown inventory remains false.
	Deleted      bool
	ResourceKind string // store.ResourceKind* — "service", "postgres", "key_value", "sandbox", "agent_session"
	Rows         []store.UsageSummaryRow
}

// AuditVerbMonthToDate is the audit verb of a usage read on every surface, as
// the exported MonthToDate derives it.
const AuditVerbMonthToDate = "usage.MonthToDate"

// objectStorageResourceName is the name a workspace's one object storage
// resource carries in a usage response, which has no name of its own. It is a
// placeholder, not a label: the dashboard reads it as "unnamed" and shows the
// category's translated name instead (dashboard charge-labels.ts, which a test
// keeps equal to this constant), so changing it here changes that file too.
const objectStorageResourceName = "Object storage"

// customDomainsResourceName is the same kind of placeholder for a workspace's
// custom domain line (w7/m429): one resource per workspace, keyed by the
// workspace id, with no name of its own (charge-labels.ts keeps a copy, which a
// test holds equal to this constant).
const customDomainsResourceName = "Custom domains"

// workspacePlanResourceName is the same kind of placeholder for a workspace's
// plan, which its monthly fee is charged for (w4/m689).
const workspacePlanResourceName = "Workspace plan"

// workspaceResourceNames is the placeholder name of each resource a workspace
// has exactly one of, keyed by the workspace id with no name of its own:
// object storage (ADR112 D8), the custom domain line and the workspace plan.
var workspaceResourceNames = map[string]string{
	store.ResourceKindObjectStorage: objectStorageResourceName,
	store.ResourceKindCustomDomains: customDomainsResourceName,
	store.ResourceKindWorkspacePlan: workspacePlanResourceName,
}

// monthToDateAt is readSummary with every part, as REST and MCP serve it.
func (s *Service) monthToDateAt(ctx context.Context, ownerID, period string, now time.Time) (Summary, error) {
	sum, err := s.readSummary(ctx, ownerID, period, now, allSummaryParts)
	if err == nil {
		err = sum.planErr
	}
	if err != nil {
		return Summary{}, err
	}
	return sum, nil
}

// readSummary is the implementation used by adapters: the usage rows and the
// parts asked for, each piece of work they share done once. period is the raw
// "YYYY-MM" query param ("" means the current month); now is the clock the
// live query reads at. Adapters pass s.Now().UTC() for the live query or the
// start of the next month for a full historical-month query. ownerID names the
// workspace to query (Render's `ownerId`, w6/m18): empty means the caller's
// default workspace, honored via core.WithWorkspace/Base.Tenant the same way
// every other read-side verb resolves an explicit target — a workspace the
// caller is not a member of is core.ErrForbidden.
//
// The whole read is billing details (w9/m620): Render's "View billing details"
// is Admin, Developer and Billing, and its Contributor and Viewer "can't view
// sensitive fields (billing info, …)", so usage, the estimate and the Stripe
// projection all gate on can_view_billing. An app a person connected over
// OAuth reads none of it, as on Render, whose OAuth reaches only an MCP server
// with no usage tool (core.Base.RefuseConnectedApp).
//
// Authorization runs before period validation: an unauthorized caller gets
// 403/FORBIDDEN even for a malformed period, while an authorized caller with
// a malformed period still gets the named 400.
func (s *Service) readSummary(ctx context.Context, ownerID, period string, now time.Time, parts summaryParts) (Summary, error) {
	if err := s.RefuseConnectedApp(ctx); err != nil {
		return Summary{}, err
	}
	ctx = core.WithWorkspace(ctx, ownerID)
	// Named, not derived: the REST, GraphQL and MCP adapters each reach this
	// through a closure, whose name would be the verb recorded.
	if err := s.AuthorizeAs(ctx, AuditVerbMonthToDate, core.RelCanViewBilling); err != nil {
		return Summary{}, err
	}
	now, err := ResolvePeriodEnd(period, now)
	if err != nil {
		return Summary{}, err
	}
	if s.Store == nil {
		return Summary{}, core.ErrUsageUnavailable
	}
	tenantID, ok := s.Base.Tenant(ctx)
	if !ok {
		// Store is off or caller has no tenant: return an empty summary rather
		// than an error — the same pattern as apps.List returning all apps in the
		// store-off mode.
		return Summary{AgentModel: summariseAgentModel(nil, pricing.EstimatedCost{})}, nil
	}
	rows, err := s.Store.UsageMonthToDate(ctx, tenantID, now)
	if err != nil {
		return Summary{}, fmt.Errorf("usage: %w", err)
	}
	accrued, planFee, waived, err := s.planFeeUsage(ctx, tenantID, rows, now)
	if err != nil {
		return Summary{}, fmt.Errorf("usage plan fee: %w", err)
	}
	rows = append(rows, accrued...)
	var sandboxes map[string]store.SandboxUsageMetadata
	if parts.names || parts.sandboxPlans || parts.cost {
		sandboxes = s.sandboxUsageMetadata(ctx, tenantID, sandboxIDs(rows))
		applySandboxPlans(rows, sandboxes)
	}
	sum := summarise(tenantID, rows)
	if parts.names {
		s.resolveServiceNames(ctx, tenantID, sum.Services, sandboxes)
	}
	sum.Period = now.Format(periodLayout)
	sum.PlanFee, sum.PlanFeeWaived = planFee, waived
	sum.FreeInstanceHours = s.freeInstanceHours(rows)
	var plan string
	var planned bool
	if parts.needPlan() {
		if plan, planned, err = s.Base.WorkspacePlanOf(ctx, tenantID); err != nil {
			sum.planErr = fmt.Errorf("usage: %w", err)
		}
	}
	if sum.planErr == nil {
		included := pricing.Included{}
		if planned {
			included = pricing.Default.IncludedFor(plan)
		}
		if parts.included {
			// The same measures the buildminutes and bandwidth sweepers enforce.
			sum.BuildMinutes = includedUsage(rows, store.UsageKindBuildSeconds, included, 60)
			sum.IncludedBandwidth = includedUsage(rows, store.UsageKindEgressBytes, included, pricing.BytesPerGiB)
		}
		if parts.cost {
			sum.EstimatedCost = pricing.Default.EstimateIncluding(rows, included)
			sum.AgentModel = summariseAgentModel(rows, sum.EstimatedCost)
			if len(sum.AgentModel.Models) > 0 {
				estimates, err := s.Store.AgentModelEstimates(ctx, tenantID, now)
				if err != nil {
					return Summary{}, fmt.Errorf("usage agent model estimates: %w", err)
				}
				sum.AgentModel.markEstimates(estimates)
			}
			nameResourceEstimates(&sum.EstimatedCost, sum.Services)
		}
	}
	// The Stripe projection (real cost, invoices, credit grants) reveals what
	// the workspace was actually charged, so the relation the gate above
	// granted is re-asserted uncached first: a member revoked inside
	// PositiveTTL keeps no stale positive on another replica long enough to
	// read an invoice (round-13 #5). A refusal here keeps the estimate only.
	if parts.billing && s.AuthorizeFresh(ctx, core.RelCanViewBilling) == nil {
		sum.Billing = s.readBilling(ctx, tenantID, now)
	}
	current := s.Now().UTC()
	live := now.Year() == current.Year() && now.Month() == current.Month()
	sum.Coverage = Coverage{State: CoverageUnknown, DegradedSources: []string{}}
	if parts.coverage && live {
		evidence, err := s.Store.CurrentUsageCoverage(ctx, tenantID, current)
		if err != nil {
			return Summary{}, fmt.Errorf("usage coverage: %w", err)
		}
		if evidence.Known {
			sum.Coverage.State = CoveragePartial
			if evidence.Complete {
				sum.Coverage.State = CoverageComplete
			}
			sum.Coverage.Through = evidence.Through
			sum.Coverage.DegradedSources = append([]string(nil), evidence.DegradedSources...)
		}
	}
	if parts.customDomains && live && planned {
		if sum.CustomDomains, err = s.customDomains(ctx, tenantID, plan, current); err != nil {
			return Summary{}, fmt.Errorf("usage custom domains: %w", err)
		}
	}
	return sum, nil
}

// readBilling fetches the workspace's real Stripe cost for the month containing
// now. Any failure (Stripe off/unreachable, no subscription) yields
// nil — the summary stays estimate-only and never 500s (ADR040 graceful
// degradation). The estimate always remains for the in-flight window.
func (s *Service) readBilling(ctx context.Context, tenantID string, now time.Time) *billing.Billing {
	if s.Billing == nil {
		return nil
	}
	key := tenantID + "|" + now.Format(periodLayout)
	if s.billingCache != nil {
		if b, ok := s.billingCache.Get(key); ok {
			return b
		}
	}
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	b, err := s.Billing.BillingFor(ctx, tenantID, monthStart, now)
	if err != nil {
		log.Printf("usage: billing read for %s: %v (estimate-only)", tenantID, err)
		return nil // never cache an error — the next poll retries
	}
	if s.billingCache != nil {
		// Real wall-clock expiry (the cache's own clock), independent of s.Now().
		s.billingCache.Put(key, b, time.Now().Add(billingCacheTTL))
	}
	return b
}

// sandboxIDs lists the sandboxes rows charge, once each.
func sandboxIDs(rows []store.UsageSummaryRow) []string {
	var ids []string
	seen := map[string]bool{}
	for _, r := range rows {
		if store.NormalizeResourceKind(r.ResourceKind) == store.ResourceKindSandbox && !seen[r.ServiceID] {
			seen[r.ServiceID] = true
			ids = append(ids, r.ServiceID)
		}
	}
	return ids
}

// sandboxUsageMetadata is what the agent sessions and the meter recorded about
// each of ids; empty when there are none or the read fails, which is logged and
// leaves every sandbox unattributed rather than failing the usage read.
func (s *Service) sandboxUsageMetadata(ctx context.Context, tenantID string, ids []string) map[string]store.SandboxUsageMetadata {
	if len(ids) == 0 {
		return nil
	}
	metadata, err := s.Store.SandboxUsageMetadata(ctx, tenantID, ids)
	if err != nil {
		log.Printf("usage: resolve names: sandbox metadata: %v", err)
		return nil
	}
	return metadata
}

// sandboxPlan is the plan a sandbox's charges name: the tier it was metered
// under, except a starter one whose recorded weight is another plan's. Until
// w6/m565 every agent sandbox was metered as starter whatever its size, and its
// weight is what says which plan it ran at. Display only: usage_hourly keeps
// starter, the tier the Stripe export keyed its events by.
func sandboxPlan(tier string, weightMilli int64) string {
	if tier != string(sandbox.PlanStarter) {
		return tier
	}
	if plan, ok := sandbox.PlanOfWeight(weightMilli); ok {
		return string(plan)
	}
	return tier
}

// applySandboxPlans sets every sandbox row's tier to its sandboxPlan.
func applySandboxPlans(rows []store.UsageSummaryRow, sandboxes map[string]store.SandboxUsageMetadata) {
	for i, r := range rows {
		if store.NormalizeResourceKind(r.ResourceKind) == store.ResourceKindSandbox {
			rows[i].Tier = sandboxPlan(r.Tier, sandboxes[r.ServiceID].WeightMilli)
		}
	}
}

// starterChargeLabel is how a sandbox's retained `plan · image` charge label
// (sandbox.Meter.Label) begins when it was created as starter.
const starterChargeLabel = string(sandbox.PlanStarter) + " · "

// isSandboxSnapshot reports whether svc is a sandbox snapshot: its storage is
// metered as resource kind sandbox under the snapshot's own id, which has no
// sandbox meter state to read a phase from.
func isSandboxSnapshot(svc ServiceUsage) bool {
	kind, ok := ids.KindOf(svc.ServiceID)
	return ok && kind == ids.SandboxSnapshot && svc.ResourceKind == store.ResourceKindSandbox
}

// resolveServiceNames keeps attribution separate from existence: retained names
// survive deletion, while only successful inventory reads establish absence.
// Read-time capture refreshes names; collectors retain datastore names before
// recording usage so deletion before the first billing read cannot lose them.
// sandboxes is sandboxUsageMetadata for svcs' sandboxes.
func (s *Service) resolveServiceNames(ctx context.Context, tenantID string, svcs []ServiceUsage, sandboxes map[string]store.SandboxUsageMetadata) {
	if len(svcs) == 0 {
		return
	}
	wanted := map[string]bool{}
	var snapshotIDs, sessionIDs []string
	for _, svc := range svcs {
		wanted[svc.ResourceKind] = true
		switch {
		case isSandboxSnapshot(svc):
			snapshotIDs = append(snapshotIDs, svc.ServiceID)
		case svc.ResourceKind == store.ResourceKindAgentSession:
			sessionIDs = append(sessionIDs, svc.ServiceID)
		}
	}
	names := map[string]string{}
	live := map[string]bool{}
	known := map[string]bool{}
	if wanted[store.ResourceKindService] {
		// A build source's builds bill under its own id (w2/m254), named
		// like a service.
		apps, err := s.Store.ListWorkspaceApps(ctx, tenantID)
		if err != nil {
			log.Printf("usage: resolve names: list apps: %v", err)
		} else {
			known[store.ResourceKindService] = true
			for _, app := range apps {
				key := store.ResourceDisplayNameKey(store.ResourceKindService, app.ID)
				live[key] = true
				// The displayed name, not the immutable creation name: a
				// renamed service bills under its current label, and
				// recapturing app.Name here would overwrite the name
				// SetAppDisplayName retained (w2/m96 t008 live finding).
				names[key] = app.Name
				if app.DisplayName != "" {
					names[key] = app.DisplayName
				}
			}
		}
	}
	if s.Client != nil && (wanted[store.ResourceKindPostgres] || wanted[store.ResourceKindKeyValue]) {
		if datastores, err := s.listDatastores(ctx, client.MatchingLabels{core.LabelTenant: tenantID}); err != nil {
			log.Printf("usage: resolve names: list datastores: %v", err)
		} else {
			known[store.ResourceKindPostgres], known[store.ResourceKindKeyValue] = true, true
			for _, ds := range datastores {
				key := store.ResourceDisplayNameKey(ds.Kind, ds.ID)
				live[key] = true
				names[key] = ds.Display
			}
		}
	}
	if len(sessionIDs) > 0 {
		// Usage is recorded only for a session that exists, and only its
		// delete removes the row, so one without a row was deleted.
		if existing, err := s.Store.ExistingAgentSessionIDs(ctx, tenantID, sessionIDs); err != nil {
			log.Printf("usage: resolve names: agent sessions: %v", err)
		} else {
			known[store.ResourceKindAgentSession] = true
			for _, id := range existing {
				live[store.ResourceDisplayNameKey(store.ResourceKindAgentSession, id)] = true
			}
		}
	}
	goneSnapshots := map[string]bool{}
	if len(snapshotIDs) > 0 {
		// A deleted snapshot keeps its row until its group is deleted, which
		// takes the row along: one without a row is gone too.
		if existing, err := s.Store.LiveSandboxSnapshotIDs(ctx, tenantID, snapshotIDs, s.Now()); err != nil {
			log.Printf("usage: resolve names: sandbox snapshots: %v", err)
		} else {
			for _, id := range snapshotIDs {
				goneSnapshots[id] = true
			}
			for _, id := range existing {
				delete(goneSnapshots, id)
			}
		}
	}
	refs := make([]store.ResourceDisplayName, 0, len(svcs))
	for _, svc := range svcs {
		refs = append(refs, store.ResourceDisplayName{Kind: svc.ResourceKind, ID: svc.ServiceID})
	}
	for id, m := range sandboxes {
		key := store.ResourceDisplayNameKey(store.ResourceKindSandbox, id)
		names[key] = m.Name
		live[key] = m.Phase != "" && m.Phase != "terminated"
	}
	retained, err := s.Store.ResourceDisplayNames(ctx, tenantID, refs)
	if err != nil {
		log.Printf("usage: resolve names: retained names: %v", err)
	}
	var capture []store.ResourceDisplayName
	for i := range svcs {
		svc := &svcs[i]
		key := store.ResourceDisplayNameKey(svc.ResourceKind, svc.ServiceID)
		svc.ServiceName = names[key]
		if svc.ServiceName == "" {
			svc.ServiceName = retained[key]
		} else if live[key] && retained[key] != svc.ServiceName {
			capture = append(capture, store.ResourceDisplayName{Kind: svc.ResourceKind, ID: svc.ServiceID, Name: svc.ServiceName})
		}
		svc.Deleted = known[svc.ResourceKind] && !live[key]
		if placeholder, ok := workspaceResourceNames[svc.ResourceKind]; ok && svc.ServiceName == "" {
			svc.ServiceName = placeholder
		}
		if svc.ResourceKind == store.ResourceKindSandbox {
			m := sandboxes[svc.ServiceID]
			svc.Deleted = m.Phase == "terminated" || goneSnapshots[svc.ServiceID]
			if strings.HasPrefix(svc.ServiceName, starterChargeLabel) {
				svc.ServiceName = sandboxPlan(string(sandbox.PlanStarter), m.WeightMilli) + svc.ServiceName[len(sandbox.PlanStarter):]
			}
			if svc.ServiceName == "" {
				tier := sandboxPlan(m.Tier, m.WeightMilli)
				if tier == "" {
					candidates := map[string]bool{}
					for _, row := range svc.Rows {
						if row.Tier != "" {
							candidates[row.Tier] = true
						}
					}
					if len(candidates) == 1 {
						for candidate := range candidates {
							tier = candidate
						}
					}
				}
				if tier != "" {
					svc.ServiceName = tier + " sandbox"
				}
			}
		}
	}
	if len(capture) > 0 {
		if err := s.Store.RecordResourceDisplayNames(ctx, tenantID, capture); err != nil {
			log.Printf("usage: retain names: %v", err)
		}
	}
}

// nameResourceEstimates copies the display names already resolved onto
// Services across to the per-resource estimates. The price sheet is a pure
// rate table with no way to look a name up, and the two views describe the
// same resources, so the join happens once here rather than in each of the
// three adapters (or each client).
func nameResourceEstimates(est *pricing.EstimatedCost, svcs []ServiceUsage) {
	if len(est.Resources) == 0 || len(svcs) == 0 {
		return
	}
	type resolved struct {
		name    string
		deleted bool
	}
	names := make(map[string]resolved, len(svcs))
	for _, svc := range svcs {
		names[store.ResourceDisplayNameKey(svc.ResourceKind, svc.ServiceID)] = resolved{svc.ServiceName, svc.Deleted}
	}
	for i := range est.Resources {
		r := &est.Resources[i]
		got := names[store.ResourceDisplayNameKey(r.ResourceKind, r.ServiceID)]
		r.ServiceName = got.name
		r.Deleted = got.deleted
	}
}

// MonthToDate returns ownerID's month-to-date usage summary for the current
// calendar month ("" => the caller's default workspace).
func (s *Service) MonthToDate(ctx context.Context, ownerID string) (Summary, error) {
	return s.monthToDateAt(ctx, ownerID, "", s.Now().UTC())
}

// summarise groups flat summary rows by resource identity. ResourceKind is
// required because different Kubernetes kinds may legally share a service_id.
func summarise(workspaceID string, rows []store.UsageSummaryRow) Summary {
	rows = append([]store.UsageSummaryRow(nil), rows...)
	for i := range rows {
		rows[i].ResourceKind = store.NormalizeResourceKind(rows[i].ResourceKind)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.ServiceID != b.ServiceID {
			return a.ServiceID < b.ServiceID
		}
		if a.ResourceKind != b.ResourceKind {
			return a.ResourceKind < b.ResourceKind
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		// What was recorded before billing switched comes first (w22/m314).
		return a.Unbilled && !b.Unbilled
	})
	type resourceKey struct {
		serviceID, resourceKind string
	}
	var order []resourceKey
	byResource := map[resourceKey][]store.UsageSummaryRow{}
	for _, r := range rows {
		key := resourceKey{r.ServiceID, r.ResourceKind}
		if _, seen := byResource[key]; !seen {
			order = append(order, key)
		}
		byResource[key] = append(byResource[key], r)
	}
	svcs := make([]ServiceUsage, 0, len(order))
	for _, key := range order {
		svcs = append(svcs, ServiceUsage{
			ServiceID:    key.serviceID,
			ResourceKind: key.resourceKind,
			Rows:         byResource[key],
		})
	}
	return Summary{WorkspaceID: workspaceID, Services: svcs}
}

// --- Metering + retention loop ---

// CompactInterval is the default retention-compaction cadence (w8/m4). Daily
// is plenty: eligibility only changes at month boundaries.
const CompactInterval = 24 * time.Hour

// DefaultRetentionMonths is the default hot window (t001): the current month
// plus the prior two stay hourly — the common historical-comparison range.
const DefaultRetentionMonths = 3

// catchupLimit caps how far back a restart can catch up (48 h covers
// Prometheus's typical retention + a weekend outage). It lives in store, whose
// coverage treats an hour older than it with no metered row as skipped for
// good (w4/496).
const catchupLimit = store.UsageCatchupWindow

// CatchupWindow exports catchupLimit so the billing export ceiling can be
// clamped to never fall inside the rollup's catch-up window (w7/m57): a
// usage_hourly row may still be written for up to CatchupWindow, so the
// ceiling, which ships rows whether or not they settled, must be at least
// this long (w2/m1204). The two constants lived in separate
// packages coupled only by the coincidence 48h == 48h; this makes the coupling
// explicit (billing.ClampSealHours reads it, main.go enforces it).
const CatchupWindow = catchupLimit

// Run is the metering + retention loop: catches up missed windows on startup,
// rolls up shortly after every hour boundary (RollupOffset past it), and
// compacts spent months every CompactInterval, until ctx is cancelled. Only
// call when Store is set; with PromBase empty the metering side is skipped and
// only compaction runs.
func (s *Service) Run(ctx context.Context) {
	s.RunWithIntervals(ctx, RollupOffset, CompactInterval)
}

// RollupOffset is how long after an hour boundary the rollup ticks, so
// Prometheus has the closed hour's last scrapes (w2/m1203).
const RollupOffset = 2 * time.Minute

// RollupLockName is the cross-replica advisory lock the catch-up and every
// rollup tick run under.
const RollupLockName = "usage:rollup"

// nextRollupTick is the first hour boundary plus offset strictly after now.
func nextRollupTick(now time.Time, offset time.Duration) time.Time {
	t := now.UTC().Truncate(time.Hour).Add(offset)
	for !t.After(now) {
		t = t.Add(time.Hour)
	}
	return t
}

// exclusive runs fn on one bex-api replica at a time: a replica that does not
// get the lock skips the pass and the holder covers it. With no Exclusive
// wired (one replica, or a test) fn always runs.
func (s *Service) exclusive(ctx context.Context, fn func(context.Context)) {
	if s.Exclusive == nil {
		fn(ctx)
		return
	}
	if _, err := s.Exclusive(ctx, RollupLockName, func(ctx context.Context) error { fn(ctx); return nil }); err != nil {
		log.Printf("usage: rollup lock: %v", err)
	}
}

// RunWithIntervals is like Run but with an explicit rollup offset past each
// hour boundary and compaction cadence, for tests.
func (s *Service) RunWithIntervals(ctx context.Context, offset, compact time.Duration) {
	// The rollup tick runs whenever anything is meterable. Prometheus-backed
	// meters (instance, egress, build, datastore storage) stay structurally off
	// without a Prometheus base — catchUp and rollup skip them — but the
	// provisioned-disk meter is derived from control-plane rows alone, so it
	// has to keep billing while the cluster or Prometheus is unreachable
	// (docs/ADR082-persistent-disks.md D9). Gating the whole loop on
	// Prometheus would silently stop charging for volumes that still exist.
	rollupTimer := time.NewTimer(time.Until(nextRollupTick(s.Now(), offset)))
	defer rollupTimer.Stop()
	// Published before the catch-up too, so a restart reports what the store
	// holds instead of nothing until the catch-up ends.
	s.publishUnmeteredHours(ctx)
	s.exclusive(ctx, s.catchUp)
	s.publishUnmeteredHours(ctx)
	compactTicker := time.NewTicker(compact)
	defer compactTicker.Stop()
	s.compact(ctx) // once at startup so restarts don't defer compaction a day
	for {
		select {
		case <-ctx.Done():
			return
		case <-rollupTimer.C:
			now := s.Now()
			s.exclusive(ctx, func(ctx context.Context) { s.rollup(ctx, now) })
			s.publishUnmeteredHours(ctx)
			rollupTimer.Reset(time.Until(nextRollupTick(s.Now(), offset)))
		case <-compactTicker.C:
			s.compact(ctx)
		}
	}
}

// compact folds hourly rows older than the hot window into usage_monthly and
// purges them (w8/m4). The boundary is the start of the oldest hot month,
// clamped to catchupLimit ago: the rollup's restart catch-up can rewrite any
// window inside that limit, and re-metering an already-compacted window would
// double-count against the additive monthly upsert. Rows the clamp defers are
// compacted by a later pass once they age out of the catch-up range.
//
// The boundary is also clamped to the start of the month containing the
// billing emitter's floor (billing.BackfillHorizon behind now): the emitter
// may still export any row at or above its floor, and CompactUsage folds by
// window alone, pending rows included. Folding a month that still holds an
// exportable row would delete that row before it ships and drop it from its
// month's allowance count (UsageBefore, the outbox read and settle all read
// hourly rows only) — the usage summary would still total correctly from the
// union, but the bill would not. Every month before the floor's month is
// below the floor whatever the emitter's epoch, so the clamp is safe; at the
// default retention the hot window already sits behind it and it never binds.
func (s *Service) compact(ctx context.Context) {
	months := s.RetentionMonths
	if months < 1 {
		months = DefaultRetentionMonths
	}
	now := s.Now().UTC()
	before := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1-months, 0)
	if clamp := now.Add(-catchupLimit); before.After(clamp) {
		before = clamp
	}
	if floorMonth := store.MonthStartUTC(now.Add(-billing.BackfillHorizon)); before.After(floorMonth) {
		before = floorMonth
	}
	// A deleted resource retired before the catch-up window can no longer be
	// metered (w4/m173). Pruned here because compaction runs with or without
	// Prometheus, while the App delete trigger always records.
	if _, err := s.Store.PruneRetiredUsageResources(ctx, now.Add(-retiredRecordRetention)); err != nil {
		log.Printf("usage: prune retired resources: %v", err)
	}
	res, err := s.Store.CompactUsage(ctx, before)
	if err != nil {
		log.Printf("usage: compact before %s: %v", before.Format(time.RFC3339), err)
		return
	}
	if res.HourlyRows > 0 {
		log.Printf("usage: compacted %d months (%d hourly rows) into usage_monthly (boundary %s)",
			res.Months, res.HourlyRows, before.Format(time.RFC3339))
	}
}

// datastoreEntry holds the metering attributes for one Database or KeyValue CR.
type datastoreEntry struct {
	ID        string // immutable CR name (== service_id in usage rows)
	Name      string // immutable data-plane name used in Prometheus selectors
	Namespace string // the CR's OWN namespace (ADR043 D8) — Prometheus series are namespace-labeled
	Display   string // required mutable user-facing spec.name
	TenantID  string // from core.LabelTenant
	Plan      string // Spec.Plan (== tier in usage rows)
	Kind      string // store.ResourceKindPostgres or store.ResourceKindKeyValue
	Public    bool   // whether the public proxy source applies
	CreatedAt time.Time
	// Through, when set, is a deleted datastore's last owed hour (w4/m173).
	Through time.Time
}

// listDatastores returns the tenant-owned Database and KeyValue CRs opts select
// (all of them without any) via the k8s client. Skips unlabeled CRs (not tenant-owned). Returns nil when the k8s
// client is not wired.
//
// The lists are CLUSTER-WIDE, so a read for one workspace passes its tenant
// label: metering runs fleet-wide with no caller identity,
// and under ADR043 D8 each workspace's datastores sit in its own namespace, so
// a namespace-scoped list would meter only the un-migrated ones — under-billing
// silently, which is the worst failure mode this loop has.
func (s *Service) listDatastores(ctx context.Context, opts ...client.ListOption) ([]datastoreEntry, error) {
	if s.Client == nil {
		return nil, nil
	}
	var out []datastoreEntry
	var dbs appv1alpha1.DatabaseList
	if err := s.Client.List(ctx, &dbs, opts...); err != nil {
		return nil, fmt.Errorf("list databases: %w", err)
	}
	for _, d := range dbs.Items {
		tenantID := d.Labels[core.LabelTenant]
		if tenantID == "" {
			continue
		}
		out = append(out, datastoreEntry{
			ID:        d.Name,
			Name:      d.Name,
			Namespace: d.Namespace,
			Display:   d.Spec.Name,
			TenantID:  tenantID,
			Plan:      d.Spec.Plan,
			Kind:      store.ResourceKindPostgres,
			Public:    d.Spec.Public,
			CreatedAt: core.CreatedAt(&d),
		})
	}
	var kvs appv1alpha1.KeyValueList
	if err := s.Client.List(ctx, &kvs, opts...); err != nil {
		return nil, fmt.Errorf("list keyvalues: %w", err)
	}
	for _, kv := range kvs.Items {
		tenantID := kv.Labels[core.LabelTenant]
		if tenantID == "" {
			continue
		}
		out = append(out, datastoreEntry{
			ID:        kv.Name,
			Name:      kv.Name,
			Namespace: kv.Namespace,
			Display:   kv.Spec.Name,
			TenantID:  tenantID,
			Plan:      kv.Spec.Plan,
			Kind:      store.ResourceKindKeyValue,
			Public:    kv.Spec.Public,
			CreatedAt: core.CreatedAt(&kv),
		})
	}
	return out, nil
}

var datastoreMeterKinds = [...]string{
	store.UsageKindInstanceSeconds,
	store.UsageKindStorageGBSeconds,
	store.UsageKindEgressBytes,
	store.UsageKindStorageCapacityGBSeconds,
}

// meterKinds are the datastore meters that apply to ds: all of them for a
// Postgres, all but the storage capacity meter for a Key Value, which Render
// charges no storage for (w4/m713).
func (ds datastoreEntry) meterKinds() []string {
	kinds := make([]string, 0, len(datastoreMeterKinds))
	for _, kind := range datastoreMeterKinds {
		if kind != store.UsageKindStorageCapacityGBSeconds || ds.Kind == store.ResourceKindPostgres {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// meterSources is the source each of ds's meters keeps its health under, for
// the window a meter could not run at all.
func (ds datastoreEntry) meterSources() map[string]string {
	egress := store.UsageSourcePostgres
	if ds.Kind == store.ResourceKindKeyValue {
		egress = store.UsageSourceKeyValue
	}
	sources := map[string]string{}
	for _, kind := range ds.meterKinds() {
		switch kind {
		case store.UsageKindInstanceSeconds:
			sources[kind] = store.UsageSourceInstance
		case store.UsageKindEgressBytes:
			sources[kind] = egress
		default: // both storage meters
			sources[kind] = store.UsageSourceStorage
		}
	}
	return sources
}

// expectedFrom is the first hour kind's coverage stream expects a row of ds
// for: its creation hour, except for the storage capacity meter, which arrived
// after most datastores and expects rows from the first window it measures
// (the stream keeps its earliest start), so the month it joined does not read
// as partial (w4/m713).
func (ds datastoreEntry) expectedFrom(kind string, window time.Time) time.Time {
	if kind == store.UsageKindStorageCapacityGBSeconds {
		return window
	}
	return usageExpectedFrom(ds.CreatedAt)
}

func (s *Service) processDatastoreMeterWindow(ctx context.Context, ds datastoreEntry, kind string, window time.Time) bool {
	end := window.Add(time.Hour)
	var quantity int64
	var ok bool
	var health []store.UsageSourceObservation
	expectedFrom := ds.expectedFrom(kind, window)
	switch kind {
	case store.UsageKindInstanceSeconds:
		quantity, ok = s.queryInstanceSecondsStateful(ctx, ds, window, end)
		health = oneSourceHealth(store.UsageSourceInstance, ok, expectedFrom)
	case store.UsageKindStorageGBSeconds:
		quantity, ok = s.queryStorageGBSeconds(ctx, ds, window, end)
		health = oneSourceHealth(store.UsageSourceStorage, ok, expectedFrom)
	case store.UsageKindStorageCapacityGBSeconds:
		var complete bool
		quantity, complete, ok = s.queryStorageCapacityGBSeconds(ctx, ds, window, end)
		health = oneSourceHealth(store.UsageSourceStorage, ok, expectedFrom)
		if ok && !complete {
			health = degradeSourceHealth(health)
		}
	case store.UsageKindEgressBytes:
		quantity, health, ok = s.queryDatastoreEgressBytesEvidence(ctx, ds, window, end)
		for i := range health {
			health[i].ExpectedFrom = expectedFrom
		}
	default:
		return false
	}
	if !ok {
		s.recordSourceHealth(ctx, ds.TenantID, ds.Kind, ds.ID, kind, window, health)
		return false
	}
	// Storage rows carry the plan too, so pricing and Stripe can exempt a
	// Free datastore's included storage (w4/427). Each meter has its own
	// forward cursor, so no window already written is re-keyed.
	tier := ""
	if kind != store.UsageKindEgressBytes {
		tier = ds.Plan
	}
	if err := s.Store.UpsertUsageHourly(ctx, store.HourlyRow{
		WorkspaceID: ds.TenantID, ServiceID: ds.ID, ResourceKind: ds.Kind,
		Kind: kind, Tier: tier, WindowStart: window, Quantity: quantity,
		SourceHealth: health,
	}); err != nil {
		s.untraced(fmt.Sprintf("upsert %s datastore %s", kind, ds.ID), err)
		return false
	}
	return true
}

// catchUpDatastoreThrough advances every datastore meter independently. A
// proxy outage can hold egress back without blocking compute or storage, and
// each meter retries its oldest gap before writing a newer window.
func (s *Service) catchUpDatastoreThrough(ctx context.Context, ds datastoreEntry, last time.Time) {
	var wg sync.WaitGroup
	for _, kind := range ds.meterKinds() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.catchUpDatastoreMeterThrough(ctx, ds, kind, last)
		}()
	}
	wg.Wait()
}

func (s *Service) catchUpDatastoreMeterThrough(ctx context.Context, ds datastoreEntry, kind string, last time.Time) {
	latest, err := s.Store.LatestUsageWindow(ctx, ds.Kind, ds.ID, kind)
	if err != nil {
		s.untraced(fmt.Sprintf("catch-up: latest %s window for datastore %s", kind, ds.ID), err)
		return
	}
	floor := last.Add(time.Hour - catchupLimit)
	if created := ds.CreatedAt.UTC().Truncate(time.Hour); !created.IsZero() && created.After(floor) {
		floor = created
	}
	start := latest.UTC().Truncate(time.Hour)
	if start.IsZero() || start.Before(floor) {
		start = floor
	} else {
		start = start.Add(time.Hour)
	}
	for w := start; !w.After(ds.meterThrough(last)); w = w.Add(time.Hour) {
		if !s.processDatastoreMeterWindow(ctx, ds, kind, w) {
			return
		}
	}
}

// meterThrough is the last hour to meter ds in a pass through last: a deleted
// datastore owes nothing after its deletion hour.
func (ds datastoreEntry) meterThrough(last time.Time) time.Time {
	if !ds.Through.IsZero() && ds.Through.Before(last) {
		return ds.Through
	}
	return last
}

// catchUp finds the latest recorded window per service and fills any gap since
// then (bounded to catchupLimit so a long-dead service doesn't sweep months).
func (s *Service) catchUp(ctx context.Context) {
	s.meterPass(ctx, time.Now().UTC(), "catch-up")
}

// rollup processes the window that just closed (the hour ending at t).
func (s *Service) rollup(ctx context.Context, t time.Time) {
	if apps, datastores, ok := s.meterPass(ctx, t, "rollup"); ok {
		log.Printf("usage: rolled up window %s for %d services + %d datastores",
			t.UTC().Truncate(time.Hour).Add(-time.Hour).Format(time.RFC3339), apps, datastores)
	}
}

// meterPass meters every resource through the hour before the one holding
// now, each meter from its own cursor, then writes the settled watermarks the
// pass can vouch for (writeSettledWatermarks). It reports how many Apps and
// datastores it metered, and whether its Prometheus meters ran to the end.
func (s *Service) meterPass(ctx context.Context, now time.Time, label string) (apps, datastores int, complete bool) {
	last := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	s.passUntraced.Store(false)
	defer func() { s.writeSettledWatermarks(ctx, last, complete && !s.passUntraced.Load()) }()
	s.catchUpDisksThrough(ctx, last)
	s.catchUpCustomDomainsThrough(ctx, last)
	s.chargeCronMinimums(ctx, now)
	s.chargePlanFees(ctx, now)
	if s.PromBase == "" {
		return 0, 0, false
	}
	live, err := s.Store.ListApps(ctx)
	if err != nil {
		log.Printf("usage: %s: list apps: %v", label, err)
		return 0, 0, false
	}
	for _, app := range live {
		s.catchUpAppThrough(ctx, app, last)
	}
	carriers := s.meterBuildSourcesThrough(ctx, last)
	entries, err := s.listDatastores(ctx)
	if err != nil {
		log.Printf("usage: %s: list datastores: %v", label, err)
		return len(live), 0, false
	}
	s.meterDatastoresThrough(ctx, entries, last)
	s.meterRetiredThrough(ctx, live, last)
	// Carriers are metered resources too: their streams stay open.
	s.reconcileSourceInventory(ctx, append(live, carriers...), entries, last.Add(time.Hour))
	return len(live), len(entries), true
}

// meterBuildSourcesThrough bills build source builds (w2/m254, ADR097) as
// Render bills Build Source build minutes. A carrier runs builds only, so it
// is metered for build_seconds alone; ListApps leaves carriers out.
// It returns the carriers it metered.
func (s *Service) meterBuildSourcesThrough(ctx context.Context, last time.Time) []store.App {
	carriers, err := s.Store.ListBuildSourceCarriers(ctx)
	if err != nil {
		s.untraced("list build sources", err)
		return nil
	}
	for _, carrier := range carriers {
		s.catchUpAppMeterThrough(ctx, carrier, store.UsageKindBuildSeconds, last)
	}
	return carriers
}

// meterDatastoresThrough retains attribution before writing usage. A failed
// workspace is left retryable without stopping other workspaces' meters.
func (s *Service) meterDatastoresThrough(ctx context.Context, datastores []datastoreEntry, last time.Time) {
	byTenant := map[string][]datastoreEntry{}
	for _, ds := range datastores {
		byTenant[ds.TenantID] = append(byTenant[ds.TenantID], ds)
	}
	for tenant, entries := range byTenant {
		var captureErr error
		records := make([]store.ResourceDisplayName, 0, len(entries))
		for _, ds := range entries {
			if ds.Display == "" {
				captureErr = fmt.Errorf("datastore %s/%s has no display name", ds.Kind, ds.ID)
				break
			}
			records = append(records, store.ResourceDisplayName{Kind: ds.Kind, ID: ds.ID, Name: ds.Display})
		}
		if captureErr == nil {
			captureErr = s.Store.RecordResourceDisplayNames(ctx, tenant, records)
		}
		if captureErr != nil {
			log.Printf("usage: retain datastore names for workspace %s before metering: %v", tenant, captureErr)
		}
		var health []store.UsageSourceRecord
		for _, ds := range entries {
			if captureErr == nil {
				s.catchUpDatastoreThrough(ctx, ds, last)
				continue
			}
			window := ds.meterThrough(last)
			for kind, source := range ds.meterSources() {
				health = append(health, store.UsageSourceRecord{WorkspaceID: tenant, ResourceKind: ds.Kind, ServiceID: ds.ID, Kind: kind, WindowStart: window, UsageSourceObservation: store.UsageSourceObservation{Source: source, State: store.UsageSourceUnavailable, ExpectedFrom: ds.expectedFrom(kind, window)}})
			}
		}
		if len(health) > 0 {
			if err := s.Store.RecordUsageSourceHealth(ctx, health); err != nil {
				s.untraced("record unavailable datastore health for workspace "+tenant, err)
			}
		}
	}
}

// retiredRecordRetention keeps a retired record past the catch-up window's
// settled edge (49 h from the last closed hour), so the unmetered-hour gauge
// still knows an App was deleted for as long as it reports that App's holes.
const retiredRecordRetention = catchupLimit + 2*time.Hour

// meterRetiredThrough meters each resource deleted within the catch-up window
// through the hour it was deleted in (w4/m173): the live passes list only what
// still exists. Each meter's cursor makes a repeat pass a no-op, and each
// resource's coverage streams end at its deletion hour.
func (s *Service) meterRetiredThrough(ctx context.Context, live []store.App, last time.Time) {
	floor := last.Add(time.Hour - catchupLimit)
	retired, err := s.Store.ListRetiredUsageResources(ctx, floor)
	if err != nil {
		s.untraced("list retired resources", err)
		return
	}
	var datastores []datastoreEntry
	closeAt := make(map[store.UsageResourceRef]time.Time, len(retired))
	var takenOver []store.UsageResourceRef
	for _, r := range retired {
		through := r.RetiredAt.UTC().Truncate(time.Hour)
		if through.After(last) {
			through = last
		}
		ref := store.UsageResourceRef{ResourceKind: r.ResourceKind, ServiceID: r.ResourceID}
		switch {
		case r.ResourceKind != store.ResourceKindService:
			datastores = append(datastores, datastoreEntry{
				ID: r.ResourceID, Name: r.Name, Namespace: r.Namespace, Display: r.Display, Public: r.Public,
				TenantID: r.WorkspaceID, Plan: r.Tier, Kind: r.ResourceKind, CreatedAt: r.CreatedAt, Through: through,
			})
		case podIdentityReused(r, through, live, retired):
			// Its last hours are billed under the App that took its name, so
			// its own coverage ends with its last reading, not at its deletion:
			// otherwise those hours read as unmetered holes no meter will fill.
			takenOver = append(takenOver, ref)
			continue
		default:
			app := store.App{ID: r.ResourceID, TenantID: r.WorkspaceID, Name: r.Name, Type: r.ServiceType, Tier: r.Tier, CreatedAt: r.CreatedAt, Egress: r.Egress, Retired: true}
			for _, kind := range store.RetiredAppKinds(r) {
				s.catchUpAppMeter(ctx, app, kind, floor, through)
			}
		}
		closeAt[ref] = through.Add(time.Hour)
	}
	s.meterDatastoresThrough(ctx, datastores, last)
	for ref, through := range closeAt {
		if err := s.Store.CloseUsageSourceStreams(ctx, ref, through); err != nil {
			log.Printf("usage: close %s %s coverage at its deletion: %v", ref.ResourceKind, ref.ServiceID, err)
		}
	}
	for _, ref := range takenOver {
		if err := s.Store.CloseUsageSourceStreamsAtLastReading(ctx, ref); err != nil {
			log.Printf("usage: close %s %s coverage at its last reading: %v", ref.ResourceKind, ref.ServiceID, err)
		}
	}
}

// podIdentityReused reports whether another App — live, or deleted later —
// with r's workspace and name existed by r's last owed hour. App pods and
// build Jobs are named from that pair, so such an App's meters already count
// everything r's would in that hour, under its own ID; metering r too would
// bill those pods twice.
func podIdentityReused(r store.RetiredUsageResource, through time.Time, live []store.App, retired []store.RetiredUsageResource) bool {
	overlaps := func(tenant, name string, created time.Time) bool {
		return tenant == r.WorkspaceID && name == r.Name && !created.UTC().Truncate(time.Hour).After(through)
	}
	for _, app := range live {
		if overlaps(app.TenantID, app.Name, app.CreatedAt) {
			return true
		}
	}
	for _, other := range retired {
		if other.ResourceKind == store.ResourceKindService && other.ResourceID != r.ResourceID &&
			other.RetiredAt.After(r.RetiredAt) && overlaps(other.WorkspaceID, other.Name, other.CreatedAt) {
			return true
		}
	}
	return false
}

func (s *Service) reconcileSourceInventory(ctx context.Context, apps []store.App, datastores []datastoreEntry, through time.Time) {
	active := make([]store.UsageResourceRef, 0, len(apps)+len(datastores))
	for _, app := range apps {
		active = append(active, store.UsageResourceRef{ResourceKind: store.ResourceKindService, ServiceID: app.ID})
	}
	for _, ds := range datastores {
		active = append(active, store.UsageResourceRef{ResourceKind: ds.Kind, ServiceID: ds.ID})
	}
	if err := s.Store.ReconcileUsageSourceStreams(ctx, active, through); err != nil {
		log.Printf("usage: reconcile source inventory through %s: %v", through.Format(time.RFC3339), err)
	}
}

// catchUpAppThrough advances each App meter independently through last. Each
// meter processes oldest-first and stops at its first unavailable source or
// failed store write, preserving a contiguous cursor without blocking healthy
// meters. The next hourly pass retries the failed window (restart not needed).
func (s *Service) catchUpAppThrough(ctx context.Context, app store.App, last time.Time) {
	var wg sync.WaitGroup
	for _, kind := range store.AppMeterKinds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.catchUpAppMeterThrough(ctx, app, kind, last)
		}()
	}
	wg.Wait()
}

func (s *Service) catchUpAppMeterThrough(ctx context.Context, app store.App, kind string, last time.Time) {
	s.catchUpAppMeter(ctx, app, kind, last.Add(time.Hour-catchupLimit), last)
}

// catchUpAppMeter meters app's kind from its cursor (no earlier than floor or
// the App's creation hour) through last.
func (s *Service) catchUpAppMeter(ctx context.Context, app store.App, kind string, floor, last time.Time) {
	latest, err := s.Store.LatestUsageWindow(ctx, store.ResourceKindService, app.ID, kind)
	if err != nil {
		s.untraced(fmt.Sprintf("catch-up: latest %s window for %s", kind, app.ID), err)
		return
	}
	// A cron job writes instance_seconds before pricing.Default.CronBilledFrom()
	// and cron_instance_seconds from it (w4/m715). Advancing from the later of
	// both cursors keeps the 48-hour catch-up loop from revisiting pre-cutover
	// hours or double-counting across the cutover boundary.
	if kind == store.UsageKindInstanceSeconds && app.Type == appv1alpha1.TypeCronJob {
		latestCron, err := s.Store.LatestUsageWindow(ctx, store.ResourceKindService, app.ID, store.UsageKindCronInstanceSeconds)
		if err != nil {
			s.untraced(fmt.Sprintf("catch-up: latest %s window for %s", store.UsageKindCronInstanceSeconds, app.ID), err)
			return
		}
		if latestCron.After(latest) {
			latest = latestCron
		}
	}
	if created := app.CreatedAt.UTC().Truncate(time.Hour); !created.IsZero() && created.After(floor) {
		floor = created
	}
	start := latest.UTC().Truncate(time.Hour)
	initializing := start.IsZero() || start.Before(floor)
	if initializing {
		start = floor
	} else {
		start = start.Add(time.Hour)
	}
	if kind == store.UsageKindEgressBytes && app.Egress == nil && !start.After(last) {
		// One resolution serves every window of the pass, and recording it lets
		// a deletion before the next pass still be metered (w6/m333). Metering
		// does not depend on the record, so a failed write only logs.
		if identity, ok := s.appEgressIdentity(ctx, app); ok {
			app.Egress = &identity
			if err := s.Store.RecordAppEgressIdentity(ctx, app.ID, identity); err != nil {
				log.Printf("usage: egress_bytes record identity for %s: %v", app.ID, err)
			}
		}
	}
	for window := start; !window.After(last); window = window.Add(time.Hour) {
		result := s.processAppMeterWindowResult(ctx, app, kind, window)
		if result == appMeterWindowSuccess {
			initializing = false
			continue
		}
		// A newly introduced egress composition has no meaningful cursor before
		// all of its sources exist. Probe forward through source-unavailable
		// history until the first measurable hour establishes the evidence
		// origin. Once any row exists, every later failure still stops the cursor
		// and is retried before a newer window. Store failures are never skipped.
		if kind == store.UsageKindEgressBytes && initializing && result == appMeterWindowSourceUnavailable {
			continue
		}
		return
	}
}

type appMeterWindowResult uint8

const (
	appMeterWindowSuccess appMeterWindowResult = iota
	appMeterWindowSourceUnavailable
	appMeterWindowStoreFailure
)

// processAppMeterWindowResult persists a successful measurement even when it
// is zero. Zero is real coverage evidence; source unavailability is represented
// by no row so the per-meter cursor retries the window later.
func (s *Service) processAppMeterWindowResult(ctx context.Context, app store.App, kind string, window time.Time) appMeterWindowResult {
	end := window.Add(time.Hour)
	var quantity int64
	var ok bool
	var health []store.UsageSourceObservation
	expectedFrom := usageExpectedFrom(app.CreatedAt)
	rowKind := kind
	tier := ""
	switch kind {
	case store.UsageKindInstanceSeconds:
		// The pods are named after the App's Kubernetes object, NOT after
		// store.App.Name (the workspace-scoped public service name) — w6/m110
		// Defect A: passing the store name built a matcher that hit zero pods for
		// every App at every name length, so App compute was metered as a healthy
		// zero for the meter's whole life while Postgres/Key Value (which pass a
		// real CR name) billed correctly. Resolving the CR also supplies the
		// per-tenant namespace its pods actually live in under ADR043; the shared
		// namespace holds none of them after the migration.
		cr, resolved := s.resolveAppCR(ctx, app, store.UsageKindInstanceSeconds)
		tier = meteredTier(app, cr)
		if isCronApp(app, cr) {
			if pricing.Default.CronBilledAt(window) {
				rowKind = store.UsageKindCronInstanceSeconds
				if cutover := pricing.Default.CronBilledFrom(); expectedFrom.Before(cutover) {
					expectedFrom = cutover
				}
			}
			if app.Retired {
				// Its CR can outlive its row and still show a run in flight,
				// which would count to the hour's end, past the deletion. The
				// runs its deletion kept end with it (w4/870).
				cr = nil
			}
			quantity, ok = s.queryCronRunSeconds(ctx, app.ID, cr, window, end)
			health = oneSourceHealth(store.UsageSourceInstance, ok, expectedFrom)
			break
		}
		if crName, namespace, identified := s.appPodIdentity(app, cr); identified {
			quantity, ok = s.queryInstanceSeconds(ctx, crName, namespace, window, end)
		}
		health = oneSourceHealth(store.UsageSourceInstance, ok, expectedFrom)
		// A zero from an App that is supposed to be running is not coverage
		// evidence, it is a selector that found nothing — the exact signal that
		// stayed silent for the life of this meter. Keep the row so the cursor
		// still advances (a genuinely-down App must not stall the meter forever),
		// but stop the health record from asserting the zero is sound.
		if ok && quantity == 0 && resolved && expectsRunningPods(cr, window) {
			health = degradeSourceHealth(health)
		}
	case store.UsageKindEgressBytes:
		var err error
		quantity, health, ok, err = s.queryEgressBytesEvidence(ctx, app, window, end)
		if err != nil {
			s.untraced("egress_bytes", err)
			return appMeterWindowStoreFailure
		}
		for i := range health {
			health[i].ExpectedFrom = expectedFrom
		}
	case store.UsageKindBuildSeconds:
		// Same identity defect as instance_seconds above: the operator labels
		// the build and pre-deploy runs with the App CR's name, never the store
		// name (queryBuildSeconds).
		cr, _ := s.resolveAppCR(ctx, app, store.UsageKindBuildSeconds)
		if crName, namespace, identified := s.appPodIdentity(app, cr); identified {
			var exempt map[string]bool
			if exempt, ok = s.platformRebuildRevisions(ctx, app.ID); ok {
				quantity, ok = s.queryBuildSeconds(ctx, crName, namespace, window, end, exempt)
			}
		}
		health = oneSourceHealth(store.UsageSourceBuild, ok, expectedFrom)
	default:
		log.Printf("usage: unknown App meter %q for %s", kind, app.ID)
		return appMeterWindowSourceUnavailable
	}
	if !ok {
		s.recordSourceHealth(ctx, app.TenantID, store.ResourceKindService, app.ID, rowKind, window, health)
		return appMeterWindowSourceUnavailable
	}
	row := store.HourlyRow{
		WorkspaceID:  app.TenantID,
		ServiceID:    app.ID,
		ResourceKind: store.ResourceKindService,
		Kind:         rowKind,
		Tier:         tier,
		WindowStart:  window,
		Quantity:     quantity,
		SourceHealth: health,
	}
	rows := []store.HourlyRow{row}
	if kind == store.UsageKindInstanceSeconds {
		// Render bills each one-off job at its own plan. The cursor and
		// source health are shared across tiers, so write health once and
		// commit every tier together, including a zero on the base plan.
		jobs, err := s.queryJobSeconds(ctx, app, window, end)
		if err != nil {
			s.untraced(fmt.Sprintf("%s one-off jobs of %s", rowKind, app.ID), err)
			return appMeterWindowStoreFailure
		}
		rows[0].Quantity += jobs[tier]
		delete(jobs, tier)
		row.SourceHealth = nil
		for _, jobTier := range slices.Sorted(maps.Keys(jobs)) {
			row.Tier, row.Quantity = jobTier, jobs[jobTier]
			rows = append(rows, row)
		}
	}
	if err := s.Store.UpsertUsageRows(ctx, rows); err != nil {
		s.untraced(fmt.Sprintf("upsert %s %s", rowKind, app.ID), err)
		return appMeterWindowStoreFailure
	}
	return appMeterWindowSuccess
}

// meteredTier is the plan an App's instance_seconds bill at: the plan its
// instances run (status.servedTier, which the operator records from the
// template it rolled), not the one saved for the next deploy. Render's plan
// "does not change until the first successful deploy after you update it"
// (render.com/docs/compute-plans), and a REST or MCP plan change waits for
// that deploy (w6/m609). It falls back to the control-plane row's plan when the
// CR is unreadable or no template has been rolled for it. A whole hour bills
// at one plan, as before.
func meteredTier(app store.App, cr *appv1alpha1.App) string {
	if cr != nil && cr.Status.ServedTier != "" {
		return cr.Status.ServedTier
	}
	return app.Tier
}

func usageExpectedFrom(created time.Time) time.Time {
	if created.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return created.UTC().Truncate(time.Hour)
}

func oneSourceHealth(source string, healthy bool, expectedFrom time.Time) []store.UsageSourceObservation {
	state := store.UsageSourceHealthy
	if !healthy {
		state = store.UsageSourceUnavailable
	}
	return []store.UsageSourceObservation{{Source: source, State: state, ExpectedFrom: expectedFrom}}
}

func (s *Service) recordSourceHealth(ctx context.Context, workspaceID, resourceKind, serviceID, kind string, window time.Time, observations []store.UsageSourceObservation) {
	records := make([]store.UsageSourceRecord, 0, len(observations))
	for _, observation := range observations {
		records = append(records, store.UsageSourceRecord{
			WorkspaceID: workspaceID, ResourceKind: resourceKind, ServiceID: serviceID,
			Kind: kind, WindowStart: window, UsageSourceObservation: observation,
		})
	}
	if err := s.Store.RecordUsageSourceHealth(ctx, records); err != nil {
		s.untraced(fmt.Sprintf("record %s source health for %s", kind, serviceID), err)
	}
}

// --- t002: Prometheus rollup queries ---

// queryInstanceSeconds returns the app's pods' running seconds in [start, end),
// summed per pod (instanceSecondsQuery), using cAdvisor's
// container_memory_working_set_bytes as a presence signal (the same matcher as
// the metrics feature's instance-count query — egressquery.PodNameMatcher is
// shared with metrics/source.go precisely so a service can never be charged for
// pods its Metrics page does not chart, or the reverse).
//
// crName is the App's Kubernetes object name (store.App.AppObjectName), which
// is what its ReplicaSet pods are named after — not the workspace-scoped
// store.App.Name.
func (s *Service) queryInstanceSeconds(ctx context.Context, crName, namespace string, start, end time.Time) (int64, bool) {
	return s.queryInstanceSecondsByMatcher(
		ctx, egressquery.PodNameMatcher(namespace, crName), start, end, crName)
}

// queryInstanceSecondsStateful returns instance-seconds for a StatefulSet-style
// workload (CNPG Cluster pods <dbName>-1, <dbName>-2 or Valkey StatefulSet pods
// <kvName>-0). The pod pattern is <name>-[0-9]+ (ordinal suffix), distinct from
// App ReplicaSet pods which use two random-char segments.
//
// Every instance pod counts, so a high-availability Postgres (primary +
// standby, <name>-1 and <name>-2) meters two instances — Render bills the
// standby like the primary ("billed accordingly", w2/m171) — and each read
// replica, a CNPG cluster of its own (<name>-r-<hash>-1, w6/m467), one more,
// as Render bills each replica like its primary.
func (s *Service) queryInstanceSecondsStateful(ctx context.Context, ds datastoreEntry, start, end time.Time) (int64, bool) {
	return s.queryInstanceSecondsByMatcher(ctx, statefulInstanceMatchers(ds.Namespace, ds.Name, ds.Kind), start, end, ds.Name)
}

func statefulInstanceMatchers(namespace, name, kind string) string {
	return fmt.Sprintf(`namespace=%q,pod=~"%s-[0-9]+",container!=""`, namespace, datastoreClusters(name, kind))
}

// datastoreClusters is a regexp for the workloads whose numbered Pods and
// PVCs are a datastore's instances: every CNPG cluster of a Postgres, its
// primary's and each read replica's, or a Key Value's StatefulSet.
func datastoreClusters(name, kind string) string {
	if kind == store.ResourceKindPostgres {
		return appv1alpha1.DatabaseClustersPattern(name)
	}
	return egressquery.RegexEscape(name)
}

const bytesPerDecimalGB = 1_000_000_000

// queryStorageGBSeconds returns average used PVC bytes over [start,end),
// converted to decimal GB and multiplied by window seconds. kubelet volume
// stats are already scraped cluster-wide for datastore metrics. CNPG PVCs are
// named <cluster>-<ordinal>, for the primary's cluster and each read
// replica's own; Valkey's volumeClaimTemplate produces data-<name>-<ordinal>.
// The sum includes every CNPG instance and replica PVC.
//
// The bool distinguishes a successful zero (persist it) from an unavailable
// Prometheus query (leave the row absent so catch-up can retry).
func (s *Service) queryStorageGBSeconds(ctx context.Context, ds datastoreEntry, start, end time.Time) (int64, bool) {
	if s.PromBase == "" {
		return 0, false
	}
	pattern := fmt.Sprintf(`^%s-[0-9]+$`, datastoreClusters(ds.Name, ds.Kind))
	if ds.Kind == store.ResourceKindKeyValue {
		pattern = fmt.Sprintf(`^data-%s-[0-9]+$`, egressquery.RegexEscape(ds.Name))
	}
	windowSecs := int64(end.Sub(start) / time.Second)
	q := fmt.Sprintf(
		`sum(avg_over_time(kubelet_volume_stats_used_bytes{namespace=%q,persistentvolumeclaim=~%q}[%ds]))`,
		ds.Namespace, pattern, windowSecs)
	usedBytes, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, q, end)
	if err != nil {
		log.Printf("usage: storage_gb_seconds for %s: %v", ds.Name, err)
		return 0, false
	}
	if usedBytes < 0 {
		usedBytes = 0
	}
	return int64(math.Round(usedBytes * float64(windowSecs) / bytesPerDecimalGB)), true
}

// capacitySampleStepSeconds is the resolution storage capacity is measured at:
// the kube-state-metrics scrape interval (deploy/gitops/base/prometheus.yaml),
// so a volume created, resized or deleted mid-hour is billed from or until the
// minute it changed.
const capacitySampleStepSeconds = 60

// capacityJob is the Prometheus job that exports each volume claim's requested
// size (kube-state-metrics' kube_persistentvolumeclaim_resource_requests_storage_bytes).
const capacityJob = "kube-state-metrics"

// queryStorageCapacityGBSeconds returns a Postgres's provisioned storage
// capacity over [start,end) in the product's GB × seconds (w4/m713): each of
// its volume claims' requested bytes ÷ 2^30 (the operator requests
// "<storageGB>Gi", so a 10 GB database is 10, not the 10.74 decimal GB of its
// claim), at every capacitySampleStepSeconds step the claim existed, summed
// over the primary's and each read replica's CNPG cluster and every instance
// in them. A 10 GB database held the whole hour reads 36,000; an HA pair
// twice that. It reads the claim's request, which a manual increase or disk
// autoscaling raises, never the volume's filesystem capacity
// (kubelet_volume_stats_capacity_bytes), which on Hetzner has a 10 GiB floor
// (metrics/datastore.go). Prometheus keeps the series' history, so a catch-up
// bills a resize from the hour it happened.
//
// complete is false when the exporter was not up at every step, so the reading
// may undercount and is kept degraded. ok is false when the exporter reported
// at no step (or Prometheus is unavailable): no row, and catch-up retries.
func (s *Service) queryStorageCapacityGBSeconds(ctx context.Context, ds datastoreEntry, start, end time.Time) (gbSeconds int64, complete, ok bool) {
	if s.PromBase == "" {
		return 0, false, false
	}
	windowSecs := int64(end.Sub(start) / time.Second)
	steps := windowSecs / capacitySampleStepSeconds
	// [windowSecs-1 : step]: the window's own steps, (start, end], as
	// instanceSecondsQuery counts them, so consecutive hours share none.
	upSteps, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, fmt.Sprintf(
		`count_over_time((max(up{job=%q}) == 1)[%ds:%ds])`, capacityJob, windowSecs-1, capacitySampleStepSeconds), end)
	if err != nil {
		log.Printf("usage: %s exporter for %s: %v", store.UsageKindStorageCapacityGBSeconds, ds.Name, err)
		return 0, false, false
	}
	if upSteps <= 0 {
		return 0, false, false
	}
	byteSteps, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, fmt.Sprintf(
		`sum(sum_over_time((max by (persistentvolumeclaim) (kube_persistentvolumeclaim_resource_requests_storage_bytes{job=%q,namespace=%q,persistentvolumeclaim=~%q}))[%ds:%ds]))`,
		capacityJob, ds.Namespace, fmt.Sprintf(`^%s-[0-9]+$`, datastoreClusters(ds.Name, ds.Kind)),
		windowSecs-1, capacitySampleStepSeconds), end)
	if err != nil {
		log.Printf("usage: %s for %s: %v", store.UsageKindStorageCapacityGBSeconds, ds.Name, err)
		return 0, false, false
	}
	// The product's GB is a GiB: a database's storageGB is provisioned as
	// that many GiB.
	return int64(math.Round(byteSteps * capacitySampleStepSeconds / pricing.BytesPerGiB)), int64(upSteps) >= steps, true
}

// instanceSampleStepSeconds is the resolution instance-seconds are measured
// at: the kubernetes-cadvisor scrape interval (deploy/gitops/base/prometheus.yaml).
// Each pod is credited one step per evaluation point it reported near, so a
// pod's metered time is its lifetime in the window to within four steps.
const instanceSampleStepSeconds = 15

// instanceLivenessSeconds is how recently a pod must have reported for a step
// to count it. cAdvisor samples carry their own timestamps, so no staleness
// marker ends a deleted pod's series (w4/m110): a bare instant selector at each
// step would carry its last sample forward for Prometheus's 5-minute lookback
// and bill every terminated pod ~285 s more than it ran. The samples are also
// stamped at kubelet housekeeping (10 s, jittered up to 2x), so stored samples
// sit up to ~45 s apart even with every scrape landing: production measured a
// 44.3 s maximum over 53,039 live gaps (w5/m111, 2026-10-27), which broke the
// earlier 44 s bound. Four scrape intervals cover it with margin, and one
// second short keeps the bound off the 15 s grid, so Prometheus 2.x's closed
// range and 3.x's left-open range agree. A terminated pod is credited the three
// or four steps that fall within the bound of its last sample: three when that
// sample sits on the step grid, nearly always four when it does not, as in
// production, where pods that started and ended inside one hour metered 52 to
// 60 s past the span of their samples (w4/m173, ADR023 § Instance running time).
// It is deliberately tighter than the Metrics page's 90 s instanceLivenessSeconds
// (metrics/source.go): a chart wants continuity across scrape gaps, a meter
// wants a terminated pod counted for at most 59 s past its last sample.
const instanceLivenessSeconds = 4*instanceSampleStepSeconds - 1

// instanceSecondsQuery is the running-time measure (w4/m173): per POD — the
// max by (pod) collapses a pod's containers (an App's one, Valkey's server +
// exporter sidecar, CNPG's instance, a restarted container's new series) into
// one presence series — count the 15 s steps of the window at which the pod
// reported within instanceLivenessSeconds, sum across pods, and scale by the
// step. A pod alive 5 minutes reads ~300, a full-hour pod 3600, two replicas
// 7200, and a rollout adds only the seconds old and new pods actually co-ran.
//
// The range is one second short of the window: Prometheus 2.x subqueries
// include an aligned left endpoint, so a full [3600s:15s] holds 241 steps and
// would bill a full-hour pod 3615. [3599s:15s] holds exactly the window's 240
// steps, (start, end], so consecutive hours partition with no shared step.
func instanceSecondsQuery(matchers string, windowSecs int64) string {
	return fmt.Sprintf(
		`sum(count_over_time((max by (pod) (count_over_time(container_memory_working_set_bytes{%s}[%ds])))[%ds:%ds]))`,
		matchers, instanceLivenessSeconds, windowSecs-1, instanceSampleStepSeconds)
}

// queryInstanceSecondsByMatcher is the shared cAdvisor instant-query body:
// instanceSecondsQuery evaluated at the window's end. ok is false when
// Prometheus is unavailable.
func (s *Service) queryInstanceSecondsByMatcher(ctx context.Context, matchers string, start, end time.Time, logName string) (int64, bool) {
	if s.PromBase == "" {
		return 0, false
	}
	windowSecs := int64(end.Sub(start) / time.Second)
	steps, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, instanceSecondsQuery(matchers, windowSecs), end)
	if err != nil {
		log.Printf("usage: instance_seconds for %s: %v", logName, err)
		return 0, false
	}
	return int64(math.Round(steps * instanceSampleStepSeconds)), true
}

// resolveAppCR returns the projected App CR for a control-plane row, resolved
// by its unique app-id label across every workspace: per-tenant namespaces
// (ADR043) scatter the CRs across `<ws>` namespaces, so this must list
// cluster-wide, never scoped to a single namespace. kind names the meter for
// the log line. A miss is a source-unavailable signal, never a healthy zero —
// the meter that cannot identify its App has measured nothing, and saying
// otherwise is what let w6/m110's Defect A stay silent.
func (s *Service) resolveAppCR(ctx context.Context, app store.App, kind string) (*appv1alpha1.App, bool) {
	if s.Client == nil {
		return nil, false
	}
	var projected appv1alpha1.AppList
	if err := s.Client.List(ctx, &projected, client.MatchingLabels{store.LabelAppID: app.ID}); err != nil {
		log.Printf("usage: %s resolve App CR for %s: %v", kind, app.ID, err)
		return nil, false
	}
	if len(projected.Items) != 1 {
		log.Printf("usage: %s resolve App CR for %s: found %d projected Apps", kind, app.ID, len(projected.Items))
		return nil, false
	}
	return &projected.Items[0], true
}

// appPodIdentity returns the (object name, namespace) pair that identifies an
// App's pods and build Jobs in the cluster — the App CR's own metadata, which
// is what the operator names every child after. Falls back to the derived
// CRName/AppNamespace when the CR could not be read, so a transient API-server
// failure degrades to the correct-by-construction identity rather than to the
// wrong one; ok is false only when neither is available.
func (s *Service) appPodIdentity(app store.App, cr *appv1alpha1.App) (name, namespace string, ok bool) {
	if cr != nil {
		return cr.Name, cr.Namespace, true
	}
	if app.TenantID == "" || app.Name == "" {
		return "", "", false
	}
	return app.AppObjectName(), s.AppNamespace(app.TenantID), true
}

// expectsRunningPods reports whether an App should have at least one pod alive
// for the window starting at windowStart, so a zero pod-count is evidence of a
// broken read rather than of the App's own state. Suspended and zero-replica
// Apps have none by construction, an honest zero (cron Apps meter run time,
// not pods: queryCronRunSeconds). So is a Free service the operator
// auto-hibernated (or suspended) before the window began: its spec still asks
// for replicas, but it ran no pod. Production degraded every hour of every
// hibernated Free service this way, pinning usage coverage to the month start
// (w4/m139 t002). A park that began inside the window is not exempt: the App
// ran before it, so a zero still means the read found nothing. Nor does an App
// whose first release ended Failed or Canceled without ever serving (no
// ActiveRevision): production degraded every hour of four such Apps this way,
// with no pods behind any of them (w4/496). A first rollout still in progress
// does run pods, so it is not exempt.
func expectsRunningPods(cr *appv1alpha1.App, windowStart time.Time) bool {
	if cr == nil || cr.Spec.Suspended || neverServedTerminal(cr) {
		return false
	}
	if ready := meta.FindStatusCondition(cr.Status.Conditions, appv1alpha1.ConditionReady); ready != nil &&
		ready.Status == metav1.ConditionFalse &&
		(ready.Reason == appv1alpha1.ReasonAutoHibernated || ready.Reason == appv1alpha1.ReasonSuspended) &&
		!ready.LastTransitionTime.Time.After(windowStart) {
		return false
	}
	return cr.Spec.Replicas > 0
}

// isCronApp reports a cron job, from its App CR when it resolved and from the
// control-plane row otherwise.
func isCronApp(app store.App, cr *appv1alpha1.App) bool {
	if cr != nil {
		return cr.Spec.Type == appv1alpha1.TypeCronJob
	}
	return app.Type == appv1alpha1.TypeCronJob
}

// queryCronRunSeconds is a cron job's instance time in [start, end): the
// seconds each run spent actively running its container inside the window, from
// ContainerStartedAt (falling back to StartedAt only for historical pre-w35/m934
// runs) to FinishedAt, as Render bills a cron job per second of active running
// time (w4/691, w35/m934). Runs still waiting for a node or image pull, or
// whose container never started (e.g. ImagePullFailed), bill 0. cAdvisor
// presence cannot measure that: its samples sit up to 45 s apart, so the pod
// meter credits a terminated pod three or four 15 s steps past its last sample,
// which metered every ~50 s run about 95 s. The run facts are the durable record
// (they outlive status.runs' ten entries); status.runs adds a run still in
// flight, counted to the window's end, and a finish the facts have not
// caught up with. A deleted cron job (cr nil) has the runs its deletion kept
// (w4/870). These are the same times GET /v1/cron-jobs/{id}/runs shows.
func (s *Service) queryCronRunSeconds(ctx context.Context, appID string, cr *appv1alpha1.App, start, end time.Time) (int64, bool) {
	recorded, err := s.Store.CronRunsOverlapping(ctx, appID, start, end)
	if err != nil {
		log.Printf("usage: instance_seconds cron runs of %s: %v", appID, err)
		return 0, false
	}
	type span struct{ began, finished time.Time }
	runs := make(map[string]span, len(recorded))
	for _, run := range recorded {
		if run.StartedAt.IsZero() {
			continue
		}
		runs[run.Name] = span{run.StartedAt, run.FinishedAt}
	}
	if cr != nil {
		for _, run := range cr.Status.Runs {
			began, err := time.Parse(time.RFC3339Nano, run.EffectiveStartedAt())
			if err != nil {
				delete(runs, run.Name)
				continue // container has not started (or never started): it has run no time
			}
			finished := end
			if run.FinishedAt != "" {
				if finished, err = time.Parse(time.RFC3339Nano, run.FinishedAt); err != nil {
					continue
				}
			}
			runs[run.Name] = span{began, finished}
		}
	}
	var ran time.Duration
	for _, run := range runs {
		ran += ranWithin(run.began, run.finished, start, end)
	}
	return int64(math.Round(ran.Seconds())), true
}

// jobTier is the compute tier a job's plan names: one of Render's job plan
// ids, or the Render plan name a job on a rung Render lists no job plan for
// keeps (a cron job on Pro Max).
func jobTier(planID string) (string, bool) {
	if tier, _, ok := tiers.JobPlanTier(planID); ok {
		return tier, true
	}
	if t, ok := tiers.Compute.ByRenderPlan(planID); ok {
		return t.ID, true
	}
	return "", false
}

// ranWithin is the part of a run from began to finished inside [start, end).
func ranWithin(began, finished, start, end time.Time) time.Duration {
	if began.Before(start) {
		began = start
	}
	if finished.After(end) {
		finished = end
	}
	if finished.After(began) {
		return finished.Sub(began)
	}
	return 0
}

// queryJobSeconds is the run time of appID's one-off jobs in [start, end),
// by the compute tier of each job's plan: each job from its command's start to
// its end, or to the window's end while it runs (w6/m998). A canceled job ran
// until its cancel; a job that never started ran no time.
func (s *Service) queryJobSeconds(ctx context.Context, app store.App, start, end time.Time) (map[string]int64, error) {
	jobs, err := s.Store.JobsRunningBetween(ctx, app.ID, app.TenantID, start, end)
	if err != nil {
		return nil, err
	}
	ran := map[string]time.Duration{}
	for _, j := range jobs {
		if j.StartedAt == nil {
			continue
		}
		tier, ok := jobTier(j.PlanID)
		if !ok {
			log.Printf("usage: one-off job %s of %s has plan %q, which names no tier; not metered", j.ID, app.ID, j.PlanID)
			continue
		}
		// Removal can precede its final write. Recovery keeps the first
		// request's cutoff unless the run completed independently.
		finished := cmp.Or(j.FinishedAt, j.CancelRequestedAt, &end)
		ran[tier] += ranWithin(*j.StartedAt, *finished, start, end)
	}
	out := make(map[string]int64, len(ran))
	for tier, d := range ran {
		out[tier] = int64(math.Round(d.Seconds()))
	}
	return out, nil
}

// neverServedTerminal reports an App whose first release ended Failed or
// Canceled before anything served.
func neverServedTerminal(cr *appv1alpha1.App) bool {
	return cr.Status.ActiveRevision == "" &&
		(cr.Status.Phase == appv1alpha1.PhaseFailed || cr.Status.Phase == appv1alpha1.PhaseCanceled)
}

// degradeSourceHealth downgrades every healthy observation to "degraded",
// leaving unavailable ones alone: the read succeeded, so it is not missing —
// it is just not to be trusted as a measurement. "degraded" already flows into
// UsageCoverage.DegradedSources and clears Complete (store/usage.go), which is
// the signal that would have surfaced Defect A on day one.
func degradeSourceHealth(health []store.UsageSourceObservation) []store.UsageSourceObservation {
	out := make([]store.UsageSourceObservation, len(health))
	copy(out, health)
	for i := range out {
		if out[i].State == store.UsageSourceHealthy {
			out[i].State = store.UsageSourceDegraded
		}
	}
	return out
}

// queryEgressBytesEvidence composes the applicable App sources atomically:
// exact-router HTTP responses, downstream WebSocket frames, and App-pod direct
// public L3 bytes, with each source's observation. Static sites have no tenant
// pod, so direct is explicit N/A. A failed required source or health signal
// rejects the whole sum.
func (s *Service) queryEgressBytesEvidence(ctx context.Context, app store.App, start, end time.Time) (int64, []store.UsageSourceObservation, bool, error) {
	identity, ok := s.appEgressIdentity(ctx, app)
	if !ok {
		return 0, unavailableAppEgressSources(false), false, nil
	}
	routers, err := egressquery.RoutersSince(ctx, s.Store, app.ID, identity.Routers, start)
	if err != nil {
		// A database failure is retryable even during cursor initialization,
		// unlike older hours before the Prometheus sources existed.
		return 0, nil, false, err
	}
	specs := egressquery.App(app.ID, routers, identity.Direct)
	if len(specs) == 0 {
		// A private/no-router static site has explicit healthy zero egress; it is
		// not missing evidence merely because no public counter applies.
		return 0, []store.UsageSourceObservation{{Source: store.UsageSourceHTTP, State: store.UsageSourceHealthy}}, true, nil
	}
	if s.PromBase == "" {
		observations := make([]store.UsageSourceObservation, 0, len(specs))
		for _, spec := range specs {
			observations = append(observations, store.UsageSourceObservation{Source: string(spec.Source), State: store.UsageSourceUnavailable})
		}
		return 0, observations, false, nil
	}
	quantity, observations, ok := s.queryEgressSourcesEvidence(ctx, app.ID, specs, start, end)
	return quantity, observations, ok, nil
}

// appEgressIdentity is the router names and direct flag app's egress is read
// by: the one app carries (resolved for this pass, or a deleted App's recorded
// one), else resolved from its CR and Ingresses.
func (s *Service) appEgressIdentity(ctx context.Context, app store.App) (store.EgressIdentity, bool) {
	if app.Egress != nil {
		return *app.Egress, true
	}
	cr, found := s.resolveAppCR(ctx, app, store.UsageKindEgressBytes)
	if !found {
		return store.EgressIdentity{}, false
	}
	routers, err := s.TraefikRouterNames(ctx, cr)
	if err != nil {
		log.Printf("usage: egress_bytes resolve routers for %s: %v", app.ID, err)
		return store.EgressIdentity{}, false
	}
	return store.EgressIdentity{Routers: routers, Direct: cr.Spec.Type != appv1alpha1.TypeStaticSite}, true
}

func unavailableAppEgressSources(direct bool) []store.UsageSourceObservation {
	out := []store.UsageSourceObservation{{Source: store.UsageSourceHTTP, State: store.UsageSourceUnavailable}}
	if direct {
		out = append(out,
			store.UsageSourceObservation{Source: store.UsageSourceWebSocket, State: store.UsageSourceUnavailable},
			store.UsageSourceObservation{Source: store.UsageSourceDirect, State: store.UsageSourceUnavailable})
	}
	return out
}

func (s *Service) queryDatastoreEgressBytesEvidence(ctx context.Context, ds datastoreEntry, start, end time.Time) (int64, []store.UsageSourceObservation, bool) {
	source := store.UsageSourcePostgres
	if ds.Kind == store.ResourceKindKeyValue {
		source = store.UsageSourceKeyValue
	}
	if !ds.Public {
		return 0, []store.UsageSourceObservation{{Source: source, State: store.UsageSourceHealthy}}, true
	}
	return s.queryEgressSourcesEvidence(ctx, ds.ID, egressquery.Datastore(ds.ID, ds.Kind, true), start, end)
}

// queryEgressSourcesEvidence sums the hour's egress across sources with PER-SOURCE
// health gating (w1/m51, ADR023 § Observability reads vs billing reads): a
// source failing its health product is SKIPPED for this hour (undercount,
// never invent — its increase() could be reset-inflated), while the healthy
// sources still record. Only a transport failure defers the hour: a past
// hour's samples never improve, so deferring on a health term was equivalent
// to never recording (prod evidence: zero egress_bytes rows for all of July
// 2026 under the old any-source-defers rule, w1/034). All sources skipped
// still records a successful zero — the gap-free cursor advances.
func (s *Service) queryEgressSourcesEvidence(ctx context.Context, resourceID string, specs []egressquery.Spec, start, end time.Time) (int64, []store.UsageSourceObservation, bool) {
	if len(specs) == 0 {
		return 0, nil, true
	}
	seconds := int64(end.Sub(start) / time.Second)
	type result struct {
		source  egressquery.Source
		value   float64
		skipped bool
		err     error
	}
	results := make(chan result, len(specs))
	for _, spec := range specs {
		go func() {
			health, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, egressquery.Health(spec, seconds), end)
			if err != nil {
				results <- result{source: spec.Source, err: err}
				return
			}
			if health < 1 {
				results <- result{source: spec.Source, skipped: true}
				return
			}
			value, err := egressquery.Instant(ctx, s.promHTTP, s.PromBase, egressquery.Billed(spec, seconds), end)
			results <- result{source: spec.Source, value: value, err: err}
		}()
	}
	var total float64
	deferred := false
	observations := make([]store.UsageSourceObservation, 0, len(specs))
	for range specs {
		result := <-results
		state := store.UsageSourceHealthy
		switch {
		case result.err != nil:
			log.Printf("usage: egress_bytes source %s for %s: %v (hour deferred)", result.source, resourceID, result.err)
			deferred = true
			state = store.UsageSourceUnavailable
		case result.skipped:
			log.Printf("usage: egress_bytes source %s for %s unhealthy in [%s, %s): skipped this hour", result.source, resourceID, start.Format(time.RFC3339), end.Format(time.RFC3339))
			state = store.UsageSourceDegraded
		default:
			total += result.value
		}
		observations = append(observations, store.UsageSourceObservation{Source: string(result.source), State: state})
	}
	sort.Slice(observations, func(i, j int) bool { return observations[i].Source < observations[j].Source })
	if deferred {
		return 0, observations, false
	}
	return int64(math.Round(total)), observations, true
}

// --- t004: build-Job duration metering ---

// platformRebuildRevisions is appID's set of platform-opened build revisions
// (w1/m184), read through an optional store capability: a store without it
// (tests, CR-only mode) exempts nothing. A failed read is an unavailable
// source, so the window is retried rather than billed for the platform.
func (s *Service) platformRebuildRevisions(ctx context.Context, appID string) (map[string]bool, bool) {
	src, has := s.Store.(interface {
		PlatformRebuildRevisions(ctx context.Context, appID string) (map[string]bool, error)
	})
	if !has {
		return nil, true
	}
	revisions, err := src.PlatformRebuildRevisions(ctx, appID)
	if err != nil {
		log.Printf("usage: build_seconds platform rebuilds for %s: %v", appID, err)
		return nil, false
	}
	return revisions, true
}

// catchUpDisksThrough meters provisioned disk capacity for every closed hour
// window from the meter's cursor through `through` (docs/ADR082-persistent-disks.md D9).
//
// Unlike the Prometheus meters, this one is computed for every service at once
// rather than service by service: the size periods it integrates already carry
// each disk's whole lifetime, so one query per window covers live disks,
// disks deleted mid-window, and disks grown mid-window alike — including a
// disk whose service has since been suspended, which still owes for the
// volume it is holding.
//
// Because the arithmetic is over committed rows, re-running a window is
// idempotent and a restart backfills losslessly (bounded by catchupLimit, the
// same horizon inside which usage_hourly stays rewritable).
//
// A pass starts after the newest disk row, or at the disk source's oldest
// hole when that is older: one disk's window missing behind a newer metered
// one is otherwise never revisited, and is skipped for good once it leaves
// the catch-up window (w5/194). It re-meters forward from the hole, in order,
// so each window's idle close sees the streams as that window left them.
func (s *Service) catchUpDisksThrough(ctx context.Context, through time.Time) {
	if s.Store == nil {
		return
	}
	through = through.UTC().Truncate(time.Hour)
	floor := through.Add(-catchupLimit)
	// With no disk row yet, start at the catch-up floor, not the latest hour:
	// a meter that has never written (0167's missing 'disk' source failed every
	// window) then backfills what the horizon still allows.
	window := floor
	if cursor, ok, err := s.Store.LatestDiskUsageWindow(ctx); err != nil {
		log.Printf("usage: disk meter cursor: %v", err)
		return
	} else if ok {
		window = cursor.UTC().Truncate(time.Hour).Add(time.Hour)
	}
	// The hole is the hour the unmetered-hour gauge pages on. A failed read
	// still meters from the cursor, so new hours keep billing.
	if holes, err := s.oldestFillableHoles(ctx, through.Add(time.Hour)); err != nil {
		log.Printf("usage: disk meter holes: %v", err)
	} else if hole, ok := holes[store.UsageSourceDisk]; ok && hole.Before(window) {
		window = hole
	}
	if window.Before(floor) {
		window = floor
	}
	for ; !window.After(through); window = window.Add(time.Hour) {
		if err := s.meterDiskWindow(ctx, window); err != nil {
			// Stop at the first failure so the gap is retried oldest-first on
			// the next tick rather than leaving a hole behind a newer row; a
			// window commits whole or not at all (w6/132).
			log.Printf("usage: disk meter window %s: %v", window.Format(time.RFC3339), err)
			return
		}
	}
}

// meterDiskWindow writes one row per service with a disk in window, and ends
// the disk stream of every service without one (w4/575), as one store write.
func (s *Service) meterDiskWindow(ctx context.Context, window time.Time) error {
	usage, err := s.Store.DiskUsageForWindow(ctx, window, window.Add(time.Hour))
	if err != nil {
		return err
	}
	rows := make([]store.HourlyRow, 0, len(usage))
	for _, row := range usage {
		if row.GBSeconds <= 0 {
			continue
		}
		rows = append(rows, store.HourlyRow{
			WorkspaceID:  row.TenantID,
			ResourceKind: store.ResourceKindService,
			ServiceID:    row.AppID,
			Kind:         store.UsageKindDiskGBSeconds,
			// Disks price at one flat rate per GB regardless of the service's
			// plan, so the tier dimension stays empty rather than carrying a
			// value nothing prices on.
			Tier:        "",
			WindowStart: window,
			Quantity:    row.GBSeconds,
			// The evidence is a committed control-plane row, so this source is
			// healthy by construction — there is no upstream that could be down.
			SourceHealth: []store.UsageSourceObservation{{
				Source: store.UsageSourceDisk,
				State:  store.UsageSourceHealthy,
			}},
		})
	}
	return s.Store.UpsertUsageWindow(ctx, store.UsageKindDiskGBSeconds, store.UsageSourceDisk, window, rows)
}

// includedUsage sums the period's kind against what the plan includes, in
// units of per meter units.
func includedUsage(rows []store.UsageSummaryRow, kind string, included pricing.Included, per float64) IncludedUsage {
	var total int64
	for _, r := range rows {
		if r.Kind == kind {
			total += r.Total
		}
	}
	return IncludedUsage{Used: float64(total) / per, Included: float64(included[kind]) / per}
}

// freeInstanceHours sums the Free service run-seconds in rows against the
// allowance, the same measure the freehours sweeper enforces: a free cron job
// meters into cron_instance_seconds from pricing.Default.CronBilledFrom
// (w4/m715), so both run-time kinds count, once each.
func (s *Service) freeInstanceHours(rows []store.UsageSummaryRow) FreeInstanceHours {
	included := s.FreeInstanceHours
	if included <= 0 {
		included = DefaultFreeInstanceHours
	}
	var seconds int64
	for _, r := range rows {
		if (r.Kind == store.UsageKindInstanceSeconds || r.Kind == store.UsageKindCronInstanceSeconds) &&
			r.Tier == "free" && store.NormalizeResourceKind(r.ResourceKind) == store.ResourceKindService {
			seconds += r.Total
		}
	}
	return FreeInstanceHours{Used: float64(seconds) / 3600, Included: included}
}
