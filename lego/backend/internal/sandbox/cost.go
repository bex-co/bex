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

package sandbox

import (
	"context"
	"log"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// BilledUsageStore reads what the bill charges one sandbox (w1/m759);
// *store.PGStore implements it.
type BilledUsageStore interface {
	SandboxBilledUsage(ctx context.Context, workspaceID, sandboxID string) (store.SandboxUsage, error)
}

// costCurrency is the only currency bex bills in (billing.Amount.Currency).
const costCurrency = "USD"

// costFor is what the bill charges sandboxID in ws so far (w1/m759): its billed
// rows (store.SandboxBilledUsage), priced by the function an agent session's
// outcome.cost prices its sandboxes with (ADR094 D7), as an exact micro-dollar
// decimal. It is a billing detail, so it answers only a caller who reads
// billing as the usage read does: a role with can_view_billing (Admin,
// Developer, Billing, as Render's "View billing details") and, for an API key,
// a grant holding Workspaces Read (core.KeyWorkspaceSettings), what usage
// needs. An app a person connected over OAuth reads none, as it reads no usage
// and as no sandbox read Render's OAuth reaches carries a cost
// (core.Base.RefuseConnectedApp). Any other caller reads nil, not a refusal,
// and so does a check that cannot be answered. A failed read is logged and
// reads nil too, as outcomeCost does: a partial figure would understate the
// bill.
func (s *Service) costFor(ctx context.Context, ws, sandboxID string) *string {
	if s.BilledUsage == nil || s.RefuseConnectedApp(ctx) != nil ||
		s.AuthorizeFreshOn(ctx, core.RelCanViewBilling, core.WorkspaceObject(ws)) != nil {
		return nil
	}
	if granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceSettings); err != nil || !granted {
		return nil
	}
	usage, err := s.BilledUsage.SandboxBilledUsage(ctx, ws, sandboxID)
	if err != nil {
		log.Printf("sandbox: read billed usage workspace=%s sandbox=%s: %v", ws, sandboxID, err)
		return nil
	}
	cost := pricing.MicroUSDDecimal(pricing.Default.SandboxMicroUSD(usage))
	return &cost
}

// sandboxCostGQLType is what a sandbox has cost so far, on the drawer's read:
// the amount as an exact decimal string to the micro-dollar, and its currency.
var sandboxCostGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "SandboxCost",
	Description: "What the bill charges a sandbox so far, gross of credits: every billed usage row keyed to it, priced as the usage page prices them.",
	Fields: graphql.Fields{
		"amountUsd": gqlutil.ReqStrField(func(amount string) any { return amount }),
		"currency":  gqlutil.ReqStrField(func(string) any { return costCurrency }),
	},
})
