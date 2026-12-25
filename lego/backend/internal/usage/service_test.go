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

package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- in-memory store stub ---

type memUsageStore struct {
	mu          sync.Mutex
	apps        []store.App
	carriers    []store.App
	rows        map[usageKey]store.HourlyRow
	monthly     map[monthKey]monthlyVal
	estimates   map[string]store.AgentModelEstimate
	latestBy    map[string]time.Time // resourceKind/serviceID/kind -> latest window_start
	compacts    []time.Time          // boundaries CompactUsage was called with
	upsert      func(store.HourlyRow) error
	coverage    store.UsageCoverage
	coverageErr error
	// sandboxUsageBilledFrom mirrors PGStore.SandboxUsageBilledFrom: sandbox CPU
	// and memory in an earlier hour (every hour, when zero) read as unbilled.
	sandboxUsageBilledFrom time.Time
	// storageCapacityBilledFrom mirrors PGStore.StorageCapacityBilledFrom: the
	// storage reading that does not bill at a row's hour reads as unbilled
	// (store.storageShown, w4/m713).
	storageCapacityBilledFrom time.Time
	cronRuns                  map[string][]store.CronRunRecord // appID -> finished runs
	cronRunsErr               error
	jobs                      map[string][]store.Job // appID -> one-off jobs
	jobsErr                   error
	// diskRows is the provisioned-disk meter's source: GB-seconds per window
	// start, so a test can assert exactly which windows got metered.
	diskRows map[time.Time][]store.DiskUsageRow
	// retained is the w2/m96 retained-name record, keyed tenant -> kind/id.
	// recorded captures what the usage read wrote back, so a test can assert
	// the capture happens (and happens only for changed names).
	retained map[string]map[string]string
	recorded []store.ResourceDisplayName
	// sandboxMetadata carries session labels and independently observed meter state.
	sandboxMetadata map[string]store.SandboxUsageMetadata
	// liveSnapshots and sessions are the snapshots and agent sessions that
	// still exist; inventoryErr fails both reads of them.
	liveSnapshots   []string
	sessions        []string
	inventoryErr    error
	namesErr        error
	namesFailTenant string
	healthRecords   []store.UsageSourceRecord
	healthWrites    int
	appsLists       int
	appsErr         error
	sandboxErr      error
	// retired is the w4/m173 retired-resource record; closed captures each
	// CloseUsageSourceStreams call.
	retired []store.RetiredUsageResource
	closed  map[store.UsageResourceRef]time.Time
	// idleClosed captures the idle stream close of each UpsertUsageWindow.
	idleClosed []idleStreamClose
	// egressIdentities captures the last RecordAppEgressIdentity per App;
	// egressIdentityErr makes every record fail.
	egressIdentities      map[string]store.EgressIdentity
	egressIdentityErr     error
	egressIdentityRecords int
	routerHistory         func(string, time.Time) ([]string, error)
	// lateWrites is what UsageLateWriteRecords answers.
	lateWrites int64
	// holes and streams are what UsageCoverageFrontiers answers (streams
	// with no hole, Window zero), or holesErr fails it; closedAtLast
	// captures each CloseUsageSourceStreamsAtLastReading call.
	holes        []store.UsageHole
	streams      []store.UsageHole
	holesErr     error
	closedAtLast []store.UsageResourceRef
	// watermarks is usage_settled_watermarks, written by
	// ReplaceUsageSettledWatermarks; watermarkWrites counts the writes.
	watermarks      []store.UsageSettledWatermark
	watermarkWrites int
	// domains is the custom domain meter's source (w7/m429), one entry per
	// counted domain; meterCursors is usage_meter_cursors.
	domains      []countedDomain
	meterCursors map[string]time.Time
}

func (m *memUsageStore) CloseUsageSourceStreamsAtLastReading(_ context.Context, ref store.UsageResourceRef) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closedAtLast = append(m.closedAtLast, ref)
	return nil
}

func (m *memUsageStore) UsageCoverageFrontiers(_ context.Context, _ time.Time) ([]store.UsageHole, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append(slices.Clone(m.holes), m.streams...), m.holesErr
}

func (m *memUsageStore) ReplaceUsageSettledWatermarks(_ context.Context, kinds []string, marks []store.UsageSettledWatermark) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.watermarks = slices.DeleteFunc(m.watermarks, func(w store.UsageSettledWatermark) bool { return slices.Contains(kinds, w.Kind) })
	m.watermarks = append(m.watermarks, marks...)
	m.watermarkWrites++
	return nil
}

func (m *memUsageStore) UsageSettledWatermarks(context.Context) ([]store.UsageSettledWatermark, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.watermarks), nil
}

func (m *memUsageStore) UsageLateWriteRecords(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lateWrites, nil
}

func (m *memUsageStore) AppRouterNamesSince(_ context.Context, id string, since time.Time) ([]string, error) {
	if m.routerHistory == nil {
		return nil, nil
	}
	return m.routerHistory(id, since)
}

func (m *memUsageStore) RecordAppEgressIdentity(_ context.Context, appID string, identity store.EgressIdentity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.egressIdentityRecords++
	if m.egressIdentityErr != nil {
		return m.egressIdentityErr
	}
	if m.egressIdentities == nil {
		m.egressIdentities = map[string]store.EgressIdentity{}
	}
	m.egressIdentities[appID] = identity
	return nil
}

type idleStreamClose struct {
	kind, source string
	active       []string
	through      time.Time
}

// UpsertUsageWindow mirrors PGStore's single transaction: the upsert hook
// sees every row before any is written, so one failure writes none of them
// and closes no stream.
func (m *memUsageStore) UpsertUsageWindow(_ context.Context, kind, source string, window time.Time, rows []store.HourlyRow) error {
	return m.upsertUsageRows(rows, &idleStreamClose{kind: kind, source: source, through: window})
}

func (m *memUsageStore) UpsertUsageHourly(ctx context.Context, row store.HourlyRow) error {
	return m.UpsertUsageRows(ctx, []store.HourlyRow{row})
}

func (m *memUsageStore) UpsertUsageRows(_ context.Context, rows []store.HourlyRow) error {
	return m.upsertUsageRows(rows, nil)
}

func (m *memUsageStore) upsertUsageRows(rows []store.HourlyRow, idle *idleStreamClose) error {
	for _, row := range rows {
		if m.upsert != nil {
			if err := m.upsert(row); err != nil {
				return err
			}
		}
		if idle != nil {
			idle.active = append(idle.active, row.ServiceID)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range rows {
		m.putRowLocked(row)
	}
	if idle != nil {
		m.idleClosed = append(m.idleClosed, *idle)
	}
	return nil
}

// JobsRunningBetween mirrors the SQL: started jobs that started before to and
// had not finished by from.
func (m *memUsageStore) JobsRunningBetween(_ context.Context, appID, _ string, from, to time.Time) ([]store.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.jobsErr != nil {
		return nil, m.jobsErr
	}
	var out []store.Job
	for _, j := range m.jobs[appID] {
		if j.StartedAt != nil && j.StartedAt.Before(to) && (j.FinishedAt == nil || j.FinishedAt.After(from)) {
			out = append(out, j)
		}
	}
	return out, nil
}

// CronRunsOverlapping mirrors the SQL: finished runs that started before to
// and ended after from.
func (m *memUsageStore) CronRunsOverlapping(_ context.Context, appID string, from, to time.Time) ([]store.CronRunRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cronRunsErr != nil {
		return nil, m.cronRunsErr
	}
	var out []store.CronRunRecord
	for _, run := range m.cronRuns[appID] {
		if !run.StartedAt.IsZero() && run.StartedAt.Before(to) && run.FinishedAt.After(from) {
			out = append(out, run)
		}
	}
	return out, nil
}

func (m *memUsageStore) ListRetiredUsageResources(_ context.Context, since time.Time) ([]store.RetiredUsageResource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.RetiredUsageResource
	for _, r := range m.retired {
		if !r.RetiredAt.Before(since) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memUsageStore) PruneRetiredUsageResources(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.retired[:0]
	for _, r := range m.retired {
		if !r.RetiredAt.Before(before) {
			kept = append(kept, r)
		}
	}
	pruned := int64(len(m.retired) - len(kept))
	m.retired = kept
	return pruned, nil
}

func (m *memUsageStore) CloseUsageSourceStreams(_ context.Context, ref store.UsageResourceRef, through time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed == nil {
		m.closed = map[store.UsageResourceRef]time.Time{}
	}
	m.closed[ref] = through
	return nil
}

func (m *memUsageStore) ResourceDisplayNames(_ context.Context, tenantID string, refs []store.ResourceDisplayName) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for _, r := range refs {
		key := store.ResourceDisplayNameKey(r.Kind, r.ID)
		if name := m.retained[tenantID][key]; name != "" {
			out[key] = name
		}
	}
	return out, nil
}

func (m *memUsageStore) RecordResourceDisplayNames(_ context.Context, tenantID string, records []store.ResourceDisplayName) error {
	if m.namesErr != nil && (m.namesFailTenant == "" || m.namesFailTenant == tenantID) {
		return m.namesErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.retained == nil {
		m.retained = map[string]map[string]string{}
	}
	if m.retained[tenantID] == nil {
		m.retained[tenantID] = map[string]string{}
	}
	for _, r := range records {
		m.retained[tenantID][store.ResourceDisplayNameKey(r.Kind, r.ID)] = r.Name
		m.recorded = append(m.recorded, r)
	}
	return nil
}

func (m *memUsageStore) SandboxUsageMetadata(_ context.Context, _ string, sandboxIDs []string) (map[string]store.SandboxUsageMetadata, error) {
	if m.sandboxErr != nil {
		return nil, m.sandboxErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]store.SandboxUsageMetadata{}
	for _, id := range sandboxIDs {
		if metadata, ok := m.sandboxMetadata[id]; ok {
			out[id] = metadata
		}
	}
	return out, nil
}

func (m *memUsageStore) LiveSandboxSnapshotIDs(_ context.Context, _ string, ids []string, _ time.Time) ([]string, error) {
	return m.among(m.liveSnapshots, ids)
}

func (m *memUsageStore) ExistingAgentSessionIDs(_ context.Context, _ string, ids []string) ([]string, error) {
	return m.among(m.sessions, ids)
}

func (m *memUsageStore) among(existing, ids []string) ([]string, error) {
	if m.inventoryErr != nil {
		return nil, m.inventoryErr
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !slices.Contains(existing, id) }), nil
}

// DiskUsageForWindow / LatestDiskUsageWindow back the store-derived disk
// meter (ADR082 D9), which reads control-plane rows rather than Prometheus.
func (m *memUsageStore) DiskUsageForWindow(_ context.Context, from, _ time.Time) ([]store.DiskUsageRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.diskRows[from.UTC()], nil
}

func (m *memUsageStore) LatestDiskUsageWindow(_ context.Context) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest time.Time
	found := false
	for key, row := range m.rows {
		if row.Kind != store.UsageKindDiskGBSeconds {
			continue
		}
		if !found || key.windowStart.After(latest) {
			latest, found = key.windowStart, true
		}
	}
	return latest, found, nil
}

func (m *memUsageStore) RecordUsageSourceHealth(_ context.Context, records []store.UsageSourceRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthRecords = append(m.healthRecords, records...)
	m.healthWrites++
	return nil
}

func (m *memUsageStore) ReconcileUsageSourceStreams(_ context.Context, _ []store.UsageResourceRef, _ time.Time) error {
	return nil
}

func (m *memUsageStore) CurrentUsageCoverage(_ context.Context, _ string, _ time.Time) (store.UsageCoverage, error) {
	return m.coverage, m.coverageErr
}

type usageKey struct {
	resourceKind          string
	serviceID, kind, tier string
	windowStart           time.Time
}

type monthKey struct {
	resourceKind          string
	serviceID, kind, tier string
	month                 time.Time // first of the calendar month (UTC)
}

type monthlyVal struct {
	workspaceID  string
	resourceKind string
	quantity     int64
}

// storageShown is store.storageShown for the in-memory store.
func (m *memUsageStore) storageShown(kind string, at time.Time) bool {
	from := m.storageCapacityBilledFrom
	switch kind {
	case store.UsageKindStorageCapacityGBSeconds:
		return from.IsZero() || at.Before(from)
	case store.UsageKindStorageGBSeconds:
		return !from.IsZero() && !at.Before(from)
	}
	return false
}

func newMemUsageStore(apps ...store.App) *memUsageStore {
	return &memUsageStore{
		apps:     apps,
		rows:     map[usageKey]store.HourlyRow{},
		monthly:  map[monthKey]monthlyVal{},
		latestBy: map[string]time.Time{},
	}
}

func TestUnavailableAppEgressSourcesRespectApplicability(t *testing.T) {
	static := unavailableAppEgressSources(false)
	if len(static) != 1 || static[0].Source != store.UsageSourceHTTP || static[0].State != store.UsageSourceUnavailable {
		t.Fatalf("static/unknown source witness: %+v", static)
	}
	service := unavailableAppEgressSources(true)
	if len(service) != 3 || service[0].Source != store.UsageSourceHTTP ||
		service[1].Source != store.UsageSourceWebSocket || service[2].Source != store.UsageSourceDirect {
		t.Fatalf("service source universe: %+v", service)
	}
}

func TestEgressQuerySourcesMatchPersistedVocabulary(t *testing.T) {
	cases := []struct{ got, want string }{
		{string(egressquery.HTTP), store.UsageSourceHTTP},
		{string(egressquery.WebSocket), store.UsageSourceWebSocket},
		{string(egressquery.Direct), store.UsageSourceDirect},
		{string(egressquery.Postgres), store.UsageSourcePostgres},
		{string(egressquery.KeyValue), store.UsageSourceKeyValue},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("egress source %q does not match persisted %q", tc.got, tc.want)
		}
	}
}

