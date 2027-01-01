// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { useState, useMemo } from "react";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert.tsx";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select.tsx";
import { periodFor, periodLabel } from "@/features/usage/lib/period";
import { useUsage } from "../hooks/use-usage";
import { WorkspaceResourceCaps } from "./resource-caps";
import { BuildMinutesCard } from "./build-minutes-card";
import { IncludedBandwidthCard } from "./included-bandwidth-card";
import { CustomDomainsCard } from "./custom-domains-card";
import { FreeHoursCard } from "./free-hours-card";
import { PlanCard } from "./plan-card";
import { PaymentMethodCard } from "./payment-method-card";
import { BillingEmailCard } from "./billing-email-card";
import { BillingInfoCard } from "./billing-info-card";
import { ChargesCard } from "./charges-card";
import { AgentModelCard } from "./agent-model-card";
import { CreditBalanceCard, InvoiceHistoryCard } from "./billing-summary-cards";
import { BillingDenied } from "./billing-denied";
import { UsageNavigation } from "./usage-navigation";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSections } from "@/common/components/page-sections";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { BILLING_SECTIONS } from "@/features/usage/lib/billing-sections";
import { useScrollToHashedCard } from "@/common/hooks/use-scroll-to-hashed-card";

/**
 * The workspace billing page (`/billing`).
 *
 * Nine cards, each answering one question a person opens this page with: what
 * plan am I on, what will you charge, where do the bills go (w6/m627), whom do
 * they bill (w6/m628), what am I allowed to run, what is this month costing me
 * and why, what are my agents' models costing (ADR091 D6), what credit do I
 * hold, and what have I paid. The
 * charge tree (ChargesCard) carries the consumption detail that four separate
 * per-meter usage tables used to spread across the page without ever pricing
 * it.
 *
 * Billing details are Render's "View billing details" (w9/m620): Admin,
 * Developer and Billing. A Contributor or a Viewer, once the capability read
 * confirms it, gets the page's title and the role's reason instead of the
 * cards, and the usage read stops; while capabilities are still checking the
 * page loads as for everyone else, since bex-api refuses the read anyway.
 */

/** Build `count` month options starting `startFrom` months back, newest first. */
function buildMonthOptions(
  count: number,
  startFrom: number,
  language: string,
): { value: string; label: string }[] {
  return Array.from({ length: count }, (_, i) => {
    const p = periodFor(i + startFrom);
    return { value: p, label: periodLabel(p, language) };
  });
}
// Sentinel value for Radix Select (an empty string is not a legal item value).
const CURRENT_MONTH_SENTINEL = "__current__";

/**
 * Render's billing anchors for a card this page gives another id (w3/m707):
 * its Unbilled Charges card is bex's Charges, and the "remaining free usage"
 * link on a free service's Settings goes to `#free-usage`, which no card on
 * Render's own page carries (its Monthly Included Usage card is
 * `#included-usage`), so bex opens the card the link names.
 */
const BILLING_HASH_ALIASES: Readonly<Record<string, string>> = {
  "free-usage": "included-usage",
  "unbilled-charges": "charges",
};

export function UsagePage() {
  const { t, i18n } = useTranslations();
  const monthOptions = useMemo(
    () => buildMonthOptions(5, 1, i18n.language),
    [i18n.language],
  );
  const [selectedPeriod, setSelectedPeriod] = useState<string>(
    CURRENT_MONTH_SENTINEL,
  );
  const period =
    selectedPeriod === CURRENT_MONTH_SENTINEL ? undefined : selectedPeriod;

  const billingDenied = useCapabilities().denied("can_view_billing");
  const { summary, loading, error } = useUsage(period, {
    skip: billingDenied,
  });
  const billing = summary?.billing ?? null;
  // Once the cards above it have their data, so the card stays in view.
  useScrollToHashedCard("/billing", !loading, BILLING_HASH_ALIASES);

  if (billingDenied) {
    return (
      <DashboardLayout>
        <BillingDenied />
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("usage.pageTitle")}
            description={t("usage.pageSubtitle")}
            actions={
              <Select value={selectedPeriod} onValueChange={setSelectedPeriod}>
                <SelectTrigger
                  size="sm"
                  className="w-44"
                  aria-label={t("usage.monthPickerLabel")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value={CURRENT_MONTH_SENTINEL}>
                    {t("usage.currentMonth")}
                  </SelectItem>
                  {monthOptions.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            }
          />
        }
        navigation={<UsageNavigation />}
      >
        {error && !summary && (
          <Alert variant="destructive">
            <AlertTitle>{t("usage.errorTitle")}</AlertTitle>
            <AlertDescription>
              {mutationErrorMessage(error, t("common.loadErrorRetry"))}
            </AlertDescription>
          </Alert>
        )}

        <PageSections
          anchors
          sections={BILLING_SECTIONS}
          draw={{
            plan: <PlanCard fee={summary?.planFee ?? null} />,
            "payment-method": <PaymentMethodCard />,
            "billing-email": <BillingEmailCard />,
            "billing-info": <BillingInfoCard />,
            "included-usage": (
              <div className="space-y-6">
                <WorkspaceResourceCaps />
                <FreeHoursCard hours={summary?.freeInstanceHours ?? null} />
                <BuildMinutesCard minutes={summary?.buildMinutes ?? null} />
                <IncludedBandwidthCard
                  bandwidth={summary?.includedBandwidth ?? null}
                />
                <CustomDomainsCard domains={summary?.customDomains ?? null} />
              </div>
            ),
            charges: (
              <ChargesCard
                estimatedCost={summary?.estimatedCost ?? null}
                coverage={summary?.coverage ?? null}
                invoicedUsd={billing?.currentCost?.amountUsd ?? null}
                amountDueUsd={billing?.currentCost?.amountDueUsd ?? null}
                ratedPeriodStart={billing?.currentCost?.periodStart ?? null}
                ratedPeriodEnd={billing?.currentCost?.periodEnd ?? null}
                loading={loading}
                period={period ?? ""}
              />
            ),
            "agent-model": (
              <AgentModelCard
                agentModel={summary?.agentModel ?? null}
                loading={loading}
                current={period == null}
              />
            ),
            "credit-balance": <CreditBalanceCard billing={billing} />,
            "invoice-history": <InvoiceHistoryCard billing={billing} />,
          }}
        />
      </PageFrame>
    </DashboardLayout>
  );
}
