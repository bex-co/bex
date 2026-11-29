import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";
import { environmentCreatePath } from "@/features/environments/lib/environment-create-paths";

/**
 * Render's `/project/<id>/environment/<envId>/new/<type>` (its create
 * breadcrumb's pattern, w1/m684) lands on that type's page in the
 * environment: `new/web` on `web/new`, Render's aliases where they point, and
 * any other type on the environment's service-type chooser. `new/database`,
 * `new/redis` and `new/env-group` are pages of their own.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/new/$serviceTypeSlug",
)({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      environmentCreatePath(params.serviceTypeSlug, params),
      location,
    );
  },
});
