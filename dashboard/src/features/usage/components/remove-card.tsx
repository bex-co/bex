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

import { useId, useState } from "react";
import { TriangleAlert } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { BalanceDueAlert } from "@/common/components/balance-due-alert";
import { BillingSettlingAlert } from "@/common/components/billing-settling-alert";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatDateLongUtc } from "@/common/lib/format/format-date-time";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { nextCardDate } from "../hooks/use-card-wait";
import {
  useRemovePaymentMethod,
  type BilledResource,
} from "../hooks/use-remove-payment-method";

/** What a disk, a Postgres database or a Key Value instance bills for goes on
 *  while it is suspended. */
const STORED_KINDS = new Set(["disk", "postgres", "key_value"]);

const KIND_LABELS: Record<string, string> = {
  service: "usage.billedKind.service",
  disk: "usage.billedKind.disk",
  postgres: "usage.billedKind.postgres",
  key_value: "usage.billedKind.key_value",
  custom_domains: "usage.billedKind.custom_domains",
  workspace_plan: "usage.billedKind.workspace_plan",
  sandbox: "usage.billedKind.sandbox",
  sandbox_snapshot: "usage.billedKind.sandbox_snapshot",
  agent_session: "usage.billedKind.agent_session",
};

/** Render's refusal, with what causes it. */
function CardInUseAlert({ resources }: { resources: BilledResource[] }) {
  const { t } = useTranslations();
  const planOnly =
    resources.length > 0 && resources.every((r) => r.kind === "workspace_plan");
  return (
    <Alert variant="destructive" data-testid="card-in-use-alert">
      <TriangleAlert aria-hidden="true" />
      <AlertDescription>
        <p>
          {t(
            planOnly
              ? "usage.paymentMethodRemoveInUsePlan"
              : "usage.paymentMethodRemoveInUse",
          )}
        </p>
        {resources.some((r) => STORED_KINDS.has(r.kind)) ? (
          <p>{t("usage.paymentMethodRemoveInUseStorage")}</p>
        ) : null}
        <ul className="mt-1 max-h-48 w-full list-disc space-y-1 overflow-y-auto pl-4">
          {resources.map((r) => (
            <li key={`${r.kind}/${r.id}`} className="break-words">
              <span className="font-medium">{shownName(r.name, r.id)}</span>{" "}
              <span className="text-muted-foreground">
                {KIND_LABELS[r.kind] ? t(KIND_LABELS[r.kind]) : r.kind}
              </span>
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}

/** Mounted only while the dialog is open, so closing it stops the retries. */
function RemoveCardForm({
  workspaceId,
  onRemoved,
  onClose,
}: {
  workspaceId: string;
  onRemoved: () => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslations();
  const { remove, busy, settling, refusal } = useRemovePaymentMethod();
  const [confirmed, setConfirmed] = useState(false);
  const confirmId = useId();
  const date = formatDateLongUtc(nextCardDate(new Date()), i18n.language) ?? "";

  async function submit() {
    if (!(await remove(workspaceId))) return;
    onRemoved();
    onClose();
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("usage.paymentMethodRemove")}</DialogTitle>
        <DialogDescription>
          {t("usage.paymentMethodRemoveCharges")}{" "}
          {t("usage.paymentMethodRemoveWait", { date })}
        </DialogDescription>
      </DialogHeader>
      <div className="flex items-start gap-2">
        <Checkbox
          id={confirmId}
          className="mt-0.5"
          checked={confirmed}
          disabled={busy}
          onCheckedChange={(next) => setConfirmed(next === true)}
        />
        <Label htmlFor={confirmId} className="leading-normal font-normal">
          {t("usage.paymentMethodRemoveConfirm", { date })}
        </Label>
      </div>
      {settling ? <BillingSettlingAlert /> : null}
      {refusal?.type === "in-use" ? (
        <CardInUseAlert resources={refusal.resources} />
      ) : null}
      {refusal?.type === "balance-due" ? (
        <BalanceDueAlert due={refusal.due} />
      ) : null}
      {refusal?.type === "error" ? (
        <Alert variant="destructive">
          <TriangleAlert aria-hidden="true" />
          <AlertDescription>{refusal.message}</AlertDescription>
        </Alert>
      ) : null}
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t("common.cancel")}
        </Button>
        <Button
          variant="destructive"
          loading={busy}
          disabled={!confirmed}
          onClick={() => void submit()}
        >
          {t("usage.paymentMethodRemove")}
        </Button>
      </DialogFooter>
    </>
  );
}

/**
 * Render's Remove Card (w10/m1209): the button and its dialog. The server
 * decides whether the card may go, so a refusal and what causes it appear in
 * the dialog once it is asked.
 */
export function RemoveCard({
  workspaceId,
  reason,
  onRemoved,
}: {
  workspaceId: string;
  /** Why the caller may not remove the card; undefined when they may. */
  reason?: string;
  onRemoved: () => void;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  return (
    <>
      <PermissionTooltip reason={reason}>
        <Button
          variant="ghost"
          className="text-destructive hover:text-destructive"
          disabled={Boolean(reason)}
          onClick={() => setOpen(true)}
        >
          {t("usage.paymentMethodRemove")}
        </Button>
      </PermissionTooltip>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <RemoveCardForm
            workspaceId={workspaceId}
            onRemoved={onRemoved}
            onClose={() => setOpen(false)}
          />
        </DialogContent>
      </Dialog>
    </>
  );
}
