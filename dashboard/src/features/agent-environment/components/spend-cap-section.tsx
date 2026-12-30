import { useId, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { UsageMeter } from "@/common/components/usage-meter";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  isForbiddenError,
  failedWriteKey,
} from "@/common/lib/graphql-error";
import { money } from "@/features/usage/lib/charges";
import type { AgentEnvironmentInput } from "@/graphql/definitions";
import type { AgentEnvironmentView } from "@/features/agent-environment/lib/environment";
import {
  NEW_WORKSPACE_TIER,
  TOP_TRUST_TIER,
  parseSpendCap,
  spendPosition,
} from "@/features/agent-environment/lib/spend";
import { AgentSectionHeading } from "@/features/agent-environment/components/agent-environment-card-skeleton";
import { PricingWithTerms } from "@/features/legal/components/agent-model-terms-link";

interface SpendCapSectionProps {
  saved: AgentEnvironmentView;
  update: (input: AgentEnvironmentInput) => Promise<AgentEnvironmentView>;
  canManage: boolean;
  /**
   * The member's role cannot view billing details (a Contributor or a
   * Viewer, w9/144): bex-api sends no spend figure, and the section says why.
   */
  billingDenied: boolean;
}

/** The cap field's value: empty for a member who may not view it (w9/144). */
function capDraft(env: AgentEnvironmentView, hidden: boolean): string {
  if (hidden) return "";
  const cap =
    env.agentModelSpendCapOverrideUsd ?? env.agentModelPlanSpendCapUsd;
  return cap == null ? "" : String(cap);
}

/**
 * Settings → Agents' agent-model spend (ADR091 D5, D6, D10.1): spend against
 * the limit nearest to stopping new model requests, the pricing statement,
 * the billing trust tier with its next charge point, and the admin-editable
 * monthly cap (up to 10x the plan default; Reset returns to the plan default). Non-admins see the
 * same controls disabled, so the loaded section keeps its skeleton's geometry.
 * The figures are billing details (w9/144): a member who may not view them
 * reads the role's reason in the summary's place, with no figure anywhere.
 */
