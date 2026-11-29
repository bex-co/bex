import { createFileRoute } from "@tanstack/react-router";
import {
  projectCreatePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped create URL `/project/<id>/<slug>/new` without an
 * environment (w3/148): opens the slug's create page with `?projectId=<id>`
 * (when the form chooses a project), preserving any extra query and hash.
 */
export const Route = createFileRoute(
  "/project/$projectId_/$serviceTypeSlug/new",
)({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectCreatePath(params.serviceTypeSlug, params.projectId),
      location,
    );
  },
});
