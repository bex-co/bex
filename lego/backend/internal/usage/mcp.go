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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the usage MCP fragment. get_usage gives an MCP agent direct
// insight into its own workspace's month-to-date resource consumption —
// pillar 3 ("agents as operators"): an agent that deploys should be able to
// check what it consumes (docs/ADR008-vision.md).

type getUsageArgs struct {
	Period string `json:"period,omitempty" jsonschema:"calendar month as YYYY-MM; defaults to the current month"`
}

// RegisterMCP adds the get_usage tool to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_usage",
		Title:       "Get workspace usage",
		Description: "Get month-to-date usage (instance-seconds by tier, cron job run-time seconds by tier (`cron_instance_seconds`, billed per minute at Render's cron rate × 0.70), egress bytes, build seconds, managed-datastore storage GB-seconds (`storage_capacity_gb_seconds`: a Postgres database's provisioned storage capacity on every instance, billed from `estimatedCost.storageCapacityBilledFrom` as Render bills Postgres storage; `storage_gb_seconds`: the used storage of a Postgres or Key Value, an `unbilled` reading from that instant and billed before it), weighted sandbox compute seconds, and a sandbox's used CPU-seconds and allocated-memory GiB-seconds) for the caller's workspace, plus an estimated cost in USD (estimate only — not an invoice; `estimatedCost.sandboxUsageBilledFrom` is the instant from which a running sandbox is billed for used CPU and allocated memory instead of weighted compute, and CPU and memory recorded before it are `unbilled` rows and lines; `estimatedCost.agentSandboxUsageBilledFrom` is the same instant for an agent session's sandbox, whose CPU and memory before it are `unbilled` too, because its weighted sandbox compute paid for them) and `agentModel`: the platform-route agent model spend (monthToDateUsd, billed at the model provider's cost + 30%) with a per-model breakdown of cost and input/output/cache-read/cache-write tokens (a stopped turn is charged for what was generated; `estimatedRequests` and `estimatedCostUsd` are the stopped requests whose usage the provider never reported, estimated from the relayed text), and the monthly included usage as used/included pairs: `freeInstanceHours`, `buildMinutes`, and `includedBandwidth` (outbound bandwidth in GB, 2^30 bytes), and for the current month `customDomains`: the verified custom domains now against the count the plan includes (`unlimited` on Enterprise); each domain above it is charged per domain-month, prorated, as the `custom_domain_seconds` line of the estimate. When the workspace has a bex Stripe subscription, the response also carries a `billing` object with the real current-period invoice preview and finalized invoices, each with Stripe's `hostedInvoiceUrl` (its hosted invoice page, where an open invoice is paid) and `invoicePdfUrl` (its PDF) when Stripe gives them (absent for estimate-only workspaces). Returns the same quantities, cost estimate, and billing as GET /v1/usage. Requires the Admin, Developer or Billing role, as Render's View billing details does.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getUsageArgs) (*mcp.CallToolResult, usageResponse, error) {
		// monthToDateAt authorizes before judging the period, so an
		// unauthorized caller gets FORBIDDEN, not a period error.
		summary, err := s.monthToDateAt(ctx, core.NamedWorkspace(ctx), in.Period, s.Now().UTC())
		if err != nil {
			return nil, usageResponse{}, err
		}
		return nil, toUsageResponse(summary), nil
	})
}
