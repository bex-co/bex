import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Render's canonical account-settings shape: `/settings` there redirects to
 * `/u/{usr-id}/settings` (live capture 2026-07-16,
 * docs/render-artifacts/dashboard-routes.md § Workspace/user/create scheme).
 * bex's account settings are caller-scoped at `/settings`, so ANY id lands
 * there — per the m39 rule, an alias never validates the id in the URL.
 *
 * Render also links `/u/settings#build-pipeline` and
 * `/u/{usr-id}/settings#build-pipeline` for the build pipeline spend limit
 * (w3/147); bex keeps Build Pipeline in Workspace Settings, so that anchor
 * lands on `/workspace/settings#build-pipeline` (and `/settings` repeats the
 * redirect client-side for full loads, where the fragment never reaches SSR).
 */
export const Route = createFileRoute("/u/$")({
  beforeLoad: ({ location }) => {
    if (location.hash === "build-pipeline") {
      redirectPreservingSuffix("/workspace/settings#build-pipeline", location);
    }
    redirectPreservingSuffix("/settings", location);
  },
});
