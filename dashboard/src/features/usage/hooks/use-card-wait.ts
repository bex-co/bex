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

import { useTranslations } from "@/common/hooks/use-translations";
import { formatDateLongUtc } from "@/common/lib/format/format-date-time";
import type { BillingReadiness } from "./use-billing-onboarding";

/** The 1st of the UTC month after `now`: when bex-api lets a card be added
 *  again after one is removed, as Render does. */
export function nextCardDate(now: Date): string {
  return new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1),
  ).toISOString();
}

/**
 * Why no card can be added yet: the workspace removed its own, and bex-api
 * refuses Checkout and the billing portal until the 1st of the next month, as
 * Render does (w10/m1209). Undefined when one can be added.
 */
export function useCardWait(
  readiness: Pick<BillingReadiness, "paymentMethodLockedUntil"> | null,
): string | undefined {
  const { t, i18n } = useTranslations();
  const date = formatDateLongUtc(
    readiness?.paymentMethodLockedUntil,
    i18n.language,
  );
  return date ? t("usage.paymentMethodLocked", { date }) : undefined;
}
