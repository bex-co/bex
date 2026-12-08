import { Link } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { SLOT } from "@/common/lib/translation-slot";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useServerActions } from "@/features/capabilities/hooks/use-resource-actions";
import {
  gateAction,
  gateReason,
  resourceDecision,
} from "@/features/capabilities/lib/resource-actions";
import { useTriggerCronRun } from "@/features/services/hooks/use-trigger-cron-run";
import { hasServed } from "@/features/services/lib/status";
import type { ServiceView } from "@/features/services/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * A running cron job's one header action, Render's Trigger Run (w3/m555): a
 * click runs it at once and opens its Logs on Live tail. Disabled, with the
 * reason in a tooltip, while the server's `cron_run_now` decision refuses it
 * (no permission, suspended, a billing hold, or no successful deploy yet —
 * `no_successful_build` across repo, Build-Source, and image cron jobs, with a
 * `!hasServed(service)` fallback while legacy snapshots omit the precondition).
 */
export function CronTriggerRunButton({ service }: { service: ServiceView }) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const serverActions = useServerActions(service.id);
  const { triggering, trigger } = useTriggerCronRun(service.id);
  // Render names the suspended and no-successful-build cases in its own words,
  // after a missing permission (w3/m556, w22/m845): permission -> suspended ->
  // billing -> no successful build.
  const decision =
    serverActions.status === "ready"
      ? resourceDecision(
          serverActions.snapshot,
          currentWorkspaceId,
          service.id,
          "cron_run_now",
        )
      : null;
  const gate = gateAction(decision, serverActions.status);
  const reason =
    gate.kind === "blocked" && gate.precondition === "suspended" ? (
      t("services.cronTriggerSuspended")
    ) : gate.kind === "blocked" &&
      gate.precondition === "no_successful_build" ? (
      <NoBuildReason serviceId={service.id} />
    ) : (
      (gateReason(gate, t) ??
        (!hasServed(service) ? <NoBuildReason serviceId={service.id} /> : null))
    );

  return (
    <PermissionTooltip reason={reason}>
      <Button
        size="sm"
        disabled={triggering || reason !== null}
        onClick={() => void trigger()}
      >
        {triggering ? <Loader2 className="animate-spin" /> : null}
        {t("services.cronTriggerRun")}
      </Button>
    </PermissionTooltip>
  );
}

/** "No successful build detected. View Deploys.", Deploys linked. */
function NoBuildReason({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  const [before, after = ""] = t("services.cronTriggerNoBuild", {
    deploys: SLOT,
  }).split(SLOT);
  return (
    <>
      {before}
      <Link
        to="/services/$serviceId/deploys"
        params={{ serviceId }}
        className="underline underline-offset-2"
      >
        {t("services.navDeploys")}
      </Link>
      {after}
    </>
  );
}