func (m *memUsageStore) ListBuildSourceCarriers(context.Context) ([]store.App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.carriers, nil
}

func (m *memUsageStore) ListWorkspaceApps(_ context.Context, tenantID string) ([]store.App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.appsErr != nil {
		return nil, m.appsErr
	}
	var out []store.App
	for _, app := range slices.Concat(m.apps, m.carriers) {
		if app.TenantID == tenantID {
			out = append(out, app)
		}
	}
	return out, nil
}

func (m *memUsageStore) ListApps(_ context.Context) ([]store.App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appsLists++
	if m.appsErr != nil {
		return nil, m.appsErr
	}
	return m.apps, nil
}

func (m *memUsageStore) putRowLocked(row store.HourlyRow) {
	row.ResourceKind = store.NormalizeResourceKind(row.ResourceKind)
	k := usageKey{row.ResourceKind, row.ServiceID, row.Kind, row.Tier, row.WindowStart.UTC().Truncate(time.Hour)}
	m.rows[k] = row
	resourceID := row.ResourceKind + "/" + row.ServiceID + "/" + row.Kind
	if row.WindowStart.After(m.latestBy[resourceID]) {
		m.latestBy[resourceID] = row.WindowStart
	}
}

func (m *memUsageStore) LatestUsageWindow(_ context.Context, resourceKind, serviceID, kind string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.latestBy[store.NormalizeResourceKind(resourceKind)+"/"+serviceID+"/"+kind], nil
}

func (m *memUsageStore) AgentModelEstimates(context.Context, string, time.Time) (map[string]store.AgentModelEstimate, error) {
	return m.estimates, nil
}

// UsageMonthToDate mirrors PGStore's two-table read: hourly rows in
// [monthStart, now) plus the month's usage_monthly aggregate, summed.
func (m *memUsageStore) UsageMonthToDate(_ context.Context, workspaceID string, now time.Time) ([]store.UsageSummaryRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	type summaryKey struct {
		svc, kind, tier, resourceKind string
		unbilled                      bool
	}
	totals := map[summaryKey]int64{}
	for k, row := range m.rows {
		if row.WorkspaceID != workspaceID {
			continue
		}
		ws := k.windowStart.UTC()
		if ws.Before(monthStart) || !ws.Before(now) {
			continue
		}
		sandboxUsage := k.kind == store.UsageKindSandboxCPUSeconds || k.kind == store.UsageKindSandboxMemoryGBSeconds
		unbilled := sandboxUsage && (m.sandboxUsageBilledFrom.IsZero() || ws.Before(m.sandboxUsageBilledFrom)) ||
			m.storageShown(k.kind, ws)
		key := summaryKey{k.serviceID, k.kind, k.tier, row.ResourceKind, unbilled}
		totals[key] += row.Quantity
	}
	for k, v := range m.monthly {
		if v.workspaceID != workspaceID || !k.month.Equal(monthStart) {
			continue
		}
		key := summaryKey{k.serviceID, k.kind, k.tier, v.resourceKind, m.storageShown(k.kind, k.month)}
		totals[key] += v.quantity
	}
	out := make([]store.UsageSummaryRow, 0, len(totals))
	for key, total := range totals {
		if key.kind != store.UsageKindInstanceSeconds && total == 0 {
			continue
		}
		out = append(out, store.UsageSummaryRow{
			ServiceID:    key.svc,
			Kind:         key.kind,
			Tier:         key.tier,
			ResourceKind: key.resourceKind,
			Total:        total,
			Unbilled:     key.unbilled,
		})
	}
	// PGStore's ORDER BY, so a test reads lines in the order production does.
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.ServiceID != b.ServiceID:
			return a.ServiceID < b.ServiceID
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		case a.Tier != b.Tier:
			return a.Tier < b.Tier
		case a.ResourceKind != b.ResourceKind:
			return a.ResourceKind < b.ResourceKind
		}
		return a.Unbilled && !b.Unbilled
	})
	return out, nil
}

// CompactUsage mirrors PGStore's compaction: fold hourly rows older than
// before into the monthly map additively, then delete them. It also records
// the boundary so tests can assert what the loop asked for.
func (m *memUsageStore) CompactUsage(_ context.Context, before time.Time) (store.UsageCompaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.compacts = append(m.compacts, before)
	var res store.UsageCompaction
	months := map[time.Time]bool{}
	for k, row := range m.rows {
		if !k.windowStart.Before(before) {
			continue
		}
		ws := k.windowStart.UTC()
		month := time.Date(ws.Year(), ws.Month(), 1, 0, 0, 0, 0, time.UTC)
		mk := monthKey{k.resourceKind, k.serviceID, k.kind, k.tier, month}
		m.monthly[mk] = monthlyVal{
			workspaceID:  row.WorkspaceID,
			resourceKind: row.ResourceKind,
			quantity:     m.monthly[mk].quantity + row.Quantity,
		}
		delete(m.rows, k)
		months[month] = true
		res.HourlyRows++
	}
	res.Months = int64(len(months))
	return res, nil
}

// compactCalls returns the boundaries CompactUsage was invoked with.
func (m *memUsageStore) compactCalls() []time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]time.Time(nil), m.compacts...)
}

// --- Prometheus fake ---

func fakeProm(value float64) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := "0"
		if isEgressHealthQuery(r.URL.Query().Get("query")) {
			v = "1"
		} else if value > 0 {
			v = strconv.FormatFloat(value, 'f', -1, 64)
		}
		resp := map[string]any{
			"status": "success",
			"data": map[string]any{
				"resultType": "vector",
				"result": []map[string]any{
					{"value": []any{float64(time.Now().Unix()), v}},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

// appMeterClient returns the projected private App behind one store row. Its
// missing Ingress is a real public-egress zero, while Jobs can still be listed
// for the build meter in the same fake client.
func appMeterClient(t *testing.T, app store.App) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	projected := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name:      app.TenantID + "-" + app.Name,
		Namespace: "default",
		Labels:    map[string]string{store.LabelAppID: app.ID},
	}}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(projected).Build()
}

func publicAppMeterClient(t *testing.T, app store.App, crName, backend string, hosts ...string) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = networkingv1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	class := "traefik"
	pathType := networkingv1.PathTypePrefix
	projected := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      crName,
			Namespace: "default",
			Labels:    map[string]string{store.LabelAppID: app.ID},
		},
		Spec: appv1alpha1.AppSpec{Host: hosts[0], Hosts: hosts[1:]},
	}
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: projected.Name, Namespace: "default"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &class},
	}
	for _, host := range hosts {
		ingress.Spec.Rules = append(ingress.Spec.Rules, networkingv1.IngressRule{
			Host: host,
			IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{
					Path:     "/",
					PathType: &pathType,
					Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
						Name: backend,
					}},
				}},
			}},
		})
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(projected, ingress).Build()
}

// isEgressHealthQuery tells a fake Prometheus an egress health product from a
// byte read: every health product rejects a counter reset, and no byte read
// does. A byte read names up{job="traefik"} for its new-series guard
// (w6/m455), and an SNI source's reads a process start's min_over_time
// (w6/155).
func isEgressHealthQuery(query string) bool {
	return strings.Contains(query, "resets(")
}

func TestQueryEgressBytesUsesExactRoutersForSharedBackend(t *testing.T) {
	var mu sync.Mutex
	var gotQueries []string
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		mu.Lock()
		gotQueries = append(gotQueries, query)
		mu.Unlock()
		value := "1"
		switch {
		case strings.Contains(query, "traefik_router_responses_bytes_total"):
			value = "42"
		case strings.Contains(query, "bex_websocket_egress_bytes_total"):
			value = "3"
		case strings.Contains(query, "bex_app_direct_egress_bytes_total"):
			value = "5"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()

	app := store.App{ID: "srv-static", TenantID: "tea-one", Name: "static"}
	cl := publicAppMeterClient(t, app, "tea-one-static", "shared-static-server", "site.onbex.co", "www.example.com")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, nil, prom.URL, prom.Client())

	quantity, _, ok, err := svc.queryEgressBytesEvidence(context.Background(), app, time.Now().Add(-time.Hour), time.Now())
	if err != nil || !ok || quantity != 50 {
		t.Fatalf("queryEgressBytesEvidence: got quantity=%d ok=%v err=%v, want 50/true", quantity, ok, err)
	}
	mu.Lock()
	gotQuery := strings.Join(gotQueries, "\n")
	mu.Unlock()
	for _, exact := range []string{
		"default-tea-one-static-site-onbex-co@kubernetes",
		"default-tea-one-static-www-example-com@kubernetes",
	} {
		if !strings.Contains(gotQuery, exact) {
			t.Errorf("query %q is missing exact router %q", gotQuery, exact)
		}
	}
	if !strings.Contains(gotQuery, `increase(traefik_router_responses_bytes_total`) {
		t.Errorf("query does not use Prometheus reset-safe increase(): %q", gotQuery)
	}
	// w6/m455: the meter bills a router series that starts inside the hour
	// from zero (egressquery.Billed), guarded by a scrape of its target.
	if !strings.Contains(gotQuery, `[30s] offset 3600s)) and on(instance) (max_over_time(up{job="traefik"}[30s] offset 3600s) == 1)`) {
		t.Errorf("the HTTP source is not billed with the new-series rule: %q", gotQuery)
	}
	if strings.Contains(gotQuery, `service=~`) || strings.Contains(gotQuery, `.*`) {
		t.Errorf("query retained a broad service matcher: %q", gotQuery)
	}
}

