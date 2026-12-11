import { isStaticSiteType } from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

/** The log types a deploy's explorer can show; Application includes the
 *  pre-deploy step's lines. */
export type DeployLogType = "app" | "build";

const BOTH: readonly DeployLogType[] = ["app", "build"];
const BUILD_ONLY: readonly DeployLogType[] = ["build"];
const APP_ONLY: readonly DeployLogType[] = ["app"];

/**
 * The log types a deploy's page offers, as Render's does
 * (`log-filters-*.js`: a deploy's types are `static ? [build] :
 * isImageBacked ? [app] : [app, build]`, where `DeployContainer-*.js` reads
 * image-backed as the service's `externalImage`, bex's `imagePath`). A
 * static site has only its build, and a prebuilt image's deploy builds
 * nothing. Until the service is read, both, as for most services.
 */
export function deployLogTypes(
  service: Pick<ServiceView, "type" | "imagePath"> | null | undefined,
): readonly DeployLogType[] {
  if (!service) return BOTH;
  if (isStaticSiteType(service.type)) return BUILD_ONLY;
  return service.imagePath ? APP_ONLY : BOTH;
}
