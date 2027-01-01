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

package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// memStore is the in-memory Store used by the API and reconciler tests. It
// mirrors PGStore's classification behavior (conflicts, missing FKs) so
// handler status codes can be asserted without a database.
type memStore struct {
	mu      sync.Mutex
	tenants map[string]Tenant
	apps    map[string]App
	// slugs mirrors service_slugs: every slug CreateApp minted, spanning every
	// tenant and never released when its service is deleted (migration 0278).
	slugs   map[string]bool
	domains map[string]Domain
	disks   map[string]Disk
	// Tenancy mapping keys (mirrors 0002_workspaces + owner_identity_id):
	// members maps a (tenant, subject) tenant_members row to its role — subject
	// covers both Kratos identity ids and Hydra client ids, so one map serves
	// TenantForIdentity/AddMember/BindClient/UnbindClient alike; ownerOf maps an
	// identity to the tenant it auto-minted (the race-safety gate).
	members          map[memberKey]string // (tenant, subject) -> role
	ownerOf          map[string]string    // identityID -> tenantID
	usage            map[usageKey]HourlyRow
	monthly          map[monthKey]monthlyRow
	deploys          map[string]Deploy
	stallReadAt      map[string]time.Time // deploys.stall_read_at, by deploy id
	eventFacts       map[string]ServiceEventFact
	eventCheckpoints map[string]ObservedServiceState
	// eventChangedAt mirrors service_event_checkpoints.updated_at: the last
	// unsuppressed pass that changed the checkpoint, not merely the last pass.
	eventChangedAt map[string]time.Time
	// suspensionChanges mirrors service_suspension_changes: the logged Suspends and
	// Resumes no pass has replayed yet, oldest first.
	suspensionChanges map[string][]suspensionChange
	suspensionSeq     int64
	// Managed-datastore observation mirror (w3/m82), keyed on the dpg-/red-
	// resource id exactly as the Postgres tables are.
	datastoreFacts       map[string]DatastoreEventFact
	datastoreCheckpoints map[string]ObservedDatastoreState
	datastoreExtras      map[string]datastoreCheckpointExtras
	billingExcluded      map[string]bool       // tenantID -> excluded (ADR040 §7)
	fanouts              map[string]*memFanout // deploy id -> BuildFanoutLedger state
	// tombstones mirrors projection_tombstones (migration 0364): the kind/id
	// of every apps and tenants row deleted, which the prunes require.
	tombstones map[string]bool
}

// memberKey is the composite key of a tenant_members row.
type memberKey struct{ tenant, subject string }

func newMemStore() *memStore {
	return &memStore{
		tenants:           map[string]Tenant{},
		apps:              map[string]App{},
		slugs:             map[string]bool{},
		domains:           map[string]Domain{},
		disks:             map[string]Disk{},
		members:           map[memberKey]string{},
		ownerOf:           map[string]string{},
		usage:             map[usageKey]HourlyRow{},
		monthly:           map[monthKey]monthlyRow{},
		deploys:           map[string]Deploy{},
		stallReadAt:       map[string]time.Time{},
		eventFacts:        map[string]ServiceEventFact{},
		eventCheckpoints:  map[string]ObservedServiceState{},
		eventChangedAt:    map[string]time.Time{},
		suspensionChanges: map[string][]suspensionChange{},

		datastoreFacts:       map[string]DatastoreEventFact{},
		datastoreCheckpoints: map[string]ObservedDatastoreState{},
		datastoreExtras:      map[string]datastoreCheckpointExtras{},
		billingExcluded:      map[string]bool{},
		tombstones:           map[string]bool{},
	}
}

func (m *memStore) CreateTenant(_ context.Context, name, plan string) (Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tenants {
		if t.Name == name {
			return Tenant{}, fmt.Errorf("tenant: %w", ErrConflict)
		}
	}
	t := Tenant{ID: ids.New(ids.Workspace), Name: name, Plan: plan, CreatedAt: time.Now()}
	m.tenants[t.ID] = t
	return t, nil
}

func (m *memStore) ListTenants(context.Context) ([]Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Tenant, 0, len(m.tenants))
	for _, t := range m.tenants {
		out = append(out, t)
	}
	return out, nil
}

func (m *memStore) GetTenant(_ context.Context, id string) (Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tenants[id]
	if !ok {
		return Tenant{}, fmt.Errorf("workspace: %w", ErrNotFound)
	}
	return t, nil
}

// deleteTenant mirrors DeleteTenant: the tenants row goes, its apps rows go by
// the cascade, and the triggers tombstone every one of them.
func (m *memStore) deleteTenant(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tenants, id)
	m.tombstones[tombstoneWorkspace+"/"+id] = true
	for appID, a := range m.apps {
		if a.TenantID == id {
			delete(m.apps, appID)
			m.tombstones[tombstoneApp+"/"+appID] = true
		}
	}
}

// recordDeletion writes a tombstone the way the triggers do, for an object
// whose row the fake never held (a pre-m39 App, a legacy namespace).
func (m *memStore) recordDeletion(kind, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tombstones[kind+"/"+id] = true
}

func (m *memStore) AppDeletionRecorded(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tombstones[tombstoneApp+"/"+id], nil
}

func (m *memStore) TenantDeletionRecorded(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tombstones[tombstoneWorkspace+"/"+id], nil
}

func (m *memStore) SetTenantBillingExcluded(_ context.Context, tenantID string, excluded bool, _ string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tenants[tenantID]; !ok {
		return false, fmt.Errorf("tenant: %w", ErrNotFound)
	}
	if m.billingExcluded[tenantID] == excluded {
		return false, nil
	}
	m.billingExcluded[tenantID] = excluded
	return true, nil
}

func (m *memStore) CountAppsForTenant(_ context.Context, tenantID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, a := range m.apps {
		if a.TenantID == tenantID && a.Type != TypeBuildSource {
			n++
		}
	}
	return n, nil
}

// TenantForIdentity mirrors PGStore's default-workspace contract (w6/m14): the
// OLDEST membership, deterministically. The fake has no membership timestamp,
// but tenant ids are xid-based and therefore lexicographically ordered by
// creation, so the smallest id is the oldest tenant the subject belongs to —
// enough to make the fake's answer stable instead of map-iteration-random.
func (m *memStore) TenantForIdentity(_ context.Context, subject string) (Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	oldest := ""
	for k := range m.members {
		if k.subject == subject && (oldest == "" || k.tenant < oldest) {
			oldest = k.tenant
		}
	}
	if oldest == "" {
		return Tenant{}, fmt.Errorf("tenant: %w", ErrNotFound)
	}
	return m.tenants[oldest], nil
}

