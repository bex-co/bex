import { createFileRoute } from "@tanstack/react-router";
import { redirectServiceSubpath } from "@/features/services/lib/service-root-redirect";

/**
 * Every sub-path of `/static/<id>` with no page of its own (w3/m707): Render
 * serves every service type's sub-paths under its static segment too, so
 * `/static/<id>/metrics/<period>` opens Metrics on its window and
 * `/builds/<id>` the failed deploy of that build or Events (w4/836), and
 * `/disks` its Disk (w4/840). Plan lands on its Events, as Render's plan page
 * sends a static site to its root. Logs, Shell, Compute and Scaling are pages
 * of their own (w4/828, w4/840). Another type's service lands on the page
 * under `/services`.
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
