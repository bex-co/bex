import { createFileRoute, redirect } from "@tanstack/react-router";

/**
 * A static site's Scaling URL (w4/840): Render's service route tree replaces
 * `scaling` with `compute` for every type, keeping the query and hash (its
 * `Gye`), so it opens the static site's Compute page. A static site's Compute
 * page has no Manual Scaling section, so no anchor is added.
 */
export const Route = createFileRoute("/static/$serviceId/scaling")({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/static/$serviceId/compute",
      params,
      search: (prev) => prev,
      hash: true,
      replace: true,
    });
  },
});