func (m *memStore) IsMember(_ context.Context, subject, tenantID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.members {
		if k.subject == subject && k.tenant == tenantID {
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) CreateTenantWithMember(_ context.Context, identityID, plan string) (Tenant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Race-safe: an identity auto-mints exactly one tenant. If a concurrent
	// mint already created one, return it (the membership is re-ensured).
	if tid, ok := m.ownerOf[identityID]; ok {
		m.members[memberKey{tid, identityID}] = "admin"
		return m.tenants[tid], nil
	}
	id := ids.New(ids.Workspace)
	t := Tenant{ID: id, Name: id, Plan: plan, CreatedAt: time.Now()}
	m.tenants[id] = t
	m.ownerOf[identityID] = id
	m.members[memberKey{id, identityID}] = "admin"
	return t, nil
}

func (m *memStore) AddMember(_ context.Context, subject, tenantID, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tenants[tenantID]; !ok {
		return fmt.Errorf("member reference: %w", ErrNotFound)
	}
	m.members[memberKey{tenantID, subject}] = role
	return nil
}

// BindClient records that an API key belongs to a tenant — a tenant_members
// row keyed by the key's client_id, mirroring PGStore's delete-then-insert (a
// client is bound to at most one tenant).
func (m *memStore) BindClient(_ context.Context, clientID, tenantID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tenants[tenantID]; !ok {
		return fmt.Errorf("member reference: %w", ErrNotFound)
	}
	for k := range m.members {
		if k.subject == clientID {
			delete(m.members, k)
		}
	}
	m.members[memberKey{tenantID, clientID}] = "developer"
	return nil
}

func (m *memStore) UnbindClient(_ context.Context, clientID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.members {
		if k.subject == clientID {
			delete(m.members, k)
		}
	}
	return nil // idempotent — never bound is not an error
}

func (m *memStore) CreateApp(ctx context.Context, a App) (App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tenants[a.TenantID]; !ok {
		return App{}, fmt.Errorf("app reference: %w", ErrNotFound)
	}
	for _, other := range m.apps {
		if other.TenantID == a.TenantID && other.Name == a.Name {
			return App{}, fmt.Errorf("app: %w", ErrConflict)
		}
	}
	a.ID = ids.New(ServiceIDKind(a.Type))
	a.Slug = a.Name
	if a.ObjectName != "" {
		a.Slug = suffixedSlug(a.Name)
	}
	for attempt := 0; m.slugs[a.Slug] && attempt < maxSlugMintAttempts; attempt++ {
		a.Slug = suffixedSlug(a.Name)
	}
	if m.slugs[a.Slug] {
		return App{}, fmt.Errorf("app: %w", ErrConflict)
	}
	a.CreatedAt = time.Now()
	m.apps[a.ID] = a
	m.slugs[a.Slug] = true
	if disk := a.InitialDisk; disk != nil {
		d := Disk{ID: ids.New(ids.Disk), TenantID: a.TenantID, AppID: a.ID,
			Name: disk.Name, MountPath: disk.MountPath, SizeGB: disk.SizeGB,
			CreatedAt: a.CreatedAt, UpdatedAt: a.CreatedAt}
		m.disks[d.ID] = d
	}
	now := time.Now()
	deployRepo, deployBranch := deploySource(a.Repo, a.Branch, a.Image, TriggerCreate)
	d := Deploy{ID: ids.New(ids.Deploy), AppID: a.ID, Trigger: TriggerCreate, Image: a.Image, Repo: deployRepo, Branch: deployBranch, Generation: 1, TriggeredBy: core.SubjectFrom(ctx), Status: DeployCreated, CreatedAt: now, UpdatedAt: now}
	m.deploys[d.ID] = d
	return a, nil
}

func (m *memStore) GetApp(_ context.Context, id string) (App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return App{}, fmt.Errorf("app: %w", ErrNotFound)
	}
	return a, nil
}

func (m *memStore) GetEnvironmentProtectedStatus(context.Context, string) (string, error) {
	return "unprotected", nil
}

func (m *memStore) ListApps(context.Context) ([]App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]App, 0, len(m.apps))
	for _, a := range m.apps {
		if a.Type != TypeBuildSource {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memStore) DeleteApp(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[id]; !ok {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	delete(m.apps, id)
	m.tombstones[tombstoneApp+"/"+id] = true
	for did, d := range m.domains {
		if d.AppID == id {
			delete(m.domains, did)
		}
	}
	for depID, d := range m.deploys {
		if d.AppID == id {
			delete(m.deploys, depID)
		}
	}
	return nil
}

func (m *memStore) CreateDomain(_ context.Context, appID, host string, primary bool) (Domain, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[appID]; !ok {
		return Domain{}, fmt.Errorf("domain reference: %w", ErrNotFound)
	}
	for _, d := range m.domains {
		if d.Host == host {
			return Domain{}, fmt.Errorf("domain: %w", ErrConflict)
		}
	}
	now := time.Now()
	d := Domain{
		ID: ids.New(ids.Domain), AppID: appID, Host: host, Primary: primary,
		ClaimState: "verified", VerifiedAt: &now, CreatedAt: now,
	}
	m.domains[d.ID] = d
	return d, nil
}

func (m *memStore) DeleteDomain(_ context.Context, appID, host string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, d := range m.domains {
		if d.AppID == appID && d.Host == host {
			delete(m.domains, id)
			return nil
		}
	}
	return fmt.Errorf("domain: %w", ErrNotFound)
}

func (m *memStore) ReplaceDomains(_ context.Context, appID, primary string, hosts []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[appID]; !ok {
		return fmt.Errorf("domain reference: %w", ErrNotFound)
	}
	wanted := append([]string(nil), hosts...)
	if primary != "" {
		wanted = append([]string{primary}, wanted...)
	}
	for _, host := range wanted {
		for _, d := range m.domains {
			if d.AppID != appID && d.Host == host {
				return fmt.Errorf("domain: %w", ErrConflict)
			}
		}
	}
	for id, d := range m.domains {
		if d.AppID == appID {
			delete(m.domains, id)
		}
	}
	for i, host := range wanted {
		now := time.Now()
		d := Domain{
			ID: ids.New(ids.Domain), AppID: appID, Host: host, Primary: primary != "" && i == 0,
			ClaimState: "verified", VerifiedAt: &now, CreatedAt: now,
		}
		m.domains[d.ID] = d
	}
	return nil
}

func (m *memStore) ListDesiredApps(context.Context) ([]DesiredApp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]DesiredApp, 0, len(m.apps))
	for _, a := range m.apps {
		d := DesiredApp{App: a, TenantName: m.tenants[a.TenantID].Name, TenantPlan: m.tenants[a.TenantID].Plan, ChangedAt: a.CreatedAt}
		for _, disk := range m.disks {
			if disk.AppID == a.ID && disk.DeletedAt == nil {
				d.Disk = &disk
				break
			}
		}
		claimed := map[string]bool{}
		var hosts []Domain
		for _, dom := range m.domains {
			if dom.AppID == a.ID {
				claimed[dom.Host] = true
				if dom.ClaimState == "verified" {
					hosts = append(hosts, dom)
				}
			}
		}
		slices.SortFunc(hosts, func(x, y Domain) int {
			if x.Primary != y.Primary {
				if x.Primary {
					return -1
				}
				return 1
			}
			return x.CreatedAt.Compare(y.CreatedAt)
		})
		for _, dom := range hosts {
			if dom.Primary {
				d.PrimaryHost = dom.Host
			} else {
				d.Hosts = append(d.Hosts, dom.Host)
			}
			if dom.RedirectForName != "" && dom.RedirectForName != dom.Host && claimed[dom.RedirectForName] {
				if d.HostRedirects == nil {
					d.HostRedirects = map[string]string{}
				}
				d.HostRedirects[dom.Host] = dom.RedirectForName
			}
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(x, y DesiredApp) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return out, nil
}

func (m *memStore) SetAppSuspended(_ context.Context, id string, suspended bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	a.Suspended = suspended
	m.apps[id] = a
	return nil
}

func (m *memStore) SetAppTier(_ context.Context, id string, tier string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return false, fmt.Errorf("app: %w", ErrNotFound)
	}
	changed := a.Tier != tier
	a.Tier = tier
	m.apps[id] = a
	return changed, nil
}

func (m *memStore) SetAppReplicas(_ context.Context, id string, replicas int32) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return false, fmt.Errorf("app: %w", ErrNotFound)
	}
	changed := a.Replicas != replicas
	a.Replicas = replicas
	m.apps[id] = a
	return changed, nil
}

