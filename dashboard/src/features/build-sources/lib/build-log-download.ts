import {
  buildWindowEnd,
  laterISO,
  logDownloadFileName,
  minuteAfter,
  minuteBefore,
  type LogDownloadTarget,
} from "@/features/logs/lib/log-download";
import { LOG_TYPE_BUILD } from "@/features/logs/types";
import type { BuildSourceBuildView } from "../types";
import { buildLogEnd, isActiveBuildStatus } from "./build-status";

/**
 * What a Build Source build's Download logs saves (w4/m885), as Render's
 * build drawer does (ArtifactDrawer): this build's lines from a minute before
 * it was created to two hours after, or on to now while it runs, in a file
 * named `<build source>-build-<commit>-<created>.log`. A build whose own log
 * runs past those two hours (a long queue, or a canceled build's last line)
 * is read to a minute past its end, so the file never cuts it short.
 * Undefined until the build's creation is known.
 */
export function buildLogDownload({
  buildSourceId,
  buildSourceName,
  build,
}: {
  buildSourceId: string;
  buildSourceName: string;
  build: Pick<
    BuildSourceBuildView,
    "id" | "status" | "createdAt" | "commitId" | "buildFinishedAt"
  >;
}): LogDownloadTarget | undefined {
  if (!build.createdAt) return undefined;
  const logEnd = buildLogEnd(build);
  const renderEnd = buildWindowEnd(build.createdAt);
  return {
    retentionResource: buildSourceId,
    start: minuteBefore(build.createdAt),
    end: isActiveBuildStatus(build.status)
      ? null
      : logEnd
        ? laterISO(renderEnd, minuteAfter(logEnd))
        : renderEnd,
    fileName: logDownloadFileName(
      [buildSourceName, "build", build.commitId?.slice(0, 7)],
      build.createdAt,
    ),
    legs: [
      { resource: buildSourceId, type: LOG_TYPE_BUILD, build: [build.id] },
    ],
  };
}
