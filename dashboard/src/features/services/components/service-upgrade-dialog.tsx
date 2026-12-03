import { Link, useNavigate } from "@tanstack/react-router";
import { Check } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import {
  UPGRADE_FEATURE_COPY,
  UPGRADE_INCLUDES,
  UPGRADE_PLAN_NAME,
  type UpgradeFeature,
} from "@/features/services/lib/free-upgrade";

/**
 * Render's upgrade dialog (w1/m693), which a Free service's Shell and Disk
 * tabs open from the moment they render: "Enable Shell Access" or "Enable
 * Disk Access", why the plan cannot have it, what Starter also includes, and
 * Review upgrade options to the service's Compute page. It has no closed
 * state of its own, as on Render: Cancel, the close button, Escape and a
 * click outside all leave for the service's Events.
 *
 * Presentation only. Nothing here changes the plan: the plan picker behind
 * Review upgrade options asks before it does, and bex-api refuses a Free
 * service's shell ticket and disk whatever this shows.
 */
export function ServiceUpgradeDialog({
  serviceId,
  feature,
}: {
  serviceId: string;
  feature: UpgradeFeature;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const copy = UPGRADE_FEATURE_COPY[feature];
  const leave = () =>
    void navigate({ to: "/services/$serviceId/events", params: { serviceId } });
  // One sentence per language, so each puts its own space (or none) between
  // the reason and the plan's line.
  const body = withNodes(
    {
      unsupported: t(copy.unsupported),
      plan: <span className="font-semibold">{UPGRADE_PLAN_NAME}</span>,
    },
    (values) => t("services.upgradeBody", values),
  );
  return (
    // Controlled open: it stays drawn until the navigation it starts lands.
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) leave();
      }}
    >
      <DialogContent data-upgrade-dialog={feature}>
        <DialogHeader>
          <DialogTitle>{t(copy.title)}</DialogTitle>
          <DialogDescription>
            {t("services.upgradeDescription")}
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-3 text-sm">
          <p>{body}</p>
          <ul className="space-y-1">
            {UPGRADE_INCLUDES.map((line) => (
              <li key={line} className="flex items-center gap-2">
                <Check
                  aria-hidden="true"
                  className="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
                />
                <span>{t(line)}</span>
              </li>
            ))}
          </ul>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={leave}>
            {t("common.cancel")}
          </Button>
          <Button asChild>
            <Link to="/services/$serviceId/compute" params={{ serviceId }}>
              {t("services.upgradeReview")}
            </Link>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