func (m *memStore) SetAppIdleTTL(_ context.Context, id string, seconds int32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	a.IdleTTLSeconds = seconds
	m.apps[id] = a
	return nil
}

// SetAppDisplayName has nothing to store: display_name is read only by the
// composed event feed's SQL, which this fake does not implement. It rejects an
// unknown app the way PGStore does.
func (m *memStore) SetAppDisplayName(_ context.Context, id string, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[id]; !ok {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	return nil
}

func (m *memStore) SetAppSource(_ context.Context, id, repo, image, branch string, registryCredentialID *string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return false, fmt.Errorf("app: %w", ErrNotFound)
	}
	changed := a.Repo != repo || a.Image != image || a.Branch != branch ||
		(a.RegistryCredentialID == nil) != (registryCredentialID == nil) ||
		(a.RegistryCredentialID != nil && *a.RegistryCredentialID != *registryCredentialID)
	a.Repo, a.Image, a.Branch = repo, image, branch
	a.RegistryCredentialID = registryCredentialID
	m.apps[id] = a
	return changed, nil
}

func (m *memStore) BackfillAppType(_ context.Context, id, serviceType string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok || a.Type != "" {
		return false, nil
	}
	a.Type = serviceType
	m.apps[id] = a
	return true, nil
}

func (m *memStore) SetAppImage(_ context.Context, id string, image string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[id]
	if !ok {
		return fmt.Errorf("app: %w", ErrNotFound)
	}
	a.Image = image
	m.apps[id] = a
	return nil
}

// usageKey is the composite primary key of usage_hourly.
type usageKey struct {
	resourceKind string
	serviceID    string
	kind         string
	tier         string
	windowStart  time.Time
}

// monthKey is the composite primary key of usage_monthly; month is the first
// day of the calendar month (UTC).
type monthKey struct {
	resourceKind string
	serviceID    string
	kind         string
	tier         string
	month        time.Time
}

// monthlyRow is one usage_monthly aggregate value.
type monthlyRow struct {
	workspaceID  string
	resourceKind string
	quantity     int64
}

func (m *memStore) UpsertUsageHourly(_ context.Context, row HourlyRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	row.ResourceKind = NormalizeResourceKind(row.ResourceKind)
	k := usageKey{row.ResourceKind, row.ServiceID, row.Kind, row.Tier, row.WindowStart.UTC().Truncate(time.Hour)}
	m.usage[k] = row
	return nil
}

func (m *memStore) RecordUsageSourceHealth(_ context.Context, _ []UsageSourceRecord) error {
	return nil
}

func (m *memStore) ReconcileUsageSourceStreams(_ context.Context, _ []UsageResourceRef, _ time.Time) error {
	return nil
}

func (m *memStore) CurrentUsageCoverage(_ context.Context, _ string, _ time.Time) (UsageCoverage, error) {
	return UsageCoverage{}, nil
}

func (m *memStore) LatestUsageWindow(_ context.Context, resourceKind, serviceID, kind string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	resourceKind = NormalizeResourceKind(resourceKind)
	var latest time.Time
	for k := range m.usage {
		if k.resourceKind == resourceKind && k.serviceID == serviceID && k.kind == kind && k.windowStart.After(latest) {
			latest = k.windowStart
		}
	}
	return latest, nil
}

// UsageMonthToDate mirrors PGStore's two-table read: hourly rows in
// [monthStart, now) plus the month's usage_monthly aggregate, summed.
func (m *memStore) UsageMonthToDate(_ context.Context, workspaceID string, now time.Time) ([]UsageSummaryRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	type summaryKey struct{ svc, kind, tier, resourceKind string }
	totals := map[summaryKey]int64{}
	for k, row := range m.usage {
		if row.WorkspaceID != workspaceID {
			continue
		}
		ws := k.windowStart.UTC()
		if ws.Before(monthStart) || !ws.Before(now) {
			continue
		}
		key := summaryKey{k.serviceID, k.kind, k.tier, row.ResourceKind}
		totals[key] += row.Quantity
	}
	for k, row := range m.monthly {
		if row.workspaceID != workspaceID || !k.month.Equal(monthStart) {
			continue
		}
		key := summaryKey{k.serviceID, k.kind, k.tier, row.resourceKind}
		totals[key] += row.quantity
	}
	out := make([]UsageSummaryRow, 0, len(totals))
	for key, total := range totals {
		if key.kind != UsageKindInstanceSeconds && key.kind != UsageKindCronInstanceSeconds && total == 0 {
			continue
		}
		out = append(out, UsageSummaryRow{
			ServiceID:    key.svc,
			Kind:         key.kind,
			Tier:         key.tier,
			ResourceKind: key.resourceKind,
			Total:        total,
		})
	}
	return out, nil
}

