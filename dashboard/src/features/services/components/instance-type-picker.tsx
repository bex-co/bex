import { RadioDot } from "@/common/components/radio-dot";
import { useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Button } from "@/common/components/ui/button";
import {
  ReviewChangesDialog,
  type ReviewLineItem,
} from "@/common/components/review-changes-dialog";
import { useComputePlanFigures } from "@/common/hooks/use-compute-plan-figures";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useCardRadioGroup,
  type CardRadioProps,
} from "@/common/hooks/use-card-radio-group";
import {
  monthlyPriceLabel,
  planPriceLabel,
  usdToCents,
} from "@/common/lib/plan-list";
import {
  useInstanceTypes,
  type InstanceTypeView,
} from "@/features/services/hooks/use-instance-types";
import { useUpdatePlan } from "@/features/services/hooks/use-update-plan";
import { isCronType } from "@/features/services/lib/service-type";
import {
  computePlanLabel,
  formatInstanceCPU,
  formatInstanceMemory,
  offeredInstanceTypes,
} from "@/features/services/lib/instance-type";
import {
  CronBillingHint,
  INSTANCE_TYPE_CARD_FRAME,
  InstanceTypeCardBody,
  FreeGroupNote,
  InstanceTypeGroup,
  InstanceTypeGroupsSkeleton,
} from "@/features/services/components/instance-type-groups";
import { useOpenStartedDeploy } from "@/features/services/hooks/use-open-started-deploy";
import { ComputePlanName } from "@/common/components/compute-plan-name";
import { cn } from "@/common/lib/utils/utils.ts";
import { Badge } from "@/common/components/ui/badge";

export interface InstanceTypePickerProps {
  serviceId: string;
  /** The App's current plan (Render spelling); null while the service is unknown. */
  currentPlan: string | null;
  /** The service's type — a paid-only type (background_worker, private_service, cron_job) is never offered Free. */
  serviceType: string | null;
  /** Current manual instance count; > 1 without autoscaling adds Additional instances to the review (w3/132). */
  instances?: number;
  /** Autoscaling is on; Render's review shows the Compute plan line alone. */
  autoscalingEnabled?: boolean;
  /** The service's pre-deploy command: a move from a paid plan to Free
   *  clears it, and the review says so first (w4/762). */
  preDeployCommand?: string | null;
  /** Leaves edit mode: Cancel, or a change the server accepted. True when the
   *  picker opens the deploy that change started, as on Render (w7/m1098). */
  onDone: (openingDeploy: boolean) => void;
  /** An Edit button opened the picker: the chosen card gets the focus once the
   *  plans are read, or Cancel when they cannot be. */
  focusOnOpen?: boolean;
  /** The id of the legacy-Free notice above the picker, when one is shown. */
  describedBy?: string;
}

/**
 * The Compute section's editor, opened by its Edit button: "Select a new
 * compute plan and click Save" (render.com/docs/compute-plans, w6/m483). A
 * card per tier — Free visually separated from the paid ladder (and absent
 * entirely for a paid-only service type) — the current plan pre-selected,
 * Save disabled until the selection changes. Cards show the plan ID beside
 * the legacy name and the catalog monthly price, and Save opens Render's
 * plan review (w3/132). The custom-instance contact link is omitted (no bex
 * equivalent).
 */
