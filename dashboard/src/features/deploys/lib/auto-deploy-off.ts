import type { ServiceView } from "@/features/services/types";

/**
 * Whether a repo-backed service has auto-deploys turned off. Only a repo-backed
 * service has auto-deploy to turn off; an image-backed one deploys manually by
 * design, and an unselected field (null) is unknown, never off.
 */
export function autoDeployOff(
  service: Pick<ServiceView, "repo" | "autoDeploy"> | null | undefined,
): boolean {
  return !!service?.repo && service.autoDeploy === false;
}

/**
 * Whether no push to the service's repo can reach bex (pushDeliveryMethod
 * "unavailable"), so its deploys are manual for good, as Render's are for a
 * public Git URL ("must be deployed manually"): w10/m375's Deploys banner then
 * says so and offers no Auto-Deploy setting to turn on.
 */
export function deploysManualOnly(
  service: Pick<ServiceView, "pushDeliveryMethod"> | null | undefined,
): boolean {
  return service?.pushDeliveryMethod === "unavailable";
}

export type AutoDeployDisabledBannerReason = "rollback" | "manual_deploy";

/**
 * The reason the service header explains auto-deploy being off, as Render's
 * does (`Lye` / `xye`, bundle `index-C1TLYQNg.js`): only a dashboard rollback
 * or specific-commit deploy that turned it off (`autoDeployTrigger` off and
 * one of those reasons); null when a person turned it off, when it is on, and
 * when the field was not selected (w4/m992, w35/m1083).
 */
export function autoDeployDisabledBanner(
  service:
    | Pick<ServiceView, "autoDeploy" | "autoDeployDisabledReason">
    | null
    | undefined,
): AutoDeployDisabledBannerReason | null {
  if (service?.autoDeploy !== false) return null;
  const reason = service.autoDeployDisabledReason;
  return reason === "rollback" || reason === "manual_deploy" ? reason : null;
}

/**
 * Whether the Deploys page shows w10/m375's manual-only banner: only for a
 * repo-backed service whose pushes cannot reach bex (`unavailable`), with
 * auto-deploy off and no rollback/specific-commit header banner already
 * explaining it (w35/m1083). A service whose owner turned Auto-Deploy Off on a
 * covered repo shows no banner, matching Render's Deploys page (`HW`).
 */
export function showsManualOnlyBanner(
  service:
    | Pick<
        ServiceView,
        | "repo"
        | "autoDeploy"
        | "pushDeliveryMethod"
        | "autoDeployDisabledReason"
      >
    | null
    | undefined,
): boolean {
  return (
    autoDeployOff(service) &&
    deploysManualOnly(service) &&
    !autoDeployDisabledBanner(service)
  );
}
