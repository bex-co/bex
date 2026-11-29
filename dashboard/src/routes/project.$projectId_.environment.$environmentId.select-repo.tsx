import { createFileRoute } from "@tanstack/react-router";
import {
  redirectPreservingSuffix,
  searchParamFromHref,
} from "@/common/lib/render-alias";
import { environmentCreatePath } from "@/features/environments/lib/environment-create-paths";

/**
 * Render's `/project/<id>/environment/<envId>/select-repo` repository picker
 * inside an environment (w3/148). bex embeds repository selection on each
 * create form, so `?type=` opens that type's create page in the environment
 * (`blueprint` → `/blueprint/new`; absent or unknown → the environment's
 * service-type chooser), with the query and hash kept.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/select-repo",
)({
  beforeLoad: ({ params, location }) => {
    const type = searchParamFromHref(location.href, "type") ?? "";
    redirectPreservingSuffix(environmentCreatePath(type, params), location);
  },
});