export function InstanceTypePicker({
  serviceId,
  currentPlan,
  serviceType,
  instances = 1,
  autoscalingEnabled = false,
  preDeployCommand = null,
  onDone,
  focusOnOpen = false,
  describedBy,
}: InstanceTypePickerProps) {
  const { t } = useTranslations();
  const figures = useComputePlanFigures();
  const { instanceTypes, loading, error } = useInstanceTypes();
  const { updatePlan, busy } = useUpdatePlan();
  const deployOpener = useOpenStartedDeploy();
  const navigate = useNavigate();
  const [selected, setSelected] = useState<string | null>(currentPlan);
  const [reviewing, setReviewing] = useState(false);
  const [reviewError, setReviewError] = useState<string | null>(null);
  // The plan cards or, without them, the error and its Cancel.
  const choicesRef = useRef<HTMLDivElement>(null);
  useFocusNext(
    focusOnOpen
      ? () => choicesRef.current?.querySelector('button:not([tabindex="-1"])')
      : undefined,
  );
  const offered = offeredInstanceTypes(serviceType, instanceTypes);
  // A cron job is billed per second only while a run executes (w4/546).
  const runTimePricing = serviceType !== null && isCronType(serviceType);
  const free = offered.filter((it) => it.id === "free");
  const paid = offered.filter((it) => it.id !== "free");
  // One radio group spanning both sections, in their visual order; a paused
  // tier (w2/m250) is shown disabled and is never a keyboard stop.
  const radio = useCardRadioGroup(
    [...free, ...paid].filter((it) => it.available).map((it) => it.id),
    selected ?? undefined,
    setSelected,
  );

  if (error) {
    return (
      <div ref={choicesRef} className="space-y-4">
        <div className="py-6 text-center">
          <p className="mb-1 font-medium">
            {t("services.planPickerErrorTitle")}
          </p>
          <p className="text-sm text-muted-foreground">
            {t("services.planPickerErrorBody")}
          </p>
        </div>
        <div className="flex justify-end border-t pt-4">
          <Button variant="outline" onClick={() => onDone(false)}>
            {t("services.planPickerCancel")}
          </Button>
        </div>
      </div>
    );
  }

  const selectedType = offered.find((it) => it.id === selected);
  const canSave =
    selected != null &&
    selected !== currentPlan &&
    selectedType?.available === true;
  // Render's plan change disables a paid service's pre-deploy command on a
  // move to Free and warns first (its ServerUpdatePlan dialog); the API
  // clears the command in the same write (w4/762).
  const disablesPreDeploy =
    selected === "free" &&
    currentPlan != null &&
    currentPlan !== "free" &&
    Boolean(preDeployCommand?.trim());

  async function handleConfirm() {
    if (!selectedType?.available) return;
    setReviewError(null);
    const openDeploy = deployOpener();
    const result = await updatePlan(
      serviceId,
      selectedType.id,
      computePlanLabel(selectedType),
      // Render says so on a server's Compute page alone.
      serviceType === "cron_job"
        ? undefined
        : () =>
            void navigate({
              to: "/services/$serviceId/events",
              params: { serviceId },
            }),
    );
    if (result.ok) {
      setReviewing(false);
      openDeploy(serviceId, result.deployId);
      onDone(result.deployId !== null);
    } else {
      setReviewError(result.error ?? null);
    }
  }

  // Render's review (w3/132, docs/render-artifacts/postgres-dashboard.md § Plan
  // review): Compute plan, plus Additional instances when the service runs more
  // than one fixed paid instance (neither autoscaled, nor Free, nor a cron job).
  const review = selectedType
    ? (() => {
        if (runTimePricing) {
          const price = planPriceLabel(selectedType, true, t) ?? "—";
          return {
            lines: [
              {
                id: "compute-plan",
                label: t("services.planPickerTitle"),
                values: figures(selectedType),
                price,
                onEdit: () => setReviewing(false),
                editLabel: t("common.reviewEditComputePlan"),
              },
            ] satisfies ReviewLineItem[],
            total: price,
          };
        }
        const formatMonthly = (cents: number | null) =>
          monthlyPriceLabel(cents, t);
        const planCents = usdToCents(selectedType.monthlyUsd);
        const extraInstances =
          !autoscalingEnabled && selectedType.id !== "free" && instances > 1
            ? instances - 1
            : 0;
        const lines: ReviewLineItem[] = [
          {
            id: "compute-plan",
            label: t("services.planPickerTitle"),
            values: figures(selectedType),
            price: formatMonthly(planCents),
            onEdit: () => setReviewing(false),
            editLabel: t("common.reviewEditComputePlan"),
          },
        ];
        if (extraInstances > 0) {
          lines.push({
            id: "additional-instances",
            label: t("services.reviewAdditionalInstances"),
            values: [
              t("services.reviewInstanceCount", { count: extraInstances }),
            ],
            price: formatMonthly(
              planCents == null ? null : planCents * extraInstances,
            ),
          });
        }
        return {
          lines,
          total: formatMonthly(
            planCents == null ? null : planCents * (1 + extraInstances),
          ),
        };
      })()
    : null;

  return (
    <div className="space-y-6">
      <CronBillingHint serviceType={serviceType} />
      {loading && instanceTypes.length === 0 ? (
        <InstanceTypeGroupsSkeleton serviceType={serviceType} />
      ) : (
        <div
          ref={choicesRef}
          role="radiogroup"
          aria-label={t("services.planPickerTitle")}
          aria-describedby={describedBy}
          className="space-y-4"
        >
          {free.length > 0 && (
            <InstanceTypeGroup
              label={t("services.planPickerFreeGroup")}
              note={<FreeGroupNote />}
            >
              {free.map((it) => (
                <InstanceTypeCard
                  key={it.id}
                  instanceType={it}
                  selected={selected === it.id}
                  current={currentPlan === it.id}
                  onSelect={() => setSelected(it.id)}
                  radio={radio(it.id)}
                  runTimePricing={runTimePricing}
                />
              ))}
            </InstanceTypeGroup>
          )}
          {paid.length > 0 && (
            <InstanceTypeGroup
              label={t("services.planPickerPaidGroup")}
              note={t("services.planPickerPaidSmtp")}
            >
              {paid.map((it) => (
                <InstanceTypeCard
                  key={it.id}
                  instanceType={it}
                  selected={selected === it.id}
                  current={currentPlan === it.id}
                  onSelect={() => setSelected(it.id)}
                  radio={radio(it.id)}
                  runTimePricing={runTimePricing}
                />
              ))}
            </InstanceTypeGroup>
          )}
        </div>
      )}

      <div className="flex justify-end gap-2 border-t pt-4">
        <Button variant="outline" onClick={() => onDone(false)}>
          {t("services.planPickerCancel")}
        </Button>
        <Button
          disabled={!canSave || busy}
          onClick={() => {
            setReviewError(null);
            setReviewing(true);
          }}
        >
          {t("services.planPickerSave")}
        </Button>
      </div>

      {review ? (
        <ReviewChangesDialog
          open={reviewing}
          description={t("services.reviewComputeLead")}
          lineItems={review.lines}
          total={review.total}
          confirmLabel={t("services.reviewUpdateCompute")}
          warning={
            disablesPreDeploy
              ? t("services.reviewPreDeployDisabled")
              : undefined
          }
          pending={busy}
          error={reviewError}
          onConfirm={() => void handleConfirm()}
          onClose={() => setReviewing(false)}
        />
      ) : null}
    </div>
  );
}

