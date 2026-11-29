import { useId, type ReactNode } from "react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { UpgradePlanLink } from "@/features/workspaces/components/upgrade-plan-link";

/**
 * Render's paywall at a plan limit: a Pro badge, the limit's title and body,
 * then Upgrade (Render's plan page) and Learn more, opened from the
 * control the limit stops. Add environment's environments per project
 * (w1/m682) and the New menu's services per workspace (w1/m684) share it.
 */
export function PlanPaywall({
  trigger,
  title,
  body,
  learnMoreHref,
  align = "end",
}: {
  /** The control at its limit; it opens the paywall instead of acting. */
  trigger: ReactNode;
  title: string;
  body: string;
  learnMoreHref: string;
  align?: "start" | "end";
}) {
  const { t } = useTranslations();
  const titleId = useId();
  return (
    <Popover>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        align={align}
        aria-labelledby={titleId}
        className="w-80 space-y-3"
      >
        <Badge variant="secondary">{t("workspaces.planProName")}</Badge>
        <div className="space-y-1">
          <p id={titleId} className="font-semibold">
            {title}
          </p>
          <p className="text-sm text-muted-foreground">{body}</p>
        </div>
        <div className="flex gap-2">
          <Button asChild size="sm">
            <UpgradePlanLink plan="pro">
              {t("workspaces.paywallUpgrade")}
            </UpgradePlanLink>
          </Button>
          <Button asChild variant="outline" size="sm">
            <a href={learnMoreHref} target="_blank" rel="noreferrer">
              {t("workspaces.paywallLearnMore")}
            </a>
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
