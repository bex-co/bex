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

import { EmptyState } from "@/common/components/empty-state";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Billing, or the invoice page `title` names, for a member whose role may not
 * view billing details (w9/m620): its title and the role's reason in place of
 * the cards. Billing's loading frame (`pending`) draws it too, once the role
 * is known.
 */
export function BillingDenied({
  pending,
  title,
}: {
  pending?: string;
  title?: string;
}) {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending={pending}
      header={
        <PageHeader
          title={title ?? t("usage.pageTitle")}
          description={t("usage.pageSubtitle")}
        />
      }
    >
      <EmptyState
        iconName="LockKeyhole"
        title={t("usage.billingDetailsDeniedTitle")}
        description={t("capabilities.reasonCanViewBilling")}
      />
    </PageFrame>
  );
}
