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
	"cmp"
	"context"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mcp.go is the usage MCP fragment. get_usage gives an MCP agent direct
// insight into its own workspace's month-to-date resource consumption —
// pillar 3 ("agents as operators"): an agent that deploys should be able to
// check what it consumes (docs/ADR008-vision.md).

// zeroUSD is how the price sheet formats a line that cost nothing.
var zeroUSD = pricing.FormatUSD(0)

type getUsageArgs struct {
	Period string `json:"period,omitempty" jsonschema:"calendar month as YYYY-MM; defaults to the current month"`
	// IncludeZeroCostDeleted asks for the lines a default answer sums up.
	IncludeZeroCostDeleted bool `json:"includeZeroCostDeleted,omitempty" jsonschema:"also list each deleted resource that cost nothing (less than half a cent on every charge line), which a busy workspace can have thousands of; by default they are only summed up in omittedDeletedResources"`
}

// mcpUsageResponse is usageResponse sized for an agent's context: a workspace
// that creates and deletes resources all month keeps a line for each, and the
// ones that cost nothing were 96% of a 1.5 MB answer (w34-routine/274). REST
// and GraphQL keep every line, because their clients add the rows up.
type mcpUsageResponse struct {
	usageResponse
	// OmittedDeletedResources sums up what was left out; absent when nothing was.
	OmittedDeletedResources *omittedResources `json:"omittedDeletedResources,omitempty"`
}

// omittedResources stands in for the resources left out of an answer.
type omittedResources struct {
	Count int `json:"count"`
	// Rows are their usage rows added up, so an answer's rows still sum to the
	// workspace's usage.
	Rows []usageRow `json:"rows"`
}

// omitZeroCostDeleted moves the deleted resources the estimate charges nothing
// for out of resp's services and estimate and into a sum. Totals, meters and
// included usage were computed from every row and stay as they are.
func omitZeroCostDeleted(resp usageResponse) mcpUsageResponse {
	charged := map[string]bool{}
	for _, r := range resp.EstimatedCost.Resources {
		if r.CostUSD != zeroUSD {
			charged[store.ResourceDisplayNameKey(r.ResourceKind, r.ServiceID)] = true
		}
	}
	omit := func(deleted bool, kind, id string) bool {
		return deleted && !charged[store.ResourceDisplayNameKey(kind, id)]
	}

	kept := make([]usageServiceEntry, 0, len(resp.Services))
	count := 0
	totals := map[usageRow]int64{} // keyed by the row without its total
	for _, svc := range resp.Services {
		if !omit(svc.Deleted, svc.ResourceKind, svc.ServiceID) {
			kept = append(kept, svc)
			continue
		}
		count++
		for _, row := range svc.Rows {
			total := row.Total
			row.Total = 0
			totals[row] += total
		}
	}
	if count == 0 {
		return mcpUsageResponse{usageResponse: resp}
	}
	resp.Services = kept
	resources := make([]pricing.ResourceEstimate, 0, len(resp.EstimatedCost.Resources))
	for _, r := range resp.EstimatedCost.Resources {
		if !omit(r.Deleted, r.ResourceKind, r.ServiceID) {
			resources = append(resources, r)
		}
	}
	resp.EstimatedCost.Resources = resources

	rows := make([]usageRow, 0, len(totals))
	for row, total := range totals {
		row.Total = total
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b usageRow) int {
		if c := cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Tier, b.Tier)); c != 0 {
			return c
		}
		if a.Unbilled { // as summarise orders them
			return -1
		}
		return 1
	})
	return mcpUsageResponse{resp, &omittedResources{Count: count, Rows: rows}}
}

// RegisterMCP adds the get_usage tool to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_usage",
		Title:       "Get workspace usage",
		Description: "Get month-to-date usage (instance-seconds by tier, cron job run-time seconds by tier (`cron_instance_seconds`, billed per minute at Render's cron rate × 0.70), egress bytes (`egress_bytes`: the outbound bandwidth of services, public databases and Key Value stores, and of object storage downloads), build seconds, managed-datastore storage GB-seconds (`storage_capacity_gb_seconds`: a Postgres database's provisioned storage capacity on every instance, billed from `estimatedCost.storageCapacityBilledFrom` as Render bills Postgres storage; `storage_gb_seconds`: the used storage of a Postgres or Key Value, an `unbilled` reading from that instant and billed before it), weighted sandbox compute seconds, and a sandbox's used CPU-seconds and allocated-memory GiB-seconds) for the caller's workspace, plus an estimated cost in USD (estimate only — not an invoice; `estimatedCost.sandboxUsageBilledFrom` is the instant from which a running sandbox is billed for used CPU and allocated memory instead of weighted compute, and CPU and memory recorded before it are `unbilled` rows and lines; `estimatedCost.agentSandboxUsageBilledFrom` is the same instant for an agent session's sandbox, whose CPU and memory before it are `unbilled` too, because its weighted sandbox compute paid for them) and `agentModel`: the platform-route agent model spend (monthToDateUsd, billed at the model provider's cost + 30%) with a per-model breakdown of cost and input/output/cache-read/cache-write tokens (a stopped turn is charged for what was generated; `estimatedRequests` and `estimatedCostUsd` are the stopped requests whose usage the provider never reported, estimated from the relayed text), and the monthly included usage as used/included pairs: `freeInstanceHours`, `buildMinutes`, and `includedBandwidth` (outbound bandwidth in GB, 2^30 bytes, object storage downloads among it), and for the current month `customDomains`: the verified custom domains now against the count the plan includes (`unlimited` on Enterprise); each domain above it is charged per domain-month, prorated, as the `custom_domain_seconds` line of the estimate. Where the workspace plan's monthly fee is charged, `planFee` says the plan, its price (usdPerMonth) and the instant it is charged from, and the estimate's `plan_fee_microusd` line carries what the month has cost so far; `planFeeWaived` (month, plan, amountUsd) says the fee a past month with no services and no activity was not charged. When the workspace has a bex Stripe subscription, the response also carries a `billing` object with the real current-period invoice preview and finalized invoices, each with Stripe's `hostedInvoiceUrl` (its hosted invoice page, where an open invoice is paid) and `invoicePdfUrl` (its PDF) when Stripe gives them (absent for estimate-only workspaces). Returns the same quantities, cost estimate, and billing as GET /v1/usage, except that deleted resources that cost nothing are left out of `services` and `estimatedCost.resources` and summed up in `omittedDeletedResources` (how many, and their usage rows added up); every total still counts them, and `includeZeroCostDeleted: true` lists them. Requires the Admin, Developer or Billing role, as Render's View billing details does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getUsageArgs) (*mcp.CallToolResult, mcpUsageResponse, error) {
		// monthToDateAt authorizes before judging the period, so an
		// unauthorized caller gets FORBIDDEN, not a period error.
		summary, err := s.monthToDateAt(ctx, core.NamedWorkspace(ctx), in.Period, s.Now().UTC())
		if err != nil {
			return nil, mcpUsageResponse{}, err
		}
		resp := toUsageResponse(summary)
		if in.IncludeZeroCostDeleted {
			return nil, mcpUsageResponse{usageResponse: resp}, nil
		}
		return nil, omitZeroCostDeleted(resp), nil
	})
}