export function SpendCapSection({
  saved,
  update,
  canManage,
  billingDenied,
}: SpendCapSectionProps) {
  const { t, i18n } = useTranslations();
  const inputId = `${useId()}-spend-cap`;
  const usd = (value: number) => money(value, i18n.language);
  // null follows the saved cap, so an untouched field shows a newer copy,
  // while a typed cap stays through a save elsewhere on the card.
  const [draft, setDraft] = useState<string | null>(null);
  const savedText = capDraft(saved, billingDenied);
  const text = draft ?? savedText;
  const [busy, setBusy] = useState<"save" | "reset" | null>(null);
  const [errorKey, setErrorKey] = useState<string | null>(null);

  const position = billingDenied ? null : spendPosition(saved);
  // The summary and meter show the limit nearest to stopping new model
  // requests, and the spend the mint holds against it.
  let summary = t(
    billingDenied
      ? "capabilities.reasonCanViewBilling"
      : "agentEnvironment.spendUnavailable",
  );
  let meterValue = summary;
  if (position) {
    const params = {
      used: usd(position.heldUsd),
      cap: usd(position.limitUsd),
      total: usd(position.monthToDateUsd),
    };
    summary = t(
      position.beyondCredits
        ? "agentEnvironment.spendSummaryCeiling"
        : "agentEnvironment.spendSummary",
      params,
    );
    meterValue = position.beyondCredits
      ? summary
      : t("agentEnvironment.spendMeterValue", params);
  }
  const maxUsd = saved.agentModelMaxSpendCapUsd;
  const planUsd = saved.agentModelPlanSpendCapUsd;
  const value = parseSpendCap(text, maxUsd);
  const invalid = text.trim() !== "" && value == null;
  const unchanged = text === savedText;
  const shownError = invalid ? "agentEnvironment.spendCapInvalid" : errorKey;
  const helpId = `${inputId}-help`;
  const errorId = `${inputId}-error`;

  const field = useRef<HTMLInputElement>(null);
  const focusNext = useFocusNext();
  async function write(
    pressed: HTMLButtonElement,
    input: AgentEnvironmentInput,
    doneKey: string,
  ) {
    setErrorKey(null);
    setBusy(input.resetAgentModelMonthlySpendCap ? "reset" : "save");
    try {
      await update(input);
      setDraft(null);
      toast.success(t(doneKey));
    } catch (err) {
      setErrorKey(
        hasGraphQLErrorCode(err, "AGENT_ENVIRONMENT_SPEND_CAP_INVALID")
          ? "agentEnvironment.spendCapInvalid"
          : isForbiddenError(err)
            ? "agentEnvironment.forbidden"
            : failedWriteKey(err, "agentEnvironment.spendCapSaveFailed"),
      );
    } finally {
      setBusy(null);
      // Saved, both buttons stay off: there is nothing left to save or reset.
      focusNext(() => (pressed.disabled ? field.current : pressed));
    }
  }

  // The tier lines are billing details too (w9/144).
  const tier = billingDenied ? null : saved.trustTier;
  const next = saved.nextChargeThresholdUsd;
  const credit = saved.agentModelCreditUsd;
  // The card is charged mid-cycle only where the mint would charge it
  // (agentModelChargesAtThreshold): a payment hold, an unpaid invoice, the
  // workspace's own key, or an unchargeable workspace never sees a charge,
  // so neither the charge line nor the new-workspace note may promise one.
  // An older API sends no verdict, and the tier name alone still reads.
  const chargeApplies = saved.agentModelChargesAtThreshold !== false;
  // When ChargesAtThreshold is false, only a chargeable top-tier (T4)
  // workspace bills at month end: T0–T3 always carry a threshold unless bex
  // cannot charge the workspace, and a payment hold, unpaid invoice, or BYO
  // key never sees a mid-cycle charge even when the tier ceiling doesn't bind
  // (T1–T3 never set a cap ceiling, and an admin override below $10 unbinds T0).
  const noMidCycleCharge =
    !chargeApplies &&
    ((saved.agentModelSpendCapTierLimited ?? false) ||
      saved.trustTierLocked === true ||
      saved.billingBalanceDue === true ||
      saved.modelKeySet === true ||
      tier !== TOP_TRUST_TIER);
  const tierLine = tier
    ? next != null && chargeApplies
      ? credit != null && credit > 0
        ? t("agentEnvironment.spendTierNextChargeCredit", {
            tier,
            amount: usd(next),
            credit: usd(credit),
          })
        : t("agentEnvironment.spendTierNextCharge", { tier, amount: usd(next) })
      : noMidCycleCharge
        ? t("agentEnvironment.spendTierNoCharge", { tier })
        : t("agentEnvironment.spendTierMonthEnd", { tier })
    : null;
  const tierNote = !tier
    ? null
    : saved.trustTierLocked
      ? t("agentEnvironment.spendTierLocked")
      : tier === NEW_WORKSPACE_TIER && next != null && chargeApplies
        ? t("agentEnvironment.spendTierNew", { amount: usd(next) })
        : null;

  return (
    <div className="space-y-3 border-t pt-6" data-testid="spend-cap-section">
      <AgentSectionHeading
        title={t("agentEnvironment.spendTitle")}
        description={
          <PricingWithTerms pricing={t("agentEnvironment.spendPricing")} />
        }
      />
      <div className="space-y-2">
        <p className="text-sm font-medium" data-testid="spend-summary">
          {summary}
        </p>
        <UsageMeter
          label={t("agentEnvironment.spendTitle")}
          fraction={position?.fraction ?? null}
          level={position?.level ?? "ok"}
          valueText={meterValue}
        />
        <p className="text-muted-foreground text-xs" data-testid="spend-tier">
          {tierLine ?? " "}
        </p>
        {/* Its own line, always reserved, so the T0 / payment-hold note never
            reflows the tier line or shifts the cap field below it. */}
        <p
          className="text-muted-foreground text-xs"
          data-testid="spend-tier-note"
        >
          {tierNote ?? " "}
        </p>
      </div>
      <div className="space-y-2">
        <Label htmlFor={inputId}>{t("agentEnvironment.spendCapLabel")}</Label>
        <div className="flex max-w-xl flex-wrap gap-2">
          <Input
            ref={field}
            id={inputId}
            type="number"
            inputMode="decimal"
            min={0.01}
            step={0.01}
            max={maxUsd ?? undefined}
            value={text}
            onChange={(e) => {
              setDraft(e.target.value);
              setErrorKey(null);
            }}
            disabled={!canManage}
            aria-invalid={shownError != null}
            aria-describedby={shownError ? `${helpId} ${errorId}` : helpId}
            className="max-w-40 tabular-nums"
          />
          <Button
            type="button"
            variant="outline"
            className="min-w-24"
            disabled={!canManage || value == null || unchanged || busy != null}
            onClick={(event) =>
              value != null &&
              void write(
                event.currentTarget,
                { agentModelMonthlySpendCapUsd: value },
                "agentEnvironment.spendCapSaved",
              )
            }
          >
            {busy === "save" ? <Loader2 className="animate-spin" /> : null}
            {t("agentEnvironment.spendCapSave")}
          </Button>
          <Button
            type="button"
            variant="ghost"
            className="min-w-48"
            disabled={
              !canManage ||
              saved.agentModelSpendCapOverrideUsd == null ||
              busy != null
            }
            onClick={(event) =>
              void write(
                event.currentTarget,
                { resetAgentModelMonthlySpendCap: true },
                "agentEnvironment.spendCapResetDone",
              )
            }
          >
            {busy === "reset" ? <Loader2 className="animate-spin" /> : null}
            {t("agentEnvironment.spendCapReset")}
          </Button>
        </div>
        <p id={helpId} className="text-muted-foreground text-xs">
          {!billingDenied && planUsd != null && maxUsd != null
            ? t("agentEnvironment.spendCapHelp", {
                plan: usd(planUsd),
                max: usd(maxUsd),
              })
            : " "}
        </p>
        {shownError ? (
          <p id={errorId} className="text-destructive text-sm" role="alert">
            {t(shownError, { max: maxUsd != null ? usd(maxUsd) : "" })}
          </p>
        ) : null}
      </div>
    </div>
  );
}
