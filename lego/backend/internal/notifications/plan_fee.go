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

package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/email"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// PlanFeeMailer mails a workspace's billing owners and its billing email that
// the monthly fee of the plan it is on will start to be charged (w4/m689).
type PlanFeeMailer struct{ Service *Service }

// NotifyPlanFee satisfies planfee.Mailer.
func (m PlanFeeMailer) NotifyPlanFee(ctx context.Context, n store.PlanFeeNotice, chargedFrom time.Time) (bool, error) {
	reached := false
	err := m.Service.mailBillingOwnersMarking(ctx, n.WorkspaceID, "plan fee notice for "+n.WorkspaceID, func() (string, email.Message, error) {
		subject, msg := planFeeEmail(n, chargedFrom, m.Service.DashboardBaseURL)
		return subject, msg, nil
	}, func(string) error {
		reached = true
		return nil
	})
	return reached, err
}

func planFeeEmail(n store.PlanFeeNotice, chargedFrom time.Time, dashboardBaseURL string) (string, email.Message) {
	plan, name := core.PlanTitle(n.Plan), core.PrintedName(n.WorkspaceName)
	usd, _ := pricing.Default.WorkspaceUSDPerMonth(n.Plan)
	fee := "$" + pricing.FormatUSD(usd)
	date := chargedFrom.UTC().Format("January 2, 2006")
	title := fmt.Sprintf("The %s plan's monthly fee starts on %s", plan, date)
	covers := fmt.Sprintf("Your workspace %s is on the %s plan, whose price is %s per month.", name, plan, fee)
	if core.OrganizationPlan(n.Plan) {
		covers = fmt.Sprintf("Your workspace %s is on the %s plan, whose price is %s per month for the whole organization.", name, plan, fee)
	}
	msg := email.Message{Title: title, Paragraphs: []string{
		covers + fmt.Sprintf(" bex has not charged you this fee so far. It starts on %s (UTC): that month is charged for the days that are left, and every later month in full. Usage is billed as before.", date),
		"If you do not want to pay the fee, move the workspace to the Hobby plan before that date: open Billing in the dashboard and update the plan.",
		"A calendar month in which the workspace has no services and no activity is not charged the fee.",
	}}
	if dashboardBaseURL != "" {
		msg.CTA = &email.CTA{Lead: "Review your plan", Label: "Open billing", URL: dashboardBaseURL + "/billing"}
	}
	return "[bex] " + title, msg
}