func TestRemovedRouterTrafficMatchesMetricsAndMetersOnce(t *testing.T) {
	for _, keepRouter := range []bool{true, false} {
		t.Run(fmt.Sprintf("has-current-router=%v", keepRouter), func(t *testing.T) {
			ctx := context.Background()
			window := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
			end := window.Add(time.Hour)
			app := store.App{ID: "srv-fixture", TenantID: "tea-fixture", Name: "meter", CreatedAt: window}
			crName := app.TenantID + "-" + app.Name
			removed := "default-" + crName + "-retired-example-com@kubernetes"
			current := "default-" + crName + "-current-example-com@kubernetes"
			st := newMemUsageStore(app)
			st.routerHistory = func(id string, since time.Time) ([]string, error) {
				if id != app.ID || !since.Equal(window) {
					t.Errorf("history read = %q %s, want %q %s", id, since, app.ID, window)
				}
				if keepRouter {
					return []string{current, removed, removed}, nil
				}
				return []string{removed, removed}, nil
			}
			routerNames := []string{removed}
			client := appMeterClient(t, app)
			if keepRouter {
				routerNames = append(routerNames, current, "web-"+current)
				client = publicAppMeterClient(t, app, crName, crName, "current.example.com")
			}
			wantMatcher := egressquery.RouterMatcher(routerNames)
			prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query().Get("query")
				value := 0
				if isEgressHealthQuery(query) {
					value = 1
				} else {
					if strings.Contains(query, "traefik_router_responses_bytes_total") {
						if !strings.Contains(query, wantMatcher) {
							t.Errorf("HTTP query lacks exact deduplicated router matcher %q: %s", wantMatcher, query)
						}
						value += 420
						if keepRouter {
							value += 80
						}
					}
					if strings.Contains(query, "bex_websocket_egress_bytes_total") {
						value += 37
					}
					if strings.Contains(query, "bex_app_direct_egress_bytes_total") {
						value += 5
					}
				}
				if r.URL.Path == "/api/v1/query_range" {
					number := func(name string) int64 {
						n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
						return n
					}
					var points []string
					for at := number("start"); at <= number("end"); at += number("step") {
						points = append(points, fmt.Sprintf(`[%d,"%d"]`, at, value))
					}
					fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(points, ","))
					return
				}
				fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[%d,"%d"]}]}}`, end.Unix(), value)
			}))
			t.Cleanup(prom.Close)
			base := &core.Base{Client: client, Namespace: "default", Clock: func() time.Time { return end.Add(time.Hour) }}
			meter := NewService(base, st, prom.URL, prom.Client())
			meter.catchUpAppMeterThrough(ctx, app, store.UsageKindEgressBytes, window)
			if meter.processAppMeterWindowResult(ctx, app, store.UsageKindEgressBytes, window) != appMeterWindowSuccess {
				t.Fatal("reprocessed hour did not succeed")
			}
			key := usageKey{store.ResourceKindService, app.ID, store.UsageKindEgressBytes, "", window}
			recorded := st.rows[key].Quantity
			want := int64(462)
			if keepRouter {
				want += 80
			}
			if len(st.rows) != 1 || recorded != want {
				t.Fatalf("metered rows = %+v, want one row for %d bytes", st.rows, want)
			}
			chart := &metrics.Service{
				Base: base, RouterHistory: st,
				RequestMetrics: metrics.NewPrometheusRequestSource(prom.URL, prom.Client(), egressquery.NewReader(prom.URL, prom.Client())),
			}
			series, err := chart.Metrics(ctx, metrics.MetricQuery{
				App: crName, Metric: metrics.MetricBandwidth, Start: window, End: end, Resolution: time.Hour,
			})
			// The metered hour is the last point's: the first holds the hour before.
			if err != nil || len(series) != 1 || len(series[0].Points) != 2 || series[0].Points[1].Value != float64(recorded) {
				t.Errorf("Metrics series = %+v err=%v, want %d bytes in the metered hour", series, err, recorded)
			}
		})
	}
}

func TestEgressHistoryReadFailurePreservesCursorIncludingInitialization(t *testing.T) {
	for _, priorReading := range []bool{false, true} {
		t.Run(fmt.Sprintf("has-existing-cursor=%v", priorReading), func(t *testing.T) {
			ctx := context.Background()
			failed := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
			last := failed.Add(time.Hour)
			app := store.App{ID: "srv-meter", TenantID: "tea-fixture", Name: "meter", CreatedAt: failed}
			st := newMemUsageStore(app)
			if priorReading {
				app.CreatedAt = failed.Add(-time.Hour)
				err := st.UpsertUsageHourly(ctx, store.HourlyRow{
					WorkspaceID: app.TenantID, ServiceID: app.ID, ResourceKind: store.ResourceKindService,
					Kind: store.UsageKindEgressBytes, WindowStart: app.CreatedAt, Quantity: 8,
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			var attempted []time.Time
			st.routerHistory = func(_ string, since time.Time) ([]string, error) {
				attempted = append(attempted, since)
				return nil, errors.New("router history store unavailable")
			}
			meter := NewService(&core.Base{Client: appMeterClient(t, app), Namespace: "default"}, st, "", nil)
			meter.catchUpAppMeterThrough(ctx, app, store.UsageKindEgressBytes, last)
			latest, err := st.LatestUsageWindow(ctx, store.ResourceKindService, app.ID, store.UsageKindEgressBytes)
			if err != nil || len(attempted) != 1 || !attempted[0].Equal(failed) ||
				(priorReading && !latest.Equal(app.CreatedAt)) || (!priorReading && !latest.IsZero()) {
				t.Fatalf("history attempts = %v, latest = %s, err = %v", attempted, latest, err)
			}
			prom := fakeProm(0)
			t.Cleanup(prom.Close)
			meter = NewService(meter.Base, st, prom.URL, prom.Client())
			st.routerHistory = nil
			meter.catchUpAppMeterThrough(ctx, app, store.UsageKindEgressBytes, last)
			for _, hour := range []time.Time{failed, last} {
				if _, ok := st.rows[usageKey{store.ResourceKindService, app.ID, store.UsageKindEgressBytes, "", hour}]; !ok {
					t.Errorf("no row after retry of %s", hour)
				}
			}
		})
	}
}

func TestQueryEgressBytesEmptyVectorIsSuccessfulZero(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if query := r.URL.Query().Get("query"); isEgressHealthQuery(query) {
			_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"1"]}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[]}}`))
	}))
	defer prom.Close()
	app := store.App{ID: "srv-quiet", TenantID: "tea-one", Name: "quiet"}
	cl := publicAppMeterClient(t, app, "tea-one-quiet", "tea-one-quiet", "quiet.onbex.co")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, nil, prom.URL, prom.Client())

	quantity, _, ok, err := svc.queryEgressBytesEvidence(context.Background(), app, time.Now().Add(-time.Hour), time.Now())
	if err != nil || !ok || quantity != 0 {
		t.Fatalf("empty Prometheus vector: got quantity=%d ok=%v err=%v, want successful zero", quantity, ok, err)
	}
}

// The w1/m51 per-source hour gate: an unhealthy source is skipped (its
// possibly reset-inflated increase() never enters billing) while the healthy
// sources still record the hour — the old any-source-unhealthy-defers rule
// recorded nothing at all on prod (zero egress_bytes rows for July 2026,
// w1/034). Reverting to all-or-nothing deferral fails this test by name.
func TestQueryEgressBytesRecordsHealthySourcesAndSkipsUnhealthyOnes(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		value := "1"
		switch {
		case strings.Contains(query, "bex_websocket_meter_healthy"):
			value = "0" // the websocket source's health product fails this hour
		case strings.Contains(query, "increase(traefik_router_responses_bytes_total"):
			value = "1000"
		case strings.Contains(query, "increase(bex_websocket_egress_bytes_total"):
			value = "70000" // must NOT be billed — its source is unhealthy
		case strings.Contains(query, "increase(bex_app_direct_egress_bytes_total"):
			value = "500"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()
	app := store.App{ID: "srv-partial", TenantID: "tea-one", Name: "partial"}
	cl := publicAppMeterClient(t, app, "tea-one-partial", "tea-one-partial", "partial.onbex.co")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, nil, prom.URL, prom.Client())

	quantity, _, ok, err := svc.queryEgressBytesEvidence(context.Background(), app, time.Now().Add(-time.Hour), time.Now())
	if err != nil || !ok {
		t.Fatalf("partial source health must record the healthy remainder, not defer the hour: ok=%v err=%v", ok, err)
	}
	if quantity != 1500 {
		t.Fatalf("healthy-source sum: got %d, want 1500 (http 1000 + direct 500, websocket skipped)", quantity)
	}
}

// A transport failure is the retryable condition — the hour still defers.
func TestQueryEgressBytesDefersTheHourOnTransportErrors(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "prometheus is down", http.StatusBadGateway)
	}))
	defer prom.Close()
	app := store.App{ID: "srv-transport", TenantID: "tea-one", Name: "transport"}
	cl := publicAppMeterClient(t, app, "tea-one-transport", "tea-one-transport", "transport.onbex.co")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, nil, prom.URL, prom.Client())

	if quantity, _, ok, err := svc.queryEgressBytesEvidence(context.Background(), app, time.Now().Add(-time.Hour), time.Now()); (ok && err == nil) || quantity != 0 {
		t.Fatalf("transport failure must defer the hour: quantity=%d ok=%v err=%v", quantity, ok, err)
	}
}

// Every source unhealthy records a successful zero — the gap-free cursor
// advances; the hour is final, never retried (its samples cannot improve).
func TestQueryEgressBytesAllSourcesUnhealthyRecordsSuccessfulZero(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		value := "1"
		// Every source's up term fails, and the direct source, which has none
		// (w4/442), fails on its meter's health.
		if strings.Contains(query, "min_over_time(up{") || strings.Contains(query, "min_over_time(bex_egress_meter_healthy") {
			value = "0"
		}
		if strings.Contains(query, "increase(") {
			value = "9999" // must not leak into the sum
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()
	app := store.App{ID: "srv-dark", TenantID: "tea-one", Name: "dark"}
	cl := publicAppMeterClient(t, app, "tea-one-dark", "tea-one-dark", "dark.onbex.co")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, nil, prom.URL, prom.Client())

	quantity, _, ok, err := svc.queryEgressBytesEvidence(context.Background(), app, time.Now().Add(-time.Hour), time.Now())
	if err != nil || !ok || quantity != 0 {
		t.Fatalf("all-unhealthy hour must record a successful zero: quantity=%d ok=%v err=%v", quantity, ok, err)
	}
}

// --- Tests ---

func TestProcessWindowUpsertIdempotent(t *testing.T) {
	app := store.App{ID: "srv-001", TenantID: "tea-001", Name: "myapp", Tier: "starter"}
	st := newMemUsageStore(app)

	// Fake Prometheus returning 2.0 pods-worth of presence.
	prom := fakeProm(2.0)
	defer prom.Close()

	svc := &Service{
		Base:     &core.Base{},
		Store:    st,
		PromBase: prom.URL,
	}

	window := time.Date(2026, 7, 9, 10, 0, 0, 0, time.UTC)

	// First call.
	svc.processWindow(context.Background(), app, window)
	rowsBefore := len(st.rows)

	// Second call — same window.
	svc.processWindow(context.Background(), app, window)
	rowsAfter := len(st.rows)

	if rowsAfter != rowsBefore {
		t.Errorf("idempotent upsert: row count changed from %d to %d on re-run", rowsBefore, rowsAfter)
	}
}

func TestProcessWindowPersistsSuccessfulZeroAnchors(t *testing.T) {
	app := store.App{ID: "srv-zero", TenantID: "tea-zero", Name: "quiet", Tier: "starter"}
	st := newMemUsageStore(app)
	prom := fakeProm(0)
	defer prom.Close()

	cl := appMeterClient(t, app)
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())
	window := time.Date(2026, 7, 14, 10, 0, 0, 0, time.UTC)

	svc.processWindow(context.Background(), app, window)

	for _, kind := range store.AppMeterKinds {
		tier := ""
		if kind == store.UsageKindInstanceSeconds {
			tier = app.Tier
		}
		key := usageKey{store.ResourceKindService, app.ID, kind, tier, window}
		st.mu.Lock()
		row, ok := st.rows[key]
		st.mu.Unlock()
		if !ok || row.Quantity != 0 {
			t.Errorf("%s zero anchor: want present quantity=0, got %+v (present=%v)", kind, row, ok)
		}
	}

	// Zero egress/build rows are collector coverage anchors, not new API
	// entries. Preserve the existing summary behavior while instance_seconds
	// keeps its zero row for suspended/tiered services.
	rows, err := st.UsageMonthToDate(context.Background(), app.TenantID, window.Add(time.Hour))
	if err != nil {
		t.Fatalf("UsageMonthToDate: %v", err)
	}
	if len(rows) != 1 || rows[0].Kind != store.UsageKindInstanceSeconds || rows[0].Total != 0 {
		t.Fatalf("zero summary rows: want only instance_seconds=0, got %+v", rows)
	}
}

func TestProcessWindowUnavailableSourcesWriteNoFakeZero(t *testing.T) {
	app := store.App{ID: "srv-fail", TenantID: "tea-fail", Name: "unavailable", Tier: "starter"}
	st := newMemUsageStore(app)
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "temporary", http.StatusServiceUnavailable)
	}))
	defer prom.Close()

	// A nil Kubernetes client is unavailable, not a successful empty Job list.
	svc := NewService(&core.Base{}, st, prom.URL, prom.Client())
	svc.processWindow(context.Background(), app, time.Date(2026, 7, 14, 10, 0, 0, 0, time.UTC))

	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.rows) != 0 {
		t.Fatalf("unavailable sources wrote fake zero rows: %+v", st.rows)
	}
}

func TestAppMeterCatchUpRetriesFailedMeterWithoutBlockingHealthyMeters(t *testing.T) {
	app := store.App{ID: "srv-retry", TenantID: "tea-retry", Name: "retry", Tier: "starter"}
	st := newMemUsageStore(app)
	prom := fakeProm(0)
	defer prom.Close()

	cl := appMeterClient(t, app)
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())

	previous := time.Date(2026, 7, 14, 8, 0, 0, 0, time.UTC)
	for _, kind := range store.AppMeterKinds {
		tier := ""
		if kind == store.UsageKindInstanceSeconds {
			tier = app.Tier
		}
		if err := st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: app.TenantID, ServiceID: app.ID, ResourceKind: store.ResourceKindService,
			Kind: kind, Tier: tier, WindowStart: previous,
		}); err != nil {
			t.Fatalf("seed %s: %v", kind, err)
		}
	}

	var failMu sync.Mutex
	failed := false
	st.upsert = func(row store.HourlyRow) error {
		failMu.Lock()
		defer failMu.Unlock()
		if !failed && row.Kind == store.UsageKindEgressBytes && row.WindowStart.Equal(previous.Add(time.Hour)) {
			failed = true
			return errors.New("temporary store failure")
		}
		return nil
	}

	// Egress fails at 09:00. Instance/build must still advance to 09:00.
	svc.catchUpAppThrough(context.Background(), app, previous.Add(time.Hour))
	for _, kind := range []string{store.UsageKindInstanceSeconds, store.UsageKindBuildSeconds} {
		latest, err := st.LatestUsageWindow(context.Background(), store.ResourceKindService, app.ID, kind)
		if err != nil || !latest.Equal(previous.Add(time.Hour)) {
			t.Errorf("healthy %s cursor: want 09:00, got %v (err=%v)", kind, latest, err)
		}
	}
	egressLatest, _ := st.LatestUsageWindow(context.Background(), store.ResourceKindService, app.ID, store.UsageKindEgressBytes)
	if !egressLatest.Equal(previous) {
		t.Fatalf("failed egress cursor advanced: want %v, got %v", previous, egressLatest)
	}

	// The next pass retries egress 09:00 before 10:00, while healthy meters add
	// only their new 10:00 row. Idempotent keys leave a complete 3x3 grid.
	svc.catchUpAppThrough(context.Background(), app, previous.Add(2*time.Hour))
	for _, kind := range store.AppMeterKinds {
		latest, err := st.LatestUsageWindow(context.Background(), store.ResourceKindService, app.ID, kind)
		if err != nil || !latest.Equal(previous.Add(2*time.Hour)) {
			t.Errorf("%s cursor after retry: want 10:00, got %v (err=%v)", kind, latest, err)
		}
	}
	st.mu.Lock()
	rowCount := len(st.rows)
	st.mu.Unlock()
	if rowCount != 9 {
		t.Fatalf("rows after retry: want 3 meters x 3 windows = 9, got %d", rowCount)
	}
}

