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
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// graphql.go is the usage GraphQL fragment. The `usage` query is a bex
// dashboard companion alongside `monthToDateBandwidth` — workspace-scoped (no
// per-resource filter needed) and returning the same data as GET /v1/usage,
// including the estimatedCost breakdown (w8/m7).

var usageRowGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "UsageRow",
	Fields: graphql.Fields{
		"kind": gqlutil.StrField(func(r store.UsageSummaryRow) any { return r.Kind }),
		"tier": gqlutil.StrField(func(r store.UsageSummaryRow) any { return r.Tier }),
		// GraphQL Int is signed 32-bit. Storage GB-seconds (and egress bytes)
		// routinely exceed that, so expose the int64 quantity through Float;
		// IEEE-754 remains exact for every realistic monthly counter here.
		"total": gqlutil.FloatField(func(r store.UsageSummaryRow) any { return r.Total }),
		// unbilled marks sandbox CPU or memory recorded before
		// estimatedCost.sandboxUsageBilledFrom, or for an agent session's
		// sandbox before estimatedCost.agentSandboxUsageBilledFrom: shown,
		// never charged (w22/m314, w6/m566). It also marks the datastore
		// storage reading that does not bill: storage_capacity_gb_seconds
		// before estimatedCost.storageCapacityBilledFrom, storage_gb_seconds
		// from it (w4/m713).
		"unbilled": gqlutil.BoolField(func(r store.UsageSummaryRow) any { return r.Unbilled }),
	},
})

var serviceUsageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ServiceUsage",
	Fields: graphql.Fields{
		"serviceId":    gqlutil.StrField(func(s ServiceUsage) any { return s.ServiceID }),
		"serviceName":  gqlutil.StrField(func(s ServiceUsage) any { return s.ServiceName }),
		"deleted":      gqlutil.BoolField(func(s ServiceUsage) any { return s.Deleted }),
		"resourceKind": gqlutil.StrField(func(s ServiceUsage) any { return s.ResourceKind }),
		"rows":         gqlutil.Typed(graphql.NewList(usageRowGQLType), func(s ServiceUsage) any { return s.Rows }),
	},
})

var meterEstimateGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "MeterEstimate",
	Fields: graphql.Fields{
		"kind":         gqlutil.StrField(func(m pricing.MeterEstimate) any { return m.Kind }),
		"tier":         gqlutil.StrField(func(m pricing.MeterEstimate) any { return m.Tier }),
		"resourceKind": gqlutil.StrField(func(m pricing.MeterEstimate) any { return m.ResourceKind }),
		"costUsd":      gqlutil.StrField(func(m pricing.MeterEstimate) any { return m.CostUSD }),
	},
})

var chargeLineGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ChargeLine",
	Fields: graphql.Fields{
		"kind":     gqlutil.StrField(func(c pricing.ChargeLine) any { return c.Kind }),
		"tier":     gqlutil.StrField(func(c pricing.ChargeLine) any { return c.Tier }),
		"unit":     gqlutil.StrField(func(c pricing.ChargeLine) any { return c.Unit }),
		"rateUsd":  gqlutil.StrField(func(c pricing.ChargeLine) any { return c.RateUSD }),
		"quantity": gqlutil.StrField(func(c pricing.ChargeLine) any { return c.Quantity }),
		// included is the part of quantity the plan's included build minutes
		// covered; empty when none did (docs/ADR030 §13).
		"included": gqlutil.StrField(func(c pricing.ChargeLine) any { return c.Included }),
		"costUsd":  gqlutil.StrField(func(c pricing.ChargeLine) any { return c.CostUSD }),
		// unbilled marks a sandbox CPU or memory line recorded before
		// EstimatedCost.sandboxUsageBilledFrom, or for an agent session's
		// sandbox before EstimatedCost.agentSandboxUsageBilledFrom, and the
		// datastore storage line that does not bill on either side of
		// EstimatedCost.storageCapacityBilledFrom: its rate is 0 (w22/m314,
		// w6/m566, w4/m713).
		"unbilled": gqlutil.BoolField(func(c pricing.ChargeLine) any { return c.Unbilled }),
	},
})

var resourceEstimateGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ResourceEstimate",
	Fields: graphql.Fields{
		"serviceId":   gqlutil.StrField(func(r pricing.ResourceEstimate) any { return r.ServiceID }),
		"serviceName": gqlutil.StrField(func(r pricing.ResourceEstimate) any { return r.ServiceName }),
		// deleted reports confirmed absence independently of name retention.
		"deleted":      gqlutil.BoolField(func(r pricing.ResourceEstimate) any { return r.Deleted }),
		"resourceKind": gqlutil.StrField(func(r pricing.ResourceEstimate) any { return r.ResourceKind }),
		"costUsd":      gqlutil.StrField(func(r pricing.ResourceEstimate) any { return r.CostUSD }),
		"charges":      gqlutil.Typed(graphql.NewList(chargeLineGQLType), func(r pricing.ResourceEstimate) any { return r.Charges }),
	},
})

var estimatedCostGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EstimatedCost",
	Fields: graphql.Fields{
		"totalUsd": gqlutil.StrField(func(e pricing.EstimatedCost) any { return e.TotalUSD }),
		"meters":   gqlutil.Typed(graphql.NewList(meterEstimateGQLType), func(e pricing.EstimatedCost) any { return e.Meters }),
		// resources is the same total grouped by the resource that incurred it
		// — what a bill needs to answer "which service costs me money".
		"resources": gqlutil.Typed(graphql.NewList(resourceEstimateGQLType), func(e pricing.EstimatedCost) any { return e.Resources }),
		// sandboxUsageBilledFrom is the RFC 3339 instant from which a running
		// sandbox is billed for used CPU and allocated memory instead of the
		// weighted sandbox compute charge; empty for a period with no sandbox
		// usage (w22/m314).
		"sandboxUsageBilledFrom": gqlutil.StrField(func(e pricing.EstimatedCost) any { return e.SandboxUsageBilledFrom }),
		// agentSandboxUsageBilledFrom is the instant from which an agent
		// session's sandbox is billed the same way; before it, it kept the
		// weighted charge. Empty when sandboxUsageBilledFrom is (w6/m566).
		"agentSandboxUsageBilledFrom": gqlutil.StrField(func(e pricing.EstimatedCost) any { return e.AgentSandboxUsageBilledFrom }),
		// storageCapacityBilledFrom is the RFC 3339 instant from which a
		// Postgres database is billed for its storage capacity and its used
		// storage is shown at $0, and a Key Value's storage is not charged;
		// empty for a period with no datastore storage (w4/m713).
		"storageCapacityBilledFrom": gqlutil.StrField(func(e pricing.EstimatedCost) any { return e.StorageCapacityBilledFrom }),
	},
})

var usageCoverageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "UsageCoverage",
	Fields: graphql.Fields{
		"state": &graphql.Field{Type: graphql.NewNonNull(graphql.String), Resolve: gqlutil.Field(func(c Coverage) any {
			if c.State == "" {
				return CoverageUnknown
			}
			return c.State
		})},
		"through": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(c Coverage) any {
			if c.Through.IsZero() {
				return nil
			}
			return c.Through.UTC().Format(time.RFC3339)
		})},
		"degradedSources": &graphql.Field{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))), Resolve: gqlutil.Field(func(c Coverage) any {
			if c.DegradedSources == nil {
				return []string{}
			}
			return c.DegradedSources
		})},
	},
})

// billingAmountGQLType and invoiceGQLType mirror billing.Amount / billing.Invoice
// (the same fields the REST/MCP JSON carries) so the three surfaces stay
// identical (ADR006 one-core/thin-adapters).
var billingAmountGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BillingAmount",
	Fields: graphql.Fields{
		// amountUsd is the gross rated charge; creditsAppliedUsd and
		// amountDueUsd are what credit took off it and what is actually
		// collected (w6/m98 — one netted field could not say all three).
		"amountUsd":         gqlutil.StrField(func(a billing.Amount) any { return a.AmountUSD }),
		"creditsAppliedUsd": gqlutil.StrField(func(a billing.Amount) any { return a.CreditsAppliedUSD }),
		"amountDueUsd":      gqlutil.StrField(func(a billing.Amount) any { return a.AmountDueUSD }),
		"currency":          gqlutil.StrField(func(a billing.Amount) any { return a.Currency }),
		"periodStart":       gqlutil.StrField(func(a billing.Amount) any { return a.PeriodStart }),
		"periodEnd":         gqlutil.StrField(func(a billing.Amount) any { return a.PeriodEnd }),
	},
})

var billingInvoiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BillingInvoice",
	Fields: graphql.Fields{
		"id":                gqlutil.StrField(func(i billing.Invoice) any { return i.ID }),
		"status":            gqlutil.StrField(func(i billing.Invoice) any { return i.Status }),
		"kind":              gqlutil.StrField(func(i billing.Invoice) any { return i.Kind }),
		"amountUsd":         gqlutil.StrField(func(i billing.Invoice) any { return i.AmountUSD }),
		"creditsAppliedUsd": gqlutil.StrField(func(i billing.Invoice) any { return i.CreditsAppliedUSD }),
		"amountDueUsd":      gqlutil.StrField(func(i billing.Invoice) any { return i.AmountDueUSD }),
		"currency":          gqlutil.StrField(func(i billing.Invoice) any { return i.Currency }),
		"periodStart":       gqlutil.StrField(func(i billing.Invoice) any { return i.PeriodStart }),
		"periodEnd":         gqlutil.StrField(func(i billing.Invoice) any { return i.PeriodEnd }),
		// Stripe's hosted invoice page (Pay Now) and PDF (Download PDF),
		// null where Stripe gives none, as REST and MCP omit them (w6/m625).
		"hostedInvoiceUrl": gqlutil.OptionalStrField(func(i billing.Invoice) any { return i.HostedInvoiceURL }),
		"invoicePdfUrl":    gqlutil.OptionalStrField(func(i billing.Invoice) any { return i.InvoicePDFURL }),
	},
})

// billingCreditGrantGQLType and billingCreditsGQLType mirror
// billing.CreditGrant / billing.Credits (the same fields the REST/MCP JSON
// carries) so the three surfaces stay identical (ADR006, w5/m70).
var billingCreditGrantGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BillingCreditGrant",
	Fields: graphql.Fields{
		"name":         gqlutil.StrField(func(g billing.CreditGrant) any { return g.Name }),
		"remainingUsd": gqlutil.StrField(func(g billing.CreditGrant) any { return g.RemainingUSD }),
		"expiresAt":    gqlutil.StrField(func(g billing.CreditGrant) any { return g.ExpiresAt }),
	},
})

var billingCreditsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BillingCredits",
	Fields: graphql.Fields{
		"availableUsd": gqlutil.StrField(func(c billing.Credits) any { return c.AvailableUSD }),
		"currency":     gqlutil.StrField(func(c billing.Credits) any { return c.Currency }),
		"grants":       gqlutil.Typed(graphql.NewList(billingCreditGrantGQLType), func(c billing.Credits) any { return c.Grants }),
	},
})

// billingGQLType is the real Stripe billing object; null when estimate-only.
var billingGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Billing",
	Fields: graphql.Fields{
		"currentCost": &graphql.Field{Type: billingAmountGQLType, Resolve: gqlutil.Field(func(b billing.Billing) any {
			if b.CurrentCost == nil {
				return nil
			}
			return *b.CurrentCost
		})},
		"invoices": gqlutil.Typed(graphql.NewList(billingInvoiceGQLType), func(b billing.Billing) any { return b.Invoices }),
		"credits": &graphql.Field{Type: billingCreditsGQLType, Resolve: gqlutil.Field(func(b billing.Billing) any {
			if b.Credits == nil {
				return nil
			}
			return *b.Credits
		})},
	},
})

var freeInstanceHoursGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "FreeInstanceHours",
	Fields: graphql.Fields{
		"used":     gqlutil.FloatField(func(h FreeInstanceHours) any { return h.Used }),
		"included": gqlutil.FloatField(func(h FreeInstanceHours) any { return h.Included }),
	},
})

var buildMinutesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "BuildMinutes",
	Description: "The period's build minutes against the build minutes the workspace plan includes; included is 0 where no plan applies.", // w6/m308
	Fields: graphql.Fields{
		"used":     gqlutil.FloatField(func(m IncludedUsage) any { return m.Used }),
		"included": gqlutil.FloatField(func(m IncludedUsage) any { return m.Included }),
	},
})

var includedBandwidthGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "IncludedBandwidth",
	Description: "The period's outbound bandwidth, object storage downloads among it, against the bandwidth the workspace plan includes, in GB as billed, 2^30 bytes; included is 0 where no plan applies.", // w6/m319
	Fields: graphql.Fields{
		"used":     gqlutil.FloatField(func(b IncludedUsage) any { return b.Used }),
		"included": gqlutil.FloatField(func(b IncludedUsage) any { return b.Included }),
	},
})

var workspacePlanFeeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "WorkspacePlanFee",
	Description: "The monthly fee of the plan a workspace is on.",
	Fields: graphql.Fields{
		"plan":        gqlutil.ReqStrField(func(f PlanFee) any { return f.Plan }),
		"usdPerMonth": gqlutil.ReqStrField(func(f PlanFee) any { return f.USDPerMonth }),
		// chargedFrom is in the future while the workspace has notice of the fee.
		"chargedFrom": gqlutil.ReqStrField(func(f PlanFee) any { return f.ChargedFrom }),
	},
})

var planFeeWaivedGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "PlanFeeWaived",
	Description: "The plan fee a month with no services and no activity was not charged.",
	Fields: graphql.Fields{
		"month":     gqlutil.ReqStrField(func(w PlanFeeWaived) any { return w.Month }),
		"plan":      gqlutil.ReqStrField(func(w PlanFeeWaived) any { return w.Plan }),
		"amountUsd": gqlutil.ReqStrField(func(w PlanFeeWaived) any { return w.AmountUSD }),
	},
})

var includedCustomDomainsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "IncludedCustomDomains",
	Description: "The workspace's verified custom domains now against the count its plan includes: 2 on Hobby, 15 on Pro, 25 on Scale; unlimited on Enterprise. Each domain above it is charged per domain-month, prorated, as the custom_domain_seconds line of estimatedCost; a domain is never refused for the count.", // w7/m429
	Fields: graphql.Fields{
		"used":      gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d CustomDomains) any { return d.Used }),
		"included":  gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(d CustomDomains) any { return d.Included }),
		"unlimited": gqlutil.Typed(graphql.NewNonNull(graphql.Boolean), func(d CustomDomains) any { return d.Unlimited }),
	},
})

var agentModelBreakdownGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentModelUsageBreakdown",
	Description: "One model's share of the period's platform-route agent model spend. Token counts are display only; costUsd is what is billed.", // ADR091 D6
	Fields: graphql.Fields{
		"model":   gqlutil.ReqStrField(func(m AgentModelBreakdown) any { return m.Model }),
		"costUsd": gqlutil.ReqStrField(func(m AgentModelBreakdown) any { return m.CostUSD }),
		// Float, not Int: a month's token count can exceed GraphQL's 32-bit Int.
		"inputTokens":      gqlutil.Typed(graphql.NewNonNull(graphql.Float), func(m AgentModelBreakdown) any { return m.InputTokens }),
		"outputTokens":     gqlutil.Typed(graphql.NewNonNull(graphql.Float), func(m AgentModelBreakdown) any { return m.OutputTokens }),
		"cacheReadTokens":  gqlutil.Typed(graphql.NewNonNull(graphql.Float), func(m AgentModelBreakdown) any { return m.CacheReadTokens }),
		"cacheWriteTokens": gqlutil.Typed(graphql.NewNonNull(graphql.Float), func(m AgentModelBreakdown) any { return m.CacheWriteTokens }),
		"estimatedRequests": &graphql.Field{Type: graphql.NewNonNull(graphql.Int), Description: "Requests stopped before the provider reported their usage: their tokens are estimated from the text that was relayed.",
			Resolve: gqlutil.Field(func(m AgentModelBreakdown) any { return m.EstimatedRequests })},
		"estimatedCostUsd": &graphql.Field{Type: graphql.NewNonNull(graphql.String), Description: "The estimated requests' part of costUsd, rounded to the cent.",
			Resolve: gqlutil.Field(func(m AgentModelBreakdown) any { return m.EstimatedCostUSD })},
	},
})

var agentModelSummaryGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentModelUsage",
	Description: "The period's platform-route agent model spend, billed at the model provider's cost + 30%.", // ADR091 D6
	Fields: graphql.Fields{
		"monthToDateUsd": gqlutil.ReqStrField(func(a AgentModelSummary) any { return a.MonthToDateUSD }),
		"models":         gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(agentModelBreakdownGQLType))), func(a AgentModelSummary) any { return a.Models }),
	},
})

var usageTotalGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "UsageTotal",
	Description: "One meter's total across every resource of the workspace, unbilled readings included, in the unit of UsageRow.total.",
	Fields: graphql.Fields{
		"kind":  gqlutil.ReqStrField(func(t UsageTotal) any { return t.Kind }),
		"total": gqlutil.Typed(graphql.NewNonNull(graphql.Float), func(t UsageTotal) any { return t.Total }),
	},
})

// planField is a Summary field that needs the workspace's plan: it fails with
// the plan read, which leaves the fields beside it standing.
func planField(out graphql.Output, f func(Summary) any) *graphql.Field {
	return &graphql.Field{Type: out, Resolve: func(p graphql.ResolveParams) (any, error) {
		s, ok := p.Source.(Summary)
		if !ok {
			return nil, nil
		}
		if s.planErr != nil {
			return nil, s.planErr
		}
		return f(s), nil
	}}
}

