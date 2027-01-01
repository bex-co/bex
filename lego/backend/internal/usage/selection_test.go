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
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A GraphQL usage read does only the work its selection shows (w5/m1155).

// The selection mobile releases up to 0.3.1 send, and the one that replaces it.
const (
	installedPhoneSelection = `period coverage { state through degradedSources } services { rows { kind total } }`
	totalsPhoneSelection    = `period coverage { state through degradedSources } totals { kind total }`
)

// summarySelections is every field of UsageSummary with its subfields.
var summarySelections = map[string]string{
	"workspaceId":       `workspaceId`,
	"period":            `period`,
	"coverage":          `coverage { state through degradedSources }`,
	"services":          `services { serviceId serviceName deleted resourceKind rows { kind tier total unbilled } }`,
	"totals":            `totals { kind total }`,
	"estimatedCost":     `estimatedCost { totalUsd sandboxUsageBilledFrom agentSandboxUsageBilledFrom storageCapacityBilledFrom meters { kind tier resourceKind costUsd } resources { serviceId serviceName deleted resourceKind costUsd charges { kind tier unit rateUsd quantity included costUsd unbilled } } }`,
	"freeInstanceHours": `freeInstanceHours { used included }`,
	"buildMinutes":      `buildMinutes { used included }`,
	"includedBandwidth": `includedBandwidth { used included }`,
	"customDomains":     `customDomains { used included unlimited }`,
	"agentModel":        `agentModel { monthToDateUsd models { model costUsd inputTokens outputTokens cacheReadTokens cacheWriteTokens estimatedRequests estimatedCostUsd } }`,
	"planFee":           `planFee { plan usdPerMonth chargedFrom }`,
	"planFeeWaived":     `planFeeWaived { month plan amountUsd }`,
	"billing":           `billing { currentCost { amountUsd } invoices { id amountUsd } credits { availableUsd } }`,
}

func everySelection() string {
	var b strings.Builder
	for _, sel := range summarySelections {
		b.WriteString(sel + " ")
	}
	return b.String()
}

// workFixture is a workspace with every kind of usage, counting each piece of
// work a usage read may do beyond its rows.
type workFixture struct {
	svc     *Service
	calls   map[string]int
	audited []core.AuditEvent
	planErr error
}

func (f *workFixture) Record(_ context.Context, ev core.AuditEvent) error {
	f.audited = append(f.audited, ev)
	return nil
}

type countingUsageStore struct {
	*memUsageStore
	calls map[string]int
}

func (s countingUsageStore) UsageMonthToDate(ctx context.Context, ws string, now time.Time) ([]store.UsageSummaryRow, error) {
	s.calls["rows"]++
	return s.memUsageStore.UsageMonthToDate(ctx, ws, now)
}

func (s countingUsageStore) ListApps(ctx context.Context) ([]store.App, error) {
	s.calls["apps"]++
	return s.memUsageStore.ListApps(ctx)
}

func (s countingUsageStore) ListWorkspaceApps(ctx context.Context, ws string) ([]store.App, error) {
	s.calls["workspaceApps"]++
	return s.memUsageStore.ListWorkspaceApps(ctx, ws)
}

func (s countingUsageStore) ListBuildSourceCarriers(ctx context.Context) ([]store.App, error) {
	s.calls["carriers"]++
	return s.memUsageStore.ListBuildSourceCarriers(ctx)
}

func (s countingUsageStore) ResourceDisplayNames(ctx context.Context, ws string, refs []store.ResourceDisplayName) (map[string]string, error) {
	s.calls["names"]++
	return s.memUsageStore.ResourceDisplayNames(ctx, ws, refs)
}

func (s countingUsageStore) SandboxUsageMetadata(ctx context.Context, ws string, ids []string) (map[string]store.SandboxUsageMetadata, error) {
	s.calls["sandboxes"]++
	return s.memUsageStore.SandboxUsageMetadata(ctx, ws, ids)
}

func (s countingUsageStore) LiveSandboxSnapshotIDs(ctx context.Context, ws string, ids []string, now time.Time) ([]string, error) {
	s.calls["snapshots"]++
	return s.memUsageStore.LiveSandboxSnapshotIDs(ctx, ws, ids, now)
}

