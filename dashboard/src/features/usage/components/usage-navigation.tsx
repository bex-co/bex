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

import {
  Bot,
  Building2,
  CreditCard,
  FileText,
  Gauge,
  Mail,
  Receipt,
  Sparkles,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import { SectionNavigation } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  BILLING_SECTIONS,
  type BillingSectionId,
} from "@/features/usage/lib/billing-sections";
import type { en } from "@/i18n";

const LINKS: Record<
  BillingSectionId,
  { label: keyof typeof en; icon: LucideIcon }
> = {
  plan: { label: "usage.planTitle", icon: Sparkles },
  "payment-method": { label: "usage.paymentMethodTitle", icon: CreditCard },
  "billing-email": { label: "usage.billingEmailTitle", icon: Mail },
  "billing-info": { label: "usage.billingInfoTitle", icon: Building2 },
  "included-usage": { label: "usage.includedUsageTitle", icon: Gauge },
  charges: { label: "usage.chargesTitle", icon: Receipt },
  "agent-model": { label: "usage.agentModelTitle", icon: Bot },
  "credit-balance": { label: "usage.creditsTitle", icon: Wallet },
  "invoice-history": { label: "usage.invoiceHistoryTitle", icon: FileText },
};

/**
 * In-page section navigation for the billing page — same right-rail quick nav
 * as the service settings page. One entry per section, in page order: the nav
 * is a map of the page, so an entry that points at something conditional
 * (credit balance, invoice history) is still correct — those sections keep
 * their anchors and simply render nothing when they do not apply.
 */
export function UsageNavigation({ className }: { className?: string }) {
  const { t } = useTranslations();
  return (
    <SectionNavigation
      ariaLabel={t("usage.sectionNavigation")}
      items={BILLING_SECTIONS.map((id) => ({
        href: `#${id}`,
        label: t(LINKS[id].label),
        icon: LINKS[id].icon,
      }))}
      className={className}
    />
  );
}
