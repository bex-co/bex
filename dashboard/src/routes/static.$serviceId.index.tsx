import { createFileRoute } from "@tanstack/react-router";
import { redirectServiceRootByType } from "@/features/services/lib/service-root-redirect";

/**
 * Bare `/static/<id>` lands on the static_site's primary tab, Deploys, the list
 * Render's service tree draws at its bare URL for every type (w5/m57, w4/841).
 * Shares the resolver with the `/services` index so the two bare URLs stay in
 * lockstep; a non-static service reaching here is redirected out to its
 * primary tab under `/services`.
 */
export const Route = createFileRoute("/static/$serviceId/")({
  beforeLoad: ({ context, params }) =>
    redirectServiceRootByType(context.client, params.serviceId),
});