// selectedSummaryParts are the parts a `usage` selection shows, so a client
// that shows only totals costs no Stripe read and no name lookup (w5/m1155).
func selectedSummaryParts(p graphql.ResolveParams) summaryParts {
	selects := func(name string) bool { return gqlutil.Selects(p, name) }
	return summaryParts{
		names:         selects("serviceName") || selects("deleted"),
		sandboxPlans:  selects("tier"),
		included:      selects("buildMinutes") || selects("includedBandwidth"),
		cost:          selects("estimatedCost") || selects("agentModel"),
		billing:       selects("billing"),
		coverage:      selects("coverage"),
		customDomains: selects("customDomains"),
	}
}

var usageSummaryGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "UsageSummary",
	Fields: graphql.Fields{
		"workspaceId": gqlutil.StrField(func(s Summary) any { return s.WorkspaceID }),
		"period":      gqlutil.StrField(func(s Summary) any { return s.Period }),
		// services lists every resource with usage: installed mobile apps add
		// its rows up, so nothing may be trimmed from it (w5/m1155).
		"services": gqlutil.Typed(graphql.NewList(serviceUsageGQLType), func(s Summary) any { return s.Services }),
		// totals is services' rows summed by meter kind (w5/m1155). GraphQL
		// only: REST and MCP always carry the rows.
		"totals":        gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(usageTotalGQLType))), func(s Summary) any { return s.totals() }),
		"estimatedCost": planField(estimatedCostGQLType, func(s Summary) any { return s.EstimatedCost }),
		"coverage":      gqlutil.Typed(graphql.NewNonNull(usageCoverageGQLType), func(s Summary) any { return s.Coverage }),
		// freeInstanceHours is the monthly included Free instance hours (w8/m139).
		"freeInstanceHours": gqlutil.Typed(graphql.NewNonNull(freeInstanceHoursGQLType), func(s Summary) any { return s.FreeInstanceHours }),
		// buildMinutes is the monthly included build minutes (w6/m308).
		"buildMinutes": planField(graphql.NewNonNull(buildMinutesGQLType), func(s Summary) any { return s.BuildMinutes }),
		// includedBandwidth is the monthly included outbound bandwidth (w6/m319).
		"includedBandwidth": planField(graphql.NewNonNull(includedBandwidthGQLType), func(s Summary) any { return s.IncludedBandwidth }),
		// customDomains is the verified custom domains now against the plan's
		// included count (w7/m429); null for a past period and where no plan
		// applies.
		"customDomains": planField(includedCustomDomainsGQLType, func(s Summary) any {
			if s.CustomDomains == nil {
				return nil
			}
			return *s.CustomDomains
		}),
		// planFee is the monthly fee of the plan the workspace is on, and
		// planFeeWaived what of it an idle month was not charged (w4/m689);
		// each null where there is none.
		"planFee": gqlutil.Typed(workspacePlanFeeGQLType, func(s Summary) any {
			if s.PlanFee == nil {
				return nil
			}
			return *s.PlanFee
		}),
		"planFeeWaived": gqlutil.Typed(planFeeWaivedGQLType, func(s Summary) any {
			if s.PlanFeeWaived == nil {
				return nil
			}
			return *s.PlanFeeWaived
		}),
		// agentModel is the platform-route agent model spend (ADR091 D6).
		"agentModel": planField(graphql.NewNonNull(agentModelSummaryGQLType), func(s Summary) any { return s.AgentModel }),
		// billing is the real Stripe cost/invoices (m48/m50); null ⇒ estimate-only.
		"billing": &graphql.Field{Type: billingGQLType, Resolve: gqlutil.Field(func(s Summary) any {
			if s.Billing == nil {
				return nil
			}
			return *s.Billing
		})},
	},
})

// GraphQLQuery contributes the `usage` query to the root Query. ownerId
// (w6/m18) names the workspace to query; omitted means the caller's default
// workspace — the same arg m14 gave the write-side create mutations.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"usage": &graphql.Field{
			Type: usageSummaryGQLType,
			Args: graphql.FieldConfigArgument{
				"period": &graphql.ArgumentConfig{
					Type:        graphql.String,
					Description: "Calendar month YYYY-MM; defaults to the current month.",
				},
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// readSummary authorizes before judging the period, so an
				// unauthorized caller gets FORBIDDEN, not a period error.
				return s.readSummary(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "period"), s.Now().UTC(), selectedSummaryParts(p))
			},
		},
	}
}
