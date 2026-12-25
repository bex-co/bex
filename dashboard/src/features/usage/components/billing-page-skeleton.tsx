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

import { CardSkeleton } from "@/common/components/detail-skeletons";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { AgentModelCardSkeleton } from "@/features/usage/components/agent-model-card-skeleton";
import {
  CreditBalanceCardSkeleton,
  IncludedUsageSkeleton,
  InvoiceHistoryCardSkeleton,
  PaymentMethodCardSkeleton,
  PlanCardSkeleton,
} from "@/features/usage/components/billing-cards-skeleton";
import { BillingDenied } from "@/features/usage/components/billing-denied";
import { BillingEmailCardSkeleton } from "@/features/usage/components/billing-email-card-skeleton";
import { BillingInfoCardSkeleton } from "@/features/usage/components/billing-info-card-skeleton";
import { UsageNavigation } from "@/features/usage/components/usage-navigation";
import { BILLING_SECTIONS } from "@/features/usage/lib/billing-sections";

/**
 * The Billing page while it loads, from the page's own list (w4/707): each
 * section down to Charges keeps its ready card's structure and height for the
 * current month at every width, read from the workspace the shell already
 * holds. Invoice history keeps its ready table's header and row geometry for
 * three invoices (w6/m625). A role still being read has everyone's cards, as
 * the page does.
 */
export function BillingPageSkeleton() {
  const { t } = useTranslations();
  if (useCapabilities().denied("can_view_billing")) {
    return <BillingDenied pending="billing" />;
  }
  return (
    <PageFrame
      pending="billing"
      header={
        <PageHeader
          title={t("usage.pageTitle")}
          description={t("usage.pageSubtitle")}
          actions={<Skeleton className="h-8 w-44" />}
        />
      }
      navigation={<UsageNavigation />}
    >
      <PageSectionsSkeleton
        sections={BILLING_SECTIONS}
        draw={{
          plan: <PlanCardSkeleton />,
          "payment-method": <PaymentMethodCardSkeleton />,
          "billing-email": <BillingEmailCardSkeleton />,
          "billing-info": <BillingInfoCardSkeleton />,
          "included-usage": (
            <div className="space-y-6">
              <IncludedUsageSkeleton />
            </div>
          ),
          // The charge tree's categories and lines are the month's data: a
          // fixed frame, whose height the ready card does not keep.
          charges: <CardSkeleton rows={7} />,
          "agent-model": <AgentModelCardSkeleton />,
          "credit-balance": <CreditBalanceCardSkeleton />,
          "invoice-history": <InvoiceHistoryCardSkeleton />,
        }}
      />
    </PageFrame>
  );
}