func TestAppMeterCatchUpStartsAtAppCreationHour(t *testing.T) {
	created := time.Date(2026, 7, 14, 9, 30, 0, 0, time.UTC)
	app := store.App{
		ID: "srv-new", TenantID: "tea-new", Name: "new-app", Tier: "starter", CreatedAt: created,
	}
	st := newMemUsageStore(app)
	prom := fakeProm(0)
	defer prom.Close()

	cl := appMeterClient(t, app)
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())

	svc.catchUpAppThrough(context.Background(), app, created.Truncate(time.Hour).Add(time.Hour))

	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.rows) != 6 {
		t.Fatalf("new App rows: want 3 meters x creation/current hours = 6, got %d", len(st.rows))
	}
	for key := range st.rows {
		if key.windowStart.Before(created.Truncate(time.Hour)) {
			t.Errorf("synthetic pre-creation row: %+v", key)
		}
	}
}

func TestEgressCatchUpRecordsUnhealthyHoursAsZerosButRetriesTransportGaps(t *testing.T) {
	created := time.Date(2026, 7, 16, 8, 0, 0, 0, time.UTC)
	app := store.App{
		ID: "srv-origin", TenantID: "tea-origin", Name: "origin", Tier: "starter", CreatedAt: created,
	}
	st := newMemUsageStore(app)
	// The w1/m51 trichotomy along the cursor: health-failed hours (08:00,
	// 09:00 — every source's health product is 0) are FINAL and record
	// successful zeros (a past hour's samples never improve, w1/034);
	// measurable 10:00 records; a TRANSPORT-failed 11:00 (Prometheus 502) is
	// the retryable class and must stop the cursor before otherwise-healthy
	// 12:00 — the no-gap retry contract now applies to transport only.
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at, _ := strconv.ParseInt(r.URL.Query().Get("time"), 10, 64)
		queryAt := time.Unix(at, 0).UTC()
		if queryAt.Equal(created.Add(4 * time.Hour)) { // the 11:00 window queries at 12:00
			http.Error(w, "prometheus is down", http.StatusBadGateway)
			return
		}
		healthy := queryAt.Equal(created.Add(3*time.Hour)) || queryAt.Equal(created.Add(5*time.Hour))
		value := "0"
		if isEgressHealthQuery(r.URL.Query().Get("query")) {
			if healthy {
				value = "1"
			}
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()

	cl := publicAppMeterClient(t, app, "tea-origin-app", "tea-origin-app", "origin.onbex.co")
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())

	svc.catchUpAppMeterThrough(context.Background(), app, store.UsageKindEgressBytes, created.Add(2*time.Hour))
	latest, err := st.LatestUsageWindow(context.Background(), store.ResourceKindService, app.ID, store.UsageKindEgressBytes)
	if err != nil || !latest.Equal(created.Add(2*time.Hour)) {
		t.Fatalf("cursor after first pass: want 10:00, got %v (err=%v)", latest, err)
	}
	for hour := 0; hour <= 2; hour++ {
		st.mu.Lock()
		row, present := st.rows[usageKey{store.ResourceKindService, app.ID, store.UsageKindEgressBytes, "", created.Add(time.Duration(hour) * time.Hour)}]
		st.mu.Unlock()
		if !present || row.Quantity != 0 {
			t.Fatalf("hour +%dh: want a recorded zero row, got present=%v row=%+v", hour, present, row)
		}
	}

	svc.catchUpAppMeterThrough(context.Background(), app, store.UsageKindEgressBytes, created.Add(4*time.Hour))
	latest, err = st.LatestUsageWindow(context.Background(), store.ResourceKindService, app.ID, store.UsageKindEgressBytes)
	if err != nil || !latest.Equal(created.Add(2*time.Hour)) {
		t.Fatalf("transport gap advanced cursor: want 10:00, got %v (err=%v)", latest, err)
	}
	st.mu.Lock()
	_, skippedGap := st.rows[usageKey{store.ResourceKindService, app.ID, store.UsageKindEgressBytes, "", created.Add(4 * time.Hour)}]
	st.mu.Unlock()
	if skippedGap {
		t.Fatal("12:00 egress row was written across the transport-failed 11:00 window")
	}
}

func TestEgressCatchUpDoesNotSkipInitialStoreFailure(t *testing.T) {
	created := time.Date(2026, 7, 16, 8, 0, 0, 0, time.UTC)
	app := store.App{ID: "srv-store", TenantID: "tea-store", Name: "store", CreatedAt: created}
	st := newMemUsageStore(app)
	var attempted []time.Time
	st.upsert = func(row store.HourlyRow) error {
		if row.Kind == store.UsageKindEgressBytes {
			attempted = append(attempted, row.WindowStart)
			return errors.New("store unavailable")
		}
		return nil
	}
	prom := fakeProm(0)
	defer prom.Close()
	cl := appMeterClient(t, app)
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())

	svc.catchUpAppMeterThrough(context.Background(), app, store.UsageKindEgressBytes, created.Add(2*time.Hour))
	if len(attempted) != 1 || !attempted[0].Equal(created) {
		t.Fatalf("initial store failure was skipped: attempts=%v, want only %v", attempted, created)
	}
}

func TestMonthToDateBoundary(t *testing.T) {
	// Two rows: one in June, one in July. A query for July should only see the
	// July row.
	app := store.App{ID: "srv-002", TenantID: "tea-002", Name: "myapp", Tier: "free"}
	st := newMemUsageStore(app)

	june := time.Date(2026, 6, 30, 23, 0, 0, 0, time.UTC)
	july := time.Date(2026, 7, 1, 1, 0, 0, 0, time.UTC)

	_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: "tea-002", ServiceID: "srv-002",
		Kind: store.UsageKindInstanceSeconds, Tier: "free",
		WindowStart: june, Quantity: 3600,
	})
	_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: "tea-002", ServiceID: "srv-002",
		Kind: store.UsageKindInstanceSeconds, Tier: "free",
		WindowStart: july, Quantity: 7200,
	})

	nowJuly := time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC)
	rows, err := st.UsageMonthToDate(context.Background(), "tea-002", nowJuly)
	if err != nil {
		t.Fatalf("UsageMonthToDate: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0].Total != 7200 {
		t.Errorf("expected 7200 (July only), got %d", rows[0].Total)
	}
}

func TestMonthToDateEmptyMonth(t *testing.T) {
	app := store.App{ID: "srv-003", TenantID: "tea-003", Name: "myapp", Tier: "free"}
	st := newMemUsageStore(app)

	rows, err := st.UsageMonthToDate(context.Background(), "tea-003", time.Now().UTC())
	if err != nil {
		t.Fatalf("empty month: unexpected error: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("empty month: expected 0 rows, got %d", len(rows))
	}
}

func TestSummariseKeepsSameNameResourceKindsSeparate(t *testing.T) {
	rows := []store.UsageSummaryRow{
		{ServiceID: "shared", ResourceKind: store.ResourceKindPostgres, Kind: store.UsageKindInstanceSeconds, Tier: "free", Total: 3600},
		{ServiceID: "shared", ResourceKind: store.ResourceKindKeyValue, Kind: store.UsageKindInstanceSeconds, Tier: "free", Total: 1800},
	}

	summary := summarise("tea-shared", rows)
	if len(summary.Services) != 2 {
		t.Fatalf("same-name resources: want 2 service entries, got %+v", summary.Services)
	}
	totals := map[string]int64{}
	for _, resource := range summary.Services {
		if len(resource.Rows) != 1 {
			t.Fatalf("%s rows merged: %+v", resource.ResourceKind, resource.Rows)
		}
		totals[resource.ResourceKind] = resource.Rows[0].Total
	}
	if totals[store.ResourceKindPostgres] != 3600 || totals[store.ResourceKindKeyValue] != 1800 {
		t.Errorf("same-name totals merged or mislabeled: %+v", totals)
	}
}

func TestCatchUpFillsMissedWindows(t *testing.T) {
	app := store.App{ID: "srv-004", TenantID: "tea-004", Name: "catchupapp", Tier: "starter"}
	st := newMemUsageStore(app)

	prom := fakeProm(1.0)
	defer prom.Close()

	svc := &Service{
		Base:     &core.Base{},
		Store:    st,
		PromBase: prom.URL,
	}

	// Simulate that the loop was last alive 3h ago: seed one row at -3h.
	past := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: "tea-004", ServiceID: "srv-004",
		Kind: store.UsageKindInstanceSeconds, Tier: "starter",
		WindowStart: past, Quantity: 3600,
	})

	svc.catchUp(context.Background())

	// The catch-up should have added rows for the 2 missed hours.
	total := 0
	for k := range st.rows {
		if k.serviceID == "srv-004" {
			total++
		}
	}
	// Expect the original + at least 2 new windows.
	if total < 3 {
		t.Errorf("catch-up: expected ≥3 rows (original + 2 catch-up), got %d", total)
	}
}

func TestCatchUpIsIdempotent(t *testing.T) {
	app := store.App{ID: "srv-005", TenantID: "tea-005", Name: "idempapp", Tier: "free"}
	st := newMemUsageStore(app)

	prom := fakeProm(0.5)
	defer prom.Close()

	svc := &Service{
		Base:     &core.Base{},
		Store:    st,
		PromBase: prom.URL,
	}

	svc.catchUp(context.Background())
	rowsAfterFirst := len(st.rows)

	svc.catchUp(context.Background())
	rowsAfterSecond := len(st.rows)

	if rowsAfterSecond != rowsAfterFirst {
		t.Errorf("catch-up idempotent: row count changed %d→%d on second run", rowsAfterFirst, rowsAfterSecond)
	}
}

func TestCompactBoundaryDefaultRetention(t *testing.T) {
	// Clock mid-July, default hot window (3 months) → July, June, May stay
	// hourly; the boundary is May 1 (well clear of the 48 h clamp).
	st := newMemUsageStore()
	svc := &Service{
		Base:  &core.Base{Clock: fixedClock()},
		Store: st,
	}

	svc.compact(context.Background())

	calls := st.compactCalls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 CompactUsage call, got %d", len(calls))
	}
	want := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if !calls[0].Equal(want) {
		t.Errorf("boundary: want %v, got %v", want, calls[0])
	}
}

func TestCompactBoundaryClampedToCatchupLimit(t *testing.T) {
	// Retention 1 month with the clock just past a month boundary: the hot
	// window alone would compact everything before July 1, but the rollup's
	// catch-up can rewrite any window in the last 48 h — the boundary must
	// stay at or behind now-48h so re-metered windows are never
	// double-counted. The emitter-floor clamp (see
	// TestCompactBoundaryStaysBehindEmitterFloor) binds earlier still here:
	// the month containing now-34d starts 2026-05-01, which is the boundary.
	// It satisfies the catch-up clamp it supersedes (2026-05-01 is behind
	// now-48h), so no rewritable window is ever folded.
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	st := newMemUsageStore()
	svc := &Service{
		Base:            &core.Base{Clock: clockAt(now)},
		Store:           st,
		RetentionMonths: 1,
	}

	svc.compact(context.Background())

	calls := st.compactCalls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 CompactUsage call, got %d", len(calls))
	}
	want := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if !calls[0].Equal(want) {
		t.Errorf("boundary: want clamp %v, got %v", want, calls[0])
	}
	if calls[0].After(now.Add(-catchupLimit)) {
		t.Errorf("boundary %v is inside the catch-up window (after %v)", calls[0], now.Add(-catchupLimit))
	}
}

