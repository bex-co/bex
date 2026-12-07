import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Plural create alias for Sandbox Groups (`/sandbox-groups/new`,
 * w3-routine/210): redirects to Render's `/sandbox-group/new` create page,
 * keeping any query (such as `?projectId=…`) and hash, instead of falling into
 * `sandbox-groups_.$sandboxGroupId` with `sandboxGroupId="new"`.
 */
export const Route = createFileRoute("/sandbox-groups_/new")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix("/sandbox-group/new", location);
  },
});
