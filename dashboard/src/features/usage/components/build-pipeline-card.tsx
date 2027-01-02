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

import { useState } from "react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { usePipelineSettings } from "@/features/usage/hooks/use-pipeline-settings";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { money } from "@/features/usage/lib/charges";
import {
  BuildPipelineCardHeader,
  BuildPipelineCardSkeleton,
} from "./build-pipeline-card-skeleton";

/** A dollar amount with at most two decimals, as the API accepts it. */
const DOLLARS = /^\d+(\.\d{1,2})?$/;

/**
 * Workspace Settings → Build Pipeline (w6/m309), as on Render: the monthly
 * spend limit on build minutes beyond the plan's included ones. Once reached,
 * builds stop until the next month. Every member who may view billing details
 * reads it (Admin, Developer, Billing; w9/m620); only Admin and Billing change
 * it, so a Developer's Set, Edit and Remove are held with the role's reason.
 */
export function BuildPipelineCard({ workspaceId }: { workspaceId: string }) {
  const { t, i18n } = useTranslations();
  const { spendLimitUsd, loading, error, saving, save } =
    usePipelineSettings(workspaceId);
  const { denied: manageDenied, reason: manageReason } =
    useCapabilityGate("canManageBilling");
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const valid = DOLLARS.test(draft.trim());
  const invalid = draft !== "" && !valid;

  if (loading && spendLimitUsd === null) return <BuildPipelineCardSkeleton />;
  // A failed read must not pass for "no limit".
  const unreadable = error != null && spendLimitUsd === null;

  function edit() {
    setDraft(spendLimitUsd ?? "");
    setOpen(true);
  }

  async function submit() {
    if (await save(draft.trim())) setOpen(false);
  }

  return (
    <Card>
      <BuildPipelineCardHeader />
      <CardContent className="flex flex-wrap items-center justify-between gap-3">
        <p className={unreadable ? "text-sm text-destructive" : "text-sm"}>
          {unreadable
            ? t(
                isForbiddenError(error)
                  ? "usage.pipelineSpendLimitForbidden"
                  : "usage.pipelineSpendLimitUnreadable",
              )
            : spendLimitUsd
              ? t("usage.pipelineSpendLimitValue", {
                  limit: money(Number(spendLimitUsd), i18n.language),
                })
              : t("usage.pipelineSpendLimitNone")}
        </p>
        <div className="flex gap-2">
          {spendLimitUsd ? (
            <PermissionTooltip reason={manageReason}>
              <Button
                variant="outline"
                size="sm"
                disabled={saving || manageDenied}
                onClick={() => void save(null)}
              >
                {t("usage.pipelineSpendLimitRemove")}
              </Button>
            </PermissionTooltip>
          ) : null}
          <PermissionTooltip reason={manageReason}>
            <Button
              size="sm"
              disabled={saving || unreadable || manageDenied}
              onClick={edit}
            >
              {spendLimitUsd
                ? t("usage.pipelineSpendLimitEdit")
                : t("usage.pipelineSpendLimitSet")}
            </Button>
          </PermissionTooltip>
        </div>
      </CardContent>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {t("usage.pipelineSpendLimitDialogTitle")}
            </DialogTitle>
            <DialogDescription>
              {t("usage.pipelineSpendLimitDialogDescription")}
            </DialogDescription>
          </DialogHeader>
          <DialogForm onSubmit={() => void submit()}>
            <div className="space-y-2">
              <Label htmlFor="pipeline-spend-limit">
                {t("usage.pipelineSpendLimitLabel")}
              </Label>
              {invalid ? (
                <p id="pipeline-spend-limit-error" hidden>
                  {t("usage.pipelineSpendLimitInvalid")}
                </p>
              ) : null}
              <Input
                id="pipeline-spend-limit"
                inputMode="decimal"
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                aria-invalid={invalid}
                aria-describedby={
                  invalid ? "pipeline-spend-limit-error" : undefined
                }
              />
            </div>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setOpen(false)}
              >
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={!valid || saving}>
                {t("usage.pipelineSpendLimitSave")}
              </Button>
            </DialogFooter>
          </DialogForm>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