func TestCompactBoundaryStaysBehindEmitterFloor(t *testing.T) {
	// Retention below the default, clock 2026-04-01: the hot window alone
	// would compact everything before March (retention 2) or before
	// now-48h (retention 1), folding February rows the billing emitter may
	// still export — its floor is now-34d (billing.BackfillHorizon), so
	// February is exportable until late March. CompactUsage folds by
	// window alone, pending rows included, and the outbox read,
	// UsageBefore and settle read hourly rows only: folding February
	// would delete a still-pending row before it ships and drop it from
	// its month's allowance count. The boundary must stay at the start of
	// the month containing the floor (2026-02-01), so no month holding a
	// still-exportable row is ever folded.
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	want := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, retention := range []int{1, 2} {
		st := newMemUsageStore()
		svc := &Service{
			Base:            &core.Base{Clock: clockAt(now)},
			Store:           st,
			RetentionMonths: retention,
		}
		svc.compact(context.Background())
		calls := st.compactCalls()
		if len(calls) != 1 {
			t.Fatalf("retention %d: expected 1 CompactUsage call, got %d", retention, len(calls))
		}
		if !calls[0].Equal(want) {
			t.Errorf("retention %d: boundary: want %v (start of the emitter floor's month), got %v",
				retention, want, calls[0])
		}
	}
}

func TestCompactFoldsOldMonthsAndPurges(t *testing.T) {
	// Rows in April (2 rows, one kind), May, and July, clock mid-July with the
	// default window (May–July hot): only April compacts; May and July hourly
	// rows are untouched. Re-running is a no-op.
	st := newMemUsageStore()
	seed := func(ws time.Time, qty int64) {
		_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: "tea-001", ServiceID: "srv-001",
			Kind: store.UsageKindInstanceSeconds, Tier: "starter",
			WindowStart: ws, Quantity: qty,
		})
	}
	seed(time.Date(2026, 4, 10, 8, 0, 0, 0, time.UTC), 3600)
	seed(time.Date(2026, 4, 20, 9, 0, 0, 0, time.UTC), 1800)
	seed(time.Date(2026, 5, 2, 8, 0, 0, 0, time.UTC), 900)
	seed(time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC), 450)

	svc := &Service{
		Base:  &core.Base{Clock: fixedClock()},
		Store: st,
	}
	svc.compact(context.Background())

	st.mu.Lock()
	hourlyLeft, monthlyRows := len(st.rows), len(st.monthly)
	april := st.monthly[monthKey{store.ResourceKindService, "srv-001", store.UsageKindInstanceSeconds, "starter", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)}]
	st.mu.Unlock()

	if hourlyLeft != 2 {
		t.Errorf("hourly rows left: want 2 (May + July), got %d", hourlyLeft)
	}
	if monthlyRows != 1 {
		t.Errorf("monthly rows: want 1 (April), got %d", monthlyRows)
	}
	if april.quantity != 5400 {
		t.Errorf("April aggregate: want 5400, got %d", april.quantity)
	}

	// Idempotency: a second pass finds nothing older than the boundary.
	svc.compact(context.Background())
	st.mu.Lock()
	hourlyAfter, aprilAfter := len(st.rows), st.monthly[monthKey{store.ResourceKindService, "srv-001", store.UsageKindInstanceSeconds, "starter", time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)}]
	st.mu.Unlock()
	if hourlyAfter != hourlyLeft || aprilAfter.quantity != 5400 {
		t.Errorf("re-run not a no-op: hourly %d→%d, April %d→%d", hourlyLeft, hourlyAfter, april.quantity, aprilAfter.quantity)
	}
}

func TestPeriodQueryIdenticalAcrossCompaction(t *testing.T) {
	// The boundary-crossing invariant (t005/t006): a period query for an old
	// month returns the same totals before and after that month is compacted.
	st := seedStore() // two July rows for tea-001
	_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: "tea-001", ServiceID: "srv-001",
		Kind: store.UsageKindInstanceSeconds, Tier: "starter",
		WindowStart: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Quantity: 7200,
	})
	svc := svcWithTenant(st, "tea-001")
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice"})

	marchEnd := time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC)
	before, err := svc.monthToDateAt(ctx, "", "2026-03", marchEnd)
	if err != nil {
		t.Fatalf("pre-compaction query: %v", err)
	}

	svc.compact(ctx) // clock is July 15 → March is outside the hot window

	after, err := svc.monthToDateAt(ctx, "", "2026-03", marchEnd)
	if err != nil {
		t.Fatalf("post-compaction query: %v", err)
	}
	if len(before.Services) != 1 || len(after.Services) != 1 {
		t.Fatalf("services: want 1 before and after, got %d / %d", len(before.Services), len(after.Services))
	}
	br, ar := before.Services[0].Rows, after.Services[0].Rows
	if len(br) != 1 || len(ar) != 1 || br[0] != ar[0] {
		t.Errorf("totals changed across compaction: before %+v, after %+v", br, ar)
	}
	if ar[0].Total != 7200 {
		t.Errorf("March total: want 7200, got %d", ar[0].Total)
	}

	// The March hourly detail must actually be gone.
	st.mu.Lock()
	for k := range st.rows {
		if k.windowStart.Month() == time.March {
			t.Errorf("March hourly row survived compaction: %+v", k)
		}
	}
	st.mu.Unlock()
}

func TestRunTicksCompactionWithoutPrometheus(t *testing.T) {
	// With PromBase empty the loop must still run the compaction side: once at
	// startup, then on every compaction tick.
	st := newMemUsageStore()
	svc := &Service{
		Base:  &core.Base{Clock: fixedClock()},
		Store: st,
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.RunWithIntervals(ctx, time.Hour, 5*time.Millisecond)
	}()

	deadline := time.After(2 * time.Second)
	for len(st.compactCalls()) < 3 {
		select {
		case <-deadline:
			cancel()
			t.Fatalf("expected ≥3 compaction passes (startup + ticks), got %d", len(st.compactCalls()))
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	<-done
}

func TestStoreNilReturnsUnavailable(t *testing.T) {
	svc := &Service{
		Base:  &core.Base{},
		Store: nil, // store off
	}
	_, err := svc.MonthToDate(context.Background(), "")
	if !errors.Is(err, core.ErrUsageUnavailable) {
		t.Errorf("expected core.ErrUsageUnavailable, got %v", err)
	}
}

func TestBuildSecondsFromFakeJobs(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = batchv1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)

	window := time.Date(2026, 7, 9, 14, 0, 0, 0, time.UTC)
	end := window.Add(time.Hour)

	start := metav1.NewTime(window.Add(5 * time.Minute))
	completion := metav1.NewTime(window.Add(12 * time.Minute))
	outsideCompletion := metav1.NewTime(window.Add(90 * time.Minute)) // outside window

	inWindow := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "build-myapp-abc",
			Namespace: "default",
			Labels:    map[string]string{appv1alpha1.LabelBuild: "myapp"},
		},
		Status: batchv1.JobStatus{
			StartTime:      &start,
			CompletionTime: &completion,
		},
	}
	outWindow := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "build-myapp-xyz",
			Namespace: "default",
			Labels:    map[string]string{appv1alpha1.LabelBuild: "myapp"},
		},
		Status: batchv1.JobStatus{
			StartTime:      &start,
			CompletionTime: &outsideCompletion,
		},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(inWindow, outWindow).Build()

	svc := &Service{
		Base: &core.Base{Client: cl, Namespace: "default"},
	}

	secs, ok := svc.queryBuildSeconds(context.Background(), "myapp", "default", window, end, nil)
	if !ok {
		t.Fatal("build_seconds: expected successful Job listing")
	}
	expected := int64(7 * 60) // 7 minutes
	if secs != expected {
		t.Errorf("build_seconds: expected %d, got %d", expected, secs)
	}
}

func TestSharedPromInstantParsesCorrectly(t *testing.T) {
	srv := fakeProm(42.5)
	defer srv.Close()

	v, err := egressquery.Instant(context.Background(), nil, srv.URL, `up`, time.Now())
	if err != nil {
		t.Fatalf("Instant: %v", err)
	}
	const want = 42.5
	if v != want {
		t.Errorf("expected %v, got %v", want, v)
	}
}

// --- t008: Database/KeyValue rollup tests ---

// buildFakeClientWithDatastores creates a fake k8s client containing one
// Database CR ("mydb", plan "basic-256mb", tenant "tea-ds") and one KeyValue
// CR ("mykv", plan "starter", tenant "tea-ds").
func buildFakeClientWithDatastores(t *testing.T) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mydb",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant: "tea-ds",
			},
		},
		Spec: appv1alpha1.DatabaseSpec{Name: "orders-db", Plan: "basic-256mb"},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "mykv",
			Namespace: "default",
			Labels: map[string]string{
				core.LabelTenant: "tea-ds",
			},
		},
		Spec: appv1alpha1.KeyValueSpec{Name: "cache", Plan: "starter"},
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(db, kv).Build()
}

// TestProcessDatastoreWindowUpsertInstanceSeconds verifies that
// processDatastoreWindow writes an instance_seconds row with the correct
// resource_kind, service_id (CR name), and tier (plan) for a Database.
func TestProcessDatastoreWindowUpsertInstanceSeconds(t *testing.T) {
	prom := fakeProm(1.0) // 1 pod present → 3600 instance-seconds per window
	defer prom.Close()

	st := newMemUsageStore()
	svc := &Service{
		Base:     &core.Base{},
		Store:    st,
		PromBase: prom.URL,
	}

	ds := datastoreEntry{
		ID:       "mydb",
		Name:     "mydb",
		TenantID: "tea-ds",
		Plan:     "basic-256mb",
		Kind:     store.ResourceKindPostgres,
	}
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	svc.processDatastoreWindow(context.Background(), ds, window)

	k := usageKey{store.ResourceKindPostgres, "mydb", store.UsageKindInstanceSeconds, "basic-256mb", window}
	st.mu.Lock()
	row, ok := st.rows[k]
	st.mu.Unlock()

	if !ok {
		t.Fatalf("expected usage_hourly row for mydb/instance_seconds, none found")
	}
	if row.ResourceKind != store.ResourceKindPostgres {
		t.Errorf("ResourceKind: want %q, got %q", store.ResourceKindPostgres, row.ResourceKind)
	}
	if row.Quantity <= 0 {
		t.Errorf("instance_seconds quantity: expected > 0, got %d", row.Quantity)
	}
}

func TestQueryStorageGBSecondsUsesPVCUsedBytes(t *testing.T) {
	tests := []struct {
		name, kind, wantPattern string
	}{
		// Every CNPG cluster of the Postgres: its primary's and each read
		// replica's own (w6/m467).
		{"postgres", store.ResourceKindPostgres, `^mydb(-r-[0-9a-f]{10})?-[0-9]+$`},
		{"key_value", store.ResourceKindKeyValue, `^data-mydb-[0-9]+$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var query string
			prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query = r.URL.Query().Get("query")
				_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"2000000000"]}]}}`))
			}))
			defer prom.Close()

			svc := NewService(&core.Base{Namespace: "default"}, nil, prom.URL, prom.Client())
			start := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
			got, ok := svc.queryStorageGBSeconds(context.Background(), datastoreEntry{Name: "mydb", Kind: tt.kind}, start, start.Add(time.Hour))
			if !ok || got != 7200 { // 2 decimal GB × 3600 seconds
				t.Fatalf("storage GB-seconds: want 7200,true; got %d,%v", got, ok)
			}
			if !strings.Contains(query, "kubelet_volume_stats_used_bytes") || !strings.Contains(query, tt.wantPattern) {
				t.Errorf("unexpected storage query: %s", query)
			}
		})
	}
}

func TestProcessDatastoreWindowUpsertsStorage(t *testing.T) {
	prom := fakeProm(1_000_000_000) // 1 decimal GB average over an hour
	defer prom.Close()
	st := newMemUsageStore()
	svc := NewService(&core.Base{}, st, prom.URL, prom.Client())
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	svc.processDatastoreWindow(context.Background(), datastoreEntry{
		ID: "mydb", Name: "mydb", TenantID: "tea-ds", Plan: "basic-256mb", Kind: store.ResourceKindPostgres,
	}, window)

	// Storage rows carry the datastore's plan (w4/427).
	k := usageKey{store.ResourceKindPostgres, "mydb", store.UsageKindStorageGBSeconds, "basic-256mb", window}
	st.mu.Lock()
	row, ok := st.rows[k]
	st.mu.Unlock()
	if !ok || row.Quantity != 3600 {
		t.Fatalf("storage row: want 3600 GB-seconds, got %+v (present=%v)", row, ok)
	}
}