// CompactUsage mirrors PGStore's compaction: fold hourly rows older than
// before into the monthly map additively, then delete them.
func (m *memStore) CompactUsage(_ context.Context, before time.Time) (UsageCompaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var res UsageCompaction
	months := map[time.Time]bool{}
	for k, row := range m.usage {
		if !k.windowStart.Before(before) {
			continue
		}
		ws := k.windowStart.UTC()
		month := time.Date(ws.Year(), ws.Month(), 1, 0, 0, 0, 0, time.UTC)
		mk := monthKey{k.resourceKind, k.serviceID, k.kind, k.tier, month}
		m.monthly[mk] = monthlyRow{
			workspaceID:  row.WorkspaceID,
			resourceKind: row.ResourceKind,
			quantity:     m.monthly[mk].quantity + row.Quantity,
		}
		delete(m.usage, k)
		months[month] = true
		res.HourlyRows++
	}
	res.Months = int64(len(months))
	return res, nil
}

func (m *memStore) CreateDeploy(_ context.Context, appID, trigger, image string, generation int64, commit CommitInfo, triggeredBy string, clearCache ...bool) (Deploy, error) {
	d, err := m.createDeploy(appID, trigger, image, generation, commit, triggeredBy, supersededByReason)
	d.ClearCache = len(clearCache) > 0 && clearCache[0]
	return d, err
}

func (m *memStore) CreateRestartDeploy(_ context.Context, appID, image string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error) {
	return m.createDeploy(appID, TriggerAPI, image, generation, commit, triggeredBy, restartCanceledReason)
}

func (m *memStore) createDeploy(appID, trigger, image string, generation int64, commit CommitInfo, triggeredBy string, replaced func(string) string) (Deploy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.apps[appID]
	if !ok {
		return Deploy{}, fmt.Errorf("deploy reference: %w", ErrNotFound)
	}
	now := time.Now()
	id := ids.New(ids.Deploy)
	status, cancelReason := m.prepareDeployCreate(appID, generation, replaced(id), now)
	deployRepo, deployBranch := deploySource(a.Repo, a.Branch, image, trigger)
	d := Deploy{ID: id, AppID: appID, Trigger: trigger, Image: image, Repo: deployRepo, Branch: deployBranch, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, CommitAuthorAt: commit.AuthorAt, CommitChosen: commit.Chosen, TriggeredBy: triggeredBy, Status: status, CancelReason: cancelReason, OverlapPending: status == DeployQueued, CreatedAt: now, UpdatedAt: now}
	if status == DeployCanceled {
		d.FinishedAt = &now
	}
	m.deploys[d.ID] = d
	return d, nil
}

// LatestDeployCommit returns the newest non-empty commit for appID, mirroring
// PGStore's ORDER BY created_at DESC skip-empty semantics.
func (m *memStore) LatestDeployCommit(_ context.Context, appID string) (CommitInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best Deploy
	found := false
	for _, d := range m.deploys {
		if d.AppID != appID || d.Commit == "" {
			continue
		}
		if !found || d.CreatedAt.After(best.CreatedAt) {
			best = d
			found = true
		}
	}
	if !found {
		return CommitInfo{}, nil
	}
	return CommitInfo{Hash: best.Commit, Message: best.CommitMessage, AuthorAt: best.CommitAuthorAt}, nil
}

func (m *memStore) CreateRollbackDeploy(_ context.Context, appID, image, resolved, rollbackOf string, generation int64, commit CommitInfo, triggeredBy string) (Deploy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[appID]; !ok {
		return Deploy{}, fmt.Errorf("deploy reference: %w", ErrNotFound)
	}
	now := time.Now()
	id := ids.New(ids.Deploy)
	status, cancelReason := m.prepareDeployCreate(appID, generation, supersededByReason(id), now)
	d := Deploy{
		ID: id, AppID: appID, Trigger: "rollback", Image: image, ResolvedImage: resolved,
		RollbackOf: rollbackOf, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, TriggeredBy: triggeredBy, Status: status, CancelReason: cancelReason, OverlapPending: status == DeployQueued, CreatedAt: now, UpdatedAt: now,
	}
	if status == DeployCanceled {
		d.FinishedAt = &now
	}
	m.deploys[d.ID] = d
	return d, nil
}

func (m *memStore) prepareDeployCreate(appID string, generation int64, replacedReason string, now time.Time) (status, cancelReason string) {
	var newer *Deploy
	for _, d := range m.deploys {
		if d.AppID == appID && IsOpenDeployStatus(d.Status) && d.Generation >= generation &&
			(newer == nil || d.Generation > newer.Generation) {
			newer = &d
		}
	}
	if newer != nil {
		return DeployCanceled, supersededByReason(newer.ID)
	}
	m.cancelPendingDeploys(appID, replacedReason, now)
	for _, d := range m.deploys {
		if d.AppID == appID && IsOpenDeployStatus(d.Status) && !d.OverlapPending {
			return DeployQueued, ""
		}
	}
	return DeployCreated, ""
}

func (m *memStore) cancelPendingDeploys(appID, cancelReason string, now time.Time) {
	for id, d := range m.deploys {
		if d.AppID != appID || d.Status != DeployQueued || !d.OverlapPending {
			continue
		}
		d.Status = DeployCanceled
		d.CancelReason = cancelReason
		if d.PreDeployStatus == PreDeployRunning {
			d.PreDeployStatus = PreDeployCanceled
		}
		d.OverlapPending = false
		d.UpdatedAt = now
		d.FinishedAt = &now
		m.deploys[id] = d
	}
}

