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

package workspaces

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestWorkspacePlans pins the catalog the plan pages render against the
// enforcing tables: a change to a plan's seats, included domains, retention,
// kept builds, environment cap, gates or domain price must move the catalog
// answer in the same commit, never the dashboard's copy alone (the dashboard
// no longer keeps one).
func TestWorkspacePlans(t *testing.T) {
	svc := allowSvc(newFakeEffectsStore(), &fakeGranter{}, nil, nil)
	got, err := svc.WorkspacePlans(ctxAs("user-a"))
	if err != nil {
		t.Fatalf("WorkspacePlans: %v", err)
	}
	one, two, fifteen, twentyFive := 1, 2, 15, 25
	price := pricing.Default.CustomDomainMonthlyUSD()
	want := []WorkspacePlanFacts{
		{
			ID:                     store.PlanHobby,
			MaxMembers:             &one,
			IncludedCustomDomains:  &two,
			LogRetentionDays:       7,
			KeptBuilds:             5,
			EnvironmentsPerProject: &two,
			CustomDomainPriceUsd:   price,
		},
		{
			ID:                    store.PlanPro,
			IncludedCustomDomains: &fifteen,
			LogRetentionDays:      14,
			KeptBuilds:            15,
			RequestLogs:           true,
			AuditLogs:             true,
			CustomDomainPriceUsd:  price,
		},
		{
			ID:                    store.PlanScale,
			IncludedCustomDomains: &twentyFive,
			LogRetentionDays:      30,
			KeptBuilds:            30,
			RequestLogs:           true,
			AuditLogs:             true,
			Organization:          true,
			CustomDomainPriceUsd:  price,
		},
		{
			ID:                   store.PlanEnterprise,
			LogRetentionDays:     30,
			KeptBuilds:           30,
			RequestLogs:          true,
			AuditLogs:            true,
			Organization:         true,
			CustomDomainPriceUsd: price,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("WorkspacePlans =\n%+v\nwant:\n%+v", got, want)
	}
	if got[0].CustomDomainPriceUsd == "" {
		t.Fatal("custom domain price must come from the pricing sheet, not be empty")
	}

	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: newFakeEffectsStore()}
	if _, err := denied.WorkspacePlans(ctxAs("user-b")); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("unauthenticated caller: want ErrForbidden, got %v", err)
	}
}

// planFeeStore is the fake store with the plan fees live or not.
type planFeeStore struct {
	*fakeEffectsStore
	live bool
}

func (s planFeeStore) PlanFeeLive(time.Time) bool { return s.live }

// w4/m689: the plan pages say a plan's fee is charged from the move only once
// it is, and only for a plan that has one.
func TestWorkspacePlansSayWhichFeesAreCharged(t *testing.T) {
	for _, live := range []bool{true, false} {
		got, err := allowSvc(planFeeStore{newFakeEffectsStore(), live}, &fakeGranter{}, nil, nil).WorkspacePlans(ctxAs("user-a"))
		if err != nil {
			t.Fatal(err)
		}
		for _, plan := range got {
			if want := live && (plan.ID == store.PlanPro || plan.ID == store.PlanScale); plan.FeeCharged != want {
				t.Errorf("fees live %t: %s feeCharged = %t, want %t", live, plan.ID, plan.FeeCharged, want)
			}
		}
	}
}
