import { createFileRoute } from "@tanstack/react-router";
import { redirectBuildsByType } from "@/features/services/lib/service-root-redirect";

/**
 * A service's Builds URL, and a build's (w3/m554, w4/839): Render's
 * `/cron/<id>/builds` replaces itself with `…/deploys` and keeps a build's
 * detail at `…/builds/<id>`, so a cron job's `/services/<id>/builds` lands on
 * the Deploys page with its query and `/services/<id>/builds/<dep>` on that
 * deploy. Another type's build opens the failed deploy that ran it, else its
 * root with `?et=DeployEnded`, as Render's `builds/:buildId` does. The
 * w5/m39 aliases carry `/web/<id>/builds…` and its kin here. It replaces
 * w2/m360's Builds page, so bex links minted for that page land too.
 */
export const Route = createFileRoute("/services/$serviceId/builds/$")({
  beforeLoad: ({ context, params }) =>
    redirectBuildsByType(context.client, params.serviceId, params._splat),
});
