import { createFileRoute } from "@tanstack/react-router";
import { redirectServiceSubpath } from "@/features/services/lib/service-root-redirect";

/**
 * Every sub-path of `/static/<id>` with no page of its own (w3/m707): Render
 * serves every service type's sub-paths under its static segment too, so
 * `/static/<id>/metrics/<period>` opens Metrics on its window and
 * `/builds/<id>` the failed deploy of that build or Events (w4/836). Plan
 * lands on its Events, as Render's plan page sends a static site to its
 * root. Shell, Disk, Compute and Scaling land there too, where Render's tree
 * draws those pages for a static site: a difference ADR018's Static site row
 * records (w4/836). Logs is a page of its own (w4/828). Another type's
 * service lands on the page under `/services`.
 */
export const Route = createFileRoute("/static/$serviceId/$")({
  beforeLoad: ({ context, params, location }) =>
    redirectServiceSubpath(
      context.client,
      params.serviceId,
      params._splat,
      "/static",
      location,
    ),
});
