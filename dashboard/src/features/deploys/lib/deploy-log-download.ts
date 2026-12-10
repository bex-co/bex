import {
  logDownloadFileName,
  minuteAfter,
  minuteBefore,
  type LogDownloadTarget,
} from "@/features/logs/lib/log-download";
import { LOG_TYPE_APP, LOG_TYPE_BUILD } from "@/features/logs/types";
import type { DeployView } from "../hooks/use-deploy";

/**
 * What a deploy page's Download logs saves (w4/m885), as Render's service and
 * cron job deploy pages do (DeployContainer and CronJobDeployContainer): a
 * minute before the deploy was created to a minute after its log window
 * ends, or on to now while it runs, in a file named
 * `<service>-deploy-<commit>-<created>.log`. It reads what the deploy page
 * reads: this deploy's build and pre-deploy lines and the service's own
 * output. `end` and `buildEnd` are the page's own window ends (its live
 * lines, a Blueprint hook, a canceled build's last line); undefined while the
 * deploy runs. Undefined until the deploy is read.
 */
export function deployLogDownload({
  serviceId,
  serviceName,
  deploy,
  end,
  buildEnd,
  hasPreDeploy,
}: {
  serviceId: string;
  serviceName: string | undefined;
  deploy: Pick<DeployView, "id" | "createdAt" | "commitId"> | null;
  end: string | undefined;
  buildEnd: string | undefined;
  hasPreDeploy: boolean;
}): LogDownloadTarget | undefined {
  if (!deploy?.createdAt) return undefined;
  const scope = { resource: serviceId, deployId: deploy.id };
  return {
    retentionResource: serviceId,
    start: minuteBefore(deploy.createdAt),
    end: end ? minuteAfter(end) : null,
    fileName: logDownloadFileName(
      [serviceName, "deploy", deploy.commitId.slice(0, 7)],
      deploy.createdAt,
    ),
    legs: [
      {
        ...scope,
        type: LOG_TYPE_BUILD,
        end: end && buildEnd ? minuteAfter(buildEnd) : undefined,
      },
      ...(hasPreDeploy ? [{ ...scope, type: "predeploy" }] : []),
      { resource: serviceId, type: LOG_TYPE_APP },
    ],
  };
}
