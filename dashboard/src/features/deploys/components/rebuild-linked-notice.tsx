import { useEffect, useRef } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { RebuildAndDeployDialog } from "@/features/build-sources/components/rebuild-and-deploy-dialog";
import { useTriggerBuildGate } from "@/features/build-sources/hooks/use-trigger-build-gate";
import {
  isStarted,
  type DeployResults,
} from "@/features/build-sources/lib/linked-services";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useServiceBase } from "@/features/services/lib/service-base";
import type { RebuildSource } from "../lib/deploy-notices";
import { NOTICE_LINK_CLASS } from "./deploy-page-layout";

export interface RebuildLinkedNoticeProps {
  serviceId: string;
  /** The service's workspace, whose services the dialog reads. */
  ownerId: string | null;
  source: RebuildSource;
  /** The dialog's state, held by the Notices so the entry outlives the fact
   *  that showed it while the dialog is open. */
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}

/**
 * Render's "Rebuild and deploy" entry in a deploy page's Notices (w3/177): a
 * failed build of a Build Source is rebuilt once, from where the failure is
 * read, and deployed to the linked services the member picks. The button is
 * disabled with the reason for a member who may not trigger the source's
 * builds, and with the pipeline-minutes notice while the workspace's minutes
 * are spent, as the Build Source's own Trigger Build is. When this service's
 * new deploy starts, the page follows it.
 */
export function RebuildLinkedNotice({
  serviceId,
  ownerId,
  source,
  open,
  onOpen,
  onClose,
}: RebuildLinkedNoticeProps) {
  const { t } = useTranslations();
  const base = useServiceBase();
  const navigate = useNavigate();
  const gate = useTriggerBuildGate();
  // The run outlives the page when the member leaves it: nothing then follows
  // the new deploy, as Render checks it is still on the page it started from.
  const onPage = useRef(true);
  useEffect(() => {
    onPage.current = true;
    return () => {
      onPage.current = false;
    };
  }, []);

  function close(results: DeployResults) {
    onClose();
    const mine = results[serviceId];
    if (!isStarted(mine) || !onPage.current) return;
    void navigate({
      to: `${base}/$serviceId/deploys/$deployId` as const,
      params: { serviceId, deployId: mine.deployId },
    });
  }

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <div className="min-w-0 space-y-1">
          <p className="text-foreground">
            {withNodes(
              {
                source: (
                  <Link
                    to="/build-sources/$buildSourceId"
                    params={{ buildSourceId: source.id }}
                    className={NOTICE_LINK_CLASS}
                  >
                    {source.name}
                  </Link>
                ),
              },
              (values) => t("deploys.noticeRebuildSource", values),
            )}
          </p>
          <p>{t("deploys.noticeRebuildBody")}</p>
        </div>
        <PermissionTooltip reason={gate.reason}>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!gate.allowed}
            onClick={onOpen}
          >
            {t("buildSources.rebuildAndDeploy")}
          </Button>
        </PermissionTooltip>
      </div>
      <RebuildAndDeployDialog
        open={open}
        buildSourceId={source.id}
        buildSourceName={source.name}
        ownerId={ownerId}
        currentServiceId={serviceId}
        onClose={close}
      />
    </>
  );
}