func (s countingUsageStore) ExistingAgentSessionIDs(ctx context.Context, ws string, ids []string) ([]string, error) {
	s.calls["sessions"]++
	return s.memUsageStore.ExistingAgentSessionIDs(ctx, ws, ids)
}

func (s countingUsageStore) CurrentUsageCoverage(ctx context.Context, ws string, now time.Time) (store.UsageCoverage, error) {
	s.calls["coverage"]++
	return s.memUsageStore.CurrentUsageCoverage(ctx, ws, now)
}

func (s countingUsageStore) CountedCustomDomains(ctx context.Context, before time.Time, ws string) ([]store.CustomDomainUsage, error) {
	s.calls["domains"]++
	return s.memUsageStore.CountedCustomDomains(ctx, before, ws)
}

type countingListClient struct {
	client.Client
	calls map[string]int
}

func (c countingListClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	kind := strings.TrimPrefix(fmt.Sprintf("%T", list), "*v1alpha1.")
	if selected := (&client.ListOptions{}).ApplyOptions(opts).LabelSelector; selected == nil || selected.Empty() {
		kind += " of every workspace"
	}
	c.calls[kind]++
	return c.Client.List(ctx, list, opts...)
}

func newWorkFixture(t *testing.T) *workFixture {
	t.Helper()
	const tenant = "tea-001"
	st := newMemUsageStore(store.App{ID: "srv-live", TenantID: tenant, Name: "web"})
	st.coverage = store.UsageCoverage{Known: true, Through: fixedClock()()}
	st.sandboxMetadata = map[string]store.SandboxUsageMetadata{"sbx-1": {Phase: "terminated", Tier: "starter", WeightMilli: 4845}}
	st.domains = domainsOn(tenant, store.PlanHobby, 3, fixedClock()().Add(-time.Hour))
	for _, r := range []store.HourlyRow{
		{ServiceID: "srv-live", Kind: store.UsageKindInstanceSeconds, Tier: "starter", Quantity: 3600},
		{ServiceID: "srv-live", Kind: store.UsageKindInstanceSeconds, Tier: "free", Quantity: 1800},
		{ServiceID: "srv-live", Kind: store.UsageKindEgressBytes, Quantity: 1 << 40},
		{ServiceID: "srv-gone", Kind: store.UsageKindInstanceSeconds, Tier: "starter", Quantity: 7200},
		{ServiceID: "srv-gone", Kind: store.UsageKindBuildSeconds, Quantity: 60},
		{ServiceID: "srv-gone", Kind: "meter_of_the_future", Quantity: 7},
		{ServiceID: "dpg-1", ResourceKind: store.ResourceKindPostgres, Kind: store.UsageKindStorageGBSeconds, Quantity: 500},
		{ServiceID: "sbx-1", ResourceKind: store.ResourceKindSandbox, Kind: store.UsageKindSandboxComputeSeconds, Tier: "starter", Quantity: 4845},
		// Unbilled: the store has no sandboxUsageBilledFrom.
		{ServiceID: "sbx-1", ResourceKind: store.ResourceKindSandbox, Kind: store.UsageKindSandboxCPUSeconds, Tier: "starter", Quantity: 11},
		{ServiceID: "ags-1", ResourceKind: store.ResourceKindAgentSession, Kind: store.UsageKindAgentModelCostMicroUSD, Tier: "model-a", Quantity: 2_000_000},
		{ServiceID: "ags-1", ResourceKind: store.ResourceKindAgentSession, Kind: store.UsageKindAgentModelInputTokens, Tier: "model-a", Quantity: 900},
	} {
		r.WorkspaceID, r.WindowStart = tenant, time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)
		if err := st.UpsertUsageHourly(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	f := &workFixture{calls: map[string]int{}}
	f.svc = svcWithTenant(st, tenant)
	f.svc.Store = countingUsageStore{st, f.calls}
	f.svc.Client = countingListClient{datastoreClient(t, tenant, []string{"dpg-1"}, nil), f.calls}
	f.svc.Audit = f
	f.svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
		f.calls["plan"]++
		return store.PlanHobby, f.planErr
	})
	f.svc.Billing = countingBillingReader{&fakeBillingReader{result: sampleBilling()}, f.calls}
	return f
}

