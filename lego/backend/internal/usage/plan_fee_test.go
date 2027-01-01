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
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w4/m689: a whole month costs exactly the listed price however long the month
// is, and no time before the fee's start date costs anything.
func TestPlanFeesOwed(t *testing.T) {
	day := 24 * time.Hour
	for _, tc := range []struct {
		name         string
		month, until time.Time
		period       store.PlanFeePeriod
		cents        int64
	}{
		{"28 days", date(2027, 2, 1), date(2027, 3, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 1, 1)}, 34930},
		{"31 days", date(2027, 3, 1), date(2027, 4, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 1, 1)}, 34930},
		{"the month so far", date(2027, 4, 1), date(2027, 4, 16), store.PlanFeePeriod{ChargedFrom: date(2027, 1, 1)}, 17465},
		{"before the announced date", date(2027, 4, 1), date(2027, 4, 16), store.PlanFeePeriod{ChargedFrom: date(2027, 4, 16)}, 0},
		{"announced inside the month", date(2027, 4, 1), date(2027, 5, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 4, 28)}, 3493},
		{"left before the announced date", date(2027, 4, 1), date(2027, 5, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 4, 20), EndedAt: date(2027, 4, 10)}, 0},
		{"left inside the month", date(2027, 4, 1), date(2027, 5, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 1, 1), EndedAt: date(2027, 4, 4)}, 3493},
		{"on the plan for a second", date(2027, 4, 1), date(2027, 5, 1), store.PlanFeePeriod{ChargedFrom: date(2027, 4, 1), EndedAt: date(2027, 4, 1).Add(time.Second)}, 0},
	} {
		p := tc.period
		p.WorkspaceID, p.Plan, p.StartedAt = "tea-a", store.PlanScale, tc.month.Add(-60*day)
		got := planFeesOwed([]store.PlanFeePeriod{p}, tc.month, tc.until)[store.PlanFeeKey{WorkspaceID: "tea-a", Kind: store.UsageKindPlanFeeMicroUSD, Plan: store.PlanScale}]
		if got != tc.cents*10_000 {
			t.Errorf("%s: owed %d micro-USD, want %d cents", tc.name, got, tc.cents)
		}
	}
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// planFeePeriods is a PlanFeeStore whose fees are live, for reads alone.
// Its month is idle unless notIdle says otherwise.
type planFeePeriods struct {
	PlanFeeStore
	periods []store.PlanFeePeriod
	notIdle bool
}

func (planFeePeriods) PlanFeeLive(time.Time) bool { return true }

func (p planFeePeriods) WorkspaceIdleInMonth(context.Context, string, time.Time) (bool, error) {
	return !p.notIdle, nil
}

func (p planFeePeriods) PlanFeePeriods(context.Context, string, time.Time, time.Time) ([]store.PlanFeePeriod, error) {
	return p.periods, nil
}

// chargeLines are a usage answer's estimate lines as "kind tier cost".
func chargeLines(r usageResponse) []string {
	var out []string
	for _, res := range r.EstimatedCost.Resources {
		for _, c := range res.Charges {
			out = append(out, c.Kind+" "+c.Tier+" "+c.CostUSD)
		}
	}
	return out
}

// planFeeAnswers reads period from REST, GraphQL and MCP, and REST's raw body.
func planFeeAnswers(t *testing.T, svc *Service, period string) (map[string]usageResponse, map[string]json.RawMessage) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := getUsageREST(t, mux, "period="+period)
	var viaREST, viaGraphQL usageResponse
	var fields map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal(rec.Body.Bytes(), &viaREST), json.Unmarshal(rec.Body.Bytes(), &fields)); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST: status %d, %v: %s", rec.Code, err, rec.Body)
	}

	schema, err := buildTestSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: periodCtx(), VariableValues: map[string]any{"period": period}, RequestString: `query($period: String) { usage(period: $period) {
		planFee { plan usdPerMonth chargedFrom } planFeeWaived { month plan amountUsd }
		estimatedCost { totalUsd resources { resourceKind costUsd charges { kind tier costUsd } } } } }`})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	raw, _ := json.Marshal(gql.Data.(map[string]any)["usage"])
	if err := json.Unmarshal(raw, &viaGraphQL); err != nil {
		t.Fatalf("GraphQL: %v: %s", err, raw)
	}

	viaMCP, _ := callGetUsage(t, svc, map[string]any{"period": period})
	return map[string]usageResponse{"REST": viaREST, "GraphQL": viaGraphQL, "MCP": viaMCP.usageResponse}, fields
}