function InstanceTypeCard({
  instanceType,
  selected,
  current,
  onSelect,
  radio,
  runTimePricing,
}: {
  instanceType: InstanceTypeView;
  selected: boolean;
  /** The service's plan now: badged, so it stays findable once another
   *  card is picked (the selection ring alone moved away with the pick). */
  current: boolean;
  onSelect: () => void;
  radio: CardRadioProps;
  /** A cron job's price is per minute of run time (w4/546). */
  runTimePricing: boolean;
}) {
  const { t } = useTranslations();
  // A paused tier (w2/m250) keeps its card — a service already on it still
  // sees its plan — but disabled, its price row naming why.
  const unavailable = !instanceType.available;
  return (
    <button
      {...radio}
      type="button"
      role="radio"
      aria-checked={selected}
      disabled={unavailable}
      title={unavailable ? instanceType.unavailableReason : undefined}
      onClick={onSelect}
      className={cn(
        INSTANCE_TYPE_CARD_FRAME,
        "transition-colors",
        unavailable
          ? "cursor-not-allowed opacity-60"
          : "hover:border-foreground/50",
        selected ? "border-primary ring-1 ring-primary" : "border-border",
      )}
    >
      <InstanceTypeCardBody
        name={
          // A radio's dot, as the Edge Caching cards draw it, so the cards
          // read as one choice; the current plan carries its badge.
          <span className="flex items-center justify-between gap-2">
            <span className="flex min-w-0 items-center gap-2">
              <ComputePlanName plan={instanceType} className="min-w-0" />
              {current ? (
                <>
                  {/* A space for assistive tech: "Pro Current", not
                      "ProCurrent". */}{" "}
                  <Badge variant="secondary" className="font-normal">
                    {t("services.planCurrent")}
                  </Badge>
                </>
              ) : null}
            </span>
            <RadioDot checked={selected} />
          </span>
        }
        memory={`${formatInstanceMemory(instanceType.memory)} (RAM)`}
        cpu={formatInstanceCPU(instanceType.cpu)}
        price={
          unavailable ? (
            <>
              {t("common.planUnavailable")}
              {instanceType.unavailableReason ? (
                <span className="sr-only">
                  {instanceType.unavailableReason}
                </span>
              ) : null}
            </>
          ) : runTimePricing ? (
            instanceType.usdPerMinute &&
            t("common.pricePerRunMinute", { price: instanceType.usdPerMinute })
          ) : (
            instanceType.monthlyUsd &&
            t("common.pricePerMonth", { price: instanceType.monthlyUsd })
          )
        }
      />
    </button>
  );
}
