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
	"context"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// plan_catalog.go answers the workspace plan facts the plan pages compare
// (the confirmation's New plan summary): seats, included custom domains, the
// log-retention window, kept builds, the environments-per-project cap and
// the Pro/Scale feature gates, plus each extra custom domain's price. Every
// fact is read from the table that enforces it (store.LimitsFor, the core
// plan gates, the pricing sheet), so the dashboard renders bex-api's answer
// instead of a hand-kept copy that can drift from enforcement.

// WorkspacePlanFacts is one plan's comparison facts. A nil limit is
// unlimited, matching the enforcement tables' zero-means-unlimited shape.
type WorkspacePlanFacts struct {
	ID                     string
	MaxMembers             *int
	IncludedCustomDomains  *int
	LogRetentionDays       int
	KeptBuilds             int
	EnvironmentsPerProject *int
	RequestLogs            bool
	AuditLogs              bool
	Organization           bool
	CustomDomainPriceUsd   string
	// FeeCharged says a workspace that moves to the plan now is charged its
	// monthly fee from that moment (w4/m689); false while the fees are not live
	// and for a plan with none.
	FeeCharged bool
}

// WorkspacePlans lists every workspace plan's facts in ladder order. Any
// authenticated caller may read it (RelCanView, like the workspaces list):
// the facts are the public shape of a plan, not a workspace's state.
func (s *Service) WorkspacePlans(ctx context.Context) ([]WorkspacePlanFacts, error) {
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	price := pricing.Default.CustomDomainMonthlyUSD()
	fees, ok := s.Store.(interface{ PlanFeeLive(at time.Time) bool })
	live := ok && fees.PlanFeeLive(s.Now())
	out := make([]WorkspacePlanFacts, 0, len(store.WorkspacePlans))
	for _, plan := range store.WorkspacePlans {
		facts := WorkspacePlanFacts{
			ID:                   plan,
			LogRetentionDays:     int(core.LogRetention(plan).Hours() / 24),
			RequestLogs:          core.PlanAllows(plan, core.FeatureRequestLogs),
			AuditLogs:            core.PlanAllows(plan, core.FeatureAuditLogs),
			Organization:         core.OrganizationPlan(plan),
			CustomDomainPriceUsd: price,
			FeeCharged:           live && pricing.Default.WorkspaceFeeCents(plan) > 0,
		}
		if n := store.LimitsFor(plan).MaxMembers; n > 0 {
			facts.MaxMembers = &n
		}
		if n, unlimited := core.IncludedCustomDomains(plan); !unlimited {
			facts.IncludedCustomDomains = &n
		}
		if n, ok := core.KeptBuilds(plan); ok {
			facts.KeptBuilds = n
		}
		if n := core.MaxEnvironmentsPerProject(plan); n > 0 {
			facts.EnvironmentsPerProject = &n
		}
		out = append(out, facts)
	}
	return out, nil
}

func intOrNil(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

var workspacePlanGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "WorkspacePlan",
	Description: "One workspace plan's comparison facts (seats, included custom domains, retention, kept builds, gates and the extra-domain price), derived from the tables that enforce them.",
	Fields: graphql.Fields{
		"id":                     gqlutil.ReqStrField(func(f WorkspacePlanFacts) any { return f.ID }),
		"maxMembers":             gqlutil.Typed(graphql.Int, func(f WorkspacePlanFacts) any { return intOrNil(f.MaxMembers) }),
		"includedCustomDomains":  gqlutil.Typed(graphql.Int, func(f WorkspacePlanFacts) any { return intOrNil(f.IncludedCustomDomains) }),
		"logRetentionDays":       gqlutil.IntField(func(f WorkspacePlanFacts) any { return f.LogRetentionDays }),
		"keptBuilds":             gqlutil.IntField(func(f WorkspacePlanFacts) any { return f.KeptBuilds }),
		"environmentsPerProject": gqlutil.Typed(graphql.Int, func(f WorkspacePlanFacts) any { return intOrNil(f.EnvironmentsPerProject) }),
		"requestLogs":            gqlutil.BoolField(func(f WorkspacePlanFacts) any { return f.RequestLogs }),
		"auditLogs":              gqlutil.BoolField(func(f WorkspacePlanFacts) any { return f.AuditLogs }),
		"organization":           gqlutil.BoolField(func(f WorkspacePlanFacts) any { return f.Organization }),
		"customDomainPriceUsd":   gqlutil.StrField(func(f WorkspacePlanFacts) any { return f.CustomDomainPriceUsd }),
		"feeCharged":             gqlutil.BoolField(func(f WorkspacePlanFacts) any { return f.FeeCharged }),
	},
})

// workspacePlansField is the workspacePlans query: the plan pages' facts,
// read by any authenticated caller.
func (s *Service) workspacePlansField() *graphql.Field {
	return &graphql.Field{
		Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(workspacePlanGQLType))),
		Description: "Every workspace plan's comparison facts, in ladder order.",
		Resolve: func(p graphql.ResolveParams) (any, error) {
			return s.WorkspacePlans(p.Context)
		},
	}
}