// A public Postgres bills its proxy's egress under its own id and its read
// replicas' ids ("<id>-ro-<name>", w6/261), and no other resource's.
func TestPublicDatastoreEgressUsesExactProxyResource(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		mu.Lock()
		queries = append(queries, query)
		mu.Unlock()
		value := "1"
		if strings.Contains(query, "bex_pg_proxy_egress_bytes_total") {
			value = "17"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()
	svc := NewService(&core.Base{}, nil, prom.URL, prom.Client())
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	got, _, ok := svc.queryDatastoreEgressBytesEvidence(context.Background(), datastoreEntry{
		ID: "db-one", Kind: store.ResourceKindPostgres, Public: true,
	}, window, window.Add(time.Hour))
	if !ok || got != 17 {
		t.Fatalf("public datastore egress = %d,%v; want 17,true", got, ok)
	}
	mu.Lock()
	query := strings.Join(queries, "\n")
	mu.Unlock()
	if !strings.Contains(query, `resource_id=~"db-one(-ro-.+)?"`) || !strings.Contains(query, `resource_kind="postgres"`) {
		t.Fatalf("proxy query is not exact-resource attributed: %q", query)
	}
}

func TestDatastoreEgressCursorRetriesIndependently(t *testing.T) {
	var mu sync.Mutex
	failEgress := true
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		if strings.Contains(query, "bex_pg_proxy_egress_bytes_total") {
			mu.Lock()
			fail := failEgress
			if failEgress {
				failEgress = false
			}
			mu.Unlock()
			if fail {
				http.Error(w, "temporary", http.StatusServiceUnavailable)
				return
			}
		}
		value := "1"
		if strings.Contains(query, "kubelet_volume_stats_used_bytes") {
			value = "1000000000"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()

	st := newMemUsageStore()
	svc := NewService(&core.Base{}, st, prom.URL, prom.Client())
	ds := datastoreEntry{ID: "db-one", Name: "db-one", TenantID: "tea-one", Plan: "basic", Kind: store.ResourceKindPostgres, Public: true}
	previous := time.Date(2026, 7, 10, 9, 0, 0, 0, time.UTC)
	for _, kind := range datastoreMeterKinds {
		tier := ""
		if kind == store.UsageKindInstanceSeconds {
			tier = ds.Plan
		}
		_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: ds.TenantID, ServiceID: ds.ID, ResourceKind: ds.Kind,
			Kind: kind, Tier: tier, WindowStart: previous,
		})
	}

	svc.catchUpDatastoreThrough(context.Background(), ds, previous.Add(time.Hour))
	for _, kind := range []string{store.UsageKindInstanceSeconds, store.UsageKindStorageGBSeconds} {
		latest, err := st.LatestUsageWindow(context.Background(), ds.Kind, ds.ID, kind)
		if err != nil || !latest.Equal(previous.Add(time.Hour)) {
			t.Fatalf("healthy %s cursor did not advance: %s %v", kind, latest, err)
		}
	}
	latest, _ := st.LatestUsageWindow(context.Background(), ds.Kind, ds.ID, store.UsageKindEgressBytes)
	if !latest.Equal(previous) {
		t.Fatalf("failed egress cursor advanced to %s", latest)
	}
	svc.catchUpDatastoreThrough(context.Background(), ds, previous.Add(time.Hour))
	latest, _ = st.LatestUsageWindow(context.Background(), ds.Kind, ds.ID, store.UsageKindEgressBytes)
	if !latest.Equal(previous.Add(time.Hour)) {
		t.Fatalf("egress cursor did not retry and advance: %s", latest)
	}
}

func TestDatastoreStorageCatchUpRetriesWithoutGaps(t *testing.T) {
	var mu sync.Mutex
	storageCalls := 0
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		value := "1"
		if strings.Contains(query, "kubelet_volume_stats_used_bytes") {
			mu.Lock()
			storageCalls++
			call := storageCalls
			mu.Unlock()
			if call == 1 {
				http.Error(w, "temporary", http.StatusServiceUnavailable)
				return
			}
			value = "1000000000"
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer prom.Close()

	st := newMemUsageStore()
	svc := NewService(&core.Base{}, st, prom.URL, prom.Client())
	ds := datastoreEntry{ID: "mydb", Name: "mydb", TenantID: "tea-ds", Plan: "basic-256mb", Kind: store.ResourceKindPostgres}
	previous := time.Date(2026, 7, 10, 9, 0, 0, 0, time.UTC)
	_ = st.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: ds.TenantID, ServiceID: ds.ID, ResourceKind: ds.Kind,
		Kind: store.UsageKindStorageGBSeconds, WindowStart: previous,
	})

	// First pass fails at 10:00 and must not advance the storage cursor.
	svc.catchUpDatastoreThrough(context.Background(), ds, previous.Add(time.Hour))
	// Next pass retries 10:00 before writing 11:00.
	svc.catchUpDatastoreThrough(context.Background(), ds, previous.Add(2*time.Hour))

	for _, window := range []time.Time{previous.Add(time.Hour), previous.Add(2 * time.Hour)} {
		key := usageKey{store.ResourceKindPostgres, "mydb", store.UsageKindStorageGBSeconds, ds.Plan, window}
		st.mu.Lock()
		row, ok := st.rows[key]
		st.mu.Unlock()
		if !ok || row.Quantity != 3600 {
			t.Errorf("storage window %s: want 3600 GB-seconds, got %+v (present=%v)", window, row, ok)
		}
	}
}

// TestProcessDatastoreWindowPrivateEgressZero verifies that public-proxy egress
// is explicit N/A for a private datastore, represented by a successful zero;
// build remains service-only.
func TestProcessDatastoreWindowPrivateEgressZero(t *testing.T) {
	prom := fakeProm(1.0)
	defer prom.Close()

	st := newMemUsageStore()
	svc := &Service{
		Base:     &core.Base{},
		Store:    st,
		PromBase: prom.URL,
	}

	ds := datastoreEntry{
		ID:       "mykv",
		Name:     "mykv",
		TenantID: "tea-ds",
		Plan:     "starter",
		Kind:     store.ResourceKindKeyValue,
	}
	window := time.Date(2026, 7, 11, 6, 0, 0, 0, time.UTC)
	svc.processDatastoreWindow(context.Background(), ds, window)

	st.mu.Lock()
	defer st.mu.Unlock()
	egress, found := st.rows[usageKey{store.ResourceKindKeyValue, "mykv", store.UsageKindEgressBytes, "", window}]
	if !found || egress.Quantity != 0 {
		t.Errorf("private datastore egress anchor: got %+v present=%v", egress, found)
	}
	for k := range st.rows {
		if k.serviceID == "mykv" && k.kind == store.UsageKindBuildSeconds {
			t.Errorf("unexpected build_seconds row for datastore mykv")
		}
	}
}

// TestListDatastoresPicksUpCRs verifies that listDatastores finds both a
// Database and a KeyValue CR with the correct attributes (id, plan, kind,
// tenantID) and skips unlabeled CRs.
func TestListDatastoresPicksUpCRs(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	// Two labeled CRs (to pick up) and one unlabeled Database (to skip).
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: "mydb", Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-ds"},
		},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb"},
	}
	unlabeledDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "orphan", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "free"},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{
			Name: "mykv", Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-ds"},
		},
		Spec: appv1alpha1.KeyValueSpec{Plan: "starter"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(db, unlabeledDB, kv).Build()

	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}
	entries, err := svc.listDatastores(context.Background())
	if err != nil {
		t.Fatalf("listDatastores: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 labeled entries, got %d: %+v", len(entries), entries)
	}
	byID := map[string]datastoreEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	dbEntry := byID["mydb"]
	if dbEntry.TenantID != "tea-ds" || dbEntry.Plan != "basic-256mb" || dbEntry.Kind != store.ResourceKindPostgres {
		t.Errorf("mydb entry wrong: %+v", dbEntry)
	}
	kvEntry := byID["mykv"]
	if kvEntry.TenantID != "tea-ds" || kvEntry.Plan != "starter" || kvEntry.Kind != store.ResourceKindKeyValue {
		t.Errorf("mykv entry wrong: %+v", kvEntry)
	}
}

// TestCatchUpCoversDatastoreWindows verifies that catchUp fills missed windows
// for Database/KeyValue CRs alongside App services.
func TestCatchUpCoversDatastoreWindows(t *testing.T) {
	cl := buildFakeClientWithDatastores(t)
	app := store.App{ID: "srv-ds", TenantID: "tea-ds", Name: "api", Tier: "starter"}
	st := newMemUsageStore(app)

	prom := fakeProm(1.0)
	defer prom.Close()

	svc := &Service{
		Base:     &core.Base{Client: cl, Namespace: "default"},
		Store:    st,
		PromBase: prom.URL,
	}

	svc.catchUp(context.Background())

	st.mu.Lock()
	var appRows, dbRows, kvRows int
	for _, row := range st.rows {
		switch row.ResourceKind {
		case store.ResourceKindService:
			appRows++
		case store.ResourceKindPostgres:
			dbRows++
		case store.ResourceKindKeyValue:
			kvRows++
		}
	}
	st.mu.Unlock()

	// At least one window per resource after catch-up.
	if appRows == 0 {
		t.Error("catchUp: no App rows written")
	}
	if dbRows == 0 {
		t.Error("catchUp: no Database rows written")
	}
	if kvRows == 0 {
		t.Error("catchUp: no KeyValue rows written")
	}
}

// TestRollupCoversDatastoreWindow verifies that rollup processes Database and
// KeyValue CRs for the window alongside Apps.
func TestRollupCoversDatastoreWindow(t *testing.T) {
	cl := buildFakeClientWithDatastores(t)
	app := store.App{ID: "srv-ds2", TenantID: "tea-ds", Name: "api2", Tier: "free"}
	st := newMemUsageStore(app)

	prom := fakeProm(1.0)
	defer prom.Close()

	svc := &Service{
		Base:     &core.Base{Client: cl, Namespace: "default"},
		Store:    st,
		PromBase: prom.URL,
	}

	// rollup operates on the window that just closed (the hour before t).
	t2 := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC) // triggers window 11:00
	svc.rollup(context.Background(), t2)

	st.mu.Lock()
	var dbRows, kvRows int
	for _, row := range st.rows {
		switch row.ResourceKind {
		case store.ResourceKindPostgres:
			dbRows++
		case store.ResourceKindKeyValue:
			kvRows++
		}
	}
	st.mu.Unlock()

	if dbRows == 0 {
		t.Error("rollup: no Database rows written")
	}
	if kvRows == 0 {
		t.Error("rollup: no KeyValue rows written")
	}
}

// --- w6/m110: App compute is metered against the pods that actually exist ---

// TestAppInstanceSecondsSelectsByKubernetesObjectName is Defect A. The App
// meter used to build its pod matcher from store.App.Name — the workspace-
// scoped public service name — while the App's Deployment (and therefore its
// pods) is named core.CRName(tenant, name). PromQL regexes are fully anchored,
// so that matcher hit zero pods for every App at every name length: compute was
// silently metered as a healthy zero for the meter's whole life, which is why
// only egress_bytes ever appeared on a service's charge tree while Postgres and
// Key Value — which pass a real CR name — billed correctly.
func TestAppInstanceSecondsSelectsByKubernetesObjectName(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.Query().Get("query"))
		mu.Unlock()
		// 2 pods present at all 240 of the hour's 15 s steps.
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"480"]}]}}`))
	}))
	defer prom.Close()

	app := store.App{ID: "srv-acc-001", TenantID: "tea-acc-001", Name: "hello-go", Tier: "starter"}
	st := newMemUsageStore()
	svc := NewService(&core.Base{Client: appMeterClient(t, app), Namespace: "default"}, st, prom.URL, prom.Client())

	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
		t.Fatalf("instance_seconds window: want success, got %v", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 1 {
		t.Fatalf("expected exactly one Prometheus query, got %d: %v", len(queries), queries)
	}
	query := queries[0]
	// The Kubernetes object name, which is what the pods are named after.
	if !strings.Contains(query, `pod=~"tea-acc-001-hello-go-`) {
		t.Errorf("instance_seconds query does not select the CR-named pods: %s", query)
	}
	// The bare store name must never anchor the matcher: no pod is named that.
	if strings.Contains(query, `pod=~"hello-go-`) {
		t.Errorf("instance_seconds query still selects by the workspace-scoped store name: %s", query)
	}
	// 480 pod-steps × 15 s = 2 pods × 3600 s.
	k := usageKey{store.ResourceKindService, app.ID, store.UsageKindInstanceSeconds, "starter", window}
	st.mu.Lock()
	row, ok := st.rows[k]
	st.mu.Unlock()
	if !ok || row.Quantity != 7200 {
		t.Fatalf("instance_seconds row: want 7200, got %+v (present=%v)", row, ok)
	}
}

