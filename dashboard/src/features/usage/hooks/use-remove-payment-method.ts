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

import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  isBillingSettling,
  useSettlingRetry,
} from "@/common/hooks/use-settling-retry";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatDateLongUtc } from "@/common/lib/format/format-date-time";
import {
  billingBalanceDue,
  graphQLErrorExtensions,
  mutationErrorMessage,
  type BillingBalanceDue,
} from "@/common/lib/graphql-error";
import { RemovePaymentMethodDocument } from "@/graphql/definitions";

/** One thing that keeps the card on file, as PAYMENT_METHOD_IN_USE names it. */
export interface BilledResource {
  kind: string;
  id: string;
  name: string;
}

/** Why the card stayed. */
export type RemovalRefusal =
  | { type: "in-use"; resources: BilledResource[] }
  | { type: "balance-due"; due: BillingBalanceDue }
  | { type: "error"; message: string };

function billedResources(err: unknown): BilledResource[] | null {
  const ext = graphQLErrorExtensions(err, "PAYMENT_METHOD_IN_USE");
  if (!ext) return null;
  const list = Array.isArray(ext["resources"]) ? ext["resources"] : [];
  return list.map((item: Record<string, unknown>) => ({
    kind: String(item?.["kind"] ?? ""),
    id: String(item?.["id"] ?? ""),
    name: String(item?.["name"] ?? ""),
  }));
}

export interface UseRemovePaymentMethodResult {
  /** Resolves true once the card is gone. */
  remove: (workspaceId: string) => Promise<boolean>;
  busy: boolean;
  /** True while Stripe still counts the final usage; it retries on its own. */
  settling: boolean;
  refusal: RemovalRefusal | null;
}

/**
 * Removes the workspace's card (w10/m1209). The server charges the unbilled
 * usage to it first, so a BILLING_SETTLING answer is retried as a deletion's
 * is (useSettlingRetry), and unmounting stops the retries.
 */
export function useRemovePaymentMethod(): UseRemovePaymentMethodResult {
  const { t, i18n } = useTranslations();
  const [mutate] = useMutation(RemovePaymentMethodDocument, {
    fetchPolicy: "no-cache",
  });
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<RemovalRefusal | null>(null);
  const { run, settling } = useSettlingRetry();

  const remove = useCallback(
    async (workspaceId: string) => {
      setBusy(true);
      setRefusal(null);
      try {
        const { data } = await run(() =>
          mutate({ variables: { workspaceId } }),
        );
        const until =
          data?.removeWorkspacePaymentMethod?.paymentMethodLockedUntil;
        toast.success(
          t("usage.paymentMethodRemoved", {
            date: formatDateLongUtc(until, i18n.language) ?? "",
          }),
        );
        return true;
      } catch (err) {
        const resources = billedResources(err);
        const due = billingBalanceDue(err);
        if (resources) setRefusal({ type: "in-use", resources });
        else if (due) setRefusal({ type: "balance-due", due });
        else
          setRefusal({
            type: "error",
            message: isBillingSettling(err)
              ? t("common.billingSettlingTimeout")
              : mutationErrorMessage(err, t("usage.paymentMethodRemoveError")),
          });
        return false;
      } finally {
        setBusy(false);
      }
    },
    [i18n.language, mutate, run, t],
  );

  return { remove, busy, settling, refusal };
}