type countingBillingReader struct {
	BillingReader
	calls map[string]int
}

func (r countingBillingReader) BillingFor(ctx context.Context, id string, from, to time.Time) (*billing.Billing, error) {
	r.calls["stripe"]++
	return r.BillingReader.BillingFor(ctx, id, from, to)
}

// read runs one `usage` query with nothing counted before it.
func (f *workFixture) read(t *testing.T, selection string) (map[string]any, []error) {
	t.Helper()
	return f.readAs(t, withIdentity(context.Background()), selection)
}

// readAs is read as ctx's caller.
func (f *workFixture) readAs(t *testing.T, ctx context.Context, selection string) (map[string]any, []error) {
	t.Helper()
	clear(f.calls)
	f.audited = nil
	schema, err := buildTestSchema(f.svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ usage { ` + selection + ` } }`, Context: ctx})
	var errs []error
	for _, e := range res.Errors {
		errs = append(errs, e)
	}
	data, _ := res.Data.(map[string]any)
	usage, _ := data["usage"].(map[string]any)
	return usage, errs
}

func (f *workFixture) mustRead(t *testing.T, selection string) map[string]any {
	t.Helper()
	usage, errs := f.read(t, selection)
	if len(errs) > 0 || usage == nil {
		t.Fatalf("usage { %s } = %v, errors %v", selection, usage, errs)
	}
	return usage
}

func TestUsageReadDoesOnlyTheWorkItsFieldsNeed(t *testing.T) {
	for _, tc := range []struct {
		name, selection string
		want            map[string]int
	}{
		{"installed phone", installedPhoneSelection, map[string]int{"rows": 1, "coverage": 1}},
		{"totals phone", totalsPhoneSelection, map[string]int{"rows": 1, "coverage": 1}},
		{"included usage", `buildMinutes { used } includedBandwidth { used }`, map[string]int{"rows": 1, "plan": 1}},
		{"cost without names", `estimatedCost { totalUsd } agentModel { monthToDateUsd }`, map[string]int{"rows": 1, "sandboxes": 1, "plan": 1}},
		{"billing", `billing { credits { availableUsd } }`, map[string]int{"rows": 1, "stripe": 1}},
		// Every shared piece of work once, asked for twice.
		{"everything, twice", everySelection() + ` again: estimatedCost { totalUsd } more: billing { invoices { id } }`, map[string]int{
			"rows": 1, "coverage": 1, "sandboxes": 1, "plan": 1, "stripe": 1, "domains": 1,
			"workspaceApps": 1, "names": 1, "sessions": 1, "DatabaseList": 1, "KeyValueList": 1,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWorkFixture(t)
			f.mustRead(t, tc.selection)
			if !maps.Equal(f.calls, tc.want) {
				t.Errorf("work = %v, want %v", f.calls, tc.want)
			}
		})
	}
}

// A field reads the same alone as beside every other one, so no part a field
// needs is missing from its selection's work.
func TestUsageFieldReadsTheSameAloneAsInTheFullSelection(t *testing.T) {
	f := newWorkFixture(t)
	f.svc.PlanFees = planFeePeriods{periods: []store.PlanFeePeriod{{WorkspaceID: "tea-001", Plan: store.PlanPro, ChargedFrom: fixedClock()().AddDate(0, -2, 0)}}}
	full := f.mustRead(t, everySelection())
	for field, selection := range summarySelections {
		if alone := f.mustRead(t, selection); !reflect.DeepEqual(alone[field], full[field]) {
			t.Errorf("%s alone = %v, in the full selection %v", field, alone[field], full[field])
		}
	}
	if len(full) != len(usageSummaryGQLType.Fields()) {
		t.Errorf("summarySelections covers %d of UsageSummary's %d fields", len(full), len(usageSummaryGQLType.Fields()))
	}

	// Subfields that need work of their own.
	services := f.mustRead(t, `services { serviceId deleted }`)["services"].([]any)
	costs := f.mustRead(t, `estimatedCost { resources { serviceId serviceName } }`)["estimatedCost"].(map[string]any)["resources"].([]any)
	tiers := f.mustRead(t, `services { rows { tier } }`)["services"].([]any)
	raw, _ := json.Marshal([]any{services, costs, tiers})
	for _, want := range []string{
		`{"deleted":true,"serviceId":"srv-gone"}`, `{"deleted":false,"serviceId":"srv-live"}`,
		`{"serviceId":"srv-live","serviceName":"web"}`, `{"tier":"4c-8g"}`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %s in %s", want, raw)
		}
	}
}

// Totals are every row added up by meter, and services still lists every
// resource with usage: installed phones add its rows up themselves.
func TestUsageTotalsAreTheSumOfEveryResourcesRows(t *testing.T) {
	f := newWorkFixture(t)
	usage := f.mustRead(t, `totals { kind total } services { serviceId rows { kind total } }`)
	var kinds []string
	totals := map[string]float64{}
	for _, raw := range usage["totals"].([]any) {
		total := raw.(map[string]any)
		kinds = append(kinds, total["kind"].(string))
		totals[total["kind"].(string)] = total["total"].(float64)
	}
	want := map[string]float64{
		store.UsageKindInstanceSeconds: 12600, store.UsageKindEgressBytes: 1 << 40, store.UsageKindBuildSeconds: 60,
		"meter_of_the_future": 7, store.UsageKindStorageGBSeconds: 500, store.UsageKindSandboxComputeSeconds: 4845,
		store.UsageKindSandboxCPUSeconds: 11, store.UsageKindAgentModelCostMicroUSD: 2_000_000, store.UsageKindAgentModelInputTokens: 900,
	}
	if !maps.Equal(totals, want) || len(kinds) != len(want) {
		t.Errorf("totals = %v (kinds %v), want %v", totals, kinds, want)
	}
	summed := map[string]float64{}
	var ids []string
	for _, raw := range usage["services"].([]any) {
		svc := raw.(map[string]any)
		ids = append(ids, svc["serviceId"].(string))
		for _, row := range svc["rows"].([]any) {
			summed[row.(map[string]any)["kind"].(string)] += row.(map[string]any)["total"].(float64)
		}
	}
	if !maps.Equal(summed, totals) {
		t.Errorf("rows add up to %v, totals say %v", summed, totals)
	}
	if want := []string{"ags-1", "dpg-1", "sbx-1", "srv-gone", "srv-live"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("services = %v, want %v", ids, want)
	}

	// The store keeps a zero run-time row: a meter that read nothing is not an
	// absent one.
	idle := svcWithTenant(newMemUsageStore(), "tea-001")
	if err := idle.Store.UpsertUsageHourly(context.Background(), store.HourlyRow{
		WorkspaceID: "tea-001", ServiceID: "srv-idle", Kind: store.UsageKindInstanceSeconds, Tier: "starter",
		WindowStart: time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	f.svc = idle
	if got, want := f.mustRead(t, `totals { kind total }`)["totals"], []any{map[string]any{"kind": store.UsageKindInstanceSeconds, "total": 0.0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("an idle service's totals = %v, want %v", got, want)
	}
	f.svc.Workspace = staticTenant{"tea-empty"}
	if got := f.mustRead(t, `totals { kind }`)["totals"]; !reflect.DeepEqual(got, []any{}) {
		t.Errorf("a workspace without usage has totals %v, want []", got)
	}
}

func TestUsagePlanFailureFailsOnlyTheFieldsThatNeedThePlan(t *testing.T) {
	f := newWorkFixture(t)
	f.planErr = errors.New("plan store down")

	usage, errs := f.read(t, totalsPhoneSelection+` billing { credits { availableUsd } } estimatedCost { totalUsd } customDomains { used }`)
	if len(errs) != 2 || usage["estimatedCost"] != nil || usage["customDomains"] != nil {
		t.Errorf("estimatedCost = %v, customDomains = %v, errors %v; want both null with an error each", usage["estimatedCost"], usage["customDomains"], errs)
	}
	if usage["period"] != "2026-07" || usage["billing"] == nil || len(usage["totals"].([]any)) == 0 {
		t.Errorf("fields that need no plan = %v, want them served", usage)
	}
	for _, sel := range []string{`buildMinutes { used }`, `includedBandwidth { used }`, `agentModel { monthToDateUsd }`} {
		if _, errs := f.read(t, sel); len(errs) != 1 {
			t.Errorf("%s errors = %v, want the plan failure rather than a zero", sel, errs)
		}
	}

	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/usage", nil).WithContext(withIdentity(context.Background())))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("REST with no plan = %d %s, want 500", rec.Code, rec.Body)
	}
}

// What a query selects changes neither who may read usage nor what the read
// is recorded as.
func TestUsageTotalsKeepTheReadsAuthorizationAndAudit(t *testing.T) {
	f := newWorkFixture(t)
	f.mustRead(t, everySelection())
	full := f.audited
	f.mustRead(t, totalsPhoneSelection)
	if !reflect.DeepEqual(auditVerbs(f.audited), auditVerbs(full)) {
		t.Errorf("a totals read audits %v, the full one %v", auditVerbs(f.audited), auditVerbs(full))
	}

	f.svc.Base.Authz = billingRoleChecker{role: "contributor"}
	usage, errs := f.read(t, totalsPhoneSelection)
	if usage != nil || len(errs) != 1 || !strings.Contains(errs[0].Error(), "forbidden") {
		t.Errorf("a Contributor reads totals = %v, errors %v; want forbidden", usage, errs)
	}
	if len(f.calls) != 0 {
		t.Errorf("a refused read did %v, want nothing", f.calls)
	}
	if got := auditVerbs(f.audited); !reflect.DeepEqual(got, []string{AuditVerbMonthToDate}) {
		t.Errorf("a refused read audits %v, want %s", got, AuditVerbMonthToDate)
	}
}

// No app a person connected over OAuth reads usage, cost or invoices, as on
// Render, whose OAuth reaches only an MCP server with no usage tool: neither
// GraphQL's read nor REST's and MCP's does any work, asks Stripe or records a
// workspace decision. The bex CLI holding bex.read alone reads it all.
func TestAConnectedAppReadsNoUsage(t *testing.T) {
	f := newWorkFixture(t)
	f.svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	person := func(clientID string, scopes ...string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "user:alice", Method: core.MethodOAuth2, Human: true, ClientID: clientID, CanonicalScopes: strings.Join(scopes, " "),
		})
	}
	app := person("claude", core.ScopeRead, core.ScopeWrite)
	const says = "apps connected with OAuth cannot do this; use the bex dashboard or CLI"

	usage, errs := f.readAs(t, app, everySelection())
	if usage != nil || len(errs) != 1 || errs[0].Error() != says {
		t.Errorf("a connected app's GraphQL read = %v, errors %v; want %q", usage, errs, says)
	}
	if _, err := f.svc.monthToDateAt(app, "", "", f.svc.Now().UTC()); !errors.Is(err, core.ErrForbidden) || err.Error() != says {
		t.Errorf("a connected app's REST and MCP read = %v, want %q", err, says)
	}
	if len(f.calls) != 0 || len(f.audited) != 0 {
		t.Errorf("a refused read did %v and audited %v, want nothing", f.calls, auditVerbs(f.audited))
	}

	usage, errs = f.readAs(t, person("bex-cli", core.ScopeRead), `estimatedCost { totalUsd } billing { invoices { id } }`)
	if len(errs) != 0 || usage["billing"] == nil || f.calls["stripe"] != 1 {
		t.Errorf("the bex CLI's read = %v, errors %v, work %v; want the cost and the invoices", usage, errs, f.calls)
	}
}

func auditVerbs(events []core.AuditEvent) []string {
	var verbs []string
	for _, ev := range events {
		verbs = append(verbs, ev.Verb)
	}
	return verbs
}