// w6/m609: instance_seconds bill at the plan the service's instances run
// (status.servedTier), not the plan saved for its next deploy. Render's plan
// "does not change until the first successful deploy after you update it"
// (render.com/docs/compute-plans): a service saved from Starter to Standard and
// not deployed bills its hour at starter, and once the deploy rolls Standard
// the next hour bills standard.
func TestAppInstanceSecondsBillThePlanTheServiceRuns(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"240"]}]}}`))
	}))
	defer prom.Close()
	app := store.App{ID: "srv-acc-002", TenantID: "tea-acc-001", Name: "hello-go", Tier: "standard"}
	cl := appMeterClient(t, app)
	var cr appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: app.TenantID + "-" + app.Name}, &cr); err != nil {
		t.Fatal(err)
	}
	cr.Spec.Tier, cr.Status.ServedTier = "standard", "starter"
	if err := cl.Update(context.Background(), &cr); err != nil {
		t.Fatal(err)
	}
	st := newMemUsageStore()
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())
	billed := func(window time.Time) string {
		t.Helper()
		if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
			t.Fatalf("instance_seconds window %s: want success, got %v", window, got)
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		var tiers []string
		for k := range st.rows {
			if k.serviceID == app.ID && k.windowStart.Equal(window) {
				tiers = append(tiers, k.tier)
			}
		}
		if len(tiers) != 1 {
			t.Fatalf("window %s: rows at tiers %v, want one", window, tiers)
		}
		return tiers[0]
	}
	window := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	if got := billed(window); got != "starter" {
		t.Fatalf("saved Standard, running Starter: billed %q, want starter", got)
	}
	cr.Status.ServedTier = "standard"
	if err := cl.Update(context.Background(), &cr); err != nil {
		t.Fatal(err)
	}
	if got := billed(window.Add(time.Hour)); got != "standard" {
		t.Fatalf("after the deploy rolled Standard: billed %q, want standard", got)
	}
}

// TestAppInstanceSecondsMatchesTruncatedPodNames is Defect B reached through the
// meter: a service whose name pushes the generated pod name past Kubernetes'
// 58-char truncation point loses the hyphen before the random suffix, and the
// two-segment-only matcher stopped selecting it. 23 characters is the live case
// (qa-20260826-webhook-svc); the threshold is 22, well inside the 30 characters
// ValidResourceName allows.
func TestAppInstanceSecondsMatchesTruncatedPodNames(t *testing.T) {
	app := store.App{ID: "srv-long", TenantID: "tea-d98210cbbpdc73dcrkvg", Name: "qa-20260826-webhook-svc", Tier: "starter"}
	var query string
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"1"]}]}}`))
	}))
	defer prom.Close()

	svc := NewService(&core.Base{Client: appMeterClient(t, app), Namespace: "default"}, newMemUsageStore(), prom.URL, prom.Client())
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
		t.Fatalf("instance_seconds window: want success, got %v", got)
	}

	matcher := regexp.MustCompile(`pod=~"([^"]+)"`).FindStringSubmatch(query)
	if matcher == nil {
		t.Fatalf("no pod matcher in query: %s", query)
	}
	// Prometheus anchors label regexes as ^(?:re)$.
	re := regexp.MustCompile(`^(?:` + matcher[1] + `)$`)
	// The live pod names for this service, straight from Loki's `instance` label.
	for _, pod := range []string{
		"tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc-55d855bcb7sxgd",
		"tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc-6d6cfb74ddh5dr",
		"tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc-7c964c469k4w25",
	} {
		if !re.MatchString(pod) {
			t.Errorf("meter does not select live pod %q\nmatcher: %s", pod, matcher[1])
		}
	}
}

// TestAppMeterUnresolvableAppIsUnavailableNotZero keeps a selector that could
// not identify its App distinguishable from an App genuinely at zero replicas.
// A healthy zero is a claim that the meter measured something; recording one for
// an App it could not even name is what let Defect A stay silent. No row means
// the per-meter cursor retries the window.
func TestAppMeterUnresolvableAppIsUnavailableNotZero(t *testing.T) {
	prom := fakeProm(2.0)
	defer prom.Close()

	st := newMemUsageStore()
	// No Client and no tenant/name to derive an object name from: identity is
	// genuinely unknown.
	svc := NewService(&core.Base{Namespace: "default"}, st, prom.URL, prom.Client())
	app := store.App{ID: "srv-unknown", Tier: "starter"}
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)

	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSourceUnavailable {
		t.Fatalf("unresolvable App: want source-unavailable, got %v", got)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.rows) != 0 {
		t.Errorf("unresolvable App wrote a usage_hourly row: %+v", st.rows)
	}
}

// TestInstanceSecondsZeroFromRunningAppIsDegraded is the health half of Defect
// A. A selector that matches no pods and an App genuinely at zero replicas both
// arrive as an empty Prometheus vector; recording both as `healthy` is what let
// a meter that had never measured anything look fine for its whole life. The
// row is still written — a genuinely-down App must not stall the cursor forever
// — but the source observation stops asserting the zero is sound.
func TestInstanceSecondsZeroFromRunningAppIsDegraded(t *testing.T) {
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	parked := func(reason string, since time.Time) appv1alpha1.AppStatus {
		return appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseHibernated, ActiveRevision: "rev-1", Conditions: []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
			LastTransitionTime: metav1.NewTime(since),
		}}}
	}
	serving := appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1"}
	cases := []struct {
		name   string
		spec   appv1alpha1.AppSpec
		status appv1alpha1.AppStatus
		pods   float64
		want   string
		quant  int64
	}{{
		name:   "running web App reporting no pods is suspicious",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 2},
		status: serving,
		pods:   0, want: store.UsageSourceDegraded, quant: 0,
	}, {
		// w4/496: four Apps whose first build failed or first rollout never
		// became ready were degraded every hour of November, pinning their
		// workspaces' coverage to the month start.
		name:   "App whose first release failed has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseFailed},
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		name:   "App whose first build was canceled has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseCanceled},
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		name:   "App in its first rollout runs pods, so a zero is suspicious",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying},
		pods:   0, want: store.UsageSourceDegraded, quant: 0,
	}, {
		name:   "App scaled to zero has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 0},
		status: serving,
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		name:   "suspended App has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 3, Suspended: true},
		status: serving,
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		// w4/m139 t002: production marked every hour of every hibernated Free
		// service degraded, pinning usage coverage to the month start.
		name:   "App auto-hibernated before the window has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: parked(appv1alpha1.ReasonAutoHibernated, window.Add(-3*time.Hour)),
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		name:   "App auto-hibernated at the window start has an honest zero",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: parked(appv1alpha1.ReasonAutoHibernated, window),
		pods:   0, want: store.UsageSourceHealthy, quant: 0,
	}, {
		name:   "App that ran before hibernating inside the window still needs pods",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: parked(appv1alpha1.ReasonAutoHibernated, window.Add(20*time.Minute)),
		pods:   0, want: store.UsageSourceDegraded, quant: 0,
	}, {
		name:   "App failing for another reason still needs pods",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 1},
		status: parked("CrashLoopBackOff", window.Add(-3*time.Hour)),
		pods:   0, want: store.UsageSourceDegraded, quant: 0,
	}, {
		name:   "running App with pods stays healthy",
		spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Replicas: 2},
		status: serving,
		pods:   480, want: store.UsageSourceHealthy, quant: 7200, // 2 pods × 240 steps
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prom := fakeProm(tc.pods)
			defer prom.Close()

			scheme := runtime.NewScheme()
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			app := store.App{ID: "srv-h", TenantID: "tea-h", Name: "web", Tier: "starter"}
			cr := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "tea-h-web",
					Namespace: "tea-h",
					Labels:    map[string]string{store.LabelAppID: app.ID},
				},
				Spec:   tc.spec,
				Status: tc.status,
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(cr).Build()

			st := newMemUsageStore()
			svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, prom.URL, prom.Client())
			if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
				t.Fatalf("window: want success, got %v", got)
			}

			k := usageKey{store.ResourceKindService, app.ID, store.UsageKindInstanceSeconds, "starter", window}
			st.mu.Lock()
			row, ok := st.rows[k]
			st.mu.Unlock()
			if !ok {
				t.Fatal("no usage_hourly row written — the cursor would stall on this window")
			}
			if row.Quantity != tc.quant {
				t.Errorf("quantity: want %d, got %d", tc.quant, row.Quantity)
			}
			if len(row.SourceHealth) != 1 {
				t.Fatalf("want exactly one source observation, got %+v", row.SourceHealth)
			}
			if row.SourceHealth[0].State != tc.want {
				t.Errorf("source health: want %q, got %q", tc.want, row.SourceHealth[0].State)
			}
		})
	}
}

// TestCronInstanceSecondsMeterRunTime: a cron job's instance time is its runs'
// time, as Render bills a cron job per second of run time (w4/691). The pod
// meter credited each terminated run pod 45 s past its last cAdvisor sample:
// production metered three ~50 s runs (149 s) as 285 s. Prometheus here
// reports a full hour of pods, so any reading of it would show.
func TestCronInstanceSecondsMeterRunTime(t *testing.T) {
	window := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return window.Add(d) }
	rfc := func(d time.Duration) string { return at(d).Format(time.RFC3339) }
	finished := func(name string, from, to time.Duration) store.CronRunRecord {
		return store.CronRunRecord{Name: name, StartedAt: at(from), FinishedAt: at(to), Status: store.EventStatusSucceeded}
	}
	cases := []struct {
		name     string
		recorded []store.CronRunRecord
		status   []appv1alpha1.CronRun
		noCR     bool
		want     int64
	}{{
		name: "the m322 replay: three manual runs of 49, 50 and 50 s meter 149 s",
		recorded: []store.CronRunRecord{
			finished("tea-h-job-run-1", 10*time.Minute, 10*time.Minute+49*time.Second),
			finished("tea-h-job-run-2", 20*time.Minute, 20*time.Minute+50*time.Second),
			finished("tea-h-job-run-3", 30*time.Minute, 30*time.Minute+50*time.Second),
		},
		want: 149,
	}, {
		name: "runs crossing the window's edges meter only their seconds inside it",
		recorded: []store.CronRunRecord{
			finished("tea-h-job-before", -40*time.Second, 20*time.Second),
			finished("tea-h-job-after", 59*time.Minute+30*time.Second, 61*time.Minute),
		},
		want: 50,
	}, {
		name:   "a run still in flight meters to the window's end",
		status: []appv1alpha1.CronRun{{Name: "tea-h-job-29906350", StartedAt: rfc(59 * time.Minute), Status: appv1alpha1.CronRunRunning}},
		want:   60,
	}, {
		name:     "a run in both status and the facts counts once, by status",
		recorded: []store.CronRunRecord{finished("tea-h-job-1", 5*time.Minute, 5*time.Minute+30*time.Second)},
		status: []appv1alpha1.CronRun{
			{Name: "tea-h-job-1", StartedAt: rfc(5 * time.Minute), FinishedAt: rfc(5*time.Minute + 30*time.Second), Status: appv1alpha1.CronRunSucceeded},
			{Name: "tea-h-job-2", StartedAt: rfc(6 * time.Minute), FinishedAt: rfc(6*time.Minute + 12*time.Second), Status: appv1alpha1.CronRunFailed},
			{Name: "tea-h-job-3", FinishedAt: rfc(7 * time.Minute), Status: appv1alpha1.CronRunCanceled},
		},
		want: 42,
	}, {
		name: "no run in the window is an honest zero",
		want: 0,
	}, {
		name:     "an App CR that did not resolve meters from the facts alone",
		recorded: []store.CronRunRecord{finished("tea-h-job-1", time.Minute, time.Minute+45*time.Second)},
		noCR:     true,
		want:     45,
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prom := fakeProm(240)
			defer prom.Close()
			scheme := runtime.NewScheme()
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			app := store.App{ID: "srv-c", TenantID: "tea-h", Name: "job", Tier: "starter", Type: appv1alpha1.TypeCronJob}
			builder := fake.NewClientBuilder().WithScheme(scheme)
			if !tc.noCR {
				builder = builder.WithRuntimeObjects(&appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Name: "tea-h-job", Namespace: "tea-h", Labels: map[string]string{store.LabelAppID: app.ID}},
					Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Replicas: 1},
					Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ActiveRevision: "rev-1", Runs: tc.status},
				})
			}
			st := newMemUsageStore()
			st.cronRuns = map[string][]store.CronRunRecord{app.ID: tc.recorded}
			svc := NewService(&core.Base{Client: builder.Build(), Namespace: "default"}, st, prom.URL, prom.Client())
			if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSuccess {
				t.Fatalf("window: want success, got %v", got)
			}
			st.mu.Lock()
			row, ok := st.rows[usageKey{store.ResourceKindService, app.ID, store.UsageKindInstanceSeconds, "starter", window}]
			st.mu.Unlock()
			if !ok {
				t.Fatal("no usage_hourly row written")
			}
			if row.Quantity != tc.want {
				t.Errorf("instance_seconds = %d, want %d", row.Quantity, tc.want)
			}
			if len(row.SourceHealth) != 1 || row.SourceHealth[0].State != store.UsageSourceHealthy {
				t.Errorf("source health = %+v, want one healthy instance observation", row.SourceHealth)
			}
		})
	}
}

// An unreadable run record leaves the window unmetered for catch-up to retry,
// never a zero.
func TestCronInstanceSecondsUnreadableRunsRetry(t *testing.T) {
	st := newMemUsageStore()
	st.cronRunsErr = errors.New("db down")
	svc := NewService(&core.Base{Namespace: "default"}, st, "", nil)
	app := store.App{ID: "srv-c", TenantID: "tea-h", Name: "job", Tier: "starter", Type: appv1alpha1.TypeCronJob}
	window := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindInstanceSeconds, window); got != appMeterWindowSourceUnavailable {
		t.Fatalf("want source-unavailable, got %v", got)
	}
	if len(st.rows) != 0 {
		t.Errorf("wrote rows %+v", st.rows)
	}
}

