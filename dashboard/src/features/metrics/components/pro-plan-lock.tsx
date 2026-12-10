import { type ReactNode, useId, useState } from "react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { UpdatePlanLink } from "@/features/logs/components/update-plan-link";

/**
 * A metrics control the workspace plan does not include, as Render's
 * Metrics page draws Host, Path and Group by Host below Pro (its
 * `ServiceMetrics-*.js` and `metrics-*.js`, read 2026-12-10, w37/m924): the
 * control is disabled, and hovering it shows "Requires a Pro plan or higher.
 * Upgrade your plan", the link opening the plan page and coming back here.
 * A disabled control takes no pointer, so the box around it is the
 * tooltip's trigger, and a tap opens it too, as a touch screen has no hover.
 * While `locked`, `children` gets the id of the same words for the control's
 * description; otherwise it is drawn alone, with none.
 */
export function ProPlanLock({
  locked,
  children,
  side,
  className,
}: {
  locked: boolean;
  children: (describedBy?: string) => ReactNode;
  side?: "top" | "right";
  className?: string;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const reasonId = useId();
  if (!locked) return children();
  return (
    <Tooltip open={open} onOpenChange={setOpen}>
      <TooltipTrigger asChild>
        {/* eslint-disable-next-line jsx-a11y-x/click-events-have-key-events,jsx-a11y-x/no-static-element-interactions -- a tap opens the tooltip a touch screen cannot hover; the control itself is disabled and carries the same words as its description */}
        <div
          className={className}
          onClick={(event) => {
            // Opens on a tap; the trigger's own click would close it.
            event.preventDefault();
            setOpen(true);
          }}
        >
          {children(reasonId)}
          <span id={reasonId} className="sr-only">
            {t("metrics.proPlanRequired")}
          </span>
        </div>
      </TooltipTrigger>
      <TooltipContent side={side} className="max-w-64">
        {t("metrics.proPlanRequired")}{" "}
        <UpdatePlanLink>{t("metrics.proPlanUpgrade")}</UpdatePlanLink>
      </TooltipContent>
    </Tooltip>
  );
}
