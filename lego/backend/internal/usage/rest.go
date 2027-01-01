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
	"net/http"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
)

// rest.go is the usage REST fragment. GET /v1/usage returns the calling
// workspace's month-to-date usage in a bex-native JSON envelope. This is a
// deliberate bex extension — Render's public REST API has no usage/billing
// endpoints; see docs/ADR023-usage-metering.md and
// docs/ADR018/bex-ahead-of-render.md.

// usageRow is one (kind, tier, total) entry in the REST/JSON response.
type usageRow struct {
	Kind  string `json:"kind"`
	Tier  string `json:"tier,omitempty"`
	Total int64  `json:"total"`
	// Unbilled marks sandbox CPU or memory recorded before
	// estimatedCost.sandboxUsageBilledFrom, or for an agent session's sandbox
	// before estimatedCost.agentSandboxUsageBilledFrom: shown, never charged
	// (w22/m314, w6/m566). It also marks the datastore storage reading that
	// does not bill on either side of estimatedCost.storageCapacityBilledFrom
	// (w4/m713).
	Unbilled bool `json:"unbilled,omitempty"`
}

// usageServiceEntry is one service's contribution in the REST/MCP response.
type usageServiceEntry struct {
	ServiceID   string `json:"serviceId"`
	ServiceName string `json:"serviceName,omitempty"`
	// Deleted reports confirmed absence; omitted for live or unknown state.
	Deleted      bool       `json:"deleted,omitempty"`
	ResourceKind string     `json:"resourceKind,omitempty"`
	Rows         []usageRow `json:"rows"`
}

// usageResponse is the shared JSON envelope for GET /v1/usage and the MCP
// get_usage tool, which leaves zero-cost deleted resources out unless asked
// (mcpUsageResponse).
type usageResponse struct {
	WorkspaceID   string                `json:"workspaceId"`
	Period        string                `json:"period"` // "YYYY-MM"
	Services      []usageServiceEntry   `json:"services"`
	EstimatedCost pricing.EstimatedCost `json:"estimatedCost"`
	// Billing is the real Stripe cost + invoices (m48/m50); omitted (null) when
	// estimate-only — no contract, comped/excluded, billing off, or degraded.
	Billing  *billing.Billing `json:"billing,omitempty"`
	Coverage usageCoverage    `json:"coverage"`
	// FreeInstanceHours is the workspace's monthly included Free instance hours
	// (w8/m139): hours used against the allowance, as Render's Billing page
	// shows it.
	FreeInstanceHours usageIncluded `json:"freeInstanceHours"`
	// BuildMinutes is the period's build minutes against the plan's included
	// pipeline minutes (w6/m308, docs/ADR030 §13).
	BuildMinutes usageIncluded `json:"buildMinutes"`
	// IncludedBandwidth is the period's outbound bandwidth against the plan's
	// included bandwidth, in GB as billed, object storage downloads among it
	// (w6/m319, docs/ADR030 §14).
	IncludedBandwidth usageIncluded `json:"includedBandwidth"`
	// CustomDomains is the workspace's verified custom domains now against
	// the count its plan includes (w7/m429, docs/ADR030 §16); omitted for a
	// past period and where no plan applies.
	CustomDomains *CustomDomains `json:"customDomains,omitempty"`
	// PlanFee is the monthly fee of the plan the workspace is on and the
	// instant it is charged from, and PlanFeeWaived what of it a month with no
	// services and no activity was not charged (w4/m689, docs/ADR030 §2, §19);
	// each omitted where there is none. Both are also lines of the estimate.
	PlanFee       *PlanFee       `json:"planFee,omitempty"`
	PlanFeeWaived *PlanFeeWaived `json:"planFeeWaived,omitempty"`
	// AgentModel is the platform-route agent model spend by model and token
	// kind (ADR091 D6), billed at the provider's cost + 30%.
	AgentModel AgentModelSummary `json:"agentModel"`
}

// usageIncluded is a used-against-included pair: Free instance hours, build
// minutes, or bandwidth GB.
type usageIncluded struct {
	Used     float64 `json:"used"`
	Included float64 `json:"included"`
}

type usageCoverage struct {
	State           string   `json:"state"`
	Through         string   `json:"through,omitempty"`
	DegradedSources []string `json:"degradedSources"`
}

// RegisterREST mounts the usage REST endpoint on the shared mux. ownerId
// (Render's workspace-scoping query param, w6/m18) names the workspace to
// query; empty means the caller's default workspace.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/usage", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// monthToDateAt authorizes before judging the period, so an
		// unauthorized caller gets 403, not a 400 for a malformed period.
		summary, err := s.monthToDateAt(r.Context(), q.Get("ownerId"), q.Get("period"), s.Now().UTC())
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toUsageResponse(summary))
	})
}

// toUsageResponse maps a Summary onto the shared JSON envelope. Services is
// always a non-nil slice so an empty workspace serialises as [] not null.
func toUsageResponse(sum Summary) usageResponse {
	period := sum.Period
	svcs := make([]usageServiceEntry, 0, len(sum.Services))
	for _, svc := range sum.Services {
		rows := make([]usageRow, 0, len(svc.Rows))
		for _, r := range svc.Rows {
			rows = append(rows, usageRow{Kind: r.Kind, Tier: r.Tier, Total: r.Total, Unbilled: r.Unbilled})
		}
		svcs = append(svcs, usageServiceEntry{ServiceID: svc.ServiceID, ServiceName: svc.ServiceName, Deleted: svc.Deleted, ResourceKind: svc.ResourceKind, Rows: rows})
	}
	coverage := usageCoverage{State: sum.Coverage.State, DegradedSources: append([]string(nil), sum.Coverage.DegradedSources...)}
	if coverage.State == "" {
		coverage.State = CoverageUnknown
	}
	if coverage.DegradedSources == nil {
		coverage.DegradedSources = []string{}
	}
	if !sum.Coverage.Through.IsZero() {
		coverage.Through = sum.Coverage.Through.UTC().Format(time.RFC3339)
	}
	return usageResponse{
		WorkspaceID:       sum.WorkspaceID,
		Period:            period,
		Services:          svcs,
		EstimatedCost:     sum.EstimatedCost,
		Billing:           sum.Billing,
		Coverage:          coverage,
		FreeInstanceHours: usageIncluded{Used: sum.FreeInstanceHours.Used, Included: sum.FreeInstanceHours.Included},
		BuildMinutes:      usageIncluded{Used: sum.BuildMinutes.Used, Included: sum.BuildMinutes.Included},
		IncludedBandwidth: usageIncluded{Used: sum.IncludedBandwidth.Used, Included: sum.IncludedBandwidth.Included},
		CustomDomains:     sum.CustomDomains,
		PlanFee:           sum.PlanFee,
		PlanFeeWaived:     sum.PlanFeeWaived,
		AgentModel:        sum.AgentModel,
	}
}