func (m *memStore) ListDeploys(_ context.Context, appID string, filter DeployFilter) ([]Deploy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Deploy
	for _, d := range m.deploys {
		if d.AppID != appID {
			continue
		}
		if len(filter.Statuses) > 0 && !slices.Contains(filter.Statuses, d.Status) {
			continue
		}
		if !filter.CreatedAfter.IsZero() && !d.CreatedAt.After(filter.CreatedAfter) {
			continue
		}
		if !filter.CreatedBefore.IsZero() && !d.CreatedAt.Before(filter.CreatedBefore) {
			continue
		}
		if !filter.UpdatedAfter.IsZero() && !d.UpdatedAt.After(filter.UpdatedAfter) {
			continue
		}
		if !filter.UpdatedBefore.IsZero() && !d.UpdatedAt.Before(filter.UpdatedBefore) {
			continue
		}
		if !filter.FinishedAfter.IsZero() && (d.FinishedAt == nil || !d.FinishedAt.After(filter.FinishedAfter)) {
			continue
		}
		if !filter.FinishedBefore.IsZero() && (d.FinishedAt == nil || !d.FinishedAt.Before(filter.FinishedBefore)) {
			continue
		}
		out = append(out, d)
	}
	// Newest first, id as tiebreak — PGStore's exact total order, so keyset
	// paging behaves identically against either store.
	slices.SortFunc(out, func(x, y Deploy) int {
		if c := y.CreatedAt.Compare(x.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(y.ID, x.ID)
	})
	if filter.Cursor != "" {
		// Mirror PGStore's keyset semantics: keep rows strictly older than the
		// cursor row's own (created_at, id) — keyed off the row, not its position
		// in the filtered slice, so a row whose status changed between pages
		// (update_in_progress -> live) still resumes correctly. An unknown
		// cursor yields an empty page, exactly like PG's NULL comparison.
		c, ok := m.deploys[filter.Cursor]
		out = slices.DeleteFunc(out, func(d Deploy) bool {
			return !ok || d.CreatedAt.After(c.CreatedAt) ||
				(d.CreatedAt.Equal(c.CreatedAt) && d.ID >= c.ID)
		})
	}
	if limit := clampHistoryLimit(filter.Limit); limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) GetDeploy(_ context.Context, appID, deployID string) (Deploy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[deployID]
	if !ok || d.AppID != appID {
		return Deploy{}, fmt.Errorf("deploy: %w", ErrNotFound)
	}
	return d, nil
}

func (m *memStore) ListOpenDeploys(_ context.Context) ([]Deploy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Deploy
	for _, d := range m.deploys {
		if IsOpenDeployStatus(d.Status) {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(x, y Deploy) int {
		if x.AppID != y.AppID {
			return strings.Compare(x.AppID, y.AppID)
		}
		if x.Generation < y.Generation {
			return -1
		}
		if x.Generation > y.Generation {
			return 1
		}
		if c := x.CreatedAt.Compare(y.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	return out, nil
}

func (m *memStore) TransitionDeploy(_ context.Context, id, status string, ran RanImage, failureReason, _, cancelReason string, startedAt *time.Time, _ ...DeployEnd) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok {
		return false, nil
	}
	if d.Status == status && status == DeployQueued && d.OverlapPending {
		d.OverlapPending = false
		m.deploys[id] = d
		return true, nil
	}
	if !CanTransitionDeploy(d.Status, status) {
		return false, nil
	}
	now := time.Now()
	d.Status = status
	if status != DeployQueued {
		d.OverlapPending = false
	}
	d.UpdatedAt = now
	if ran.Ref != "" {
		d.ResolvedImage = ran.Ref
	}
	if status == DeployLive && d.Commit == "" {
		d.Commit = ran.Commit
	}
	if ran.SHA != "" {
		d.ImageSHA = ran.SHA
	}
	if status == DeployLive && ran.DetectedHTTPPort > 0 {
		d.DetectedHTTPPort = ran.DetectedHTTPPort
	}
	if status == DeployLive && d.LiveURLs == nil && len(ran.URLs) > 0 {
		d.LiveURLs = slices.Clone(ran.URLs)
	}
	if failureReason != "" {
		d.FailureReason = failureReason
	}
	if cancelReason != "" {
		d.CancelReason = cancelReason
	}
	if d.StartedAt == nil {
		switch {
		case startedAt != nil:
			at := *startedAt
			d.StartedAt = &at
		case DeployStatusStampsDispatch(status):
			d.StartedAt = &now
		}
	}
	if IsTerminalDeployStatus(status) && d.FinishedAt == nil {
		d.FinishedAt = &now
	}
	if IsTerminalDeployStatus(status) && d.PreDeployStatus == PreDeployRunning {
		switch status {
		case DeployLive:
			d.PreDeployStatus = PreDeploySucceeded
		case DeployPreDeployFailed:
			d.PreDeployStatus = PreDeployFailed
		default:
			d.PreDeployStatus = PreDeployCanceled
		}
	}
	m.deploys[id] = d
	if status == DeployLive {
		for otherID, other := range m.deploys {
			if otherID == id || other.AppID != d.AppID || other.Status != DeployLive {
				continue
			}
			other.Status = DeployDeactivated
			other.UpdatedAt = now
			m.deploys[otherID] = other
		}
	}
	return true, nil
}

func (m *memStore) CloseDeploy(ctx context.Context, id, status, resolvedImage string) (bool, error) {
	if !IsTerminalDeployStatus(status) || status == DeployDeactivated {
		return false, nil
	}
	return m.TransitionDeploy(ctx, id, status, RanImage{Ref: resolvedImage}, "", "", "", nil)
}

func (m *memStore) DeployIDByGeneration(_ context.Context, appID string, generation int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best Deploy
	found := false
	for _, d := range m.deploys {
		if d.AppID != appID || d.Generation != generation {
			continue
		}
		if !found || d.CreatedAt.After(best.CreatedAt) || (d.CreatedAt.Equal(best.CreatedAt) && d.ID > best.ID) {
			best = d
			found = true
		}
	}
	if !found {
		return "", nil
	}
	return best.ID, nil
}

// SetDeployStallReason mirrors PGStore: open rows only, updated_at untouched
// (it is an observation about the row, not a transition of it — w4/m112), and
// nothing from a status read before the stored reason's.
func (m *memStore) SetDeployStallReason(_ context.Context, id, reason string, readAt time.Time) error {
	reason = core.BoundText(reason, len(reason))
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil || d.StallReason == reason || (!readAt.IsZero() && m.stallReadAt[id].After(readAt)) {
		return nil
	}
	if !readAt.IsZero() {
		m.stallReadAt[id] = readAt
	}
	d.StallReason = reason
	now := time.Now()
	scan, found := appv1alpha1.ReadPortScan(reason)
	switch {
	case scan.Scanning():
		if found != "" && d.PortScanUntil == nil && d.PortScanFound == "" {
			d.PortScanFound, d.PortScanFoundAt = found, &now
		}
		if d.PortScanSince == nil {
			d.PortScanSince = &now
		}
	case scan == appv1alpha1.PortScanOver:
		if d.PortScanSince != nil && d.PortScanUntil == nil {
			d.PortScanUntil = &now
		}
	}
	m.deploys[id] = d
	return nil
}

// SetDeployRollout mirrors PGStore: open rows only, the start, command,
// whether the instance names it and the default once, the app starts and the
// restarts among them merged distinct, oldest first and bounded.
func (m *memStore) SetDeployRollout(_ context.Context, id string, rollout DeployRollout) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil || rollout.StartedAt == nil {
		return nil
	}
	if d.Rollout.StartedAt == nil {
		started := *rollout.StartedAt
		d.Rollout.StartedAt, d.Rollout.Command, d.Rollout.WebConcurrency = &started, rollout.Command, rollout.WebConcurrency
		d.Rollout.InstanceAnnounces = rollout.InstanceAnnounces
	}
	starts := slices.Concat(d.Rollout.AppStarts, rollout.AppStarts)
	slices.SortFunc(starts, time.Time.Compare)
	starts = slices.CompactFunc(starts, time.Time.Equal)
	d.Rollout.AppStarts = starts[:min(len(starts), appv1alpha1.MaxReleaseRolloutAppStarts)]
	var restarts []AppRestart
	for _, r := range slices.Concat(d.Rollout.AppRestarts, rollout.AppRestarts) {
		if idx := slices.IndexFunc(restarts, func(x AppRestart) bool {
			return x.Instance == r.Instance && x.At.Equal(r.At)
		}); idx >= 0 {
			if !r.ObservedAt.IsZero() && (restarts[idx].ObservedAt.IsZero() || r.ObservedAt.Before(restarts[idx].ObservedAt)) {
				restarts[idx].ObservedAt = r.ObservedAt
			}
			continue
		}
		restarts = append(restarts, r)
	}
	slices.SortFunc(restarts, func(a, b AppRestart) int {
		if c := a.At.Compare(b.At); c != 0 {
			return c
		}
		return strings.Compare(a.Instance, b.Instance)
	})
	d.Rollout.AppRestarts = restarts[:min(len(restarts), appv1alpha1.MaxReleaseRolloutAppStarts)]
	if rollout.FirstExitAt != nil && rollout.FirstExitCode != nil &&
		(d.Rollout.FirstExitAt == nil || rollout.FirstExitAt.Before(*d.Rollout.FirstExitAt)) {
		finished := *rollout.FirstExitAt
		code := *rollout.FirstExitCode
		d.Rollout.FirstExitAt, d.Rollout.FirstExitCode = &finished, &code
	}
	m.deploys[id] = d
	return nil
}

// SetDeployCloneLines mirrors PGStore: open rows only, the first record or
// a build's over a narration, plus a direct publish's clone start and checkout
// moments once each as they arrive, git's checkout output with the latter.
func (m *memStore) SetDeployCloneLines(_ context.Context, id string, rec DeployCloneLines) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil || !cloneLinesNeedsUpdate(d, rec) {
		return nil
	}
	if d.CloneLines == "" || d.CloneLines == cloneLinesReplaced(rec.Writer) {
		d.CloneLines = rec.Writer
		d.CloneAccessLost = rec.AccessLost
		d.CloneStartedAt = cloneTimePtr(rec.StartedAt)
		d.CloneCheckedOutAt = cloneTimePtr(rec.CheckedOutAt)
		d.CloneCheckoutOutput = rec.CheckoutOutput
	} else {
		if d.CloneStartedAt == nil && rec.StartedAt != nil {
			d.CloneStartedAt = cloneTimePtr(rec.StartedAt)
		}
		if d.CloneCheckedOutAt == nil && rec.CheckedOutAt != nil {
			d.CloneCheckedOutAt = cloneTimePtr(rec.CheckedOutAt)
			d.CloneCheckoutOutput = rec.CheckoutOutput
		}
	}
	m.deploys[id] = d
	return nil
}

// SetDeployRollbackRuntime mirrors PGStore: open rows only, first non-empty
// note stands.
func (m *memStore) SetDeployRollbackRuntime(_ context.Context, id, note string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil || note == "" || d.RollbackRuntimeNote != "" {
		return nil
	}
	d.RollbackRuntimeNote = note
	m.deploys[id] = d
	return nil
}

// SetDeployUnpublished mirrors PGStore: open rows only, the first record
// stands.
func (m *memStore) SetDeployUnpublished(_ context.Context, id string, rec DeployUnpublished) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil || rec.empty() || d.Unpublished != nil {
		return nil
	}
	d.Unpublished = &rec
	m.deploys[id] = d
	return nil
}

// AddDeployQueuedWait mirrors PGStore: a created or queued row only, each
// wait once, in the order first seen.
func (m *memStore) AddDeployQueuedWait(_ context.Context, id string, wait DeployQueuedWait) error {
	wait.Message = core.BoundText(wait.Message, len(wait.Message))
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || (d.Status != DeployCreated && d.Status != DeployQueued) || slices.Contains(d.QueuedWaits, wait) {
		return nil
	}
	d.QueuedWaits = append(slices.Clip(d.QueuedWaits), wait)
	m.deploys[id] = d
	return nil
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

// SetDeployPreDeployRun mirrors PGStore: open rows only, each part once,
// with the command and launch riding the start and the exit status the end.
func (m *memStore) SetDeployPreDeployRun(_ context.Context, id string, run DeployPreDeployRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || d.FinishedAt != nil {
		return nil
	}
	rec := &d.PreDeployRun
	if rec.StartedAt == nil && run.StartedAt != nil {
		rec.StartedAt, rec.Command, rec.Native = new(*run.StartedAt), run.Command, run.Native
	}
	if rec.ContainerStartedAt == nil && run.ContainerStartedAt != nil {
		rec.ContainerStartedAt = new(*run.ContainerStartedAt)
	}
	if rec.FinishedAt == nil && run.FinishedAt != nil {
		rec.FinishedAt, rec.OOMKilled = new(*run.FinishedAt), run.OOMKilled
		if run.ExitCode != nil {
			rec.ExitCode = new(*run.ExitCode)
		}
	}
	m.deploys[id] = d
	return nil
}

func (m *memStore) SetDeployPreDeployStatus(_ context.Context, id, status string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deploys[id]
	if !ok || !IsOpenDeployStatus(d.Status) || d.PreDeployStatus == status {
		return false, nil
	}
	d.PreDeployStatus = status
	d.UpdatedAt = time.Now()
	m.deploys[id] = d
	return true, nil
}

// SettleCanceledPreDeploy mirrors PGStore: only a canceled row whose step its
// close settled as canceled takes the verdict, with its pre_deploy_ended fact.
func (m *memStore) SettleCanceledPreDeploy(_ context.Context, appID string, generation int64, status string, finishedAt time.Time) (bool, error) {
	ended, ok := preDeployEndedStatus(status)
	if !ok {
		return false, fmt.Errorf("settle canceled pre-deploy: %q is not a verdict", status)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	settled := false
	for id, d := range m.deploys {
		if d.AppID != appID || d.Generation != generation || d.Status != DeployCanceled || d.PreDeployStatus != PreDeployCanceled {
			continue
		}
		d.PreDeployStatus = status
		d.UpdatedAt = time.Now()
		m.deploys[id] = d
		if fact := preDeployEndedFact(d, finishedAt, ended); m.eventFacts[fact.SourceKey].SourceKey == "" {
			m.eventFacts[fact.SourceKey] = fact
		}
		settled = true
	}
	return settled, nil
}

func (m *memStore) RecordObservedServiceState(_ context.Context, obs ObservedServiceState) ([]ServiceEventFact, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if obs.At.IsZero() {
		obs.At = time.Now().UTC()
	}
	if _, ok := m.eventCheckpoints[obs.AppID]; !ok {
		obs.Availability = heldAvailability("", "", obs).Availability
		m.eventCheckpoints[obs.AppID] = obs
		m.eventChangedAt[obs.AppID] = obs.At
		// What was logged before the baseline is history it reports nothing for.
		delete(m.suspensionChanges, obs.AppID)
		return nil, nil
	}
	checkpoint := func() serviceCheckpoint {
		previous := m.eventCheckpoints[obs.AppID]
		return serviceCheckpoint{Phase: previous.ServicePhase, Availability: previous.Availability, Suspended: previous.Suspended,
			ChangedAt: m.eventChangedAt[obs.AppID], StatusReadAt: previous.StatusReadAt}
	}
	if staleStatus(obs, checkpoint()) {
		return nil, nil
	}
	var recorded []ServiceEventFact
	// apply mirrors PGStore's: one observation against the checkpoint.
	apply := func(o ObservedServiceState) {
		previous := m.eventCheckpoints[o.AppID]
		o = deferStaleSuspension(o, previous.Suspended, m.eventChangedAt[o.AppID])
		o = heldAvailability(previous.ServicePhase, previous.Availability, o)
		if !o.AvailabilityObserved {
			o.Availability = previous.Availability
		}
		facts := observedStateFacts(o, previous.ServicePhase, previous.Availability, previous.Suspended, m.eventChangedAt[o.AppID])
		// Only an observed, timestamped healthy conclusion advances the recorded
		// healthy-transition reference (PG: the change-guarded UPDATE's
		// COALESCE($5, healthy_transition_at)); every other observation carries
		// the previous one forward.
		if !(o.AvailabilityObserved && o.Availability == "healthy" && !o.ReadyTransitionAt.IsZero()) {
			o.ReadyTransitionAt = previous.ReadyTransitionAt
		}
		for _, fact := range facts {
			m.eventFacts[fact.SourceKey] = fact
		}
		recorded = append(recorded, facts...)
		o.Suspended = checkpointServiceSuspended(previous.ServicePhase, o.ServicePhase, previous.Suspended, o.Suspended, o.Asleep)
		o.ServicePhase = checkpointServicePhase(previous.ServicePhase, o.ServicePhase)
		changed := o.ServicePhase != previous.ServicePhase || o.Availability != previous.Availability || o.Suspended != previous.Suspended
		if changed && !o.AvailabilitySuppressed {
			m.eventChangedAt[o.AppID] = o.At
		}
		// PG: status_read_at = GREATEST(status_read_at, the pass's) with every
		// change the pass writes.
		o.StatusReadAt = previous.StatusReadAt
		if changed && obs.StatusReadAt.After(o.StatusReadAt) {
			o.StatusReadAt = obs.StatusReadAt
		}
		m.eventCheckpoints[o.AppID] = o
	}
	changes := m.suspensionChanges[obs.AppID]
	through, keep, _ := replaySuspensionChanges(changes, obs, checkpoint, func(o ObservedServiceState) error {
		apply(o)
		return nil
	})
	m.suspensionChanges[obs.AppID] = slices.DeleteFunc(slices.Clone(changes), func(c suspensionChange) bool {
		return c.Seq <= through && c.Seq != keep
	})
	return recorded, nil
}

// RecordServiceSuspensionChange mirrors PGStore's log.
func (m *memStore) RecordServiceSuspensionChange(_ context.Context, appID string, suspended bool, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.suspensionSeq++
	m.suspensionChanges[appID] = append(m.suspensionChanges[appID], suspensionChange{Seq: m.suspensionSeq, Suspended: suspended, At: at.UTC()})
	return nil
}

func (m *memStore) LastHealthyTransitionAt(_ context.Context, appID string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	checkpoint, ok := m.eventCheckpoints[appID]
	if !ok || checkpoint.Availability != "healthy" {
		return time.Time{}, nil
	}
	return checkpoint.ReadyTransitionAt, nil
}

// RecordObservedDatastoreState mirrors PGStore's checkpoint CAS, including the
// arming rule (nextDatastoreAvailability): a test passing here is not passing
// on a laxer contract than production's.
func (m *memStore) RecordObservedDatastoreState(_ context.Context, obs ObservedDatastoreState) ([]DatastoreEventFact, error) {
	if obs.DatastoreID == "" || obs.WorkspaceID == "" {
		return nil, fmt.Errorf("observed datastore state requires datastore and workspace id")
	}
	if !validDatastoreKind(obs.Kind) {
		return nil, fmt.Errorf("invalid datastore kind %q", obs.Kind)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	previous, ok := m.datastoreCheckpoints[obs.DatastoreID]
	if !ok {
		obs.Availability = nextDatastoreAvailability("", obs.Availability)
		extras := datastoreBaselineExtras(obs)
		obs.RestoreOutcome, obs.UpgradeKey = extras.RestoreOutcome, extras.UpgradeKey
		m.datastoreCheckpoints[obs.DatastoreID] = obs
		m.datastoreExtras[obs.DatastoreID] = extras
		return nil, nil
	}
	if obs.AvailabilityObserved {
		obs.Availability = nextDatastoreAvailability(previous.Availability, obs.Availability)
	} else {
		obs.Availability = previous.Availability
	}
	previousHealthyAt := previous.ReadyTransitionAt
	// obs.At as the lower bound keeps the fake on observation-time stamps; the
	// w4/196 transition stamping is pinned against real Postgres.
	facts, nextExtras := observedDatastoreFacts(obs, previous.Availability, obs.At, previousHealthyAt, m.datastoreExtras[obs.DatastoreID])
	if !(obs.AvailabilityObserved && obs.Availability == "healthy" && !obs.ReadyTransitionAt.IsZero()) {
		obs.ReadyTransitionAt = previous.ReadyTransitionAt
	}
	var inserted []DatastoreEventFact
	for _, fact := range facts {
		if _, exists := m.datastoreFacts[fact.SourceKey]; exists {
			continue
		}
		m.datastoreFacts[fact.SourceKey] = fact
		inserted = append(inserted, fact)
	}
	obs.LastBackupName = nextExtras.LastBackupName
	obs.LastBackupPhase = nextExtras.LastBackupPhase
	obs.RestoreOutcome = nextExtras.RestoreOutcome
	obs.UpgradeKey = nextExtras.UpgradeKey
	m.datastoreCheckpoints[obs.DatastoreID] = obs
	m.datastoreExtras[obs.DatastoreID] = nextExtras
	return inserted, nil
}

func (m *memStore) LastDatastoreHealthyTransitionAt(_ context.Context, datastoreID string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	checkpoint, ok := m.datastoreCheckpoints[datastoreID]
	if !ok || checkpoint.Availability != "healthy" {
		return time.Time{}, nil
	}
	return checkpoint.ReadyTransitionAt, nil
}

func (m *memStore) InsertServiceEventFact(_ context.Context, fact ServiceEventFact) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.eventFacts[fact.SourceKey]; ok {
		return false, nil
	}
	m.eventFacts[fact.SourceKey] = fact
	return true, nil
}

func (m *memStore) InsertServiceEventFacts(ctx context.Context, facts []ServiceEventFact) error {
	for _, fact := range facts {
		if _, err := m.InsertServiceEventFact(ctx, fact); err != nil {
			return err
		}
	}
	return nil
}

// Persistent service disks (ADR082). The fake keeps the same invariants the
// migration enforces — one live disk per app, grow-only — so a test that
// passes here is not passing on a laxer contract than production's.
func (m *memStore) CreateDisk(_ context.Context, tenantID, appID, name, mountPath string, sizeGB int32) (Disk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.apps[appID]; !ok {
		return Disk{}, fmt.Errorf("disk reference: %w", ErrNotFound)
	}
	for _, d := range m.disks {
		if d.AppID == appID && d.DeletedAt == nil {
			return Disk{}, fmt.Errorf("disk: %w", ErrConflict)
		}
	}
	now := time.Now().UTC()
	d := Disk{
		ID: ids.New(ids.Disk), TenantID: tenantID, AppID: appID, Name: name,
		MountPath: mountPath, SizeGB: sizeGB, CreatedAt: now, UpdatedAt: now,
	}
	m.disks[d.ID] = d
	return d, nil
}

func (m *memStore) GetDisk(_ context.Context, id string) (Disk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.disks[id]; ok && d.DeletedAt == nil {
		return d, nil
	}
	return Disk{}, fmt.Errorf("disk: %w", ErrNotFound)
}

func (m *memStore) ListDisks(_ context.Context, tenantID, appID string) ([]Disk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Disk{}
	for _, d := range m.disks {
		if d.TenantID != tenantID || d.DeletedAt != nil {
			continue
		}
		if appID != "" && d.AppID != appID {
			continue
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(x, y Disk) int {
		if c := y.CreatedAt.Compare(x.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	return out, nil
}

func (m *memStore) UpdateDisk(_ context.Context, id string, name, mountPath *string, sizeGB *int32) (Disk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.disks[id]
	if !ok || d.DeletedAt != nil {
		return Disk{}, fmt.Errorf("disk: %w", ErrNotFound)
	}
	if sizeGB != nil && *sizeGB < d.SizeGB {
		return Disk{}, fmt.Errorf("disk: %w: size can only grow (current %dGB, requested %dGB)",
			ErrInvalid, d.SizeGB, *sizeGB)
	}
	if name != nil {
		d.Name = *name
	}
	if mountPath != nil {
		d.MountPath = *mountPath
	}
	if sizeGB != nil && *sizeGB > d.SizeGB {
		d.SizeGB = *sizeGB
	}
	d.UpdatedAt = time.Now().UTC()
	m.disks[id] = d
	return d, nil
}

func (m *memStore) DeleteDisk(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.disks[id]
	if !ok || d.DeletedAt != nil {
		return fmt.Errorf("disk: %w", ErrNotFound)
	}
	now := time.Now().UTC()
	d.DeletedAt = &now
	d.UpdatedAt = now
	m.disks[id] = d
	return nil
}

// DiskUsageForWindow mirrors the SQL integration: the fake keeps no size
// history, so it integrates the current size over the disk's own lifetime
// clipped to the window. That is exact for the create/delete cases tests
// exercise and conservative for a mid-window grow.
func (m *memStore) DiskUsageForWindow(_ context.Context, from, to time.Time) ([]DiskUsageRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	totals := map[string]*DiskUsageRow{}
	for _, d := range m.disks {
		start := d.CreatedAt
		if start.Before(from) {
			start = from
		}
		end := to
		if d.DeletedAt != nil && d.DeletedAt.Before(end) {
			end = *d.DeletedAt
		}
		if !end.After(start) {
			continue
		}
		seconds := int64(end.Sub(start).Seconds())
		row, ok := totals[d.AppID]
		if !ok {
			row = &DiskUsageRow{TenantID: d.TenantID, AppID: d.AppID}
			totals[d.AppID] = row
		}
		row.GBSeconds += int64(d.SizeGB) * seconds
	}
	out := make([]DiskUsageRow, 0, len(totals))
	for _, row := range totals {
		out = append(out, *row)
	}
	slices.SortFunc(out, func(x, y DiskUsageRow) int { return strings.Compare(x.AppID, y.AppID) })
	return out, nil
}

func (m *memStore) LatestDiskUsageWindow(_ context.Context) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest time.Time
	found := false
	for key := range m.usage {
		if key.kind != UsageKindDiskGBSeconds {
			continue
		}
		if !found || key.windowStart.After(latest) {
			latest, found = key.windowStart, true
		}
	}
	return latest, found, nil
}

// preDeployEndedFact is the pre_deploy_ended fact stepLifecycleFacts writes for
// open's pre-deploy step.
func preDeployEndedFact(open Deploy, at time.Time, status string) ServiceEventFact {
	return ServiceEventFact{
		SourceKey: "deploy:" + open.ID + ":pre_deploy_ended",
		AppID:     open.AppID,
		Type:      EventFactPreDeployEnded,
		At:        at,
		DeployID:  open.ID,
		Status:    status,
	}
}
