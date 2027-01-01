import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { CreateActionBar, CreateForm } from "@/common/components/create-form";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  usePlanName,
  useUpdatePlanPage,
} from "@/features/workspaces/hooks/use-update-plan-page";
import { PlanChangeBlockers } from "@/features/workspaces/components/plan-change-blockers";
import {
  PlanChangeEffects,
  PlanChangeEffectsSkeleton,
} from "@/features/workspaces/components/plan-change-effects";
import { PlanFeeChargedNote } from "@/features/workspaces/components/plan-picker";
import { PlanComparisonCard } from "@/features/workspaces/components/plan-comparison-card";
import {
  usePlanChangeEffects,
  type PlanChangeEffect,
} from "@/features/workspaces/hooks/use-plan-change-effects";
import { useWorkspacePlans } from "@/features/workspaces/hooks/use-workspace-plans";
import {
  UpdatePlanConfirmBodySkeleton,
  UpdatePlanConfirmTitle,
} from "@/features/workspaces/components/update-plan-skeletons";
import {
  UpdatePlanFrame,
  UpdatePlanLoadingFrame,
  UpdatePlanNoPermission,
  UpdatePlanSection,
  WorkspaceBillingRow,
} from "@/features/workspaces/components/update-plan-frame";
import {
  downgradeConfirmationPhrase,
  isDowngrade,
  removesOrganization,
  startsPlanFee,
  type UpdatePlanSearch,
} from "@/features/workspaces/lib/update-plan";
import type { WorkspacePlanId } from "@/features/workspaces/types";
import { failureTitle } from "@/common/lib/graphql-error";

/**
 * Render's plan confirmation, `/billing/update-plan-confirm` (w3/m708; its
 * BillingUpdatePlanConfirmation, docs/render-artifacts/workspace-plan-change.md):
 * New plan summary sets the current plan beside the new one over the card on
 * file, and a downgrade adds Confirm downgrade, which asks for
 * `sudo downgrade workspace <name>` before Confirm. A plan reached here
 * without a downgrade (a typed URL) confirms without the phrase, as Render's
 * does. A downgrade that is an organization's Owners' to make says so to anyone
 * else, in place of its effects and the phrase, and holds Confirm. Back returns
 * to the plan page; success goes to `next`.
 */
export function UpdatePlanConfirmPage({
  plan,
  search,
}: {
  plan: WorkspacePlanId;
  search: UpdatePlanSearch;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { currentWorkspace, loading } = useWorkspace();
  const capabilities = useCapabilities();
  const { returnPath, billing, change, apply } = useUpdatePlanPage(
    "/billing/update-plan-confirm",
    search.next,
    t("workspaces.updatePlanError"),
  );
  const [typed, setTyped] = useState("");
  const planName = usePlanName(plan);

  const downgrade = currentWorkspace
    ? isDowngrade(currentWorkspace.plan, plan)
    : false;
  const effectsQuery = usePlanChangeEffects(
    currentWorkspace?.id,
    downgrade && (capabilities.loading || capabilities.canManage) ? plan : null,
  );
  const plansQuery = useWorkspacePlans();

  const back = () =>
    void navigate({
      to: "/billing/update-plan",
      search: { next: search.next },
      state: (prev) => ({ ...prev, afterPlanUpdate: returnPath }),
    });

  if (!currentWorkspace) {
    return (
      <UpdatePlanLoadingFrame
        title={<UpdatePlanConfirmTitle name={null} />}
        loading={loading}
        submitLabel={t("workspaces.updatePlanConfirmSubmit")}
        cancelLabel={t("workspaces.updatePlanBack")}
      >
        <UpdatePlanConfirmBodySkeleton downgrade plan={plan} />
      </UpdatePlanLoadingFrame>
    );
  }

  const phrase = downgradeConfirmationPhrase(currentWorkspace.name);
  const endsOrganization = removesOrganization(currentWorkspace, plan);
  const listedEffects: PlanChangeEffect[] =
    effectsQuery.failed && endsOrganization
      ? [{ kind: "organization_removed", items: [], from: null, to: null }]
      : effectsQuery.effects;
  const hasEffectsList = effectsQuery.loading || listedEffects.length > 0;
  const refused = effectsQuery.blockers.length > 0;
  const canConfirm =
    !change.busy &&
    !refused &&
    (capabilities.loading || capabilities.canManage) &&
    (!downgrade || sudoCommandMatches(typed, phrase));

  async function handleConfirm() {
    if (!currentWorkspace || !canConfirm) return;
    await apply(currentWorkspace.id, plan);
  }

  return (
    <UpdatePlanFrame
      title={<UpdatePlanConfirmTitle name={currentWorkspace.name} />}
      footer={
        // Around the bar alone: only the phrase field's Enter confirms.
        <CreateForm onSubmit={handleConfirm}>
          <CreateActionBar
            submitLabel={t("workspaces.updatePlanConfirmSubmit")}
            canSubmit={canConfirm}
            busy={change.busy}
            cancelLabel={t("workspaces.updatePlanBack")}
            onCancel={back}
          />
        </CreateForm>
      }
    >
      <div className="space-y-10">
        <UpdatePlanNoPermission />
        <UpdatePlanSection
          id="update-plan-summary"
          title={t("workspaces.updatePlanSummaryTitle")}
        >
          <PlanComparisonCard
            current={currentWorkspace.plan}
            next={plan}
            catalog={plansQuery.catalog}
            pending={plansQuery.loading}
          />
          {startsPlanFee(currentWorkspace.plan, plan, plansQuery.catalog) ? (
            <PlanFeeChargedNote plan={plan} />
          ) : null}
          <WorkspaceBillingRow billing={billing} />
        </UpdatePlanSection>
        {downgrade ? (
          <UpdatePlanSection
            id="update-plan-confirm-downgrade"
            title={t("workspaces.updatePlanConfirmDowngradeTitle")}
          >
            {refused ? (
              <PlanChangeBlockers
                blockers={effectsQuery.blockers}
                planName={planName}
                organizationId={currentWorkspace.organization?.id ?? null}
              />
            ) : (
              <>
                {effectsQuery.loading ? (
                  <PlanChangeEffectsSkeleton />
                ) : (
                  <PlanChangeEffects
                    effects={listedEffects}
                    customDomainPrice={plansQuery.customDomainPrice}
                  />
                )}
                <SudoCommandField
                  id="sudo-command"
                  promptKey={
                    hasEffectsList
                      ? "workspaces.updatePlanConfirmTypeAfterList"
                      : "workspaces.updatePlanConfirmType"
                  }
                  phrase={phrase}
                  value={typed}
                  onValueChange={setTyped}
                  inputClassName="max-w-md"
                  autoFocus
                  onEnter={() => void handleConfirm()}
                />
              </>
            )}
          </UpdatePlanSection>
        ) : null}
        {change.error ? (
          <div className="space-y-3">
            <Alert variant="destructive">
              <AlertTitle>
                {failureTitle(
                  t("workspaces.updatePlanErrorTitle"),
                  change.error,
                )}
              </AlertTitle>
              <AlertDescription>{change.error}</AlertDescription>
            </Alert>
            <PlanChangeBlockers
              blockers={change.preconditions}
              planName={planName}
              organizationId={currentWorkspace.organization?.id ?? null}
            />
          </div>
        ) : null}
      </div>
    </UpdatePlanFrame>
  );
}