// w4/m715 t002: cron jobs meter into instance_seconds before CronBilledFrom()
// and cron_instance_seconds from it, without duplicate rows across the 48-hour
// catch-up window, and deleted cron jobs retain service_type = cron_job to
// meter their final hour as cron_instance_seconds from run facts.
func TestCronInstanceSecondsCutoverCatchupAndRetirement(t *testing.T) {
	cutover := pricing.Default.CronBilledFrom()
	if cutover.IsZero() {
		t.Fatal("pricing.Default.CronBilledFrom() must be configured")
	}
	created := cutover.Add(-10 * time.Hour)
	app := store.App{
		ID: "srv-cron-cut", TenantID: "tea-h", Name: "nightly",
		Tier: "standard", Type: appv1alpha1.TypeCronJob, CreatedAt: created,
	}
	st := newMemUsageStore()
	runIn := func(w time.Time, secs time.Duration) store.CronRunRecord {
		return store.CronRunRecord{
			Name: "run-" + w.Format("1504"), StartedAt: w.Add(5 * time.Minute),
			FinishedAt: w.Add(5*time.Minute + secs), Status: store.EventStatusSucceeded,
		}
	}
	st.cronRuns = map[string][]store.CronRunRecord{
		app.ID: {
			runIn(cutover.Add(-2*time.Hour), 30*time.Second),
			runIn(cutover.Add(-time.Hour), 40*time.Second),
			runIn(cutover, 50*time.Second),
			runIn(cutover.Add(time.Hour), 60*time.Second),
			runIn(cutover.Add(2*time.Hour), 70*time.Second),
		},
	}
	prom := fakeProm(0)
	defer prom.Close()
	svc := NewService(&core.Base{Namespace: "default"}, st, prom.URL, prom.Client())

	// First catch-up straddles the cutover: cutover-2h .. cutover+1h.
	svc.catchUpAppMeter(context.Background(), app, store.UsageKindInstanceSeconds, cutover.Add(-2*time.Hour), cutover.Add(time.Hour))
	// Second pass advances through cutover+2h and must not double-write any earlier hour.
	svc.catchUpAppMeter(context.Background(), app, store.UsageKindInstanceSeconds, cutover.Add(-2*time.Hour), cutover.Add(2*time.Hour))

	st.mu.Lock()
	var got []store.HourlyRow
	for _, r := range st.rows {
		if r.ServiceID == app.ID {
			got = append(got, r)
		}
	}
	st.mu.Unlock()
	if len(got) != 5 {
		t.Fatalf("got %d rows for cron across cutover, want exactly 5 (zero duplicates): %+v", len(got), got)
	}
	wantByHour := map[time.Time]struct {
		kind         string
		qty          int64
		expectedFrom time.Time
	}{
		cutover.Add(-2 * time.Hour): {store.UsageKindInstanceSeconds, 30, created},
		cutover.Add(-time.Hour):     {store.UsageKindInstanceSeconds, 40, created},
		cutover:                     {store.UsageKindCronInstanceSeconds, 50, cutover},
		cutover.Add(time.Hour):      {store.UsageKindCronInstanceSeconds, 60, cutover},
		cutover.Add(2 * time.Hour):  {store.UsageKindCronInstanceSeconds, 70, cutover},
	}
	for _, r := range got {
		w, ok := wantByHour[r.WindowStart]
		if !ok {
			t.Errorf("unexpected window %v", r.WindowStart)
			continue
		}
		if r.Kind != w.kind || r.Quantity != w.qty || r.Tier != "standard" {
			t.Errorf("window %v = (%s, %s, %d), want (%s, standard, %d)", r.WindowStart, r.Kind, r.Tier, r.Quantity, w.kind, w.qty)
		}
		if len(r.SourceHealth) != 1 || !r.SourceHealth[0].ExpectedFrom.Equal(w.expectedFrom) {
			t.Errorf("window %v expectedFrom = %+v, want %v", r.WindowStart, r.SourceHealth, w.expectedFrom)
		}
	}

	// Retired cron job deleted inside a post-cutover hour meters its final hour
	// as cron_instance_seconds using ServiceType = cron_job from run facts.
	retiredHour := cutover.Add(5 * time.Hour)
	retiredCron := store.RetiredUsageResource{
		ResourceKind: store.ResourceKindService, ResourceID: "crn-del", WorkspaceID: "tea-h",
		Name: "ephemeral-cron", Tier: "pro", ServiceType: appv1alpha1.TypeCronJob,
		CreatedAt: retiredHour.Add(10 * time.Minute), RetiredAt: retiredHour.Add(40 * time.Minute),
	}
	st.retired = []store.RetiredUsageResource{retiredCron}
	st.cronRuns["crn-del"] = []store.CronRunRecord{runIn(retiredHour, 95*time.Second)}
	svc.meterRetiredThrough(context.Background(), nil, retiredHour)
	st.mu.Lock()
	delRow, delOK := st.rows[usageKey{store.ResourceKindService, "crn-del", store.UsageKindCronInstanceSeconds, "pro", retiredHour}]
	_, wrongInst := st.rows[usageKey{store.ResourceKindService, "crn-del", store.UsageKindInstanceSeconds, "pro", retiredHour}]
	st.mu.Unlock()
	if !delOK || delRow.Quantity != 95 || wrongInst {
		t.Fatalf("retired cron final hour = (%+v, ok=%v, wrongInst=%v), want cron_instance_seconds=95", delRow, delOK, wrongInst)
	}
}

// TestBuildSecondsSelectsCRNameInBuildNamespace is the build_seconds half of
// Defect A: the operator stamps app.bex.co/build with the App CR's name and runs
// the Job in BEX_BUILD_NAMESPACE, while the meter listed by the store name in
// the shared namespace — so build compute was never metered either.
func TestBuildSecondsSelectsCRNameInBuildNamespace(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := store.App{ID: "srv-b", TenantID: "tea-b", Name: "myapp"}
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	start := metav1.NewTime(window.Add(10 * time.Minute))
	done := metav1.NewTime(window.Add(17 * time.Minute))

	real := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "build-tea-b-myapp-abc",
			Namespace: "bex-build",
			Labels:    map[string]string{appv1alpha1.LabelBuild: "tea-b-myapp"},
		},
		Status: batchv1.JobStatus{StartTime: &start, CompletionTime: &done},
	}
	// What the old selector looked for and would have found instead.
	decoy := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "build-myapp-xyz",
			Namespace: "default",
			Labels:    map[string]string{appv1alpha1.LabelBuild: "myapp"},
		},
		Status: batchv1.JobStatus{StartTime: &start, CompletionTime: &done},
	}
	projected := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name:      "tea-b-myapp",
		Namespace: "tea-b",
		Labels:    map[string]string{store.LabelAppID: app.ID},
	}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(real, decoy, projected).Build()

	st := newMemUsageStore()
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, st, "", nil)
	svc.BuildNamespace = "bex-build"

	if got := svc.processAppMeterWindowResult(context.Background(), app, store.UsageKindBuildSeconds, window); got != appMeterWindowSuccess {
		t.Fatalf("build_seconds window: want success, got %v", got)
	}
	k := usageKey{store.ResourceKindService, app.ID, store.UsageKindBuildSeconds, "", window}
	st.mu.Lock()
	row, ok := st.rows[k]
	st.mu.Unlock()
	if !ok {
		t.Fatal("no build_seconds row written")
	}
	if row.Quantity != 7*60 {
		t.Errorf("build_seconds: want %d (the CR-named Job in bex-build), got %d", 7*60, row.Quantity)
	}
}

// A platform-opened rebuild (deployed_by_render, w1/m184) meters no tenant
// build minutes; the tenant's own build in the same window meters as before.
func TestQueryBuildSecondsExemptsPlatformRebuilds(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = batchv1.AddToScheme(scheme)
	window := time.Date(2026, 10, 25, 4, 0, 0, 0, time.UTC)
	start := metav1.NewTime(window.Add(5 * time.Minute))
	done := metav1.NewTime(window.Add(15 * time.Minute))
	job := func(name, revision string) *batchv1.Job {
		return &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{
				appv1alpha1.LabelBuild: "myapp", appv1alpha1.LabelBuildRevision: revision,
			}},
			Status: batchv1.JobStatus{StartTime: &start, CompletionTime: &done},
		}
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithRuntimeObjects(job("bld-platform", "gen-8"), job("bld-tenant", "gen-9")).Build()
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}

	secs, ok := svc.queryBuildSeconds(context.Background(), "myapp", "default", window, window.Add(time.Hour), map[string]bool{"gen-8": true})
	if !ok || secs != 10*60 {
		t.Errorf("build_seconds = %d (ok=%v), want only the tenant build's 600s", secs, ok)
	}
}

// platformRevisionStore answers the optional platform-rebuild capability.
type platformRevisionStore struct {
	UsageStore
	revisions map[string]bool
	err       error
}

func (p platformRevisionStore) PlatformRebuildRevisions(context.Context, string) (map[string]bool, error) {
	return p.revisions, p.err
}

// A failed lookup must not bill the platform's rebuild to the tenant: the
// window's build source is unavailable and is retried instead.
func TestPlatformRebuildRevisionsFailureIsAnUnavailableSource(t *testing.T) {
	svc := &Service{Store: platformRevisionStore{err: errors.New("db down")}}
	if _, ok := svc.platformRebuildRevisions(context.Background(), "srv-1"); ok {
		t.Error("a failed platform-rebuild lookup reported a usable source")
	}
	svc = &Service{Store: platformRevisionStore{revisions: map[string]bool{"gen-3": true}}}
	if got, ok := svc.platformRebuildRevisions(context.Background(), "srv-1"); !ok || !got["gen-3"] {
		t.Errorf("revisions = %v (ok=%v), want gen-3", got, ok)
	}
}

// w2/m254 t015: a build source's builds are billed as build minutes under
// its own id, and it records no other meter (a carrier runs nothing).
func TestBuildSourceBuildsMeterBuildSecondsOnly(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	window := time.Date(2026, 7, 10, 10, 0, 0, 0, time.UTC)
	carrier := store.App{ID: "bds-c185th5c2rvvnhbfiltg", TenantID: "tea-b", Name: "bds-c185th5c2rvvnhbfiltg", Type: store.TypeBuildSource, CreatedAt: window}
	crName := core.CRName(carrier.TenantID, carrier.Name)
	start := metav1.NewTime(window.Add(5 * time.Minute))
	done := metav1.NewTime(window.Add(9 * time.Minute))
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "build-" + crName, Namespace: "bex-build", Labels: map[string]string{appv1alpha1.LabelBuild: crName}},
		Status:     batchv1.JobStatus{StartTime: &start, CompletionTime: &done},
	}
	projected := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: crName, Namespace: "tea-b", Labels: map[string]string{store.LabelAppID: carrier.ID}}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(job, projected).Build()

	mem := newMemUsageStore()
	mem.carriers = []store.App{carrier}
	svc := NewService(&core.Base{Client: cl, Namespace: "default"}, mem, "", nil)
	svc.BuildNamespace = "bex-build"
	svc.meterBuildSourcesThrough(context.Background(), window)

	mem.mu.Lock()
	defer mem.mu.Unlock()
	row, ok := mem.rows[usageKey{store.ResourceKindService, carrier.ID, store.UsageKindBuildSeconds, "", window}]
	if !ok || row.Quantity != 4*60 {
		t.Fatalf("carrier build_seconds = %+v (found %v), want 240", row, ok)
	}
	for k := range mem.rows {
		if k.kind != store.UsageKindBuildSeconds {
			t.Errorf("a carrier recorded %s usage; it runs builds only", k.kind)
		}
	}
}

// processWindow measures one (app, window) triplet and upserts all three kinds,
// the one-window seam these and the acceptance tests drive. The live loop calls
// catchUpAppThrough so each meter owns an independent contiguous cursor. A
// failure in one source never holds the other two meters back.
func (s *Service) processWindow(ctx context.Context, app store.App, window time.Time) {
	var wg sync.WaitGroup
	for _, kind := range store.AppMeterKinds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.processAppMeterWindowResult(ctx, app, kind, window)
		}()
	}
	wg.Wait()
}

// processDatastoreWindow measures every applicable meter for one datastore.
// The live loop gives each meter an independent cursor; this seam runs them
// together for one window.
func (s *Service) processDatastoreWindow(ctx context.Context, ds datastoreEntry, window time.Time) {
	var wg sync.WaitGroup
	for _, kind := range ds.meterKinds() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.processDatastoreMeterWindow(ctx, ds, kind, window)
		}()
	}
	wg.Wait()
}