// w4/m689: the three API surfaces say the same about a workspace's plan fee:
// its price and start date before and after it starts, what the month has cost
// so far, and a past idle month's waiver. Where no fee applies, none of them
// says anything, and REST has no such key.
func TestPlanFeeAcrossAdapters(t *testing.T) {
	now := fixedClock()()
	month := store.MonthStartUTC(now)
	past := month.AddDate(0, -1, 0)
	pro := func(from time.Time) []store.PlanFeePeriod {
		return []store.PlanFeePeriod{{WorkspaceID: "tea-fee", Plan: store.PlanPro, StartedAt: past.AddDate(0, -1, 0), ChargedFrom: from}}
	}
	recorded := func(kind string, window time.Time, cents int64) store.HourlyRow {
		return store.HourlyRow{WorkspaceID: "tea-fee", ServiceID: "tea-fee", ResourceKind: store.ResourceKindWorkspacePlan,
			Kind: kind, Tier: store.PlanPro, WindowStart: window, Quantity: cents * 10_000}
	}
	soFar := pricing.FormatUSD(float64(planFeesOwed(pro(past), month, now)[store.PlanFeeKey{WorkspaceID: "tea-fee", Kind: store.UsageKindPlanFeeMicroUSD, Plan: store.PlanPro}]) / 1e6)
	announced := now.AddDate(0, 0, 20).UTC()
	fee := func(from time.Time) *PlanFee {
		return &PlanFee{Plan: store.PlanPro, USDPerMonth: "17.50", ChargedFrom: from.Format(time.RFC3339)}
	}
	for _, tc := range []struct {
		name    string
		period  time.Time
		periods []store.PlanFeePeriod
		rows    []store.HourlyRow
		notIdle bool
		fee     *PlanFee
		waived  *PlanFeeWaived
		total   string
		lines   []string
	}{
		{name: "no fee", period: month, total: "0.00"},
		{name: "announced", period: month, periods: pro(announced), fee: fee(announced), total: "0.00"},
		{name: "announced, read for a past month", period: past, periods: pro(announced), total: "0.00"},
		{name: "this month so far", period: month, periods: pro(past), fee: fee(past), total: soFar, lines: []string{"plan_fee_microusd pro " + soFar}},
		{name: "this month, partly settled", period: month, periods: pro(past), rows: []store.HourlyRow{recorded(store.UsageKindPlanFeeMicroUSD, month, 100)},
			fee: fee(past), total: soFar, lines: []string{"plan_fee_microusd pro " + soFar}},
		{name: "a past month not written yet", period: past, periods: pro(past), fee: fee(past), total: "17.50", lines: []string{"plan_fee_microusd pro 17.50"}},
		{name: "a waived month", period: past, periods: pro(past),
			rows: []store.HourlyRow{recorded(store.UsageKindPlanFeeMicroUSD, lastHour(past), 1750), recorded(store.UsageKindPlanFeeWaivedMicroUSD, lastHour(past), 1750)},
			fee:  fee(past), waived: &PlanFeeWaived{Month: past.Format(periodLayout), Plan: store.PlanPro, AmountUSD: "17.50"},
			total: "0.00", lines: []string{"plan_fee_microusd pro 17.50", "plan_fee_waived_microusd pro -17.50"}},
		{name: "settled while idle, active since", period: past, periods: pro(past), notIdle: true,
			rows:  []store.HourlyRow{recorded(store.UsageKindPlanFeeMicroUSD, lastHour(past), 875), recorded(store.UsageKindPlanFeeWaivedMicroUSD, lastHour(past), 875)},
			fee:   fee(past),
			total: "17.50", lines: []string{"plan_fee_microusd pro 26.25", "plan_fee_waived_microusd pro -8.75"}},
		{name: "left the plan", period: month, periods: []store.PlanFeePeriod{{WorkspaceID: "tea-fee", Plan: store.PlanPro, StartedAt: past, ChargedFrom: past, EndedAt: month}}, total: "0.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newMemUsageStore()
			for _, r := range tc.rows {
				if err := st.UpsertUsageHourly(context.Background(), r); err != nil {
					t.Fatal(err)
				}
			}
			svc := svcWithTenant(st, "tea-fee")
			svc.PlanFees = planFeePeriods{periods: tc.periods, notIdle: tc.notIdle}
			answers, fields := planFeeAnswers(t, svc, tc.period.Format(periodLayout))
			for surface, got := range answers {
				if !reflect.DeepEqual(got.PlanFee, tc.fee) || !reflect.DeepEqual(got.PlanFeeWaived, tc.waived) {
					t.Errorf("%s: planFee %+v, planFeeWaived %+v; want %+v, %+v", surface, got.PlanFee, got.PlanFeeWaived, tc.fee, tc.waived)
				}
				if got.EstimatedCost.TotalUSD != tc.total || !reflect.DeepEqual(chargeLines(got), tc.lines) {
					t.Errorf("%s: estimate %s %q, want %s %q", surface, got.EstimatedCost.TotalUSD, chargeLines(got), tc.total, tc.lines)
				}
			}
			for key, want := range map[string]bool{"planFee": tc.fee != nil, "planFeeWaived": tc.waived != nil} {
				if _, has := fields[key]; has != want {
					t.Errorf("REST has the key %s = %t, want %t", key, has, want)
				}
			}
		})
	}
}
